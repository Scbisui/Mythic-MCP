//go:build integration && e2e
// +build integration,e2e

package integration

import (
	"encoding/base64"
	"fmt"
	"testing"
	"time"

	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// uniqueTagName returns a tag type name unique to this test run. Tag type
// names are unique per operation (including soft-deleted rows), so fixed names
// break subsequent runs when an earlier failure skips cleanup.
func uniqueTagName(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
}

func tagEvidenceFields(m map[string]interface{}) []any {
	return []any{
		"tag_id", mapGet(m, "id"),
		"tagtype_id", mapGet(m, "tagtype_id"),
		"source", mapGet(m, "source"),
		"source_id", mapGet(m, "source_id"),
		"operation_id", mapGet(m, "operation_id"),
	}
}

func tagTypeEvidenceFields(m map[string]interface{}) []any {
	return []any{
		"tag_type_id", mapGet(m, "id"),
		"name", mapGet(m, "name"),
		"description", mapGet(m, "description"),
		"color", mapGet(m, "color"),
		"operation_id", mapGet(m, "operation_id"),
	}
}

func uploadTempFile(t *testing.T, setup *MCPTestSetup, name string, content []byte) (string, int) {
	t.Helper()
	uploadResult, err := setup.CallMCPTool("mythic_upload_file", map[string]interface{}{
		"filename":  name,
		"file_data": base64.StdEncoding.EncodeToString(content),
	})
	require.NoError(t, err)
	meta := requireMetadataMap(t, uploadResult, "mythic_upload_file")
	uuid := mapString(meta, "agent_file_id")
	require.NotEmpty(t, uuid)

	getResult, err := setup.CallMCPTool("mythic_get_file", map[string]interface{}{"file_id": uuid})
	require.NoError(t, err)
	fileMeta := requireMetadataMap(t, getResult, "mythic_get_file")
	fileID := mapInt(fileMeta, "id")
	require.NotZero(t, fileID, "uploaded file should resolve to a numeric id")
	return uuid, fileID
}

func deleteTempFile(t *testing.T, setup *MCPTestSetup, uuid string) {
	t.Helper()
	if uuid == "" {
		return
	}
	if _, err := setup.CallMCPTool("mythic_delete_file", map[string]interface{}{"file_id": uuid}); err != nil {
		t.Logf("WARNING: failed to clean up file %s: %v", uuid, err)
	}
}

func createTempTagType(t *testing.T, setup *MCPTestSetup, prefix, description, color string) (int, string) {
	t.Helper()
	name := uniqueTagName(prefix)
	args := map[string]interface{}{
		"name":        name,
		"description": description,
		"color":       color,
	}
	res, err := setup.CallMCPTool("mythic_create_tag_type", args)
	require.NoError(t, err)
	meta := requireMetadataMap(t, res, "mythic_create_tag_type")
	id := mapInt(meta, "id")
	require.NotZero(t, id)
	t.Cleanup(func() {
		// Best effort; explicit deletes mark the type gone and this may error.
		_, _ = setup.CallMCPTool("mythic_delete_tag_type", map[string]interface{}{"tag_type_id": id})
	})
	return id, name
}

// TestE2E_Tags_TagTypes tests tag type management
func TestE2E_Tags_TagTypes(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)

	tagTypeName := uniqueTagName("E2E Test Tag")
	updatedTagTypeName := tagTypeName + "-updated"

	createResult, err := setup.CallMCPTool("mythic_create_tag_type", map[string]interface{}{
		"name":        tagTypeName,
		"description": "Tag type for E2E testing",
		"color":       "#FF5733",
	})
	require.NoError(t, err)
	createMeta := requireMetadataMap(t, createResult, "mythic_create_tag_type")
	tagTypeID := mapInt(createMeta, "id")
	require.NotZero(t, tagTypeID)
	assert.Equal(t, tagTypeName, mapString(createMeta, "name"))
	assert.Equal(t, "#FF5733", mapString(createMeta, "color"))
	assert.Equal(t, operationID, mapInt(createMeta, "operation_id"))
	logEvidence(t, "mythic_create_tag_type", append([]any{"session_operation_id", operationID}, tagTypeEvidenceFields(createMeta)...)...)

	deleted := false
	t.Cleanup(func() {
		if deleted {
			return
		}
		if _, derr := setup.CallMCPTool("mythic_delete_tag_type", map[string]interface{}{"tag_type_id": tagTypeID}); derr != nil {
			t.Logf("WARNING: failed to clean up tag type %d: %v", tagTypeID, derr)
		}
	})
	logEvidence(t, "mythic_create_tag_type", append([]any{"session_operation_id", operationID}, tagTypeEvidenceFields(createMeta)...)...)

	getResult, err := setup.CallMCPTool("mythic_get_tag_type", map[string]interface{}{
		"tag_type_id": tagTypeID,
	})
	require.NoError(t, err)
	getMeta := requireMetadataMap(t, getResult, "mythic_get_tag_type")
	assert.Equal(t, tagTypeName, mapString(getMeta, "name"))
	assert.Equal(t, "#FF5733", mapString(getMeta, "color"))
	assert.Equal(t, operationID, mapInt(getMeta, "operation_id"))
	logEvidence(t, "mythic_get_tag_type", append([]any{"session_operation_id", operationID}, tagTypeEvidenceFields(getMeta)...)...)

	updateResult, err := setup.CallMCPTool("mythic_update_tag_type", map[string]interface{}{
		"tag_type_id": tagTypeID,
		"name":        updatedTagTypeName,
		"color":       "#00FF00",
	})
	require.NoError(t, err)
	updateMeta := requireMetadataMap(t, updateResult, "mythic_update_tag_type")
	assert.Equal(t, updatedTagTypeName, mapString(updateMeta, "name"))
	assert.Equal(t, "#00FF00", mapString(updateMeta, "color"))

	tagType, err := setup.MythicClient.GetTagTypeByID(setup.Ctx, tagTypeID)
	require.NoError(t, err)
	assert.Equal(t, updatedTagTypeName, tagType.Name)
	assert.Equal(t, "#00FF00", tagType.Color)
	logEvidence(t, "mythic_update_tag_type",
		"tag_type_id", tagTypeID,
		"old_name", tagTypeName,
		"new_name", tagType.Name,
		"old_color", "#FF5733",
		"new_color", tagType.Color)

	deleteResult, err := setup.CallMCPTool("mythic_delete_tag_type", map[string]interface{}{
		"tag_type_id": tagTypeID,
	})
	require.NoError(t, err)
	deleteMeta := requireMetadataMap(t, deleteResult, "mythic_delete_tag_type")
	assert.True(t, mapBool(deleteMeta, "success"))
	deleted = true
	_, getDeletedErr := setup.MythicClient.GetTagTypeByID(setup.Ctx, tagTypeID)
	deletedVerified := getDeletedErr != nil && classifyMCPError(getDeletedErr) == "not_found"
	logEvidence(t, "mythic_delete_tag_type",
		"tag_type_id", tagTypeID,
		"success", mapBool(deleteMeta, "success"),
		"deleted_verified", deletedVerified)
	assert.True(t, deletedVerified, "deleted tag type should no longer be retrievable: %v", getDeletedErr)
}

