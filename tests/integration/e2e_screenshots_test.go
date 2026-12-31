//go:build integration && e2e
// +build integration,e2e

package integration

import (
	"encoding/base64"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func screenshotEvidenceFields(m map[string]interface{}) []any {
	return []any{
		"screenshot_id", mapGet(m, "id"),
		"operation_id", mapGet(m, "operation_id"),
		"agent_file_id", mapGet(m, "agent_file_id"),
		"filename", mapGet(m, "filename"),
		"size", mapGet(m, "size"),
		"host", mapGet(m, "host"),
		"is_screenshot", mapGet(m, "is_screenshot"),
		"deleted", mapGet(m, "deleted"),
	}
}

func getFirstScreenshotFromCallback(t *testing.T, setup *MCPTestSetup, callbackDisplayID int) (screenshotID int, agentFileID string, hasScreenshot bool) {
	t.Helper()
	res, err := setup.CallMCPTool("mythic_get_screenshots", map[string]interface{}{
		"callback_id": callbackDisplayID,
		"limit":       10,
	})
	require.NoError(t, err)
	items := requireContentList(t, res, "mythic_get_screenshots")
	if len(items) == 0 {
		return 0, "", false
	}
	first := itemMap(items, 0)
	require.NotNil(t, first)
	screenshotID = mapInt(first, "id")
	agentFileID = mapString(first, "agent_file_id")
	return screenshotID, agentFileID, screenshotID != 0 && agentFileID != ""
}

func screenshotCapabilityEvidence(t *testing.T, tool string, cbDisplayID int, capability string, fields ...any) {
	t.Helper()
	base := []any{
		"callback", cbDisplayID,
		"capability_reason", capability,
		"behavior", "capability_unavailable",
	}
	base = append(base, fields...)
	logEvidence(t, tool, base...)
}

// TestE2E_Screenshots_GetScreenshots tests listing screenshots for a callback
func TestE2E_Screenshots_GetScreenshots(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)

	cb, ok := requireActiveCallbacksOrReturn(t, setup, 1)
	if !ok {
		return
	}
	callback := cb[0]
	requireCallbackInOperation(t, callback, operationID)
	capability, available := screenshotCapability(t, setup, callback)

	result, err := setup.CallMCPTool("mythic_get_screenshots", map[string]interface{}{
		"callback_id": callback.DisplayID,
		"limit":       10,
	})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_screenshots")
	requireRowsInOperation(t, "mythic_get_screenshots", content, operationID, "screenshots_list")
	fields := []any{
		"operation_id", operationID,
		"session_operation_id", operationID,
		"callback_operation_id", callback.OperationID,
		"callback", callback.DisplayID,
		"count", len(content),
		"capability_reason", capability,
	}
	if len(content) > 0 {
		first := itemMap(content, 0)
		fields = append(fields, screenshotEvidenceFields(first)...)
		logEvidence(t, "mythic_get_screenshots", fields...)
	} else {
		requireScreenshotCapabilityLimitation(t, capability, available)
		screenshotCapabilityEvidence(t, "mythic_get_screenshots", callback.DisplayID, capability,
			"operation_id", operationID,
			"callback_operation_id", callback.OperationID,
			"capability_available", available,
			"count", 0)
	}
}

