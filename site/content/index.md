---
hide:
  - navigation
  - toc
---

<div class="hero" markdown>

# :zap: Mythic MCP Server

<p class="tagline">
AI-powered red team operations — give your AI assistant structured control of the
<a href="https://github.com/its-a-feature/Mythic">Mythic C2 Framework</a>,
with operation access governed by the Mythic C2 server.
</p>

[:octicons-mark-github-16: View on GitHub](https://github.com/nbaertsch/Mythic-MCP){ .md-button .md-button--primary }
[:material-book-open-variant: Tool Reference](tools/index.md){ .md-button }

</div>

<div class="stats" markdown>
<div class="stat-card" markdown>
<div class="number">119</div>
<div class="label">MCP Tools</div>
</div>
<div class="stat-card" markdown>
<div class="number">17</div>
<div class="label">Categories</div>
</div>
<div class="stat-card" markdown>
<div class="number">Go</div>
<div class="label">Language</div>
</div>
<div class="stat-card" markdown>
<div class="number">MCP</div>
<div class="label">Protocol</div>
</div>
</div>

---

## What is this?

Mythic MCP Server is a **Model Context Protocol** server that exposes
[Mythic C2 Framework](https://github.com/its-a-feature/Mythic) capabilities as
structured MCP tools, so AI assistants like **Claude**, **ChatGPT**, or any
MCP-compatible client can:

- :key: **Authenticate** with Mythic instances
- :package: **Build and deploy** payloads (Xenon, Poseidon, Forge, …)
- :satellite: **Manage callbacks** — issue tasks, read output, pivot
- :file_folder: **Upload / download** files, screenshots, keylogs
- :shield: **Map MITRE ATT&CK** techniques to every action
- :bar_chart: **Query operation data** — hosts, credentials, artifacts, processes

All through natural language — the AI translates intent into the right tool
calls automatically.

---

## Architecture

```mermaid
flowchart LR
    A["AI Assistant<br/>(Claude, etc.)"] -->|MCP Protocol| B["Mythic MCP Server"]
    B -->|Go SDK| C["Mythic C2 Framework"]
    C --> D["Agents<br/>Xenon · Poseidon · Forge"]
    C --> E["C2 Profiles<br/>httpx · tcp · http"]
    C --> F["Data<br/>Callbacks · Tasks · Files"]

    style A fill:#7c3aed,color:#fff,stroke:none
    style B fill:#4f46e5,color:#fff,stroke:none
    style C fill:#f59e0b,color:#000,stroke:none
    style D fill:#10b981,color:#fff,stroke:none
    style E fill:#10b981,color:#fff,stroke:none
    style F fill:#10b981,color:#fff,stroke:none
```

The server is a thin, type-safe translation layer between the MCP wire
protocol and the
[Mythic Go SDK](https://github.com/nbaertsch/mythic-sdk-go). Every tool
validates inputs against a JSON Schema, calls the SDK, and returns structured
results the AI can reason about.

---

## Tool Categories at a Glance

| Category | Tools | Description |
|----------|:-----:|-------------|
| [Authentication](tools/authentication.md) | 8 | Login, logout, API tokens, session management, accessible operation discovery |
| [Bulk Operations](tools/bulk-operations.md) | 3 | Bulk tasking, batch retrieval, task search |
| [Callbacks](tools/callbacks.md) | 11 | Active agent sessions, P2P edges, tokens |
| [Tasks & Responses](tools/tasks.md) | 19 | Issue commands, read output, OPSEC bypass |
| [Payloads](tools/payloads.md) | 12 | Build, download, manage agent binaries |
| [Payload Discovery](tools/payload-discovery.md) | 3 | Build params, C2 params, command lists |
| [C2 Profiles](tools/c2-profiles.md) | 7 | Profile definitions, IOCs, sample messages |
| [Commands](tools/commands.md) | 3 | Command schema and parameter introspection |
| [Files](tools/files.md) | 8 | Upload, download, preview, bulk export |
| [Credentials & Artifacts](tools/credentials.md) | 12 | Credential store and IOC / forensic evidence tracking |
| [MITRE ATT&CK](tools/mitre-attack.md) | 5 | Technique lookup, task/command mapping |
| [Hosts](tools/hosts.md) | 5 | Host inventory, network topology |
| [Processes](tools/processes.md) | 4 | Process enumeration and tree views |
| [Screenshots](tools/screenshots.md) | 6 | Capture, timeline, thumbnail, download |
| [Keylogs](tools/keylogs.md) | 2 | Keylogger data retrieval by callback |
| [Tags](tools/tags.md) | 9 | Tagging system for any Mythic object |
| [Documentation](tools/documentation.md) | 2 | Browse agent/C2 docs from within the AI |

---

## Quick Start

```bash
# Build
go build -o mythic-mcp ./cmd/mythic-mcp

# Run (stdio mode for Claude Desktop)
MCP_TRANSPORT=stdio \
MYTHIC_URL=https://mythic:7443 \
MYTHIC_API_TOKEN=mtk_your-token \
  ./mythic-mcp

# Run (Streamable HTTP mode for remote clients; MCP endpoint at /mcp)
MCP_TRANSPORT=http MCP_HTTP_PORT=3333 \
MYTHIC_URL=https://mythic:7443 \
MYTHIC_API_TOKEN=mtk_your-token \
  ./mythic-mcp
```

In token mode (`MYTHIC_API_TOKEN`), no `mythic_login` is needed; Mythic binds
`mtk_…` API tokens to one operation. Username/password and JWT modes are also
supported; Mythic platform permissions and scopes govern operation access,
including multiple assigned operations for password/JWT users. The MCP server
forwards requests and optional `operation_id` values to Mythic and performs no
local operation pinning or result filtering.

See the [Getting Started](getting-started/index.md) guide for full instructions.

---

<div style="text-align:center; opacity:.6; margin-top:2rem" markdown>
Built with :heart: for the red team community
·
[Model Context Protocol](https://modelcontextprotocol.io)
·
[Mythic C2](https://github.com/its-a-feature/Mythic)
</div>
