package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic"
	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
)

// registerAuthTools registers authentication-related MCP tools
func (s *Server) registerAuthTools() {
	// mythic_login - Authenticate with username/password
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "mythic_login",
		Description: "Authenticate with Mythic server using username and password. Disabled when the server is configured with MYTHIC_API_TOKEN (API token auth does not require login).",
	}, s.handleLogin)

	// mythic_logout - End session
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "mythic_logout",
		Description: "End the current username/password Mythic session and clear authentication. Not supported when the server is configured with MYTHIC_API_TOKEN.",
	}, s.handleLogout)

	// mythic_is_authenticated - Check auth status
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "mythic_is_authenticated",
		Description: "Validate the configured credentials/API token with Mythic (whoami) and report whether authentication succeeds and the server's pinned operation can be verified. Returns authenticated or not authenticated without exposing secrets.",
	}, s.handleIsAuthenticated)

	// mythic_get_current_user - Get current user info
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "mythic_get_current_user",
		Description: "Get information about the current authenticated user and the server's pinned operation. current_operation always reports the pinned operation, never a drifted upstream whoami value.",
	}, s.handleGetCurrentUser)

	// mythic_create_api_token - Generate API token
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name: "mythic_create_api_token",
		Description: "Create a new Mythic 4 API token bound to the server's pinned operation. Tokens are opaque (mtk_...) and shown only once at creation. " +
			"Specify least-privilege scopes (e.g. ['task.read','callback.read'] or wildcards like ['task.*'] or ['*']); " +
			"scopes default to ['*'] when omitted, and '*' or wildcard scopes grant broad access and should be used with care. " +
			"operation_id is optional; when provided it must match the pinned operation ID. " +
			"operator_id defaults to the authenticated user; specifying another operator requires the authenticated user to be an admin.",
	}, s.handleCreateAPIToken)

	// mythic_delete_api_token - Revoke API token
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "mythic_delete_api_token",
		Description: "Delete an existing API token after verifying it belongs to the server's pinned operation and is owned by the authenticated operator (admins may manage tokens owned by other operators within the same pinned operation). Tokens outside the pinned operation are rejected.",
	}, s.handleDeleteAPIToken)

	// mythic_refresh_token - Refresh access token
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "mythic_refresh_token",
		Description: "Refresh the current JWT access token to extend a username/password session. Not supported when the server is configured with MYTHIC_API_TOKEN.",
	}, s.handleRefreshToken)
}

// Tool handler types for MCP SDK
type loginArgs struct {
	Username string `json:"username" jsonschema:"Mythic username"`
	Password string `json:"password" jsonschema:"Mythic password"`
}

type logoutArgs struct{}

type isAuthenticatedArgs struct{}

type getCurrentUserArgs struct{}

type createAPITokenArgs struct {
	Scopes      []string `json:"scopes,omitempty" jsonschema:"API token scopes required by Mythic 4 (e.g. ['task.read','callback.read'], ['task.*'], or ['*']). Defaults to ['*'] when omitted; '*' and wildcard scopes grant broad access."`
	Name        string   `json:"name,omitempty" jsonschema:"Optional descriptive name for the token"`
	OperationID int      `json:"operation_id,omitempty" jsonschema:"Optional operation ID the token is scoped to. Must match the server's pinned operation ID; defaults to the pinned operation when omitted."`
	OperatorID  int      `json:"operator_id,omitempty" jsonschema:"Optional bot/operator ID that owns the token. Defaults to the authenticated user; another operator requires an admin authenticated user."`
	TokenType   *string  `json:"token_type,omitempty" jsonschema:"Deprecated: ignored on Mythic 4. API token type is determined by the server."`
}

type deleteAPITokenArgs struct {
	TokenID int `json:"token_id" jsonschema:"ID of the token to delete"`
}

type refreshTokenArgs struct{}

