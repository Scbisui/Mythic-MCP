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
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nbaertsch/Mythic-MCP/pkg/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type httpAuthIdentity struct {
	operationID   int
	operationName string
	username      string
}

type httpAuthMockRequest struct {
	authHeader  string
	kind        string
	operationID int
}

type httpAuthMock struct {
	t           *testing.T
	mu          sync.Mutex
	valid       map[string]httpAuthIdentity
	unavailable bool
	requests    []httpAuthMockRequest
}

func (m *httpAuthMock) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	authHeader := r.Header.Get("Authorization")
	token := strings.TrimPrefix(authHeader, "Bearer ")

	m.mu.Lock()
	unavailable := m.unavailable
	identity, ok := m.valid[token]
	m.mu.Unlock()

	if unavailable {
		http.Error(w, "mythic unavailable", http.StatusServiceUnavailable)
		return
	}
	if token == "mtk_http_401" {
		http.Error(w, "invalid token", http.StatusUnauthorized)
		return
	}

	req := decodeGQLRequest(m.t, r)
	kind := "other"
	operationID := 0
	switch {
	case strings.Contains(req.Query, "whoami"):
		kind = "whoami"
	case strings.Contains(req.Query, "distinct_on: host"):
		kind = "hosts"
		operationID = gqlInt(m.t, req.Variables, "operation_id")
	}

	m.mu.Lock()
	m.requests = append(m.requests, httpAuthMockRequest{
		authHeader:  authHeader,
		kind:        kind,
		operationID: operationID,
	})
	m.mu.Unlock()

	switch kind {
	case "whoami":
		if !ok {
			writeGQLData(w, map[string]interface{}{
				"whoami": map[string]interface{}{
					"status":               "error",
					"error":                "invalid API token",
					"user_id":              0,
					"current_operation_id": 0,
				},
			})
			return
		}
		writeGQLData(w, whoamiData(identity.operationID, identity.operationName, identity.username))
	case "hosts":
		if !ok {
			http.Error(w, "invalid token", http.StatusUnauthorized)
			return
		}
		writeGQLData(w, map[string]interface{}{"callback": []interface{}{}})
	default:
		m.t.Errorf("unexpected GraphQL query: %s", req.Query)
		http.Error(w, fmt.Sprintf("unexpected query: %s", req.Query), http.StatusBadRequest)
	}
}

func (m *httpAuthMock) setUnavailable(unavailable bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.unavailable = unavailable
}

func (m *httpAuthMock) revoke(token string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.valid, token)
}

func (m *httpAuthMock) recordedRequests() []httpAuthMockRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	result := make([]httpAuthMockRequest, len(m.requests))
	copy(result, m.requests)
	return result
}

func newHTTPAuthTestEnvironment(t *testing.T) (*httpAuthMock, *Server, *httptest.Server) {
	t.Helper()

	mock := &httpAuthMock{
		t: t,
		valid: map[string]httpAuthIdentity{
			"mtk_alpha": {operationID: 42, operationName: "OP_ALPHA", username: "alice"},
			"mtk_beta":  {operationID: 99, operationName: "OP_BETA", username: "bob"},
		},
	}
	mythicServer := httptest.NewServer(mock)
	t.Cleanup(mythicServer.Close)

	srv, err := NewServer(&config.Config{
		MythicURL:          mythicServer.URL,
		APIToken:           "mtk_server_global",
		Username:           "server-user",
		Password:           "server-password-fixture",
		SSL:                false,
		HTTPAuthMode:       config.HTTPAuthModeMythicToken,
		FileVendingEnabled: false,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = srv.Close() })

	handler, err := srv.MCPHTTPHandler()
	require.NoError(t, err)
	httpServer := httptest.NewServer(handler)
	t.Cleanup(httpServer.Close)

	return mock, srv, httpServer
}

type bearerTransport struct {
	token     string
	base      http.RoundTripper
	mu        sync.Mutex
	sessionID string
}

func (b *bearerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.Header.Set("Authorization", "Bearer "+b.token)
	resp, err := b.base.RoundTrip(clone)
	if err == nil && resp != nil {
		if sessionID := resp.Header.Get("Mcp-Session-Id"); sessionID != "" {
			b.mu.Lock()
			b.sessionID = sessionID
			b.mu.Unlock()
		}
	}
	return resp, err
}

func (b *bearerTransport) SessionID() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.sessionID
}

func connectBearerClient(t *testing.T, ctx context.Context, endpoint, token string) (*mcp.ClientSession, *bearerTransport) {
	t.Helper()
	transport := &bearerTransport{token: token, base: http.DefaultTransport}
	client := mcp.NewClient(&mcp.Implementation{Name: "http-auth-test", Version: "1.0.0"}, nil)
	cs, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:   endpoint,
		HTTPClient: &http.Client{Transport: transport},
	}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cs.Close() })
	return cs, transport
}

