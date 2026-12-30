package workflow

import (
	"fmt"
	"math"
	"regexp"
	"strings"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/applets"
)

// ValidationError is the structured error contract returned to Studio users and external AI agents
// so automated callers can pinpoint and safely repair invalid instructions without parsing console logs.
type ValidationError struct {
	ScriptPath   string `json:"scriptPath,omitempty"`
	SubprojectID string `json:"subprojectId,omitempty"`
	StageID      string `json:"stageId,omitempty"`
	TaskID       string `json:"taskId,omitempty"`
	SkillID      string `json:"skillId,omitempty"`
	Field        string `json:"field"`
	Parameter    string `json:"parameter,omitempty"`
	Category     string `json:"category"` // schema, security, parameter, asset, dependency, condition, compatibility
	Code         string `json:"code"`
	Message      string `json:"message"`
	Expected     string `json:"expected,omitempty"`
	Suggestion   string `json:"suggestion,omitempty"`
}

func (e ValidationError) Error() string {
	loc := []string{}
	if e.ScriptPath != "" {
		loc = append(loc, "script="+e.ScriptPath)
	}
	if e.SubprojectID != "" {
		loc = append(loc, "subproject="+e.SubprojectID)
	}
	if e.StageID != "" {
		loc = append(loc, "stage="+e.StageID)
	}
	if e.TaskID != "" {
		loc = append(loc, "task="+e.TaskID)
	}
	if e.SkillID != "" {
		loc = append(loc, "skill="+e.SkillID)
	}
	if e.Field != "" {
		loc = append(loc, "field="+e.Field)
	}
	return fmt.Sprintf("[%s/%s] (%s): %s", e.Category, e.Code, strings.Join(loc, ", "), e.Message)
}

// ValidationResult summarizes master/child script validation results.
type ValidationResult struct {
	SchemaVersion string            `json:"schemaVersion"`
	Valid         bool              `json:"valid"`
	Errors        []ValidationError `json:"errors,omitempty"`
	Warnings      []string          `json:"warnings,omitempty"`
}

var (
	validIDRe         = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)
	templateVarRe     = regexp.MustCompile(`\$\{([a-zA-Z0-9_.-]+)\}`)
	hexColorRe        = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)
	forbiddenSkillRe  = regexp.MustCompile(`(?i)^(exec|shell|bash|sh|zsh|cmd|powershell|pwsh|os\.|system\.|process\.|net\.|http\.|fs\.|eval)`)
	forbiddenSecretRe = regexp.MustCompile(`(?i)(api[_-]?key|secret|password|passwd|private[_-]?key|access[_-]?token|bearer[_-]?token)`)
	forbiddenMarkupRe = regexp.MustCompile(`(?i)(<script|</script|javascript:|onerror\s*=|onload\s*=|onclick\s*=)`)

	allowedCheckTypes = map[string]bool{
		"non_empty":        true,
		"valid_svg":        true,
		"dt_safe_svg":      true,
		"bounds_check":     true,
		"contrast_min":     true,
		"object_count_min": true,
		"file_exists":      true,
		"sha256_recorded":  true,
	}
	allowedFailurePolicies = map[FailurePolicy]bool{
		"":                          true,
		FailurePolicyStop:           true,
		FailurePolicyContinue:       true,
		FailurePolicySkipDependents: true,
	}
	allowedConditionOps = map[ConditionOperator]bool{
		CondEquals:    true,
		CondNotEquals: true,
		CondIn:        true,
		CondNotIn:     true,
		CondExists:    true,
		CondTruthy:    true,
		CondGT:        true,
		CondGTE:       true,
		CondLT:        true,
		CondLTE:       true,
	}
)

// isSafeWorkflowID ensures workflow project/subproject/stage/task IDs match validIDRe
// and cannot collide with Windows reserved device names or trailing-dot path tricks (D-ASSURE-MED-01).
func isSafeWorkflowID(id string) bool {
	if !validIDRe.MatchString(id) {
		return false
	}
	if strings.HasSuffix(id, ".") || strings.HasSuffix(id, " ") || strings.HasPrefix(id, " ") {
		return false
	}
	stem := strings.ToUpper(id)
	if dot := strings.IndexByte(stem, '.'); dot >= 0 {
		stem = stem[:dot]
	}
	stem = strings.TrimRight(stem, " .")
	switch stem {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return false
	}
	return true
}

// IsSafeRelativePath ensures paths stay strictly inside the workspace with no traversal,
// absolute roots, Windows ADS/drive letters, trailing dot/space tricks, or reserved device names (D-HIGH-01 / D-ASSURE-MED-01).
func IsSafeRelativePath(p string) bool {
	if p == "" || p != strings.TrimSpace(p) {
		return false
	}
	if strings.HasPrefix(p, "/") || strings.HasPrefix(p, "\\") || strings.Contains(p, ":") {
		return false
	}
	for i := 0; i < len(p); i++ {
		if p[i] < 0x20 || p[i] == 0x7f {
			return false
		}
	}
	norm := strings.ReplaceAll(p, "\\", "/")
	realSegs := 0
	for _, seg := range strings.Split(norm, "/") {
		if seg == "" || seg == "." {
			continue
		}
		if seg == ".." {
			return false
		}
		if strings.HasPrefix(seg, " ") || strings.HasSuffix(seg, ".") || strings.HasSuffix(seg, " ") {
			return false
		}
		stem := strings.ToUpper(seg)
		if dot := strings.IndexByte(stem, '.'); dot >= 0 {
			stem = stem[:dot]
		}
		stem = strings.TrimRight(stem, " .")
		switch stem {
		case "CON", "PRN", "AUX", "NUL",
			"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
			"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
			return false
		}
		realSegs++
	}
	return realSegs > 0
}

// ValidateMasterScript validates a MasterScript together with any resolved ChildScripts (keyed by scriptRef)
// against the authoritative macro-language specification and live Go SkillCatalogue.
func ValidateMasterScript(ms *MasterScript, children map[string]*ChildScript) ValidationResult {
	return ValidateMasterScriptWithExtraSkills(ms, children, nil)
}

