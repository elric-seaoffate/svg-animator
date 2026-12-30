package skills_test

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"

	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
	"gitea.seaoffate.net/blackgrape/svg-animator/skills"
)

// TestStage36A_EmbeddedSkillReferencesMatchCatalogue guarantees that every backticked
// workflow skill ID cited in skills/svg-animator/references/*.md resolves in the
// authoritative Go skill catalogue (C-28 drift prevention).
func TestStage36A_EmbeddedSkillReferencesMatchCatalogue(t *testing.T) {
	reSkillToken := regexp.MustCompile("`([a-z]+\\.[a-z0-9_]+)`")
	// Known non-skill dotted filenames/identifiers in markdown prose
	nonSkillAllow := map[string]bool{
		"master.yaml":             true,
		"master.yml":              true,
		"master.json":             true,
		"manifest.json":           true,
		"dt-manifest.json":        true,
		"telemetry-manifest.json": true,
		"slideshow-plan.json":     true,
		"widget-manifest.json":    true,
		"svg-widget.js":           true,
		"scene.svg":               true,
		"validation.errors":       true,
	}

	err := fs.WalkDir(skills.FS, "svg-animator/references", func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !strings.HasSuffix(p, ".md") {
			return nil
		}
		raw, err := fs.ReadFile(skills.FS, p)
		if err != nil {
			return err
		}
		matches := reSkillToken.FindAllStringSubmatch(string(raw), -1)
		for _, m := range matches {
			tok := m[1]
			if nonSkillAllow[tok] {
				continue
			}
			// Only validate dotted tokens whose prefix is a known skill namespace
			prefix := strings.SplitN(tok, ".", 2)[0]
			switch prefix {
			case "canvas", "node", "group", "asset", "flow", "glow", "ripple", "lite",
				"camera", "optics", "timeline", "presentation", "project", "export",
				"primitive", "assembly", "component", "theme", "library", "slideshow", "applet", "scene":
				if _, ok := enginewf.GetSkill(tok); !ok {
					t.Errorf("%s references unknown workflow skill %q (not in pkg/engine/workflow catalogue)", p, tok)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WalkDir skills references: %v", err)
	}
}
