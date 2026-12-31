//go:build integration && e2e
// +build integration,e2e

package integration

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestE2E_Attack_GetAttackTechniques tests listing all MITRE ATT&CK techniques
func TestE2E_Attack_GetAttackTechniques(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	result, err := setup.CallMCPTool("mythic_get_attack_techniques", map[string]interface{}{})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_attack_techniques")
	require.NotEmpty(t, content, "expected at least one MITRE ATT&CK technique")

	first := itemMap(content, 0)
	require.NotNil(t, first)
	assert.NotZero(t, mapInt(first, "id"))
	assert.NotEmpty(t, mapString(first, "t_num"))
	assert.NotEmpty(t, mapString(first, "name"))
	logEvidence(t, "mythic_get_attack_techniques",
		"count", len(content),
		"first_id", mapInt(first, "id"),
		"first_tnum", mapString(first, "t_num"),
		"first_name", mapString(first, "name"),
		"first_tactic", mapString(first, "tactic"),
		"first_os", mapString(first, "os"))
}

// TestE2E_Attack_GetAttackTechniqueByID tests getting specific technique by ID
func TestE2E_Attack_GetAttackTechniqueByID(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	techniques, err := setup.MythicClient.GetAttackTechniques(setup.Ctx)
	require.NoError(t, err)
	require.NotEmpty(t, techniques, "no MITRE ATT&CK techniques available")
	technique := techniques[0]

	result, err := setup.CallMCPTool("mythic_get_attack_technique_by_id", map[string]interface{}{
		"attack_id": technique.ID,
	})
	require.NoError(t, err)
	meta := requireMetadataMap(t, result, "mythic_get_attack_technique_by_id")
	assert.Equal(t, technique.ID, mapInt(meta, "id"))
	assert.Equal(t, technique.TNum, mapString(meta, "t_num"))
	assert.Equal(t, technique.Name, mapString(meta, "name"))
	logEvidence(t, "mythic_get_attack_technique_by_id",
		"attack_id", mapInt(meta, "id"),
		"t_num", mapString(meta, "t_num"),
		"name", mapString(meta, "name"),
		"tactic", mapString(meta, "tactic"),
		"os", mapString(meta, "os"))
}

// TestE2E_Attack_GetAttackTechniqueByTNum tests getting technique by T-number
func TestE2E_Attack_GetAttackTechniqueByTNum(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	techniques, err := setup.MythicClient.GetAttackTechniques(setup.Ctx)
	require.NoError(t, err)
	require.NotEmpty(t, techniques, "no MITRE ATT&CK techniques available")
	technique := techniques[0]
	require.NotEmpty(t, technique.TNum)

	result, err := setup.CallMCPTool("mythic_get_attack_technique_by_tnum", map[string]interface{}{
		"t_number": technique.TNum,
	})
	require.NoError(t, err)
	meta := requireMetadataMap(t, result, "mythic_get_attack_technique_by_tnum")
	assert.Equal(t, technique.TNum, mapString(meta, "t_num"))
	assert.Equal(t, technique.ID, mapInt(meta, "id"))
	logEvidence(t, "mythic_get_attack_technique_by_tnum",
		"t_number", technique.TNum,
		"attack_id", mapInt(meta, "id"),
		"name", mapString(meta, "name"),
		"tactic", mapString(meta, "tactic"))
}

