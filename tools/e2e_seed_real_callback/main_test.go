package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic"
	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
)

func TestSelectPayloadTypeForOS(t *testing.T) {
	available := map[string]bool{"apollo": true, "poseidon": true}
	supported := map[string][]string{
		"apollo":   {"Windows"},
		"poseidon": {"Linux", "macOS"},
	}

	if name, ok := selectPayloadTypeForOS(available, supported, "Linux"); !ok || name != "poseidon" {
		t.Fatalf("Linux selection = %q, %v; want poseidon, true", name, ok)
	}
	if name, ok := selectPayloadTypeForOS(available, supported, "macOS"); !ok || name != "poseidon" {
		t.Fatalf("macOS selection = %q, %v; want poseidon, true", name, ok)
	}
	if name, ok := selectPayloadTypeForOS(available, supported, "Windows"); !ok || name != "apollo" {
		t.Fatalf("Windows selection = %q, %v; want apollo, true", name, ok)
	}
	if name, ok := selectPayloadTypeForOS(available, supported, "FreeBSD"); ok {
		t.Fatalf("FreeBSD selection = %q, %v; want false", name, ok)
	}
}

func TestSelectPayloadTypeForOSPrefersSupportedOthers(t *testing.T) {
	available := map[string]bool{"acme": true}
	supported := map[string][]string{"acme": {"Linux"}}

	if name, ok := selectPayloadTypeForOS(available, supported, "Linux"); !ok || name != "acme" {
		t.Fatalf("selection = %q, %v; want acme, true", name, ok)
	}
}

func TestSelectPayloadTypeFallback(t *testing.T) {
	available := map[string]bool{"apollo": true, "poseidon": true}
	if name, ok := selectPayloadTypeFallback(available, "Linux"); !ok || name != "poseidon" {
		t.Fatalf("Linux fallback = %q, %v; want poseidon, true", name, ok)
	}
	if name, ok := selectPayloadTypeFallback(available, "Windows"); !ok || name != "apollo" {
		t.Fatalf("Windows fallback = %q, %v; want apollo, true", name, ok)
	}
	if name, ok := selectPayloadTypeFallback(map[string]bool{"apollo": true}, "Linux"); ok {
		t.Fatalf("Apollo-only Linux fallback = %q, %v; want false", name, ok)
	}
}

func TestResolveCallbackTarget(t *testing.T) {
	t.Setenv("MYTHIC_CALLBACK_HOST", "")
	t.Setenv("MYTHIC_CALLBACK_PORT", "")
	host, port, err := resolveCallbackTarget()
	if err != nil {
		t.Fatalf("default resolveCallbackTarget: %v", err)
	}
	if host != "http://127.0.0.1" || port != 80 {
		t.Fatalf("defaults = %q:%d; want http://127.0.0.1:80", host, port)
	}

	t.Setenv("MYTHIC_CALLBACK_HOST", "https://mythic.example")
	t.Setenv("MYTHIC_CALLBACK_PORT", "8443")
	host, port, err = resolveCallbackTarget()
	if err != nil {
		t.Fatalf("override resolveCallbackTarget: %v", err)
	}
	if host != "https://mythic.example" || port != 8443 {
		t.Fatalf("overrides = %q:%d; want https://mythic.example:8443", host, port)
	}

	for _, badHost := range []string{"127.0.0.1", "https://127.0.0.1:7443", "https://127.0.0.1/path"} {
		t.Setenv("MYTHIC_CALLBACK_HOST", badHost)
		t.Setenv("MYTHIC_CALLBACK_PORT", "80")
		if _, _, err := resolveCallbackTarget(); err == nil {
			t.Fatalf("resolveCallbackTarget(%q) succeeded; want error", badHost)
		}
	}

	t.Setenv("MYTHIC_CALLBACK_HOST", "http://127.0.0.1")
	t.Setenv("MYTHIC_CALLBACK_PORT", "not-a-port")
	if _, _, err := resolveCallbackTarget(); err == nil {
		t.Fatal("invalid MYTHIC_CALLBACK_PORT should fail")
	}
}

