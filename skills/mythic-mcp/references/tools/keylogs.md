# Keylogs

Keylogger data retrieval by callback.

> Tool descriptions mirror Mythic MCP Server metadata. Call MCP `tools/list` for the live JSON Schema if exact schema validation is needed. See [SKILL.md](../../SKILL.md) for operating rules.

---

## `mythic_get_keylogs`

Get all keylogger data captured in operations accessible to the authenticated Mythic session

_No parameters._

---

## `mythic_get_keylogs_by_callback`

Get all keylogger data captured by a specific callback accessible to the authenticated Mythic session

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `callback_id` | `int` | **required** | Callback display_id (the number shown in the Mythic UI, not the internal database id) |

---
