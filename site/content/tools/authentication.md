# Authentication

Login, logout, API token lifecycle, session management.

!!! note "Authentication modes"
    - **API token mode (`MYTHIC_API_TOKEN=mtk_…`):** token-only; no `mythic_login` is needed or allowed. Mythic 4 API tokens are bound to one operation by the Mythic server. Recommended production setup: `MYTHIC_API_TOKEN=mtk_…` plus `MYTHIC_EXPECTED_OPERATION`.
    - **JWT in `MYTHIC_API_TOKEN`:** accepted for API compatibility, but JWTs are not server-bound to an operation. Pair with `MYTHIC_EXPECTED_OPERATION` so MCP operation scoping enforces single-operation isolation.
    - **Username/password mode:** call `mythic_login` (or configure `MYTHIC_USERNAME`/`MYTHIC_PASSWORD`). Requires `MYTHIC_EXPECTED_OPERATION` for strict single-operation isolation.
    - `mythic_is_authenticated` validates credentials/API token via whoami and returns `authenticated` or `not authenticated` without leaking secrets. `mythic_get_current_user` always reports the server's pinned operation. `mythic_create_api_token` defaults `operator_id` to the pinned user and requires admin to target another operator; `mythic_delete_api_token` verifies token operation and ownership before deletion.
    - In token mode, `mythic_logout` and `mythic_refresh_token` are unsupported; rotate the token in Mythic and restart the server.

!!! info "Auto-generated"
    This page is **generated from source code** by the schema extractor.
    Do not edit by hand — changes will be overwritten.

---


## `mythic_login`

Authenticate with Mythic server using username and password. Disabled when the server is configured with MYTHIC_API_TOKEN (API token auth does not require login).

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `username` | `string` | :material-check-bold:{ title="Required" } **required** | Mythic username |
| `password` | `string` | :material-check-bold:{ title="Required" } **required** | Mythic password |


---


## `mythic_logout`

End the current username/password Mythic session and clear authentication. Not supported when the server is configured with MYTHIC_API_TOKEN.

_No parameters._

---


## `mythic_is_authenticated`

Validate the configured credentials/API token with Mythic (whoami) and report whether authentication succeeds and the server's pinned operation can be verified. Returns authenticated or not authenticated without exposing secrets.

_No parameters._

---


## `mythic_get_current_user`

Get information about the current authenticated user and the server's pinned operation. current_operation always reports the pinned operation, never a drifted upstream whoami value.

_No parameters._

---


## `mythic_create_api_token`

Create a new Mythic 4 API token bound to the server's pinned operation. Tokens are opaque (mtk_...) and shown only once at creation. Specify least-privilege scopes (e.g. ['task.read','callback.read'] or wildcards like ['task.*'] or ['*']); scopes default to ['*'] when omitted, and '*' or wildcard scopes grant broad access and should be used with care. operation_id is optional; when provided it must match the pinned operation ID. operator_id defaults to the authenticated user; specifying another operator requires the authenticated user to be an admin.

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `scopes` | `[]string` | _optional_ | API token scopes required by Mythic 4 (e.g. ['task.read','callback.read'], ['task.*'], or ['*']). Defaults to ['*'] when omitted; '*' and wildcard scopes grant broad access. |
| `name` | `string` | _optional_ | Optional descriptive name for the token |
| `operation_id` | `int` | _optional_ | Optional operation ID the token is scoped to. Must match the server's pinned operation ID; defaults to the pinned operation when omitted. |
| `operator_id` | `int` | _optional_ | Optional bot/operator ID that owns the token. Defaults to the authenticated user; another operator requires an admin authenticated user. |
| `token_type` | `*string` | _optional_ | Deprecated: ignored on Mythic 4. API token type is determined by the server. |


---


## `mythic_delete_api_token`

Delete an existing API token after verifying it belongs to the server's pinned operation and is owned by the authenticated operator (admins may manage tokens owned by other operators within the same pinned operation). Tokens outside the pinned operation are rejected.

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `token_id` | `int` | :material-check-bold:{ title="Required" } **required** | ID of the token to delete |


---


## `mythic_refresh_token`

Refresh the current JWT access token to extend a username/password session. Not supported when the server is configured with MYTHIC_API_TOKEN.

_No parameters._

---


