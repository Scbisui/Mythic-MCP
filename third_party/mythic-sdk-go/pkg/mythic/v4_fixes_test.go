package mythic

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
)

type v4GQLRequest struct {
	Query     string                 `json:"query"`
	Variables map[string]interface{} `json:"variables"`
}

func v4DecodeGQL(t *testing.T, r *http.Request) v4GQLRequest {
	t.Helper()
	if !strings.HasPrefix(r.URL.Path, "/graphql") {
		t.Fatalf("unexpected GraphQL path %q", r.URL.Path)
	}
	var req v4GQLRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		t.Fatalf("decode GraphQL request: %v", err)
	}
	return req
}

func v4WriteData(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": data})
}

func v4NewClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	client, err := NewClient(&Config{ServerURL: srv.URL, APIToken: "mtk_test", SSL: false})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func v4BoolPtr(b bool) *bool { return &b }
func v4StrPtr(s string) *string {
	return &s
}

func TestUpdateAndDeleteCredentialUseV4Action(t *testing.T) {
	var actionRequests []v4GQLRequest
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		if strings.Contains(req.Query, "updateCredential") {
			actionRequests = append(actionRequests, req)
			v4WriteData(w, map[string]interface{}{
				"updateCredential": map[string]interface{}{
					"status": "success", "error": nil, "id": 5, "realm": "lab", "account": "alice",
					"credential_text": "secret2", "comment": "updated", "credential_type": "plaintext", "deleted": false,
				},
			})
			return
		}
		if strings.Contains(req.Query, "credential(") {
			v4WriteData(w, map[string]interface{}{
				"credential": []interface{}{map[string]interface{}{
					"id": 5, "type": "plaintext", "account": "alice", "realm": "lab",
					"credential_text": "secret2", "comment": "updated", "operation_id": 1, "operator_id": 2,
					"timestamp": "2026-01-01T00:00:00", "deleted": false, "metadata": nil,
				}},
			})
			return
		}
		t.Fatalf("unexpected query: %s", req.Query)
	})

	client.SetCurrentOperation(1)
	updated, err := client.UpdateCredential(context.Background(), &types.UpdateCredentialRequest{
		ID:         5,
		Type:       v4StrPtr("plaintext"),
		Account:    v4StrPtr("alice"),
		Credential: v4StrPtr("secret2"),
		Comment:    v4StrPtr("updated"),
		Metadata:   v4StrPtr(`{"source":"test"}`),
	})
	if err != nil {
		t.Fatalf("UpdateCredential: %v", err)
	}
	if updated == nil || updated.Account != "alice" || updated.Credential != "secret2" {
		t.Fatalf("updated credential = %+v", updated)
	}
	if len(actionRequests) != 1 {
		t.Fatalf("expected 1 action request, got %d", len(actionRequests))
	}
	if !strings.Contains(actionRequests[0].Query, "updateCredential(input: $input)") {
		t.Fatalf("query does not call v4 action: %s", actionRequests[0].Query)
	}
	input, _ := actionRequests[0].Variables["input"].(map[string]interface{})
	if input == nil {
		t.Fatalf("variables = %+v", actionRequests[0].Variables)
	}
	if input["credential_id"] != float64(5) || input["account"] != "alice" || input["credential_type"] != "plaintext" {
		t.Fatalf("input = %+v", input)
	}
	meta, _ := input["metadata"].(map[string]interface{})
	if meta == nil || meta["source"] != "test" {
		t.Fatalf("metadata jsonb = %#v", input["metadata"])
	}

	if err := client.DeleteCredential(context.Background(), 5); err != nil {
		t.Fatalf("DeleteCredential: %v", err)
	}
	if len(actionRequests) != 2 {
		t.Fatalf("expected 2 action requests, got %d", len(actionRequests))
	}
	deleteInput, _ := actionRequests[1].Variables["input"].(map[string]interface{})
	if deleteInput["deleted"] != true || deleteInput["credential_id"] != float64(5) {
		t.Fatalf("delete input = %+v", deleteInput)
	}
}

func TestGetInviteLinksAndCreateInviteLink(t *testing.T) {
	var createRequest v4GQLRequest
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		switch {
		case strings.Contains(req.Query, "mutation CreateInviteLink"):
			createRequest = req
			v4WriteData(w, map[string]interface{}{
				"createInviteLink": map[string]interface{}{
					"status": "success", "error": nil, "link": "https://mythic.example/new/invite?code=XYZ123",
				},
			})
		case strings.Contains(req.Query, "getInviteLinks"):
			v4WriteData(w, map[string]interface{}{
				"getInviteLinks": map[string]interface{}{
					"status": "success", "error": nil,
					"links": []interface{}{map[string]interface{}{
						"code": "ABC", "link": "https://mythic.example/new/invite?code=ABC", "name": "Invite",
						"operation_id": 1, "operation_role": "operator", "operator": "alice",
						"total": 5, "used": 2, "valid": true, "created_at": "2026-01-01T00:00:00",
					}},
				},
			})
		default:
			t.Fatalf("unexpected query: %s", req.Query)
		}
	})

	links, err := client.GetInviteLinks(context.Background())
	if err != nil {
		t.Fatalf("GetInviteLinks: %v", err)
	}
	if len(links) != 1 {
		t.Fatalf("links = %+v", links)
	}
	link := links[0]
	if link.Code != "ABC" || link.Name != "Invite" || link.OperationRole != "operator" || link.Operator != "alice" {
		t.Fatalf("link = %+v", link)
	}
	if link.MaxUses != 5 || link.CurrentUses != 2 || !link.Valid || !link.Active {
		t.Fatalf("link counts/valid = %+v", link)
	}

	created, err := client.CreateInviteLink(context.Background(), &types.CreateInviteLinkRequest{
		Name: "Invite", OperationRole: "operator", MaxUses: 5, ShortCode: "XYZ123",
	})
	if err != nil {
		t.Fatalf("CreateInviteLink: %v", err)
	}
	if created.Code != "XYZ123" {
		t.Fatalf("created short code = %q", created.Code)
	}
	if createRequest.Variables["name"] != "Invite" || createRequest.Variables["total"] != float64(5) {
		t.Fatalf("create variables = %+v", createRequest.Variables)
	}
}

func TestInviteLinkActionsTranslateHiddenFieldsToPermissionError(t *testing.T) {
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		field := "createInviteLink"
		rootType := "mutation_root"
		if strings.Contains(req.Query, "getInviteLinks") {
			field = "getInviteLinks"
			rootType = "query_root"
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"errors": []interface{}{map[string]interface{}{
				"message": "field '" + field + "' not found in type: '" + rootType + "'",
			}},
		})
	})

	if _, err := client.GetInviteLinks(context.Background()); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("GetInviteLinks error = %v; want ErrPermissionDenied", err)
	} else if strings.Contains(err.Error(), "not found in type") {
		t.Fatalf("GetInviteLinks leaked Hasura schema error: %v", err)
	}

	if _, err := client.CreateInviteLink(context.Background(), &types.CreateInviteLinkRequest{MaxUses: 5}); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("CreateInviteLink error = %v; want ErrPermissionDenied", err)
	} else if strings.Contains(err.Error(), "not found in type") {
		t.Fatalf("CreateInviteLink leaked Hasura schema error: %v", err)
	}
}

func TestIsInviteLinkActionUnavailableOnlyMatchesRootActionFields(t *testing.T) {
	permissionErrors := []string{
		"field 'createInviteLink' not found in type: 'mutation_root'",
		"field 'getInviteLinks' not found in type: 'query_root'",
	}
	for _, msg := range permissionErrors {
		if !isInviteLinkActionUnavailable(errors.New(msg)) {
			t.Fatalf("expected permission classification for %q", msg)
		}
	}

	nonPermissionErrors := []string{
		"field 'links' not found in type: 'getInviteLinksResponse'",
		"field 'link' not found in type: 'createInviteLinkResponse'",
		"field 'getInviteLinks' not found in type: 'mutation_root'",
		"field 'createInviteLink' not found in type: 'query_root'",
		"field 'other' not found in type: 'mutation_root'",
		"field 'links' not found in type: 'get_InviteLinksResponse'",
	}
	for _, msg := range nonPermissionErrors {
		if isInviteLinkActionUnavailable(errors.New(msg)) {
			t.Fatalf("schema/response error must not be classified as permission error: %q", msg)
		}
	}
}

