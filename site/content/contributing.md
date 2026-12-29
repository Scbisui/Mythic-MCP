# Contributing

Contributions are welcome! Here's how to get started.

## Development Setup

```bash
git clone https://github.com/nbaertsch/Mythic-MCP.git
cd Mythic-MCP
go mod download
```

## Code Standards

- **Go 1.23** — use modern idioms, no legacy patterns
- Run `golangci-lint run` before committing
- All tool files follow the pattern in `pkg/server/tools_*.go`
- Tabs for indentation (Go standard)

## Adding a New Tool

1. Pick the appropriate `tools_<category>.go` file (or create one)
2. Add the `mcp.AddTool` call with a clear, AI-readable description
3. Define the args struct with `json` and `jsonschema` tags
4. Implement the handler, calling the SDK and returning `*mcp.CallToolResult`
5. Write an E2E test in `tests/`
6. The CI workflow will regenerate the documentation site automatically

## Pull Request Guidelines

- Small, focused PRs
- Link to related issues
- Pass all CI checks (`make lint && make test`)
- Don't skip tests — every test creates its own dependencies

## E2E Testing

E2E tests live in `tests/integration` and run against a real Mythic ≥ 4.0.0
instance. Create/select the target operation first, then set
`MYTHIC_EXPECTED_OPERATION` to its exact name — the harness and seed tool
refuse to run if the authenticated identity's current operation does not match.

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

Token mode requires no `MYTHIC_USERNAME` / `MYTHIC_PASSWORD`. The token must be
bound to the target operation, and the full suite creates/deletes wildcard
`["*"]` tokens, so use a dedicated test token with `["*"]` (or at least
`apitoken.write` plus all scopes exercised by the suite). Auth tests in token
mode assert that `mythic_login`, `mythic_logout`, and `mythic_refresh_token`
are rejected without clearing the token session.

### E2E with Username / Password

Set `MYTHIC_USERNAME` / `MYTHIC_PASSWORD` instead of `MYTHIC_API_TOKEN` (plus
`MYTHIC_URL`, `MYTHIC_EXPECTED_OPERATION`, and `E2E_STRICT=1`). Password mode
remains the way to exercise real `mythic_login`, `mythic_logout`,
`mythic_refresh_token`, and invalid-credential behavior.

## Documentation Site

The tool reference is **auto-generated** from source code. Do not edit
`site/content/tools/*.md` by hand — they will be overwritten by the schema
generator on each build.

To preview locally:

```bash
pip install -r requirements-docs.txt
go run ./tools/gen-schema-docs
mkdocs serve
```
