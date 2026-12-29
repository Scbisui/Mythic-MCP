package mythic

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
)

// GetTagTypes retrieves all tag types for the current operation.
func (c *Client) GetTagTypes(ctx context.Context) ([]*types.TagType, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	// Use current operation if set
	operationID, err := c.resolveOperationFor(ctx, "GetTagTypes", 0)
	if err != nil {
		return nil, err
	}

	return c.GetTagTypesByOperation(ctx, operationID)
}

// GetTagTypesByOperation retrieves all tag types for a specific operation.
// A nonzero operationID must match the client's pinned/current operation.
func (c *Client) GetTagTypesByOperation(ctx context.Context, operationID int) ([]*types.TagType, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	operationID, err := c.resolveOperationFor(ctx, "GetTagTypesByOperation", operationID)
	if err != nil {
		return nil, err
	}

	var query struct {
		TagType []struct {
			ID          int    `graphql:"id"`
			Name        string `graphql:"name"`
			Description string `graphql:"description"`
			Color       string `graphql:"color"`
			OperationID int    `graphql:"operation_id"`
		} `graphql:"tagtype(where: {operation_id: {_eq: $operation_id}}, order_by: {name: asc})"`
	}

	variables := map[string]interface{}{
		"operation_id": operationID,
	}

	err = c.executeQuery(ctx, &query, variables)
	if err != nil {
		return nil, WrapError("GetTagTypesByOperation", err, "failed to query tag types")
	}

	tagTypes := make([]*types.TagType, 0, len(query.TagType))
	for _, tt := range query.TagType {
		if !sameOperationRow(tt.OperationID, operationID) {
			continue
		}
		tagTypes = append(tagTypes, &types.TagType{
			ID:          tt.ID,
			Name:        tt.Name,
			Description: tt.Description,
			Color:       tt.Color,
			OperationID: tt.OperationID,
		})
	}

	return tagTypes, nil
}

// GetTagTypeByID retrieves a specific tag type by ID within the current
// operation.
func (c *Client) GetTagTypeByID(ctx context.Context, tagTypeID int) (*types.TagType, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if tagTypeID == 0 {
		return nil, WrapError("GetTagTypeByID", ErrInvalidInput, "tag type ID is required")
	}

	operationID, err := c.resolveOperationFor(ctx, "GetTagTypeByID", 0)
	if err != nil {
		return nil, err
	}

	var query struct {
		TagType []struct {
			ID          int    `graphql:"id"`
			Name        string `graphql:"name"`
			Description string `graphql:"description"`
			Color       string `graphql:"color"`
			OperationID int    `graphql:"operation_id"`
		} `graphql:"tagtype(where: {id: {_eq: $tagtype_id}, operation_id: {_eq: $operation_id}}, limit: 1)"`
	}

	variables := map[string]interface{}{
		"tagtype_id":   tagTypeID,
		"operation_id": operationID,
	}

	err = c.executeQuery(ctx, &query, variables)
	if err != nil {
		return nil, WrapError("GetTagTypeByID", err, "failed to query tag type")
	}

	if len(query.TagType) == 0 {
		return nil, WrapError("GetTagTypeByID", ErrNotFound, "tag type not found")
	}

	tt := query.TagType[0]
	if err := rejectCrossOperationRow("GetTagTypeByID", tt.OperationID, operationID, "tag type"); err != nil {
		return nil, err
	}
	return &types.TagType{
		ID:          tt.ID,
		Name:        tt.Name,
		Description: tt.Description,
		Color:       tt.Color,
		OperationID: tt.OperationID,
	}, nil
}

