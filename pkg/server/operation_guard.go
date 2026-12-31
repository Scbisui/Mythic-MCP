package server

import (
	"context"
	"errors"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nbaertsch/Mythic-MCP/pkg/logging"
	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic"
)

// operationGuardMiddleware enforces the server's single-operation lock before
// dispatching any non-authentication tool call. Authentication management tools
// are exempt so clients can check status or log in/out; handlers for those
// tools perform their own validation.
func (s *Server) operationGuardMiddleware(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		if method == "tools/call" {
			params, ok := req.GetParams().(*mcp.CallToolParamsRaw)
			if ok && params != nil && !isOperationGuardExemptTool(params.Name) {
				if err := s.ensureOperationContext(ctx); err != nil {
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

// isOperationGuardExemptTool reports whether a tool may be invoked before the
// operation guard resolves (or when it fails). These tools only manage
// authentication state and do not access operation data.
func isOperationGuardExemptTool(name string) bool {
	switch name {
	case "mythic_login", "mythic_logout", "mythic_is_authenticated":
		return true
	default:
		return false
	}
}

// ensureOperationContext authenticates the SDK client if possible, resolves
// the authenticated user's current Mythic operation, enforces
// MYTHIC_EXPECTED_OPERATION when configured, and pins the resolved operation
// for the lifetime of this server. The resolved operation is cached and
// invalidated on logout or credential changes.
func (s *Server) ensureOperationContext(ctx context.Context) error {
	s.operationMu.Lock()
	defer s.operationMu.Unlock()
	return s.ensureOperationContextLocked(ctx)
}

// ensureOperationContextLocked performs the guard logic while operationMu is
// held. loggedOut and fatal failures are checked before the pinned fast path
// so a concurrent logout can never be bypassed by a previously pinned state.
func (s *Server) ensureOperationContextLocked(ctx context.Context) error {
	if s.loggedOut {
		return mythic.ErrNotAuthenticated
	}
	if s.authBlockedErr != nil {
		return s.authBlockedErr
	}

	if s.pinnedOperationID > 0 {
		s.mythicClient.SetCurrentOperation(s.pinnedOperationID)
		return nil
	}

	if err := s.mythicClient.EnsureAuthenticated(ctx); err != nil {
		if errors.Is(err, mythic.ErrAuthenticationFailed) || errors.Is(err, mythic.ErrNotAuthenticated) {
			s.failAuthLocked(err)
		}
		return err
	}

	me, err := s.mythicClient.GetMe(ctx)
	if err != nil {
		if errors.Is(err, mythic.ErrAuthenticationFailed) || errors.Is(err, mythic.ErrNotAuthenticated) {
			s.failAuthLocked(err)
		}
		return err
	}
	if me.CurrentOperation == nil || me.CurrentOperation.ID <= 0 {
		err := fmt.Errorf("permission denied: authenticated user %q has no current operation; select an operation before using this server", me.Username)
		s.failAuthLocked(err)
		return err
	}

	operationID := me.CurrentOperation.ID
	operationName := me.CurrentOperation.Name
	if s.expectedOperation != "" && operationName != s.expectedOperation {
		err := fmt.Errorf(
			"permission denied: operation mismatch: authenticated user %q is in operation %q (ID %d), but this server requires MYTHIC_EXPECTED_OPERATION=%q; refusing to access a different operation",
			me.Username, operationName, operationID, s.expectedOperation,
		)
		s.failAuthLocked(err)
		return err
	}

	s.pinnedOperationID = operationID
	s.pinnedOperationName = operationName
	s.pinnedUserID = me.ID
	s.pinnedUserAdmin = me.Admin
	s.mythicClient.SetCurrentOperation(operationID)
	logging.Infof("Pinned Mythic operation %q (ID %d) for user %q", operationName, operationID, me.Username)
	return nil
}

// failAuthLocked clears the pinned context and SDK credentials and records the
// fatal failure so subsequent guard checks do not silently re-authenticate.
func (s *Server) failAuthLocked(err error) {
	s.clearPinnedOperationLocked()
	s.mythicClient.Logout()
	s.authBlockedErr = err
}

func (s *Server) clearPinnedOperationLocked() {
	s.pinnedOperationID = 0
	s.pinnedOperationName = ""
	s.pinnedUserID = 0
	s.pinnedUserAdmin = false
}

// invalidateOperationContext clears the cached authenticated operation. It must
// be called whenever credentials or the authenticated identity change.
func (s *Server) invalidateOperationContext() {
	s.operationMu.Lock()
	defer s.operationMu.Unlock()
	s.clearPinnedOperationLocked()
}

// pinnedOperation returns the cached operation ID/name, if resolved.
func (s *Server) pinnedOperation() (id int, name string) {
	s.operationMu.Lock()
	defer s.operationMu.Unlock()
	return s.pinnedOperationID, s.pinnedOperationName
}

// pinnedUserIdentity returns the cached authenticated user's ID and admin flag.
func (s *Server) pinnedUserIdentity() (userID int, admin bool) {
	s.operationMu.Lock()
	defer s.operationMu.Unlock()
	return s.pinnedUserID, s.pinnedUserAdmin
}

// fetchPinnedCurrentUser returns whoami data while guaranteeing that the SDK
// client and the reported operator.CurrentOperation stay on the server's pinned
// operation. Some SDK whoami implementations repoint the client's current
// operation to whatever the upstream response reports; this helper restores
// the pinned operation before returning and never mutates the pinned state.
func (s *Server) fetchPinnedCurrentUser(ctx context.Context) (*mythic.Operator, error) {
	s.operationMu.Lock()
	defer s.operationMu.Unlock()

	if err := s.ensureOperationContextLocked(ctx); err != nil {
		return nil, err
	}

	me, err := s.mythicClient.GetMe(ctx)
	if s.pinnedOperationID > 0 {
		s.mythicClient.SetCurrentOperation(s.pinnedOperationID)
	}
	if err != nil {
		return nil, err
	}
	if s.pinnedOperationID > 0 {
		me.CurrentOperation = &mythic.Operation{
			ID:   s.pinnedOperationID,
			Name: s.pinnedOperationName,
		}
	}
	return me, nil
}

// scopedOperationID returns the pinned operation ID, falling back to the SDK
// client's current operation ID when the handler is invoked directly without
// the guard middleware (for example in unit tests). It returns 0 when no
// operation is known.
func (s *Server) scopedOperationID() int {
	if id, _ := s.pinnedOperation(); id > 0 {
		return id
	}
	if current := s.mythicClient.GetCurrentOperation(); current != nil && *current > 0 {
		return *current
	}
	return 0
}

// requireScopedOperationID returns the server's pinned operation ID (falling
// back to the SDK client's current operation for direct handler calls) and
// fails closed with an explicit permission error when no operation resolves.
func (s *Server) requireScopedOperationID(what string) (int, error) {
	if id := s.scopedOperationID(); id > 0 {
		return id, nil
	}
	return 0, fmt.Errorf("permission denied: no operation is pinned for this server; refusing unscoped access to %s", what)
}

// currentOperationID ensures the operation guard has resolved and returns the
// pinned operation ID for handlers.
func (s *Server) currentOperationID(ctx context.Context) (int, error) {
	if err := s.ensureOperationContext(ctx); err != nil {
		return 0, err
	}
	id, _ := s.pinnedOperation()
	return id, nil
}

// requireOperationID validates an optional caller-supplied operation_id against
// the pinned operation. When requested is 0/omitted, the pinned operation ID is
// returned. Cross-operation access is rejected with a permission error.
func (s *Server) requireOperationID(ctx context.Context, requested int) (int, error) {
	if err := s.ensureOperationContext(ctx); err != nil {
		return 0, err
	}
	id, name := s.pinnedOperation()
	if id <= 0 {
		return 0, fmt.Errorf("permission denied: no operation is pinned for this server")
	}
	if requested == 0 {
		return id, nil
	}
	if requested != id {
		return 0, fmt.Errorf(
			"permission denied: operation_id %d does not match the server's pinned operation %d (%q); cross-operation access is not allowed",
			requested, id, name,
		)
	}
	return id, nil
}

// operationStateSnapshot is used by tests to inspect guarded state.
type operationStateSnapshot struct {
	ID     int
	Name   string
	UserID int
	Admin  bool
}

func (s *Server) operationState() operationStateSnapshot {
	s.operationMu.Lock()
	defer s.operationMu.Unlock()
	return operationStateSnapshot{
		ID:     s.pinnedOperationID,
		Name:   s.pinnedOperationName,
		UserID: s.pinnedUserID,
		Admin:  s.pinnedUserAdmin,
	}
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
