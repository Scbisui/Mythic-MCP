# Callbacks

Active agent sessions — list, update, P2P edges, tokens.

!!! info "Auto-generated"
    This page is **generated from source code** by the schema extractor.
    Do not edit by hand — changes will be overwritten.

---


## `mythic_get_all_callbacks`

Get a list of all callbacks (active agent connections) accessible to the authenticated Mythic session

_No parameters._

---


## `mythic_get_active_callbacks`

Get a list of all active callbacks accessible to the authenticated Mythic session

_No parameters._

---


## `mythic_get_callback`

Get details of a specific callback accessible to the authenticated Mythic session by its display_id (the number shown in the Mythic UI)

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `callback_id` | `int` | :material-check-bold:{ title="Required" } **required** | Callback display_id (the number shown in the Mythic UI, not the internal database id) |


---


## `mythic_update_callback`

Update a callback's properties (description, active status, etc.)

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `callback_id` | `int` | :material-check-bold:{ title="Required" } **required** | Callback display_id (the number shown in the Mythic UI, not the internal database id) |
| `active` | `*bool` | _optional_ | Set callback active/inactive status |
| `locked` | `*bool` | _optional_ | Lock/unlock callback for tasking |
| `description` | `*string` | _optional_ | Set callback description |
| `ips` | `[]string` | _optional_ | Update IP addresses |
| `user` | `*string` | _optional_ | Update username |
| `host` | `*string` | _optional_ | Update hostname |


---


## `mythic_delete_callback`

Delete one or more callbacks from Mythic. Admin users perform a hard delete (removes callbacks and tasks from the database). Non-admin users perform a soft delete (sets active=false, dead=true), since hard deletion requires the mythic_admin role.

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `callback_ids` | `[]int` | :material-check-bold:{ title="Required" } **required** | Array of callback display_ids (the numbers shown in the Mythic UI, not internal database ids) |


---


## `mythic_get_loaded_commands`

Get all commands loaded in a callback, including both the agent's built-in commands and any dynamically loaded commands (e.g. forge script_only commands). Each command includes its payload_type_name (which agent it belongs to) and script_only flag (whether it runs server-side or on the agent). Use mythic_get_payload_type_commands to see all commands for a payload type without needing a callback.

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `callback_id` | `int` | :material-check-bold:{ title="Required" } **required** | Callback display_id (the number shown in the Mythic UI, not the internal database id) |


---


## `mythic_export_callback_config`

Export a callback's configuration as JSON. Requires the callback display_id (the number shown in the Mythic UI). Use mythic_get_all_callbacks to find the display_id for a callback.

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `callback_id` | `int` | :material-check-bold:{ title="Required" } **required** | Callback display_id (the number shown in the Mythic UI, not the internal database id) |


---


## `mythic_import_callback_config`

Import a callback configuration from JSON

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `config` | `string` | :material-check-bold:{ title="Required" } **required** | JSON configuration string to import |


---


## `mythic_get_callback_tokens`

Get list of tokens associated with a callback

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `callback_id` | `int` | :material-check-bold:{ title="Required" } **required** | Callback display_id (the number shown in the Mythic UI, not the internal database id) |


---


## `mythic_add_callback_edge`

Add a P2P connection between two callbacks in the callback graph

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `source_id` | `int` | :material-check-bold:{ title="Required" } **required** | Source callback display_id (the number shown in the Mythic UI) |
| `destination_id` | `int` | :material-check-bold:{ title="Required" } **required** | Destination callback display_id (the number shown in the Mythic UI) |
| `c2_profile_name` | `string` | :material-check-bold:{ title="Required" } **required** | C2 profile name for the connection |


---


## `mythic_remove_callback_edge`

Remove a P2P connection between callbacks

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `edge_id` | `int` | :material-check-bold:{ title="Required" } **required** | ID of the callback graph edge to remove |


---


