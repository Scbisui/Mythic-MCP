//go:build integration && e2e
// +build integration,e2e

package integration

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func payloadTypeNameFromMap(m map[string]interface{}) string {
	if nested, ok := m["payloadtype"].(map[string]interface{}); ok {
		return mapString(nested, "name")
	}
	return mapString(m, "payload_type")
}

func payloadEvidenceFields(m map[string]interface{}) []any {
	return []any{
		"payload_id", mapGet(m, "id"),
		"payload_uuid", mapGet(m, "uuid"),
		"payload_type", payloadTypeNameFromMap(m),
		"os", mapGet(m, "os"),
		"description", mapGet(m, "description"),
		"build_phase", mapGet(m, "build_phase"),
		"build_message", mapGet(m, "build_message"),
		"deleted", mapGet(m, "deleted"),
		"operation_id", mapGet(m, "operation_id"),
	}
}

func stringItems(items []interface{}) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// TestE2E_Payloads_GetPayloads tests listing all payloads
func TestE2E_Payloads_GetPayloads(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)

	seeded, ok := requireSeededPayloadOrReturn(t, setup)
	if !ok {
		return
	}

	result, err := setup.CallMCPTool("mythic_get_payloads", map[string]interface{}{})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_payloads")
	require.NotEmpty(t, content)
	requireItemsWithOperationID(t, "mythic_get_payloads", content, operationID, "payloads_list")
	require.True(t, listContainsStringField(content, "uuid", seeded.UUID),
		"selected payload %s should be present in get_payloads", seeded.UUID)

	var listed map[string]interface{}
	for _, raw := range content {
		m, _ := raw.(map[string]interface{})
		if mapString(m, "uuid") == seeded.UUID {
			listed = m
			break
		}
	}
	require.NotNil(t, listed)
	assert.Equal(t, operationID, mapInt(listed, "operation_id"))
	logEvidence(t, "mythic_get_payloads",
		append([]any{"operation_id", operationID, "session_operation_id", operationID, "count", len(content), "selected_found", true}, payloadEvidenceFields(listed)...)...)
}

// TestE2E_Payloads_GetPayload tests getting specific payload
func TestE2E_Payloads_GetPayload(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)

	seeded, ok := requireSeededPayloadOrReturn(t, setup)
	if !ok {
		return
	}

	result, err := setup.CallMCPTool("mythic_get_payload", map[string]interface{}{
		"payload_uuid": seeded.UUID,
	})
	require.NoError(t, err)
	meta := requireMetadataMap(t, result, "mythic_get_payload")
	assert.Equal(t, seeded.UUID, mapString(meta, "uuid"))
	assert.Equal(t, seeded.ID, mapInt(meta, "id"))
	assert.Equal(t, operationID, mapInt(meta, "operation_id"))
	logEvidence(t, "mythic_get_payload", append([]any{"operation_id", operationID, "session_operation_id", operationID}, payloadEvidenceFields(meta)...)...)
}

// TestE2E_Payloads_GetPayloadTypes tests listing payload types
func TestE2E_Payloads_GetPayloadTypes(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	result, err := setup.CallMCPTool("mythic_get_payload_types", map[string]interface{}{})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_payload_types")
	require.NotEmpty(t, content, "expected payload types")

	names := make([]string, 0, len(content))
	var chosen map[string]interface{}
	for _, raw := range content {
		m, _ := raw.(map[string]interface{})
		name := mapString(m, "name")
		names = append(names, name)
		if chosen == nil || name == "poseidon" {
			if name == "poseidon" || chosen == nil {
				chosen = m
			}
		}
	}
	require.NotNil(t, chosen)
	assert.NotZero(t, mapInt(chosen, "id"))
	assert.NotEmpty(t, mapString(chosen, "name"))
	logEvidence(t, "mythic_get_payload_types",
		"count", len(content),
		"names", names,
		"selected_type_id", mapInt(chosen, "id"),
		"selected_type_name", mapString(chosen, "name"),
		"selected_container_running", mapGet(chosen, "container_running"),
		"selected_supported_c2", mapGet(chosen, "supported_c2_profiles"))
}

