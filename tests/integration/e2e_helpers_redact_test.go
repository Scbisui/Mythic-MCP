//go:build integration && e2e
// +build integration,e2e

package integration

import (
	"strings"
	"testing"
)

func TestRedactSensitiveData(t *testing.T) {
	input := map[string]interface{}{
		"token_id":      float64(7),
		"token_value":   "secret-token-value",
		"access_token":  "jwt-access-fixture",
		"refresh_token": "jwt-refresh-fixture",
		"password":      "pw-fixture-value",
		"api_token":     "api-token-fixture",
		"client_secret": "secret-fixture",
		"Authorization": "Bearer auth-fixture",
		"cookie":        "session=fixture",
		"nested": map[string]interface{}{
			"token": "nested-token",
			"safe":  "visible",
		},
		"items": []interface{}{
			map[string]interface{}{"password": "pw", "name": "alice"},
			map[string]interface{}{"name": "bob"},
		},
		"mcp_content": []interface{}{
			map[string]interface{}{"type": "text", "text": "token created: secret-token-value and jwt-access-fixture"},
		},
	}

	out := redactSensitiveJSON(input)
	for _, leaked := range []string{
		"secret-token-value", "jwt-access-fixture", "jwt-refresh-fixture", "pw-fixture-value", "api-token-fixture",
		"secret-fixture", "Bearer auth-fixture", "session=fixture", "nested-token", `"pw"`,
	} {
		if strings.Contains(out, leaked) {
			t.Fatalf("redacted output leaked %q:\n%s", leaked, out)
		}
	}
	for _, kept := range []string{`"token_id": 7`, `"name": "alice"`, `"name": "bob"`, `"safe": "visible"`, `[REDACTED]`, `"text": "token created: [REDACTED] and [REDACTED]"`} {
		if !strings.Contains(out, kept) {
			t.Fatalf("redacted output missing %q:\n%s", kept, out)
		}
	}
	if strings.Count(out, "[REDACTED]") < 9 {
		t.Fatalf("expected all sensitive fields masked, got:\n%s", out)
	}

	raw := redactRawJSON([]byte(`{"token_value":"raw-token-fixture","labels":[{"secret":"s"}]}`))
	if strings.Contains(raw, "raw-token-fixture") || strings.Contains(raw, `"s"`) {
		t.Fatalf("raw JSON redaction leaked secret: %s", raw)
	}
	if !strings.Contains(raw, "[REDACTED]") {
		t.Fatalf("raw JSON redaction missing mask: %s", raw)
	}
}
