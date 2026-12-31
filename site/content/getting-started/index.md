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
  `mtk_…` tokens are bound to one operation by the Mythic server.
- **JWT in `MYTHIC_API_TOKEN`:** accepted for API compatibility, but JWTs are
  not server-bound to an operation. Mythic platform permissions and scopes
  govern operation access.
- **Username / password:** set `MYTHIC_USERNAME` and `MYTHIC_PASSWORD` and call
  `mythic_login` (or let the SDK authenticate on the first tool call). Intended
  for local development, CI, and password-mode E2E testing (E2E can also run
  with `MYTHIC_API_TOKEN`). Mythic platform permissions govern access,
  including multiple operations assigned to the user.
- **MCP HTTP client authentication:** for Streamable HTTP deployments, set
  `MCP_HTTP_AUTH_MODE=mythic-token` to require each client to send
  `Authorization: Bearer mtk_…` on every `/mcp` request. The token is validated
  with Mythic and used for that client's requests; server-level credentials
  are not used for MCP requests in this mode.

In all modes, the Mythic C2 server is the sole authority for which operations
and rows a session can access. The MCP server forwards requests and optional
`operation_id` values to Mythic (enforcing access through Mythic permissions,
scopes, and API token binding) and does not pin, filter, or reject operations
locally. See [Configuration](configuration.md) and
[Architecture](../architecture.md#authentication-modes) for details.

## Paths

<div class="grid cards" markdown>

-   :material-desktop-classic:{ .lg .middle } **Claude Desktop**

    ---

    Run as a local stdio server integrated into Claude Desktop.

    [:octicons-arrow-right-24: Claude Desktop setup](claude-desktop.md)

-   :material-docker:{ .lg .middle } **Docker / Remote**

    ---

    Run as a Streamable HTTP server in Docker alongside Mythic using
    Docker Compose and `.env` configuration.

    [:octicons-arrow-right-24: Installation](installation.md)

</div>
