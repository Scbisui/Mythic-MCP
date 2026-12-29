package mythic

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
)

// v4EmptyCollectionHandler replies to every GraphQL query with empty lists for
// all operation-owned tables and records each request so tests can assert the
// operation scoping filter/variable on every emitted query.
func v4EmptyCollectionHandler(t *testing.T, requests *[]v4GQLRequest) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		if strings.Contains(req.Query, "whoami") {
			t.Fatalf("client already pinned an operation; must not call whoami: %s", req.Query)
		}
		*requests = append(*requests, req)
		empty := []interface{}{}
		fields := []string{
			"payloadc2profiles", "attackcommand", "payloadonhost", "payloadcommand",
			"callbacktoken", "taskartifact", "mythictree", "credential", "apitokens",
			"screenshot", "attacktask", "filemeta", "payload", "tagtype", "callback",
			"response", "keylog", "c2profile", "task", "tag",
		}
		for _, field := range fields {
			if v4QueryHasRootField(req.Query, field) {
				v4WriteData(w, map[string]interface{}{field: empty})
				return
			}
		}
		v4WriteData(w, map[string]interface{}{})
	}
}

// v4QueryHasRootField reports whether query contains field followed by "(" or
// ":" as a standalone identifier (not as a suffix such as is_screenshot:).
func v4QueryHasRootField(query, field string) bool {
	for offset := 0; ; {
		idx := strings.Index(query[offset:], field)
		if idx < 0 {
			return false
		}
		idx += offset
		beforeOK := idx == 0 || !(isIdentChar(query[idx-1]))
		after := idx + len(field)
		afterOK := after < len(query) && (query[after] == '(' || query[after] == ':')
		if beforeOK && afterOK {
			return true
		}
		offset = idx + len(field)
	}
}