// TestE2E_Tags_GetTagTypes tests listing tag types
func TestE2E_Tags_GetTagTypes(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)

	tagTypeID, tagTypeName := createTempTagType(t, setup, "E2E List Tag", "list test", "#123456")

	result, err := setup.CallMCPTool("mythic_get_tag_types", map[string]interface{}{})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_tag_types")
	require.NotEmpty(t, content)
	requireItemsWithOperationID(t, "mythic_get_tag_types", content, operationID, "tag_types_list")
	require.True(t, listContainsIntField(content, "id", tagTypeID), "created tag type %d should be listed", tagTypeID)

	var listed map[string]interface{}
	for _, raw := range content {
		m, _ := raw.(map[string]interface{})
		if mapInt(m, "id") == tagTypeID {
			listed = m
			break
		}
	}
	require.NotNil(t, listed)
	assert.Equal(t, tagTypeName, mapString(listed, "name"))
	assert.Equal(t, "#123456", mapString(listed, "color"))
	assert.Equal(t, operationID, mapInt(listed, "operation_id"))
	logEvidence(t, "mythic_get_tag_types",
		"operation_id", operationID,
		"session_operation_id", operationID,
		"count", len(content),
		"created_found", true,
		"tag_type_id", mapInt(listed, "id"),
		"name", mapString(listed, "name"),
		"description", mapString(listed, "description"),
		"color", mapString(listed, "color"),
		"row_operation_id", mapInt(listed, "operation_id"))
}

