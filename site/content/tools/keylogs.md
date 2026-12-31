# Keylogs

Keylogger data retrieval by callback.

!!! info "Auto-generated"
    This page is **generated from source code** by the schema extractor.
    Do not edit by hand — changes will be overwritten.

---


## `mythic_get_keylogs`

Get all keylogger data captured in operations accessible to the authenticated Mythic session

_No parameters._

---


## `mythic_get_keylogs_by_callback`

Get all keylogger data captured by a specific callback accessible to the authenticated Mythic session

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `callback_id` | `int` | :material-check-bold:{ title="Required" } **required** | Callback display_id (the number shown in the Mythic UI, not the internal database id) |


---