func TestParseJSONStringList(t *testing.T) {
	got := parseJSONStringList([]interface{}{"Linux", "macOS"})
	if len(got) != 2 || got[0] != "Linux" || got[1] != "macOS" {
		t.Fatalf("parse []interface{} = %v", got)
	}
	got = parseJSONStringList(`["Windows"]`)
	if len(got) != 1 || got[0] != "Windows" {
		t.Fatalf("parse string = %v", got)
	}
	if got := parseJSONStringList(nil); len(got) != 0 {
		t.Fatalf("parse nil = %v", got)
	}
}

func TestSelectPayloadTypeForOSPrefersRunningContainer(t *testing.T) {
	available := map[string]bool{"apollo": true, "poseidon": true, "acme": true}
	running := map[string]bool{"apollo": false, "poseidon": false, "acme": true}
	supported := map[string][]string{
		"apollo":   {"Linux"},
		"poseidon": {"Linux"},
		"acme":     {"Linux"},
	}

	if name, ok := selectPayloadTypeForOSWithRunning(available, running, supported, "Linux"); !ok || name != "acme" {
		t.Fatalf("running selection = %q, %v; want acme, true", name, ok)
	}
	// With no running candidates, keep the normal preference order.
	if name, ok := selectPayloadTypeForOSWithRunning(available, map[string]bool{}, supported, "Linux"); !ok || name != "poseidon" {
		t.Fatalf("fallback selection = %q, %v; want poseidon, true", name, ok)
	}
}

func TestLoadSeedAuthConfigTokenMode(t *testing.T) {
	t.Setenv("MYTHIC_URL", " https://mythic.example:7443 ")
	t.Setenv("MYTHIC_USERNAME", "")
	t.Setenv("MYTHIC_PASSWORD", "")
	t.Setenv("MYTHIC_API_TOKEN", "  mtk_fake_placeholder_token  ")
	t.Setenv("MYTHIC_EXPECTED_OPERATION", "")

	cfg, err := loadSeedAuthConfig()
	if err != nil {
		t.Fatalf("loadSeedAuthConfig() error = %v; want nil", err)
	}
	if cfg.AuthMode != seedAuthModeTokenOnly {
		t.Fatalf("AuthMode = %q; want %q", cfg.AuthMode, seedAuthModeTokenOnly)
	}
	if cfg.ClientConfig == nil {
		t.Fatal("ClientConfig is nil")
	}
	if cfg.ClientConfig.APIToken != "mtk_fake_placeholder_token" {
		t.Fatalf("APIToken not trimmed/set correctly")
	}
	if cfg.ClientConfig.ServerURL != "https://mythic.example:7443" {
		t.Fatalf("ServerURL = %q; want https://mythic.example:7443", cfg.ClientConfig.ServerURL)
	}
	if cfg.ClientConfig.Username != "" || cfg.ClientConfig.Password != "" {
		t.Fatalf("token mode must not populate username/password: %+v", cfg.ClientConfig)
	}
	if !cfg.ClientConfig.SSL || !cfg.ClientConfig.SkipTLSVerify {
		t.Fatalf("SSL/SkipTLSVerify = %v/%v; want true/true", cfg.ClientConfig.SSL, cfg.ClientConfig.SkipTLSVerify)
	}
	if cfg.ClientConfig.Timeout != 30*time.Second {
		t.Fatalf("Timeout = %v; want 30s", cfg.ClientConfig.Timeout)
	}
}

func TestBuildSeedAuthConfigTokenModeIgnoresPassword(t *testing.T) {
	cfg, err := buildSeedAuthConfig(
		"https://mythic.example:7443",
		"ignored_user",
		"fake-placeholder-password",
		"mtk_fake_placeholder_token",
	)
	if err != nil {
		t.Fatalf("buildSeedAuthConfig() error = %v; want nil", err)
	}
	if cfg.AuthMode != seedAuthModeTokenOnly {
		t.Fatalf("AuthMode = %q; want %q", cfg.AuthMode, seedAuthModeTokenOnly)
	}
	if cfg.ClientConfig.APIToken == "" {
		t.Fatal("APIToken must be set in token mode")
	}
	if cfg.ClientConfig.Username != "" || cfg.ClientConfig.Password != "" {
		t.Fatalf("token mode must ignore username/password: %+v", cfg.ClientConfig)
	}
}

