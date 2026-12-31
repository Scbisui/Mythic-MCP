package server

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
)

// registerProcessesTools registers process enumeration MCP tools
func (s *Server) registerProcessesTools() {
	// mythic_get_processes - List all processes
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "mythic_get_processes",
		Description: "Get a list of all processes enumerated in the current Mythic operation",
	}, s.handleGetProcesses)

	// mythic_get_processes_by_callback - List processes by callback
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "mythic_get_processes_by_callback",
		Description: "Get all processes enumerated by a specific callback",
	}, s.handleGetProcessesByCallback)

	// mythic_get_process_tree - Get process tree
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "mythic_get_process_tree",
		Description: "Get process tree structure for a callback showing parent-child relationships",
	}, s.handleGetProcessTree)

	// mythic_get_processes_by_host - List processes by host
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "mythic_get_processes_by_host",
		Description: "Get all processes enumerated on a specific host",
	}, s.handleGetProcessesByHost)
}

// Tool argument types for process tools

type getProcessesArgs struct{}

type getProcessesByCallbackArgs struct {
	CallbackID int `json:"callback_id" jsonschema:"Callback display_id (the number shown in the Mythic UI, not the internal database id)"`
}

type getProcessTreeArgs struct {
	CallbackID int `json:"callback_id" jsonschema:"Callback display_id (the number shown in the Mythic UI, not the internal database id)"`
}

type getProcessesByHostArgs struct {
	HostID int `json:"host_id" jsonschema:"ID of the host"`
}

// Tool handlers

// handleGetProcesses retrieves all processes
func (s *Server) handleGetProcesses(ctx context.Context, req *mcp.CallToolRequest, args getProcessesArgs) (*mcp.CallToolResult, any, error) {
	opID, err := s.requireScopedOperationID(ctx, "processes")
	if err != nil {
		return nil, nil, translateError(err)
	}
	processes, err := s.mythicClient.GetProcesses(ctx)
	if err != nil {
		return nil, nil, translateError(err)
	}
	processes = filterByOperationID(processes, opID, func(p *types.Process) int {
		if p == nil {
			return 0
		}
		return p.OperationID
	})

	data, err := json.MarshalIndent(processes, "", "  ")
	if err != nil {
		return nil, nil, err
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{
				Text: fmt.Sprintf("All processes (%d total):\n\n%s", len(processes), string(data)),
			},
		},
	}, wrapList(processes), nil
}

// handleGetProcessesByCallback retrieves processes for a callback
func (s *Server) handleGetProcessesByCallback(ctx context.Context, req *mcp.CallToolRequest, args getProcessesByCallbackArgs) (*mcp.CallToolResult, any, error) {
	opID, err := s.requireScopedOperationID(ctx, "processes")
	if err != nil {
		return nil, nil, translateError(err)
	}
	// Args are callback display_id; mythictree process queries filter on the
	// internal callback_id, so resolve display_id -> callback.ID first.
	callback, err := s.mythicClient.GetCallbackByID(ctx, args.CallbackID)
	if err != nil {
		return nil, nil, translateError(err)
	}
	if err := s.validateCallbackOperation(callback); err != nil {
		return nil, nil, err
	}

	processes, err := s.mythicClient.GetProcessesByCallback(ctx, callback.ID)
	if err != nil {
		return nil, nil, translateError(err)
	}
	processes = filterByOperationID(processes, opID, func(p *types.Process) int {
		if p == nil {
			return 0
		}
		return p.OperationID
	})

	data, err := json.MarshalIndent(processes, "", "  ")
	if err != nil {
		return nil, nil, err
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{
				Text: fmt.Sprintf("Processes enumerated by callback %d (%d total):\n\n%s",
					args.CallbackID, len(processes), string(data)),
			},
		},
	}, wrapList(processes), nil
}

// handleGetProcessTree retrieves process tree for a callback
func (s *Server) handleGetProcessTree(ctx context.Context, req *mcp.CallToolRequest, args getProcessTreeArgs) (*mcp.CallToolResult, any, error) {
	opID, err := s.requireScopedOperationID(ctx, "process tree")
	if err != nil {
		return nil, nil, translateError(err)
	}
	// Args are callback display_id; GetProcessTree queries mythictree by the
	// internal callback_id, so resolve display_id -> callback.ID first.
	callback, err := s.mythicClient.GetCallbackByID(ctx, args.CallbackID)
	if err != nil {
		return nil, nil, translateError(err)
	}
	if err := s.validateCallbackOperation(callback); err != nil {
		return nil, nil, err
	}

	processTree, err := s.mythicClient.GetProcessTree(ctx, callback.ID)
	if err != nil {
		return nil, nil, translateError(err)
	}
	processTree = filterProcessTreeByOperation(processTree, opID)

	data, err := json.MarshalIndent(processTree, "", "  ")
	if err != nil {
		return nil, nil, err
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{
				Text: fmt.Sprintf("Process tree for callback %d (%d nodes):\n\n%s",
					args.CallbackID, len(processTree), string(data)),
			},
		},
	}, wrapList(processTree), nil
}

// handleGetProcessesByHost retrieves processes for a host
func (s *Server) handleGetProcessesByHost(ctx context.Context, req *mcp.CallToolRequest, args getProcessesByHostArgs) (*mcp.CallToolResult, any, error) {
	// Resolve the host using the same ID scheme as mythic_get_hosts, then
	// query the host's operation and filter by hostname. This avoids relying
	// on SDK GetProcessesByHost's callback-ID-only host lookup when host IDs
	// are operation-scoped synthetic IDs.
	currentOpID, err := s.requireOperationID(ctx, 0)
	if err != nil {
		return nil, nil, translateError(err)
	}
	host, err := s.resolveHostByID(ctx, args.HostID)
	if err != nil {
		return nil, nil, translateError(err)
	}

	opID := host.OperationID
	if opID == 0 {
		opID = currentOpID
	} else if opID != currentOpID {
		return nil, nil, fmt.Errorf("permission denied: host %d belongs to operation %d, not current operation %d", args.HostID, opID, currentOpID)
	}

	allProcesses, err := s.mythicClient.GetProcessesByOperation(ctx, opID)
	if err != nil {
		return nil, nil, translateError(err)
	}

	processes := make([]*types.Process, 0)
	for _, process := range allProcesses {
		if process == nil || process.OperationID != opID {
			continue
		}
		if process.Host != nil && strings.EqualFold(process.Host.Host, host.Hostname) {
			processes = append(processes, process)
		}
	}

	data, err := json.MarshalIndent(processes, "", "  ")
	if err != nil {
		return nil, nil, err
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{
				Text: fmt.Sprintf("Processes on host %d (%d total):\n\n%s",
					args.HostID, len(processes), string(data)),
			},
		},
	}, wrapList(processes), nil
}

// filterProcessTreeByOperation recursively removes any node whose process is
// missing or belongs to a different operation, including nested children.
func filterProcessTreeByOperation(nodes []*types.ProcessTree, opID int) []*types.ProcessTree {
	if opID <= 0 {
		return []*types.ProcessTree{}
	}
	out := make([]*types.ProcessTree, 0, len(nodes))
	for _, node := range nodes {
		if node == nil || node.Process == nil || node.Process.OperationID != opID {
			continue
		}
		filtered := &types.ProcessTree{
			Process:  node.Process,
			Children: []*types.ProcessTree{},
		}
		if len(node.Children) > 0 {
			filtered.Children = filterProcessTreeByOperation(node.Children, opID)
		}
		out = append(out, filtered)
	}
	return out
}