func isIdentChar(b byte) bool {
	return b == '_' || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

func TestOperationScopedQueriesCarryOperationID(t *testing.T) {
	ctx := context.Background()
	var requests []v4GQLRequest
	client := v4NewClient(t, v4EmptyCollectionHandler(t, &requests))
	client.SetCurrentOperation(1)

	checks := []struct {
		name string
		call func() error
	}{
		{"GetAllCallbacks", func() error { _, err := client.GetAllCallbacks(ctx); return err }},
		{"GetAllActiveCallbacks", func() error { _, err := client.GetAllActiveCallbacks(ctx); return err }},
		{"GetKeylogs", func() error { _, err := client.GetKeylogs(ctx); return err }},
		{"GetProcesses", func() error { _, err := client.GetProcesses(ctx); return err }},
		{"GetCredentials", func() error { _, err := client.GetCredentials(ctx); return err }},
		{"GetPayloads", func() error { _, err := client.GetPayloads(ctx); return err }},
		{"GetFiles", func() error { _, err := client.GetFiles(ctx, 10); return err }},
		{"GetTagTypes", func() error { _, err := client.GetTagTypes(ctx); return err }},
		{"GetAPITokens", func() error { _, err := client.GetAPITokens(ctx); return err }},
		{"GetTasksByDisplayIDs", func() error { _, err := client.GetTasksByDisplayIDs(ctx, []int{1}); return err }},
		{"GetLatestResponses", func() error { _, err := client.GetLatestResponses(ctx, 0, 10); return err }},
		{"GetKeylogsByOperation", func() error { _, err := client.GetKeylogsByOperation(ctx, 1); return err }},
		{"GetProcessesByOperation", func() error { _, err := client.GetProcessesByOperation(ctx, 1); return err }},
		{"GetCredentialsByOperation", func() error { _, err := client.GetCredentialsByOperation(ctx, 1); return err }},
		{"GetTagTypesByOperation", func() error { _, err := client.GetTagTypesByOperation(ctx, 1); return err }},
		{"GetTagsByOperation", func() error { _, err := client.GetTagsByOperation(ctx, 1); return err }},
		{"GetArtifactsByOperation", func() error { _, err := client.GetArtifactsByOperation(ctx, 1); return err }},
		{"GetPayloadOnHost", func() error { _, err := client.GetPayloadOnHost(ctx, 1); return err }},
		{"GetHosts", func() error { _, err := client.GetHosts(ctx, 1); return err }},
		{"GetAttacksByOperation", func() error { _, err := client.GetAttacksByOperation(ctx, 1); return err }},

		// Single-resource lookups return not-found when the handler yields no
		// row, but the emitted query must still be operation-scoped.
		{"GetTask", func() error { _, err := client.GetTask(ctx, 1); return expectNotFound(err) }},
		{"GetResponseByID", func() error { _, err := client.GetResponseByID(ctx, 1); return expectNotFound(err) }},
		{"GetCredentialByID", func() error { _, err := client.GetCredentialByID(ctx, 1); return expectNotFound(err) }},
		{"GetArtifactByID", func() error { _, err := client.GetArtifactByID(ctx, 1); return expectNotFound(err) }},
		{"GetFileByID", func() error { _, err := client.GetFileByID(ctx, "file-uuid"); return expectNotFound(err) }},
		{"GetPayloadByUUID", func() error { _, err := client.GetPayloadByUUID(ctx, "payload-uuid"); return expectNotFound(err) }},
		{"GetCallbackByID", func() error { _, err := client.GetCallbackByID(ctx, 1); return expectNotFound(err) }},
		{"GetTagByID", func() error { _, err := client.GetTagByID(ctx, 1); return expectNotFound(err) }},
		{"GetTagTypeByID", func() error { _, err := client.GetTagTypeByID(ctx, 1); return expectNotFound(err) }},
		{"GetScreenshotByID", func() error { _, err := client.GetScreenshotByID(ctx, 1); return expectNotFound(err) }},
	}

	for _, tc := range checks {
		before := len(requests)
		if err := tc.call(); err != nil {
			t.Errorf("%s: unexpected error %v", tc.name, err)
		}
		if len(requests) <= before {
			t.Errorf("%s: emitted no GraphQL request", tc.name)
		}
	}
	for _, req := range requests {
		if !strings.Contains(req.Query, "operation_id") {
			t.Errorf("query missing operation_id filter: %s", req.Query)
		}
		if req.Variables["operation_id"] != float64(1) {
			t.Errorf("operation_id variable = %#v in query %s", req.Variables["operation_id"], req.Query)
		}
	}
}

func expectNotFound(err error) error {
	if err == nil || errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

func TestOperationScopedNestedQueriesRejectOrFilter(t *testing.T) {
	ctx := context.Background()
	var requests []v4GQLRequest
	client := v4NewClient(t, v4EmptyCollectionHandler(t, &requests))
	client.SetCurrentOperation(1)

	// These paths first verify the referenced callback/task/tag source. With
	// no matching row in the current operation they must stop with not-found
	// rather than issuing an unscoped dependent query.
	nested := []struct {
		name string
		call func() error
	}{
		{"GetLoadedCommands", func() error { _, err := client.GetLoadedCommands(ctx, 1); return err }},
		{"GetCallbackTokensByCallback", func() error { _, err := client.GetCallbackTokensByCallback(ctx, 1); return err }},
		{"GetScreenshots", func() error { _, err := client.GetScreenshots(ctx, 1, 10); return err }},
		{"GetTasksForCallback", func() error { _, err := client.GetTasksForCallback(ctx, 1, 10); return err }},
		{"GetTaskOutput", func() error { _, err := client.GetTaskOutput(ctx, 1); return err }},
		{"GetProcessesByCallback", func() error { _, err := client.GetProcessesByCallback(ctx, 1); return err }},
		{"GetKeylogsByCallback", func() error { _, err := client.GetKeylogsByCallback(ctx, 1); return err }},
		{"GetTags", func() error { _, err := client.GetTags(ctx, "task", 1); return err }},
		{"GetResponsesByTask", func() error { _, err := client.GetResponsesByTask(ctx, 1); return err }},
	}
	for _, tc := range nested {
		before := len(requests)
		err := tc.call()
		if !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: error = %v; want ErrNotFound for missing/cross-operation target", tc.name, err)
		}
		if len(requests) <= before {
			t.Errorf("%s: emitted no GraphQL request", tc.name)
		}
	}
	for _, req := range requests {
		if !strings.Contains(req.Query, "operation_id") || req.Variables["operation_id"] != float64(1) {
			t.Errorf("nested query not operation-scoped: %s vars=%v", req.Query, req.Variables)
		}
	}
}

func TestUnresolvedOperationFailsClosed(t *testing.T) {
	ctx := context.Background()
	var graphRequests int
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		if strings.Contains(req.Query, "whoami") {
			v4WriteData(w, map[string]interface{}{
				"whoami": map[string]interface{}{
					"status": "success", "error": nil, "user_id": 1, "username": "alice",
					"admin": false, "active": true, "current_operation_id": nil,
					"current_operation": nil, "auth_method": "api", "scopes": []string{},
				},
			})
			return
		}
		graphRequests++
		// Even if the server were to return rows, the SDK must not have issued
		// this unscoped query at all.
		v4WriteData(w, map[string]interface{}{
			"callback": []interface{}{map[string]interface{}{"id": 1, "display_id": 1, "operation_id": 1}},
		})
	})

	checks := []struct {
		name string
		call func() error
	}{
		{"GetAllCallbacks", func() error { _, err := client.GetAllCallbacks(ctx); return err }},
		{"GetKeylogs", func() error { _, err := client.GetKeylogs(ctx); return err }},
		{"GetProcesses", func() error { _, err := client.GetProcesses(ctx); return err }},
		{"GetCredentials", func() error { _, err := client.GetCredentials(ctx); return err }},
		{"GetPayloads", func() error { _, err := client.GetPayloads(ctx); return err }},
		{"GetFiles", func() error { _, err := client.GetFiles(ctx, 10); return err }},
		{"GetAPITokens", func() error { _, err := client.GetAPITokens(ctx); return err }},
		{"GetTask", func() error { _, err := client.GetTask(ctx, 1); return err }},
		{"GetResponseByID", func() error { _, err := client.GetResponseByID(ctx, 1); return err }},
		{"GetHosts", func() error { _, err := client.GetHosts(ctx, 1); return err }},
	}
	for _, tc := range checks {
		err := tc.call()
		if !errors.Is(err, ErrNoCurrentOperation) {
			t.Errorf("%s: error = %v; want ErrNoCurrentOperation", tc.name, err)
		}
	}
	if graphRequests != 0 {
		t.Fatalf("unresolved operation caused %d unscoped GraphQL requests", graphRequests)
	}
	if _, err := client.CurrentOperationID(ctx); !errors.Is(err, ErrNoCurrentOperation) {
		t.Fatalf("CurrentOperationID error = %v; want ErrNoCurrentOperation", err)
	}
	if _, err := client.RequireOperationID(ctx, 1); !errors.Is(err, ErrNoCurrentOperation) {
		t.Fatalf("RequireOperationID error = %v; want ErrNoCurrentOperation", err)
	}
}

