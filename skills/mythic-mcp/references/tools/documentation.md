# Documentation

Browse installed agent and C2 profile documentation.

> Tool descriptions mirror Mythic MCP Server metadata. Call MCP `tools/list` for the live JSON Schema if exact schema validation is needed. See [SKILL.md](../../SKILL.md) for operating rules.

---

## `mythic_list_documentation`

List available documentation for installed Mythic agents, C2 profiles, and wrappers. Returns a tree of documentation pages fetched from the Mythic documentation server. Use this to discover what documentation is available before retrieving specific pages with mythic_get_documentation. Each entry has a path field you can pass to mythic_get_documentation.

_No parameters._

---

## `mythic_get_documentation`

Retrieve the text content of a specific documentation page from the Mythic documentation server. Use mythic_list_documentation first to discover available pages. Pass the path value from the listing (e.g. agents/poseidon, c2-profiles/httpx/examples, agents/poseidon/commands/shell). IMPORTANT: Always read C2 profile documentation before creating payloads - profiles may require specific configuration files or parameters not obvious from the API alone.

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `path` | `string` | **required** | Documentation path from the listing (e.g. agents/poseidon, c2-profiles/httpx/examples, agents/poseidon/commands/shell) |

---
