package mythic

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

func TestZeroOrMissingOperationIDRejected(t *testing.T) {
	ctx := context.Background()
	client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
		req := v4DecodeGQL(t, r)
		switch {
		case strings.Contains(req.Query, "callback(") && strings.Contains(req.Query, "display_id: {_eq: $displayID}"):
			v4WriteData(w, map[string]interface{}{
				"callback": []interface{}{map[string]interface{}{
					"id": 5, "display_id": 5, "host": "h", "operation_id": 0,
				}},
			})
		case strings.Contains(req.Query, "callback("):
			v4WriteData(w, map[string]interface{}{
				"callback": []interface{}{map[string]interface{}{
					"id": 5, "display_id": 5, "host": "h", "operation_id": 0,
				}},
			})
		case strings.Contains(req.Query, "task("):
			v4WriteData(w, map[string]interface{}{
				"task": []interface{}{map[string]interface{}{
					"id": 5, "display_id": 5, "operation_id": 0,
					"callback": map[string]interface{}{"display_id": 5},
				}},
			})
		case strings.Contains(req.Query, "filemeta("):
			v4WriteData(w, map[string]interface{}{
				"filemeta": []interface{}{map[string]interface{}{
					"id": 5, "agent_file_id": "uuid", "operation_id": 0,
				}},
			})
		case strings.Contains(req.Query, "response("):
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
	if len(callbacks) != 0 {
		t.Fatalf("GetAllCallbacks returned %d rows with missing operation_id; want 0", len(callbacks))
	}

	for _, tc := range []struct {
		name string
		call func() error
	}{
		{"GetCallbackByID", func() error { _, err := client.GetCallbackByID(ctx, 5); return err }},
		{"GetTask", func() error { _, err := client.GetTask(ctx, 5); return err }},
		{"GetFileByID", func() error { _, err := client.GetFileByID(ctx, "uuid"); return err }},
		{"GetResponseByID", func() error { _, err := client.GetResponseByID(ctx, 5); return err }},
	} {
		err := tc.call()
		if !errors.Is(err, ErrPermissionDenied) && !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: error = %v; want ownership rejection", tc.name, err)
		}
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

func TestC2InstanceMutationsVerifyOperationOwnership(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name       string
		verifyRows []interface{}
		wantErr    bool
		call       func(*Client) error
	}{
		{
			name: "create verified in pinned operation",
			verifyRows: []interface{}{map[string]interface{}{
				"id": 10, "instance_name": "inst", "operation_id": 1,
			}},
			call: func(c *Client) error {
				return c.CreateC2Instance(ctx, &types.CreateC2InstanceRequest{
					C2ProfileID: 2, InstanceName: "inst", C2Instance: `{"callback_host":"http://127.0.0.1"}`,
				})
			},
		},
		{
			name:       "create fails closed when rows not in pinned operation",
			verifyRows: []interface{}{},
			wantErr:    true,
			call: func(c *Client) error {
				return c.CreateC2Instance(ctx, &types.CreateC2InstanceRequest{
					C2ProfileID: 2, InstanceName: "inst", C2Instance: `{"callback_host":"http://127.0.0.1"}`,
				})
			},
		},
		{
			name: "create fails closed when row reports another operation",
			verifyRows: []interface{}{map[string]interface{}{
				"id": 11, "instance_name": "inst", "operation_id": 0,
			}},
			wantErr: true,
			call: func(c *Client) error {
				return c.CreateC2Instance(ctx, &types.CreateC2InstanceRequest{
					C2ProfileID: 2, InstanceName: "inst", C2Instance: `{"callback_host":"http://127.0.0.1"}`,
				})
			},
		},
		{
			name: "import verified in pinned operation",
			verifyRows: []interface{}{map[string]interface{}{
				"id": 12, "instance_name": "imported", "operation_id": 1,
			}},
			call: func(c *Client) error {
				return c.ImportC2Instance(ctx, &types.ImportC2InstanceRequest{
					C2ProfileName: "http", InstanceName: "imported", C2Instance: `{"callback_host":"http://127.0.0.1"}`,
				})
			},
		},
		{
			name:       "import fails closed when rows not in pinned operation",
			verifyRows: []interface{}{},
			wantErr:    true,
			call: func(c *Client) error {
				return c.ImportC2Instance(ctx, &types.ImportC2InstanceRequest{
					C2ProfileName: "http", InstanceName: "imported", C2Instance: `{"callback_host":"http://127.0.0.1"}`,
				})
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var verified bool
			client := v4NewClient(t, func(w http.ResponseWriter, r *http.Request) {
				req := v4DecodeGQL(t, r)
				switch {
				case strings.Contains(req.Query, "c2profileparametersinstance"):
					verified = true
					if op := req.Variables["operation_id"]; op != float64(1) && op != 1 {
						t.Errorf("verification operation_id = %#v; want 1", op)
					}
					v4WriteData(w, map[string]interface{}{
						"c2profileparametersinstance": tc.verifyRows,
					})
				case strings.Contains(req.Query, "createC2Instance"):
					v4WriteData(w, map[string]interface{}{
						"createC2Instance": map[string]interface{}{"status": "success", "error": ""},
					})
				case strings.Contains(req.Query, "importC2Instance"):
					v4WriteData(w, map[string]interface{}{
						"importC2Instance": map[string]interface{}{"status": "success", "error": ""},
					})
				default:
					t.Fatalf("unexpected query: %s", req.Query)
				}
			})
			client.SetCurrentOperation(1)

			err := tc.call(client)
			if tc.wantErr {
				if !errors.Is(err, ErrPermissionDenied) {
					t.Fatalf("error = %v; want ErrPermissionDenied", err)
				}
			} else if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !verified {
				t.Fatal("C2 instance mutation did not verify persisted operation ownership")
			}
		})
	}
}