func TestExplicitOperationIDMismatchRejected(t *testing.T) {
	ctx := context.Background()
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		t.Fatalf("cross-operation request must be rejected before querying: %s", req.Query)
	})
	client.SetCurrentOperation(1)

	if got, err := client.RequireOperationID(ctx, 0); err != nil || got != 1 {
		t.Fatalf("RequireOperationID(0) = %d, %v; want 1, nil", got, err)
	}
	if got, err := client.RequireOperationID(ctx, 1); err != nil || got != 1 {
		t.Fatalf("RequireOperationID(1) = %d, %v; want 1, nil", got, err)
	}
	if _, err := client.RequireOperationID(ctx, 2); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("RequireOperationID(2) error = %v; want ErrPermissionDenied", err)
	}

	checks := []struct {
		name string
		err  error
	}{
		{"GetKeylogsByOperation", func() error { _, err := client.GetKeylogsByOperation(ctx, 2); return err }()},
		{"GetProcessesByOperation", func() error { _, err := client.GetProcessesByOperation(ctx, 2); return err }()},
		{"GetCredentialsByOperation", func() error { _, err := client.GetCredentialsByOperation(ctx, 2); return err }()},
		{"GetTagTypesByOperation", func() error { _, err := client.GetTagTypesByOperation(ctx, 2); return err }()},
		{"GetTagsByOperation", func() error { _, err := client.GetTagsByOperation(ctx, 2); return err }()},
		{"GetArtifactsByOperation", func() error { _, err := client.GetArtifactsByOperation(ctx, 2); return err }()},
		{"GetPayloadOnHost", func() error { _, err := client.GetPayloadOnHost(ctx, 2); return err }()},
		{"GetHosts", func() error { _, err := client.GetHosts(ctx, 2); return err }()},
		{"GetLatestResponses", func() error { _, err := client.GetLatestResponses(ctx, 2, 10); return err }()},
		{"GetAttacksByOperation", func() error { _, err := client.GetAttacksByOperation(ctx, 2); return err }()},
		{"GetAlerts", func() error { _, err := client.GetAlerts(ctx, 2, nil); return err }()},
		{"GetAlertStatistics", func() error { _, err := client.GetAlertStatistics(ctx, 2); return err }()},
		{"GetBrowserScriptsByOperation", func() error { _, err := client.GetBrowserScriptsByOperation(ctx, 2); return err }()},
		{"SubscribeToAlerts", func() error { _, err := client.SubscribeToAlerts(ctx, 2, nil); return err }()},
		{"SearchResponses", func() error {
			op := 2
			_, err := client.SearchResponses(ctx, &types.ResponseSearchRequest{OperationID: &op})
			return err
		}()},
	}
	for _, tc := range checks {
		if !errors.Is(tc.err, ErrPermissionDenied) {
			t.Errorf("%s: error = %v; want ErrPermissionDenied", tc.name, tc.err)
		}
	}
}

