package workflow

import (
	"strings"
	"testing"
)

func TestSkillCatalogueAndExamplesSynchronized(t *testing.T) {
	skills := ListSkills("")
	if len(skills) < 15 {
		t.Fatalf("expected >= 15 registered visual skills, got %d", len(skills))
	}

	for _, sk := range skills {
		if sk.ID == "" || sk.Version == "" || sk.Summary == "" || sk.Description == "" {
			t.Fatalf("skill %q has incomplete metadata: %+v", sk.ID, sk)
		}
		if len(sk.Permissions) == 0 {
			t.Fatalf("skill %q must declare least-privilege permissions", sk.ID)
		}
		if len(sk.Examples) == 0 {
			t.Fatalf("skill %q must provide at least one working example", sk.ID)
		}

		// Validate every skill's working example through ValidateMasterScript
		for _, ex := range sk.Examples {
			ms := &MasterScript{
				SchemaVersion: SchemaVersion,
				Project:       ProjectMeta{ID: "cat-check", Name: "Catalogue Check", Version: "1.0.0"},
				Theme: ThemeConfig{
					Name:    "fantasy-sci-fi",
					Version: "1.0.0",
					Palette: map[string]string{
						"bg":      "#070b14",
						"panel":   "#0f172a",
						"accent":  "#38bdf8",
						"success": "#22c55e",
						"warning": "#f59e0b",
						"text":    "#f8fafc",
					},
				},
				Assets: []AssetRef{
					{ID: "router", Path: "router.svg", Version: "1.0.0"},
				},
				Subprojects: []SubprojectSpec{
					{
						ID:   "sub",
						Name: "Sub",
						Stages: []StageSpec{
							{ID: "stg", Name: "Stage", Tasks: []TaskSpec{ex}},
						},
					},
				},
			}
			res := ValidateMasterScript(ms, nil)
			if !res.Valid {
				t.Fatalf("working example %q for skill %q failed validation: %+v", ex.ID, sk.ID, res.Errors)
			}
		}
	}
}

func TestBuiltinDiscoveryExamplesValidate(t *testing.T) {
	bundles := BuiltinDiscoveryExamples()
	if len(bundles) == 0 {
		t.Fatal("expected at least one builtin discovery example bundle")
	}
	for _, b := range bundles {
		ms, err := ParseMasterScript([]byte(b.MasterYAML))
		if err != nil {
			t.Fatalf("bundle %q master parse failed: %v", b.ID, err)
		}
		children := make(map[string]*ChildScript)
		for ref, raw := range b.ChildYAMLs {
			cs, err := ParseChildScript([]byte(raw))
			if err != nil {
				t.Fatalf("bundle %q child %q parse failed: %v", b.ID, ref, err)
			}
			children[ref] = cs
		}
		res := ValidateMasterScript(ms, children)
		if !res.Valid {
			t.Fatalf("bundle %q failed validation: %+v", b.ID, res.Errors)
		}
		g, gErrs := BuildGraph(ms, children)
		if len(gErrs) > 0 || g == nil || len(g.Order) != 7 {
			t.Fatalf("bundle %q unexpected graph: order=%v errs=%+v", b.ID, g.Order, gErrs)
		}
	}
}

func TestMasterAndChildJSONSchemaGeneration(t *testing.T) {
	mSchema := GenerateMasterJSONSchema()
	cSchema := GenerateChildJSONSchema()
	if mSchema["$schema"] != "https://json-schema.org/draft/2020-12/schema" {
		t.Fatalf("unexpected master $schema: %v", mSchema["$schema"])
	}
	props := cSchema["properties"].(map[string]any)
	tasksProp := props["tasks"].(map[string]any)
	itemProps := tasksProp["items"].(map[string]any)["properties"].(map[string]any)
	skillEnum := itemProps["skill"].(map[string]any)["enum"].([]string)
	if len(skillEnum) != len(SkillIDs()) {
		t.Fatalf("JSON schema skill enum count %d != catalogue count %d", len(skillEnum), len(SkillIDs()))
	}
}

