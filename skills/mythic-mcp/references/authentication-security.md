# Authentication and Security

The Mythic MCP Server is designed for external agents operating against Mythic C2. It authenticates to Mythic v4 and forwards tool calls to Mythic. Operation permissions are managed solely by the Mythic C2 server (platform permissions, scopes, and API token operation binding); the MCP server does not pin, filter, or reject operations locally.

## Server environment configuration

Configuration is environment-only. Only `MYTHIC_URL` is required for startup. Use placeholders such as `mtk_your-token` and `your-operation` in examples; never put real secrets in prompts, logs, or documentation.

| Variable | Required | Purpose |
|---|---|---|
| `MYTHIC_URL` | Yes | Mythic base URL, for example `https://mythic.lab:7443` |
| `MYTHIC_API_TOKEN` | No | Mythic 4 API token (`mtk_...`) or JWT. When set, the server runs in **token-only mode** |
| `MYTHIC_USERNAME` / `MYTHIC_PASSWORD` | No | Username/password login mode; not usable while `MYTHIC_API_TOKEN` is set |
| `MYTHIC_SSL` | No | Default `true`; controls whether the Mythic URL is treated as HTTPS |
| `MYTHIC_SKIP_TLS_VERIFY` | No | Default `false`; skip TLS certificate verification for lab/self-signed certificates |
| `MCP_TRANSPORT` | No | `http` or `stdio`. Set explicitly; the current binary falls back to `http` when unset (some docs describe `stdio` as the default) |
| `MCP_HTTP_PORT` | No | HTTP listen port, default `3333` |
| `MCP_HTTP_AUTH_MODE` | No | MCP HTTP endpoint authentication: `none` (default) or `mythic-token`; `mythic-token` requires `Authorization: Bearer <Mythic API token>` on every `/mcp` request and is HTTP-only |
| `MYTHIC_DOCS_URL` | No | Mythic documentation server URL, default `http://mythic_documentation:8090` |

Additional optional settings include `MCP_HTTP_ADDR`, `TIMEOUT` (default `30s`), `LOG_LEVEL`, and file-vending settings (`FILE_VENDING_ENABLED`, `FILE_VENDING_BASE_URL`, `FILE_STORAGE_PATH`, `FILE_TOKEN_EXPIRY`, `FILE_MAX_SIZE_MB`, `FILE_CLEANUP_INTERVAL`). File-vending download URLs are one-time and expire (default 5 minutes); treat them as sensitive.

### Transports and endpoints

- **HTTP (Streamable HTTP MCP):** `MCP_TRANSPORT=http MCP_HTTP_PORT=3333`. The MCP endpoint is `http://<host>:<port>/mcp`. Health check is `/healthz`; file vending, when enabled, serves `/download/`.
- **stdio:** `MCP_TRANSPORT=stdio`. The MCP client spawns the binary and speaks JSON-RPC over stdin/stdout; server logs go to stderr.

Recommended production configuration:

```bash
MYTHIC_URL=https://mythic.lab:7443
MYTHIC_API_TOKEN=mtk_your-token
MCP_TRANSPORT=http MCP_HTTP_PORT=3333
```

For Streamable HTTP deployments that authenticate each MCP client with its own Mythic API token:

```bash
MYTHIC_URL=https://mythic.lab:7443
MCP_TRANSPORT=http MCP_HTTP_PORT=3333
MCP_HTTP_AUTH_MODE=mythic-token
```

### MCP HTTP client authentication

`MCP_HTTP_AUTH_MODE` controls authentication from MCP clients to the HTTP `/mcp` endpoint. It is independent of the server's own Mythic connection and is available only with `MCP_TRANSPORT=http`.

