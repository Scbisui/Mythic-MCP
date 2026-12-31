# Claude Desktop Integration

Add the following to your Claude Desktop configuration file.

## Find the config file

| OS | Path |
|----|------|
| macOS | `~/Library/Application Support/Claude/claude_desktop_config.json` |
| Windows | `%APPDATA%\Claude\claude_desktop_config.json` |
| Linux | `~/.config/Claude/claude_desktop_config.json` |

## stdio mode (local binary)

Recommended production setup: a Mythic 4 API token (`mtk_…`) plus
`MYTHIC_EXPECTED_OPERATION`. This is token-only mode — no `mythic_login` call is
needed.

```json
{
  "mcpServers": {
    "mythic": {
      "command": "/path/to/mythic-mcp",
      "env": {
        "MCP_TRANSPORT": "stdio",
        "MYTHIC_URL": "https://mythic.lab:7443",
        "MYTHIC_API_TOKEN": "mtk_your-api-token",
        "MYTHIC_EXPECTED_OPERATION": "your-operation",
        "MYTHIC_SKIP_TLS_VERIFY": "true"
      }
    }
  }
}
```

!!! note "Username/password alternative"
    Omit `MYTHIC_API_TOKEN` and optionally set `MYTHIC_USERNAME` /
    `MYTHIC_PASSWORD` (or call `mythic_login` from the client). Set
    `MYTHIC_EXPECTED_OPERATION` for strict single-operation isolation, since
    username/password sessions are not server-bound to an operation.

## Streamable HTTP mode (remote server)

If the MCP server is running remotely (e.g. in Docker):

```json
{
  "mcpServers": {
    "mythic": {
      "url": "http://mythic-mcp-host:3333/mcp"
    }
  }
}
```

## Verify

After restarting Claude Desktop, open a new conversation and ask:

> *"List the available Mythic tools"*

Claude should respond with the full tool catalog — 118 tools across 17
categories.
