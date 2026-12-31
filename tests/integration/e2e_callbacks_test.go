//go:build integration && e2e
// +build integration,e2e

package integration

import (
	"encoding/json"
	"fmt"
	"sort"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func callbackEvidenceFields(cb map[string]interface{}) []any {
	return []any{
		"callback_id", mapGet(cb, "id"),
		"display_id", mapGet(cb, "display_id"),
		"host", mapGet(cb, "host"),
		"user", mapGet(cb, "user"),
		"os", mapGet(cb, "os"),
		"active", mapGet(cb, "active"),
		"locked", mapGet(cb, "locked"),
		"operation_id", mapGet(cb, "operation_id"),
		"description", mapGet(cb, "description"),
	}
}

func queryActiveCallbackGraphEdges(t *testing.T, setup *MCPTestSetup, operationID int) []map[string]interface{} {
	t.Helper()
	const q = `query ActiveEdges($op: Int!) {
		callbackgraphedge(where: {operation_id: {_eq: $op}, end_timestamp: {_is_null: true}}) {
			id
			source_id
			destination_id
			c2_profile_id
			operation_id
			start_timestamp
			end_timestamp
		}
	}`
	raw, err := setup.MythicClient.ExecuteRawGraphQL(setup.Ctx, q, map[string]interface{}{"op": operationID})
	require.NoError(t, err)
	rows, _ := raw["callbackgraphedge"].([]interface{})
	out := make([]map[string]interface{}, 0, len(rows))
	for _, r := range rows {
		m, _ := r.(map[string]interface{})
		if m != nil {
			out = append(out, m)
		}
	}
	return out
}

func activeGraphEdgeIDs(edges []map[string]interface{}) map[int]bool {
	ids := make(map[int]bool, len(edges))
	for _, e := range edges {
		ids[mapInt(e, "id")] = true
	}
	return ids
}

// TestE2E_Callbacks_GetAllCallbacks tests listing all callbacks
func TestE2E_Callbacks_GetAllCallbacks(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)

	result, err := setup.CallMCPTool("mythic_get_all_callbacks", map[string]interface{}{})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_all_callbacks")
	require.NotEmpty(t, content, "expected callbacks in the operation")
	requireItemsWithOperationID(t, "mythic_get_all_callbacks", content, operationID, "all_callbacks")
	first := firstItemForOperation(content, operationID)
	require.NotNil(t, first, "expected a callback in test operation %d", operationID)
	assert.NotZero(t, mapInt(first, "display_id"))
	logEvidence(t, "mythic_get_all_callbacks", append([]any{"operation_id", operationID, "session_operation_id", operationID, "count", len(content)}, callbackEvidenceFields(first)...)...)
}

// TestE2E_Callbacks_GetActiveCallbacks tests listing active callbacks
func TestE2E_Callbacks_GetActiveCallbacks(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)

	result, err := setup.CallMCPTool("mythic_get_active_callbacks", map[string]interface{}{})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_active_callbacks")
	require.NotEmpty(t, content, "expected active callbacks in the operation")
	requireItemsWithOperationID(t, "mythic_get_active_callbacks", content, operationID, "active_callbacks")
	first := firstItemForOperation(content, operationID)
	require.NotNil(t, first, "expected an active callback in test operation %d", operationID)
	assert.True(t, mapBool(first, "active"))
	logEvidence(t, "mythic_get_active_callbacks", append([]any{"operation_id", operationID, "session_operation_id", operationID, "count", len(content)}, callbackEvidenceFields(first)...)...)
}

