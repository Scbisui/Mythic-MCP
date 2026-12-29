package mythic

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
)

// GetAllCallbacks retrieves all callbacks (active and inactive) for the
// current/pinned operation.
func (c *Client) GetAllCallbacks(ctx context.Context) ([]*types.Callback, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	operationID, err := c.resolveOperationFor(ctx, "GetAllCallbacks", 0)
	if err != nil {
		return nil, err
	}

	var query struct {
		Callback []struct {
			ID              int    `graphql:"id"`
			DisplayID       int    `graphql:"display_id"`
			AgentCallbackID string `graphql:"agent_callback_id"`
			InitCallback    string `graphql:"init_callback"`
			LastCheckin     string `graphql:"last_checkin"`
			User            string `graphql:"user"`
			Host            string `graphql:"host"`
			PID             int    `graphql:"pid"`
			IP              string `graphql:"ip"`
			ExternalIP      string `graphql:"external_ip"`
			ProcessName     string `graphql:"process_name"`
			Description     string `graphql:"description"`
			Active          bool   `graphql:"active"`
			IntegrityLevel  int    `graphql:"integrity_level"`
			Locked          bool   `graphql:"locked"`
			OS              string `graphql:"os"`
			Architecture    string `graphql:"architecture"`
			Domain          string `graphql:"domain"`
			ExtraInfo       string `graphql:"extra_info"`
			SleepInfo       string `graphql:"sleep_info"`
			OperationID     int    `graphql:"operation_id"`
			OperatorID      int    `graphql:"operator_id"`
			Payload         struct {
				ID          int    `graphql:"id"`
				UUID        string `graphql:"uuid"`
				Description string `graphql:"description"`
				OS          string `graphql:"os"`
				PayloadType struct {
					ID   int    `graphql:"id"`
					Name string `graphql:"name"`
				} `graphql:"payloadtype"`
			} `graphql:"payload"`
			Operator struct {
				ID       int    `graphql:"id"`
				Username string `graphql:"username"`
			} `graphql:"operator"`
		} `graphql:"callback(where: {operation_id: {_eq: $operation_id}}, order_by: {id: desc})"`
	}

	variables := map[string]interface{}{
		"operation_id": operationID,
	}

	err = c.executeQuery(ctx, &query, variables)
	if err != nil {
		return nil, WrapError("GetAllCallbacks", err, "failed to query callbacks")
	}

	callbacks := make([]*types.Callback, 0, len(query.Callback))
	for _, cb := range query.Callback {
		if !sameOperationRow(cb.OperationID, operationID) {
			continue
		}
		initCallback, _ := parseTime(cb.InitCallback) //nolint:errcheck // Timestamp parse errors not critical
		lastCheckin, _ := parseTime(cb.LastCheckin)   //nolint:errcheck // Timestamp parse errors not critical

		callbacks = append(callbacks, &types.Callback{
			ID:              cb.ID,
			DisplayID:       cb.DisplayID,
			AgentCallbackID: cb.AgentCallbackID,
			InitCallback:    initCallback,
			LastCheckin:     lastCheckin,
			User:            cb.User,
			Host:            cb.Host,
			PID:             cb.PID,
			IP:              parseIPString(cb.IP),
			ExternalIP:      cb.ExternalIP,
			ProcessName:     cb.ProcessName,
			Description:     cb.Description,
			Active:          cb.Active,
			IntegrityLevel:  types.CallbackIntegrityLevel(cb.IntegrityLevel),
			Locked:          cb.Locked,
			OS:              cb.OS,
			Architecture:    cb.Architecture,
			Domain:          cb.Domain,
			ExtraInfo:       cb.ExtraInfo,
			SleepInfo:       cb.SleepInfo,
			OperationID:     cb.OperationID,
			PayloadTypeID:   cb.Payload.PayloadType.ID,
			OperatorID:      cb.OperatorID,
			Payload: &types.CallbackPayload{
				ID:          cb.Payload.ID,
				UUID:        cb.Payload.UUID,
				Description: cb.Payload.Description,
				OS:          cb.Payload.OS,
			},
			PayloadType: &types.CallbackPayloadType{
				ID:   cb.Payload.PayloadType.ID,
				Name: cb.Payload.PayloadType.Name,
			},
			Operator: &types.CallbackOperator{
				ID:       cb.Operator.ID,
				Username: cb.Operator.Username,
			},
		})
	}

	return callbacks, nil
}

