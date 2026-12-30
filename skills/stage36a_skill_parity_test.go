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
	reSkillToken := regexp.MustCompile("`([a-z]+\\.[a-z0-9_.]+)`")
	// Known non-skill dotted filenames/identifiers in markdown prose
	nonSkillAllow := map[string]bool{
		"master.yaml":           true,
		"master.yml":            true,
		"master.json":           true,
		"manifest.json":         true,
		"dtpack.json":           true,
		"scene-manifest.yaml":   true,
		"slideshow-plan.json":   true,
		"widget-manifest.json":  true,
		"svg-widget.js":         true,
		"scene.svg":             true,
		"validation.errors":     true,
		"node.id":               true,
		"group.id":              true,
		"project.id":            true,
		"project.version":       true,
		"theme.palette":         true,
		"theme.backgrounds":     true,
		"scene.nodes":           true,
		"scene.groups":          true,
		"scene.canvas":          true,
		"assets.svg":            true,
		"export.png":            true,
		"export.mp4":            true,
		"export.webp":           true,
		"export.apng":           true,
		"export.sva":            true,
	}

	err := fs.WalkDir(skills.FS, "svg-animator", func(p string, d fs.DirEntry, walkErr error) error {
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
			tok := strings.TrimRight(m[1], ".")
			if nonSkillAllow[tok] || strings.HasSuffix(tok, ".yaml") || strings.HasSuffix(tok, ".yml") || strings.HasSuffix(tok, ".json") || strings.HasSuffix(tok, ".svg") || strings.HasSuffix(tok, ".sva") || strings.HasSuffix(tok, ".png") || strings.HasSuffix(tok, ".mp4") || strings.HasSuffix(tok, ".js") || strings.HasSuffix(tok, ".zip") || strings.HasSuffix(tok, ".md") || strings.HasSuffix(tok, ".dtpack") || strings.HasSuffix(tok, ".html") {
				continue
			}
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
