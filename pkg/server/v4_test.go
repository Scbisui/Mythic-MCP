package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nbaertsch/Mythic-MCP/pkg/config"
	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic"
	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTranslateErrorScopeError(t *testing.T) {
	err := fmt.Errorf("create_task_webhook: request failed with status 403: missing_scope: required scope task.write: %w", mythic.ErrAuthenticationFailed)
	got := translateError(err)
	require.Error(t, got)
	assert.Contains(t, got.Error(), "scope")
}

func TestHandleCreateAPITokenUsesV4Contract(t *testing.T) {
	var requestBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), "whoami") {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{
					"whoami": map[string]any{
						"status":               "success",
						"error":                "",
						"user_id":              1,
						"username":             "claude",
						"admin":                false,
						"active":               true,
						"current_operation_id": 4,
						"current_operation":    "Operation 4",
						"auth_method":          "token",
						"scopes":               []string{"*"},
					},
				},
			})
			return
		}
		requestBody = string(b)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": map[string]any{
				"createAPIToken": map[string]any{
					"status":       "success",
					"error":        nil,
					"id":           12,
					"token_value":  "mtk_once",
					"name":         "automation",
					"operation_id": 4,
					"operator_id":  1,
					"token_type":   "api",
					"scopes":       []string{"callback.read", "task.read"},
				},
			},
		})
	}))
	defer srv.Close()

	s, err := NewServer(&config.Config{MythicURL: srv.URL, APIToken: "mtk_caller", SSL: false})
	require.NoError(t, err)
	defer s.Close()

	res, meta, err := s.handleCreateAPIToken(context.Background(), nil, createAPITokenArgs{
		Name:        "automation",
		OperationID: 4,
		Scopes:      []string{"task.read", "callback.read"},
	})
	require.NoError(t, err)
	require.NotNil(t, res)

	m, ok := meta.(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, 12, m["token_id"])
	assert.Equal(t, "mtk_once", m["token_value"])
	assert.Equal(t, 4, m["operation_id"])

	for _, want := range []string{"createAPIToken", `"operation_id":4`, `"scopes":["task.read","callback.read"]`, `"name":"automation"`} {
		assert.Contains(t, requestBody, want)
	}
	assert.False(t, strings.Contains(requestBody, "$token_type"))
}

