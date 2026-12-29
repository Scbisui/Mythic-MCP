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

func TestGetCurrentUserReportsPinnedOperationAndRestoresSDKOperation(t *testing.T) {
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
				// Upstream whoami drifts to a different operation; server must
				// still report and keep using the pinned operation.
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
		MythicURL:         srv.URL,
		APIToken:          "mtk_only",
		ExpectedOperation: "GOAD_LAB",
		SSL:               false,
	})
	require.NoError(t, err)
	defer s.Close()
	cs := startMCPSession(t, ctx, s)

	text, isErr := callToolText(t, ctx, cs, "mythic_get_current_user", map[string]any{})
	require.False(t, isErr, "get_current_user failed: %s", text)
	assert.Contains(t, text, `"name": "GOAD_LAB"`)
	assert.Contains(t, text, `"id": 42`)
	assert.NotContains(t, text, "DRIFTED")

	state := s.operationState()
	assert.Equal(t, 42, state.ID)
	assert.Equal(t, "GOAD_LAB", state.Name)
	assert.False(t, state.Admin, "pinned admin state must not be overwritten by drifted whoami")
	current := s.mythicClient.GetCurrentOperation()
	require.NotNil(t, current)
	assert.Equal(t, 42, *current, "SDK current operation must be restored after whoami drift")

	text, isErr = callToolText(t, ctx, cs, "mythic_get_hosts", map[string]any{})
	require.False(t, isErr, "get_hosts failed: %s", text)
	assert.Contains(t, text, "Hosts in operation 42")

	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, []int{42}, hostOperationIDs)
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
		assert.Equal(t, 42, s.operationState().ID)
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

	t.Run("expected operation mismatch reports not authenticated", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeWhoami(w, 7, "OTHER_OPERATION", false)
		}))
		defer srv.Close()

		ctx := context.Background()
		s, err := NewServer(&config.Config{
			MythicURL:         srv.URL,
			APIToken:          "mtk_valid",
			ExpectedOperation: "GOAD_LAB",
			SSL:               false,
		})
		require.NoError(t, err)
		defer s.Close()
		cs := startMCPSession(t, ctx, s)

		text, isErr := callToolText(t, ctx, cs, "mythic_is_authenticated", map[string]any{})
		require.False(t, isErr)
		assert.Equal(t, "not authenticated", text)
		assert.Equal(t, 0, s.operationState().ID)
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

	t.Run("defaults operator_id to pinned user and enforces operation", func(t *testing.T) {
		s, requests, cleanup := newServer(t, false)
		defer cleanup()

		_, _, err := s.handleCreateAPIToken(context.Background(), nil, createAPITokenArgs{})
		require.NoError(t, err)
		createReqs := findRequests(*requests, "createAPIToken")
		require.Len(t, createReqs, 1)
		assert.Equal(t, 42, gqlInt(t, createReqs[0].Variables, "operation_id"))
		assert.Equal(t, 11, gqlInt(t, createReqs[0].Variables, "operator_id"))
	})

	t.Run("non-admin cannot create token for another operator", func(t *testing.T) {
		s, requests, cleanup := newServer(t, false)
		defer cleanup()

		_, _, err := s.handleCreateAPIToken(context.Background(), nil, createAPITokenArgs{OperatorID: 22})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "permission denied")
		assert.Contains(t, err.Error(), "admin")
		assert.Empty(t, findRequests(*requests, "createAPIToken"))
	})

	t.Run("admin may create token for another operator in pinned operation", func(t *testing.T) {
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

func TestDeleteAPITokenOwnership(t *testing.T) {
	setup := func(t *testing.T, admin bool, tokens []map[string]interface{}) (*Server, *[]capturedGQLRequest, func()) {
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
			case strings.Contains(req.Query, "deleteAPIToken"):
				writeGQLData(w, map[string]interface{}{
					"deleteAPIToken": map[string]interface{}{"status": "success", "error": nil},
				})
			case strings.Contains(req.Query, "apitokens"):
				if strings.Contains(req.Query, "limit: 1") {
					// SDK DeleteAPIToken ownership verification query.
					opID := gqlInt(t, req.Variables, "operation_id")
					id := gqlInt(t, req.Variables, "token_id")
					rows := make([]interface{}, 0, 1)
					for _, tok := range tokens {
						if int(tok["id"].(int)) == id && tok["operation_id"].(int) == opID {
							rows = append(rows, map[string]interface{}{"id": id, "operation_id": opID})
						}
					}
					writeGQLData(w, map[string]interface{}{"apitokens": rows})
					return
				}
				opID := gqlInt(t, req.Variables, "operation_id")
				visible := make([]interface{}, 0, len(tokens))
				for _, tok := range tokens {
					if tok["operation_id"].(int) == opID {
						visible = append(visible, tok)
					}
				}
				writeGQLData(w, map[string]interface{}{"apitokens": visible})
			default:
				t.Errorf("unexpected query: %s", req.Query)
				http.Error(w, "unexpected query", http.StatusBadRequest)
			}
		}))
		s, err := NewServer(&config.Config{MythicURL: srv.URL, APIToken: "mtk_only", SSL: false})
		require.NoError(t, err)
		return s, &requests, func() { _ = s.Close(); srv.Close() }
	}

	token := func(id, opID, opUser int) map[string]interface{} {
		return map[string]interface{}{
			"id":            id,
			"token_value":   "stored-hash",
			"token_type":    "api",
			"active":        true,
			"creation_time": "2026-01-01T00:00:00Z",
			"operator_id":   opUser,
			"operation_id":  opID,
			"name":          "test",
			"deleted":       false,
		}
	}

	t.Run("deletes own token in pinned operation", func(t *testing.T) {
		s, requests, cleanup := setup(t, false, []map[string]interface{}{token(7, 42, 11)})
		defer cleanup()

		_, _, err := s.handleDeleteAPIToken(context.Background(), nil, deleteAPITokenArgs{TokenID: 7})
		require.NoError(t, err)
		assert.Len(t, findRequests(*requests, "deleteAPIToken"), 1)
	})

	t.Run("rejects token belonging to another operation", func(t *testing.T) {
		s, requests, cleanup := setup(t, false, []map[string]interface{}{token(8, 99, 11)})
		defer cleanup()

		_, _, err := s.handleDeleteAPIToken(context.Background(), nil, deleteAPITokenArgs{TokenID: 8})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "permission denied")
		assert.Contains(t, err.Error(), "pinned operation 42")
		assert.Empty(t, findRequests(*requests, "deleteAPIToken"))
	})

	t.Run("non-admin cannot delete another operator token", func(t *testing.T) {
		s, requests, cleanup := setup(t, false, []map[string]interface{}{token(9, 42, 22)})
		defer cleanup()

		_, _, err := s.handleDeleteAPIToken(context.Background(), nil, deleteAPITokenArgs{TokenID: 9})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "permission denied")
		assert.Contains(t, err.Error(), "operator 22")
		assert.Empty(t, findRequests(*requests, "deleteAPIToken"))
	})

	t.Run("admin may delete another operator token in pinned operation", func(t *testing.T) {
		s, requests, cleanup := setup(t, true, []map[string]interface{}{token(10, 42, 22)})
		defer cleanup()

		_, _, err := s.handleDeleteAPIToken(context.Background(), nil, deleteAPITokenArgs{TokenID: 10})
		require.NoError(t, err)
		assert.Len(t, findRequests(*requests, "deleteAPIToken"), 1)
	})

	t.Run("rejects token not visible in pinned operation", func(t *testing.T) {
		s, requests, cleanup := setup(t, false, []map[string]interface{}{})
		defer cleanup()

		_, _, err := s.handleDeleteAPIToken(context.Background(), nil, deleteAPITokenArgs{TokenID: 404})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "permission denied")
		assert.Empty(t, findRequests(*requests, "deleteAPIToken"))
	})
}

