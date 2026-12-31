//go:build integration && e2e
// +build integration,e2e

package integration

import (
	"strings"
	"testing"
	"time"

	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func processEvidenceFields(p map[string]interface{}) []any {
	hostName := ""
	if h, ok := p["host"].(map[string]interface{}); ok {
		hostName = mapString(h, "host")
	}
	return []any{
		"process_row_id", mapGet(p, "id"),
		"name", mapGet(p, "name"),
		"pid", mapInt(p, "process_id"),
		"ppid", mapInt(p, "parent_process_id"),
		"user", mapGet(p, "user"),
		"host", hostName,
		"operation_id", mapGet(p, "operation_id"),
	}
}

func ensureCallbackProcesses(t *testing.T, setup *MCPTestSetup) (*types.Callback, int) {
	t.Helper()
	cb, count := selectCallbackWithProcesses(t, setup)
	require.NotNil(t, cb)
	if count > 0 {
		return cb, count
	}
	// No existing process rows anywhere; issue a ps task and wait briefly.
	ensureTaskOnCallback(t, setup, cb)
	deadline := time.Now().Add(30 * time.Second)
	for {
		procs, err := setup.MythicClient.GetProcessesByCallback(setup.Ctx, cb.ID)
		if err == nil && len(procs) > 0 {
			return cb, len(procs)
		}
		if time.Now().After(deadline) {
			require.FailNowf(t, "No processes available", "callback %d still has no processes after ps task", cb.DisplayID)
		}
		time.Sleep(2 * time.Second)
	}
}

func treeNodes(item map[string]interface{}) (map[string]interface{}, []interface{}) {
	proc, _ := item["Process"].(map[string]interface{})
	if proc == nil {
		proc, _ = item["process"].(map[string]interface{})
	}
	children, _ := item["Children"].([]interface{})
	if children == nil {
		children, _ = item["children"].([]interface{})
	}
	return proc, children
}

func countTreeNodes(items []interface{}) int {
	total := 0
	for _, raw := range items {
		m, _ := raw.(map[string]interface{})
		if m == nil {
			continue
		}
		_, children := treeNodes(m)
		total += 1 + countTreeNodes(children)
	}
	return total
}

// requireProcessTreeInOperation asserts every Process node in a process tree
// belongs to operationID and returns the number of nodes checked.
func requireProcessTreeInOperation(t *testing.T, tool string, items []interface{}, operationID int) int {
	t.Helper()
	require.NotZero(t, operationID, "%s: test operation ID must be known", tool)
	count := 0
	var walk func([]interface{})
	walk = func(nodes []interface{}) {
		for _, raw := range nodes {
			m, _ := raw.(map[string]interface{})
			if m == nil {
				continue
			}
			proc, children := treeNodes(m)
			if proc == nil {
				proc = m
			}
			opVal, present := proc["operation_id"]
			require.Truef(t, present, "%s process tree node %d is missing operation_id", tool, count)
			require.Equalf(t, operationID, mapInt(proc, "operation_id"),
				"%s process tree node %d operation_id=%v must equal test operation %d", tool, count, opVal, operationID)
			count++
			walk(children)
		}
	}
	walk(items)
	logEvidence(t, tool, "scoping_context", "process_tree", "scoping_checked_rows", count, "scoping_operation_id", operationID)
	return count
}

// TestE2E_Processes_GetProcesses tests listing all processes
func TestE2E_Processes_GetProcesses(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)

	result, err := setup.CallMCPTool("mythic_get_processes", map[string]interface{}{})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_processes")
	require.NotEmpty(t, content, "expected process records from Mythic")
	requireItemsWithOperationID(t, "mythic_get_processes", content, operationID, "processes_list")
	first := firstItemForOperation(content, operationID)
	require.NotNil(t, first, "expected a process record in test operation %d", operationID)
	require.NotEmpty(t, mapString(first, "name"))
	assert.NotZero(t, mapInt(first, "process_id"))
	logEvidence(t, "mythic_get_processes", append([]any{"operation_id", operationID, "session_operation_id", operationID, "count", len(content)}, processEvidenceFields(first)...)...)
}

