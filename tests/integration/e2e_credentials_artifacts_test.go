//go:build integration && e2e
// +build integration,e2e

package integration

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func credentialEvidenceFields(m map[string]interface{}) []any {
	return []any{
		"credential_id", mapGet(m, "id"),
		"type", mapGet(m, "type"),
		"account", mapGet(m, "account"),
		"realm", mapGet(m, "realm"),
		"comment", mapGet(m, "comment"),
		"operation_id", mapGet(m, "operation_id"),
		"deleted", mapGet(m, "deleted"),
	}
}

func artifactEvidenceFields(m map[string]interface{}) []any {
	return []any{
		"artifact_id", mapGet(m, "id"),
		"artifact_text", mapGet(m, "artifact_text"),
		"base_artifact", mapGet(m, "base_artifact"),
		"host", mapGet(m, "host"),
		"operation_id", mapGet(m, "operation_id"),
		"task_id", mapGet(m, "task_id"),
	}
}

// TestE2E_Credentials_CreateAndManage tests credential lifecycle
func TestE2E_Credentials_CreateAndManage(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)
	account := fmt.Sprintf("test-user-%d", time.Now().UnixNano())
	comment := "E2E test credential"

	createResult, err := setup.CallMCPTool("mythic_create_credential", map[string]interface{}{
		"type":       "plaintext",
		"account":    account,
		"realm":      "test.example.com",
		"credential": "test-password-123",
		"comment":    comment,
	})
	require.NoError(t, err)
	meta := requireMetadataMap(t, createResult, "mythic_create_credential")
	credID := mapInt(meta, "id")
	require.NotZero(t, credID, "created credential should have an ID")
	assert.Equal(t, account, mapString(meta, "account"))
	assert.Equal(t, "plaintext", mapString(meta, "type"))
	assert.Equal(t, operationID, mapInt(meta, "operation_id"))

	deleted := false
	t.Cleanup(func() {
		if deleted {
			return
		}
		if _, derr := setup.CallMCPTool("mythic_delete_credential", map[string]interface{}{"credential_id": credID}); derr != nil {
			t.Logf("WARNING: failed to clean up credential %d: %v", credID, derr)
		}
	})
	logEvidence(t, "mythic_create_credential",
		"operation_id", operationID,
		"credential_id", mapInt(meta, "id"),
		"type", mapString(meta, "type"),
		"account", mapString(meta, "account"),
		"realm", mapString(meta, "realm"),
		"comment", mapString(meta, "comment"))

	getResult, err := setup.CallMCPTool("mythic_get_credential", map[string]interface{}{
		"credential_id": credID,
	})
	require.NoError(t, err)
	getMeta := requireMetadataMap(t, getResult, "mythic_get_credential")
	assert.Equal(t, credID, mapInt(getMeta, "id"))
	assert.Equal(t, account, mapString(getMeta, "account"))
	assert.Equal(t, operationID, mapInt(getMeta, "operation_id"))
	assert.False(t, mapBool(getMeta, "deleted"))
	logEvidence(t, "mythic_get_credential", credentialEvidenceFields(getMeta)...)

	updatedComment := "Updated E2E test credential"
	updateResult, err := setup.CallMCPTool("mythic_update_credential", map[string]interface{}{
		"credential_id": credID,
		"comment":       updatedComment,
	})
	require.NoError(t, err)
	updateMeta := requireMetadataMap(t, updateResult, "mythic_update_credential")
	assert.Equal(t, updatedComment, mapString(updateMeta, "comment"))

	cred, err := setup.MythicClient.GetCredentialByID(setup.Ctx, credID)
	require.NoError(t, err)
	assert.Equal(t, updatedComment, cred.Comment)
	logEvidence(t, "mythic_update_credential",
		"credential_id", credID,
		"old_comment", comment,
		"new_comment", cred.Comment,
		"persisted", cred.Comment == updatedComment)

	deleteResult, err := setup.CallMCPTool("mythic_delete_credential", map[string]interface{}{
		"credential_id": credID,
	})
	require.NoError(t, err)
	deleteMeta := requireMetadataMap(t, deleteResult, "mythic_delete_credential")
	assert.True(t, mapBool(deleteMeta, "success"))
	deleted = true

	deletedCred, err := setup.MythicClient.GetCredentialByID(setup.Ctx, credID)
	require.NoError(t, err)
	assert.True(t, deletedCred.Deleted, "deleting a credential should set Deleted=true")
	logEvidence(t, "mythic_delete_credential",
		"credential_id", credID,
		"success", mapBool(deleteMeta, "success"),
		"deleted_flag", deletedCred.Deleted)
}