// TestE2E_Callbacks_GetCallback tests getting specific callback
func TestE2E_Callbacks_GetCallback(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)

	allCallbacks, ok := requireCallbacksOrReturn(t, setup, 1)
	if !ok {
		return
	}
	callback := allCallbacks[0]
	requireCallbackInOperation(t, callback, operationID)

	result, err := setup.CallMCPTool("mythic_get_callback", map[string]interface{}{
		"callback_id": callback.DisplayID,
	})
	require.NoError(t, err)
	meta := requireMetadataMap(t, result, "mythic_get_callback")
	assert.Equal(t, callback.DisplayID, mapInt(meta, "display_id"))
	assert.Equal(t, callback.ID, mapInt(meta, "id"))
	assert.Equal(t, callback.Host, mapString(meta, "host"))
	assert.Equal(t, callback.User, mapString(meta, "user"))
	assert.Equal(t, operationID, mapInt(meta, "operation_id"))
	logEvidence(t, "mythic_get_callback", append([]any{"operation_id", operationID, "session_operation_id", operationID}, callbackEvidenceFields(meta)...)...)
}

// TestE2E_Callbacks_UpdateCallback tests updating callback properties and
// restores the original description afterwards.
func TestE2E_Callbacks_UpdateCallback(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	allCallbacks, ok := requireCallbacksOrReturn(t, setup, 1)
	if !ok {
		return
	}
	callback := allCallbacks[0]
	originalDescription := callback.Description
	newDescription := fmt.Sprintf("Updated via E2E test %d", time.Now().UnixNano())
	restored := false
	t.Cleanup(func() {
		if restored {
			return
		}
		restored = true
		_, err := setup.CallMCPTool("mythic_update_callback", map[string]interface{}{
			"callback_id": callback.DisplayID,
			"description": originalDescription,
		})
		if err != nil {
			t.Logf("WARNING: failed to restore callback %d description: %v", callback.DisplayID, err)
			return
		}
		logEvidence(t, "restore_callback_description", "callback", callback.DisplayID, "description", originalDescription)
	})

	updateResult, err := setup.CallMCPTool("mythic_update_callback", map[string]interface{}{
		"callback_id": callback.DisplayID,
		"description": newDescription,
	})
	require.NoError(t, err)
	updateMeta := requireMetadataMap(t, updateResult, "mythic_update_callback")
	assert.True(t, mapBool(updateMeta, "success"))
	assert.Equal(t, callback.DisplayID, mapInt(updateMeta, "callback_id"))

	persisted, err := setup.MythicClient.GetCallbackByID(setup.Ctx, callback.DisplayID)
	require.NoError(t, err)
	assert.Equal(t, newDescription, persisted.Description)
	logEvidence(t, "mythic_update_callback",
		"callback", callback.DisplayID,
		"success", mapBool(updateMeta, "success"),
		"old_description", originalDescription,
		"new_description", persisted.Description)

	// Explicitly restore now and verify via SDK; cleanup becomes a no-op.
	restoreRes, err := setup.CallMCPTool("mythic_update_callback", map[string]interface{}{
		"callback_id": callback.DisplayID,
		"description": originalDescription,
	})
	require.NoError(t, err)
	restoreMeta := requireMetadataMap(t, restoreRes, "mythic_update_callback")
	assert.True(t, mapBool(restoreMeta, "success"))
	restoredCB, err := setup.MythicClient.GetCallbackByID(setup.Ctx, callback.DisplayID)
	require.NoError(t, err)
	assert.Equal(t, originalDescription, restoredCB.Description)
	restored = true
	logEvidence(t, "mythic_update_callback",
		"callback", callback.DisplayID,
		"restored_description", restoredCB.Description,
		"restore_success", mapBool(restoreMeta, "success"))
}

// TestE2E_Callbacks_GetLoadedCommands tests getting loaded commands
func TestE2E_Callbacks_GetLoadedCommands(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)

	cb := selectSeededCallback(t, setup)
	requireCallbackInOperation(t, cb, operationID)

	result, err := setup.CallMCPTool("mythic_get_loaded_commands", map[string]interface{}{
		"callback_id": cb.DisplayID,
	})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_loaded_commands")
	require.NotEmpty(t, content, "seeded callback %d should have loaded commands", cb.DisplayID)
	requireItemsInOperation(t, "mythic_get_loaded_commands", content, operationID, "loaded_commands")

	names := make([]string, 0, 5)
	for i := 0; i < len(content) && i < 5; i++ {
		item := itemMap(content, i)
		nested, _ := item["command"].(map[string]interface{})
		require.NotNil(t, nested)
		names = append(names, mapString(nested, "cmd"))
	}
	logEvidence(t, "mythic_get_loaded_commands",
		"callback", cb.DisplayID,
		"operation_id", operationID,
		"session_operation_id", operationID,
		"count", len(content),
		"first_commands", names)
}