// TestE2E_Processes_GetProcessesByCallback tests listing processes by callback
func TestE2E_Processes_GetProcessesByCallback(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)
	cb, sdkCount := ensureCallbackProcesses(t, setup)
	requireCallbackInOperation(t, cb, operationID)

	result, err := setup.CallMCPTool("mythic_get_processes_by_callback", map[string]interface{}{
		"callback_id": cb.DisplayID,
	})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_processes_by_callback")
	require.NotEmpty(t, content, "callback %d should have processes", cb.DisplayID)
	requireItemsInOperation(t, "mythic_get_processes_by_callback", content, operationID, "processes_by_callback")
	first := itemMap(content, 0)
	require.NotNil(t, first)
	assert.NotEmpty(t, mapString(first, "name"))
	assert.NotZero(t, mapInt(first, "process_id"))
	assert.Equal(t, operationID, mapInt(first, "operation_id"))
	logEvidence(t, "mythic_get_processes_by_callback",
		append([]any{"operation_id", operationID, "session_operation_id", operationID, "callback", cb.DisplayID, "count", len(content), "sdk_count", sdkCount}, processEvidenceFields(first)...)...)
}

// TestE2E_Processes_GetProcessTree tests getting process tree
func TestE2E_Processes_GetProcessTree(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)
	cb, sdkCount := ensureCallbackProcesses(t, setup)
	requireCallbackInOperation(t, cb, operationID)

	result, err := setup.CallMCPTool("mythic_get_process_tree", map[string]interface{}{
		"callback_id": cb.DisplayID,
	})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_process_tree")
	require.NotEmpty(t, content, "callback %d should have process tree roots", cb.DisplayID)
	requireProcessTreeInOperation(t, "mythic_get_process_tree", content, operationID)

	firstRoot := itemMap(content, 0)
	require.NotNil(t, firstRoot)
	rootProc, _ := treeNodes(firstRoot)
	require.NotNil(t, rootProc, "process tree root should contain a Process object")
	assert.NotEmpty(t, mapString(rootProc, "name"))
	assert.Equal(t, operationID, mapInt(rootProc, "operation_id"))
	totalNodes := countTreeNodes(content)
	logEvidence(t, "mythic_get_process_tree",
		"operation_id", operationID,
		"session_operation_id", operationID,
		"callback", cb.DisplayID,
		"root_trees", len(content),
		"total_nodes", totalNodes,
		"sdk_count", sdkCount,
		"first_name", mapString(rootProc, "name"),
		"first_pid", mapInt(rootProc, "process_id"),
		"first_operation_id", mapInt(rootProc, "operation_id"))
}

// TestE2E_Processes_GetProcessesByHost tests listing processes by host
func TestE2E_Processes_GetProcessesByHost(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	operationID, ok := requireCurrentOperationIDOrReturn(t, setup)
	if !ok {
		return
	}
	cb, _ := ensureCallbackProcesses(t, setup)
	requireCallbackInOperation(t, cb, operationID)
	hosts, err := setup.MythicClient.GetHosts(setup.Ctx, operationID)
	require.NoError(t, err)
	require.NotEmpty(t, hosts)
	var hostID int
	hostName := ""
	for _, h := range hosts {
		if h != nil && strings.EqualFold(h.Hostname, cb.Host) {
			hostID = h.ID
			hostName = h.Hostname
			break
		}
	}
	if hostID == 0 {
		hostID = hosts[0].ID
		hostName = hosts[0].Hostname
	}

	result, err := setup.CallMCPTool("mythic_get_processes_by_host", map[string]interface{}{
		"host_id": hostID,
	})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_processes_by_host")
	require.NotEmpty(t, content, "host %d (%s) should have processes from callback %d", hostID, hostName, cb.DisplayID)
	requireItemsInOperation(t, "mythic_get_processes_by_host", content, operationID, "processes_by_host")
	first := itemMap(content, 0)
	require.NotNil(t, first)
	assert.Equal(t, operationID, mapInt(first, "operation_id"))
	logEvidence(t, "mythic_get_processes_by_host",
		append([]any{"operation_id", operationID, "session_operation_id", operationID, "host_id", hostID, "hostname", hostName, "callback", cb.DisplayID, "count", len(content)}, processEvidenceFields(first)...)...)
}