// TestE2E_Credentials_GetCredentials tests listing credentials
func TestE2E_Credentials_GetCredentials(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)
	account := fmt.Sprintf("list-user-%d", time.Now().UnixNano())

	createResult, err := setup.CallMCPTool("mythic_create_credential", map[string]interface{}{
		"type":       "plaintext",
		"account":    account,
		"realm":      "list.example.com",
		"credential": "list-test-secret",
		"comment":    "E2E list credential",
	})
	require.NoError(t, err)
	createMeta := requireMetadataMap(t, createResult, "mythic_create_credential")
	credID := mapInt(createMeta, "id")
	require.NotZero(t, credID)
	t.Cleanup(func() {
		if _, derr := setup.CallMCPTool("mythic_delete_credential", map[string]interface{}{"credential_id": credID}); derr != nil {
			t.Logf("WARNING: failed to clean up credential %d: %v", credID, derr)
		}
	})

	result, err := setup.CallMCPTool("mythic_get_credentials", map[string]interface{}{})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_credentials")
	requireItemsWithOperationID(t, "mythic_get_credentials", content, operationID, "credentials_list")
	require.NotEmpty(t, content, "expected created credential in operation %d", operationID)
	require.True(t, listContainsIntField(content, "id", credID), "created credential %d should be listed", credID)

	var created map[string]interface{}
	for _, raw := range content {
		m, _ := raw.(map[string]interface{})
		if mapInt(m, "id") == credID {
			created = m
			break
		}
	}
	require.NotNil(t, created)
	assert.Equal(t, account, mapString(created, "account"))
	assert.False(t, mapBool(created, "deleted"))
	assert.Equal(t, operationID, mapInt(created, "operation_id"))
	logEvidence(t, "mythic_get_credentials",
		"operation_id", operationID,
		"session_operation_id", operationID,
		"returned_count", len(content),
		"created_found", true,
		"credential_id", mapInt(created, "id"),
		"account", mapString(created, "account"),
		"type", mapString(created, "type"),
		"realm", mapString(created, "realm"),
		"deleted", mapBool(created, "deleted"),
		"row_operation_id", mapInt(created, "operation_id"))
}

