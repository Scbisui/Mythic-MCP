package mythic

import (
	"context"
	"fmt"
)

// resolveOperationFor resolves the client's pinned/current operation for an
// operation-scoped call. If requested is non-zero it must match the pinned /
// current operation; otherwise the call is rejected with ErrPermissionDenied so
// a caller-supplied operation ID can never target another operation. A
// requested value of 0 defaults to the current operation.
func (c *Client) resolveOperationFor(ctx context.Context, op string, requested int) (int, error) {
	current, err := c.resolveCurrentOperationID(ctx)
	if err != nil {
		return 0, WrapError(op, err, "failed to resolve current operation")
	}
	if current <= 0 {
		return 0, WrapError(op, ErrNoCurrentOperation,
			"no valid current operation is resolved; refusing unscoped operation access")
	}
	if requested != 0 {
		if requested < 0 || requested != current {
			return 0, WrapError(op, ErrPermissionDenied,
				fmt.Sprintf("operation_id %d does not match the pinned/current operation %d; cross-operation access is not allowed", requested, current))
		}
	}
	return current, nil
}

// sameOperationRow reports whether a returned row belongs to the expected
// operation. Both the expected operation and the row's operation_id must be
// positive and exactly equal; a missing/zero operation_id is never accepted for
// operation-owned data.
func sameOperationRow(rowOperationID, expected int) bool {
	return expected > 0 && rowOperationID > 0 && rowOperationID == expected
}

// rejectCrossOperationRow returns an error when a single lookup returns a row
// without a valid operation_id or tagged with a different operation_id.
func rejectCrossOperationRow(op string, rowOperationID, expected int, resource string) error {
	if sameOperationRow(rowOperationID, expected) {
		return nil
	}
	if expected <= 0 {
		return WrapError(op, ErrPermissionDenied,
			fmt.Sprintf("%s scoping requires a resolved operation; refusing access", resource))
	}
	if rowOperationID <= 0 {
		return WrapError(op, ErrPermissionDenied,
			fmt.Sprintf("%s has no valid operation_id; refusing access to operation-owned data", resource))
	}
	return WrapError(op, ErrNotFound,
		fmt.Sprintf("%s belongs to operation %d, not the current operation %d", resource, rowOperationID, expected))
}

// filterOperationRows is a convenience generic filter for result slices. It
// fails closed: without a resolved expected operation no rows are returned, and
// rows with missing/zero or mismatched operation_id are dropped.
func filterOperationRows[T any](rows []T, operationOf func(T) int, expected int) []T {
	if len(rows) == 0 {
		return rows
	}
	if expected <= 0 {
		return []T{}
	}
	out := make([]T, 0, len(rows))
	for _, row := range rows {
		if sameOperationRow(operationOf(row), expected) {
			out = append(out, row)
		}
	}
	return out
}

// verifyCallbackOperation confirms an internal callback ID belongs to the
// pinned/current operation before performing a dependent query or mutation.
func (c *Client) verifyCallbackOperation(ctx context.Context, op string, callbackID, operationID int) error {
	var query struct {
		Callback []struct {
			ID          int `graphql:"id"`
			OperationID int `graphql:"operation_id"`
		} `graphql:"callback(where: {id: {_eq: $callback_id}, operation_id: {_eq: $operation_id}}, limit: 1)"`
	}
	if err := c.executeQuery(ctx, &query, map[string]interface{}{
		"callback_id":  callbackID,
		"operation_id": operationID,
	}); err != nil {
		return WrapError(op, err, "failed to verify callback operation")
	}
	if len(query.Callback) == 0 {
		return WrapError(op, ErrNotFound,
			fmt.Sprintf("callback %d not found in the current operation %d", callbackID, operationID))
	}
	return rejectCrossOperationRow(op, query.Callback[0].OperationID, operationID, "callback")
}

// verifyTaskOperation confirms an internal task ID belongs to the pinned/current
// operation before performing a dependent query or mutation.
func (c *Client) verifyTaskOperation(ctx context.Context, op string, taskID, operationID int) error {
	var query struct {
		Task []struct {
			ID          int `graphql:"id"`
			OperationID int `graphql:"operation_id"`
		} `graphql:"task(where: {id: {_eq: $task_id}, operation_id: {_eq: $operation_id}}, limit: 1)"`
	}
	if err := c.executeQuery(ctx, &query, map[string]interface{}{
		"task_id":      taskID,
		"operation_id": operationID,
	}); err != nil {
		return WrapError(op, err, "failed to verify task operation")
	}
	if len(query.Task) == 0 {
		return WrapError(op, ErrNotFound,
			fmt.Sprintf("task %d not found in the current operation %d", taskID, operationID))
	}
	return rejectCrossOperationRow(op, query.Task[0].OperationID, operationID, "task")
}