func TestHandleCreateAPITokenDefaultsToWildcardScope(t *testing.T) {
	var requestBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), "whoami") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":{"whoami":{"status":"success","error":"","user_id":1,"username":"claude","admin":false,"active":true,"current_operation_id":1,"current_operation":"Operation 1","auth_method":"token","scopes":["*"]}}}`))
			return
		}
		requestBody = string(b)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"createAPIToken":{"status":"success","error":null,"id":1,"token_value":"mtk_x","name":"","operation_id":1,"operator_id":1,"token_type":"api","scopes":["*"]}}}`))
	}))
	defer srv.Close()

	s, err := NewServer(&config.Config{MythicURL: srv.URL, APIToken: "mtk_caller", SSL: false})
	require.NoError(t, err)
	defer s.Close()

	_, _, err = s.handleCreateAPIToken(context.Background(), nil, createAPITokenArgs{OperationID: 1})
	require.NoError(t, err)
	assert.Contains(t, requestBody, `"scopes":["*"]`)
}

type capturedGQLRequest struct {
	Query     string
	Variables map[string]interface{}
}

type mockGraphQLHandler func(t *testing.T, req capturedGQLRequest) interface{}

func newMockServer(t *testing.T, handler mockGraphQLHandler) (*Server, *[]capturedGQLRequest) {
	t.Helper()
	var mu sync.Mutex
	var requests []capturedGQLRequest

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("failed to read request body: %v", err)
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		var req capturedGQLRequest
		if err := json.Unmarshal(body, &req); err != nil {
			t.Errorf("failed to decode GraphQL request: %v", err)
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		mu.Lock()
		requests = append(requests, req)
		mu.Unlock()

		data := handler(t, req)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": data})
	}))

	s, err := NewServer(&config.Config{MythicURL: srv.URL, APIToken: "mtk_test", SSL: false})
	require.NoError(t, err)
	// Direct handler tests set a current operation so SDK operation-scoped
	// queries don't need whoami.
	s.mythicClient.SetCurrentOperation(5)
	t.Cleanup(func() {
		_ = s.Close()
		srv.Close()
	})
	return s, &requests
}

func gqlInt(t *testing.T, vars map[string]interface{}, key string) int {
	t.Helper()
	v, ok := vars[key]
	require.True(t, ok, "missing variable %q in %v", key, vars)
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case json.Number:
		i, err := n.Int64()
		require.NoError(t, err)
		return int(i)
	default:
		t.Fatalf("variable %q has unexpected type %T", key, v)
		return 0
	}
}

func findRequests(requests []capturedGQLRequest, needle string) []capturedGQLRequest {
	var out []capturedGQLRequest
	for _, req := range requests {
		if strings.Contains(req.Query, needle) {
			out = append(out, req)
		}
	}
	return out
}

func TestHandleGetLoadedCommandsResolvesDisplayID(t *testing.T) {
	s, requests := newMockServer(t, func(t *testing.T, req capturedGQLRequest) interface{} {
		switch {
		case strings.Contains(req.Query, "display_id: {_eq: $displayID}"):
			assert.Equal(t, 7, gqlInt(t, req.Variables, "displayID"))
			return map[string]interface{}{
				"callback": []interface{}{map[string]interface{}{
					"id": 244, "display_id": 7, "host": "host-7", "user": "alice",
					"active": true, "os": "Linux", "operation_id": 5,
				}},
			}
		case strings.Contains(req.Query, "loadedcommands"):
			assert.Equal(t, 244, gqlInt(t, req.Variables, "callback_id"))
			return map[string]interface{}{
				"loadedcommands": []interface{}{map[string]interface{}{
					"id": 1, "command_id": 10, "callback_id": 244, "operator_id": 1, "version": 1,
					"command": map[string]interface{}{
						"id": 10, "cmd": "ps", "payload_type_id": 2, "description": "list",
						"help_cmd": "ps", "version": 1, "author": "test", "script_only": false,
						"payloadtype": map[string]interface{}{"name": "poseidon"},
					},
				}},
			}
		default:
			t.Fatalf("unexpected query: %s", req.Query)
			return nil
		}
	})

	res, meta, err := s.handleGetLoadedCommands(context.Background(), nil, getLoadedCommandsArgs{CallbackID: 7})
	require.NoError(t, err)
	require.NotNil(t, res)
	m := meta.(map[string]interface{})
	assert.Equal(t, 1, m["count"])
	items := m["items"].([]*types.LoadedCommand)
	require.Len(t, items, 1)
	assert.Equal(t, 244, items[0].CallbackID)
	text := res.Content[0].(*mcp.TextContent).Text
	assert.Contains(t, text, "callback 7")

	cbReqs := findRequests(*requests, "display_id: {_eq: $displayID}")
	require.Len(t, cbReqs, 1)
	lcReqs := findRequests(*requests, "loadedcommands")
	require.Len(t, lcReqs, 1)
	assert.Equal(t, 244, gqlInt(t, lcReqs[0].Variables, "callback_id"))
}

func TestHandleGetLoadedCommandsNotFoundReturnsError(t *testing.T) {
	s, _ := newMockServer(t, func(t *testing.T, req capturedGQLRequest) interface{} {
		return map[string]interface{}{"callback": []interface{}{}}
	})

	_, _, err := s.handleGetLoadedCommands(context.Background(), nil, getLoadedCommandsArgs{CallbackID: 999999})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "display_id 999999")
}

func TestHandleGetCallbackTokensResolvesDisplayID(t *testing.T) {
	s, requests := newMockServer(t, func(t *testing.T, req capturedGQLRequest) interface{} {
		switch {
		case strings.Contains(req.Query, "display_id: {_eq: $displayID}"):
			assert.Equal(t, 7, gqlInt(t, req.Variables, "displayID"))
			return map[string]interface{}{
				"callback": []interface{}{map[string]interface{}{
					"id": 244, "display_id": 7, "host": "host-7", "active": true, "operation_id": 5,
				}},
			}
		case strings.Contains(req.Query, "callbacktoken"):
			assert.Equal(t, 244, gqlInt(t, req.Variables, "callback_id"))
			return map[string]interface{}{
				"callbacktoken": []interface{}{map[string]interface{}{
					"id": 5, "callback_id": 244, "token_id": 9,
				}},
			}
		default:
			t.Fatalf("unexpected query: %s", req.Query)
			return nil
		}
	})

	res, meta, err := s.handleGetCallbackTokens(context.Background(), nil, getCallbackTokensArgs{CallbackID: 7})
	require.NoError(t, err)
	require.NotNil(t, res)
	m := meta.(map[string]interface{})
	assert.Equal(t, 1, m["count"])
	text := res.Content[0].(*mcp.TextContent).Text
	assert.Contains(t, text, "callback 7")

	cbReqs := findRequests(*requests, "display_id: {_eq: $displayID}")
	require.Len(t, cbReqs, 1)
	tokenReqs := findRequests(*requests, "callbacktoken")
	require.Len(t, tokenReqs, 1)
	assert.Equal(t, 244, gqlInt(t, tokenReqs[0].Variables, "callback_id"))
}

func processResponse() map[string]interface{} {
	return map[string]interface{}{
		"mythictree": []interface{}{map[string]interface{}{
			"id": 1, "name": "init", "host": "host-7", "operation_id": 5,
			"metadata": map[string]interface{}{
				"process_id": 1, "parent_process_id": 0, "user": "root",
				"command_line": "/sbin/init", "bin_path": "/sbin/init",
			},
			"timestamp": "2026-01-01T00:00:00", "deleted": false, "os": "Linux",
		}},
	}
}

func TestHandleGetProcessesByCallbackResolvesDisplayID(t *testing.T) {
	s, requests := newMockServer(t, func(t *testing.T, req capturedGQLRequest) interface{} {
		switch {
		case strings.Contains(req.Query, "display_id: {_eq: $displayID}"):
			assert.Equal(t, 7, gqlInt(t, req.Variables, "displayID"))
			return map[string]interface{}{
				"callback": []interface{}{map[string]interface{}{
					"id": 244, "display_id": 7, "host": "host-7", "active": true, "operation_id": 5,
				}},
			}
		case strings.Contains(req.Query, "mythictree"):
			assert.Equal(t, 244, gqlInt(t, req.Variables, "callback_id"))
			return processResponse()
		default:
			t.Fatalf("unexpected query: %s", req.Query)
			return nil
		}
	})

	res, meta, err := s.handleGetProcessesByCallback(context.Background(), nil, getProcessesByCallbackArgs{CallbackID: 7})
	require.NoError(t, err)
	require.NotNil(t, res)
	m := meta.(map[string]interface{})
	assert.Equal(t, 1, m["count"])
	text := res.Content[0].(*mcp.TextContent).Text
	assert.Contains(t, text, "callback 7")

	treeReqs := findRequests(*requests, "mythictree")
	require.Len(t, treeReqs, 1)
	assert.Equal(t, 244, gqlInt(t, treeReqs[0].Variables, "callback_id"))
}

func TestHandleGetProcessTreeResolvesDisplayIDAndEmptyListSerializesArray(t *testing.T) {
	s, requests := newMockServer(t, func(t *testing.T, req capturedGQLRequest) interface{} {
		switch {
		case strings.Contains(req.Query, "display_id: {_eq: $displayID}"):
			return map[string]interface{}{
				"callback": []interface{}{map[string]interface{}{
					"id": 244, "display_id": 7, "host": "host-7", "active": true, "operation_id": 5,
				}},
			}
		case strings.Contains(req.Query, "mythictree"):
			assert.Equal(t, 244, gqlInt(t, req.Variables, "callback_id"))
			return map[string]interface{}{"mythictree": []interface{}{}}
		default:
			t.Fatalf("unexpected query: %s", req.Query)
			return nil
		}
	})

	res, meta, err := s.handleGetProcessTree(context.Background(), nil, getProcessTreeArgs{CallbackID: 7})
	require.NoError(t, err)
	require.NotNil(t, res)
	m := meta.(map[string]interface{})
	assert.Equal(t, 0, m["count"])
	items, ok := m["items"].([]*types.ProcessTree)
	require.True(t, ok)
	assert.NotNil(t, items)
	assert.Empty(t, items)

	data, err := json.Marshal(m)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"items":[]`)
	assert.NotContains(t, string(data), `"items":null`)

	treeReqs := findRequests(*requests, "mythictree")
	require.Len(t, treeReqs, 1)
	assert.Equal(t, 244, gqlInt(t, treeReqs[0].Variables, "callback_id"))
}

