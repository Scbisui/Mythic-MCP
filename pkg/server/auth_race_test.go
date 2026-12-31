package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nbaertsch/Mythic-MCP/pkg/config"
	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic"
	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newCredentialLoginServer(t *testing.T) (*Server, *int64, *int64) {
	t.Helper()
	var authCalls int64
	var whoamiCalls int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth" {
			atomic.AddInt64(&authCalls, 1)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"access_token":  "jwt-access",
				"refresh_token": "jwt-refresh",
				"user": map[string]interface{}{
					"id":                   11,
					"user_id":              11,
					"username":             "claude",
					"current_operation_id": 42,
					"current_operation":    "GOAD_LAB",
				},
			})
			return
		}
		req := decodeGQLRequest(t, r)
		if strings.Contains(req.Query, "whoami") {
			atomic.AddInt64(&whoamiCalls, 1)
			writeGQLData(w, whoamiData(42, "GOAD_LAB", "claude"))
			return
		}
		t.Errorf("unexpected query: %s", req.Query)
		http.Error(w, "unexpected query", http.StatusBadRequest)
	}))
	t.Cleanup(srv.Close)

	s, err := NewServer(&config.Config{
		MythicURL: srv.URL,
		Username:  "claude",
		Password:  "test-password-fixture",
		SSL:       false,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })
	return s, &authCalls, &whoamiCalls
}

func TestLogoutAtomicallyClearsAuthAndBlocksFastPath(t *testing.T) {
	ctx := context.Background()
	s, authCalls, _ := newCredentialLoginServer(t)

	_, _, err := s.handleLogin(ctx, nil, loginArgs{Username: "claude", Password: "test-password-fixture"})
	require.NoError(t, err)
	require.Equal(t, int64(1), atomic.LoadInt64(authCalls))
	require.Equal(t, 42, s.scopedOperationID())
	require.True(t, s.mythicClient.IsAuthenticated())

	_, _, err = s.handleLogout(ctx, nil, logoutArgs{})
	require.NoError(t, err)

	s.authMu.Lock()
	assert.True(t, s.loggedOut)
	s.authMu.Unlock()
	assert.Nil(t, s.mythicClient.GetCurrentOperation())

	cfg := s.mythicClient.GetConfig()
	assert.Empty(t, cfg.Username, "logout must clear SDK username")
	assert.Empty(t, cfg.Password, "logout must clear SDK password")
	assert.Empty(t, cfg.APIToken, "logout must clear SDK API token")
	assert.Empty(t, cfg.AccessToken, "logout must clear SDK access token")
	assert.Empty(t, cfg.RefreshToken, "logout must clear SDK refresh token")
	assert.False(t, s.mythicClient.IsAuthenticated())

	// Data calls must fail closed without hitting /auth or whoami.
	_, err = s.requireOperationID(ctx, 0)
	require.Error(t, err)
	assert.True(t, errors.Is(err, mythic.ErrNotAuthenticated), "error = %v", err)

	_, _, err = s.handleGetCurrentUser(ctx, nil, getCurrentUserArgs{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not authenticated")

	authRes, _, err := s.handleIsAuthenticated(ctx, nil, isAuthenticatedArgs{})
	require.NoError(t, err)
	assert.Equal(t, "not authenticated", authRes.Content[0].(*mcp.TextContent).Text)

	// Direct SDK EnsureAuthenticated must also fail without re-login because
	// credentials were cleared.
	err = s.mythicClient.EnsureAuthenticated(ctx)
	require.Error(t, err)
	assert.Equal(t, int64(1), atomic.LoadInt64(authCalls), "no silent re-login after logout")
}

func TestFailedLoginClearsCredentialsAndBlocksSilentRetry(t *testing.T) {
	ctx := context.Background()
	var authCalls int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&authCalls, 1)
		http.Error(w, "invalid credentials", http.StatusUnauthorized)
	}))
	defer srv.Close()

	s, err := NewServer(&config.Config{
		MythicURL: srv.URL,
		Username:  "claude",
		Password:  "test-password-fixture",
		SSL:       false,
	})
	require.NoError(t, err)
	defer s.Close()

	_, _, err = s.handleLogin(ctx, nil, loginArgs{Username: "claude", Password: "wrong"})
	require.Error(t, err)
	require.Equal(t, int64(1), atomic.LoadInt64(&authCalls))

	cfg := s.mythicClient.GetConfig()
	assert.Empty(t, cfg.Username)
	assert.Empty(t, cfg.Password)
	assert.Empty(t, cfg.AccessToken)
	assert.Empty(t, cfg.RefreshToken)

	// Retrying through the auth boundary must not issue another login.
	_, err = s.requireOperationID(ctx, 0)
	require.Error(t, err)
	assert.Equal(t, int64(1), atomic.LoadInt64(&authCalls), "failed login must not silently retry")
}