// CreateTagType creates a new tag type.
func (c *Client) CreateTagType(ctx context.Context, req *types.CreateTagTypeRequest) (*types.TagType, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if req == nil || req.Name == "" {
		return nil, WrapError("CreateTagType", ErrInvalidInput, "tag type name is required")
	}

	operationID, err := c.resolveOperationFor(ctx, "CreateTagType", 0)
	if err != nil {
		return nil, err
	}

	// Build dynamic insert mutation. Mythic's tagtype_insert_input does not
	// expose operation_id; Hasura sets operation_id from the authenticated
	// current-operation session, and the returned row is verified below.
	fields := map[string]interface{}{
		"name": req.Name,
	}
	if req.Description != nil && *req.Description != "" {
		fields["description"] = *req.Description
	}
	if req.Color != nil && *req.Color != "" {
		fields["color"] = *req.Color
	}

	query := `mutation CreateTagType($object: tagtype_insert_input!) {
		insert_tagtype_one(object: $object) {
			id
			name
			description
			color
			operation_id
		}
	}`

	variables := map[string]interface{}{
		"object": fields,
	}

	result, err := c.ExecuteRawGraphQL(ctx, query, variables)
	if err != nil {
		return nil, WrapError("CreateTagType", err, "failed to create tag type")
	}

	// Parse result
	inserted, ok := result["insert_tagtype_one"].(map[string]interface{})
	if !ok {
		return nil, WrapError("CreateTagType", ErrInvalidResponse, "unexpected response format")
	}

	tagType := &types.TagType{
		Name: fmt.Sprintf("%v", inserted["name"]),
	}
	if id, ok := inserted["id"].(float64); ok {
		tagType.ID = int(id)
	}
	if desc, ok := inserted["description"].(string); ok {
		tagType.Description = desc
	}
	if color, ok := inserted["color"].(string); ok {
		tagType.Color = color
	}
	if opID, ok := inserted["operation_id"].(float64); ok {
		tagType.OperationID = int(opID)
	}
	if !sameOperationRow(tagType.OperationID, operationID) {
		return nil, WrapError("CreateTagType", ErrPermissionDenied,
			fmt.Sprintf("created tag type belongs to operation %d, not the current operation %d", tagType.OperationID, operationID))
	}

	return tagType, nil
}

// tagTypeFieldGraphQLTypes maps tagtype _set field names to their GraphQL type declarations.
var tagTypeFieldGraphQLTypes = map[string]string{
	"name":        "String",
	"description": "String",
	"color":       "String",
}

// UpdateTagType updates a tag type's properties.
func (c *Client) UpdateTagType(ctx context.Context, req *types.UpdateTagTypeRequest) (*types.TagType, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if req == nil || req.ID == 0 {
		return nil, WrapError("UpdateTagType", ErrInvalidInput, "tag type ID is required")
	}

	// Check if there are any fields to update. Mythic 4's public.tagtype has
	// no deleted column; deletion goes through DeleteTagType/deleteTagtype.
	hasUpdates := req.Name != nil || req.Description != nil || req.Color != nil

	if !hasUpdates {
		return nil, WrapError("UpdateTagType", ErrInvalidInput, "no fields to update")
	}

	operationID, err := c.resolveOperationFor(ctx, "UpdateTagType", 0)
	if err != nil {
		return nil, err
	}
	if _, err := c.GetTagTypeByID(ctx, req.ID); err != nil {
		return nil, WrapError("UpdateTagType", err, "failed to verify tag type operation")
	}

	// Build dynamic _set fields
	setFields := make(map[string]interface{})
	if req.Name != nil {
		setFields["name"] = *req.Name
	}
	if req.Description != nil {
		setFields["description"] = *req.Description
	}
	if req.Color != nil {
		setFields["color"] = *req.Color
	}

	// Build dynamic mutation
	setParts := make([]string, 0, len(setFields))
	setKeys := make([]string, 0, len(setFields))
	for k := range setFields {
		setKeys = append(setKeys, k)
	}
	sort.Strings(setKeys)
	for _, k := range setKeys {
		setParts = append(setParts, fmt.Sprintf("%s: $%s", k, k))
	}

	// Build var declarations
	varDecls := make([]string, 0, len(setFields))
	for _, k := range setKeys {
		gqlType := tagTypeFieldGraphQLTypes[k]
		varDecls = append(varDecls, fmt.Sprintf("$%s: %s", k, gqlType))
	}

	query := fmt.Sprintf(`mutation UpdateTagType($tagtype_id: Int!, $operation_id: Int!, %s) {
		update_tagtype(where: {id: {_eq: $tagtype_id}, operation_id: {_eq: $operation_id}}, _set: {%s}) {
			affected_rows
		}
	}`, strings.Join(varDecls, ", "), strings.Join(setParts, ", "))

	variables := map[string]interface{}{
		"tagtype_id":   req.ID,
		"operation_id": operationID,
	}
	for k, v := range setFields {
		variables[k] = v
	}

	result, err := c.ExecuteRawGraphQL(ctx, query, variables)
	if err != nil {
		return nil, WrapError("UpdateTagType", err, "failed to update tag type")
	}

	if updateResult, ok := result["update_tagtype"].(map[string]interface{}); ok {
		if affected, ok := updateResult["affected_rows"].(float64); ok && affected == 0 {
			return nil, WrapError("UpdateTagType", ErrNotFound, "tag type not found or not updated")
		}
	}

	return c.GetTagTypeByID(ctx, req.ID)
}