func TestHandleRequestOpsecBypassUsesDisplayID(t *testing.T) {
	var mutationSeen bool
	s, _ := newMockServer(t, func(t *testing.T, req capturedGQLRequest) interface{} {
		switch {
		case strings.Contains(req.Query, "task(where: {display_id: {_eq: $display_id}}"):
			assert.Equal(t, 42, gqlInt(t, req.Variables, "display_id"))
			if _, ok := req.Variables["operation_id"]; ok {
				t.Errorf("task lookup must not include operation_id variable: %v", req.Variables)
			}
			return map[string]interface{}{
				"task": []interface{}{map[string]interface{}{
					"id": 900, "display_id": 42, "command_name": "ls", "status": "blocked",
					"callback_id": 244, "operation_id": 5,
					"callback": map[string]interface{}{"display_id": 7},
				}},
			}
		case strings.Contains(req.Query, "requestOpsecBypass"):
			mutationSeen = true
			assert.Equal(t, 42, gqlInt(t, req.Variables, "task_display_id"))
			return map[string]interface{}{
				"requestOpsecBypass": map[string]interface{}{"status": "success", "error": ""},
			}
		default:
			t.Fatalf("unexpected query: %s", req.Query)
			return nil
		}
	})

	res, meta, err := s.handleRequestOpsecBypass(context.Background(), nil, requestOpsecBypassArgs{TaskID: 42})
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.True(t, mutationSeen, "requestOpsecBypass mutation must be called")
	m := meta.(map[string]interface{})
	assert.Equal(t, 42, m["task_id"])
}

