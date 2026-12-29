package mythic

import (
	"context"
	"encoding/json"
	"os"

	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
)

// executeEventingAction executes a raw GraphQL action and returns the action
// payload map. Raw GraphQL is used because several v4 eventing actions take
// jsonb/optional arguments.
func (c *Client) executeEventingAction(ctx context.Context, document string, variables map[string]interface{}, field string) (map[string]interface{}, error) {
	result, err := c.ExecuteRawGraphQL(ctx, document, variables)
	if err != nil {
		return nil, err
	}
	output, ok := result[field].(map[string]interface{})
	if !ok {
		return nil, ErrInvalidResponse
	}
	return output, nil
}

// EventingTriggerManual manually triggers an event group for execution.
//
// Mythic v4 uses eventingTriggerManual(eventgroup_id, env_data). The legacy
// objectID parameter has no equivalent and is ignored; parameters map to
// env_data.
func (c *Client) EventingTriggerManual(ctx context.Context, eventGroupID, objectID int, parameters map[string]interface{}) (*types.EventTriggerResponse, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if eventGroupID <= 0 {
		return nil, WrapError("EventingTriggerManual", ErrInvalidInput, "event group ID must be positive")
	}

	mutation := `mutation EventingTriggerManual($eventgroup_id: Int!, $env_data: jsonb) {
		eventingTriggerManual(eventgroup_id: $eventgroup_id, env_data: $env_data) {
			status
			error
		}
	}`
	variables := map[string]interface{}{
		"eventgroup_id": eventGroupID,
		"env_data":      parameters,
	}

	output, err := c.executeEventingAction(ctx, mutation, variables, "eventingTriggerManual")
	if err != nil {
		return nil, WrapError("EventingTriggerManual", err, "failed to trigger event")
	}

	response := &types.EventTriggerResponse{
		Status:       rawString(output, "status"),
		Error:        rawString(output, "error"),
		EventGroupID: eventGroupID,
	}
	if !response.IsSuccessful() {
		return response, WrapError("EventingTriggerManual", ErrOperationFailed, response.Error)
	}
	return response, nil
}

// EventingTriggerManualBulk triggers an event group on multiple objects.
//
// Mythic v4 requires a trigger_context_type. The SDK defaults to
// "callback_display_id" (matching the documented callback ID usage) and maps
// objectIDs to trigger_context_ids and parameters to env_data.
func (c *Client) EventingTriggerManualBulk(ctx context.Context, eventGroupID int, objectIDs []int, parameters map[string]interface{}) (*types.EventTriggerResponse, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if eventGroupID <= 0 {
		return nil, WrapError("EventingTriggerManualBulk", ErrInvalidInput, "event group ID must be positive")
	}
	if len(objectIDs) == 0 {
		return nil, WrapError("EventingTriggerManualBulk", ErrInvalidInput, "object IDs list cannot be empty")
	}

	mutation := `mutation EventingTriggerManualBulk(
		$eventgroup_id: Int!,
		$env_data: jsonb,
		$trigger_context_type: String!,
		$trigger_context_ids: [Int!]!
	) {
		eventingTriggerManualBulk(
			eventgroup_id: $eventgroup_id,
			env_data: $env_data,
			trigger_context_type: $trigger_context_type,
			trigger_context_ids: $trigger_context_ids
		) {
			status
			error
		}
	}`
	variables := map[string]interface{}{
		"eventgroup_id":        eventGroupID,
		"env_data":             parameters,
		"trigger_context_type": "callback_display_id",
		"trigger_context_ids":  objectIDs,
	}

	output, err := c.executeEventingAction(ctx, mutation, variables, "eventingTriggerManualBulk")
	if err != nil {
		return nil, WrapError("EventingTriggerManualBulk", err, "failed to trigger bulk event")
	}

	response := &types.EventTriggerResponse{
		Status:       rawString(output, "status"),
		Error:        rawString(output, "error"),
		EventGroupID: eventGroupID,
	}
	if !response.IsSuccessful() {
		return response, WrapError("EventingTriggerManualBulk", ErrOperationFailed, response.Error)
	}
	return response, nil
}