// ValidateMasterScriptWithExtraSkills validates a MasterScript against both built-in skills and
// dynamically registered project-scoped component skills ("component.use:<qualifiedName>").
func ValidateMasterScriptWithExtraSkills(ms *MasterScript, children map[string]*ChildScript, extraSkills map[string]SkillSpec) ValidationResult {
	var errs []ValidationError
	var warns []string
	const masterPath = "master.yaml"

	if ms == nil {
		errs = append(errs, ValidationError{
			ScriptPath: masterPath, Field: "master", Category: "schema", Code: "NIL_SCRIPT",
			Message: "master script is nil", Expected: "valid YAML or JSON MasterScript object",
		})
		return ValidationResult{SchemaVersion: SchemaVersion, Valid: false, Errors: errs}
	}

	if strings.TrimSpace(ms.SchemaVersion) != SchemaVersion {
		errs = append(errs, ValidationError{
			ScriptPath: masterPath, Field: "schemaVersion", Category: "compatibility", Code: "UNSUPPORTED_SCHEMA",
			Message:    fmt.Sprintf("unsupported macro schemaVersion %q", ms.SchemaVersion),
			Expected:   fmt.Sprintf("one of %v", SupportedSchemaVersions),
			Suggestion: fmt.Sprintf("Set schemaVersion to %q.", SchemaVersion),
		})
	}
	if !isSafeWorkflowID(ms.Project.ID) {
		errs = append(errs, ValidationError{
			ScriptPath: masterPath, Field: "project.id", Category: "schema", Code: "INVALID_ID",
			Message:    fmt.Sprintf("invalid project.id %q", ms.Project.ID),
			Expected:   validIDRe.String(),
			Suggestion: "Use alphanumeric characters, hyphens, underscores, or dots (1..64 chars).",
		})
	}
	if strings.TrimSpace(ms.Project.Name) == "" {
		errs = append(errs, ValidationError{
			ScriptPath: masterPath, Field: "project.name", Category: "schema", Code: "REQUIRED",
			Message: "project.name is required", Expected: "non-empty string",
		})
	}
	if strings.TrimSpace(ms.Project.Version) == "" {
		errs = append(errs, ValidationError{
			ScriptPath: masterPath, Field: "project.version", Category: "schema", Code: "REQUIRED",
			Message: "project.version is required", Expected: "semantic version string (e.g. '1.0.0')",
		})
	}
	if !allowedFailurePolicies[ms.FailurePolicy] {
		errs = append(errs, ValidationError{
			ScriptPath: masterPath, Field: "failurePolicy", Category: "schema", Code: "INVALID_POLICY",
			Message:    fmt.Sprintf("unsupported failurePolicy %q", ms.FailurePolicy),
			Expected:   "stop | continue | skip_dependents",
			Suggestion: "Use 'stop', 'continue', or 'skip_dependents'.",
		})
	}

	validateParamsMap(ms.Defaults, masterPath, "", "", "", "", "defaults", 0, &errs)

	assetMap := make(map[string]AssetRef, len(ms.Assets))
	for i, a := range ms.Assets {
		fPrefix := fmt.Sprintf("assets[%d]", i)
		if !isSafeWorkflowID(a.ID) {
			errs = append(errs, ValidationError{
				ScriptPath: masterPath, Field: fPrefix + ".id", Category: "asset", Code: "INVALID_ID",
				Message: fmt.Sprintf("invalid asset id %q", a.ID), Expected: validIDRe.String(),
			})
			continue
		}
		if _, dup := assetMap[a.ID]; dup {
			errs = append(errs, ValidationError{
				ScriptPath: masterPath, Field: fPrefix + ".id", Category: "asset", Code: "DUPLICATE_ASSET",
				Message: fmt.Sprintf("duplicate asset id %q", a.ID), Suggestion: "Give each declared asset a unique id.",
			})
		}
		if !IsSafeRelativePath(a.Path) {
			errs = append(errs, ValidationError{
				ScriptPath: masterPath, Field: fPrefix + ".path", Category: "security", Code: "UNSAFE_PATH",
				Message:    fmt.Sprintf("asset path %q must be a safe relative path inside assets/", a.Path),
				Expected:   "relative path without '..', leading '/', or drive letters",
				Suggestion: "Place the SVG file inside assets/ and reference it by relative filename (e.g. 'router.svg').",
			})
		}
		assetMap[a.ID] = a
	}

	if len(ms.Subprojects) == 0 {
		errs = append(errs, ValidationError{
			ScriptPath: masterPath, Field: "subprojects", Category: "schema", Code: "REQUIRED",
			Message: "at least one subproject is required", Expected: "non-empty array of SubprojectSpec",
		})
	}
	if len(ms.Subprojects) > MaxSubprojects {
		errs = append(errs, ValidationError{
			ScriptPath: masterPath, Field: "subprojects", Category: "schema", Code: "LIMIT_EXCEEDED",
			Message: fmt.Sprintf("subprojects count %d exceeds limit %d", len(ms.Subprojects), MaxSubprojects), Expected: fmt.Sprintf("1..%d", MaxSubprojects),
		})
	}

	seenSub := map[string]bool{}
	totalTasks := 0

	for _, sub := range ms.Subprojects {
		if !isSafeWorkflowID(sub.ID) {
			errs = append(errs, ValidationError{
				ScriptPath: masterPath, SubprojectID: sub.ID, Field: "subproject.id", Category: "schema", Code: "INVALID_ID",
				Message: fmt.Sprintf("invalid subproject id %q", sub.ID), Expected: validIDRe.String(),
			})
			continue
		}
		if seenSub[sub.ID] {
			errs = append(errs, ValidationError{
				ScriptPath: masterPath, SubprojectID: sub.ID, Field: "subproject.id", Category: "schema", Code: "DUPLICATE_ID",
				Message: fmt.Sprintf("duplicate subproject id %q", sub.ID),
			})
		}
		seenSub[sub.ID] = true

		if strings.TrimSpace(sub.Name) == "" {
			errs = append(errs, ValidationError{
				ScriptPath: masterPath, SubprojectID: sub.ID, Field: "subproject.name", Category: "schema", Code: "REQUIRED",
				Message: "subproject name is required",
			})
		}
		if len(sub.Stages) == 0 {
			errs = append(errs, ValidationError{
				ScriptPath: masterPath, SubprojectID: sub.ID, Field: "stages", Category: "schema", Code: "REQUIRED",
				Message: "subproject must contain at least one stage",
			})
		}
		if len(sub.Stages) > MaxStagesPerSubproject {
			errs = append(errs, ValidationError{
				ScriptPath: masterPath, SubprojectID: sub.ID, Field: "stages", Category: "schema", Code: "LIMIT_EXCEEDED",
				Message: fmt.Sprintf("stages count %d exceeds limit %d", len(sub.Stages), MaxStagesPerSubproject),
			})
		}

		subTheme := ResolveTheme(ms.Theme, sub.ThemeOverride)
		seenStage := map[string]bool{}
		for _, stg := range sub.Stages {
			if !isSafeWorkflowID(stg.ID) {
				errs = append(errs, ValidationError{
					ScriptPath: masterPath, SubprojectID: sub.ID, StageID: stg.ID, Field: "stage.id", Category: "schema", Code: "INVALID_ID",
					Message: fmt.Sprintf("invalid stage id %q", stg.ID), Expected: validIDRe.String(),
				})
				continue
			}
			if seenStage[stg.ID] {
				errs = append(errs, ValidationError{
					ScriptPath: masterPath, SubprojectID: sub.ID, StageID: stg.ID, Field: "stage.id", Category: "schema", Code: "DUPLICATE_ID",
					Message: fmt.Sprintf("duplicate stage id %q in subproject %q", stg.ID, sub.ID),
				})
			}
			seenStage[stg.ID] = true

			if !allowedFailurePolicies[stg.FailurePolicy] {
				errs = append(errs, ValidationError{
					ScriptPath: masterPath, SubprojectID: sub.ID, StageID: stg.ID, Field: "failurePolicy", Category: "schema", Code: "INVALID_POLICY",
					Message: fmt.Sprintf("unsupported stage failurePolicy %q", stg.FailurePolicy), Expected: "stop | continue | skip_dependents",
				})
			}
			if stg.When != nil {
				validateCondition(*stg.When, masterPath, sub.ID, stg.ID, "", &errs)
			}
			validateParamsMap(stg.ParamOverrides, masterPath, sub.ID, stg.ID, "", "", "paramOverrides", 0, &errs)

			type sourcedTask struct {
				spec       TaskSpec
				scriptPath string
				cDefaults  map[string]any
			}
			var effectiveTasks []sourcedTask

			if strings.TrimSpace(stg.ScriptRef) != "" {
				if !IsSafeRelativePath(stg.ScriptRef) {
					errs = append(errs, ValidationError{
						ScriptPath: masterPath, SubprojectID: sub.ID, StageID: stg.ID, Field: "scriptRef", Category: "security", Code: "UNSAFE_PATH",
						Message:    fmt.Sprintf("scriptRef %q must be a safe relative path", stg.ScriptRef),
						Expected:   "relative path under scripts/ without '..'",
						Suggestion: "Place child scripts inside scripts/ (e.g. 'scripts/main-menu.yaml').",
					})
				} else if children != nil {
					cs, ok := children[stg.ScriptRef]
					if !ok || cs == nil {
						errs = append(errs, ValidationError{
							ScriptPath: masterPath, SubprojectID: sub.ID, StageID: stg.ID, Field: "scriptRef", Category: "schema", Code: "MISSING_SCRIPT",
							Message:    fmt.Sprintf("referenced child script %q was not found", stg.ScriptRef),
							Suggestion: fmt.Sprintf("Create %q or supply it in childScripts during validation.", stg.ScriptRef),
						})
					} else {
						csRes := ValidateChildScript(cs, stg.ScriptRef, sub.ID, stg.ID)
						errs = append(errs, csRes.Errors...)
						for _, ct := range cs.Tasks {
							effectiveTasks = append(effectiveTasks, sourcedTask{spec: ct, scriptPath: stg.ScriptRef, cDefaults: cs.Defaults})
						}
					}
				}
			}
			for _, it := range stg.Tasks {
				effectiveTasks = append(effectiveTasks, sourcedTask{spec: it, scriptPath: masterPath})
			}

			if len(effectiveTasks) == 0 && (strings.TrimSpace(stg.ScriptRef) == "" || children != nil) {
				errs = append(errs, ValidationError{
					ScriptPath: masterPath, SubprojectID: sub.ID, StageID: stg.ID, Field: "tasks", Category: "schema", Code: "REQUIRED",
					Message: "stage must declare at least one task (inline or via scriptRef)",
				})
			}

			seenTask := map[string]bool{}
			for _, st := range effectiveTasks {
				tsk := st.spec
				totalTasks++
				if totalTasks > MaxTasksTotal {
					errs = append(errs, ValidationError{
						ScriptPath: st.scriptPath, SubprojectID: sub.ID, StageID: stg.ID, TaskID: tsk.ID, Field: "tasks", Category: "schema", Code: "LIMIT_EXCEEDED",
						Message: fmt.Sprintf("total task count exceeds limit %d", MaxTasksTotal), Expected: fmt.Sprintf("<= %d tasks", MaxTasksTotal),
					})
					break
				}
				if !isSafeWorkflowID(tsk.ID) {
					errs = append(errs, ValidationError{
						ScriptPath: st.scriptPath, SubprojectID: sub.ID, StageID: stg.ID, TaskID: tsk.ID, Field: "task.id", Category: "schema", Code: "INVALID_ID",
						Message: fmt.Sprintf("invalid task id %q", tsk.ID), Expected: validIDRe.String(),
					})
					continue
				}
				if seenTask[tsk.ID] {
					errs = append(errs, ValidationError{
						ScriptPath: st.scriptPath, SubprojectID: sub.ID, StageID: stg.ID, TaskID: tsk.ID, Field: "task.id", Category: "schema", Code: "DUPLICATE_ID",
						Message: fmt.Sprintf("duplicate task id %q in stage %q", tsk.ID, stg.ID),
					})
				}
				seenTask[tsk.ID] = true

				resolvedParams := ResolveTaskParams(ms.Defaults, st.cDefaults, stg.ParamOverrides, tsk.Params, subTheme, assetMap)
				validateTaskSpec(tsk, resolvedParams, st.scriptPath, sub.ID, stg.ID, assetMap, extraSkills, &errs)
				if strings.HasPrefix(strings.TrimSpace(tsk.OutputPath), "outputs/") {
					warns = append(warns, fmt.Sprintf("task %s/%s/%s outputPath %q begins with 'outputs/' (already nested under outputs/<subproject>/<stage>/<task>/vN/); prefer %q for new scripts", sub.ID, stg.ID, tsk.ID, tsk.OutputPath, strings.TrimPrefix(strings.TrimSpace(tsk.OutputPath), "outputs/")))
				}
			}
		}
	}

	if len(errs) == 0 {
		if _, gErrs := BuildGraph(ms, children); len(gErrs) > 0 {
			for i := range gErrs {
				if gErrs[i].Category == "" {
					gErrs[i].Category = "dependency"
				}
			}
			errs = append(errs, gErrs...)
		}
	}

	return ValidationResult{
		SchemaVersion: SchemaVersion,
		Valid:         len(errs) == 0,
		Errors:        errs,
		Warnings:      warns,
	}
}

