package mythic

import (
	"encoding/json"
	"fmt"
)

// rawMap extracts a nested JSON object from a raw GraphQL response.
func rawMap(v interface{}) map[string]interface{} {
	if m, ok := v.(map[string]interface{}); ok {
		return m
	}
	return nil
}

// rawString extracts a string field from a raw JSON object.
func rawString(m map[string]interface{}, key string) string {
	if m == nil {
		return ""
	}
	if s, ok := m[key].(string); ok {
		return s
	}
	return ""
}

// rawBool extracts a boolean field from a raw JSON object.
func rawBool(m map[string]interface{}, key string) bool {
	if m == nil {
		return false
	}
	if b, ok := m[key].(bool); ok {
		return b
	}
	return false
}

// rawInt extracts an integer field from a raw JSON object.
func rawInt(m map[string]interface{}, key string) int {
	if m == nil {
		return 0
	}
	switch n := m[key].(type) {
	case float64:
		return int(n)
	case int:
		return n
	case int64:
		return int(n)
	case json.Number:
		v, _ := n.Int64()
		return int(v)
	}
	return 0
}

// rawIntSlice extracts an integer slice from a raw JSON array field.
func rawIntSlice(m map[string]interface{}, key string) []int {
	if m == nil {
		return nil
	}
	switch arr := m[key].(type) {
	case []interface{}:
		out := make([]int, 0, len(arr))
		for _, item := range arr {
			switch n := item.(type) {
			case float64:
				out = append(out, int(n))
			case int:
				out = append(out, n)
			case json.Number:
				v, _ := n.Int64()
				out = append(out, int(v))
			}
		}
		return out
	case []int:
		return arr
	}
	return nil
}

// rawInterfaceSlice extracts an array from a raw JSON object.
func rawInterfaceSlice(m map[string]interface{}, key string) []interface{} {
	if m == nil {
		return nil
	}
	if arr, ok := m[key].([]interface{}); ok {
		return arr
	}
	return nil
}

// rawStringSlice extracts a string slice from a raw JSON field. It accepts
// either a JSON array or a JSON-encoded string containing an array.
func rawStringSlice(m map[string]interface{}, key string) []string {
	if m == nil {
		return nil
	}
	switch v := m[key].(type) {
	case []interface{}:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				out = append(out, s)
			} else if item != nil {
				out = append(out, fmt.Sprintf("%v", item))
			}
		}
		return out
	case []string:
		return v
	case string:
		var out []string
		if err := json.Unmarshal([]byte(v), &out); err == nil {
			return out
		}
	}
	return nil
}

// rawJSONString converts a raw jsonb field into a JSON string.
func rawJSONString(m map[string]interface{}, key string) string {
	if m == nil {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

// jsonbToString converts a json.RawMessage returned by the typed GraphQL
// client for a jsonb column into a string. JSON strings are unquoted; objects
// and arrays are returned as compact JSON text.
func jsonbToString(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	return string(raw)
}

// parseJSONObjectString parses a JSON object string into a map. Empty input
// returns an empty map. Non-object or invalid JSON returns an error.
func parseJSONObjectString(value string) (map[string]interface{}, error) {
	if value == "" {
		return map[string]interface{}{}, nil
	}
	var parsed interface{}
	if err := json.Unmarshal([]byte(value), &parsed); err != nil {
		return nil, err
	}
	obj, ok := parsed.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("expected a JSON object")
	}
	return obj, nil
}
