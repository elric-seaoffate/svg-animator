# Stage 25 — Status & Acceptance Summary

**Programme:** Stage 25 — Integrated Reliability, Security Hardening, Windows Acceptance, Release Readiness & AI-Generated Website Widget Library  
**Branch:** `stage25-release-readiness` (branched from verified merged `main` at `2d90d5b`)  
**Release Candidate:** `v1.4.0-rc1` (in `release/v1.4.0-rc1/`, 13/13 `SHA256SUMS.txt` verified; `release/v1.3.0/` preserved 8/8 OK)  
**Status:** **READY FOR OWNER MERGE & RELEASE APPROVAL** (stopped at merge boundary — not merged to `main`, no release tag published)

## Completed Workstreams
| Workstream | Scope | Commit | Verification Status |
|---|---|---|---|
| **Stage 24 Merge** | Non-fast-forward merge of `stage24-resilient-orchestration` (`67e99a2`) into `main` (`32267a2`) | `2d90d5b` | **PASS** — Go/race/vet/WASM/120 Node/DT `0.5.0-rc1`/Win CI `49315520096` + BookStack 551/576/589 |
| **WS-1 Security Hardening** | Token TTL/rotation/revocation, sliding-window rate limiter (`429`), untrusted component XSS/size defense, symlink/NUL hardening, 3 Go fuzzers | `62e47a5` | **PASS** — `66,787` fuzz execs, 0 panics/escapes, 0 Critical/High open |
| **WS-2 Scale & Endurance** | 520 scene objects, 104 nested instances (208 groups), 10 library revisions, 20 transitive imports, 5 crash/recover/resume cycles, 16 concurrent readers under `-race` + `DEF-S25-001` fix | `581a48f` | **PASS** — Peak heap `3.35 MB`, 0 races, 45 checkpoints skipped cleanly |
| **WS-3A Integration Kit & Visual Fix** | `DEF-S25-002` canonical layer stacking fix, direct on-canvas Bézier handles, `WidgetContractMetadata`, 7-file `docs/ai-widget-integration/` kit, 121/121 Node regressions | `fa4c3f0` | **PASS** — Verified in unit tests, 121/121 Node harness, and Chrome PNG (`s25-standalone-ops-fixed.png`) |
| **WS-3B Blind AI Website & 3 Refinements** | Isolated external AI authored `examples/stage25-ai-scifi-netmon-webgui/` (16 YAML scripts, 5 SVG icons, 6 components, 126 tasks, 21 outputs, accessible web GUI) + Revisions A/B/C + DT `0.5.0-rc1` (19/19 SVGs + `.dtpack`) + 9 Chrome PNGs | `d1bdfb0` | **PASS** — Exact SHA-256 selective regeneration proofs + Windows CI `49321245814` `success` |
| **WS-4/5 Hazelnut Win11 RC1 & Release Package** | `v1.3.0 -> v1.4.0-rc1` in-place upgrade, data-preserving uninstall, fresh install, MP4/WebP/APNG `ffprobe` decode, live Chrome Studio GUI + Website DOM E2E (`11` PNGs inspected), mobile CSS polish, Linux+Win `v1.4.0-rc1` packages, BookStack | HEAD | **PASS** — All mandatory gates verified; awaiting owner merge approval |
