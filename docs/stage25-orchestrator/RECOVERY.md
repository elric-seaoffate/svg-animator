# Stage 25 — Recovery & Handoff Guide

## Verified Git State
- **Production / Stable `main`:** `2d90d5b` (Stage 24 merged via `--no-ff`, Windows CI Run `49315520096` `success`).
- **Active Stage 25 Integration Branch:** `stage25-release-readiness` (synchronised across `origin`, `gitea`, `github` over strict TLS).
- **Kiwiberry Production (`192.168.100.40:8088`):** Untouched.
- **v1.3.0 Baseline (`release/v1.3.0/`):** Preserved untouched (8/8 `SHA256SUMS.txt` OK).
- **v1.4.0-rc1 Package (`release/v1.4.0-rc1/`):** Local RC1 directory ignored by Git (matching `release/v1.3.0/`), 13/13 `SHA256SUMS.txt` verified.

## Next Authorised Action (Requires Explicit Owner Approval)
1. Owner reviews the Stage 25 consolidated acceptance report and optional interactive Windows installer wizard visuals.
2. Upon explicit owner approval:
   - Merge `stage25-release-readiness` into `main` via `--no-ff`.
   - Re-verify post-merge Go, WASM, Node, DT, and Windows GitHub Actions CI.
   - Tag `v1.4.0` (only when explicitly authorised by owner).
