# Reusable Components, Themes & Shared Libraries

- **Purpose:** Authoring, nesting, parameterising, overriding, versioning, and sharing reusable SVG components and theme token sets across scenes and workflow projects.
- **Status:** `VERIFIED` (Stage 16F Component Builder feature-frozen; Stages 22–24 parametric/nested/shared libraries merged on `main`).
- **Ownership:** `pkg/engine/scene/` (`component.go`, `component_builder.go`, `composite.go`, `theme.go`), `internal/db/components.go`, `internal/web/components_api.go`, `internal/workflow/library.go`.
- **Entrypoints:** `internal/web/components_api.go` (`/api/components*`), `internal/web/workflow_handlers.go` (`/api/workflow/v1/libraries*`), workflow skills (`assembly.create`, `component.define`, `component.instantiate`, `component.nest`, `component.layout_apply`, `component.resize`, `component.state_define`, `component.state_apply`, `component.override_set`, `theme.define`, `theme.apply`).
- **Primary source files:** `pkg/engine/scene/component.go`, `pkg/engine/scene/component_builder.go`, `pkg/engine/scene/theme.go`, `internal/db/components.go`, `internal/web/components_api.go`, `internal/workflow/library.go`, `internal/web/static/js/component-builder.js`, `internal/web/static/js/component-library.js`.
- **Important types/interfaces:** `scene.ComponentDef`, `scene.ComponentInstance`, `scene.ThemeDef`, `workflow.SharedLibraryStore`, `workflow.LibraryComponentEntry`, `workflow.LibraryThemeEntry`, `enginewf.ValidateMasterScriptWithExtraSkills`.
- **Inputs:** Parametric component specs, slot assemblies, nested child refs, per-instance overrides, theme palettes, publish requests.
- **Outputs:** Concrete SVG instances, Studio SQLite `components` + `component_revisions`, versioned `<workflows>/_libraries/<lib>/` JSON artifacts, and workspace-scoped component JSON definitions under `<workspace>/components/` registered as project-scoped dynamic workflow skills (`GET /api/workflow/v1/components` & `ValidateMasterScriptWithExtraSkills`).
- **State/persistence:** Studio components in `studio_library.db` (`components`, `component_revisions` FK CASCADE); cross-project workflow libraries on disk under `<DataDir>/workflows/_libraries/`.
- **Dependencies:** `pkg/engine/scene`, `internal/db`, `internal/workflow`.
- **Called by:** Studio Component Builder/Library UI, macro workflow executor, REST `/api/components*` & `/api/workflow/v1/libraries*`, MCP (`workflow_list_libraries`, `workflow_publish_library_component`).
- **Calls:** `pkg/engine/scene` geometry/compiler, `internal/db`.
- **Failure modes:** Incompatible parameter upgrade without `force: true`, cyclic component nesting (rejected by Go engine), stale downstream instances after master update (flagged stale for selective rerun).
- **Security boundaries:** Library IDs strictly regex-validated (`reSafeLibraryID`); SVG assets sanitized; shared library writes require Bearer `workflow:modify`.
- **Tests:** `pkg/engine/scene/component*_test.go`, `internal/db/components_test.go`, `internal/workflow/stage24_library_test.go`, Node Scenarios `109`, `114–120`.
- **Known limitations:** Studio SQLite `components` table and workflow `_libraries/` file store are distinct stores with no automatic bi-directional sync (sharing a workspace component across projects is done explicitly via `POST /api/workflow/v1/libraries/{lib}/publish` or MCP `workflow_publish_library_component`).
- **Change impact:** Component parameter or schema updates must preserve `.sva` v1.0.0 & SQLite v1.2.0 backward compatibility and update `skills/svg-animator/references/components.md`.
- **Related documents:** [../databases/studio-library-sqlite.md](../databases/studio-library-sqlite.md), [../databases/file-and-credential-stores.md](../databases/file-and-credential-stores.md).
