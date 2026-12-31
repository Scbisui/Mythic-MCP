package server

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
)

// registerHostsTools registers host management MCP tools
func (s *Server) registerHostsTools() {
	// mythic_get_hosts - List all hosts in an operation
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "mythic_get_hosts",
		Description: "Get all hosts tracked in a specific operation",
	}, s.handleGetHosts)

	// mythic_get_host_by_id - Get host by ID
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "mythic_get_host_by_id",
		Description: "Get detailed information about a specific host by its ID",
	}, s.handleGetHostByID)

	// mythic_get_host_by_hostname - Get host by hostname
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "mythic_get_host_by_hostname",
		Description: "Get detailed information about a specific host by its hostname",
	}, s.handleGetHostByHostname)

	// mythic_get_host_network_map - Get network map
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "mythic_get_host_network_map",
		Description: "Get network topology map showing host relationships in an operation",
	}, s.handleGetHostNetworkMap)

	// mythic_get_callbacks_for_host - Get callbacks on a host
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name: "mythic_get_callbacks_for_host",
		Description: "Get all callbacks (agents) running on a specific host, searched by hostname. " +
			"Use mythic_get_hosts to find available hostnames.",
	}, s.handleGetCallbacksForHost)
}

// Tool argument types for host tools

type getHostsArgs struct {
	OperationID int `json:"operation_id,omitempty" jsonschema:"Optional operation ID. Must match the server's pinned operation ID; defaults to the pinned operation when omitted."`
}

type getHostByIDArgs struct {
	HostID int `json:"host_id" jsonschema:"ID of the host"`
}

type getHostByHostnameArgs struct {
	Hostname string `json:"hostname" jsonschema:"Hostname to search for"`
}

type getHostNetworkMapArgs struct {
	OperationID int `json:"operation_id,omitempty" jsonschema:"Optional operation ID. Must match the server's pinned operation ID; defaults to the pinned operation when omitted."`
}

type getCallbacksForHostArgs struct {
	Hostname string `json:"hostname" jsonschema:"Hostname to search for (case-insensitive). Get hostnames from mythic_get_hosts or mythic_get_all_callbacks."`
}

// Tool handlers

// handleGetHosts retrieves all hosts in an operation
func (s *Server) handleGetHosts(ctx context.Context, req *mcp.CallToolRequest, args getHostsArgs) (*mcp.CallToolResult, any, error) {
	operationID, err := s.requireOperationID(ctx, args.OperationID)
	if err != nil {
		return nil, nil, translateError(err)
	}

	hosts, err := s.mythicClient.GetHosts(ctx, operationID)
	if err != nil {
		return nil, nil, translateError(err)
	}

	data, err := json.MarshalIndent(hosts, "", "  ")
	if err != nil {
		return nil, nil, err
	}

	// Build summary by OS
	osMap := make(map[string]int)
	for _, host := range hosts {
		osMap[host.OS]++
	}

	summary := fmt.Sprintf("Hosts in operation %d (%d total):\n\n", operationID, len(hosts))
	summary += "Breakdown by OS:\n"
	for os, count := range osMap {
		summary += fmt.Sprintf("  - %s: %d host(s)\n", os, count)
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{
				Text: fmt.Sprintf("%s\nFull details:\n\n%s", summary, string(data)),
			},
		},
	}, wrapList(hosts), nil
}

// resolveHostByID resolves a host ID consistently with mythic_get_hosts.
// Hosts are derived from callbacks; GetHosts may assign operation-scoped
// synthetic IDs while GetHostByID looks up callback IDs. Prefer matching the
// IDs returned by GetHosts so the host_id from mythic_get_hosts always works,
// then fall back to GetHostByID for direct callback-ID callers. Every lookup
// is scoped to the current operation and cross-operation results are rejected.
func (s *Server) resolveHostByID(ctx context.Context, hostID int) (*types.HostInfo, error) {
	if hostID <= 0 {
		return nil, fmt.Errorf("host ID must be positive")
	}

	if err := s.mythicClient.EnsureAuthenticated(ctx); err != nil {
		return nil, fmt.Errorf("failed to authenticate with Mythic: %w", err)
	}

	opID := 0
	if pinnedID, _ := s.pinnedOperation(); pinnedID > 0 {
		opID = pinnedID
	} else if current := s.mythicClient.GetCurrentOperation(); current != nil && *current > 0 {
		opID = *current
	} else {
		me, err := s.mythicClient.GetMe(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to determine current operation: %w", err)
		}
		if me.CurrentOperation == nil || me.CurrentOperation.ID <= 0 {
			return nil, fmt.Errorf("no current operation set")
		}
		opID = me.CurrentOperation.ID
	}

	hosts, err := s.mythicClient.GetHosts(ctx, opID)
	if err != nil {
		return nil, fmt.Errorf("failed to list hosts in operation %d: %w", opID, err)
	}
	for _, host := range hosts {
		if host == nil || host.ID != hostID {
			continue
		}
		if host.OperationID != opID {
			return nil, fmt.Errorf("host %d belongs to operation %d, not current operation %d", hostID, host.OperationID, opID)
		}
		return host, nil
	}

	host, err := s.mythicClient.GetHostByIDByOperation(ctx, hostID, opID)
	if err != nil {
		return nil, err
	}
	if host != nil && host.OperationID != opID {
		return nil, fmt.Errorf("host %d belongs to operation %d, not current operation %d", hostID, host.OperationID, opID)
	}
	return host, nil
}

