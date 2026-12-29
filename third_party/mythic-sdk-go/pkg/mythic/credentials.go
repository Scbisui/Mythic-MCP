package mythic

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
)

// parseTimestamp parses Mythic's timestamp format (RFC3339 without timezone)
func parseCredentialTimestamp(ts string) (time.Time, error) {
	// Try multiple formats that Mythic might use
	formats := []string{
		"2006-01-02T15:04:05.999999", // Microseconds, no timezone
		"2006-01-02T15:04:05",        // No fractional seconds
		time.RFC3339,                 // With timezone
		time.RFC3339Nano,             // With nanoseconds and timezone
	}

	var lastErr error
	for _, format := range formats {
		t, err := time.Parse(format, ts)
		if err == nil {
			return t, nil
		}
		lastErr = err
	}

	return time.Time{}, lastErr
}

// GetCredentials retrieves all credentials for the current operation.
func (c *Client) GetCredentials(ctx context.Context) ([]*types.Credential, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	operationID, err := c.resolveOperationFor(ctx, "GetCredentials", 0)
	if err != nil {
		return nil, err
	}

	var query struct {
		Credential []struct {
			ID          int             `graphql:"id"`
			Type        string          `graphql:"type"`
			Account     string          `graphql:"account"`
			Realm       string          `graphql:"realm"`
			Credential  string          `graphql:"credential_text"`
			Comment     string          `graphql:"comment"`
			OperationID int             `graphql:"operation_id"`
			OperatorID  int             `graphql:"operator_id"`
			TaskID      *int            `graphql:"task_id"`
			Timestamp   string          `graphql:"timestamp"`
			Deleted     bool            `graphql:"deleted"`
			Metadata    json.RawMessage `graphql:"metadata"`
		} `graphql:"credential(where: {operation_id: {_eq: $operation_id}, deleted: {_eq: false}}, order_by: {timestamp: desc})"`
	}

	variables := map[string]interface{}{
		"operation_id": operationID,
	}

	err = c.executeQuery(ctx, &query, variables)
	if err != nil {
		return nil, WrapError("GetCredentials", err, "failed to query credentials")
	}

	credentials := make([]*types.Credential, 0, len(query.Credential))
	for _, cred := range query.Credential {
		if !sameOperationRow(cred.OperationID, operationID) {
			continue
		}
		timestamp, err := parseCredentialTimestamp(cred.Timestamp)
		if err != nil {
			return nil, WrapError("GetCredentials", err, "failed to parse credential timestamp")
		}

		credentials = append(credentials, &types.Credential{
			ID:          cred.ID,
			Type:        cred.Type,
			Account:     cred.Account,
			Realm:       cred.Realm,
			Credential:  cred.Credential,
			Comment:     cred.Comment,
			OperationID: cred.OperationID,
			OperatorID:  cred.OperatorID,
			TaskID:      cred.TaskID,
			Timestamp:   timestamp,
			Deleted:     cred.Deleted,
			Metadata:    jsonbToString(cred.Metadata),
		})
	}

	return credentials, nil
}

// GetCredentialByID retrieves a specific credential by ID within the current
// operation.
func (c *Client) GetCredentialByID(ctx context.Context, credentialID int) (*types.Credential, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if credentialID == 0 {
		return nil, WrapError("GetCredentialByID", ErrInvalidInput, "credential ID is required")
	}

	operationID, err := c.resolveOperationFor(ctx, "GetCredentialByID", 0)
	if err != nil {
		return nil, err
	}

	var query struct {
		Credential []struct {
			ID          int             `graphql:"id"`
			Type        string          `graphql:"type"`
			Account     string          `graphql:"account"`
			Realm       string          `graphql:"realm"`
			Credential  string          `graphql:"credential_text"`
			Comment     string          `graphql:"comment"`
			OperationID int             `graphql:"operation_id"`
			OperatorID  int             `graphql:"operator_id"`
			TaskID      *int            `graphql:"task_id"`
			Timestamp   string          `graphql:"timestamp"`
			Deleted     bool            `graphql:"deleted"`
			Metadata    json.RawMessage `graphql:"metadata"`
		} `graphql:"credential(where: {id: {_eq: $id}, operation_id: {_eq: $operation_id}}, limit: 1)"`
	}

	variables := map[string]interface{}{
		"id":           credentialID,
		"operation_id": operationID,
	}

	err = c.executeQuery(ctx, &query, variables)
	if err != nil {
		return nil, WrapError("GetCredentialByID", err, "failed to query credential")
	}

	if len(query.Credential) == 0 {
		return nil, WrapError("GetCredentialByID", ErrNotFound, "credential not found")
	}

	cred := query.Credential[0]
	if err := rejectCrossOperationRow("GetCredentialByID", cred.OperationID, operationID, "credential"); err != nil {
		return nil, err
	}
	timestamp, err := parseCredentialTimestamp(cred.Timestamp)
	if err != nil {
		return nil, WrapError("GetCredentialByID", err, "failed to parse credential timestamp")
	}

	return &types.Credential{
		ID:          cred.ID,
		Type:        cred.Type,
		Account:     cred.Account,
		Realm:       cred.Realm,
		Credential:  cred.Credential,
		Comment:     cred.Comment,
		OperationID: cred.OperationID,
		OperatorID:  cred.OperatorID,
		TaskID:      cred.TaskID,
		Timestamp:   timestamp,
		Deleted:     cred.Deleted,
		Metadata:    jsonbToString(cred.Metadata),
	}, nil
}

