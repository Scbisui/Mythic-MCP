# Configuration

All configuration is via **environment variables**. No config files are
required by the server itself.

For Docker Compose deployments, copy `.env.example` to `.env` in the repository
root and configure the values there; `docker compose` loads `.env`
automatically and passes the variables into the container. Direct or stdio
runs can set the same variables in the process environment.

## Required

| Variable | Description | Example |
|----------|-------------|---------|
| `MYTHIC_URL` | Full URL to your Mythic instance | `https://mythic.lab:7443` |

## Authentication

| Variable | Default | Description |
|----------|---------|-------------|
| `MYTHIC_API_TOKEN` | — | Mythic 4 API token (`mtk_…`) or JWT. When set, the server runs in **token-only** mode: no `mythic_login` is required or allowed. `mtk_…` tokens are bound to one operation by the Mythic server; JWT tokens are accepted for API compatibility but are **not** server-bound, so Mythic platform permissions and scopes govern operation access. **Recommended.** |
| `MYTHIC_USERNAME` | — | Username for username/password login mode (alternative to API token) |
| `MYTHIC_PASSWORD` | — | Password for username/password login mode |
| `MYTHIC_SSL` | `true` | Use HTTPS/TLS when connecting to Mythic |
| `MYTHIC_SKIP_TLS_VERIFY` | `false` | Skip TLS certificate verification |

!!! note "Mythic 4 authentication"
    Both opaque API tokens (`mtk_…`) and JWT access tokens are sent with
    `Authorization: Bearer`. Mythic 3.x API tokens are no longer accepted by
    Mythic 4 and must be regenerated with the required scopes. `mythic_create_api_token`
    accepts `scopes` (defaults to `["*"]`, which grants broad access — prefer
    least-privilege scopes) and returns the token value only once. API tokens
    are bound to one operation in Mythic. The Mythic C2 server is the sole
    authority for which operations and rows a session can access: the MCP
    server forwards requests and optional `operation_id` values to Mythic and
    does not pin, filter, or reject operations locally. Password/JWT users may
    access multiple operations assigned to their Mythic account.

!!! note "API token mode vs username/password"
    When `MYTHIC_API_TOKEN` is configured, the server starts in token-only
    mode: `mythic_login` is disabled and returns an error without clearing the
    configured token, and `mythic_logout` / `mythic_refresh_token` return clear
    unsupported errors. `mythic_is_authenticated` validates the token via whoami
    and returns `authenticated` or `not authenticated` without exposing
    secrets. `mythic_get_current_user` reports the authenticated user's Mythic
    whoami details. `mythic_create_api_token` and `mythic_delete_api_token`
    forward requests to Mythic, which enforces operation, operator, and scope
    permissions.

    Username/password login remains available for local development, CI, and
    E2E testing. E2E tests can also run in API-token mode with
    `MYTHIC_API_TOKEN` (no username/password needed); password mode remains
    required for the real login/logout/refresh test flows. For password mode,
    set `MYTHIC_USERNAME`/`MYTHIC_PASSWORD` or call `mythic_login`; Mythic
    platform permissions govern operation access. Non-auth E2E tests share one
    authenticated MCP session per test process to avoid repeated logins; auth
    tests use isolated sessions. After the suite finishes, the E2E harness
    runs a best-effort cleanup in the current operation: it stops seeded payload
    processes, deactivates E2E callbacks, soft-deletes E2E payloads/files/
    credentials, removes E2E tags/tag types, resolves unresolved E2E artifacts,
    deletes leaked E2E API tokens, and removes local seed files. Set
    `E2E_KEEP_RESOURCES=1` to skip cleanup. See
    [E2E Testing](e2e-testing.md) for matching rules, baseline safety, and
    cleanup log details.

Recommended production configuration:

```bash
MYTHIC_URL=https://mythic.lab:7443
MYTHIC_API_TOKEN=mtk_…                  # Mythic 4 API token (bound to one operation by Mythic)
```

For Streamable HTTP deployments that should authenticate each MCP client with
its own Mythic API token:

```bash
MYTHIC_URL=https://mythic.lab:7443
MCP_TRANSPORT=http
MCP_HTTP_AUTH_MODE=mythic-token         # clients send Authorization: Bearer mtk_…
```