// GetAllActiveCallbacks retrieves only currently active callbacks for the
// current/pinned operation.
func (c *Client) GetAllActiveCallbacks(ctx context.Context) ([]*types.Callback, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	operationID, err := c.resolveOperationFor(ctx, "GetAllActiveCallbacks", 0)
	if err != nil {
		return nil, err
	}

	var query struct {
		Callback []struct {
			ID              int    `graphql:"id"`
			DisplayID       int    `graphql:"display_id"`
			AgentCallbackID string `graphql:"agent_callback_id"`
			InitCallback    string `graphql:"init_callback"`
			LastCheckin     string `graphql:"last_checkin"`
			User            string `graphql:"user"`
			Host            string `graphql:"host"`
			PID             int    `graphql:"pid"`
			IP              string `graphql:"ip"`
			ExternalIP      string `graphql:"external_ip"`
			ProcessName     string `graphql:"process_name"`
			Description     string `graphql:"description"`
			Active          bool   `graphql:"active"`
			IntegrityLevel  int    `graphql:"integrity_level"`
			Locked          bool   `graphql:"locked"`
			OS              string `graphql:"os"`
			Architecture    string `graphql:"architecture"`
			Domain          string `graphql:"domain"`
			ExtraInfo       string `graphql:"extra_info"`
			SleepInfo       string `graphql:"sleep_info"`
			OperationID     int    `graphql:"operation_id"`
			OperatorID      int    `graphql:"operator_id"`
			Payload         struct {
				ID          int    `graphql:"id"`
				UUID        string `graphql:"uuid"`
				Description string `graphql:"description"`
				OS          string `graphql:"os"`
				PayloadType struct {
					ID   int    `graphql:"id"`
					Name string `graphql:"name"`
				} `graphql:"payloadtype"`
			} `graphql:"payload"`
			Operator struct {
				ID       int    `graphql:"id"`
				Username string `graphql:"username"`
			} `graphql:"operator"`
		} `graphql:"callback(where: {active: {_eq: true}, operation_id: {_eq: $operation_id}}, order_by: {id: desc})"`
	}

	variables := map[string]interface{}{
		"operation_id": operationID,
	}

	err = c.executeQuery(ctx, &query, variables)
	if err != nil {
		return nil, WrapError("GetAllActiveCallbacks", err, "failed to query active callbacks")
	}

	callbacks := make([]*types.Callback, 0, len(query.Callback))
	for _, cb := range query.Callback {
		if !sameOperationRow(cb.OperationID, operationID) {
			continue
		}
		initCallback, _ := parseTime(cb.InitCallback) //nolint:errcheck // Timestamp parse errors not critical
		lastCheckin, _ := parseTime(cb.LastCheckin)   //nolint:errcheck // Timestamp parse errors not critical

		callbacks = append(callbacks, &types.Callback{
			ID:              cb.ID,
			DisplayID:       cb.DisplayID,
			AgentCallbackID: cb.AgentCallbackID,
			InitCallback:    initCallback,
			LastCheckin:     lastCheckin,
			User:            cb.User,
			Host:            cb.Host,
			PID:             cb.PID,
			IP:              parseIPString(cb.IP),
			ExternalIP:      cb.ExternalIP,
			ProcessName:     cb.ProcessName,
			Description:     cb.Description,
			Active:          cb.Active,
			IntegrityLevel:  types.CallbackIntegrityLevel(cb.IntegrityLevel),
			Locked:          cb.Locked,
			OS:              cb.OS,
			Architecture:    cb.Architecture,
			Domain:          cb.Domain,
			ExtraInfo:       cb.ExtraInfo,
			SleepInfo:       cb.SleepInfo,
			OperationID:     cb.OperationID,
			PayloadTypeID:   cb.Payload.PayloadType.ID,
			OperatorID:      cb.OperatorID,
			Payload: &types.CallbackPayload{
				ID:          cb.Payload.ID,
				UUID:        cb.Payload.UUID,
				Description: cb.Payload.Description,
				OS:          cb.Payload.OS,
			},
			PayloadType: &types.CallbackPayloadType{
				ID:   cb.Payload.PayloadType.ID,
				Name: cb.Payload.PayloadType.Name,
			},
			Operator: &types.CallbackOperator{
				ID:       cb.Operator.ID,
				Username: cb.Operator.Username,
			},
		})
	}

	return callbacks, nil
}