// TestE2E_Artifacts_CreateAndManage tests artifact lifecycle
func TestE2E_Artifacts_CreateAndManage(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)
	artifactText := fmt.Sprintf("C:\\Windows\\System32\\e2e-test-%d.exe", time.Now().UnixNano())

	createResult, err := setup.CallMCPTool("mythic_create_artifact", map[string]interface{}{
		"artifact":      artifactText,
		"base_artifact": "E2ECreateArtifact",
		"host":          "test-host.local",
	})
	require.NoError(t, err)
	meta := requireMetadataMap(t, createResult, "mythic_create_artifact")
	artifactID := mapInt(meta, "id")
	require.NotZero(t, artifactID)
	assert.Equal(t, artifactText, mapString(meta, "artifact_text"))
	assert.Equal(t, "test-host.local", mapString(meta, "host"))

	resolved := false
	t.Cleanup(func() {
		if resolved || artifactResolved(t, setup, artifactID) {
			return
		}
		if _, derr := setup.CallMCPTool("mythic_delete_artifact", map[string]interface{}{"artifact_id": artifactID}); derr != nil {
			t.Logf("WARNING: failed to resolve artifact %d: %v", artifactID, derr)
		}
	})
	assert.False(t, artifactResolved(t, setup, artifactID), "new artifact should not be resolved yet")
	logEvidence(t, "mythic_create_artifact", append([]any{"operation_id", operationID}, artifactEvidenceFields(meta)...)...)

	getResult, err := setup.CallMCPTool("mythic_get_artifact", map[string]interface{}{
		"artifact_id": artifactID,
	})
	require.NoError(t, err)
	getMeta := requireMetadataMap(t, getResult, "mythic_get_artifact")
	assert.Equal(t, artifactID, mapInt(getMeta, "id"))
	assert.Equal(t, artifactText, mapString(getMeta, "artifact_text"))
	assert.Equal(t, operationID, mapInt(getMeta, "operation_id"))
	logEvidence(t, "mythic_get_artifact", artifactEvidenceFields(getMeta)...)

	updateResult, err := setup.CallMCPTool("mythic_update_artifact", map[string]interface{}{
		"artifact_id": artifactID,
		"host":        "updated-host.local",
	})
	require.NoError(t, err)
	updateMeta := requireMetadataMap(t, updateResult, "mythic_update_artifact")
	assert.Equal(t, "updated-host.local", mapString(updateMeta, "host"))

	artifact, err := setup.MythicClient.GetArtifactByID(setup.Ctx, artifactID)
	require.NoError(t, err)
	assert.Equal(t, "updated-host.local", artifact.Host)
	logEvidence(t, "mythic_update_artifact",
		"artifact_id", artifactID,
		"old_host", "test-host.local",
		"new_host", artifact.Host,
		"persisted", artifact.Host == "updated-host.local")

	deleteResult, err := setup.CallMCPTool("mythic_delete_artifact", map[string]interface{}{
		"artifact_id": artifactID,
	})
	require.NoError(t, err)
	deleteMeta := requireMetadataMap(t, deleteResult, "mythic_delete_artifact")
	assert.True(t, mapBool(deleteMeta, "success"))
	resolved = true
	assert.True(t, artifactResolved(t, setup, artifactID), "deleting artifact should set resolved=true")
	logEvidence(t, "mythic_delete_artifact",
		"artifact_id", artifactID,
		"success", mapBool(deleteMeta, "success"),
		"resolved", artifactResolved(t, setup, artifactID))
}

// TestE2E_Artifacts_GetArtifacts tests listing artifacts
func TestE2E_Artifacts_GetArtifacts(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)
	artifactText := fmt.Sprintf("e2e-list-artifact-%d", time.Now().UnixNano())

	createResult, err := setup.CallMCPTool("mythic_create_artifact", map[string]interface{}{
		"artifact":      artifactText,
		"base_artifact": "E2EListArtifact",
		"host":          "list-host.local",
	})
	require.NoError(t, err)
	createMeta := requireMetadataMap(t, createResult, "mythic_create_artifact")
	artifactID := mapInt(createMeta, "id")
	require.NotZero(t, artifactID)
	t.Cleanup(func() {
		if _, derr := setup.CallMCPTool("mythic_delete_artifact", map[string]interface{}{"artifact_id": artifactID}); derr != nil {
			t.Logf("WARNING: failed to resolve artifact %d: %v", artifactID, derr)
		}
	})

	result, err := setup.CallMCPTool("mythic_get_artifacts", map[string]interface{}{})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_artifacts")
	require.NotEmpty(t, content)
	requireItemsWithOperationID(t, "mythic_get_artifacts", content, operationID, "artifacts_list")
	require.True(t, listContainsIntField(content, "id", artifactID), "created artifact %d should be listed", artifactID)

	var listed map[string]interface{}
	for _, raw := range content {
		m, _ := raw.(map[string]interface{})
		if mapInt(m, "id") == artifactID {
			listed = m
			break
		}
	}
	require.NotNil(t, listed)
	assert.Equal(t, artifactText, mapString(listed, "artifact_text"))
	assert.Equal(t, operationID, mapInt(listed, "operation_id"))
	logEvidence(t, "mythic_get_artifacts",
		"operation_id", operationID,
		"session_operation_id", operationID,
		"count", len(content),
		"created_found", true,
		"artifact_id", mapInt(listed, "id"),
		"artifact_text", mapString(listed, "artifact_text"),
		"base_artifact", mapString(listed, "base_artifact"),
		"host", mapString(listed, "host"),
		"row_operation_id", mapInt(listed, "operation_id"))
}