func TestFailedAutoLoginViaDirectSDKToolClearsCredentialsAndBlocksRetry(t *testing.T) {
	ctx := context.Background()
	var authCalls int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&authCalls, 1)
		http.Error(w, "invalid credentials", http.StatusUnauthorized)
	}))
	defer srv.Close()

	s, err := NewServer(&config.Config{
		MythicURL: srv.URL,
		Username:  "claude",
		Password:  "test-password-fixture",
		SSL:       false,
	})
	require.NoError(t, err)
	defer s.Close()

	cs := startMCPSession(t, ctx, s)
	text, isErr := callToolText(t, ctx, cs, "mythic_get_all_callbacks", map[string]any{})
	require.True(t, isErr)
	assert.Contains(t, text, "invalid credentials")
	assert.Equal(t, int64(1), atomic.LoadInt64(&authCalls))

	cfg := s.mythicClient.GetConfig()
	assert.Empty(t, cfg.Username)
	assert.Empty(t, cfg.Password)
	assert.Empty(t, cfg.AccessToken)
	assert.Empty(t, cfg.RefreshToken)

	// A second direct SDK-backed tool call must not silently retry login.
	text, isErr = callToolText(t, ctx, cs, "mythic_get_all_callbacks", map[string]any{})
	require.True(t, isErr)
	assert.Contains(t, text, "invalid credentials")
	assert.Equal(t, int64(1), atomic.LoadInt64(&authCalls), "failed auto-login must not silently retry")
}

func TestConcurrentLoginLogoutAuthRace(t *testing.T) {
	ctx := context.Background()
	s, authCalls, _ := newCredentialLoginServer(t)

	_, _, err := s.handleLogin(ctx, nil, loginArgs{Username: "claude", Password: "test-password-fixture"})
	require.NoError(t, err)

	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 25; j++ {
				_, _ = s.requireOperationID(ctx, 0)
				_, _ = s.fetchCurrentUser(ctx)
				_, _, _ = s.handleIsAuthenticated(ctx, nil, isAuthenticatedArgs{})
			}
		}()
	}
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				_, _, _ = s.handleLogout(ctx, nil, logoutArgs{})
				_, _, _ = s.handleLogin(ctx, nil, loginArgs{Username: "claude", Password: "test-password-fixture"})
			}
		}()
	}
	wg.Wait()

	// A final logout must leave no credentials and no pathway for concurrent
	// auth checks to re-authenticate.
	_, _, err = s.handleLogout(ctx, nil, logoutArgs{})
	require.NoError(t, err)
	before := atomic.LoadInt64(authCalls)

	assert.Nil(t, s.mythicClient.GetCurrentOperation())
	assert.False(t, s.mythicClient.IsAuthenticated())
	assert.Empty(t, s.mythicClient.GetConfig().Username)
	assert.Empty(t, s.mythicClient.GetConfig().Password)

	_, err = s.requireOperationID(ctx, 0)
	require.Error(t, err)
	assert.True(t, errors.Is(err, mythic.ErrNotAuthenticated), "error = %v", err)

	_, _ = s.fetchCurrentUser(ctx)
	_, _, _ = s.handleIsAuthenticated(ctx, nil, isAuthenticatedArgs{})
	assert.Equal(t, before, atomic.LoadInt64(authCalls), "no login may occur after final logout")
	assert.Nil(t, s.mythicClient.GetCurrentOperation())
}