// EventingTriggerKeyword triggers event groups by keyword match.
// The legacy objectID parameter has no v4 equivalent and is ignored;
// parameters map to keywordEnvData.
func (c *Client) EventingTriggerKeyword(ctx context.Context, keyword string, objectID int, parameters map[string]interface{}) (*types.EventTriggerResponse, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if keyword == "" {
		return nil, WrapError("EventingTriggerKeyword", ErrInvalidInput, "keyword cannot be empty")
	}
	if parameters == nil {
		parameters = map[string]interface{}{}
	}

	mutation := `mutation EventingTriggerKeyword($keyword: String!, $keywordEnvData: jsonb!) {
		eventingTriggerKeyword(keyword: $keyword, keywordEnvData: $keywordEnvData) {
			status
			error
		}
	}`
	variables := map[string]interface{}{
		"keyword":        keyword,
		"keywordEnvData": parameters,
	}

	output, err := c.executeEventingAction(ctx, mutation, variables, "eventingTriggerKeyword")
	if err != nil {
		return nil, WrapError("EventingTriggerKeyword", err, "failed to trigger keyword event")
	}

	response := &types.EventTriggerResponse{
		Status: rawString(output, "status"),
		Error:  rawString(output, "error"),
	}
	if !response.IsSuccessful() {
		return response, WrapError("EventingTriggerKeyword", ErrOperationFailed, response.Error)
	}
	return response, nil
}

// EventingTriggerCancel cancels a running event execution.
// executionID is passed as v4's eventgroupinstance_id.
func (c *Client) EventingTriggerCancel(ctx context.Context, executionID int) (*types.EventTriggerResponse, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if executionID <= 0 {
		return nil, WrapError("EventingTriggerCancel", ErrInvalidInput, "execution ID must be positive")
	}

	mutation := `mutation EventingTriggerCancel($eventgroupinstance_id: Int!) {
		eventingTriggerCancel(eventgroupinstance_id: $eventgroupinstance_id) {
			status
			error
		}
	}`
	variables := map[string]interface{}{"eventgroupinstance_id": executionID}

	output, err := c.executeEventingAction(ctx, mutation, variables, "eventingTriggerCancel")
	if err != nil {
		return nil, WrapError("EventingTriggerCancel", err, "failed to cancel event")
	}

	response := &types.EventTriggerResponse{
		Status: rawString(output, "status"),
		Error:  rawString(output, "error"),
	}
	if !response.IsSuccessful() {
		return response, WrapError("EventingTriggerCancel", ErrOperationFailed, response.Error)
	}
	return response, nil
}

// EventingTriggerRetry retries a failed event execution from the beginning.
// executionID is passed as v4's eventgroupinstance_id.
func (c *Client) EventingTriggerRetry(ctx context.Context, executionID int) (*types.EventTriggerResponse, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if executionID <= 0 {
		return nil, WrapError("EventingTriggerRetry", ErrInvalidInput, "execution ID must be positive")
	}

	mutation := `mutation EventingTriggerRetry($eventgroupinstance_id: Int!) {
		eventingTriggerRetry(eventgroupinstance_id: $eventgroupinstance_id) {
			status
			error
		}
	}`
	variables := map[string]interface{}{"eventgroupinstance_id": executionID}

	output, err := c.executeEventingAction(ctx, mutation, variables, "eventingTriggerRetry")
	if err != nil {
		return nil, WrapError("EventingTriggerRetry", err, "failed to retry event")
	}

	response := &types.EventTriggerResponse{
		Status: rawString(output, "status"),
		Error:  rawString(output, "error"),
	}
	if !response.IsSuccessful() {
		return response, WrapError("EventingTriggerRetry", ErrOperationFailed, response.Error)
	}
	return response, nil
}