// ValidateChildScript validates a standalone ChildScript's metadata and defaults.
func ValidateChildScript(cs *ChildScript, scriptPath, subID, stgID string) ValidationResult {
	if scriptPath == "" {
		scriptPath = "child.yaml"
	}
	var errs []ValidationError
	if cs == nil {
		errs = append(errs, ValidationError{ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, Field: "childScript", Category: "schema", Code: "NIL_SCRIPT", Message: "child script is nil"})
		return ValidationResult{SchemaVersion: SchemaVersion, Valid: false, Errors: errs}
	}
	if strings.TrimSpace(cs.SchemaVersion) != SchemaVersion {
		errs = append(errs, ValidationError{
			ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, Field: "schemaVersion", Category: "compatibility", Code: "UNSUPPORTED_SCHEMA",
			Message: fmt.Sprintf("child script schemaVersion must be %q, got %q", SchemaVersion, cs.SchemaVersion), Expected: SchemaVersion,
		})
	}
	if !isSafeWorkflowID(cs.ID) {
		errs = append(errs, ValidationError{
			ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, Field: "id", Category: "schema", Code: "INVALID_ID",
			Message: fmt.Sprintf("invalid child script id %q", cs.ID), Expected: validIDRe.String(),
		})
	}
	if strings.TrimSpace(cs.Version) == "" {
		errs = append(errs, ValidationError{
			ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, Field: "version", Category: "schema", Code: "REQUIRED",
			Message: "child script version is required", Expected: "semantic version string (e.g. '1.0.0')",
		})
	}
	if len(cs.Tasks) == 0 {
		errs = append(errs, ValidationError{
			ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, Field: "tasks", Category: "schema", Code: "REQUIRED",
			Message: "child script must contain at least one task",
		})
	}
	validateParamsMap(cs.Defaults, scriptPath, subID, stgID, "", "", "defaults", 0, &errs)
	return ValidationResult{SchemaVersion: SchemaVersion, Valid: len(errs) == 0, Errors: errs}
}

