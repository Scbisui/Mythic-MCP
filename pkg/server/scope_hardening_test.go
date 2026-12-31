package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nbaertsch/Mythic-MCP/pkg/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func whoamiDataWithAdmin(id int, name string, admin bool) map[string]interface{} {
	return map[string]interface{}{
		"whoami": map[string]interface{}{
			"status":               "success",
			"error":                "",
			"user_id":              11,
			"username":             "claude",
			"admin":                admin,
			"active":               true,
			"current_operation_id": id,
			"current_operation":    name,
			"auth_method":          "token",
			"scopes":               []string{"*"},
		},
	}
}

func writeWhoami(w http.ResponseWriter, id int, name string, admin bool) {
	writeGQLData(w, whoamiDataWithAdmin(id, name, admin))
}

func TestGetCurrentUserReportsFreshWhoamiAndUsesCurrentOperation(t *testing.T) {
	var mu sync.Mutex
	var whoamiCalls int
	var hostOperationIDs []int

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req := decodeGQLRequest(t, r)
		switch {
		case strings.Contains(req.Query, "whoami"):
			mu.Lock()
			whoamiCalls++
			n := whoamiCalls
			mu.Unlock()
			if n == 1 {
				writeWhoami(w, 42, "GOAD_LAB", false)
			} else {
				writeWhoami(w, 99, "DRIFTED", true)
			}
		case strings.Contains(req.Query, "distinct_on: host"):
			opID := gqlInt(t, req.Variables, "operation_id")
			mu.Lock()
			hostOperationIDs = append(hostOperationIDs, opID)
			mu.Unlock()
			writeGQLData(w, map[string]interface{}{"callback": []interface{}{}})
		default:
			t.Errorf("unexpected query: %s", req.Query)
			http.Error(w, "unexpected query", http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	s, err := NewServer(&config.Config{
		MythicURL: srv.URL,
		APIToken:  "mtk_only",
		SSL:       false,
	})
	require.NoError(t, err)
	defer s.Close()
	cs := startMCPSession(t, ctx, s)

	text, isErr := callToolText(t, ctx, cs, "mythic_get_current_user", map[string]any{})
	require.False(t, isErr, "get_current_user failed: %s", text)
	assert.Contains(t, text, `"name": "GOAD_LAB"`)
	assert.Contains(t, text, `"id": 42`)

	current := s.mythicClient.GetCurrentOperation()
	require.NotNil(t, current)
	assert.Equal(t, 42, *current)

	// get_current_user resolves the user freshly via whoami; it reports the
	// upstream operation and the SDK follows the server-reported operation.
	text, isErr = callToolText(t, ctx, cs, "mythic_get_current_user", map[string]any{})
	require.False(t, isErr, "get_current_user failed: %s", text)
	assert.Contains(t, text, `"name": "DRIFTED"`)
	assert.Contains(t, text, `"id": 99`)

	current = s.mythicClient.GetCurrentOperation()
	require.NotNil(t, current)
	assert.Equal(t, 99, *current)

	text, isErr = callToolText(t, ctx, cs, "mythic_get_hosts", map[string]any{})
	require.False(t, isErr, "get_hosts failed: %s", text)
	assert.Contains(t, text, "Hosts (0 total)")

	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, 2, whoamiCalls)
	assert.Equal(t, []int{99}, hostOperationIDs)
}

func TestIsAuthenticatedValidatesTokenViaWhoami(t *testing.T) {
	t.Run("valid token", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			req := decodeGQLRequest(t, r)
			if strings.Contains(req.Query, "whoami") {
				writeWhoami(w, 42, "GOAD_LAB", false)
				return
			}
			t.Errorf("unexpected query: %s", req.Query)
			http.Error(w, "unexpected query", http.StatusBadRequest)
		}))
		defer srv.Close()

		ctx := context.Background()
		s, err := NewServer(&config.Config{MythicURL: srv.URL, APIToken: "mtk_valid", SSL: false})
		require.NoError(t, err)
		defer s.Close()
		cs := startMCPSession(t, ctx, s)

		text, isErr := callToolText(t, ctx, cs, "mythic_is_authenticated", map[string]any{})
		require.False(t, isErr)
		assert.Equal(t, "authenticated", text)
		current := s.mythicClient.GetCurrentOperation()
		require.NotNil(t, current)
		assert.Equal(t, 42, *current)
	})

	t.Run("invalid token reports not authenticated without leaking token", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeGQLData(w, map[string]interface{}{
				"whoami": map[string]interface{}{
					"status":               "error",
					"error":                "invalid API token",
					"user_id":              0,
					"current_operation_id": 0,
				},
			})
		}))
		defer srv.Close()

		ctx := context.Background()
		s, err := NewServer(&config.Config{MythicURL: srv.URL, APIToken: "mtk_super_secret_value", SSL: false})
		require.NoError(t, err)
		defer s.Close()
		cs := startMCPSession(t, ctx, s)

		text, isErr := callToolText(t, ctx, cs, "mythic_is_authenticated", map[string]any{})
		require.False(t, isErr)
		assert.Equal(t, "not authenticated", text)
		assert.NotContains(t, text, "mtk_super_secret_value")

		_, meta, err := s.handleIsAuthenticated(ctx, nil, isAuthenticatedArgs{})
		require.NoError(t, err)
		assert.Equal(t, false, meta.(map[string]interface{})["authenticated"])
	})

	t.Run("whoami success with zero current operation reports authenticated", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			req := decodeGQLRequest(t, r)
			if !strings.Contains(req.Query, "whoami") {
				t.Errorf("unexpected query: %s", req.Query)
				http.Error(w, "unexpected query", http.StatusBadRequest)
				return
			}
			writeWhoami(w, 0, "", false)
		}))
		defer srv.Close()

		ctx := context.Background()
		s, err := NewServer(&config.Config{
			MythicURL: srv.URL,
			APIToken:  "mtk_valid",
			SSL:       false,
		})
		require.NoError(t, err)
		defer s.Close()
		cs := startMCPSession(t, ctx, s)

		text, isErr := callToolText(t, ctx, cs, "mythic_is_authenticated", map[string]any{})
		require.False(t, isErr)
		assert.Equal(t, "authenticated", text)
		assert.Nil(t, s.mythicClient.GetCurrentOperation())
	})

	t.Run("different operation name still reports authenticated from fresh whoami", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeWhoami(w, 7, "OTHER_OPERATION", false)
		}))
		defer srv.Close()

		ctx := context.Background()
		s, err := NewServer(&config.Config{
			MythicURL: srv.URL,
			APIToken:  "mtk_valid",
			SSL:       false,
		})
		require.NoError(t, err)
		defer s.Close()
		cs := startMCPSession(t, ctx, s)

		text, isErr := callToolText(t, ctx, cs, "mythic_is_authenticated", map[string]any{})
		require.False(t, isErr)
		assert.Equal(t, "authenticated", text)
		current := s.mythicClient.GetCurrentOperation()
		require.NotNil(t, current)
		assert.Equal(t, 7, *current)
	})
}