const mcpInitializeBody = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"test","version":"1.0"}}}`

func doMCPPost(t *testing.T, endpoint, token, sessionID, body string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if sessionID != "" {
		req.Header.Set("Mcp-Session-Id", sessionID)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	responseBody, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, string(responseBody)
}

func TestMCPHTTPTokenAuthRejectsMissingAndInvalidTokens(t *testing.T) {
	mock, _, httpServer := newHTTPAuthTestEnvironment(t)
	endpoint := httpServer.URL

	status, body := doMCPPost(t, endpoint, "", "", mcpInitializeBody)
	assert.Equal(t, http.StatusUnauthorized, status)
	assert.Contains(t, body, "no bearer token")

	req, err := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(mcpInitializeBody))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Basic dXNlcjpwYXNz")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	_, _ = io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	for _, token := range []string{"mtk_unknown", "mtk_http_401", "mtk_server_global"} {
		status, body = doMCPPost(t, endpoint, token, "", mcpInitializeBody)
		assert.Equal(t, http.StatusUnauthorized, status, "token %q must be rejected", token)
		assert.NotContains(t, body, token)
	}

	mock.setUnavailable(true)
	status, body = doMCPPost(t, endpoint, "mtk_alpha", "", mcpInitializeBody)
	assert.Equal(t, http.StatusInternalServerError, status)
	assert.NotContains(t, body, "mtk_alpha")
	mock.setUnavailable(false)
}

func TestMCPHTTPTokenAuthIsolatesClientsByToken(t *testing.T) {
	mock, srv, httpServer := newHTTPAuthTestEnvironment(t)
	endpoint := httpServer.URL
	ctx := context.Background()

	assert.False(t, srv.mythicClient.IsAuthenticated())
	baseConfig := srv.mythicClient.GetConfig()
	assert.Empty(t, baseConfig.APIToken)
	assert.Empty(t, baseConfig.Username)
	assert.Empty(t, baseConfig.Password)

	alphaSession, _ := connectBearerClient(t, ctx, endpoint, "mtk_alpha")
	betaSession, _ := connectBearerClient(t, ctx, endpoint, "mtk_beta")

	text, isErr := callToolText(t, ctx, alphaSession, "mythic_get_hosts", map[string]any{})
	require.False(t, isErr, "alpha mythic_get_hosts failed: %s", text)
	assert.Contains(t, text, "Hosts (0 total)")

	text, isErr = callToolText(t, ctx, betaSession, "mythic_get_hosts", map[string]any{})
	require.False(t, isErr, "beta mythic_get_hosts failed: %s", text)
	assert.Contains(t, text, "Hosts (0 total)")

	text, isErr = callToolText(t, ctx, alphaSession, "mythic_get_hosts", map[string]any{})
	require.False(t, isErr, "second alpha mythic_get_hosts failed: %s", text)
	assert.Contains(t, text, "Hosts (0 total)")

	text, isErr = callToolText(t, ctx, alphaSession, "mythic_login", map[string]any{
		"username": "testuser",
		"password": "test-password-fixture",
	})
	assert.True(t, isErr)
	assert.Contains(t, text, "API token authentication")

	var hostRequests []httpAuthMockRequest
	for _, req := range mock.recordedRequests() {
		assert.NotContains(t, req.authHeader, "mtk_server_global", "server-level token must not be used")
		if req.kind == "hosts" {
			hostRequests = append(hostRequests, req)
		}
	}
	require.Len(t, hostRequests, 3)
	assert.Equal(t, "Bearer mtk_alpha", hostRequests[0].authHeader)
	assert.Equal(t, 42, hostRequests[0].operationID)
	assert.Equal(t, "Bearer mtk_beta", hostRequests[1].authHeader)
	assert.Equal(t, 99, hostRequests[1].operationID)
	assert.Equal(t, "Bearer mtk_alpha", hostRequests[2].authHeader)
	assert.Equal(t, 42, hostRequests[2].operationID)
}

func TestMCPHTTPTokenAuthBindsSessionToTokenAndRevalidates(t *testing.T) {
	mock, _, httpServer := newHTTPAuthTestEnvironment(t)
	endpoint := httpServer.URL
	ctx := context.Background()

	alphaSession, alphaTransport := connectBearerClient(t, ctx, endpoint, "mtk_alpha")
	sessionID := alphaTransport.SessionID()
	require.NotEmpty(t, sessionID)

	toolsListBody, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/list",
		"params":  map[string]any{},
	})
	require.NoError(t, err)

	status, _ := doMCPPost(t, endpoint, "mtk_alpha", sessionID, string(toolsListBody))
	assert.Equal(t, http.StatusOK, status)

	status, _ = doMCPPost(t, endpoint, "mtk_beta", sessionID, string(toolsListBody))
	assert.Equal(t, http.StatusForbidden, status)

	status, _ = doMCPPost(t, endpoint, "", sessionID, string(toolsListBody))
	assert.Equal(t, http.StatusUnauthorized, status)

	mock.revoke("mtk_alpha")
	status, body := doMCPPost(t, endpoint, "mtk_alpha", sessionID, string(toolsListBody))
	assert.Equal(t, http.StatusUnauthorized, status)
	assert.NotContains(t, body, "mtk_alpha")

	_ = alphaSession
}

func TestMCPHTTPTokenServersShareFileStore(t *testing.T) {
	mock := &httpAuthMock{
		t: t,
		valid: map[string]httpAuthIdentity{
			"mtk_alpha": {operationID: 42, operationName: "OP_ALPHA", username: "alice"},
		},
	}
	mythicServer := httptest.NewServer(mock)
	t.Cleanup(mythicServer.Close)

	srv, err := NewServer(&config.Config{
		MythicURL:           mythicServer.URL,
		SSL:                 false,
		HTTPAuthMode:        config.HTTPAuthModeMythicToken,
		FileVendingEnabled:  true,
		FileVendingBaseURL:  "http://localhost:3333",
		FileStoragePath:     t.TempDir(),
		FileTokenExpiry:     time.Minute,
		FileMaxSizeMB:       1,
		FileCleanupInterval: time.Minute,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = srv.Close() })
	require.NotNil(t, srv.FileStore())

	child, _, err := srv.tokenServerFor(context.Background(), "mtk_alpha")
	require.NoError(t, err)
	assert.Same(t, srv.FileStore(), child.FileStore())

	require.NoError(t, child.Close())
	assert.Same(t, srv.FileStore(), child.FileStore())
}