func TestIsAuthenticatedRevalidatesSession(t *testing.T) {
	var mode int32 // 0=valid, 1=revoked, 2=whoami reports different operation
	var whoamiCalls int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req := decodeGQLRequest(t, r)
		if !strings.Contains(req.Query, "whoami") {
			t.Errorf("unexpected query: %s", req.Query)
			http.Error(w, "unexpected query", http.StatusBadRequest)
			return
		}
		atomic.AddInt64(&whoamiCalls, 1)
		switch atomic.LoadInt32(&mode) {
		case 0:
			writeGQLData(w, whoamiData(42, "GOAD_LAB", "claude"))
		case 1:
			writeGQLData(w, map[string]interface{}{
				"whoami": map[string]interface{}{
					"status": "error", "error": "token revoked", "user_id": 0, "current_operation_id": 0,
				},
			})
		default:
			writeGQLData(w, whoamiData(99, "DRIFTED", "claude"))
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	s, err := NewServer(&config.Config{
		MythicURL: srv.URL,
		APIToken:  "mtk_secret_value",
		SSL:       false,
	})
	require.NoError(t, err)
	defer s.Close()

	// First call resolves operation 42 via fresh whoami.
	text, _, err := s.handleIsAuthenticated(ctx, nil, isAuthenticatedArgs{})
	require.NoError(t, err)
	assert.Equal(t, "authenticated", text.Content[0].(*mcp.TextContent).Text)
	current := s.mythicClient.GetCurrentOperation()
	require.NotNil(t, current)
	assert.Equal(t, 42, *current)
	require.GreaterOrEqual(t, atomic.LoadInt64(&whoamiCalls), int64(1))

	// Revoked token must report not authenticated and must not leak the token.
	atomic.StoreInt32(&mode, 1)
	whoamiBefore := atomic.LoadInt64(&whoamiCalls)
	text, meta, err := s.handleIsAuthenticated(ctx, nil, isAuthenticatedArgs{})
	require.NoError(t, err)
	assert.Equal(t, "not authenticated", text.Content[0].(*mcp.TextContent).Text)
	assert.Equal(t, false, meta.(map[string]interface{})["authenticated"])
	assert.NotContains(t, text.Content[0].(*mcp.TextContent).Text, "mtk_secret_value")
	assert.Greater(t, atomic.LoadInt64(&whoamiCalls), whoamiBefore, "is_authenticated must freshly query whoami")
	current = s.mythicClient.GetCurrentOperation()
	require.NotNil(t, current)
	assert.Equal(t, 42, *current, "validation failure must not mutate SDK current operation")

	// A different operation reported by whoami still authenticates; there is
	// no server-side expected-operation name lock.
	atomic.StoreInt32(&mode, 2)
	text, meta, err = s.handleIsAuthenticated(ctx, nil, isAuthenticatedArgs{})
	require.NoError(t, err)
	assert.Equal(t, "authenticated", text.Content[0].(*mcp.TextContent).Text)
	assert.Equal(t, true, meta.(map[string]interface{})["authenticated"])
	current = s.mythicClient.GetCurrentOperation()
	require.NotNil(t, current)
	assert.Equal(t, 42, *current, "SDK operation boundary remains stable")

	// Valid token reports authenticated again.
	atomic.StoreInt32(&mode, 0)
	text, _, err = s.handleIsAuthenticated(ctx, nil, isAuthenticatedArgs{})
	require.NoError(t, err)
	assert.Equal(t, "authenticated", text.Content[0].(*mcp.TextContent).Text)
}

func TestServerRejectsZeroOperationIDRows(t *testing.T) {
	s, err := NewServer(&config.Config{
		MythicURL: "https://127.0.0.1:1",
		APIToken:  "mtk_test",
		SSL:       true,
	})
	require.NoError(t, err)
	defer s.Close()
	s.mythicClient.SetCurrentOperation(5)

	err = s.validateReturnedOperation("callback", 7, 0)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "permission denied")
	assert.Contains(t, err.Error(), "no valid operation_id")

	err = s.validateCallbackOperation(&types.Callback{DisplayID: 7, OperationID: 0})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "permission denied")

	// Filtering must never accept missing/zero row operation IDs, and an
	// unresolved current operation yields no rows at all.
	items := []int{0, 5, 6}
	filtered := filterByOperationID(items, 5, func(v int) int { return v })
	assert.Equal(t, []int{5}, filtered)
	assert.Empty(t, filterByOperationID(items, 0, func(v int) int { return v }))
}

