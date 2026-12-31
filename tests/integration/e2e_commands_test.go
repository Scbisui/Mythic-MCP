//go:build integration && e2e
// +build integration,e2e

package integration

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func commandWithParamsFields(t *testing.T, meta map[string]interface{}) (map[string]interface{}, []interface{}) {
	t.Helper()
	cmd, _ := meta["Command"].(map[string]interface{})
	if cmd == nil {
		cmd, _ = meta["command"].(map[string]interface{})
	}
	params, _ := meta["Parameters"].([]interface{})
	if params == nil {
		params, _ = meta["parameters"].([]interface{})
	}
	return cmd, params
}

// TestE2E_Commands_GetCommands tests listing all commands
func TestE2E_Commands_GetCommands(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	result, err := setup.CallMCPTool("mythic_get_commands", map[string]interface{}{})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_commands")
	require.NotEmpty(t, content, "expected commands from Mythic")
	first := itemMap(content, 0)
	require.NotNil(t, first)
	assert.NotEmpty(t, mapString(first, "cmd"))
	assert.NotZero(t, mapInt(first, "payload_type_id"))
	logEvidence(t, "mythic_get_commands",
		"count", len(content),
		"first_id", mapInt(first, "id"),
		"first_cmd", mapString(first, "cmd"),
		"first_payload_type_id", mapInt(first, "payload_type_id"),
		"first_payload_type_name", mapString(first, "payload_type_name"))
}

// TestE2E_Commands_GetCommandParameters tests listing all command parameters
func TestE2E_Commands_GetCommandParameters(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	result, err := setup.CallMCPTool("mythic_get_command_parameters", map[string]interface{}{})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_command_parameters")
	require.NotEmpty(t, content, "expected command parameters from Mythic")
	first := itemMap(content, 0)
	require.NotNil(t, first)
	assert.NotEmpty(t, mapString(first, "name"))
	assert.NotZero(t, mapInt(first, "command_id"))
	logEvidence(t, "mythic_get_command_parameters",
		"count", len(content),
		"first_id", mapInt(first, "id"),
		"first_command_id", mapInt(first, "command_id"),
		"first_name", mapString(first, "name"),
		"first_type", mapString(first, "type"),
		"first_required", mapGet(first, "required"))
}

// TestE2E_Commands_GetCommandWithParameters tests getting command with parameters
func TestE2E_Commands_GetCommandWithParameters(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	commands, err := setup.MythicClient.GetCommands(setup.Ctx)
	require.NoError(t, err)
	require.NotEmpty(t, commands, "expected at least one command in Mythic")

	cmd := commands[0]
	result, err := setup.CallMCPTool("mythic_get_command_with_parameters", map[string]interface{}{
		"payload_type_id": cmd.PayloadTypeID,
		"command_name":    cmd.Cmd,
	})
	require.NoError(t, err)
	meta := requireMetadataMap(t, result, "mythic_get_command_with_parameters")
	cmdMap, params := commandWithParamsFields(t, meta)
	require.NotNil(t, cmdMap, "expected command object in metadata")
	assert.Equal(t, cmd.Cmd, mapString(cmdMap, "cmd"))
	assert.Equal(t, cmd.PayloadTypeID, mapInt(cmdMap, "payload_type_id"))
	logEvidence(t, "mythic_get_command_with_parameters",
		"payload_type_id", cmd.PayloadTypeID,
		"command_name", mapString(cmdMap, "cmd"),
		"version", mapInt(cmdMap, "version"),
		"parameter_count", len(params),
		"description", mapString(cmdMap, "description"))
}

// TestE2E_Commands_GetLoadedCommandsForCallback tests getting loaded commands
func TestE2E_Commands_GetLoadedCommandsForCallback(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	cb := selectSeededCallback(t, setup)
	require.NotNil(t, cb)

	result, err := setup.CallMCPTool("mythic_get_loaded_commands", map[string]interface{}{
		"callback_id": cb.DisplayID,
	})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_loaded_commands")
	require.NotEmpty(t, content, "seeded callback %d should have loaded commands", cb.DisplayID)

	cmdNames := make([]string, 0, 5)
	for i := 0; i < len(content) && i < 5; i++ {
		item := itemMap(content, i)
		nested, _ := item["command"].(map[string]interface{})
		require.NotNil(t, nested, "loaded command item %d missing nested command", i)
		name := mapString(nested, "cmd")
		require.NotEmpty(t, name)
		cmdNames = append(cmdNames, name)
	}
	logEvidence(t, "mythic_get_loaded_commands",
		"callback", cb.DisplayID,
		"count", len(content),
		"first_commands", cmdNames)
}

