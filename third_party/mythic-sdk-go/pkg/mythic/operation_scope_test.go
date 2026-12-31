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

// v4RootField returns the root field name of a GraphQL operation document.
func v4RootField(query string) string {
	idx := strings.IndexByte(query, '{')
	if idx < 0 {
		return ""
	}
	i := idx + 1
	for i < len(query) && (query[i] == ' ' || query[i] == '\n' || query[i] == '\t' || query[i] == '\r') {
		i++
	}
	start := i
	for i < len(query) && isIdentChar(query[i]) {
		i++
	}
	return query[start:i]
}

var emptyCollectionRoots = map[string]bool{
	"payloadc2profiles": true, "attackcommand": true, "payloadonhost": true,
	"payloadcommand": true, "callbacktoken": true, "taskartifact": true,
	"mythictree": true, "credential": true, "apitokens": true,
	"screenshot": true, "attacktask": true, "filemeta": true, "payload": true,
	"tagtype": true, "callback": true, "response": true, "keylog": true,
	"c2profile": true, "task": true, "tag": true, "operationalert": true,
	"browserscriptoperation": true, "token": true, "loadedcommands": true,
}

func expectNotFound(err error) error {
	if err == nil || errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

func writeEmptyCollections(w http.ResponseWriter, req v4GQLRequest) {
	field := v4RootField(req.Query)
	if emptyCollectionRoots[field] {
		v4WriteData(w, map[string]interface{}{field: []interface{}{}})
		return
	}
	v4WriteData(w, map[string]interface{}{})
}

func TestResolveOperationForSemantics(t *testing.T) {
	ctx := context.Background()
	var whoamiCalls int
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		if !strings.Contains(req.Query, "whoami") {
			t.Fatalf("unexpected query: %s", req.Query)
		}
		whoamiCalls++
		v4WriteData(w, map[string]interface{}{
			"whoami": map[string]interface{}{
				"status": "success", "error": nil, "user_id": 1, "username": "alice",
				"admin": false, "active": true, "current_operation_id": 9,
				"current_operation": "OPS", "auth_method": "api", "scopes": []string{},
			},
		})
	})

	// Explicit positive operation IDs pass through without touching whoami.
	if got, err := client.resolveOperationFor(ctx, "test", 2); err != nil || got != 2 {
		t.Fatalf("resolveOperationFor(2) = %d, %v; want 2, nil", got, err)
	}
	if whoamiCalls != 0 {
		t.Fatalf("explicit operation triggered %d whoami calls", whoamiCalls)
	}

	// Negative requested IDs are rejected as invalid input.
	if _, err := client.resolveOperationFor(ctx, "test", -1); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("resolveOperationFor(-1) error = %v; want ErrInvalidInput", err)
	}

	// Zero resolves the current operation via whoami, then caches it.
	if got, err := client.resolveOperationFor(ctx, "test", 0); err != nil || got != 9 {
		t.Fatalf("resolveOperationFor(0) = %d, %v; want 9, nil", got, err)
	}
	if whoamiCalls != 1 {
		t.Fatalf("whoami calls = %d; want 1", whoamiCalls)
	}
	if got, err := client.resolveOperationFor(ctx, "test", 0); err != nil || got != 9 {
		t.Fatalf("second resolveOperationFor(0) = %d, %v; want 9, nil", got, err)
	}
	if whoamiCalls != 1 {
		t.Fatalf("cached resolution triggered whoami again; calls = %d", whoamiCalls)
	}
	if got, err := client.CurrentOperationID(ctx); err != nil || got != 9 {
		t.Fatalf("CurrentOperationID = %d, %v; want 9, nil", got, err)
	}

	// SetCurrentOperation(0) clears the cached operation.
	client.SetCurrentOperation(0)
	if got := client.GetCurrentOperation(); got != nil {
		t.Fatalf("GetCurrentOperation after clear = %v; want nil", got)
	}
}

func TestResolveOperationForWithoutServerOperation(t *testing.T) {
	ctx := context.Background()
	var whoamiCalls int
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		if !strings.Contains(req.Query, "whoami") {
			t.Fatalf("unexpected query: %s", req.Query)
		}
		whoamiCalls++
		v4WriteData(w, map[string]interface{}{
			"whoami": map[string]interface{}{
				"status": "success", "error": nil, "user_id": 1, "username": "alice",
				"admin": false, "active": true, "current_operation_id": nil,
				"current_operation": nil, "auth_method": "api", "scopes": []string{},
			},
		})
	})

	// An explicit positive operation still passes through.
	if got, err := client.resolveOperationFor(ctx, "test", 2); err != nil || got != 2 {
		t.Fatalf("resolveOperationFor(2) = %d, %v; want 2, nil", got, err)
	}
	if whoamiCalls != 0 {
		t.Fatalf("explicit operation triggered %d whoami calls", whoamiCalls)
	}

	// Defaulting to the current operation fails when the account has none.
	if _, err := client.resolveOperationFor(ctx, "test", 0); !errors.Is(err, ErrNoCurrentOperation) {
		t.Fatalf("resolveOperationFor(0) error = %v; want ErrNoCurrentOperation", err)
	}
	if _, err := client.CurrentOperationID(ctx); !errors.Is(err, ErrNoCurrentOperation) {
		t.Fatalf("CurrentOperationID error = %v; want ErrNoCurrentOperation", err)
	}
}