- `none` (default): `/mcp` requires no MCP-level credential. Use network controls or `mythic-token` in shared environments.
- `mythic-token`: every `/mcp` request must include `Authorization: Bearer mtk_...` (configure it in the MCP client's HTTP headers). Missing, invalid, revoked, or malformed tokens return HTTP `401`, and token validation failures do not expose token values.
- Each request's token is validated with Mythic `whoami` on every request, so revoking a token in Mythic stops both new and existing MCP sessions.
- Each client token gets an isolated Mythic client and MCP server. A session created with one token cannot be used with another token (`403`).
- Server-level `MYTHIC_API_TOKEN`, `MYTHIC_USERNAME`, and `MYTHIC_PASSWORD` are **not** used for MCP HTTP requests in this mode; there is no server-token fallback.
- The child session runs in token mode, so `mythic_login`, `mythic_logout`, and `mythic_refresh_token` are rejected as in token mode.
- `/healthz` remains unauthenticated, and `/download/{file_id}?token=...` keeps its one-time URL token protection.

## Authentication modes

### API token mode vs username/password mode

**API token mode** is entered whenever `MYTHIC_API_TOKEN` is non-empty (after trimming whitespace). It is the recommended mode for production and external agents.

- No `mythic_login` is required or allowed.
- `mtk_...` tokens are opaque Mythic 4 API tokens bound by Mythic to one operation.
- `mythic_login` returns an error and **never clears the configured token**.
- `mythic_logout` and `mythic_refresh_token` return unsupported errors.
- To rotate the token, create a replacement in Mythic and restart the MCP server with the new `MYTHIC_API_TOKEN`. There is no in-session rotation tool.
- `mythic_is_authenticated` validates the token through a fresh upstream `whoami` and reports `authenticated` or `not authenticated` without exposing secrets.
- `mythic_get_current_user` reports the authenticated user's Mythic whoami details.

**Username/password mode** is for local development, CI, and password-mode E2E flows.

- Set `MYTHIC_USERNAME` / `MYTHIC_PASSWORD` or call `mythic_login {"username": "...", "password": "..."}`.
- The server starts unauthenticated; login happens on `mythic_login` or the first guarded data tool call when credentials are configured.
- Operation access is enforced by Mythic platform permissions and scopes. Password/JWT users may access multiple operations assigned to their Mythic account; the MCP server forwards requests and optional `operation_id` arguments to Mythic and does not pin, filter, or reject operations locally.
- A failed login clears SDK credentials and records a fatal auth block rather than retrying silently. The caller must explicitly call `mythic_login` again with valid credentials.
- `mythic_logout` atomically sets the logged-out state, clears session state, and clears SDK credentials. Subsequent data calls and `mythic_is_authenticated` do not silently re-authenticate.
- `mythic_refresh_token` refreshes the JWT; any refresh failure clears authentication.

### JWT caveat

`MYTHIC_API_TOKEN` accepts a JWT for compatibility, but a JWT is **not server-bound to an operation** by Mythic. Operation access is governed by the authenticated identity's Mythic permissions and scopes. Use an `mtk_...` API token where Mythic operation binding is required. Legacy Mythic 3.x API tokens are not accepted by Mythic 4 and must be regenerated.

### Scopes and least privilege

Mythic 4 API tokens carry scopes such as `callback.read`, `task.read`, `task.write`, or wildcards such as `task.*` and `*`.

- The MCP server does not clamp requested scopes; Mythic enforces the caller's scope ceiling and authorization. Request only the scopes required for the task.
- `mythic_create_api_token` defaults to `["*"]` when `scopes` are omitted. That is broad access; specify least-privilege scopes unless the operator explicitly approves wildcard scope.
- Missing-scope failures are classified as authentication failures and translated with a hint such as: `the API token is missing a required Mythic 4 scope; recreate it with the needed scopes`. Messages may contain `missing_scope`, `required scope`, `required scope: ...`, `does not have the required scope`, or `insufficient_scope`.
- Rotate a scoped token in Mythic and restart the MCP server. Do not retry the same failing call in a loop.

## Authentication tool behavior

| Tool | Behavior |
|---|---|
| `mythic_login` | Disabled in token mode (error mentions `MYTHIC_API_TOKEN`; configured token is untouched). In password mode, authenticates; a failed login clears credentials. |
| `mythic_logout` | Rejected in token mode (`API-token sessions cannot be logged out`). In password mode, clears session state and credentials; blocks implicit re-login. |
| `mythic_refresh_token` | Rejected in token mode (`refresh is not supported for API tokens`). In password mode, refreshes the JWT; a failure clears authentication. |
| `mythic_is_authenticated` | Validates credentials/token via fresh `whoami`, respecting logout state. Returns text `authenticated` / `not authenticated` and structured `{"authenticated": bool}`; never leaks secrets and does not return an error just because auth is invalid. Does not require a current operation. |
| `mythic_get_current_user` | Returns current operator details from Mythic whoami. |
| `mythic_get_operations` | Read-only list of operations visible to the authenticated session; Mythic filters rows and fields by permission (non-admin sessions may see only their current operation). |
| `mythic_create_api_token` | Creates a Mythic 4 API token; operation, operator, and scope permissions are enforced by Mythic. See rules below. |
| `mythic_delete_api_token` | Deletes a token by ID; authorization is enforced by Mythic. See rules below. |

### `mythic_create_api_token` rules

- `operation_id` is optional; when provided it is passed to Mythic, which enforces access. Omit it to use Mythic's current/default operation.
- `operator_id` is optional and passed to Mythic, which enforces permissions; omit it to default to the authenticated user.
- `scopes` defaults to `["*"]` when omitted. Prefer explicit least-privilege scopes.
- `token_type` is deprecated and ignored on Mythic 4.
- The token value is **shown only once** in both the text and structured content. Capture it only when the operator requested creation, store it securely, and never echo it to logs or unrelated parties.

### `mythic_delete_api_token` rules

- Requires a positive `token_id`.
- The server forwards the deletion to Mythic, which enforces operation and ownership authorization for the authenticated session.

## Operation permissions and safety architecture

Operation access is managed by the Mythic C2 server through platform permissions, scopes, and API token operation binding. The MCP server does not lock, pin, filter, or validate operations locally, and does not require an operation-name environment variable.

- **API token binding:** Mythic 4 `mtk_...` API tokens are bound by Mythic to one operation.
- **Password/JWT sessions:** Mythic permissions determine which operations the user can access; a user may be assigned multiple operations.
- **Request forwarding:** Tool calls and optional `operation_id` arguments (`mythic_get_hosts`, `mythic_get_host_network_map`, `mythic_get_payload_on_host`, `mythic_get_latest_responses`, `mythic_search_responses`, `mythic_create_api_token`) are forwarded to Mythic, which enforces access. When `operation_id` is omitted, the SDK uses Mythic's current/default operation where one is required.
- **No local filtering:** Result rows and objects are returned as provided by Mythic; the MCP server does not filter or reject them based on a locally resolved operation.
- **Logout semantics:** Password-mode logout clears session state and credentials atomically. Token-mode logout is unsupported, so the API token session remains active.
- **Global read-only metadata:** C2 profile definitions/parameters, commands, payload types/build parameters, and MITRE ATT&CK definitions are shared server-wide metadata. They are exposed read-only. C2 profile `running` state is visible but global listener control/output is not exposed.
- **Read-only operation discovery:** `mythic_get_operations` returns operations as filtered by Mythic permissions; the MCP server neither widens nor narrows the result locally.
- **Intentional omissions:** The server does not expose operation creation/updates/switching, operator administration, global settings, event logs, or global C2 listener start/stop/output. Examples of removed/absent tools include `mythic_set_current_operation`, `mythic_get_operators`, `mythic_start_c2_profile`, `mythic_stop_c2_profile`, and `mythic_get_c2_profile_output`.

Do not attempt to bypass access controls: no operation switching, no probing other operation IDs, no calls to removed tools, no attempts to read data outside the operator-approved scope via other list/filter tools, and no retry loops after a permission error.

## Agent guardrails

- **Authorized use only.** Use this server only within an operator-approved engagement and operation, following the operator's rules of engagement and all applicable law/policy.
- **Stay in scope.** Confirm the authenticated user and operation details during preflight and keep every action inside the operator-approved scope.
- **Confirm high-impact/destructive actions.** Obtain explicit operator approval before issuing tasks (including bulk/script-only), requesting OPSEC bypass, creating/rebuilding/deleting payloads, deleting callbacks/credentials/artifacts/tags/files/screenshots, importing callback configs or changing edges, creating C2 instances or hosting files, and creating/deleting API tokens. State exact targets and likely impact first.
- **Handle secrets carefully.** Never echo API tokens, passwords, credential values, session material, or signed download URLs unless specifically required for the approved handoff. Use placeholder examples like `mtk_your-token` and `your-operation`. Do not log tool arguments or environment variables containing secrets.
- **Report auth/scope/operation failures.** If authentication fails, a required scope is missing, or an operation/permission error occurs, stop and report the exact error to the operator. Do not retry in loops, rotate tokens on your own, or probe alternate IDs/operations.
- **Do not guess IDs or fabricate data.** Use IDs from current tool results. Treat empty results and missing batch items as real outcomes, not as permission to widen scope.

See [Conventions](conventions.md), [Workflows](workflows.md), and [Troubleshooting](troubleshooting.md) for execution details.
