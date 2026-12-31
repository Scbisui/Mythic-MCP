# Conventions

How to read Mythic MCP tool results, choose IDs, interpret task semantics, format command parameters, and use the manual JSON helper.

## MCP tool result shape

Tools return MCP `CallToolResult` objects with text content and, for most tools, structured content:

```json
{
  "content": [
    { "type": "text", "text": "All callbacks (1 total):\n\n[ ... ]" }
  ],
  "structuredContent": {
    "items": [ { "display_id": 7, "host": "host7" } ],
    "count": 1
  },
  "isError": false
}
```

- `content` usually contains a human-readable summary plus pretty-printed JSON.
- `structuredContent` is the machine-readable result. Prefer it for parsing; use `content` for context and summaries.
- Most list-returning tools wrap results as `{"items": [...], "count": N}` (MCP structured content must be a JSON object). Empty results use `"items": []`, `"count": 0`. This includes `mythic_issue_task_bulk`, whose `items` are per-callback results (`callback_id`, `success`, `task`, or `error`).
- Non-list tools return their object/map directly in `structuredContent` (for example a task, operator, credential, `{"success": true}`, or `{"authenticated": true}`).
- Some text-only tools (for example `mythic_login`, `mythic_logout`) may have no `structuredContent`.
- `mythic_list_documentation` can return a normal text result beginning `Failed to fetch documentation: ...` when the docs server is unreachable; check for that text rather than expecting only `isError`.

### Tool errors

Tool failures are returned as MCP error results (`isError: true`) with an explanatory text block. A client may also see JSON-RPC/protocol errors for transport or schema problems.

| Class | Example message pattern | Meaning / action |
|---|---|---|
| Not authenticated | `not authenticated — check credentials and ensure the Mythic server is running` | Missing/cleared session, logged out, or token mode invalid; verify auth, do not silently retry |
| Authentication failed | `authentication failed — invalid credentials, expired/legacy v3 API token, or server unreachable` | Bad credentials/token, legacy v3 token, or connectivity/TLS issue |
| Missing scope | `... missing_scope ... — the API token is missing a required Mythic 4 scope; recreate it with the needed scopes` | Token lacks scope; operator must issue a new token with needed scope and restart server |
| Permission denied / operation | `permission denied: ...`, `missing_scope`, or Mythic operation/ownership error | Authorization enforced by Mythic platform permissions/scopes; stop and report, never probe or bypass |
| Not found | `GetCallbackByID: callback with display_id 7 not found: not found` or `UpdateCredential: Failed to get credential: not found` | Wrong ID type, stale/item deleted, missing target for an update/delete/export action, or item not accessible to the session |
| Invalid input | `IssueTask: command is required: invalid input` | Missing/malformed arguments; fix and retry only if safe |
| Timeout | `WaitForTaskComplete: task 5 did not complete within 60 seconds: request timeout` | Task still running or unreachable; poll task state, don't assume failure |
| Task failed | `WaitForTaskComplete: task 5 failed: <stderr>: task failed` | Task reached error status; inspect task/output |
| Generic | `Mythic operation failed: ...` | Unclassified upstream error; inspect detail |

Missing-target errors from Mythic GraphQL actions (for example updating a missing callback or credential, exporting a missing callback config, or deleting a missing tag type) are classified as Not found when Mythic reports that the target row is absent.

## IDs