func TestExplicitOperationIDPassesThroughWithoutMismatch(t *testing.T) {
	ctx := context.Background()
	var requests []v4GQLRequest
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		if strings.Contains(req.Query, "whoami") {
			t.Fatalf("client already has current operation; must not call whoami: %s", req.Query)
		}
		requests = append(requests, req)
		writeEmptyCollections(w, req)
	})
	client.SetCurrentOperation(1)

	checks := []struct {
		name string
		call func() error
	}{
		{"GetKeylogsByOperation", func() error { _, err := client.GetKeylogsByOperation(ctx, 2); return err }},
		{"GetProcessesByOperation", func() error { _, err := client.GetProcessesByOperation(ctx, 2); return err }},
		{"GetCredentialsByOperation", func() error { _, err := client.GetCredentialsByOperation(ctx, 2); return err }},
		{"GetTagTypesByOperation", func() error { _, err := client.GetTagTypesByOperation(ctx, 2); return err }},
		{"GetTagsByOperation", func() error { _, err := client.GetTagsByOperation(ctx, 2); return err }},
		{"GetArtifactsByOperation", func() error { _, err := client.GetArtifactsByOperation(ctx, 2); return err }},
		{"GetPayloadOnHost", func() error { _, err := client.GetPayloadOnHost(ctx, 2); return err }},
		{"GetHosts", func() error { _, err := client.GetHosts(ctx, 2); return err }},
		{"GetLatestResponses", func() error { _, err := client.GetLatestResponses(ctx, 2, 10); return err }},
		{"GetAttacksByOperation", func() error { _, err := client.GetAttacksByOperation(ctx, 2); return err }},
		{"GetAlerts", func() error { _, err := client.GetAlerts(ctx, 2, nil); return err }},
		{"GetAlertStatistics", func() error { _, err := client.GetAlertStatistics(ctx, 2); return err }},
		{"GetBrowserScriptsByOperation", func() error { _, err := client.GetBrowserScriptsByOperation(ctx, 2); return err }},
		{"GetTokensByOperation", func() error { _, err := client.GetTokensByOperation(ctx, 2); return err }},
		{"GetHostByIDByOperation", func() error {
			_, err := client.GetHostByIDByOperation(ctx, 42, 2)
			return expectNotFound(err)
		}},
		{"GetHostByHostnameByOperation", func() error {
			_, err := client.GetHostByHostnameByOperation(ctx, "host-a", 2)
			return expectNotFound(err)
		}},
		{"GetCallbacksForHostByOperation", func() error {
			_, err := client.GetCallbacksForHostByOperation(ctx, "host-a", 2)
			return err
		}},
		{"GetHostNetworkMap", func() error { _, err := client.GetHostNetworkMap(ctx, 2); return err }},
		{"SearchResponses", func() error {
			op := 2
			_, err := client.SearchResponses(ctx, &types.ResponseSearchRequest{OperationID: &op})
			return err
		}},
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
		if req.Variables == nil || req.Variables["operation_id"] != float64(2) {
			t.Errorf("explicit operation_id not passed through: %#v in query %s", req.Variables, req.Query)
		}
		if !strings.Contains(req.Query, "$operation_id") {
			t.Errorf("explicit operation query missing operation_id filter: %s", req.Query)
		}
	}
}

