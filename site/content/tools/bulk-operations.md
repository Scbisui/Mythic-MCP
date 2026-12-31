# Bulk Operations

Bulk tasking, batch task retrieval, and task search.

!!! info "Auto-generated"
    This page is **generated from source code** by the schema extractor.
    Do not edit by hand — changes will be overwritten.

---


## `mythic_issue_task_bulk`

Issue the same command to multiple callbacks in parallel. Useful for running enumeration commands (ps, ifconfig, ls) across many agents simultaneously. Returns results for each callback including successes and failures: per-callback items are in structuredContent.items with structuredContent.count, alongside a text summary. Maximum 50 callbacks per call.

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `callback_ids` | `[]int` | :material-check-bold:{ title="Required" } **required** | List of callback display_ids to task. Get these from mythic_get_all_callbacks or mythic_get_active_callbacks. Maximum 50. |
| `command` | `string` | :material-check-bold:{ title="Required" } **required** | Command name to execute on all callbacks (e.g. ps, ifconfig, ls). |
| `params` | `string` | _optional_ | Command parameters (same for all callbacks). See mythic_issue_task for format details. |
| `payload_type` | `string` | _optional_ | Optional: payload type for cross-type tasking. |


---


## `mythic_get_tasks_batch`

Retrieve multiple tasks by their display IDs in a single call. Efficient alternative to calling mythic_get_task repeatedly. Tasks that don't exist are silently omitted from the results.

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `task_ids` | `[]int` | :material-check-bold:{ title="Required" } **required** | List of task display_ids to retrieve. |


---


## `mythic_search_tasks`

Search for tasks across all callbacks accessible to the authenticated Mythic session with flexible filters. Filter by command name, status, callback, or any combination. Useful for reviewing operations, finding specific command executions, or checking completion status of multiple tasks.

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `command` | `string` | _optional_ | Filter by command name (exact match, e.g. 'shell', 'ps'). |
| `status` | `string` | _optional_ | Filter by task status: submitted, processing, processed, completed, error. |
| `callback_id` | `int` | _optional_ | Filter by callback display_id. If omitted, searches across all callbacks accessible to the authenticated session. |
| `limit` | `int` | _optional_ | Maximum number of tasks to return (default 50, max 200). |


---


