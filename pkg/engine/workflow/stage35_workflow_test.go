package workflow

import (
	"testing"
)

func TestStage35_ResolveTaskParamsDeepMergesNestedMapsAndFlagsUnresolvedStringTokens(t *testing.T) {
	theme := ThemeConfig{
		Palette: map[string]string{"accent": "#22d3ee"},
	}
	masterDefs := map[string]any{
		"params": map[string]any{
			"serverName": "CORE-01",
			"theme":      "dark-blue-gold",
			"accentColor": "${theme.palette.accent}",
		},
	}
	stageOver := map[string]any{
		"params": map[string]any{
			"cpuPercent": 81.0,
		},
	}
	resolved := ResolveTaskParams(masterDefs, nil, stageOver, nil, theme, nil)
	nested, ok := resolved["params"].(map[string]any)
	if !ok {
		t.Fatalf("expected nested params map, got %T", resolved["params"])
	}
	if nested["serverName"] != "CORE-01" || nested["cpuPercent"] != 81.0 || nested["accentColor"] != "#22d3ee" {
		t.Fatalf("deep merge failed to preserve sibling nested keys: %+v", nested)
	}

	// Unresolved ${theme.palette.missing} in a ParamString skill parameter must produce UNRESOLVED_THEME_TOKEN (WF-02).
	errs := ValidateSkillParams("node.create", map[string]any{
		"shape": "rounded",
		"text":  "${theme.palette.missing}",
	}, nil, nil)
	found := false
	for _, e := range errs {
		if e.Code == "UNRESOLVED_THEME_TOKEN" && e.Parameter == "text" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected UNRESOLVED_THEME_TOKEN on ParamString text, got %+v", errs)
	}
}