func TestCrossOperationRowOwnershipRejected(t *testing.T) {
	ctx := context.Background()
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		row := map[string]interface{}{"id": 5, "operation_id": 999}
		switch {
		case strings.Contains(req.Query, "callback("):
			row["display_id"] = 5
			row["host"] = "h"
			v4WriteData(w, map[string]interface{}{"callback": []interface{}{row}})
		case strings.Contains(req.Query, "task("):
			row["display_id"] = 5
			row["callback"] = map[string]interface{}{"display_id": 5}
			v4WriteData(w, map[string]interface{}{"task": []interface{}{row}})
		case strings.Contains(req.Query, "credential("):
			v4WriteData(w, map[string]interface{}{"credential": []interface{}{row}})
		case strings.Contains(req.Query, "taskartifact("):
			v4WriteData(w, map[string]interface{}{"taskartifact": []interface{}{row}})
		case strings.Contains(req.Query, "filemeta("):
			row["agent_file_id"] = "uuid"
			v4WriteData(w, map[string]interface{}{"filemeta": []interface{}{row}})
		case strings.Contains(req.Query, "payload("):
			row["uuid"] = "uuid"
			v4WriteData(w, map[string]interface{}{"payload": []interface{}{row}})
		case strings.Contains(req.Query, "tagtype("):
			v4WriteData(w, map[string]interface{}{"tagtype": []interface{}{row}})
		case strings.Contains(req.Query, "tag("):
			v4WriteData(w, map[string]interface{}{"tag": []interface{}{row}})
		case strings.Contains(req.Query, "response("):
			row["task_id"] = 1
			v4WriteData(w, map[string]interface{}{"response": []interface{}{row}})
		case strings.Contains(req.Query, "screenshot("):
			row["agent_file_id"] = "uuid"
			v4WriteData(w, map[string]interface{}{"screenshot": []interface{}{row}})
		default:
			t.Fatalf("unexpected query: %s", req.Query)
		}
	})
	client.SetCurrentOperation(1)

	checks := []struct {
		name string
		call func() error
	}{
		{"GetCallbackByID", func() error { _, err := client.GetCallbackByID(ctx, 5); return err }},
		{"GetTask", func() error { _, err := client.GetTask(ctx, 5); return err }},
		{"GetCredentialByID", func() error { _, err := client.GetCredentialByID(ctx, 5); return err }},
		{"GetArtifactByID", func() error { _, err := client.GetArtifactByID(ctx, 5); return err }},
		{"GetFileByID", func() error { _, err := client.GetFileByID(ctx, "uuid"); return err }},
		{"GetPayloadByUUID", func() error { _, err := client.GetPayloadByUUID(ctx, "uuid"); return err }},
		{"GetTagTypeByID", func() error { _, err := client.GetTagTypeByID(ctx, 5); return err }},
		{"GetTagByID", func() error { _, err := client.GetTagByID(ctx, 5); return err }},
		{"GetResponseByID", func() error { _, err := client.GetResponseByID(ctx, 5); return err }},
		{"GetScreenshotByID", func() error { _, err := client.GetScreenshotByID(ctx, 5); return err }},
	}
	for _, tc := range checks {
		if err := tc.call(); !errors.Is(err, ErrNotFound) && !errors.Is(err, ErrPermissionDenied) {
			t.Errorf("%s: cross-operation row error = %v; want ErrNotFound/ErrPermissionDenied", tc.name, err)
		}
	}
}

