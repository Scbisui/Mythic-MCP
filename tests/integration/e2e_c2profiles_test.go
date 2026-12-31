//go:build integration && e2e
// +build integration,e2e

package integration

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"sort"
	"testing"
	"time"

	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func c2ProfilesList(t *testing.T, setup *MCPTestSetup) []*types.C2Profile {
	t.Helper()
	profiles, err := setup.MythicClient.GetC2Profiles(setup.Ctx)
	require.NoError(t, err)
	require.NotEmpty(t, profiles, "expected at least one C2 profile")
	return profiles
}

func pickC2Profile(profiles []*types.C2Profile, preferName string) *types.C2Profile {
	for _, p := range profiles {
		if p != nil && (preferName == "" || p.Name == preferName) {
			return p
		}
	}
	return profiles[0]
}

func c2ParameterNames(meta map[string]interface{}) []string {
	params, _ := mapGet(meta, "parameters").(map[string]interface{})
	names := make([]string, 0, len(params))
	for name := range params {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func cleanupC2InstanceRows(t *testing.T, setup *MCPTestSetup, instanceName string) {
	t.Helper()
	const mutation = `mutation CleanupC2Instance($w: c2profileparametersinstance_bool_exp!) {
		delete_c2profileparametersinstance(where: $w) {
			affected_rows
		}
	}`
	res, err := setup.MythicClient.ExecuteRawGraphQL(setup.Ctx, mutation, map[string]interface{}{
		"w": map[string]interface{}{"instance_name": map[string]interface{}{"_eq": instanceName}},
	})
	if err != nil {
		t.Logf("WARNING: failed to clean up C2 instance rows for %s: %v", instanceName, err)
		return
	}
	logEvidence(t, "cleanup_c2_instance", "instance_name", instanceName, "result", res)
}

func cleanupHostedFileURL(t *testing.T, setup *MCPTestSetup, hostURL string) {
	t.Helper()
	const query = `query HostedRows($url: String!) {
		c2profile_file_host(where: {host_url: {_eq: $url}}) {
			id
			host_url
			status
			filemeta_id
			c2_profile_id
		}
	}`
	res, err := setup.MythicClient.ExecuteRawGraphQL(setup.Ctx, query, map[string]interface{}{"url": hostURL})
	if err != nil {
		t.Logf("WARNING: failed to query hosted file %s for cleanup: %v", hostURL, err)
		return
	}
	rows, _ := res["c2profile_file_host"].([]interface{})
	for _, row := range rows {
		m, _ := row.(map[string]interface{})
		id := mapInt(m, "id")
		if id == 0 {
			continue
		}
		const mutation = `mutation RemoveHostedFile($id: Int!) {
			c2UpdateHostedFile(c2profile_file_host_id: $id, remove: true) {
				status
				error
			}
		}`
		mutRes, merr := setup.MythicClient.ExecuteRawGraphQL(setup.Ctx, mutation, map[string]interface{}{"id": id})
		if merr != nil {
			t.Logf("WARNING: failed to remove hosted file id=%d: %v", id, merr)
			continue
		}
		logEvidence(t, "cleanup_c2_hosted_file", "hosted_id", id, "host_url", hostURL, "result", mutRes)
	}
}

// TestE2E_C2Profiles_GetC2Profiles tests listing all C2 profiles
func TestE2E_C2Profiles_GetC2Profiles(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	result, err := setup.CallMCPTool("mythic_get_c2_profiles", map[string]interface{}{})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_c2_profiles")
	require.NotEmpty(t, content, "expected C2 profiles")

	httpRunning := false
	for _, item := range content {
		m, _ := item.(map[string]interface{})
		if mapString(m, "name") == "http" && mapBool(m, "running") {
			httpRunning = true
		}
	}
	first := itemMap(content, 0)
	require.NotNil(t, first)
	assert.NotZero(t, mapInt(first, "id"))
	assert.NotEmpty(t, mapString(first, "name"))
	logEvidence(t, "mythic_get_c2_profiles",
		"count", len(content),
		"first_id", mapInt(first, "id"),
		"first_name", mapString(first, "name"),
		"first_running", mapBool(first, "running"),
		"http_running", httpRunning)
}

// TestE2E_C2Profiles_GetC2Profile tests getting specific C2 profile
func TestE2E_C2Profiles_GetC2Profile(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	profile := pickC2Profile(c2ProfilesList(t, setup), "http")

	result, err := setup.CallMCPTool("mythic_get_c2_profile", map[string]interface{}{
		"profile_id": profile.ID,
	})
	require.NoError(t, err)
	meta := requireMetadataMap(t, result, "mythic_get_c2_profile")
	assert.Equal(t, profile.ID, mapInt(meta, "id"))
	assert.Equal(t, profile.Name, mapString(meta, "name"))
	paramNames := c2ParameterNames(meta)
	require.NotEmpty(t, paramNames, "get_c2_profile should include configuration parameters")
	assert.Contains(t, paramNames, "callback_host")
	logEvidence(t, "mythic_get_c2_profile",
		"profile_id", mapInt(meta, "id"),
		"name", mapString(meta, "name"),
		"running", mapBool(meta, "running"),
		"parameter_count", len(paramNames),
		"parameters", paramNames)
}

// TestE2E_C2Profiles_CreateC2Instance tests creating a C2 instance
func TestE2E_C2Profiles_CreateC2Instance(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	profile := pickC2Profile(c2ProfilesList(t, setup), "http")

	instanceName := fmt.Sprintf("e2e-c2-create-%d", time.Now().UnixNano())
	instanceCfg := `{"callback_host":"http://127.0.0.1","callback_port":80}`
	createResult, err := setup.CallMCPTool("mythic_create_c2_instance", map[string]interface{}{
		"c2profile_id":  profile.ID,
		"instance_name": instanceName,
		"c2_instance":   instanceCfg,
	})
	require.NoError(t, err, "creating a C2 profile instance should succeed")
	meta := requireMetadataMap(t, createResult, "mythic_create_c2_instance")
	assert.True(t, mapBool(meta, "success"))
	assert.Equal(t, instanceName, mapString(meta, "instance_name"))
	assert.Equal(t, profile.ID, mapInt(meta, "c2profile_id"))
	t.Cleanup(func() { cleanupC2InstanceRows(t, setup, instanceName) })

	const q = `query InstanceRows($name: String!) {
		c2profileparametersinstance(where: {instance_name: {_eq: $name}}) {
			id
			instance_name
			operation_id
			c2_profile_id
		}
	}`
	raw, err := setup.MythicClient.ExecuteRawGraphQL(setup.Ctx, q, map[string]interface{}{"name": instanceName})
	require.NoError(t, err)
	rows, _ := raw["c2profileparametersinstance"].([]interface{})
	require.NotEmpty(t, rows, "created C2 instance should persist parameter rows")
	logEvidence(t, "mythic_create_c2_instance",
		"profile_id", profile.ID,
		"instance_name", instanceName,
		"success", mapBool(meta, "success"),
		"parameter_rows", len(rows))
}

// TestE2E_C2Profiles_ImportC2Instance tests importing C2 instance config
func TestE2E_C2Profiles_ImportC2Instance(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	profile := pickC2Profile(c2ProfilesList(t, setup), "http")

	instanceName := fmt.Sprintf("e2e-c2-import-%d", time.Now().UnixNano())
	instanceCfg := `{"callback_host":"http://127.0.0.1","callback_port":80}`
	importResult, err := setup.CallMCPTool("mythic_import_c2_instance", map[string]interface{}{
		"c2profile_name": profile.Name,
		"instance_name":  instanceName,
		"c2_instance":    instanceCfg,
	})
	require.NoError(t, err, "importing a C2 profile instance should succeed")
	meta := requireMetadataMap(t, importResult, "mythic_import_c2_instance")
	assert.True(t, mapBool(meta, "success"))
	assert.Equal(t, instanceName, mapString(meta, "instance_name"))
	assert.Equal(t, profile.Name, mapString(meta, "c2profile_name"))
	t.Cleanup(func() { cleanupC2InstanceRows(t, setup, instanceName) })

	const q = `query ImportedRows($name: String!) {
		c2profileparametersinstance(where: {instance_name: {_eq: $name}}) {
			id
			instance_name
			c2_profile_id
		}
	}`
	raw, err := setup.MythicClient.ExecuteRawGraphQL(setup.Ctx, q, map[string]interface{}{"name": instanceName})
	require.NoError(t, err)
	rows, _ := raw["c2profileparametersinstance"].([]interface{})
	require.NotEmpty(t, rows, "imported C2 instance should persist parameter rows")
	logEvidence(t, "mythic_import_c2_instance",
		"profile_name", profile.Name,
		"instance_name", instanceName,
		"success", mapBool(meta, "success"),
		"parameter_rows", len(rows))
}

// TestE2E_C2Profiles_C2HostFile tests hosting a file on C2 profile
func TestE2E_C2Profiles_C2HostFile(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	profile := pickC2Profile(c2ProfilesList(t, setup), "http")
	require.True(t, profile.Running, "http C2 profile must be running to host a file")

	content := fmt.Sprintf("e2e c2 hosted file %d", time.Now().UnixNano())
	uploadRes, err := setup.CallMCPTool("mythic_upload_file", map[string]interface{}{
		"filename":  "e2e-hosted.txt",
		"file_data": base64.StdEncoding.EncodeToString([]byte(content)),
	})
	require.NoError(t, err)
	uploadMeta := requireMetadataMap(t, uploadRes, "mythic_upload_file")
	fileUUID := mapString(uploadMeta, "agent_file_id")
	require.NotEmpty(t, fileUUID, "upload should return agent_file_id")
	t.Cleanup(func() {
		if _, derr := setup.CallMCPTool("mythic_delete_file", map[string]interface{}{"file_id": fileUUID}); derr != nil {
			t.Logf("WARNING: failed to clean up uploaded file %s: %v", fileUUID, derr)
		}
	})

	hostURL := fmt.Sprintf("/e2e-hosted-%d.txt", time.Now().UnixNano())
	hostRes, err := setup.CallMCPTool("mythic_c2_host_file", map[string]interface{}{
		"profile_id": profile.ID,
		"file_uuid":  fileUUID,
		"host_url":   hostURL,
	})
	require.NoError(t, err, "hosting a fresh file on running http profile should succeed")
	hostMeta := requireMetadataMap(t, hostRes, "mythic_c2_host_file")
	assert.True(t, mapBool(hostMeta, "success"))
	assert.Equal(t, fileUUID, mapString(hostMeta, "file_uuid"))
	assert.Equal(t, hostURL, mapString(hostMeta, "host_url"))
	t.Cleanup(func() { cleanupHostedFileURL(t, setup, hostURL) })

	const q = `query HostedRow($url: String!) {
		c2profile_file_host(where: {host_url: {_eq: $url}}) {
			id
			host_url
			status
			c2_profile_id
		}
	}`
	raw, err := setup.MythicClient.ExecuteRawGraphQL(setup.Ctx, q, map[string]interface{}{"url": hostURL})
	require.NoError(t, err)
	rows, _ := raw["c2profile_file_host"].([]interface{})
	require.NotEmpty(t, rows, "hosted file row should persist for %s", hostURL)
	row, _ := rows[0].(map[string]interface{})
	logEvidence(t, "mythic_c2_host_file",
		"profile_id", profile.ID,
		"file_uuid", fileUUID,
		"host_url", hostURL,
		"hosted_id", mapInt(row, "id"),
		"hosted_status", mapGet(row, "status"),
		"content_len", len(content))
}

// TestE2E_C2Profiles_C2SampleMessage tests getting sample message from C2
func TestE2E_C2Profiles_C2SampleMessage(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	profile := pickC2Profile(c2ProfilesList(t, setup), "http")

	result, err := setup.CallMCPTool("mythic_c2_sample_message", map[string]interface{}{
		"profile_id": profile.ID,
	})
	require.NoError(t, err)
	meta := requireMetadataMap(t, result, "mythic_c2_sample_message")
	message := mapString(meta, "message")
	require.NotEmpty(t, message, "sample message should be non-empty for profile %s", profile.Name)
	logEvidence(t, "mythic_c2_sample_message",
		"profile_id", profile.ID,
		"profile_name", profile.Name,
		"message_len", len(message),
		"message_preview", message,
		"metadata_keys", func() []string {
			md, _ := mapGet(meta, "metadata").(map[string]interface{})
			keys := make([]string, 0, len(md))
			for k := range md {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			return keys
		}())
}

// TestE2E_C2Profiles_C2GetIOC tests getting IOCs from C2 profile
func TestE2E_C2Profiles_C2GetIOC(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	profile := pickC2Profile(c2ProfilesList(t, setup), "http")

	result, err := setup.CallMCPTool("mythic_c2_get_ioc", map[string]interface{}{
		"profile_id": profile.ID,
	})
	require.NoError(t, err)
	meta := requireMetadataMap(t, result, "mythic_c2_get_ioc")
	assert.Equal(t, profile.Name, mapString(meta, "profile_name"))
	output := mapString(meta, "output")
	require.NotEmpty(t, output, "C2 IOC output should be non-empty for profile %s", profile.Name)
	logEvidence(t, "mythic_c2_get_ioc",
		"profile_id", profile.ID,
		"profile_name", mapString(meta, "profile_name"),
		"output_len", len(output),
		"output_preview", output)
}

// TestE2E_C2Profiles_ErrorHandling tests error scenarios
func TestE2E_C2Profiles_ErrorHandling(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	_, err := setup.CallMCPTool("mythic_get_c2_profile", map[string]interface{}{
		"profile_id": 999999,
	})
	assertToolError(t, "mythic_get_c2_profile", err, "not_found")

}

// TestE2E_C2Profiles_FullWorkflow tests complete C2 profile workflow
func TestE2E_C2Profiles_FullWorkflow(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	allResult, err := setup.CallMCPTool("mythic_get_c2_profiles", map[string]interface{}{})
	require.NoError(t, err)
	allProfiles := requireContentList(t, allResult, "mythic_get_c2_profiles")
	require.NotEmpty(t, allProfiles)

	profiles := c2ProfilesList(t, setup)
	profile := pickC2Profile(profiles, "http")

	getResult, err := setup.CallMCPTool("mythic_get_c2_profile", map[string]interface{}{
		"profile_id": profile.ID,
	})
	require.NoError(t, err)
	getMeta := requireMetadataMap(t, getResult, "mythic_get_c2_profile")
	assert.Equal(t, profile.Name, mapString(getMeta, "name"))
	paramNames := c2ParameterNames(getMeta)

	iocResult, err := setup.CallMCPTool("mythic_c2_get_ioc", map[string]interface{}{
		"profile_id": profile.ID,
	})
	require.NoError(t, err)
	iocMeta := requireMetadataMap(t, iocResult, "mythic_c2_get_ioc")
	assert.Equal(t, profile.Name, mapString(iocMeta, "profile_name"))

	sampleResult, err := setup.CallMCPTool("mythic_c2_sample_message", map[string]interface{}{
		"profile_id": profile.ID,
	})
	require.NoError(t, err)
	sampleMeta := requireMetadataMap(t, sampleResult, "mythic_c2_sample_message")
	assert.NotEmpty(t, mapString(sampleMeta, "message"))

	logEvidence(t, "c2_full_workflow",
		"profiles", len(allProfiles),
		"profile_id", profile.ID,
		"profile_name", mapString(getMeta, "name"),
		"parameter_count", len(paramNames),
		"ioc_len", len(mapString(iocMeta, "output")),
		"sample_message_len", len(mapString(sampleMeta, "message")))
}

var _ = json.Marshal
