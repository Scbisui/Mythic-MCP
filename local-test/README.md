# Local test harness (safe)

This folder is a **local development harness** for running the Mythic MCP server in a container and calling it over its MCP Streamable HTTP endpoint.

## Important note

I can’t help you with instructions or automation to deploy Mythic as a C2 framework or to pre-install/launch agents (e.g., Poseidon). That kind of setup can be used to enable unauthorized access.

What this harness *does* provide:

- A container image for the MCP server
- A Streamable HTTP MCP endpoint at `http://127.0.0.1:3333/mcp` (served by `docker compose`)
- A dependency-free manual JSON tool-call client (`scripts/call_mcp_tool.py`)
- A PowerShell smoke wrapper (`scripts/smoke.ps1`) that performs a safe read-only auth check through `call_mcp_tool.py`
- A legacy tiny smoke test client (`scripts/smoke_test_mcp_tcp.py`) for the older TCP newline-JSON bridge (not used by this HTTP compose setup)

## Prereqs

- Docker Desktop (or Docker Engine) with `docker compose`
- A Docker network named `mythic_default` that reaches your Mythic installation. Compose declares this network as `external: true`, so it must already exist:
  - If Mythic was started with Docker Compose in a project named `mythic`, that network usually already exists; confirm with `docker network ls`.
  - Otherwise create it with `docker network create mythic_default` (and ensure the Mythic containers or an external reachable Mythic URL are attached to it).

## Configure

Copy the example env file and fill it out:

- `copy .env.example .env` (PowerShell) or `cp .env.example .env` (bash)

At minimum you must set:

- `MYTHIC_URL` — the only value required for server startup. From inside the container, use the Mythic service name on the Docker network (for example `https://mythic_nginx:7443`); `127.0.0.1` is the container's loopback, not your host, unless you run the server outside Docker or use host networking.

Authentication is optional at startup and can be supplied either as:

- `MYTHIC_API_TOKEN` (recommended; token mode disables `mythic_login`, and Mythic 4 API tokens are bound to one operation by Mythic), **or**
- `MYTHIC_USERNAME` + `MYTHIC_PASSWORD` in the environment, **or**
- username/password later via the `mythic_login` MCP tool (leave credentials unset in `.env`; call `mythic_login` with operator-provided credentials during the session).

Operation access is managed by the Mythic C2 server through platform permissions, scopes, and API token operation binding. `mtk_…` API tokens are bound to one operation by Mythic; password/JWT users may access multiple operations assigned to their Mythic account. The MCP server forwards requests and optional `operation_id` values to Mythic and does not pin, filter, or reject operations locally.

Other useful settings:

- `MYTHIC_DOCS_URL` — Mythic documentation server URL (default `http://mythic_documentation:8090`).
- `MYTHIC_SKIP_TLS_VERIFY` — set `true` only for local lab/self-signed certificates; leave `false` elsewhere.
- `FILE_VENDING_BASE_URL` — base URL that MCP clients use to fetch one-time download links (compose defaults it to `http://localhost:3333`). If you change `MCP_HTTP_PORT`, update this to match, otherwise download URLs will point at the wrong port. If left unset in a direct (non-compose) server environment, the server derives `http://0.0.0.0:<port>`, which is not reachable from clients.
- `MCP_HTTP_PORT` — host and container port for the HTTP endpoint (default `3333`); compose maps the same port on both sides.
- File-vending settings (`FILE_VENDING_ENABLED`, `FILE_STORAGE_PATH`, `FILE_TOKEN_EXPIRY`, `FILE_MAX_SIZE_MB`, `FILE_CLEANUP_INTERVAL`) are passed through from `.env`.

## Run

From this directory:

- `docker compose up --build -d`

The MCP server now serves Streamable HTTP on:

- `http://127.0.0.1:3333/mcp` (health check: `http://127.0.0.1:3333/healthz`)

With a non-default `MCP_HTTP_PORT`, replace `3333` with that port in the URLs above.

If you need host->VM access, ensure your Hyper-V networking/port-forwarding allows reaching the mapped port on the VM.

## Manual JSON tool call

`scripts/call_mcp_tool.py` is a dependency-free Python 3.9+ script that performs the MCP handshake and calls one tool, printing pretty-printed pure JSON to stdout. Diagnostics and errors go to stderr, and the script exits with code 1 on failure (including JSON-RPC errors and tool results with `isError: true`).

### HTTP (default)

```bash
# List callbacks
python3 scripts/call_mcp_tool.py --tool mythic_get_all_callbacks

# Get task output and decode base64 response_text fields
python3 scripts/call_mcp_tool.py --tool mythic_get_task_output \
  --args '{"task_id": 123}' --decode-response-text

# Read arguments from a file or stdin
python3 scripts/call_mcp_tool.py --tool mythic_get_task_output --args-file task.json
echo '{"task_id": 123}' | python3 scripts/call_mcp_tool.py \
  --tool mythic_get_task_output --args-file -

# Print the full MCP result (content + structuredContent etc.)
python3 scripts/call_mcp_tool.py --tool mythic_get_all_callbacks --full-result
```

Defaults:

- `--url http://127.0.0.1:3333/mcp` (if the URL path is empty or `/`, `/mcp` is appended)
- `--args '{}'`
- `--timeout 120`
- `--protocol-version 2024-11-05`

By default the script prints `result.structuredContent` when present (otherwise the full `result` object). `--decode-response-text` recursively decodes base64/UTF-8 `response_text` fields (including MIME line-wrapped base64 with newlines) into sibling `response_text_decoded` fields while preserving the original base64 value.

### stdio

Run from the repository root (where `go.mod` lives), or pass a built binary path via `--command`:

```bash
python3 local-test/scripts/call_mcp_tool.py --transport stdio \
  --command "go run ./cmd/mythic-mcp" \
  --tool mythic_get_all_callbacks
```

The script spawns the command (parsed with `shlex.split`) with `MCP_TRANSPORT=stdio` while preserving all other environment variables. Server logs go to inherited stderr so stdout stays clean for JSON.

### Auth and environment

Auth and Mythic connection settings are configured on the MCP server side via environment variables (`MYTHIC_URL`, `MYTHIC_API_TOKEN` or `MYTHIC_USERNAME`/`MYTHIC_PASSWORD`, optional `MYTHIC_DOCS_URL`); they are never hardcoded in the script or passed on the command line. Only `MYTHIC_URL` is required for startup.

- HTTP: set them in `local-test/.env` for `docker compose`.
- stdio: export them in your shell before running the script; the spawned server inherits the environment. The script never prints environment variables or secrets.

## Smoke test

`scripts/smoke.ps1` calls `scripts/call_mcp_tool.py --url http://<HostAddr>:<Port>/mcp --tool mythic_is_authenticated`, performing a safe read-only authentication check over the HTTP transport:

```powershell
.\scripts\smoke.ps1
.\scripts\smoke.ps1 -HostAddr 127.0.0.1 -Port 3333
```

`scripts/smoke_test_mcp_tcp.py` targets the legacy newline-JSON TCP bridge and is not used by the current HTTP compose setup; prefer `scripts/call_mcp_tool.py` or `scripts/smoke.ps1` above.

## Stop

- `docker compose down`
