# Files

Upload, download, preview, and bulk-export files.

> Tool descriptions mirror Mythic MCP Server metadata. Call MCP `tools/list` for the live JSON Schema if exact schema validation is needed. See [SKILL.md](../../SKILL.md) for operating rules.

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
| `file_id` | `string` | **required** | UUID of the file to retrieve |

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
| `filename` | `string` | **required** | Name of the file |
| `file_data` | `string` | **required** | Base64-encoded file content |

---

## `mythic_download_file`

Download a file stored in Mythic. When file vending is enabled (`FILE_VENDING_ENABLED=true`, default), returns a one-time `download_url` (single-use, default expiry 5 minutes) along with `filename`, `size`, `content_type`, `expires_in_seconds`, and `file_id` in `structuredContent`; fetch it with curl or wget. When file vending is disabled/unavailable, falls back to Base64 `file_data` (with `file_uuid` and `size`) in `structuredContent`.

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `file_uuid` | `string` | **required** | UUID of the file to download |

---

## `mythic_delete_file`

Delete a file from Mythic by its UUID

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `file_id` | `string` | **required** | UUID of the file to delete |

---

## `mythic_bulk_download_files`

Get a download URL for multiple files bundled as a single ZIP archive. Use curl or wget with the returned URL to fetch the ZIP. Returns `zip_url` and `file_count` in `structuredContent`; this uses Mythic's bulk download endpoint rather than file vending.

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `file_uuids` | `[]string` | **required** | Array of file UUIDs to download |

---

## `mythic_preview_file`

Preview a file's content (for text files, limited size)

### Parameters

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `file_id` | `string` | **required** | UUID of the file to preview |

---