// TestE2E_Payloads_CreatePayload tests creating a payload
func TestE2E_Payloads_CreatePayload(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)

	payloadUUID, createMeta := createTestPayloadWithCleanup(t, setup, fmt.Sprintf("E2E create payload %d", time.Now().UnixNano()))
	assert.Equal(t, operationID, mapInt(createMeta, "operation_id"))
	logEvidence(t, "mythic_create_payload",
		"operation_id", operationID,
		"payload_uuid", payloadUUID,
		"initial_build_phase", mapGet(createMeta, "build_phase"),
		"payload_type", payloadTypeNameFromMap(createMeta),
		"os", mapGet(createMeta, "os"))

	waitMeta := waitForPayloadSuccess(t, setup, payloadUUID, 120)
	assert.Equal(t, payloadUUID, mapString(waitMeta, "uuid"))
	assert.Equal(t, operationID, mapInt(waitMeta, "operation_id"))
	getRes, err := setup.CallMCPTool("mythic_get_payload", map[string]interface{}{
		"payload_uuid": payloadUUID,
	})
	require.NoError(t, err)
	getMeta := requireMetadataMap(t, getRes, "mythic_get_payload")
	assert.Equal(t, "success", mapString(getMeta, "build_phase"))
	assert.False(t, mapBool(getMeta, "deleted"))
	assert.Equal(t, operationID, mapInt(getMeta, "operation_id"))
	logEvidence(t, "mythic_wait_for_payload", append([]any{"operation_id", operationID, "session_operation_id", operationID}, payloadEvidenceFields(getMeta)...)...)

	deleteRes, err := setup.CallMCPTool("mythic_delete_payload", map[string]interface{}{
		"payload_uuid": payloadUUID,
	})
	require.NoError(t, err)
	deleteMeta := requireMetadataMap(t, deleteRes, "mythic_delete_payload")
	assert.True(t, mapBool(deleteMeta, "success"))
	persisted, err := setup.MythicClient.GetPayloadByUUID(setup.Ctx, payloadUUID)
	require.NoError(t, err)
	assert.True(t, persisted.Deleted)
	logEvidence(t, "mythic_delete_payload",
		"payload_uuid", payloadUUID,
		"success", mapBool(deleteMeta, "success"),
		"deleted_flag", persisted.Deleted)
}

// TestE2E_Payloads_UpdatePayload tests updating payload properties and restores
// the original description afterwards.
func TestE2E_Payloads_UpdatePayload(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	seeded, ok := requireSeededPayloadOrReturn(t, setup)
	if !ok {
		return
	}
	originalDescription := seeded.Description
	newDescription := fmt.Sprintf("Updated via E2E test %d", time.Now().UnixNano())
	restored := false
	t.Cleanup(func() {
		if restored {
			return
		}
		restored = true
		_, err := setup.CallMCPTool("mythic_update_payload", map[string]interface{}{
			"payload_uuid": seeded.UUID,
			"description":  originalDescription,
		})
		if err != nil {
			t.Logf("WARNING: failed to restore payload %s description: %v", seeded.UUID, err)
			return
		}
		logEvidence(t, "restore_payload_description", "payload_uuid", seeded.UUID, "description", originalDescription)
	})

	updateResult, err := setup.CallMCPTool("mythic_update_payload", map[string]interface{}{
		"payload_uuid": seeded.UUID,
		"description":  newDescription,
	})
	require.NoError(t, err)
	updateMeta := requireMetadataMap(t, updateResult, "mythic_update_payload")
	assert.Equal(t, seeded.UUID, mapString(updateMeta, "uuid"))
	assert.Equal(t, newDescription, mapString(updateMeta, "description"))

	payload, err := setup.MythicClient.GetPayloadByUUID(setup.Ctx, seeded.UUID)
	require.NoError(t, err)
	assert.Equal(t, newDescription, payload.Description)
	logEvidence(t, "mythic_update_payload",
		"payload_uuid", seeded.UUID,
		"old_description", originalDescription,
		"new_description", payload.Description)

	restoreRes, err := setup.CallMCPTool("mythic_update_payload", map[string]interface{}{
		"payload_uuid": seeded.UUID,
		"description":  originalDescription,
	})
	require.NoError(t, err)
	restoreMeta := requireMetadataMap(t, restoreRes, "mythic_update_payload")
	assert.Equal(t, originalDescription, mapString(restoreMeta, "description"))
	restoredPayload, err := setup.MythicClient.GetPayloadByUUID(setup.Ctx, seeded.UUID)
	require.NoError(t, err)
	assert.Equal(t, originalDescription, restoredPayload.Description)
	restored = true
	logEvidence(t, "mythic_update_payload",
		"payload_uuid", seeded.UUID,
		"restored_description", restoredPayload.Description,
		"restore_matched", restoredPayload.Description == originalDescription)
}

