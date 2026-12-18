# Verified Build, Cross-Compile & Test Procedures

All commands below were executed and verified on Blackgrape (Debian Linux, Go `1.26.0`, Node.js).

## 1. Read-Only Test & Validation Gates

```bash
# Full Go unit test suite (including embedded skills & recovery KB validator)
go test -count=1 ./internal/... ./pkg/engine/... ./skills/...

# Race detector on concurrent packages
go test -race ./pkg/engine/... ./internal/workflow/... ./internal/web/... ./internal/ai/... ./skills/...

# Linux & Windows static analysis
go vet ./...
GOOS=windows GOARCH=amd64 go vet ./cmd/svg-animator/... ./cmd/sva-remote/... ./internal/... ./pkg/engine/... ./skills/...

# Stage 27 External AI Skill Parity & Stage 28 Recovery KB Validators
go test -v ./skills/... ./internal/recoverycheck/... ./internal/web -run "TestStage27"

# Browser/WASM + JS adapter regression harness (122 scenarios)
node scripts/regression-harness.js
```

## 2. Targeted Test Suites by Change Area

| Modified Area | Required Tests |
|---|---|
| `pkg/engine/scene/svg_compile.go`, `lite_effect.go`, `pkg/engine/timeline/`, `internal/generator/`, `internal/rasterizer/` | `go test ./pkg/engine/scene/... ./pkg/engine/timeline/... ./internal/generator/... ./internal/rasterizer/...`, `node scripts/regression-harness.js`, `cmd/anim-test-lab` (if changing animation algorithms), **plus real PNG raster visual inspection** |
| `internal/db/`, `internal/workflow/store.go`, `pkg/engine/sva/` | `go test -race ./internal/db/... ./internal/workflow/... ./pkg/engine/sva/...` + update `docs/ai-recovery/DATABASES.md` |
| `pkg/engine/workflow/`, `internal/workflow/slideshow.go` | `go test -v ./pkg/engine/workflow/... ./internal/workflow/...` + portable recipe test on Linux & Hazelnut Win11 |
| `internal/web/agent_api.go`, `output_storage.go`, `skills/` | `go test -v ./skills/... ./internal/web -run TestStage27` + `go test -v ./internal/recoverycheck/...` |

## 3. Verified Binary & WASM Builds (Writes Local Output Artifacts)

```bash
# Rebuild embedded WASM engine (required if pkg/engine/protocol or scene WASM bindings change)
GOOS=js GOARCH=wasm go build -o internal/web/static/wasm/engine.wasm ./cmd/wasm

# Build Linux primary Studio server/CLI binary
go build -ldflags "-s -w -X main.Version=1.4.0-dev -X main.GitCommit=$(git rev-parse --short HEAD)" \
  -o /tmp/svg-animator ./cmd/svg-animator

# Cross-compile standalone zero-dependency sva-remote client binaries
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags "-s -w" -o /tmp/sva-remote-linux-amd64 ./cmd/sva-remote
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags "-s -w" -o /tmp/sva-remote-linux-arm64 ./cmd/sva-remote
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags "-s -w" -o /tmp/sva-remote-windows-amd64.exe ./cmd/sva-remote
```

## 4. Windows Installer CI (`.github/workflows/build-windows-installer.yml`)

Dispatched via GitHub Actions `workflow_dispatch` on `windows-latest` (uses Go + Inno Setup 6 `ISCC.exe`) producing `SVG-Animator-Studio-<ver>-setup-x64.exe`, `svg-animator_<ver>_windows_amd64.zip`, and `SHA256SUMS.txt`. Always verify real Windows runtime behaviour on Hazelnut (`192.168.111.20`).
