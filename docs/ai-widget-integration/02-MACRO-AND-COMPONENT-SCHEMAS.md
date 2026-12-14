# 02 — Macro Language, Primitives & Reusable Component Schemas

## 1. Workspace Directory Layout

```text
<projectId>/
  master.yaml          # Root project manifest, theme, declared assets, subprojects & stages
  scripts/*.yaml       # Fine-grained child task scripts referenced by stage.scriptRef
  assets/*.svg         # Original static vector SVG icons (clean, script-free)
  components/*.json    # Versioned Level-3 CompositeDef files persisted by component.define / library.import
  outputs/
    output-manifest.json
    <subproject>/<stage>/<task>/v<N>/<filename>
  checkpoints/<runId>/ # Durable atomic Go scene snapshots for mid-run crash recovery
  workflow.db          # SQLite execution history, active versions, checkpoints, stale tracking
```

> **Tip on `outputPath`:** Specify a clean filename relative to the task's versioned output directory (e.g. `outputPath: "router-core-01.svg"`). Legacy scripts passing `outputs/router-core-01.svg` remain supported verbatim with a non-breaking validation warning.

## 2. Master Script Example (`master.yaml`)

```yaml
schemaVersion: "1.0.0"
approvalRequired: true
project:
  id: "scifi-netmon-ui"
  name: "Sci-Fi Network Monitor Widget Library"
  version: "1.0.0"
theme:
  name: "aether-cyan"
  version: "1.0.0"
  palette:
    bg: "#050914"
    panel: "#0b132b"
    accent: "#22d3ee"
    warning: "#f59e0b"
    critical: "#ef4444"
    text: "#f8fafc"
    muted: "#94a3b8"
  typography:
    fontFamily: "Segoe UI, Inter, sans-serif"
assets:
  - id: "router-icon"
    path: "router-icon.svg"
    category: "icon"
subprojects:
  - id: "components"
    name: "Shared Component Definitions"
    stages:
      - id: "define-widgets"
        name: "Define Reusable Widgets"
        scriptRef: "scripts/define-widgets.yaml"
  - id: "instances"
    name: "Placed Widget Instances"
    dependsOn: ["components"]
    stages:
      - id: "routers"
        name: "Router Widgets"
        dependsOn: ["components/define-widgets"]
        scriptRef: "scripts/routers.yaml"
```

## 3. Authoring a Reusable Component with Parameters, Nesting & Animation States

1. Configure authoring canvas: `canvas.configure` (`width`, `height`, `bgColor`, `duration`).
2. Create parametric primitives (`primitive.create` with `slot`, `kind`: `chamfered-panel`, `notched-panel`, `regular-polygon`, `ring`, `star`, `arc`, `sector`, `bezier`, `path`, etc.), icons (`asset.place_svg` with `assetId`, `name`), and low-load effects (`lite.create` with `kind`: `gauge-lite`, `text-lite`, `radar-lite`, `perimeter-tracer`, `pulse`, `flash`, `flow-lite`, `oscilloscope-lite`).
   - **Important `lite.create` parameter names:** use `value`, `minValue`, `maxValue`, `unit`, `gaugeStyle` (`ring|hbar|vbar|segmented|level`), `text` (for `text-lite`), `color`, `fontSize`, `speed`, `play`.
3. Assemble slots into a group: `assembly.create` (`name`, `slots: [...]`).
4. Define reusable versioned component: `component.define` (`assembly`, `namespace`, `name`, `qualifiedName`, `version`, `baseWidthPx`, `baseHeightPx`, `parameters: [{name, type, default, min, max, bindings: [{slot, property}]}]`).
5. Optional: nest child components (`component.nest_child`), add layout constraints (`component.set_layout_anchors`), add named visual/animation presets (`component.define_anim_preset`: e.g. `nominal`, `warning`, `critical`, `disabled`), and publish to a cross-project shared library (`library.publish`).
6. Instantiate with per-instance overrides: `component.instantiate` (`component`, `instanceName`, `x`, `y`, `width`, `height`, `animationState`, `standalone: true`, `overrides: {...}`) followed by `export.svg` (and optionally `export.dtpack` + `export.dt_telemetry_manifest`).
