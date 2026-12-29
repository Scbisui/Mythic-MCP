//go:build integration && e2e
// +build integration,e2e

package integration

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic"
	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func taskEvidenceFields(m map[string]interface{}) []any {
	return []any{
		"task_display_id", mapGet(m, "display_id"),
		"task_internal_id", mapGet(m, "id"),
		"command", mapGet(m, "command_name"),
		"status", mapGet(m, "status"),
		"completed", mapGet(m, "completed"),
		"response_count", mapGet(m, "response_count"),
		"callback_id", mapGet(m, "callback_id"),
		"operation_id", mapGet(m, "operation_id"),
		"comment", mapGet(m, "comment"),
	}
}

func taskResponseEvidenceFields(m map[string]interface{}) []any {
	text := mapString(m, "response_text")
	if text == "" {
		text = mapString(m, "response")
	}
	return []any{
		"response_id", mapGet(m, "id"),
		"task_id", mapGet(m, "task_id"),
		"operation_id", mapGet(m, "operation_id"),
		"response_len", len(text),
		"is_error", mapGet(m, "is_error"),
		"sequence_number", mapGet(m, "sequence_number"),
		"task_command", mapGet(m, "task_command"),
	}
}

func taskArtifactEvidenceFields(m map[string]interface{}) []any {
	return []any{
		"artifact_id", mapGet(m, "id"),
		"task_id", mapGet(m, "task_id"),
		"artifact", mapGet(m, "artifact"),
		"base_artifact", mapGet(m, "base_artifact"),
		"host", mapGet(m, "host"),
	}
}

// ensureSuccessfulTask returns an active callback and a completed task with
// status "success" (issuing a ps task if none exists yet).
func ensureSuccessfulTask(t *testing.T, setup *MCPTestSetup) (*types.Callback, *mythic.Task) {
	t.Helper()
	cbs, ok := requireActiveCallbacksOrReturn(t, setup, 1)
	if !ok || len(cbs) == 0 {
		return nil, nil
	}
	for _, cb := range cbs {
		tasks, err := setup.MythicClient.GetTasksForCallback(setup.Ctx, cb.DisplayID, 50)
		if err != nil {
			continue
		}
		for _, task := range tasks {
			if task != nil && task.Status == "success" && task.ResponseCount > 0 {
				return cb, task
			}
		}
	}

	cb := cbs[0]
	res, err := setup.CallMCPTool("mythic_issue_task", map[string]interface{}{
		"callback_id": cb.DisplayID,
		"command":     "ps",
		"params":      "",
	})
	require.NoError(t, err, "issuing ps task to seeded callback %d should succeed", cb.DisplayID)
	meta := requireMetadataMap(t, res, "mythic_issue_task")
	displayID := mapInt(meta, "display_id")
	require.NotZero(t, displayID)

	waitRes, err := setup.CallMCPTool("mythic_wait_for_task", map[string]interface{}{
		"task_id": displayID,
		"timeout": 60,
	})
	require.NoError(t, err, "waiting for ps task %d should succeed", displayID)
	waitMeta := requireMetadataMap(t, waitRes, "mythic_wait_for_task")
	require.Equal(t, "success", mapString(waitMeta, "status"))

	task, err := setup.MythicClient.GetTask(setup.Ctx, displayID)
	require.NoError(t, err)
	return cb, task
}

func createTaskLinkedArtifact(t *testing.T, setup *MCPTestSetup, taskDisplayID int) (int, string) {
	t.Helper()
	artifactText := fmt.Sprintf("e2e-task-artifact-%d", time.Now().UnixNano())
	res, err := setup.CallMCPTool("mythic_create_artifact", map[string]interface{}{
		"artifact":      artifactText,
		"base_artifact": "E2ETaskArtifact",
		"host":          "task-artifact-host",
		"task_id":       taskDisplayID,
	})
	require.NoError(t, err)
	meta := requireMetadataMap(t, res, "mythic_create_artifact")
	id := mapInt(meta, "id")
	require.NotZero(t, id)
	t.Cleanup(func() {
		_, _ = setup.CallMCPTool("mythic_delete_artifact", map[string]interface{}{"artifact_id": id})
	})
	return id, artifactText
}