// TestE2E_Attack_GetAttackByTask tests getting techniques used by a task
func TestE2E_Attack_GetAttackByTask(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	cb, task := selectCallbackWithTasks(t, setup)
	require.NotNil(t, cb)
	require.NotNil(t, task)

	result, err := setup.CallMCPTool("mythic_get_attack_by_task", map[string]interface{}{
		"task_id": task.DisplayID,
	})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_attack_by_task")

	addedMapping := false
	if len(content) == 0 {
		techniques, terr := setup.MythicClient.GetAttackTechniques(setup.Ctx)
		require.NoError(t, terr)
		require.NotEmpty(t, techniques)
		tech := techniques[0]
		addRes, aerr := setup.CallMCPTool("mythic_add_mitre_attack_to_task", map[string]interface{}{
			"task_id":      task.DisplayID,
			"technique_id": tech.TNum,
		})
		require.NoError(t, aerr, "mythic_add_mitre_attack_to_task should succeed")
		addMeta := requireMetadataMap(t, addRes, "mythic_add_mitre_attack_to_task")
		assert.True(t, mapBool(addMeta, "success"))
		logEvidence(t, "mythic_add_mitre_attack_to_task",
			"task_id", task.DisplayID,
			"technique_id", tech.TNum,
			"success", mapBool(addMeta, "success"))
		addedMapping = true

		result, err = setup.CallMCPTool("mythic_get_attack_by_task", map[string]interface{}{
			"task_id": task.DisplayID,
		})
		require.NoError(t, err)
		content = requireContentList(t, result, "mythic_get_attack_by_task")
	}
	require.NotEmpty(t, content, "task %d should have at least one MITRE mapping", task.DisplayID)
	first := itemMap(content, 0)
	require.NotNil(t, first)
	assert.NotZero(t, mapInt(first, "attack_id"))
	assert.Equal(t, task.ID, mapInt(first, "task_id"))
	logEvidence(t, "mythic_get_attack_by_task",
		"callback", cb.DisplayID,
		"task_display_id", task.DisplayID,
		"task_internal_id", task.ID,
		"added_mapping", addedMapping,
		"count", len(content),
		"first_attack_id", mapInt(first, "attack_id"),
		"first_task_id", mapInt(first, "task_id"))
}

// TestE2E_Attack_GetAttackByCommand tests getting techniques for a command
func TestE2E_Attack_GetAttackByCommand(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	const q = `query FirstAttackCommand {
		attackcommand(limit: 1) {
			id
			attack_id
			command_id
		}
	}`
	raw, err := setup.MythicClient.ExecuteRawGraphQL(setup.Ctx, q, nil)
	require.NoError(t, err)
	rows, ok := raw["attackcommand"].([]interface{})
	require.True(t, ok, "expected attackcommand rows")
	require.NotEmpty(t, rows, "expected at least one attackcommand mapping in Mythic")
	row, _ := rows[0].(map[string]interface{})
	require.NotNil(t, row)
	commandID, _ := row["command_id"].(float64)
	attackID, _ := row["attack_id"].(float64)
	require.NotZero(t, int(commandID))

	result, err := setup.CallMCPTool("mythic_get_attack_by_command", map[string]interface{}{
		"command_id": int(commandID),
	})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_attack_by_command")
	require.NotEmpty(t, content, "command %d should have at least one MITRE mapping", int(commandID))
	assert.True(t, listContainsIntField(content, "attack_id", int(attackID)),
		"expected attack_id %d in mapping list", int(attackID))
	first := itemMap(content, 0)
	assert.Equal(t, int(commandID), mapInt(first, "command_id"))
	logEvidence(t, "mythic_get_attack_by_command",
		"command_id", int(commandID),
		"expected_attack_id", int(attackID),
		"count", len(content),
		"first_attack_id", mapInt(first, "attack_id"))
}

// TestE2E_Attack_ErrorHandling tests error scenarios
func TestE2E_Attack_ErrorHandling(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	_, err := setup.CallMCPTool("mythic_get_attack_technique_by_id", map[string]interface{}{
		"attack_id": 999999,
	})
	assertToolError(t, "mythic_get_attack_technique_by_id", err, "not_found")

	_, err = setup.CallMCPTool("mythic_get_attack_technique_by_tnum", map[string]interface{}{
		"t_number": "T99999",
	})
	assertToolError(t, "mythic_get_attack_technique_by_tnum", err, "not_found")

	_, err = setup.CallMCPTool("mythic_get_attack_by_task", map[string]interface{}{
		"task_id": 999999,
	})
	assertToolError(t, "mythic_get_attack_by_task", err, "not_found")

	// GetAttackByCommand has no explicit existence check in Mythic; it returns an
	// empty mapping list for an unknown command. Verify that contract explicitly.
	result, err := setup.CallMCPTool("mythic_get_attack_by_command", map[string]interface{}{
		"command_id": 999999,
	})
	if err != nil {
		assertToolError(t, "mythic_get_attack_by_command", err, "")
	} else {
		content := requireContentList(t, result, "mythic_get_attack_by_command")
		assert.Empty(t, content)
		logEvidence(t, "mythic_get_attack_by_command",
			"command_id", 999999,
			"error_class", "none",
			"count", len(content),
			"behavior", "empty_mapping_list")
	}
}

