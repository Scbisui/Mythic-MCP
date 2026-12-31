package server

import (
	"context"
	"encoding/json"
	"io"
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

type recordedGQLRequest struct {
	Query     string                 `json:"query"`
	Variables map[string]interface{} `json:"variables"`
}

func decodeGQLRequest(t *testing.T, r *http.Request) recordedGQLRequest {
	t.Helper()
	b, err := io.ReadAll(r.Body)
	require.NoError(t, err)
	var req recordedGQLRequest
	require.NoError(t, json.Unmarshal(b, &req))
	return req
}

func writeGQLData(w http.ResponseWriter, data map[string]interface{}) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": data})
}

func whoamiData(id int, name, username string) map[string]interface{} {
	return map[string]interface{}{
		"whoami": map[string]interface{}{
			"status":               "success",
			"error":                "",
			"user_id":              11,
			"username":             username,
			"admin":                false,
			"active":               true,
			"current_operation_id": id,
			"current_operation":    name,
			"auth_method":          "token",
			"scopes":               []string{"*"},
		},
	}
}

// startMCPSession connects an in-memory MCP client to the server.
func startMCPSession(t *testing.T, ctx context.Context, s *Server) *mcp.ClientSession {
	t.Helper()
	ct, st := mcp.NewInMemoryTransports()
	ss, err := s.MCPServer().Connect(ctx, st, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = ss.Close() })

	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func callToolText(t *testing.T, ctx context.Context, cs *mcp.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	require.NoError(t, err)
	require.NotNil(t, res)
	var texts []string
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			texts = append(texts, tc.Text)
		}
	}
	return strings.Join(texts, "\n"), res.IsError
}