// TestE2E_Tasks_IssueTask tests issuing a task to a callback
func TestE2E_Tasks_IssueTask(t *testing.T) {
	setup := SetupE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)

	cb := selectSeededCallback(t, setup)
	requireCallbackInOperation(t, cb, operationID)

	issueResult, err := setup.CallMCPTool("mythic_issue_task", map[string]interface{}{
		"callback_id": cb.DisplayID,
		"command":     "ps",
		"params":      "",
	})
	require.NoError(t, err, "issuing ps to seeded active callback should succeed")
	issueMeta := requireMetadataMap(t, issueResult, "mythic_issue_task")
	taskDisplayID := mapInt(issueMeta, "display_id")
	require.NotZero(t, taskDisplayID)
	assert.Equal(t, "ps", mapString(issueMeta, "command_name"))
	assert.Equal(t, operationID, mapInt(issueMeta, "operation_id"))
	initialStatus := mapString(issueMeta, "status")
	require.NotEmpty(t, initialStatus)

	waitResult, err := setup.CallMCPTool("mythic_wait_for_task", map[string]interface{}{
		"task_id": taskDisplayID,
		"timeout": 60,
	})
	require.NoError(t, err, "ps task %d should complete successfully", taskDisplayID)
	waitMeta := requireMetadataMap(t, waitResult, "mythic_wait_for_task")
	assert.Equal(t, taskDisplayID, mapInt(waitMeta, "display_id"))
	assert.Equal(t, "success", mapString(waitMeta, "status"))
	assert.True(t, mapBool(waitMeta, "completed"))
	assert.Equal(t, operationID, mapInt(waitMeta, "operation_id"))

	persisted, err := setup.MythicClient.GetTask(setup.Ctx, taskDisplayID)
	require.NoError(t, err)
	assert.Equal(t, "ps", persisted.CommandName)
	assert.Equal(t, "success", persisted.Status)
	assert.Equal(t, operationID, persisted.OperationID)

	logEvidence(t, "mythic_issue_task+mythic_wait_for_task",
		"operation_id", operationID,
		"pinned_operation_id", operationID,
		"callback", cb.DisplayID,
		"task_display_id", mapInt(waitMeta, "display_id"),
		"task_internal_id", mapInt(waitMeta, "id"),
		"command", mapString(waitMeta, "command_name"),
		"initial_status", initialStatus,
		"final_status", mapString(waitMeta, "status"),
		"completed", mapBool(waitMeta, "completed"),
		"response_count", mapInt(waitMeta, "response_count"),
		"persisted_status", persisted.Status,
		"row_operation_id", mapInt(waitMeta, "operation_id"))
}

// TestE2E_Tasks_GetTask tests getting task details
func TestE2E_Tasks_GetTask(t *testing.T) {
	setup := SetupE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)
	cb, task := selectCallbackWithTasks(t, setup)
	requireCallbackInOperation(t, cb, operationID)
	require.NotNil(t, task)
	assert.Equal(t, operationID, task.OperationID)

	result, err := setup.CallMCPTool("mythic_get_task", map[string]interface{}{
		"task_id": task.DisplayID,
	})
	require.NoError(t, err)
	meta := requireMetadataMap(t, result, "mythic_get_task")
	assert.Equal(t, task.DisplayID, mapInt(meta, "display_id"))
	assert.Equal(t, task.ID, mapInt(meta, "id"))
	assert.Equal(t, task.CommandName, mapString(meta, "command_name"))
	assert.Equal(t, task.Status, mapString(meta, "status"))
	assert.Equal(t, operationID, mapInt(meta, "operation_id"))
	logEvidence(t, "mythic_get_task", append([]any{"operation_id", operationID, "pinned_operation_id", operationID, "callback", cb.DisplayID}, taskEvidenceFields(meta)...)...)
}

