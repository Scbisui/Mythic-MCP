# Installation

## Build from Source

```bash
git clone https://github.com/Scbisui/Mythic-MCP.git
cd Mythic-MCP
go build -o mythic-mcp ./cmd/mythic-mcp
```

## Docker

Deploy the server with Docker Compose alongside your existing Mythic stack.
The repository root includes `Dockerfile`, `docker-compose.yml`, and
`.env.example`.

1. Ensure Docker Compose is installed and your Mythic stack is running on an
   existing Docker network (default `mythic_default`; set
   `MYTHIC_DOCKER_NETWORK` in `.env` if it has another name).
2. Copy the environment template and edit it for your environment:

    ```bash
    cp .env.example .env
    ```

3. At minimum set `MYTHIC_URL`. The recommended auth method is a Mythic 4 API
   token:

    ```dotenv
    MYTHIC_URL=https://mythic_nginx:7443
    MYTHIC_API_TOKEN=mtk_your-api-token
    ```

    All supported parameters — including `MCP_HTTP_PORT`,
    `MCP_HTTP_AUTH_MODE`, `MYTHIC_DOCS_URL`, `FILE_VENDING_BASE_URL`, TLS
    settings, and file-vending options — are configured in this `.env` file.
    `docker compose` loads `.env` automatically from the repository root.

    To require each MCP HTTP client to send its own Mythic API token, set
    `MCP_HTTP_AUTH_MODE=mythic-token` in `.env`; clients must then send
    `Authorization: Bearer mtk_…` on every `/mcp` request. The default
    `none` leaves `/mcp` unauthenticated.

4. Start the deployment:

    ```bash
    docker compose up --build -d
    ```

The MCP server is exposed at `http://127.0.0.1:3333/mcp`, with the health check
at `http://127.0.0.1:3333/healthz` (replace `3333` when `MCP_HTTP_PORT` is
changed). Use `docker compose logs -f` to view logs and `docker compose down`
to stop the deployment.

!!! tip "Recommended production auth"
    Use a Mythic 4 API token (`mtk_…`). Mythic binds API tokens to one
    operation, and Mythic platform permissions and scopes are the sole
    authority for operation access. Startup logs report either API token auth
    configured (no `mythic_login` needed) or unauthenticated credentials mode
    (`mythic_login` required). The MCP server forwards requests to Mythic and
    does not enforce operation permissions locally. For HTTP deployments, also
    consider `MCP_HTTP_AUTH_MODE=mythic-token` so each MCP client authenticates
    with its own Mythic API token; in that mode server-level credentials are
    not used for MCP requests. See
    [Configuration](configuration.md#mcp-http-authentication).

!!! note "File vending URL"
    `FILE_VENDING_BASE_URL` must be reachable by the MCP client. The example
    uses `http://localhost:3333` for clients on the Docker host; change it for
    remote clients or reverse-proxy deployments.

## Verify

Start the server in HTTP mode (the default) and check its health endpoint:

```bash
MCP_TRANSPORT=http MCP_HTTP_ADDR=127.0.0.1:3333 \
MYTHIC_URL=https://mythic.lab:7443 \
MYTHIC_API_TOKEN=mtk_your-api-token \
  ./mythic-mcp &

curl http://127.0.0.1:3333/healthz
# {"status":"ok"}

# Streamable HTTP MCP endpoint: http://127.0.0.1:3333/mcp
```