func TestUnfilteredQueriesOmitOperationFilterAndKeepRows(t *testing.T) {
	ctx := context.Background()
	var requests []v4GQLRequest
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		if strings.Contains(req.Query, "whoami") {
			t.Fatalf("unfiltered query must not call whoami: %s", req.Query)
		}
		requests = append(requests, req)
		ts := "2026-01-01T00:00:00Z"
		field := v4RootField(req.Query)
		switch field {
		case "callbacktoken":
			v4WriteData(w, map[string]interface{}{"callbacktoken": []interface{}{
				map[string]interface{}{"id": 5, "callback_id": 5, "token_id": 1},
			}})
		case "taskartifact":
			v4WriteData(w, map[string]interface{}{"taskartifact": []interface{}{
				map[string]interface{}{
					"id": 5, "artifact_text": "a", "base_artifact": "ip", "host": "h",
					"operation_id": 2, "timestamp": ts,
				},
			}})
		case "loadedcommands":
			v4WriteData(w, map[string]interface{}{"loadedcommands": []interface{}{
				map[string]interface{}{
					"id": 5, "callback_id": 5, "command_id": 1,
					"command": map[string]interface{}{
						"id": 1, "cmd": "whoami",
						"payloadtype": map[string]interface{}{"name": "apollo"},
					},
				},
			}})
		case "mythictree":
			v4WriteData(w, map[string]interface{}{"mythictree": []interface{}{
				map[string]interface{}{
					"id": 5, "name": "proc", "host": "h", "operation_id": 0,
					"metadata": map[string]interface{}{}, "timestamp": ts,
				},
			}})
		case "credential":
			v4WriteData(w, map[string]interface{}{"credential": []interface{}{
				map[string]interface{}{
					"id": 5, "type": "plaintext", "account": "alice", "operation_id": 2,
					"timestamp": "2026-01-01T00:00:00", "deleted": false, "operator_id": 1,
				},
			}})
		case "payload":
			v4WriteData(w, map[string]interface{}{"payload": []interface{}{
				map[string]interface{}{
					"id": 5, "uuid": "uuid", "operation_id": 0,
					"creation_time": "2026-01-01T00:00:00",
					"payloadtype":   map[string]interface{}{"id": 1, "name": "apollo"},
				},
			}})
		case "filemeta":
			v4WriteData(w, map[string]interface{}{"filemeta": []interface{}{
				map[string]interface{}{
					"id": 5, "agent_file_id": "uuid", "operation_id": 2, "complete": true,
					"is_screenshot": true,
					"timestamp":     ts, "deleted": false,
				},
			}})
		case "apitokens":
			v4WriteData(w, map[string]interface{}{"apitokens": []interface{}{
				map[string]interface{}{
					"id": 5, "token_value": "mtk_x", "token_type": "api", "operator_id": 1,
					"creation_time": ts, "operation_id": 0, "name": "n", "deleted": false, "active": true,
				},
			}})
		case "keylog":
			v4WriteData(w, map[string]interface{}{"keylog": []interface{}{
				map[string]interface{}{
					"id": 5, "task_id": 9, "keystrokes": "x", "window": "w",
					"timestamp": ts, "operation_id": 2, "user": "alice",
					"task": map[string]interface{}{"callback_id": 5},
				},
			}})
		case "callback":
			v4WriteData(w, map[string]interface{}{"callback": []interface{}{
				map[string]interface{}{
					"id": 5, "display_id": 5, "host": "h", "user": "alice", "active": true,
					"operation_id": 2, "init_callback": ts, "last_checkin": ts,
				},
			}})
		case "task":
			v4WriteData(w, map[string]interface{}{"task": []interface{}{
				map[string]interface{}{
					"id": 9, "display_id": 42, "command_name": "whoami", "status": "submitted",
					"timestamp": ts, "operation_id": 2,
				},
			}})
		case "response":
			v4WriteData(w, map[string]interface{}{"response": []interface{}{
				map[string]interface{}{
					"id": 5, "task_id": 9, "operation_id": 0, "response_text": "out",
					"timestamp": ts, "sequence_number": 1,
				},
			}})
		case "tagtype":
			v4WriteData(w, map[string]interface{}{"tagtype": []interface{}{
				map[string]interface{}{"id": 5, "name": "t", "operation_id": 2},
			}})
		case "tag":
			v4WriteData(w, map[string]interface{}{"tag": []interface{}{
				map[string]interface{}{
					"id": 5, "tagtype_id": 1, "source": "task", "operation_id": 0, "task_id": 1,
				},
			}})
		case "token":
			v4WriteData(w, map[string]interface{}{"token": []interface{}{
				map[string]interface{}{
					"id": 5, "token_id": "t", "operation_id": 0, "timestamp": ts,
					"user": "alice", "host": "h", "deleted": false,
				},
			}})
		default:
			t.Fatalf("unexpected query (root %q): %s", field, req.Query)
		}
	})
	client.SetCurrentOperation(1)

	listChecks := []struct {
		name string
		call func() error
	}{
		{"GetAllCallbacks", func() error {
			rows, err := client.GetAllCallbacks(ctx)
			if err == nil && len(rows) == 0 {
				return errors.New("empty")
			}
			return err
		}},
		{"GetAllActiveCallbacks", func() error {
			rows, err := client.GetAllActiveCallbacks(ctx)
			if err == nil && len(rows) == 0 {
				return errors.New("empty")
			}
			return err
		}},
		{"GetKeylogs", func() error {
			rows, err := client.GetKeylogs(ctx)
			if err == nil && len(rows) == 0 {
				return errors.New("empty")
			}
			return err
		}},
		{"GetProcesses", func() error {
			rows, err := client.GetProcesses(ctx)
			if err == nil && len(rows) == 0 {
				return errors.New("empty")
			}
			return err
		}},
		{"GetCredentials", func() error {
			rows, err := client.GetCredentials(ctx)
			if err == nil && len(rows) == 0 {
				return errors.New("empty")
			}
			return err
		}},
		{"GetPayloads", func() error {
			rows, err := client.GetPayloads(ctx)
			if err == nil && len(rows) == 0 {
				return errors.New("empty")
			}
			return err
		}},
		{"GetFiles", func() error {
			rows, err := client.GetFiles(ctx, 10)
			if err == nil && len(rows) == 0 {
				return errors.New("empty")
			}
			return err
		}},
		{"GetDownloadedFiles", func() error {
			rows, err := client.GetDownloadedFiles(ctx, 10)
			if err == nil && len(rows) == 0 {
				return errors.New("empty")
			}
			return err
		}},
		{"GetAPITokens", func() error {
			rows, err := client.GetAPITokens(ctx)
			if err == nil && len(rows) == 0 {
				return errors.New("empty")
			}
			return err
		}},
		{"GetTasksByDisplayIDs", func() error {
			rows, err := client.GetTasksByDisplayIDs(ctx, []int{42})
			if err == nil && len(rows) == 0 {
				return errors.New("empty")
			}
			return err
		}},
		{"GetTasksForCallback", func() error {
			rows, err := client.GetTasksForCallback(ctx, 5, 10)
			if err == nil && len(rows) == 0 {
				return errors.New("empty")
			}
			return err
		}},
		{"GetTasksByStatus", func() error {
			rows, err := client.GetTasksByStatus(ctx, 5, "submitted", 10)
			if err == nil && len(rows) == 0 {
				return errors.New("empty")
			}
			return err
		}},
		{"GetTaskArtifacts", func() error {
			rows, err := client.GetTaskArtifacts(ctx, 42)
			if err == nil && len(rows) == 0 {
				return errors.New("empty")
			}
			return err
		}},
		{"GetResponsesByTask", func() error {
			rows, err := client.GetResponsesByTask(ctx, 9)
			if err == nil && len(rows) == 0 {
				return errors.New("empty")
			}
			return err
		}},
		{"GetResponsesByCallback", func() error {
			rows, err := client.GetResponsesByCallback(ctx, 5, 10)
			if err == nil && len(rows) == 0 {
				return errors.New("empty")
			}
			return err
		}},
		{"GetProcessesByCallback", func() error {
			rows, err := client.GetProcessesByCallback(ctx, 5)
			if err == nil && len(rows) == 0 {
				return errors.New("empty")
			}
			return err
		}},
		{"GetKeylogsByCallback", func() error {
			rows, err := client.GetKeylogsByCallback(ctx, 5)
			if err == nil && len(rows) == 0 {
				return errors.New("empty")
			}
			return err
		}},
		{"GetScreenshots", func() error {
			rows, err := client.GetScreenshots(ctx, 5, 10)
			if err == nil && len(rows) == 0 {
				return errors.New("empty")
			}
			return err
		}},
		{"GetTags", func() error {
			rows, err := client.GetTags(ctx, "task", 1)
			if err == nil && len(rows) == 0 {
				return errors.New("empty")
			}
			return err
		}},
		{"GetCallbackTokensByCallback", func() error {
			rows, err := client.GetCallbackTokensByCallback(ctx, 5)
			if err == nil && len(rows) == 0 {
				return errors.New("empty")
			}
			return err
		}},
		{"GetLoadedCommands", func() error {
			rows, err := client.GetLoadedCommands(ctx, 5)
			if err == nil && len(rows) == 0 {
				return errors.New("empty")
			}
			return err
		}},
		{"GetArtifacts", func() error {
			rows, err := client.GetArtifacts(ctx)
			if err == nil && len(rows) == 0 {
				return errors.New("empty")
			}
			return err
		}},
		{"GetArtifactsByHost", func() error {
			rows, err := client.GetArtifactsByHost(ctx, "h")
			if err == nil && len(rows) == 0 {
				return errors.New("empty")
			}
			return err
		}},
		{"GetArtifactsByType", func() error {
			rows, err := client.GetArtifactsByType(ctx, "ip")
			if err == nil && len(rows) == 0 {
				return errors.New("empty")
			}
			return err
		}},
	}

	singleChecks := []struct {
		name string
		call func() error
	}{
		{"GetTask", func() error { _, err := client.GetTask(ctx, 42); return err }},
		{"GetTaskOutput", func() error {
			rows, err := client.GetTaskOutput(ctx, 42)
			if err == nil && len(rows) == 0 {
				return errors.New("empty")
			}
			return err
		}},
		{"GetResponseByID", func() error { _, err := client.GetResponseByID(ctx, 5); return err }},
		{"GetCredentialByID", func() error { _, err := client.GetCredentialByID(ctx, 5); return err }},
		{"GetArtifactByID", func() error { _, err := client.GetArtifactByID(ctx, 5); return err }},
		{"GetFileByID", func() error { _, err := client.GetFileByID(ctx, "uuid"); return err }},
		{"GetPayloadByUUID", func() error { _, err := client.GetPayloadByUUID(ctx, "uuid"); return err }},
		{"GetCallbackByID", func() error { _, err := client.GetCallbackByID(ctx, 5); return err }},
		{"GetTagByID", func() error { _, err := client.GetTagByID(ctx, 5); return err }},
		{"GetTagTypeByID", func() error { _, err := client.GetTagTypeByID(ctx, 5); return err }},
		{"GetScreenshotByID", func() error { _, err := client.GetScreenshotByID(ctx, 5); return err }},
		{"GetTokenByID", func() error { _, err := client.GetTokenByID(ctx, 5); return err }},
	}

	for _, tc := range listChecks {
		if err := tc.call(); err != nil {
			t.Errorf("%s: unexpected error %v", tc.name, err)
		}
	}
	for _, tc := range singleChecks {
		if err := tc.call(); err != nil {
			t.Errorf("%s: unexpected error %v", tc.name, err)
		}
	}

	if len(requests) == 0 {
		t.Fatal("no GraphQL requests recorded")
	}
	for _, req := range requests {
		if strings.Contains(req.Query, "$operation_id") {
			t.Errorf("unfiltered query must not carry local operation_id filter: %s", req.Query)
		}
		if _, ok := req.Variables["operation_id"]; ok {
			t.Errorf("unfiltered query must not send local operation_id variable: %#v in %s", req.Variables, req.Query)
		}
	}
}