func TestHandleGetHostByIDResolvesDisplayIDWithoutOperationScope(t *testing.T) {
	s, requests := newMockServer(t, func(t *testing.T, req capturedGQLRequest) interface{} {
		switch {
		case strings.Contains(req.Query, "display_id: {_eq: $host_id}"):
			assert.Equal(t, 1, gqlInt(t, req.Variables, "host_id"))
			assert.NotContains(t, req.Variables, "operation_id")
			return map[string]interface{}{
				"callback": []interface{}{map[string]interface{}{
					"id": 244, "display_id": 1, "host": "host-a", "os": "Linux", "architecture": "amd64",
					"ip": "10.0.0.5", "operation_id": 99, "last_checkin": "2026-01-01T00:00:00",
				}},
			}
		default:
			t.Fatalf("unexpected query: %s", req.Query)
			return nil
		}
	})
	s.mythicClient.SetCurrentOperation(0)

	res, meta, err := s.handleGetHostByID(context.Background(), nil, getHostByIDArgs{HostID: 1})
	require.NoError(t, err)
	require.NotNil(t, res)
	host := meta.(*types.HostInfo)
	assert.Equal(t, 1, host.ID)
	assert.Equal(t, 99, host.OperationID, "Mythic response rows are not filtered locally by operation")
	assert.Equal(t, "host-a", host.Hostname)
	text := res.Content[0].(*mcp.TextContent).Text
	assert.Contains(t, text, "host-a")
	require.Len(t, *requests, 1)
	assert.Empty(t, findRequests(*requests, "whoami"))
}

func TestHandleGetHostByIDAcceptsInternalCallbackID(t *testing.T) {
	s, _ := newMockServer(t, func(t *testing.T, req capturedGQLRequest) interface{} {
		switch {
		case strings.Contains(req.Query, "id: {_eq: $host_id}"):
			assert.Equal(t, 244, gqlInt(t, req.Variables, "host_id"))
			assert.NotContains(t, req.Variables, "operation_id")
			return map[string]interface{}{
				"callback": []interface{}{map[string]interface{}{
					"id": 244, "host": "host-244", "os": "Linux", "architecture": "amd64",
					"ip": "10.0.0.244", "operation_id": 5, "last_checkin": "2026-01-01T00:00:00",
				}},
			}
		default:
			t.Fatalf("unexpected query: %s", req.Query)
			return nil
		}
	})

	_, meta, err := s.handleGetHostByID(context.Background(), nil, getHostByIDArgs{HostID: 244})
	require.NoError(t, err)
	host := meta.(*types.HostInfo)
	assert.Equal(t, 244, host.ID)
	assert.Equal(t, "host-244", host.Hostname)
}

func TestHandleGetProcessesByHostUsesHostnameFilter(t *testing.T) {
	s, requests := newMockServer(t, func(t *testing.T, req capturedGQLRequest) interface{} {
		switch {
		case strings.Contains(req.Query, "display_id: {_eq: $host_id}"):
			assert.NotContains(t, req.Variables, "operation_id")
			return map[string]interface{}{
				"callback": []interface{}{map[string]interface{}{
					"id": 244, "display_id": 1, "host": "host-a", "os": "Linux", "architecture": "amd64",
					"ip": "10.0.0.5", "operation_id": 5, "last_checkin": "2026-01-01T00:00:00",
				}},
			}
		case strings.Contains(req.Query, "mythictree"):
			assert.Equal(t, 5, gqlInt(t, req.Variables, "operation_id"))
			return map[string]interface{}{
				"mythictree": []interface{}{
					map[string]interface{}{
						"id": 1, "name": "proc1", "host": "host-a", "operation_id": 5,
						"metadata":  map[string]interface{}{"process_id": 100, "parent_process_id": 0},
						"timestamp": "2026-01-01T00:00:00",
					},
					map[string]interface{}{
						"id": 2, "name": "proc2", "host": "other-host", "operation_id": 5,
						"metadata":  map[string]interface{}{"process_id": 200, "parent_process_id": 0},
						"timestamp": "2026-01-01T00:00:00",
					},
				},
			}
		default:
			t.Fatalf("unexpected query: %s", req.Query)
			return nil
		}
	})
	s.mythicClient.SetCurrentOperation(0)

	res, meta, err := s.handleGetProcessesByHost(context.Background(), nil, getProcessesByHostArgs{HostID: 1})
	require.NoError(t, err)
	require.NotNil(t, res)
	m := meta.(map[string]interface{})
	assert.Equal(t, 1, m["count"])
	text := res.Content[0].(*mcp.TextContent).Text
	assert.Contains(t, text, "host")

	hostReqs := findRequests(*requests, "display_id: {_eq: $host_id}")
	require.Len(t, hostReqs, 1)
	procReqs := findRequests(*requests, "mythictree")
	require.Len(t, procReqs, 1)
	assert.Empty(t, findRequests(*requests, "whoami"))
}