// TestE2E_Tags_CreateAndApplyTags tests creating and applying tags to objects
func TestE2E_Tags_CreateAndApplyTags(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)

	tagTypeID, tagTypeName := createTempTagType(t, setup, "Test Apply Tag", "apply test", "#AA5500")

	fileUUID, fileID := uploadTempFile(t, setup, "test-tag-file.txt", []byte("test tag content"))
	t.Cleanup(func() { deleteTempFile(t, setup, fileUUID) })

	createTagResult, err := setup.CallMCPTool("mythic_create_tag", map[string]interface{}{
		"tag_type_id": tagTypeID,
		"source_type": "filemeta",
		"source_id":   fileID,
	})
	require.NoError(t, err)
	tagMeta := requireMetadataMap(t, createTagResult, "mythic_create_tag")
	tagID := mapInt(tagMeta, "id")
	require.NotZero(t, tagID)
	assert.Equal(t, tagTypeID, mapInt(tagMeta, "tagtype_id"))
	assert.Equal(t, "filemeta", mapString(tagMeta, "source"))
	assert.Equal(t, fileID, mapInt(tagMeta, "source_id"))
	assert.Equal(t, operationID, mapInt(tagMeta, "operation_id"))

	tagDeleted := false
	t.Cleanup(func() {
		if tagDeleted {
			return
		}
		_, _ = setup.CallMCPTool("mythic_delete_tag", map[string]interface{}{"tag_id": tagID})
	})
	logEvidence(t, "mythic_create_tag",
		"tag_type_name", tagTypeName,
		"file_id", fileID,
		"operation_id", operationID,
		"tag_id", mapInt(tagMeta, "id"),
		"tagtype_id", mapInt(tagMeta, "tagtype_id"),
		"source", mapString(tagMeta, "source"),
		"source_id", mapInt(tagMeta, "source_id"))

	getTagsResult, err := setup.CallMCPTool("mythic_get_tags", map[string]interface{}{
		"source_type": "filemeta",
		"source_id":   fileID,
	})
	require.NoError(t, err)
	tagsContent := requireContentList(t, getTagsResult, "mythic_get_tags")
	requireItemsWithOperationID(t, "mythic_get_tags", tagsContent, operationID, "file_tags")
	require.True(t, listContainsIntField(tagsContent, "id", tagID), "file tags should include %d", tagID)
	firstTag := itemMap(tagsContent, 0)
	require.NotNil(t, firstTag)
	assert.Equal(t, tagTypeID, mapInt(firstTag, "tagtype_id"))
	assert.Equal(t, fileID, mapInt(firstTag, "source_id"))
	assert.Equal(t, operationID, mapInt(firstTag, "operation_id"))

	getTagResult, err := setup.CallMCPTool("mythic_get_tag", map[string]interface{}{
		"tag_id": tagID,
	})
	require.NoError(t, err)
	getTagMeta := requireMetadataMap(t, getTagResult, "mythic_get_tag")
	assert.Equal(t, tagID, mapInt(getTagMeta, "id"))
	assert.Equal(t, tagTypeID, mapInt(getTagMeta, "tagtype_id"))
	assert.Equal(t, "filemeta", mapString(getTagMeta, "source"))
	assert.Equal(t, fileID, mapInt(getTagMeta, "source_id"))
	assert.Equal(t, operationID, mapInt(getTagMeta, "operation_id"))
	logEvidence(t, "mythic_get_tags+mythic_get_tag",
		"file_id", fileID,
		"tags_count", len(tagsContent),
		"tag_id", mapInt(getTagMeta, "id"),
		"tagtype_id", mapInt(getTagMeta, "tagtype_id"),
		"source", mapString(getTagMeta, "source"),
		"source_id", mapInt(getTagMeta, "source_id"),
		"operation_id", mapInt(getTagMeta, "operation_id"),
		"session_operation_id", operationID)

	// Probe duplicate-tag behavior on the same source/type without making the
	// suite depend on a specific uniqueness policy; either response is valid.
	dupResult, dupErr := setup.CallMCPTool("mythic_create_tag", map[string]interface{}{
		"tag_type_id": tagTypeID,
		"source_type": "filemeta",
		"source_id":   fileID,
	})
	duplicateID := 0
	if dupErr != nil {
		logEvidence(t, "mythic_create_tag",
			"duplicate_attempt", true,
			"duplicate_rejected", true,
			"error_class", classifyMCPError(dupErr),
			"error", dupErr.Error())
	} else {
		dupMeta := requireMetadataMap(t, dupResult, "mythic_create_tag_duplicate")
		duplicateID = mapInt(dupMeta, "id")
		require.NotZero(t, duplicateID)
		t.Cleanup(func() {
			_, _ = setup.CallMCPTool("mythic_delete_tag", map[string]interface{}{"tag_id": duplicateID})
		})
		assert.Equal(t, fileID, mapInt(dupMeta, "source_id"))
		logEvidence(t, "mythic_create_tag",
			"duplicate_attempt", true,
			"duplicate_rejected", false,
			"original_tag_id", tagID,
			"duplicate_tag_id", duplicateID)
	}

	deleteTagResult, err := setup.CallMCPTool("mythic_delete_tag", map[string]interface{}{
		"tag_id": tagID,
	})
	require.NoError(t, err)
	deleteTagMeta := requireMetadataMap(t, deleteTagResult, "mythic_delete_tag")
	assert.True(t, mapBool(deleteTagMeta, "success"))
	tagDeleted = true
	_, getDeletedErr := setup.MythicClient.GetTagByID(setup.Ctx, tagID)
	tagDeletedVerified := getDeletedErr != nil && classifyMCPError(getDeletedErr) == "not_found"
	logEvidence(t, "mythic_delete_tag",
		"tag_id", tagID,
		"success", mapBool(deleteTagMeta, "success"),
		"deleted_verified", tagDeletedVerified)
	assert.True(t, tagDeletedVerified, "deleted tag should no longer be retrievable: %v", getDeletedErr)

	if duplicateID != 0 {
		_, err := setup.CallMCPTool("mythic_delete_tag", map[string]interface{}{"tag_id": duplicateID})
		require.NoError(t, err)
	}
}

