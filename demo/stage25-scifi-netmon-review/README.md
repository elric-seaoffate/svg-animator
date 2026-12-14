# Stage 25 — Human-Viewable Demonstration & Review Package
## AI-Generated Sci-Fi Network Monitoring Website & Reusable SVG Widget Library

This self-contained review package lets you inspect the complete Stage 25 external-AI demonstration without navigating internal test directories.

Every SVG widget in this package was authored by an **isolated external AI agent** using only SVG Animator Studio's public REST discovery API (`/api/workflow/v1/skills`, `/api/workflow/v1/schema`) and the published integration guide (`docs/ai-widget-integration/`) — without inspecting internal Go source code.

---

## 1. Quick Start — Open Locally in Any Browser (1 Command)

From the repository root (or inside `demo/stage25-scifi-netmon-review/`):

```bash
cd demo/stage25-scifi-netmon-review
python3 -m http.server 8090
```

Then open in your browser:
- **Visual Review Gallery (start here):** `http://127.0.0.1:8090/review-gallery.html`
- **Live Interactive Sci-Fi NetMon Website:** `http://127.0.0.1:8090/web/index.html`

> **Windows PowerShell alternative (no Python required):**
> ```powershell
> cd demo\stage25-scifi-netmon-review
> npx --yes serve -l 8090 .
> ```
> Or launch `svg-animator.exe` and open `review-gallery.html` via any local static server.

### What to Try in the Live Website (`web/index.html`)
1. Drag the **CPU Load** and **Memory Load** sliders — watch the mounted SVG gauges update their numeric readouts and arcs live in the DOM without regenerating SVGs.
2. Click the **Emerald-Gold / Cyan** theme toggle and **Reduced Motion** toggle.
3. Click the **Simulate Alert** button and inspect the navigation tabs (`Dashboard`, `Topology`, `Alerts`, `Settings`) and device inspector cards (`router-core-01`, `router-edge-02`, `server-app-01`, `switch-tor-01`, `firewall-dmz-01`).
4. Resize the browser window down to mobile width (`<= 430 px`) to verify responsive layout stacking.

---

## 2. Package Contents

| Path | Description |
|---|---|
| `review-gallery.html` | Single-page visual review hub showing desktop/mobile views, Rev A/B/C before-and-after comparisons, Windows 11 Studio GUI screenshots, and all 19 generated SVG widgets |
| `web/` | Standalone accessible HTML/CSS/JS network-monitoring web GUI (`index.html`, `styles.css`, `app.js`) |
| `widgets/` | Flat browseable copy of all **21 generated artifacts** (19 SVGs + `router-core-01.dtpack` + `router-core-01-telemetry.json`) |
| `outputs/` | Full versioned output tree (`v2`/`v3`/`v4`/`v5`) referenced by `web/app.js` and `output-manifest.json` |
| `master.yaml` & `scripts/` | Master orchestration script + 15 child YAML scripts authored by the external AI |
| `assets/` | 5 original static SVG icons (`router`, `server`, `switch`, `firewall`, `alert`) |
| `components/` | 6 reusable parametric component definitions (`v1.0.0` + `network.router-widget@1.1.0`) |
| `manifests/` | `output-manifest.json` (with `WidgetContractMetadata`) and `refinement-evidence.json` (SHA-256 proofs for Revisions A, B, and C) |
| `screenshots/` | 11 real rendered Windows 11 Chrome PNG screenshots |
| `EXECUTION-AND-VALIDATION.md` | Full execution timings, selective-regeneration SHA-256 verification, accessibility check, and Digital Twin `0.5.0-rc1` validation results |

---

## 3. How an External AI Reproduces This Workflow

Any external AI agent (Antigrav, Claude, or custom orchestrator) can reproduce and extend this workflow end-to-end using only documented public interfaces:

1. **Read the Integration Kit:** `docs/ai-widget-integration/README.md` and `docs/ai-widget-integration/widget-integration-spec.json`.
2. **Discover Skills & Schemas:** Call `GET /api/workflow/v1/skills` and `GET /api/workflow/v1/schema` (or CLI `-workflow-discover skills` / `-workflow-discover schemas` or MCP stdio `-workflow-mcp`).
3. **Validate Scripts Read-Only:**
   ```bash
   go run ./cmd/svg-animator -workflow-validate demo/stage25-scifi-netmon-review/master.yaml
   ```
4. **Execute Full Generation (into a fresh copy):**
   ```bash
   cp -r demo/stage25-scifi-netmon-review /tmp/netmon-run
   go run ./cmd/svg-animator -workflow-run /tmp/netmon-run -workflow-approve
   ```
5. **Apply a Targeted End-User Revision Without Touching Unrelated Widgets:**
   - Edit a single stage script (e.g. `scripts/cpu-gauge.yaml`) or component definition (`scripts/comp-router-widget.yaml`).
   - Run impact analysis (`-workflow-impact /tmp/netmon-run`).
   - Selectively rerun ONLY the affected stage (`-workflow-rerun /tmp/netmon-run -workflow-target stage:telemetry/cpu-gauge -workflow-approve -workflow-supersede`).
   - Confirm in `outputs/output-manifest.json` that only the targeted widget(s) incremented versions while all unaffected widgets retained byte-identical SHA-256 hashes.
6. **Compare & Roll Back Versions:** Use `-workflow-compare` and `-workflow-restore` (or REST `GET /compare` and `POST /restore`) to inspect or revert any preserved historical version.
