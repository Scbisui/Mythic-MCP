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

func TestTokenModeServerWorksWithoutLoginAndEnforcesPinnedOperation(t *testing.T) {
	var mu sync.Mutex
	var whoamiCalls int
	var hostOperationIDs []int
	var createTokenOperationID int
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
			mu.Lock()
			createTokenOperationID = gqlInt(t, req.Variables, "operation_id")
			mu.Unlock()
			writeGQLData(w, map[string]interface{}{
				"createAPIToken": map[string]interface{}{
					"status":       "success",
					"error":        nil,
					"id":           77,
					"token_value":  "mtk_created",
					"name":         "automation",
					"operation_id": 42,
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
		MythicURL:         srv.URL,
		APIToken:          "mtk_only",
		ExpectedOperation: "  GOAD_LAB  ",
		SSL:               false,
	})
	require.NoError(t, err)
	defer s.Close()
	require.True(t, s.tokenAuthMode)
	assert.Equal(t, "GOAD_LAB", s.expectedOperation)

	cs := startMCPSession(t, ctx, s)

	// Read tool works without mythic_login and defaults to the pinned operation.
	text, isErr := callToolText(t, ctx, cs, "mythic_get_hosts", map[string]any{})
	assert.False(t, isErr, "mythic_get_hosts failed: %s", text)
	assert.Contains(t, text, "Hosts in operation 42")

	// Explicit matching operation_id succeeds; omitted op id already used pinned.
	text, isErr = callToolText(t, ctx, cs, "mythic_get_hosts", map[string]any{"operation_id": 42})
	assert.False(t, isErr, "mythic_get_hosts with matching operation_id failed: %s", text)

	// Cross-operation operation_id is rejected before querying Mythic data.
	text, isErr = callToolText(t, ctx, cs, "mythic_get_hosts", map[string]any{"operation_id": 43})
	assert.True(t, isErr)
	assert.Contains(t, text, "permission denied")
	assert.Contains(t, text, "operation_id 43")

	// create_api_token defaults to pinned operation and rejects mismatched operation_id.
	text, isErr = callToolText(t, ctx, cs, "mythic_create_api_token", map[string]any{
		"name":   "automation",
		"scopes": []string{"*"},
	})
	assert.False(t, isErr, "mythic_create_api_token failed: %s", text)

	text, isErr = callToolText(t, ctx, cs, "mythic_create_api_token", map[string]any{
		"operation_id": 43,
	})
	assert.True(t, isErr)
	assert.Contains(t, text, "permission denied")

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

	state := s.operationState()
	assert.Equal(t, 42, state.ID)
	assert.Equal(t, "GOAD_LAB", state.Name)
	assert.Equal(t, 11, state.UserID)

	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, 1, whoamiCalls, "operation resolution must be cached across tool calls")
	assert.Equal(t, []int{42, 42, 42}, hostOperationIDs)
	assert.Equal(t, 42, createTokenOperationID)
	require.NotEmpty(t, authHeaders)
	for _, h := range authHeaders {
		assert.Equal(t, "Bearer mtk_only", h)
	}
}

func TestExpectedOperationMismatchBlocksToolCalls(t *testing.T) {
	var mu sync.Mutex
	var dataQueries int
	var whoamiCalls int

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req := decodeGQLRequest(t, r)
		if strings.Contains(req.Query, "whoami") {
			mu.Lock()
			whoamiCalls++
			mu.Unlock()
			writeGQLData(w, whoamiData(7, "OTHER_OPERATION", "claude"))
			return
		}
		mu.Lock()
		dataQueries++
		mu.Unlock()
		t.Errorf("data query must not run when operation mismatch blocks call: %s", req.Query)
		http.Error(w, "unexpected query", http.StatusBadRequest)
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

	text, isErr := callToolText(t, ctx, cs, "mythic_get_hosts", map[string]any{})
	assert.True(t, isErr)
	assert.Contains(t, text, "permission denied")
	assert.Contains(t, text, "operation mismatch")
	assert.Contains(t, text, "OTHER_OPERATION")
	assert.Contains(t, text, "GOAD_LAB")

	// A second call is also blocked; no data query ran.
	text, isErr = callToolText(t, ctx, cs, "mythic_get_current_user", map[string]any{})
	assert.True(t, isErr)
	assert.Contains(t, text, "operation mismatch")

	// Auth status tool is still available so clients can inspect state.
	_, isErr = callToolText(t, ctx, cs, "mythic_is_authenticated", map[string]any{})
	assert.False(t, isErr)

	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, 0, dataQueries)
	assert.GreaterOrEqual(t, whoamiCalls, 1)
	assert.Equal(t, 0, s.operationState().ID, "mismatched operation must not be pinned")
}

func TestOperationIsPinnedForServerLifetimeWhenExpectedUnset(t *testing.T) {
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
				// If the guard ever re-resolved, it would observe a different
				// current operation; pinning must prevent this.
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
	assert.Equal(t, 5, s.operationState().ID)
	assert.Equal(t, "GOAD_LAB", s.operationState().Name)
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

func TestNonTokenModeLogoutClearsPinnedOperation(t *testing.T) {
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

	s.operationMu.Lock()
	s.pinnedOperationID = 9
	s.pinnedOperationName = "GOAD_LAB"
	s.pinnedUserID = 3
	s.operationMu.Unlock()

	_, _, err = s.handleLogout(ctx, nil, logoutArgs{})
	require.NoError(t, err)
	assert.Equal(t, operationStateSnapshot{}, s.operationState())
	assert.False(t, s.mythicClient.IsAuthenticated())
}

func TestCreateAPITokenRejectsMismatchedOperationID(t *testing.T) {
	ctx := context.Background()
	var mu sync.Mutex
	var createOperationID int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req := decodeGQLRequest(t, r)
		switch {
		case strings.Contains(req.Query, "whoami"):
			writeGQLData(w, whoamiData(4, "GOAD_LAB", "claude"))
		case strings.Contains(req.Query, "createAPIToken"):
			mu.Lock()
			createOperationID = gqlInt(t, req.Variables, "operation_id")
			mu.Unlock()
			writeGQLData(w, map[string]interface{}{
				"createAPIToken": map[string]interface{}{
					"status":       "success",
					"error":        nil,
					"id":           3,
					"token_value":  "mtk_created",
					"name":         "",
					"operation_id": 4,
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

	_, _, err = s.handleCreateAPIToken(ctx, nil, createAPITokenArgs{OperationID: 99})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "permission denied")
	assert.Contains(t, err.Error(), fmt.Sprintf("operation_id %d", 99))
	mu.Lock()
	assert.Equal(t, 0, createOperationID, "mismatched operation must not call Mythic")
	mu.Unlock()

	// Omitted operation_id defaults to the pinned operation.
	_, _, err = s.handleCreateAPIToken(ctx, nil, createAPITokenArgs{OperationID: 0})
	require.NoError(t, err)
	mu.Lock()
	assert.Equal(t, 4, createOperationID)
	mu.Unlock()
}