// TestE2E_Processes_ErrorHandling tests error scenarios
func TestE2E_Processes_ErrorHandling(t *testing.T) {
	setup := SetupSharedE2ETest(t)

	_, err := setup.CallMCPTool("mythic_get_processes_by_callback", map[string]interface{}{
		"callback_id": 999999,
	})
	assertToolError(t, "mythic_get_processes_by_callback", err, "not_found")

	_, err = setup.CallMCPTool("mythic_get_process_tree", map[string]interface{}{
		"callback_id": 999999,
	})
	assertToolError(t, "mythic_get_process_tree", err, "not_found")

	_, err = setup.CallMCPTool("mythic_get_processes_by_host", map[string]interface{}{
		"host_id": 999999,
	})
	assertToolError(t, "mythic_get_processes_by_host", err, "not_found")
}

// TestE2E_Processes_FullWorkflow tests complete process workflow
func TestE2E_Processes_FullWorkflow(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)
	cb, _ := ensureCallbackProcesses(t, setup)
	requireCallbackInOperation(t, cb, operationID)

	allResult, err := setup.CallMCPTool("mythic_get_processes", map[string]interface{}{})
	require.NoError(t, err)
	allProcs := requireContentList(t, allResult, "mythic_get_processes")
	require.NotEmpty(t, allProcs)
	requireItemsWithOperationID(t, "mythic_get_processes", allProcs, operationID, "processes_list")

	cbResult, err := setup.CallMCPTool("mythic_get_processes_by_callback", map[string]interface{}{
		"callback_id": cb.DisplayID,
	})
	require.NoError(t, err)
	cbProcs := requireContentList(t, cbResult, "mythic_get_processes_by_callback")
	require.NotEmpty(t, cbProcs)
	requireItemsInOperation(t, "mythic_get_processes_by_callback", cbProcs, operationID, "processes_by_callback")

	treeResult, err := setup.CallMCPTool("mythic_get_process_tree", map[string]interface{}{
		"callback_id": cb.DisplayID,
	})
	require.NoError(t, err)
	treeContent := requireContentList(t, treeResult, "mythic_get_process_tree")
	require.NotEmpty(t, treeContent)
	requireProcessTreeInOperation(t, "mythic_get_process_tree", treeContent, operationID)

	first := itemMap(cbProcs, 0)
	logEvidence(t, "processes_full_workflow",
		"operation_id", operationID,
		"session_operation_id", operationID,
		"all_processes", len(allProcs),
		"callback", cb.DisplayID,
		"callback_processes", len(cbProcs),
		"tree_roots", len(treeContent),
		"tree_total_nodes", countTreeNodes(treeContent),
		"first_name", mapString(first, "name"),
		"first_pid", mapInt(first, "process_id"),
		"first_operation_id", mapInt(first, "operation_id"))
}

// TestE2E_Processes_ProcessDetails tests detailed process information via MCP tools
func TestE2E_Processes_ProcessDetails(t *testing.T) {
	setup := SetupSharedE2ETest(t)
	operationID, _ := verifiedOperation(t, setup)
	cb, _ := ensureCallbackProcesses(t, setup)
	requireCallbackInOperation(t, cb, operationID)

	result, err := setup.CallMCPTool("mythic_get_processes_by_callback", map[string]interface{}{
		"callback_id": cb.DisplayID,
	})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_processes_by_callback")
	require.NotEmpty(t, content)
	requireItemsInOperation(t, "mythic_get_processes_by_callback", content, operationID, "processes_by_callback")

	limit := 3
	if len(content) < limit {
		limit = len(content)
	}
	for i := 0; i < limit; i++ {
		proc := itemMap(content, i)
		require.NotNil(t, proc)
		require.NotEmpty(t, mapString(proc, "name"))
		assert.NotZero(t, mapInt(proc, "process_id"))
		assert.Equal(t, operationID, mapInt(proc, "operation_id"))
		logEvidence(t, "mythic_get_processes_by_callback", append([]any{"callback", cb.DisplayID, "operation_id", operationID}, processEvidenceFields(proc)...)...)
	}
}