func TestThemeInheritanceAndParamInterpolation(t *testing.T) {
	global := ThemeConfig{
		Name:    "fantasy-sci-fi",
		Version: "1.0.0",
		Palette: map[string]string{"bg": "#070b14", "accent": "#38bdf8"},
	}
	override := &ThemeConfig{
		Palette: map[string]string{"accent": "#f59e0b"},
	}
	resolvedTheme := ResolveTheme(global, override)
	if resolvedTheme.Palette["bg"] != "#070b14" || resolvedTheme.Palette["accent"] != "#f59e0b" {
		t.Fatalf("unexpected resolved theme palette: %+v", resolvedTheme.Palette)
	}
	// Ensure global was not mutated
	if global.Palette["accent"] != "#38bdf8" {
		t.Fatal("ResolveTheme mutated global palette")
	}

	assets := map[string]AssetRef{"router": {ID: "router", Path: "icons/router.svg"}}
	params := ResolveTaskParams(
		map[string]any{"width": 200.0, "stroke": "${theme.palette.accent}"},
		map[string]any{"height": 80.0},
		map[string]any{"width": 260.0},
		map[string]any{"icon": "${asset.router}"},
		resolvedTheme,
		assets,
	)
	if params["width"] != 260.0 || params["height"] != 80.0 || params["stroke"] != "#f59e0b" || params["icon"] != "icons/router.svg" {
		t.Fatalf("unexpected interpolated params: %+v", params)
	}
}

func TestStructuredErrorContractAndSecurityRejection(t *testing.T) {
	cases := []struct {
		name     string
		mutate   func(ms *MasterScript)
		wantCat  string
		wantCode string
	}{
		{
			name: "unsupported schema version",
			mutate: func(ms *MasterScript) {
				ms.SchemaVersion = "2.0.0"
			},
			wantCat: "compatibility", wantCode: "UNSUPPORTED_SCHEMA",
		},
		{
			name: "forbidden OS command skill",
			mutate: func(ms *MasterScript) {
				ms.Subprojects[0].Stages[0].Tasks[0].Skill = "powershell.exec"
			},
			wantCat: "security", wantCode: "FORBIDDEN_SKILL",
		},
		{
			name: "unknown skill",
			mutate: func(ms *MasterScript) {
				ms.Subprojects[0].Stages[0].Tasks[0].Skill = "node.teleport"
			},
			wantCat: "schema", wantCode: "UNKNOWN_SKILL",
		},
		{
			name: "out of range parameter",
			mutate: func(ms *MasterScript) {
				ms.Subprojects[0].Stages[0].Tasks[0].Params = map[string]any{"width": 5.0, "height": 720.0}
			},
			wantCat: "parameter", wantCode: "OUT_OF_RANGE",
		},
		{
			name: "invalid enum parameter",
			mutate: func(ms *MasterScript) {
				ms.Subprojects[0].Stages[0].Tasks[0] = TaskSpec{
					ID: "bad-shape", Skill: "node.create",
					Params: map[string]any{"shape": "hypercube"},
				}
			},
			wantCat: "parameter", wantCode: "INVALID_ENUM",
		},
		{
			name: "disallowed condition namespace",
			mutate: func(ms *MasterScript) {
				ms.Subprojects[0].Stages[0].Tasks[0].When = &ConditionSpec{Field: "env.SECRET", Operator: CondExists}
			},
			wantCat: "condition", wantCode: "DISALLOWED_CONDITION_FIELD",
		},
		{
			name: "path traversal in outputPath",
			mutate: func(ms *MasterScript) {
				ms.Subprojects[0].Stages[0].Tasks[0].OutputPath = "../../etc/passwd"
			},
			wantCat: "security", wantCode: "UNSAFE_PATH",
		},
		{
			name: "embedded script injection",
			mutate: func(ms *MasterScript) {
				ms.Subprojects[0].Stages[0].Tasks[0] = TaskSpec{
					ID: "xss", Skill: "node.create",
					Params: map[string]any{"text": "<script>alert(1)</script>"},
				}
			},
			wantCat: "security", wantCode: "FORBIDDEN_SCRIPT_CONTENT",
		},
		{
			name: "workspace credential leakage",
			mutate: func(ms *MasterScript) {
				ms.Defaults = map[string]any{"openai_api_key": "sk-secret"}
			},
			wantCat: "security", wantCode: "FORBIDDEN_CREDENTIAL",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ms := &MasterScript{
				SchemaVersion: SchemaVersion,
				Project:       ProjectMeta{ID: "sec-test", Name: "Security Test", Version: "1.0.0"},
				Subprojects: []SubprojectSpec{{
					ID: "main", Name: "Main",
					Stages: []StageSpec{{
						ID: "s1", Name: "Stage 1",
						Tasks: []TaskSpec{{
							ID: "t1", Skill: "canvas.configure",
							Params: map[string]any{"width": 1280.0, "height": 720.0},
						}},
					}},
				}},
			}
			tc.mutate(ms)
			res := ValidateMasterScript(ms, nil)
			if res.Valid {
				t.Fatalf("expected validation failure for %s, but got Valid=true", tc.name)
			}
			matched := false
			for _, e := range res.Errors {
				if e.Category == tc.wantCat && e.Code == tc.wantCode {
					matched = true
					break
				}
			}
			if !matched {
				t.Fatalf("expected error [%s/%s], got: %+v", tc.wantCat, tc.wantCode, res.Errors)
			}
		})
	}
}