func TestHandleGetCallbacksForHostUnknownHostReturnsNotFound(t *testing.T) {
	s, requests := newMockServer(t, func(t *testing.T, req capturedGQLRequest) interface{} {
		switch {
		case strings.Contains(req.Query, "limit: 1"):
			if _, ok := req.Variables["operation_id"]; ok {
				t.Errorf("host lookup must not include operation_id variable: %v", req.Variables)
			}
			return map[string]interface{}{"callback": []interface{}{}}
		case strings.Contains(req.Query, "callback(where: {host: {_ilike: $hostname}}, order_by: {last_checkin: desc})"):
			if _, ok := req.Variables["operation_id"]; ok {
				t.Errorf("callback host query must not include operation_id variable: %v", req.Variables)
			}
			return map[string]interface{}{"callback": []interface{}{}}
		default:
			t.Fatalf("unexpected query: %s", req.Query)
			return nil
		}
	})
	s.mythicClient.SetCurrentOperation(5)

	_, _, err := s.handleGetCallbacksForHost(context.Background(), nil, getCallbacksForHostArgs{Hostname: "missing-host"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
	require.Len(t, *requests, 2)
}

func TestHandleGetHostByIDPropagatesLookupError(t *testing.T) {
	var queryCount int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		queryCount++
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"errors": []interface{}{map[string]interface{}{
				"message": "permission denied for table callback",
			}},
		})
	}))
	defer srv.Close()

	s, err := NewServer(&config.Config{MythicURL: srv.URL, APIToken: "mtk_test", SSL: false})
	require.NoError(t, err)
	defer s.Close()

	_, _, err = s.handleGetHostByID(context.Background(), nil, getHostByIDArgs{HostID: 1})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to query host")
	assert.Equal(t, 1, queryCount)
}

func TestHandleGetHostByIDReturnsOperationFromMythicWithoutLocalFiltering(t *testing.T) {
	s, _ := newMockServer(t, func(t *testing.T, req capturedGQLRequest) interface{} {
		if strings.Contains(req.Query, "display_id: {_eq: $host_id}") {
			assert.NotContains(t, req.Variables, "operation_id")
			return map[string]interface{}{
				"callback": []interface{}{map[string]interface{}{
					"host": "host-a", "os": "Linux", "architecture": "amd64",
					"ip": "10.0.0.5", "display_id": 1, "operation_id": 6, "last_checkin": "2026-01-01T00:00:00",
				}},
			}
		}
		t.Fatalf("unexpected query: %s", req.Query)
		return nil
	})

	_, meta, err := s.handleGetHostByID(context.Background(), nil, getHostByIDArgs{HostID: 1})
	require.NoError(t, err)
	host := meta.(*types.HostInfo)
	assert.Equal(t, 6, host.OperationID, "Mythic response rows are not filtered locally by operation")
	assert.Equal(t, "host-a", host.Hostname)
}

