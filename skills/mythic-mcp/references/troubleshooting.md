# Troubleshooting

Symptom → likely cause → action guide for the Mythic MCP Server. Stay within the pinned operation and do not retry in loops or probe alternate IDs/operations.

## Authentication and connection

| Symptom | Likely cause | Action |
|---|---|---|
| `not authenticated` / `mythic_is_authenticated` returns `not authenticated` | No active password session; explicit `mythic_logout`; token expired/revoked/invalid; or resolved operation fails `MYTHIC_EXPECTED_OPERATION` | Check server mode. In token mode, ask the operator to verify/rotate `MYTHIC_API_TOKEN` and restart the server with the matching `MYTHIC_EXPECTED_OPERATION`. In password mode, call `mythic_login` once with valid credentials. Do not loop retries. |
| `authentication failed — invalid credentials, expired/legacy v3 API token, or server unreachable` | Wrong username/password, revoked/expired/wildcard-missing token, Mythic 3.x token, or network/TLS failure | Verify `MYTHIC_URL` reachability from the server container; confirm a Mythic 4 token (`mtk_...`) and scopes; for self-signed lab certificates verify `MYTHIC_SKIP_TLS_VERIFY`/`MYTHIC_SSL` settings. Report to operator. |
| `server unreachable` / connection refused / TLS errors | Mythic URL wrong, container/network mismatch, Mythic down, or TLS verification failure | Check `MYTHIC_URL` (for Docker, the Mythic nginx service URL), health, and TLS env vars. Do not disable TLS verification without operator approval. |
| Password-mode `mythic_login` failed, and later calls still fail with `not authenticated` | Failed login or expected-operation mismatch clears SDK credentials and records a fatal auth block; logout blocks implicit re-login | Operator must fix credentials/operation configuration, then call `mythic_login` explicitly again. `mythic_is_authenticated` will not silently re-authenticate after logout. |
| `mythic_refresh_token` fails and auth is then cleared | Refresh rejected or refreshed session no longer matches pinned/expected operation; server fails closed | Operator must fix account/operation and re-login (password mode) or rotate/restart (token mode). |

## Scope, operation, and permissions

| Symptom | Likely cause | Action |
|---|---|---|
| Error contains `missing_scope`, `required scope`, `required scope: <scope>`, `does not have the required scope`, or `insufficient_scope`; message adds `the API token is missing a required Mythic 4 scope; recreate it with the needed scopes` | Current API token lacks a scope for that tool/action | Report the missing scope to the operator. Operator creates a new token with least-privilege scope (or approved wildcard), updates server env, and restarts the server. Do not retry in a loop. |
| `permission denied: operation mismatch: ... is in operation "X", but this server requires MYTHIC_EXPECTED_OPERATION="Y"` | Authenticated user's current operation name does not exactly equal the server's configured expected operation (case-sensitive; config trims surrounding whitespace) | Stop and report. Operator must ensure the token/account is in the intended operation and set `MYTHIC_EXPECTED_OPERATION` correctly, then restart (or update account operation before login in password mode). The server never auto-switches. |
| `permission denied: operation_id N does not match the server's pinned operation M` | Caller supplied a different `operation_id` | Omit `operation_id` (uses pinned operation) or pass only the pinned ID after verifying via `mythic_get_current_user`. Never try other operation IDs. |
| `permission denied: no operation is pinned for this server; refusing ...` | Guard could not resolve/pin an operation (auth failed or no current operation), or handler called without pinned state | Verify auth and `mythic_get_current_user`; ensure the account/token has a current operation selected in Mythic. Report unresolved state. |
| `permission denied: <object> <id> belongs to operation ... not the server's pinned operation ...` or `has no valid operation_id` | Target object belongs to another operation or operation ownership could not be verified (fail-closed) | Treat as cross-operation rejection. Do not retry or search other operations; report the ID/message. |
| `permission denied` creating/deleting API token | Non-admin targeting another operator (`operator_id`) or deleting another operator's token; token belongs to another operation; or token not visible in pinned operation | Non-admin users can create and delete their own tokens. Confirm `mythic_get_current_user` admin flag before cross-operator management; only use current operator or admin for cross-operator actions, and only pinned-operation token IDs. |
| `permission denied` on admin-only Mythic actions (for example some C2 operations) | Authenticated account lacks required Mythic admin role/privilege | Report to operator; do not attempt alternate tools to bypass authorization. |