// GetCredentialsByOperation retrieves credentials for a specific operation.
// A nonzero operationID must match the client's pinned/current operation.
func (c *Client) GetCredentialsByOperation(ctx context.Context, operationID int) ([]*types.Credential, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	operationID, err := c.resolveOperationFor(ctx, "GetCredentialsByOperation", operationID)
	if err != nil {
		return nil, err
	}

	var query struct {
		Credential []struct {
			ID          int             `graphql:"id"`
			Type        string          `graphql:"type"`
			Account     string          `graphql:"account"`
			Realm       string          `graphql:"realm"`
			Credential  string          `graphql:"credential_text"`
			Comment     string          `graphql:"comment"`
			OperationID int             `graphql:"operation_id"`
			OperatorID  int             `graphql:"operator_id"`
			TaskID      *int            `graphql:"task_id"`
			Timestamp   string          `graphql:"timestamp"`
			Deleted     bool            `graphql:"deleted"`
			Metadata    json.RawMessage `graphql:"metadata"`
		} `graphql:"credential(where: {operation_id: {_eq: $operation_id}, deleted: {_eq: false}}, order_by: {timestamp: desc})"`
	}

	variables := map[string]interface{}{
		"operation_id": operationID,
	}

	err = c.executeQuery(ctx, &query, variables)
	if err != nil {
		return nil, WrapError("GetCredentialsByOperation", err, "failed to query credentials")
	}

	credentials := make([]*types.Credential, 0, len(query.Credential))
	for _, cred := range query.Credential {
		if !sameOperationRow(cred.OperationID, operationID) {
			continue
		}
		timestamp, err := parseCredentialTimestamp(cred.Timestamp)
		if err != nil {
			return nil, WrapError("GetCredentialsByOperation", err, "failed to parse credential timestamp")
		}

		credentials = append(credentials, &types.Credential{
			ID:          cred.ID,
			Type:        cred.Type,
			Account:     cred.Account,
			Realm:       cred.Realm,
			Credential:  cred.Credential,
			Comment:     cred.Comment,
			OperationID: cred.OperationID,
			OperatorID:  cred.OperatorID,
			TaskID:      cred.TaskID,
			Timestamp:   timestamp,
			Deleted:     cred.Deleted,
			Metadata:    jsonbToString(cred.Metadata),
		})
	}

	return credentials, nil
}

// CreateCredential creates a new credential entry.
func (c *Client) CreateCredential(ctx context.Context, req *types.CreateCredentialRequest) (*types.Credential, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if req == nil {
		return nil, WrapError("CreateCredential", ErrInvalidInput, "request is required")
	}

	if req.Type == "" {
		return nil, WrapError("CreateCredential", ErrInvalidInput, "credential type is required")
	}

	if req.Account == "" {
		return nil, WrapError("CreateCredential", ErrInvalidInput, "account is required")
	}

	if req.Credential == "" {
		return nil, WrapError("CreateCredential", ErrInvalidInput, "credential value is required")
	}

	// Creation is scoped to the pinned/current operation.
	operationID, err := c.resolveOperationFor(ctx, "CreateCredential", 0)
	if err != nil {
		return nil, err
	}

	var mutation struct {
		CreateCredential struct {
			Status string `graphql:"status"`
			Error  string `graphql:"error"`
			ID     int    `graphql:"id"`
		} `graphql:"createCredential(credential_type: $credential_type, account: $account, realm: $realm, credential: $credential, comment: $comment)"`
	}

	variables := map[string]interface{}{
		"credential_type": req.Type,
		"account":         req.Account,
		"realm":           req.Realm,
		"credential":      req.Credential,
		"comment":         req.Comment,
	}

	err = c.executeMutation(ctx, &mutation, variables)
	if err != nil {
		return nil, WrapError("CreateCredential", err, "failed to create credential")
	}

	if mutation.CreateCredential.Status != "success" {
		return nil, WrapError("CreateCredential", ErrOperationFailed, mutation.CreateCredential.Error)
	}

	// Return credential with the provided data
	credential := &types.Credential{
		ID:          mutation.CreateCredential.ID,
		Type:        req.Type,
		Account:     req.Account,
		Realm:       req.Realm,
		Credential:  req.Credential,
		Comment:     req.Comment,
		OperationID: operationID,
		Metadata:    req.Metadata,
	}

	return credential, nil
}

