# Rendering, Streaming Export & Output Storage

## Unified Remote Export (`POST /api/agent/v1/export`)

Export directly from any of four authoritative sources:
- `projectId` — saved SQLite Studio project ID (e.g. `36`).
- `workflowProjectId` + `artifactPath` — generated file inside a workflow workspace (requires Bearer token with `workflow:artifacts:read` scope).
- `schemaJson` — inline Studio v1.2.0 scene JSON.
- `svgMarkup` — inline sanitized SVG markup.

Supported formats:
- **Zero-external-dependency formats:** `svg`, `sva`, `html`, `widget-package`, `dtpack` (always available).
- **Raster / video formats:** `png` (single-frame still), `webp` (animated WebP), `apng`, `mp4` (requires optional Chrome/Edge + FFmpeg on the server; check `runtimeCapabilities` in `/api/agent/v1/discovery`).

## Three Output Delivery Modes

### 1. Direct Streaming (`delivery: "stream"`, DEFAULT)

Returns the rendered artifact bytes directly in the HTTP response body with:
- `Content-Type` and `Content-Disposition: attachment; filename="..."`
- `X-Artifact-Name`, `X-Artifact-Format`, `X-Artifact-SHA256`, `X-Artifact-Size`
- `X-Delivery-Mode: stream`

No permanent copy is retained on the server; internal scratch files are deleted
immediately on completion, error, or client disconnect.

### 2. Optional Temporary Download (`delivery: "temp"`)

When enabled by the administrator (`output_storage.temp_dir`, ideally Linux `tmpfs`):
- Stores the artifact inside the bounded temporary directory with a configurable
  capacity ceiling (`temp_max_bytes`) and per-artifact TTL (`temp_ttl_seconds`).
- Returns JSON metadata (`artifactName`, `format`, `sizeBytes`, `sha256`,
  `delivery: "temp"`, `downloadUrl: "/api/agent/v1/temp/<id>"`, `expiresAt`).
- **Strict safety guarantee:** If temporary storage is full, the server returns
  `HTTP 507 Insufficient Storage` (`TEMP_STORAGE_FULL`) and **never silently
  falls back to persistent disk**. Scratch storage (`scratch_dir`) is kept
  separate from temporary artifact storage.

### 3. Optional Named Server Destination (`delivery: "destination"`)

When the administrator configures named directories (`output_storage.named_destinations`):
- Requires a Bearer token with `workflow:artifacts:read` scope (or direct loopback Studio GUI).
- Supply `destination: "<name>"` and `relativePath: "sub/file.svg"` whose file extension matches the requested `format` (e.g. `.svg` for `svg`, `.png` for `png`; mismatches return `HTTP 400 INVALID_DESTINATION_EXTENSION`).
- Unknown destination names return `HTTP 400` (`INVALID_DESTINATION`).
- Absolute paths and `..` traversal attempts return `HTTP 400` (`UNSAFE_PATH`).
- Temporary artifact cleanup **never** touches named destinations or SQLite projects.
