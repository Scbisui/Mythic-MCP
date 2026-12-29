<p align="center">
  <img src="site/assets/mythic-mcp-logo.svg" width="120" alt="Mythic MCP Logo"/>
</p>

<h1 align="center">Mythic MCP Server</h1>

<p align="center">
  An MCP server that gives AI assistants structured operational control of the
  <a href="https://github.com/its-a-feature/Mythic">Mythic C2 Framework</a>,
  scoped to one pinned operation.
</p>

<p align="center">
  <a href="https://github.com/nbaertsch/Mythic-MCP/actions/workflows/test.yml"><img src="https://github.com/nbaertsch/Mythic-MCP/actions/workflows/test.yml/badge.svg" alt="Tests"></a>
  <a href="https://github.com/nbaertsch/Mythic-MCP/actions/workflows/deploy-docs.yml"><img src="https://github.com/nbaertsch/Mythic-MCP/actions/workflows/deploy-docs.yml/badge.svg" alt="Docs"></a>
  <a href="https://goreportcard.com/report/github.com/nbaertsch/Mythic-MCP"><img src="https://goreportcard.com/badge/github.com/nbaertsch/Mythic-MCP" alt="Go Report Card"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/nbaertsch/Mythic-MCP" alt="License"></a>
</p>

<p align="center">
  <a href="https://nbaertsch.github.io/Mythic-MCP/"><strong>Documentation</strong></a> ·
  <a href="https://nbaertsch.github.io/Mythic-MCP/tools/"><strong>Tool Reference</strong></a> ·
  <a href="https://nbaertsch.github.io/Mythic-MCP/showcase/lab-walkthrough/"><strong>Lab Walkthrough</strong></a>
</p>

---

**118 tools · 17 categories · Go · Mythic ≥ 4.0.0**