// UpdateCredential updates an existing credential.
// Supports updating: type, account, realm, credential (text), comment, deleted, metadata.
func (c *Client) UpdateCredential(ctx context.Context, req *types.UpdateCredentialRequest) (*types.Credential, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if req == nil {
		return nil, WrapError("UpdateCredential", ErrInvalidInput, "request is required")
	}

	if req.ID == 0 {
		return nil, WrapError("UpdateCredential", ErrInvalidInput, "credential ID is required")
	}

	// Check if there are any fields to update
	hasUpdates := req.Type != nil || req.Account != nil || req.Realm != nil ||
		req.Credential != nil || req.Comment != nil || req.Deleted != nil || req.Metadata != nil

	if !hasUpdates {
		return nil, WrapError("UpdateCredential", ErrInvalidInput, "no fields to update")
	}

	// Verify the target credential belongs to the pinned/current operation
	// before invoking the update action.
	if _, err := c.resolveOperationFor(ctx, "UpdateCredential", 0); err != nil {
		return nil, err
	}
	if _, err := c.GetCredentialByID(ctx, req.ID); err != nil {
		return nil, WrapError("UpdateCredential", err, "failed to verify credential operation")
	}

	// Mythic v4 exposes the credential table as select-only. Updates and
	// soft-deletes go through the updateCredential GraphQL action.
	input := map[string]interface{}{
		"credential_id": req.ID,
	}
	if req.Realm != nil {
		input["realm"] = *req.Realm
	}
	if req.Account != nil {
		input["account"] = *req.Account
	}
	if req.Credential != nil {
		input["credential"] = *req.Credential
	}
	if req.Comment != nil {
		input["comment"] = *req.Comment
	}
	if req.Type != nil {
		input["credential_type"] = *req.Type
	}
	if req.Deleted != nil {
		input["deleted"] = *req.Deleted
	}
	if req.Metadata != nil {
		// updateCredentialInput.metadata is jsonb; the public SDK request
		// carries a JSON string, so convert it to a JSON object value.
		metadata, err := parseJSONObjectString(*req.Metadata)
		if err != nil {
			return nil, WrapError("UpdateCredential", ErrInvalidInput, fmt.Sprintf("metadata must be a valid JSON object: %v", err))
		}
		input["metadata"] = metadata
	}

	query := `mutation UpdateCredential($input: updateCredentialInput!) {
		updateCredential(input: $input) {
			status
			error
			id
			realm
			account
			credential_text
			comment
			credential_type
			deleted
		}
	}`

	result, err := c.ExecuteRawGraphQL(ctx, query, map[string]interface{}{"input": input})
	if err != nil {
		return nil, WrapError("UpdateCredential", err, "failed to update credential")
	}

	data, ok := result["updateCredential"].(map[string]interface{})
	if !ok {
		return nil, WrapError("UpdateCredential", ErrInvalidResponse, "unexpected response format from updateCredential")
	}
	if rawString(data, "status") != "success" {
		return nil, WrapError("UpdateCredential", ErrOperationFailed, rawString(data, "error"))
	}

	// Fetch the complete Credential record (including operation_id, operator_id,
	// timestamp, and metadata stored as JSON text).
	return c.GetCredentialByID(ctx, req.ID)
}

// DeleteCredential marks a credential as deleted.
func (c *Client) DeleteCredential(ctx context.Context, id int) error {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return err
	}

	if id == 0 {
		return WrapError("DeleteCredential", ErrInvalidInput, "credential ID is required")
	}

	deleted := true
	req := &types.UpdateCredentialRequest{
		ID:      id,
		Deleted: &deleted,
	}

	_, err := c.UpdateCredential(ctx, req)
	if err != nil {
		return WrapError("DeleteCredential", err, "failed to delete credential")
	}

	return nil
}
