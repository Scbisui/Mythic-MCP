package mythic

import (
	"context"
	"fmt"

	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
)

type callbackPortRow struct {
	ID          int
	CallbackID  int
	TaskID      int
	LocalPort   int
	RemotePort  int
	RemoteIP    string
	PortType    string
	OperationID int
	Deleted     bool
}

// resolveCallbackPort looks up a v4 callbackport row by callback/task
// identifier and port. Identifiers may be either internal IDs or v4 display
// IDs. Deleted rows are intentionally included so a stopped proxy can be
// re-started.
func (c *Client) resolveCallbackPort(ctx context.Context, byTask bool, identifier, port int) (*callbackPortRow, error) {
	operationID, err := c.resolveOperationFor(ctx, "resolveCallbackPort", 0)
	if err != nil {
		return nil, err
	}
	var identifierFilter string
	var identifierVariable string
	if byTask {
		identifierVariable = "task_id"
		identifierFilter = `{_or: [{task_id: {_eq: $task_id}}, {task: {display_id: {_eq: $task_id}}}]}`
	} else {
		identifierVariable = "callback_id"
		identifierFilter = `{_or: [{callback_id: {_eq: $callback_id}}, {callback: {display_id: {_eq: $callback_id}}}]}`
	}

	query := fmt.Sprintf(`query ResolveCallbackPort($%s: Int!, $port: Int!, $operation_id: Int!) {
		callbackport(
			where: {_and: [
				{operation_id: {_eq: $operation_id}},
				{_or: [{local_port: {_eq: $port}}, {remote_port: {_eq: $port}}]},
				%s
			]},
			order_by: {id: desc},
			limit: 1
		) {
			id
			callback_id
			task_id
			local_port
			remote_port
			remote_ip
			port_type
			operation_id
			deleted
		}
	}`, identifierVariable, identifierFilter)

	result, err := c.ExecuteRawGraphQL(ctx, query, map[string]interface{}{
		identifierVariable: identifier,
		"port":             port,
		"operation_id":     operationID,
	})
	if err != nil {
		return nil, err
	}

	rows := rawInterfaceSlice(result, "callbackport")
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	row := rawMap(rows[0])
	rowOperationID := rawInt(row, "operation_id")
	if err := rejectCrossOperationRow("resolveCallbackPort", rowOperationID, operationID, "proxy callback port"); err != nil {
		return nil, err
	}
	return &callbackPortRow{
		ID:          rawInt(row, "id"),
		CallbackID:  rawInt(row, "callback_id"),
		TaskID:      rawInt(row, "task_id"),
		LocalPort:   rawInt(row, "local_port"),
		RemotePort:  rawInt(row, "remote_port"),
		RemoteIP:    rawString(row, "remote_ip"),
		PortType:    rawString(row, "port_type"),
		OperationID: rowOperationID,
		Deleted:     rawBool(row, "deleted"),
	}, nil
}

