package mythic

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
)

func TestConcurrentAuthSnapshotWithTokenRefresh(t *testing.T) {
	var refreshCalls int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/refresh":
			atomic.AddInt64(&refreshCalls, 1)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"access_token":  "rotated-access",
				"refresh_token": "rotated-refresh",
				"user": map[string]interface{}{
					"user_id": 1, "username": "claude", "current_operation_id": 1, "current_operation": "OP",
				},
			})
		case "/graphql/":
			v4DecodeGQL(t, r)
			v4WriteData(w, map[string]interface{}{"callback": []interface{}{}})
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			http.Error(w, "unexpected", http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	client, err := NewClient(&Config{
		ServerURL:    srv.URL,
		APIToken:     "mtk_test",
		AccessToken:  "access-0",
		RefreshToken: "refresh-0",
		SSL:          false,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer client.Close()
	client.SetCurrentOperation(1)

	ctx := context.Background()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				_ = client.GetConfig()
				_ = client.getAuthHeaders()
				_ = client.IsAuthenticated()
				_, _ = client.ExecuteRawGraphQL(ctx, `query { callback(where: {operation_id: {_eq: 1}}) { id } }`, nil)
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for j := 0; j < 20; j++ {
			if err := client.RefreshAccessToken(ctx); err != nil {
				t.Errorf("RefreshAccessToken: %v", err)
				return
			}
		}
	}()
	wg.Wait()

	if atomic.LoadInt64(&refreshCalls) == 0 {
		t.Fatal("refresh endpoint was never called")
	}
}

func TestZeroOrMissingOperationIDRowsKept(t *testing.T) {
	ctx := context.Background()
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		if strings.Contains(req.Query, "whoami") {
			t.Fatalf("unfiltered queries must not call whoami: %s", req.Query)
		}
		switch v4RootField(req.Query) {
		case "callback":
			v4WriteData(w, map[string]interface{}{
				"callback": []interface{}{map[string]interface{}{
					"id": 5, "display_id": 5, "host": "h", "operation_id": 0,
				}},
			})
		case "task":
			v4WriteData(w, map[string]interface{}{
				"task": []interface{}{map[string]interface{}{
					"id": 5, "display_id": 5, "operation_id": 0,
					"callback": map[string]interface{}{"display_id": 5},
				}},
			})
		case "filemeta":
			v4WriteData(w, map[string]interface{}{
				"filemeta": []interface{}{map[string]interface{}{
					"id": 5, "agent_file_id": "uuid", "operation_id": 0,
				}},
			})
		case "response":
			v4WriteData(w, map[string]interface{}{
				"response": []interface{}{map[string]interface{}{
					"id": 5, "task_id": 1, "operation_id": 0, "response_text": "x",
				}},
			})
		default:
			t.Fatalf("unexpected query: %s", req.Query)
		}
	})
	client.SetCurrentOperation(1)

	callbacks, err := client.GetAllCallbacks(ctx)
	if err != nil {
		t.Fatalf("GetAllCallbacks: %v", err)
	}
	if len(callbacks) != 1 || callbacks[0].OperationID != 0 {
		t.Fatalf("GetAllCallbacks returned %+v; want 1 row with operation_id 0", callbacks)
	}

	if cb, err := client.GetCallbackByID(ctx, 5); err != nil || cb.ID != 5 {
		t.Fatalf("GetCallbackByID = %+v, %v; want callback 5", cb, err)
	}
	if task, err := client.GetTask(ctx, 5); err != nil || task.ID != 5 {
		t.Fatalf("GetTask = %+v, %v; want task 5", task, err)
	}
	if file, err := client.GetFileByID(ctx, "uuid"); err != nil || file.ID != 5 {
		t.Fatalf("GetFileByID = %+v, %v; want file 5", file, err)
	}
	if resp, err := client.GetResponseByID(ctx, 5); err != nil || resp.ID != 5 {
		t.Fatalf("GetResponseByID = %+v, %v; want response 5", resp, err)
	}
}

