# ADR-005: Embedded Portable Agent Skill, HTTP MCP & Streaming-First Export

- **Status:** Accepted (Permanent)
- **Context:** An independent Antigrav agent on Elderberry previously had to reverse-engineer Kiwiberry's frontend `js/*.js` to discover endpoints and still could not render or export artifacts cleanly.
- **Decision:**
  1. Embed `skills/svg-animator/` directly inside the compiled Go binary (`skills/embed.go`) and expose machine-readable `/api/agent/v1/discovery`, `/openapi.json`, and deterministic `/skill/bundle.zip`.
  2. Reuse `internal/workflow/mcp.go` directly over authenticated HTTP (`POST /api/agent/v1/mcp`) rather than inventing a competing protocol.
  3. Default `POST /api/agent/v1/export` to direct HTTP streaming (`delivery: "stream"`), with strictly bounded optional `temp` (`507` on full, zero disk fallback) and admin-approved `destination` allowlists.
  4. Keep `docs/ai-recovery/` strictly internal and excluded from public skill bundles.
- **Consequences:** External AIs always receive instructions matching the exact running server version; Kiwiberry disk usage stays bounded; internal infrastructure records are never leaked publicly.
