# Authentication

Login, logout, API token lifecycle, session management, accessible operation discovery.

> **Authentication modes**
>
> - **API token mode (`MYTHIC_API_TOKEN=mtk_…`):** token-only; no `mythic_login` is needed or allowed. Mythic 4 API tokens are bound to one operation by the Mythic server. **Recommended: `MYTHIC_API_TOKEN=mtk_…`.** Only `MYTHIC_URL` is required for startup.
> - **JWT in `MYTHIC_API_TOKEN`:** accepted for API compatibility, but JWTs are not server-bound to an operation. Mythic platform permissions and scopes govern operation access.
> - **Username/password mode:** call `mythic_login` (or configure `MYTHIC_USERNAME`/`MYTHIC_PASSWORD`). Mythic platform permissions govern operation access, including multiple operations assigned to the user.
> - `mythic_is_authenticated` validates credentials/API token via whoami and returns `authenticated` or `not authenticated` without leaking secrets. `mythic_get_current_user` reports the authenticated user's Mythic whoami details. `mythic_get_operations` is read-only and lists operations visible to the authenticated session; Mythic filters rows and fields by permission (non-admin sessions may see only their current operation). `mythic_create_api_token` and `mythic_delete_api_token` forward requests to Mythic, which enforces operation, operator, and scope permissions.
> - In token mode, `mythic_logout` and `mythic_refresh_token` are unsupported; rotate the token in Mythic and restart the server.

> Tool descriptions mirror Mythic MCP Server metadata. Call MCP `tools/list` for the live JSON Schema if exact schema validation is needed. See [SKILL.md](../../SKILL.md) for operating rules.

---

## `mythic_login`

Authenticate with Mythic server using username and password. Disabled when the server is configured with MYTHIC_API_TOKEN (API token auth does not require login).

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `username` | `string` | **required** | Mythic username |
| `password` | `string` | **required** | Mythic password |

---

## `mythic_logout`

End the current username/password Mythic session and clear authentication. Not supported when the server is configured with MYTHIC_API_TOKEN.

_No parameters._

---

## `mythic_is_authenticated`

Validate the configured credentials/API token with Mythic (whoami) and report whether authentication succeeds. Returns authenticated or not authenticated without exposing secrets.

_No parameters._

---

## `mythic_get_current_user`

Get information about the current authenticated user from Mythic.

_No parameters._

---

## `mythic_get_operations`

List Mythic operations visible to the authenticated session (read-only). Mythic enforces operation permissions and filters returned rows and fields.

_No parameters._

---

## `mythic_create_api_token`

Create a new Mythic 4 API token. Tokens are opaque (mtk_...) and shown only once at creation. Specify least-privilege scopes (e.g. ['task.read','callback.read'] or wildcards like ['task.*'] or ['*']); scopes default to ['*'] when omitted, and '*' or wildcard scopes grant broad access and should be used with care. operation_id is optional; it is passed to Mythic, which enforces access; omitted uses Mythic's current/default operation. operator_id is optional and passed to Mythic, which enforces permissions; omitted defaults to the authenticated user.

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `scopes` | `[]string` | _optional_ | API token scopes required by Mythic 4 (e.g. ['task.read','callback.read'], ['task.*'], or ['*']). Defaults to ['*'] when omitted; '*' and wildcard scopes grant broad access. |
| `name` | `string` | _optional_ | Optional descriptive name for the token |
| `operation_id` | `int` | _optional_ | Optional operation ID the token is scoped to; passed to Mythic, which enforces access. Omit to use Mythic's current/default operation. |
| `operator_id` | `int` | _optional_ | Optional operator ID that owns the token; passed to Mythic, which enforces permissions. Defaults to the authenticated user. |
| `token_type` | `*string` | _optional_ | Deprecated: ignored on Mythic 4. API token type is determined by the server. |

---

## `mythic_delete_api_token`

Delete an existing API token by its ID. Mythic enforces authorization for the authenticated session.

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `token_id` | `int` | **required** | ID of the token to delete |

---

## `mythic_refresh_token`

Refresh the current JWT access token to extend a username/password session. Not supported when the server is configured with MYTHIC_API_TOKEN.

_No parameters._

---
