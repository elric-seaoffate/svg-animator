# Stage 25 — Comprehensive Internal Security Audit

**Disclaimer:** This document records internal engineering security review, hardening, static analysis, and automated Go fuzzing. It is **not** an independent third-party penetration test or formal compliance certification.

## Threat Surface Reviewed (Stages 21–25)
1. **Stage 21 AI Providers, Credentials & Consent:**
   - Default disabled (`enabled: false`, `providerType: "disabled"`), `allowContextSharing: false`, `remoteConsentGranted: false`.
   - Windows uses native Credential Manager (`windows_credential_manager`); insecure plaintext fallback disabled since Stage 21-M3.
   - AI plans are strictly schema-validated Go structs; arbitrary OS command execution or file access is impossible through AI schemas.
2. **Stage 22–24 Workflow REST/MCP APIs & Token Auth:**
   - Constant-time SHA-256 token verification; raw secrets never returned after creation or written to logs.
   - **Stage 25 Additions (`62e47a5`):** Token TTL (`ttlSeconds`, capped at 365 days, `TOKEN_EXPIRED` enforcement), atomic rotation (`POST /api/workflow/v1/tokens/rotate` with `RotatedFrom` lineage), revocation (`DELETE /api/workflow/v1/tokens/{id}`), and per-client sliding-window API rate limiter (`HTTP 429` + `Retry-After`).
   - Request body ceilings (`http.MaxBytesReader`) enforced across workflow and export endpoints.
3. **Workspace Isolation & Path Traversal:**
   - **Stage 25 Hardening (`62e47a5`):** `ResolveSandboxedSubpath` rejects NUL bytes, absolute/UNC paths, `..` traversal, and intermediate symlink escapes via `filepath.EvalSymlinks` ancestor walk.
   - Verified with `FuzzResolveSandboxedSubpath` (**20,153 executions**, 0 escapes).
4. **Untrusted Component Definitions & Malicious SVG Inputs:**
   - **Stage 25 Hardening (`62e47a5`):** `ValidateUntrustedComponentDef` enforces size/cardinality caps (2 MB, 200 objects, 64 params, 32 nested children, 65 KB path `d`) and blocks `<script`, `javascript:`, `vbscript:`, `data:text/html`, `<foreignObject`, and inline `on*=` event handlers on both `PublishComponent` and `ImportComponent`.
   - Verified with `FuzzMasterScriptParseAndValidate` (**24,354 executions**, 0 panics) and `FuzzDTSafeSVGValidator` (**22,280 executions**, 0 panics).
5. **Digital Twin Interoperability & Windows Installer:**
   - All 19 AI-generated SVGs + `.dtpack` passed DT `0.5.0-rc1` strict `safeSvgCompatible=true` validation.
   - Stage 20 Windows installer preserves explicit third-party consent, non-bundling of FFmpeg/Chrome, and `THIRD_PARTY_NOTICES.md`.

## Findings Summary
- **Critical:** 0 open
- **High:** 0 open
- **Medium:** 0 open (`DEF-S25-001` fixed at `581a48f`)
- **Low / Informational:** `NOTE-S25-005` (cosmetic input styling in dark modal); non-interactive SSH Windows Credential Manager session limitation documented honestly.