func TestCreateAPITokenOperatorOwnership(t *testing.T) {
	newServer := func(t *testing.T, admin bool) (*Server, *[]capturedGQLRequest, func()) {
		t.Helper()
		var mu sync.Mutex
		var requests []capturedGQLRequest
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			req := decodeGQLRequest(t, r)
			mu.Lock()
			requests = append(requests, capturedGQLRequest{Query: req.Query, Variables: req.Variables})
			mu.Unlock()
			switch {
			case strings.Contains(req.Query, "whoami"):
				writeWhoami(w, 42, "GOAD_LAB", admin)
			case strings.Contains(req.Query, "createAPIToken"):
				opID := gqlInt(t, req.Variables, "operation_id")
				operatorID := 11
				if v, ok := req.Variables["operator_id"]; ok {
					operatorID = int(v.(float64))
				}
				writeGQLData(w, map[string]interface{}{
					"createAPIToken": map[string]interface{}{
						"status":       "success",
						"error":        nil,
						"id":           5,
						"token_value":  "mtk_created",
						"name":         "test",
						"operation_id": opID,
						"operator_id":  operatorID,
						"token_type":   "api",
						"scopes":       []string{"task.read"},
					},
				})
			default:
				t.Errorf("unexpected query: %s", req.Query)
				http.Error(w, "unexpected query", http.StatusBadRequest)
			}
		}))
		s, err := NewServer(&config.Config{MythicURL: srv.URL, APIToken: "mtk_only", SSL: false})
		require.NoError(t, err)
		return s, &requests, func() { _ = s.Close(); srv.Close() }
	}

	t.Run("defaults operation and leaves operator_id to Mythic", func(t *testing.T) {
		s, requests, cleanup := newServer(t, false)
		defer cleanup()

		_, meta, err := s.handleCreateAPIToken(context.Background(), nil, createAPITokenArgs{})
		require.NoError(t, err)
		createReqs := findRequests(*requests, "createAPIToken")
		require.Len(t, createReqs, 1)
		assert.Equal(t, 42, gqlInt(t, createReqs[0].Variables, "operation_id"))
		_, hasOperatorID := createReqs[0].Variables["operator_id"]
		assert.False(t, hasOperatorID, "omitted operator_id must not be sent")
		assert.Equal(t, 11, meta.(map[string]interface{})["operator_id"])
	})

	t.Run("passes operator_id through without local admin check", func(t *testing.T) {
		s, requests, cleanup := newServer(t, false)
		defer cleanup()

		_, meta, err := s.handleCreateAPIToken(context.Background(), nil, createAPITokenArgs{OperatorID: 22})
		require.NoError(t, err)
		createReqs := findRequests(*requests, "createAPIToken")
		require.Len(t, createReqs, 1)
		assert.Equal(t, 42, gqlInt(t, createReqs[0].Variables, "operation_id"))
		assert.Equal(t, 22, gqlInt(t, createReqs[0].Variables, "operator_id"))
		assert.Equal(t, 22, meta.(map[string]interface{})["operator_id"])
	})

	t.Run("admin may create token for another operator in current operation", func(t *testing.T) {
		s, requests, cleanup := newServer(t, true)
		defer cleanup()

		_, _, err := s.handleCreateAPIToken(context.Background(), nil, createAPITokenArgs{OperatorID: 22})
		require.NoError(t, err)
		createReqs := findRequests(*requests, "createAPIToken")
		require.Len(t, createReqs, 1)
		assert.Equal(t, 42, gqlInt(t, createReqs[0].Variables, "operation_id"))
		assert.Equal(t, 22, gqlInt(t, createReqs[0].Variables, "operator_id"))
	})
}

