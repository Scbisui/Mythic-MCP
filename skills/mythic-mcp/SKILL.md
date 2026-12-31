---
name: mythic-mcp
description: Operate Mythic v4 through the Mythic MCP Server - callbacks, tasks, payloads, files, credentials, artifacts, hosts, processes, tags, C2 profiles, documentation, and related workflows. Use when an agent must inspect or act on Mythic C2 data safely through this MCP server with operation access governed by the Mythic C2 server.
---

# Mythic MCP (Platform-Managed Operation Access)

This skill guides external agents (for example ARTEX) using the Mythic MCP Server. The server exposes **119 tools in 17 categories** for Mythic v4. Operation access is enforced by the Mythic C2 server's platform permissions, scopes, and API token operation binding. The MCP server forwards requests and optional `operation_id` arguments to Mythic and does not pin, filter, or reject operations locally. API tokens are bound by Mythic to one operation; password/JWT users may access multiple operations assigned to their Mythic account.

Use this skill when the task involves Mythic callbacks, tasking, payloads, files, credentials, artifacts, hosts, processes, tags, C2 profiles, MITRE ATT&CK mapping, documentation, or operation administration through the MCP tools.

## Quick-start rules

1. Work only in the operator-approved Mythic operation(s); Mythic enforces which operations your session can access.
2. Start with `mythic_is_authenticated` and `mythic_get_current_user` (see [Session preflight](#session-preflight)).
3. In API token mode, do **not** call `mythic_login`. Token auth is already active.
4. Use **display IDs** (`display_id`) for callbacks and tasks, and use IDs returned by the current tool result for everything else. Never guess IDs.
5. Read task output by decoding `response_text` from MIME-linewrapped Base64. Do not read the Base64 blob as plaintext.
6. Issue tasks and other impactful actions only after explicit operator approval.
7. Prefer narrow read-only queries. Summarize large outputs instead of dumping them.
8. Load reference files on demand to preserve context; start with [references/README.md](references/README.md).

## Hard safety boundaries

- **Operator-approved operations only.** Operate only within the operations the operator approved. Mythic enforces operation access through platform permissions, scopes, and API token binding. Never attempt to switch operations, probe other operation IDs, call removed cross-operation endpoints, or access data outside your approved scope.
- **No secret exposure.** Never print, echo, log, or paste API tokens, passwords, credential values, signed download URLs, or other secrets unless the operator explicitly requires a specific non-secret field.
- **No auth shortcuts.** Token mode requires no `mythic_login` and rejects `mythic_login`, `mythic_logout`, and `mythic_refresh_token`. Do not try to work around this.
- **Use returned IDs.** Callback and task tool arguments use display IDs, not internal database IDs. Prefer IDs returned by the latest tool result.
- **Decode task output.** `mythic_get_task_output` returns MIME-linewrapped Base64 in `response_text` (with `response_raw` null). Decode it before reading.
- **Unavailable by design.** Read-only `mythic_get_operations` is available to list operations visible to the authenticated session (Mythic enforces row/field permissions; non-admin sessions may see only their current operation). There are no tools for operation creation/updates/switching, operator administration, global C2 listener start/stop, or C2 profile container output. Do not attempt to emulate or bypass these through other tools.

## Session preflight

Run this before any operational work:

1. Call `mythic_is_authenticated` with `{}`.
   - Expect text `authenticated` and structured content `{"authenticated": true}`.
   - `not authenticated` means credentials/token are invalid, expired, revoked, or cannot be verified via whoami. Report to the operator; do not loop retries.
2. Call `mythic_get_current_user` with `{}`.
   - Confirm the returned user and operation details are appropriate for the operator-approved work. This tool reports the authenticated user's Mythic whoami details.
3. Optionally call `mythic_get_operations {}` to inspect operations visible to the session. Mythic filters rows/fields by permission; non-admin sessions may see only their current operation. Never use it to probe or switch operations.
4. If unauthenticated:
   - **Token mode (`MYTHIC_API_TOKEN` configured):** do not call `mythic_login`. Ask the operator to rotate the token and restart the MCP server.
   - **Username/password mode:** call `mythic_login {"username": "...", "password": "..."}` once with operator-provided credentials, then re-run step 1. Never print the password.
5. If any call returns `permission denied` or an operation/scope error, stop and report it. Do not retry against another operation or attempt to change the server's operation.

## Core task workflow

1. **Discover callbacks:** `mythic_get_active_callbacks {}` (or `mythic_get_all_callbacks {}`). Record `display_id`, host, user, OS, and payload type.
2. **Discover capabilities:** `mythic_get_loaded_commands {"callback_id": <display_id>}`. Note whether a command has `script_only: true` (server-side) or is agent-side. Use `mythic_get_command_with_parameters` for parameter schema.
3. **Confirm with operator**, then issue a task:
   - Agent command: `mythic_issue_task {"callback_id": <display_id>, "command": "<name>", "params": "<params>"}`
   - Script-only command: `mythic_issue_script_only_task {"callback_id": <display_id>, "command": "<name>", "params": "<params>"}`
4. **Wait:** `mythic_wait_for_task {"task_id": <task display_id>, "timeout": 60}`. A timeout does not mean failure; poll with `mythic_get_task`.
5. **Read output:** `mythic_get_task_output {"task_id": <task display_id>}`. Decode `response_text` Base64 before reading. Summarize large output.
6. **Collect evidence:** `mythic_get_task_artifacts {"task_id": <display_id>}`, `mythic_get_attack_by_task {"task_id": <display_id>}`. Add mappings only if approved.

Full playbooks: [references/workflows.md](references/workflows.md).

## Tool category selection

| Category | Reference | Use for |
|---|---|---|
| Authentication | [references/tools/authentication.md](references/tools/authentication.md) | Session status, current user, visible operations, API token lifecycle |
| Bulk operations | [references/tools/bulk-operations.md](references/tools/bulk-operations.md) | Bulk tasking, batch task retrieval, task search |
| C2 profiles | [references/tools/c2-profiles.md](references/tools/c2-profiles.md) | Profile definitions, instances, IOCs, sample messages |
| Callbacks | [references/tools/callbacks.md](references/tools/callbacks.md) | Callback inventory, loaded commands, config, tokens, edges |
| Commands | [references/tools/commands.md](references/tools/commands.md) | Global command and parameter-schema introspection |
| Credentials & artifacts | [references/tools/credentials.md](references/tools/credentials.md) | Credential store and artifact/IOC records |
| Documentation | [references/tools/documentation.md](references/tools/documentation.md) | Installed agent and C2 profile documentation |
| Files | [references/tools/files.md](references/tools/files.md) | Upload, list, preview, download, bulk ZIP, delete |
| Hosts | [references/tools/hosts.md](references/tools/hosts.md) | Host inventory, host details, network map, callbacks by host |
| Keylogs | [references/tools/keylogs.md](references/tools/keylogs.md) | Keylogger data by operation or callback |
| MITRE ATT&CK | [references/tools/mitre-attack.md](references/tools/mitre-attack.md) | Technique lookup and task/command mappings |
| Payload discovery | [references/tools/payload-discovery.md](references/tools/payload-discovery.md) | Build parameters, C2 parameters, payload-type commands |
| Payloads | [references/tools/payloads.md](references/tools/payloads.md) | Build, wait, download, rebuild, inspect, delete payloads |
| Processes | [references/tools/processes.md](references/tools/processes.md) | Process inventory by operation, callback, host, tree |
| Screenshots | [references/tools/screenshots.md](references/tools/screenshots.md) | Screenshot listing, timeline, thumbnail/full download |
| Tags | [references/tools/tags.md](references/tools/tags.md) | Tag types and tagging tasks/callbacks/files/etc. |
| Tasks & responses | [references/tools/tasks.md](references/tools/tasks.md) | Issue commands, wait, output, responses, OPSEC bypass |

## Reference loading guide

- [references/README.md](references/README.md) — index of all references and tool pages.
- [references/authentication-security.md](references/authentication-security.md) — configuration, auth modes, scopes, Mythic-managed operation permissions, agent guardrails.
- [references/conventions.md](references/conventions.md) — result shapes, IDs, task semantics, command params, manual script.
- [references/workflows.md](references/workflows.md) — numbered operational playbooks.
- [references/troubleshooting.md](references/troubleshooting.md) — symptom → cause → action.
- [references/tool-index.md](references/tool-index.md) — all 119 tools by category.
- Load an individual `references/tools/<category>.md` only when you need exact parameters for that category. For live JSON Schema, call MCP `tools/list`.

## Response conventions summary

- Tool results contain `content` (text blocks) and usually `structuredContent`.
- Most list-returning tools return `structuredContent: {"items": [...], "count": N}`; empty results normally use `{"items": [], "count": 0}` (text-only/error responses may omit `structuredContent`).
- Details are in [references/conventions.md](references/conventions.md). For example, `mythic_issue_task_bulk` returns `structuredContent: {"items": [...], "count": N}` where each item is a per-callback result (`callback_id`, `success`, `task`, or `error`), with summary text in `content`.
- Tool failures appear as MCP error results (`isError: true`) with a text message. Check `isError` first, then `content`, then `structuredContent`.
- Error classes include authentication/scope failures, `permission denied`, not found (wrong ID/operation/stale), invalid input, timeout, and task failed.
- Verify counts and returned IDs against what you requested. Do not assume every requested item in a batch exists.

## High-risk / destructive actions requiring explicit operator confirmation

Before any of these, state the exact target (operation, callback/task display ID, artifact/credential/payload UUID, etc.) and obtain explicit approval:

- Issuing tasks: `mythic_issue_task`, `mythic_issue_script_only_task`, `mythic_issue_task_bulk`, `mythic_reissue_task`, `mythic_reissue_task_with_handler` (reissue creates a new task).
- Requesting OPSEC bypass: `mythic_request_opsec_bypass`.
- Creating, rebuilding, updating, or deleting payloads: `mythic_create_payload`, `mythic_rebuild_payload`, `mythic_update_payload`, `mythic_delete_payload`.
- Creating/importing/updating/deleting callbacks, importing callback config, or changing P2P edges.
- Deleting callbacks, credentials, artifacts, tags, tag types, files, or screenshots.
- Creating/importing C2 instances or hosting files on a C2 profile.
- Creating or deleting API tokens (`mythic_create_api_token`, `mythic_delete_api_token`).
- Any action that alters persistence, confidentiality, availability, or operation state.

### Impactful action checklist

Before calling any tool marked **[CONFIRM]** in [references/workflows.md](references/workflows.md):

1. Confirm the target Mythic operation via `mythic_get_current_user` and confirm the action stays within the operator-approved scope.
2. Resolve targets from a fresh list/detail result; state display IDs, UUIDs, or names exactly.
3. State the tool, arguments, expected effect, and blast radius; obtain explicit operator approval.
4. After execution, check `isError`, returned IDs/counts, and any partial-failure entries; report accurately.
5. On any permission, scope, or operation error, stop and report—do not retry or seek another path.

### When to stop and ask the operator

- Authentication, required-scope, operation, or permission-denied errors occur.
- A target is outside the operator-approved Mythic operation scope, an ID cannot be resolved, or data looks outside the approved scope.
- The desired action is destructive or high-impact and has not been explicitly approved.
- Task status/output is ambiguous, the task is blocked by OPSEC, or output is too large to summarize safely.

## Common pitfalls

- Passing internal database IDs where display IDs are required (callback/task arguments, tag `source_id`).
- Treating `response_text` Base64 as plaintext instead of decoding it.
- Assuming `mythic_wait_for_task` timeout means failure; poll `mythic_get_task` instead.
- Assuming every ID in `mythic_get_tasks_batch` exists; missing tasks are omitted.
- Treating bulk tasking as all-or-nothing; inspect per-callback `success`/`error` in `structuredContent.items`.
- Reissuing a task without operator approval; `mythic_reissue_task` / `mythic_reissue_task_with_handler` create a new task.
- Calling `mythic_login`/`mythic_logout`/`mythic_refresh_token` in token mode.
- Using `payload_uuid` with `mythic_get_payload_commands`, which takes integer `payload_id`.
- Expecting global C2 listener control or operation/operator administration tools; only read-only `mythic_get_operations` exists, and Mythic may return only the current operation.

## Manual JSON helper pointer

For local/manual validation, use `local-test/scripts/call_mcp_tool.py`. It is **not** needed for normal MCP operation and never hardcodes or prints credentials.

```bash
# HTTP (default http://127.0.0.1:3333/mcp)
python3 local-test/scripts/call_mcp_tool.py --tool mythic_is_authenticated

# Decode MIME-linewrapped Base64 response_text
python3 local-test/scripts/call_mcp_tool.py --tool mythic_get_task_output \
  --args '{"task_id": 42}' --decode-response-text
```

See [references/conventions.md](references/conventions.md) for all flags and stdio usage, and [references/troubleshooting.md](references/troubleshooting.md) for diagnosing failures. Never place tokens or passwords in tool arguments; server authentication comes from inherited server environment variables.