// TestE2E_Attack_FullWorkflow tests complete MITRE ATT&CK workflow
func TestE2E_Attack_FullWorkflow(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	allResult, err := setup.CallMCPTool("mythic_get_attack_techniques", map[string]interface{}{})
	require.NoError(t, err)
	allContent := requireContentList(t, allResult, "mythic_get_attack_techniques")
	require.NotEmpty(t, allContent)

	techniques, err := setup.MythicClient.GetAttackTechniques(setup.Ctx)
	require.NoError(t, err)
	require.NotEmpty(t, techniques)
	technique := techniques[0]

	byIDResult, err := setup.CallMCPTool("mythic_get_attack_technique_by_id", map[string]interface{}{
		"attack_id": technique.ID,
	})
	require.NoError(t, err)
	byIDMeta := requireMetadataMap(t, byIDResult, "mythic_get_attack_technique_by_id")
	assert.Equal(t, technique.TNum, mapString(byIDMeta, "t_num"))

	byTNumResult, err := setup.CallMCPTool("mythic_get_attack_technique_by_tnum", map[string]interface{}{
		"t_number": technique.TNum,
	})
	require.NoError(t, err)
	byTNumMeta := requireMetadataMap(t, byTNumResult, "mythic_get_attack_technique_by_tnum")
	assert.Equal(t, technique.ID, mapInt(byTNumMeta, "id"))

	logEvidence(t, "attack_full_workflow",
		"listed", len(allContent),
		"attack_id", technique.ID,
		"t_num", mapString(byIDMeta, "t_num"),
		"by_tnum_id", mapInt(byTNumMeta, "id"),
		"name", mapString(byTNumMeta, "name"),
		"tactic", mapString(byTNumMeta, "tactic"))
}

// TestE2E_Attack_TechniqueDetails tests detailed technique information via MCP tools
func TestE2E_Attack_TechniqueDetails(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	techniques, err := setup.MythicClient.GetAttackTechniques(setup.Ctx)
	require.NoError(t, err)
	require.NotEmpty(t, techniques, "no MITRE techniques available to test")

	limit := 3
	if len(techniques) < limit {
		limit = len(techniques)
	}
	for i := 0; i < limit; i++ {
		technique := techniques[i]
		byID, err := setup.CallMCPTool("mythic_get_attack_technique_by_id", map[string]interface{}{
			"attack_id": technique.ID,
		})
		require.NoError(t, err)
		byIDMeta := requireMetadataMap(t, byID, "mythic_get_attack_technique_by_id")
		assert.Equal(t, technique.TNum, mapString(byIDMeta, "t_num"))
		assert.NotEmpty(t, mapString(byIDMeta, "name"))

		byTNum, err := setup.CallMCPTool("mythic_get_attack_technique_by_tnum", map[string]interface{}{
			"t_number": technique.TNum,
		})
		require.NoError(t, err)
		byTNumMeta := requireMetadataMap(t, byTNum, "mythic_get_attack_technique_by_tnum")
		assert.Equal(t, technique.ID, mapInt(byTNumMeta, "id"))
		assert.Equal(t, mapString(byIDMeta, "name"), mapString(byTNumMeta, "name"))

		logEvidence(t, "mythic_get_attack_technique_by_id",
			"attack_id", mapInt(byIDMeta, "id"),
			"t_num", mapString(byIDMeta, "t_num"),
			"name", mapString(byIDMeta, "name"),
			"tactic", mapString(byIDMeta, "tactic"),
			"os", mapString(byIDMeta, "os"),
			"by_tnum_match", mapInt(byTNumMeta, "id") == mapInt(byIDMeta, "id"))
	}
}