func validateCondition(cond ConditionSpec, scriptPath, subID, stgID, tskID string, errs *[]ValidationError) {
	field := strings.TrimSpace(cond.Field)
	if !strings.HasPrefix(field, "theme.") && !strings.HasPrefix(field, "params.") && !strings.HasPrefix(field, "capability.") {
		*errs = append(*errs, ValidationError{
			ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tskID,
			Field: "when.field", Category: "condition", Code: "DISALLOWED_CONDITION_FIELD",
			Message:    fmt.Sprintf("condition field %q is not in allowlisted namespaces", cond.Field),
			Expected:   "theme.* | params.* | capability.*",
			Suggestion: "Reference an allowlisted declarative field such as 'theme.name', 'params.enabled', or 'capability.ffmpeg'.",
		})
	}
	if !allowedConditionOps[cond.Operator] {
		*errs = append(*errs, ValidationError{
			ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tskID,
			Field: "when.operator", Category: "condition", Code: "INVALID_CONDITION_OPERATOR",
			Message:  fmt.Sprintf("unsupported condition operator %q", cond.Operator),
			Expected: "equals | not_equals | in | not_in | exists | truthy | gt | gte | lt | lte",
		})
	}
}

func validateTaskSpec(tsk TaskSpec, resolvedParams map[string]any, scriptPath, subID, stgID string, assets map[string]AssetRef, extraSkills map[string]SkillSpec, errs *[]ValidationError) {
	skill := strings.TrimSpace(tsk.Skill)
	if skill == "" {
		*errs = append(*errs, ValidationError{
			ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tsk.ID,
			Field: "skill", Category: "schema", Code: "REQUIRED",
			Message:    "task skill is required",
			Expected:   fmt.Sprintf("one of %v", SkillIDs()),
			Suggestion: "Query GET /api/workflow/v1/skills to inspect available Studio skills.",
		})
		return
	}
	if forbiddenSkillRe.MatchString(skill) {
		*errs = append(*errs, ValidationError{
			ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tsk.ID, SkillID: skill,
			Field: "skill", Category: "security", Code: "FORBIDDEN_SKILL",
			Message:    fmt.Sprintf("skill %q is forbidden: arbitrary OS, shell, or network commands are not permitted", skill),
			Expected:   fmt.Sprintf("registered Studio visual skill: %s", strings.Join(SkillIDs(), ", ")),
			Suggestion: "Replace with a registered SVG Animator visual skill from /api/workflow/v1/skills.",
		})
		return
	}

	spec, exists := GetSkill(skill)
	if !exists && extraSkills != nil {
		spec, exists = extraSkills[skill]
	}
	// Also permit dynamic component.use:<qualifiedName> defined earlier in the same workflow even before workspace persistence
	isInlineDynamicComponent := !exists && strings.HasPrefix(skill, "component.use:") && len(strings.TrimPrefix(skill, "component.use:")) > 0
	if !exists && !isInlineDynamicComponent {
		*errs = append(*errs, ValidationError{
			ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tsk.ID, SkillID: skill,
			Field: "skill", Category: "schema", Code: "UNKNOWN_SKILL",
			Message:    fmt.Sprintf("skill %q is not registered in the Studio Skill Catalogue", skill),
			Expected:   strings.Join(SkillIDs(), ", "),
			Suggestion: "Query GET /api/workflow/v1/skills for supported visual skill identifiers and examples.",
		})
	}

	if tsk.When != nil {
		validateCondition(*tsk.When, scriptPath, subID, stgID, tsk.ID, errs)
	}
	if !allowedFailurePolicies[tsk.FailurePolicy] {
		*errs = append(*errs, ValidationError{
			ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tsk.ID, SkillID: skill,
			Field: "failurePolicy", Category: "schema", Code: "INVALID_POLICY",
			Message: fmt.Sprintf("unsupported task failurePolicy %q", tsk.FailurePolicy), Expected: "stop | continue | skip_dependents",
		})
	}
	if strings.TrimSpace(tsk.OutputPath) != "" && !IsSafeRelativePath(tsk.OutputPath) {
		*errs = append(*errs, ValidationError{
			ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tsk.ID, SkillID: skill,
			Field: "outputPath", Category: "security", Code: "UNSAFE_PATH",
			Message:    fmt.Sprintf("outputPath %q must be a safe relative filename", tsk.OutputPath),
			Expected:   "relative filename without '..', leading '/', or drive letters",
			Suggestion: "Use a simple relative path such as 'router-widget.svg'.",
		})
	}
	for _, aid := range tsk.AssetRefs {
		if _, ok := assets[aid]; !ok {
			*errs = append(*errs, ValidationError{
				ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tsk.ID, SkillID: skill,
				Field: "assetRefs", Category: "asset", Code: "UNKNOWN_ASSET",
				Message:    fmt.Sprintf("referenced asset %q is not declared in master script assets", aid),
				Suggestion: fmt.Sprintf("Declare asset id %q under the master script 'assets' list and place its SVG file in assets/.", aid),
			})
		}
	}
	for i, chk := range tsk.Validations {
		if !allowedCheckTypes[strings.TrimSpace(chk.Type)] {
			*errs = append(*errs, ValidationError{
				ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tsk.ID, SkillID: skill,
				Field: fmt.Sprintf("validations[%d].type", i), Category: "schema", Code: "UNKNOWN_VALIDATION",
				Message:  fmt.Sprintf("unsupported validation check type %q", chk.Type),
				Expected: "non_empty | valid_svg | bounds_check | contrast_min | object_count_min | file_exists | sha256_recorded",
			})
		}
	}

	// Scan raw task params for security / credential / depth violations
	validateParamsMap(tsk.Params, scriptPath, subID, stgID, tsk.ID, skill, "params", 0, errs)

	// Validate resolved task parameters against the authoritative SkillSpec schema
	if exists {
		validateSkillParameters(spec, resolvedParams, assets, scriptPath, subID, stgID, tsk.ID, errs)
	}
}