// TestE2E_Commands_ErrorHandling tests error scenarios
func TestE2E_Commands_ErrorHandling(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	_, err := setup.CallMCPTool("mythic_get_command_with_parameters", map[string]interface{}{
		"payload_type_id": 999999,
		"command_name":    "invalid",
	})
	assertToolError(t, "mythic_get_command_with_parameters", err, "not_found")

	_, err = setup.CallMCPTool("mythic_get_loaded_commands", map[string]interface{}{
		"callback_id": 999999,
	})
	assertToolError(t, "mythic_get_loaded_commands", err, "not_found")
}

// TestE2E_Commands_FullWorkflow tests complete command workflow
func TestE2E_Commands_FullWorkflow(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	allCommandsResult, err := setup.CallMCPTool("mythic_get_commands", map[string]interface{}{})
	require.NoError(t, err)
	allCommands := requireContentList(t, allCommandsResult, "mythic_get_commands")
	require.NotEmpty(t, allCommands)

	allParamsResult, err := setup.CallMCPTool("mythic_get_command_parameters", map[string]interface{}{})
	require.NoError(t, err)
	allParams := requireContentList(t, allParamsResult, "mythic_get_command_parameters")
	require.NotEmpty(t, allParams)

	commands, err := setup.MythicClient.GetCommands(setup.Ctx)
	require.NoError(t, err)
	require.NotEmpty(t, commands)
	command := commands[0]

	cmdWithParamsResult, err := setup.CallMCPTool("mythic_get_command_with_parameters", map[string]interface{}{
		"payload_type_id": command.PayloadTypeID,
		"command_name":    command.Cmd,
	})
	require.NoError(t, err)
	meta := requireMetadataMap(t, cmdWithParamsResult, "mythic_get_command_with_parameters")
	cmdMap, params := commandWithParamsFields(t, meta)
	require.NotNil(t, cmdMap)
	assert.Equal(t, command.Cmd, mapString(cmdMap, "cmd"))

	logEvidence(t, "commands_full_workflow",
		"commands", len(allCommands),
		"parameters", len(allParams),
		"command", mapString(cmdMap, "cmd"),
		"payload_type_id", command.PayloadTypeID,
		"parameter_count", len(params))
}

// TestE2E_Commands_CommandDetails tests detailed command information via MCP tools
func TestE2E_Commands_CommandDetails(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	commands, err := setup.MythicClient.GetCommands(setup.Ctx)
	require.NoError(t, err)
	require.NotEmpty(t, commands, "no commands available to test")
	command := commands[0]

	result, err := setup.CallMCPTool("mythic_get_command_with_parameters", map[string]interface{}{
		"payload_type_id": command.PayloadTypeID,
		"command_name":    command.Cmd,
	})
	require.NoError(t, err)
	meta := requireMetadataMap(t, result, "mythic_get_command_with_parameters")
	cmdMap, params := commandWithParamsFields(t, meta)
	require.NotNil(t, cmdMap, "expected command details in metadata")
	assert.Equal(t, command.Cmd, mapString(cmdMap, "cmd"))
	assert.Equal(t, command.PayloadTypeID, mapInt(cmdMap, "payload_type_id"))
	assert.Equal(t, command.Version, mapInt(cmdMap, "version"))

	hasRequired := false
	for _, p := range params {
		pm, _ := p.(map[string]interface{})
		if mapBool(pm, "required") {
			hasRequired = true
			break
		}
	}
	logEvidence(t, "mythic_get_command_with_parameters",
		"id", mapInt(cmdMap, "id"),
		"cmd", mapString(cmdMap, "cmd"),
		"payload_type_id", mapInt(cmdMap, "payload_type_id"),
		"payload_type_name", mapString(cmdMap, "payload_type_name"),
		"version", mapInt(cmdMap, "version"),
		"description", mapString(cmdMap, "description"),
		"parameter_count", len(params),
		"is_raw_string", len(params) == 0,
		"has_required_parameters", hasRequired)
}