// handleLogin authenticates with Mythic using username/password
func (s *Server) handleLogin(ctx context.Context, req *mcp.CallToolRequest, args loginArgs) (*mcp.CallToolResult, any, error) {
	if s.tokenAuthMode {
		return nil, nil, fmt.Errorf(
			"API token authentication is configured (MYTHIC_API_TOKEN); mythic_login is disabled and not needed. Remove MYTHIC_API_TOKEN to authenticate with username and password",
		)
	}

	// Serialize the whole login/credential-replacement flow with the operation
	// guard so no concurrent data call can observe half-updated auth state.
	s.operationMu.Lock()
	defer s.operationMu.Unlock()

	// Update the SDK client with the user-supplied credentials so we
	// authenticate as the requested user instead of reusing whatever
	// credentials were provided at startup.
	s.loggedOut = false
	s.authBlockedErr = nil
	s.clearPinnedOperationLocked()
	s.mythicClient.SetCredentials(args.Username, args.Password)

	if err := s.mythicClient.Login(ctx); err != nil {
		// Failed login must not leave usable credentials behind for a silent
		// retry; the caller must explicitly call mythic_login again.
		s.mythicClient.Logout()
		s.authBlockedErr = err
		return nil, nil, translateError(err)
	}

	// Resolve and pin the authenticated user's operation immediately so a
	// mismatched MYTHIC_EXPECTED_OPERATION is reported at login time.
	if err := s.ensureOperationContextLocked(ctx); err != nil {
		// ensureOperationContextLocked clears credentials/pinned state and
		// records the fatal error for auth/operation failures.
		if s.authBlockedErr == nil {
			s.clearPinnedOperationLocked()
			s.mythicClient.Logout()
			s.authBlockedErr = err
		}
		return nil, nil, translateError(err)
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{
				Text: "Successfully authenticated with Mythic server as " + args.Username,
			},
		},
	}, nil, nil
}

// handleLogout ends the current Mythic session
func (s *Server) handleLogout(ctx context.Context, req *mcp.CallToolRequest, args logoutArgs) (*mcp.CallToolResult, any, error) {
	if s.tokenAuthMode {
		return nil, nil, fmt.Errorf(
			"API token authentication is configured (MYTHIC_API_TOKEN); API-token sessions cannot be logged out. Restart the server without MYTHIC_API_TOKEN to change authentication",
		)
	}

	// Atomically mark logged out, clear the pinned operation, and clear all SDK
	// credentials under operationMu so no concurrent guard check can re-pin or
	// silently re-authenticate with the old username/password.
	s.operationMu.Lock()
	s.loggedOut = true
	s.authBlockedErr = nil
	s.clearPinnedOperationLocked()
	s.mythicClient.Logout()
	s.operationMu.Unlock()

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{
				Text: "Successfully logged out from Mythic server",
			},
		},
	}, nil, nil
}

// handleIsAuthenticated validates credentials/token with Mythic and reports
// whether the pinned operation can be resolved. It never returns errors or
// secrets; invalid tokens/credentials and operation mismatches report
// authenticated=false. Callers in username/password mode must first have an
// active session (via mythic_login or a prior data tool call); calling this
// tool never triggers an implicit login after logout.
func (s *Server) handleIsAuthenticated(ctx context.Context, req *mcp.CallToolRequest, args isAuthenticatedArgs) (*mcp.CallToolResult, any, error) {
	isAuth := false

	s.operationMu.Lock()
	if !s.loggedOut && s.authBlockedErr == nil && s.mythicClient.IsAuthenticated() {
		if s.pinnedOperationID > 0 {
			// Pinned fast path is not enough: perform a fresh whoami check so a
			// revoked/expired token reports not authenticated, then restore the
			// pinned operation unconditionally.
			pinnedID := s.pinnedOperationID
			me, err := s.mythicClient.GetMe(ctx)
			s.mythicClient.SetCurrentOperation(pinnedID)
			if err == nil && me != nil && me.CurrentOperation != nil &&
				me.CurrentOperation.ID == pinnedID &&
				(s.expectedOperation == "" || me.CurrentOperation.Name == s.expectedOperation) {
				isAuth = true
			}
		} else if err := s.ensureOperationContextLocked(ctx); err == nil {
			isAuth = true
		}
	}
	s.operationMu.Unlock()

	status := "not authenticated"
	if isAuth {
		status = "authenticated"
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{
				Text: status,
			},
		},
	}, map[string]interface{}{
		"authenticated": isAuth,
	}, nil
}