// DeleteTagType deletes a tag type via the Mythic deleteTagtype action.
func (c *Client) DeleteTagType(ctx context.Context, tagTypeID int) error {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return err
	}

	if tagTypeID == 0 {
		return WrapError("DeleteTagType", ErrInvalidInput, "tag type ID is required")
	}

	if _, err := c.resolveOperationFor(ctx, "DeleteTagType", 0); err != nil {
		return err
	}
	// Ownership check: the tag type must belong to the pinned/current
	// operation before deleting it through the action.
	if _, err := c.GetTagTypeByID(ctx, tagTypeID); err != nil {
		return WrapError("DeleteTagType", err, "failed to verify tag type operation")
	}

	var mutation struct {
		DeleteTagtype struct {
			Status string `graphql:"status"`
			Error  string `graphql:"error"`
		} `graphql:"deleteTagtype(id: $id)"`
	}

	variables := map[string]interface{}{
		"id": tagTypeID,
	}

	err := c.executeMutation(ctx, &mutation, variables)
	if err != nil {
		return WrapError("DeleteTagType", err, "failed to delete tag type")
	}

	if mutation.DeleteTagtype.Status != "success" {
		return WrapError("DeleteTagType", ErrOperationFailed, mutation.DeleteTagtype.Error)
	}

	return nil
}

// CreateTag creates a tag on an object using the REST API webhook.
func (c *Client) CreateTag(ctx context.Context, req *types.CreateTagRequest) (*types.Tag, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if req == nil || req.TagTypeID == 0 || req.SourceType == "" || req.SourceID == 0 {
		return nil, WrapError("CreateTag", ErrInvalidInput, "tag type ID, source type, and source ID are required")
	}

	operationID, err := c.resolveOperationFor(ctx, "CreateTag", 0)
	if err != nil {
		return nil, err
	}
	// Mythic v4's tag_create_webhook controller asserts input.data is a JSON
	// string and unmarshals it, so send "{}" rather than an object.
	input := map[string]interface{}{
		"tagtype_id": req.TagTypeID,
		"source":     req.SourceType,
		"data":       "{}",
		"url":        "",
	}

	// Validate the source type and map its ID parameter before ownership
	// checks so an unsupported source type is always an input error.
	switch req.SourceType {
	case types.TagSourceArtifact:
		input["taskartifact_id"] = req.SourceID
	case types.TagSourceTask:
		input["task_display_id"] = req.SourceID
	case types.TagSourceCallback:
		input["callback_display_id"] = req.SourceID
	case types.TagSourceFile:
		input["filemeta_id"] = req.SourceID
	case types.TagSourcePayload:
		input["payload_id"] = req.SourceID
	case types.TagSourceProcess:
		input["mythictree_id"] = req.SourceID
	case types.TagSourceKeylog:
		input["keylog_id"] = req.SourceID
	case "credential":
		input["credential_id"] = req.SourceID
	case "response":
		input["response_id"] = req.SourceID
	default:
		return nil, WrapError("CreateTag", ErrInvalidInput, "unsupported source type: "+req.SourceType)
	}

	// Tag type and source object must both belong to the pinned/current
	// operation before the tag_create webhook is called.
	if _, err := c.GetTagTypeByID(ctx, req.TagTypeID); err != nil {
		return nil, WrapError("CreateTag", err, "failed to verify tag type operation")
	}
	if err := c.verifyTagSourceOwnership(ctx, "CreateTag", req.SourceType, req.SourceID, operationID, true); err != nil {
		return nil, err
	}

	// Call REST API webhook
	requestData := map[string]interface{}{
		"input": input,
	}

	var response struct {
		Status string `json:"status"`
		Error  string `json:"error"`
		ID     int    `json:"id"`
	}

	err = c.executeRESTWebhook(ctx, "tag_create_webhook", requestData, &response)
	if err != nil {
		return nil, WrapError("CreateTag", err, "failed to execute webhook")
	}

	if response.Status != "success" {
		return nil, WrapError("CreateTag", ErrOperationFailed, response.Error)
	}

	// Fetch the created tag
	return c.GetTagByID(ctx, response.ID)
}