// TestE2E_Artifacts_GetByHost tests filtering by host
func TestE2E_Artifacts_GetByHost(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)
	hostStr := fmt.Sprintf("e2e-filter-host-%d", time.Now().UnixNano())
	artifactText := fmt.Sprintf("e2e-host-artifact-%d", time.Now().UnixNano())

	createResult, err := setup.CallMCPTool("mythic_create_artifact", map[string]interface{}{
		"artifact":      artifactText,
		"base_artifact": "E2EByHost",
		"host":          hostStr,
	})
	require.NoError(t, err)
	createMeta := requireMetadataMap(t, createResult, "mythic_create_artifact")
	artifactID := mapInt(createMeta, "id")
	require.NotZero(t, artifactID)
	t.Cleanup(func() {
		if _, derr := setup.CallMCPTool("mythic_delete_artifact", map[string]interface{}{"artifact_id": artifactID}); derr != nil {
			t.Logf("WARNING: failed to resolve artifact %d: %v", artifactID, derr)
		}
	})

	result, err := setup.CallMCPTool("mythic_get_host_artifacts", map[string]interface{}{
		"host": hostStr,
	})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_host_artifacts")
	requireItemsWithOperationID(t, "mythic_get_host_artifacts", content, operationID, "host_artifacts")
	require.True(t, listContainsIntField(content, "id", artifactID), "host artifacts should include %d", artifactID)
	var created map[string]interface{}
	for _, raw := range content {
		m, _ := raw.(map[string]interface{})
		if mapInt(m, "id") == artifactID {
			created = m
			break
		}
	}
	require.NotNil(t, created)
	assert.Equal(t, hostStr, mapString(created, "host"))
	assert.Equal(t, operationID, mapInt(created, "operation_id"))
	logEvidence(t, "mythic_get_host_artifacts",
		"operation_id", operationID,
		"session_operation_id", operationID,
		"host", hostStr,
		"count", len(content),
		"created_found", true,
		"artifact_id", mapInt(created, "id"),
		"artifact_text", mapString(created, "artifact_text"),
		"base_artifact", mapString(created, "base_artifact"),
		"row_operation_id", mapInt(created, "operation_id"))
}

// TestE2E_Artifacts_GetByType tests filtering by artifact type
func TestE2E_Artifacts_GetByType(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)
	baseArtifact := fmt.Sprintf("E2EBaseType%d", time.Now().UnixNano())
	artifactText := fmt.Sprintf("e2e-type-artifact-%d", time.Now().UnixNano())

	createResult, err := setup.CallMCPTool("mythic_create_artifact", map[string]interface{}{
		"artifact":      artifactText,
		"base_artifact": baseArtifact,
		"host":          "type-host.local",
	})
	require.NoError(t, err)
	createMeta := requireMetadataMap(t, createResult, "mythic_create_artifact")
	artifactID := mapInt(createMeta, "id")
	require.NotZero(t, artifactID)
	t.Cleanup(func() {
		if _, derr := setup.CallMCPTool("mythic_delete_artifact", map[string]interface{}{"artifact_id": artifactID}); derr != nil {
			t.Logf("WARNING: failed to resolve artifact %d: %v", artifactID, derr)
		}
	})

	result, err := setup.CallMCPTool("mythic_get_artifacts_by_type", map[string]interface{}{
		"artifact_type": baseArtifact,
	})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_artifacts_by_type")
	requireItemsWithOperationID(t, "mythic_get_artifacts_by_type", content, operationID, "artifacts_by_type")
	require.True(t, listContainsIntField(content, "id", artifactID), "type filter %s should include artifact %d", baseArtifact, artifactID)
	var created map[string]interface{}
	for _, raw := range content {
		m, _ := raw.(map[string]interface{})
		if mapInt(m, "id") == artifactID {
			created = m
			break
		}
	}
	require.NotNil(t, created)
	assert.Equal(t, baseArtifact, mapString(created, "base_artifact"))
	assert.Equal(t, operationID, mapInt(created, "operation_id"))
	logEvidence(t, "mythic_get_artifacts_by_type",
		"operation_id", operationID,
		"session_operation_id", operationID,
		"artifact_type", baseArtifact,
		"count", len(content),
		"created_found", true,
		"artifact_id", mapInt(created, "id"),
		"artifact_text", mapString(created, "artifact_text"),
		"base_artifact", mapString(created, "base_artifact"),
		"host", mapString(created, "host"),
		"row_operation_id", mapInt(created, "operation_id"))
}

