# E2E Testing

E2E tests live in `tests/integration` and run against a real Mythic ≥ 4.0.0
instance. Both API-token mode (recommended) and username/password mode are
supported. Operation access is enforced by Mythic C2 platform permissions and
token binding.

## Running E2E Tests

### API Token Mode

```bash
export MYTHIC_URL=https://127.0.0.1:7443
export MYTHIC_API_TOKEN=mtk_your-test-token
export MYTHIC_SKIP_TLS_VERIFY=true
export E2E_STRICT=1

go run ./tools/e2e_seed_real_callback
go test -v -tags=integration,e2e ./tests/integration/... -run 'TestE2E_' -timeout 12m
```

- No `MYTHIC_USERNAME` / `MYTHIC_PASSWORD` is needed. The harness, seed tool,
  and auth tests authenticate with `MYTHIC_API_TOKEN` only.
- Use a dedicated Mythic 4 API token bound by Mythic to the target operation.
  The full suite creates and deletes API tokens with scopes `["*"]`, so do not
  reuse a production token.
- The token value is never printed.

### Username / Password Mode

```bash
export MYTHIC_URL=https://127.0.0.1:7443
export MYTHIC_USERNAME=mythic_admin
export MYTHIC_PASSWORD=your-password
export MYTHIC_SKIP_TLS_VERIFY=true
export E2E_STRICT=1

go run ./tools/e2e_seed_real_callback
go test -v -tags=integration,e2e ./tests/integration/... -run 'TestE2E_' -timeout 12m
```

Password mode exercises the real `mythic_login`, `mythic_logout`,
`mythic_refresh_token`, and invalid-credential flows; token mode asserts their
explicit rejection instead.

Non-auth E2E tests share one authenticated MCP session per test process to
avoid repeated logins; auth tests still use isolated sessions.

## Automatic Cleanup After the Suite

`tests/integration/e2e_main_test.go` invokes `runE2EAutoCleanup()` from
`TestMain` after `m.Run()` returns, including when tests fail. The cleanup
implementation lives in `tests/integration/e2e_cleanup_test.go`. Cleanup is
best-effort: failures are reported as `E2E cleanup WARNING` lines and never
change the test suite exit code.

Cleanup is scoped to the authenticated session's current Mythic operation and
only targets resources carrying stable E2E markers. It performs these actions:

| Resource | Cleanup action |
|----------|----------------|
| Seeded Poseidon processes | Stops local payload processes whose executable path is in the temp directory and matches an E2E payload UUID (`poseidon-<uuid>` or `e2e-seed-*-<uuid>`), using SIGTERM then SIGKILL if needed. |
| E2E callbacks | Deactivates active E2E callbacks with `mythic_update_callback` (`active=false`). Callback rows remain in Mythic as inactive history. |
| E2E payloads | Soft-deletes payloads (`deleted=true`) matched by E2E descriptions or linked E2E callback payload descriptions (for example `E2E seed payload`, `E2E create payload`, `Updated via E2E test`, `Workflow test payload`, `Rebuilt by …`). |
| E2E files | Soft-deletes files (`deleted=true`) with E2E filenames such as `e2e-*`, `bulk-test-*`, `multi-test-*`, `workflow-test.txt`, `test-tag-file.txt`, and bulk download ZIPs. |
| E2E credentials | Soft-deletes credentials matched by E2E comments, accounts, or realms. |
| E2E tags and tag types | Deletes tags belonging to E2E tag types, then deletes those tag types via Mythic's `deleteTagtype` action. |
| E2E artifacts | Resolves only unresolved (`resolved=false`) artifacts matching E2E markers, including task-linked artifacts. |
| Leaked E2E API tokens | Deletes tokens named `e2e-test-token-*` or `e2e-token-only-*`; the configured session token and other operations are skipped. |
| Local seed files | Removes remaining temp payload binaries matching E2E payload UUIDs and `e2e-seed-*.log` logs. |

### Baseline Safety and Limitations

- Cleanup does not hard-delete callbacks, tasks, payloads, files, or
  credentials; it uses Mythic soft-delete, deactivate, or standard delete
  actions.
- Payload deletion is based on E2E payload descriptions, not solely on a
  callback description. This prevents a baseline callback whose description was
  edited by a previous test from causing its non-E2E payload to be deleted.
- Baseline resources, other operations, and unresolved non-E2E artifacts are
  left untouched.
- Cleanup runs only once when the Go test process exits. If the process is
  killed before `TestMain` resumes, no cleanup runs.

### Cleanup Output and Opt-Out

A successful cleanup prints a start line, stopped-process lines when applicable,
and a summary line:

```text
E2E cleanup: starting operation_id=10 operation=GOAD_LAB username=mythic_admin
E2E cleanup: stopped seeded process pid=12345 path=/tmp/poseidon-<uuid>
E2E cleanup: complete processes_stopped=2 local_files_removed=0 callbacks_deactivated=2 payloads_soft_deleted=1 tag_types_deleted=0 tags_deleted=0 files_soft_deleted=1 credentials_soft_deleted=0 artifacts_resolved=0 api_tokens_deleted=0 warnings=0
```

Set `E2E_KEEP_RESOURCES=1` to skip automatic cleanup and keep seeded callbacks,
payloads, and local processes for inspection:

```bash
E2E_KEEP_RESOURCES=1 go test -v -tags=integration,e2e ./tests/integration/... -run 'TestE2E_' -timeout 12m
```

If a warning appears, inspect the `E2E cleanup WARNING` line, fix the reported
permission or resource issue, and rerun the E2E suite to retry cleanup.

## Environment Variables

| Variable | Description |
|----------|-------------|
| `MYTHIC_URL` | Mythic base URL (default `https://127.0.0.1:7443`). |
| `MYTHIC_API_TOKEN` | Mythic 4 API token for token-only E2E mode. Takes precedence over username/password. |
| `MYTHIC_USERNAME` / `MYTHIC_PASSWORD` | Credentials for password-mode E2E and auth tests. |
| `MYTHIC_SKIP_TLS_VERIFY` | Skip TLS verification for local lab certificates. |
| `E2E_STRICT` | Fail on empty/skipped results instead of treating them as negative-path outcomes. |
| `E2E_KEEP_RESOURCES` | Set to `1` to disable automatic post-suite cleanup. |