func TestGetMeAndRefreshDoNotRepointPinnedOperation(t *testing.T) {
	ctx := context.Background()
	var whoamiCalls int
	var serverURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/refresh" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"access_token":  "new-access",
				"refresh_token": "new-refresh",
				"user": map[string]interface{}{
					"user_id": 1, "username": "alice", "current_operation_id": 2, "current_operation": "OTHER",
				},
			})
			return
		}
		req := v4DecodeGQL(t, r)
		if !strings.Contains(req.Query, "whoami") {
			t.Fatalf("unexpected query: %s", req.Query)
		}
		whoamiCalls++
		v4WriteData(w, map[string]interface{}{
			"whoami": map[string]interface{}{
				"status": "success", "error": nil, "user_id": 1, "username": "alice",
				"admin": false, "active": true, "current_operation_id": 2,
				"current_operation": "OTHER", "auth_method": "api", "scopes": []string{},
			},
		})
	}))
	serverURL = srv.URL

	client, err := NewClient(&Config{
		ServerURL: serverURL, APIToken: "mtk_test", AccessToken: "token", RefreshToken: "refresh", SSL: false,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer client.Close()
	client.SetCurrentOperation(1)

	me, err := client.GetMe(ctx)
	if err != nil {
		t.Fatalf("GetMe: %v", err)
	}
	if me.CurrentOperation == nil || me.CurrentOperation.ID != 2 {
		t.Fatalf("GetMe reported operation = %+v", me.CurrentOperation)
	}
	if got := client.GetCurrentOperation(); got == nil || *got != 1 {
		t.Fatalf("GetMe repointed pinned operation to %v; want 1", got)
	}
	if err := client.RefreshAccessToken(ctx); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("RefreshAccessToken error = %v; want ErrPermissionDenied for operation mismatch", err)
	}
	cfg := client.GetConfig()
	if cfg.AccessToken != "token" || cfg.RefreshToken != "refresh" {
		t.Fatalf("refresh mismatch mutated tokens: access=%q refresh=%q", cfg.AccessToken, cfg.RefreshToken)
	}
	if got := client.GetCurrentOperation(); got == nil || *got != 1 {
		t.Fatalf("RefreshAccessToken repointed pinned operation to %v; want 1", got)
	}
	if whoamiCalls != 1 {
		t.Fatalf("whoami calls = %d; want 1", whoamiCalls)
	}
}

func TestRefreshAccessTokenRequiresMatchingPinnedOperation(t *testing.T) {
	cases := []struct {
		name string
		user map[string]interface{}
	}{
		{
			name: "different operation",
			user: map[string]interface{}{
				"user_id": 1, "username": "alice", "current_operation_id": 2, "current_operation": "OTHER",
			},
		},
		{
			name: "zero operation",
			user: map[string]interface{}{
				"user_id": 1, "username": "alice", "current_operation_id": 0, "current_operation": "",
			},
		},
		{
			name: "missing operation",
			user: map[string]interface{}{
				"user_id": 1, "username": "alice",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/refresh" {
					t.Fatalf("unexpected path %s", r.URL.Path)
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"access_token":  "new-access",
					"refresh_token": "new-refresh",
					"user":          tc.user,
				})
			}))
			defer srv.Close()

			client, err := NewClient(&Config{
				ServerURL: srv.URL, APIToken: "mtk_test", AccessToken: "token", RefreshToken: "refresh", SSL: false,
			})
			if err != nil {
				t.Fatalf("NewClient: %v", err)
			}
			defer client.Close()
			client.SetCurrentOperation(1)

			err = client.RefreshAccessToken(context.Background())
			if !errors.Is(err, ErrPermissionDenied) {
				t.Fatalf("RefreshAccessToken error = %v; want ErrPermissionDenied", err)
			}
			cfg := client.GetConfig()
			if cfg.AccessToken != "token" || cfg.RefreshToken != "refresh" {
				t.Fatalf("rejected refresh installed tokens: access=%q refresh=%q", cfg.AccessToken, cfg.RefreshToken)
			}
			if got := client.GetCurrentOperation(); got == nil || *got != 1 {
				t.Fatalf("current operation = %v; want pinned 1", got)
			}
			if !client.IsAuthenticated() {
				t.Fatal("client must remain authenticated with old tokens")
			}
		})
	}
}

