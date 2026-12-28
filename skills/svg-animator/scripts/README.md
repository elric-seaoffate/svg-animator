# Client & Script Usage Notes

No Bash, Python, WSL, or Go toolchain is required on the AI client machine.

## Option A — Plain HTTP (`curl` / Agent HTTP Tools)

```bash
# 1. Discover live capabilities
curl -sS http://127.0.0.1:8088/api/agent/v1/discovery

# 2. Stream a rendered SVG for SQLite project 1 directly to disk
curl -fsSL -X POST http://127.0.0.1:8088/api/agent/v1/export \
  -H 'Content-Type: application/json' \
  -d '{"projectId":1,"format":"svg","delivery":"stream"}' \
  -o project-1.svg

# 3. Stream a PNG raster preview of project 1
curl -fsSL -X POST http://127.0.0.1:8088/api/agent/v1/export \
  -H 'Content-Type: application/json' \
  -d '{"projectId":1,"format":"png","delivery":"stream"}' \
  -o project-1.png
```

## Option B — Optional Precompiled `sva-remote` Client

```bash
export SVA_REMOTE_URL="http://127.0.0.1:8088"
export SVA_REMOTE_TOKEN="<bearer-token>"

sva-remote discover
sva-remote projects list
sva-remote export --project-id 1 --format svg --out ./project-1.svg
sva-remote export --project-id 1 --format png --out ./project-1.png
sva-remote verify ./project-1.svg
```
