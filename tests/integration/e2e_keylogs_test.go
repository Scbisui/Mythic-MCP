//go:build integration && e2e
// +build integration,e2e

package integration

import (
	"testing"

	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func keylogEvidenceFields(k map[string]interface{}) []any {
	return []any{
		"keylog_id", mapGet(k, "id"),
		"task_id", mapGet(k, "task_id"),
		"callback_id", mapGet(k, "callback_id"),
		"operation_id", mapGet(k, "operation_id"),
		"window", mapGet(k, "window"),
		"user", mapGet(k, "user"),
		"keystrokes_len", len(mapString(k, "keystrokes")),
	}
}

func findCallbackWithKeylogs(t *testing.T, setup *MCPTestSetup) (*types.Callback, []*types.Keylog) {
	t.Helper()
	cbs, ok := requireActiveCallbacksOrReturn(t, setup, 1)
	if !ok || len(cbs) == 0 {
		return nil, nil
	}
	for _, cb := range cbs {
		keylogs, err := setup.MythicClient.GetKeylogsByCallback(setup.Ctx, cb.ID)
		if err == nil && len(keylogs) > 0 {
			return cb, keylogs
		}
	}
	return cbs[0], nil
}

// TestE2E_Keylogs_GetKeylogs tests listing keylogs scoped to the current operation
func TestE2E_Keylogs_GetKeylogs(t *testing.T) {
	setup := SetupE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)

	result, err := setup.CallMCPTool("mythic_get_keylogs", map[string]interface{}{})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_keylogs")
	requireItemsScopedToOperation(t, "mythic_get_keylogs", content, operationID, "all_keylogs")

	fields := []any{
		"operation_id", operationID,
		"pinned_operation_id", operationID,
		"returned_count", len(content),
	}
	if len(content) > 0 {
		first := itemMap(content, 0)
		require.NotNil(t, first)
		require.NotZero(t, mapInt(first, "id"))
		assert.Equal(t, operationID, mapInt(first, "operation_id"))
		fields = append(fields, keylogEvidenceFields(first)...)
	} else {
		cb := selectSeededCallback(t, setup)
		requireCallbackInOperation(t, cb, operationID)
		capability, available := keylogCapability(t, setup, cb)
		requireKeylogCapabilityLimitation(t, capability, available)
		fields = append(fields,
			"capability_reason", capability,
			"capability_available", available,
			"behavior", "capability_unavailable")
	}
	logEvidence(t, "mythic_get_keylogs", fields...)
}

// TestE2E_Keylogs_GetKeylogsByCallback tests listing keylogs by callback
func TestE2E_Keylogs_GetKeylogsByCallback(t *testing.T) {
	setup := SetupE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)
	cb, _ := findCallbackWithKeylogs(t, setup)
	requireCallbackInOperation(t, cb, operationID)

	result, err := setup.CallMCPTool("mythic_get_keylogs_by_callback", map[string]interface{}{
		"callback_id": cb.DisplayID,
	})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_keylogs_by_callback")
	requireItemsScopedToOperation(t, "mythic_get_keylogs_by_callback", content, operationID, "callback_keylogs")

	fields := []any{"callback", cb.DisplayID, "operation_id", operationID, "count", len(content)}
	if len(content) > 0 {
		first := itemMap(content, 0)
		require.NotNil(t, first)
		assert.Equal(t, cb.ID, mapInt(first, "callback_id"))
		assert.Equal(t, operationID, mapInt(first, "operation_id"))
		fields = append(fields, keylogEvidenceFields(first)...)
	} else {
		capability, available := keylogCapability(t, setup, cb)
		requireKeylogCapabilityLimitation(t, capability, available)
		fields = append(fields,
			"capability_reason", capability,
			"capability_available", available,
			"behavior", "capability_unavailable")
	}
	logEvidence(t, "mythic_get_keylogs_by_callback", fields...)
}

