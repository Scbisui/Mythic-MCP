//go:build integration && e2e
// +build integration,e2e

package integration

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func uploadFileViaMCP(t *testing.T, setup *MCPTestSetup, filename string, content []byte) (string, map[string]interface{}) {
	t.Helper()
	uploadResult, err := setup.CallMCPTool("mythic_upload_file", map[string]interface{}{
		"filename":  filename,
		"file_data": base64.StdEncoding.EncodeToString(content),
	})
	require.NoError(t, err)
	meta := requireMetadataMap(t, uploadResult, "mythic_upload_file")
	uuid := mapString(meta, "agent_file_id")
	require.NotEmpty(t, uuid, "upload should return agent_file_id")
	assert.Equal(t, filename, mapString(meta, "filename"))
	assert.Equal(t, len(content), mapInt(meta, "size"))
	t.Cleanup(func() {
		_, _ = setup.CallMCPTool("mythic_delete_file", map[string]interface{}{"file_id": uuid})
	})
	return uuid, meta
}

func decodeDownloadedFileData(t *testing.T, result map[string]interface{}) []byte {
	t.Helper()
	meta := requireMetadataMap(t, result, "mythic_download_file")
	if dataStr := mapString(meta, "file_data"); dataStr != "" {
		decoded, err := base64.StdEncoding.DecodeString(dataStr)
		require.NoError(t, err, "downloaded file_data must be valid base64")
		return decoded
	}
	require.FailNow(t, "mythic_download_file returned no file_data", "metadata keys: %v", meta)
	return nil
}

// TestE2E_Files_UploadDownloadDelete tests the complete file lifecycle
func TestE2E_Files_UploadDownloadDelete(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	testData := []byte("This is test file content from E2E tests")
	testFilename := fmt.Sprintf("e2e-file-%d.txt", time.Now().UnixNano())
	fileUUID, uploadMeta := uploadFileViaMCP(t, setup, testFilename, testData)
	logEvidence(t, "mythic_upload_file",
		"file_uuid", fileUUID,
		"filename", mapString(uploadMeta, "filename"),
		"size", mapInt(uploadMeta, "size"))

	getResult, err := setup.CallMCPTool("mythic_get_file", map[string]interface{}{
		"file_id": fileUUID,
	})
	require.NoError(t, err)
	getMeta := requireMetadataMap(t, getResult, "mythic_get_file")
	assert.Equal(t, fileUUID, mapString(getMeta, "agent_file_id"))
	assert.Equal(t, testFilename, mapString(getMeta, "filename"))
	assert.Equal(t, int64(len(testData)), int64(mapInt(getMeta, "size")))
	assert.False(t, mapBool(getMeta, "deleted"))
	logEvidence(t, "mythic_get_file",
		"file_id", mapInt(getMeta, "id"),
		"file_uuid", mapString(getMeta, "agent_file_id"),
		"filename", mapString(getMeta, "filename"),
		"size", mapGet(getMeta, "size"),
		"complete", mapGet(getMeta, "complete"),
		"deleted", mapBool(getMeta, "deleted"))

	downloadResult, err := setup.CallMCPTool("mythic_download_file", map[string]interface{}{
		"file_uuid": fileUUID,
	})
	require.NoError(t, err)
	decodedData := decodeDownloadedFileData(t, downloadResult)
	assert.Equal(t, testData, decodedData, "Downloaded content should match uploaded content")
	logEvidence(t, "mythic_download_file",
		"file_uuid", fileUUID,
		"downloaded_size", len(decodedData),
		"content_match", bytes.Equal(testData, decodedData))

	deleteResult, err := setup.CallMCPTool("mythic_delete_file", map[string]interface{}{
		"file_id": fileUUID,
	})
	require.NoError(t, err)
	deleteMeta := requireMetadataMap(t, deleteResult, "mythic_delete_file")
	assert.True(t, mapBool(deleteMeta, "success"))

	afterDeleteResult, err := setup.CallMCPTool("mythic_get_file", map[string]interface{}{
		"file_id": fileUUID,
	})
	require.NoError(t, err)
	afterDeleteMeta := requireMetadataMap(t, afterDeleteResult, "mythic_get_file")
	assert.True(t, mapBool(afterDeleteMeta, "deleted"), "deleted file should report deleted=true")
	logEvidence(t, "mythic_delete_file",
		"file_uuid", fileUUID,
		"success", mapBool(deleteMeta, "success"),
		"deleted_flag", mapBool(afterDeleteMeta, "deleted"))
}

