# Tool Index

The Mythic MCP Server exposes **119 tools** across **17 categories**. Each category has a reference page under `tools/` with full tool descriptions and parameter schemas.

> Tool descriptions mirror Mythic MCP Server metadata. Call MCP `tools/list` for the live JSON Schema if exact schema validation is needed. See [SKILL.md](../SKILL.md) for operating rules.

## Scope and availability

- Operation access is enforced by the Mythic C2 server's platform permissions, scopes, and API token operation binding; API tokens are bound to one operation and password/JWT users may access multiple assigned operations. Read-only `mythic_get_operations` lists operations visible to the session; Mythic filters rows/fields and non-admin sessions may see only their current operation. There are no operation create/update/switch, operator administration, or global C2 listener tools.
- Authentication and current-user tools, including `mythic_get_current_user`, are covered in [tools/authentication.md](tools/authentication.md).
- Read [SKILL.md](../SKILL.md) before operating on a live Mythic server.

## Categories

| Category | Tools | Description |
|----------|:-----:|-------------|
| [Authentication](tools/authentication.md) | 8 | Login, logout, API token lifecycle, session management, accessible operation discovery. |
| [Bulk Operations](tools/bulk-operations.md) | 3 | Bulk tasking, batch task retrieval, and task search. |
| [C2 Profiles](tools/c2-profiles.md) | 7 | C2 profile definitions, instances, IOCs, sample messages, and configuration discovery. |
| [Callbacks](tools/callbacks.md) | 11 | Active agent sessions — list, update, P2P edges, tokens. |
| [Commands](tools/commands.md) | 3 | Command schema and parameter introspection. |
| [Credentials & Artifacts](tools/credentials.md) | 12 | Credential store and artifact (IOC / forensic evidence) tracking. |
| [Documentation](tools/documentation.md) | 2 | Browse installed agent and C2 profile documentation. |
| [Files](tools/files.md) | 8 | Upload, download, preview, and bulk-export files. |
| [Hosts](tools/hosts.md) | 5 | Host inventory, network topology mapping. |
| [Keylogs](tools/keylogs.md) | 2 | Keylogger data retrieval by callback. |
| [MITRE ATT&CK](tools/mitre-attack.md) | 5 | Technique lookup and task/command mapping. |
| [Payload Discovery](tools/payload-discovery.md) | 3 | Introspect build parameters, C2 profile parameters, and available commands for each payload type. |
| [Payloads](tools/payloads.md) | 12 | Build, download, manage, and inspect agent payload binaries. |
| [Processes](tools/processes.md) | 4 | Process enumeration and tree views. |
| [Screenshots](tools/screenshots.md) | 6 | Screenshot capture timeline, thumbnails, downloads. |
| [Tags](tools/tags.md) | 9 | Flexible tagging system for any Mythic object. |
| [Tasks & Responses](tools/tasks.md) | 19 | Issue commands to agents, read output, wait for completion, OPSEC bypass. |

## Tools by category

### Authentication ([authentication.md](tools/authentication.md)) — 8 tools

- `mythic_login`
- `mythic_logout`
- `mythic_is_authenticated`
- `mythic_get_current_user`
- `mythic_get_operations`
- `mythic_create_api_token`
- `mythic_delete_api_token`
- `mythic_refresh_token`

### Bulk Operations ([bulk-operations.md](tools/bulk-operations.md)) — 3 tools

- `mythic_issue_task_bulk`
- `mythic_get_tasks_batch`
- `mythic_search_tasks`

### C2 Profiles ([c2-profiles.md](tools/c2-profiles.md)) — 7 tools

- `mythic_get_c2_profiles`
- `mythic_get_c2_profile`
- `mythic_create_c2_instance`
- `mythic_import_c2_instance`
- `mythic_c2_host_file`
- `mythic_c2_sample_message`
- `mythic_c2_get_ioc`

### Callbacks ([callbacks.md](tools/callbacks.md)) — 11 tools

- `mythic_get_all_callbacks`
- `mythic_get_active_callbacks`
- `mythic_get_callback`
- `mythic_update_callback`
- `mythic_delete_callback`
- `mythic_get_loaded_commands`
- `mythic_export_callback_config`
- `mythic_import_callback_config`
- `mythic_get_callback_tokens`
- `mythic_add_callback_edge`
- `mythic_remove_callback_edge`