// AddTagToTask creates a tag on a task using its operation-scoped display_id.
func (c *Client) AddTagToTask(ctx context.Context, tagTypeID, taskDisplayID int) (*types.Tag, error) {
	return c.CreateTag(ctx, &types.CreateTagRequest{
		TagTypeID:  tagTypeID,
		SourceType: types.TagSourceTask,
		SourceID:   taskDisplayID,
	})
}

// AddTagToCallback creates a tag on a callback using its operation-scoped display_id.
func (c *Client) AddTagToCallback(ctx context.Context, tagTypeID, callbackDisplayID int) (*types.Tag, error) {
	return c.CreateTag(ctx, &types.CreateTagRequest{
		TagTypeID:  tagTypeID,
		SourceType: types.TagSourceCallback,
		SourceID:   callbackDisplayID,
	})
}

// GetTagByID retrieves a specific tag by ID.
func (c *Client) GetTagByID(ctx context.Context, tagID int) (*types.Tag, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if tagID == 0 {
		return nil, WrapError("GetTagByID", ErrInvalidInput, "tag ID is required")
	}

	operationID, err := c.resolveOperationFor(ctx, "GetTagByID", 0)
	if err != nil {
		return nil, err
	}

	var query struct {
		Tag []struct {
			ID             int    `graphql:"id"`
			TagTypeID      int    `graphql:"tagtype_id"`
			SourceType     string `graphql:"source"`
			OperationID    int    `graphql:"operation_id"`
			TaskArtifactID *int   `graphql:"taskartifact_id"`
			TaskID         *int   `graphql:"task_id"`
			CallbackID     *int   `graphql:"callback_id"`
			FilemetaID     *int   `graphql:"filemeta_id"`
			PayloadID      *int   `graphql:"payload_id"`
			MythictreeID   *int   `graphql:"mythictree_id"`
			KeylogID       *int   `graphql:"keylog_id"`
			CredentialID   *int   `graphql:"credential_id"`
			ResponseID     *int   `graphql:"response_id"`
		} `graphql:"tag(where: {id: {_eq: $tag_id}, operation_id: {_eq: $operation_id}}, limit: 1)"`
	}

	variables := map[string]interface{}{
		"tag_id":       tagID,
		"operation_id": operationID,
	}

	err = c.executeQuery(ctx, &query, variables)
	if err != nil {
		return nil, WrapError("GetTagByID", err, "failed to query tag")
	}

	if len(query.Tag) == 0 {
		return nil, WrapError("GetTagByID", ErrNotFound, "tag not found")
	}

	t := query.Tag[0]
	if err := rejectCrossOperationRow("GetTagByID", t.OperationID, operationID, "tag"); err != nil {
		return nil, err
	}

	// Determine which source ID is populated
	var sourceID int
	if t.TaskArtifactID != nil {
		sourceID = *t.TaskArtifactID
	} else if t.TaskID != nil {
		sourceID = *t.TaskID
	} else if t.CallbackID != nil {
		sourceID = *t.CallbackID
	} else if t.FilemetaID != nil {
		sourceID = *t.FilemetaID
	} else if t.PayloadID != nil {
		sourceID = *t.PayloadID
	} else if t.MythictreeID != nil {
		sourceID = *t.MythictreeID
	} else if t.KeylogID != nil {
		sourceID = *t.KeylogID
	} else if t.CredentialID != nil {
		sourceID = *t.CredentialID
	} else if t.ResponseID != nil {
		sourceID = *t.ResponseID
	}

	return &types.Tag{
		ID:          t.ID,
		TagTypeID:   t.TagTypeID,
		SourceType:  t.SourceType,
		SourceID:    sourceID,
		OperationID: t.OperationID,
	}, nil
}