// TestE2E_Files_GetFiles tests listing all files
func TestE2E_Files_GetFiles(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)

	content := []byte(fmt.Sprintf("file listing probe %d", time.Now().UnixNano()))
	filename := fmt.Sprintf("e2e-list-%d.txt", time.Now().UnixNano())
	fileUUID, _ := uploadFileViaMCP(t, setup, filename, content)

	result, err := setup.CallMCPTool("mythic_get_files", map[string]interface{}{
		"limit": 50,
	})
	require.NoError(t, err)
	items := requireContentList(t, result, "mythic_get_files")
	require.NotEmpty(t, items)
	requireRowsWithOperationID(t, "mythic_get_files", items, operationID, "files_list")
	require.True(t, listContainsStringField(items, "agent_file_id", fileUUID),
		"uploaded file %s should appear in get_files", fileUUID)

	var listed map[string]interface{}
	for _, raw := range items {
		m, _ := raw.(map[string]interface{})
		if mapString(m, "agent_file_id") == fileUUID {
			listed = m
			break
		}
	}
	require.NotNil(t, listed)
	assert.Equal(t, filename, mapString(listed, "filename"))
	assert.Equal(t, int64(len(content)), int64(mapInt(listed, "size")))
	logEvidence(t, "mythic_get_files",
		"operation_id", operationID,
		"session_operation_id", operationID,
		"returned_count", len(items),
		"created_found", true,
		"file_id", mapInt(listed, "id"),
		"row_operation_id", mapGet(listed, "operation_id"),
		"file_uuid", mapString(listed, "agent_file_id"),
		"filename", mapString(listed, "filename"),
		"size", mapGet(listed, "size"),
		"deleted", mapBool(listed, "deleted"))
}

// TestE2E_Files_GetDownloadedFiles tests listing downloaded files
func TestE2E_Files_GetDownloadedFiles(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)

	result, err := setup.CallMCPTool("mythic_get_downloaded_files", map[string]interface{}{
		"limit": 50,
	})
	require.NoError(t, err)
	items := requireContentList(t, result, "mythic_get_downloaded_files")
	if len(items) > 0 {
		requireRowsWithOperationID(t, "mythic_get_downloaded_files", items, operationID, "downloaded_files")
	}
	fields := []any{"operation_id", operationID, "session_operation_id", operationID, "count", len(items)}
	if len(items) > 0 {
		first := itemMap(items, 0)
		fields = append(fields,
			"first_file_id", mapGet(first, "id"),
			"first_agent_file_id", mapGet(first, "agent_file_id"),
			"first_filename", mapGet(first, "filename"),
			"first_is_download_from_agent", mapGet(first, "is_download_from_agent"))
	} else {
		fields = append(fields, "behavior", "no_downloaded_files")
	}
	logEvidence(t, "mythic_get_downloaded_files", fields...)
}

// TestE2E_Files_PreviewFile tests file preview functionality
func TestE2E_Files_PreviewFile(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	testData := []byte("Preview test content\nLine 2\nLine 3")
	filename := fmt.Sprintf("e2e-preview-%d.txt", time.Now().UnixNano())
	fileUUID, _ := uploadFileViaMCP(t, setup, filename, testData)

	previewResult, err := setup.CallMCPTool("mythic_preview_file", map[string]interface{}{
		"file_id": fileUUID,
	})
	require.NoError(t, err, "file preview should be available")
	meta := requireMetadataMap(t, previewResult, "mythic_preview_file")
	assert.Equal(t, filename, mapString(meta, "filename"))
	assert.Equal(t, len(testData), mapInt(meta, "size"))

	contentsEncoded := mapString(meta, "contents")
	require.NotEmpty(t, contentsEncoded, "preview should include base64 contents")
	decodedContents, err := base64.StdEncoding.DecodeString(contentsEncoded)
	if err != nil {
		decodedContents, err = base64.RawStdEncoding.DecodeString(contentsEncoded)
	}
	require.NoError(t, err, "preview contents must be valid base64 (padded or raw)")
	assert.Equal(t, string(testData), string(decodedContents))
	logEvidence(t, "mythic_preview_file",
		"file_uuid", fileUUID,
		"filename", mapString(meta, "filename"),
		"size", mapInt(meta, "size"),
		"contents_decoded_len", len(decodedContents),
		"content_match", string(testData) == string(decodedContents),
		"preview_text", string(decodedContents))
}

