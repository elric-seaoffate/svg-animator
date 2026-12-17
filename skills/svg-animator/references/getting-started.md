# Getting Started & Skill Installation

## 1. Obtaining the Matching Skill Bundle

Every SVG Animator Studio server running Stage 27+ advertises and serves the exact
portable skill bundle matching its installed engine version:

```bash
# Discover server capabilities and skill checksum
curl -sS http://kiwiberry:8088/api/agent/v1/discovery

# Download the portable skill ZIP (pure data archive; never executes code)
curl -fsSL http://kiwiberry:8088/api/agent/v1/skill/bundle.zip -o svg-animator-skill.zip
```

Or using the optional standalone `sva-remote` client (no Go, Python, Bash, or WSL required):

```bash
sva-remote --url http://kiwiberry:8088 discover
sva-remote --url http://kiwiberry:8088 fetch-skill --dest ~/.gemini/config/skills/svg-animator
```

## 2. Supported Agent Skill Installation Paths

| AI Agent | Global Skill Path | Workspace Skill Path |
|---|---|---|
| **Antigravity (agy)** | `~/.gemini/config/skills/svg-animator/` | `.agents/skills/svg-animator/` |
| **Claude Code** | `~/.claude/skills/svg-animator/` | `.claude/skills/svg-animator/` |
| **Gemini CLI** | `~/.gemini/skills/svg-animator/` | `.gemini/skills/svg-animator/` |

Installing the skill extracts `SKILL.md`, `manifest.json`, `references/`, `examples/`, and `scripts/` into that folder. No binary or script is executed during installation.

## 3. Authentication Setup

- **Read-only discovery** (`/api/agent/v1/discovery`, `/api/agent/v1/openapi.json`, `/api/workflow/v1/capabilities`, `/skills`, `/schemas`, `/examples`, `/api/system/health`, `/api/system/diagnostics`) requires **no token**.
- **Workflow execution & HTTP MCP** (`/api/workflow/v1/projects*`, `/api/workflow/v1/runs*`, `/api/workflow/v1/libraries*`, `/api/agent/v1/mcp`) require a scoped Bearer token.

On the server host, an administrator provisions a token once:

```bash
svg-animator -workflow-token-create "elderberry-agent" \
  -workflow-scopes "workflow:discover,workflow:validate,workflow:modify,workflow:execute,workflow:artifacts:read"
```

On the client machine, supply the token securely via environment variable or a `0600` token file (never commit or paste tokens into project YAML/JSON):

```bash
export SVA_REMOTE_URL="http://kiwiberry:8088"
export SVA_REMOTE_TOKEN="<paste-token-here>"
# Or: sva-remote --token-file ~/.config/sva-remote/token ...
```
