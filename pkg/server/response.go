package server

// wrapList wraps a slice in a JSON-object-compatible map for use as
// MCP structuredContent. The MCP protocol requires structuredContent
// to be a JSON object (not an array), so list responses must be
// wrapped in an envelope like {"items": [...], "count": N}.
func wrapList[T any](items []T) map[string]any {
	// Ensure nil slices serialize as JSON [] rather than null. Several
	// handlers pass nil slices when a query returns no rows; consumers
	// expect the structured content "items" field to always be an array.
	if items == nil {
		items = []T{}
	}
	return map[string]any{
		"items": items,
		"count": len(items),
	}
}
