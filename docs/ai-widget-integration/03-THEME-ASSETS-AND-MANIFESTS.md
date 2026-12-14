# 03 — Themes, Assets, Widget Manifests & Digital Twin Bindings

## 1. Shared Theme Tokens

Reference theme tokens in any child script parameter using `${theme.palette.<key>}` or `${theme.typography.<key>}`:
- Palette keys: `bg`, `panel`, `accent`, `warning`, `critical`, `text`, `muted`, `glow`
- Updating `master.yaml`'s `theme` block (and bumping `theme.version`) automatically flags every task using theme tokens as `update` in `POST /impact`!
- Cross-project themes can be published with `library.publish_theme` and imported with `library.import_theme`.

## 2. Original SVG Icon Assets

- Place clean static SVG files inside `assets/` (or upload via `POST /api/workflow/v1/projects/{id}/assets`).
- Declare each asset in `master.yaml` under `assets:` (`id`, `path`, `category: "icon"`).
- Reference via `assetRefs: ["router-icon"]` and place via `asset.place_svg` (`assetId`, `name`, `x`, `y`, `width`, `height`).
- Assets must be DT-safe static SVG (no `<script>`, no `onload`/`onclick`, no `<foreignObject>`, no external `http://` URLs).

## 3. Machine-Readable Asset & Widget Contract (`outputs/output-manifest.json`)

After every execution or selective rerun, Studio writes `outputs/output-manifest.json`. Each entry includes:

```json
{
  "taskKey": "instances/routers/export-router-core-01",
  "skill": "export.svg",
  "version": 2,
  "status": "completed",
  "stale": false,
  "outputs": [
    {
      "path": "outputs/instances/routers/export-router-core-01/v2/router-core-01.svg",
      "sha256": "4c96419cc8f8a400...",
      "sizeBytes": 5600,
      "mimeType": "image/svg+xml"
    }
  ],
  "widget": {
    "componentId": "cmp-router-widget-...",
    "componentName": "network.router-widget",
    "componentVersion": "1.1.0",
    "instanceName": "router-core-01",
    "viewBox": "0 0 460 210",
    "width": 460,
    "height": 210,
    "aspectRatio": "2.190",
    "slots": ["frame", "title", "tracer"],
    "visualStates": ["nominal", "warning", "critical"],
    "parameters": ["title", "cpuLoad", "accentColor"],
    "dataBindingTargets": ["router-core-01", "router-core-01-frame", "router-core-01-gauge-value"],
    "dependencies": ["network.hex-gauge"],
    "reducedMotionSupported": true,
    "accessibilityGuidance": "Wrap decorative SVG in native interactive HTML (<button>, <a>, or role='region' with aria-label)..."
  }
}
```

## 4. Digital Twin Telemetry Manifest (`export.dt_telemetry_manifest`)

Use `export.dt_telemetry_manifest` to emit a versioned `dt-telemetry-bindings-v1` JSON document compatible with Digital Twin `0.5.0-rc1`, listing placed instances, semantic target IDs, exposed parameters, suggested telemetry topics, and `safeSvgCompatible: true`.
