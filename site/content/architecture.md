# Architecture

## System Overview

Mythic MCP Server is a **bridge** between the
[Model Context Protocol](https://modelcontextprotocol.io) and the
[Mythic C2 Framework](https://github.com/its-a-feature/Mythic).

```mermaid
flowchart TB
    subgraph clients ["MCP Clients"]
        claude["Claude Desktop"]
        chat["ChatGPT / other"]
        custom["Custom MCP Client"]
    end

    subgraph mcp_server ["Mythic MCP Server (Go)"]
        transport["Transport Layer<br/>stdio · Streamable HTTP"]
        router["Tool Router<br/>119 tools, 17 categories"]
        sdk["Mythic Go SDK"]
    end

    subgraph mythic ["Mythic C2 Framework"]
        api["GraphQL API · REST"]
        agents["Payload Types<br/>Xenon · Poseidon · Forge"]
        c2["C2 Profiles<br/>httpx · tcp · http"]
        data["Operational Data<br/>callbacks · tasks · files"]
    end

    clients -->|"MCP (JSON-RPC)"| transport
    transport --> router
    router --> sdk
    sdk -->|"HTTPS + GraphQL"| api
    api --> agents & c2 & data

    style clients fill:#7c3aed,color:#fff,stroke:none
    style mcp_server fill:#4f46e5,color:#fff,stroke:none
    style mythic fill:#f59e0b,color:#000,stroke:none
```

## Transport Modes

The server supports two MCP transport modes:

| Mode | Use Case | Config |
|------|----------|--------|
| **Streamable HTTP** (default) | Remote clients, Docker containers, shared access | `MCP_TRANSPORT=http MCP_HTTP_PORT=3333` (or `MCP_HTTP_ADDR`); MCP endpoint at `/mcp`, health at `/healthz`, download vending at `/download/`; optional client auth via `MCP_HTTP_AUTH_MODE=mythic-token` |
| **stdio** | Claude Desktop, local CLI tools | `MCP_TRANSPORT=stdio` |

## Tool Registration

At startup the server registers every tool with the MCP SDK. Each tool
declaration includes:

- **Name** — a stable identifier like `mythic_issue_task`
- **Description** — natural-language explanation the AI reads to decide when to call it
- **Input Schema** — JSON Schema for parameters (auto-derived from Go structs via `jsonschema` tags)

The tool reference pages in this site are **generated directly from the source
code** to stay in sync automatically.

## Authentication Flow

```mermaid
sequenceDiagram
    participant AI as AI Assistant
    participant MCP as MCP Server
    participant Mythic as Mythic API

    alt Mythic 4 API Token (mtk_…, recommended)
        AI->>MCP: Any tool call (no mythic_login needed)
        MCP->>Mythic: whoami (session check)
        MCP->>Mythic: Authorization: Bearer mtk_…
        Mythic-->>MCP: Response (token bound to one operation by Mythic)
    else JWT in MYTHIC_API_TOKEN (compatibility)
        AI->>MCP: Any tool call (no mythic_login needed)
        MCP->>Mythic: whoami (session check)
        Note over MCP: JWT is not server-bound; Mythic platform permissions and scopes govern operation access
        MCP->>Mythic: Authorization: Bearer <JWT>
    else Username / Password
        AI->>MCP: mythic_login(user, pass)
        MCP->>Mythic: POST /auth
        Mythic-->>MCP: JWT access + refresh
        MCP->>Mythic: whoami (session check)
        MCP-->>AI: "Authenticated as user"
        AI->>MCP: Any tool call
        MCP->>Mythic: Authorization: Bearer <JWT>
    end
```

### Authentication Modes

All Mythic 4 API tokens (`mtk_…`) and JWT access tokens are sent with the
`Authorization: Bearer` header. The legacy `apitoken` header and `/api/v1.4`
route prefix are not used.

| Mode | Config | Login tool | Operation access | Recommended use |
|------|--------|------------|------------------|-----------------|
| **API token (recommended)** | `MYTHIC_API_TOKEN=mtk_…` | Not needed; `mythic_login` is disabled | Mythic 4 binds the API token to one operation | Production / external agents |
| **JWT token** | `MYTHIC_API_TOKEN=<JWT>` | Not needed; `mythic_login` is disabled | **Not** server-bound; governed by Mythic platform permissions and scopes | Compatibility only |
| **Username / password** | `MYTHIC_USERNAME`/`MYTHIC_PASSWORD` or `mythic_login` | Required (or first tool call when env creds are set) | Governed by Mythic platform permissions; users may access multiple assigned operations | Local development and password-mode E2E tests |

In token mode (`MYTHIC_API_TOKEN` set):

- `mythic_login` returns a clear error and never clears the configured token;
  `mythic_logout` and `mythic_refresh_token` return clear unsupported errors.
  Rotate the token in Mythic and restart the server to change it.
- `mythic_is_authenticated` validates the token via whoami and returns
  `authenticated` or `not authenticated` without exposing secrets.
- `mythic_get_current_user` reports the authenticated user's Mythic whoami
  details.
- `mythic_create_api_token` and `mythic_delete_api_token` forward requests to
  Mythic, which enforces operation, operator, and scope permissions.

Username/password authentication remains supported for local development, CI,
and password-mode E2E tests; token-mode E2E tests use `MYTHIC_API_TOKEN`
without username/password. Operation access is managed by the Mythic C2 server
(platform permissions, scopes, and API token operation binding). API tokens
are bound by Mythic to one operation; password/JWT users may access multiple
assigned operations. The MCP server does not pin or filter operations locally.

### MCP HTTP Client Authentication

`MCP_HTTP_AUTH_MODE` authenticates MCP clients at the HTTP `/mcp` endpoint
independently of the server-to-Mythic connection:

| Mode | Behavior |
|------|----------|
| `none` (default) | `/mcp` accepts requests without an MCP-level credential; use network controls or `mythic-token` in shared environments |
| `mythic-token` | Every `/mcp` request must include `Authorization: Bearer <Mythic API token>` |

In `mythic-token` mode:

- Each request's Bearer token is validated by Mythic `whoami`; missing,
  invalid, or revoked tokens receive `401` and revocation also stops existing
  sessions.
- Each client token gets an isolated Mythic SDK client and MCP server; later
  requests reuse that token's server, and a session created with one token is
  rejected (`403`) if presented with another token.
- Server-level `MYTHIC_API_TOKEN`, `MYTHIC_USERNAME`, and `MYTHIC_PASSWORD` are
  not used for MCP requests; there is no server-credential fallback.
- API-token auth tool restrictions still apply (`mythic_login`,
  `mythic_logout`, and `mythic_refresh_token` are rejected).
- The mode is available only with `MCP_TRANSPORT=http`. `/healthz` remains
  unauthenticated, and `/download/{file_id}?token=...` retains one-time URL
  token protection.

### Operation Access and Authorization

Operation access is enforced by Mythic C2 platform permissions, scopes, and
API token operation binding. The MCP server does not maintain an
expected-operation lock, a current-operation pin, or local result filtering:

- Tool calls are forwarded to Mythic. When a tool accepts an optional
  `operation_id` (`mythic_get_hosts`, `mythic_get_host_network_map`,
  `mythic_get_payload_on_host`, `mythic_get_latest_responses`,
  `mythic_search_responses`, `mythic_create_api_token`), the value is passed
  to Mythic, which enforces access; omitting it uses Mythic's current/default
  operation where the SDK requires one.
- Returned rows and objects come from Mythic; the MCP server does not filter
  or reject them based on a locally resolved operation.
- Mythic API tokens are bound to one operation by the Mythic server.
  Password/JWT sessions may access multiple operations assigned to the user,
  as determined by Mythic.
- Session behavior remains: explicit `mythic_logout` clears session state and
  SDK credentials atomically and blocks automatic re-authentication; failed
  logins clear credentials instead of retrying silently.
  `mythic_is_authenticated` revalidates with a fresh upstream whoami while
  honoring logout state and does not require a current operation.
- Read-only `mythic_get_operations` lists operations visible to the
  authenticated session; Mythic enforces permissions and filters returned
  rows/fields. Operation management, operator administration, operation
  switching, and global C2 listener control tools are not exposed by this
  server (the catalog is 119 tools across 17 categories).

## Project Layout

```
Mythic-MCP/
├── Dockerfile            # Container image build
├── docker-compose.yml    # Docker Compose deployment alongside Mythic
├── .env.example          # Compose deployment environment template
├── cmd/mythic-mcp/       # Entrypoint
├── pkg/
│   ├── config/           # Env-based configuration
│   └── server/
│       ├── server.go     # MCP server lifecycle
│       ├── httpauth.go   # MCP HTTP Bearer token authentication
│       ├── tools_*.go    # Tool registration + handlers (17 files)
│       └── errors.go     # SDK → MCP error translation
├── tools/
│   └── gen-schema-docs/  # Schema → Markdown generator
├── site/                 # This documentation site
├── tests/                # E2E integration tests and post-suite cleanup
└── mkdocs.yml            # Site configuration
```
