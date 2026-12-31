# Installation

## Build from Source

```bash
git clone https://github.com/nbaertsch/Mythic-MCP.git
cd Mythic-MCP
go build -o mythic-mcp ./cmd/mythic-mcp
```

## Docker

Build and run alongside your Mythic stack:

```bash
# Build the image (Dockerfile lives in local-test/)
docker build -f local-test/Dockerfile -t mythic-mcp:latest .

# Run on the Mythic Docker network
docker run -d \
  --name mythic-mcp \
  --restart unless-stopped \
  --network mythic_default \
  -p 3333:3333 \
  -e MYTHIC_URL=https://mythic_nginx:7443 \
  -e MYTHIC_API_TOKEN=mtk_your-api-token \
  -e MYTHIC_EXPECTED_OPERATION=your-operation \
  -e MCP_TRANSPORT=http \
  -e MCP_HTTP_PORT=3333 \
  -e MYTHIC_SKIP_TLS_VERIFY=true \
  -e MYTHIC_DOCS_URL=http://mythic_documentation:8090 \
  -e FILE_VENDING_BASE_URL=http://localhost:3333 \
  mythic-mcp:latest
```

!!! tip "Recommended production auth"
    Use a Mythic 4 API token (`mtk_…`) together with
    `MYTHIC_EXPECTED_OPERATION` for strict single-operation isolation. Startup
    logs report either API token auth configured (no `mythic_login` needed) or
    unauthenticated credentials mode (`mythic_login` required). Username/password
    logins are not server-bound to an operation, so `MYTHIC_EXPECTED_OPERATION`
    is required for strict isolation in that mode.

## Verify

Start the server in HTTP mode (the default) and check its health endpoint:

```bash
MCP_TRANSPORT=http MCP_HTTP_ADDR=127.0.0.1:3333 \
MYTHIC_URL=https://mythic.lab:7443 \
MYTHIC_API_TOKEN=mtk_your-api-token \
MYTHIC_EXPECTED_OPERATION=your-operation \
  ./mythic-mcp &

curl http://127.0.0.1:3333/healthz
# {"status":"ok"}

# Streamable HTTP MCP endpoint: http://127.0.0.1:3333/mcp
```

To verify a tool call over stdio (the helper performs the MCP
initialize/initialized handshake):

```bash
MYTHIC_URL=https://mythic.lab:7443 \
MYTHIC_API_TOKEN=mtk_your-api-token \
MYTHIC_EXPECTED_OPERATION=your-operation \
  python3 local-test/scripts/call_mcp_tool.py \
    --transport stdio --command ./mythic-mcp --tool mythic_is_authenticated
```
