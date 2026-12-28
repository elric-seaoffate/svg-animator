---
name: svg-animator
description: >-
  Connect to a remote or local SVG Animator Studio service to discover live
  engine capabilities, create editable SVG graphics, parametric components,
  network diagrams, animations, slideshows, and Digital Twin packages, execute
  Go macro workflows via REST or MCP, and stream or download rendered SVG, PNG,
  WebP, APNG, MP4, HTML, and .sva artifacts directly to the client machine.
---

# SVG Animator Studio — Remote Graphical Engineering Skill

Use this skill whenever you need to create, inspect, revise, animate, or export
vector graphics, interactive widgets, network diagrams, slideshows, or Digital
Twin scenes using an **SVG Animator Studio** server (for example
`https://svg-animator.example.com` or a local Studio instance) **without** inspecting
frontend JavaScript or maintaining a local source checkout.

## Core Operating Principle

SVG Animator Studio runs one authoritative Go graphics and workflow engine.
Always discover the live server's advertised capabilities first rather than
assuming static schemas or reverse-engineering `js/*.js`.

## Step-by-Step Procedure

1. **Discover the target server & check compatibility**
   - Query `GET <BASE_URL>/api/agent/v1/discovery` (public, read-only) or run
     `sva-remote --url <BASE_URL> discover`.
   - Confirm `engineVersion`, `apiVersions`, `runtimeCapabilities` (whether
     FFmpeg and Chromium are installed for PNG/WebP/APNG/MP4), `outputDelivery`
     modes, and `skill.version` / `skill.sha256`.
   - If the server is an older 1.4.0-rc2 instance without `/api/agent/v1/discovery`,
     fall back to `GET /api/system/health`, `GET /api/system/diagnostics`, and
     `GET /api/workflow/v1/capabilities` (see [references/troubleshooting.md](./references/troubleshooting.md)).

2. **Retrieve live schemas, skills & OpenAPI**
   - `GET /api/agent/v1/openapi.json` — machine-readable REST contract.
   - `GET /api/agent/v1/applets` — self-describing catalogue of installed compiled Go applets (currently `cpu-server-status`, `network-link-status`, and `server-rack-status` `v1.0.0` with parameter bounds, outputs, and optional telemetry bindings; `POST /api/agent/v1/applets/{id}/preview` provides non-mutating SVG preview).
   - `GET /api/workflow/v1/skills` — authoritative catalogue of all built-in
     visual-generation skills (43 built-in skills including parametric
     primitives, 2D Booleans, nested components, low-load effects, presentations,
     Digital Twin exports, `slideshow.build`, and `applet.invoke`).
   - `GET /api/workflow/v1/schemas` — exact `sva-macro` v1.0.0 JSON Schemas for
     `master.yaml` and child scripts.

3. **Authenticate for workflow, MCP & HTTPS reverse-proxy operations**
   - Public read-only discovery (`/api/agent/v1/discovery`, `/openapi.json`,
     `/skill/*`, `/storage/status`, `/api/system/*`, `/api/workflow/v1/{capabilities,schemas*,skills*,examples}`)
     works without credentials — including behind reverse proxies in Stage 32+.
   - Executing workflows (`/api/workflow/v1/projects/*`, `/runs/*`, `/libraries/*`)
     and invoking remote MCP tools (`POST /api/agent/v1/mcp`) require a scoped
     `Authorization: Bearer <token>` provisioned by the server administrator via
     `svg-animator -workflow-token-create "<label>"` or the loopback Studio GUI.
   - Browser Studio users accessing the GUI via an HTTPS reverse proxy sign in
     through `/api/auth/login` (provisioned via `-studio-user-create`) or
     verified upstream proxy auth headers (`trusted_proxy_auth`). Do **not**
     supply Bearer tokens in browser URLs or `localStorage`.
   - Never print or embed tokens inside project files, scripts, or logs.

4. **Author graphics, components, diagrams, or slideshows**
   - **Recommended for repeatable AI authoring:** Use the Go workflow engine
     (`POST /api/workflow/v1/projects`, `POST /api/workflow/v1/projects/{id}/execute`,
     `POST /api/workflow/v1/projects/{id}/rerun`) or authenticated MCP over HTTP
     (`POST /api/agent/v1/mcp`).
   - **Direct Studio library CRUD:** Read, create, or update SQLite projects via
     `GET /api/projects`, `GET /api/projects/get?id=<N>`, and
     `POST /api/projects/save`, and reusable components via `/api/components*`.

5. **Render & retrieve artifacts directly on the client machine**
   - Call `POST /api/agent/v1/export` (or `sva-remote export ...`) with
     `delivery: "stream"` (default) to receive rendered `svg`, `png`, `webp`,
     `apng`, `mp4`, `sva`, `html`, `widget-package`, or `dtpack` bytes directly
     over HTTP without leaving permanent copies on the server.
   - Optional delivery modes (when administrator-configured):
     - `delivery: "temp"` → bounded temporary download (`GET /api/agent/v1/temp/{id}`)
       with explicit TTL and `X-Artifact-SHA256` verification.
     - `delivery: "destination"` → named administrator-approved server folder +
       safe relative path.

6. **Inspect, validate, and selectively revise**
   - Always validate returned SVG XML structure, dimensions (`viewBox`), text
     content, colours, animation rules, and `X-Artifact-SHA256` checksum.
   - When revising a single widget or component, use targeted `scope` reruns
     (`stage:<sub/stage>`, `task:<sub/stage/task>`, or `component:<name>`) so
     unrelated artifacts retain identical hashes.

## Reference Guides (Progressive Disclosure)

Read only the references relevant to your current task:

- [Getting Started & Skill Installation](./references/getting-started.md)
- [REST API, OpenAPI & MCP over HTTP Reference](./references/api.md)
- [Graphics, Shapes, Primitives & Booleans](./references/graphics.md)
- [Parametric & Nested Reusable Components](./references/components.md)
- [Animations, Low-Load Effects & Widget States](./references/animations.md)
- [Hierarchical Workflows, History & Selective Regeneration](./references/workflows.md)
- [Rendering, Streaming Export & Output Storage](./references/rendering-and-export.md)
- [Portable Framed Ken Burns Slideshows](./references/slideshows.md)
- [Digital Twin Interoperability (`.dtpack` & DT-Safe SVG)](./references/digital-twin.md)
- [Troubleshooting & Verification](./references/troubleshooting.md)

## Runnable Examples

- [Fleet Sanctum Animated Pill Button](./examples/fleet-button/master.yaml)
- [Animated Telemetry Ring Gauge](./examples/animated-gauge/master.yaml)
- [CPU/Server Status Compiled Go Applet](./examples/cpu-server-status-applet/master.yaml)
- [Multi-Device Network Topology Diagram](./examples/network-diagram/master.yaml)
- [Portable Framed Ken Burns Slideshow](./examples/slideshow/master.yaml)
- [Client & Script Usage Notes](./scripts/README.md)