// TestE2E_Tasks_GetCallbackTasks tests listing tasks for a callback
func TestE2E_Tasks_GetCallbackTasks(t *testing.T) {
	setup := SetupE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)
	cb, task := ensureSuccessfulTask(t, setup)
	requireCallbackInOperation(t, cb, operationID)
	require.NotNil(t, task)

	result, err := setup.CallMCPTool("mythic_get_callback_tasks", map[string]interface{}{
		"callback_id": cb.DisplayID,
		"limit":       50,
	})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_callback_tasks")
	require.NotEmpty(t, content)
	requireItemsScopedToOperation(t, "mythic_get_callback_tasks", content, operationID, "callback_tasks")
	require.True(t, listContainsIntField(content, "display_id", task.DisplayID))
	first := itemMap(content, 0)
	require.NotNil(t, first)
	assert.NotZero(t, mapInt(first, "display_id"))
	assert.Equal(t, operationID, mapInt(first, "operation_id"))
	logEvidence(t, "mythic_get_callback_tasks",
		append([]any{"operation_id", operationID, "pinned_operation_id", operationID, "callback", cb.DisplayID, "count", len(content), "expected_task", task.DisplayID}, taskEvidenceFields(first)...)...)
}

// TestE2E_Tasks_GetTasksByStatus tests filtering tasks by status
func TestE2E_Tasks_GetTasksByStatus(t *testing.T) {
	setup := SetupE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)
	cb, _ := ensureSuccessfulTask(t, setup)
	requireCallbackInOperation(t, cb, operationID)

	result, err := setup.CallMCPTool("mythic_get_tasks_by_status", map[string]interface{}{
		"callback_id": cb.DisplayID,
		"status":      "success",
		"limit":       20,
	})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_tasks_by_status")
	require.NotEmpty(t, content, "callback %d should have success tasks", cb.DisplayID)
	requireItemsScopedToOperation(t, "mythic_get_tasks_by_status", content, operationID, "tasks_by_status")
	for _, raw := range content {
		m, _ := raw.(map[string]interface{})
		assert.Equal(t, "success", mapString(m, "status"))
		assert.Equal(t, operationID, mapInt(m, "operation_id"))
	}
	first := itemMap(content, 0)
	require.NotNil(t, first)
	logEvidence(t, "mythic_get_tasks_by_status",
		append([]any{"operation_id", operationID, "pinned_operation_id", operationID, "callback", cb.DisplayID, "filter_status", "success", "count", len(content)}, taskEvidenceFields(first)...)...)
}

// TestE2E_Tasks_GetTaskOutput tests getting task output/responses
func TestE2E_Tasks_GetTaskOutput(t *testing.T) {
	setup := SetupE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)
	cb, task := selectCallbackWithResponses(t, setup)
	requireCallbackInOperation(t, cb, operationID)
	require.NotNil(t, task)
	assert.Equal(t, operationID, task.OperationID)

	result, err := setup.CallMCPTool("mythic_get_task_output", map[string]interface{}{
		"task_id": task.DisplayID,
	})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_task_output")
	require.NotEmpty(t, content, "task %d should have output", task.DisplayID)
	requireRowsScopedWhenOperationIDPresent(t, "mythic_get_task_output", content, operationID, "task_output")
	first := itemMap(content, 0)
	require.NotNil(t, first)
	assert.NotZero(t, mapInt(first, "id"))
	assert.Equal(t, task.ID, mapInt(first, "task_id"))
	logEvidence(t, "mythic_get_task_output",
		append([]any{"operation_id", operationID, "pinned_operation_id", operationID, "callback", cb.DisplayID, "task_display_id", task.DisplayID, "output_count", len(content)}, taskResponseEvidenceFields(first)...)...)
}

