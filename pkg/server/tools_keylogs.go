package server

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
)

// registerKeylogsTools registers keylogger data MCP tools
func (s *Server) registerKeylogsTools() {
	// mythic_get_keylogs - List all keylogs
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "mythic_get_keylogs",
		Description: "Get all keylogger data captured in the server's pinned operation",
	}, s.handleGetKeylogs)

	// mythic_get_keylogs_by_callback - List keylogs by callback
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "mythic_get_keylogs_by_callback",
		Description: "Get all keylogger data captured by a specific callback in the server's pinned operation",
	}, s.handleGetKeylogsByCallback)
}

// Tool argument types for keylog tools

type getKeylogsArgs struct{}

type getKeylogsByCallbackArgs struct {
	CallbackID int `json:"callback_id" jsonschema:"Callback display_id (the number shown in the Mythic UI, not the internal database id)"`
}

// Tool handlers

// handleGetKeylogs retrieves all keylogs
func (s *Server) handleGetKeylogs(ctx context.Context, req *mcp.CallToolRequest, args getKeylogsArgs) (*mcp.CallToolResult, any, error) {
	keylogs, err := s.mythicClient.GetKeylogs(ctx)
	if err != nil {
		return nil, nil, translateError(err)
	}
	keylogs = filterByOperationID(keylogs, s.scopedOperationID(), func(k *types.Keylog) int {
		if k == nil {
			return 0
		}
		return k.OperationID
	})

	data, err := json.MarshalIndent(keylogs, "", "  ")
	if err != nil {
		return nil, nil, err
	}

	// Calculate total keystrokes
	totalKeystrokes := 0
	for _, keylog := range keylogs {
		totalKeystrokes += len(keylog.Keystrokes)
	}

	summary := fmt.Sprintf("All keylogs (%d entries, ~%d keystrokes total):\n\n",
		len(keylogs), totalKeystrokes)

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{
				Text: fmt.Sprintf("%s%s", summary, string(data)),
			},
		},
	}, wrapList(keylogs), nil
}

// handleGetKeylogsByCallback retrieves keylogs for a callback
func (s *Server) handleGetKeylogsByCallback(ctx context.Context, req *mcp.CallToolRequest, args getKeylogsByCallbackArgs) (*mcp.CallToolResult, any, error) {
	// Args are callback display_id; SDK keylog queries filter on task.callback_id
	// which is the internal callback.id.
	callback, err := s.mythicClient.GetCallbackByID(ctx, args.CallbackID)
	if err != nil {
		return nil, nil, translateError(err)
	}
	if err := s.validateCallbackOperation(callback); err != nil {
		return nil, nil, err
	}

	keylogs, err := s.mythicClient.GetKeylogsByCallback(ctx, callback.ID)
	if err != nil {
		return nil, nil, translateError(err)
	}
	keylogs = filterByOperationID(keylogs, s.scopedOperationID(), func(k *types.Keylog) int {
		if k == nil {
			return 0
		}
		return k.OperationID
	})

	data, err := json.MarshalIndent(keylogs, "", "  ")
	if err != nil {
		return nil, nil, err
	}

	// Build summary by window
	windowMap := make(map[string]int)
	totalKeystrokes := 0
	for _, keylog := range keylogs {
		windowMap[keylog.Window]++
		totalKeystrokes += len(keylog.Keystrokes)
	}

	summary := fmt.Sprintf("Keylogs for callback %d (%d entries, ~%d keystrokes):\n\n",
		args.CallbackID, len(keylogs), totalKeystrokes)

	if len(windowMap) > 0 {
		summary += "Breakdown by window:\n"
		for window, count := range windowMap {
			if window == "" {
				window = "(unknown)"
			}
			summary += fmt.Sprintf("  - %s: %d keylog(s)\n", window, count)
		}
		summary += "\n"
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{
				Text: fmt.Sprintf("%sFull details:\n\n%s", summary, string(data)),
			},
		},
	}, wrapList(keylogs), nil
}
