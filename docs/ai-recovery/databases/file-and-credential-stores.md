# File, Credential, Library & Temporary Output Stores

## 1. Configuration & Credential Stores (Strictly Outside Project Files)

| Store | Location | Permissions | Owner | Contents & Rules |
|---|---|---|---|---|
| `config.json` | `<ConfigDir>/config.json` or legacy server CWD | `0644` | `cmd/svg-animator/main.go` | `host`, `port`, `data_dir`, optional `browser_path`, `ffmpeg_path`, `app_window`, `output_storage`, `access_policy` |
| `ai_config.json` | `<ConfigDir>/ai_config.json` | `0600` | `internal/ai/config.go` | `enabled`, `providerType`, `endpointUrl`, `model`, `remoteConsentGranted`, `allowContextSharing`, `timeoutSeconds` (**NEVER stores API keys**) |
| AI API Keystore | Windows Credential Manager (`advapi32.dll` `CredWriteW`/`CredReadW`/`CredDeleteW`) or Linux `libsecret` (`secret-tool`) / `0600` per-user file | OS-protected / `0600` | `internal/ai/keystore_windows.go`, `keystore_unix.go` | Provider API keys; plaintext fallback disabled on Windows; never written to `.sva`, SQLite, or API responses |
| `workflow_tokens.json` | `<ConfigDir>/workflow_tokens.json` | `0600` | `internal/workflow/auth.go` | Scoped Bearer token metadata (`tokenId`, `label`, **`sha256` digest only**, `scopes`, `expiresAt`, `revokedAt`). Plaintext `svawf_...` returned ONCE at creation |

## 2. Workflow Filesystem Artifacts & Shared Libraries

- **Workspace Layout (`internal/workflow/workspace.go`):**
  - `master.yaml` (or `master.json`), `scripts/`, `theme/`, `assets/`, `components/`, `outputs/`, `history/`, `workflow.db`.
  - `outputs/output-manifest.json` — current active output index with SHA-256 hashes.
  - `history/run-<id>.log` & `outputs/last-run.log` — human-readable execution logs persisted on both success and failure (Stage 26).
- **Shared Versioned Libraries (`internal/workflow/library.go`):**
  - Root: `<DataDir>/workflows/_libraries/<libraryId>/`.
  - Stores `library.json` index + immutable versioned component/theme JSON files with `contentHash`, `fileSha256`, `sourceProject`, and `compatibleWithPrevious` upgrade checks.

## 3. Remote Export Storage Tiers (`internal/web/output_storage.go`)

| Tier | Config Key (`config.json`) | Lifetime / Retention | Safety Guarantees |
|---|---|---|---|
| **Streamed (Default)** | N/A | Zero server retention | Bytes streamed over HTTP with `X-Artifact-SHA256`; internal scratch deleted immediately via `defer os.RemoveAll` |
| **Temporary Artifacts** | `output_storage.temp_dir` (recommended: Linux `tmpfs`), `temp_max_bytes` (default 256 MiB), `temp_ttl_seconds` (default 900s) | Bounded TTL + 60s purge sweep | Strict quota accounting; returns HTTP `507 TEMP_STORAGE_FULL` with **NO silent fallback to persistent disk**; returns HTTP `410 Gone` after expiry |
| **Private Tool Scratch** | `output_storage.scratch_dir` | Single export request | Physically separated from `temp_dir` so FFmpeg/Chromium scratch cannot bypass temp artifact quota |
| **Named Destinations** | `output_storage.named_destinations` (`map[string]string`) | Persistent (explicit choice) | Sandboxed relative paths only (`ResolveSandboxedSubpath`); rejects unknown keys (`400 INVALID_DESTINATION`) and traversal (`400 UNSAFE_PATH`); never purged by temp cleanup |

## 4. Portable Exchange Archives

- **`.sva` (`pkg/engine/sva`):** ZIP (`application/vnd.svg-animator.project+zip`), format `1.0.0`, containing `manifest.json`, `scene.json`, and embedded assets with size/zip-bomb limits (`limits.go`).
- **`.dtpack` (`internal/workflow/dtpack_export.go`):** Deterministic ZIP (`application/vnd.dt-pack+zip`) for Digital Twin `0.5.0-rc1` containing sanitized DT-safe SVG and SHA-256 manifest.