## Not found and IDs

| Symptom | Likely cause | Action |
|---|---|---|
| `... not found: not found` (for example `callback with display_id 7 not found`) | Passed internal DB `id` instead of display ID; wrong object type; stale/deleted ID; or object is outside pinned operation | Re-list the category and take the current `display_id` (callbacks/tasks) or other returned ID. Remember `mythic_get_payload_commands` needs integer `payload_id` (payload object `id`), while most payload tools use `payload_uuid`. |
| `documentation not found at path: ...` | Path does not match any docs entry | Call `mythic_list_documentation` and use an exact `[path: "..."]` value; paths are case-insensitive/normalized, spaces become hyphens. |
| Host lookup fails or returns wrong host | Host IDs can be operation-scoped synthetic IDs; hostname tools need a hostname | Use `host_id` from `mythic_get_hosts` for ID-based host/process calls, or use hostname-based tools. Never guess IDs. |
| Tagging task/callback fails | `source_id` used internal ID, or wrong `source_type` | For `source_type` `"task"` or `"callback"`, use the display ID; for other source types use the object ID returned by that tool. |

## Token mode and auth tools

| Symptom | Likely cause | Action |
|---|---|---|
| `mythic_login` rejected with message about `MYTHIC_API_TOKEN` | Server is in token-only mode | Expected. Do not call `mythic_login`; the configured API token remains active. Just call data tools. |
| `mythic_logout` rejected (`API-token sessions cannot be logged out`) | Logout unsupported in token mode | Expected. Rotate the token in Mythic and restart the server to change authentication. |
| `mythic_refresh_token` rejected (`refresh is not supported for API tokens. Rotate the token in Mythic and restart the server`) | Refresh unsupported in token mode | Expected. Operator rotates token and restarts server. |
| Need to rotate `MYTHIC_API_TOKEN` | No in-session rotation tool | Create a replacement token in Mythic (or via `mythic_create_api_token` if approved), update server environment, restart server, re-run preflight, then delete old token if appropriate. |

## Empty results and limits

| Symptom | Likely cause | Action |
|---|---|---|
| Empty list (`items: []`, `count: 0`) | Genuinely no matching data; wrong filter; stale/other-operation object; rows filtered fail-closed for missing/mismatched `operation_id`; or limit too low | Re-list with current data and correct filter/display ID. Check whether an argument filter is exact-match (`mythic_search_tasks` `command`). Do not widen scope to another operation. |
| `mythic_search_tasks` rejects call with "at least one filter is required" | No `command`, `status`, or `callback_id` supplied | Provide at least one filter. `limit` defaults to 50, max 200. |
| Some requested IDs absent from batch/list results | Limits, stale IDs, or cross-operation rows omitted/filtered | For `mythic_get_tasks_batch`, check text summary for missing IDs; for list tools, narrow filters or paginate using limits where available. Never assume every requested ID succeeded. |
| `mythic_get_files`/`mythic_get_downloaded_files`/task lists truncated | Default limits (100 tasks/files, 50-100 responses) | Use supported limit parameters and filters; summarize rather than requesting everything. |

## Tasks, waiting, and output