// TestE2E_CredentialsArtifacts_ErrorHandling tests error scenarios
func TestE2E_CredentialsArtifacts_ErrorHandling(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	_, err := setup.CallMCPTool("mythic_get_credential", map[string]interface{}{
		"credential_id": 999999,
	})
	assertToolError(t, "mythic_get_credential", err, "not_found")

	_, err = setup.CallMCPTool("mythic_get_artifact", map[string]interface{}{
		"artifact_id": 999999,
	})
	assertToolError(t, "mythic_get_artifact", err, "not_found")

	_, err = setup.CallMCPTool("mythic_create_credential", map[string]interface{}{
		"type":       "",
		"account":    "test",
		"credential": "test",
	})
	assertToolError(t, "mythic_create_credential", err, "validation")

	_, err = setup.CallMCPTool("mythic_create_artifact", map[string]interface{}{
		"artifact": "",
	})
	assertToolError(t, "mythic_create_artifact", err, "validation")

	_, err = setup.CallMCPTool("mythic_update_credential", map[string]interface{}{
		"credential_id": 999999,
		"comment":       "Should fail",
	})
	assertToolError(t, "mythic_update_credential", err, "not_found")

	_, err = setup.CallMCPTool("mythic_update_artifact", map[string]interface{}{
		"artifact_id": 999999,
		"host":        "Should fail",
	})
	assertToolError(t, "mythic_update_artifact", err, "not_found")

	_, err = setup.CallMCPTool("mythic_delete_credential", map[string]interface{}{
		"credential_id": 999999,
	})
	assertToolError(t, "mythic_delete_credential", err, "not_found")

	_, err = setup.CallMCPTool("mythic_delete_artifact", map[string]interface{}{
		"artifact_id": 999999,
	})
	assertToolError(t, "mythic_delete_artifact", err, "not_found")
}

