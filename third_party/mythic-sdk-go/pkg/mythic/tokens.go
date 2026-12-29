package mythic

import (
	"context"
	"fmt"
	"time"

	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
)

// GetTokens retrieves all tokens (non-deleted) for the current operation.
func (c *Client) GetTokens(ctx context.Context) ([]*types.Token, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	operationID, err := c.resolveOperationFor(ctx, "GetTokens", 0)
	if err != nil {
		return nil, err
	}

	return c.GetTokensByOperation(ctx, operationID)
}

// GetTokensByOperation retrieves all tokens for a specific operation.
// A nonzero operationID must match the client's pinned/current operation.
func (c *Client) GetTokensByOperation(ctx context.Context, operationID int) ([]*types.Token, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	operationID, err := c.resolveOperationFor(ctx, "GetTokensByOperation", operationID)
	if err != nil {
		return nil, err
	}

	var query struct {
		Token []struct {
			ID         int    `graphql:"id"`
			TokenID    string `graphql:"token_id"`
			User       string `graphql:"user"`
			Groups     string `graphql:"groups"`
			Privileges string `graphql:"privileges"`
			ThreadID   int    `graphql:"thread_id"`
			ProcessID  int    `graphql:"process_id"`
			SessionID  int    `graphql:"session_id"`
			LogonSID   string `graphql:"logon_sid"`
			// IntegrityLevelInt field removed - not available in Mythic v3.4.20 schema
			Restricted         bool      `graphql:"restricted"`
			DefaultDACL        string    `graphql:"default_dacl"`
			Handle             string    `graphql:"handle"`
			Capabilities       string    `graphql:"capabilities"`
			AppContainerSID    string    `graphql:"app_container_sid"`
			AppContainerNumber int       `graphql:"app_container_number"`
			TaskID             *int      `graphql:"task_id"`
			OperationID        int       `graphql:"operation_id"`
			Timestamp          time.Time `graphql:"timestamp"`
			Host               string    `graphql:"host"`
			Deleted            bool      `graphql:"deleted"`
		} `graphql:"token(where: {operation_id: {_eq: $operation_id}, deleted: {_eq: false}}, order_by: {timestamp: desc})"`
	}

	variables := map[string]interface{}{
		"operation_id": operationID,
	}

	err = c.executeQuery(ctx, &query, variables)
	if err != nil {
		return nil, WrapError("GetTokensByOperation", err, "failed to query tokens")
	}

	tokens := make([]*types.Token, len(query.Token))
	for i, t := range query.Token {
		tokens[i] = &types.Token{
			ID:              t.ID,
			TokenID:         t.TokenID,
			User:            t.User,
			Groups:          t.Groups,
			Privileges:      t.Privileges,
			ThreadID:        t.ThreadID,
			ProcessID:       t.ProcessID,
			SessionID:       t.SessionID,
			LogonSID:        t.LogonSID,
			IntegrityLevel:  0, // IntegrityLevelInt field not available in Mythic v3.4.20 schema
			Restricted:      t.Restricted,
			DefaultDACL:     t.DefaultDACL,
			Handle:          t.Handle,
			Capabilities:    t.Capabilities,
			AppContainerSID: t.AppContainerSID,
			AppContainerNum: t.AppContainerNumber,
			TaskID:          t.TaskID,
			OperationID:     t.OperationID,
			Timestamp:       t.Timestamp,
			Host:            t.Host,
			Deleted:         t.Deleted,
		}
	}

	return tokens, nil
}