func TestTokenModeServerWorksWithoutLoginAndSendsOperationIDToMythic(t *testing.T) {
	var mu sync.Mutex
	var whoamiCalls int
	var hostOperationIDs []int
	var createTokenOperationIDs []int
	var authHeaders []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		authHeaders = append(authHeaders, r.Header.Get("Authorization"))
		mu.Unlock()

		req := decodeGQLRequest(t, r)
		switch {
		case strings.Contains(req.Query, "whoami"):
			mu.Lock()
			whoamiCalls++
			mu.Unlock()
			writeGQLData(w, whoamiData(42, "GOAD_LAB", "claude"))
		case strings.Contains(req.Query, "distinct_on: host"):
			opID := gqlInt(t, req.Variables, "operation_id")
			mu.Lock()
			hostOperationIDs = append(hostOperationIDs, opID)
			mu.Unlock()
			writeGQLData(w, map[string]interface{}{"callback": []interface{}{}})
		case strings.Contains(req.Query, "createAPIToken"):
			opID := gqlInt(t, req.Variables, "operation_id")
			mu.Lock()
			createTokenOperationIDs = append(createTokenOperationIDs, opID)
			mu.Unlock()
			writeGQLData(w, map[string]interface{}{
				"createAPIToken": map[string]interface{}{
					"status":       "success",
					"error":        nil,
					"id":           77,
					"token_value":  "mtk_created",
					"name":         "automation",
					"operation_id": opID,
					"operator_id":  11,
					"token_type":   "api",
					"scopes":       []string{"*"},
				},
			})
		default:
			t.Errorf("unexpected GraphQL query: %s", req.Query)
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
	require.True(t, s.tokenAuthMode)

	cs := startMCPSession(t, ctx, s)

	// Read tool works without mythic_login and defaults to the current operation.
	text, isErr := callToolText(t, ctx, cs, "mythic_get_hosts", map[string]any{})
	assert.False(t, isErr, "mythic_get_hosts failed: %s", text)
	assert.Contains(t, text, "Hosts (0 total)")

	// Explicit matching operation_id succeeds; omitted op id already used current.
	text, isErr = callToolText(t, ctx, cs, "mythic_get_hosts", map[string]any{"operation_id": 42})
	assert.False(t, isErr, "mythic_get_hosts with matching operation_id failed: %s", text)
	assert.Contains(t, text, "Hosts in operation 42")

	// Cross-operation operation_id is forwarded to Mythic without local denial.
	text, isErr = callToolText(t, ctx, cs, "mythic_get_hosts", map[string]any{"operation_id": 43})
	assert.False(t, isErr, "mythic_get_hosts with operation_id 43 failed: %s", text)
	assert.Contains(t, text, "Hosts in operation 43")

	// create_api_token defaults to current operation and forwards explicit operation_id.
	text, isErr = callToolText(t, ctx, cs, "mythic_create_api_token", map[string]any{
		"name":   "automation",
		"scopes": []string{"*"},
	})
	assert.False(t, isErr, "mythic_create_api_token failed: %s", text)
	assert.Contains(t, text, "Operation ID: 42")

	text, isErr = callToolText(t, ctx, cs, "mythic_create_api_token", map[string]any{
		"operation_id": 43,
	})
	assert.False(t, isErr, "mythic_create_api_token with operation_id 43 failed: %s", text)
	assert.Contains(t, text, "Operation ID: 43")

	// Token-mode auth management tools reject without clearing the API token.
	text, isErr = callToolText(t, ctx, cs, "mythic_login", map[string]any{
		"username": "testuser",
		"password": "test-password-fixture",
	})
	assert.True(t, isErr)
	assert.Contains(t, text, "MYTHIC_API_TOKEN")

	text, isErr = callToolText(t, ctx, cs, "mythic_logout", map[string]any{})
	assert.True(t, isErr)
	assert.Contains(t, text, "cannot be logged out")

	text, isErr = callToolText(t, ctx, cs, "mythic_refresh_token", map[string]any{})
	assert.True(t, isErr)
	assert.Contains(t, text, "refresh is not supported")

	// Session still works after rejected login/logout/refresh attempts.
	text, isErr = callToolText(t, ctx, cs, "mythic_get_hosts", map[string]any{})
	assert.False(t, isErr, "mythic_get_hosts after rejected auth ops failed: %s", text)
	assert.Equal(t, "mtk_only", s.mythicClient.GetConfig().APIToken)
	assert.True(t, s.mythicClient.IsAuthenticated())
	current := s.mythicClient.GetCurrentOperation()
	require.NotNil(t, current)
	assert.Equal(t, 42, *current)

	mu.Lock()
	defer mu.Unlock()
	// whoami resolves the current operation once; later calls reuse it.
	assert.Equal(t, 1, whoamiCalls, "current operation resolution must not re-query whoami on every tool call")
	assert.Equal(t, []int{42, 42, 43, 42}, hostOperationIDs)
	assert.Equal(t, []int{42, 43}, createTokenOperationIDs)
	require.NotEmpty(t, authHeaders)
	for _, h := range authHeaders {
		assert.Equal(t, "Bearer mtk_only", h)
	}
}

func TestTokenModeFollowsAuthenticatedOperationWithoutNameLock(t *testing.T) {
	var mu sync.Mutex
	var hostOperationIDs []int

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req := decodeGQLRequest(t, r)
		switch {
		case strings.Contains(req.Query, "whoami"):
			// Any operation name is allowed; isolation is delegated to Mythic
			// platform permissions/token binding.
			writeGQLData(w, whoamiData(7, "OTHER_OPERATION", "claude"))
		case strings.Contains(req.Query, "distinct_on: host"):
			opID := gqlInt(t, req.Variables, "operation_id")
			mu.Lock()
			hostOperationIDs = append(hostOperationIDs, opID)
			mu.Unlock()
			writeGQLData(w, map[string]interface{}{"callback": []interface{}{}})
		default:
			t.Errorf("unexpected GraphQL query: %s", req.Query)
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

	text, isErr := callToolText(t, ctx, cs, "mythic_get_hosts", map[string]any{})
	assert.False(t, isErr, "mythic_get_hosts failed: %s", text)
	assert.Contains(t, text, "Hosts (0 total)")

	text, isErr = callToolText(t, ctx, cs, "mythic_is_authenticated", map[string]any{})
	assert.False(t, isErr)
	assert.Equal(t, "authenticated", text)

	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, []int{7}, hostOperationIDs)
}

func TestCurrentOperationUsesSDKBoundary(t *testing.T) {
	var mu sync.Mutex
	var whoamiCalls int
	var hostOperationIDs []int

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req := decodeGQLRequest(t, r)
		if strings.Contains(req.Query, "whoami") {
			mu.Lock()
			whoamiCalls++
			n := whoamiCalls
			mu.Unlock()
			if n == 1 {
				writeGQLData(w, whoamiData(5, "GOAD_LAB", "claude"))
			} else {
				writeGQLData(w, whoamiData(6, "SWITCHED", "claude"))
			}
			return
		}
		if strings.Contains(req.Query, "distinct_on: host") {
			opID := gqlInt(t, req.Variables, "operation_id")
			mu.Lock()
			hostOperationIDs = append(hostOperationIDs, opID)
			mu.Unlock()
			writeGQLData(w, map[string]interface{}{"callback": []interface{}{}})
			return
		}
		t.Errorf("unexpected query: %s", req.Query)
		http.Error(w, "unexpected query", http.StatusBadRequest)
	}))
	defer srv.Close()

	ctx := context.Background()
	s, err := NewServer(&config.Config{MythicURL: srv.URL, APIToken: "mtk_only", SSL: false})
	require.NoError(t, err)
	defer s.Close()

	cs := startMCPSession(t, ctx, s)
	for i := 0; i < 2; i++ {
		text, isErr := callToolText(t, ctx, cs, "mythic_get_hosts", map[string]any{})
		assert.False(t, isErr, "call %d failed: %s", i, text)
	}

	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, 1, whoamiCalls)
	assert.Equal(t, []int{5, 5}, hostOperationIDs)
	current := s.mythicClient.GetCurrentOperation()
	require.NotNil(t, current)
	assert.Equal(t, 5, *current)
}