func TestBuildSeedAuthConfigPasswordMode(t *testing.T) {
	cfg, err := buildSeedAuthConfig(
		"https://mythic.example:7443",
		"",
		"fake-placeholder-password",
		"   ",
	)
	if err != nil {
		t.Fatalf("buildSeedAuthConfig() error = %v; want nil", err)
	}
	if cfg.AuthMode != seedAuthModePassword {
		t.Fatalf("AuthMode = %q; want %q", cfg.AuthMode, seedAuthModePassword)
	}
	if cfg.ClientConfig.APIToken != "" {
		t.Fatal("password mode must not set APIToken")
	}
	if cfg.ClientConfig.Username != "mythic_admin" {
		t.Fatalf("Username = %q; want default mythic_admin", cfg.ClientConfig.Username)
	}
	if cfg.ClientConfig.Password != "fake-placeholder-password" {
		t.Fatal("Password not set correctly")
	}
	if !cfg.ClientConfig.SSL || !cfg.ClientConfig.SkipTLSVerify {
		t.Fatalf("SSL/SkipTLSVerify = %v/%v; want true/true", cfg.ClientConfig.SSL, cfg.ClientConfig.SkipTLSVerify)
	}
	if cfg.ClientConfig.Timeout != 30*time.Second {
		t.Fatalf("Timeout = %v; want 30s", cfg.ClientConfig.Timeout)
	}

	custom, err := buildSeedAuthConfig("https://mythic.example", "operator1", "fake-placeholder-password", "")
	if err != nil {
		t.Fatalf("buildSeedAuthConfig(custom username) error = %v", err)
	}
	if custom.ClientConfig.Username != "operator1" {
		t.Fatalf("Username = %q; want operator1", custom.ClientConfig.Username)
	}
}

func TestBuildSeedAuthConfigValidation(t *testing.T) {
	if _, err := buildSeedAuthConfig("", "user", "", ""); err == nil {
		t.Fatal("missing password and token should fail")
	}
	if _, err := buildSeedAuthConfig("", "user", "pw", ""); err != nil {
		t.Fatalf("password mode with removed MYTHIC_EXPECTED_OPERATION env should succeed, got %v", err)
	}
	if _, err := buildSeedAuthConfig("", "", "", "mtk_fake"); err != nil {
		t.Fatalf("token mode with removed MYTHIC_EXPECTED_OPERATION env should succeed, got %v", err)
	}
	if _, err := buildSeedAuthConfig("https://mythic.example", "user", "pw", "   "); err != nil {
		t.Fatalf("whitespace-only token should fall back to password mode, got %v", err)
	}
}

func TestAuthenticateSeedClientRejectsNilInputs(t *testing.T) {
	ctx := context.Background()
	if err := authenticateSeedClient(ctx, nil, &seedAuthConfig{AuthMode: seedAuthModeTokenOnly}); err == nil {
		t.Fatal("nil client should fail")
	}
	client, err := mythic.NewClient(&mythic.Config{ServerURL: "https://mythic.invalid", APIToken: "mtk_fake", SSL: false})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer client.Close()
	if err := authenticateSeedClient(ctx, client, nil); err == nil {
		t.Fatal("nil auth config should fail")
	}
}