// TestE2E_Tags_MultipleTagTypes tests creating multiple tag types
func TestE2E_Tags_MultipleTagTypes(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)
	baseName := uniqueTagName("Multi Tag Type")
	colors := []string{"#FF0000", "#00FF00", "#0000FF"}
	type createdType struct {
		id    int
		name  string
		color string
	}
	created := make([]createdType, 0, len(colors))
	deleted := make([]bool, len(colors))

	for i, color := range colors {
		name := fmt.Sprintf("%s-%c", baseName, 'A'+i)
		createResult, err := setup.CallMCPTool("mythic_create_tag_type", map[string]interface{}{
			"name":  name,
			"color": color,
		})
		require.NoError(t, err)
		meta := requireMetadataMap(t, createResult, "mythic_create_tag_type")
		id := mapInt(meta, "id")
		require.NotZero(t, id)
		assert.Equal(t, name, mapString(meta, "name"))
		assert.Equal(t, color, mapString(meta, "color"))
		created = append(created, createdType{id: id, name: name, color: color})
		iCopy := i
		t.Cleanup(func() {
			if deleted[iCopy] {
				return
			}
			_, _ = setup.CallMCPTool("mythic_delete_tag_type", map[string]interface{}{"tag_type_id": created[iCopy].id})
		})
	}

	result, err := setup.CallMCPTool("mythic_get_tag_types", map[string]interface{}{})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_tag_types")
	require.NotEmpty(t, content)
	requireItemsWithOperationID(t, "mythic_get_tag_types", content, operationID, "tag_types_list")
	for _, c := range created {
		assert.True(t, listContainsIntField(content, "id", c.id), "tag type %d should exist", c.id)
		assert.True(t, listContainsStringField(content, "name", c.name), "tag type %s should exist", c.name)
		logEvidence(t, "mythic_get_tag_types",
			"operation_id", operationID,
			"session_operation_id", operationID,
			"tag_type_id", c.id,
			"name", c.name,
			"color", c.color,
			"listed_count", len(content))
	}

	allIDs := make([]int, 0, len(created))
	for _, c := range created {
		allIDs = append(allIDs, c.id)
	}
	logEvidence(t, "mythic_create_tag_type",
		"created_count", len(created),
		"created_ids", allIDs,
		"colors", colors)

	for i, c := range created {
		delRes, err := setup.CallMCPTool("mythic_delete_tag_type", map[string]interface{}{"tag_type_id": c.id})
		require.NoError(t, err)
		delMeta := requireMetadataMap(t, delRes, "mythic_delete_tag_type")
		assert.True(t, mapBool(delMeta, "success"))
		deleted[i] = true
		_, getErr := setup.MythicClient.GetTagTypeByID(setup.Ctx, c.id)
		assert.Error(t, getErr, "deleted tag type %d should not be retrievable", c.id)
	}
	logEvidence(t, "mythic_delete_tag_type", "deleted_ids", allIDs, "deleted_count", len(created))
}