func TestRefreshAccessTokenInstallsMatchingOperation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/refresh" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"access_token":  "new-access",
			"refresh_token": "new-refresh",
			"user": map[string]interface{}{
				"user_id": 1, "username": "alice", "current_operation_id": 1, "current_operation": "OP",
			},
		})
	}))
	defer srv.Close()

	client, err := NewClient(&Config{
		ServerURL: srv.URL, APIToken: "mtk_test", AccessToken: "token", RefreshToken: "refresh", SSL: false,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer client.Close()
	client.SetCurrentOperation(1)

	if err := client.RefreshAccessToken(context.Background()); err != nil {
		t.Fatalf("RefreshAccessToken: %v", err)
	}
	cfg := client.GetConfig()
	if cfg.AccessToken != "new-access" || cfg.RefreshToken != "new-refresh" {
		t.Fatalf("refresh did not install tokens: access=%q refresh=%q", cfg.AccessToken, cfg.RefreshToken)
	}
	if got := client.GetCurrentOperation(); got == nil || *got != 1 {
		t.Fatalf("current operation = %v; want 1", got)
	}
}

func TestGetMeObservedOperationNotOverwrittenByConcurrentUpdate(t *testing.T) {
	ctx := context.Background()
	current := 7
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v4DecodeGQL(t, r)
		v4WriteData(w, map[string]interface{}{
			"whoami": map[string]interface{}{
				"status": "success", "error": nil, "user_id": 1, "username": "alice",
				"admin": false, "active": true, "current_operation_id": current,
				"current_operation": "OP", "auth_method": "api", "scopes": []string{},
			},
		})
	}))
	client, err := NewClient(&Config{ServerURL: srv.URL, APIToken: "mtk_test", SSL: false})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer client.Close()

	if _, err := client.GetMe(ctx); err != nil {
		t.Fatalf("GetMe: %v", err)
	}
	if got := client.GetCurrentOperation(); got == nil || *got != 7 {
		t.Fatalf("observed operation = %v; want 7", got)
	}
	current = 8
	if _, err := client.GetMe(ctx); err != nil {
		t.Fatalf("second GetMe: %v", err)
	}
	if got := client.GetCurrentOperation(); got == nil || *got != 7 {
		t.Fatalf("second GetMe overwrote observed operation to %v; want 7", got)
	}
}