// ToggleProxy enables or disables a SOCKS proxy on a callback.
//
// The v4 toggleProxy action operates on a callbackport_id with an explicit
// "start" or "stop" action. This helper resolves the callbackport row from the
// task identifier (internal task ID or v4 display ID) and port (local or
// remote) before invoking the action.
//
// Parameters:
//   - ctx: Context for cancellation and timeout
//   - taskID: The task ID that started/will stop the proxy
//   - port: The port number for the SOCKS proxy
//   - enable: true to start the proxy, false to stop it
//
// Returns:
//   - *types.ProxyInfo: Information about the proxy state
//   - error: Error if the operation fails
func (c *Client) ToggleProxy(ctx context.Context, taskID, port int, enable bool) (*types.ProxyInfo, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if taskID <= 0 {
		return nil, WrapError("ToggleProxy", ErrInvalidInput, "task ID must be positive")
	}
	if port <= 0 || port > 65535 {
		return nil, WrapError("ToggleProxy", ErrInvalidInput, "port must be between 1 and 65535")
	}

	row, err := c.resolveCallbackPort(ctx, true, taskID, port)
	if err != nil {
		if err == ErrNotFound {
			return nil, WrapError("ToggleProxy", ErrNotFound, fmt.Sprintf("no proxy callback port found for task %d port %d", taskID, port))
		}
		return nil, WrapError("ToggleProxy", err, "failed to resolve callback port for proxy")
	}

	action := "stop"
	if enable {
		action = "start"
	}

	var mutation struct {
		Response struct {
			Status string `graphql:"status"`
			Error  string `graphql:"error"`
		} `graphql:"toggleProxy(callbackport_id: $callbackport_id, action: $action)"`
	}
	variables := map[string]interface{}{
		"callbackport_id": row.ID,
		"action":          action,
	}
	if err := c.executeMutation(ctx, &mutation, variables); err != nil {
		return nil, WrapError("ToggleProxy", err, "failed to toggle proxy")
	}
	if mutation.Response.Status != "success" {
		return nil, WrapError("ToggleProxy", ErrOperationFailed, mutation.Response.Error)
	}

	effectivePort := row.LocalPort
	if effectivePort == 0 {
		effectivePort = row.RemotePort
	}
	if effectivePort == 0 {
		effectivePort = port
	}

	return &types.ProxyInfo{
		ID:          row.ID,
		CallbackID:  row.CallbackID,
		Port:        effectivePort,
		PortType:    row.PortType,
		Active:      enable,
		LocalPort:   row.LocalPort,
		RemoteIP:    row.RemoteIP,
		RemotePort:  row.RemotePort,
		OperationID: row.OperationID,
		Deleted:     !enable,
	}, nil
}

// TestProxy tests a SOCKS proxy connection for a callback.
//
// The v4 testProxy action accepts only a callbackport_id and returns
// status/error. The callback identifier may be either the internal callback ID
// or the v4 callback display ID. targetURL is still validated for API
// compatibility, though the v4 action tests the configured proxy connectivity
// without a target URL parameter.
//
// Parameters:
//   - ctx: Context for cancellation and timeout
//   - callbackID: The callback that hosts the SOCKS proxy
//   - port: The SOCKS proxy port to test
//   - targetURL: The URL to test connectivity to (validated for compatibility)
//
// Returns:
//   - *types.TestProxyResponse: Result of the proxy test
//   - error: Error if the operation fails
func (c *Client) TestProxy(ctx context.Context, callbackID, port int, targetURL string) (*types.TestProxyResponse, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if callbackID <= 0 {
		return nil, WrapError("TestProxy", ErrInvalidInput, "callback ID must be positive")
	}
	if port <= 0 || port > 65535 {
		return nil, WrapError("TestProxy", ErrInvalidInput, "port must be between 1 and 65535")
	}
	if targetURL == "" {
		return nil, WrapError("TestProxy", ErrInvalidInput, "target URL cannot be empty")
	}

	row, err := c.resolveCallbackPort(ctx, false, callbackID, port)
	if err != nil {
		if err == ErrNotFound {
			return nil, WrapError("TestProxy", ErrNotFound, fmt.Sprintf("no proxy callback port found for callback %d port %d", callbackID, port))
		}
		return nil, WrapError("TestProxy", err, "failed to resolve callback port for proxy test")
	}

	var mutation struct {
		Response struct {
			Status string `graphql:"status"`
			Error  string `graphql:"error"`
		} `graphql:"testProxy(callbackport_id: $callbackport_id)"`
	}
	variables := map[string]interface{}{
		"callbackport_id": row.ID,
	}
	if err := c.executeMutation(ctx, &mutation, variables); err != nil {
		return nil, WrapError("TestProxy", err, "failed to test proxy")
	}

	response := &types.TestProxyResponse{
		Status: mutation.Response.Status,
		Error:  mutation.Response.Error,
	}
	if mutation.Response.Status == "success" {
		response.Message = "Proxy test succeeded"
	}
	return response, nil
}