func TestUnfilteredListWorksWithoutCurrentOperation(t *testing.T) {
	ctx := context.Background()
	var whoamiCalls int
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		if strings.Contains(req.Query, "whoami") {
			whoamiCalls++
			v4WriteData(w, map[string]interface{}{
				"whoami": map[string]interface{}{
					"status": "success", "error": nil, "user_id": 1, "username": "alice",
					"admin": false, "active": true, "current_operation_id": nil,
					"current_operation": nil, "auth_method": "api", "scopes": []string{},
				},
			})
			return
		}
		switch v4RootField(req.Query) {
		case "callback":
			v4WriteData(w, map[string]interface{}{"callback": []interface{}{
				map[string]interface{}{"id": 5, "display_id": 5, "host": "h", "operation_id": 1},
			}})
		case "keylog":
			v4WriteData(w, map[string]interface{}{"keylog": []interface{}{
				map[string]interface{}{"id": 5, "operation_id": 1, "timestamp": "2026-01-01T00:00:00Z"},
			}})
		case "filemeta":
			v4WriteData(w, map[string]interface{}{"filemeta": []interface{}{
				map[string]interface{}{"id": 5, "agent_file_id": "uuid", "operation_id": 1, "timestamp": "2026-01-01T00:00:00Z"},
			}})
		case "task":
			v4WriteData(w, map[string]interface{}{"task": []interface{}{
				map[string]interface{}{"id": 9, "display_id": 42, "operation_id": 1, "timestamp": "2026-01-01T00:00:00Z"},
			}})
		case "response":
			v4WriteData(w, map[string]interface{}{"response": []interface{}{
				map[string]interface{}{"id": 5, "task_id": 9, "operation_id": 1, "response_text": "out", "timestamp": "2026-01-01T00:00:00Z"},
			}})
		case "tagtype":
			v4WriteData(w, map[string]interface{}{"tagtype": []interface{}{
				map[string]interface{}{"id": 5, "name": "tag-type", "operation_id": 1},
			}})
		case "token":
			v4WriteData(w, map[string]interface{}{"token": []interface{}{
				map[string]interface{}{"id": 5, "token_id": "token", "operation_id": 1, "timestamp": "2026-01-01T00:00:00Z"},
			}})
		case "callbacktoken":
			v4WriteData(w, map[string]interface{}{"callbacktoken": []interface{}{
				map[string]interface{}{"id": 5, "callback_id": 2, "token_id": 3},
			}})
		default:
			t.Fatalf("unexpected query: %s", req.Query)
		}
	})

	if _, err := client.GetMe(ctx); err != nil {
		t.Fatalf("GetMe: %v", err)
	}
	if whoamiCalls != 1 {
		t.Fatalf("whoami calls after GetMe = %d; want 1", whoamiCalls)
	}
	if _, err := client.CurrentOperationID(ctx); !errors.Is(err, ErrNoCurrentOperation) {
		t.Fatalf("CurrentOperationID error = %v; want ErrNoCurrentOperation", err)
	}
	if whoamiCalls != 2 {
		t.Fatalf("CurrentOperationID whoami calls = %d; want 2", whoamiCalls)
	}

	if rows, err := client.GetAllCallbacks(ctx); err != nil || len(rows) != 1 {
		t.Fatalf("GetAllCallbacks = %d rows, %v; want 1, nil", len(rows), err)
	}
	if rows, err := client.GetKeylogs(ctx); err != nil || len(rows) != 1 {
		t.Fatalf("GetKeylogs = %d rows, %v; want 1, nil", len(rows), err)
	}
	if rows, err := client.GetFiles(ctx, 10); err != nil || len(rows) != 1 {
		t.Fatalf("GetFiles = %d rows, %v; want 1, nil", len(rows), err)
	}
	if task, err := client.GetTask(ctx, 42); err != nil || task == nil {
		t.Fatalf("GetTask = %+v, %v; want task, nil", task, err)
	}
	if resp, err := client.GetResponseByID(ctx, 5); err != nil || resp == nil {
		t.Fatalf("GetResponseByID = %+v, %v; want response, nil", resp, err)
	}
	if cb, err := client.GetCallbackByID(ctx, 5); err != nil || cb == nil {
		t.Fatalf("GetCallbackByID = %+v, %v; want callback, nil", cb, err)
	}
	if f, err := client.GetFileByID(ctx, "uuid"); err != nil || f == nil {
		t.Fatalf("GetFileByID = %+v, %v; want file, nil", f, err)
	}
	if rows, err := client.GetTagTypes(ctx); err != nil || len(rows) != 1 {
		t.Fatalf("GetTagTypes = %d rows, %v; want 1, nil", len(rows), err)
	}
	if rows, err := client.GetTokens(ctx); err != nil || len(rows) != 1 {
		t.Fatalf("GetTokens = %d rows, %v; want 1, nil", len(rows), err)
	}
	if rows, err := client.GetCallbackTokens(ctx); err != nil || len(rows) != 1 {
		t.Fatalf("GetCallbackTokens = %d rows, %v; want 1, nil", len(rows), err)
	}
	if whoamiCalls != 2 {
		t.Fatalf("unfiltered calls triggered extra whoami; calls = %d", whoamiCalls)
	}
}