// handleGetCurrentUser retrieves current user information, always reporting
// the server's pinned operation rather than a drifted whoami response.
func (s *Server) handleGetCurrentUser(ctx context.Context, req *mcp.CallToolRequest, args getCurrentUserArgs) (*mcp.CallToolResult, any, error) {
	operator, err := s.fetchPinnedCurrentUser(ctx)
	if err != nil {
		return nil, nil, translateError(err)
	}

	// Marshal operator to JSON for display
	data, err := json.MarshalIndent(operator, "", "  ")
	if err != nil {
		return nil, nil, err
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{
				Text: string(data),
			},
		},
	}, operator, nil
}

// handleCreateAPIToken creates a new API token
func (s *Server) handleCreateAPIToken(ctx context.Context, req *mcp.CallToolRequest, args createAPITokenArgs) (*mcp.CallToolResult, any, error) {
	operationID, err := s.requireOperationID(ctx, args.OperationID)
	if err != nil {
		return nil, nil, translateError(err)
	}
	if args.OperatorID < 0 {
		return nil, nil, fmt.Errorf("invalid input: operator_id must be positive")
	}

	pinnedUserID, isAdmin := s.pinnedUserIdentity()
	operatorID := args.OperatorID
	if operatorID == 0 {
		operatorID = pinnedUserID
	} else if operatorID != pinnedUserID && !isAdmin {
		return nil, nil, fmt.Errorf(
			"permission denied: operator_id %d does not match the authenticated operator ID %d; creating tokens for another operator requires an admin user",
			operatorID, pinnedUserID,
		)
	}

	scopes := args.Scopes
	if len(scopes) == 0 {
		scopes = []string{"*"}
	}

	created, err := s.mythicClient.CreateAPITokenWithOptions(ctx, &mythic.CreateAPITokenOptions{
		OperationID: operationID,
		OperatorID:  operatorID,
		Name:        args.Name,
		Scopes:      scopes,
	})
	if err != nil {
		return nil, nil, translateError(err)
	}
	if created.OperationID != operationID {
		return nil, nil, fmt.Errorf(
			"permission denied: Mythic created API token %d in operation %d, not the server's pinned operation %d",
			created.ID, created.OperationID, operationID,
		)
	}
	if created.OperatorID > 0 && created.OperatorID != operatorID {
		return nil, nil, fmt.Errorf(
			"permission denied: Mythic created API token %d for operator %d, not expected operator %d",
			created.ID, created.OperatorID, operatorID,
		)
	}

	scopesText := strings.Join(created.Scopes, ", ")
	if scopesText == "" {
		scopesText = strings.Join(scopes, ", ")
	}
	text := fmt.Sprintf("API token created successfully (ID: %d).\n\n"+
		"Token value (shown only once — save it now):\n\n%s\n\nScopes: %s\nOperation ID: %d\nOperator ID: %d",
		created.ID, created.TokenValue, scopesText, created.OperationID, created.OperatorID)
	if created.Name != "" {
		text += "\nName: " + created.Name
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{
				Text: text,
			},
		},
	}, map[string]interface{}{
		"token_id":     created.ID,
		"token_value":  created.TokenValue,
		"name":         created.Name,
		"operation_id": created.OperationID,
		"operator_id":  created.OperatorID,
		"scopes":       created.Scopes,
	}, nil
}