## Optional — Transport

| Variable | Default | Description |
|----------|---------|-------------|
| `MCP_TRANSPORT` | `http` | `http` (Streamable HTTP) or `stdio` |
| `MCP_HTTP_PORT` | `3333` | Port for Streamable HTTP mode |
| `MCP_HTTP_ADDR` | `0.0.0.0:<MCP_HTTP_PORT>` | Full listen address for Streamable HTTP mode; overrides `MCP_HTTP_PORT` when set |
| `MCP_HTTP_AUTH_MODE` | `none` | MCP HTTP endpoint authentication: `none` or `mythic-token`. See [MCP HTTP authentication](#mcp-http-authentication). HTTP transport only. |

In Streamable HTTP mode the server exposes the MCP endpoint at `/mcp`, a
health check at `/healthz`, and (when file vending is enabled) one-time
downloads at `/download/{file_id}?token=...`.

### MCP HTTP authentication

By default (`MCP_HTTP_AUTH_MODE=none`), `/mcp` has no HTTP authentication;
protect it with network controls or enable `mythic-token` mode.

Set `MCP_HTTP_AUTH_MODE=mythic-token` to require every MCP HTTP request to send
the client's own Mythic API token:

```http
Authorization: Bearer mtk_…
```

Configure this header in your MCP client's Streamable HTTP settings. In
`mythic-token` mode:

- Missing, malformed, invalid, or revoked tokens receive HTTP `401`.
- Each request's token is validated with Mythic `whoami`; revoking a token in
  Mythic stops both new and existing MCP sessions.
- Each token gets an isolated Mythic client/MCP server, and a session created
  with one token cannot be used with another token (`403`).
- Server-level `MYTHIC_API_TOKEN`, `MYTHIC_USERNAME`, and `MYTHIC_PASSWORD` are
  not used for MCP requests, and there is no server-token fallback.
- Auth tools behave as in token mode: `mythic_login`, `mythic_logout`, and
  `mythic_refresh_token` are rejected.
- Only Streamable HTTP supports this mode (`MCP_TRANSPORT=http`). `/healthz`
  remains unauthenticated, and `/download/{file_id}?token=...` keeps its
  one-time URL token protection.

## Optional — Server

| Variable | Default | Description |
|----------|---------|-------------|
| `TIMEOUT` | `30s` | Mythic API request timeout (Go duration, e.g. `30s`, `2m`) |
| `LOG_LEVEL` | `info` | Logging verbosity: `debug`, `info`, `warn`, or `error`; unknown values fall back to `info` |

## Optional — Documentation

| Variable | Default | Description |
|----------|---------|-------------|
| `MYTHIC_DOCS_URL` | `http://mythic_documentation:8090` | Base URL of the Mythic documentation server; the server fetches `<MYTHIC_DOCS_URL>/docs/index.json` |

## Optional — File Vending

When enabled, `mythic_download_file` and `mythic_download_payload` store the
downloaded content temporarily and return a one-time `/download/...` URL
instead of inline Base64. If file vending is disabled, both tools fall back to
returning Base64-encoded content.

| Variable | Default | Description |
|----------|---------|-------------|
| `FILE_VENDING_ENABLED` | `true` | Enable one-time download URLs via the file vending endpoint |
| `FILE_VENDING_BASE_URL` | auto-detected | Base URL embedded in returned download links. If unset, the server derives it from the HTTP listen address (`MCP_HTTP_ADDR` or `http://0.0.0.0:<MCP_HTTP_PORT>`), which can produce `http://0.0.0.0:<port>`; set it explicitly for Docker or reverse-proxy deployments (e.g. `http://mythic-mcp-host:3333`). |
| `FILE_STORAGE_PATH` | `/tmp/mythic-files` | Directory for temporarily stored vended files |
| `FILE_TOKEN_EXPIRY` | `5m` | Lifetime of one-time download tokens (Go duration) |
| `FILE_MAX_SIZE_MB` | `100` | Maximum size of a vended file in MB |
| `FILE_CLEANUP_INTERVAL` | `60s` | Interval between expired-file cleanup runs (Go duration) |
