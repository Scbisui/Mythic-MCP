# Files

Upload, download, preview, and bulk-export files.

!!! note "Download behavior"
    When file vending is enabled (`FILE_VENDING_ENABLED=true`, the default),
    `mythic_download_file` stores the file temporarily and returns a one-time
    `/download/...` URL (`download_url`) that is single-use and expires after
    `FILE_TOKEN_EXPIRY` (default 5 minutes). When file vending is disabled or
    unavailable (for example if file store initialization fails), it falls back
    to returning the file content Base64-encoded in the `file_data` metadata
    field.

!!! info "Auto-generated"
    This page is **generated from source code** by the schema extractor.
    Do not edit by hand — changes will be overwritten.

---


## `mythic_get_files`

Get a list of all files accessible to the authenticated Mythic session (uploaded and downloaded)

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `limit` | `int` | _optional_ | Maximum number of files to return (default 100) |


---


## `mythic_get_file`

Get metadata and information about a specific file accessible to the authenticated Mythic session by its UUID

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `file_id` | `string` | :material-check-bold:{ title="Required" } **required** | UUID of the file to retrieve |


---


## `mythic_get_downloaded_files`

Get a list of files downloaded from agents, as permitted by the authenticated Mythic session

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `limit` | `int` | _optional_ | Maximum number of files to return (default 100) |


---


## `mythic_upload_file`

Upload a file to Mythic for later use (tasking, payload building, etc.)

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `filename` | `string` | :material-check-bold:{ title="Required" } **required** | Name of the file |
| `file_data` | `string` | :material-check-bold:{ title="Required" } **required** | Base64-encoded file content |


---


## `mythic_download_file`

Get a one-time download URL for a file stored in Mythic when file vending is enabled (default); otherwise returns Base64-encoded `file_data` in the result metadata. Use curl or wget with the returned `download_url` to fetch the file content. The URL token is single-use and expires after `FILE_TOKEN_EXPIRY` (default 5 minutes).

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `file_uuid` | `string` | :material-check-bold:{ title="Required" } **required** | UUID of the file to download |


---


## `mythic_delete_file`

Delete a file from Mythic by its UUID

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `file_id` | `string` | :material-check-bold:{ title="Required" } **required** | UUID of the file to delete |


---


## `mythic_bulk_download_files`

Get a download URL for multiple files bundled as a single ZIP archive. Use curl or wget with the returned URL to fetch the ZIP.

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `file_uuids` | `[]string` | :material-check-bold:{ title="Required" } **required** | Array of file UUIDs to download |


---


## `mythic_preview_file`

Preview a file's content (for text files, limited size)

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `file_id` | `string` | :material-check-bold:{ title="Required" } **required** | UUID of the file to preview |


---


