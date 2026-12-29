# Configuration

All configuration is via **environment variables**. No config files needed.

## Required

| Variable | Description | Example |
|----------|-------------|---------|
| `MYTHIC_URL` | Full URL to your Mythic instance | `https://mythic.lab:7443` |

## Authentication

| Variable | Default | Description |
|----------|---------|-------------|
| `MYTHIC_API_TOKEN` | — | Mythic 4 API token (`mtk_…`) or JWT. When set, the server runs in **token-only** mode: no `mythic_login` is required or allowed. `mtk_…` tokens are bound to one operation by the Mythic server; JWT tokens are accepted for API compatibility but are **not** server-bound, so use `MYTHIC_EXPECTED_OPERATION` with them. **Recommended.** |
| `MYTHIC_EXPECTED_OPERATION` | — | Exact Mythic operation name lock. When set, the server's resolved current operation must match or data tool calls are blocked with a permission error. Strongly recommended with every mode, and **required for strict single-operation isolation with JWT or username/password auth**. |
| `MYTHIC_USERNAME` | — | Username for username/password login mode (alternative to API token) |
| `MYTHIC_PASSWORD` | — | Password for username/password login mode |
| `MYTHIC_SKIP_TLS_VERIFY` | `false` | Skip TLS certificate verification |

!!! note "Mythic 4 authentication"
    Both opaque API tokens (`mtk_…`) and JWT access tokens are sent with
    `Authorization: Bearer`. Mythic 3.x API tokens are no longer accepted by
    Mythic 4 and must be regenerated with the required scopes. `mythic_create_api_token`
    accepts `scopes` (defaults to `["*"]`, which grants broad access — prefer
    least-privilege scopes) and returns the token value only once. API tokens
    are bound to one operation in Mythic; the server pins the authenticated
    user's current operation for its lifetime and only exposes data tools for
    that operation (handlers also reject/filter rows from other operations).

!!! note "API token mode vs username/password"
    When `MYTHIC_API_TOKEN` is configured, the server starts in token-only
    mode: `mythic_login` is disabled and returns an error without clearing the
    configured token, and `mythic_logout` / `mythic_refresh_token` return clear
    unsupported errors. `mythic_is_authenticated` validates the token via whoami
    (respecting `MYTHIC_EXPECTED_OPERATION`) and returns `authenticated` or
    `not authenticated` without exposing secrets. `mythic_get_current_user`
    always reports the server's pinned operation even if whoami drifts.
    `mythic_create_api_token` defaults `operator_id` to the pinned user and
    requires an admin user to target another operator; `mythic_delete_api_token`
    verifies token ownership and operation before deleting.

    Username/password login remains available for local development, CI, and
    E2E testing. E2E tests can also run in API-token mode with
    `MYTHIC_API_TOKEN` + `MYTHIC_EXPECTED_OPERATION` (no username/password
    needed); password mode remains required for the real login/logout/refresh
    test flows. For password mode, set `MYTHIC_USERNAME`/`MYTHIC_PASSWORD` or
    call `mythic_login`, and set `MYTHIC_EXPECTED_OPERATION` as well for strict
    single-operation isolation, since username/password sessions are not
    server-bound to an operation the way `mtk_…` API tokens are.

Recommended production configuration:

```bash
MYTHIC_URL=https://mythic.lab:7443
MYTHIC_API_TOKEN=mtk_…                  # Mythic 4 API token
MYTHIC_EXPECTED_OPERATION=your-operation
```

## Optional — Transport

| Variable | Default | Description |
|----------|---------|-------------|
| `MCP_TRANSPORT` | `stdio` | `stdio` or `http` |
| `MCP_HTTP_PORT` | `3333` | Port for HTTP/SSE mode |

## Optional — Documentation

| Variable | Default | Description |
|----------|---------|-------------|
| `MYTHIC_DOCS_PATH` | `/root/mythic/documentation-docker/content` | Path to Mythic docs content directory |
| `LOG_LEVEL` | `info` | Logging verbosity (`debug`, `info`, `warn`, `error`) |
