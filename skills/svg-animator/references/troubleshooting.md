# Troubleshooting & Verification

## 1. Compatibility Check for Older Studio Servers (`1.4.0-rc2` Pre-Stage 27)

If `GET /api/agent/v1/discovery` returns `HTTP 404`:
- You are talking to a pre-Stage 27 server (such as `1.4.0-rc2` commit `70aad1b`).
- Available read-only discovery endpoints on that server:
  - `GET /api/system/health`
  - `GET /api/system/diagnostics`
  - `GET /api/workflow/v1/capabilities`
  - `GET /api/workflow/v1/skills`
  - `GET /api/workflow/v1/schemas`
- Available SQLite project endpoints: `GET /api/projects`, `GET /api/projects/get?id=<N>`, `POST /api/projects/save`, `GET /api/projects/export-sva?id=<N>`.
- Note: On pre-Stage 27 servers, `GET /api/export/widget-package?id=<N>` did not compile server-side SVG automatically and `POST /api/agent/v1/export` / `POST /api/agent/v1/mcp` require upgrading the server to Stage 27+.

## 2. Common HTTP Status Codes

| Status | Code / Cause | Resolution |
|---|---|---|
| `401 Unauthorized` | Missing or invalid Bearer token on `/api/workflow/v1/*` or `/api/agent/v1/mcp` | Supply `Authorization: Bearer <token>` provisioned via `-workflow-token-create` |
| `403 Forbidden` | `INSUFFICIENT_SCOPE` or cross-origin write blocked | Mint a token with the required scope (`workflow:discover`, `workflow:validate`, `workflow:modify`, `workflow:execute`, `workflow:artifacts:read`, `workflow:restore`) |
| `400 Bad Request` | `INVALID_DESTINATION`, `UNSAFE_PATH`, or invalid JSON | Check configured destination names at `GET /api/agent/v1/storage/status` and use clean relative paths |
| `422 Unprocessable Entity` | Schema validation failure or missing optional FFmpeg/Chrome | Inspect structured `validation.errors` or `runtimeCapabilities` |
| `429 Too Many Requests` | Rate limit or concurrent export ceiling reached | Retry with backoff |
| `507 Insufficient Storage` | `TEMP_STORAGE_FULL` — temp artifact area reached `temp_max_bytes` | Use `delivery: "stream"` or wait for TTL cleanup |

## 3. Verifying Downloaded Outputs

Always verify before accepting a generated artifact:
1. Check HTTP status `200` and compare local file SHA-256 against `X-Artifact-SHA256` (or `sva-remote verify <file> --sha256 <hex>`).
2. For SVG outputs: verify valid XML (`<svg ... viewBox="...">...</svg>`), expected dimensions, expected text labels, expected fill/stroke hex colours, and `<style>` / `@keyframes` animation rules.
3. For raster/video outputs (`png`, `webp`, `apng`, `mp4`): inspect non-zero file size, magic header bytes (PNG `\x89PNG`, MP4 `ftyp`, WebP `RIFF...WEBP`), and visually inspect rendered PNG previews.