### Commands ([commands.md](tools/commands.md)) — 3 tools

- `mythic_get_commands`
- `mythic_get_command_parameters`
- `mythic_get_command_with_parameters`

### Credentials & Artifacts ([credentials.md](tools/credentials.md)) — 12 tools

- `mythic_get_credentials`
- `mythic_get_credential`
- `mythic_create_credential`
- `mythic_update_credential`
- `mythic_delete_credential`
- `mythic_get_artifacts`
- `mythic_get_artifact`
- `mythic_get_host_artifacts`
- `mythic_get_artifacts_by_type`
- `mythic_create_artifact`
- `mythic_update_artifact`
- `mythic_delete_artifact`

### Documentation ([documentation.md](tools/documentation.md)) — 2 tools

- `mythic_list_documentation`
- `mythic_get_documentation`

### Files ([files.md](tools/files.md)) — 8 tools

- `mythic_get_files`
- `mythic_get_file`
- `mythic_get_downloaded_files`
- `mythic_upload_file`
- `mythic_download_file`
- `mythic_delete_file`
- `mythic_bulk_download_files`
- `mythic_preview_file`

### Hosts ([hosts.md](tools/hosts.md)) — 5 tools

- `mythic_get_hosts`
- `mythic_get_host_by_id`
- `mythic_get_host_by_hostname`
- `mythic_get_host_network_map`
- `mythic_get_callbacks_for_host`

### Keylogs ([keylogs.md](tools/keylogs.md)) — 2 tools

- `mythic_get_keylogs`
- `mythic_get_keylogs_by_callback`

### MITRE ATT&CK ([mitre-attack.md](tools/mitre-attack.md)) — 5 tools

- `mythic_get_attack_techniques`
- `mythic_get_attack_technique_by_id`
- `mythic_get_attack_technique_by_tnum`
- `mythic_get_attack_by_task`
- `mythic_get_attack_by_command`

### Payload Discovery ([payload-discovery.md](tools/payload-discovery.md)) — 3 tools

- `mythic_get_payload_type_build_parameters`
- `mythic_get_c2_profile_parameters`
- `mythic_get_payload_type_commands`

### Payloads ([payloads.md](tools/payloads.md)) — 12 tools

- `mythic_get_payloads`
- `mythic_get_payload`
- `mythic_get_payload_types`
- `mythic_create_payload`
- `mythic_update_payload`
- `mythic_delete_payload`
- `mythic_rebuild_payload`
- `mythic_export_payload_config`
- `mythic_get_payload_commands`
- `mythic_get_payload_on_host`
- `mythic_wait_for_payload`
- `mythic_download_payload`

### Processes ([processes.md](tools/processes.md)) — 4 tools

- `mythic_get_processes`
- `mythic_get_processes_by_callback`
- `mythic_get_process_tree`
- `mythic_get_processes_by_host`

### Screenshots ([screenshots.md](tools/screenshots.md)) — 6 tools

- `mythic_get_screenshots`
- `mythic_get_screenshot_by_id`
- `mythic_get_screenshot_timeline`
- `mythic_get_screenshot_thumbnail`
- `mythic_download_screenshot`
- `mythic_delete_screenshot`

### Tags ([tags.md](tools/tags.md)) — 9 tools

- `mythic_get_tag_types`
- `mythic_get_tag_type`
- `mythic_create_tag_type`
- `mythic_update_tag_type`
- `mythic_delete_tag_type`
- `mythic_create_tag`
- `mythic_get_tag`
- `mythic_get_tags`
- `mythic_delete_tag`

### Tasks & Responses ([tasks.md](tools/tasks.md)) — 19 tools

- `mythic_issue_task`
- `mythic_issue_script_only_task`
- `mythic_get_task`
- `mythic_update_task`
- `mythic_get_callback_tasks`
- `mythic_get_tasks_by_status`
- `mythic_wait_for_task`
- `mythic_get_task_output`
- `mythic_reissue_task`
- `mythic_reissue_task_with_handler`
- `mythic_get_task_artifacts`
- `mythic_request_opsec_bypass`
- `mythic_add_mitre_attack_to_task`
- `mythic_get_task_responses`
- `mythic_get_callback_responses`
- `mythic_get_response`
- `mythic_get_latest_responses`
- `mythic_search_responses`
- `mythic_get_response_statistics`