// ValidateSkillParams validates a merged parameter map (including single-run ParamOverrides)
// against the authoritative SkillSpec schema and returns any validation errors.
func ValidateSkillParams(skillID string, resolved map[string]any, assets map[string]AssetRef, extraSkills map[string]SkillSpec) []ValidationError {
	spec, ok := GetSkill(skillID)
	if !ok && extraSkills != nil {
		spec, ok = extraSkills[skillID]
	}
	if !ok {
		return nil
	}
	var errs []ValidationError
	validateParamsMap(resolved, "", "", "", "", skillID, "params", 0, &errs)
	validateSkillParameters(spec, resolved, assets, "", "", "", "", &errs)
	return errs
}

func validateSkillParameters(spec SkillSpec, resolved map[string]any, assets map[string]AssetRef, scriptPath, subID, stgID, tskID string, errs *[]ValidationError) {
	known := make(map[string]ParameterSchema, len(spec.Parameters))
	for _, ps := range spec.Parameters {
		known[ps.Name] = ps
		val, present := resolved[ps.Name]
		if !present || val == nil {
			if ps.Required {
				*errs = append(*errs, ValidationError{
					ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tskID, SkillID: spec.ID,
					Field: "params." + ps.Name, Parameter: ps.Name, Category: "parameter", Code: "MISSING_REQUIRED_PARAM",
					Message:    fmt.Sprintf("skill %q requires parameter %q", spec.ID, ps.Name),
					Expected:   describeExpectedParam(ps),
					Suggestion: fmt.Sprintf("Supply 'params.%s' (%s).", ps.Name, ps.Description),
				})
			}
			continue
		}
		checkParamConstraint(spec.ID, ps, val, scriptPath, subID, stgID, tskID, errs)
	}

	// Specifically check assetId on asset.place_svg against declared master assets
	if spec.ID == "asset.place_svg" {
		if rawID, ok := resolved["assetId"].(string); ok && rawID != "" {
			if _, declared := assets[rawID]; !declared {
				*errs = append(*errs, ValidationError{
					ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tskID, SkillID: spec.ID,
					Field: "params.assetId", Parameter: "assetId", Category: "asset", Code: "UNKNOWN_ASSET",
					Message:    fmt.Sprintf("params.assetId %q is not declared in master script assets", rawID),
					Suggestion: fmt.Sprintf("Declare asset %q in master script 'assets' before placing it.", rawID),
				})
			}
		}
	}

	// Specifically check compiled Go applet contract for applet.invoke
	if spec.ID == "applet.invoke" {
		rawAppletID, _ := resolved["applet"].(string)
		trimmedAppletID := strings.TrimSpace(rawAppletID)
		if trimmedAppletID != "" && !strings.Contains(trimmedAppletID, "${") {
			if _, aok := applets.DefaultRegistry().Get(trimmedAppletID); !aok {
				*errs = append(*errs, ValidationError{
					ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tskID, SkillID: spec.ID,
					Field: "params.applet", Parameter: "applet", Category: "parameter", Code: "APPLET_NOT_FOUND",
					Message:    fmt.Sprintf("compiled applet %q is not registered", trimmedAppletID),
					Suggestion: "Inspect GET /api/agent/v1/applets for registered compiled Go applets.",
				})
			} else if rawAppletParams, hasP := resolved["params"].(map[string]any); hasP {
				concreteParams := make(map[string]any, len(rawAppletParams))
				hasTemplatedThreshold := false
				for pk, pv := range rawAppletParams {
					if ps, ok := pv.(string); ok && strings.Contains(ps, "${") {
						// Unresolved theme/asset tokens inside params were already reported once by checkParamConstraint(ParamObject).
						if pk == "warnThreshold" || pk == "critThreshold" {
							hasTemplatedThreshold = true
						}
						continue
					}
					concreteParams[pk] = pv
				}
				// In update mode, a partial override of only warnThreshold OR critThreshold merges against
				// the existing instance at execution time rather than the default sibling threshold (C-15),
				// while still validating the single supplied threshold against the target applet's manifest spec (C-SEC-09 / C-REV-04).
				modeStr, _ := resolved["mode"].(string)
				warnVal, hasWarn := concreteParams["warnThreshold"]
				critVal, hasCrit := concreteParams["critThreshold"]
				if hasTemplatedThreshold || (strings.EqualFold(strings.TrimSpace(modeStr), "update") && (hasWarn != hasCrit)) {
					manifest, hasManifest := applets.DefaultRegistry().Manifest(trimmedAppletID)
					paramSpecs := make(map[string]applets.ParameterSpec)
					if hasManifest {
						for _, ps := range manifest.Parameters {
							paramSpecs[ps.Name] = ps
						}
					}
					for _, pair := range []struct {
						name string
						val  any
						ok   bool
					}{{"warnThreshold", warnVal, hasWarn}, {"critThreshold", critVal, hasCrit}} {
						if !pair.ok {
							continue
						}
						pSpec, knownParam := paramSpecs[pair.name]
						if hasManifest && !knownParam {
							*errs = append(*errs, ValidationError{
								ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tskID, SkillID: spec.ID,
								Field: "params.params." + pair.name, Parameter: pair.name, Category: "parameter", Code: "INVALID_APPLET_PARAMS",
								Message:    fmt.Sprintf("applet %q does not support parameter %q", trimmedAppletID, pair.name),
								Suggestion: fmt.Sprintf("Inspect GET /api/agent/v1/applets/%s for valid parameters.", trimmedAppletID),
							})
							continue
						}
						minV, maxV := 0.0, 100.0
						if knownParam && pSpec.Min != nil {
							minV = *pSpec.Min
						}
						if knownParam && pSpec.Max != nil {
							maxV = *pSpec.Max
						}
						num, isNum := toFloat64(pair.val)
						if !isNum || math.IsNaN(num) || math.IsInf(num, 0) || num < minV || num > maxV {
							*errs = append(*errs, ValidationError{
								ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tskID, SkillID: spec.ID,
								Field: "params.params." + pair.name, Parameter: pair.name, Category: "parameter", Code: "INVALID_APPLET_PARAMS",
								Message:    fmt.Sprintf("applet parameter %q must be a finite number in [%v, %v]", pair.name, minV, maxV),
								Suggestion: fmt.Sprintf("Inspect GET /api/agent/v1/applets/%s for typed parameter constraints.", trimmedAppletID),
							})
						}
					}
					delete(concreteParams, "warnThreshold")
					delete(concreteParams, "critThreshold")
				}
				if len(concreteParams) > 0 {
					if _, aerr := applets.DefaultRegistry().Validate(trimmedAppletID, concreteParams); aerr != nil {
						*errs = append(*errs, ValidationError{
							ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tskID, SkillID: spec.ID,
							Field: "params.params", Parameter: "params", Category: "parameter", Code: "INVALID_APPLET_PARAMS",
							Message:    aerr.Error(),
							Suggestion: fmt.Sprintf("Inspect GET /api/agent/v1/applets/%s for typed parameter constraints.", trimmedAppletID),
						})
					}
				}
			}
		}
	}

	// Reject unknown parameters on explicitly authored task params so typos don't fail silently
	for k := range resolved {
		if _, ok := known[k]; !ok {
			allowedNames := make([]string, 0, len(spec.Parameters))
			for _, ps := range spec.Parameters {
				allowedNames = append(allowedNames, ps.Name)
			}
			*errs = append(*errs, ValidationError{
				ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tskID, SkillID: spec.ID,
				Field: "params." + k, Parameter: k, Category: "parameter", Code: "UNKNOWN_PARAMETER",
				Message:    fmt.Sprintf("parameter %q is not supported by skill %q", k, spec.ID),
				Expected:   strings.Join(allowedNames, ", "),
				Suggestion: fmt.Sprintf("Inspect GET /api/workflow/v1/skills/%s for valid parameters.", spec.ID),
			})
		}
	}
}