func TestRefreshTokenRejectsSDKOperationMismatchAndClearsAuth(t *testing.T) {
	ctx := context.Background()
	var authCalls, refreshCalls int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth":
			atomic.AddInt64(&authCalls, 1)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"access_token":  "jwt-access",
				"refresh_token": "jwt-refresh",
				"user": map[string]interface{}{
					"id": 11, "user_id": 11, "username": "claude",
					"current_operation_id": 42, "current_operation": "GOAD_LAB",
				},
			})
		case "/refresh":
			atomic.AddInt64(&refreshCalls, 1)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"access_token":  "rotated-access",
				"refresh_token": "rotated-refresh",
				"user": map[string]interface{}{
					"user_id": 11, "username": "claude",
					"current_operation_id": 99, "current_operation": "OTHER",
				},
			})
		case "/graphql/":
			req := decodeGQLRequest(t, r)
			if strings.Contains(req.Query, "whoami") {
				writeGQLData(w, whoamiData(42, "GOAD_LAB", "claude"))
				return
			}
			t.Errorf("unexpected query: %s", req.Query)
			http.Error(w, "unexpected query", http.StatusBadRequest)
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
			http.Error(w, "unexpected path", http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	s, err := NewServer(&config.Config{
		MythicURL: srv.URL,
		Username:  "claude",
		Password:  "test-password-fixture",
		SSL:       false,
	})
	require.NoError(t, err)
	defer s.Close()

	_, _, err = s.handleLogin(ctx, nil, loginArgs{Username: "claude", Password: "test-password-fixture"})
	require.NoError(t, err)
	require.Equal(t, 42, s.scopedOperationID())

	_, _, err = s.handleRefreshToken(ctx, nil, refreshTokenArgs{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "permission denied")
	assert.Contains(t, err.Error(), "operation 99")

	assert.Nil(t, s.mythicClient.GetCurrentOperation(), "mismatched refresh must clear SDK operation state")
	cfg := s.mythicClient.GetConfig()
	assert.Empty(t, cfg.Username, "mismatched refresh must clear username")
	assert.Empty(t, cfg.Password, "mismatched refresh must clear password")
	assert.Empty(t, cfg.AccessToken, "mismatched refresh must clear access token")
	assert.Empty(t, cfg.RefreshToken, "mismatched refresh must clear refresh token")
	assert.False(t, s.mythicClient.IsAuthenticated())

	// Guarded calls and further refresh attempts must not silently re-login.
	_, err = s.requireOperationID(ctx, 0)
	require.Error(t, err)
	_, _, err = s.handleRefreshToken(ctx, nil, refreshTokenArgs{})
	require.Error(t, err)
	assert.Equal(t, int64(1), atomic.LoadInt64(&authCalls), "must not silently re-authenticate")
	assert.Equal(t, int64(1), atomic.LoadInt64(&refreshCalls), "blocked refresh must not call /refresh again")
}

func TestRefreshTokenDoesNotRevalidateWhoamiDrift(t *testing.T) {
	ctx := context.Background()
	var whoamiCalls int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"access_token":  "jwt-access",
				"refresh_token": "jwt-refresh",
				"user": map[string]interface{}{
					"id": 11, "user_id": 11, "username": "claude",
					"current_operation_id": 42, "current_operation": "GOAD_LAB",
				},
			})
		case "/refresh":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"access_token":  "rotated-access",
				"refresh_token": "rotated-refresh",
				"user": map[string]interface{}{
					"user_id": 11, "username": "claude",
					"current_operation_id": 42, "current_operation": "GOAD_LAB",
				},
			})
		case "/graphql/":
			req := decodeGQLRequest(t, r)
			if !strings.Contains(req.Query, "whoami") {
				t.Errorf("unexpected query: %s", req.Query)
				http.Error(w, "unexpected query", http.StatusBadRequest)
				return
			}
			atomic.AddInt64(&whoamiCalls, 1)
			writeGQLData(w, whoamiData(99, "OTHER", "claude"))
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
			http.Error(w, "unexpected path", http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	s, err := NewServer(&config.Config{
		MythicURL: srv.URL,
		Username:  "claude",
		Password:  "test-password-fixture",
		SSL:       false,
	})
	require.NoError(t, err)
	defer s.Close()

	_, _, err = s.handleLogin(ctx, nil, loginArgs{Username: "claude", Password: "test-password-fixture"})
	require.NoError(t, err)
	whoamiBefore := atomic.LoadInt64(&whoamiCalls)

	_, meta, err := s.handleRefreshToken(ctx, nil, refreshTokenArgs{})
	require.NoError(t, err)
	assert.Equal(t, true, meta.(map[string]interface{})["success"])
	assert.Equal(t, whoamiBefore, atomic.LoadInt64(&whoamiCalls), "refresh must not revalidate whoami/operation drift")
	assert.Equal(t, 42, s.scopedOperationID())
	assert.Equal(t, "rotated-access", s.mythicClient.GetConfig().AccessToken)
	assert.True(t, s.mythicClient.IsAuthenticated())
}

