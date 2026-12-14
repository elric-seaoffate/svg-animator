# Stage 25 — Recovery & Release-Publication Handoff

## Verified Final State on `main`
- **Stage 25 `--no-ff` Merge Commit:** `db91d11` (`stage25-release-readiness` `2ad9d81` merged into `2d90d5b`).
- **`v1.4.0-rc2` Exact Build Commit:** `c1ff1d8` (embedded in all `v1.4.0-rc2` Windows & Linux binaries; verified via CI Runs `49328243412` and `49328301371` — both `success`).
- **Remotes Synchronised (Strict TLS):** `origin`, `gitea`, `github` all synchronised on `main`.
- **Preserved Environments & Artifacts:** Kiwiberry production (`192.168.100.40:8088`), Digital Twin production/remotes, and `release/v1.3.0/` (`8/8` OK) remain completely untouched.
- **Human-Viewable Review Bundle:** `demo/stage25-scifi-netmon-review/` (open `review-gallery.html` or `web/index.html` via `python3 -m http.server 8090`).

## Remaining Owner Actions Before Final `v1.4.0` Tag Publication
1. Optionally inspect `demo/stage25-scifi-netmon-review/review-gallery.html` and live interactive website `demo/stage25-scifi-netmon-review/web/index.html`.
2. Optionally perform an interactive Windows desktop logon check of Windows Credential Manager CRUD on Hazelnut (marked unverified in non-interactive SSH; plaintext fallback confirmed disabled).
3. Explicitly authorise publishing final `v1.4.0` tag and release assets.