func TestDefaultOperationMethodsResolveCurrentViaWhoami(t *testing.T) {
	ctx := context.Background()
	var whoamiCalls int
	var queries []v4GQLRequest
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		if strings.Contains(req.Query, "whoami") {
			whoamiCalls++
			v4WriteData(w, map[string]interface{}{
				"whoami": map[string]interface{}{
					"status": "success", "error": nil, "user_id": 1, "username": "alice",
					"admin": false, "active": true, "current_operation_id": 9,
					"current_operation": "OPS", "auth_method": "api", "scopes": []string{},
				},
			})
			return
		}
		queries = append(queries, req)
		writeEmptyCollections(w, req)
	})

	if _, err := client.GetLatestResponses(ctx, 0, 10); err != nil {
		t.Fatalf("GetLatestResponses: %v", err)
	}
	if whoamiCalls != 1 {
		t.Fatalf("whoami calls = %d; want 1", whoamiCalls)
	}
	if _, err := client.GetHosts(ctx, 0); err != nil {
		t.Fatalf("GetHosts: %v", err)
	}
	if whoamiCalls != 1 {
		t.Fatalf("cached current operation triggered whoami again; calls = %d", whoamiCalls)
	}
	if len(queries) < 2 {
		t.Fatalf("queries = %d; want at least 2", len(queries))
	}
	for _, req := range queries {
		if req.Variables["operation_id"] != float64(9) {
			t.Errorf("default operation query variable = %#v; want 9 in %s", req.Variables, req.Query)
		}
	}

	// Explicit operation overrides without a whoami call.
	if _, err := client.GetLatestResponses(ctx, 2, 10); err != nil {
		t.Fatalf("GetLatestResponses explicit: %v", err)
	}
	if whoamiCalls != 1 {
		t.Fatalf("explicit operation triggered whoami; calls = %d", whoamiCalls)
	}
	if last := queries[len(queries)-1]; last.Variables["operation_id"] != float64(2) {
		t.Fatalf("explicit operation variable = %#v; want 2", last.Variables)
	}

	// Negative requested operation IDs are rejected.
	if _, err := client.GetLatestResponses(ctx, -1, 10); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("GetLatestResponses(-1) error = %v; want ErrInvalidInput", err)
	}
}