// GetTokenByID retrieves a specific token by ID.
func (c *Client) GetTokenByID(ctx context.Context, tokenID int) (*types.Token, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if tokenID == 0 {
		return nil, WrapError("GetTokenByID", ErrInvalidInput, "token ID is required")
	}

	operationID, err := c.resolveOperationFor(ctx, "GetTokenByID", 0)
	if err != nil {
		return nil, err
	}

	var query struct {
		Token []struct {
			ID         int    `graphql:"id"`
			TokenID    string `graphql:"token_id"`
			User       string `graphql:"user"`
			Groups     string `graphql:"groups"`
			Privileges string `graphql:"privileges"`
			ThreadID   int    `graphql:"thread_id"`
			ProcessID  int    `graphql:"process_id"`
			SessionID  int    `graphql:"session_id"`
			LogonSID   string `graphql:"logon_sid"`
			// IntegrityLevelInt field removed - not available in Mythic v3.4.20 schema
			Restricted         bool      `graphql:"restricted"`
			DefaultDACL        string    `graphql:"default_dacl"`
			Handle             string    `graphql:"handle"`
			Capabilities       string    `graphql:"capabilities"`
			AppContainerSID    string    `graphql:"app_container_sid"`
			AppContainerNumber int       `graphql:"app_container_number"`
			TaskID             *int      `graphql:"task_id"`
			OperationID        int       `graphql:"operation_id"`
			Timestamp          time.Time `graphql:"timestamp"`
			Host               string    `graphql:"host"`
			Deleted            bool      `graphql:"deleted"`
		} `graphql:"token(where: {id: {_eq: $token_id}, operation_id: {_eq: $operation_id}}, limit: 1)"`
	}

	variables := map[string]interface{}{
		"token_id":     tokenID,
		"operation_id": operationID,
	}

	err = c.executeQuery(ctx, &query, variables)
	if err != nil {
		return nil, WrapError("GetTokenByID", err, "failed to query token")
	}

	if len(query.Token) == 0 {
		return nil, WrapError("GetTokenByID", ErrNotFound, "token not found")
	}

	t := query.Token[0]
	if err := rejectCrossOperationRow("GetTokenByID", t.OperationID, operationID, "token"); err != nil {
		return nil, err
	}
	return &types.Token{
		ID:              t.ID,
		TokenID:         t.TokenID,
		User:            t.User,
		Groups:          t.Groups,
		Privileges:      t.Privileges,
		ThreadID:        t.ThreadID,
		ProcessID:       t.ProcessID,
		SessionID:       t.SessionID,
		LogonSID:        t.LogonSID,
		IntegrityLevel:  0, // IntegrityLevelInt field not available in Mythic v3.4.20 schema
		Restricted:      t.Restricted,
		DefaultDACL:     t.DefaultDACL,
		Handle:          t.Handle,
		Capabilities:    t.Capabilities,
		AppContainerSID: t.AppContainerSID,
		AppContainerNum: t.AppContainerNumber,
		TaskID:          t.TaskID,
		OperationID:     t.OperationID,
		Timestamp:       t.Timestamp,
		Host:            t.Host,
		Deleted:         t.Deleted,
	}, nil
}

// GetCallbackTokens retrieves all callback tokens for the current operation.
func (c *Client) GetCallbackTokens(ctx context.Context) ([]*types.CallbackToken, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	operationID, err := c.resolveOperationFor(ctx, "GetCallbackTokens", 0)
	if err != nil {
		return nil, err
	}

	var query struct {
		CallbackToken []struct {
			ID         int `graphql:"id"`
			CallbackID int `graphql:"callback_id"`
			TokenID    int `graphql:"token_id"`
			Callback   struct {
				OperationID int `graphql:"operation_id"`
			} `graphql:"callback"`
			// Timestamp field removed - not available in Mythic v3.4.20 callbacktoken schema
		} `graphql:"callbacktoken(where: {callback: {operation_id: {_eq: $operation_id}}}, order_by: {id: desc})"`
	}

	variables := map[string]interface{}{
		"operation_id": operationID,
	}

	err = c.executeQuery(ctx, &query, variables)
	if err != nil {
		return nil, WrapError("GetCallbackTokens", err, "failed to query callback tokens")
	}

	callbackTokens := make([]*types.CallbackToken, 0, len(query.CallbackToken))
	for _, ct := range query.CallbackToken {
		if !sameOperationRow(ct.Callback.OperationID, operationID) {
			continue
		}
		callbackTokens = append(callbackTokens, &types.CallbackToken{
			ID:          ct.ID,
			CallbackID:  ct.CallbackID,
			TokenID:     ct.TokenID,
			OperationID: ct.Callback.OperationID,
			Timestamp:   time.Time{}, // Timestamp field not available in Mythic v3.4.20 schema
		})
	}

	return callbackTokens, nil
}

// GetCallbackTokensByCallback retrieves all tokens associated with a specific callback.
func (c *Client) GetCallbackTokensByCallback(ctx context.Context, callbackID int) ([]*types.CallbackToken, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if callbackID == 0 {
		return nil, WrapError("GetCallbackTokensByCallback", ErrInvalidInput, "callback ID is required")
	}

	operationID, err := c.resolveOperationFor(ctx, "GetCallbackTokensByCallback", 0)
	if err != nil {
		return nil, err
	}

	// Ensure the callback belongs to the pinned/current operation before
	// reading its token associations.
	if err := c.verifyCallbackOperation(ctx, "GetCallbackTokensByCallback", callbackID, operationID); err != nil {
		return nil, err
	}

	var query struct {
		CallbackToken []struct {
			ID         int `graphql:"id"`
			CallbackID int `graphql:"callback_id"`
			TokenID    int `graphql:"token_id"`
			Callback   struct {
				OperationID int `graphql:"operation_id"`
			} `graphql:"callback"`
			// Timestamp field removed - not available in Mythic v3.4.20 callbacktoken schema
		} `graphql:"callbacktoken(where: {callback_id: {_eq: $callback_id}, callback: {operation_id: {_eq: $operation_id}}}, order_by: {id: desc})"`
	}

	variables := map[string]interface{}{
		"callback_id":  callbackID,
		"operation_id": operationID,
	}

	err = c.executeQuery(ctx, &query, variables)
	if err != nil {
		return nil, WrapError("GetCallbackTokensByCallback", err, "failed to query callback tokens")
	}

	callbackTokens := make([]*types.CallbackToken, 0, len(query.CallbackToken))
	for _, ct := range query.CallbackToken {
		if !sameOperationRow(ct.Callback.OperationID, operationID) {
			continue
		}
		callbackTokens = append(callbackTokens, &types.CallbackToken{
			ID:          ct.ID,
			CallbackID:  ct.CallbackID,
			TokenID:     ct.TokenID,
			OperationID: ct.Callback.OperationID,
			Timestamp:   time.Time{}, // Timestamp field not available in Mythic v3.4.20 schema
		})
	}

	return callbackTokens, nil
}