// GetTags retrieves all tags for a specific object.
func (c *Client) GetTags(ctx context.Context, sourceType string, sourceID int) ([]*types.Tag, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if sourceType == "" || sourceID == 0 {
		return nil, WrapError("GetTags", ErrInvalidInput, "source type and source ID are required")
	}

	operationID, err := c.resolveOperationFor(ctx, "GetTags", 0)
	if err != nil {
		return nil, err
	}
	// Task/callback IDs here are internal IDs resolved by callers; confirm the
	// source object belongs to the pinned/current operation.
	if err := c.verifyTagSourceOwnership(ctx, "GetTags", sourceType, sourceID, operationID, false); err != nil {
		return nil, err
	}

	// Build where clause based on source type
	var whereField string
	switch sourceType {
	case types.TagSourceArtifact:
		whereField = "taskartifact_id"
	case types.TagSourceTask:
		whereField = "task_id"
	case types.TagSourceCallback:
		whereField = "callback_id"
	case types.TagSourceFile:
		whereField = "filemeta_id"
	case types.TagSourcePayload:
		whereField = "payload_id"
	case types.TagSourceProcess:
		whereField = "mythictree_id"
	case types.TagSourceKeylog:
		whereField = "keylog_id"
	case "credential":
		whereField = "credential_id"
	case "response":
		whereField = "response_id"
	default:
		return nil, WrapError("GetTags", ErrInvalidInput, "unsupported source type: "+sourceType)
	}

	// Query all tags with this source type and then filter by ID in code
	var query struct {
		Tag []struct {
			ID             int    `graphql:"id"`
			TagTypeID      int    `graphql:"tagtype_id"`
			SourceType     string `graphql:"source"`
			OperationID    int    `graphql:"operation_id"`
			TaskArtifactID *int   `graphql:"taskartifact_id"`
			TaskID         *int   `graphql:"task_id"`
			CallbackID     *int   `graphql:"callback_id"`
			FilemetaID     *int   `graphql:"filemeta_id"`
			PayloadID      *int   `graphql:"payload_id"`
			MythictreeID   *int   `graphql:"mythictree_id"`
			KeylogID       *int   `graphql:"keylog_id"`
			CredentialID   *int   `graphql:"credential_id"`
			ResponseID     *int   `graphql:"response_id"`
		} `graphql:"tag(where: {source: {_eq: $source}, operation_id: {_eq: $operation_id}}, order_by: {id: desc})"`
	}

	variables := map[string]interface{}{
		"source":       sourceType,
		"operation_id": operationID,
	}

	err = c.executeQuery(ctx, &query, variables)
	if err != nil {
		return nil, WrapError("GetTags", err, "failed to query tags")
	}

	// Filter tags by the appropriate ID field
	tags := make([]*types.Tag, 0)
	for _, t := range query.Tag {
		if !sameOperationRow(t.OperationID, operationID) {
			continue
		}
		var tagSourceID int
		switch whereField {
		case "taskartifact_id":
			if t.TaskArtifactID != nil {
				tagSourceID = *t.TaskArtifactID
			}
		case "task_id":
			if t.TaskID != nil {
				tagSourceID = *t.TaskID
			}
		case "callback_id":
			if t.CallbackID != nil {
				tagSourceID = *t.CallbackID
			}
		case "filemeta_id":
			if t.FilemetaID != nil {
				tagSourceID = *t.FilemetaID
			}
		case "payload_id":
			if t.PayloadID != nil {
				tagSourceID = *t.PayloadID
			}
		case "mythictree_id":
			if t.MythictreeID != nil {
				tagSourceID = *t.MythictreeID
			}
		case "keylog_id":
			if t.KeylogID != nil {
				tagSourceID = *t.KeylogID
			}
		case "credential_id":
			if t.CredentialID != nil {
				tagSourceID = *t.CredentialID
			}
		case "response_id":
			if t.ResponseID != nil {
				tagSourceID = *t.ResponseID
			}
		}

		// Only include tags that match the requested source ID
		if tagSourceID == sourceID {
			tags = append(tags, &types.Tag{
				ID:          t.ID,
				TagTypeID:   t.TagTypeID,
				SourceType:  t.SourceType,
				SourceID:    tagSourceID,
				OperationID: t.OperationID,
			})
		}
	}

	return tags, nil
}

