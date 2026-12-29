package mythic

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAuthHeadersBearerOnly(t *testing.T) {
	headers := AuthHeaders("mtk_example", "")
	if headers["Authorization"] != "Bearer mtk_example" {
		t.Fatalf("api token header = %v", headers)
	}
	if _, ok := headers["apitoken"]; ok {
		t.Fatal("apitoken header must not be set")
	}

	headers = AuthHeaders("mtk_example", "jwt-access")
	if headers["Authorization"] != "Bearer jwt-access" {
		t.Fatalf("access token should win, got %v", headers)
	}
}

func TestWebhookEndpointStripsV14Prefix(t *testing.T) {
	cases := map[string]string{
		"api/v1.4/create_task_webhook": "create_task_webhook",
		"/api/v1.4/tag_create_webhook": "tag_create_webhook",
		"create_task_webhook":          "create_task_webhook",
		"/task_upload_file_webhook":    "task_upload_file_webhook",
	}
	for in, want := range cases {
		if got := WebhookEndpoint(in); got != want {
			t.Errorf("WebhookEndpoint(%q)=%q want %q", in, got, want)
		}
	}
}

func TestDirectDownloadURL(t *testing.T) {
	client, err := NewClient(&Config{
		ServerURL: "https://mythic.example:7443",
		APIToken:  "mtk_test",
		SSL:       true,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer client.Close()

	got := client.directDownloadURL("abc-uuid")
	want := "https://mythic.example:7443/direct/download/abc-uuid"
	if got != want {
		t.Fatalf("directDownloadURL = %q want %q", got, want)
	}
}

func TestGetMeUsesWhoamiNotRestMe(t *testing.T) {
	var sawMe, sawWhoami bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/me" {
			sawMe = true
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodPost || !strings.HasPrefix(r.URL.Path, "/graphql") {
			http.NotFound(w, r)
			return
		}
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "whoami") {
			sawWhoami = true
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": map[string]any{
				"whoami": map[string]any{
					"status":               "success",
					"error":                nil,
					"user_id":              1,
					"username":             "mythic_admin",
					"admin":                true,
					"active":               true,
					"current_operation_id": 1,
					"current_operation":    "Default",
					"auth_method":          "api",
					"scopes":               []string{"*"},
				},
			},
		})
	}))
	defer srv.Close()

	client, err := NewClient(&Config{ServerURL: srv.URL, APIToken: "mtk_test", SSL: false})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer client.Close()

	op, err := client.GetMe(context.Background())
	if err != nil {
		t.Fatalf("GetMe: %v", err)
	}
	if sawMe {
		t.Fatal("GetMe must not call GET /me")
	}
	if !sawWhoami {
		t.Fatal("GetMe must query GraphQL whoami")
	}
	if op.ID != 1 || op.Username != "mythic_admin" || !op.Admin {
		t.Fatalf("operator = %+v", op)
	}
	if op.CurrentOperation == nil || op.CurrentOperation.ID != 1 {
		t.Fatalf("current operation = %+v", op.CurrentOperation)
	}
}

func TestDownloadFileUsesDirectDownloadWithBearer(t *testing.T) {
	var legacy bool
	var authHeader string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/files/download") || strings.HasPrefix(r.URL.Path, "/api/") {
			legacy = true
			http.NotFound(w, r)
			return
		}
		authHeader = r.Header.Get("Authorization")
		if strings.HasPrefix(r.URL.Path, "/graphql") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":{"filemeta":[{"id":1,"agent_file_id":"file-uuid","operation_id":1,"complete":true}]}}`))
			return
		}
		if r.URL.Path == "/direct/download/file-uuid" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("mcp-smoke-test"))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	client, err := NewClient(&Config{ServerURL: srv.URL, APIToken: "mtk_test", SSL: false})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer client.Close()

	client.SetCurrentOperation(1)
	data, err := client.DownloadFile(context.Background(), "file-uuid")
	if err != nil {
		t.Fatalf("DownloadFile: %v", err)
	}
	if legacy {
		t.Fatal("DownloadFile must not call legacy download path")
	}
	if authHeader != "Bearer mtk_test" {
		t.Fatalf("Authorization = %q", authHeader)
	}
	if string(data) != "mcp-smoke-test" {
		t.Fatalf("body = %q", data)
	}
}