// TestE2E_Callbacks_ExportImportConfig tests callback config export
func TestE2E_Callbacks_ExportImportConfig(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	allCallbacks, ok := requireCallbacksOrReturn(t, setup, 1)
	if !ok {
		return
	}
	callback := allCallbacks[0]

	exportResult, err := setup.CallMCPTool("mythic_export_callback_config", map[string]interface{}{
		"callback_id": callback.DisplayID,
	})
	require.NoError(t, err)
	exportMeta := requireMetadataMap(t, exportResult, "mythic_export_callback_config")
	assert.Equal(t, callback.DisplayID, mapInt(exportMeta, "callback_id"))
	configStr := mapString(exportMeta, "config")
	require.NotEmpty(t, configStr, "Config should not be empty")
	assert.Equal(t, len(configStr), mapInt(exportMeta, "size"))

	var parsed map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(configStr), &parsed), "exported config must be valid JSON")
	require.NotEmpty(t, parsed, "exported config should have fields")
	keys := make([]string, 0, len(parsed))
	for k := range parsed {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	logEvidence(t, "mythic_export_callback_config",
		"callback", callback.DisplayID,
		"config_len", len(configStr),
		"size_metadata", mapInt(exportMeta, "size"),
		"valid_json", true,
		"top_level_keys", keys)
}

// TestE2E_Callbacks_GetCallbackTokens tests getting callback tokens
func TestE2E_Callbacks_GetCallbackTokens(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)

	allCallbacks, ok := requireCallbacksOrReturn(t, setup, 1)
	if !ok {
		return
	}
	callback := allCallbacks[0]
	requireCallbackInOperation(t, callback, operationID)

	result, err := setup.CallMCPTool("mythic_get_callback_tokens", map[string]interface{}{
		"callback_id": callback.DisplayID,
	})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_callback_tokens")
	requireItemsInOperation(t, "mythic_get_callback_tokens", content, operationID, "callback_tokens")
	fields := []any{"callback", callback.DisplayID, "operation_id", operationID, "count", len(content)}
	if len(content) > 0 {
		first := itemMap(content, 0)
		fields = append(fields, "first_token_id", mapGet(first, "id"), "first_token_callback_id", mapGet(first, "callback_id"), "first_token_operation_id", mapGet(first, "operation_id"))
	}
	logEvidence(t, "mythic_get_callback_tokens", fields...)
}

