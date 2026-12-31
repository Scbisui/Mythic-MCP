# Authentication

Login, logout, API token lifecycle, session management.

!!! note "Authentication modes"
    - **API token mode (`MYTHIC_API_TOKEN=mtk_…`):** token-only; no `mythic_login` is needed or allowed. Mythic 4 API tokens are bound to an operation by the Mythic server, and operation access is enforced by Mythic permissions and token binding.
    - **JWT in `MYTHIC_API_TOKEN`:** accepted for API compatibility; operation access is governed by the authenticated identity's Mythic permissions.
    - **Username/password mode:** call `mythic_login` (or configure `MYTHIC_USERNAME`/`MYTHIC_PASSWORD`). Operation access is governed by the authenticated operator's Mythic permissions.
    - `mythic_is_authenticated` validates credentials/API token via whoami and returns `authenticated` or `not authenticated` without leaking secrets. `mythic_get_current_user` reports the authenticated user and their current Mythic operation. Tools validate caller-supplied `operation_id` values against the current operation and fail closed on cross-operation requests. `mythic_create_api_token` defaults `operator_id` to the authenticated user, binds the token to the current operation, and requires admin to target another operator; `mythic_delete_api_token` verifies token operation and ownership before deletion.
    - In token mode, `mythic_login`, `mythic_logout`, and `mythic_refresh_token` are unsupported; rotate the token in Mythic and restart the server.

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

Validate the configured credentials/API token with Mythic (whoami) and report whether authentication succeeds and a current operation is available. Returns authenticated or not authenticated without exposing secrets.

_No parameters._

---


## `mythic_get_current_user`

Get information about the current authenticated user and their current Mythic operation.

_No parameters._

---


## `mythic_create_api_token`

Create a new Mythic 4 API token bound to the current Mythic operation. Tokens are opaque (mtk_...) and shown only once at creation. Specify least-privilege scopes (e.g. ['task.read','callback.read'] or wildcards like ['task.*'] or ['*']); scopes default to ['*'] when omitted, and '*' or wildcard scopes grant broad access and should be used with care. operation_id is optional; when provided it must match the current operation ID. operator_id defaults to the authenticated user; specifying another operator requires the authenticated user to be an admin.

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `scopes` | `[]string` | _optional_ | API token scopes required by Mythic 4 (e.g. ['task.read','callback.read'], ['task.*'], or ['*']). Defaults to ['*'] when omitted; '*' and wildcard scopes grant broad access. |
| `name` | `string` | _optional_ | Optional descriptive name for the token |
| `operation_id` | `int` | _optional_ | Optional operation ID the token is scoped to. Must match the current operation ID; defaults to the current operation when omitted. |
| `operator_id` | `int` | _optional_ | Optional bot/operator ID that owns the token. Defaults to the authenticated user; another operator requires an admin authenticated user. |
| `token_type` | `*string` | _optional_ | Deprecated: ignored on Mythic 4. API token type is determined by the server. |


---


## `mythic_delete_api_token`

Delete an existing API token after verifying it belongs to the current Mythic operation and is owned by the authenticated operator (admins may manage tokens owned by other operators within the current operation). Tokens outside the current operation are rejected.

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `token_id` | `int` | :material-check-bold:{ title="Required" } **required** | ID of the token to delete |


---


## `mythic_refresh_token`

Refresh the current JWT access token to extend a username/password session. Not supported when the server is configured with MYTHIC_API_TOKEN.

_No parameters._

---


