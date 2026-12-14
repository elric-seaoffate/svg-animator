# Stage 23 Programme Status — Visual Design, Nested Components & Interactive Authoring Studio

**Branch:** `stage23-visual-authoring` (branched from verified merged `main` `54f62d8`)  
**Policy:** Larger Autonomous Delivery Stages (one consolidated owner acceptance at Stage 23 completion)  
**Protected Baselines:** `main` (`54f62d8`, CI Run `49298586650` `success`), `release/v1.3.0/` (8/8 SHA-256 OK), Kiwiberry (`192.168.100.40:8088`), `nigel/digital-twin` remotes.  
**Last Updated:** 2026-12-14T13:38:00Z

## Workstream Progress
- [ ] **S23-WS1 (Go Geometry, Scene & Authoritative Engine Core):**
  - Editable Bézier/SVG Path anchor model (`BezierAnchor`, `Add/Update/RemoveAnchor`, `ToggleClosed`, `CompileBezierPathD`) + full `Primitive.Update` for all 18 kinds.
  - Non-destructive Boolean source metadata (`BooleanSpec`) + `UpdateBoolean` re-composition.
  - Full SVG `<mask>` (`MaskTargetID`, `MaskMode`: luminance/alpha/invert) + `<clipPath>` (`ClipTargetID`) compilation & `Node.SetClipMask`.
  - Active Layout Constraint engine (`AssemblyAnchor` edge pinning, margins, aspect/size preservation, `ResizeComponentInstance`).
  - True Nested Reusable Components (`CompositeDef.ChildComponents`, DAG cycle + max-depth=6 guard, cascading master upgrades preserving parent & child overrides).
  - First-class `Scene.Theme` token registry + live `${theme.*}` bindings (`Theme.Get`, `Theme.Update`, `Theme.ApplyTokens`).
  - Component-local animation state presets (`ComponentAnimationPreset`, `Component.SetAnimationState`, `Component.UpdateAnimationPreset`).
- [ ] **S23-WS2 (WASM Protocol, Macro Skills, REST API & MCP Integration):**
  - Protocol commands wired in `pkg/engine/protocol/commands.go` + rebuilt `engine.wasm`.
  - 8 new macro skills in `pkg/engine/workflow/catalogue.go` & `internal/workflow/executor.go` (34 total skills).
  - REST & MCP endpoints/tools updated and security-tested.
- [ ] **S23-WS3 (Thin JS Browser Adapter & Studio Interactive Authoring GUI):**
  - `internal/web/static/js/stage23-authoring.js` + Studio modal/inspector integration for all 18 primitives, Bézier anchors, visual Boolean editor, clip/mask pairing, layout constraints & nested components, parameter override inspector, visual theme token editor, and component-local animation state switcher.
- [ ] **S23-WS4 (Genuine External-AI Nested Sci-Fi Library Demo, Security/Code Review, Full Regressions, DT Compat & Hazelnut Windows 11 Visual Acceptance):**
  - Isolated external-AI nested sci-fi network monitoring library demonstration (`examples/stage23-nested-scifi-netmon/`).
  - Full Go (`-count=1`, `-race`), Linux/Windows `go vet`, WASM, Node/WASM regression scenarios (111–116), E2E, strict-TLS DT `0.5.0-rc1` compatibility, Windows GitHub Actions CI, Hazelnut Windows 11 Chrome PNG visual inspection, and BookStack update.