func TestCachedCurrentOperationUsedWithoutWhoami(t *testing.T) {
	ctx := context.Background()
	var requests []v4GQLRequest
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		if strings.Contains(req.Query, "whoami") {
			t.Fatalf("cached operation must not call whoami: %s", req.Query)
		}
		requests = append(requests, req)
		writeEmptyCollections(w, req)
	})
	client.SetCurrentOperation(4)

	if _, err := client.GetLatestResponses(ctx, 0, 10); err != nil {
		t.Fatalf("GetLatestResponses: %v", err)
	}
	if _, err := client.GetHosts(ctx, 0); err != nil {
		t.Fatalf("GetHosts: %v", err)
	}
	if len(requests) != 2 {
		t.Fatalf("requests = %d; want 2", len(requests))
	}
	for _, req := range requests {
		if req.Variables["operation_id"] != float64(4) {
			t.Errorf("operation_id = %#v; want 4 in %s", req.Variables, req.Query)
		}
	}
}

func TestSearchResponsesNilOperationUsesCurrentDefault(t *testing.T) {
	ctx := context.Background()
	var queries []v4GQLRequest
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		queries = append(queries, req)
		v4WriteData(w, map[string]interface{}{"response": []interface{}{}})
	})
	client.SetCurrentOperation(3)

	if _, err := client.SearchResponses(ctx, &types.ResponseSearchRequest{}); err != nil {
		t.Fatalf("SearchResponses: %v", err)
	}
	if len(queries) != 1 || queries[0].Variables["operation_id"] != float64(3) {
		t.Fatalf("SearchResponses queries = %+v; want operation_id 3", queries)
	}
}

func TestGetMeAndRefreshUpdateCurrentOperationFromServer(t *testing.T) {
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
	defer srv.Close()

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
	if got := client.GetCurrentOperation(); got == nil || *got != 2 {
		t.Fatalf("GetMe did not update current operation to 2: %v", got)
	}
	if err := client.RefreshAccessToken(ctx); err != nil {
		t.Fatalf("RefreshAccessToken: %v", err)
	}
	cfg := client.GetConfig()
	if cfg.AccessToken != "new-access" || cfg.RefreshToken != "new-refresh" {
		t.Fatalf("refresh did not install tokens: access=%q refresh=%q", cfg.AccessToken, cfg.RefreshToken)
	}
	if got := client.GetCurrentOperation(); got == nil || *got != 2 {
		t.Fatalf("current operation after refresh = %v; want 2", got)
	}
	if whoamiCalls != 1 {
		t.Fatalf("whoami calls = %d; want 1", whoamiCalls)
	}
}