// TestE2E_Payloads_GetPayloadCommands tests getting payload commands
func TestE2E_Payloads_GetPayloadCommands(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	seeded, ok := requireSeededPayloadOrReturn(t, setup)
	if !ok {
		return
	}

	result, err := setup.CallMCPTool("mythic_get_payload_commands", map[string]interface{}{
		"payload_id": seeded.ID,
	})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_payload_commands")
	require.NotEmpty(t, content, "payload %d should have commands", seeded.ID)
	names := stringItems(content)
	require.NotEmpty(t, names)
	firstNames := names
	if len(firstNames) > 5 {
		firstNames = firstNames[:5]
	}
	logEvidence(t, "mythic_get_payload_commands",
		"payload_id", seeded.ID,
		"payload_uuid", seeded.UUID,
		"command_count", len(content),
		"first_commands", firstNames)
}

// TestE2E_Payloads_ExportPayloadConfig tests exporting payload config
func TestE2E_Payloads_ExportPayloadConfig(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	seeded, ok := requireSeededPayloadOrReturn(t, setup)
	if !ok {
		return
	}

	exportResult, err := setup.CallMCPTool("mythic_export_payload_config", map[string]interface{}{
		"payload_uuid": seeded.UUID,
	})
	require.NoError(t, err)
	meta := requireMetadataMap(t, exportResult, "mythic_export_payload_config")
	assert.Equal(t, seeded.UUID, mapString(meta, "payload_uuid"))
	configStr := mapString(meta, "config")
	require.NotEmpty(t, configStr, "Config should not be empty")
	assert.Equal(t, len(configStr), mapInt(meta, "size"))

	var parsed interface{}
	require.NoError(t, json.Unmarshal([]byte(configStr), &parsed), "exported config must be valid JSON")
	keyCount := 0
	if obj, ok := parsed.(map[string]interface{}); ok {
		keyCount = len(obj)
	}
	logEvidence(t, "mythic_export_payload_config",
		"payload_uuid", seeded.UUID,
		"config_len", len(configStr),
		"size_metadata", mapInt(meta, "size"),
		"valid_json", true,
		"top_level_keys", keyCount)
}

// TestE2E_Payloads_GetPayloadOnHost tests listing payloads on hosts
func TestE2E_Payloads_GetPayloadOnHost(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	operationID, ok := requireCurrentOperationIDOrReturn(t, setup)
	if !ok {
		return
	}

	result, err := setup.CallMCPTool("mythic_get_payload_on_host", map[string]interface{}{
		"operation_id": operationID,
	})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_payload_on_host")
	requireItemsInOperation(t, "mythic_get_payload_on_host", content, operationID, "payload_on_host")
	fields := []any{"operation_id", operationID, "session_operation_id", operationID, "count", len(content)}
	if len(content) > 0 {
		first := itemMap(content, 0)
		require.NotNil(t, first)
		payloadUUID := ""
		if nested, ok := first["payload"].(map[string]interface{}); ok {
			payloadUUID = mapString(nested, "uuid")
		}
		assert.Equal(t, operationID, mapInt(first, "operation_id"))
		fields = append(fields,
			"first_id", mapGet(first, "id"),
			"first_host", mapGet(first, "host"),
			"first_payload_id", mapGet(first, "payload_id"),
			"first_payload_uuid", payloadUUID,
			"first_deleted", mapGet(first, "deleted"),
			"first_operation_id", mapGet(first, "operation_id"))
	} else {
		fields = append(fields, "behavior", "no_payload_on_host_records")
	}
	logEvidence(t, "mythic_get_payload_on_host", fields...)
}

