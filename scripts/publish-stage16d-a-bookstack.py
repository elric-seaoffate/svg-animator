#!/usr/bin/env python3
import urllib.request
import json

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
PAGE_TITLE = "Stage 16D-A — Foundation, Visibility-Aware Animation & Low-Load Effects"

with open("docs/architecture/stage16d-a-foundation-and-lite-effects.md", "r", encoding="utf-8") as f:
    PAGE_MARKDOWN = f.read()

def publish_to_bookstack():
    headers = {
        "Authorization": f"Token {TOKEN_ID}:{TOKEN_SECRET}",
        "Content-Type": "application/json"
    }

    req_pages = urllib.request.Request(f"{BOOKSTACK_URL}/api/books/{BOOK_ID}", headers=headers)
    with urllib.request.urlopen(req_pages) as resp:
        book_data = json.loads(resp.read().decode())

    existing_page_id = None
    for content in book_data.get("contents", []):
        if content.get("type") == "page" and content.get("name") == PAGE_TITLE:
            existing_page_id = content.get("id")
            break

    payload = {
        "name": PAGE_TITLE,
        "markdown": PAGE_MARKDOWN
    }

    if existing_page_id:
        url = f"{BOOKSTACK_URL}/api/pages/{existing_page_id}"
        req = urllib.request.Request(url, data=json.dumps(payload).encode(), headers=headers, method="PUT")
    else:
        payload["book_id"] = BOOK_ID
        url = f"{BOOKSTACK_URL}/api/pages"
        req = urllib.request.Request(url, data=json.dumps(payload).encode(), headers=headers, method="POST")

    with urllib.request.urlopen(req) as resp:
        res_data = json.loads(resp.read().decode())
        print(f"Successfully published: ID={res_data.get('id')}, Slug={res_data.get('slug')}")
        print(f"URL: {BOOKSTACK_URL}/books/{book_data.get('slug')}/page/{res_data.get('slug')}")

if __name__ == "__main__":
    publish_to_bookstack()