// GetCallbackByID retrieves a specific callback by its display ID within the
// current/pinned operation.
func (c *Client) GetCallbackByID(ctx context.Context, displayID int) (*types.Callback, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	operationID, err := c.resolveOperationFor(ctx, "GetCallbackByID", 0)
	if err != nil {
		return nil, err
	}

	var query struct {
		Callback []struct {
			ID              int    `graphql:"id"`
			DisplayID       int    `graphql:"display_id"`
			AgentCallbackID string `graphql:"agent_callback_id"`
			InitCallback    string `graphql:"init_callback"`
			LastCheckin     string `graphql:"last_checkin"`
			User            string `graphql:"user"`
			Host            string `graphql:"host"`
			PID             int    `graphql:"pid"`
			IP              string `graphql:"ip"`
			ExternalIP      string `graphql:"external_ip"`
			ProcessName     string `graphql:"process_name"`
			Description     string `graphql:"description"`
			Active          bool   `graphql:"active"`
			IntegrityLevel  int    `graphql:"integrity_level"`
			Locked          bool   `graphql:"locked"`
			OS              string `graphql:"os"`
			Architecture    string `graphql:"architecture"`
			Domain          string `graphql:"domain"`
			ExtraInfo       string `graphql:"extra_info"`
			SleepInfo       string `graphql:"sleep_info"`
			OperationID     int    `graphql:"operation_id"`
			OperatorID      int    `graphql:"operator_id"`
			Payload         struct {
				ID          int    `graphql:"id"`
				UUID        string `graphql:"uuid"`
				Description string `graphql:"description"`
				OS          string `graphql:"os"`
				PayloadType struct {
					ID   int    `graphql:"id"`
					Name string `graphql:"name"`
				} `graphql:"payloadtype"`
			} `graphql:"payload"`
			Operator struct {
				ID       int    `graphql:"id"`
				Username string `graphql:"username"`
			} `graphql:"operator"`
		} `graphql:"callback(where: {display_id: {_eq: $displayID}, operation_id: {_eq: $operation_id}}, limit: 1)"`
	}

	variables := map[string]interface{}{
		"displayID":    displayID,
		"operation_id": operationID,
	}

	err = c.executeQuery(ctx, &query, variables)
	if err != nil {
		return nil, WrapError("GetCallbackByID", err, "failed to query callback")
	}

	if len(query.Callback) == 0 {
		return nil, WrapError("GetCallbackByID", ErrNotFound, fmt.Sprintf("callback with display_id %d not found", displayID))
	}

	cb := query.Callback[0]
	if err := rejectCrossOperationRow("GetCallbackByID", cb.OperationID, operationID, "callback"); err != nil {
		return nil, err
	}
	initCallback, _ := parseTime(cb.InitCallback) //nolint:errcheck // Timestamp parse errors not critical
	lastCheckin, _ := parseTime(cb.LastCheckin)   //nolint:errcheck // Timestamp parse errors not critical

	callback := &types.Callback{
		ID:              cb.ID,
		DisplayID:       cb.DisplayID,
		AgentCallbackID: cb.AgentCallbackID,
		InitCallback:    initCallback,
		LastCheckin:     lastCheckin,
		User:            cb.User,
		Host:            cb.Host,
		PID:             cb.PID,
		IP:              parseIPString(cb.IP),
		ExternalIP:      cb.ExternalIP,
		ProcessName:     cb.ProcessName,
		Description:     cb.Description,
		Active:          cb.Active,
		IntegrityLevel:  types.CallbackIntegrityLevel(cb.IntegrityLevel),
		Locked:          cb.Locked,
		OS:              cb.OS,
		Architecture:    cb.Architecture,
		Domain:          cb.Domain,
		ExtraInfo:       cb.ExtraInfo,
		SleepInfo:       cb.SleepInfo,
		OperationID:     cb.OperationID,
		PayloadTypeID:   cb.Payload.PayloadType.ID,
		OperatorID:      cb.OperatorID,
		Payload: &types.CallbackPayload{
			ID:          cb.Payload.ID,
			UUID:        cb.Payload.UUID,
			Description: cb.Payload.Description,
			OS:          cb.Payload.OS,
		},
		PayloadType: &types.CallbackPayloadType{
			ID:   cb.Payload.PayloadType.ID,
			Name: cb.Payload.PayloadType.Name,
		},
		Operator: &types.CallbackOperator{
			ID:       cb.Operator.ID,
			Username: cb.Operator.Username,
		},
	}

	return callback, nil
}

