# Getting Started

Welcome to the Mythic MCP Server setup guide. Choose the path that fits
your environment.

## Prerequisites

- **Go 1.23+** (to build from source)
- **Mythic C2 ≥ 4.0.0** running and accessible (v3.x API tokens must be regenerated for v4)
- A Mythic **API token** (`mtk_…`, recommended production auth; bound to one operation by Mythic) or operator credentials

## Authentication Modes

- **API token (recommended production):** set `MYTHIC_API_TOKEN=mtk_…`. This is
  token-only mode: no `mythic_login` call is required or allowed. Mythic 4
  `mtk_…` tokens are bound to one operation by the Mythic server; the MCP server
  operates in the authenticated session's current Mythic operation.
- **JWT in `MYTHIC_API_TOKEN`:** accepted for API compatibility, but JWTs are
  not server-bound to an operation. Operation access and isolation are enforced
  by Mythic platform permissions and scopes, and the MCP server scopes queries
  and result filtering to the session's current operation.
- **Username / password:** set `MYTHIC_USERNAME` and `MYTHIC_PASSWORD` and call
  `mythic_login` (or let the SDK authenticate on the first tool call). Intended
  for local development, CI, and password-mode E2E testing (E2E can also run
  with `MYTHIC_API_TOKEN`). Operation access and isolation are enforced by
  Mythic platform permissions.

In all modes, data tools are scoped to the authenticated session's current
Mythic operation. See [Configuration](configuration.md) and
[Architecture](../architecture.md#authentication-modes) for details.

## Paths

<div class="grid cards" markdown>

-   :material-desktop-classic:{ .lg .middle } **Claude Desktop**

    ---

    Run as a local stdio server integrated into Claude Desktop.

    [:octicons-arrow-right-24: Claude Desktop setup](claude-desktop.md)

-   :material-docker:{ .lg .middle } **Docker / Remote**

    ---

    Run as a Streamable HTTP server in Docker alongside Mythic.

    [:octicons-arrow-right-24: Installation](installation.md)

</div>
