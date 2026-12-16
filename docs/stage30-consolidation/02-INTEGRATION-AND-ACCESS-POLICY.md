# Stage 30 — Jobs 2 & 3: Cumulative Integration Review & Access-Policy LAN Compatibility Report

## 1. Confirmed Cross-Stage Defects Fixed (`INT-001`–`INT-009`)

| ID | Severity | Source | Impact | Fix | Regression Test |
|---|---|---|---|---|---|
| **INT-001** | Critical | `internal/web/server.go`, `access_policy.go` | Unset `access_policy.mode` defaults to `"authenticated"`, which would block LAN Studio browser editing (`GET/POST /api/projects*`, `/api/components*`, `/api/export*`) on Kiwiberry without an explicit `cidr_allowlist` config; `NewAccessPolicyHandlerForTest` masked this by not normalizing empty mode | Added shared `normalizeAccessPolicy()` across `StartServerWithConfig`, discovery, and `NewAccessPolicyHandlerForTest`; added explicit startup advisory banner when binding non-loopback in `"authenticated"` mode | `TestStage30_AccessPolicyLANAndProxyCompatibilityMatrix` |
| **INT-002** | High | `internal/web/access_policy.go` | Prefix match on `/api/export` downgraded `/api/export/projects/save` and `/api/export/projects/delete` to `ScopeArtifact`, letting a read-only artifact token modify/delete SQLite projects under `authenticated` mode | Added explicit `requiredScopeForRoute()` mapping `/api/export/projects*` → `ScopeDiscover`/`ScopeModify` and `/api/export/cancel` → `ScopeExecute` | `TestStage30_AccessPolicyLANAndProxyCompatibilityMatrix` |
| **INT-003** | High | `internal/web/agent_api.go`, `internal/workflow/mcp.go`, `security_validate.go` | `POST /api/agent/v1/export` (`format: "raw"`) and MCP tool `workflow_read_artifact` did not block `workflow.db`, `workflow.db-wal`, `workflow.db-shm` | Added shared `appwf.IsProtectedWorkflowDBPath()` enforced in `agent_api.go`, `mcp.go` (`workflow_read_artifact` & `resources/read`), and `workflow_handlers.go` | `TestStage30_IntegrationSecurityFixes_INT003_INT004_INT007` |
| **INT-004** | High | `internal/web/agent_api.go` | Workflow `assets/*.svg` raw pass-through bypassed `sanitizeSVGMarkup` & `dtSafe` validation; streamed/temp SVG responses lacked `nosniff`/`sandbox` headers | Routed workflow `.svg` artifacts through `compileSVGIfNeeded()`; set `X-Content-Type-Options: nosniff` on all stream/temp responses and `Content-Security-Policy: sandbox` on SVG/HTML | `TestStage30_IntegrationSecurityFixes_INT003_INT004_INT007` |
| **INT-005** | Medium | `internal/web/workflow_handlers.go` | Async execute/rerun/resume goroutines used `context.Background()`, so `/runs/{id}/cancel` did not interrupt running FFmpeg subprocesses or release `lockCanonicalDir` promptly | Wired `context.WithCancel(context.Background())` onto `workflowRunTrack.cancelCtx` and invoked `cancelCtx()` on `/cancel` | Verified under `-race` across workflow handler suites |
| **INT-006** | Medium | `internal/web/agent_api.go`, `access_policy.go`, `skills/svg-animator/references/api.md` | Discovery `capabilityMatrix` advertised auth-gated routes as public under `authenticated` mode; `runtimeCapabilities.{mp4,webp,apng}` ignored encoder capability flags; `/api/system/notices` & `/api/agent/v1/storage/status` lacked public discovery whitelist; skill docs listed `/history` as `workflow:discover` instead of `workflow:artifact` | Computed `capabilityMatrix` dynamically from active `policyMode`, wired encoder capability flags, whitelisted `/api/system/notices` & `/api/agent/v1/storage/status`, and aligned `skills/svg-animator/references/api.md` | `TestStage30_AccessPolicyLANAndProxyCompatibilityMatrix`, `TestStage27DiscoveryOpenAPIAndSkillParityGate` |
| **INT-007** | Low | `internal/web/agent_api.go` | Malformed JSON bodies on `POST /api/agent/v1/mcp` returned `400` before invoking `rateLimiter` | Enforced `wfState.rateLimiter.enforceHTTP(w, r)` on body read & JSON parse errors | `TestStage30_IntegrationSecurityFixes_INT003_INT004_INT007` |
| **INT-008** | Low | `internal/workflow/slideshow.go` | `-protocol_whitelist file` was passed once before input 0 instead of before each `-i` input (including audio) | Prepended `"-protocol_whitelist", "file"` immediately before every `-i` argument in clip render and final assembly | `TestStage29Security_SEC002_SlideshowFilterInjectionBlocked` + Hazelnut MP4 E2E |
| **INT-009** | Critical | `internal/web/access_policy.go` | Under `cidr_allowlist`, a reverse proxy residing inside an allowed CIDR forwarding `X-Forwarded-For` / `X-Real-IP` / `Forwarded` could make arbitrary internet clients appear trusted; unauthenticated LAN clients could also overwrite `/api/ai/config` | Rejected `hasProxyForwardingHeaders(r)` from inheriting unauthenticated `cidr_allowlist` trust (`403 ACCESS_POLICY_DENIED` unless valid scoped Bearer token supplied); permitted authenticated Bearer clients outside CIDR; restricted `POST /api/ai/config` in `cidr_allowlist` to Bearer `workflow:modify` (or loopback) unless `allow_lan_ai_config: true` is explicitly set | `TestStage30_AccessPolicyLANAndProxyCompatibilityMatrix` |

## 2. Recommended Kiwiberry Trusted-LAN `config.json` Example

```json
{
  "host": "0.0.0.0",
  "port": 8088,
  "data_dir": ".",
  "access_policy": {
    "mode": "cidr_allowlist",
    "allowed_cidrs": ["192.168.100.0/24"],
    "allow_lan_ai_config": false
  },
  "output_storage": {
    "temp_dir": "/run/user/1000/svg-animator-temp",
    "temp_max_bytes": 268435456,
    "temp_ttl_seconds": 900,
    "scratch_dir": "/tmp/svg-animator-scratch",
    "max_concurrent_exports": 2
  }
}
```

### Effects of This Configuration
- **Direct loopback (`127.0.0.1`):** Full Studio GUI, AI config, and local token management (`-workflow-token-create` / loopback UI).
- **Direct trusted LAN clients (`192.168.100.0/24` without proxy forwarding headers):** Full Studio browser editing (`GET /`, projects CRUD, components CRUD, recovery drafts, media export, AI Assistant `GET /api/ai/config` & `POST /api/ai/propose`).
- **Privileged controls remain protected on LAN:** `/api/workflow/v1/tokens*` (`403`), `POST /api/ai/config` (`401` unless Bearer `workflow:modify` or `allow_lan_ai_config: true`), `/api/workflow/v1/*` (`401` without Bearer), `/api/agent/v1/mcp` (`401` without Bearer), and `delivery: "destination"` (`401` without Bearer `workflow:artifact`).
- **Proxied requests (`X-Forwarded-For`, `X-Real-IP`, `Forwarded`) and outside-CIDR IPs:** Cannot inherit LAN trust (`403 ACCESS_POLICY_DENIED` without Bearer token; authenticated Bearer clients with required scopes are explicitly verified).