// EventingTriggerRetryFromStep retries a failed event execution from a
// specific step. In Mythic v4 eventingTriggerRetryFromStep takes
// eventstepinstance_id and retry_all_groups. executionID is passed as the
// eventstepinstance_id and retry_all_groups is enabled (stepNumber remains
// validated for API compatibility).
func (c *Client) EventingTriggerRetryFromStep(ctx context.Context, executionID, stepNumber int) (*types.EventTriggerResponse, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if executionID <= 0 {
		return nil, WrapError("EventingTriggerRetryFromStep", ErrInvalidInput, "execution ID must be positive")
	}
	if stepNumber <= 0 {
		return nil, WrapError("EventingTriggerRetryFromStep", ErrInvalidInput, "step number must be positive")
	}

	mutation := `mutation EventingTriggerRetryFromStep($eventstepinstance_id: Int!, $retry_all_groups: Boolean) {
		eventingTriggerRetryFromStep(eventstepinstance_id: $eventstepinstance_id, retry_all_groups: $retry_all_groups) {
			status
			error
		}
	}`
	variables := map[string]interface{}{
		"eventstepinstance_id": executionID,
		"retry_all_groups":     true,
	}

	output, err := c.executeEventingAction(ctx, mutation, variables, "eventingTriggerRetryFromStep")
	if err != nil {
		return nil, WrapError("EventingTriggerRetryFromStep", err, "failed to retry event from step")
	}

	response := &types.EventTriggerResponse{
		Status: rawString(output, "status"),
		Error:  rawString(output, "error"),
	}
	if !response.IsSuccessful() {
		return response, WrapError("EventingTriggerRetryFromStep", ErrOperationFailed, response.Error)
	}
	return response, nil
}

// EventingTriggerRunAgain re-runs a completed event execution.
// executionID is passed as v4's eventgroupinstance_id.
func (c *Client) EventingTriggerRunAgain(ctx context.Context, executionID int) (*types.EventTriggerResponse, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if executionID <= 0 {
		return nil, WrapError("EventingTriggerRunAgain", ErrInvalidInput, "execution ID must be positive")
	}

	mutation := `mutation EventingTriggerRunAgain($eventgroupinstance_id: Int!) {
		eventingTriggerRunAgain(eventgroupinstance_id: $eventgroupinstance_id) {
			status
			error
		}
	}`
	variables := map[string]interface{}{"eventgroupinstance_id": executionID}

	output, err := c.executeEventingAction(ctx, mutation, variables, "eventingTriggerRunAgain")
	if err != nil {
		return nil, WrapError("EventingTriggerRunAgain", err, "failed to run event again")
	}

	response := &types.EventTriggerResponse{
		Status: rawString(output, "status"),
		Error:  rawString(output, "error"),
	}
	if !response.IsSuccessful() {
		return response, WrapError("EventingTriggerRunAgain", ErrOperationFailed, response.Error)
	}
	return response, nil
}

// EventingTriggerUpdate updates an event group's configuration.
//
// Mythic v4's eventingTriggerUpdate takes eventgroup_id, active, deleted, and
// updated_config (a JSON workflow definition string). Legacy name, description,
// conditions, actions, and keywords are combined into updated_config on a best
// effort basis (conditions -> trigger_data, actions -> steps). requiresApproval
// has no equivalent in the v4 workflow config and cannot be mapped here.
func (c *Client) EventingTriggerUpdate(ctx context.Context, eventGroupID int, name, description string, active, requiresApproval *bool, conditions map[string]interface{}, actions []interface{}, keywords []string) (*types.EventTriggerResponse, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if eventGroupID <= 0 {
		return nil, WrapError("EventingTriggerUpdate", ErrInvalidInput, "event group ID must be positive")
	}

	variables := map[string]interface{}{
		"eventgroup_id": eventGroupID,
		"active":        active,
		"deleted":       nil,
	}

	hasConfig := name != "" || description != "" || conditions != nil || len(actions) > 0 || len(keywords) > 0
	if hasConfig {
		config := map[string]interface{}{}
		if name != "" {
			config["name"] = name
		}
		if description != "" {
			config["description"] = description
		}
		if conditions != nil {
			config["trigger_data"] = conditions
		}
		if len(actions) > 0 {
			config["steps"] = actions
		}
		if len(keywords) > 0 {
			config["keywords"] = keywords
		}
		configBytes, err := json.Marshal(config)
		if err != nil {
			return nil, WrapError("EventingTriggerUpdate", err, "failed to encode updated workflow config")
		}
		variables["updated_config"] = string(configBytes)
	}

	mutation := `mutation EventingTriggerUpdate(
		$eventgroup_id: Int!,
		$active: Boolean,
		$deleted: Boolean,
		$updated_config: String
	) {
		eventingTriggerUpdate(
			eventgroup_id: $eventgroup_id,
			active: $active,
			deleted: $deleted,
			updated_config: $updated_config
		) {
			status
			error
			active
			deleted
			name
			description
			author
			trigger
			trigger_data
			keywords
			env
			run_as
		}
	}`

	output, err := c.executeEventingAction(ctx, mutation, variables, "eventingTriggerUpdate")
	if err != nil {
		return nil, WrapError("EventingTriggerUpdate", err, "failed to update event group")
	}

	response := &types.EventTriggerResponse{
		Status:       rawString(output, "status"),
		Error:        rawString(output, "error"),
		EventGroupID: eventGroupID,
	}
	if !response.IsSuccessful() {
		return response, WrapError("EventingTriggerUpdate", ErrOperationFailed, response.Error)
	}
	return response, nil
}