func TestDeleteAndCreateAPITokenEnforceOperationOwnership(t *testing.T) {
	ctx := context.Background()
	var deleteMutationSent bool
	var createMutationSent bool
	var tokenOp int
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		switch {
		case strings.Contains(req.Query, "query DeleteAPITokenOwnership"), strings.Contains(req.Query, "apitokens(where: {id: {_eq: $token_id}, operation_id: {_eq: $operation_id}}"):
			v4WriteData(w, map[string]interface{}{
				"apitokens": []interface{}{map[string]interface{}{"id": 9, "operation_id": tokenOp}},
			})
		case strings.Contains(req.Query, "deleteAPIToken"):
			deleteMutationSent = true
			if req.Variables["token_id"] != float64(9) {
				t.Fatalf("delete variables = %+v", req.Variables)
			}
			v4WriteData(w, map[string]interface{}{
				"deleteAPIToken": map[string]interface{}{"status": "success", "error": nil},
			})
		case strings.Contains(req.Query, "createAPIToken"):
			createMutationSent = true
			v4WriteData(w, map[string]interface{}{
				"createAPIToken": map[string]interface{}{
					"status": "success", "error": nil, "id": 9, "token_value": "mtk_secret",
					"name": "test", "operation_id": 1, "operator_id": 1, "token_type": "api", "scopes": []string{"task.read"},
				},
			})
		default:
			t.Fatalf("unexpected query: %s", req.Query)
		}
	})
	client.SetCurrentOperation(1)

	// Cross-operation ownership row is rejected and no delete mutation is sent.
	tokenOp = 2
	if err := client.DeleteAPIToken(ctx, 9); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("DeleteAPIToken cross-op error = %v; want ErrPermissionDenied", err)
	}
	if deleteMutationSent {
		t.Fatal("DeleteAPIToken sent mutation for cross-operation token")
	}

	// Same-operation token is deleted.
	tokenOp = 1
	if err := client.DeleteAPIToken(ctx, 9); err != nil {
		t.Fatalf("DeleteAPIToken: %v", err)
	}
	if !deleteMutationSent {
		t.Fatal("DeleteAPIToken did not send mutation for owned token")
	}

	// Explicit operation mismatch is rejected before mutation.
	if _, err := client.CreateAPITokenWithOptions(ctx, &CreateAPITokenOptions{OperationID: 2, Name: "test", Scopes: []string{"task.read"}}); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("CreateAPITokenWithOptions cross-op error = %v; want ErrPermissionDenied", err)
	}
	if createMutationSent {
		t.Fatal("CreateAPITokenWithOptions sent mutation for mismatched operation")
	}

	created, err := client.CreateAPITokenWithOptions(ctx, &CreateAPITokenOptions{OperationID: 0, Name: "test", Scopes: []string{"task.read"}})
	if err != nil {
		t.Fatalf("CreateAPITokenWithOptions: %v", err)
	}
	if created.OperationID != 1 || !createMutationSent {
		t.Fatalf("created token = %+v mutationSent=%v", created, createMutationSent)
	}
}

func TestDownloadFileRejectsCrossOperationBeforeDirectDownload(t *testing.T) {
	ctx := context.Background()
	var directHits int
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/direct/download/") {
			directHits++
			_, _ = w.Write([]byte("should-not-download"))
			return
		}
		req := v4DecodeGQL(t, r)
		if !strings.Contains(req.Query, "filemeta(where:") || req.Variables["operation_id"] != float64(1) {
			t.Fatalf("unexpected query: %s vars=%+v", req.Query, req.Variables)
		}
		// Simulate a server bug returning another operation's row despite the filter.
		v4WriteData(w, map[string]interface{}{
			"filemeta": []interface{}{map[string]interface{}{"id": 1, "agent_file_id": "file-uuid", "operation_id": 2}},
		})
	})
	client.SetCurrentOperation(1)

	if _, err := client.DownloadFile(ctx, "file-uuid"); !errors.Is(err, ErrNotFound) && !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("DownloadFile error = %v; want ownership rejection", err)
	}
	if directHits != 0 {
		t.Fatalf("DownloadFile reached /direct/download %d times for cross-operation file", directHits)
	}
}

func TestIssueTaskRejectsCrossOperationCallbackBeforeWebhook(t *testing.T) {
	ctx := context.Background()
	var webhookHits int
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/create_task_webhook" {
			webhookHits++
			return
		}
		req := v4DecodeGQL(t, r)
		if !strings.Contains(req.Query, "callback(where:") || req.Variables["operation_id"] != float64(1) {
			t.Fatalf("unexpected query: %s vars=%+v", req.Query, req.Variables)
		}
		// Return only another operation's callback; verifyCallbackDisplayIDs must
		// reject because requested display_id is missing from the scoped set.
		v4WriteData(w, map[string]interface{}{
			"callback": []interface{}{map[string]interface{}{"display_id": 99, "operation_id": 2}},
		})
	})
	client.SetCurrentOperation(1)

	cb := 7
	if _, err := client.IssueTask(ctx, &TaskRequest{CallbackID: &cb, Command: "whoami"}); !errors.Is(err, ErrNotFound) && !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("IssueTask cross-operation callback error = %v; want ownership rejection", err)
	}
	if webhookHits != 0 {
		t.Fatalf("IssueTask reached create_task_webhook %d times for cross-operation callback", webhookHits)
	}
}

