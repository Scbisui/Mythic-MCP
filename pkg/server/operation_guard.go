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
// handlers clear credentials and do not silently retry login. It performs no
// operation pinning, expected-operation check, or drift check.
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

// requireOperationID validates an optional caller-supplied operation_id against
// the authenticated session's current Mythic operation. When requested is
// 0/omitted the current operation ID is returned. The SDK enforces that an
// explicit operation_id matches the current operation; cross-operation access
// is rejected with a permission error. Caller must hold authMu.
func (s *Server) requireOperationIDLocked(ctx context.Context, requested int) (int, error) {
	if err := s.ensureAuthenticatedLocked(ctx); err != nil {
		return 0, err
	}
	id, err := s.mythicClient.RequireOperationID(ctx, requested)
	if err != nil {
		if isAuthFailure(err) {
			s.failAuthLocked(err)
			return 0, err
		}
		if errors.Is(err, mythic.ErrNoCurrentOperation) {
			return 0, fmt.Errorf("permission denied: no current operation is available for this session; select an operation in Mythic before accessing operation data: %w", err)
		}
		return 0, err
	}
	if id <= 0 {
		return 0, fmt.Errorf("permission denied: no current operation is available for this session")
	}
	return id, nil
}

// requireOperationID validates an optional caller-supplied operation_id against
// the authenticated session's current Mythic operation.
func (s *Server) requireOperationID(ctx context.Context, requested int) (int, error) {
	s.authMu.Lock()
	defer s.authMu.Unlock()
	return s.requireOperationIDLocked(ctx, requested)
}

// requireScopedOperationID resolves the current operation ID and fails closed
// with an explicit permission error when no current operation is available.
func (s *Server) requireScopedOperationID(ctx context.Context, what string) (int, error) {
	id, err := s.requireOperationID(ctx, 0)
	if err != nil {
		if errors.Is(err, mythic.ErrNoCurrentOperation) {
			return 0, fmt.Errorf("permission denied: no current operation is available for this session; refusing unscoped access to %s: %w", what, err)
		}
		return 0, err
	}
	return id, nil
}

// scopedOperationID returns the SDK client's current operation ID when known.
// It returns 0 when no current operation is known so result filters fail
// closed.
func (s *Server) scopedOperationID() int {
	if current := s.mythicClient.GetCurrentOperation(); current != nil && *current > 0 {
		return *current
	}
	return 0
}

// fetchCurrentUser resolves the authenticated user freshly via SDK whoami
// while honoring server auth state. It never mutates operation scoping.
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

func filterByOperationID[T any](items []T, opID int, getOp func(T) int) []T {
	if opID <= 0 {
		return []T{}
	}
	out := make([]T, 0, len(items))
	for _, item := range items {
		if getOp(item) == opID {
			out = append(out, item)
		}
	}
	return out
}
