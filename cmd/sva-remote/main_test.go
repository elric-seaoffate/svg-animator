package main

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSVARemote_SEC008_CrossOriginAndRedirectTokenProtection(t *testing.T) {
	attackerAuthSeen := ""
	attackerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attackerAuthSeen = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	defer attackerSrv.Close()

	studioSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect-evil" {
			http.Redirect(w, r, attackerSrv.URL+"/steal", http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer studioSrv.Close()

	c, err := newRemoteClient(studioSrv.URL, "svawf_super_secret_token", 10*time.Second)
	if err != nil {
		t.Fatalf("newRemoteClient: %v", err)
	}

	// 1. Cross-origin absolute URL passed to do() MUST be refused without sending token
	if _, err := c.do(context.Background(), http.MethodGet, attackerSrv.URL+"/steal", nil, ""); err == nil {
		t.Fatal("SEC-008 REGRESSION: cross-origin absolute URL was permitted")
	}
	if attackerAuthSeen != "" {
		t.Fatalf("SEC-008 REGRESSION: token leaked to cross-origin server: %q", attackerAuthSeen)
	}

	// 2. Cross-host redirect MUST strip Authorization header
	resp, err := c.do(context.Background(), http.MethodGet, "/redirect-evil", nil, "")
	if err == nil {
		resp.Body.Close()
	}
	if attackerAuthSeen != "" {
		t.Fatalf("SEC-008 REGRESSION: redirect forwarded Authorization header to external host: %q", attackerAuthSeen)
	}
}

func TestSVARemote_SEC015_ExtractSkillZipHardening(t *testing.T) {
	makeZip := func(entries map[string][]byte, addSymlink bool) string {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		for name, data := range entries {
			w, err := zw.Create(name)
			if err != nil {
				t.Fatalf("zip create: %v", err)
			}
			_, _ = w.Write(data)
		}
		if addSymlink {
			hdr := &zip.FileHeader{Name: "svg-animator/evil-link"}
			hdr.SetMode(os.ModeSymlink | 0o777)
			w, _ := zw.CreateHeader(hdr)
			_, _ = w.Write([]byte("/etc/passwd"))
		}
		_ = zw.Close()
		p := filepath.Join(t.TempDir(), "skill.zip")
		_ = os.WriteFile(p, buf.Bytes(), 0o600)
		return p
	}

	// 1. Valid skill zip extracts cleanly
	validZip := makeZip(map[string][]byte{
		"svg-animator/SKILL.md":              []byte("# Valid Skill\n"),
		"svg-animator/references/guide.md":   []byte("guide"),
	}, false)
	dst := t.TempDir()
	n, err := extractSkillZipSafe(validZip, dst)
	if err != nil || n != 2 {
		t.Fatalf("valid skill zip failed: n=%d err=%v", n, err)
	}

	// 2. Symlink entry rejected
	symZip := makeZip(map[string][]byte{"svg-animator/SKILL.md": []byte("ok")}, true)
	if _, err := extractSkillZipSafe(symZip, t.TempDir()); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("SEC-015 REGRESSION: expected symlink rejection, got err=%v", err)
	}

	// 3. File count cap (>256) rejected
	many := make(map[string][]byte, 260)
	for i := 0; i < 260; i++ {
		many[fmt.Sprintf("svg-animator/f-%03d.txt", i)] = []byte("x")
	}
	manyZip := makeZip(many, false)
	if _, err := extractSkillZipSafe(manyZip, t.TempDir()); err == nil {
		t.Fatal("SEC-015 REGRESSION: expected file count cap (>256) rejection")
	}

	// 4. Pre-existing symlink in target dir rejected
	symTarget := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.txt")
	_ = os.WriteFile(outside, []byte("original"), 0o600)
	if err := os.Symlink(outside, filepath.Join(symTarget, "SKILL.md")); err == nil {
		if _, err := extractSkillZipSafe(validZip, symTarget); err == nil {
			t.Fatal("SEC-015 REGRESSION: expected pre-existing target symlink to be rejected")
		}
		raw, _ := os.ReadFile(outside)
		if string(raw) != "original" {
			t.Fatalf("SEC-015 REGRESSION: symlink target was overwritten: %q", string(raw))
		}
	}
}