func TestRefreshTokenSucceedsWhenOperationMatches(t *testing.T) {
	ctx := context.Background()
	var whoamiCalls int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"access_token":  "jwt-access",
				"refresh_token": "jwt-refresh",
				"user": map[string]interface{}{
					"id": 11, "user_id": 11, "username": "claude",
					"current_operation_id": 42, "current_operation": "GOAD_LAB",
				},
			})
		case "/refresh":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"access_token":  "rotated-access",
				"refresh_token": "rotated-refresh",
				"user": map[string]interface{}{
					"user_id": 11, "username": "claude",
					"current_operation_id": 42, "current_operation": "GOAD_LAB",
				},
			})
		case "/graphql/":
			req := decodeGQLRequest(t, r)
			if !strings.Contains(req.Query, "whoami") {
				t.Errorf("unexpected query: %s", req.Query)
				http.Error(w, "unexpected query", http.StatusBadRequest)
				return
			}
			atomic.AddInt64(&whoamiCalls, 1)
			writeGQLData(w, whoamiData(42, "GOAD_LAB", "claude"))
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
			http.Error(w, "unexpected path", http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	s, err := NewServer(&config.Config{
		MythicURL: srv.URL,
		Username:  "claude",
		Password:  "test-password-fixture",
		SSL:       false,
	})
	require.NoError(t, err)
	defer s.Close()

	_, _, err = s.handleLogin(ctx, nil, loginArgs{Username: "claude", Password: "test-password-fixture"})
	require.NoError(t, err)
	beforeWhoami := atomic.LoadInt64(&whoamiCalls)

	_, meta, err := s.handleRefreshToken(ctx, nil, refreshTokenArgs{})
	require.NoError(t, err)
	assert.Equal(t, true, meta.(map[string]interface{})["success"])
	assert.Equal(t, beforeWhoami, atomic.LoadInt64(&whoamiCalls), "refresh must not revalidate whoami")
	assert.Equal(t, 42, s.scopedOperationID())
	cfg := s.mythicClient.GetConfig()
	assert.Equal(t, "rotated-access", cfg.AccessToken)
	assert.Equal(t, "rotated-refresh", cfg.RefreshToken)
	assert.True(t, s.mythicClient.IsAuthenticated())
}

func TestConcurrentRefreshLogoutAuthRace(t *testing.T) {
	ctx := context.Background()
	var authCalls, refreshCalls int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth":
			atomic.AddInt64(&authCalls, 1)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"access_token":  "jwt-access",
				"refresh_token": "jwt-refresh",
				"user": map[string]interface{}{
					"id": 11, "user_id": 11, "username": "claude",
					"current_operation_id": 42, "current_operation": "GOAD_LAB",
				},
			})
		case "/refresh":
			atomic.AddInt64(&refreshCalls, 1)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"access_token":  "rotated-access",
				"refresh_token": "rotated-refresh",
				"user": map[string]interface{}{
					"user_id": 11, "username": "claude",
					"current_operation_id": 42, "current_operation": "GOAD_LAB",
				},
			})
		case "/graphql/":
			req := decodeGQLRequest(t, r)
			if strings.Contains(req.Query, "whoami") {
				writeGQLData(w, whoamiData(42, "GOAD_LAB", "claude"))
				return
			}
			t.Errorf("unexpected query: %s", req.Query)
			http.Error(w, "unexpected query", http.StatusBadRequest)
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
			http.Error(w, "unexpected path", http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	s, err := NewServer(&config.Config{
		MythicURL: srv.URL,
		Username:  "claude",
		Password:  "test-password-fixture",
		SSL:       false,
	})
	require.NoError(t, err)
	defer s.Close()
	_, _, err = s.handleLogin(ctx, nil, loginArgs{Username: "claude", Password: "test-password-fixture"})
	require.NoError(t, err)

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 15; j++ {
				_, _ = s.requireOperationID(ctx, 0)
				_, _ = s.fetchCurrentUser(ctx)
				_, _, _ = s.handleIsAuthenticated(ctx, nil, isAuthenticatedArgs{})
				_, _, _ = s.handleRefreshToken(ctx, nil, refreshTokenArgs{})
			}
		}()
	}
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 8; j++ {
				_, _, _ = s.handleLogout(ctx, nil, logoutArgs{})
				_, _, _ = s.handleLogin(ctx, nil, loginArgs{Username: "claude", Password: "test-password-fixture"})
			}
		}()
	}
	wg.Wait()

	_, _, err = s.handleLogout(ctx, nil, logoutArgs{})
	require.NoError(t, err)
	before := atomic.LoadInt64(&authCalls)

	assert.Nil(t, s.mythicClient.GetCurrentOperation())
	assert.False(t, s.mythicClient.IsAuthenticated())
	cfg := s.mythicClient.GetConfig()
	assert.Empty(t, cfg.Username)
	assert.Empty(t, cfg.Password)
	assert.Empty(t, cfg.AccessToken)
	assert.Empty(t, cfg.RefreshToken)

	_, err = s.requireOperationID(ctx, 0)
	require.Error(t, err)
	_, _, _ = s.handleRefreshToken(ctx, nil, refreshTokenArgs{})
	assert.Equal(t, before, atomic.LoadInt64(&authCalls), "no login may occur after final logout")
	assert.GreaterOrEqual(t, atomic.LoadInt64(&refreshCalls), int64(0))
}