// TestE2E_Screenshots_GetScreenshotByID tests getting a specific screenshot
func TestE2E_Screenshots_GetScreenshotByID(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)

	cb, hasScreenshot := selectCallbackWithScreenshots(t, setup)
	requireCallbackInOperation(t, cb, operationID)
	capability, available := screenshotCapability(t, setup, cb)
	screenshotID, agentFileID, hasScreenshotFromMCP := getFirstScreenshotFromCallback(t, setup, cb.DisplayID)
	hasScreenshot = hasScreenshot || hasScreenshotFromMCP

	if !hasScreenshot {
		requireScreenshotCapabilityLimitation(t, capability, available)
		_, err := setup.CallMCPTool("mythic_get_screenshot_by_id", map[string]interface{}{
			"screenshot_id": 999999,
		})
		requireToolError(t, "mythic_get_screenshot_by_id", err, "not_found")
		screenshotCapabilityEvidence(t, "mythic_get_screenshot_by_id", cb.DisplayID, capability,
			"operation_id", operationID,
			"callback_operation_id", cb.OperationID,
			"capability_available", available,
			"invalid_id", 999999)
		return
	}

	result, err := setup.CallMCPTool("mythic_get_screenshot_by_id", map[string]interface{}{
		"screenshot_id": screenshotID,
	})
	require.NoError(t, err)
	meta := requireMetadataMap(t, result, "mythic_get_screenshot_by_id")
	assert.Equal(t, screenshotID, mapInt(meta, "id"))
	assert.Equal(t, agentFileID, mapString(meta, "agent_file_id"))
	logEvidence(t, "mythic_get_screenshot_by_id", append([]any{
		"operation_id", operationID,
		"callback_operation_id", cb.OperationID,
		"callback", cb.DisplayID,
	}, screenshotEvidenceFields(meta)...)...)
}

// TestE2E_Screenshots_GetScreenshotTimeline tests getting screenshots in time range
func TestE2E_Screenshots_GetScreenshotTimeline(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)

	cb, _ := selectCallbackWithScreenshots(t, setup)
	requireCallbackInOperation(t, cb, operationID)
	capability, available := screenshotCapability(t, setup, cb)

	endTime := time.Now()
	startTime := endTime.Add(-24 * time.Hour)
	result, err := setup.CallMCPTool("mythic_get_screenshot_timeline", map[string]interface{}{
		"callback_id": cb.DisplayID,
		"start_time":  startTime.Format(time.RFC3339),
		"end_time":    endTime.Format(time.RFC3339),
	})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_screenshot_timeline")
	if len(content) > 0 {
		requireRowsInOperation(t, "mythic_get_screenshot_timeline", content, operationID, "screenshot_timeline")
	}
	fields := []any{
		"operation_id", operationID,
		"session_operation_id", operationID,
		"callback_operation_id", cb.OperationID,
		"callback", cb.DisplayID,
		"count", len(content),
		"start_time", startTime.Format(time.RFC3339),
		"end_time", endTime.Format(time.RFC3339),
		"capability_reason", capability,
	}
	if len(content) > 0 {
		first := itemMap(content, 0)
		fields = append(fields, screenshotEvidenceFields(first)...)
		logEvidence(t, "mythic_get_screenshot_timeline", fields...)
	} else {
		requireScreenshotCapabilityLimitation(t, capability, available)
		screenshotCapabilityEvidence(t, "mythic_get_screenshot_timeline", cb.DisplayID, capability,
			"operation_id", operationID,
			"callback_operation_id", cb.OperationID,
			"capability_available", available,
			"count", 0)
	}
}

func assertScreenshotBinaryResult(t *testing.T, tool string, meta map[string]interface{}, wantAgentFileID string) {
	t.Helper()
	assert.Equal(t, wantAgentFileID, mapString(meta, "agent_file_id"))
	if encoded := mapString(meta, "base64_data"); encoded != "" {
		decoded, err := base64.StdEncoding.DecodeString(encoded)
		require.NoError(t, err)
		assert.Equal(t, len(decoded), mapInt(meta, "size"))
		logEvidence(t, tool,
			"agent_file_id", wantAgentFileID,
			"size", mapInt(meta, "size"),
			"base64_len", len(encoded),
			"decoded_len", len(decoded))
		return
	}
	assert.Greater(t, mapInt(meta, "size"), 0)
	logEvidence(t, tool,
		"agent_file_id", wantAgentFileID,
		"size", mapInt(meta, "size"),
		"vended", mapGet(meta, "download_url") != nil)
}