func checkParamConstraint(skillID string, ps ParameterSchema, val any, scriptPath, subID, stgID, tskID string, errs *[]ValidationError) {
	field := "params." + ps.Name
	switch ps.Type {
	case ParamString:
		s, ok := val.(string)
		if !ok {
			*errs = append(*errs, ValidationError{
				ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tskID, SkillID: skillID,
				Field: field, Parameter: ps.Name, Category: "parameter", Code: "INVALID_TYPE",
				Message: fmt.Sprintf("parameter %q must be a string", ps.Name), Expected: describeExpectedParam(ps),
			})
			return
		}
		if strings.Contains(s, "${") {
			*errs = append(*errs, ValidationError{
				ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tskID, SkillID: skillID,
				Field: field, Parameter: ps.Name, Category: "parameter", Code: "UNRESOLVED_THEME_TOKEN",
				Message:    fmt.Sprintf("unresolved theme/asset token %q in string parameter %q", s, ps.Name),
				Expected:   "defined ${theme.palette.<key>}, ${theme.backgrounds.<key>}, or ${asset.<id>} token",
				Suggestion: "Define the referenced key under master script theme or assets.",
			})
			return
		}
		if len(ps.Enum) > 0 {
			found := false
			for _, e := range ps.Enum {
				if s == e {
					found = true
					break
				}
			}
			if !found {
				*errs = append(*errs, ValidationError{
					ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tskID, SkillID: skillID,
					Field: field, Parameter: ps.Name, Category: "parameter", Code: "INVALID_ENUM",
					Message:    fmt.Sprintf("value %q is not valid for parameter %q", s, ps.Name),
					Expected:   strings.Join(ps.Enum, " | "),
					Suggestion: fmt.Sprintf("Choose one of: %s.", strings.Join(ps.Enum, ", ")),
				})
			}
		}

	case ParamColor:
		s, ok := val.(string)
		if !ok {
			*errs = append(*errs, ValidationError{
				ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tskID, SkillID: skillID,
				Field: field, Parameter: ps.Name, Category: "parameter", Code: "INVALID_TYPE",
				Message: fmt.Sprintf("colour parameter %q must be a string", ps.Name), Expected: "CSS hex colour (e.g. '#38bdf8') or ${theme.palette.<token>}",
			})
			return
		}
		if strings.Contains(s, "${") {
			*errs = append(*errs, ValidationError{
				ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tskID, SkillID: skillID,
				Field: field, Parameter: ps.Name, Category: "parameter", Code: "UNRESOLVED_THEME_TOKEN",
				Message:    fmt.Sprintf("unresolved theme/asset token %q in colour parameter %q", s, ps.Name),
				Expected:   "defined ${theme.palette.<key>} token or hex colour",
				Suggestion: "Define the referenced key under master script theme.palette or supply a hex colour like '#38bdf8'.",
			})
			return
		}
		if !hexColorRe.MatchString(strings.TrimSpace(s)) {
			*errs = append(*errs, ValidationError{
				ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tskID, SkillID: skillID,
				Field: field, Parameter: ps.Name, Category: "parameter", Code: "INVALID_COLOR",
				Message:    fmt.Sprintf("invalid hex colour %q for parameter %q", s, ps.Name),
				Expected:   "#RGB, #RRGGBB, or #RRGGBBAA",
				Suggestion: "Use a valid CSS hex colour string (e.g. '#0f172a').",
			})
		}

	case ParamNumber, ParamInteger:
		num, ok := toFloat64(val)
		if !ok || math.IsNaN(num) || math.IsInf(num, 0) {
			*errs = append(*errs, ValidationError{
				ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tskID, SkillID: skillID,
				Field: field, Parameter: ps.Name, Category: "parameter", Code: "INVALID_TYPE",
				Message: fmt.Sprintf("parameter %q must be a %s", ps.Name, ps.Type), Expected: describeExpectedParam(ps),
			})
			return
		}
		if ps.Type == ParamInteger && math.Trunc(num) != num {
			*errs = append(*errs, ValidationError{
				ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tskID, SkillID: skillID,
				Field: field, Parameter: ps.Name, Category: "parameter", Code: "INVALID_TYPE",
				Message: fmt.Sprintf("parameter %q must be an integer, got %v", ps.Name, num), Expected: describeExpectedParam(ps),
			})
		}
		if ps.Min != nil && num < *ps.Min {
			*errs = append(*errs, ValidationError{
				ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tskID, SkillID: skillID,
				Field: field, Parameter: ps.Name, Category: "parameter", Code: "OUT_OF_RANGE",
				Message:    fmt.Sprintf("parameter %q value %v is below minimum %v", ps.Name, num, *ps.Min),
				Expected:   describeExpectedParam(ps),
				Suggestion: fmt.Sprintf("Set %q >= %v.", ps.Name, *ps.Min),
			})
		}
		if ps.Max != nil && num > *ps.Max {
			*errs = append(*errs, ValidationError{
				ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tskID, SkillID: skillID,
				Field: field, Parameter: ps.Name, Category: "parameter", Code: "OUT_OF_RANGE",
				Message:    fmt.Sprintf("parameter %q value %v exceeds maximum %v", ps.Name, num, *ps.Max),
				Expected:   describeExpectedParam(ps),
				Suggestion: fmt.Sprintf("Set %q <= %v.", ps.Name, *ps.Max),
			})
		}

	case ParamBoolean:
		if _, ok := val.(bool); !ok {
			*errs = append(*errs, ValidationError{
				ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tskID, SkillID: skillID,
				Field: field, Parameter: ps.Name, Category: "parameter", Code: "INVALID_TYPE",
				Message: fmt.Sprintf("parameter %q must be a boolean (true or false)", ps.Name), Expected: "boolean",
			})
		}

	case ParamArray:
		arr, ok := val.([]any)
		if !ok {
			*errs = append(*errs, ValidationError{
				ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tskID, SkillID: skillID,
				Field: field, Parameter: ps.Name, Category: "parameter", Code: "INVALID_TYPE",
				Message: fmt.Sprintf("parameter %q must be an array", ps.Name), Expected: "array",
			})
			return
		}
		if tok, found := findUnresolvedTokenInValue(arr); found {
			*errs = append(*errs, ValidationError{
				ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tskID, SkillID: skillID,
				Field: field, Parameter: ps.Name, Category: "parameter", Code: "UNRESOLVED_THEME_TOKEN",
				Message:    fmt.Sprintf("unresolved theme/asset token %q inside array parameter %q", tok, ps.Name),
				Expected:   "defined ${theme.palette.<key>}, ${theme.backgrounds.<key>}, or ${asset.<id>} token",
				Suggestion: "Define the referenced key under master script theme or assets.",
			})
		}

	case ParamObject:
		obj, ok := val.(map[string]any)
		if !ok {
			*errs = append(*errs, ValidationError{
				ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tskID, SkillID: skillID,
				Field: field, Parameter: ps.Name, Category: "parameter", Code: "INVALID_TYPE",
				Message: fmt.Sprintf("parameter %q must be an object", ps.Name), Expected: "object",
			})
			return
		}
		if tok, found := findUnresolvedTokenInValue(obj); found {
			*errs = append(*errs, ValidationError{
				ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tskID, SkillID: skillID,
				Field: field, Parameter: ps.Name, Category: "parameter", Code: "UNRESOLVED_THEME_TOKEN",
				Message:    fmt.Sprintf("unresolved theme/asset token %q inside object parameter %q", tok, ps.Name),
				Expected:   "defined ${theme.palette.<key>}, ${theme.backgrounds.<key>}, or ${asset.<id>} token",
				Suggestion: "Define the referenced key under master script theme or assets.",
			})
		}
	}
}