func TestTokenModeAuthToolsRejectWithoutClearingToken(t *testing.T) {
	ctx := context.Background()
	s, err := NewServer(&config.Config{
		MythicURL: "https://127.0.0.1:1",
		APIToken:  "mtk_keep",
		SSL:       true,
	})
	require.NoError(t, err)
	defer s.Close()

	before := s.mythicClient.GetConfig()
	require.Equal(t, "mtk_keep", before.APIToken)
	require.Equal(t, "mtk_keep", before.AccessToken)

	_, _, err = s.handleLogin(ctx, nil, loginArgs{Username: "testuser", Password: "test-password-fixture"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "MYTHIC_API_TOKEN")

	_, _, err = s.handleLogout(ctx, nil, logoutArgs{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot be logged out")

	_, _, err = s.handleRefreshToken(ctx, nil, refreshTokenArgs{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "refresh is not supported")

	after := s.mythicClient.GetConfig()
	assert.Equal(t, "mtk_keep", after.APIToken)
	assert.Equal(t, "mtk_keep", after.AccessToken)
	assert.True(t, s.mythicClient.IsAuthenticated())
}

func TestNonTokenModeLogoutClearsAuthState(t *testing.T) {
	ctx := context.Background()
	s, err := NewServer(&config.Config{
		MythicURL: "https://127.0.0.1:1",
		Username:  "testuser",
		Password:  "test-password-fixture",
		SSL:       true,
	})
	require.NoError(t, err)
	defer s.Close()
	require.False(t, s.tokenAuthMode)

	s.mythicClient.SetCurrentOperation(9)

	_, _, err = s.handleLogout(ctx, nil, logoutArgs{})
	require.NoError(t, err)
	s.authMu.Lock()
	assert.True(t, s.loggedOut)
	s.authMu.Unlock()
	assert.Nil(t, s.mythicClient.GetCurrentOperation())
	assert.False(t, s.mythicClient.IsAuthenticated())
}

func TestCreateAPITokenForwardsOperationIDToMythic(t *testing.T) {
	ctx := context.Background()
	var mu sync.Mutex
	var createOperationIDs []int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req := decodeGQLRequest(t, r)
		switch {
		case strings.Contains(req.Query, "whoami"):
			writeGQLData(w, whoamiData(4, "GOAD_LAB", "claude"))
		case strings.Contains(req.Query, "createAPIToken"):
			opID := gqlInt(t, req.Variables, "operation_id")
			mu.Lock()
			createOperationIDs = append(createOperationIDs, opID)
			mu.Unlock()
			writeGQLData(w, map[string]interface{}{
				"createAPIToken": map[string]interface{}{
					"status":       "success",
					"error":        nil,
					"id":           3,
					"token_value":  "mtk_created",
					"name":         "",
					"operation_id": opID,
					"operator_id":  11,
					"token_type":   "api",
					"scopes":       []string{"*"},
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

	// Explicit cross-operation OperationID is forwarded to Mythic and succeeds
	// when Mythic allows it.
	text, meta, err := s.handleCreateAPIToken(ctx, nil, createAPITokenArgs{OperationID: 99})
	require.NoError(t, err)
	assert.Contains(t, text.Content[0].(*mcp.TextContent).Text, "Operation ID: 99")
	assert.Equal(t, 99, meta.(map[string]interface{})["operation_id"])

	// Omitted operation_id defaults to the current operation.
	_, meta, err = s.handleCreateAPIToken(ctx, nil, createAPITokenArgs{OperationID: 0})
	require.NoError(t, err)
	assert.Equal(t, 4, meta.(map[string]interface{})["operation_id"])

	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, []int{99, 4}, createOperationIDs)
}

func TestHostNetworkMapForwardsExplicitOperationIDToMythic(t *testing.T) {
	var mu sync.Mutex
	var operationIDs []int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req := decodeGQLRequest(t, r)
		switch {
		case strings.Contains(req.Query, "distinct_on: host"):
			opID := gqlInt(t, req.Variables, "operation_id")
			mu.Lock()
			operationIDs = append(operationIDs, opID)
			mu.Unlock()
			writeGQLData(w, map[string]interface{}{
				"callback": []interface{}{map[string]interface{}{
					"host": "host-a", "os": "Linux", "architecture": "amd64",
					"ip": "10.0.0.5", "display_id": 1, "operation_id": opID, "last_checkin": "2026-01-01T00:00:00",
				}},
			})
		case strings.Contains(req.Query, "host: {_ilike: $hostname}"):
			opID := gqlInt(t, req.Variables, "operation_id")
			mu.Lock()
			operationIDs = append(operationIDs, opID)
			mu.Unlock()
			writeGQLData(w, map[string]interface{}{"callback": []interface{}{}})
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

	text, _, err := s.handleGetHostNetworkMap(ctx, nil, getHostNetworkMapArgs{OperationID: 43})
	require.NoError(t, err)
	assert.Contains(t, text.Content[0].(*mcp.TextContent).Text, "Network map for operation 43:")

	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, []int{43, 43}, operationIDs)
}
