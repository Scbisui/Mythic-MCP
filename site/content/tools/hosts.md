# Hosts

Host inventory, network topology mapping.

!!! info "Auto-generated"
    This page is **generated from source code** by the schema extractor.
    Do not edit by hand — changes will be overwritten.

---


## `mythic_get_hosts`

Get all hosts tracked in a Mythic operation accessible to the authenticated session

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `operation_id` | `int` | _optional_ | Optional operation ID; passed to Mythic, which enforces access. Omit to use Mythic's current/default operation. |


---


## `mythic_get_host_by_id`

Get detailed information about a specific host by its ID

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `host_id` | `int` | :material-check-bold:{ title="Required" } **required** | ID of the host |


---


## `mythic_get_host_by_hostname`

Get detailed information about a specific host by its hostname

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `hostname` | `string` | :material-check-bold:{ title="Required" } **required** | Hostname to search for |


---


## `mythic_get_host_network_map`

Get network topology map showing host relationships for an operation accessible to the authenticated session

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `operation_id` | `int` | _optional_ | Optional operation ID; passed to Mythic, which enforces access. Omit to use Mythic's current/default operation. |


---


## `mythic_get_callbacks_for_host`

Get all callbacks (agents) running on a specific host, searched by hostname. Use mythic_get_hosts to find available hostnames.

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `hostname` | `string` | :material-check-bold:{ title="Required" } **required** | Hostname to search for (case-insensitive). Get hostnames from mythic_get_hosts or mythic_get_all_callbacks. |


---


