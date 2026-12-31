# Tool Reference

The Mythic MCP Server exposes **119 tools** across **17 categories**.
Each tool has a stable name, a description the AI reads to decide when
to use it, and a typed parameter schema.

!!! info "Auto-generated"
    These pages are generated directly from the Go source code.
    They stay in sync with the server automatically on every deploy.

---

| Category | Tools | Description |
|----------|:-----:|-------------|
| [Authentication](authentication.md) | 8 | Login, logout, API token lifecycle, session management, and accessible operation discovery. |
| [Bulk Operations](bulk-operations.md) | 3 | Bulk tasking, batch task retrieval, and task search. |
| [C2 Profiles](c2-profiles.md) | 7 | C2 profile definitions, instances, IOCs, sample messages, and configuration discovery. |
| [Callbacks](callbacks.md) | 11 | Active agent sessions — list, update, P2P edges, tokens. |
| [Commands](commands.md) | 3 | Command schema and parameter introspection. |
| [Credentials & Artifacts](credentials.md) | 12 | Credential store and artifact (IOC / forensic evidence) tracking. |
| [Documentation](documentation.md) | 2 | Browse installed agent and C2 profile documentation. |
| [Files](files.md) | 8 | Upload, download, preview, and bulk-export files. |
| [Hosts](hosts.md) | 5 | Host inventory, network topology mapping. |
| [Keylogs](keylogs.md) | 2 | Keylogger data retrieval by callback. |
| [MITRE ATT&CK](mitre-attack.md) | 5 | Technique lookup and task/command mapping. |
| [Payload Discovery](payload-discovery.md) | 3 | Introspect build parameters, C2 profile parameters, and available commands for each payload type. |
| [Payloads](payloads.md) | 12 | Build, download, manage, and inspect agent payload binaries. |
| [Processes](processes.md) | 4 | Process enumeration and tree views. |
| [Screenshots](screenshots.md) | 6 | Screenshot capture timeline, thumbnails, downloads. |
| [Tags](tags.md) | 9 | Flexible tagging system for any Mythic object. |
| [Tasks & Responses](tasks.md) | 19 | Issue commands to agents, read output, wait for completion, OPSEC bypass. |

