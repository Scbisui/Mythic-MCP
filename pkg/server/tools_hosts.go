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
		Description: "Get all hosts tracked in a Mythic operation accessible to the authenticated session",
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
		Description: "Get network topology map showing host relationships for an operation accessible to the authenticated session",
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
	OperationID int `json:"operation_id,omitempty" jsonschema:"Optional operation ID; passed to Mythic, which enforces access. Omit to use Mythic's current/default operation."`
}

type getHostByIDArgs struct {
	HostID int `json:"host_id" jsonschema:"ID of the host"`
}

type getHostByHostnameArgs struct {
	Hostname string `json:"hostname" jsonschema:"Hostname to search for"`
}

type getHostNetworkMapArgs struct {
	OperationID int `json:"operation_id,omitempty" jsonschema:"Optional operation ID; passed to Mythic, which enforces access. Omit to use Mythic's current/default operation."`
}

type getCallbacksForHostArgs struct {
	Hostname string `json:"hostname" jsonschema:"Hostname to search for (case-insensitive). Get hostnames from mythic_get_hosts or mythic_get_all_callbacks."`
}

// Tool handlers

// handleGetHosts retrieves all hosts visible to the authenticated session
func (s *Server) handleGetHosts(ctx context.Context, req *mcp.CallToolRequest, args getHostsArgs) (*mcp.CallToolResult, any, error) {
	hosts, err := s.mythicClient.GetHosts(ctx, args.OperationID)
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

	header := fmt.Sprintf("Hosts (%d total):", len(hosts))
	if args.OperationID > 0 {
		header = fmt.Sprintf("Hosts in operation %d (%d total):", args.OperationID, len(hosts))
	}
	summary := header + "\n\nBreakdown by OS:\n"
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
// GetHostByID matches both callback display IDs (returned by GetHosts) and
// internal callback IDs, and Mythic enforces operation access.
func (s *Server) resolveHostByID(ctx context.Context, hostID int) (*types.HostInfo, error) {
	if hostID <= 0 {
		return nil, fmt.Errorf("host ID must be positive")
	}

	return s.mythicClient.GetHostByID(ctx, hostID)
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

// handleGetHostNetworkMap retrieves network topology for the authenticated session
func (s *Server) handleGetHostNetworkMap(ctx context.Context, req *mcp.CallToolRequest, args getHostNetworkMapArgs) (*mcp.CallToolResult, any, error) {
	networkMap, err := s.mythicClient.GetHostNetworkMap(ctx, args.OperationID)
	if err != nil {
		return nil, nil, translateError(err)
	}

	data, err := json.MarshalIndent(networkMap, "", "  ")
	if err != nil {
		return nil, nil, err
	}

	header := "Network map:"
	if args.OperationID > 0 {
		header = fmt.Sprintf("Network map for operation %d:", args.OperationID)
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{
				Text: fmt.Sprintf("%s\n\n%s",
					header, string(data)),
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
