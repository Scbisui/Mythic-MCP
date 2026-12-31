package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic"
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
		Description: "Validate the configured credentials/API token with Mythic (whoami) and report whether authentication succeeds. Returns authenticated or not authenticated without exposing secrets.",
	}, s.handleIsAuthenticated)

	// mythic_get_current_user - Get current user info
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "mythic_get_current_user",
		Description: "Get information about the current authenticated user from Mythic.",
	}, s.handleGetCurrentUser)

	// mythic_get_operations - List operations visible to the authenticated session
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "mythic_get_operations",
		Description: "List Mythic operations visible to the authenticated session (read-only). Mythic enforces operation permissions and filters returned rows and fields.",
	}, s.handleGetOperations)

	// mythic_create_api_token - Generate API token
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name: "mythic_create_api_token",
		Description: "Create a new Mythic 4 API token. Tokens are opaque (mtk_...) and shown only once at creation. " +
			"Specify least-privilege scopes (e.g. ['task.read','callback.read'] or wildcards like ['task.*'] or ['*']); " +
			"scopes default to ['*'] when omitted, and '*' or wildcard scopes grant broad access and should be used with care. " +
			"operation_id is optional; it is passed to Mythic, which enforces access; omitted uses Mythic's current/default operation. " +
			"operator_id is optional and passed to Mythic, which enforces permissions; omitted defaults to the authenticated user.",
	}, s.handleCreateAPIToken)

	// mythic_delete_api_token - Revoke API token
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "mythic_delete_api_token",
		Description: "Delete an existing API token by its ID. Mythic enforces authorization for the authenticated session.",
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

type getOperationsArgs struct{}

type createAPITokenArgs struct {
	Scopes      []string `json:"scopes,omitempty" jsonschema:"API token scopes required by Mythic 4 (e.g. ['task.read','callback.read'], ['task.*'], or ['*']). Defaults to ['*'] when omitted; '*' and wildcard scopes grant broad access."`
	Name        string   `json:"name,omitempty" jsonschema:"Optional descriptive name for the token"`
	OperationID int      `json:"operation_id,omitempty" jsonschema:"Optional operation ID the token is scoped to; passed to Mythic, which enforces access. Omit to use Mythic's current/default operation."`
	OperatorID  int      `json:"operator_id,omitempty" jsonschema:"Optional operator ID that owns the token; passed to Mythic, which enforces permissions. Defaults to the authenticated user."`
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

	// Serialize the whole login/credential-replacement flow with auth state
	// so no concurrent data call can observe half-updated auth state.
	s.authMu.Lock()
	defer s.authMu.Unlock()

	// Update the SDK client with the user-supplied credentials so we
	// authenticate as the requested user instead of reusing whatever
	// credentials were provided at startup.
	s.loggedOut = false
	s.authBlockedErr = nil
	s.mythicClient.SetCredentials(args.Username, args.Password)

	if err := s.mythicClient.Login(ctx); err != nil {
		// Failed login must not leave usable credentials behind for a silent
		// retry; the caller must explicitly call mythic_login again.
		s.mythicClient.Logout()
		s.authBlockedErr = err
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

	// Atomically mark logged out and clear all SDK credentials under authMu so
	// no concurrent data call can silently re-authenticate with the old
	// username/password.
	s.authMu.Lock()
	s.loggedOut = true
	s.authBlockedErr = nil
	s.mythicClient.Logout()
	s.authMu.Unlock()

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{
				Text: "Successfully logged out from Mythic server",
			},
		},
	}, nil, nil
}