func TestUpdateTagTypeOmitsUnsupportedDeletedField(t *testing.T) {
	ctx := context.Background()
	var mu sync.Mutex
	var mutationReq v4GQLRequest
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		switch {
		case strings.Contains(req.Query, "update_tagtype"):
			mu.Lock()
			mutationReq = req
			mu.Unlock()
			v4WriteData(w, map[string]interface{}{
				"update_tagtype": map[string]interface{}{"affected_rows": 1},
			})
		case strings.Contains(req.Query, "tagtype("):
			row := map[string]interface{}{
				"id": 7, "name": "renamed", "description": "new desc", "color": "#00ff00",
				"operation_id": 1,
			}
			v4WriteData(w, map[string]interface{}{"tagtype": []interface{}{row}})
		default:
			t.Fatalf("unexpected query: %s", req.Query)
		}
	})
	client.SetCurrentOperation(1)

	name := "renamed"
	desc := "new desc"
	color := "#00ff00"
	tagType, err := client.UpdateTagType(ctx, &types.UpdateTagTypeRequest{
		ID: 7, Name: &name, Description: &desc, Color: &color,
	})
	if err != nil {
		t.Fatalf("UpdateTagType: %v", err)
	}
	if tagType == nil || tagType.ID != 7 || tagType.Name != name || tagType.Description != desc || tagType.Color != color {
		t.Fatalf("tagType = %+v", tagType)
	}
	mu.Lock()
	recorded := mutationReq
	mu.Unlock()
	if recorded.Query == "" {
		t.Fatal("update_tagtype mutation was not issued")
	}
	if strings.Contains(recorded.Query, "deleted") {
		t.Fatalf("mutation query must not send unsupported deleted field: %s", recorded.Query)
	}
	for _, want := range []string{"$name: String", "$description: String", "$color: String"} {
		if !strings.Contains(recorded.Query, want) {
			t.Fatalf("mutation query missing %s: %s", want, recorded.Query)
		}
	}
	if _, ok := recorded.Variables["deleted"]; ok {
		t.Fatalf("deleted variable must not be sent: %#v", recorded.Variables)
	}
}

func TestDeleteTagTypeUsesDeleteAction(t *testing.T) {
	ctx := context.Background()
	var sawDelete bool
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		switch {
		case strings.Contains(req.Query, "deleteTagtype"):
			sawDelete = true
			v4WriteData(w, map[string]interface{}{
				"deleteTagtype": map[string]interface{}{"status": "success", "error": ""},
			})
		case strings.Contains(req.Query, "tagtype("):
			v4WriteData(w, map[string]interface{}{
				"tagtype": []interface{}{map[string]interface{}{
					"id": 7, "name": "tag", "description": "d", "color": "#fff", "operation_id": 1,
				}},
			})
		default:
			t.Fatalf("unexpected query: %s", req.Query)
		}
	})
	client.SetCurrentOperation(1)

	if err := client.DeleteTagType(ctx, 7); err != nil {
		t.Fatalf("DeleteTagType: %v", err)
	}
	if !sawDelete {
		t.Fatal("DeleteTagType did not invoke the deleteTagtype action")
	}
}

func TestC2InstanceMutationsDoNotVerifyOperationOwnership(t *testing.T) {
	ctx := context.Background()
	var createCalls, importCalls int
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		field := v4RootField(req.Query)
		switch field {
		case "c2profileparametersinstance":
			t.Fatalf("C2 instance mutation must not run local ownership verification: %s", req.Query)
		case "createC2Instance":
			createCalls++
			if _, ok := req.Variables["operation_id"]; ok {
				t.Fatalf("createC2Instance must not send local operation_id: %+v", req.Variables)
			}
			v4WriteData(w, map[string]interface{}{
				"createC2Instance": map[string]interface{}{"status": "success", "error": ""},
			})
		case "importC2Instance":
			importCalls++
			if _, ok := req.Variables["operation_id"]; ok {
				t.Fatalf("importC2Instance must not send local operation_id: %+v", req.Variables)
			}
			v4WriteData(w, map[string]interface{}{
				"importC2Instance": map[string]interface{}{"status": "success", "error": ""},
			})
		default:
			t.Fatalf("unexpected query: %s", req.Query)
		}
	})
	client.SetCurrentOperation(1)

	if err := client.CreateC2Instance(ctx, &types.CreateC2InstanceRequest{
		C2ProfileID: 2, InstanceName: "inst", C2Instance: `{"callback_host":"http://127.0.0.1"}`,
	}); err != nil {
		t.Fatalf("CreateC2Instance: %v", err)
	}
	if err := client.ImportC2Instance(ctx, &types.ImportC2InstanceRequest{
		C2ProfileName: "http", InstanceName: "imported", C2Instance: `{"callback_host":"http://127.0.0.1"}`,
	}); err != nil {
		t.Fatalf("ImportC2Instance: %v", err)
	}
	if createCalls != 1 || importCalls != 1 {
		t.Fatalf("createCalls=%d importCalls=%d; want 1, 1", createCalls, importCalls)
	}
}