// TestE2E_Screenshots_GetScreenshotThumbnail tests downloading thumbnail
func TestE2E_Screenshots_GetScreenshotThumbnail(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)

	cb, hasScreenshot := selectCallbackWithScreenshots(t, setup)
	requireCallbackInOperation(t, cb, operationID)
	capability, available := screenshotCapability(t, setup, cb)
	_, agentFileID, hasScreenshotFromMCP := getFirstScreenshotFromCallback(t, setup, cb.DisplayID)
	hasScreenshot = hasScreenshot || hasScreenshotFromMCP

	if !hasScreenshot {
		requireScreenshotCapabilityLimitation(t, capability, available)
		_, err := setup.CallMCPTool("mythic_get_screenshot_thumbnail", map[string]interface{}{
			"agent_file_id": "nonexistent-file-id",
		})
		requireToolError(t, "mythic_get_screenshot_thumbnail", err, "not_found")
		screenshotCapabilityEvidence(t, "mythic_get_screenshot_thumbnail", cb.DisplayID, capability,
			"operation_id", operationID,
			"callback_operation_id", cb.OperationID,
			"capability_available", available)
		return
	}

	result, err := setup.CallMCPTool("mythic_get_screenshot_thumbnail", map[string]interface{}{
		"agent_file_id": agentFileID,
	})
	require.NoError(t, err)
	meta := requireMetadataMap(t, result, "mythic_get_screenshot_thumbnail")
	assertScreenshotBinaryResult(t, "mythic_get_screenshot_thumbnail", meta, agentFileID)
}

// TestE2E_Screenshots_DownloadScreenshot tests downloading full screenshot
func TestE2E_Screenshots_DownloadScreenshot(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)

	cb, hasScreenshot := selectCallbackWithScreenshots(t, setup)
	requireCallbackInOperation(t, cb, operationID)
	capability, available := screenshotCapability(t, setup, cb)
	_, agentFileID, hasScreenshotFromMCP := getFirstScreenshotFromCallback(t, setup, cb.DisplayID)
	hasScreenshot = hasScreenshot || hasScreenshotFromMCP

	if !hasScreenshot {
		requireScreenshotCapabilityLimitation(t, capability, available)
		_, err := setup.CallMCPTool("mythic_download_screenshot", map[string]interface{}{
			"agent_file_id": "nonexistent-file-id",
		})
		requireToolError(t, "mythic_download_screenshot", err, "not_found")
		screenshotCapabilityEvidence(t, "mythic_download_screenshot", cb.DisplayID, capability,
			"operation_id", operationID,
			"callback_operation_id", cb.OperationID,
			"capability_available", available)
		return
	}

	result, err := setup.CallMCPTool("mythic_download_screenshot", map[string]interface{}{
		"agent_file_id": agentFileID,
	})
	require.NoError(t, err)
	meta := requireMetadataMap(t, result, "mythic_download_screenshot")
	assertScreenshotBinaryResult(t, "mythic_download_screenshot", meta, agentFileID)
}

// TestE2E_Screenshots_DeleteScreenshot tests screenshot delete validation
// against a disposable non-screenshot file and invalid IDs without touching
// real seed screenshots.
func TestE2E_Screenshots_DeleteScreenshot(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)

	cb := selectSeededCallback(t, setup)
	requireCallbackInOperation(t, cb, operationID)
	capability, available := screenshotCapability(t, setup, cb)

	// A freshly uploaded non-screenshot file must be rejected and preserved.
	filename := fmt.Sprintf("e2e-not-screenshot-%d.txt", time.Now().UnixNano())
	fileUUID, _ := uploadFileViaMCP(t, setup, filename, []byte("not a screenshot"))

	_, err := setup.CallMCPTool("mythic_delete_screenshot", map[string]interface{}{
		"agent_file_id": fileUUID,
	})
	requireToolError(t, "mythic_delete_screenshot(non-screenshot)", err, "validation")

	getResult, err := setup.CallMCPTool("mythic_get_file", map[string]interface{}{
		"file_id": fileUUID,
	})
	require.NoError(t, err)
	getMeta := requireMetadataMap(t, getResult, "mythic_get_file")
	assert.False(t, mapBool(getMeta, "deleted"), "rejected non-screenshot must not be deleted")

	_, err = setup.CallMCPTool("mythic_delete_screenshot", map[string]interface{}{
		"agent_file_id": "nonexistent-file-id",
	})
	requireToolError(t, "mythic_delete_screenshot(missing)", err, "not_found")

	logEvidence(t, "mythic_delete_screenshot",
		"operation_id", operationID,
		"callback_operation_id", cb.OperationID,
		"callback", cb.DisplayID,
		"non_screenshot_uuid", fileUUID,
		"non_screenshot_deleted", mapBool(getMeta, "deleted"),
		"seed_screenshots_preserved", true,
		"capability_reason", capability,
		"capability_available", available,
		"behavior", "validated_inputs_without_deleting_seed_screenshots")
}