func TestAuthModeDescription(t *testing.T) {
	tokenSrv, err := NewServer(&config.Config{
		MythicURL:         "https://mythic.example.com:7443",
		APIToken:          "mtk_test",
		ExpectedOperation: "GOAD_LAB",
		SSL:               true,
	})
	require.NoError(t, err)
	defer tokenSrv.Close()
	desc := tokenSrv.AuthModeDescription()
	assert.Contains(t, desc, "MYTHIC_API_TOKEN")
	assert.Contains(t, desc, "no mythic_login needed")
	assert.Contains(t, desc, "GOAD_LAB")
	assert.NotContains(t, desc, "mtk_test")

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

func TestReadToolsFilterCrossOperationRows(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req := decodeGQLRequest(t, r)
		switch {
		case strings.Contains(req.Query, "whoami"):
			writeWhoami(w, 42, "GOAD_LAB", false)
		case strings.Contains(req.Query, "callback(") && strings.Contains(req.Query, "order_by: {id: desc}"):
			writeGQLData(w, map[string]interface{}{
				"callback": []interface{}{
					map[string]interface{}{"id": 1, "display_id": 1, "host": "h1", "operation_id": 42, "active": true, "os": "Linux"},
					map[string]interface{}{"id": 2, "display_id": 2, "host": "h2", "operation_id": 99, "active": true, "os": "Linux"},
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
	assert.NotContains(t, text, "h2")
	assert.Contains(t, text, "All callbacks (1 total)")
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

	// Neither is_authenticated nor a guarded data tool may silently log back
	// in using configured username/password credentials after logout.
	text, _, err := s.handleIsAuthenticated(ctx, nil, isAuthenticatedArgs{})
	require.NoError(t, err)
	assert.Equal(t, "not authenticated", text.Content[0].(*mcp.TextContent).Text)

	_, _, err = s.handleGetCurrentUser(ctx, nil, getCurrentUserArgs{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not authenticated")
}