// TestE2E_Files_BulkDownload tests bulk file download
func TestE2E_Files_BulkDownload(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	runID := time.Now().UnixNano()
	fileUUIDs := make([]string, 0, 3)
	expectedContents := make([]string, 0, 3)
	for i := 1; i <= 3; i++ {
		content := []byte(fmt.Sprintf("Bulk download test file %d (%d)", i, runID))
		filename := fmt.Sprintf("bulk-test-%d-%d.txt", i, runID)
		uuid, _ := uploadFileViaMCP(t, setup, filename, content)
		fileUUIDs = append(fileUUIDs, uuid)
		expectedContents = append(expectedContents, string(content))
	}

	bulkResult, err := setup.CallMCPTool("mythic_bulk_download_files", map[string]interface{}{
		"file_uuids": fileUUIDs,
	})
	require.NoError(t, err)
	bulkMeta := requireMetadataMap(t, bulkResult, "mythic_bulk_download_files")
	zipID := mapString(bulkMeta, "zip_url")
	require.NotEmpty(t, zipID, "bulk download should return zip_url/file_id")
	assert.Equal(t, 3, mapInt(bulkMeta, "file_count"))
	t.Cleanup(func() {
		_, _ = setup.CallMCPTool("mythic_delete_file", map[string]interface{}{"file_id": zipID})
	})

	zipData, err := setup.MythicClient.DownloadFile(setup.Ctx, zipID)
	require.NoError(t, err, "bulk ZIP should be downloadable by returned file id")
	require.NotEmpty(t, zipData)

	zipReader, err := zip.NewReader(bytes.NewReader(zipData), int64(len(zipData)))
	require.NoError(t, err, "bulk download should be a valid ZIP archive")
	entryCount := 0
	entryNames := make([]string, 0, len(zipReader.File))
	allContents := make([]string, 0, len(zipReader.File))
	for _, f := range zipReader.File {
		if f.FileInfo().IsDir() {
			continue
		}
		rc, err := f.Open()
		require.NoError(t, err)
		data, err := io.ReadAll(rc)
		require.NoError(t, rc.Close())
		require.NoError(t, err)
		entryCount++
		entryNames = append(entryNames, f.Name)
		allContents = append(allContents, string(data))
	}
	require.Equal(t, 3, entryCount, "ZIP should contain all 3 uploaded files")
	matched := 0
	for _, want := range expectedContents {
		for _, got := range allContents {
			if strings.Contains(got, want) {
				matched++
				break
			}
		}
	}
	assert.Equal(t, 3, matched, "all uploaded contents should be present in ZIP entries")
	logEvidence(t, "mythic_bulk_download_files",
		"file_count", mapInt(bulkMeta, "file_count"),
		"zip_file_id", zipID,
		"zip_bytes", len(zipData),
		"entry_count", entryCount,
		"entry_names", entryNames,
		"content_matches", matched,
		"uploaded_uuids", fileUUIDs)
}

// TestE2E_Files_ErrorHandling tests error scenarios
func TestE2E_Files_ErrorHandling(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	_, err := setup.CallMCPTool("mythic_get_file", map[string]interface{}{
		"file_id": "non-existent-uuid-12345",
	})
	assertToolError(t, "mythic_get_file", err, "not_found")

	_, err = setup.CallMCPTool("mythic_download_file", map[string]interface{}{
		"file_uuid": "non-existent-uuid-12345",
	})
	assertToolError(t, "mythic_download_file", err, "not_found")

	_, err = setup.CallMCPTool("mythic_delete_file", map[string]interface{}{
		"file_id": "non-existent-uuid-12345",
	})
	assertToolError(t, "mythic_delete_file", err, "not_found")

	_, err = setup.CallMCPTool("mythic_upload_file", map[string]interface{}{
		"filename":  "",
		"file_data": "not-valid-base64!!!",
	})
	assertToolError(t, "mythic_upload_file", err, "validation")
}