func TestResolveC2PayloadScopeAndOwnership(t *testing.T) {
	ctx := context.Background()
	payloadUUID := "11111111-1111-1111-1111-111111111111"
	var requests []v4GQLRequest
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		requests = append(requests, req)
		switch {
		case strings.Contains(req.Query, "c2profile(where: {name:"):
			if req.Variables["operation_id"] != float64(1) {
				t.Fatalf("c2 profile resolve operation_id = %+v", req.Variables)
			}
			v4WriteData(w, map[string]interface{}{
				"c2profile": []interface{}{map[string]interface{}{
					"name": "http",
					"payloadc2profiles": []interface{}{map[string]interface{}{
						"payload": map[string]interface{}{"uuid": payloadUUID, "operation_id": 1},
					}},
				}},
			})
		case strings.Contains(req.Query, "c2GetIOC"):
			v4WriteData(w, map[string]interface{}{
				"c2GetIOC": map[string]interface{}{"status": "success", "error": nil, "output": "ioc"},
			})
		default:
			t.Fatalf("unexpected query: %s", req.Query)
		}
	})
	client.SetCurrentOperation(1)

	if _, err := client.C2GetIOC(ctx, "http"); err != nil {
		t.Fatalf("C2GetIOC: %v", err)
	}
	if len(requests) == 0 || !strings.Contains(requests[0].Query, "operation_id") {
		t.Fatalf("C2 profile resolve query not operation-scoped: %+v", requests)
	}

	// A UUID payload from another operation is rejected before calling the action.
	var actionRequests []v4GQLRequest
	client2 := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		actionRequests = append(actionRequests, req)
		if strings.Contains(req.Query, "payload(where:") {
			if req.Variables["operation_id"] != float64(1) {
				t.Fatalf("payload verify operation_id = %+v", req.Variables)
			}
			v4WriteData(w, map[string]interface{}{
				"payload": []interface{}{map[string]interface{}{"uuid": payloadUUID, "operation_id": 2}},
			})
			return
		}
		t.Fatalf("cross-operation payload must not reach action: %s", req.Query)
	})
	client2.SetCurrentOperation(1)
	if _, err := client2.C2SampleMessage(ctx, payloadUUID); !errors.Is(err, ErrPermissionDenied) && !errors.Is(err, ErrNotFound) {
		t.Fatalf("C2SampleMessage cross-op payload error = %v", err)
	}
	if len(actionRequests) != 1 {
		t.Fatalf("action requests = %+v", actionRequests)
	}
}

func TestGetMeWhoamiOnlyNoOperationQueryLeak(t *testing.T) {
	// Ensure an API-token client with a whoami operation uses that operation for
	// subsequent queries without calling whoami again.
	ctx := context.Background()
	var whoami, scoped int
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		if strings.Contains(req.Query, "whoami") {
			whoami++
			v4WriteData(w, map[string]interface{}{
				"whoami": map[string]interface{}{
					"status": "success", "error": nil, "user_id": 1, "username": "alice",
					"admin": false, "active": true, "current_operation_id": 9,
					"current_operation": "OPS", "auth_method": "api", "scopes": []string{},
				},
			})
			return
		}
		scoped++
		if req.Variables["operation_id"] != float64(9) {
			t.Fatalf("operation_id = %+v; want 9", req.Variables)
		}
		v4WriteData(w, map[string]interface{}{"keylog": []interface{}{}})
	})
	if _, err := client.GetKeylogs(ctx); err != nil {
		t.Fatalf("GetKeylogs: %v", err)
	}
	if _, err := client.GetKeylogs(ctx); err != nil {
		t.Fatalf("second GetKeylogs: %v", err)
	}
	if whoami != 1 || scoped != 2 {
		t.Fatalf("whoami=%d scoped=%d; want 1, 2", whoami, scoped)
	}
}