// EventingExportWorkflow exports a workflow definition for backup or sharing.
//
// Mythic v4's eventingExportWorkflow(eventgroup_id, include_steps,
// output_format) returns a formatted workflow string. workflowID maps to
// eventgroup_id; the SDK requests JSON including steps and parses the name and
// definition for compatibility.
func (c *Client) EventingExportWorkflow(ctx context.Context, workflowID int) (*types.WorkflowExportResponse, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if workflowID <= 0 {
		return nil, WrapError("EventingExportWorkflow", ErrInvalidInput, "workflow ID must be positive")
	}

	query := `query EventingExportWorkflow($eventgroup_id: Int!, $include_steps: Boolean!, $output_format: String!) {
		eventingExportWorkflow(
			eventgroup_id: $eventgroup_id,
			include_steps: $include_steps,
			output_format: $output_format
		) {
			status
			error
			workflow
		}
	}`
	variables := map[string]interface{}{
		"eventgroup_id": workflowID,
		"include_steps": true,
		"output_format": "json",
	}

	output, err := c.executeEventingAction(ctx, query, variables, "eventingExportWorkflow")
	if err != nil {
		return nil, WrapError("EventingExportWorkflow", err, "failed to export workflow")
	}

	workflow := rawString(output, "workflow")
	response := &types.WorkflowExportResponse{
		Status:   rawString(output, "status"),
		Workflow: workflow,
		Error:    rawString(output, "error"),
	}
	if response.Status == "success" && workflow != "" {
		definition := map[string]interface{}{}
		if err := json.Unmarshal([]byte(workflow), &definition); err == nil {
			response.Definition = definition
			response.WorkflowName = rawString(definition, "name")
		}
	}
	if !response.IsSuccessful() {
		return response, WrapError("EventingExportWorkflow", ErrOperationFailed, response.Error)
	}
	return response, nil
}

// EventingImportContainerWorkflow imports a workflow from a container.
//
// Mythic v4's eventingImportContainerWorkflow takes the file contents,
// filename, container_name, and delete_old_version. The SDK downloads the file
// from the container, then imports its contents. The action operates on the
// current operation; operationID is validated for compatibility but not sent.
func (c *Client) EventingImportContainerWorkflow(ctx context.Context, containerName, workflowFile string, operationID int) (*types.WorkflowImportResponse, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if containerName == "" {
		return nil, WrapError("EventingImportContainerWorkflow", ErrInvalidInput, "container name cannot be empty")
	}
	if workflowFile == "" {
		return nil, WrapError("EventingImportContainerWorkflow", ErrInvalidInput, "workflow file cannot be empty")
	}

	if _, err := c.resolveOperationFor(ctx, "EventingImportContainerWorkflow", operationID); err != nil {
		return nil, err
	}

	contents, err := c.ContainerDownloadFile(ctx, containerName, workflowFile)
	if err != nil {
		return nil, WrapError("EventingImportContainerWorkflow", err, "failed to download workflow file from container")
	}

	mutation := `mutation EventingImportContainerWorkflow(
		$contents: String!,
		$filename: String!,
		$container_name: String!,
		$delete_old_version: Boolean
	) {
		eventingImportContainerWorkflow(
			contents: $contents,
			filename: $filename,
			container_name: $container_name,
			delete_old_version: $delete_old_version
		) {
			status
			error
			eventgroup_id
		}
	}`
	variables := map[string]interface{}{
		"contents":           string(contents),
		"filename":           workflowFile,
		"container_name":     containerName,
		"delete_old_version": false,
	}

	output, err := c.executeEventingAction(ctx, mutation, variables, "eventingImportContainerWorkflow")
	if err != nil {
		return nil, WrapError("EventingImportContainerWorkflow", err, "failed to import workflow")
	}

	response := &types.WorkflowImportResponse{
		Status:     rawString(output, "status"),
		Error:      rawString(output, "error"),
		WorkflowID: rawInt(output, "eventgroup_id"),
	}
	if !response.IsSuccessful() {
		return response, WrapError("EventingImportContainerWorkflow", ErrOperationFailed, response.Error)
	}
	return response, nil
}