// TestE2E_Screenshots_ErrorHandling tests error scenarios
func TestE2E_Screenshots_ErrorHandling(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	_, err := setup.CallMCPTool("mythic_get_screenshots", map[string]interface{}{
		"callback_id": 999999,
		"limit":       10,
	})
	assertToolError(t, "mythic_get_screenshots", err, "not_found")

	_, err = setup.CallMCPTool("mythic_get_screenshot_by_id", map[string]interface{}{
		"screenshot_id": 999999,
	})
	assertToolError(t, "mythic_get_screenshot_by_id", err, "not_found")

	_, err = setup.CallMCPTool("mythic_download_screenshot", map[string]interface{}{
		"agent_file_id": "nonexistent-file-id",
	})
	assertToolError(t, "mythic_download_screenshot", err, "not_found")

	_, err = setup.CallMCPTool("mythic_get_screenshot_thumbnail", map[string]interface{}{
		"agent_file_id": "nonexistent-file-id",
	})
	assertToolError(t, "mythic_get_screenshot_thumbnail", err, "not_found")
}

// TestE2E_Screenshots_FullWorkflow tests complete screenshot workflow
func TestE2E_Screenshots_FullWorkflow(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)

	cb := selectSeededCallback(t, setup)
	requireCallbackInOperation(t, cb, operationID)
	capability, available := screenshotCapability(t, setup, cb)

	screenshotsResult, err := setup.CallMCPTool("mythic_get_screenshots", map[string]interface{}{
		"callback_id": cb.DisplayID,
		"limit":       10,
	})
	require.NoError(t, err)
	screenshots := requireContentList(t, screenshotsResult, "mythic_get_screenshots")
	screenshotID, agentFileID, hasScreenshot := getFirstScreenshotFromCallback(t, setup, cb.DisplayID)
	if len(screenshots) > 0 && !hasScreenshot {
		first := itemMap(screenshots, 0)
		screenshotID = mapInt(first, "id")
		agentFileID = mapString(first, "agent_file_id")
		hasScreenshot = screenshotID != 0 && agentFileID != ""
	}

	endTime := time.Now()
	startTime := endTime.Add(-24 * time.Hour)
	if !hasScreenshot {
		requireScreenshotCapabilityLimitation(t, capability, available)
		timelineResult, err := setup.CallMCPTool("mythic_get_screenshot_timeline", map[string]interface{}{
			"callback_id": cb.DisplayID,
			"start_time":  startTime.Format(time.RFC3339),
			"end_time":    endTime.Format(time.RFC3339),
		})
		require.NoError(t, err)
		timeline := requireContentList(t, timelineResult, "mythic_get_screenshot_timeline")
		_, err = setup.CallMCPTool("mythic_get_screenshot_by_id", map[string]interface{}{"screenshot_id": 999999})
		requireToolError(t, "mythic_get_screenshot_by_id", err, "not_found")
		_, err = setup.CallMCPTool("mythic_get_screenshot_thumbnail", map[string]interface{}{"agent_file_id": "nonexistent-file-id"})
		requireToolError(t, "mythic_get_screenshot_thumbnail", err, "not_found")
		screenshotCapabilityEvidence(t, "screenshots_full_workflow", cb.DisplayID, capability,
			"operation_id", operationID,
			"callback_operation_id", cb.OperationID,
			"capability_available", available,
			"screenshots", len(screenshots),
			"timeline", len(timeline),
			"os", cb.OS,
			"user", cb.User)
		return
	}

	screenshotByIDResult, err := setup.CallMCPTool("mythic_get_screenshot_by_id", map[string]interface{}{
		"screenshot_id": screenshotID,
	})
	require.NoError(t, err)
	byIDMeta := requireMetadataMap(t, screenshotByIDResult, "mythic_get_screenshot_by_id")
	assert.Equal(t, screenshotID, mapInt(byIDMeta, "id"))

	timelineResult, err := setup.CallMCPTool("mythic_get_screenshot_timeline", map[string]interface{}{
		"callback_id": cb.DisplayID,
		"start_time":  startTime.Format(time.RFC3339),
		"end_time":    endTime.Format(time.RFC3339),
	})
	require.NoError(t, err)
	timeline := requireContentList(t, timelineResult, "mythic_get_screenshot_timeline")
	require.NotEmpty(t, timeline)
	assert.True(t, listContainsIntField(timeline, "id", screenshotID), "timeline should include screenshot %d", screenshotID)

	thumbnailResult, err := setup.CallMCPTool("mythic_get_screenshot_thumbnail", map[string]interface{}{
		"agent_file_id": agentFileID,
	})
	require.NoError(t, err)
	thumbMeta := requireMetadataMap(t, thumbnailResult, "mythic_get_screenshot_thumbnail")
	assert.Greater(t, mapInt(thumbMeta, "size"), 0)

	logEvidence(t, "screenshots_full_workflow",
		append([]any{
			"operation_id", operationID,
			"session_operation_id", operationID,
			"callback_operation_id", cb.OperationID,
			"callback", cb.DisplayID,
			"screenshots", len(screenshots),
			"timeline", len(timeline),
			"thumbnail_size", mapInt(thumbMeta, "size"),
		}, screenshotEvidenceFields(byIDMeta)...)...)
}

