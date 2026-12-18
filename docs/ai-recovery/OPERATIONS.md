# SVG Animator Studio — Verified Operations & Engineering Workflows

Operational index separating **read-only diagnostics** from **mutating build/deployment procedures**.

> **Approval Boundary:** Documenting a deployment, merge, or rollback command here does **NOT** authorise executing it against Kiwiberry, `main`, or public releases. Always obtain explicit owner approval before production changes.

## Quick Procedure Router

- **Local builds, cross-compilation, Go/race/WASM/Node/skill/recovery tests:** [procedures/build-and-test.md](./procedures/build-and-test.md)
- **Read-only SQLite schema inspection, safe backups & recovery:** [procedures/sqlite-backup-and-inspect.md](./procedures/sqlite-backup-and-inspect.md)
- **Remote Agent Skill tests, Elderberry black-box verification & Kiwiberry rollout/rollback:** [procedures/remote-ai-and-kiwiberry-rollout.md](./procedures/remote-ai-and-kiwiberry-rollout.md)
- **Sub-index:** [procedures/INDEX.md](./procedures/INDEX.md)

## Standard Git Checkpoint & Branching Policy (Tested)

- **Read-only state check:**
  ```bash
  git branch -vv && git status --short && git log -5 --oneline
  ```
- **Branching:** Develop each stage on a dedicated branch (e.g., `stage26-native-scripting`, `stage27-remote-ai-integration`, `stage28-ai-recovery-kb`); never force-push, never use `git reset --hard`, never use `GIT_SSL_NO_VERIFY`.
- **Remotes (strict TLS):** Push verified checkpoints to `origin`, `gitea` (`https://blackgrape.seaoffate.net/nigel/svg-animator.git`), and `github` (`https://github.com/elric-seaoffate/svg-animator.git`).
- **Merging to `main` (Requires Explicit Owner Approval):** Always use `git merge --no-ff <branch>` followed by full Go, `-race`, WASM, Node (`122/122`), and Windows CI verification.
- **Process lifecycle hygiene:** Never run broad `pkill chrome` / `killall chrome`; verify zero leftover `svg-animator` or owned browser processes after local/Hazelnut tests.
- **Read-only service configuration check (Stage 30.5+):** Run `svg-animator -mode server -config /path/to/config.json -print-config` (or with `SVG_ANIMATOR_CONFIG` set) to inspect effective non-secret config, resolved DB/token paths, and validate `access_policy` before starting or upgrading a service.
- **Kiwiberry live service (Stage 31C deployed `v1.4.0-main`, `29b8778`):** Runs under `nigel` via `nohup /home/nigel/svg-animator -mode server -config /home/nigel/config.json -serve :8088 </dev/null > /home/nigel/svg-animator.log 2>&1 &` (CWD `/home/nigel`, `cidr_allowlist` `192.168.100.0/24`, pre-upgrade backup `/home/nigel/backups/pre-stage31c-20261218T221052Z/`).
