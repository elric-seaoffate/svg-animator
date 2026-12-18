# Stage 30.5 — BookStack Book 478 (*SVG Animator User Guide*) Revision Ledger

- **Date:** 2026-12-17
- **Book:** Book `478` — *SVG Animator User Guide*
- **Preservation Guarantee:** Zero existing chapters, pages, screenshots, or revisions were deleted. All 20 modified/created pages passed live API retrieval verification.

## 1. Existing Pages Updated Non-Destructively (14 Pages)

| Chapter | Page ID | Page Title | New Revision | Key Additions |
|---|---|---|---|---|
| Ch `479` | `480` | Welcome to SVG Animator Studio | `rev 5` | Capabilities & version availability matrix (`v1.4.0-rc2` vs Stage 30 candidate vs future applets), OS support (macOS `NOT TESTED`) |
| Ch `507` | `508` | Getting SVG Animator and Choosing How to Run It | `rev 4` | Desktop vs Server mode, Stage 30 `authenticated` default & `cidr_allowlist` pointer |
| Ch `507` | `509` | Step-by-Step Installation and Desktop-Style Operation | `rev 4` | Stage 20 Windows Inno Setup installer, independent FFmpeg/Edge consent pages, Windows data dirs, `svg-animator-console.exe` |
| Ch `507` | `510` | Running SVG Animator as a Persistent Linux Service | `rev 4` | Exact `config.json` discovery order, `SVG_ANIMATOR_CONFIG`, `-print-config`, relative `data_dir` anchoring |
| Ch `507` | `511` | Headless Chromium, FFmpeg, and Animation Export | `rev 3` | Separate Linux vs Windows dependency matrix, discovery precedence, macOS `NOT TESTED` |
| Ch `507` | `512` | Hardware Requirements, Measured Resource Usage, and Troubleshooting | `rev 3` | Two SQLite stores (`studio_library.db` + `workflow.db`), Python WAL-safe `.backup()` command, safe upgrade checklist |
| Ch `482` | `484` | Backgrounds, Independent Images, Cropping, and Camera Effects | `rev 9` | Stage 18 Animated Optical Effects & Draft Preview |
| Ch `482` | `485` | Saving Projects, Undo History, and Portable Archives | `rev 5` | Stage 19 Automatic Crash-Recovery Drafts |
| Ch `486` | `487` | Drawing and Styling Diagram Shapes | `rev 4` | Stages 22–23 Parametric Primitives, Bézier/Path editing, 2D Booleans, Clip/Mask & Layout Constraints |
| Ch `486` | `488` | Connector Flows, Hotspot Glows, and Liquid Ripples | `rev 4` | Reusable Network Diagram authoring workflow (interactive + scripted) |
| Ch `490` | `491` | Understanding Animations, Playback Modes, and Play State | `rev 6` | Stage 17–18 Deterministic Timeline & Scrubbing, `play` property |
| Ch `497` | `500` | Saving and Placing Reusable Composite Templates | `rev 5` | Parametric Reusable Components, Nested Components, Overrides, Versioning, Shared Libraries & distinction from future Go Applets |
| Ch `501` | `502` | Exporting Standalone SVGs, Still Images, and Animated Video or Web Media | `rev 6` | Stage 19 Multi-Slide Presentations, Live Presenter Mode & Stage 27/30 remote export modes |
| Ch `504` | `506` | Troubleshooting and Practical Questions | `rev 5` | Expanded Stage 30.5 troubleshooting table (401/403/422/507/410, wrong config/DB, SQLite, spaced paths) & compact glossary |

## 2. New Chapters & Pages Created (2 Chapters, 6 Pages)

| Chapter | Page ID | Page Title | Revision | Coverage |
|---|---|---|---|---|
| **Ch `600`** — *AI Assistant, Native Scripting, and Slideshows* | `602` | In-App AI Assistant (Ollama & OpenAI-Compatible Providers) | `rev 1` | Part 6 (provider setup, OS keystore, consent, `▶ Apply & Run`, Fleet Sanctum example) |
| **Ch `600`** | `603` | Native Scripting & Hierarchical Workflows (`sva-macro`) | `rev 1` | Part 7 (pure-Go native scripting, tested `fleet-sanctum-widget` YAML, CLI commands, checkpoints/rerun, security boundaries) |
| **Ch `600`** | `604` | Native Slideshows & Media Rendering (`slideshow.build`) | `rev 1` | Part 8 (tested `kenburns-slideshow` YAML, pure-Go frames, Win11/Linux FFmpeg MP4, spaced paths, diagnostics) |
| **Ch `601`** — *Remote AI Integration, Digital Twin, and Administration* | `605` | External AI Agents, Portable Skill & MCP | `rev 1` | Part 9 (discovery, OpenAPI 3.1, `sva-remote`, portable skill, 6 Bearer scopes, 19 MCP tools, stream/temp/destination delivery) |
| **Ch `601`** | `606` | Digital Twin Integration (`.dtpack` & DT-Safe SVG) | `rev 1` | Part 10 (file/archive-only boundary, `dtSafe` sanitization, CLI/REST/`sva-remote` examples) |
| **Ch `601`** | `607` | Administration, Configuration & Security | `rev 1` | Part 11 (config selection, `-print-config`, `access_policy` modes, `cidr_allowlist` & proxy protection, Bearer hot-reload, WAL backups, upgrades & rollback) |
