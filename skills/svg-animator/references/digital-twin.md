# Digital Twin Interoperability (`.dtpack` & DT-Safe SVG)

SVG Animator Studio supports deterministic Digital Twin `0.5.0-rc1` asset export:

- **DT-Safe SVG (`export.dt_svg` or `POST /api/agent/v1/export` with `dtSafe: true`):**
  - Strictly strips `<script>`, `<foreignObject>`, `<iframe>`, `on*` event attributes, SMIL animations, and external `http(s):`/`data:` image references.
  - Preserves semantic `data-semantic-target`, `data-semantic-name`, `id`, and deterministic CSS classes for telemetry binding.
- **`.dtpack` Archive (`POST /api/workflow/v1/projects/{id}/dt-export` or `POST /api/agent/v1/export` with `format: "dtpack"`):**
  - Produces a deterministic ZIP bundle (`application/vnd.dt-pack+zip`) containing `manifest.json`, the validated DT-safe SVG, and SHA-256 integrity records.
- **Validation:** Add `- type: "dt_safe_svg"` under task `validations:` in child scripts to guarantee DT compliance at build time.