// UpdateCallback updates properties of a callback via the updateCallback action.
func (c *Client) UpdateCallback(ctx context.Context, req *types.CallbackUpdateRequest) error {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return err
	}

	if req == nil || req.CallbackDisplayID <= 0 {
		return WrapError("UpdateCallback", ErrInvalidConfig, "callback display ID is required")
	}

	if _, err := c.resolveOperationFor(ctx, "UpdateCallback", 0); err != nil {
		return err
	}
	// Verify the target callback belongs to the pinned/current operation
	// before invoking the update action.
	if _, err := c.GetCallbackByID(ctx, req.CallbackDisplayID); err != nil {
		return WrapError("UpdateCallback", err, "failed to verify callback operation")
	}

	input := map[string]interface{}{
		"callback_display_id": req.CallbackDisplayID,
	}
	if req.Active != nil {
		input["active"] = *req.Active
	}
	if req.Locked != nil {
		input["locked"] = *req.Locked
	}
	if req.Description != nil {
		input["description"] = *req.Description
	}
	if len(req.IPs) > 0 {
		input["ips"] = req.IPs
	}
	if req.User != nil {
		input["user"] = *req.User
	}
	if req.Host != nil {
		input["host"] = *req.Host
	}
	if req.OS != nil {
		input["os"] = *req.OS
	}
	if req.Architecture != nil {
		input["architecture"] = *req.Architecture
	}
	if req.ExtraInfo != nil {
		input["extra_info"] = *req.ExtraInfo
	}
	if req.SleepInfo != nil {
		input["sleep_info"] = *req.SleepInfo
	}
	if req.PID != nil {
		input["pid"] = *req.PID
	}
	if req.ProcessName != nil {
		input["process_name"] = *req.ProcessName
	}
	if req.IntegrityLevel != nil {
		input["integrity_level"] = *req.IntegrityLevel
	}
	if req.Domain != nil {
		input["domain"] = *req.Domain
	}

	query := `mutation UpdateCallback($input: updateCallbackInput!) {
		updateCallback(input: $input) {
			status
			error
		}
	}`
	result, err := c.ExecuteRawGraphQL(ctx, query, map[string]interface{}{"input": input})
	if err != nil {
		return WrapError("UpdateCallback", err, "failed to update callback")
	}
	data, ok := result["updateCallback"].(map[string]interface{})
	if !ok {
		return WrapError("UpdateCallback", ErrInvalidResponse, "unexpected response format from updateCallback")
	}
	if status, _ := data["status"].(string); status != "success" {
		errMsg, _ := data["error"].(string)
		return WrapError("UpdateCallback", ErrOperationFailed, fmt.Sprintf("update failed: %s", errMsg))
	}
	return nil
}