| Symptom | Likely cause | Action |
|---|---|---|
| `request timeout` / `task <id> did not complete within <N> seconds` from `mythic_wait_for_task` | Task still processing/submitted/blocked, or agent offline; timeout is not failure | Poll `mythic_get_task {"task_id": <display_id>}` and check status/OPSEC flags. Retry wait only if operator agrees; do not reissue blindly. |
| `task <id> failed: <detail>: task failed` from wait | Task reached `error` status (for example agent stderr/rejection) | Inspect `mythic_get_task` and decoded `mythic_get_task_output`; report failure. Reissue only as a new task after approval. |
| Task stuck blocked / `opsec_pre_blocked` | OPSEC pre-check blocks execution; `mythic_wait_for_task` does not auto-bypass | Inspect task with `mythic_get_task`. Obtain explicit operator approval before `mythic_request_opsec_bypass {"task_id": <display_id>}`. |
| Task status shows `submitted`/`processing`/`processed` but not `completed` | Agent has not finished, task is queued, or callback is inactive/offline | Check callback active state with `mythic_get_callback`, then poll/wait. |
| "Garbled" task output / huge Base64-looking text | `response_text` is MIME-linewrapped Base64; `response_raw` is null | Decode before reading: strip whitespace/newlines, pad to multiple of 4, Base64-decode as UTF-8. Use manual helper `--decode-response-text`. Preserve `response_text` if you need to report raw encoding. |
| `mythic_download_file` or `mythic_download_payload` returned Base64 instead of a URL | File vending is disabled/unavailable (`FILE_VENDING_ENABLED=false` or no file store), so the tool falls back to Base64 | Expected fallback. With file vending enabled it returns a one-time `download_url`; otherwise data is in `file_data` (files) or `payload_data` (payloads), Base64-encoded. |
| `mythic_reissue_task` or `mythic_reissue_task_with_handler` creates a new task or fails | Both fetch the original task and issue a new identical task via the normal task-issuance path; they do not reuse the original task | Treat as task issuance: confirm operator approval first. Errors follow normal task-issuance behavior (invalid input, operation guard, etc.). If you only need the original output, read `mythic_get_task_output` instead of reissuing. |
| `mythic_update_task` rejects update | The SDK currently supports only the `comment` field; `updates` without `comment` returns invalid input (`only 'comment' field updates are currently supported`) | Pass `updates: {"comment": "..."}` (string). Other fields such as `completed` are not supported. |
| `mythic_issue_script_only_task` says command not loaded/not found | Command is not loaded on that callback or is not `script_only` | Re-check `mythic_get_loaded_commands {"callback_id": <display_id>}` for `script_only: true`. Use `mythic_issue_task` for agent-side commands. |
| `invalid input` on task issuance | Missing `command`, missing `params`, bad JSON/parameter types, or invalid callback/task ID | Fix arguments using loaded commands and `mythic_get_command_with_parameters`. Do not retry unchanged. |

## Bulk and batch behavior

| Symptom | Likely cause | Action |
|---|---|---|
| `mythic_issue_task_bulk` partially fails | It tasks callbacks concurrently; per-callback failures are collected, success is not all-or-nothing | Inspect each result in `structuredContent.items` (`callback_id`, `success`, `task`, `error`). Report successes and failures accurately; obtain approval before any retry of failed callbacks. |
| `mythic_issue_task_bulk` rejects request | Zero callback IDs or more than 50 | Supply 1–50 callback display IDs. |
| `mythic_get_tasks_batch` omits IDs | Tasks missing, deleted, or outside pinned operation are omitted from `items` (filtered fail-closed); text summary may report missing IDs | Use fresh display IDs from list/search; verify `count` and returned IDs. Do not assume omitted tasks are merely delayed. |

## Unavailable or removed tools

| Symptom | Likely cause | Action |
|---|---|---|
| Client cannot find operation/operator tools (`mythic_get_operations`, `mythic_set_current_operation`, `mythic_get_operators`, etc.) | Intentionally removed; server catalog is scoped to one operation and does not administer operations/operators/global settings | Do not attempt to emulate or bypass with other tools. Ask the operator to perform operation/operator administration in Mythic. |
| Client cannot find cross-operation list tools (`mythic_get_credentials_by_operation`, `mythic_get_artifacts_by_operation`, `mythic_get_attacks_by_operation`, `mythic_get_tags_by_operation`, etc.) | Intentionally removed; operation-scoped list tools already filter to the pinned operation | Use the standard operation-scoped tools; never probe cross-operation IDs. |
| Client cannot find global C2 listener controls (`mythic_start_c2_profile`, `mythic_stop_c2_profile`, `mythic_get_c2_profile_output`) | Intentionally removed (global listener state affects all operations) | Use `mythic_get_c2_profiles`/`mythic_get_c2_profile` only to inspect definitions/configuration/running state; ask the operator to start/stop listeners or view output in Mythic. |
| Unknown tool/JSON-RPC method error for a tool named in older docs | Tool was removed or renamed; live catalog has 118 tools | Call MCP `tools/list` or consult [tool-index.md](tool-index.md). Do not call removed endpoints directly. |