// EventingTestFile validates a workflow file without importing it.
//
// Mythic v4's eventingTestFile takes file_contents and optional output_format.
// If workflowFile names a readable local file its contents are sent; otherwise
// workflowFile itself is treated as the workflow contents. output_format may be
// supplied in testData as "output_format" or "format".
func (c *Client) EventingTestFile(ctx context.Context, workflowFile string, testData map[string]interface{}) (*types.WorkflowTestResponse, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if workflowFile == "" {
		return nil, WrapError("EventingTestFile", ErrInvalidInput, "workflow file cannot be empty")
	}

	contents := workflowFile
	if data, err := os.ReadFile(workflowFile); err == nil {
		contents = string(data)
	}

	outputFormat := ""
	if testData != nil {
		if s, ok := testData["output_format"].(string); ok {
			outputFormat = s
		} else if s, ok := testData["format"].(string); ok {
			outputFormat = s
		}
	}

	query := `query EventingTestFile($file_contents: String!, $output_format: String) {
		eventingTestFile(file_contents: $file_contents, output_format: $output_format) {
			status
			error
			parsed_workflow
			formatted_output
		}
	}`
	variables := map[string]interface{}{
		"file_contents": contents,
		"output_format": outputFormat,
	}

	output, err := c.executeEventingAction(ctx, query, variables, "eventingTestFile")
	if err != nil {
		return nil, WrapError("EventingTestFile", err, "failed to test workflow file")
	}

	status := rawString(output, "status")
	errMsg := rawString(output, "error")
	response := &types.WorkflowTestResponse{
		Status:  status,
		Valid:   status == "success",
		Message: rawString(output, "formatted_output"),
	}
	if errMsg != "" {
		response.Errors = []string{errMsg}
	}
	return response, nil
}

// UpdateEventGroupApproval approves or rejects an event group execution.
//
// Mythic v4's updateEventGroupApproval takes eventgroupapproval_id and
// approved. eventGroupID is passed as eventgroupapproval_id; reason has no v4
// equivalent and is ignored.
func (c *Client) UpdateEventGroupApproval(ctx context.Context, eventGroupID int, approved bool, reason string) (*types.EventTriggerResponse, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if eventGroupID <= 0 {
		return nil, WrapError("UpdateEventGroupApproval", ErrInvalidInput, "event group ID must be positive")
	}

	mutation := `mutation UpdateEventGroupApproval($eventgroupapproval_id: Int!, $approved: Boolean!) {
		updateEventGroupApproval(eventgroupapproval_id: $eventgroupapproval_id, approved: $approved) {
			status
			error
		}
	}`
	variables := map[string]interface{}{
		"eventgroupapproval_id": eventGroupID,
		"approved":              approved,
	}

	output, err := c.executeEventingAction(ctx, mutation, variables, "updateEventGroupApproval")
	if err != nil {
		return nil, WrapError("UpdateEventGroupApproval", err, "failed to update event approval")
	}

	response := &types.EventTriggerResponse{
		Status: rawString(output, "status"),
		Error:  rawString(output, "error"),
	}
	if !response.IsSuccessful() {
		return response, WrapError("UpdateEventGroupApproval", ErrOperationFailed, response.Error)
	}
	return response, nil
}

