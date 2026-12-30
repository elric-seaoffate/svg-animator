# Digital Twin Interoperability (`.dtpack` & DT-Safe SVG)

SVG Animator Studio supports deterministic Digital Twin `0.5.0-rc1` asset export:

- **DT-Safe SVG (`export.dt_svg` or `POST /api/agent/v1/export` with `dtSafe: true`):**
  - Strictly strips `<script>`, `<foreignObject>`, `<iframe>`, `on*` event attributes, SMIL animations, and external `http(s):`/`data:` image references.
  - Preserves semantic `data-semantic-target`, `data-semantic-name`, `id`, and deterministic CSS classes for telemetry binding.
- **`.dtpack` Archive (`export.dtpack`, `POST /api/workflow/v1/projects/{id}/dt-export`, or `POST /api/agent/v1/export` with `format: "dtpack"`):**
  - Produces a deterministic ZIP bundle (`application/vnd.dt-pack+zip`) containing `dtpack.json`, `scene-manifest.yaml`, and `<svgFilename>` at archive root with SHA-256 integrity records (separate telemetry bindings are exported via `export.dt_telemetry_manifest`).
- **Validation:** Add `- type: "valid_svg"` (and `- type: "sha256_recorded"`) under task `validations:` in child scripts, and use `export.dt_svg` / `export.dtpack` which enforce DT Safe-SVG rules automatically.
