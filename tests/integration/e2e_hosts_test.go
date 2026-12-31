//go:build integration && e2e
// +build integration,e2e

package integration

import (
	"testing"

	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func selectHostInOperation(t *testing.T, setup *MCPTestSetup, operationID int) (*types.HostInfo, []*types.HostInfo) {
	t.Helper()
	hosts, err := setup.MythicClient.GetHosts(setup.Ctx, operationID)
	require.NoError(t, err)
	require.NotEmpty(t, hosts, "no hosts in operation %d", operationID)
	// Prefer the host of a seeded active callback so related callback queries are non-empty.
	if cb := selectSeededCallback(t, setup); cb != nil {
		for _, h := range hosts {
			if h != nil && h.Hostname == cb.Host {
				return h, hosts
			}
		}
	}
	for _, h := range hosts {
		if h != nil && h.Hostname != "" {
			return h, hosts
		}
	}
	return hosts[0], hosts
}

func hostEvidenceFields(h map[string]interface{}) []any {
	return []any{
		"host_id", mapGet(h, "id"),
		"hostname", mapGet(h, "host"),
		"ip", mapGet(h, "ip"),
		"os", mapGet(h, "os"),
		"architecture", mapGet(h, "architecture"),
		"domain", mapGet(h, "domain"),
		"operation_id", mapGet(h, "operation_id"),
	}
}

// TestE2E_Hosts_GetHosts tests listing all hosts in an operation
func TestE2E_Hosts_GetHosts(t *testing.T) {
	setup := SetupE2ETest(t)

	operationID, ok := requireCurrentOperationIDOrReturn(t, setup)
	if !ok {
		return
	}

	result, err := setup.CallMCPTool("mythic_get_hosts", map[string]interface{}{
		"operation_id": operationID,
	})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_hosts")
	require.NotEmpty(t, content, "expected hosts in operation %d", operationID)
	requireItemsScopedToOperation(t, "mythic_get_hosts", content, operationID, "hosts_list")
	first := itemMap(content, 0)
	require.NotNil(t, first)
	assert.NotZero(t, mapInt(first, "id"))
	assert.Equal(t, operationID, mapInt(first, "operation_id"))
	logEvidence(t, "mythic_get_hosts", append([]any{"count", len(content), "requested_operation_id", operationID, "pinned_operation_id", operationID}, hostEvidenceFields(first)...)...)
}

// TestE2E_Hosts_GetHostByID tests getting a specific host by ID
func TestE2E_Hosts_GetHostByID(t *testing.T) {
	setup := SetupE2ETest(t)

	operationID, ok := requireCurrentOperationIDOrReturn(t, setup)
	if !ok {
		return
	}
	host, _ := selectHostInOperation(t, setup, operationID)

	result, err := setup.CallMCPTool("mythic_get_host_by_id", map[string]interface{}{
		"host_id": host.ID,
	})
	require.NoError(t, err)
	meta := requireMetadataMap(t, result, "mythic_get_host_by_id")
	assert.Equal(t, host.ID, mapInt(meta, "id"))
	assert.Equal(t, host.Hostname, mapString(meta, "host"))
	assert.Equal(t, operationID, mapInt(meta, "operation_id"))
	logEvidence(t, "mythic_get_host_by_id", append([]any{"pinned_operation_id", operationID}, hostEvidenceFields(meta)...)...)
}

// TestE2E_Hosts_GetHostByHostname tests getting a host by hostname
func TestE2E_Hosts_GetHostByHostname(t *testing.T) {
	setup := SetupE2ETest(t)

	operationID, ok := requireCurrentOperationIDOrReturn(t, setup)
	if !ok {
		return
	}
	host, _ := selectHostInOperation(t, setup, operationID)
	require.NotEmpty(t, host.Hostname)

	result, err := setup.CallMCPTool("mythic_get_host_by_hostname", map[string]interface{}{
		"hostname": host.Hostname,
	})
	require.NoError(t, err)
	meta := requireMetadataMap(t, result, "mythic_get_host_by_hostname")
	assert.Equal(t, host.Hostname, mapString(meta, "host"))
	// mythic_get_hosts assigns operation-scoped synthetic IDs while
	// mythic_get_host_by_hostname resolves the underlying callback-derived ID;
	// both refer to the same hostname/operation.
	assert.Equal(t, host.OperationID, mapInt(meta, "operation_id"))
	logEvidence(t, "mythic_get_host_by_hostname", hostEvidenceFields(meta)...)
}

// TestE2E_Hosts_GetHostNetworkMap tests getting network map for operation
func TestE2E_Hosts_GetHostNetworkMap(t *testing.T) {
	setup := SetupE2ETest(t)

	operationID, ok := requireCurrentOperationIDOrReturn(t, setup)
	if !ok {
		return
	}

	result, err := setup.CallMCPTool("mythic_get_host_network_map", map[string]interface{}{
		"operation_id": operationID,
	})
	require.NoError(t, err)
	meta := requireMetadataMap(t, result, "mythic_get_host_network_map")
	hosts := mapSlice(meta, "hosts")
	connections := mapSlice(meta, "connections")
	require.NotEmpty(t, hosts, "network map should include hosts")
	requireItemsScopedToOperation(t, "mythic_get_host_network_map", hosts, operationID, "network_map_hosts")
	logEvidence(t, "mythic_get_host_network_map",
		"operation_id", operationID,
		"pinned_operation_id", operationID,
		"hosts", len(hosts),
		"connections", len(connections),
		"metadata_keys", func() []string {
			md, _ := mapGet(meta, "metadata").(map[string]interface{})
			out := make([]string, 0, len(md))
			for k := range md {
				out = append(out, k)
			}
			return out
		}())
}

// TestE2E_Hosts_GetCallbacksForHost tests listing callbacks on a host
func TestE2E_Hosts_GetCallbacksForHost(t *testing.T) {
	setup := SetupE2ETest(t)

	operationID, ok := requireCurrentOperationIDOrReturn(t, setup)
	if !ok {
		return
	}
	host, _ := selectHostInOperation(t, setup, operationID)

	result, err := setup.CallMCPTool("mythic_get_callbacks_for_host", map[string]interface{}{
		"hostname": host.Hostname,
	})
	require.NoError(t, err)
	content := requireContentList(t, result, "mythic_get_callbacks_for_host")
	require.NotEmpty(t, content, "selected host %s should have callbacks", host.Hostname)
	requireItemsScopedToOperation(t, "mythic_get_callbacks_for_host", content, operationID, "callbacks_for_host")
	first := itemMap(content, 0)
	require.NotNil(t, first)
	assert.Equal(t, host.Hostname, mapString(first, "host"))
	assert.Equal(t, operationID, mapInt(first, "operation_id"))
	logEvidence(t, "mythic_get_callbacks_for_host",
		"operation_id", operationID,
		"pinned_operation_id", operationID,
		"hostname", host.Hostname,
		"count", len(content),
		"first_display_id", mapInt(first, "display_id"),
		"first_user", mapString(first, "user"),
		"first_active", mapBool(first, "active"),
		"first_operation_id", mapInt(first, "operation_id"))
}

// TestE2E_Hosts_ErrorHandling tests error scenarios
func TestE2E_Hosts_ErrorHandling(t *testing.T) {
	setup := SetupE2ETest(t)

	_, err := setup.CallMCPTool("mythic_get_host_by_id", map[string]interface{}{
		"host_id": 999999,
	})
	assertToolError(t, "mythic_get_host_by_id", err, "not_found")

	_, err = setup.CallMCPTool("mythic_get_host_by_hostname", map[string]interface{}{
		"hostname": "nonexistent-host-12345",
	})
	assertToolError(t, "mythic_get_host_by_hostname", err, "not_found")

	_, err = setup.CallMCPTool("mythic_get_callbacks_for_host", map[string]interface{}{
		"hostname": "nonexistent-host-12345",
	})
	assertToolError(t, "mythic_get_callbacks_for_host", err, "not_found")

	// A mismatched operation ID must be rejected by the current-operation
	// boundary rather than queried against another operation.
	_, err = setup.CallMCPTool("mythic_get_hosts", map[string]interface{}{
		"operation_id": 999999,
	})
	assertToolError(t, "mythic_get_hosts", err, "permission_denied")
}

// TestE2E_Hosts_FullWorkflow tests complete host workflow
func TestE2E_Hosts_FullWorkflow(t *testing.T) {
	setup := SetupE2ETest(t)

	operationID, ok := requireCurrentOperationIDOrReturn(t, setup)
	if !ok {
		return
	}

	hostsResult, err := setup.CallMCPTool("mythic_get_hosts", map[string]interface{}{
		"operation_id": operationID,
	})
	require.NoError(t, err)
	hostsContent := requireContentList(t, hostsResult, "mythic_get_hosts")
	require.NotEmpty(t, hostsContent)

	host, allHosts := selectHostInOperation(t, setup, operationID)

	hostByIDResult, err := setup.CallMCPTool("mythic_get_host_by_id", map[string]interface{}{
		"host_id": host.ID,
	})
	require.NoError(t, err)
	byIDMeta := requireMetadataMap(t, hostByIDResult, "mythic_get_host_by_id")
	assert.Equal(t, host.Hostname, mapString(byIDMeta, "host"))

	hostByNameResult, err := setup.CallMCPTool("mythic_get_host_by_hostname", map[string]interface{}{
		"hostname": host.Hostname,
	})
	require.NoError(t, err)
	byNameMeta := requireMetadataMap(t, hostByNameResult, "mythic_get_host_by_hostname")
	assert.Equal(t, host.Hostname, mapString(byNameMeta, "host"))
	assert.Equal(t, host.OperationID, mapInt(byNameMeta, "operation_id"))

	callbacksResult, err := setup.CallMCPTool("mythic_get_callbacks_for_host", map[string]interface{}{
		"hostname": host.Hostname,
	})
	require.NoError(t, err)
	hostCallbacks := requireContentList(t, callbacksResult, "mythic_get_callbacks_for_host")
	require.NotEmpty(t, hostCallbacks)

	networkMapResult, err := setup.CallMCPTool("mythic_get_host_network_map", map[string]interface{}{
		"operation_id": operationID,
	})
	require.NoError(t, err)
	networkMeta := requireMetadataMap(t, networkMapResult, "mythic_get_host_network_map")
	networkHosts := mapSlice(networkMeta, "hosts")
	connections := mapSlice(networkMeta, "connections")
	require.NotEmpty(t, networkHosts)

	logEvidence(t, "hosts_full_workflow",
		"operation_id", operationID,
		"hosts", len(allHosts),
		"host_id", mapInt(byIDMeta, "id"),
		"hostname", mapString(byIDMeta, "host"),
		"ip", mapString(byIDMeta, "ip"),
		"os", mapString(byIDMeta, "os"),
		"host_callbacks", len(hostCallbacks),
		"network_hosts", len(networkHosts),
		"network_connections", len(connections),
		"by_name_hostname", mapString(byNameMeta, "host"),
		"by_name_id", mapInt(byNameMeta, "id"),
		"by_id_synthetic", mapInt(byIDMeta, "id"))
}

// TestE2E_Hosts_HostDetails tests detailed host information via MCP tools
func TestE2E_Hosts_HostDetails(t *testing.T) {
	setup := SetupE2ETest(t)

	operationID, ok := requireCurrentOperationIDOrReturn(t, setup)
	if !ok {
		return
	}
	hosts, err := setup.MythicClient.GetHosts(setup.Ctx, operationID)
	require.NoError(t, err)
	require.NotEmpty(t, hosts, "no hosts available to test")

	limit := 3
	if len(hosts) < limit {
		limit = len(hosts)
	}
	for i := 0; i < limit; i++ {
		host := hosts[i]
		result, err := setup.CallMCPTool("mythic_get_host_by_id", map[string]interface{}{
			"host_id": host.ID,
		})
		require.NoError(t, err)
		meta := requireMetadataMap(t, result, "mythic_get_host_by_id")
		assert.Equal(t, host.ID, mapInt(meta, "id"))
		assert.Equal(t, host.Hostname, mapString(meta, "host"))
		logEvidence(t, "mythic_get_host_by_id", hostEvidenceFields(meta)...)
	}
}