func TestVerifyCurrentOperation(t *testing.T) {
	// The removed/ignored MYTHIC_EXPECTED_OPERATION value must not affect
	// current-operation resolution; whoami is authoritative.
	t.Setenv("MYTHIC_EXPECTED_OPERATION", "OTHER_OP")

	var sawMutation bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query string `json:"query"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Query == "" || !contains(req.Query, "whoami") {
			sawMutation = true
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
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
					"current_operation_id": 2,
					"current_operation":    "GOAD_LAB",
					"auth_method":          "api",
					"scopes":               []string{"*"},
				},
			},
		})
	}))
	defer srv.Close()

	client, err := mythic.NewClient(&mythic.Config{ServerURL: srv.URL, APIToken: "mtk_test", SSL: false})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer client.Close()

	opID, opName, err := verifyCurrentOperation(context.Background(), client)
	if err != nil {
		t.Fatalf("verifyCurrentOperation failed to resolve current operation: %v", err)
	}
	if opID != 2 {
		t.Fatalf("operation ID = %d; want 2", opID)
	}
	if opName != "GOAD_LAB" {
		t.Fatalf("operation name = %q; want GOAD_LAB", opName)
	}
	if sawMutation {
		t.Fatal("verifyCurrentOperation must not call mutation/switch operations")
	}
}

func TestVerifyCurrentOperationRejectsInvalidWhoami(t *testing.T) {
	cases := []struct {
		name   string
		whoami map[string]any
	}{
		{
			name: "missing_current_operation",
			whoami: map[string]any{
				"status": "success", "error": nil, "user_id": 1, "username": "mythic_admin",
				"admin": true, "active": true, "current_operation_id": 0, "current_operation": "",
			},
		},
		{
			name: "non_positive_current_operation_id",
			whoami: map[string]any{
				"status": "success", "error": nil, "user_id": 1, "username": "mythic_admin",
				"admin": true, "active": true, "current_operation_id": -1, "current_operation": "GOAD_LAB",
			},
		},
		{
			name: "whoami_failure",
			whoami: map[string]any{
				"status": "error", "error": "authentication failed",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var sawMutation bool
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req struct {
					Query string `json:"query"`
				}
				_ = json.NewDecoder(r.Body).Decode(&req)
				if req.Query == "" || !contains(req.Query, "whoami") {
					sawMutation = true
					http.Error(w, "unexpected request", http.StatusBadRequest)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{
					"data": map[string]any{"whoami": tc.whoami},
				})
			}))
			defer srv.Close()

			client, err := mythic.NewClient(&mythic.Config{ServerURL: srv.URL, APIToken: "mtk_test", SSL: false})
			if err != nil {
				t.Fatalf("NewClient: %v", err)
			}
			defer client.Close()

			if opID, opName, err := verifyCurrentOperation(context.Background(), client); err == nil {
				t.Fatalf("verifyCurrentOperation = (%d, %q, nil); want error", opID, opName)
			}
			if sawMutation {
				t.Fatal("verifyCurrentOperation must not call mutation/switch operations")
			}
		})
	}
}

func TestFilterCallbacksByOperation(t *testing.T) {
	callbacks := []*types.Callback{
		nil,
		{DisplayID: 1, OperationID: 2},
		{DisplayID: 2, OperationID: 3},
		{DisplayID: 3, OperationID: 2},
		{DisplayID: 4, OperationID: 0},
	}
	got := filterCallbacksByOperation(callbacks, 2)
	if len(got) != 2 || got[0].DisplayID != 1 || got[1].DisplayID != 3 {
		t.Fatalf("filtered callbacks = %+v; want display IDs 1 and 3", got)
	}
	if got := filterCallbacksByOperation(callbacks, 99); len(got) != 0 {
		t.Fatalf("filtered callbacks for other operation = %+v; want empty", got)
	}
}

func TestBuildParametersForSeed(t *testing.T) {
	params := []*types.BuildParameterType{
		{Name: "array", ParameterType: "Array", DefaultValue: `["a","b"]`, Required: true},
		{Name: "typedarray", ParameterType: "TypedArray", DefaultValue: `[["k",1],["v",2]]`, Required: true},
		{Name: "bool_true", ParameterType: "Boolean", DefaultValue: `TRUE`, Required: true},
		{Name: "bool_false", ParameterType: "Boolean", DefaultValue: `0`, Required: true},
		{Name: "int", ParameterType: "Number", DefaultValue: `42`, Required: true},
		{Name: "float", ParameterType: "Number", DefaultValue: `3.5`, Required: true},
		{Name: "choose_default", ParameterType: "ChooseOne", DefaultValue: `second`, Required: true},
		{Name: "choose_required", ParameterType: "ChooseOne", Choices: `["first","second"]`, Required: true},
		{Name: "text", ParameterType: "String", DefaultValue: `hello`, Required: true},
		{Name: "bad_array", ParameterType: "Array", DefaultValue: `not-json`, Required: true},
		{Name: "optional_blank", ParameterType: "String", Required: false},
		{Name: "required_bool", ParameterType: "Boolean", Required: true},
		{Name: "required_number", ParameterType: "Number", Required: true},
		{Name: "arch", ParameterType: "String", Required: true},
		nil,
	}

	got := buildParametersForSeed(params)

	want := map[string]interface{}{
		"array":           []interface{}{"a", "b"},
		"typedarray":      [][]interface{}{{"k", float64(1)}, {"v", float64(2)}},
		"bool_true":       true,
		"bool_false":      false,
		"int":             42,
		"float":           float64(3.5),
		"choose_default":  "second",
		"choose_required": "first",
		"text":            "hello",
		"required_bool":   false,
		"required_number": 0,
		"arch":            "x64",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("buildParametersForSeed() = %#v; want %#v", got, want)
	}
	if _, ok := got["bad_array"]; ok {
		t.Fatal("malformed array default should be omitted")
	}
	if _, ok := got["optional_blank"]; ok {
		t.Fatal("optional blank parameter should be omitted")
	}
}

func TestPlanSeedReuseReusesEnoughActiveSeedCallbacks(t *testing.T) {
	active := []*types.Callback{
		{DisplayID: 5, Active: true, OperationID: 10, Description: "operator callback"},
		{DisplayID: 9, Active: true, OperationID: 10, Description: seedPayloadMarker},
		{DisplayID: 10, Active: true, OperationID: 10, Payload: &types.CallbackPayload{UUID: "seed-uuid", Description: "other"}},
		{DisplayID: 11, Active: true, OperationID: 10, Description: "other operation", Payload: &types.CallbackPayload{UUID: "seed-uuid"}},
		{DisplayID: 12, Active: false, OperationID: 10, Description: seedPayloadMarker},
	}
	// Callback 11 is in another operation; ensure it is excluded.
	active[3].OperationID = 99
	plan := planSeedReuse(active, 10, map[string]bool{"seed-uuid": true}, nil)
	if !plan.Reused {
		t.Fatalf("plan.Reused = false; want true")
	}
	if plan.NeedLaunch != 0 {
		t.Fatalf("plan.NeedLaunch = %d; want 0", plan.NeedLaunch)
	}
	if len(plan.Callbacks) != 2 || plan.Callbacks[0].DisplayID != 10 || plan.Callbacks[1].DisplayID != 9 {
		t.Fatalf("plan.Callbacks = %+v; want display IDs 10 then 9", plan.Callbacks)
	}
}

func TestPlanSeedReuseLaunchesMissingCallbacks(t *testing.T) {
	oneSeed := []*types.Callback{
		{DisplayID: 9, Active: true, OperationID: 10, Description: seedPayloadMarker},
		{DisplayID: 10, Active: false, OperationID: 10, Description: seedPayloadMarker},
	}
	plan := planSeedReuse(oneSeed, 10, nil, nil)
	if plan.Reused || plan.NeedLaunch != 1 || len(plan.Callbacks) != 1 {
		t.Fatalf("one-callback plan = %+v; want Reused=false NeedLaunch=1 len=1", plan)
	}
	plan = planSeedReuse([]*types.Callback{
		{DisplayID: 1, Active: true, OperationID: 10, Description: "unrelated"},
	}, 10, nil, nil)
	if plan.Reused || plan.NeedLaunch != 2 || len(plan.Callbacks) != 0 {
		t.Fatalf("zero-callback plan = %+v; want Reused=false NeedLaunch=2 len=0", plan)
	}
}

func TestFindSeedPayloadFromCallbacks(t *testing.T) {
	payloads := []*types.Payload{
		{ID: 5, UUID: "linked-edited-desc", OperationID: 10, BuildPhase: "success", Description: "Edited by test"},
		{ID: 8, UUID: "other-op", OperationID: 99, BuildPhase: "success", Description: "Edited by test"},
		{ID: 9, UUID: "deleted", OperationID: 10, BuildPhase: "success", Description: "Edited by test", Deleted: true},
		{ID: 10, UUID: "building", OperationID: 10, BuildPhase: "building", Description: "Edited by test"},
	}
	byUUID := map[string]*types.Payload{}
	for _, p := range payloads {
		byUUID[p.UUID] = p
	}
	callbacks := []*types.Callback{
		{DisplayID: 1, Active: true, OperationID: 10, Description: "unrelated", Payload: &types.CallbackPayload{UUID: "unrelated"}},
		{DisplayID: 2, Active: true, OperationID: 10, Description: seedPayloadMarker, Payload: &types.CallbackPayload{UUID: "linked-edited-desc"}},
		{DisplayID: 3, Active: true, OperationID: 99, Description: seedPayloadMarker, Payload: &types.CallbackPayload{UUID: "other-op"}},
		{DisplayID: 4, Active: true, OperationID: 10, Description: seedPayloadMarker, Payload: &types.CallbackPayload{UUID: "deleted"}},
		{DisplayID: 5, Active: true, OperationID: 10, Description: seedPayloadMarker, Payload: &types.CallbackPayload{UUID: "building"}},
		{DisplayID: 6, Active: false, OperationID: 10, Description: seedPayloadMarker, Payload: &types.CallbackPayload{UUID: "linked-edited-desc"}},
	}
	got := findSeedPayloadFromCallbacks(callbacks, 10, byUUID, nil)
	if got == nil || got.UUID != "linked-edited-desc" {
		t.Fatalf("findSeedPayloadFromCallbacks = %+v; want linked-edited-desc", got)
	}
	if got := findSeedPayloadFromCallbacks(callbacks, 77, byUUID, nil); got != nil {
		t.Fatalf("findSeedPayloadFromCallbacks for empty operation = %+v; want nil", got)
	}
}

func TestFindReusableSeedPayload(t *testing.T) {
	payloads := []*types.Payload{
		{ID: 1, UUID: "old", OperationID: 10, BuildPhase: "success", Description: seedPayloadMarker},
		{ID: 2, UUID: "new", OperationID: 10, BuildPhase: "success", Description: seedPayloadMarker},
		{ID: 3, UUID: "error", OperationID: 10, BuildPhase: "error", Description: seedPayloadMarker},
		{ID: 4, UUID: "deleted", OperationID: 10, BuildPhase: "success", Deleted: true, Description: seedPayloadMarker},
		{ID: 5, UUID: "other-op", OperationID: 99, BuildPhase: "success", Description: seedPayloadMarker},
		{ID: 6, UUID: "unmarked", OperationID: 10, BuildPhase: "success", Description: "operator payload"},
	}
	got := findReusableSeedPayload(payloads, 10)
	if got == nil || got.UUID != "new" {
		t.Fatalf("findReusableSeedPayload = %+v; want newest success seed payload (new)", got)
	}
	if got := findReusableSeedPayload(payloads, 77); got != nil {
		t.Fatalf("findReusableSeedPayload for empty operation = %+v; want nil", got)
	}
	markers := seedPayloadMarkerUUIDs(payloads, 10)
	for _, uuid := range []string{"old", "new", "error", "deleted"} {
		if !markers[uuid] {
			t.Fatalf("seedPayloadMarkerUUIDs missing %q: %v", uuid, markers)
		}
	}
	if markers["other-op"] || markers["unmarked"] {
		t.Fatalf("seedPayloadMarkerUUIDs included out-of-scope payload: %v", markers)
	}
}

func TestSeedCapabilitySelection(t *testing.T) {
	loaded := map[string]bool{"ps": true, "shell": true, "screencapture": true, "keylog": true}
	if got := firstLoadedCommand(loaded, "ps"); got != "ps" {
		t.Fatalf("firstLoadedCommand ps = %q", got)
	}
	if got := firstLoadedCommand(loaded, "screenshot", "screencapture"); got != "screencapture" {
		t.Fatalf("firstLoadedCommand screenshot = %q", got)
	}
	if got := firstLoadedCommand(map[string]bool{"shell": true}, "ps"); got != "" {
		t.Fatalf("firstLoadedCommand missing = %q; want empty", got)
	}
	linuxUser := &types.Callback{OS: "Linux", User: "flandre"}
	if !keylogRequiresRoot(linuxUser) {
		t.Fatal("Linux non-root callback should report keylog requires root")
	}
	if keylogRequiresRoot(&types.Callback{OS: "Linux", User: "root"}) {
		t.Fatal("Linux root callback should not require root capability skip")
	}
	if keylogRequiresRoot(&types.Callback{OS: "Windows", User: "vagrant"}) {
		t.Fatal("Windows callback should not be classified as Linux-root-gated")
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