func TestRefreshAccessTokenAcceptsChangedOperation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/refresh" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"access_token":  "new-access",
			"refresh_token": "new-refresh",
			"user": map[string]interface{}{
				"user_id": 1, "username": "alice", "current_operation_id": 2, "current_operation": "OTHER",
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
	if got := client.GetCurrentOperation(); got == nil || *got != 2 {
		t.Fatalf("current operation = %v; want server-reported 2", got)
	}
	if !client.IsAuthenticated() {
		t.Fatal("client must remain authenticated after refresh")
	}
}

func TestRefreshAccessTokenWithoutReportedOperationKeepsCurrent(t *testing.T) {
	for _, tc := range []struct {
		name string
		user map[string]interface{}
	}{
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
	} {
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

			if err := client.RefreshAccessToken(context.Background()); err != nil {
				t.Fatalf("RefreshAccessToken: %v", err)
			}
			cfg := client.GetConfig()
			if cfg.AccessToken != "new-access" || cfg.RefreshToken != "new-refresh" {
				t.Fatalf("refresh did not install tokens: access=%q refresh=%q", cfg.AccessToken, cfg.RefreshToken)
			}
			if got := client.GetCurrentOperation(); got == nil || *got != 1 {
				t.Fatalf("current operation = %v; want preserved 1", got)
			}
		})
	}
}

func TestGetMeUpdatesObservedOperation(t *testing.T) {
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
	defer srv.Close()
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
	if got := client.GetCurrentOperation(); got == nil || *got != 8 {
		t.Fatalf("second GetMe operation = %v; want 8", got)
	}
}

func TestDeleteAPITokenDoesNotPrecheckOwnership(t *testing.T) {
	ctx := context.Background()
	var mutationSent bool
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		if strings.Contains(req.Query, "apitokens(") {
			t.Fatalf("DeleteAPIToken must not run a local ownership query: %s", req.Query)
		}
		if !strings.Contains(req.Query, "deleteAPIToken") {
			t.Fatalf("unexpected query: %s", req.Query)
		}
		mutationSent = true
		if req.Variables["token_id"] != float64(9) {
			t.Fatalf("delete variables = %+v", req.Variables)
		}
		if _, ok := req.Variables["operation_id"]; ok {
			t.Fatalf("delete variables must not include operation_id: %+v", req.Variables)
		}
		v4WriteData(w, map[string]interface{}{
			"deleteAPIToken": map[string]interface{}{"status": "success", "error": nil},
		})
	})
	client.SetCurrentOperation(1)

	if err := client.DeleteAPIToken(ctx, 9); err != nil {
		t.Fatalf("DeleteAPIToken: %v", err)
	}
	if !mutationSent {
		t.Fatal("DeleteAPIToken did not send mutation")
	}
}

func TestCreateAPITokenExplicitOperationPassesThrough(t *testing.T) {
	ctx := context.Background()
	var mutations []v4GQLRequest
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		if strings.Contains(req.Query, "whoami") {
			t.Fatalf("must not call whoami: %s", req.Query)
		}
		mutations = append(mutations, req)
		opID := req.Variables["operation_id"]
		v4WriteData(w, map[string]interface{}{
			"createAPIToken": map[string]interface{}{
				"status": "success", "error": nil, "id": 9, "token_value": "mtk_secret",
				"name": "test", "operation_id": opID, "operator_id": 1, "token_type": "api",
				"scopes": []string{"task.read"},
			},
		})
	})
	client.SetCurrentOperation(1)

	// Explicit operation different from current is passed through without rejection.
	created, err := client.CreateAPITokenWithOptions(ctx, &CreateAPITokenOptions{
		OperationID: 2, Name: "test", Scopes: []string{"task.read"},
	})
	if err != nil {
		t.Fatalf("CreateAPITokenWithOptions explicit op: %v", err)
	}
	if created.OperationID != 2 {
		t.Fatalf("created token = %+v; want OperationID 2", created)
	}
	if len(mutations) == 0 || mutations[0].Variables["operation_id"] != float64(2) {
		t.Fatalf("explicit createAPIToken variables = %+v; want operation_id 2", mutations)
	}

	// Zero operation defaults to the client's current operation.
	created, err = client.CreateAPITokenWithOptions(ctx, &CreateAPITokenOptions{
		OperationID: 0, Name: "test", Scopes: []string{"task.read"},
	})
	if err != nil {
		t.Fatalf("CreateAPITokenWithOptions default op: %v", err)
	}
	if created.OperationID != 1 || mutations[len(mutations)-1].Variables["operation_id"] != float64(1) {
		t.Fatalf("default createAPIToken variables = %+v created = %+v", mutations, created)
	}
}

