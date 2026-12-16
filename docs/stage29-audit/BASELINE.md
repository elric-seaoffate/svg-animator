# Stage 29 — Baseline Inventory & Environment Snapshot

- **Date (UTC):** `2026-12-16`
- **Branch:** `stage29-engineering-audit` (branched from `stage28-ai-recovery-kb` `a846f98`)
- **Lineage Verified:** `main` (`70aad1b`) → `stage26-native-scripting` (`887eabb`) → `stage27-remote-ai-integration` (`c01b3ff`) → `stage28-ai-recovery-kb` (`a846f98`) → `stage29-engineering-audit`
- **Existing Release Tags:** `V1.1`, `v1.0.0`, `v1.1.0`, `v1.1.1`, `v1.2.0`, `v1.2.1`
- **Working Tree:** Clean prior to Stage 29 edits
- **Go / Static / Fuzz Toolchain:**
  - Go `1.26.0` (`/usr/local/go/bin/go`), Node.js (`/usr/bin/node`), `golangci-lint` (`/root/go/bin/golangci-lint`)
  - Direct Go dependencies (`go.mod`): `modernc.org/sqlite v1.61.0`, `github.com/chromedp/chromedp v0.21.0`, `github.com/chromedp/cdproto v0.157.8`, `gopkg.in/yaml.v3 v3.0.1`, `golang.org/x/sys v0.49.0`
  - Existing Go Fuzz Targets (`internal/workflow/stage25_security_fuzz_test.go`): `FuzzResolveSandboxedSubpath`, `FuzzMasterScriptParseAndValidate`, `FuzzDTSafeSVGValidator`
  - Existing Validators: `internal/recoverycheck/validator_test.go` (7 tests, PASS), `skills/skill_test.go` (3 tests, PASS), `internal/web/server_test.go` (`TestPhase1ArchitecturalInvariants`, PASS), `scripts/regression-harness.js` (122 scenarios)
- **Live Hosts Snapshot:**
  - Kiwiberry (`192.168.100.40:8088`): `v1.4.0-rc2` (`70aad1b`, PID `1589027`) — strictly read-only / untouched during Stage 29
  - Hazelnut (`svg@192.168.111.20`): SSH reachable (`HAZELNUT_SSH_OK`) for non-disruptive Windows 11 `sva-remote.exe` runtime verification
  - Elderberry (`192.168.100.77`): No authorised SSH key from Blackgrape (remains `BLOCKED` for direct host execution)
