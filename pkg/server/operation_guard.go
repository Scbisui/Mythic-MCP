package server

import (
	"context"
	"errors"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic"
)

// authenticationMiddleware ensures non-auth tool calls have a usable session
// before dispatch. It records fatal auto-login failures so direct SDK-backed
// handlers clear credentials and do not silently retry login.
func (s *Server) authenticationMiddleware(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		if method == "tools/call" {
			params, ok := req.GetParams().(*mcp.CallToolParamsRaw)
			if ok && params != nil && !isAuthExemptTool(params.Name) {
				s.authMu.Lock()
				err := s.ensureAuthenticatedLocked(ctx)
				s.authMu.Unlock()
				if err != nil {
					return &mcp.CallToolResult{
						IsError: true,
						Content: []mcp.Content{
							&mcp.TextContent{Text: translateError(err).Error()},
						},
					}, nil
				}
			}
		}
		return next(ctx, method, req)
	}
}

// isAuthExemptTool reports whether a tool may be invoked without a
// pre-existing session. These tools manage authentication state themselves.
func isAuthExemptTool(name string) bool {
	switch name {
	case "mythic_login", "mythic_logout", "mythic_is_authenticated":
		return true
	default:
		return false
	}
}

// isAuthFailure reports whether err indicates that the current credentials are
// unusable and authentication state must be cleared.
func isAuthFailure(err error) bool {
	return errors.Is(err, mythic.ErrAuthenticationFailed) || errors.Is(err, mythic.ErrNotAuthenticated)
}

// failAuthLocked clears SDK credentials and records the fatal authentication
// failure so subsequent calls do not silently retry login. Caller must hold
// authMu.
func (s *Server) failAuthLocked(err error) {
	s.mythicClient.Logout()
	s.authBlockedErr = err
}

// ensureAuthenticatedLocked verifies server auth state and authenticates the
// SDK client if needed. Caller must hold authMu.
func (s *Server) ensureAuthenticatedLocked(ctx context.Context) error {
	if s.loggedOut {
		return mythic.ErrNotAuthenticated
	}
	if s.authBlockedErr != nil {
		return s.authBlockedErr
	}
	if err := s.mythicClient.EnsureAuthenticated(ctx); err != nil {
		if isAuthFailure(err) {
			s.failAuthLocked(err)
		}
		return err
	}
	return nil
}

// fetchCurrentUser resolves the authenticated user freshly via SDK whoami
// while honoring server auth state.
func (s *Server) fetchCurrentUser(ctx context.Context) (*mythic.Operator, error) {
	s.authMu.Lock()
	defer s.authMu.Unlock()

	if err := s.ensureAuthenticatedLocked(ctx); err != nil {
		return nil, err
	}
	me, err := s.mythicClient.GetMe(ctx)
	if err != nil {
		if isAuthFailure(err) {
			s.failAuthLocked(err)
		}
		return nil, err
	}
	if me == nil {
		return nil, fmt.Errorf("failed to resolve current user: empty whoami response")
	}
	return me, nil
}