func findUnresolvedTokenInValue(v any) (string, bool) {
	switch tv := v.(type) {
	case string:
		if strings.Contains(tv, "${") {
			return tv, true
		}
	case []any:
		for _, elem := range tv {
			if tok, ok := findUnresolvedTokenInValue(elem); ok {
				return tok, true
			}
		}
	case map[string]any:
		for _, elem := range tv {
			if tok, ok := findUnresolvedTokenInValue(elem); ok {
				return tok, true
			}
		}
	}
	return "", false
}

func describeExpectedParam(ps ParameterSchema) string {
	parts := []string{string(ps.Type)}
	if len(ps.Enum) > 0 {
		parts = append(parts, fmt.Sprintf("enum[%s]", strings.Join(ps.Enum, "|")))
	}
	if ps.Min != nil && ps.Max != nil {
		parts = append(parts, fmt.Sprintf("range[%v..%v]", *ps.Min, *ps.Max))
	} else if ps.Min != nil {
		parts = append(parts, fmt.Sprintf("min[%v]", *ps.Min))
	} else if ps.Max != nil {
		parts = append(parts, fmt.Sprintf("max[%v]", *ps.Max))
	}
	return strings.Join(parts, " ")
}

func toFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case int32:
		return float64(n), true
	case uint:
		return float64(n), true
	case uint64:
		return float64(n), true
	default:
		return 0, false
	}
}

func validateParamsMap(m map[string]any, scriptPath, subID, stgID, tskID, skillID, prefix string, depth int, errs *[]ValidationError) {
	if len(m) == 0 {
		return
	}
	if depth > MaxParamDepth {
		*errs = append(*errs, ValidationError{
			ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tskID, SkillID: skillID,
			Field: prefix, Category: "security", Code: "DEPTH_EXCEEDED",
			Message: fmt.Sprintf("parameter nesting depth exceeds limit %d", MaxParamDepth), Expected: fmt.Sprintf("depth <= %d", MaxParamDepth),
		})
		return
	}
	for k, v := range m {
		field := prefix + "." + k
		if forbiddenSecretRe.MatchString(k) {
			*errs = append(*errs, ValidationError{
				ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tskID, SkillID: skillID,
				Field: field, Parameter: k, Category: "security", Code: "FORBIDDEN_CREDENTIAL",
				Message:    fmt.Sprintf("credential-like key %q is forbidden in workflow scripts and workspaces", k),
				Suggestion: "Remove secrets from workflow scripts; Studio credentials must be managed via OS Credential Manager.",
			})
			continue
		}
		validateParamValue(v, scriptPath, subID, stgID, tskID, skillID, field, depth+1, errs)
	}
}

