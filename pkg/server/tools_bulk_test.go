package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nbaertsch/Mythic-MCP/pkg/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func intSliceFromJSON(t *testing.T, v interface{}) []int {
	t.Helper()
	raw, ok := v.([]interface{})
	if !ok {
		t.Errorf("expected []interface{}, got %T", v)
		return nil
	}
	out := make([]int, 0, len(raw))
	for _, item := range raw {
		f, ok := item.(float64)
		if !ok {
			t.Errorf("expected float64, got %T", item)
			continue
		}
		out = append(out, int(f))
	}
	return out
}

func intFromJSON(t *testing.T, v interface{}) int {
	t.Helper()
	f, ok := v.(float64)
	if !ok {
		t.Errorf("expected float64, got %T", v)
		return 0
	}
	return int(f)
}

// TestHandleIssueTaskBulk_StructuredContentIsWrappedObject verifies that
// handleIssueTaskBulk returns an MCP-compliant structuredContent object
// ({"items": [...], "count": N}) while preserving result order and the text
// summary, with GraphQL and webhook calls served by an httptest mock.
func TestHandleIssueTaskBulk_StructuredContentIsWrappedObject(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/create_task_webhook":
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("failed to read webhook body: %v", err)
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
			var payload struct {
				Input struct {
					CallbackDisplayID int    `json:"callback_display_id"`
					Command           string `json:"command"`
				} `json:"input"`
			}
			if err := json.Unmarshal(body, &payload); err != nil {
				t.Errorf("failed to decode webhook payload: %v", err)
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			if payload.Input.CallbackDisplayID == 2 {
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"status": "error",
					"error":  "opsec blocked",
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"status":     "success",
				"id":         payload.Input.CallbackDisplayID * 100,
				"display_id": payload.Input.CallbackDisplayID*10 + 1,
			})

		case "/graphql/":
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("failed to read GraphQL body: %v", err)
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
			var req struct {
				Query     string                 `json:"query"`
				Variables map[string]interface{} `json:"variables"`
			}
			if err := json.Unmarshal(body, &req); err != nil {
				t.Errorf("failed to decode GraphQL request: %v", err)
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}

			var data map[string]interface{}
			switch {
			case strings.Contains(req.Query, "callback(where: {display_id: {_in:"):
				ids := intSliceFromJSON(t, req.Variables["display_ids"])
				rows := make([]map[string]interface{}, 0, len(ids))
				for _, id := range ids {
					rows = append(rows, map[string]interface{}{
						"display_id":   id,
						"operation_id": 5,
					})
				}
				data = map[string]interface{}{"callback": rows}
			case strings.Contains(req.Query, "task(where: {display_id: {_eq:"):
				displayID := intFromJSON(t, req.Variables["display_id"])
				data = map[string]interface{}{
					"task": []map[string]interface{}{{
						"id":                          displayID * 10,
						"display_id":                  displayID,
						"agent_task_id":               "",
						"command_name":                "ps",
						"params":                      "",
						"display_params":              "ps",
						"original_params":             "",
						"status":                      "submitted",
						"completed":                   false,
						"comment":                     "",
						"timestamp":                   "",
						"callback_id":                 1,
						"callback":                    map[string]interface{}{"display_id": 1},
						"operator_id":                 1,
						"operation_id":                5,
						"response_count":              0,
						"is_interactive_task":         false,
						"tasking_location":            "command_line",
						"parameter_group_name":        "",
						"stdout":                      "",
						"stderr":                      "",
						"completed_callback_function": "",
						"subtask_callback_function":   "",
						"group_callback_function":     "",
						"opsec_pre_bypassed":          false,
						"opsec_pre_message":           "",
						"opsec_post_bypassed":         false,
						"opsec_post_message":          "",
					}},
				}
			default:
				t.Errorf("unexpected GraphQL query: %s", req.Query)
				http.Error(w, "unexpected query", http.StatusBadRequest)
				return
			}

			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": data})

		default:
			t.Errorf("unexpected request path: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	s, err := NewServer(&config.Config{MythicURL: srv.URL, APIToken: "mtk_test", SSL: false})
	require.NoError(t, err)
	s.mythicClient.SetCurrentOperation(5)
	t.Cleanup(func() { _ = s.Close() })

	res, structured, err := s.handleIssueTaskBulk(context.Background(), &mcp.CallToolRequest{}, issueTaskBulkArgs{
		CallbackIDs: []int{1, 2},
		Command:     "ps",
	})
	require.NoError(t, err)
	require.NotNil(t, res)
	require.NotNil(t, structured)

	obj, ok := structured.(map[string]interface{})
	require.True(t, ok, "structuredContent must be a map/object, got %T", structured)
	assert.Equal(t, 2, obj["count"])

	items, ok := obj["items"].([]bulkTaskResult)
	require.True(t, ok, "items must be []bulkTaskResult, got %T", obj["items"])
	require.Len(t, items, 2)
	assert.Equal(t, 1, items[0].CallbackID)
	assert.True(t, items[0].Success)
	assert.NotNil(t, items[0].Task)
	assert.Equal(t, 2, items[1].CallbackID)
	assert.False(t, items[1].Success)
	assert.Contains(t, items[1].Error, "opsec blocked")

	// structuredContent must JSON-marshal as an object, not an array.
	data, err := json.Marshal(structured)
	require.NoError(t, err)
	assert.Equal(t, byte('{'), data[0], "structuredContent must marshal to a JSON object")
	var parsed map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &parsed))
	assert.Equal(t, float64(2), parsed["count"])
	parsedItems, ok := parsed["items"].([]interface{})
	require.True(t, ok)
	require.Len(t, parsedItems, 2)
	first := parsedItems[0].(map[string]interface{})
	second := parsedItems[1].(map[string]interface{})
	assert.Equal(t, float64(1), first["callback_id"])
	assert.Equal(t, true, first["success"])
	assert.Equal(t, float64(2), second["callback_id"])
	assert.Equal(t, false, second["success"])

	// Text summary is preserved.
	require.Len(t, res.Content, 1)
	text := res.Content[0].(*mcp.TextContent).Text
	assert.Contains(t, text, "Bulk task 'ps' issued to 2 callbacks: 1 succeeded, 1 failed")
}

func TestHandleIssueTaskBulk_Validation(t *testing.T) {
	s := &Server{}
	ctx := context.Background()

	_, _, err := s.handleIssueTaskBulk(ctx, nil, issueTaskBulkArgs{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "at least one callback_id is required")

	tooMany := make([]int, maxBulkCallbacks+1)
	for i := range tooMany {
		tooMany[i] = i + 1
	}
	_, _, err = s.handleIssueTaskBulk(ctx, nil, issueTaskBulkArgs{
		CallbackIDs: tooMany,
		Command:     "ps",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "too many callbacks")
}
