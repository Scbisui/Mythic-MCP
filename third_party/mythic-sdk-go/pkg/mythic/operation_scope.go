package mythic

import "context"

// resolveOperationFor resolves the operation ID to use for an
// operation-scoped call. A positive requested ID is returned directly; Mythic
// C2 enforces operation permissions server-side. A requested value of 0
// defaults to the client's current resolved operation, and a negative value is
// rejected as invalid input.
func (c *Client) resolveOperationFor(ctx context.Context, op string, requested int) (int, error) {
	if requested < 0 {
		return 0, WrapError(op, ErrInvalidInput, "operation ID must be non-negative")
	}
	if requested > 0 {
		return requested, nil
	}
	resolved, err := c.resolveCurrentOperationID(ctx)
	if err != nil {
		return 0, WrapError(op, err, "failed to resolve current operation")
	}
	if resolved <= 0 {
		return 0, WrapError(op, ErrNoCurrentOperation,
			"no valid current operation is resolved")
	}
	return resolved, nil
}