func TestDependencyGraphCycleDetectionAndDownstreamImpact(t *testing.T) {
	// 1. Cycle detection
	cyclic := &MasterScript{
		SchemaVersion: SchemaVersion,
		Project:       ProjectMeta{ID: "cyc", Name: "Cyclic", Version: "1.0.0"},
		Subprojects: []SubprojectSpec{{
			ID: "sub", Name: "Sub",
			Stages: []StageSpec{{
				ID: "stg", Name: "Stage",
				Tasks: []TaskSpec{
					{ID: "a", Skill: "canvas.configure", DependsOn: []string{"b"}, Params: map[string]any{"width": 400.0, "height": 300.0}},
					{ID: "b", Skill: "export.svg", DependsOn: []string{"a"}},
				},
			}},
		}},
	}
	res := ValidateMasterScript(cyclic, nil)
	if res.Valid || len(res.Errors) == 0 || res.Errors[0].Code != "DEPENDENCY_CYCLE" || !strings.Contains(res.Errors[0].Message, "->") {
		t.Fatalf("expected DEPENDENCY_CYCLE with cycle path, got: %+v", res.Errors)
	}

	// 2. Selective downstream impact (changing router-widget affects router-anim & bundle-export, NOT dashboard-btn)
	ms := &MasterScript{
		SchemaVersion: SchemaVersion,
		Project:       ProjectMeta{ID: "netmon", Name: "NetMon", Version: "1.0.0"},
		Subprojects: []SubprojectSpec{
			{
				ID: "menu", Name: "Main Menu",
				Stages: []StageSpec{{
					ID: "buttons", Name: "Buttons",
					Tasks: []TaskSpec{
						{ID: "dashboard-btn", Skill: "node.create", Params: map[string]any{"text": "Dashboard"}},
					},
				}},
			},
			{
				ID: "widgets", Name: "Widgets",
				Stages: []StageSpec{{
					ID: "devices", Name: "Devices",
					Tasks: []TaskSpec{
						{ID: "router-widget", Skill: "node.create", Params: map[string]any{"text": "Router"}},
						{ID: "server-widget", Skill: "node.create", Params: map[string]any{"text": "Server"}},
					},
				}},
			},
			{
				ID: "exports", Name: "Exports",
				Stages: []StageSpec{{
					ID: "final", Name: "Final",
					Tasks: []TaskSpec{
						{ID: "router-anim", Skill: "flow.create", DependsOn: []string{"widgets/devices/router-widget"}},
						{ID: "manifest-svg", Skill: "export.svg", DependsOn: []string{"router-anim", "widgets/devices/server-widget"}},
					},
				}},
			},
		},
	}
	g, gErrs := BuildGraph(ms, nil)
	if len(gErrs) > 0 {
		t.Fatalf("BuildGraph failed: %+v", gErrs)
	}
	downstream := g.DownstreamTasks("widgets/devices/router-widget")
	want := []string{"exports/final/router-anim", "exports/final/manifest-svg"}
	if len(downstream) != len(want) || downstream[0] != want[0] || downstream[1] != want[1] {
		t.Fatalf("DownstreamTasks = %v, want %v (unrelated menu/server tasks must not appear)", downstream, want)
	}
}