// TestE2E_Callbacks_GraphEdges tests P2P callback graph management
func TestE2E_Callbacks_GraphEdges(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)

	cbs, ok := requireActiveCallbacksOrReturn(t, setup, 2)
	if !ok {
		return
	}
	source := cbs[0]
	dest := cbs[1]

	beforeEdges := queryActiveCallbackGraphEdges(t, setup, operationID)
	beforeIDs := activeGraphEdgeIDs(beforeEdges)

	addResult, err := setup.CallMCPTool("mythic_add_callback_edge", map[string]interface{}{
		"source_id":       source.DisplayID,
		"destination_id":  dest.DisplayID,
		"c2_profile_name": "http",
	})
	require.NoError(t, err, "adding a graph edge between seeded callbacks via http should succeed")
	addMeta := requireMetadataMap(t, addResult, "mythic_add_callback_edge")
	assert.True(t, mapBool(addMeta, "success"))

	afterEdges := queryActiveCallbackGraphEdges(t, setup, operationID)
	var newEdgeID int
	for _, edge := range afterEdges {
		id := mapInt(edge, "id")
		if beforeIDs[id] {
			continue
		}
		// The backend stores internal callback database IDs in graph edges.
		src := mapInt(edge, "source_id")
		dst := mapInt(edge, "destination_id")
		if (src == source.ID && dst == dest.ID) || (src == dest.ID && dst == source.ID) {
			newEdgeID = id
			break
		}
	}
	require.NotZero(t, newEdgeID, "expected a new active graph edge row after add (before=%d after=%d)", len(beforeEdges), len(afterEdges))

	removed := false
	t.Cleanup(func() {
		if removed {
			return
		}
		_, rerr := setup.CallMCPTool("mythic_remove_callback_edge", map[string]interface{}{"edge_id": newEdgeID})
		if rerr != nil {
			t.Logf("WARNING: failed to clean up graph edge %d: %v", newEdgeID, rerr)
		}
	})

	removeResult, err := setup.CallMCPTool("mythic_remove_callback_edge", map[string]interface{}{
		"edge_id": newEdgeID,
	})
	require.NoError(t, err)
	removeMeta := requireMetadataMap(t, removeResult, "mythic_remove_callback_edge")
	assert.True(t, mapBool(removeMeta, "success"))
	assert.Equal(t, newEdgeID, mapInt(removeMeta, "edge_id"))
	removed = true

	finalEdges := queryActiveCallbackGraphEdges(t, setup, operationID)
	finalIDs := activeGraphEdgeIDs(finalEdges)
	assert.False(t, finalIDs[newEdgeID], "removed edge %d should no longer be active", newEdgeID)
	logEvidence(t, "mythic_add_callback_edge+mythic_remove_callback_edge",
		"operation_id", operationID,
		"source_display_id", source.DisplayID,
		"dest_display_id", dest.DisplayID,
		"source_internal_id", source.ID,
		"dest_internal_id", dest.ID,
		"before_active_edges", len(beforeEdges),
		"new_edge_id", newEdgeID,
		"after_add_active_edges", len(afterEdges),
		"edge_removed", removed,
		"final_active_edges", len(finalEdges),
		"new_edge_active_after_remove", finalIDs[newEdgeID])
}

// TestE2E_Callbacks_ErrorHandling tests error scenarios
func TestE2E_Callbacks_ErrorHandling(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	_, err := setup.CallMCPTool("mythic_get_callback", map[string]interface{}{
		"callback_id": 999999,
	})
	assertToolError(t, "mythic_get_callback", err, "not_found")

	_, err = setup.CallMCPTool("mythic_update_callback", map[string]interface{}{
		"callback_id": 999999,
		"description": "Should fail",
	})
	assertToolError(t, "mythic_update_callback", err, "not_found")

	_, err = setup.CallMCPTool("mythic_get_loaded_commands", map[string]interface{}{
		"callback_id": 999999,
	})
	assertToolError(t, "mythic_get_loaded_commands", err, "not_found")

	_, err = setup.CallMCPTool("mythic_export_callback_config", map[string]interface{}{
		"callback_id": 999999,
	})
	assertToolError(t, "mythic_export_callback_config", err, "not_found")
}

