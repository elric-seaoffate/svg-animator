# Stage 27 — Elderberry Installation & Independent Verification Guide

> **Access Status Observed During Run:** Direct SSH from Blackgrape (`192.168.100.47`) to Elderberry (`192.168.100.77`, `elderberry.seaoffate.net`) returned `Permission denied (publickey,password)` for Blackgrape's existing SSH keys (`id_ed25519` and `sentinel_rsa`). In accordance with access-control boundaries, no unauthorised access or credential guessing was attempted.

## 1. Installing on Elderberry (No Source Checkout, No Go/Python/Bash Required)

Once Kiwiberry is upgraded to Stage 27 (or pointed at a staging Stage 27 server), run on Elderberry:

### Option A — Using Precompiled `sva-remote` Binary
1. Copy the matching precompiled binary (`sva-remote-linux-amd64` or `sva-remote-linux-arm64`) to `~/.local/bin/sva-remote` (`chmod +x`).
2. Install the portable skill directly from Kiwiberry into Antigravity's global skills path:
   ```bash
   sva-remote --url http://kiwiberry:8088 fetch-skill \
     --dest ~/.gemini/config/skills/svg-animator
   ```
3. Store the Kiwiberry-provisioned Bearer token securely:
   ```bash
   mkdir -p ~/.config/sva-remote
   printf '%s' '<BEARER_TOKEN>' > ~/.config/sva-remote/token
   chmod 600 ~/.config/sva-remote/token
   ```

### Option B — Pure HTTP (`curl`, Zero Custom Binary Required)
```bash
curl -fsSL http://kiwiberry:8088/api/agent/v1/skill/bundle.zip -o /tmp/svg-animator-skill.zip
mkdir -p ~/.gemini/config/skills
unzip -o /tmp/svg-animator-skill.zip -d ~/.gemini/config/skills/
```

## 2. Independent Verification Commands on Elderberry (Tests A–G)

```bash
export SVA_REMOTE_URL="http://kiwiberry:8088"
export SVA_REMOTE_TOKEN_FILE="$HOME/.config/sva-remote/token"

# Test A — Discovery
sva-remote discover

# Test B — Existing Project 36 ("Fleet Sanctum Test Button") SVG + PNG preview
sva-remote export --project-id 36 --format svg --out ./project-36.svg
sva-remote export --project-id 36 --format png --out ./project-36.png
sva-remote verify ./project-36.svg
sva-remote verify ./project-36.png

# Test C — New Animated Gauge via Installed Skill Example
SKILL="$HOME/.gemini/config/skills/svg-animator"
sva-remote workflows init --project elderberry-gauge \
  --master "$SKILL/examples/animated-gauge/master.yaml" \
  --child "scripts/animated-gauge.yaml=$SKILL/examples/animated-gauge/scripts/animated-gauge.yaml"
sva-remote workflows execute --project elderberry-gauge --scope full --approve
sva-remote export --workflow-project elderberry-gauge \
  --artifact-path outputs/telemetry/cpu-gauge/export-gauge-svg/v1/cpu-ring-gauge.svg \
  --format svg --out ./elderberry-gauge.svg
sva-remote verify ./elderberry-gauge.svg

# Test D — Multi-Device Network Diagram
sva-remote workflows init --project elderberry-netdiag \
  --master "$SKILL/examples/network-diagram/master.yaml" \
  --child "scripts/network-diagram.yaml=$SKILL/examples/network-diagram/scripts/network-diagram.yaml"
sva-remote workflows execute --project elderberry-netdiag --scope full --approve
sva-remote export --workflow-project elderberry-netdiag \
  --artifact-path outputs/topology/lan-map/export-diagram-svg/v1/network-topology.svg \
  --format svg --out ./elderberry-netdiag.svg
sva-remote verify ./elderberry-netdiag.svg

# Test E — Authorised MCP over HTTP & Workflow History
sva-remote mcp --method tools/list
sva-remote workflows history --project elderberry-gauge

# Test F — Output Delivery Modes (stream / temp / destination / error rejections)
sva-remote export --project-id 36 --format svg --delivery temp --ttl 30
sva-remote export --project-id 36 --format svg --delivery destination --destination bogus --rel-path x.svg

# Test G — Repeatability & Selective Regeneration
sva-remote workflows rerun --project elderberry-gauge --scope stage:telemetry/cpu-gauge --approve --supersede
```