func TestInviteLinkSchemaDriftIsNotPermissionError(t *testing.T) {
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"errors": []interface{}{map[string]interface{}{
				"message": "field 'links' not found in type: 'getInviteLinksResponse'",
			}},
		})
	})

	_, err := client.GetInviteLinks(context.Background())
	if err == nil {
		t.Fatal("GetInviteLinks should fail on response-field schema drift")
	}
	if errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("response-field schema drift misclassified as permission error: %v", err)
	}
}

func TestCreateInviteLinkRequiresSuccessStatus(t *testing.T) {
	cases := []struct {
		name string
		body map[string]interface{}
	}{
		{
			name: "missing status",
			body: map[string]interface{}{"link": "https://mythic.example/new/invite?code=ABC"},
		},
		{
			name: "null status",
			body: map[string]interface{}{"status": nil, "link": "https://mythic.example/new/invite?code=ABC"},
		},
		{
			name: "non-success status",
			body: map[string]interface{}{"status": "error", "error": "short code already in use"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
				v4DecodeGQL(t, r)
				v4WriteData(w, map[string]interface{}{"createInviteLink": tc.body})
			})
			link, err := client.CreateInviteLink(context.Background(), &types.CreateInviteLinkRequest{MaxUses: 1})
			if err == nil {
				t.Fatalf("CreateInviteLink succeeded with %v; got link %+v", tc.body, link)
			}
			if !errors.Is(err, ErrOperationFailed) {
				t.Fatalf("CreateInviteLink error = %v; want ErrOperationFailed", err)
			}
		})
	}
}

func TestUpdatePayloadAndDeletePayloadUseV4Action(t *testing.T) {
	var actionRequests []v4GQLRequest
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		if strings.Contains(req.Query, "updatePayload") {
			actionRequests = append(actionRequests, req)
			v4WriteData(w, map[string]interface{}{
				"updatePayload": map[string]interface{}{
					"status": "success", "error": nil, "callback_alert": false, "callback_allowed": true,
					"description": "new", "deleted": true, "id": 10, "payload_uuid": "uuid-1",
				},
			})
			return
		}
		if strings.Contains(req.Query, "payload(where: {uuid:") {
			v4WriteData(w, map[string]interface{}{
				"payload": []interface{}{map[string]interface{}{
					"id": 10, "uuid": "uuid-1", "description": "new", "deleted": true,
					"operation_id":   1,
					"callback_alert": false, "callback_allowed": true,
					"payloadtype": map[string]interface{}{"id": 1, "name": "apollo"},
				}},
			})
			return
		}
		t.Fatalf("unexpected query: %s", req.Query)
	})

	client.SetCurrentOperation(1)
	payload, err := client.UpdatePayload(context.Background(), &types.UpdatePayloadRequest{
		UUID:            "uuid-1",
		Description:     v4StrPtr("new"),
		CallbackAllowed: v4BoolPtr(true),
		Deleted:         v4BoolPtr(true),
	})
	if err != nil {
		t.Fatalf("UpdatePayload: %v", err)
	}
	if payload == nil || payload.UUID != "uuid-1" || !payload.CallbackAllowed {
		t.Fatalf("payload = %+v", payload)
	}
	if len(actionRequests) != 1 {
		t.Fatalf("action requests = %d", len(actionRequests))
	}
	if actionRequests[0].Variables["payload_uuid"] != "uuid-1" ||
		actionRequests[0].Variables["callback_allowed"] != true ||
		actionRequests[0].Variables["description"] != "new" {
		t.Fatalf("update variables = %+v", actionRequests[0].Variables)
	}
	if !strings.Contains(actionRequests[0].Query, "updatePayload(payload_uuid: $payload_uuid") {
		t.Fatalf("query = %s", actionRequests[0].Query)
	}

	if err := client.DeletePayload(context.Background(), "uuid-1"); err != nil {
		t.Fatalf("DeletePayload: %v", err)
	}
	if len(actionRequests) != 2 || actionRequests[1].Variables["deleted"] != true {
		t.Fatalf("delete action requests = %+v", actionRequests)
	}
}

func TestDownloadPayloadUsesFilemetaAgentFileID(t *testing.T) {
	var directAuth string
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/direct/download/file-uuid-9" {
			directAuth = r.Header.Get("Authorization")
			_, _ = w.Write([]byte("payload-bytes"))
			return
		}
		req := v4DecodeGQL(t, r)
		if strings.Contains(req.Query, "filemetum") {
			v4WriteData(w, map[string]interface{}{
				"payload": []interface{}{map[string]interface{}{
					"filemetum": map[string]interface{}{"agent_file_id": "file-uuid-9"},
				}},
			})
			return
		}
		t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
	})

	client.SetCurrentOperation(1)
	data, err := client.DownloadPayload(context.Background(), "payload-uuid-1")
	if err != nil {
		t.Fatalf("DownloadPayload: %v", err)
	}
	if string(data) != "payload-bytes" {
		t.Fatalf("data = %q", data)
	}
	if directAuth != "Bearer mtk_test" {
		t.Fatalf("Authorization = %q", directAuth)
	}
}

func TestDownloadPayloadFallsBackToPayloadUUIDOn404(t *testing.T) {
	var paths []string
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/direct/download/") {
			paths = append(paths, r.URL.Path)
			if strings.HasSuffix(r.URL.Path, "/file-uuid-9") {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write([]byte("fallback-bytes"))
			return
		}
		req := v4DecodeGQL(t, r)
		v4WriteData(w, map[string]interface{}{
			"payload": []interface{}{map[string]interface{}{
				"filemetum": map[string]interface{}{"agent_file_id": "file-uuid-9"},
			}},
		})
		_ = req
	})

	client.SetCurrentOperation(1)
	data, err := client.DownloadPayload(context.Background(), "payload-uuid-1")
	if err != nil {
		t.Fatalf("DownloadPayload: %v", err)
	}
	if string(data) != "fallback-bytes" {
		t.Fatalf("data = %q", data)
	}
	if len(paths) != 2 || paths[0] != "/direct/download/file-uuid-9" || paths[1] != "/direct/download/payload-uuid-1" {
		t.Fatalf("paths = %v", paths)
	}
}

func TestRequestOpsecBypassUsesTaskDisplayID(t *testing.T) {
	var captured v4GQLRequest
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		if strings.Contains(req.Query, "requestOpsecBypass") {
			captured = req
			v4WriteData(w, map[string]interface{}{
				"requestOpsecBypass": map[string]interface{}{"status": "success", "error": nil},
			})
			return
		}
		if strings.Contains(req.Query, "task(where: {display_id:") {
			v4WriteData(w, map[string]interface{}{
				"task": []interface{}{map[string]interface{}{"id": 9, "display_id": 42, "operation_id": 1}},
			})
			return
		}
		t.Fatalf("unexpected query: %s", req.Query)
	})
	client.SetCurrentOperation(1)

	if err := client.RequestOpsecBypass(context.Background(), 42); err != nil {
		t.Fatalf("RequestOpsecBypass: %v", err)
	}
	if !strings.Contains(captured.Query, "requestOpsecBypass(task_display_id: $task_display_id)") {
		t.Fatalf("query = %s", captured.Query)
	}
	if captured.Variables["task_display_id"] != float64(42) {
		t.Fatalf("variables = %+v", captured.Variables)
	}
	if _, ok := captured.Variables["task_id"]; ok {
		t.Fatalf("must not send internal task_id: %+v", captured.Variables)
	}
}

