#!/usr/bin/env python3
import urllib.request
import json
import os

BOOKSTACK_URL = "https://notes.seaoffate.net"
BOOK_ID = 353
import os

def _load_bookstack_env():
    env_path = os.environ.get("BOOKSTACK_ENV_FILE", "/root/.config/svg-animator/bookstack.env")
    vals = {}
    if os.path.exists(env_path):
        with open(env_path, "r", encoding="utf-8") as ef:
            for line in ef:
                line = line.strip()
                if not line or line.startswith("#") or "=" not in line:
                    continue
                k, v = line.split("=", 1)
                vals[k.strip()] = v.strip().strip('"').strip("'")
    return vals

_bs_env = _load_bookstack_env()
TOKEN_ID = os.environ.get("BOOKSTACK_TOKEN_ID") or _bs_env.get("BOOKSTACK_TOKEN_ID", "")
TOKEN_SECRET = os.environ.get("BOOKSTACK_TOKEN_SECRET") or _bs_env.get("BOOKSTACK_TOKEN_SECRET", "")
if not TOKEN_ID or not TOKEN_SECRET:
    raise RuntimeError("Missing BOOKSTACK_TOKEN_ID or BOOKSTACK_TOKEN_SECRET (set env vars or /root/.config/svg-animator/bookstack.env)")
PAGE_TITLE = "Stage 16B Completion — Visual Widget Property Bindings Inside Editor"

with open("docs/architecture/stage16b-visual-authoring-implementation.md", "r") as f:
    impl_md = f.read()

with open("docs/architecture/stage16b-visual-authoring-acceptance.md", "r") as f:
    acc_md = f.read()

PAGE_MARKDOWN = f"""# Stage 16B Completion — Visual Widget Property Bindings Inside Editor

## Overview
This milestone marks the complete delivery of **Visual Widget Property Bindings** inside SVG Animator Studio. Users can now author, select, expose, configure, preview, and export interactive SVG widgets directly through Studio's visual interface without ever manually writing JSON manifests or editing SVG source code.

---

{impl_md}

---

{acc_md}
"""

def publish():
    url = f"{BOOKSTACK_URL}/api/pages"
    headers = {
        "Authorization": f"Token {TOKEN_ID}:{TOKEN_SECRET}",
        "Content-Type": "application/json"
    }
    payload = {
        "book_id": BOOK_ID,
        "name": PAGE_TITLE,
        "markdown": PAGE_MARKDOWN
    }
    req = urllib.request.Request(url, data=json.dumps(payload).encode("utf-8"), headers=headers, method="POST")
    try:
        with urllib.request.urlopen(req) as resp:
            data = json.loads(resp.read().decode())
            print(f"Successfully created BookStack page: ID {data.get('id')}, Slug: {data.get('slug')}")
            return data
    except Exception as e:
        print("BookStack publish error:", e)
        # If page already exists or error, try listing or update
        raise

if __name__ == "__main__":
    publish()