// TestE2E_Callbacks_FullWorkflow tests complete callback workflow
func TestE2E_Callbacks_FullWorkflow(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)

	allResult, err := setup.CallMCPTool("mythic_get_all_callbacks", map[string]interface{}{})
	require.NoError(t, err)
	allCallbacks := requireContentList(t, allResult, "mythic_get_all_callbacks")
	require.NotEmpty(t, allCallbacks)
	requireItemsWithOperationID(t, "mythic_get_all_callbacks", allCallbacks, operationID, "all_callbacks")

	activeResult, err := setup.CallMCPTool("mythic_get_active_callbacks", map[string]interface{}{})
	require.NoError(t, err)
	activeCallbacks := requireContentList(t, activeResult, "mythic_get_active_callbacks")
	require.NotEmpty(t, activeCallbacks)
	requireItemsWithOperationID(t, "mythic_get_active_callbacks", activeCallbacks, operationID, "active_callbacks")

	callbacks, ok := requireCallbacksOrReturn(t, setup, 1)
	if !ok {
		return
	}
	callback := callbacks[0]
	requireCallbackInOperation(t, callback, operationID)
	originalDescription := callback.Description
	workflowDescription := "Workflow test callback"
	restored := false
	t.Cleanup(func() {
		if restored {
			return
		}
		restored = true
		_, rerr := setup.CallMCPTool("mythic_update_callback", map[string]interface{}{
			"callback_id": callback.DisplayID,
			"description": originalDescription,
		})
		if rerr != nil {
			t.Logf("WARNING: failed to restore callback %d description: %v", callback.DisplayID, rerr)
		}
	})

	getResult, err := setup.CallMCPTool("mythic_get_callback", map[string]interface{}{
		"callback_id": callback.DisplayID,
	})
	require.NoError(t, err)
	getMeta := requireMetadataMap(t, getResult, "mythic_get_callback")
	assert.Equal(t, callback.DisplayID, mapInt(getMeta, "display_id"))
	assert.Equal(t, operationID, mapInt(getMeta, "operation_id"))

	updateResult, err := setup.CallMCPTool("mythic_update_callback", map[string]interface{}{
		"callback_id": callback.DisplayID,
		"description": workflowDescription,
	})
	require.NoError(t, err)
	updateMeta := requireMetadataMap(t, updateResult, "mythic_update_callback")
	assert.True(t, mapBool(updateMeta, "success"))

	cmdsResult, err := setup.CallMCPTool("mythic_get_loaded_commands", map[string]interface{}{
		"callback_id": callback.DisplayID,
	})
	require.NoError(t, err)
	cmds := requireContentList(t, cmdsResult, "mythic_get_loaded_commands")
	require.NotEmpty(t, cmds)
	requireItemsInOperation(t, "mythic_get_loaded_commands", cmds, operationID, "loaded_commands")

	tokensResult, err := setup.CallMCPTool("mythic_get_callback_tokens", map[string]interface{}{
		"callback_id": callback.DisplayID,
	})
	require.NoError(t, err)
	tokens := requireContentList(t, tokensResult, "mythic_get_callback_tokens")
	requireItemsInOperation(t, "mythic_get_callback_tokens", tokens, operationID, "callback_tokens")

	exportResult, err := setup.CallMCPTool("mythic_export_callback_config", map[string]interface{}{
		"callback_id": callback.DisplayID,
	})
	require.NoError(t, err)
	exportMeta := requireMetadataMap(t, exportResult, "mythic_export_callback_config")
	configStr := mapString(exportMeta, "config")
	require.NotEmpty(t, configStr)
	var parsed map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(configStr), &parsed))

	finalCB, err := setup.MythicClient.GetCallbackByID(setup.Ctx, callback.DisplayID)
	require.NoError(t, err)
	assert.Equal(t, workflowDescription, finalCB.Description)

	logEvidence(t, "callbacks_full_workflow",
		"operation_id", operationID,
		"session_operation_id", operationID,
		"all_callbacks", len(allCallbacks),
		"active_callbacks", len(activeCallbacks),
		"callback", callback.DisplayID,
		"callback_operation_id", mapInt(getMeta, "operation_id"),
		"host", callback.Host,
		"user", callback.User,
		"loaded_commands", len(cmds),
		"tokens", len(tokens),
		"config_len", len(configStr),
		"config_valid_json", true,
		"updated_description", finalCB.Description)

	// Restore explicitly and verify.
	restoreRes, err := setup.CallMCPTool("mythic_update_callback", map[string]interface{}{
		"callback_id": callback.DisplayID,
		"description": originalDescription,
	})
	require.NoError(t, err)
	restoreMeta := requireMetadataMap(t, restoreRes, "mythic_update_callback")
	assert.True(t, mapBool(restoreMeta, "success"))
	restoredCB, err := setup.MythicClient.GetCallbackByID(setup.Ctx, callback.DisplayID)
	require.NoError(t, err)
	assert.Equal(t, originalDescription, restoredCB.Description)
	restored = true
	logEvidence(t, "mythic_update_callback",
		"callback", callback.DisplayID,
		"restored_description", restoredCB.Description)
}