// TestE2E_Tasks_UpdateTask tests updating task properties and restores the
// original comment afterwards.
func TestE2E_Tasks_UpdateTask(t *testing.T) {
	setup := SetupE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)
	cb, task := selectCallbackWithTasks(t, setup)
	requireCallbackInOperation(t, cb, operationID)
	require.NotNil(t, task)
	assert.Equal(t, operationID, task.OperationID)

	originalComment := task.Comment
	updatedComment := fmt.Sprintf("Updated via E2E test %d", time.Now().UnixNano())
	restored := false
	t.Cleanup(func() {
		if restored {
			return
		}
		restored = true
		_, err := setup.CallMCPTool("mythic_update_task", map[string]interface{}{
			"task_id": task.DisplayID,
			"updates": map[string]interface{}{"comment": originalComment},
		})
		if err != nil {
			t.Logf("WARNING: failed to restore task %d comment: %v", task.DisplayID, err)
			return
		}
		logEvidence(t, "restore_task_comment", "task_id", task.DisplayID, "comment", originalComment)
	})

	updateResult, err := setup.CallMCPTool("mythic_update_task", map[string]interface{}{
		"task_id": task.DisplayID,
		"updates": map[string]interface{}{"comment": updatedComment},
	})
	require.NoError(t, err)
	updateMeta := requireMetadataMap(t, updateResult, "mythic_update_task")
	assert.True(t, mapBool(updateMeta, "success"))
	assert.Equal(t, task.DisplayID, mapInt(updateMeta, "task_id"))

	persisted, err := setup.MythicClient.GetTask(setup.Ctx, task.DisplayID)
	require.NoError(t, err)
	assert.Equal(t, updatedComment, persisted.Comment)
	logEvidence(t, "mythic_update_task",
		"callback", cb.DisplayID,
		"task_id", task.DisplayID,
		"success", mapBool(updateMeta, "success"),
		"old_comment", originalComment,
		"new_comment", persisted.Comment)

	restoreRes, err := setup.CallMCPTool("mythic_update_task", map[string]interface{}{
		"task_id": task.DisplayID,
		"updates": map[string]interface{}{"comment": originalComment},
	})
	require.NoError(t, err)
	restoreMeta := requireMetadataMap(t, restoreRes, "mythic_update_task")
	assert.True(t, mapBool(restoreMeta, "success"))
	restoredTask, err := setup.MythicClient.GetTask(setup.Ctx, task.DisplayID)
	require.NoError(t, err)
	assert.Equal(t, originalComment, restoredTask.Comment)
	restored = true
	logEvidence(t, "mythic_update_task",
		"task_id", task.DisplayID,
		"restored_comment", restoredTask.Comment,
		"restore_success", mapBool(restoreMeta, "success"))
}

// TestE2E_Tasks_GetTaskArtifacts tests getting task artifacts
func TestE2E_Tasks_GetTaskArtifacts(t *testing.T) {
	setup := SetupE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)
	cb, task := selectCallbackWithTasks(t, setup)
	requireCallbackInOperation(t, cb, operationID)
	require.NotNil(t, task)
	assert.Equal(t, operationID, task.OperationID)

	artifactID, artifactText := createTaskLinkedArtifact(t, setup, task.DisplayID)
	result, err := setup.CallMCPTool("mythic_get_task_artifacts", map[string]interface{}{
		"task_id": task.DisplayID,
	})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_task_artifacts")
	require.True(t, listContainsIntField(content, "id", artifactID), "task artifacts should include %d", artifactID)
	requireRowsScopedWhenOperationIDPresent(t, "mythic_get_task_artifacts", content, operationID, "task_artifacts")

	var listed map[string]interface{}
	for _, raw := range content {
		m, _ := raw.(map[string]interface{})
		if mapInt(m, "id") == artifactID {
			listed = m
			break
		}
	}
	require.NotNil(t, listed)
	assert.Equal(t, artifactText, mapString(listed, "artifact"))
	logEvidence(t, "mythic_get_task_artifacts",
		append([]any{"operation_id", operationID, "pinned_operation_id", operationID, "callback", cb.DisplayID, "task_display_id", task.DisplayID, "count", len(content), "created_found", true}, taskArtifactEvidenceFields(listed)...)...)
}