// TestE2E_Tags_ErrorHandling tests error scenarios
func TestE2E_Tags_ErrorHandling(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	_, err := setup.CallMCPTool("mythic_get_tag_type", map[string]interface{}{
		"tag_type_id": 999999,
	})
	assertToolError(t, "mythic_get_tag_type", err, "not_found")

	_, err = setup.CallMCPTool("mythic_get_tag", map[string]interface{}{
		"tag_id": 999999,
	})
	assertToolError(t, "mythic_get_tag", err, "not_found")

	_, err = setup.CallMCPTool("mythic_create_tag", map[string]interface{}{
		"tag_type_id": 1,
		"source_type": "invalid_source",
		"source_id":   1,
	})
	assertToolError(t, "mythic_create_tag", err, "validation")

	_, err = setup.CallMCPTool("mythic_create_tag_type", map[string]interface{}{
		"name": "",
	})
	assertToolError(t, "mythic_create_tag_type", err, "validation")

	_, err = setup.CallMCPTool("mythic_update_tag_type", map[string]interface{}{
		"tag_type_id": 999999,
		"name":        "Should Fail",
	})
	assertToolError(t, "mythic_update_tag_type", err, "not_found")

	_, err = setup.CallMCPTool("mythic_delete_tag_type", map[string]interface{}{
		"tag_type_id": 999999,
	})
	assertToolError(t, "mythic_delete_tag_type", err, "not_found")

	_, err = setup.CallMCPTool("mythic_delete_tag", map[string]interface{}{
		"tag_id": 999999,
	})
	assertToolError(t, "mythic_delete_tag", err, "not_found")
}