// CreateCallbackInput represents the input for manually creating a callback.
type CreateCallbackInput struct {
	PayloadUUID string  `json:"payloadUuid"`
	IP          *string `json:"ip,omitempty"`
	ExternalIP  *string `json:"externalIp,omitempty"`
	User        *string `json:"user,omitempty"`
	Host        *string `json:"host,omitempty"`
	Domain      *string `json:"domain,omitempty"`
	Description *string `json:"description,omitempty"`
	ProcessName *string `json:"processName,omitempty"`
	SleepInfo   *string `json:"sleepInfo,omitempty"`
	ExtraInfo   *string `json:"extraInfo,omitempty"`
}

// CreateCallback manually registers a new callback session.
func (c *Client) CreateCallback(ctx context.Context, input *CreateCallbackInput) error {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return err
	}

	if input == nil || input.PayloadUUID == "" {
		return WrapError("CreateCallback", ErrInvalidInput, "payload UUID is required")
	}

	operationID, err := c.resolveOperationFor(ctx, "CreateCallback", 0)
	if err != nil {
		return err
	}
	// The payload used to create the callback must belong to the pinned/current
	// operation.
	var payloadCheck struct {
		Payload []struct {
			ID          int `graphql:"id"`
			OperationID int `graphql:"operation_id"`
		} `graphql:"payload(where: {uuid: {_eq: $uuid}, operation_id: {_eq: $operation_id}}, limit: 1)"`
	}
	if err := c.executeQuery(ctx, &payloadCheck, map[string]interface{}{
		"uuid":         input.PayloadUUID,
		"operation_id": operationID,
	}); err != nil {
		return WrapError("CreateCallback", err, "failed to verify payload operation")
	}
	if len(payloadCheck.Payload) == 0 {
		return WrapError("CreateCallback", ErrNotFound,
			fmt.Sprintf("payload %s not found in the current operation %d", input.PayloadUUID, operationID))
	}
	if err := rejectCrossOperationRow("CreateCallback", payloadCheck.Payload[0].OperationID, operationID, "payload"); err != nil {
		return err
	}

	var mutation struct {
		CreateCallback struct {
			Status string `graphql:"status"`
			Error  string `graphql:"error"`
		} `graphql:"createCallback(payloadUuid: $payloadUuid, newCallback: $newCallback)"`
	}

	// Build newCallback input
	newCallback := make(map[string]interface{})
	if input.IP != nil {
		newCallback["ip"] = *input.IP
	}
	if input.ExternalIP != nil {
		newCallback["externalIp"] = *input.ExternalIP
	}
	if input.User != nil {
		newCallback["user"] = *input.User
	}
	if input.Host != nil {
		newCallback["host"] = *input.Host
	}
	if input.Domain != nil {
		newCallback["domain"] = *input.Domain
	}
	if input.Description != nil {
		newCallback["description"] = *input.Description
	}
	if input.ProcessName != nil {
		newCallback["processName"] = *input.ProcessName
	}
	if input.SleepInfo != nil {
		newCallback["sleepInfo"] = *input.SleepInfo
	}
	if input.ExtraInfo != nil {
		newCallback["extraInfo"] = *input.ExtraInfo
	}

	variables := map[string]interface{}{
		"payloadUuid": input.PayloadUUID,
		"newCallback": newCallback,
	}

	err = c.executeMutation(ctx, &mutation, variables)
	if err != nil {
		return WrapError("CreateCallback", err, "failed to create callback")
	}

	if mutation.CreateCallback.Status != "success" {
		return WrapError("CreateCallback", ErrInvalidResponse, fmt.Sprintf("callback creation failed: %s", mutation.CreateCallback.Error))
	}

	return nil
}

// DeleteCallback deletes callback(s) and their associated tasks.
// For admin users, this performs a hard delete via the deleteTasksAndCallbacks mutation.
// For non-admin users, this falls back to deactivating the callbacks (setting active=false,
// dead=true) via updateCallback, since hard deletion requires the mythic_admin role.
func (c *Client) DeleteCallback(ctx context.Context, callbackIDs []int) error {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return err
	}

	if len(callbackIDs) == 0 {
		return WrapError("DeleteCallback", ErrInvalidInput, "at least one callback ID required")
	}

	operationID, err := c.resolveOperationFor(ctx, "DeleteCallback", 0)
	if err != nil {
		return err
	}
	if err := c.verifyCallbackDisplayIDs(ctx, "DeleteCallback", callbackIDs, operationID); err != nil {
		return err
	}

	// Try hard delete first (admin-only mutation)
	err = c.deleteCallbacksHard(ctx, callbackIDs)
	if err == nil {
		return nil
	}

	// If the mutation is not available (non-admin role), fall back to soft delete
	errMsg := err.Error()
	if strings.Contains(errMsg, "not found in type") || strings.Contains(errMsg, "field") {
		return c.deleteCallbacksSoft(ctx, callbackIDs)
	}

	return err
}