## Documentation server unreachable

| Symptom | Likely cause | Action |
|---|---|---|
| `mythic_list_documentation` returns text `Failed to fetch documentation: ... Set MYTHIC_DOCS_URL env var if the documentation server is at a different address (default: http://mythic_documentation:8090).` | Docs container not running/reachable or wrong hostname/port; note list tool may return this as normal text, not `isError` | Ask operator to check the docs container/network or set `MYTHIC_DOCS_URL` for the MCP server (15-second fetch timeout). Do not guess payload/C2 parameters without docs. |
| `mythic_get_documentation` errors `failed to fetch documentation: ...` or `documentation server returned <status> from ...` | Same docs connectivity/HTTP/index issue | Same as above; verify `/docs/index.json` is reachable at the configured docs URL. |
| `mythic_get_documentation` reports an unknown path | `path` is not in the documentation listing | Use `mythic_list_documentation` to discover valid paths and pass one of them. |

## Large output

| Symptom | Likely cause | Action |
|---|---|---|
| Tool responses are enormous, slow, or exceed context | Unfiltered lists, task output with many responses, screenshots/keylogs, or large file previews | Use narrower filters, lower limits, summaries, and specific detail tools. For task output, decode and summarize rather than dumping every response; use `mythic_get_response_statistics` or targeted `mythic_search_responses {"search_term": "...", "limit": 20}`. Never expand scope to other operations to “find more”. |

## Manual helper (`call_mcp_tool.py`) issues

| Symptom | Likely cause | Action |
|---|---|---|
| `connection error: [Errno 111] Connection refused` | MCP server not running/listening, wrong port/host, or docker compose not up | Start/check the server (`local-test` compose) and confirm `http://127.0.0.1:3333/healthz`. Check `--url`. |
| `HTTP 404` from helper | Wrong path (use `/mcp`; helper appends `/mcp` only when path is empty or `/`) or server on another transport | Verify MCP Streamable HTTP handler is on `/mcp`, `MCP_TRANSPORT=http`, and `MCP_HTTP_PORT`. |
| `request timed out after <N>s` or `timed out ... waiting for server response` | Helper timeout too low for long tool call (for example waiting on a task/payload) or server/upstream hanging | Raise `--timeout` (seconds, default 120) and check server logs/Mythic connectivity. Note server-side Mythic timeout defaults to `TIMEOUT=30s`. Do not blindly repeat mutating calls. |
| `server closed stdout before responding (exit code ...)` in stdio | `--command` wrong/binary not built, wrong working directory for `go run`, or server crashed | Run from repo root or pass a built binary path via `--command`; check stderr logs shown by the helper. Export auth env in the shell for stdio. |
| `error: --args is not valid JSON` / `--args-file must contain a JSON object` | Malformed JSON or JSON array/scalar supplied | Pass a JSON object string or `--args-file` containing an object; use `--args-file -` for stdin. Never include credentials in args. |
| Helper exits 1 with output printed | Tool returned `isError: true` or JSON-RPC error (expected for auth/scope/permission/not-found failures) | Read the tool error message and follow this guide. Use `--full-result` to inspect `content`/`structuredContent`/`isError`. |
| `response_text` looks like Base64 in helper output | Task output is MIME-linewrapped Base64 | Add `--decode-response-text`; decoded text appears in sibling `response_text_decoded`. |
| Auth works in terminal but not in helper/container | HTTP server env is configured in `local-test/.env` for compose; stdio server inherits shell env | Configure the correct environment for the server process/container, not the helper arguments. Set `MYTHIC_API_TOKEN` or username/password plus `MYTHIC_EXPECTED_OPERATION` on the server side and restart it. |
