# Tasks & Responses

Issue commands to agents, read output, wait for completion, OPSEC bypass.

!!! info "Auto-generated"
    This page is **generated from source code** by the schema extractor.
    Do not edit by hand — changes will be overwritten.

---


## `mythic_issue_task`

Issue a task/command to a callback (agent). Executes agent-side commands (commands compiled into the agent binary). For server-side script_only commands (e.g. forge_collections, forge_download), use mythic_issue_script_only_task instead. To issue a command from a different payload type than the callback's native type, set the payload_type parameter explicitly.

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `callback_id` | `int` | :material-check-bold:{ title="Required" } **required** | Callback display_id (the number shown in the Mythic UI). Get this from mythic_get_all_callbacks or mythic_get_active_callbacks display_id field. Do NOT use the internal database id. |
| `command` | `string` | :material-check-bold:{ title="Required" } **required** | Command name to execute. Use mythic_get_loaded_commands to see available commands for a callback, or mythic_get_payload_type_commands for all commands of a payload type. |
| `params` | `string` | :material-check-bold:{ title="Required" } **required** | Command parameters. Format depends on the command: (1) JSON object for multi-parameter commands: {"path": "/etc/passwd"} or {"collectionName": "SharpCollection", "commandName": "Rubeus"}. (2) Plain string for single-argument commands: 'whoami' or 'ls -la /tmp'. (3) Empty string for no-parameter commands (pwd, ps, ifconfig). Use mythic_get_command_with_parameters to see a command's parameter schema. Boolean params use true/false, number params use integers. |
| `payload_type` | `string` | _optional_ | Optional: payload type name for cross-type tasking (e.g. 'forge' when issuing a forge command to a xenon callback). If omitted, the callback's native payload type is assumed. |


---


## `mythic_issue_script_only_task`

Issue a script_only command to a callback. Script_only commands run server-side (NOT on the agent) and are typically from a different payload type (e.g. forge commands loaded in a xenon callback). The payload type is auto-discovered from the callback's loaded commands. Use mythic_get_loaded_commands to see which script_only commands are available (look for script_only: true in the response).

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `callback_id` | `int` | :material-check-bold:{ title="Required" } **required** | Callback display_id (the number shown in the Mythic UI). Get this from mythic_get_all_callbacks or mythic_get_active_callbacks display_id field. Do NOT use the internal database id. |
| `command` | `string` | :material-check-bold:{ title="Required" } **required** | Script-only command name to execute (e.g. forge_collections, forge_download). Must be loaded in the callback — use mythic_get_loaded_commands and look for script_only: true. |
| `params` | `string` | _optional_ | Command parameters as JSON object or plain string. Example JSON: {"collectionName": "SharpCollection", "commandName": "Rubeus"}. Leave empty for commands with no parameters. Use mythic_get_command_with_parameters to see the parameter schema. |
| `parameter_group_name` | `string` | _optional_ | Optional: specific parameter group to use |


---


## `mythic_get_task`

Get details of a specific task by its display_id (the number shown in the Mythic UI)

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `task_id` | `int` | :material-check-bold:{ title="Required" } **required** | Display ID of the task |


---


## `mythic_update_task`

Update a task's properties. Currently only the `comment` field is supported.

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `task_id` | `int` | :material-check-bold:{ title="Required" } **required** | Display ID of the task to update |
| `updates` | `map[string]any` | :material-check-bold:{ title="Required" } **required** | Map of fields to update. Only the comment field is supported; other fields return an error. |


---


## `mythic_get_callback_tasks`

Get all tasks for a specific callback with optional limit

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `callback_id` | `int` | :material-check-bold:{ title="Required" } **required** | Callback display_id (the number shown in the Mythic UI, not the internal database id) |
| `limit` | `int` | _optional_ | Maximum number of tasks to return (default 100) |


---


## `mythic_get_tasks_by_status`

