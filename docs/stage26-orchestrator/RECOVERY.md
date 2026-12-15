# Stage 26 — Context Recovery & Resume Guide

- **Current Branch:** `stage26-native-scripting` (from `main` `70aad1b`)
- **Verified Code & Binary Commit:** `4974b6c` (plus Stage 26 documentation commit immediately following)
- **Synchronised Remotes:** `origin`, `gitea` (`https://blackgrape.seaoffate.net/nigel/svg-animator.git`), `github` (`https://github.com/elric-seaoffate/svg-animator.git`) — strict TLS
- **Preserved Environments:**
  - Kiwiberry production (`192.168.100.40:8088`): untouched at `main` `70aad1b` (`v1.4.0-rc2` + Ollama on Quince)
  - Hazelnut (`192.168.111.20`): clean (`C:\Users\svg\s26-test` removed, `LEFTOVER=0`)
  - Release artifacts: `release/v1.3.0/` and `release/v1.4.0-rc2/` untouched; no release tag created.
- **Next Authorized Action Upon Owner Approval:**
  1. Merge `stage26-native-scripting` into `main` via `git merge --no-ff`.
  2. Re-run Go/WASM/Node regression checks and Windows CI on merged `main`.
  3. Push merged `main` to `origin`, `gitea`, and `github`.
