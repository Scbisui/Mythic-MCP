# Commands

Command schema and parameter introspection.

> Tool descriptions mirror Mythic MCP Server metadata. Call MCP `tools/list` for the live JSON Schema if exact schema validation is needed. See [SKILL.md](../../SKILL.md) for operating rules.

---

## `mythic_get_commands`

Get a list of commands available on the Mythic server (global command metadata)

_No parameters._

---

## `mythic_get_command_parameters`

Get a list of all command parameters across all commands on the Mythic server (global command metadata)

_No parameters._

---

## `mythic_get_command_with_parameters`

Get details of a specific command including its parameters and helper methods

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `payload_type_id` | `int` | **required** | ID of the payload type |
| `command_name` | `string` | **required** | Name of the command |

---