// handleDeleteAPIToken deletes an API token after verifying its operation and
// owner match the server's pinned identity.
func (s *Server) handleDeleteAPIToken(ctx context.Context, req *mcp.CallToolRequest, args deleteAPITokenArgs) (*mcp.CallToolResult, any, error) {
	if args.TokenID <= 0 {
		return nil, nil, fmt.Errorf("invalid input: token_id must be positive")
	}
	operationID, err := s.requireOperationID(ctx, 0)
	if err != nil {
		return nil, nil, translateError(err)
	}
	pinnedUserID, isAdmin := s.pinnedUserIdentity()

	tokens, err := s.mythicClient.GetAPITokens(ctx)
	if err != nil {
		return nil, nil, translateError(err)
	}
	var target *types.APIToken
	for _, token := range tokens {
		if token != nil && token.ID == args.TokenID {
			target = token
			break
		}
	}
	if target == nil {
		return nil, nil, fmt.Errorf(
			"permission denied: API token %d was not found in the server's pinned operation %d; refusing to delete a token outside the pinned operation",
			args.TokenID, operationID,
		)
	}
	if target.OperationID == nil || *target.OperationID != operationID {
		tokenOpID := 0
		if target.OperationID != nil {
			tokenOpID = *target.OperationID
		}
		return nil, nil, fmt.Errorf(
			"permission denied: API token %d belongs to operation %d, not the server's pinned operation %d",
			args.TokenID, tokenOpID, operationID,
		)
	}
	if target.OperatorID != pinnedUserID && !isAdmin {
		return nil, nil, fmt.Errorf(
			"permission denied: API token %d belongs to operator %d, not the authenticated operator %d; deleting another operator's token requires an admin user",
			args.TokenID, target.OperatorID, pinnedUserID,
		)
	}

	if err := s.mythicClient.DeleteAPIToken(ctx, args.TokenID); err != nil {
		return nil, nil, translateError(err)
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{
				Text: "Successfully deleted API token",
			},
		},
	}, map[string]interface{}{
		"success": true,
	}, nil
}

// handleRefreshToken refreshes the current access token. The whole flow is
// serialized with operationMu so no concurrent data call can observe a token
// bound to a different operation than the server's pinned operation.
func (s *Server) handleRefreshToken(ctx context.Context, req *mcp.CallToolRequest, args refreshTokenArgs) (*mcp.CallToolResult, any, error) {
	if s.tokenAuthMode {
		return nil, nil, fmt.Errorf(
			"API token authentication is configured (MYTHIC_API_TOKEN); access token refresh is not supported for API tokens. Rotate the token in Mythic and restart the server",
		)
	}

	s.operationMu.Lock()
	defer s.operationMu.Unlock()

	if s.loggedOut {
		return nil, nil, translateError(mythic.ErrNotAuthenticated)
	}
	if s.authBlockedErr != nil {
		return nil, nil, translateError(s.authBlockedErr)
	}
	if err := s.ensureOperationContextLocked(ctx); err != nil {
		return nil, nil, translateError(err)
	}

	if err := s.mythicClient.RefreshAccessToken(ctx); err != nil {
		// A rejected refresh (including an operation mismatch) must not leave
		// usable old credentials for a silent retry.
		if errors.Is(err, mythic.ErrPermissionDenied) ||
			errors.Is(err, mythic.ErrAuthenticationFailed) ||
			errors.Is(err, mythic.ErrNotAuthenticated) {
			s.failAuthLocked(err)
		}
		return nil, nil, translateError(err)
	}

	// Revalidate the refreshed token against the pinned/expected operation
	// before reporting success or allowing further tool calls.
	pinnedID := s.pinnedOperationID
	pinnedName := s.pinnedOperationName
	if pinnedID <= 0 {
		mismatchErr := fmt.Errorf("permission denied: no operation is pinned for this server; authentication cleared after token refresh")
		s.failAuthLocked(mismatchErr)
		return nil, nil, mismatchErr
	}
	me, err := s.mythicClient.GetMe(ctx)
	s.mythicClient.SetCurrentOperation(pinnedID)
	if err != nil {
		if errors.Is(err, mythic.ErrAuthenticationFailed) || errors.Is(err, mythic.ErrNotAuthenticated) {
			s.failAuthLocked(err)
		}
		return nil, nil, translateError(err)
	}
	if me == nil || me.CurrentOperation == nil || me.CurrentOperation.ID <= 0 ||
		me.CurrentOperation.ID != pinnedID ||
		(s.expectedOperation != "" && me.CurrentOperation.Name != s.expectedOperation) {
		actualID := 0
		actualName := ""
		if me != nil && me.CurrentOperation != nil {
			actualID = me.CurrentOperation.ID
			actualName = me.CurrentOperation.Name
		}
		mismatchErr := fmt.Errorf(
			"permission denied: refreshed session is in operation %q (ID %d), not the server's pinned operation %q (ID %d); authentication cleared",
			actualName, actualID, pinnedName, pinnedID,
		)
		s.failAuthLocked(mismatchErr)
		return nil, nil, mismatchErr
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{
				Text: "Successfully refreshed access token",
			},
		},
	}, map[string]interface{}{
		"success": true,
	}, nil
}
