package skills

import (
	"archive/zip"
	"bytes"
	"io/fs"
	"path"
	"regexp"
	"strings"
	"testing"

	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

var reMarkdownLink = regexp.MustCompile(`\[[^\]]+\]\((\./[^)#]+)\)`)

func TestEmbeddedSkillBundleStructureAndDeterministicHash(t *testing.T) {
	b1, err := BuildSkillBundle()
	if err != nil {
		t.Fatalf("BuildSkillBundle (1): %v", err)
	}
	b2, err := BuildSkillBundle()
	if err != nil {
		t.Fatalf("BuildSkillBundle (2): %v", err)
	}
	if b1.SHA256 != b2.SHA256 {
		t.Fatalf("expected deterministic bundle SHA-256, got %s vs %s", b1.SHA256, b2.SHA256)
	}
	if b1.Manifest.Name != "svg-animator" {
		t.Fatalf("expected skill name svg-animator, got %q", b1.Manifest.Name)
	}
	if b1.FileCount < 18 {
		t.Fatalf("expected full skill bundle (>=18 files), got %d", b1.FileCount)
	}

	// Verify ZIP opens cleanly and contains SKILL.md with valid YAML frontmatter
	zr, err := zip.NewReader(bytes.NewReader(b1.ZipBytes), int64(len(b1.ZipBytes)))
	if err != nil {
		t.Fatalf("zip.NewReader: %v", err)
	}
	foundSkillMD := false
	for _, f := range zr.File {
		if f.Name == "svg-animator/SKILL.md" {
			foundSkillMD = true
		}
	}
	if !foundSkillMD {
		t.Fatalf("zip missing svg-animator/SKILL.md")
	}

	rawSkill, err := FS.ReadFile("svg-animator/SKILL.md")
	if err != nil {
		t.Fatalf("reading SKILL.md: %v", err)
	}
	skillTxt := string(rawSkill)
	if (!strings.HasPrefix(skillTxt, "---\n") && !strings.HasPrefix(skillTxt, "---\r\n")) || !strings.Contains(skillTxt, "name: svg-animator") || !strings.Contains(skillTxt, "description:") {
		t.Fatalf("SKILL.md missing required Agent Skills YAML frontmatter (name + description)")
	}
}

func TestSkillRelativeLinksHaveZeroBrokenReferences(t *testing.T) {
	err := fs.WalkDir(FS, "svg-animator", func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || !strings.HasSuffix(p, ".md") {
			return walkErr
		}
		raw, err := FS.ReadFile(p)
		if err != nil {
			return err
		}
		dir := path.Dir(p)
		for _, m := range reMarkdownLink.FindAllStringSubmatch(string(raw), -1) {
			rel := m[1]
			target := path.Clean(path.Join(dir, rel))
			if _, serr := fs.Stat(FS, target); serr != nil {
				t.Errorf("broken relative link in %s: %q -> %q (%v)", p, rel, target, serr)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WalkDir: %v", err)
	}
}

func TestSkillExampleRecipesValidateAgainstAuthoritativeMacroEngine(t *testing.T) {
	examples := []struct {
		dir    string
		master string
		child  string
	}{
		{"svg-animator/examples/fleet-button", "master.yaml", "scripts/fleet-button.yaml"},
		{"svg-animator/examples/animated-gauge", "master.yaml", "scripts/animated-gauge.yaml"},
		{"svg-animator/examples/cpu-server-status-applet", "master.yaml", "scripts/cpu-status.yaml"},
		{"svg-animator/examples/network-diagram", "master.yaml", "scripts/network-diagram.yaml"},
		{"svg-animator/examples/slideshow", "master.yaml", "scripts/slideshow.yaml"},
	}

	for _, ex := range examples {
		mBytes, err := FS.ReadFile(path.Join(ex.dir, ex.master))
		if err != nil {
			t.Fatalf("reading %s/%s: %v", ex.dir, ex.master, err)
		}
		cBytes, err := FS.ReadFile(path.Join(ex.dir, ex.child))
		if err != nil {
			t.Fatalf("reading %s/%s: %v", ex.dir, ex.child, err)
		}
		ms, err := enginewf.ParseMasterScript(mBytes)
		if err != nil {
			t.Fatalf("ParseMasterScript(%s): %v", ex.dir, err)
		}
		cs, err := enginewf.ParseChildScript(cBytes)
		if err != nil {
			t.Fatalf("ParseChildScript(%s): %v", ex.dir, err)
		}
		val := enginewf.ValidateMasterScript(ms, map[string]*enginewf.ChildScript{ex.child: cs})
		if !val.Valid {
			t.Fatalf("example %s failed authoritative macro validation: %+v", ex.dir, val.Errors)
		}
	}
}