// TestE2E_Payloads_DownloadPayload tests downloading a payload
func TestE2E_Payloads_DownloadPayload(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	seeded, ok := requireSeededPayloadOrReturn(t, setup)
	if !ok {
		return
	}
	require.Equal(t, "success", seeded.BuildPhase, "selected payload should be built")

	downloadResult, err := setup.CallMCPTool("mythic_download_payload", map[string]interface{}{
		"payload_uuid": seeded.UUID,
	})
	require.NoError(t, err)
	meta := requireMetadataMap(t, downloadResult, "mythic_download_payload")
	payloadData := mapString(meta, "payload_data")
	require.NotEmpty(t, payloadData, "payload_data should be present in base64 mode")
	decoded, err := base64.StdEncoding.DecodeString(payloadData)
	require.NoError(t, err, "payload_data should be valid base64")
	assert.Greater(t, len(decoded), 0)
	assert.Equal(t, len(decoded), mapInt(meta, "size_raw"))
	logEvidence(t, "mythic_download_payload",
		"payload_uuid", seeded.UUID,
		"size_raw", mapInt(meta, "size_raw"),
		"size_base64", len(payloadData),
		"decoded_len", len(decoded))
}

// TestE2E_Payloads_RebuildPayload tests rebuilding a payload
func TestE2E_Payloads_RebuildPayload(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	seeded, ok := requireSeededPayloadOrReturn(t, setup)
	if !ok {
		return
	}
	require.Equal(t, "success", seeded.BuildPhase, "selected payload should be built before rebuild")
	initialPhase := seeded.BuildPhase

	rebuildResult, err := setup.CallMCPTool("mythic_rebuild_payload", map[string]interface{}{
		"payload_uuid": seeded.UUID,
	})
	require.NoError(t, err, "rebuilding built payload should succeed")
	rebuildMeta := requireMetadataMap(t, rebuildResult, "mythic_rebuild_payload")
	rebuiltUUID := mapString(rebuildMeta, "uuid")
	require.NotEmpty(t, rebuiltUUID, "rebuild_payload must return the rebuilt payload UUID")
	if rebuiltUUID != seeded.UUID {
		t.Cleanup(func() {
			p, gerr := setup.MythicClient.GetPayloadByUUID(setup.Ctx, rebuiltUUID)
			if gerr == nil && p != nil && !p.Deleted {
				_ = setup.MythicClient.DeletePayload(setup.Ctx, rebuiltUUID)
			}
		})
	}

	finalMeta := waitForPayloadSuccess(t, setup, rebuiltUUID, 120)
	assert.Equal(t, rebuiltUUID, mapString(finalMeta, "uuid"), "wait result should match rebuilt payload UUID")
	persisted, err := setup.MythicClient.GetPayloadByUUID(setup.Ctx, rebuiltUUID)
	require.NoError(t, err)
	assert.Equal(t, "success", persisted.BuildPhase)
	seedAfter, seedErr := setup.MythicClient.GetPayloadByUUID(setup.Ctx, seeded.UUID)
	seedExists := seedErr == nil && seedAfter != nil
	seedDeleted := seedExists && seedAfter.Deleted

	logEvidence(t, "mythic_rebuild_payload+mythic_wait_for_payload",
		"payload_uuid", seeded.UUID,
		"rebuilt_payload_uuid", rebuiltUUID,
		"rebuilt_new_uuid", rebuiltUUID != seeded.UUID,
		"initial_build_phase", initialPhase,
		"rebuild_returned_phase", mapGet(rebuildMeta, "build_phase"),
		"final_build_phase", persisted.BuildPhase,
		"seed_still_exists", seedExists,
		"seed_deleted_after", seedDeleted,
		"final_build_message", persisted.BuildMessage)
}

