package recoverycheck

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestStage36A_RuntimeManifestAndNoticesParity ensures widget-runtime-manifest.json
// matches svg-widget.js SHA-256, THIRD_PARTY_NOTICES.md matches the embedded copy,
// and wasm_exec.js matches the active Go toolchain (E-DEP-01, E-DOC-04).
func TestStage36A_RuntimeManifestAndNoticesParity(t *testing.T) {
	root := repoRoot(t)

	// 1. widget-runtime-manifest.json runtimeSha256 == sha256(svg-widget.js)
	widgetJS, err := os.ReadFile(filepath.Join(root, "internal", "web", "static", "js", "svg-widget.js"))
	if err != nil {
		t.Fatalf("read svg-widget.js: %v", err)
	}
	sum := sha256.Sum256(widgetJS)
	actualSHA := hex.EncodeToString(sum[:])

	manifestRaw, err := os.ReadFile(filepath.Join(root, "internal", "web", "static", "widget-runtime-manifest.json"))
	if err != nil {
		t.Fatalf("read widget-runtime-manifest.json: %v", err)
	}
	var manifest struct {
		RuntimeSHA256 string `json:"runtimeSha256"`
	}
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		t.Fatalf("unmarshal widget-runtime-manifest.json: %v", err)
	}
	if !strings.EqualFold(strings.TrimSpace(manifest.RuntimeSHA256), actualSHA) {
		t.Fatalf("widget-runtime-manifest.json runtimeSha256=%q != actual svg-widget.js sha256=%q — run: go run ./scripts/cmd/gen-runtime-manifest",
			manifest.RuntimeSHA256, actualSHA)
	}

	// 2. THIRD_PARTY_NOTICES.md == internal/web/static/third-party-notices.md
	topNotices, err := os.ReadFile(filepath.Join(root, "THIRD_PARTY_NOTICES.md"))
	if err != nil {
		t.Fatalf("read THIRD_PARTY_NOTICES.md: %v", err)
	}
	embNotices, err := os.ReadFile(filepath.Join(root, "internal", "web", "static", "third-party-notices.md"))
	if err != nil {
		t.Fatalf("read embedded third-party-notices.md: %v", err)
	}
	if !bytes.Equal(bytes.ReplaceAll(topNotices, []byte("\r\n"), []byte("\n")), bytes.ReplaceAll(embNotices, []byte("\r\n"), []byte("\n"))) {
		t.Fatalf("THIRD_PARTY_NOTICES.md and internal/web/static/third-party-notices.md have drifted")
	}

	// 3. wasm_exec.js matches GOROOT copy
	repoWasmExec, err := os.ReadFile(filepath.Join(root, "internal", "web", "static", "js", "wasm_exec.js"))
	if err != nil {
		t.Fatalf("read repo wasm_exec.js: %v", err)
	}
	candidates := []string{
		filepath.Join(runtime.GOROOT(), "lib", "wasm", "wasm_exec.js"),
		filepath.Join(runtime.GOROOT(), "misc", "wasm", "wasm_exec.js"),
	}
	var gorootWasmExec []byte
	for _, c := range candidates {
		if b, rerr := os.ReadFile(c); rerr == nil {
			gorootWasmExec = b
			break
		}
	}
	if len(gorootWasmExec) == 0 {
		t.Fatalf("could not locate wasm_exec.js in GOROOT=%s", runtime.GOROOT())
	}
	if !bytes.Equal(bytes.ReplaceAll(repoWasmExec, []byte("\r\n"), []byte("\n")), bytes.ReplaceAll(gorootWasmExec, []byte("\r\n"), []byte("\n"))) {
		t.Fatalf("internal/web/static/wasm/wasm_exec.js does not match Go toolchain %s copy", runtime.Version())
	}
}