// TestE2E_Responses_GetTaskResponses tests getting responses for a task
func TestE2E_Responses_GetTaskResponses(t *testing.T) {
	setup := SetupE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)
	cb, task := selectCallbackWithResponses(t, setup)
	requireCallbackInOperation(t, cb, operationID)
	require.NotNil(t, task)
	assert.Equal(t, operationID, task.OperationID)

	result, err := setup.CallMCPTool("mythic_get_task_responses", map[string]interface{}{
		"task_id": task.DisplayID,
	})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_task_responses")
	require.NotEmpty(t, content, "task %d should have responses", task.DisplayID)
	requireRowsScopedWhenOperationIDPresent(t, "mythic_get_task_responses", content, operationID, "task_responses")
	first := itemMap(content, 0)
	require.NotNil(t, first)
	assert.NotZero(t, mapInt(first, "id"))
	assert.NotEmpty(t, mapString(first, "response"))
	assert.Equal(t, task.ID, mapInt(first, "task_id"))
	logEvidence(t, "mythic_get_task_responses",
		append([]any{"operation_id", operationID, "pinned_operation_id", operationID, "callback", cb.DisplayID, "task_display_id", task.DisplayID, "response_count", len(content)}, taskResponseEvidenceFields(first)...)...)
}

// TestE2E_Responses_GetCallbackResponses tests getting responses for a callback
func TestE2E_Responses_GetCallbackResponses(t *testing.T) {
	setup := SetupE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)
	cb, task := selectCallbackWithResponses(t, setup)
	requireCallbackInOperation(t, cb, operationID)
	require.NotNil(t, task)
	assert.Equal(t, operationID, task.OperationID)

	result, err := setup.CallMCPTool("mythic_get_callback_responses", map[string]interface{}{
		"callback_id": cb.DisplayID,
		"limit":       50,
	})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_callback_responses")
	require.NotEmpty(t, content, "callback %d should have responses", cb.DisplayID)
	requireRowsScopedWhenOperationIDPresent(t, "mythic_get_callback_responses", content, operationID, "callback_responses")
	first := itemMap(content, 0)
	require.NotNil(t, first)
	assert.NotEmpty(t, mapString(first, "response"))
	logEvidence(t, "mythic_get_callback_responses",
		append([]any{"operation_id", operationID, "pinned_operation_id", operationID, "callback", cb.DisplayID, "count", len(content), "task_display_id", task.DisplayID}, taskResponseEvidenceFields(first)...)...)
}

// TestE2E_Responses_GetLatestResponses tests getting latest responses
func TestE2E_Responses_GetLatestResponses(t *testing.T) {
	setup := SetupE2ETest(t)
	operationID, ok := requireCurrentOperationIDOrReturn(t, setup)
	if !ok {
		return
	}
	_, task := selectCallbackWithResponses(t, setup)
	require.NotNil(t, task)
	assert.Equal(t, operationID, task.OperationID)

	result, err := setup.CallMCPTool("mythic_get_latest_responses", map[string]interface{}{
		"operation_id": operationID,
		"limit":        20,
	})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_latest_responses")
	require.NotEmpty(t, content, "operation %d should have responses", operationID)
	requireRowsScopedWhenOperationIDPresent(t, "mythic_get_latest_responses", content, operationID, "latest_responses")
	first := itemMap(content, 0)
	require.NotNil(t, first)
	assert.NotEmpty(t, mapString(first, "response"))
	logEvidence(t, "mythic_get_latest_responses",
		append([]any{"operation_id", operationID, "pinned_operation_id", operationID, "count", len(content), "ensured_task", task.DisplayID}, taskResponseEvidenceFields(first)...)...)
}

