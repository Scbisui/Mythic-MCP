# MITRE ATT&CK

Technique lookup and task/command mapping.

> Tool descriptions mirror Mythic MCP Server metadata. Call MCP `tools/list` for the live JSON Schema if exact schema validation is needed. See [SKILL.md](../../SKILL.md) for operating rules.

---

## `mythic_get_attack_techniques`

Get a list of MITRE ATT&CK technique definitions available on the Mythic server (global metadata, not operation data)

_No parameters._

---

## `mythic_get_attack_technique_by_id`

Get details of a specific MITRE ATT&CK technique by internal ID

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `attack_id` | `int` | **required** | Internal ID of the MITRE ATT&CK technique |

---

## `mythic_get_attack_technique_by_tnum`

Get details of a specific MITRE ATT&CK technique by T-number (e.g., T1055)

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `t_number` | `string` | **required** | MITRE ATT&CK technique T-number (e.g., T1055) |

---

## `mythic_get_attack_by_task`

Get MITRE ATT&CK techniques associated with a specific task

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `task_id` | `int` | **required** | Display ID of the task (the number shown in the Mythic UI) |

---

## `mythic_get_attack_by_command`

Get MITRE ATT&CK techniques associated with a specific command

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `command_id` | `int` | **required** | Internal ID of the command |

---
