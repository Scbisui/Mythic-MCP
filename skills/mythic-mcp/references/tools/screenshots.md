# Screenshots

Screenshot capture timeline, thumbnails, downloads.

> Tool descriptions mirror Mythic MCP Server metadata. Call MCP `tools/list` for the live JSON Schema if exact schema validation is needed. See [SKILL.md](../../SKILL.md) for operating rules.

---

## `mythic_get_screenshots`

Get screenshots captured by a specific callback, as permitted by the authenticated Mythic session

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `callback_id` | `int` | **required** | Callback display_id (the number shown in the Mythic UI, not the internal database id) |
| `limit` | `int` | **required** | Maximum number of screenshots to retrieve |

---

## `mythic_get_screenshot_by_id`

Get detailed information about a specific screenshot by its ID, as permitted by the authenticated Mythic session

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `screenshot_id` | `int` | **required** | ID of the screenshot |

---

## `mythic_get_screenshot_timeline`

Get screenshots from a callback within a specific time range, as permitted by the authenticated Mythic session

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `callback_id` | `int` | **required** | Callback display_id (the number shown in the Mythic UI, not the internal database id) |
| `start_time` | `string` | **required** | Start time in RFC3339 format |
| `end_time` | `string` | **required** | End time in RFC3339 format |

---

## `mythic_get_screenshot_thumbnail`

Download thumbnail image of a screenshot, as permitted by the authenticated Mythic session

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `agent_file_id` | `string` | **required** | Agent file ID of the screenshot |

---

## `mythic_download_screenshot`

Download the full resolution screenshot image, as permitted by the authenticated Mythic session

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `agent_file_id` | `string` | **required** | Agent file ID of the screenshot |

---

## `mythic_delete_screenshot`

Delete a screenshot, as permitted by the authenticated Mythic session (destructive operation)

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `agent_file_id` | `string` | **required** | Agent file ID of the screenshot to delete |

---