// TestE2E_Keylogs_ErrorHandling tests error scenarios
func TestE2E_Keylogs_ErrorHandling(t *testing.T) {
	setup := SetupE2ETest(t)

	_, err := setup.CallMCPTool("mythic_get_keylogs_by_callback", map[string]interface{}{
		"callback_id": 999999,
	})
	assertToolError(t, "mythic_get_keylogs_by_callback", err, "not_found")
}

// TestE2E_Keylogs_FullWorkflow tests complete keylog workflow
func TestE2E_Keylogs_FullWorkflow(t *testing.T) {
	setup := SetupE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)

	allKeylogsResult, err := setup.CallMCPTool("mythic_get_keylogs", map[string]interface{}{})
	require.NoError(t, err)
	allContent := requireContentList(t, allKeylogsResult, "mythic_get_keylogs")
	requireItemsScopedToOperation(t, "mythic_get_keylogs", allContent, operationID, "all_keylogs")

	cb, _ := findCallbackWithKeylogs(t, setup)
	requireCallbackInOperation(t, cb, operationID)

	callbackKeylogsResult, err := setup.CallMCPTool("mythic_get_keylogs_by_callback", map[string]interface{}{
		"callback_id": cb.DisplayID,
	})
	require.NoError(t, err)
	callbackContent := requireContentList(t, callbackKeylogsResult, "mythic_get_keylogs_by_callback")
	requireItemsScopedToOperation(t, "mythic_get_keylogs_by_callback", callbackContent, operationID, "callback_keylogs")

	capability, available := keylogCapability(t, setup, cb)
	fields := []any{
		"operation_id", operationID,
		"pinned_operation_id", operationID,
		"returned_count", len(allContent),
		"callback", cb.DisplayID,
		"callback_keylog_count", len(callbackContent),
		"capability_reason", capability,
		"capability_available", available,
	}
	if len(callbackContent) > 0 {
		first := itemMap(callbackContent, 0)
		assert.Equal(t, operationID, mapInt(first, "operation_id"))
		fields = append(fields, keylogEvidenceFields(first)...)
	} else {
		requireKeylogCapabilityLimitation(t, capability, available)
		fields = append(fields, "behavior", "capability_unavailable")
	}
	logEvidence(t, "keylogs_full_workflow", fields...)
}

// TestE2E_Keylogs_KeylogDetails tests detailed keylog information via MCP tools
func TestE2E_Keylogs_KeylogDetails(t *testing.T) {
	setup := SetupE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)
	cb, _ := findCallbackWithKeylogs(t, setup)
	requireCallbackInOperation(t, cb, operationID)

	result, err := setup.CallMCPTool("mythic_get_keylogs_by_callback", map[string]interface{}{
		"callback_id": cb.DisplayID,
	})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_keylogs_by_callback")
	requireItemsScopedToOperation(t, "mythic_get_keylogs_by_callback", content, operationID, "callback_keylogs")

	if len(content) == 0 {
		capability, available := keylogCapability(t, setup, cb)
		requireKeylogCapabilityLimitation(t, capability, available)
		logEvidence(t, "mythic_get_keylogs_by_callback",
			"callback", cb.DisplayID,
			"operation_id", operationID,
			"count", 0,
			"capability_reason", capability,
			"capability_available", available,
			"behavior", "capability_unavailable",
			"os", cb.OS,
			"user", cb.User)
		return
	}

	limit := 3
	if len(content) < limit {
		limit = len(content)
	}
	for i := 0; i < limit; i++ {
		kl := itemMap(content, i)
		require.NotNil(t, kl)
		assert.NotZero(t, mapInt(kl, "id"))
		assert.Equal(t, cb.ID, mapInt(kl, "callback_id"))
		assert.Equal(t, operationID, mapInt(kl, "operation_id"))
		logEvidence(t, "mythic_get_keylogs_by_callback",
			append([]any{"callback", cb.DisplayID, "operation_id", operationID}, keylogEvidenceFields(kl)...)...)
	}
}