Get tasks for a callback filtered by status (submitted, processing, completed, error, etc.)

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `callback_id` | `int` | :material-check-bold:{ title="Required" } **required** | Callback display_id (the number shown in the Mythic UI, not the internal database id) |
| `status` | `string` | :material-check-bold:{ title="Required" } **required** | Task status to filter by (submitted, processing, completed, error, etc.) |
| `limit` | `int` | _optional_ | Maximum number of tasks to return (default 100) |


---


## `mythic_wait_for_task`

Wait for a task to complete with timeout

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `task_id` | `int` | :material-check-bold:{ title="Required" } **required** | Display ID of the task to wait for |
| `timeout` | `int` | _optional_ | Timeout in seconds (default 60) |


---


## `mythic_get_task_output`

Get the output/responses for a task

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `task_id` | `int` | :material-check-bold:{ title="Required" } **required** | Display ID of the task |


---


## `mythic_reissue_task`

Reissue a task with the same callback, command, and parameters. Fetches the original task (using `original_params` when available, otherwise `params`) and issues a new task through the normal task-issuance path; the Mythic `reissue_task` GraphQL mutation itself is not used. The new task gets a new display ID and requires operator approval.

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `task_id` | `int` | :material-check-bold:{ title="Required" } **required** | Display ID of the task to reissue |


---


## `mythic_reissue_task_with_handler`

Reissue a task with handler for callback structure updates. Uses the same implemented workaround as `mythic_reissue_task`: fetches the original task (using `original_params` when available, otherwise `params`) and issues a new task through the normal task-issuance path. The new task gets a new display ID and requires operator approval. Requires `task_id`.

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `task_id` | `int` | :material-check-bold:{ title="Required" } **required** | Display ID of the task to reissue |


---


## `mythic_get_task_artifacts`

Get artifacts (IOCs) generated by a task

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `task_id` | `int` | :material-check-bold:{ title="Required" } **required** | Display ID of the task |


---


## `mythic_request_opsec_bypass`

Request bypass for OPSEC checks on a blocked task

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `task_id` | `int` | :material-check-bold:{ title="Required" } **required** | Display ID of the task |


---


## `mythic_add_mitre_attack_to_task`

Add MITRE ATT&CK technique mapping to a task

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `task_id` | `int` | :material-check-bold:{ title="Required" } **required** | Display ID of the task (the number shown in the Mythic UI) |
| `technique_id` | `string` | :material-check-bold:{ title="Required" } **required** | MITRE ATT&CK technique ID (e.g., T1055) |


---


## `mythic_get_task_responses`

Get all responses for a specific task

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `task_id` | `int` | :material-check-bold:{ title="Required" } **required** | Display ID of the task |


---


## `mythic_get_callback_responses`

Get responses for a callback with optional limit

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `callback_id` | `int` | :material-check-bold:{ title="Required" } **required** | Callback display_id (the number shown in the Mythic UI, not the internal database id) |
| `limit` | `int` | _optional_ | Maximum number of responses to return (default 100) |


---


## `mythic_get_response`

Get details of a specific response by ID

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `response_id` | `int` | :material-check-bold:{ title="Required" } **required** | ID of the response |


---


## `mythic_get_latest_responses`

Get the latest responses for an operation accessible to the authenticated Mythic session

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `operation_id` | `int` | _optional_ | Optional operation ID; passed to Mythic, which enforces access. Omit to use Mythic's current/default operation. |
| `limit` | `int` | _optional_ | Maximum number of responses to return (default 50) |


---


## `mythic_search_responses`

Search for responses containing specific text in the current/default operation or an optional operation ID

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `operation_id` | `int` | _optional_ | Optional operation ID; passed to Mythic, which enforces access. Omit to use Mythic's current/default operation. |
| `search_term` | `string` | :material-check-bold:{ title="Required" } **required** | Text to search for in response output |
| `limit` | `int` | _optional_ | Maximum number of responses to return (default 50) |


---


## `mythic_get_response_statistics`

Get statistics about responses for a specific task

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `task_id` | `int` | :material-check-bold:{ title="Required" } **required** | Task ID to get statistics for |


---