// deleteCallbacksHard performs a hard delete via the deleteTasksAndCallbacks mutation.
// This is only available to mythic_admin role users.
func (c *Client) deleteCallbacksHard(ctx context.Context, callbackIDs []int) error {
	query := `mutation deleteCallbacks($callback_display_ids: [Int]) {
		deleteTasksAndCallbacks(callback_display_ids: $callback_display_ids) {
			status
			error
			failed_callback_display_ids
		}
	}`

	variables := map[string]interface{}{
		"callback_display_ids": callbackIDs,
	}

	result, err := c.ExecuteRawGraphQL(ctx, query, variables)
	if err != nil {
		return WrapError("DeleteCallback", err, "failed to delete callbacks")
	}

	data, ok := result["deleteTasksAndCallbacks"].(map[string]interface{})
	if !ok {
		return WrapError("DeleteCallback", ErrInvalidResponse, "unexpected response format")
	}

	status, _ := data["status"].(string)
	if status != "success" {
		errMsg, _ := data["error"].(string)
		return WrapError("DeleteCallback", ErrInvalidResponse, fmt.Sprintf("deletion failed: %s", errMsg))
	}

	if failedCallbacks, ok := data["failed_callback_display_ids"].([]interface{}); ok && len(failedCallbacks) > 0 {
		return WrapError("DeleteCallback", ErrInvalidResponse, fmt.Sprintf("failed to delete some callbacks: %v", failedCallbacks))
	}

	return nil
}

// deleteCallbacksSoft deactivates callbacks by setting active=false and dead=true.
// This is the fallback for non-admin users who cannot hard-delete callbacks.
func (c *Client) deleteCallbacksSoft(ctx context.Context, callbackIDs []int) error {
	query := `mutation deactivateCallbacks($input: updateCallbackInput!) {
		updateCallback(input: $input) {
			status
			error
		}
	}`

	active := false
	dead := true
	variables := map[string]interface{}{
		"input": map[string]interface{}{
			"callback_display_ids": callbackIDs,
			"active":               active,
			"dead":                 dead,
		},
	}

	result, err := c.ExecuteRawGraphQL(ctx, query, variables)
	if err != nil {
		return WrapError("DeleteCallback", err, "failed to deactivate callbacks (soft delete)")
	}

	data, ok := result["updateCallback"].(map[string]interface{})
	if !ok {
		return WrapError("DeleteCallback", ErrInvalidResponse, "unexpected response format from updateCallback")
	}

	status, _ := data["status"].(string)
	if status != "success" {
		errMsg, _ := data["error"].(string)
		return WrapError("DeleteCallback", ErrInvalidResponse, fmt.Sprintf("soft delete failed: %s", errMsg))
	}

	return nil
}