// TestE2E_Tags_FullWorkflow tests a complete tagging workflow
func TestE2E_Tags_FullWorkflow(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)

	tagTypeName := uniqueTagName("Workflow Tag")
	updatedTagTypeName := tagTypeName + "-updated"

	createTTResult, err := setup.CallMCPTool("mythic_create_tag_type", map[string]interface{}{
		"name":        tagTypeName,
		"description": "Full workflow test tag",
		"color":       "#FFAA00",
	})
	require.NoError(t, err)
	tagTypeMeta := requireMetadataMap(t, createTTResult, "mythic_create_tag_type")
	tagTypeID := mapInt(tagTypeMeta, "id")
	require.NotZero(t, tagTypeID)
	tagTypeDeleted := false
	t.Cleanup(func() {
		if tagTypeDeleted {
			return
		}
		_, _ = setup.CallMCPTool("mythic_delete_tag_type", map[string]interface{}{"tag_type_id": tagTypeID})
	})

	fileUUID, fileID := uploadTempFile(t, setup, "workflow-test.txt", []byte("workflow test"))
	fileDeleted := false
	t.Cleanup(func() {
		if fileDeleted {
			return
		}
		deleteTempFile(t, setup, fileUUID)
	})

	createTagResult, err := setup.CallMCPTool("mythic_create_tag", map[string]interface{}{
		"tag_type_id": tagTypeID,
		"source_type": "filemeta",
		"source_id":   fileID,
	})
	require.NoError(t, err)
	tagMeta := requireMetadataMap(t, createTagResult, "mythic_create_tag")
	tagID := mapInt(tagMeta, "id")
	require.NotZero(t, tagID)
	tagDeleted := false
	t.Cleanup(func() {
		if tagDeleted {
			return
		}
		_, _ = setup.CallMCPTool("mythic_delete_tag", map[string]interface{}{"tag_id": tagID})
	})
	logEvidence(t, "mythic_create_tag", append([]any{"file_id", fileID}, tagEvidenceFields(tagMeta)...)...)

	getTagsResult, err := setup.CallMCPTool("mythic_get_tags", map[string]interface{}{
		"source_type": "filemeta",
		"source_id":   fileID,
	})
	require.NoError(t, err)
	tagsContent := requireContentList(t, getTagsResult, "mythic_get_tags")
	requireItemsWithOperationID(t, "mythic_get_tags", tagsContent, operationID, "file_tags")
	require.True(t, listContainsIntField(tagsContent, "id", tagID))

	getTagResult, err := setup.CallMCPTool("mythic_get_tag", map[string]interface{}{
		"tag_id": tagID,
	})
	require.NoError(t, err)
	getTagMeta := requireMetadataMap(t, getTagResult, "mythic_get_tag")
	assert.Equal(t, fileID, mapInt(getTagMeta, "source_id"))
	assert.Equal(t, tagTypeID, mapInt(getTagMeta, "tagtype_id"))
	assert.Equal(t, operationID, mapInt(getTagMeta, "operation_id"))

	updateTTResult, err := setup.CallMCPTool("mythic_update_tag_type", map[string]interface{}{
		"tag_type_id": tagTypeID,
		"name":        updatedTagTypeName,
	})
	require.NoError(t, err)
	updateTTMeta := requireMetadataMap(t, updateTTResult, "mythic_update_tag_type")
	assert.Equal(t, updatedTagTypeName, mapString(updateTTMeta, "name"))

	updatedTT, err := setup.MythicClient.GetTagTypeByID(setup.Ctx, tagTypeID)
	require.NoError(t, err)
	assert.Equal(t, updatedTagTypeName, updatedTT.Name)

	deleteTagRes, err := setup.CallMCPTool("mythic_delete_tag", map[string]interface{}{"tag_id": tagID})
	require.NoError(t, err)
	assert.True(t, mapBool(requireMetadataMap(t, deleteTagRes, "mythic_delete_tag"), "success"))
	tagDeleted = true
	_, tagGetErr := setup.MythicClient.GetTagByID(setup.Ctx, tagID)
	assert.Error(t, tagGetErr)

	deleteTTRes, err := setup.CallMCPTool("mythic_delete_tag_type", map[string]interface{}{"tag_type_id": tagTypeID})
	require.NoError(t, err)
	assert.True(t, mapBool(requireMetadataMap(t, deleteTTRes, "mythic_delete_tag_type"), "success"))
	tagTypeDeleted = true
	_, ttGetErr := setup.MythicClient.GetTagTypeByID(setup.Ctx, tagTypeID)
	assert.Error(t, ttGetErr)

	deleteFileRes, err := setup.CallMCPTool("mythic_delete_file", map[string]interface{}{"file_id": fileUUID})
	require.NoError(t, err)
	assert.True(t, mapBool(requireMetadataMap(t, deleteFileRes, "mythic_delete_file"), "success"))
	fileDeleted = true
	deletedFile, err := setup.MythicClient.GetFileByID(setup.Ctx, fileUUID)
	require.NoError(t, err)
	assert.True(t, deletedFile.Deleted)

	logEvidence(t, "tags_full_workflow",
		"operation_id", operationID,
		"tag_type_id", tagTypeID,
		"tag_type_name", updatedTT.Name,
		"file_id", fileID,
		"file_uuid", fileUUID,
		"file_deleted", deletedFile.Deleted,
		"tag_id", tagID,
		"tags_for_file", len(tagsContent),
		"tag_deleted_verified", tagGetErr != nil,
		"tag_type_deleted_verified", ttGetErr != nil)
}

var _ = types.TagSourceFile