func TestDownloadFileSkipsOwnershipPrecheck(t *testing.T) {
	ctx := context.Background()
	var graphHits, directHits int
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/direct/download/") {
			directHits++
			_, _ = w.Write([]byte("file-bytes"))
			return
		}
		graphHits++
		t.Fatalf("unexpected GraphQL request during DownloadFile: %s", r.URL.Path)
	})
	client.SetCurrentOperation(1)

	data, err := client.DownloadFile(ctx, "file-uuid")
	if err != nil {
		t.Fatalf("DownloadFile: %v", err)
	}
	if string(data) != "file-bytes" {
		t.Fatalf("data = %q", data)
	}
	if graphHits != 0 || directHits != 1 {
		t.Fatalf("graphHits=%d directHits=%d; want 0, 1", graphHits, directHits)
	}
}

func TestIssueTaskSkipsCallbackOwnershipPrecheck(t *testing.T) {
	ctx := context.Background()
	var webhookHits int
	var graphRequests []v4GQLRequest
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/create_task_webhook" {
			webhookHits++
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"success","id":1,"display_id":42}`))
			return
		}
		req := v4DecodeGQL(t, r)
		graphRequests = append(graphRequests, req)
		v4WriteData(w, map[string]interface{}{
			"task": []interface{}{map[string]interface{}{
				"id": 1, "display_id": 42, "operation_id": 2, "command_name": "whoami",
				"status": "submitted", "timestamp": "2026-01-01T00:00:00Z", "callback_id": 5,
			}},
		})
	})
	client.SetCurrentOperation(1)

	cb := 7
	task, err := client.IssueTask(ctx, &TaskRequest{CallbackID: &cb, Command: "whoami"})
	if err != nil {
		t.Fatalf("IssueTask: %v", err)
	}
	if task == nil || task.DisplayID != 42 {
		t.Fatalf("task = %+v", task)
	}
	if webhookHits != 1 {
		t.Fatalf("webhook hits = %d; want 1", webhookHits)
	}
	if len(graphRequests) != 1 {
		t.Fatalf("graph requests = %d; want 1 (GetTask only)", len(graphRequests))
	}
	if strings.Contains(graphRequests[0].Query, "callback(") || strings.Contains(graphRequests[0].Query, "$operation_id") {
		t.Fatalf("IssueTask must not precheck ownership: %s", graphRequests[0].Query)
	}
}

func TestC2ResolutionDoesNotApplyLocalOperationScope(t *testing.T) {
	ctx := context.Background()
	payloadUUID := "11111111-1111-1111-1111-111111111111"
	var queries []v4GQLRequest
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		queries = append(queries, req)
		switch {
		case strings.Contains(req.Query, "c2profile(where: {name:"):
			v4WriteData(w, map[string]interface{}{
				"c2profile": []interface{}{map[string]interface{}{
					"name": "http",
					"payloadc2profiles": []interface{}{map[string]interface{}{
						"payload": map[string]interface{}{"uuid": payloadUUID, "operation_id": 2},
					}},
				}},
			})
		case strings.Contains(req.Query, "c2GetIOC"):
			v4WriteData(w, map[string]interface{}{
				"c2GetIOC": map[string]interface{}{"status": "success", "error": nil, "output": "ioc"},
			})
		case strings.Contains(req.Query, "c2SampleMessage"):
			v4WriteData(w, map[string]interface{}{
				"c2SampleMessage": map[string]interface{}{"status": "success", "error": nil, "output": "sample"},
			})
		case strings.Contains(req.Query, "payload(where: {uuid:"):
			v4WriteData(w, map[string]interface{}{
				"payload": []interface{}{map[string]interface{}{"uuid": payloadUUID, "operation_id": 2}},
			})
		default:
			t.Fatalf("unexpected query: %s", req.Query)
		}
	})
	client.SetCurrentOperation(1)

	if _, err := client.C2GetIOC(ctx, "http"); err != nil {
		t.Fatalf("C2GetIOC: %v", err)
	}
	if _, err := client.C2SampleMessage(ctx, payloadUUID); err != nil {
		t.Fatalf("C2SampleMessage: %v", err)
	}
	for _, req := range queries {
		if _, ok := req.Variables["operation_id"]; ok {
			t.Errorf("C2 query must not send local operation_id: %#v in %s", req.Variables, req.Query)
		}
		if strings.Contains(req.Query, "$operation_id") {
			t.Errorf("C2 query must not filter by local operation: %s", req.Query)
		}
	}
}

func TestGetMeWhoamiOnlyNoOperationQueryLeak(t *testing.T) {
	// Ensure an API-token client with a whoami operation uses that operation as
	// the current default without calling whoami again.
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
		writeEmptyCollections(w, req)
	})
	if _, err := client.GetKeylogsByOperation(ctx, 0); err != nil {
		t.Fatalf("GetKeylogsByOperation: %v", err)
	}
	if _, err := client.GetKeylogsByOperation(ctx, 0); err != nil {
		t.Fatalf("second GetKeylogsByOperation: %v", err)
	}
	if whoami != 1 || scoped != 2 {
		t.Fatalf("whoami=%d scoped=%d; want 1, 2", whoami, scoped)
	}
}