func TestCreateAPITokenPropagatesMythicPermissionDenial(t *testing.T) {
	var createCalls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req := decodeGQLRequest(t, r)
		switch {
		case strings.Contains(req.Query, "whoami"):
			writeWhoami(w, 42, "GOAD_LAB", false)
		case strings.Contains(req.Query, "createAPIToken"):
			createCalls++
			writeGQLData(w, map[string]interface{}{
				"createAPIToken": map[string]interface{}{
					"status": "error",
					"error":  "permission denied: operator 22 is not accessible",
				},
			})
		default:
			t.Errorf("unexpected query: %s", req.Query)
			http.Error(w, "unexpected query", http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	s, err := NewServer(&config.Config{MythicURL: srv.URL, APIToken: "mtk_only", SSL: false})
	require.NoError(t, err)
	defer s.Close()

	_, _, err = s.handleCreateAPIToken(context.Background(), nil, createAPITokenArgs{OperatorID: 22})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "permission denied")
	assert.Equal(t, 1, createCalls, "request must be sent to Mythic for authorization")
}

func TestDeleteAPITokenSendsMutationDirectly(t *testing.T) {
	newServer := func(t *testing.T, deny bool) (*Server, *[]capturedGQLRequest, func()) {
		t.Helper()
		var mu sync.Mutex
		var requests []capturedGQLRequest
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			req := decodeGQLRequest(t, r)
			mu.Lock()
			requests = append(requests, capturedGQLRequest{Query: req.Query, Variables: req.Variables})
			mu.Unlock()
			if !strings.Contains(req.Query, "deleteAPIToken") {
				t.Errorf("unexpected query: %s", req.Query)
				http.Error(w, "unexpected query", http.StatusBadRequest)
				return
			}
			if deny {
				writeGQLData(w, map[string]interface{}{
					"deleteAPIToken": map[string]interface{}{
						"status": "error",
						"error":  "permission denied: token belongs to another operator",
					},
				})
				return
			}
			writeGQLData(w, map[string]interface{}{
				"deleteAPIToken": map[string]interface{}{"status": "success", "error": nil},
			})
		}))
		s, err := NewServer(&config.Config{MythicURL: srv.URL, APIToken: "mtk_only", SSL: false})
		require.NoError(t, err)
		return s, &requests, func() { _ = s.Close(); srv.Close() }
	}

	t.Run("sends delete mutation directly for any token id", func(t *testing.T) {
		for _, tokenID := range []int{7, 8, 9} {
			s, requests, cleanup := newServer(t, false)
			_, _, err := s.handleDeleteAPIToken(context.Background(), nil, deleteAPITokenArgs{TokenID: tokenID})
			require.NoError(t, err)

			deleteReqs := findRequests(*requests, "deleteAPIToken")
			require.Len(t, deleteReqs, 1)
			assert.Equal(t, tokenID, gqlInt(t, deleteReqs[0].Variables, "token_id"))
			assert.Len(t, *requests, 1, "only the delete mutation may be sent")
			cleanup()
		}
	})

	t.Run("propagates Mythic permission denial", func(t *testing.T) {
		s, requests, cleanup := newServer(t, true)
		defer cleanup()

		_, _, err := s.handleDeleteAPIToken(context.Background(), nil, deleteAPITokenArgs{TokenID: 8})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "permission denied")
		assert.Len(t, findRequests(*requests, "deleteAPIToken"), 1)
	})

	t.Run("rejects non-positive token id before calling Mythic", func(t *testing.T) {
		s, requests, cleanup := newServer(t, false)
		defer cleanup()

		_, _, err := s.handleDeleteAPIToken(context.Background(), nil, deleteAPITokenArgs{TokenID: 0})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "token_id must be positive")
		assert.Empty(t, findRequests(*requests, "deleteAPIToken"))
	})
}

