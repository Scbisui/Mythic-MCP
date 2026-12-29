package mythic

import (
	"context"
	"fmt"

	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
)

type disabledCommandEntry struct {
	ID          int
	Name        string
	CommandID   int
	OperationID int
}

// resolveDisabledCommandEntries looks up disabledcommandsprofile rows by their
// database IDs. The v4 delete actions identify a block list by profile name and
// entries by command_id rather than row ID, so the SDK resolves legacy IDs
// before calling the actions.
func (c *Client) resolveDisabledCommandEntries(ctx context.Context, ids []int, operationID int) ([]disabledCommandEntry, error) {
	query := `query ResolveDisabledCommands($ids: [Int!]!, $operation_id: Int!) {
		disabledcommandsprofile(where: {id: {_in: $ids}, operation_id: {_eq: $operation_id}}) {
			id
			name
			command_id
			operation_id
		}
	}`

	result, err := c.ExecuteRawGraphQL(ctx, query, map[string]interface{}{
		"ids":          ids,
		"operation_id": operationID,
	})
	if err != nil {
		return nil, err
	}

	rows := rawInterfaceSlice(result, "disabledcommandsprofile")
	entries := make([]disabledCommandEntry, 0, len(rows))
	for _, item := range rows {
		m := rawMap(item)
		rowOp := rawInt(m, "operation_id")
		if !sameOperationRow(rowOp, operationID) {
			continue
		}
		entries = append(entries, disabledCommandEntry{
			ID:          rawInt(m, "id"),
			Name:        rawString(m, "name"),
			CommandID:   rawInt(m, "command_id"),
			OperationID: rowOp,
		})
	}
	return entries, nil
}

// DeleteBlockList deletes a block list (v4 disabledcommandsprofile) and all its
// entries.
//
// Mythic v4 exposes deleteBlockList(name: String!) rather than accepting a
// numeric block list ID. blockListID is a disabledcommandsprofile row ID; the
// SDK resolves it to the profile name before invoking the action.
func (c *Client) DeleteBlockList(ctx context.Context, blockListID int) (*types.DeleteBlockListResponse, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if blockListID <= 0 {
		return nil, WrapError("DeleteBlockList", ErrInvalidInput, "block list ID must be positive")
	}

	operationID, err := c.resolveOperationFor(ctx, "DeleteBlockList", 0)
	if err != nil {
		return nil, err
	}
	entries, err := c.resolveDisabledCommandEntries(ctx, []int{blockListID}, operationID)
	if err != nil {
		return nil, WrapError("DeleteBlockList", err, "failed to resolve block list")
	}
	if len(entries) == 0 || entries[0].Name == "" {
		return nil, WrapError("DeleteBlockList", ErrNotFound, fmt.Sprintf("block list %d not found", blockListID))
	}
	name := entries[0].Name

	mutation := `mutation DeleteBlockList($name: String!) {
		deleteBlockList(name: $name) {
			status
			error
			name
		}
	}`
	result, err := c.ExecuteRawGraphQL(ctx, mutation, map[string]interface{}{"name": name})
	if err != nil {
		return nil, WrapError("DeleteBlockList", err, "failed to delete block list")
	}

	output, ok := result["deleteBlockList"].(map[string]interface{})
	if !ok {
		return nil, WrapError("DeleteBlockList", ErrInvalidResponse, "unexpected response format")
	}

	response := &types.DeleteBlockListResponse{
		Status:  rawString(output, "status"),
		Message: rawString(output, "name"),
		Error:   rawString(output, "error"),
	}
	if response.Message == "" && response.Status == "success" {
		response.Message = name
	}
	if !response.IsSuccessful() {
		return response, WrapError("DeleteBlockList", ErrOperationFailed, response.Error)
	}
	return response, nil
}

// DeleteBlockListEntry deletes one or more entries from a block list.
//
// Mythic v4's deleteBlockListEntry(name, entries: [Int!]!) action takes the
// profile name and command_id values. entryIDs are disabledcommandsprofile row
// IDs; the SDK resolves each row to its profile name and command_id before
// calling the action (one call per distinct profile name).
func (c *Client) DeleteBlockListEntry(ctx context.Context, entryIDs []int) (*types.DeleteBlockListEntryResponse, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if len(entryIDs) == 0 {
		return nil, WrapError("DeleteBlockListEntry", ErrInvalidInput, "entry IDs list cannot be empty")
	}

	for i, id := range entryIDs {
		if id <= 0 {
			return nil, WrapError("DeleteBlockListEntry", ErrInvalidInput, "all entry IDs must be positive")
		}
		for j := i + 1; j < len(entryIDs); j++ {
			if entryIDs[i] == entryIDs[j] {
				return nil, WrapError("DeleteBlockListEntry", ErrInvalidInput, "duplicate entry IDs not allowed")
			}
		}
	}

	operationID, err := c.resolveOperationFor(ctx, "DeleteBlockListEntry", 0)
	if err != nil {
		return nil, err
	}
	entries, err := c.resolveDisabledCommandEntries(ctx, entryIDs, operationID)
	if err != nil {
		return nil, WrapError("DeleteBlockListEntry", err, "failed to resolve block list entries")
	}
	if len(entries) == 0 {
		return nil, WrapError("DeleteBlockListEntry", ErrNotFound, "no block list entries found for provided IDs")
	}

	// Group command IDs by profile name.
	order := make([]string, 0)
	grouped := make(map[string][]int)
	for _, entry := range entries {
		if entry.Name == "" {
			continue
		}
		if _, ok := grouped[entry.Name]; !ok {
			order = append(order, entry.Name)
		}
		grouped[entry.Name] = append(grouped[entry.Name], entry.CommandID)
	}
	if len(order) == 0 {
		return nil, WrapError("DeleteBlockListEntry", ErrNotFound, "no block list entries found for provided IDs")
	}

	mutation := `mutation DeleteBlockListEntry($name: String!, $entries: [Int!]!) {
		deleteBlockListEntry(name: $name, entries: $entries) {
			status
			error
			name
			deleted_ids
		}
	}`

	response := &types.DeleteBlockListEntryResponse{Status: "success"}
	for _, name := range order {
		result, err := c.ExecuteRawGraphQL(ctx, mutation, map[string]interface{}{
			"name":    name,
			"entries": grouped[name],
		})
		if err != nil {
			return nil, WrapError("DeleteBlockListEntry", err, "failed to delete block list entries")
		}
		output, ok := result["deleteBlockListEntry"].(map[string]interface{})
		if !ok {
			return nil, WrapError("DeleteBlockListEntry", ErrInvalidResponse, "unexpected response format")
		}
		status := rawString(output, "status")
		errMsg := rawString(output, "error")
		if status != "success" {
			response.Status = status
			response.Error = errMsg
			if response.Status == "" {
				response.Status = "error"
			}
			if response.Error == "" {
				response.Error = "failed to delete block list entries"
			}
			return response, WrapError("DeleteBlockListEntry", ErrOperationFailed, response.Error)
		}
		response.DeletedCount += len(rawIntSlice(output, "deleted_ids"))
		if response.Message == "" {
			response.Message = rawString(output, "name")
		}
	}
	return response, nil
}