// AddCallbackGraphEdge adds a P2P connection edge between two callbacks.
func (c *Client) AddCallbackGraphEdge(ctx context.Context, sourceID, destinationID int, c2ProfileName string) error {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return err
	}

	if sourceID <= 0 || destinationID <= 0 {
		return WrapError("AddCallbackGraphEdge", ErrInvalidInput, "source and destination IDs must be positive")
	}

	if c2ProfileName == "" {
		return WrapError("AddCallbackGraphEdge", ErrInvalidInput, "c2 profile name is required")
	}

	operationID, err := c.resolveOperationFor(ctx, "AddCallbackGraphEdge", 0)
	if err != nil {
		return err
	}
	if err := c.verifyCallbackDisplayIDs(ctx, "AddCallbackGraphEdge", []int{sourceID, destinationID}, operationID); err != nil {
		return err
	}

	var mutation struct {
		CallbackGraphEdgeAdd struct {
			Status string `graphql:"status"`
			Error  string `graphql:"error"`
		} `graphql:"callbackgraphedgeAdd(source_id: $source_id, destination_id: $destination_id, c2profile: $c2profile)"`
	}

	variables := map[string]interface{}{
		"source_id":      sourceID,
		"destination_id": destinationID,
		"c2profile":      c2ProfileName,
	}

	err = c.executeMutation(ctx, &mutation, variables)
	if err != nil {
		return WrapError("AddCallbackGraphEdge", err, "failed to add callback edge")
	}

	if mutation.CallbackGraphEdgeAdd.Status != "success" {
		return WrapError("AddCallbackGraphEdge", ErrInvalidResponse, fmt.Sprintf("edge creation failed: %s", mutation.CallbackGraphEdgeAdd.Error))
	}

	return nil
}

// RemoveCallbackGraphEdge removes a P2P connection edge between callbacks.
func (c *Client) RemoveCallbackGraphEdge(ctx context.Context, edgeID int) error {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return err
	}

	if edgeID <= 0 {
		return WrapError("RemoveCallbackGraphEdge", ErrInvalidInput, "edge ID must be positive")
	}

	operationID, err := c.resolveOperationFor(ctx, "RemoveCallbackGraphEdge", 0)
	if err != nil {
		return err
	}
	var edgeCheck struct {
		Callbackgraphedge []struct {
			ID          int `graphql:"id"`
			OperationID int `graphql:"operation_id"`
		} `graphql:"callbackgraphedge(where: {id: {_eq: $edge_id}, operation_id: {_eq: $operation_id}}, limit: 1)"`
	}
	if err := c.executeQuery(ctx, &edgeCheck, map[string]interface{}{
		"edge_id":      edgeID,
		"operation_id": operationID,
	}); err != nil {
		return WrapError("RemoveCallbackGraphEdge", err, "failed to verify callback edge operation")
	}
	if len(edgeCheck.Callbackgraphedge) == 0 {
		return WrapError("RemoveCallbackGraphEdge", ErrNotFound,
			fmt.Sprintf("callback graph edge %d not found in the current operation %d", edgeID, operationID))
	}
	if err := rejectCrossOperationRow("RemoveCallbackGraphEdge", edgeCheck.Callbackgraphedge[0].OperationID, operationID, "callback graph edge"); err != nil {
		return err
	}

	var mutation struct {
		CallbackGraphEdgeRemove struct {
			Status string `graphql:"status"`
			Error  string `graphql:"error"`
		} `graphql:"callbackgraphedgeRemove(edge_id: $edge_id)"`
	}

	variables := map[string]interface{}{
		"edge_id": edgeID,
	}

	err = c.executeMutation(ctx, &mutation, variables)
	if err != nil {
		return WrapError("RemoveCallbackGraphEdge", err, "failed to remove callback edge")
	}

	if mutation.CallbackGraphEdgeRemove.Status != "success" {
		return WrapError("RemoveCallbackGraphEdge", ErrInvalidResponse, fmt.Sprintf("edge removal failed: %s", mutation.CallbackGraphEdgeRemove.Error))
	}

	return nil
}

// ExportCallbackConfig exports a callback's configuration by callback display ID.
func (c *Client) ExportCallbackConfig(ctx context.Context, callbackDisplayID int) (string, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return "", err
	}

	if callbackDisplayID <= 0 {
		return "", WrapError("ExportCallbackConfig", ErrInvalidInput, "callback display ID is required")
	}

	if _, err := c.resolveOperationFor(ctx, "ExportCallbackConfig", 0); err != nil {
		return "", err
	}
	if _, err := c.GetCallbackByID(ctx, callbackDisplayID); err != nil {
		return "", WrapError("ExportCallbackConfig", err, "failed to verify callback operation")
	}

	var query struct {
		ExportCallbackConfig struct {
			Status            string `graphql:"status"`
			Error             string `graphql:"error"`
			CallbackDisplayID int    `graphql:"callback_display_id"`
			Config            string `graphql:"config"`
		} `graphql:"exportCallbackConfig(callback_display_id: $callback_display_id)"`
	}

	variables := map[string]interface{}{
		"callback_display_id": callbackDisplayID,
	}

	err := c.executeQuery(ctx, &query, variables)
	if err != nil {
		return "", WrapError("ExportCallbackConfig", err, "failed to export callback config")
	}

	if query.ExportCallbackConfig.Status != "success" {
		return "", WrapError("ExportCallbackConfig", ErrInvalidResponse, fmt.Sprintf("export failed: %s", query.ExportCallbackConfig.Error))
	}

	return query.ExportCallbackConfig.Config, nil
}