func TestHandleSearchResponsesForwardsOperationIDToMythic(t *testing.T) {
	s, requests := newMockServer(t, func(t *testing.T, req capturedGQLRequest) interface{} {
		if !strings.Contains(req.Query, "response(where: {operation_id: {_eq: $operation_id}") {
			t.Fatalf("unexpected query: %s", req.Query)
		}
		assert.Equal(t, 99, gqlInt(t, req.Variables, "operation_id"))
		return map[string]interface{}{
			"response": []interface{}{map[string]interface{}{
				"id": 1, "response_text": "found needle here", "timestamp": "2026-01-01T00:00:00",
				"task_id": 10, "operation_id": 99,
				"task": map[string]interface{}{
					"id": 10, "command_name": "ps", "status": "completed", "callback_id": 7,
					"callback": map[string]interface{}{"id": 7, "host": "host-a", "user": "alice"},
				},
			}},
		}
	})

	res, meta, err := s.handleSearchResponses(context.Background(), nil, searchResponsesArgs{
		OperationID: 99,
		SearchTerm:  "needle",
	})
	require.NoError(t, err)
	require.NotNil(t, res)
	m := meta.(map[string]any)
	assert.Equal(t, 1, m["count"])
	responses := m["items"].([]*types.Response)
	require.Len(t, responses, 1)
	assert.Equal(t, 99, responses[0].OperationID)
	assert.Contains(t, res.Content[0].(*mcp.TextContent).Text, "in operation 99")
	require.Len(t, *requests, 1)
}

func TestHandleGetTagsResolvesCallbackDisplayID(t *testing.T) {
	s, requests := newMockServer(t, func(t *testing.T, req capturedGQLRequest) interface{} {
		switch {
		case strings.Contains(req.Query, "display_id: {_eq: $displayID}"):
			assert.Equal(t, 7, gqlInt(t, req.Variables, "displayID"))
			return map[string]interface{}{
				"callback": []interface{}{map[string]interface{}{
					"id": 244, "display_id": 7, "host": "host-7", "active": true, "operation_id": 5,
				}},
			}
		case strings.Contains(req.Query, "tag(where: {source: {_eq: $source}"):
			assert.Equal(t, "callback", req.Variables["source"])
			if _, ok := req.Variables["operation_id"]; ok {
				t.Errorf("tags query must not include operation_id variable: %v", req.Variables)
			}
			return map[string]interface{}{
				"tag": []interface{}{
					map[string]interface{}{
						"id": 1, "tagtype_id": 2, "source": "callback",
						"operation_id": 5, "callback_id": 244,
					},
					map[string]interface{}{
						"id": 2, "tagtype_id": 2, "source": "callback",
						"operation_id": 99, "callback_id": 244,
					},
					map[string]interface{}{
						"id": 3, "tagtype_id": 2, "source": "callback",
						"operation_id": 5, "callback_id": 999,
					},
				},
			}
		default:
			t.Fatalf("unexpected query: %s", req.Query)
			return nil
		}
	})

	res, meta, err := s.handleGetTags(context.Background(), nil, getTagsArgs{SourceType: "callback", SourceID: 7})
	require.NoError(t, err)
	require.NotNil(t, res)
	m := meta.(map[string]interface{})
	// Only tags whose internal callback_id matches 244 are returned; rows from
	// other operations are not filtered out locally.
	assert.Equal(t, 2, m["count"])
	items := m["items"].([]*types.Tag)
	require.Len(t, items, 2)
	assert.Equal(t, 5, items[0].OperationID)
	assert.Equal(t, 99, items[1].OperationID)
	text := res.Content[0].(*mcp.TextContent).Text
	assert.Contains(t, text, "callback 7")

	cbReqs := findRequests(*requests, "display_id: {_eq: $displayID}")
	require.Len(t, cbReqs, 1)
}

func TestSearchTasksGraphQLDoesNotFilterByOperation(t *testing.T) {
	s, requests := newMockServer(t, func(t *testing.T, req capturedGQLRequest) interface{} {
		if !strings.Contains(req.Query, "query SearchTasks") {
			t.Fatalf("unexpected query: %s", req.Query)
		}
		where, _ := req.Variables["where"].(map[string]interface{})
		assert.NotContains(t, where, "operation_id")
		cmdEq, _ := where["command_name"].(map[string]interface{})
		assert.Equal(t, "ps", cmdEq["_eq"])
		return map[string]interface{}{
			"task": []interface{}{
				map[string]interface{}{"id": 1, "display_id": 1, "operation_id": 5},
				map[string]interface{}{"id": 2, "display_id": 2, "operation_id": 6},
				map[string]interface{}{"id": 3, "display_id": 3},
				map[string]interface{}{"id": 4, "display_id": 4, "operation_id": "5"},
				map[string]interface{}{"id": 5, "display_id": 5, "operation_id": 0},
			},
		}
	})

	tasks, err := s.searchTasksGraphQL(context.Background(), "ps", "", 0, 50)
	require.NoError(t, err)
	require.Len(t, tasks, 5, "rows from any operation must be returned unfiltered")
	for i, task := range tasks {
		assert.Equal(t, float64(i+1), task["id"])
	}
	assert.Len(t, *requests, 1)
}