// handleIsAuthenticated validates credentials/token with Mythic and reports
// whether authentication succeeds. It never returns errors or secrets. Callers
// in username/password mode must first have an active session (via mythic_login
// or a prior data tool call); calling this tool never triggers an implicit
// login after logout.
func (s *Server) handleIsAuthenticated(ctx context.Context, req *mcp.CallToolRequest, args isAuthenticatedArgs) (*mcp.CallToolResult, any, error) {
	isAuth := false

	s.authMu.Lock()
	if !s.loggedOut && s.authBlockedErr == nil && s.mythicClient.IsAuthenticated() {
		// Perform a fresh whoami check so a revoked/expired token reports not
		// authenticated.
		me, err := s.mythicClient.GetMe(ctx)
		if err == nil && me != nil {
			isAuth = true
		}
	}
	s.authMu.Unlock()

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

// handleGetCurrentUser retrieves fresh current user information from Mythic.
func (s *Server) handleGetCurrentUser(ctx context.Context, req *mcp.CallToolRequest, args getCurrentUserArgs) (*mcp.CallToolResult, any, error) {
	operator, err := s.fetchCurrentUser(ctx)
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

// handleGetOperations lists operations visible to the authenticated session.
// Mythic enforces operation permissions and filters returned rows and fields.
func (s *Server) handleGetOperations(ctx context.Context, req *mcp.CallToolRequest, args getOperationsArgs) (*mcp.CallToolResult, any, error) {
	operations, err := s.mythicClient.GetOperations(ctx)
	if err != nil {
		return nil, nil, translateError(err)
	}

	data, err := json.MarshalIndent(operations, "", "  ")
	if err != nil {
		return nil, nil, err
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{
				Text: fmt.Sprintf("Operations accessible to the authenticated session (%d total):\n\n%s", len(operations), string(data)),
			},
		},
	}, wrapList(operations), nil
}

// handleCreateAPIToken creates a new API token. Mythic enforces operation and
// operator permissions for the authenticated session.
func (s *Server) handleCreateAPIToken(ctx context.Context, req *mcp.CallToolRequest, args createAPITokenArgs) (*mcp.CallToolResult, any, error) {
	if args.OperatorID < 0 {
		return nil, nil, fmt.Errorf("invalid input: operator_id must be positive")
	}

	scopes := args.Scopes
	if len(scopes) == 0 {
		scopes = []string{"*"}
	}

	created, err := s.mythicClient.CreateAPITokenWithOptions(ctx, &mythic.CreateAPITokenOptions{
		OperationID: args.OperationID,
		OperatorID:  args.OperatorID,
		Name:        args.Name,
		Scopes:      scopes,
	})
	if err != nil {
		return nil, nil, translateError(err)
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

// handleDeleteAPIToken deletes an API token. Mythic enforces authorization for
// the authenticated session.
func (s *Server) handleDeleteAPIToken(ctx context.Context, req *mcp.CallToolRequest, args deleteAPITokenArgs) (*mcp.CallToolResult, any, error) {
	if args.TokenID <= 0 {
		return nil, nil, fmt.Errorf("invalid input: token_id must be positive")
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
// serialized with authMu so no concurrent data call can observe half-updated
// credentials.
func (s *Server) handleRefreshToken(ctx context.Context, req *mcp.CallToolRequest, args refreshTokenArgs) (*mcp.CallToolResult, any, error) {
	if s.tokenAuthMode {
		return nil, nil, fmt.Errorf(
			"API token authentication is configured (MYTHIC_API_TOKEN); access token refresh is not supported for API tokens. Rotate the token in Mythic and restart the server",
		)
	}

	s.authMu.Lock()
	defer s.authMu.Unlock()

	if s.loggedOut {
		return nil, nil, translateError(mythic.ErrNotAuthenticated)
	}
	if s.authBlockedErr != nil {
		return nil, nil, translateError(s.authBlockedErr)
	}
	if err := s.ensureAuthenticatedLocked(ctx); err != nil {
		return nil, nil, translateError(err)
	}

	if err := s.mythicClient.RefreshAccessToken(ctx); err != nil {
		// A rejected refresh must not leave usable old credentials for a
		// silent retry.
		if errors.Is(err, mythic.ErrPermissionDenied) || isAuthFailure(err) {
			s.failAuthLocked(err)
		}
		return nil, nil, translateError(err)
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