// GetAPITokens retrieves all API tokens for the current operation.
func (c *Client) GetAPITokens(ctx context.Context) ([]*types.APIToken, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	operationID, err := c.resolveOperationFor(ctx, "GetAPITokens", 0)
	if err != nil {
		return nil, err
	}

	var query struct {
		APITokens []struct {
			ID           int    `graphql:"id"`
			TokenValue   string `graphql:"token_value"`
			TokenType    string `graphql:"token_type"`
			Active       bool   `graphql:"active"`
			CreationTime string `graphql:"creation_time"`
			OperatorID   int    `graphql:"operator_id"`
			OperationID  *int   `graphql:"operation_id"`
			Name         string `graphql:"name"`
			Deleted      bool   `graphql:"deleted"`
		} `graphql:"apitokens(where: {operation_id: {_eq: $operation_id}, deleted: {_eq: false}}, order_by: {creation_time: desc})"`
	}

	variables := map[string]interface{}{
		"operation_id": operationID,
	}

	err = c.executeQuery(ctx, &query, variables)
	if err != nil {
		return nil, WrapError("GetAPITokens", err, "failed to query API tokens")
	}

	apiTokens := make([]*types.APIToken, 0, len(query.APITokens))
	for _, at := range query.APITokens {
		if at.OperationID == nil || *at.OperationID != operationID {
			continue
		}
		creationTime, err := parseTime(at.CreationTime)
		if err != nil {
			return nil, WrapError("GetAPITokens", err,
				fmt.Sprintf("failed to parse creation_time for API token %d", at.ID))
		}
		apiTokens = append(apiTokens, &types.APIToken{
			ID:           at.ID,
			TokenValue:   at.TokenValue,
			TokenType:    at.TokenType,
			Active:       at.Active,
			CreationTime: creationTime,
			OperatorID:   at.OperatorID,
			OperationID:  at.OperationID,
			Name:         at.Name,
			Deleted:      at.Deleted,
		})
	}

	return apiTokens, nil
}

// DeleteAPIToken marks an API token as deleted after verifying the token
// belongs to the client's pinned/current operation.
func (c *Client) DeleteAPIToken(ctx context.Context, tokenID int) error {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return err
	}

	if tokenID == 0 {
		return WrapError("DeleteAPIToken", ErrInvalidInput, "token ID is required")
	}

	operationID, err := c.resolveOperationFor(ctx, "DeleteAPIToken", 0)
	if err != nil {
		return err
	}

	// Ownership check: the token must exist in the pinned/current operation.
	// This prevents an operator from revoking a token belonging to another
	// operation via a raw token ID.
	var ownership struct {
		APITokens []struct {
			ID          int  `graphql:"id"`
			OperationID *int `graphql:"operation_id"`
		} `graphql:"apitokens(where: {id: {_eq: $token_id}, operation_id: {_eq: $operation_id}}, limit: 1)"`
	}
	if err := c.executeQuery(ctx, &ownership, map[string]interface{}{
		"token_id":     tokenID,
		"operation_id": operationID,
	}); err != nil {
		return WrapError("DeleteAPIToken", err, "failed to verify API token ownership")
	}
	if len(ownership.APITokens) == 0 {
		return WrapError("DeleteAPIToken", ErrNotFound,
			fmt.Sprintf("API token %d not found in the current operation", tokenID))
	}
	row := ownership.APITokens[0]
	if row.OperationID == nil || *row.OperationID != operationID {
		rowOp := 0
		if row.OperationID != nil {
			rowOp = *row.OperationID
		}
		return WrapError("DeleteAPIToken", ErrPermissionDenied,
			fmt.Sprintf("API token %d belongs to operation %d, not the current operation %d", tokenID, rowOp, operationID))
	}

	var mutation struct {
		DeleteAPIToken struct {
			Status string `graphql:"status"`
			Error  string `graphql:"error"`
		} `graphql:"deleteAPIToken(apitokens_id: $token_id)"`
	}

	variables := map[string]interface{}{
		"token_id": tokenID,
	}

	err = c.executeMutation(ctx, &mutation, variables)
	if err != nil {
		return WrapError("DeleteAPIToken", err, "failed to delete API token")
	}

	if mutation.DeleteAPIToken.Status != "success" {
		return WrapError("DeleteAPIToken", ErrOperationFailed, mutation.DeleteAPIToken.Error)
	}

	return nil
}
