# Configuration & Security Guide

SVG Animator Studio ships with conservative, offline-first security defaults:

- **Default network binding:** `127.0.0.1` (`localhost_only`) — never exposed to the network until you explicitly configure it.
- **Zero preconfigured credentials:** No default admin passwords, API keys, Bearer tokens, or private certificates exist in any package.
- **Fail-closed legacy fallback:** Existing `config.json` files that omit `access_policy.mode` automatically default to `"authenticated"` (requiring authentication for non-loopback traffic).
- **Optional AI Assistant:** Disabled and completely offline by default.

---

## 1. Supported `config.json` Schema

Every field below matches the authoritative Go `AppConfig` schema. Unknown keys are ignored at runtime and rejected by our automated schema tests. On Windows, UTF-8 files both with and without a UTF-8 BOM (`0xEF 0xBB 0xBF`) are supported.

### Example 1: Conservative Localhost-Only Server (Default)

```json
{
  "host": "127.0.0.1",
  "port": 8088,
  "data_dir": "/var/lib/svg-animator",
  "app_window": false,
  "access_policy": {
    "mode": "localhost_only",
    "allow_lan_ai_config": false
  },
  "output_storage": {
    "temp_dir": "/var/cache/svg-animator/temp_exports",
    "temp_max_bytes": 67108864,
    "temp_ttl_seconds": 600,
    "max_concurrent_exports": 2
  }
}
```

### Example 2: Authenticated Server Behind an HTTPS Reverse Proxy (Recommended for Remote Access)

```json
{
  "host": "0.0.0.0",
  "port": 8088,
  "data_dir": "/var/lib/svg-animator",
  "app_window": false,
  "access_policy": {
    "mode": "authenticated",
    "allowed_cidrs": [],
    "allow_lan_ai_config": false,
    "trusted_proxies": [
      "127.0.0.1/32",
      "10.0.0.10/32"
    ],
    "external_origins": [
      "https://svg-animator.example.com"
    ],
    "session_ttl_hours": 24,
    "session_idle_minutes": 120
  },
  "output_storage": {
    "temp_dir": "/var/cache/svg-animator/temp_exports",
    "temp_max_bytes": 134217728,
    "temp_ttl_seconds": 900,
    "max_concurrent_exports": 2
  }
}
```

### Example 3: Closed Private LAN Subnet (`cidr_allowlist`)

Use `cidr_allowlist` **only** on a private, trusted LAN where every client inside the subnet is permitted to edit projects directly without logging in. Do **not** disable authentication on untrusted or internet-facing networks.

```json
{
  "host": "0.0.0.0",
  "port": 8088,
  "data_dir": "/var/lib/svg-animator",
  "app_window": false,
  "access_policy": {
    "mode": "cidr_allowlist",
    "allowed_cidrs": [
      "192.168.1.0/24"
    ],
    "allow_lan_ai_config": false
  },
  "output_storage": {
    "temp_dir": "/var/cache/svg-animator/temp_exports",
    "temp_max_bytes": 134217728,
    "temp_ttl_seconds": 900,
    "max_concurrent_exports": 2
  }
}
```

> **Proxy Safety Rule:** Even under `cidr_allowlist`, requests arriving from `trusted_proxies` or carrying `X-Forwarded-For`, `X-Real-IP`, or `Forwarded` headers **never** inherit unauthenticated LAN or loopback privileges.

---

## 2. Validating Configuration Before Restart

Always run `-print-config` after editing `config.json`:

```bash
sudo -u svg-animator /usr/local/bin/svg-animator --mode server \
  -config /etc/svg-animator/config.json -print-config
```

**Expected result:** Non-secret JSON output and exit code `0`. Invalid CIDR syntax, invalid URLs, or malformed JSON exit with code `1` before affecting the running service.

---

## 3. Provisioning Browser Studio Accounts (`authenticated` Mode)

Never pass passwords as CLI arguments (where they appear in `ps` output). Always supply passwords via stdin (`-studio-password-stdin`) or an environment variable (`-studio-password-env`):