// TestE2E_Payloads_WaitForPayload tests waiting for payload build
func TestE2E_Payloads_WaitForPayload(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	seeded, ok := requireSeededPayloadOrReturn(t, setup)
	if !ok {
		return
	}
	require.Equal(t, "success", seeded.BuildPhase, "selected seeded payload should already be built")

	waitResult, err := setup.CallMCPTool("mythic_wait_for_payload", map[string]interface{}{
		"payload_uuid": seeded.UUID,
		"timeout":      30,
	})
	require.NoError(t, err, "waiting for an already-built payload should succeed")
	meta := requireMetadataMap(t, waitResult, "mythic_wait_for_payload")
	assert.Equal(t, seeded.UUID, mapString(meta, "uuid"))
	assert.Equal(t, "success", mapString(meta, "build_phase"))
	assert.False(t, mapBool(meta, "deleted"))
	logEvidence(t, "mythic_wait_for_payload", append([]any{"timeout", 30}, payloadEvidenceFields(meta)...)...)
}

// TestE2E_Payloads_DeletePayload tests deleting a payload
func TestE2E_Payloads_DeletePayload(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	payloadUUID, _ := createTestPayloadWithCleanup(t, setup, fmt.Sprintf("E2E delete payload %d", time.Now().UnixNano()))
	waitForPayloadSuccess(t, setup, payloadUUID, 120)

	deleteResult, err := setup.CallMCPTool("mythic_delete_payload", map[string]interface{}{
		"payload_uuid": payloadUUID,
	})
	require.NoError(t, err)
	deleteMeta := requireMetadataMap(t, deleteResult, "mythic_delete_payload")
	assert.True(t, mapBool(deleteMeta, "success"))
	assert.Equal(t, payloadUUID, mapString(deleteMeta, "payload_uuid"))

	persisted, err := setup.MythicClient.GetPayloadByUUID(setup.Ctx, payloadUUID)
	require.NoError(t, err)
	assert.True(t, persisted.Deleted, "deleted payload should report deleted=true")

	logEvidence(t, "mythic_delete_payload",
		"payload_uuid", payloadUUID,
		"success", mapBool(deleteMeta, "success"),
		"deleted_flag", persisted.Deleted,
		"build_phase", persisted.BuildPhase)
}

// TestE2E_Payloads_ErrorHandling tests error scenarios
func TestE2E_Payloads_ErrorHandling(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	_, err := setup.CallMCPTool("mythic_get_payload", map[string]interface{}{
		"payload_uuid": "non-existent-uuid",
	})
	assertToolError(t, "mythic_get_payload", err, "not_found")

	_, err = setup.CallMCPTool("mythic_update_payload", map[string]interface{}{
		"payload_uuid": "non-existent-uuid",
		"description":  "Should fail",
	})
	assertToolError(t, "mythic_update_payload", err, "")

	_, err = setup.CallMCPTool("mythic_download_payload", map[string]interface{}{
		"payload_uuid": "non-existent-uuid",
	})
	assertToolError(t, "mythic_download_payload", err, "not_found")

	_, err = setup.CallMCPTool("mythic_delete_payload", map[string]interface{}{
		"payload_uuid": "non-existent-uuid",
	})
	assertToolError(t, "mythic_delete_payload", err, "")
}