// TestE2E_CredentialsArtifacts_FullWorkflow tests complete workflow
func TestE2E_CredentialsArtifacts_FullWorkflow(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)
	account := fmt.Sprintf("workflow-user-%d", time.Now().UnixNano())
	artifactText := fmt.Sprintf("C:\\Temp\\e2e-workflow-%d.exe", time.Now().UnixNano())

	credResult, err := setup.CallMCPTool("mythic_create_credential", map[string]interface{}{
		"type":       "plaintext",
		"account":    account,
		"realm":      "workflow.test",
		"credential": "workflow-pass",
		"comment":    "Workflow test",
	})
	require.NoError(t, err)
	credMeta := requireMetadataMap(t, credResult, "mythic_create_credential")
	credID := mapInt(credMeta, "id")
	require.NotZero(t, credID)
	credDeleted := false
	t.Cleanup(func() {
		if credDeleted {
			return
		}
		_, _ = setup.CallMCPTool("mythic_delete_credential", map[string]interface{}{"credential_id": credID})
	})

	artResult, err := setup.CallMCPTool("mythic_create_artifact", map[string]interface{}{
		"artifact":      artifactText,
		"base_artifact": "E2EWorkflowArtifact",
		"host":          "workflow-host",
	})
	require.NoError(t, err)
	artMeta := requireMetadataMap(t, artResult, "mythic_create_artifact")
	artID := mapInt(artMeta, "id")
	require.NotZero(t, artID)
	artResolved := false
	t.Cleanup(func() {
		if artResolved {
			return
		}
		_, _ = setup.CallMCPTool("mythic_delete_artifact", map[string]interface{}{"artifact_id": artID})
	})

	allCredsResult, err := setup.CallMCPTool("mythic_get_credentials", map[string]interface{}{})
	require.NoError(t, err)
	allCreds := requireContentList(t, allCredsResult, "mythic_get_credentials")
	requireItemsWithOperationID(t, "mythic_get_credentials", allCreds, operationID, "workflow_credentials")
	require.True(t, listContainsIntField(allCreds, "id", credID))

	allArtsResult, err := setup.CallMCPTool("mythic_get_artifacts", map[string]interface{}{})
	require.NoError(t, err)
	allArts := requireContentList(t, allArtsResult, "mythic_get_artifacts")
	requireItemsWithOperationID(t, "mythic_get_artifacts", allArts, operationID, "workflow_artifacts")
	require.True(t, listContainsIntField(allArts, "id", artID))

	updatedCredComment := "Updated workflow test"
	updateCredRes, err := setup.CallMCPTool("mythic_update_credential", map[string]interface{}{
		"credential_id": credID,
		"comment":       updatedCredComment,
	})
	require.NoError(t, err)
	updateCredMeta := requireMetadataMap(t, updateCredRes, "mythic_update_credential")
	assert.Equal(t, updatedCredComment, mapString(updateCredMeta, "comment"))

	updateArtRes, err := setup.CallMCPTool("mythic_update_artifact", map[string]interface{}{
		"artifact_id": artID,
		"host":        "workflow-host-updated",
	})
	require.NoError(t, err)
	updateArtMeta := requireMetadataMap(t, updateArtRes, "mythic_update_artifact")
	assert.Equal(t, "workflow-host-updated", mapString(updateArtMeta, "host"))

	finalCred, err := setup.MythicClient.GetCredentialByID(setup.Ctx, credID)
	require.NoError(t, err)
	assert.Equal(t, updatedCredComment, finalCred.Comment)

	finalArt, err := setup.MythicClient.GetArtifactByID(setup.Ctx, artID)
	require.NoError(t, err)
	assert.Equal(t, "workflow-host-updated", finalArt.Host)

	deleteCredRes, err := setup.CallMCPTool("mythic_delete_credential", map[string]interface{}{
		"credential_id": credID,
	})
	require.NoError(t, err)
	assert.True(t, mapBool(requireMetadataMap(t, deleteCredRes, "mythic_delete_credential"), "success"))
	credDeleted = true
	afterDeleteCred, err := setup.MythicClient.GetCredentialByID(setup.Ctx, credID)
	require.NoError(t, err)
	assert.True(t, afterDeleteCred.Deleted)

	deleteArtRes, err := setup.CallMCPTool("mythic_delete_artifact", map[string]interface{}{
		"artifact_id": artID,
	})
	require.NoError(t, err)
	assert.True(t, mapBool(requireMetadataMap(t, deleteArtRes, "mythic_delete_artifact"), "success"))
	artResolved = true
	assert.True(t, artifactResolved(t, setup, artID))

	logEvidence(t, "credentials_artifacts_full_workflow",
		"operation_id", operationID,
		"credential_id", credID,
		"credential_account", account,
		"credential_comment", finalCred.Comment,
		"credential_deleted", afterDeleteCred.Deleted,
		"artifact_id", artID,
		"artifact_text", artifactText,
		"artifact_host", finalArt.Host,
		"artifact_resolved", artResolved,
		"returned_credentials", len(allCreds),
		"returned_artifacts", len(allArts))
}
