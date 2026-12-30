# SVG Animator Studio — Master Project Context Snapshot (2026-12-30, Stage 36A.1)

- **Repository:** `/root/projects/svg-animator` (`elric-seaoffate/svg-animator`, mirrored on Gitea `blackgrape.seaoffate.net/nigel/svg-animator`)
- **Public GA Release:** `v1.4.1` (`2d95af9` on `main` `c80dee4`; GitHub `id=503519615` immutable, Gitea `id=16`, 17 verified assets incl. 2 BookStack PDFs) — **UNTOUCHED**
- **Preserved Stage 36A Baseline:** `stage36a-maintainability-audit` @ `6f444f3045600f2ae01a1b216970eaf1b912c585` — **UNTOUCHED**
- **Active Maintenance Candidate:** `stage36a1-security-assurance` (Checkpoints 1–3: `3a846f0`, `381baf3`, `e406aad`; ready for owner review of `--no-ff` merge to `main` and `v1.4.2` maintenance release)
- **Live Deployments (Untouched):**
  - Kiwiberry (`192.168.100.40:8088`): `v1.4.0-rc3` (`167c42f`), `PID 2352304`, 18 projects preserved
  - Hazelnut (`192.168.111.20`, `C:\SVGAnimator\`): `v1.4.0-rc3` (`167c42f`), `PID 324`, 4 projects preserved
- **Stage 36A.1 Assurance Summary:** Remediated `3` CRITICAL (`ADV-A-01..03`), `26` HIGH, and `22` MEDIUM/LOW findings uncovered during adversarial review of Stage 36A. Verified via `21/21` Go `-count=1` & `-race`, 3-OS `go vet`, `shellcheck`, `verify-architecture.sh` (`ARCH-01..10`), `139/139` Node/WASM scenarios, real Chrome `155.0.8059.84` CDP adversarial suite (`xssMarker: 0`, `wxErrVisible: false`), and isolated physical Windows 11 Pro stripped-`PATH` verification (`10/10` `-smoke-test`, bit-for-bit Agent Skill ZIP parity `59c7c99c...`).
- **Next Recommended Stage (Awaiting Owner Approval):** Merge `stage36a1-security-assurance` into `main` (`--no-ff`), confirm green GitHub Actions multi-OS CI, publish `v1.4.2` (draft-first), then proceed to **Stage 36B** structural decomposition prioritizing security-bearing modules (`DEBT-05`, `DEBT-04`, `DEBT-06`, `DEBT-07`, `DEBT-02`) while keeping all 14 `DEBT-01..DEBT-14` items tracked.