// SendExternalWebhook emits a Mythic v4 external webhook event.
//
// Mythic v4's sendExternalWebhook(webhook_type, webhook_data: jsonb!) sends
// data through the operation's configured webhook. webhook_type is set to the
// valid "new_custom" type and webhook_data carries url, method, headers, and
// body as a string map.
func (c *Client) SendExternalWebhook(ctx context.Context, webhookURL, method string, headers map[string]string, body map[string]interface{}) (*types.WebhookResponse, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if webhookURL == "" {
		return nil, WrapError("SendExternalWebhook", ErrInvalidInput, "webhook URL cannot be empty")
	}
	if method == "" {
		method = "POST"
	}

	webhookData := map[string]string{
		"url":    webhookURL,
		"method": method,
	}
	if len(headers) > 0 {
		if encoded, err := json.Marshal(headers); err == nil {
			webhookData["headers"] = string(encoded)
		}
	}
	if len(body) > 0 {
		if encoded, err := json.Marshal(body); err == nil {
			webhookData["body"] = string(encoded)
		}
	}

	mutation := `mutation SendExternalWebhook($webhook_type: String!, $webhook_data: jsonb!) {
		sendExternalWebhook(webhook_type: $webhook_type, webhook_data: $webhook_data) {
			status
			error
		}
	}`
	variables := map[string]interface{}{
		"webhook_type": "new_custom",
		"webhook_data": webhookData,
	}

	output, err := c.executeEventingAction(ctx, mutation, variables, "sendExternalWebhook")
	if err != nil {
		return nil, WrapError("SendExternalWebhook", err, "failed to send webhook")
	}

	response := &types.WebhookResponse{
		Status: rawString(output, "status"),
		Error:  rawString(output, "error"),
	}
	if !response.IsSuccessful() {
		return response, WrapError("SendExternalWebhook", ErrOperationFailed, response.Error)
	}
	return response, nil
}

// ConsumingServicesTestWebhook tests a consuming service webhook configuration.
//
// Mythic v4's consumingServicesTestWebhook takes only service_type; testData
// has no equivalent and is ignored.
func (c *Client) ConsumingServicesTestWebhook(ctx context.Context, serviceName string, testData map[string]interface{}) (*types.ConsumingServiceTestResponse, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if serviceName == "" {
		return nil, WrapError("ConsumingServicesTestWebhook", ErrInvalidInput, "service name cannot be empty")
	}

	mutation := `mutation ConsumingServicesTestWebhook($service_type: String!) {
		consumingServicesTestWebhook(service_type: $service_type) {
			status
			error
		}
	}`
	variables := map[string]interface{}{"service_type": serviceName}

	output, err := c.executeEventingAction(ctx, mutation, variables, "consumingServicesTestWebhook")
	if err != nil {
		return nil, WrapError("ConsumingServicesTestWebhook", err, "failed to test webhook service")
	}

	response := &types.ConsumingServiceTestResponse{
		Status: rawString(output, "status"),
		Error:  rawString(output, "error"),
	}
	if !response.IsSuccessful() {
		return response, WrapError("ConsumingServicesTestWebhook", ErrOperationFailed, response.Error)
	}
	return response, nil
}

// ConsumingServicesTestLog tests a consuming service logging configuration.
//
// Mythic v4's consumingServicesTestLog takes only service_type; testData has
// no equivalent and is ignored.
func (c *Client) ConsumingServicesTestLog(ctx context.Context, serviceName string, testData map[string]interface{}) (*types.ConsumingServiceTestResponse, error) {
	if err := c.EnsureAuthenticated(ctx); err != nil {
		return nil, err
	}

	if serviceName == "" {
		return nil, WrapError("ConsumingServicesTestLog", ErrInvalidInput, "service name cannot be empty")
	}

	mutation := `mutation ConsumingServicesTestLog($service_type: String!) {
		consumingServicesTestLog(service_type: $service_type) {
			status
			error
		}
	}`
	variables := map[string]interface{}{"service_type": serviceName}

	output, err := c.executeEventingAction(ctx, mutation, variables, "consumingServicesTestLog")
	if err != nil {
		return nil, WrapError("ConsumingServicesTestLog", err, "failed to test log service")
	}

	response := &types.ConsumingServiceTestResponse{
		Status: rawString(output, "status"),
		Error:  rawString(output, "error"),
	}
	if !response.IsSuccessful() {
		return response, WrapError("ConsumingServicesTestLog", ErrOperationFailed, response.Error)
	}
	return response, nil
}
