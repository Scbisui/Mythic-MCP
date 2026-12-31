<p align="center">
  <img src="site/content/assets/mythic-mcp-logo.svg" width="120" alt="Mythic MCP Logo"/>
</p>

<h1 align="center">Mythic MCP Server</h1>

<p align="center">
  An MCP server that gives AI assistants structured operational control of the
  <a href="https://github.com/its-a-feature/Mythic">Mythic C2 Framework</a>,
  with operation access governed by the Mythic C2 server.
</p>

<p align="center">
  <a href="https://github.com/Scbisui/Mythic-MCP/actions/workflows/test.yml"><img src="https://github.com/Scbisui/Mythic-MCP/actions/workflows/test.yml/badge.svg" alt="Tests"></a>
  <a href="https://github.com/Scbisui/Mythic-MCP/actions/workflows/deploy-docs.yml"><img src="https://github.com/Scbisui/Mythic-MCP/actions/workflows/deploy-docs.yml/badge.svg" alt="Docs"></a>
  <a href="https://goreportcard.com/report/github.com/Scbisui/Mythic-MCP"><img src="https://goreportcard.com/badge/github.com/Scbisui/Mythic-MCP" alt="Go Report Card"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/Scbisui/Mythic-MCP" alt="License"></a>
</p>

<p align="center">
  <a href="https://scbisui.github.io/Mythic-MCP/"><strong>Documentation</strong></a> ·
  <a href="https://scbisui.github.io/Mythic-MCP/tools/"><strong>Tool Reference</strong></a> ·
  <a href="https://scbisui.github.io/Mythic-MCP/showcase/lab-walkthrough/"><strong>Lab Walkthrough</strong></a>
</p>

---

**119 tools · 17 categories · Go · Mythic ≥ 4.0.0**