Mythic MCP Server exposes Mythic C2 capabilities as structured [Model Context Protocol](https://modelcontextprotocol.io) tools, scoped to a single pinned Mythic operation. Connect it to Claude, ChatGPT, or any MCP client and operate Mythic through natural language without cross-operation access.

```mermaid
flowchart LR
    A["🤖 AI Assistant"] -- MCP --> B["⚡ Mythic MCP Server"]
    B -- SDK --> C["🎯 Mythic C2"]
    C -- GraphQL + REST --> B
    B -- MCP --> A
```

### Capabilities

- **Auth** — API tokens (recommended, single-operation) or username/password login
- **Payloads** — build, download, inspect agents (Xenon, Poseidon, Forge, …)
- **Callbacks** — list, task, pivot, manage active sessions
- **C2 Profiles** — profile definitions, IOCs, sample messages, configuration
- **Tasks** — issue commands, read output, wait for completion
- **Files** — upload, download, preview, bulk export
- **MITRE ATT&CK** — technique lookup, task/command mapping
- **+ 10 more categories** — credentials & artifacts, hosts, processes, screenshots, keylogs, tags, commands, payload discovery, documentation, bulk operations

Full schema for every tool: **[Tool Reference →](https://nbaertsch.github.io/Mythic-MCP/tools/)**

---

## Quick Start

```bash
# Build
go build -o mythic-mcp ./cmd/mythic-mcp

# Run (stdio — Claude Desktop)
MYTHIC_URL=https://mythic.lab:7443 \
MYTHIC_API_TOKEN=mtk_your-token \
MYTHIC_EXPECTED_OPERATION=your-operation \
  ./mythic-mcp

# Run (HTTP/SSE — Docker / remote)
MCP_TRANSPORT=http MCP_HTTP_PORT=3333 \
MYTHIC_URL=https://mythic.lab:7443 \
MYTHIC_API_TOKEN=mtk_your-token \
MYTHIC_EXPECTED_OPERATION=your-operation \
  ./mythic-mcp
```

### Docker

```bash
docker build -t mythic-mcp:latest .
docker run -d --name mythic-mcp --network mythic_default \
  -p 3333:3333 \
  -e MYTHIC_URL=https://mythic_nginx:7443 \
  -e MYTHIC_API_TOKEN=mtk_your-token \
  -e MYTHIC_EXPECTED_OPERATION=your-operation \
  -e MCP_TRANSPORT=http -e MCP_HTTP_PORT=3333 \
  -e MYTHIC_SKIP_TLS_VERIFY=true \
  mythic-mcp:latest
```

### Claude Desktop

Add to `claude_desktop_config.json`:

```json
{
  "mcpServers": {
    "mythic": {
      "command": "/path/to/mythic-mcp",
      "env": {
        "MYTHIC_URL": "https://mythic.lab:7443",
        "MYTHIC_API_TOKEN": "mtk_your-token",
        "MYTHIC_EXPECTED_OPERATION": "your-operation"
      }
    }
  }
}
```

See the full [Getting Started guide](https://nbaertsch.github.io/Mythic-MCP/getting-started/) for all options.

---

## Configuration

| Variable | Required | Description |
|----------|:--------:|-------------|
| `MYTHIC_URL` | ✓ | Mythic server URL |
| `MYTHIC_API_TOKEN` | | Mythic 4 API token (`mtk_…`) — token-only auth, no `mythic_login` needed, bound to one operation by the Mythic server. JWT tokens are accepted for API compatibility but are **not** server-bound; pair them with `MYTHIC_EXPECTED_OPERATION`. **Recommended production setup: `MYTHIC_API_TOKEN=mtk_…` + `MYTHIC_EXPECTED_OPERATION`.** |
| `MYTHIC_EXPECTED_OPERATION` | | Exact operation name lock. Strongly recommended with every mode and required for strict single-operation isolation with JWT or username/password auth. Mismatches are blocked. |
| `MYTHIC_USERNAME` / `MYTHIC_PASSWORD` | | Alternative: username/password login mode via `mythic_login` (or first tool call when configured). Not usable in API token mode. Requires `MYTHIC_EXPECTED_OPERATION` for strict single-operation isolation. |
| `MYTHIC_SKIP_TLS_VERIFY` | | Skip TLS verification (default `false`) |
| `MCP_TRANSPORT` | | `stdio` (default) or `http` |
| `MCP_HTTP_PORT` | | HTTP/SSE listen port (default `3333`) |
| `MYTHIC_DOCS_URL` | | URL of Mythic documentation server (default: `http://mythic_documentation:8090`) |

<sub>¹ Provide either `MYTHIC_API_TOKEN` or `MYTHIC_USERNAME`/`MYTHIC_PASSWORD`. In every mode the server pins the authenticated user's current operation for its lifetime and rejects cross-operation access. In token mode, `mythic_login` is disabled and `mythic_logout` / `mythic_refresh_token` are unsupported; `mythic_is_authenticated` validates the token via whoami, and `mythic_get_current_user` always reports the pinned operation.</sub>

---

## E2E Testing

E2E tests live in `tests/integration` and run against a real Mythic ≥ 4.0.0
instance. Both API-token mode (recommended) and username/password mode are
supported; `MYTHIC_EXPECTED_OPERATION` is always required and guards against
running against the wrong operation.

### E2E with API Token

```bash
export MYTHIC_URL=https://127.0.0.1:7443
export MYTHIC_API_TOKEN=mtk_your-test-token
export MYTHIC_EXPECTED_OPERATION=your-operation
export MYTHIC_SKIP_TLS_VERIFY=true
export E2E_STRICT=1

go run ./tools/e2e_seed_real_callback
go test -v -tags=integration,e2e ./tests/integration/... -run 'TestE2E_' -timeout 12m
```

- No `MYTHIC_USERNAME` / `MYTHIC_PASSWORD` is needed in token mode. The harness,
  seed tool, and auth tests authenticate with `MYTHIC_API_TOKEN` only; auth
  tests verify that `mythic_login`, `mythic_logout`, and `mythic_refresh_token`
  are rejected while the token session keeps working.
- The token must be a Mythic 4 API token bound to the target operation, and the
  token account's current operation must exactly match
  `MYTHIC_EXPECTED_OPERATION`. The token value is never printed.
- The full suite creates and deletes API tokens with scopes `["*"]`, so use a
  **dedicated test token with `["*"]`** (or at least `apitoken.write` plus every
  scope exercised by the tests, including the scopes needed to mint a wildcard
  token). Do not reuse a production token.
- `E2E_STRICT=1` fails on empty/skipped results; `MYTHIC_SKIP_TLS_VERIFY=true`
  matches the harness's TLS-skip setting for local lab certificates.

### E2E with Username / Password

```bash
export MYTHIC_URL=https://127.0.0.1:7443
export MYTHIC_USERNAME=mythic_admin
export MYTHIC_PASSWORD=your-password
export MYTHIC_EXPECTED_OPERATION=your-operation
export MYTHIC_SKIP_TLS_VERIFY=true
export E2E_STRICT=1

go run ./tools/e2e_seed_real_callback
go test -v -tags=integration,e2e ./tests/integration/... -run 'TestE2E_' -timeout 12m
```

Password mode is required to exercise the real username/password
`mythic_login`, `mythic_logout`, `mythic_refresh_token`, and
invalid-credential flows; token mode asserts their explicit rejection instead.

---

## Architecture

```mermaid
flowchart LR
    subgraph Client["MCP Client"]
        CL["Claude / ChatGPT"]
    end
    subgraph Server["Mythic MCP Server"]
        T["`118 Tools
17 Categories`"]
    end
    subgraph Mythic["Mythic C2 Framework"]
        API["GraphQL + REST"]
    end
    CL -- "MCP (stdio / HTTP)" --> T
    T -- "Go SDK" --> API
    API -- responses --> T
    T -- results --> CL
```

The server is a thin, type-safe translation layer. Each tool validates inputs against a JSON Schema derived from Go struct tags, calls the [Mythic Go SDK](https://github.com/nbaertsch/mythic-sdk-go), and returns structured results.

Full architecture docs: **[Architecture →](https://nbaertsch.github.io/Mythic-MCP/architecture/)**

---

## Documentation Site

The documentation at [nbaertsch.github.io/Mythic-MCP](https://nbaertsch.github.io/Mythic-MCP/) is auto-generated and deployed on every push to `main`. The [Tool Reference](https://nbaertsch.github.io/Mythic-MCP/tools/) pages are built by a Go program (`tools/gen-schema-docs`) that parses the source code directly — tool names, descriptions, and parameter schemas are always in sync.

```bash
# Preview docs locally
pip install -r requirements-docs.txt
go run ./tools/gen-schema-docs
mkdocs serve
```

---

## Contributing

```bash
git clone https://github.com/nbaertsch/Mythic-MCP.git
cd Mythic-MCP && go mod download
```

- Run `golangci-lint run` before committing
- Tool files follow the pattern in `pkg/server/tools_*.go`
- Tool reference pages are auto-generated — don't edit `site/content/tools/*.md` by hand

See [Contributing →](https://nbaertsch.github.io/Mythic-MCP/contributing/)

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