// TestE2E_Responses_SearchResponses tests searching response text
func TestE2E_Responses_SearchResponses(t *testing.T) {
	setup := SetupE2ETest(t)
	operationID, ok := requireCurrentOperationIDOrReturn(t, setup)
	if !ok {
		return
	}
	_, task := selectCallbackWithResponses(t, setup)
	require.NotNil(t, task)
	assert.Equal(t, operationID, task.OperationID)

	latest, err := setup.MythicClient.GetLatestResponses(setup.Ctx, operationID, 100)
	require.NoError(t, err)
	require.NotEmpty(t, latest, "operation %d should have responses to search", operationID)

	termRe := regexp.MustCompile(`[A-Za-z0-9]{4,}`)
	searchTerm := ""
	sourceResponseID := 0
	for _, resp := range latest {
		if resp == nil || resp.Response == "" {
			continue
		}
		if match := termRe.FindString(resp.Response); match != "" {
			if len(match) > 8 {
				match = match[:8]
			}
			searchTerm = match
			sourceResponseID = resp.ID
			break
		}
	}
	require.NotEmpty(t, searchTerm, "could not find an alphanumeric search term in recent responses")

	result, err := setup.CallMCPTool("mythic_search_responses", map[string]interface{}{
		"search_term": searchTerm,
		"limit":       50,
	})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_search_responses")
	require.NotEmpty(t, content, "search for %q should match at least one response", searchTerm)
	requireRowsScopedWhenOperationIDPresent(t, "mythic_search_responses", content, operationID, "search_responses")
	first := itemMap(content, 0)
	require.NotNil(t, first)
	assert.True(t, strings.Contains(strings.ToLower(mapString(first, "response")), strings.ToLower(searchTerm)),
		"returned response should contain the search term")
	logEvidence(t, "mythic_search_responses",
		append([]any{
			"operation_id", operationID,
			"pinned_operation_id", operationID,
			"search_term", searchTerm,
			"source_response_id", sourceResponseID,
			"result_count", len(content),
		}, taskResponseEvidenceFields(first)...)...)
}

// TestE2E_Tasks_ErrorHandling tests error scenarios
func TestE2E_Tasks_ErrorHandling(t *testing.T) {
	setup := SetupE2ETest(t)

	_, err := setup.CallMCPTool("mythic_get_task", map[string]interface{}{
		"task_id": 999999,
	})
	assertToolError(t, "mythic_get_task", err, "not_found")

	_, err = setup.CallMCPTool("mythic_update_task", map[string]interface{}{
		"task_id": 999999,
		"updates": map[string]interface{}{"comment": "fail"},
	})
	assertToolError(t, "mythic_update_task", err, "not_found")

	_, err = setup.CallMCPTool("mythic_get_callback_tasks", map[string]interface{}{
		"callback_id": 999999,
		"limit":       10,
	})
	assertToolError(t, "mythic_get_callback_tasks", err, "not_found")

	_, err = setup.CallMCPTool("mythic_issue_task", map[string]interface{}{
		"callback_id": 999999,
		"command":     "invalid",
		"params":      "{}",
	})
	assertToolError(t, "mythic_issue_task", err, "")
}