- **Callback and task IDs are display IDs.** Tool arguments named `callback_id` and `task_id` use the `display_id` shown in the Mythic UI, not the internal database `id`. Lists and detail responses often expose both `id` and `display_id`; pass the `display_id`.
- **Tags:** `mythic_create_tag` and `mythic_get_tags` use `source_type` plus `source_id`. For `source_type: "task"` and `"callback"`, `source_id` is the display ID. For other source types (`filemeta`, `payload`, `artifact`, `process`, `keylog`), use the ID returned by that category's tool (or the value shown in its object).
- **Artifacts, credentials, tags, tag types, responses, edges, screenshots, hosts, processes, ATT&CK records:** use numeric IDs returned by the relevant list/detail tool (`artifact_id`, `credential_id`, `tag_id`, `tag_type_id`, `response_id`, `edge_id`, `screenshot_id`, `host_id`, `attack_id`, `command_id`, etc.). Do not guess or reuse IDs from another operation.
- **Hosts:** hosts are derived from callbacks and may use **operation-specific synthetic IDs**. Use `host_id` returned by `mythic_get_hosts` with `mythic_get_host_by_id` and `mythic_get_processes_by_host`. Hostname-based tools (`mythic_get_host_by_hostname`, `mythic_get_callbacks_for_host`, `mythic_get_host_artifacts`) take a hostname string.
- **UUIDs:** payload, file, and screenshot binary tools use UUID strings (`payload_uuid`, `file_uuid`, `file_id`, `agent_file_id`). A notable exception is `mythic_get_payload_commands`, which takes the integer internal `payload_id` (the payload object's `id`), not its UUID.
- **Special inputs:** `operation_id` is optional and passed to Mythic, which enforces access; omitting it uses Mythic's current/default operation where the SDK requires one. Only pass operation IDs within the operator-approved scope.
- IDs outside the session's Mythic permissions fail with `permission denied` or `not found`; treat that as a scope signal and report it.

## Tasks and responses

### Statuses

Task statuses include `preprocessing`, `submitted`, `processing`, `processed`, `completed`, `error`, and `cleared`. OPSEC checks can hold tasks in blocked states (`opsec_pre_blocked` / `opsec_post_blocked` flags and status strings such as `OPSEC Pre Check Running...`).

### Wait semantics

`mythic_wait_for_task {"task_id": <display_id>, "timeout": <seconds>}`:

- Default timeout is 60 seconds when omitted.
- Polls roughly every 2 seconds until `completed` is true or status is `error`.
- Returns the task object/details on completion.
- Returns a timeout error if the deadline expires while still pending/processing. This is **not** proof of task failure; inspect with `mythic_get_task` and poll as appropriate.
- Returns a task-failed error when status reaches `error`.
- Does **not** auto-approve/auto-request OPSEC bypass. If blocked, inspect and obtain operator approval before calling `mythic_request_opsec_bypass`.

### Task output

`mythic_get_task_output {"task_id": <display_id>}` returns `{"items": [...], "count": N}` of response records.

- Mythic v4 returns `response_text` as **MIME-linewrapped Base64**; `response_raw` is `null` because the server does not fetch raw bytes.
- Decode before reading. Preserve error semantics via `is_error` and summarize output rather than dumping huge blobs.
- Python decode example:

```python
import base64
compact = "".join(response_text.split())
decoded = base64.b64decode(compact + "=" * (-len(compact) % 4)).decode("utf-8", errors="replace")
```

- The manual helper offers `--decode-response-text`, which recursively adds `response_text_decoded` beside each `response_text` (including line-wrapped Base64) while preserving the original.
- Other response-oriented tools (`mythic_get_task_responses`, `mythic_get_callback_responses`, `mythic_get_latest_responses`, `mythic_search_responses`, `mythic_get_response`) may also expose `response_text` from Mythic; decode when it is Base64-encoded.

### Search and batch limits

- `mythic_search_tasks`: requires at least one of `command`, `status`, or `callback_id` (display ID). `command` is an exact match. Default `limit` is 50, capped at 200; results are ordered newest first. Mythic enforces which operations/rows are searchable.
- `mythic_get_callback_tasks` / `mythic_get_tasks_by_status`: default limit 100.
- `mythic_get_tasks_batch {"task_ids": [<display_id>, ...]}`: retrieves multiple tasks by display ID. Tasks that do not exist or are not accessible to the session are omitted from `items`; the text summary may mention missing IDs. An empty `items` array means none were found—never assume all requested IDs succeeded.
- `mythic_get_callback_responses` / `mythic_get_latest_responses` / `mythic_search_responses`: default limit 100/50/50 respectively (search applies limit after retrieval).
- `mythic_get_files` / `mythic_get_downloaded_files`: default limit 100.

### Reissue semantics

`mythic_reissue_task` and `mythic_reissue_task_with_handler` both take a task `display_id` and fetch the original task, then issue a **new** identical task (command, callback, parameter group, and original params) through the normal task-issuance path. They create a new task with its own display ID, so treat them as task issuance: obtain explicit operator approval before calling. The returned task object reflects the new task.

### Bulk tasking semantics

`mythic_issue_task_bulk`:

- Requires 1–50 callback display IDs; 0 or more than 50 returns an error.
- Issues the same command concurrently to each callback and returns `{"items": [...], "count": N}` in `structuredContent`, with per-callback results in input order (`callback_id`, `success`, `task` or `error`).
- Partial failure is normal: some callbacks may succeed and others fail. Do not retry failed callbacks blindly; inspect each `error` and confirm whether target state changed.
- No rollback/transaction. Always obtain operator approval before bulk tasking.
- Supports optional `payload_type` for cross-type tasking.

## Command parameters

`params` is a string field:

1. **JSON object** for multi-parameter commands: `{"path": "/etc/passwd"}`, `{"collectionName": "SharpCollection", "commandName": "Rubeus"}`. Boolean values use `true`/`false`; numbers use integers/JSON numbers.
2. **Plain string** for single-argument/raw commands: `"whoami"`, `"/etc/passwd"`, `"ls -la /tmp"`.
3. **Empty string** for commands with no parameters: `"pwd"`, `"ps"`, `"ifconfig"`.

Before tasking, inspect `mythic_get_loaded_commands {"callback_id": <display_id>}` and command schema (`mythic_get_command_with_parameters {"payload_type_id": <id>, "command_name": "<name>"}`).

- `mythic_issue_task` is for **agent-side commands** compiled into the agent. You may set optional `payload_type` for cross-type tasking (for example a `forge` command on a `xenon` callback).
- `mythic_issue_script_only_task` is for **server-side `script_only` commands** (for example `forge_collections`, `forge_download`). The command must be loaded in the callback (`script_only: true` in loaded commands); payload type is auto-discovered. Optional `parameter_group_name` selects a parameter group.
- Server-side smart parameter resolution: if `params` is valid JSON object/array it is passed through; if it is a plain string, the server looks up the command schema for the callback payload type (or explicit `payload_type`), passes raw-string commands as-is, otherwise splits positional values into required-then-optional schema parameters with type coercion. If schema lookup fails, a single-key JSON object is unwrapped to its scalar value. Prefer explicit JSON objects for multi-parameter commands to avoid ambiguity.

## Reading results safely

1. Check `isError` (and JSON-RPC error status when using a client).
2. Verify `count` and returned IDs match the request/filter; don't assume success from prose alone.
3. Prefer fresh list/detail calls over stale cached IDs.
4. Respect default limits and narrow filters; for large result sets, fetch a filtered subset or use summaries rather than dumping everything.
5. When a result is empty, check for wrong filters, wrong ID type, wrong operation, or a limit of 0/default; do not widen beyond the operator-approved scope.
6. Report `permission denied`, scope, and operation errors to the operator instead of retrying or probing.

## Manual JSON helper (`local-test/scripts/call_mcp_tool.py`)

Dependency-free Python 3.9+ helper that performs the MCP handshake and calls one tool, printing pretty-printed JSON to stdout; diagnostics/errors go to stderr. It exits `1` on failure, including JSON-RPC errors and tool results with `isError: true`. It never hardcodes or prints credentials.

### HTTP (default)

Default endpoint is `http://127.0.0.1:3333/mcp` (if a URL path is empty or `/`, `/mcp` is appended), default timeout 120 seconds, default protocol version `2024-11-05`.

```bash
# Preflight checks
python3 local-test/scripts/call_mcp_tool.py --tool mythic_is_authenticated
python3 local-test/scripts/call_mcp_tool.py --tool mythic_get_current_user

# Tool arguments
python3 local-test/scripts/call_mcp_tool.py --tool mythic_get_task_output \
  --args '{"task_id": 42}' --decode-response-text

# Arguments from a file or stdin
python3 local-test/scripts/call_mcp_tool.py --tool mythic_get_task_output \
  --args-file task.json --decode-response-text
echo '{"task_id": 42}' | python3 local-test/scripts/call_mcp_tool.py \
  --tool mythic_get_task_output --args-file -

# Full MCP result (content + structuredContent + isError)
python3 local-test/scripts/call_mcp_tool.py --tool mythic_get_all_callbacks --full-result
```

- By default the script prints `result.structuredContent` when present, otherwise the full result object.
- `--decode-response-text` recursively decodes Base64/UTF-8 `response_text` fields (including MIME linewrapped Base64 with newlines) into sibling `response_text_decoded` fields, preserving the original base64 value.
- `--args` and `--args-file` must contain a JSON object.

### stdio

```bash
python3 local-test/scripts/call_mcp_tool.py --transport stdio \
  --command "go run ./cmd/mythic-mcp" \
  --tool mythic_get_all_callbacks
```

Run from the repository root (where `go.mod` lives) or pass a built binary via `--command`. The helper spawns the command with `MCP_TRANSPORT=stdio` while preserving other environment variables; server logs go to inherited stderr so stdout stays clean JSON.

### Authentication and environment

Auth and Mythic connection settings are configured on the MCP server side through environment variables (`MYTHIC_URL`, `MYTHIC_API_TOKEN` or `MYTHIC_USERNAME`/`MYTHIC_PASSWORD`, optional `MYTHIC_DOCS_URL`). They are never passed via tool arguments. For HTTP, set them for the server/container (for example `local-test/.env` with `docker compose`); for stdio, export them in the shell before running the helper and the spawned server inherits them. Never include secrets in command lines or args files.
