# Payloads

Build, download, manage, and inspect agent payload binaries.

!!! note "Download behavior"
    When file vending is enabled (`FILE_VENDING_ENABLED=true`, the default),
    `mythic_download_payload` stores the payload temporarily and returns a
    one-time `/download/...` URL (`download_url`) that is single-use and
    expires after `FILE_TOKEN_EXPIRY` (default 5 minutes). When file vending
    is disabled or unavailable (for example if file store initialization fails),
    it falls back to returning the payload content Base64-encoded in the
    `payload_data` metadata field (with `size_raw` and `size_base64`).

!!! info "Auto-generated"
    This page is **generated from source code** by the schema extractor.
    Do not edit by hand — changes will be overwritten.

---


## `mythic_get_payloads`

Get a list of all payloads accessible to the authenticated Mythic session

_No parameters._

---


## `mythic_get_payload`

Get details of a specific payload accessible to the authenticated Mythic session by UUID

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `payload_uuid` | `string` | :material-check-bold:{ title="Required" } **required** | UUID of the payload to retrieve |


---


## `mythic_get_payload_types`

Get list of available payload types (agent types). Each payload type includes a supported_c2_profiles array listing which C2 profiles it can use. Use this to verify C2 profile compatibility BEFORE creating a payload.

_No parameters._

---


## `mythic_create_payload`

Create/build a new payload

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `payload_type` | `string` | :material-check-bold:{ title="Required" } **required** | Payload type name (agent type) |
| `description` | `string` | _optional_ | Description of the payload |
| `tag` | `string` | _optional_ | Tag for the payload |
| `filename` | `string` | _optional_ | Filename for the payload |
| `os` | `string` | _optional_ | Operating system for the payload |
| `selected_os` | `string` | _optional_ | Selected OS variant |
| `commands` | `[]string` | _optional_ | List of command names to include |
| `c2_profiles` | `[]map[string]any` | _optional_ | C2 profile configurations. Each entry is {"name": "<profile_name>", "parameters": {<key>: <value>}}. The profile must be STARTED (running) before the payload can callback. Use mythic_get_c2_profile_parameters to discover required parameters. Example: [{"name": "http", "parameters": {"callback_host": "http://ATTACKER_IP", "callback_port": 80}}] |
| `build_parameters` | `map[string]any` | _optional_ | Build parameter key-value pairs |
| `wrapper_payload` | `string` | _optional_ | UUID of payload to wrap |


---


## `mythic_update_payload`

Update a payload's properties (description, tag, etc.)

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `payload_uuid` | `string` | :material-check-bold:{ title="Required" } **required** | UUID of the payload to update |
| `description` | `*string` | _optional_ | Update payload description |
| `callback_alert` | `*bool` | _optional_ | Update callback alert setting |
| `deleted` | `*bool` | _optional_ | Mark payload as deleted |


---


## `mythic_delete_payload`

Delete a payload from Mythic

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `payload_uuid` | `string` | :material-check-bold:{ title="Required" } **required** | UUID of the payload to delete |


---


## `mythic_rebuild_payload`

Rebuild/regenerate an existing payload

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `payload_uuid` | `string` | :material-check-bold:{ title="Required" } **required** | UUID of the payload to rebuild |


---


## `mythic_export_payload_config`

Export a payload's configuration as JSON

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `payload_uuid` | `string` | :material-check-bold:{ title="Required" } **required** | UUID of the payload to export |


---


## `mythic_get_payload_commands`

Get list of commands available in a payload

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `payload_id` | `int` | :material-check-bold:{ title="Required" } **required** | ID of the payload |


---


## `mythic_get_payload_on_host`

Get list of payloads deployed on hosts in an operation accessible to the authenticated Mythic session

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `operation_id` | `int` | _optional_ | Optional operation ID; passed to Mythic, which enforces access. Omit to use Mythic's current/default operation. |


---


## `mythic_wait_for_payload`

Wait for a payload build to complete with timeout

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `payload_uuid` | `string` | :material-check-bold:{ title="Required" } **required** | UUID of the payload to wait for |
| `timeout` | `int` | _optional_ | Timeout in seconds (default 60) |


---


## `mythic_download_payload`

Get a one-time download URL for a built payload binary when file vending is enabled (default); otherwise returns Base64-encoded `payload_data` in the result metadata. Use curl or wget with the returned `download_url` to fetch the file. The URL token is single-use and expires after `FILE_TOKEN_EXPIRY` (default 5 minutes).

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `payload_uuid` | `string` | :material-check-bold:{ title="Required" } **required** | UUID of the payload to download |


---


