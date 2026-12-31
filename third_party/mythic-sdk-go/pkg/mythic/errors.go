package mythic

import (
	"fmt"
	"strings"
)

// Error represents a Mythic SDK error.
type Error struct {
	// Op is the operation that failed
	Op string

	// Err is the underlying error
	Err error

	// Message provides additional context
	Message string
}

// Error implements the error interface.
func (e *Error) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("%s: %s: %v", e.Op, e.Message, e.Err)
	}
	if e.Err != nil {
		return fmt.Sprintf("%s: %v", e.Op, e.Err)
	}
	return e.Op
}

// Unwrap returns the underlying error.
func (e *Error) Unwrap() error {
	return e.Err
}

// Common error types
var (
	// ErrNotAuthenticated indicates the client is not authenticated
	ErrNotAuthenticated = fmt.Errorf("not authenticated")

	// ErrInvalidConfig indicates the configuration is invalid
	ErrInvalidConfig = fmt.Errorf("invalid configuration")

	// ErrAuthenticationFailed indicates authentication failed
	ErrAuthenticationFailed = fmt.Errorf("authentication failed")

	// ErrTimeout indicates a request timed out
	ErrTimeout = fmt.Errorf("request timeout")

	// ErrNotFound indicates a resource was not found
	ErrNotFound = fmt.Errorf("not found")

	// ErrInvalidResponse indicates an unexpected response from the server
	ErrInvalidResponse = fmt.Errorf("invalid response")

	// ErrConnectionFailed indicates connection to the server failed
	ErrConnectionFailed = fmt.Errorf("connection failed")

	// ErrInvalidInput indicates invalid input parameters
	ErrInvalidInput = fmt.Errorf("invalid input")

	// ErrTaskFailed indicates a task execution failed
	ErrTaskFailed = fmt.Errorf("task failed")

	// ErrOperationFailed indicates an operation failed (returned error status)
	ErrOperationFailed = fmt.Errorf("operation failed")

	// ErrPermissionDenied indicates the authenticated role lacks access to the
	// requested operation (for example, admin-only Hasura actions hidden from
	// non-admin roles).
	ErrPermissionDenied = fmt.Errorf("permission denied")

	// ErrNoCurrentOperation indicates no operation is pinned/current on the
	// client, so an operation-scoped request cannot be safely executed.
	ErrNoCurrentOperation = fmt.Errorf("no current operation set")
)

// WrapError wraps an error with an operation and optional message.
func WrapError(op string, err error, message string) error {
	if err == nil {
		return nil
	}
	return &Error{
		Op:      op,
		Err:     err,
		Message: message,
	}
}

// wrapActionError wraps a non-success Mythic GraphQL action result. Some
// actions report a missing target only through generic error text instead of a
// not-found status, so recognize those messages as ErrNotFound.
func wrapActionError(op, message string) error {
	lower := strings.ToLower(message)
	if strings.Contains(lower, "no rows in result set") ||
		strings.Contains(lower, "failed to get callback") ||
		strings.Contains(lower, "failed to get credential") {
		return WrapError(op, ErrNotFound, message)
	}
	return WrapError(op, ErrOperationFailed, message)
}
