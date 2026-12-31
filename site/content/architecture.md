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
        router["Tool Router<br/>118 tools, 17 categories"]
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
| **Streamable HTTP** (default) | Remote clients, Docker containers, shared access | `MCP_TRANSPORT=http MCP_HTTP_PORT=3333` (or `MCP_HTTP_ADDR`); MCP endpoint at `/mcp`, health at `/healthz`, download vending at `/download/` |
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
        MCP->>Mythic: whoami (resolve current operation)
        MCP->>Mythic: Authorization: Bearer mtk_…
        Mythic-->>MCP: Response (token bound to one operation by Mythic)
    else JWT in MYTHIC_API_TOKEN (compatibility)
        AI->>MCP: Any tool call (no mythic_login needed)
        MCP->>Mythic: whoami (resolve current operation)
        Note over MCP: JWT is not server-bound; Mythic platform permissions/scopes + MCP operation scoping enforce isolation
        MCP->>Mythic: Authorization: Bearer <JWT>
    else Username / Password
        AI->>MCP: mythic_login(user, pass)
        MCP->>Mythic: POST /auth
        Mythic-->>MCP: JWT access + refresh
        MCP->>Mythic: whoami (resolve current operation)
        MCP-->>AI: "Authenticated as user"
        AI->>MCP: Any tool call
        MCP->>Mythic: Authorization: Bearer <JWT>
    end
```

### Authentication Modes

All Mythic 4 API tokens (`mtk_…`) and JWT access tokens are sent with the
`Authorization: Bearer` header. The legacy `apitoken` header and `/api/v1.4`
route prefix are not used.

| Mode | Config | Login tool | Operation binding / isolation | Recommended use |
|------|--------|------------|-------------------------------|-----------------|
| **API token (recommended)** | `MYTHIC_API_TOKEN=mtk_…` | Not needed; `mythic_login` is disabled | Mythic 4 binds the API token to one operation | Production / external agents |
| **JWT token** | `MYTHIC_API_TOKEN=<JWT>` | Not needed; `mythic_login` is disabled | **Not** server-bound; isolation enforced by Mythic platform permissions/scopes and MCP operation scoping | Compatibility only |
| **Username / password** | `MYTHIC_USERNAME`/`MYTHIC_PASSWORD` or `mythic_login` | Required (or first tool call when env creds are set) | Not server-bound; isolation enforced by Mythic platform permissions/scopes and MCP operation scoping | Local development and password-mode E2E tests |

In token mode (`MYTHIC_API_TOKEN` set):

- `mythic_login` returns a clear error and never clears the configured token;
  `mythic_logout` and `mythic_refresh_token` return clear unsupported errors.
  Rotate the token in Mythic and restart the server to change it.
- `mythic_is_authenticated` validates the token via whoami and returns
  `authenticated` or `not authenticated` without exposing secrets.
- `mythic_get_current_user` reports the current Mythic whoami operation.
- `mythic_create_api_token` defaults `operator_id` to the authenticated user and
  requires an admin user to target another operator; `mythic_delete_api_token`
  verifies the token belongs to the current operation and operator (admins may
  manage tokens for other operators within the same operation).

Username/password authentication remains supported for local development, CI,
and password-mode E2E tests; token-mode E2E tests use `MYTHIC_API_TOKEN`
without username/password. Operation access and isolation are enforced by
Mythic platform permissions, scopes, and API token operation binding. The
server resolves the authenticated session's current operation through the SDK
(querying whoami once if it is not yet known); there is no local
expected-operation lock or lifetime pin.

### Operation Scoping and Isolation

The server operates in the authenticated session's current Mythic operation.
Operation isolation is enforced at the platform level (Mythic permissions,
scopes, and API token operation binding), while the server scopes queries and
result handling to the session's current operation:

- On data tool calls, the SDK ensures authentication and resolves the
  authenticated account's current operation ID (querying `whoami` once when it
  is not yet known), and handlers use it to scope queries and validate results.
  The operation is not re-resolved on every call; there is no local
  expected-operation lock, lifetime pin, or drift check.
- Tools that accept an explicit `operation_id` (`mythic_get_hosts`,
  `mythic_get_host_network_map`, `mythic_get_payload_on_host`,
  `mythic_get_latest_responses`, `mythic_create_api_token`) validate it against
  the current operation ID as an SDK boundary and reject cross-operation
  requests. When omitted, the current operation ID is used.
- Data tool handlers fail closed: operation-owned result rows must carry an
  operation ID greater than zero that exactly matches the current operation.
  Rows with a missing, zero, or mismatched operation ID are rejected (or
  filtered out) rather than treated as allowed. Verified ownership joins are
  used where a table has no direct `operation_id` (for example callback tokens
  and loaded commands via their callback, and ATT&CK task mappings via task).
- Global definition tables that have no operation ownership (C2 profile
  definitions/parameters, commands, payload types, build parameters, and
  ATT&CK definitions) are documented exceptions: they are read-only shared
  metadata. Global C2 profile listener control and container output are not
  exposed by this server.
- Explicit `mythic_logout` clears session state and SDK credentials atomically
  and blocks automatic re-authentication; failed logins also clear credentials
  instead of retrying silently. `mythic_is_authenticated` revalidates with a
  fresh upstream whoami while honoring logout state.
- Operation management, operator administration, and cross-operation read tools
  are not exposed by this server (the catalog is 118 tools across 17
  categories).

## Project Layout

```
Mythic-MCP/
├── cmd/mythic-mcp/       # Entrypoint
├── pkg/
│   ├── config/           # Env-based configuration
│   └── server/
│       ├── server.go     # MCP server lifecycle
│       ├── tools_*.go    # Tool registration + handlers (17 files)
│       └── errors.go     # SDK → MCP error translation
├── tools/
│   └── gen-schema-docs/  # Schema → Markdown generator
├── site/                 # This documentation site
├── tests/                # E2E integration tests
└── mkdocs.yml            # Site configuration
```
