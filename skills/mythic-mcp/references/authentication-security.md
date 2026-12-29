# Authentication and Security

The Mythic MCP Server is designed for external agents that must stay inside one Mythic operation. It authenticates to Mythic v4, pins one operation for the lifetime of the server process, and fails closed on cross-operation data.

## Server environment configuration

Configuration is environment-only. Use placeholders such as `mtk_your-token` and `your-operation` in examples; never put real secrets in prompts, logs, or documentation.

| Variable | Required | Purpose |
|---|---|---|
| `MYTHIC_URL` | Yes | Mythic base URL, for example `https://mythic.lab:7443` |
| `MYTHIC_API_TOKEN` | No | Mythic 4 API token (`mtk_...`) or JWT. When set, the server runs in **token-only mode** |
| `MYTHIC_EXPECTED_OPERATION` | Strongly recommended | Exact operation-name lock. Required for strict single-operation isolation with JWT or username/password auth |
| `MYTHIC_USERNAME` / `MYTHIC_PASSWORD` | No | Username/password login mode; not usable while `MYTHIC_API_TOKEN` is set |
| `MYTHIC_SSL` | No | Default `true`; controls whether the Mythic URL is treated as HTTPS |
| `MYTHIC_SKIP_TLS_VERIFY` | No | Default `false`; skip TLS certificate verification for lab/self-signed certificates |
| `MCP_TRANSPORT` | No | `http` or `stdio`. Set explicitly; the current binary falls back to `http` when unset (some docs describe `stdio` as the default) |
| `MCP_HTTP_PORT` | No | HTTP listen port, default `3333` |
| `MYTHIC_DOCS_URL` | No | Mythic documentation server URL, default `http://mythic_documentation:8090` |

Additional optional settings include `MCP_HTTP_ADDR`, `TIMEOUT` (default `30s`), `LOG_LEVEL`, and file-vending settings (`FILE_VENDING_ENABLED`, `FILE_VENDING_BASE_URL`, `FILE_STORAGE_PATH`, `FILE_TOKEN_EXPIRY`, `FILE_MAX_SIZE_MB`, `FILE_CLEANUP_INTERVAL`). File-vending download URLs are one-time and expire (default 5 minutes); treat them as sensitive.

### Transports and endpoints

- **HTTP (Streamable HTTP MCP):** `MCP_TRANSPORT=http MCP_HTTP_PORT=3333`. The MCP endpoint is `http://<host>:<port>/mcp`. Health check is `/healthz`; file vending, when enabled, serves `/download/`.
- **stdio:** `MCP_TRANSPORT=stdio`. The MCP client spawns the binary and speaks JSON-RPC over stdin/stdout; server logs go to stderr.

Recommended production configuration:

```bash
MYTHIC_URL=https://mythic.lab:7443
MYTHIC_API_TOKEN=mtk_your-token
MYTHIC_EXPECTED_OPERATION=your-operation
MCP_TRANSPORT=http MCP_HTTP_PORT=3333
```

## Authentication modes

### API token mode vs username/password mode

**API token mode** is entered whenever `MYTHIC_API_TOKEN` is non-empty (after trimming whitespace). It is the recommended mode for production and external agents.

- No `mythic_login` is required or allowed.
- `mtk_...` tokens are opaque Mythic 4 API tokens bound by Mythic to one operation.
- `mythic_login` returns an error and **never clears the configured token**.
- `mythic_logout` and `mythic_refresh_token` return unsupported errors.
- To rotate the token, create a replacement in Mythic and restart the MCP server with the new `MYTHIC_API_TOKEN`. There is no in-session rotation tool.
- `mythic_is_authenticated` validates the token through a fresh upstream `whoami` (honoring `MYTHIC_EXPECTED_OPERATION`) and reports `authenticated` or `not authenticated` without exposing secrets.
- `mythic_get_current_user` always reports the server's pinned operation and restores the SDK client's current operation if upstream `whoami` drifts.

**Username/password mode** is for local development, CI, and password-mode E2E flows.