func validateParamValue(v any, scriptPath, subID, stgID, tskID, skillID, field string, depth int, errs *[]ValidationError) {
	if depth > MaxParamDepth {
		*errs = append(*errs, ValidationError{
			ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tskID, SkillID: skillID,
			Field: field, Category: "security", Code: "DEPTH_EXCEEDED",
			Message: fmt.Sprintf("parameter nesting depth exceeds limit %d", MaxParamDepth),
		})
		return
	}
	switch val := v.(type) {
	case string:
		if forbiddenMarkupRe.MatchString(val) {
			*errs = append(*errs, ValidationError{
				ScriptPath: scriptPath, SubprojectID: subID, StageID: stgID, TaskID: tskID, SkillID: skillID,
				Field: field, Category: "security", Code: "FORBIDDEN_SCRIPT_CONTENT",
				Message:    "embedded <script> tags or JavaScript event handlers are forbidden",
				Suggestion: "Use declarative Studio animation parameters instead of executable script strings.",
			})
		}
	case map[string]any:
		validateParamsMap(val, scriptPath, subID, stgID, tskID, skillID, field, depth, errs)
	case []any:
		for i, item := range val {
			validateParamValue(item, scriptPath, subID, stgID, tskID, skillID, fmt.Sprintf("%s[%d]", field, i), depth+1, errs)
		}
	}
}

// ResolveTheme merges an optional subproject ThemeConfig override onto the global theme without mutating either input.
func ResolveTheme(global ThemeConfig, override *ThemeConfig) ThemeConfig {
	out := ThemeConfig{
		Name:              global.Name,
		Version:           global.Version,
		Palette:           cloneStrMap(global.Palette),
		Typography:        cloneAnyMap(global.Typography),
		Spacing:           cloneAnyMap(global.Spacing),
		ShapeStyle:        cloneAnyMap(global.ShapeStyle),
		Backgrounds:       cloneStrMap(global.Backgrounds),
		AnimationDefaults: cloneAnyMap(global.AnimationDefaults),
		WidgetStyle:       cloneAnyMap(global.WidgetStyle),
		IconNaming:        cloneStrMap(global.IconNaming),
	}
	if override == nil {
		return out
	}
	if override.Name != "" {
		out.Name = override.Name
	}
	if override.Version != "" {
		out.Version = override.Version
	}
	for k, v := range override.Palette {
		out.Palette[k] = v
	}
	for k, v := range override.Typography {
		out.Typography[k] = v
	}
	for k, v := range override.Spacing {
		out.Spacing[k] = v
	}
	for k, v := range override.ShapeStyle {
		out.ShapeStyle[k] = v
	}
	for k, v := range override.Backgrounds {
		out.Backgrounds[k] = v
	}
	for k, v := range override.AnimationDefaults {
		out.AnimationDefaults[k] = v
	}
	for k, v := range override.WidgetStyle {
		out.WidgetStyle[k] = v
	}
	for k, v := range override.IconNaming {
		out.IconNaming[k] = v
	}
	return out
}

func deepMergeParamValue(dst, src any) any {
	srcMap, srcOK := src.(map[string]any)
	if !srcOK {
		return src
	}
	dstMap, dstOK := dst.(map[string]any)
	if !dstOK || dstMap == nil {
		cp := make(map[string]any, len(srcMap))
		for k, v := range srcMap {
			cp[k] = deepMergeParamValue(nil, v)
		}
		return cp
	}
	out := make(map[string]any, len(dstMap)+len(srcMap))
	for k, v := range dstMap {
		out[k] = deepMergeParamValue(nil, v)
	}
	for k, v := range srcMap {
		out[k] = deepMergeParamValue(out[k], v)
	}
	return out
}

// ResolveTaskParams merges masterDefaults -> childDefaults -> stageOverrides -> taskParams
// (deep-merging nested object maps such as applet.invoke params) and interpolates
// ${theme.palette.<key>}, ${theme.backgrounds.<key>}, and ${asset.<id>} tokens.
func ResolveTaskParams(masterDefaults, childDefaults, stageOverrides, taskParams map[string]any, theme ThemeConfig, assets map[string]AssetRef) map[string]any {
	merged := make(map[string]any)
	for _, layer := range []map[string]any{masterDefaults, childDefaults, stageOverrides, taskParams} {
		for k, v := range layer {
			merged[k] = deepMergeParamValue(merged[k], v)
		}
	}
	for k, v := range merged {
		merged[k] = interpolateValue(v, theme, assets)
	}
	return merged
}

func interpolateValue(v any, theme ThemeConfig, assets map[string]AssetRef) any {
	switch val := v.(type) {
	case string:
		return templateVarRe.ReplaceAllStringFunc(val, func(match string) string {
			expr := match[2 : len(match)-1]
			switch {
			case strings.HasPrefix(expr, "theme.palette."):
				key := strings.TrimPrefix(expr, "theme.palette.")
				if rep, ok := theme.Palette[key]; ok {
					return rep
				}
			case strings.HasPrefix(expr, "theme.backgrounds."):
				key := strings.TrimPrefix(expr, "theme.backgrounds.")
				if rep, ok := theme.Backgrounds[key]; ok {
					return rep
				}
			case strings.HasPrefix(expr, "asset."):
				id := strings.TrimPrefix(expr, "asset.")
				if ref, ok := assets[id]; ok {
					return ref.Path
				}
			}
			return match
		})
	case map[string]any:
		cp := make(map[string]any, len(val))
		for k, sub := range val {
			cp[k] = interpolateValue(sub, theme, assets)
		}
		return cp
	case []any:
		cp := make([]any, len(val))
		for i, item := range val {
			cp[i] = interpolateValue(item, theme, assets)
		}
		return cp
	default:
		return v
	}
}

func cloneStrMap(src map[string]string) map[string]string {
	out := make(map[string]string, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

func cloneAnyMap(src map[string]any) map[string]any {
	out := make(map[string]any, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}