// ImportCallbackConfig imports a callback configuration.
func (c *Client) ImportCallbackConfig(ctx context.Context, config string) error {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return err
	}

	if config == "" {
		return WrapError("ImportCallbackConfig", ErrInvalidInput, "config is required")
	}

	operationID, err := c.resolveOperationFor(ctx, "ImportCallbackConfig", 0)
	if err != nil {
		return err
	}

	// Parse config as JSON to validate and pass as jsonb
	var configObj map[string]interface{}
	if err := json.Unmarshal([]byte(config), &configObj); err != nil {
		return WrapError("ImportCallbackConfig", err, "invalid config JSON")
	}

	// Reject configs that explicitly carry a different operation_id so a caller
	// cannot import state from another operation into the current one.
	checkConfigOperation := func(section string) error {
		obj, ok := configObj[section].(map[string]interface{})
		if !ok {
			return nil
		}
		if v, ok := obj["operation_id"].(float64); ok && int(v) != 0 && int(v) != operationID {
			return WrapError("ImportCallbackConfig", ErrPermissionDenied,
				fmt.Sprintf("config %s.operation_id %d does not match the current operation %d", section, int(v), operationID))
		}
		return nil
	}
	if err := checkConfigOperation("callback"); err != nil {
		return err
	}
	if err := checkConfigOperation("payload"); err != nil {
		return err
	}
	if v, ok := configObj["operation_id"].(float64); ok && int(v) != 0 && int(v) != operationID {
		return WrapError("ImportCallbackConfig", ErrPermissionDenied,
			fmt.Sprintf("config operation_id %d does not match the current operation %d", int(v), operationID))
	}

	// Ensure mythictree_groups has a default value to avoid database not-null constraint
	if cb, ok := configObj["callback"].(map[string]interface{}); ok {
		if _, has := cb["mythictree_groups"]; !has {
			cb["mythictree_groups"] = []string{"Default"}
		}
	}

	query := `mutation importConfig($config: jsonb!) {
		importCallbackConfig(config: $config) {
			status
			error
		}
	}`

	variables := map[string]interface{}{
		"config": configObj,
	}

	result, err := c.ExecuteRawGraphQL(ctx, query, variables)
	if err != nil {
		return WrapError("ImportCallbackConfig", err, "failed to import callback config")
	}

	data, ok := result["importCallbackConfig"].(map[string]interface{})
	if !ok {
		return WrapError("ImportCallbackConfig", ErrInvalidResponse, "unexpected response format")
	}

	status, _ := data["status"].(string)
	if status != "success" {
		errMsg, _ := data["error"].(string)
		return WrapError("ImportCallbackConfig", ErrInvalidResponse, fmt.Sprintf("import failed: %s", errMsg))
	}

	return nil
}

// parseIPString parses the IP string from Mythic into a slice of IP addresses.
// Mythic stores IPs as a comma-separated string.
func parseIPString(ipStr string) []string {
	if ipStr == "" {
		return []string{}
	}

	// Simple split on comma - could be enhanced for more robust parsing
	ips := []string{}
	current := ""
	for _, c := range ipStr {
		if c == ',' {
			if current != "" {
				ips = append(ips, current)
				current = ""
			}
		} else if c != ' ' {
			current += string(c)
		}
	}
	if current != "" {
		ips = append(ips, current)
	}

	return ips
}