- Set `MYTHIC_USERNAME` / `MYTHIC_PASSWORD` or call `mythic_login {"username": "...", "password": "..."}`.
- The server starts unauthenticated; login happens on `mythic_login` or the first guarded data tool call when credentials are configured.
- Set `MYTHIC_EXPECTED_OPERATION` for strict single-operation isolation; username/password sessions are not server-bound to an operation the way `mtk_...` tokens are.
- A failed login or expected-operation mismatch clears SDK credentials and records a fatal auth block rather than retrying silently. The caller must explicitly call `mythic_login` again with valid credentials.
- `mythic_logout` atomically sets the logged-out state, clears the pinned operation, and clears SDK credentials. Subsequent data calls and `mythic_is_authenticated` do not silently re-authenticate.
- `mythic_refresh_token` refreshes the JWT and then revalidates the pinned/expected operation; a mismatch clears authentication.

### JWT caveat

`MYTHIC_API_TOKEN` accepts a JWT for compatibility, but a JWT is **not server-bound to an operation** by Mythic. Always pair it with `MYTHIC_EXPECTED_OPERATION`. Isolation then relies on the MCP server's expected-operation check and fail-closed operation filtering. Legacy Mythic 3.x API tokens are not accepted by Mythic 4 and must be regenerated.

### Scopes and least privilege

Mythic 4 API tokens carry scopes such as `callback.read`, `task.read`, `task.write`, or wildcards such as `task.*` and `*`.

- The MCP server does not clamp requested scopes; Mythic enforces the caller's scope ceiling and authorization. Request only the scopes required for the task.
- `mythic_create_api_token` defaults to `["*"]` when `scopes` are omitted. That is broad access; specify least-privilege scopes unless the operator explicitly approves wildcard scope.
- Missing-scope failures are classified as authentication failures and translated with a hint such as: `the API token is missing a required Mythic 4 scope; recreate it with the needed scopes`. Messages may contain `missing_scope`, `required scope`, `required scope: ...`, `does not have the required scope`, or `insufficient_scope`.
- Rotate a scoped token in Mythic and restart the MCP server. Do not retry the same failing call in a loop.

## Authentication tool behavior

| Tool | Behavior |
|---|---|
| `mythic_login` | Disabled in token mode (error mentions `MYTHIC_API_TOKEN`; configured token is untouched). In password mode, authenticates and immediately pins operation; mismatch returns error and clears credentials. |
| `mythic_logout` | Rejected in token mode (`API-token sessions cannot be logged out`). In password mode, clears session, pinned operation, and credentials; blocks implicit re-login. |
| `mythic_refresh_token` | Rejected in token mode (`refresh is not supported for API tokens`). In password mode, refreshes and re-verifies pinned/expected operation before success. |
| `mythic_is_authenticated` | Validates credentials/token via fresh `whoami`, respecting logout state and pinned/expected operation. Returns text `authenticated` / `not authenticated` and structured `{"authenticated": bool}`; never leaks secrets and does not return an error just because auth is invalid. |
| `mythic_get_current_user` | Returns current operator details. `current_operation` is forced to the server's pinned operation, never a drifted upstream value. |
| `mythic_create_api_token` | Creates a Mythic 4 API token in the pinned operation. See rules below. |
| `mythic_delete_api_token` | Deletes a token after verifying operation and ownership. See rules below. |

### `mythic_create_api_token` rules

- `operation_id` is optional; when provided it must equal the pinned operation ID or the call is rejected before contacting Mythic. When omitted, the pinned operation is used.
- `operator_id` defaults to the authenticated (pinned) operator. Another operator requires the authenticated user to be an admin; non-admin cross-operator requests are rejected.
- `scopes` defaults to `["*"]` when omitted. Prefer explicit least-privilege scopes.
- `token_type` is deprecated and ignored on Mythic 4.
- After creation, the server verifies the returned token's `operation_id` and `operator_id` match expectations; mismatches return `permission denied`.
- The token value is **shown only once** in both the text and structured content. Capture it only when the operator requested creation, store it securely, and never echo it to logs or unrelated parties.

### `mythic_delete_api_token` rules

