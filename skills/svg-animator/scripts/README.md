# Client & Script Usage Notes

No Bash, Python, WSL, or Go toolchain is required on the AI client machine.

## Option A — Plain HTTP (`curl` / Agent HTTP Tools)

```bash
# 1. Discover live capabilities
curl -sS http://kiwiberry:8088/api/agent/v1/discovery

# 2. Stream a rendered SVG for SQLite project 36 directly to disk
curl -fsSL -X POST http://kiwiberry:8088/api/agent/v1/export \
  -H 'Content-Type: application/json' \
  -d '{"projectId":36,"format":"svg","delivery":"stream"}' \
  -o project-36.svg

# 3. Stream a PNG raster preview of project 36
curl -fsSL -X POST http://kiwiberry:8088/api/agent/v1/export \
  -H 'Content-Type: application/json' \
  -d '{"projectId":36,"format":"png","delivery":"stream"}' \
  -o project-36.png
```

## Option B — Optional Precompiled `sva-remote` Client

```bash
export SVA_REMOTE_URL="http://kiwiberry:8088"
export SVA_REMOTE_TOKEN="<bearer-token>"

sva-remote discover
sva-remote projects list
sva-remote export --project-id 36 --format svg --out ./project-36.svg
sva-remote export --project-id 36 --format png --out ./project-36.png
sva-remote verify ./project-36.svg
```