func TestAuthModeDescription(t *testing.T) {
	tokenSrv, err := NewServer(&config.Config{
		MythicURL: "https://mythic.example.com:7443",
		APIToken:  "mtk_test",
		SSL:       true,
	})
	require.NoError(t, err)
	defer tokenSrv.Close()
	desc := tokenSrv.AuthModeDescription()
	assert.Contains(t, desc, "MYTHIC_API_TOKEN")
	assert.Contains(t, desc, "no mythic_login needed")
	assert.NotContains(t, desc, "mtk_test")
	assert.NotContains(t, desc, "pinned")

	credSrv, err := NewServer(&config.Config{
		MythicURL: "https://mythic.example.com:7443",
		Username:  "operator",
		Password:  "test-password-fixture",
		SSL:       true,
	})
	require.NoError(t, err)
	defer credSrv.Close()
	desc = credSrv.AuthModeDescription()
	assert.Contains(t, desc, "unauthenticated")
	assert.Contains(t, desc, "mythic_login")
}

func TestReadToolsReturnRowsAcrossOperationsUnfiltered(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req := decodeGQLRequest(t, r)
		switch {
		case strings.Contains(req.Query, "callback(order_by: {id: desc})"):
			if _, ok := req.Variables["operation_id"]; ok {
				t.Errorf("callbacks query must not be filtered by operation_id: %v", req.Variables)
			}
			writeGQLData(w, map[string]interface{}{
				"callback": []interface{}{
					map[string]interface{}{"id": 1, "display_id": 1, "host": "h1", "operation_id": 42, "active": true, "os": "Linux"},
					map[string]interface{}{"id": 2, "display_id": 2, "host": "h2", "operation_id": 99, "active": true, "os": "Linux"},
					map[string]interface{}{"id": 3, "display_id": 3, "host": "h3", "active": true, "os": "Linux"},
				},
			})
		case strings.Contains(req.Query, "credential(where: {deleted: {_eq: false}}"):
			if _, ok := req.Variables["operation_id"]; ok {
				t.Errorf("credentials query must not be filtered by operation_id: %v", req.Variables)
			}
			writeGQLData(w, map[string]interface{}{
				"credential": []interface{}{
					map[string]interface{}{"id": 1, "type": "plaintext", "account": "a1", "realm": "r", "credential_text": "p", "operation_id": 42, "timestamp": "2026-01-01T00:00:00Z"},
					map[string]interface{}{"id": 2, "type": "plaintext", "account": "a2", "realm": "r", "credential_text": "p", "operation_id": 99, "timestamp": "2026-01-01T00:00:00Z"},
					map[string]interface{}{"id": 3, "type": "plaintext", "account": "a3", "realm": "r", "credential_text": "p", "timestamp": "2026-01-01T00:00:00Z"},
				},
			})
		case strings.Contains(req.Query, `mythictree(where: {tree_type: {_eq: "process"}`):
			if _, ok := req.Variables["operation_id"]; ok {
				t.Errorf("processes query must not be filtered by operation_id: %v", req.Variables)
			}
			writeGQLData(w, map[string]interface{}{
				"mythictree": []interface{}{
					map[string]interface{}{"id": 1, "name": "p1", "host": "h1", "operation_id": 42, "metadata": map[string]interface{}{"process_id": 10, "parent_process_id": 0}, "timestamp": "2026-01-01T00:00:00"},
					map[string]interface{}{"id": 2, "name": "p2", "host": "h1", "operation_id": 99, "metadata": map[string]interface{}{"process_id": 20, "parent_process_id": 0}, "timestamp": "2026-01-01T00:00:00"},
					map[string]interface{}{"id": 3, "name": "p3", "host": "h1", "metadata": map[string]interface{}{"process_id": 30, "parent_process_id": 0}, "timestamp": "2026-01-01T00:00:00"},
				},
			})
		default:
			t.Errorf("unexpected query: %s", req.Query)
			http.Error(w, "unexpected query", http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	s, err := NewServer(&config.Config{MythicURL: srv.URL, APIToken: "mtk_only", SSL: false})
	require.NoError(t, err)
	defer s.Close()
	cs := startMCPSession(t, ctx, s)

	text, isErr := callToolText(t, ctx, cs, "mythic_get_all_callbacks", map[string]any{})
	require.False(t, isErr, "get_all_callbacks failed: %s", text)
	assert.Contains(t, text, "h1")
	assert.Contains(t, text, "h2")
	assert.Contains(t, text, "h3")
	assert.Contains(t, text, "All callbacks (3 total)")

	text, isErr = callToolText(t, ctx, cs, "mythic_get_credentials", map[string]any{})
	require.False(t, isErr, "get_credentials failed: %s", text)
	assert.Contains(t, text, "a1")
	assert.Contains(t, text, "a2")
	assert.Contains(t, text, "a3")
	assert.Contains(t, text, "Credentials (3 total)")

	text, isErr = callToolText(t, ctx, cs, "mythic_get_processes", map[string]any{})
	require.False(t, isErr, "get_processes failed: %s", text)
	assert.Contains(t, text, "p1")
	assert.Contains(t, text, "p2")
	assert.Contains(t, text, "p3")
	assert.Contains(t, text, "All processes (3 total)")
}

func TestLogoutPreventsImplicitRelogin(t *testing.T) {
	ctx := context.Background()
	s, err := NewServer(&config.Config{
		MythicURL: "https://127.0.0.1:1",
		Username:  "testuser",
		Password:  "test-password-fixture",
		SSL:       true,
	})
	require.NoError(t, err)
	defer s.Close()

	_, _, err = s.handleLogout(ctx, nil, logoutArgs{})
	require.NoError(t, err)

	// Neither is_authenticated nor a data tool may silently log back in using
	// configured username/password credentials after logout.
	text, _, err := s.handleIsAuthenticated(ctx, nil, isAuthenticatedArgs{})
	require.NoError(t, err)
	assert.Equal(t, "not authenticated", text.Content[0].(*mcp.TextContent).Text)

	_, _, err = s.handleGetCurrentUser(ctx, nil, getCurrentUserArgs{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not authenticated")
}