// TestE2E_Tasks_FullWorkflow tests complete task workflow
func TestE2E_Tasks_FullWorkflow(t *testing.T) {
	setup := SetupE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)
	cb, task := ensureSuccessfulTask(t, setup)
	requireCallbackInOperation(t, cb, operationID)
	require.NotNil(t, task)
	assert.Equal(t, operationID, task.OperationID)

	tasksResult, err := setup.CallMCPTool("mythic_get_callback_tasks", map[string]interface{}{
		"callback_id": cb.DisplayID,
		"limit":       10,
	})
	require.NoError(t, err)
	tasksContent := requireContentList(t, tasksResult, "mythic_get_callback_tasks")
	require.NotEmpty(t, tasksContent)
	requireItemsScopedToOperation(t, "mythic_get_callback_tasks", tasksContent, operationID, "callback_tasks")

	taskResult, err := setup.CallMCPTool("mythic_get_task", map[string]interface{}{
		"task_id": task.DisplayID,
	})
	require.NoError(t, err)
	taskMeta := requireMetadataMap(t, taskResult, "mythic_get_task")
	assert.Equal(t, task.DisplayID, mapInt(taskMeta, "display_id"))
	assert.Equal(t, task.Status, mapString(taskMeta, "status"))
	assert.Equal(t, operationID, mapInt(taskMeta, "operation_id"))

	outputResult, err := setup.CallMCPTool("mythic_get_task_output", map[string]interface{}{
		"task_id": task.DisplayID,
	})
	require.NoError(t, err)
	output := requireContentList(t, outputResult, "mythic_get_task_output")
	require.NotEmpty(t, output)
	requireRowsScopedWhenOperationIDPresent(t, "mythic_get_task_output", output, operationID, "task_output")

	responsesResult, err := setup.CallMCPTool("mythic_get_task_responses", map[string]interface{}{
		"task_id": task.DisplayID,
	})
	require.NoError(t, err)
	responses := requireContentList(t, responsesResult, "mythic_get_task_responses")
	require.NotEmpty(t, responses)
	requireRowsScopedWhenOperationIDPresent(t, "mythic_get_task_responses", responses, operationID, "task_responses")

	artifactID, _ := createTaskLinkedArtifact(t, setup, task.DisplayID)
	artifactsResult, err := setup.CallMCPTool("mythic_get_task_artifacts", map[string]interface{}{
		"task_id": task.DisplayID,
	})
	require.NoError(t, err)
	artifacts := requireContentList(t, artifactsResult, "mythic_get_task_artifacts")
	require.True(t, listContainsIntField(artifacts, "id", artifactID))
	requireRowsScopedWhenOperationIDPresent(t, "mythic_get_task_artifacts", artifacts, operationID, "task_artifacts")

	cbResponsesResult, err := setup.CallMCPTool("mythic_get_callback_responses", map[string]interface{}{
		"callback_id": cb.DisplayID,
		"limit":       20,
	})
	require.NoError(t, err)
	cbResponses := requireContentList(t, cbResponsesResult, "mythic_get_callback_responses")
	require.NotEmpty(t, cbResponses)
	requireRowsScopedWhenOperationIDPresent(t, "mythic_get_callback_responses", cbResponses, operationID, "callback_responses")

	logEvidence(t, "tasks_full_workflow",
		"operation_id", operationID,
		"pinned_operation_id", operationID,
		"callback", cb.DisplayID,
		"callback_tasks", len(tasksContent),
		"task_display_id", mapInt(taskMeta, "display_id"),
		"task_internal_id", mapInt(taskMeta, "id"),
		"command", mapString(taskMeta, "command_name"),
		"status", mapString(taskMeta, "status"),
		"row_operation_id", mapInt(taskMeta, "operation_id"),
		"output_count", len(output),
		"responses", len(responses),
		"artifacts", len(artifacts),
		"callback_responses", len(cbResponses))
}

// TestE2E_Tasks_WaitForTask tests waiting for task completion
func TestE2E_Tasks_WaitForTask(t *testing.T) {
	setup := SetupE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)
	cb, task := ensureSuccessfulTask(t, setup)
	requireCallbackInOperation(t, cb, operationID)
	require.NotNil(t, task)
	assert.Equal(t, operationID, task.OperationID)

	waitResult, err := setup.CallMCPTool("mythic_wait_for_task", map[string]interface{}{
		"task_id": task.DisplayID,
		"timeout": 10,
	})
	require.NoError(t, err, "waiting for already-completed task should succeed")
	waitMeta := requireMetadataMap(t, waitResult, "mythic_wait_for_task")
	assert.Equal(t, task.DisplayID, mapInt(waitMeta, "display_id"))
	assert.Equal(t, "success", mapString(waitMeta, "status"))
	assert.True(t, mapBool(waitMeta, "completed"))
	assert.Equal(t, operationID, mapInt(waitMeta, "operation_id"))
	logEvidence(t, "mythic_wait_for_task",
		append([]any{"operation_id", operationID, "pinned_operation_id", operationID, "callback", cb.DisplayID, "timeout", 10, "wait_succeeded", true}, taskEvidenceFields(waitMeta)...)...)
}