Mythic MCP Server exposes Mythic C2 capabilities as structured [Model Context Protocol](https://modelcontextprotocol.io) tools. Connect it to Claude, ChatGPT, or any MCP client and operate Mythic through natural language; operation access is enforced by the Mythic C2 server's platform permissions, scopes, and API token operation binding, not by the MCP server.

```mermaid
flowchart LR
    A["🤖 AI Assistant"] -- MCP --> B["⚡ Mythic MCP Server"]
    B -- SDK --> C["🎯 Mythic C2"]
    C -- GraphQL + REST --> B
    B -- MCP --> A
```

### Capabilities

- **Auth** — API tokens (recommended, operation-bound by Mythic), JWT, or username/password login
- **Payloads** — build, download, inspect agents (Xenon, Poseidon, Forge, …)
- **Callbacks** — list, task, pivot, manage active sessions
- **C2 Profiles** — profile definitions, IOCs, sample messages, configuration
- **Tasks** — issue commands, read output, wait for completion
- **Files** — upload, download, preview, bulk export
- **MITRE ATT&CK** — technique lookup, task/command mapping
- **+ 10 more categories** — credentials & artifacts, hosts, processes, screenshots, keylogs, tags, commands, payload discovery, documentation, bulk operations

Full schema for every tool: **[Tool Reference →](https://scbisui.github.io/Mythic-MCP/tools/)**

---

## Quick Start

```bash
# Build
go build -o mythic-mcp ./cmd/mythic-mcp

# Run (stdio — Claude Desktop)
MCP_TRANSPORT=stdio \
MYTHIC_URL=https://mythic.lab:7443 \
MYTHIC_API_TOKEN=mtk_your-token \
  ./mythic-mcp

# Run (Streamable HTTP — Docker / remote; MCP endpoint at /mcp)
MCP_TRANSPORT=http MCP_HTTP_PORT=3333 \
MYTHIC_URL=https://mythic.lab:7443 \
MYTHIC_API_TOKEN=mtk_your-token \
  ./mythic-mcp
```

### Docker Compose

Deploy the MCP server alongside an existing Mythic Docker stack using the
repository root's `docker-compose.yml`, `Dockerfile`, and `.env.example`.

```bash
cp .env.example .env
# Edit .env and configure MYTHIC_URL plus MYTHIC_API_TOKEN (recommended)
# or MYTHIC_USERNAME / MYTHIC_PASSWORD.
docker compose up --build -d
```

At minimum, configure `MYTHIC_URL` in `.env`; for a Mythic stack on the
default Docker network:

```dotenv
MYTHIC_URL=https://mythic_nginx:7443
MYTHIC_API_TOKEN=mtk_your-api-token
```

The server is exposed at `http://127.0.0.1:3333/mcp` (health check:
`http://127.0.0.1:3333/healthz`). Adjust `MCP_HTTP_PORT`,
`FILE_VENDING_BASE_URL`, `MYTHIC_DOCS_URL`, and other options in `.env` as
needed. If your Mythic Docker network is not named `mythic_default`, set
`MYTHIC_DOCKER_NETWORK` in `.env`. Stop with `docker compose down`.

By default `/mcp` has no HTTP authentication. To require each MCP client to
authenticate with its own Mythic API token, set:

```dotenv
MCP_HTTP_AUTH_MODE=mythic-token
```

Clients must then send `Authorization: Bearer mtk_…` on every `/mcp` request.
Each token is validated with Mythic and used for that client's Mythic requests;
server-level `MYTHIC_API_TOKEN`/username/password values are not used for MCP
requests in this mode. Missing, invalid, or revoked tokens receive HTTP 401.

### Claude Desktop

Add to `claude_desktop_config.json`:

```json
{
  "mcpServers": {
    "mythic": {
      "command": "/path/to/mythic-mcp",
      "env": {
        "MCP_TRANSPORT": "stdio",
        "MYTHIC_URL": "https://mythic.lab:7443",
        "MYTHIC_API_TOKEN": "mtk_your-token"
      }
    }
  }
}
```

See the full [Getting Started guide](https://scbisui.github.io/Mythic-MCP/getting-started/) for all options.

---

## Configuration

| Variable | Required | Default | Description |
|----------|:--------:|---------|-------------|
| `MYTHIC_URL` | ✓ | — | Mythic server URL |
| `MYTHIC_API_TOKEN` | | — | Mythic 4 API token (`mtk_…`) — token-only auth, no `mythic_login` needed, bound to one operation by the Mythic server. JWT tokens are accepted for API compatibility but are **not** server-bound; operation access is governed by Mythic platform permissions and scopes. **Recommended production setup: `MYTHIC_API_TOKEN=mtk_…`.** |
| `MYTHIC_USERNAME` / `MYTHIC_PASSWORD` | | — | Alternative: username/password login mode via `mythic_login` (or first tool call when configured). Not usable in API token mode. |
| `MYTHIC_SSL` | | `true` | Use HTTPS/TLS when connecting to Mythic |
| `MYTHIC_SKIP_TLS_VERIFY` | | `false` | Skip TLS certificate verification |
| `MCP_TRANSPORT` | | `http` | `http` (Streamable HTTP) or `stdio` |
| `MCP_HTTP_PORT` | | `3333` | Port for Streamable HTTP mode |
| `MCP_HTTP_ADDR` | | `0.0.0.0:<MCP_HTTP_PORT>` | Full listen address for Streamable HTTP mode (overrides `MCP_HTTP_PORT` when set) |
| `MCP_HTTP_AUTH_MODE` | | `none` | MCP HTTP endpoint authentication: `none` or `mythic-token`. `mythic-token` requires `Authorization: Bearer <Mythic API token>` on every `/mcp` request; each client token is validated with Mythic and isolated per client. HTTP transport only. |
| `MYTHIC_DOCS_URL` | | `http://mythic_documentation:8090` | Base URL of the Mythic documentation server (fetches `/docs/index.json`) |
| `TIMEOUT` | | `30s` | Mythic API request timeout (Go duration) |
| `LOG_LEVEL` | | `info` | Logging verbosity: `debug`, `info`, `warn`, or `error`; unknown values fall back to `info` |
| `FILE_VENDING_ENABLED` | | `true` | Serve downloaded files via one-time `/download/{file_id}?token=…` URLs |
| `FILE_VENDING_BASE_URL` | | auto-detected | Base URL embedded in vending download links. When unset, derived from `MCP_HTTP_ADDR` (default `http://0.0.0.0:<port>`), so set explicitly for Docker or reverse-proxy deployments. |
| `FILE_STORAGE_PATH` | | `/tmp/mythic-files` | Directory for temporarily stored vended files |
| `FILE_TOKEN_EXPIRY` | | `5m` | Lifetime of one-time download tokens (Go duration) |
| `FILE_MAX_SIZE_MB` | | `100` | Maximum size of a vended file in MB |
| `FILE_CLEANUP_INTERVAL` | | `60s` | Interval for cleaning up expired vended files (Go duration) |

<sub>¹ Provide either `MYTHIC_API_TOKEN` or `MYTHIC_USERNAME`/`MYTHIC_PASSWORD`. The Mythic C2 server is the sole authority for operation permissions: API tokens (`mtk_…`) are bound by Mythic to one operation, while password/JWT users may access any operations assigned to their Mythic account. The MCP server forwards requests and optional `operation_id` values to Mythic (which enforces access) and performs no local operation pinning, filtering, or cross-operation validation; when `operation_id` is omitted, the SDK uses Mythic's current/default operation where one is required. In token mode, `mythic_login` is disabled and `mythic_logout` / `mythic_refresh_token` are unsupported; `mythic_is_authenticated` validates the token via whoami, and `mythic_get_current_user` reports the authenticated user's Mythic whoami details. With `MCP_HTTP_AUTH_MODE=mythic-token`, clients supply their own Bearer token per MCP HTTP session; server-level credentials are not used for MCP requests, `/healthz` remains unauthenticated, and `/download/{file_id}?token=…` keeps its one-time URL token protection.</sub>

---

## E2E Testing

E2E tests live in `tests/integration` and run against a real Mythic ≥ 4.0.0
instance. Both API-token mode (recommended) and username/password mode are
supported. Run the tests with an account or API token that can access the
intended test operation; operation access is enforced by Mythic C2 platform
permissions and token binding.

### E2E with API Token

```bash
export MYTHIC_URL=https://127.0.0.1:7443
export MYTHIC_API_TOKEN=mtk_your-test-token
export MYTHIC_SKIP_TLS_VERIFY=true
export E2E_STRICT=1

go run ./tools/e2e_seed_real_callback
go test -v -tags=integration,e2e ./tests/integration/... -run 'TestE2E_' -timeout 12m
```

- No `MYTHIC_USERNAME` / `MYTHIC_PASSWORD` is needed in token mode. The harness,
  seed tool, and auth tests authenticate with `MYTHIC_API_TOKEN` only; auth
  tests verify that `mythic_login`, `mythic_logout`, and `mythic_refresh_token`
  are rejected while the token session keeps working.
- The token must be a Mythic 4 API token bound by Mythic to the target
  operation. The token value is never printed.
- The full suite creates and deletes API tokens with scopes `["*"]`, so use a
  **dedicated test token with `["*"]`** (or at least every scope exercised by
  the tests, including the scopes needed to mint a wildcard token). Do not
  reuse a production token.
- `E2E_STRICT=1` fails on empty/skipped results; `MYTHIC_SKIP_TLS_VERIFY=true`
  matches the harness's TLS-skip setting for local lab certificates.

### E2E with Username / Password

```bash
export MYTHIC_URL=https://127.0.0.1:7443
export MYTHIC_USERNAME=mythic_admin
export MYTHIC_PASSWORD=your-password
export MYTHIC_SKIP_TLS_VERIFY=true
export E2E_STRICT=1

go run ./tools/e2e_seed_real_callback
go test -v -tags=integration,e2e ./tests/integration/... -run 'TestE2E_' -timeout 12m
```

Password mode is required to exercise the real username/password
`mythic_login`, `mythic_logout`, `mythic_refresh_token`, and
invalid-credential flows; token mode asserts their explicit rejection instead.
Non-auth E2E tests share one authenticated MCP session per test process to
avoid repeated logins; auth tests still use isolated sessions.

After the test suite exits (including on failure), `TestMain` runs a
best-effort cleanup for the current operation (see
[E2E Testing](site/content/getting-started/e2e-testing.md) for full details):
it stops seeded Poseidon payload processes, deactivates E2E callbacks,
soft-deletes E2E payloads/files/credentials, removes E2E tags/tag types,
resolves unresolved E2E artifacts, deletes leaked E2E API tokens, and removes
local seed files. Cleanup is scoped to the current operation and E2E markers,
uses soft-delete/deactivate or standard delete actions without hard-deleting
callbacks/tasks, and leaves baseline resources untouched. Set
`E2E_KEEP_RESOURCES=1` to skip automatic cleanup.

---

## Architecture

```mermaid
flowchart LR
    subgraph Client["MCP Client"]
        CL["Claude / ChatGPT"]
    end
    subgraph Server["Mythic MCP Server"]
        T["`119 Tools
17 Categories`"]
    end
    subgraph Mythic["Mythic C2 Framework"]
        API["GraphQL + REST"]
    end
    CL -- "MCP (stdio / Streamable HTTP)" --> T
    T -- "Go SDK" --> API
    API -- responses --> T
    T -- results --> CL
```

The server is a thin, type-safe translation layer. Each tool validates inputs against a JSON Schema derived from Go struct tags, calls the [Mythic Go SDK](https://github.com/nbaertsch/mythic-sdk-go), and returns structured results.

Full architecture docs: **[Architecture →](https://scbisui.github.io/Mythic-MCP/architecture/)**

---

## Documentation Site

The documentation at [scbisui.github.io/Mythic-MCP](https://scbisui.github.io/Mythic-MCP/) is auto-generated from source and deployed via GitHub Pages (not yet deployed). The [Tool Reference](https://scbisui.github.io/Mythic-MCP/tools/) pages are built by a Go program (`tools/gen-schema-docs`) that parses the source code directly, so they stay in sync with the tool descriptions and schemas exposed by the MCP server.

```bash
# Preview docs locally
pip install -r requirements-docs.txt
go run ./tools/gen-schema-docs
mkdocs serve
```

---

## Related Projects

| Project | Description |
|---------|-------------|
| [Mythic C2 Framework](https://github.com/its-a-feature/Mythic) | The C2 framework this server wraps |
| [Mythic Go SDK](https://github.com/nbaertsch/mythic-sdk-go) | Go SDK for the Mythic API (upstream dep) |
| [Model Context Protocol](https://modelcontextprotocol.io) | The protocol spec |
| [MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk) | Official Go MCP SDK |

## License

[MIT](LICENSE)