// handleGetHostByID retrieves a specific host by ID
func (s *Server) handleGetHostByID(ctx context.Context, req *mcp.CallToolRequest, args getHostByIDArgs) (*mcp.CallToolResult, any, error) {
	host, err := s.resolveHostByID(ctx, args.HostID)
	if err != nil {
		return nil, nil, translateError(err)
	}

	data, err := json.MarshalIndent(host, "", "  ")
	if err != nil {
		return nil, nil, err
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{
				Text: fmt.Sprintf("Host %s (ID: %d):\nIP: %s\nOS: %s\nArchitecture: %s\n\n%s",
					host.Hostname, host.ID, host.IP, host.OS, host.Architecture, string(data)),
			},
		},
	}, host, nil
}

// handleGetHostByHostname retrieves a host by hostname
func (s *Server) handleGetHostByHostname(ctx context.Context, req *mcp.CallToolRequest, args getHostByHostnameArgs) (*mcp.CallToolResult, any, error) {
	host, err := s.mythicClient.GetHostByHostname(ctx, args.Hostname)
	if err != nil {
		return nil, nil, translateError(err)
	}

	data, err := json.MarshalIndent(host, "", "  ")
	if err != nil {
		return nil, nil, err
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{
				Text: fmt.Sprintf("Host %s (ID: %d):\nIP: %s\nOS: %s\nArchitecture: %s\n\n%s",
					host.Hostname, host.ID, host.IP, host.OS, host.Architecture, string(data)),
			},
		},
	}, host, nil
}

// handleGetHostNetworkMap retrieves network topology for operation
func (s *Server) handleGetHostNetworkMap(ctx context.Context, req *mcp.CallToolRequest, args getHostNetworkMapArgs) (*mcp.CallToolResult, any, error) {
	operationID, err := s.requireOperationID(ctx, args.OperationID)
	if err != nil {
		return nil, nil, translateError(err)
	}

	networkMap, err := s.mythicClient.GetHostNetworkMap(ctx, operationID)
	if err != nil {
		return nil, nil, translateError(err)
	}

	data, err := json.MarshalIndent(networkMap, "", "  ")
	if err != nil {
		return nil, nil, err
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{
				Text: fmt.Sprintf("Network map for operation %d:\n\n%s",
					operationID, string(data)),
			},
		},
	}, networkMap, nil
}

// handleGetCallbacksForHost retrieves callbacks running on a host
func (s *Server) handleGetCallbacksForHost(ctx context.Context, req *mcp.CallToolRequest, args getCallbacksForHostArgs) (*mcp.CallToolResult, any, error) {
	callbacks, err := s.mythicClient.GetCallbacksForHost(ctx, args.Hostname)
	if err != nil {
		return nil, nil, translateError(err)
	}

	// Host tools treat an unknown hostname as not-found (consistent with
	// mythic_get_host_by_hostname). Since hosts are derived from callbacks, an
	// empty callback list means the host does not exist unless a host lookup
	// succeeds (e.g. race with a new callback).
	if len(callbacks) == 0 {
		if _, hostErr := s.mythicClient.GetHostByHostname(ctx, args.Hostname); hostErr != nil {
			return nil, nil, translateError(hostErr)
		}
	}

	data, err := json.MarshalIndent(callbacks, "", "  ")
	if err != nil {
		return nil, nil, err
	}

	// Build summary by status
	statusMap := make(map[string]int)
	for _, callback := range callbacks {
		status := "inactive"
		if callback.Active {
			status = "active"
		}
		statusMap[status]++
	}

	summary := fmt.Sprintf("Callbacks on host %s (%d total):\n\n", args.Hostname, len(callbacks))
	summary += "Breakdown by status:\n"
	for status, count := range statusMap {
		summary += fmt.Sprintf("  - %s: %d callback(s)\n", status, count)
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{
				Text: fmt.Sprintf("%s\nFull details:\n\n%s", summary, string(data)),
			},
		},
	}, wrapList(callbacks), nil
}