// TestE2E_Files_FullWorkflow tests a complete file workflow
func TestE2E_Files_FullWorkflow(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	testContent := []byte("Full workflow test content with multiple lines\nLine 2\nLine 3")
	filename := fmt.Sprintf("e2e-workflow-%d.txt", time.Now().UnixNano())
	fileUUID, uploadMeta := uploadFileViaMCP(t, setup, filename, testContent)
	logEvidence(t, "mythic_upload_file",
		"file_uuid", fileUUID,
		"filename", mapString(uploadMeta, "filename"),
		"size", mapInt(uploadMeta, "size"))

	getResult, err := setup.CallMCPTool("mythic_get_file", map[string]interface{}{
		"file_id": fileUUID,
	})
	require.NoError(t, err)
	getMeta := requireMetadataMap(t, getResult, "mythic_get_file")
	assert.Equal(t, filename, mapString(getMeta, "filename"))
	assert.Equal(t, int64(len(testContent)), int64(mapInt(getMeta, "size")))

	listResult, err := setup.CallMCPTool("mythic_get_files", map[string]interface{}{
		"limit": 100,
	})
	require.NoError(t, err)
	listed := requireContentList(t, listResult, "mythic_get_files")
	require.True(t, listContainsStringField(listed, "agent_file_id", fileUUID),
		"uploaded file should be included in list")

	downloadResult, err := setup.CallMCPTool("mythic_download_file", map[string]interface{}{
		"file_uuid": fileUUID,
	})
	require.NoError(t, err)
	decodedData := decodeDownloadedFileData(t, downloadResult)
	assert.Equal(t, testContent, decodedData)

	deleteResult, err := setup.CallMCPTool("mythic_delete_file", map[string]interface{}{
		"file_id": fileUUID,
	})
	require.NoError(t, err)
	deleteMeta := requireMetadataMap(t, deleteResult, "mythic_delete_file")
	assert.True(t, mapBool(deleteMeta, "success"))

	afterDeleteResult, err := setup.CallMCPTool("mythic_get_file", map[string]interface{}{
		"file_id": fileUUID,
	})
	require.NoError(t, err)
	afterDeleteMeta := requireMetadataMap(t, afterDeleteResult, "mythic_get_file")
	assert.True(t, mapBool(afterDeleteMeta, "deleted"))

	logEvidence(t, "files_full_workflow",
		"file_uuid", fileUUID,
		"filename", mapString(getMeta, "filename"),
		"size", mapGet(getMeta, "size"),
		"listed_count", len(listed),
		"content_len", len(decodedData),
		"content_match", bytes.Equal(testContent, decodedData),
		"deleted_flag", mapBool(afterDeleteMeta, "deleted"),
		"delete_success", mapBool(deleteMeta, "success"))
}

// TestE2E_Files_MultipleUploads tests uploading multiple files
func TestE2E_Files_MultipleUploads(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	runID := time.Now().UnixNano()
	fileUUIDs := make([]string, 0, 5)
	filenames := make([]string, 0, 5)
	for i := 1; i <= 5; i++ {
		content := []byte(fmt.Sprintf("Multi-upload test file %d (%d)\nContent line 2", i, runID))
		filename := fmt.Sprintf("multi-test-%d-%d.txt", i, runID)
		uuid, meta := uploadFileViaMCP(t, setup, filename, content)
		assert.Equal(t, len(content), mapInt(meta, "size"))
		fileUUIDs = append(fileUUIDs, uuid)
		filenames = append(filenames, filename)
	}

	for i, uuid := range fileUUIDs {
		getResult, err := setup.CallMCPTool("mythic_get_file", map[string]interface{}{
			"file_id": uuid,
		})
		require.NoError(t, err)
		getMeta := requireMetadataMap(t, getResult, "mythic_get_file")
		assert.Equal(t, filenames[i], mapString(getMeta, "filename"))
		assert.Greater(t, mapInt(getMeta, "size"), 0)
		logEvidence(t, "mythic_get_file",
			"file_uuid", uuid,
			"filename", mapString(getMeta, "filename"),
			"size", mapGet(getMeta, "size"),
			"complete", mapGet(getMeta, "complete"))
	}

	for _, uuid := range fileUUIDs {
		delResult, err := setup.CallMCPTool("mythic_delete_file", map[string]interface{}{
			"file_id": uuid,
		})
		require.NoError(t, err)
		assert.True(t, mapBool(requireMetadataMap(t, delResult, "mythic_delete_file"), "success"))
	}
	logEvidence(t, "mythic_upload_file",
		"uploaded_count", len(fileUUIDs),
		"file_uuids", fileUUIDs,
		"filenames", filenames,
		"deleted_count", len(fileUUIDs))
}