func TestUploadFileUsesUnprefixedRouteAndBearer(t *testing.T) {
	var path, authHeader, apiTokenHeader string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		authHeader = r.Header.Get("Authorization")
		apiTokenHeader = r.Header.Get("apitoken")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"success","agent_file_id":"uploaded-uuid"}`))
	}))
	defer srv.Close()

	client, err := NewClient(&Config{ServerURL: srv.URL, APIToken: "mtk_test", SSL: false})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer client.Close()

	client.SetCurrentOperation(1)
	id, err := client.UploadFile(context.Background(), "a.txt", []byte("data"))
	if err != nil {
		t.Fatalf("UploadFile: %v", err)
	}
	if id != "uploaded-uuid" {
		t.Fatalf("id = %q", id)
	}
	if path != "/task_upload_file_webhook" {
		t.Fatalf("path = %q", path)
	}
	if authHeader != "Bearer mtk_test" || apiTokenHeader != "" {
		t.Fatalf("auth headers: Authorization=%q apitoken=%q", authHeader, apiTokenHeader)
	}
}

func TestIssueTaskUsesDisplayIDs(t *testing.T) {
	var webhookBody string
	var webhookPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/create_task_webhook" {
			webhookPath = r.URL.Path
			b, _ := io.ReadAll(r.Body)
			webhookBody = string(b)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"success","id":1,"display_id":42}`))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/graphql") {
			body, _ := io.ReadAll(r.Body)
			w.Header().Set("Content-Type", "application/json")
			if strings.Contains(string(body), "callback(where:") {
				_, _ = w.Write([]byte(`{"data":{"callback":[{"display_id":7,"operation_id":1}]}}`))
				return
			}
			_, _ = w.Write([]byte(`{"data":{"task":[{"id":1,"display_id":42,"operation_id":1,"command_name":"whoami","status":"submitted","timestamp":"2026-01-01T00:00:00","callback_id":7,"callback":{"display_id":7}}]}}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	client, err := NewClient(&Config{ServerURL: srv.URL, APIToken: "mtk_test", SSL: false})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer client.Close()

	callbackDisplayID := 7
	parentDisplayID := 5
	client.SetCurrentOperation(1)
	task, err := client.IssueTask(context.Background(), &TaskRequest{
		CallbackID:   &callbackDisplayID,
		ParentTaskID: &parentDisplayID,
		Command:      "whoami",
		Params:       "",
	})
	if err != nil {
		t.Fatalf("IssueTask: %v", err)
	}
	if task.DisplayID != 42 {
		t.Fatalf("task = %+v", task)
	}
	if webhookPath != "/create_task_webhook" {
		t.Fatalf("webhook path = %q", webhookPath)
	}
	for _, want := range []string{`"callback_display_id":7`, `"parent_task_display_id":5`} {
		if !strings.Contains(webhookBody, want) {
			t.Errorf("webhook body %s missing %s", webhookBody, want)
		}
	}
	if strings.Contains(webhookBody, `"callback_id"`) {
		t.Errorf("webhook body %s must not use legacy callback_id", webhookBody)
	}
}

func TestCreateAPITokenWithOptions(t *testing.T) {
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"createAPIToken":{"status":"success","error":null,"id":9,"token_value":"mtk_secret","name":"test","operation_id":3,"operator_id":1,"token_type":"api","scopes":["task.read"]}}}`))
	}))
	defer srv.Close()

	client, err := NewClient(&Config{ServerURL: srv.URL, APIToken: "mtk_test", SSL: false})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer client.Close()

	client.SetCurrentOperation(3)
	tok, err := client.CreateAPITokenWithOptions(context.Background(), &CreateAPITokenOptions{
		OperationID: 3,
		Name:        "test",
		Scopes:      []string{"task.read"},
	})
	if err != nil {
		t.Fatalf("CreateAPITokenWithOptions: %v", err)
	}
	if tok.ID != 9 || tok.TokenValue != "mtk_secret" || tok.OperationID != 3 || len(tok.Scopes) != 1 || tok.Scopes[0] != "task.read" {
		t.Fatalf("token = %+v", tok)
	}
	for _, want := range []string{"createAPIToken", "operation_id", "scopes", "name"} {
		if !strings.Contains(body, want) {
			t.Errorf("request body %s missing %s", body, want)
		}
	}
	if strings.Contains(body, "token_type:") || strings.Contains(body, "$token_type") {
		t.Errorf("request body %s must not send legacy token_type argument", body)
	}
}