// TestE2E_Screenshots_ScreenshotDetails tests detailed screenshot information via MCP tools
func TestE2E_Screenshots_ScreenshotDetails(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)

	cb, _ := selectCallbackWithScreenshots(t, setup)
	requireCallbackInOperation(t, cb, operationID)
	capability, available := screenshotCapability(t, setup, cb)
	screenshotID, agentFileID, hasScreenshot := getFirstScreenshotFromCallback(t, setup, cb.DisplayID)
	if !hasScreenshot {
		requireScreenshotCapabilityLimitation(t, capability, available)
		screenshotCapabilityEvidence(t, "mythic_get_screenshots", cb.DisplayID, capability,
			"operation_id", operationID,
			"callback_operation_id", cb.OperationID,
			"capability_available", available,
			"os", cb.OS,
			"user", cb.User,
			"count", 0)
		return
	}

	byIDResult, err := setup.CallMCPTool("mythic_get_screenshot_by_id", map[string]interface{}{
		"screenshot_id": screenshotID,
	})
	require.NoError(t, err)
	byIDMeta := requireMetadataMap(t, byIDResult, "mythic_get_screenshot_by_id")
	assert.Equal(t, screenshotID, mapInt(byIDMeta, "id"))
	assert.Equal(t, agentFileID, mapString(byIDMeta, "agent_file_id"))
	assert.True(t, mapBool(byIDMeta, "is_screenshot"))
	logEvidence(t, "mythic_get_screenshot_by_id", append([]any{
		"operation_id", operationID,
		"callback_operation_id", cb.OperationID,
	}, screenshotEvidenceFields(byIDMeta)...)...)

	thumbResult, err := setup.CallMCPTool("mythic_get_screenshot_thumbnail", map[string]interface{}{
		"agent_file_id": agentFileID,
	})
	require.NoError(t, err)
	thumbMeta := requireMetadataMap(t, thumbResult, "mythic_get_screenshot_thumbnail")
	assertScreenshotBinaryResult(t, "mythic_get_screenshot_thumbnail", thumbMeta, agentFileID)
}
