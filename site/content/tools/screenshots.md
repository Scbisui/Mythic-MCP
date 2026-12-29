# Screenshots

Screenshot capture timeline, thumbnails, downloads.

!!! info "Auto-generated"
    This page is **generated from source code** by the schema extractor.
    Do not edit by hand — changes will be overwritten.

---


## `mythic_get_screenshots`

Get screenshots captured by a specific callback in the server's pinned operation

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `callback_id` | `int` | :material-check-bold:{ title="Required" } **required** | Callback display_id (the number shown in the Mythic UI, not the internal database id) |
| `limit` | `int` | :material-check-bold:{ title="Required" } **required** | Maximum number of screenshots to retrieve |


---


## `mythic_get_screenshot_by_id`

Get detailed information about a specific screenshot by its ID in the server's pinned operation

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `screenshot_id` | `int` | :material-check-bold:{ title="Required" } **required** | ID of the screenshot |


---


## `mythic_get_screenshot_timeline`

Get screenshots from a callback within a specific time range in the server's pinned operation

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `callback_id` | `int` | :material-check-bold:{ title="Required" } **required** | Callback display_id (the number shown in the Mythic UI, not the internal database id) |
| `start_time` | `string` | :material-check-bold:{ title="Required" } **required** | Start time in RFC3339 format |
| `end_time` | `string` | :material-check-bold:{ title="Required" } **required** | End time in RFC3339 format |


---


## `mythic_get_screenshot_thumbnail`

Download thumbnail image of a screenshot in the server's pinned operation

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `agent_file_id` | `string` | :material-check-bold:{ title="Required" } **required** | Agent file ID of the screenshot |


---


## `mythic_download_screenshot`

Download the full resolution screenshot image from the server's pinned operation

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `agent_file_id` | `string` | :material-check-bold:{ title="Required" } **required** | Agent file ID of the screenshot |


---


## `mythic_delete_screenshot`

Delete a screenshot from the server's pinned operation (destructive operation)

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `agent_file_id` | `string` | :material-check-bold:{ title="Required" } **required** | Agent file ID of the screenshot to delete |


---


