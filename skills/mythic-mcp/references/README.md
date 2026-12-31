# Mythic MCP Skill References

Reference material for the `mythic-mcp` Agent Skill. All content assumes the Mythic MCP Server is connected and operation access is governed by the Mythic C2 server's platform permissions, scopes, and API token operation binding.

## How to load these references

Load files on demand to save context:

1. Read [SKILL.md](../SKILL.md) for operating rules and safety boundaries.
2. Read the focused guidance below only when needed:
   - Configuration, auth modes, scopes, Mythic-managed operation permissions, guardrails → [Authentication & security](authentication-security.md)
   - Result shapes, IDs, task/output semantics, command parameters, manual helper → [Conventions](conventions.md)
   - End-to-end numbered playbooks → [Workflows](workflows.md)
   - Error diagnosis → [Troubleshooting](troubleshooting.md)
3. For exact tool names, parameters, and schemas:
   - Start at [Tool index](tool-index.md).
   - Open only the relevant category page under `tools/`.
   - For the live schema, call MCP `tools/list`.

Do not load every tool page at once unless the task requires a broad tool audit.

## Core guidance

| Document | Contents |
|---|---|
| [Authentication & security](authentication-security.md) | Environment variables, API token vs username/password modes, JWT caveat, scopes, auth tool behavior, Mythic-managed operation permissions, agent guardrails |
| [Conventions](conventions.md) | MCP result shape, `{items, count}` lists, error classes, display vs internal IDs, task statuses/wait/output/bulk semantics, command `params`, manual JSON helper |
| [Workflows](workflows.md) | Session preflight, tasking/output, script-only/cross-type/bulk tasking, inventory, payload/C2 lifecycle, evidence/tagging, docs lookup, API token lifecycle, safe manual testing |
| [Troubleshooting](troubleshooting.md) | Authentication/scope/operation errors, not found, token-mode rejections, empty lists, task timeouts/output decoding, unavailable tools, docs server, bulk partial failures, large output, manual script issues |
| [Tool index](tool-index.md) | All 119 tools across 17 categories with direct links to category pages |

## Tool category references

| Category | Tools | Reference |
|---|:---:|---|
| Authentication | 8 | [tools/authentication.md](tools/authentication.md) |
| Bulk operations | 3 | [tools/bulk-operations.md](tools/bulk-operations.md) |
| C2 profiles | 7 | [tools/c2-profiles.md](tools/c2-profiles.md) |
| Callbacks | 11 | [tools/callbacks.md](tools/callbacks.md) |
| Commands | 3 | [tools/commands.md](tools/commands.md) |
| Credentials & artifacts | 12 | [tools/credentials.md](tools/credentials.md) |
| Documentation | 2 | [tools/documentation.md](tools/documentation.md) |
| Files | 8 | [tools/files.md](tools/files.md) |
| Hosts | 5 | [tools/hosts.md](tools/hosts.md) |
| Keylogs | 2 | [tools/keylogs.md](tools/keylogs.md) |
| MITRE ATT&CK | 5 | [tools/mitre-attack.md](tools/mitre-attack.md) |
| Payload discovery | 3 | [tools/payload-discovery.md](tools/payload-discovery.md) |
| Payloads | 12 | [tools/payloads.md](tools/payloads.md) |
| Processes | 4 | [tools/processes.md](tools/processes.md) |
| Screenshots | 6 | [tools/screenshots.md](tools/screenshots.md) |
| Tags | 9 | [tools/tags.md](tools/tags.md) |
| Tasks & responses | 19 | [tools/tasks.md](tools/tasks.md) |

## Scope reminder

- Operate only within the operator-approved Mythic operation scope; operation access is enforced by Mythic platform permissions, scopes, and API token binding.
- Never attempt to switch operations or probe IDs outside the approved scope.
- Never expose secrets (API tokens, passwords, credential values, signed download URLs) in responses or logs.
- Tool availability is limited to the catalog in [tool-index.md](tool-index.md); read-only `mythic_get_operations` exists, while operation create/update/switch, operator management, and global C2 listener start/stop/profile-output tools do not exist.