// verifyCallbackDisplayIDs confirms every callback display ID belongs to the
// pinned/current operation. It is used before mutations that operate on
// display IDs (delete, graph edge add, export).
func (c *Client) verifyCallbackDisplayIDs(ctx context.Context, op string, displayIDs []int, operationID int) error {
	if len(displayIDs) == 0 {
		return nil
	}
	var query struct {
		Callback []struct {
			DisplayID   int `graphql:"display_id"`
			OperationID int `graphql:"operation_id"`
		} `graphql:"callback(where: {display_id: {_in: $display_ids}, operation_id: {_eq: $operation_id}})"`
	}
	if err := c.executeQuery(ctx, &query, map[string]interface{}{
		"display_ids":  displayIDs,
		"operation_id": operationID,
	}); err != nil {
		return WrapError(op, err, "failed to verify callback operation")
	}
	found := make(map[int]int, len(query.Callback))
	for _, cb := range query.Callback {
		if !sameOperationRow(cb.OperationID, operationID) {
			return WrapError(op, ErrPermissionDenied,
				fmt.Sprintf("callback %d belongs to operation %d, not the current operation %d", cb.DisplayID, cb.OperationID, operationID))
		}
		found[cb.DisplayID] = cb.OperationID
	}
	for _, id := range displayIDs {
		if _, ok := found[id]; !ok {
			return WrapError(op, ErrNotFound,
				fmt.Sprintf("callback with display_id %d not found in the current operation %d", id, operationID))
		}
	}
	return nil
}

// verifyTaskDisplayOperation confirms a task display_id belongs to the
// pinned/current operation before performing a dependent mutation.
func (c *Client) verifyTaskDisplayOperation(ctx context.Context, op string, displayID, operationID int) error {
	var query struct {
		Task []struct {
			ID          int `graphql:"id"`
			DisplayID   int `graphql:"display_id"`
			OperationID int `graphql:"operation_id"`
		} `graphql:"task(where: {display_id: {_eq: $display_id}, operation_id: {_eq: $operation_id}}, limit: 1)"`
	}
	if err := c.executeQuery(ctx, &query, map[string]interface{}{
		"display_id":   displayID,
		"operation_id": operationID,
	}); err != nil {
		return WrapError(op, err, "failed to verify task operation")
	}
	if len(query.Task) == 0 {
		return WrapError(op, ErrNotFound,
			fmt.Sprintf("task with display_id %d not found in the current operation %d", displayID, operationID))
	}
	return rejectCrossOperationRow(op, query.Task[0].OperationID, operationID, "task")
}

// verifyFileOperation confirms a file (agent_file_id) belongs to the
// pinned/current operation. Used before direct downloads/hosting actions keyed
// by opaque file UUIDs.
func (c *Client) verifyFileOperation(ctx context.Context, op, agentFileID string, operationID int) error {
	var query struct {
		Filemeta []struct {
			ID          int `graphql:"id"`
			OperationID int `graphql:"operation_id"`
		} `graphql:"filemeta(where: {agent_file_id: {_eq: $agent_file_id}, operation_id: {_eq: $operation_id}}, limit: 1)"`
	}
	if err := c.executeQuery(ctx, &query, map[string]interface{}{
		"agent_file_id": agentFileID,
		"operation_id":  operationID,
	}); err != nil {
		return WrapError(op, err, "failed to verify file operation")
	}
	if len(query.Filemeta) == 0 {
		return WrapError(op, ErrNotFound,
			fmt.Sprintf("file %s not found in the current operation %d", agentFileID, operationID))
	}
	return rejectCrossOperationRow(op, query.Filemeta[0].OperationID, operationID, "file")
}

// verifyTagSourceOwnership confirms the object being tagged/looked up belongs
// to the pinned/current operation. When displayIDs is true, task and callback
// identifiers are treated as operation-scoped display IDs (as used by the
// tag-create webhook); otherwise they are internal IDs (as used by tag rows).
func (c *Client) verifyTagSourceOwnership(ctx context.Context, op, sourceType string, sourceID, operationID int, displayIDs bool) error {
	queryField := ""
	table := ""
	switch sourceType {
	case "task":
		table = "task"
		queryField = "id"
		if displayIDs {
			queryField = "display_id"
		}
	case "callback":
		table = "callback"
		queryField = "id"
		if displayIDs {
			queryField = "display_id"
		}
	case "artifact":
		table, queryField = "taskartifact", "id"
	case "filemeta", "file":
		table, queryField = "filemeta", "id"
	case "payload":
		table, queryField = "payload", "id"
	case "process":
		table, queryField = "mythictree", "id"
	case "keylog":
		table, queryField = "keylog", "id"
	case "credential":
		table, queryField = "credential", "id"
	case "response":
		table, queryField = "response", "id"
	default:
		return WrapError(op, ErrInvalidInput, "unsupported source type: "+sourceType)
	}
	document := fmt.Sprintf(`query VerifyTagSource($id: Int!, $operation_id: Int!) {
		%s(where: {%s: {_eq: $id}, operation_id: {_eq: $operation_id}}, limit: 1) {
			id
			operation_id
		}
	}`, table, queryField)
	result, err := c.ExecuteRawGraphQL(ctx, document, map[string]interface{}{
		"id":           sourceID,
		"operation_id": operationID,
	})
	if err != nil {
		return WrapError(op, err, "failed to verify tag source operation")
	}
	rows := rawInterfaceSlice(result, table)
	if len(rows) == 0 {
		return WrapError(op, ErrNotFound,
			fmt.Sprintf("%s %d not found in the current operation %d", sourceType, sourceID, operationID))
	}
	row := rawMap(rows[0])
	rowOp := rawInt(row, "operation_id")
	if !sameOperationRow(rowOp, operationID) {
		if rowOp <= 0 {
			return WrapError(op, ErrPermissionDenied,
				fmt.Sprintf("%s %d has no valid operation_id; refusing access to operation-owned data", sourceType, sourceID))
		}
		return WrapError(op, ErrNotFound,
			fmt.Sprintf("%s %d belongs to operation %d, not the current operation %d", sourceType, sourceID, rowOp, operationID))
	}
	return nil
}