func TestBulkTaskRetrievalWorksWithoutCurrentOperation(t *testing.T) {
	var whoamiCalls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req := decodeGQLRequest(t, r)
		switch {
		case strings.Contains(req.Query, "whoami"):
			whoamiCalls++
			writeGQLData(w, whoamiData(0, "", "claude"))
		case strings.Contains(req.Query, "task(where: {display_id: {_in:"):
			if _, ok := req.Variables["operation_id"]; ok {
				t.Errorf("bulk task query must not include operation_id variable: %v", req.Variables)
			}
			writeGQLData(w, map[string]interface{}{
				"task": []interface{}{
					map[string]interface{}{"id": 10, "display_id": 1, "operation_id": 5, "callback_id": 100},
					map[string]interface{}{"id": 20, "display_id": 2, "operation_id": 99, "callback_id": 100},
					map[string]interface{}{"id": 30, "display_id": 3, "callback_id": 100},
				},
			})
		default:
			t.Errorf("unexpected query: %s", req.Query)
			http.Error(w, "unexpected query", http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	s, err := NewServer(&config.Config{
		MythicURL: srv.URL,
		APIToken:  "mtk_test",
		SSL:       false,
	})
	require.NoError(t, err)
	defer s.Close()

	res, structured, err := s.handleGetTasksBatch(context.Background(), nil, getTasksBatchArgs{TaskIDs: []int{1, 2, 3}})
	require.NoError(t, err)
	require.NotNil(t, res)
	m := structured.(map[string]interface{})
	assert.Equal(t, 3, m["count"])
	items := m["items"].([]*mythic.Task)
	require.Len(t, items, 3)
	assert.Equal(t, 5, items[0].OperationID)
	assert.Equal(t, 99, items[1].OperationID)
	assert.Equal(t, 0, items[2].OperationID)
	assert.Equal(t, 0, whoamiCalls, "bulk task lookup must not require a current operation")
	text := res.Content[0].(*mcp.TextContent).Text
	assert.Contains(t, text, "Retrieved 3 of 3 requested tasks")
}

func TestGetProcessTreeKeepsCrossOperationNodesUnfiltered(t *testing.T) {
	s, _ := newMockServer(t, func(t *testing.T, req capturedGQLRequest) interface{} {
		switch {
		case strings.Contains(req.Query, "display_id: {_eq: $displayID}"):
			return map[string]interface{}{
				"callback": []interface{}{map[string]interface{}{
					"id": 244, "display_id": 7, "host": "host-7", "active": true, "operation_id": 5,
				}},
			}
		case strings.Contains(req.Query, "mythictree"):
			assert.Equal(t, 244, gqlInt(t, req.Variables, "callback_id"))
			if _, ok := req.Variables["operation_id"]; ok {
				t.Errorf("process query must not include operation_id variable: %v", req.Variables)
			}
			return map[string]interface{}{
				"mythictree": []interface{}{
					map[string]interface{}{
						"id": 1, "name": "init", "host": "host-7", "operation_id": 5,
						"callback_id": 244,
						"metadata":    map[string]interface{}{"process_id": 10, "parent_process_id": 0},
						"timestamp":   "2026-01-01T00:00:00",
					},
					map[string]interface{}{
						"id": 2, "name": "child", "host": "host-7", "operation_id": 6,
						"callback_id": 244,
						"metadata":    map[string]interface{}{"process_id": 20, "parent_process_id": 10},
						"timestamp":   "2026-01-01T00:00:00",
					},
					map[string]interface{}{
						"id": 3, "name": "grandchild", "host": "host-7", "operation_id": 0,
						"callback_id": 244,
						"metadata":    map[string]interface{}{"process_id": 30, "parent_process_id": 20},
						"timestamp":   "2026-01-01T00:00:00",
					},
				},
			}
		default:
			t.Fatalf("unexpected query: %s", req.Query)
			return nil
		}
	})

	_, meta, err := s.handleGetProcessTree(context.Background(), nil, getProcessTreeArgs{CallbackID: 7})
	require.NoError(t, err)
	m := meta.(map[string]interface{})
	assert.Equal(t, 1, m["count"])
	roots := m["items"].([]*types.ProcessTree)
	require.Len(t, roots, 1)
	assert.Equal(t, 10, roots[0].Process.ProcessID)
	assert.Equal(t, 5, roots[0].Process.OperationID)
	require.Len(t, roots[0].Children, 1)
	assert.Equal(t, 20, roots[0].Children[0].Process.ProcessID)
	assert.Equal(t, 6, roots[0].Children[0].Process.OperationID)
	require.Len(t, roots[0].Children[0].Children, 1)
	assert.Equal(t, 30, roots[0].Children[0].Children[0].Process.ProcessID)
	assert.Equal(t, 0, roots[0].Children[0].Children[0].Process.OperationID)

	data, err := json.Marshal(m)
	require.NoError(t, err)
	assert.NotContains(t, string(data), `"Children":null`)
}

func TestProcessHandlersWorkWithoutCurrentOperation(t *testing.T) {
	var whoamiCalls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req := decodeGQLRequest(t, r)
		switch {
		case strings.Contains(req.Query, "whoami"):
			whoamiCalls++
			writeGQLData(w, whoamiData(0, "", "claude"))
		case strings.Contains(req.Query, "display_id: {_eq: $displayID}"):
			writeGQLData(w, map[string]interface{}{
				"callback": []interface{}{map[string]interface{}{
					"id": 244, "display_id": 7, "host": "host-7", "active": true, "operation_id": 5,
				}},
			})
		case strings.Contains(req.Query, "mythictree"):
			writeGQLData(w, map[string]interface{}{
				"mythictree": []interface{}{
					map[string]interface{}{
						"id": 1, "name": "init", "host": "host-7", "operation_id": 5, "callback_id": 244,
						"metadata":  map[string]interface{}{"process_id": 10, "parent_process_id": 0},
						"timestamp": "2026-01-01T00:00:00",
					},
					map[string]interface{}{
						"id": 2, "name": "other", "host": "host-7", "operation_id": 6, "callback_id": 244,
						"metadata":  map[string]interface{}{"process_id": 20, "parent_process_id": 0},
						"timestamp": "2026-01-01T00:00:00",
					},
				},
			})
		default:
			t.Errorf("unexpected query: %s", req.Query)
			http.Error(w, "unexpected query", http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	s, err := NewServer(&config.Config{
		MythicURL: srv.URL,
		APIToken:  "mtk_test",
		SSL:       false,
	})
	require.NoError(t, err)
	defer s.Close()

	res, meta, err := s.handleGetProcesses(context.Background(), nil, getProcessesArgs{})
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.Equal(t, 2, meta.(map[string]interface{})["count"])

	res, meta, err = s.handleGetProcessesByCallback(context.Background(), nil, getProcessesByCallbackArgs{CallbackID: 7})
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.Equal(t, 2, meta.(map[string]interface{})["count"])

	res, meta, err = s.handleGetProcessTree(context.Background(), nil, getProcessTreeArgs{CallbackID: 7})
	require.NoError(t, err)
	require.NotNil(t, res)
	assert.Equal(t, 2, meta.(map[string]interface{})["count"])

	assert.Equal(t, 0, whoamiCalls, "process list queries must not require a current operation")
}

func TestHandleGetOperationsReturnsMythicVisibleRows(t *testing.T) {
	s, requests := newMockServer(t, func(t *testing.T, req capturedGQLRequest) interface{} {
		if !strings.Contains(req.Query, "operation(order_by: {id: desc})") {
			t.Fatalf("unexpected query: %s", req.Query)
		}
		assert.NotContains(t, req.Variables, "operation_id")
		assert.NotContains(t, strings.ToLower(req.Query), "mutation")
		return map[string]interface{}{
			"operation": []interface{}{
				map[string]interface{}{
					"id": 42, "name": "OPS_A", "complete": false,
					"banner_text": "A", "banner_color": "#111111", "admin_id": 11,
					"admin": map[string]interface{}{"id": 11, "username": "claude", "admin": false},
				},
				map[string]interface{}{
					"id": 43, "name": "OPS_B", "complete": true,
					"banner_text": "B", "banner_color": "#222222", "admin_id": 12,
					"admin": map[string]interface{}{"id": 12, "username": "bob", "admin": true},
				},
			},
		}
	})

	res, meta, err := s.handleGetOperations(context.Background(), nil, getOperationsArgs{})
	require.NoError(t, err)
	require.NotNil(t, res)
	m := meta.(map[string]any)
	assert.Equal(t, 2, m["count"])
	operations := m["items"].([]*types.Operation)
	require.Len(t, operations, 2)
	assert.Equal(t, 42, operations[0].ID)
	assert.Equal(t, "OPS_A", operations[0].Name)
	assert.Equal(t, 43, operations[1].ID)
	assert.Equal(t, "OPS_B", operations[1].Name)
	assert.True(t, operations[1].Complete)
	text := res.Content[0].(*mcp.TextContent).Text
	assert.Contains(t, text, "Operations accessible to the authenticated session (2 total):")
	assert.Contains(t, text, "OPS_B")
	require.Len(t, *requests, 1)
	assert.Empty(t, findRequests(*requests, "whoami"))
}