```bash
# Create an administrator account (reads password from stdin)
sudo -u svg-animator /usr/local/bin/svg-animator \
  -config /etc/svg-animator/config.json \
  -studio-user-create "admin" \
  -studio-user-role "admin" \
  -studio-password-stdin

# Create a standard editor account
sudo -u svg-animator /usr/local/bin/svg-animator \
  -config /etc/svg-animator/config.json \
  -studio-user-create "designer" \
  -studio-user-role "editor" \
  -studio-password-stdin

# List provisioned users (never prints password hashes)
sudo -u svg-animator /usr/local/bin/svg-animator \
  -config /etc/svg-animator/config.json \
  -studio-user-list

# Delete a user (immediately revokes active browser sessions)
sudo -u svg-animator /usr/local/bin/svg-animator \
  -config /etc/svg-animator/config.json \
  -studio-user-delete "designer"
```

- Passwords are stored hashed with **PBKDF2-SHA256** (`600,000` iterations) in `studio_users.json` (mode `0600`) beside `config.json`.
- Browser sessions use `HttpOnly`, `SameSite=Lax` cookies (with `Secure` enabled automatically when `X-Forwarded-Proto: https` arrives from `trusted_proxies`) plus per-session `X-CSRF-Token` validation.
- Only `admin` accounts can modify AI provider settings (`POST /api/ai/config`); workflow and MCP endpoints remain strictly Bearer-token gated.

---

## 4. HTTPS Reverse Proxy Configuration (Nginx Example)

When placing SVG Animator Studio behind Nginx, Caddy, or Apache:

1. Add the reverse proxy's exact IP/CIDR to `access_policy.trusted_proxies` (e.g., `["127.0.0.1/32"]` if Nginx runs on the same host, or `["10.0.0.10/32"]` if on a separate proxy host).
2. Add your canonical public HTTPS URL to `access_policy.external_origins` (e.g., `["https://svg-animator.example.com"]`).
3. Configure Nginx to disable response buffering for streaming exports and forward canonical headers:

```nginx
server {
    listen 443 ssl http2;
    server_name svg-animator.example.com;

    # Configure your TLS certificate and private key here
    # ssl_certificate     /etc/letsencrypt/live/svg-animator.example.com/fullchain.pem;
    # ssl_certificate_key /etc/letsencrypt/live/svg-animator.example.com/privkey.pem;

    client_max_body_size 50M;

    location / {
        proxy_pass http://127.0.0.1:8088;
        proxy_http_version 1.1;
        proxy_buffering off;
        proxy_request_buffering off;
        proxy_read_timeout 300s;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header X-Forwarded-Host $host;
    }
}
```

Conflicting or spoofed forwarding headers from trusted proxies fail closed (`400 INVALID_PROXY_HEADERS`).

---

## 5. Scoped Bearer Tokens for Remote AI Agents & `sva-remote`

External AI agents and `sva-remote` authenticate with least-privilege Bearer tokens stored hashed in `workflow_tokens.json` (which hot-reloads automatically without restarting the server):

```bash
sudo -u svg-animator /usr/local/bin/svg-animator \
  -config /etc/svg-animator/config.json \
  -workflow-token-create "ci-agent" \
  -workflow-scopes "workflow:discover,workflow:validate,workflow:modify,workflow:execute,workflow:artifacts:read"
```

Store the generated token on the client with `chmod 600 ~/.config/sva-remote/token` and pass it via `--token-file` or `SVA_REMOTE_TOKEN_FILE` (never commit tokens to Git or embed them in project files).

---

## 6. Output Storage & Optional AI Integration

- **Output Storage:** Set `output_storage.temp_dir` to a writable directory outside `data_dir` and `config.json`'s directory to enable bounded temporary artifact downloads (`/api/agent/v1/temp/{id}`). Streaming delivery (`delivery: "stream"`) works even without `temp_dir`. Named destinations (`named_destinations`) automatically prune any path overlapping protected `data_dir` or config directories.
- **Optional AI Assistant:** Disabled by default. Inside Studio (**AI Settings**), you may optionally connect a local OpenAI-compatible/Ollama server or a remote provider. Remote providers require explicit user consent before sending scene context; API credentials are stored in OS credential storage (Windows Credential Manager on Windows) rather than `.sva` files or `config.json`.
- **Environment Variable Overrides:** `SVG_ANIMATOR_CONFIG`, `SVG_ANIMATOR_HOST`, `SVG_ANIMATOR_PORT`, `SVG_ANIMATOR_BROWSER`, `SVG_ANIMATOR_FFMPEG`, and `CACHE_DIRECTORY` (honored automatically under `systemd`).