// TestE2E_Payloads_FullWorkflow tests complete payload workflow
func TestE2E_Payloads_FullWorkflow(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	typesResult, err := setup.CallMCPTool("mythic_get_payload_types", map[string]interface{}{})
	require.NoError(t, err)
	typesContent := requireContentList(t, typesResult, "mythic_get_payload_types")
	require.NotEmpty(t, typesContent)

	allResult, err := setup.CallMCPTool("mythic_get_payloads", map[string]interface{}{})
	require.NoError(t, err)
	allPayloads := requireContentList(t, allResult, "mythic_get_payloads")
	require.NotEmpty(t, allPayloads)

	seeded, ok := requireSeededPayloadOrReturn(t, setup)
	if !ok {
		return
	}
	originalDescription := seeded.Description
	newDescription := "Workflow test payload"
	restored := false
	t.Cleanup(func() {
		if restored {
			return
		}
		restored = true
		_, rerr := setup.CallMCPTool("mythic_update_payload", map[string]interface{}{
			"payload_uuid": seeded.UUID,
			"description":  originalDescription,
		})
		if rerr != nil {
			t.Logf("WARNING: failed to restore payload %s description: %v", seeded.UUID, rerr)
		}
	})

	getResult, err := setup.CallMCPTool("mythic_get_payload", map[string]interface{}{
		"payload_uuid": seeded.UUID,
	})
	require.NoError(t, err)
	getMeta := requireMetadataMap(t, getResult, "mythic_get_payload")
	assert.Equal(t, seeded.UUID, mapString(getMeta, "uuid"))

	updateResult, err := setup.CallMCPTool("mythic_update_payload", map[string]interface{}{
		"payload_uuid": seeded.UUID,
		"description":  newDescription,
	})
	require.NoError(t, err)
	updateMeta := requireMetadataMap(t, updateResult, "mythic_update_payload")
	assert.Equal(t, newDescription, mapString(updateMeta, "description"))

	cmdsResult, err := setup.CallMCPTool("mythic_get_payload_commands", map[string]interface{}{
		"payload_id": seeded.ID,
	})
	require.NoError(t, err)
	cmds := requireContentList(t, cmdsResult, "mythic_get_payload_commands")
	require.NotEmpty(t, cmds)

	exportResult, err := setup.CallMCPTool("mythic_export_payload_config", map[string]interface{}{
		"payload_uuid": seeded.UUID,
	})
	require.NoError(t, err)
	exportMeta := requireMetadataMap(t, exportResult, "mythic_export_payload_config")
	configStr := mapString(exportMeta, "config")
	require.NotEmpty(t, configStr)
	var parsed interface{}
	require.NoError(t, json.Unmarshal([]byte(configStr), &parsed))

	downloadResult, err := setup.CallMCPTool("mythic_download_payload", map[string]interface{}{
		"payload_uuid": seeded.UUID,
	})
	require.NoError(t, err)
	downloadMeta := requireMetadataMap(t, downloadResult, "mythic_download_payload")
	decoded, err := base64.StdEncoding.DecodeString(mapString(downloadMeta, "payload_data"))
	require.NoError(t, err)
	require.Greater(t, len(decoded), 0)

	finalPayload, err := setup.MythicClient.GetPayloadByUUID(setup.Ctx, seeded.UUID)
	require.NoError(t, err)
	assert.Equal(t, newDescription, finalPayload.Description)

	logEvidence(t, "payloads_full_workflow",
		"types", len(typesContent),
		"payloads", len(allPayloads),
		"payload_uuid", seeded.UUID,
		"payload_type", payloadTypeNameFromMap(getMeta),
		"os", mapString(getMeta, "os"),
		"build_phase", mapString(getMeta, "build_phase"),
		"updated_description", finalPayload.Description,
		"commands", len(cmds),
		"config_len", len(configStr),
		"config_valid_json", true,
		"downloaded_bytes", len(decoded))

	restoreRes, err := setup.CallMCPTool("mythic_update_payload", map[string]interface{}{
		"payload_uuid": seeded.UUID,
		"description":  originalDescription,
	})
	require.NoError(t, err)
	restoreMeta := requireMetadataMap(t, restoreRes, "mythic_update_payload")
	assert.Equal(t, originalDescription, mapString(restoreMeta, "description"))
	restoredPayload, err := setup.MythicClient.GetPayloadByUUID(setup.Ctx, seeded.UUID)
	require.NoError(t, err)
	assert.Equal(t, originalDescription, restoredPayload.Description)
	restored = true
	logEvidence(t, "mythic_update_payload",
		"payload_uuid", seeded.UUID,
		"restored_description", restoredPayload.Description)
}