- Requires a positive `token_id`.
- The server fetches tokens visible in the pinned operation and rejects tokens not found there or belonging to another operation.
- The token must belong to the pinned authenticated operator, unless the authenticated user is an admin (admins may manage other operators' tokens within the same pinned operation).
- Only after verification does the server call Mythic to delete the token.

## Operation isolation and safety architecture

- **Pinning:** On the first guarded data tool call (or immediately after `mythic_login` / startup authentication), the server calls `whoami`, resolves the authenticated user's current operation, and pins its ID/name for the process lifetime. Subsequent calls reuse the pin and call `SetCurrentOperation(pinnedID)`.
- **Expected-operation lock:** If `MYTHIC_EXPECTED_OPERATION` is set, the resolved operation name must match exactly. A mismatch returns `permission denied: operation mismatch ...` and blocks the tool call; the server never auto-switches operations. Failed login/mismatch clears credentials and records the fatal auth block.
- **Guard middleware:** Every MCP `tools/call` passes through the operation guard except the auth-status tools `mythic_login`, `mythic_logout`, and `mythic_is_authenticated`. All data tools require a resolved pinned operation.
- **Fail-closed filtering/validation:** Operation-owned rows returned by Mythic must have `operation_id > 0` and exactly equal the pinned operation ID. Rows with missing, zero, or mismatched operation IDs are rejected or filtered out. Tables without a direct `operation_id` use verified ownership joins (for example callback tokens and loaded commands via their callback, and ATT&CK task mappings via the task).
- **Explicit `operation_id` arguments:** Tools that accept `operation_id` (`mythic_get_hosts`, `mythic_get_host_network_map`, `mythic_get_payload_on_host`, `mythic_get_latest_responses`, `mythic_create_api_token`) accept only the pinned ID; any other value is rejected as cross-operation access. Omit it to use the pinned operation.
- **Logout semantics:** Password-mode logout clears pinned state and credentials atomically. Token-mode logout is unsupported, so the API token session remains active.
- **Global read-only metadata exceptions:** C2 profile definitions/parameters, commands, payload types/build parameters, and MITRE ATT&CK definitions are shared server-wide metadata with no operation ownership. They are exposed read-only. C2 profile `running` state is visible but global listener control/output is not exposed.
- **Intentional omissions:** The server does not expose operation management, operator administration, global settings, event logs, cross-operation list endpoints, or global C2 listener start/stop/output. Examples of removed/absent tools include `mythic_get_operations`, `mythic_set_current_operation`, `mythic_get_operators`, `mythic_start_c2_profile`, `mythic_stop_c2_profile`, and `mythic_get_c2_profile_output`.

Do not attempt to bypass these controls: no operation switching, no probing other operation IDs, no calls to removed tools, no attempts to read cross-operation data via other list/filter tools, and no retry loops after a fail-closed permission error.

## Agent guardrails

- **Authorized use only.** Use this server only within an operator-approved engagement and operation, following the operator's rules of engagement and all applicable law/policy.
- **Stay in scope.** Confirm the pinned operation during preflight and keep every action inside it.
- **Confirm high-impact/destructive actions.** Obtain explicit operator approval before issuing tasks (including bulk/script-only), requesting OPSEC bypass, creating/rebuilding/deleting payloads, deleting callbacks/credentials/artifacts/tags/files/screenshots, importing callback configs or changing edges, creating C2 instances or hosting files, and creating/deleting API tokens. State exact targets and likely impact first.
- **Handle secrets carefully.** Never echo API tokens, passwords, credential values, session material, or signed download URLs unless specifically required for the approved handoff. Use placeholder examples like `mtk_your-token` and `your-operation`. Do not log tool arguments or environment variables containing secrets.
- **Report auth/scope/operation failures.** If authentication fails, a required scope is missing, or an operation mismatch/permission error occurs, stop and report the exact error to the operator. Do not retry in loops, rotate tokens on your own, or probe alternate IDs/operations.
- **Do not guess IDs or fabricate data.** Use IDs from current tool results. Treat empty results and missing batch items as real outcomes, not as permission to widen scope.

See [Conventions](conventions.md), [Workflows](workflows.md), and [Troubleshooting](troubleshooting.md) for execution details.