func TestCreateTagSendsJSONStringDataAndDisplayIDs(t *testing.T) {
	var webhookBodies []map[string]interface{}
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/tag_create_webhook" {
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			webhookBodies = append(webhookBodies, body)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"success","error":"","id":77}`))
			return
		}
		req := v4DecodeGQL(t, r)
		switch {
		case strings.Contains(req.Query, "tagtype(where:"):
			v4WriteData(w, map[string]interface{}{
				"tagtype": []interface{}{map[string]interface{}{
					"id": 3, "name": "test", "description": "", "color": "#fff", "operation_id": 1,
				}},
			})
			return
		case strings.Contains(req.Query, "VerifyTagSource"):
			if strings.Contains(req.Query, "task(where:") {
				v4WriteData(w, map[string]interface{}{
					"task": []interface{}{map[string]interface{}{"id": 123, "operation_id": 1}},
				})
			} else {
				v4WriteData(w, map[string]interface{}{
					"callback": []interface{}{map[string]interface{}{"id": 55, "operation_id": 1}},
				})
			}
			return
		case strings.Contains(req.Query, "tag(where:"):
			v4WriteData(w, map[string]interface{}{
				"tag": []interface{}{map[string]interface{}{
					"id": 77, "tagtype_id": 3, "source": "task", "operation_id": 1, "task_id": 123,
				}},
			})
			return
		}
		t.Fatalf("unexpected request %s %s (%s)", r.Method, r.URL.Path, req.Query)
	})
	client.SetCurrentOperation(1)

	tag, err := client.AddTagToTask(context.Background(), 3, 42)
	if err != nil {
		t.Fatalf("AddTagToTask: %v", err)
	}
	if tag == nil || tag.ID != 77 {
		t.Fatalf("tag = %+v", tag)
	}
	if len(webhookBodies) != 1 {
		t.Fatalf("webhook bodies = %+v", webhookBodies)
	}
	input, _ := webhookBodies[0]["input"].(map[string]interface{})
	if input["data"] != "{}" {
		t.Fatalf("data must be JSON string {}, got %#v", input["data"])
	}
	if input["task_display_id"] != float64(42) || input["source"] != "task" || input["tagtype_id"] != float64(3) {
		t.Fatalf("task tag input = %+v", input)
	}

	if _, err := client.AddTagToCallback(context.Background(), 3, 55); err != nil {
		t.Fatalf("AddTagToCallback: %v", err)
	}
	callbackInput, _ := webhookBodies[1]["input"].(map[string]interface{})
	if callbackInput["callback_display_id"] != float64(55) {
		t.Fatalf("callback tag input = %+v", callbackInput)
	}
}

func TestC2GetIOCResolvesProfileNameToPayloadUUID(t *testing.T) {
	var actionUUID string
	var sampleUUID string
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		if strings.Contains(req.Query, "c2profile(where: {name: {_eq: $name}") {
			v4WriteData(w, map[string]interface{}{
				"c2profile": []interface{}{map[string]interface{}{
					"name": "http",
					"payloadc2profiles": []interface{}{map[string]interface{}{
						"payload": map[string]interface{}{"uuid": "11111111-1111-1111-1111-111111111111", "operation_id": 1},
					}},
				}},
			})
			return
		}
		if strings.Contains(req.Query, "c2GetIOC") {
			actionUUID, _ = req.Variables["uuid"].(string)
			v4WriteData(w, map[string]interface{}{
				"c2GetIOC": map[string]interface{}{"status": "success", "error": nil, "output": "ioc-data"},
			})
			return
		}
		if strings.Contains(req.Query, "c2SampleMessage") {
			sampleUUID, _ = req.Variables["uuid"].(string)
			v4WriteData(w, map[string]interface{}{
				"c2SampleMessage": map[string]interface{}{"status": "success", "error": nil, "output": "sample-data"},
			})
			return
		}
		t.Fatalf("unexpected query: %s", req.Query)
	})
	client.SetCurrentOperation(1)

	ioc, err := client.C2GetIOC(context.Background(), "http")
	if err != nil {
		t.Fatalf("C2GetIOC: %v", err)
	}
	if ioc == nil || ioc.Output != "ioc-data" || ioc.ProfileName != "http" {
		t.Fatalf("ioc = %+v", ioc)
	}
	if actionUUID != "11111111-1111-1111-1111-111111111111" {
		t.Fatalf("c2GetIOC uuid = %q", actionUUID)
	}

	sample, err := client.C2SampleMessage(context.Background(), "http")
	if err != nil {
		t.Fatalf("C2SampleMessage: %v", err)
	}
	if sample == nil || sample.Message != "sample-data" {
		t.Fatalf("sample = %+v", sample)
	}
	if sampleUUID != "11111111-1111-1111-1111-111111111111" {
		t.Fatalf("c2SampleMessage uuid = %q", sampleUUID)
	}
}

func TestOperatorsAndGlobalSettingsUseV4Schema(t *testing.T) {
	var operatorQuery string
	var settingsMutation v4GQLRequest
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		switch {
		case strings.Contains(req.Query, "operator(order_by"):
			operatorQuery = req.Query
			v4WriteData(w, map[string]interface{}{
				"operator": []interface{}{map[string]interface{}{
					"id": 1, "username": "alice", "admin": false, "active": true, "deleted": false,
					"current_operation_id": 2, "account_type": "operator",
				}},
			})
		case strings.Contains(req.Query, "getGlobalSettings"):
			v4WriteData(w, map[string]interface{}{
				"getGlobalSettings": map[string]interface{}{"settings": map[string]interface{}{"a": "b"}},
			})
		case strings.Contains(req.Query, "updateGlobalSettings"):
			settingsMutation = req
			v4WriteData(w, map[string]interface{}{
				"updateGlobalSettings": map[string]interface{}{"status": "success", "error": nil},
			})
		default:
			t.Fatalf("unexpected query: %s", req.Query)
		}
	})

	operators, err := client.GetOperators(context.Background())
	if err != nil {
		t.Fatalf("GetOperators: %v", err)
	}
	if len(operators) != 1 || operators[0].Username != "alice" {
		t.Fatalf("operators = %+v", operators)
	}
	if strings.Contains(operatorQuery, "failed_login_count") {
		t.Fatalf("operator query must not select removed failed_login_count: %s", operatorQuery)
	}

	settings, err := client.GetGlobalSettings(context.Background())
	if err != nil {
		t.Fatalf("GetGlobalSettings: %v", err)
	}
	if settings["a"] != "b" {
		t.Fatalf("settings = %+v", settings)
	}

	if err := client.UpdateGlobalSettings(context.Background(), map[string]interface{}{"x": true}); err != nil {
		t.Fatalf("UpdateGlobalSettings: %v", err)
	}
	if !strings.Contains(settingsMutation.Query, "updateGlobalSettings(settings: $settings)") {
		t.Fatalf("query = %s", settingsMutation.Query)
	}
	gotSettings, _ := settingsMutation.Variables["settings"].(map[string]interface{})
	if gotSettings["x"] != true {
		t.Fatalf("settings variables = %+v", settingsMutation.Variables)
	}
}

func TestHostsUseDisplayIDs(t *testing.T) {
	var getByIDQuery string
	var hostnameQuery string
	var callbacksQuery string
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		cb := map[string]interface{}{
			"id": 10, "display_id": 42, "host": "host-a", "os": "Linux", "ip": "10.0.0.5",
			"domain": "", "architecture": "amd64", "operation_id": 1, "last_checkin": "2026-01-01T00:00:00",
		}
		switch {
		case strings.Contains(req.Query, "distinct_on: host"):
			if req.Variables["operation_id"] != float64(1) {
				t.Fatalf("GetHosts operation_id variable = %+v", req.Variables)
			}
			v4WriteData(w, map[string]interface{}{"callback": []interface{}{cb}})
		case strings.Contains(req.Query, "host_id"):
			getByIDQuery = req.Query
			if req.Variables["host_id"] != float64(42) {
				t.Fatalf("host_id variable = %+v", req.Variables)
			}
			if _, ok := req.Variables["operation_id"]; ok {
				t.Fatalf("GetHostByID must not send local operation_id: %+v", req.Variables)
			}
			v4WriteData(w, map[string]interface{}{"callback": []interface{}{cb}})
		case strings.Contains(req.Query, "host: {_ilike"):
			if _, ok := req.Variables["operation_id"]; ok {
				t.Fatalf("hostname/callbacks must not send local operation_id: %+v", req.Variables)
			}
			if strings.Contains(req.Query, "limit: 1") {
				hostnameQuery = req.Query
			} else {
				callbacksQuery = req.Query
			}
			v4WriteData(w, map[string]interface{}{"callback": []interface{}{cb}})
		default:
			t.Fatalf("unexpected query: %s", req.Query)
		}
	})
	client.SetCurrentOperation(1)

	hosts, err := client.GetHosts(context.Background(), 1)
	if err != nil {
		t.Fatalf("GetHosts: %v", err)
	}
	if len(hosts) != 1 || hosts[0].ID != 42 {
		t.Fatalf("hosts = %+v", hosts)
	}
	host, err := client.GetHostByID(context.Background(), 42)
	if err != nil {
		t.Fatalf("GetHostByID: %v", err)
	}
	if host.ID != 42 || host.Hostname != "host-a" {
		t.Fatalf("host = %+v", host)
	}
	if !strings.Contains(getByIDQuery, "display_id: {_eq: $host_id}") || !strings.Contains(getByIDQuery, "id: {_eq: $host_id}") {
		t.Fatalf("GetHostByID query = %s", getByIDQuery)
	}
	if strings.Contains(getByIDQuery, "operation_id: {_eq: $operation_id}") {
		t.Fatalf("GetHostByID must not locally filter by operation_id: %s", getByIDQuery)
	}
	byName, err := client.GetHostByHostname(context.Background(), "host-a")
	if err != nil {
		t.Fatalf("GetHostByHostname: %v", err)
	}
	if byName.ID != 42 {
		t.Fatalf("byName = %+v", byName)
	}
	if strings.Contains(hostnameQuery, "operation_id: {_eq: $operation_id}") {
		t.Fatalf("GetHostByHostname must not locally filter by operation_id: %s", hostnameQuery)
	}
	callbacks, err := client.GetCallbacksForHost(context.Background(), "host-a")
	if err != nil {
		t.Fatalf("GetCallbacksForHost: %v", err)
	}
	if len(callbacks) != 1 || callbacks[0].OperationID != 1 {
		t.Fatalf("callbacks = %+v", callbacks)
	}
	if strings.Contains(callbacksQuery, "operation_id: {_eq: $operation_id}") {
		t.Fatalf("GetCallbacksForHost must not locally filter by operation_id: %s", callbacksQuery)
	}
}

func TestHostMethodsDoNotFilterCrossOperationRows(t *testing.T) {
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		if strings.Contains(req.Query, "whoami") {
			t.Fatalf("client already has current operation; must not call whoami: %s", req.Query)
		}
		cb := map[string]interface{}{
			"id": 10, "display_id": 42, "host": "host-a", "os": "Linux", "ip": "10.0.0.5",
			"architecture": "amd64", "operation_id": 999, "last_checkin": "2026-01-01T00:00:00",
		}
		v4WriteData(w, map[string]interface{}{"callback": []interface{}{cb}})
	})
	client.SetCurrentOperation(1)

	host, err := client.GetHostByID(context.Background(), 42)
	if err != nil {
		t.Fatalf("GetHostByID: %v", err)
	}
	if host.ID != 42 || host.OperationID != 999 {
		t.Fatalf("GetHostByID = %+v; want row with operation_id 999", host)
	}
	byName, err := client.GetHostByHostname(context.Background(), "host-a")
	if err != nil {
		t.Fatalf("GetHostByHostname: %v", err)
	}
	if byName.ID != 42 || byName.OperationID != 999 {
		t.Fatalf("GetHostByHostname = %+v; want row with operation_id 999", byName)
	}
	callbacks, err := client.GetCallbacksForHost(context.Background(), "host-a")
	if err != nil {
		t.Fatalf("GetCallbacksForHost: %v", err)
	}
	if len(callbacks) != 1 || callbacks[0].OperationID != 999 {
		t.Fatalf("GetCallbacksForHost = %+v; want cross-operation callback kept", callbacks)
	}
}

func TestHostMethodsResolveCurrentOperationFromWhoami(t *testing.T) {
	var callbackQueries []v4GQLRequest
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		if strings.Contains(req.Query, "whoami") {
			v4WriteData(w, map[string]interface{}{
				"whoami": map[string]interface{}{
					"status": "success", "error": nil, "user_id": 1, "username": "alice",
					"admin": false, "active": true, "current_operation_id": 7,
					"current_operation": "GOAD_LAB", "auth_method": "api", "scopes": []string{"*"},
				},
			})
			return
		}
		callbackQueries = append(callbackQueries, req)
		cb := map[string]interface{}{
			"id": 10, "display_id": 42, "host": "host-a", "os": "Linux", "ip": "10.0.0.5",
			"architecture": "amd64", "operation_id": 7, "last_checkin": "2026-01-01T00:00:00",
		}
		v4WriteData(w, map[string]interface{}{"callback": []interface{}{cb}})
	})

	// GetHosts with 0 resolves the current operation via whoami and filters.
	if _, err := client.GetHosts(context.Background(), 0); err != nil {
		t.Fatalf("GetHosts: %v", err)
	}
	if len(callbackQueries) != 1 || callbackQueries[0].Variables["operation_id"] != float64(7) {
		t.Fatalf("callback query operation scope = %+v", callbackQueries)
	}

	// GetHostByID is unfiltered and uses the cached operation without whoami.
	if _, err := client.GetHostByID(context.Background(), 42); err != nil {
		t.Fatalf("GetHostByID: %v", err)
	}
	if len(callbackQueries) != 2 {
		t.Fatalf("callback queries = %d; want 2", len(callbackQueries))
	}
	if _, ok := callbackQueries[1].Variables["operation_id"]; ok {
		t.Fatalf("GetHostByID must not send local operation_id: %+v", callbackQueries[1].Variables)
	}
}

func TestContainersUseV4ArgumentsAndOutputs(t *testing.T) {
	var queries []string
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		queries = append(queries, req.Query+"|"+mustJSON(req.Variables))
		switch {
		case strings.Contains(req.Query, "containerListFiles"):
			v4WriteData(w, map[string]interface{}{
				"containerListFiles": map[string]interface{}{
					"status": "success", "error": nil, "files": []string{"a.txt"}, "folders": []string{"sub"},
				},
			})
		case strings.Contains(req.Query, "containerDownloadFile"):
			if req.Variables["filename"] != "/etc/x" {
				t.Fatalf("download variables = %+v", req.Variables)
			}
			v4WriteData(w, map[string]interface{}{
				"containerDownloadFile": map[string]interface{}{
					"status": "success", "error": nil, "data": base64.StdEncoding.EncodeToString([]byte("hello")),
					"filename": "x", "version": nil,
				},
			})
		case strings.Contains(req.Query, "containerWriteFile"):
			if req.Variables["file_path"] != "/tmp/x" || req.Variables["data"] != base64.StdEncoding.EncodeToString([]byte("hi")) {
				t.Fatalf("write variables = %+v", req.Variables)
			}
			v4WriteData(w, map[string]interface{}{
				"containerWriteFile": map[string]interface{}{"status": "success", "error": nil, "filename": "x", "version": nil},
			})
		case strings.Contains(req.Query, "containerRemoveFile"):
			if req.Variables["filename"] != "/tmp/x" {
				t.Fatalf("remove variables = %+v", req.Variables)
			}
			v4WriteData(w, map[string]interface{}{
				"containerRemoveFile": map[string]interface{}{"status": "success", "error": nil},
			})
		default:
			t.Fatalf("unexpected query: %s", req.Query)
		}
	})

	files, err := client.ContainerListFiles(context.Background(), "c", "/")
	if err != nil {
		t.Fatalf("ContainerListFiles: %v", err)
	}
	if len(files) != 2 || files[0].Name != "a.txt" || files[0].IsDir || files[1].Name != "sub" || !files[1].IsDir {
		t.Fatalf("files = %+v", files)
	}
	data, err := client.ContainerDownloadFile(context.Background(), "c", "/etc/x")
	if err != nil || string(data) != "hello" {
		t.Fatalf("ContainerDownloadFile: %q %v", data, err)
	}
	if err := client.ContainerWriteFile(context.Background(), "c", "/tmp/x", []byte("hi")); err != nil {
		t.Fatalf("ContainerWriteFile: %v", err)
	}
	if err := client.ContainerRemoveFile(context.Background(), "c", "/tmp/x"); err != nil {
		t.Fatalf("ContainerRemoveFile: %v", err)
	}
	if len(queries) != 4 {
		t.Fatalf("queries = %+v", queries)
	}
}

func mustJSON(v interface{}) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestProxyResolvesCallbackPortAndUsesAction(t *testing.T) {
	var actionRequests []v4GQLRequest
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		switch {
		case strings.Contains(req.Query, "callbackport("):
			v4WriteData(w, map[string]interface{}{
				"callbackport": []interface{}{map[string]interface{}{
					"id": 55, "callback_id": 9, "task_id": 7, "local_port": 1080, "remote_port": 0,
					"remote_ip": "1.2.3.4", "port_type": "socks", "operation_id": 1, "deleted": false,
				}},
			})
		case strings.Contains(req.Query, "toggleProxy"):
			actionRequests = append(actionRequests, req)
			v4WriteData(w, map[string]interface{}{"toggleProxy": map[string]interface{}{"status": "success", "error": nil}})
		case strings.Contains(req.Query, "testProxy"):
			actionRequests = append(actionRequests, req)
			v4WriteData(w, map[string]interface{}{"testProxy": map[string]interface{}{"status": "success", "error": nil}})
		default:
			t.Fatalf("unexpected query: %s", req.Query)
		}
	})

	client.SetCurrentOperation(1)
	proxy, err := client.ToggleProxy(context.Background(), 123, 1080, true)
	if err != nil {
		t.Fatalf("ToggleProxy: %v", err)
	}
	if proxy == nil || proxy.ID != 55 || proxy.Port != 1080 || !proxy.Active || proxy.Deleted {
		t.Fatalf("proxy = %+v", proxy)
	}
	if len(actionRequests) != 1 || actionRequests[0].Variables["callbackport_id"] != float64(55) || actionRequests[0].Variables["action"] != "start" {
		t.Fatalf("toggle action = %+v", actionRequests)
	}

	result, err := client.TestProxy(context.Background(), 42, 1080, "https://example.com")
	if err != nil {
		t.Fatalf("TestProxy: %v", err)
	}
	if result == nil || !result.IsSuccessful() {
		t.Fatalf("result = %+v", result)
	}
	if len(actionRequests) != 2 || actionRequests[1].Variables["callbackport_id"] != float64(55) {
		t.Fatalf("test action = %+v", actionRequests)
	}
	if strings.Contains(actionRequests[1].Query, "target_url") {
		t.Fatalf("testProxy query must not send target_url: %s", actionRequests[1].Query)
	}
}

func TestBlocklistResolvesNameAndCommandIDs(t *testing.T) {
	var actionRequests []v4GQLRequest
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		switch {
		case strings.Contains(req.Query, "disabledcommandsprofile"):
			v4WriteData(w, map[string]interface{}{
				"disabledcommandsprofile": []interface{}{map[string]interface{}{
					"id": 123, "name": "list1", "command_id": 5, "operation_id": 1,
				}},
			})
		case strings.Contains(req.Query, "deleteBlockListEntry"):
			actionRequests = append(actionRequests, req)
			v4WriteData(w, map[string]interface{}{
				"deleteBlockListEntry": map[string]interface{}{
					"status": "success", "error": nil, "name": "list1", "deleted_ids": []int{123},
				},
			})
		case strings.Contains(req.Query, "deleteBlockList"):
			actionRequests = append(actionRequests, req)
			v4WriteData(w, map[string]interface{}{
				"deleteBlockList": map[string]interface{}{"status": "success", "error": nil, "name": "list1"},
			})
		default:
			t.Fatalf("unexpected query: %s", req.Query)
		}
	})

	client.SetCurrentOperation(1)
	resp, err := client.DeleteBlockList(context.Background(), 123)
	if err != nil || !resp.IsSuccessful() {
		t.Fatalf("DeleteBlockList: %+v %v", resp, err)
	}
	if len(actionRequests) != 1 || actionRequests[0].Variables["name"] != "list1" {
		t.Fatalf("blocklist action = %+v", actionRequests)
	}
	if strings.Contains(actionRequests[0].Query, "blocklist_id") {
		t.Fatalf("must not use legacy blocklist_id: %s", actionRequests[0].Query)
	}

	entryResp, err := client.DeleteBlockListEntry(context.Background(), []int{123})
	if err != nil || !entryResp.IsSuccessful() || entryResp.DeletedCount != 1 {
		t.Fatalf("DeleteBlockListEntry: %+v %v", entryResp, err)
	}
	if len(actionRequests) != 2 || actionRequests[1].Variables["name"] != "list1" {
		t.Fatalf("entry action = %+v", actionRequests)
	}
	entries, _ := actionRequests[1].Variables["entries"].([]interface{})
	if len(entries) != 1 || entries[0] != float64(5) {
		t.Fatalf("entry command IDs = %#v", actionRequests[1].Variables["entries"])
	}
}

func TestGenerateReportFlatArgumentsAndRedirectOutput(t *testing.T) {
	var reportRequest v4GQLRequest
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		switch {
		case strings.Contains(req.Query, "generateReport"):
			reportRequest = req
			v4WriteData(w, map[string]interface{}{
				"generateReport": map[string]interface{}{"status": "success", "error": nil},
			})
		case strings.Contains(req.Query, "payload(where: {uuid:"):
			v4WriteData(w, map[string]interface{}{
				"payload": []interface{}{map[string]interface{}{"uuid": "payload-uuid", "operation_id": 1}},
			})
		case strings.Contains(req.Query, "redirectRules"):
			v4WriteData(w, map[string]interface{}{
				"redirectRules": map[string]interface{}{
					"status": "success", "error": nil,
					"output": "#Redirect Rules Check for http\nrule line\n#Failed Redirect Rules for https\n#error text\n",
				},
			})
		default:
			t.Fatalf("unexpected query: %s", req.Query)
		}
	})

	client.SetCurrentOperation(1)
	overall := false
	includeOutput := true
	resp, err := client.GenerateReport(context.Background(), &types.GenerateReportRequest{
		OperationID:         1,
		IncludeMITRE:        true,
		ExcludedUsers:       "u1",
		ExcludedHosts:       "h1",
		ExcludedIDs:         "1,2",
		IncludeMITREOverall: &overall,
		IncludeOutput:       &includeOutput,
	})
	if err != nil || resp.Status != "success" {
		t.Fatalf("GenerateReport: %+v %v", resp, err)
	}
	if strings.Contains(reportRequest.Query, "generateReport(input:") {
		t.Fatalf("must use flat v4 arguments: %s", reportRequest.Query)
	}
	if reportRequest.Variables["outputFormat"] != "json" ||
		reportRequest.Variables["includeMITREPerTask"] != true ||
		reportRequest.Variables["includeMITREOverall"] != false ||
		reportRequest.Variables["excludedUsers"] != "u1" ||
		reportRequest.Variables["includeOutput"] != true {
		t.Fatalf("report variables = %+v", reportRequest.Variables)
	}

	rules, err := client.GetRedirectRules(context.Background(), "payload-uuid")
	if err != nil {
		t.Fatalf("GetRedirectRules: %v", err)
	}
	if len(rules) != 2 || rules[0].C2Profile != "http" || !strings.Contains(rules[0].Rule, "rule line") ||
		rules[1].C2Profile != "https" || !strings.Contains(rules[1].Rule, "error text") {
		t.Fatalf("rules = %+v", rules)
	}
}

func TestCustomBrowserExportUsesFlatV4Arguments(t *testing.T) {
	var captured v4GQLRequest
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		captured = v4DecodeGQL(t, r)
		v4WriteData(w, map[string]interface{}{
			"custombrowserExportFunction": map[string]interface{}{"status": "success", "error": nil},
		})
	})

	client.SetCurrentOperation(1)
	resp, err := client.CustomBrowserExport(context.Background(), &types.CustomBrowserExportRequest{
		OperationID: 1,
		ScriptName:  "tree-type",
		Parameters: map[string]interface{}{
			"host": "host-a", "path": "/tmp", "callback_group": "group-a",
		},
	})
	if err != nil || resp.Status != "success" {
		t.Fatalf("CustomBrowserExport: %+v %v", resp, err)
	}
	if strings.Contains(captured.Query, "input:") {
		t.Fatalf("must not send input wrapper: %s", captured.Query)
	}
	if captured.Variables["tree_type"] != "tree-type" || captured.Variables["host"] != "host-a" ||
		captured.Variables["path"] != "/tmp" || captured.Variables["callback_group"] != "group-a" {
		t.Fatalf("variables = %+v", captured.Variables)
	}
}

func TestDynamicQueryUsesMutationsAndParsesJSONB(t *testing.T) {
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		if strings.Contains(req.Query, "callback(where:") {
			v4WriteData(w, map[string]interface{}{
				"callback": []interface{}{map[string]interface{}{"display_id": 7, "operation_id": 1}},
			})
			return
		}
		if !strings.HasPrefix(strings.TrimSpace(req.Query), "mutation") {
			t.Fatalf("expected mutation, got %s", req.Query)
		}
		switch {
		case strings.Contains(req.Query, "dynamicQueryFunction"):
			v4WriteData(w, map[string]interface{}{
				"dynamicQueryFunction": map[string]interface{}{
					"status": "success", "parameter_name": "p", "error": nil, "choices": nil,
					"complex_choices": []interface{}{map[string]interface{}{"display_value": "Display", "value": "val"}},
				},
			})
		case strings.Contains(req.Query, "dynamicQueryBuildParameterFunction"):
			v4WriteData(w, map[string]interface{}{
				"dynamicQueryBuildParameterFunction": map[string]interface{}{
					"status": "success", "parameter_name": "p", "error": nil,
					"choices": []string{"a", "b"}, "complex_choices": nil,
				},
			})
		case strings.Contains(req.Query, "typedarrayParseFunction"):
			arr, _ := req.Variables["input_array"].([]interface{})
			if len(arr) != 1 || arr[0] != "input" {
				t.Fatalf("input_array = %#v", req.Variables["input_array"])
			}
			v4WriteData(w, map[string]interface{}{
				"typedarrayParseFunction": map[string]interface{}{
					"status": "success", "error": nil, "typed_array": []interface{}{map[string]interface{}{"k": "v"}},
				},
			})
		default:
			t.Fatalf("unexpected query: %s", req.Query)
		}
	})

	client.SetCurrentOperation(1)
	resp, err := client.DynamicQueryFunction(context.Background(), "cmd", "p", "apollo", 7, map[string]interface{}{"x": "y"})
	if err != nil {
		t.Fatalf("DynamicQueryFunction: %v", err)
	}
	if len(resp.Choices) != 1 {
		t.Fatalf("choices = %+v", resp.Choices)
	}
	choice, _ := resp.Choices[0].(map[string]interface{})
	if choice["display_value"] != "Display" || choice["value"] != "val" {
		t.Fatalf("choice = %#v", resp.Choices[0])
	}

	buildResp, err := client.DynamicBuildParameter(context.Background(), "apollo", "p", "Linux", nil)
	if err != nil || len(buildResp.Choices) != 2 {
		t.Fatalf("DynamicBuildParameter: %+v %v", buildResp, err)
	}

	parsed, err := client.TypedArrayParseFunction(context.Background(), "cmd", "p", "apollo", 7, "input")
	if err != nil || len(parsed.ParsedArray) != 1 {
		t.Fatalf("TypedArrayParseFunction: %+v %v", parsed, err)
	}
}

func TestUtilityV4Outputs(t *testing.T) {
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		switch {
		case strings.Contains(req.Query, "createRandom"):
			if strings.Contains(req.Query, "random_string") {
				t.Fatalf("createRandom must select random, not random_string: %s", req.Query)
			}
			v4WriteData(w, map[string]interface{}{
				"createRandom": map[string]interface{}{"status": "success", "error": nil, "random": "abc123"},
			})
		case strings.Contains(req.Query, "configCheck"):
			if strings.Contains(req.Query, "valid") || strings.Contains(req.Query, "message") {
				t.Fatalf("configCheck selects invalid fields: %s", req.Query)
			}
			v4WriteData(w, map[string]interface{}{
				"configCheck": map[string]interface{}{"status": "success", "error": nil, "output": "all good"},
			})
		default:
			t.Fatalf("unexpected query: %s", req.Query)
		}
	})

	random, err := client.CreateRandom(context.Background(), "%s", 4)
	if err != nil || random.RandomString != "abc123" {
		t.Fatalf("CreateRandom: %+v %v", random, err)
	}
	check, err := client.ConfigCheck(context.Background(), "payload-uuid")
	if err != nil || !check.IsValid() || check.Message != "all good" {
		t.Fatalf("ConfigCheck: %+v %v", check, err)
	}
}

func TestEventingV4Contracts(t *testing.T) {
	var captured = map[string]v4GQLRequest{}
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		key := ""
		switch {
		case strings.Contains(req.Query, "eventingTriggerManualBulk"):
			key = "bulk"
			v4WriteData(w, map[string]interface{}{"eventingTriggerManualBulk": map[string]interface{}{"status": "success", "error": nil}})
		case strings.Contains(req.Query, "eventingTriggerManual"):
			key = "manual"
			v4WriteData(w, map[string]interface{}{"eventingTriggerManual": map[string]interface{}{"status": "success", "error": nil}})
		case strings.Contains(req.Query, "eventingTriggerKeyword"):
			key = "keyword"
			v4WriteData(w, map[string]interface{}{"eventingTriggerKeyword": map[string]interface{}{"status": "success", "error": nil}})
		case strings.Contains(req.Query, "eventingTriggerCancel"):
			key = "cancel"
			v4WriteData(w, map[string]interface{}{"eventingTriggerCancel": map[string]interface{}{"status": "success", "error": nil}})
		case strings.Contains(req.Query, "eventingTriggerRetryFromStep"):
			key = "retryFromStep"
			v4WriteData(w, map[string]interface{}{"eventingTriggerRetryFromStep": map[string]interface{}{"status": "success", "error": nil}})
		case strings.Contains(req.Query, "eventingTriggerRetry"):
			key = "retry"
			v4WriteData(w, map[string]interface{}{"eventingTriggerRetry": map[string]interface{}{"status": "success", "error": nil}})
		case strings.Contains(req.Query, "eventingTriggerRunAgain"):
			key = "runAgain"
			v4WriteData(w, map[string]interface{}{"eventingTriggerRunAgain": map[string]interface{}{"status": "success", "error": nil}})
		case strings.Contains(req.Query, "eventingTriggerUpdate"):
			key = "update"
			v4WriteData(w, map[string]interface{}{"eventingTriggerUpdate": map[string]interface{}{"status": "success", "error": nil}})
		case strings.Contains(req.Query, "eventingExportWorkflow"):
			key = "export"
			v4WriteData(w, map[string]interface{}{"eventingExportWorkflow": map[string]interface{}{
				"status": "success", "error": nil, "workflow": `{"name":"wf","trigger":"manual"}`,
			}})
		case strings.Contains(req.Query, "containerDownloadFile"):
			v4WriteData(w, map[string]interface{}{"containerDownloadFile": map[string]interface{}{
				"status": "success", "error": nil, "data": base64.StdEncoding.EncodeToString([]byte(`{"name":"imported"}`)),
				"filename": "w.json", "version": nil,
			}})
		case strings.Contains(req.Query, "eventingImportContainerWorkflow"):
			key = "import"
			v4WriteData(w, map[string]interface{}{"eventingImportContainerWorkflow": map[string]interface{}{
				"status": "success", "error": nil, "eventgroup_id": 33,
			}})
		case strings.Contains(req.Query, "eventingTestFile"):
			key = "testFile"
			v4WriteData(w, map[string]interface{}{"eventingTestFile": map[string]interface{}{
				"status": "success", "error": nil, "parsed_workflow": map[string]interface{}{"name": "x"}, "formatted_output": "formatted",
			}})
		case strings.Contains(req.Query, "updateEventGroupApproval"):
			key = "approval"
			v4WriteData(w, map[string]interface{}{"updateEventGroupApproval": map[string]interface{}{"status": "success", "error": nil}})
		case strings.Contains(req.Query, "sendExternalWebhook"):
			key = "webhook"
			v4WriteData(w, map[string]interface{}{"sendExternalWebhook": map[string]interface{}{"status": "success", "error": nil}})
		case strings.Contains(req.Query, "consumingServicesTestWebhook"):
			key = "consumingWebhook"
			v4WriteData(w, map[string]interface{}{"consumingServicesTestWebhook": map[string]interface{}{"status": "success", "error": nil}})
		case strings.Contains(req.Query, "consumingServicesTestLog"):
			key = "consumingLog"
			v4WriteData(w, map[string]interface{}{"consumingServicesTestLog": map[string]interface{}{"status": "success", "error": nil}})
		default:
			t.Fatalf("unexpected query: %s", req.Query)
		}
		captured[key] = req
	})

	client.SetCurrentOperation(1)
	ctx := context.Background()
	if _, err := client.EventingTriggerManual(ctx, 5, 0, map[string]interface{}{"a": "b"}); err != nil {
		t.Fatalf("EventingTriggerManual: %v", err)
	}
	if captured["manual"].Variables["eventgroup_id"] != float64(5) {
		t.Fatalf("manual vars = %+v", captured["manual"].Variables)
	}
	if env, _ := captured["manual"].Variables["env_data"].(map[string]interface{}); env["a"] != "b" {
		t.Fatalf("manual env_data = %#v", captured["manual"].Variables["env_data"])
	}

	if _, err := client.EventingTriggerManualBulk(ctx, 5, []int{1, 2}, map[string]interface{}{"x": "y"}); err != nil {
		t.Fatalf("EventingTriggerManualBulk: %v", err)
	}
	if captured["bulk"].Variables["trigger_context_type"] != "callback_display_id" {
		t.Fatalf("bulk vars = %+v", captured["bulk"].Variables)
	}
	if ids, _ := captured["bulk"].Variables["trigger_context_ids"].([]interface{}); len(ids) != 2 || ids[0] != float64(1) {
		t.Fatalf("bulk ids = %#v", captured["bulk"].Variables["trigger_context_ids"])
	}

	if _, err := client.EventingTriggerKeyword(ctx, "scan", 0, map[string]interface{}{"k": "v"}); err != nil {
		t.Fatalf("EventingTriggerKeyword: %v", err)
	}
	if data, _ := captured["keyword"].Variables["keywordEnvData"].(map[string]interface{}); data["k"] != "v" {
		t.Fatalf("keyword vars = %+v", captured["keyword"].Variables)
	}

	if _, err := client.EventingTriggerCancel(ctx, 99); err != nil {
		t.Fatalf("EventingTriggerCancel: %v", err)
	}
	if captured["cancel"].Variables["eventgroupinstance_id"] != float64(99) || strings.Contains(captured["cancel"].Query, "execution_id") {
		t.Fatalf("cancel = %+v", captured["cancel"])
	}
	if _, err := client.EventingTriggerRetry(ctx, 99); err != nil {
		t.Fatalf("EventingTriggerRetry: %v", err)
	}
	if captured["retry"].Variables["eventgroupinstance_id"] != float64(99) {
		t.Fatalf("retry vars = %+v", captured["retry"].Variables)
	}
	if _, err := client.EventingTriggerRunAgain(ctx, 99); err != nil {
		t.Fatalf("EventingTriggerRunAgain: %v", err)
	}
	if captured["runAgain"].Variables["eventgroupinstance_id"] != float64(99) {
		t.Fatalf("runAgain vars = %+v", captured["runAgain"].Variables)
	}
	if _, err := client.EventingTriggerRetryFromStep(ctx, 88, 1); err != nil {
		t.Fatalf("EventingTriggerRetryFromStep: %v", err)
	}
	if captured["retryFromStep"].Variables["eventstepinstance_id"] != float64(88) ||
		captured["retryFromStep"].Variables["retry_all_groups"] != true {
		t.Fatalf("retryFromStep vars = %+v", captured["retryFromStep"].Variables)
	}

	if _, err := client.EventingTriggerUpdate(ctx, 7, "new-name", "desc", v4BoolPtr(true), nil, nil, nil, []string{"kw"}); err != nil {
		t.Fatalf("EventingTriggerUpdate: %v", err)
	}
	if captured["update"].Variables["eventgroup_id"] != float64(7) || captured["update"].Variables["active"] != true {
		t.Fatalf("update vars = %+v", captured["update"].Variables)
	}
	updatedConfig, _ := captured["update"].Variables["updated_config"].(string)
	if !strings.Contains(updatedConfig, "new-name") || !strings.Contains(updatedConfig, "kw") {
		t.Fatalf("updated_config = %q", updatedConfig)
	}

	exported, err := client.EventingExportWorkflow(ctx, 7)
	if err != nil {
		t.Fatalf("EventingExportWorkflow: %v", err)
	}
	if exported.WorkflowName != "wf" || exported.Workflow == "" || exported.Definition == nil {
		t.Fatalf("exported = %+v", exported)
	}
	if captured["export"].Variables["include_steps"] != true || captured["export"].Variables["output_format"] != "json" {
		t.Fatalf("export vars = %+v", captured["export"].Variables)
	}

	imported, err := client.EventingImportContainerWorkflow(ctx, "container", "w.json", 1)
	if err != nil || imported.WorkflowID != 33 {
		t.Fatalf("EventingImportContainerWorkflow: %+v %v", imported, err)
	}
	if captured["import"].Variables["contents"] != `{"name":"imported"}` ||
		captured["import"].Variables["container_name"] != "container" {
		t.Fatalf("import vars = %+v", captured["import"].Variables)
	}

	tested, err := client.EventingTestFile(ctx, `{"name":"x"}`, map[string]interface{}{"output_format": "json"})
	if err != nil || !tested.Valid || tested.Message != "formatted" {
		t.Fatalf("EventingTestFile: %+v %v", tested, err)
	}
	if captured["testFile"].Variables["output_format"] != "json" ||
		captured["testFile"].Variables["file_contents"] != `{"name":"x"}` {
		t.Fatalf("testFile vars = %+v", captured["testFile"].Variables)
	}

	if _, err := client.UpdateEventGroupApproval(ctx, 12, true, "ok"); err != nil {
		t.Fatalf("UpdateEventGroupApproval: %v", err)
	}
	if captured["approval"].Variables["eventgroupapproval_id"] != float64(12) ||
		captured["approval"].Variables["approved"] != true {
		t.Fatalf("approval vars = %+v", captured["approval"].Variables)
	}

	if _, err := client.SendExternalWebhook(ctx, "https://example.com/hook", "POST", map[string]string{"X-Test": "1"}, map[string]interface{}{"foo": "bar"}); err != nil {
		t.Fatalf("SendExternalWebhook: %v", err)
	}
	if captured["webhook"].Variables["webhook_type"] != "new_custom" {
		t.Fatalf("webhook vars = %+v", captured["webhook"].Variables)
	}
	whData, _ := captured["webhook"].Variables["webhook_data"].(map[string]interface{})
	if whData["url"] != "https://example.com/hook" || whData["method"] != "POST" || whData["headers"] == "" || whData["body"] == "" {
		t.Fatalf("webhook_data = %#v", captured["webhook"].Variables["webhook_data"])
	}

	if _, err := client.ConsumingServicesTestWebhook(ctx, "new_callback", nil); err != nil {
		t.Fatalf("ConsumingServicesTestWebhook: %v", err)
	}
	if captured["consumingWebhook"].Variables["service_type"] != "new_callback" {
		t.Fatalf("consumingWebhook vars = %+v", captured["consumingWebhook"].Variables)
	}
	if _, err := client.ConsumingServicesTestLog(ctx, "callback", nil); err != nil {
		t.Fatalf("ConsumingServicesTestLog: %v", err)
	}
	if captured["consumingLog"].Variables["service_type"] != "callback" {
		t.Fatalf("consumingLog vars = %+v", captured["consumingLog"].Variables)
	}
}

func TestEventingTestFileReadsLocalFile(t *testing.T) {
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		if req.Variables["file_contents"] != `{"name":"local"}` {
			t.Fatalf("file_contents = %#v", req.Variables["file_contents"])
		}
		v4WriteData(w, map[string]interface{}{
			"eventingTestFile": map[string]interface{}{"status": "success", "error": nil, "parsed_workflow": map[string]interface{}{}, "formatted_output": "ok"},
		})
	})

	dir := t.TempDir()
	path := dir + "/workflow.json"
	if err := os.WriteFile(path, []byte(`{"name":"local"}`), 0o600); err != nil {
		t.Fatalf("write temp file: %v", err)
	}
	resp, err := client.EventingTestFile(context.Background(), path, nil)
	if err != nil || !resp.Valid {
		t.Fatalf("EventingTestFile: %+v %v", resp, err)
	}
}

func TestEventingTestFileTreatsNonFilePathAsContents(t *testing.T) {
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		if req.Variables["file_contents"] != `{"name":"inline"}` {
			t.Fatalf("file_contents = %#v", req.Variables["file_contents"])
		}
		v4WriteData(w, map[string]interface{}{
			"eventingTestFile": map[string]interface{}{"status": "success", "error": nil, "parsed_workflow": map[string]interface{}{}, "formatted_output": "ok"},
		})
	})

	if _, err := client.EventingTestFile(context.Background(), `{"name":"inline"}`, nil); err != nil {
		t.Fatalf("EventingTestFile: %v", err)
	}
}

func TestOperationOwnedNestedFieldsRemainPopulatedWithoutScopedFilters(t *testing.T) {
	ctx := context.Background()
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		if _, ok := req.Variables["operation_id"]; ok {
			t.Fatalf("query must not send local operation_id variable: %+v", req)
		}
		if strings.Contains(req.Query, "operation_id: {_eq: $operation_id}") {
			t.Fatalf("query must not locally filter by operation_id: %s", req.Query)
		}
		switch {
		case strings.Contains(req.Query, "createCredential("):
			v4WriteData(w, map[string]interface{}{
				"createCredential": map[string]interface{}{"status": "success", "error": nil, "id": 5},
			})
		case strings.Contains(req.Query, "credential(where: {id: {_eq: $id}})"):
			v4WriteData(w, map[string]interface{}{
				"credential": []interface{}{map[string]interface{}{
					"id": 5, "type": "plaintext", "account": "alice", "realm": "lab",
					"credential_text": "secret", "comment": "created", "operation_id": 7, "operator_id": 2,
					"timestamp": "2026-01-01T00:00:00", "deleted": false, "metadata": nil,
				}},
			})
		case strings.Contains(req.Query, "loadedcommands("):
			v4WriteData(w, map[string]interface{}{
				"loadedcommands": []interface{}{map[string]interface{}{
					"id": 1, "command_id": 10, "callback_id": 5, "operator_id": 2, "version": 1,
					"callback": map[string]interface{}{"operation_id": 7},
					"command": map[string]interface{}{
						"id": 10, "cmd": "ps", "payload_type_id": 3, "description": "list",
						"help_cmd": "ps", "version": 1, "author": "test", "script_only": false,
						"payloadtype": map[string]interface{}{"name": "poseidon"},
					},
				}},
			})
		case strings.Contains(req.Query, "callbacktoken(where: {callback_id: {_eq: $callback_id}}"):
			v4WriteData(w, map[string]interface{}{
				"callbacktoken": []interface{}{map[string]interface{}{
					"id": 2, "callback_id": 5, "token_id": 9,
					"callback": map[string]interface{}{"operation_id": 7},
				}},
			})
		case strings.Contains(req.Query, "attacktask("):
			v4WriteData(w, map[string]interface{}{
				"attacktask": []interface{}{map[string]interface{}{
					"id": 3, "attack_id": 4, "task_id": 12,
					"task": map[string]interface{}{"operation_id": 7},
				}},
			})
		case strings.Contains(req.Query, "buildparameterinstance(order_by:"):
			v4WriteData(w, map[string]interface{}{
				"buildparameterinstance": []interface{}{map[string]interface{}{
					"id": 4, "payload_id": 11, "build_parameter_id": 6, "value": "v",
					"creation_time": "2026-01-01T00:00:00",
					"payload":       map[string]interface{}{"id": 11, "operation_id": 7},
				}},
			})
		case strings.Contains(req.Query, "buildparameterinstance(where: {payload_id: {_eq: $payload_id}}"):
			v4WriteData(w, map[string]interface{}{
				"buildparameterinstance": []interface{}{map[string]interface{}{
					"id": 4, "payload_id": 11, "build_parameter_id": 6, "value": "v",
					"creation_time": "2026-01-01T00:00:00",
					"payload":       map[string]interface{}{"id": 11, "operation_id": 7},
					"buildparameter": map[string]interface{}{
						"id": 6, "name": "param", "payload_type_id": 3, "description": "d",
						"parameter_type": "String", "required": true, "default_value": "", "group_name": "g",
					},
				}},
			})
		default:
			t.Fatalf("unexpected query: %s", req.Query)
		}
	})

	cred, err := client.CreateCredential(ctx, &types.CreateCredentialRequest{
		Type: "plaintext", Account: "alice", Realm: "lab", Credential: "secret",
	})
	if err != nil {
		t.Fatalf("CreateCredential: %v", err)
	}
	if cred.ID != 5 || cred.OperationID != 7 {
		t.Fatalf("CreateCredential = %+v; want id 5, operation_id 7", cred)
	}

	cmds, err := client.GetLoadedCommands(ctx, 5)
	if err != nil {
		t.Fatalf("GetLoadedCommands: %v", err)
	}
	if len(cmds) != 1 || cmds[0].OperationID != 7 {
		t.Fatalf("GetLoadedCommands = %+v; want operation_id 7", cmds)
	}

	tokens, err := client.GetCallbackTokensByCallback(ctx, 5)
	if err != nil {
		t.Fatalf("GetCallbackTokensByCallback: %v", err)
	}
	if len(tokens) != 1 || tokens[0].OperationID != 7 {
		t.Fatalf("GetCallbackTokensByCallback = %+v; want operation_id 7", tokens)
	}

	attacks, err := client.GetAttackByTask(ctx, 12)
	if err != nil {
		t.Fatalf("GetAttackByTask: %v", err)
	}
	if len(attacks) != 1 || attacks[0].OperationID != 7 {
		t.Fatalf("GetAttackByTask = %+v; want operation_id 7", attacks)
	}

	allInstances, err := client.GetBuildParameterInstances(ctx)
	if err != nil {
		t.Fatalf("GetBuildParameterInstances: %v", err)
	}
	if len(allInstances) != 1 || allInstances[0].Payload == nil || allInstances[0].Payload.OperationID != 7 {
		t.Fatalf("GetBuildParameterInstances = %+v; want payload operation_id 7", allInstances)
	}

	payloadInstances, err := client.GetBuildParameterInstancesByPayload(ctx, 11)
	if err != nil {
		t.Fatalf("GetBuildParameterInstancesByPayload: %v", err)
	}
	if len(payloadInstances) != 1 || payloadInstances[0].Payload == nil || payloadInstances[0].Payload.ID != 11 || payloadInstances[0].Payload.OperationID != 7 {
		t.Fatalf("GetBuildParameterInstancesByPayload = %+v; want payload id 11, operation_id 7", payloadInstances)
	}
	if payloadInstances[0].BuildParameter == nil || payloadInstances[0].BuildParameter.Name != "param" {
		t.Fatalf("GetBuildParameterInstancesByPayload buildparameter = %+v", payloadInstances[0].BuildParameter)
	}
}

func TestWrapActionErrorClassifiesMissingResources(t *testing.T) {
	cases := []struct {
		name    string
		message string
		want    error
	}{
		{"callback not found", "update failed: Failed to get callback: operation failed", ErrNotFound},
		{"credential not found", "Failed to get credential: operation failed", ErrNotFound},
		{"tag type not found", "Failed to fetch tagtype: sql: no rows in result set: operation failed", ErrNotFound},
		{"other action failure", "permission denied", ErrOperationFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := wrapActionError("TestAction", tc.message)
			if !errors.Is(err, tc.want) {
				t.Fatalf("wrapActionError(%q) = %v, want %v", tc.message, err, tc.want)
			}
		})
	}
}