// GetTagsByOperation retrieves all tags for a specific operation.
// A nonzero operationID must match the client's pinned/current operation.
func (c *Client) GetTagsByOperation(ctx context.Context, operationID int) ([]*types.Tag, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	operationID, err := c.resolveOperationFor(ctx, "GetTagsByOperation", operationID)
	if err != nil {
		return nil, err
	}

	var query struct {
		Tag []struct {
			ID             int    `graphql:"id"`
			TagTypeID      int    `graphql:"tagtype_id"`
			SourceType     string `graphql:"source"`
			OperationID    int    `graphql:"operation_id"`
			TaskArtifactID *int   `graphql:"taskartifact_id"`
			TaskID         *int   `graphql:"task_id"`
			CallbackID     *int   `graphql:"callback_id"`
			FilemetaID     *int   `graphql:"filemeta_id"`
			PayloadID      *int   `graphql:"payload_id"`
			MythictreeID   *int   `graphql:"mythictree_id"`
			KeylogID       *int   `graphql:"keylog_id"`
			CredentialID   *int   `graphql:"credential_id"`
			ResponseID     *int   `graphql:"response_id"`
		} `graphql:"tag(where: {operation_id: {_eq: $operation_id}}, order_by: {id: desc})"`
	}

	variables := map[string]interface{}{
		"operation_id": operationID,
	}

	err = c.executeQuery(ctx, &query, variables)
	if err != nil {
		return nil, WrapError("GetTagsByOperation", err, "failed to query tags")
	}

	tags := make([]*types.Tag, 0, len(query.Tag))
	for _, t := range query.Tag {
		if !sameOperationRow(t.OperationID, operationID) {
			continue
		}
		// Determine which source ID is populated
		var sourceID int
		if t.TaskArtifactID != nil {
			sourceID = *t.TaskArtifactID
		} else if t.TaskID != nil {
			sourceID = *t.TaskID
		} else if t.CallbackID != nil {
			sourceID = *t.CallbackID
		} else if t.FilemetaID != nil {
			sourceID = *t.FilemetaID
		} else if t.PayloadID != nil {
			sourceID = *t.PayloadID
		} else if t.MythictreeID != nil {
			sourceID = *t.MythictreeID
		} else if t.KeylogID != nil {
			sourceID = *t.KeylogID
		} else if t.CredentialID != nil {
			sourceID = *t.CredentialID
		} else if t.ResponseID != nil {
			sourceID = *t.ResponseID
		}

		tags = append(tags, &types.Tag{
			ID:          t.ID,
			TagTypeID:   t.TagTypeID,
			SourceType:  t.SourceType,
			SourceID:    sourceID,
			OperationID: t.OperationID,
		})
	}

	return tags, nil
}

// DeleteTag removes a tag from an object.
func (c *Client) DeleteTag(ctx context.Context, tagID int) error {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return err
	}

	if tagID == 0 {
		return WrapError("DeleteTag", ErrInvalidInput, "tag ID is required")
	}

	operationID, err := c.resolveOperationFor(ctx, "DeleteTag", 0)
	if err != nil {
		return err
	}
	// Ownership check: tag must belong to the pinned/current operation.
	if _, err := c.GetTagByID(ctx, tagID); err != nil {
		return WrapError("DeleteTag", err, "failed to verify tag operation")
	}

	var mutation struct {
		DeleteTag struct {
			Affected int `graphql:"affected_rows"`
		} `graphql:"delete_tag(where: {id: {_eq: $tag_id}, operation_id: {_eq: $operation_id}})"`
	}

	variables := map[string]interface{}{
		"tag_id":       tagID,
		"operation_id": operationID,
	}

	err = c.executeMutation(ctx, &mutation, variables)
	if err != nil {
		return WrapError("DeleteTag", err, "failed to delete tag")
	}

	if mutation.DeleteTag.Affected == 0 {
		return WrapError("DeleteTag", ErrNotFound, "tag not found")
	}

	return nil
}
