# Stage 27 — Remote AI Security & Access Policy Review

**Scope:** Local VLAN operation (`Blackgrape 192.168.100.47`, `Elderberry 192.168.100.77`, `Kiwiberry 192.168.100.40:8088`). Kiwiberry is **not** exposed to the public internet in this stage.

> Note: This is an internal engineering security review, not independent penetration testing or legal certification.

## 1. Existing Security Boundaries Preserved & Extended

| Surface | Boundary | Status |
|---|---|---|
| `/api/agent/v1/discovery`, `/openapi.json`, `/skill/manifest.json`, `/skill/bundle.zip`, `/storage/status` | Public read-only; zero execution, zero internal host paths, zero credentials | Verified |
| `/api/workflow/v1/projects*`, `/runs*`, `/libraries*` | Requires scoped `Authorization: Bearer <token>` (or loopback same-origin browser GUI); HTTP `401` without token, HTTP `403 INSUFFICIENT_SCOPE` on insufficient scope | Verified |
| `POST /api/agent/v1/mcp` | Requires `Authorization: Bearer <token>` with per-tool scope mapping (`discover` / `validate` / `modify` / `execute` / `artifact`); reuses `internal/workflow/mcp.go` | Verified |
| `POST /api/agent/v1/export` (`delivery: "temp"`) | Dedicated `temp_dir`, strict `temp_max_bytes` quota, HTTP `507 TEMP_STORAGE_FULL` with **zero persistent disk fallback**, automatic TTL purge, separate `scratch_dir` | Verified |
| `POST /api/agent/v1/export` (`delivery: "destination"`) | Admin-configured `named_destinations` allowlist only; unknown destination returns `400 INVALID_DESTINATION`; `..` and absolute paths return `400 UNSAFE_PATH`; never touched by temp cleanup | Verified |
| `sva-remote` client (`cmd/sva-remote`) | Reads token from `SVA_REMOTE_TOKEN` or `--token-file`; never prints credentials to stdout/stderr; atomic `.part` + `rename` writes; zip-slip protected skill extraction; never executes downloaded files | Verified |

## 2. Review of Existing Unauthenticated Project-Write & AI-Config Endpoints (Documented Risks)

During inspection of `internal/web/server.go` and `internal/web/ai_handlers.go`, the following existing endpoints rely on `checkSameOrigin(r)` (which blocks cross-site browser CSRF when `Origin`/`Referer` differs, **not** non-browser LAN HTTP clients such as `curl` that omit `Origin`/`Referer`):

1. **SQLite Project & Component Writes:**
   - `POST /api/projects/save`, `POST /api/projects/delete`
   - `POST /api/components/save`, `POST /api/components/delete`
   - `POST /api/recovery-draft`
   - **Risk:** Any host on the local VLAN that can reach `:8088` can create, overwrite, or delete SQLite Studio projects without a Bearer token.
2. **AI Provider Configuration (`internal/web/ai_handlers.go`):**
   - `POST /api/ai/config` (changes provider endpoint/model/consent settings; API key remains masked on GET and stored outside project files).
   - **Risk:** An unauthenticated LAN client could redirect `POST /api/ai/config` to a different OpenAI-compatible URL.
3. **Raster Export Resource Usage:**
   - `POST /api/export` and `POST /api/agent/v1/export` (projectId/schemaJson/svgMarkup) are bounded by `max_concurrent_exports` (`2`) and frame/size ceilings (`4096×4096`, `18000` frames), but are reachable on the LAN without a Bearer token unless gated by future `access_policy` enforcement.

### Minimum Recommended Hardening Before Any Exposure Beyond Trusted Local VLAN

1. **Enforce `access_policy` middleware on write endpoints** (`POST /api/projects/save`, `/delete`, `/api/components/save`, `/delete`, `POST /api/ai/config`, `POST /api/agent/v1/export`):
   - `localhost_only`: require loopback source IP or Bearer token.
   - `cidr_allowlist`: allow unauthenticated access only from administrator-listed LAN CIDRs (e.g. `192.168.100.0/24`), requiring Bearer auth outside those CIDRs.
   - `authenticated`: require Bearer token for all non-loopback writes.
2. **Keep `config.json` `access_policy` conservative** (`"mode": "authenticated"`) and never expose `:8088` directly to Cloudflare/public internet without explicit owner-approved authentication and TLS termination.
3. **Never embed tokens in `skills/svg-animator/` or `.sva` files.**
