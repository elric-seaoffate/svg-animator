package workflow

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/geometry"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

func TestStage25TokenExpiryRotationAndRevocation(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "workflow_tokens.json")
	tm, err := NewTokenManager(storePath)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Create token with short TTL (1s) and verify then expire
	shortPlain, shortRec, err := tm.CreateTokenWithTTL("short-lived", []enginewf.PermissionScope{enginewf.ScopeDiscover}, 1*time.Second)
	if err != nil {
		t.Fatalf("CreateTokenWithTTL: %v", err)
	}
	if shortRec.ExpiresAt == "" {
		t.Fatalf("expected non-empty ExpiresAt on TTL token")
	}
	if _, err := tm.Verify(shortPlain, enginewf.ScopeDiscover); err != nil {
		t.Fatalf("expected fresh TTL token to verify: %v", err)
	}
	time.Sleep(1100 * time.Millisecond)
	if _, err := tm.Verify(shortPlain, enginewf.ScopeDiscover); err == nil || !strings.Contains(err.Error(), "TOKEN_EXPIRED") {
		t.Fatalf("expected TOKEN_EXPIRED after TTL elapsed, got: %v", err)
	}

	// 2. Rotate an active token: old token revoked, new token valid with RotatedFrom set
	origPlain, origRec, err := tm.CreateToken("rotatable", []enginewf.PermissionScope{enginewf.ScopeDiscover, enginewf.ScopeExecute})
	if err != nil {
		t.Fatal(err)
	}
	newPlain, newRec, err := tm.RotateToken(origRec.TokenID, 24*time.Hour)
	if err != nil {
		t.Fatalf("RotateToken: %v", err)
	}
	if newRec.RotatedFrom != origRec.TokenID || newRec.TokenID == origRec.TokenID || newPlain == origPlain {
		t.Fatalf("unexpected rotated token metadata: %+v", newRec)
	}
	if _, err := tm.Verify(origPlain, enginewf.ScopeDiscover); err == nil {
		t.Fatalf("expected old token to be revoked immediately after rotation")
	}
	if _, err := tm.Verify(newPlain, enginewf.ScopeExecute); err != nil {
		t.Fatalf("expected rotated token to hold original scopes: %v", err)
	}

	// 3. Verify plaintext tokens NEVER appear on disk and file mode is 0600
	rawDisk, err := os.ReadFile(storePath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawDisk), origPlain) || strings.Contains(string(rawDisk), newPlain) || strings.Contains(string(rawDisk), shortPlain) {
		t.Fatalf("SECURITY FAILURE: plaintext bearer token leaked into token store file!")
	}
	if runtime.GOOS != "windows" {
		if fi, err := os.Stat(storePath); err == nil {
			if fi.Mode().Perm()&0o077 != 0 {
				t.Fatalf("SECURITY FAILURE: token store permissions too wide: %o", fi.Mode().Perm())
			}
		}
	}
}

func TestStage25UntrustedComponentDefenseInDepth(t *testing.T) {
	libStore, err := NewSharedLibraryStore(filepath.Join(t.TempDir(), "_libraries"))
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		def  scene.CompositeDef
	}{
		{
			name: "script_tag_in_description",
			def: scene.CompositeDef{
				QualifiedName: "evil.script", Name: "script", Version: "1.0.0",
				Description: `<script>alert(1)</script>`,
			},
		},
		{
			name: "javascript_uri_in_image_src",
			def: scene.CompositeDef{
				QualifiedName: "evil.img", Name: "img", Version: "1.0.0",
				Payload: scene.ClipboardPayload{Images: []scene.Image{{Src: "javascript:alert(1)"}}},
			},
		},
		{
			name: "event_handler_in_lite_text",
			def: scene.CompositeDef{
				QualifiedName: "evil.event", Name: "ev", Version: "1.0.0",
				Payload: scene.ClipboardPayload{LiteEffects: []scene.LiteEffect{{Kind: "text-lite", LabelText: `x" onload="evil()`}}},
			},
		},
		{
			name: "oversized_pathD",
			def: scene.CompositeDef{
				QualifiedName: "evil.dos", Name: "dos", Version: "1.0.0",
				Payload: scene.ClipboardPayload{Nodes: []scene.Node{{
					Name:      "huge",
					Primitive: &geometry.PrimitiveSpec{Kind: "path", PathD: "M 0 0 " + strings.Repeat("L 1 1 ", 15000)},
				}}},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := libStore.PublishComponent("untrusted-test", "attacker", tc.def, false); err == nil || !strings.Contains(err.Error(), "UNTRUSTED_COMPONENT") {
				t.Fatalf("expected UNTRUSTED_COMPONENT rejection for %s, got: %v", tc.name, err)
			}
		})
	}
}

func TestStage25SandboxSymlinkAndNulByteRejection(t *testing.T) {
	wsDir := t.TempDir()
	outside := t.TempDir()
	_ = os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("top-secret"), 0o600)
	symPath := filepath.Join(wsDir, "escape-link")
	if err := os.Symlink(outside, symPath); err == nil {
		if _, err := ResolveSandboxedSubpath(wsDir, "escape-link/secret.txt"); err == nil {
			t.Fatalf("expected symlink escape to be rejected")
		}
	}
	if _, err := ResolveSandboxedSubpath(wsDir, "scripts/ok.yaml\x00.txt"); err == nil {
		t.Fatalf("expected NUL byte in path to be rejected")
	}
}

func FuzzResolveSandboxedSubpath(f *testing.F) {
	seeds := []string{
		"scripts/a.yaml",
		"../etc/passwd",
		"a/../../b",
		"/etc/shadow",
		`C:\Windows\System32\cmd.exe`,
		"scripts/ok.yaml\x00evil",
		"outputs/v1/gauge.svg",
		"....//....//etc/passwd",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	base := f.TempDir()
	absBase, _ := filepath.Abs(base)
	f.Fuzz(func(t *testing.T, rel string) {
		got, err := ResolveSandboxedSubpath(absBase, rel)
		if err != nil {
			return
		}
		if strings.ContainsRune(got, '\x00') {
			t.Fatalf("returned path contains NUL byte: %q", got)
		}
		r, rErr := filepath.Rel(absBase, got)
		if rErr != nil || r == ".." || strings.HasPrefix(r, ".."+string(os.PathSeparator)) {
			t.Fatalf("sandbox escape! base=%q rel=%q got=%q", absBase, rel, got)
		}
	})
}

func FuzzMasterScriptParseAndValidate(f *testing.F) {
	f.Add([]byte("schemaVersion: \"1.0.0\"\nproject:\n  id: \"p\"\n  name: \"P\"\n  version: \"1.0.0\"\nsubprojects: []\n"))
	f.Add([]byte(`{"schemaVersion":"1.0.0","project":{"id":"p","name":"P","version":"1.0.0"}}`))
	f.Add([]byte("{{{{invalid yaml::::\x00\xff"))
	f.Fuzz(func(t *testing.T, data []byte) {
		ms, err := enginewf.ParseMasterScript(data)
		if err != nil {
			return
		}
		_ = enginewf.ValidateMasterScript(ms, nil)
	})
}

func FuzzDTSafeSVGValidator(f *testing.F) {
	f.Add([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100"><rect id="r1" width="50" height="50"/></svg>`))
	f.Add([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`))
	f.Add([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><foreignObject><div>x</div></foreignObject></svg>`))
	f.Add([]byte(`<svg><style>rect{background:url(http://evil)}</style></svg>`))
	f.Fuzz(func(t *testing.T, data []byte) {
		_ = scene.ValidateDTSafeSceneSVG(data)
	})
}
