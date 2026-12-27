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

	// WIN-01: UTF-8 BOM prefix on JSON/YAML master & child workflow scripts must parse cleanly
	bomMasterJSON := append([]byte("\xef\xbb\xbf"), []byte(`{"schemaVersion":"1.0.0","project":{"id":"p1","name":"P1","version":"1.0.0"},"subprojects":[{"id":"s","name":"S","stages":[{"id":"st","name":"St","tasks":[{"id":"t","skill":"canvas.configure","params":{"width":120,"height":25}}]}]}]}`)...)
	if _, err := ParseMasterScript(bomMasterJSON); err != nil {
		t.Fatalf("expected UTF-8 BOM JSON master script to parse cleanly (WIN-01), got: %v", err)
	}
	bomChildJSON := append([]byte("\xef\xbb\xbf"), []byte(`{"schemaVersion":"1.0.0","id":"child-1","name":"Child 1","version":"1.0.0","tasks":[{"id":"t","skill":"canvas.configure","params":{"width":120,"height":25}}]}`)...)
	if _, err := ParseChildScript(bomChildJSON); err != nil {
		t.Fatalf("expected UTF-8 BOM JSON child script to parse cleanly (WIN-01), got: %v", err)
	}
	bomMasterYAML := append([]byte("\xef\xbb\xbf"), []byte("schemaVersion: \"1.0.0\"\nproject:\n  id: \"p-yaml\"\n  name: \"PYAML\"\n  version: \"1.0.0\"\nsubprojects:\n  - id: \"s\"\n    name: \"S\"\n    stages:\n      - id: \"st\"\n        name: \"St\"\n        tasks:\n          - id: \"t\"\n            skill: \"canvas.configure\"\n            params:\n              width: 120\n              height: 25\n")...)
	if _, err := ParseMasterScript(bomMasterYAML); err != nil {
		t.Fatalf("expected UTF-8 BOM YAML master script to parse cleanly (WIN-01), got: %v", err)
	}

	// RA-08: Unresolved ${theme.palette.missing} nested inside a ParamObject (e.g. applet.invoke params) must produce UNRESOLVED_THEME_TOKEN
	nestedObjErrs := ValidateSkillParams("applet.invoke", map[string]any{
		"appletId": "cpu-server-status",
		"params": map[string]any{
			"serverName": "${theme.palette.missing}",
			"cpuPercent": 50.0,
		},
	}, nil, nil)
	foundNestedTok := false
	for _, e := range nestedObjErrs {
		if e.Code == "UNRESOLVED_THEME_TOKEN" && e.Parameter == "params" {
			foundNestedTok = true
		}
	}
	if !foundNestedTok {
		t.Fatalf("RA-08: expected UNRESOLVED_THEME_TOKEN on nested ParamObject applet.invoke params, got %+v", nestedObjErrs)
	}
}
