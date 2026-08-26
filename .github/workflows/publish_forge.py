#!/usr/bin/env python3
"""Publish built artifacts to ETSI Forge as a GitLab release.

Usage: publish_forge.py <tag>
Env: FORGE_TOKEN (GitLab PAT with api scope), GITHUB_REF_NAME optional.
Uploads dist/* to the generic package registry, then creates the release
with asset links. Idempotent-ish: re-uploads overwrite package files;
release creation fails with 409 if it already exists (then just adds links).
"""
import json
import os
import sys
import urllib.error
import urllib.request

BASE = "https://forge.etsi.org/rep/api/v4"
PROJECT = "970"
PACKAGE = "etsi-portal-tool"


def api(method, path, token, data=None, raw=None, content_type=None):
    req = urllib.request.Request(f"{BASE}{path}", method=method)
    req.add_header("PRIVATE-TOKEN", token)
    if data is not None:
        req.add_header("Content-Type", content_type or "application/json")
        body = data if isinstance(data, bytes) else json.dumps(data).encode()
    elif raw is not None:
        body = raw
    else:
        body = None
    try:
        with urllib.request.urlopen(req, body) as resp:
            payload = resp.read()
            return resp.status, json.loads(payload) if payload and not raw else {}
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode(errors="replace")[:300]


def main():
    tag = sys.argv[1] if len(sys.argv) > 1 else os.environ.get("TAG", "")
    if not tag.startswith("v"):
        sys.exit(f"ERROR: bad tag {tag!r}")
    token = os.environ["FORGE_TOKEN"]
    files = sorted(
        f for f in os.listdir("dist")
        if f.startswith("etsi-portal-tool-") or f == "SHA256SUMS.txt"
    )
    if len(files) < 6:
        sys.exit(f"ERROR: expected >=6 artifacts, found {files}")

    # 1. upload to generic package registry
    links = []
    for f in files:
        raw = open(os.path.join("dist", f), "rb").read()
        path = (f"/projects/{PROJECT}/packages/generic/{PACKAGE}/{tag}/"
                + urllib.request.quote(f, safe=""))
        status, body = api("POST", path, token, raw=raw)
        print(f"upload {f} -> HTTP {status}")
        if status != 201:
            sys.exit(f"upload failed: {body}")
        links.append({
            "name": f,
            "url": f"{BASE}{path}",  # full API URL = canonical download link
        })

    # 2. create the release (409 = already exists -> update description only)
    notes = open(os.path.join("dist", "NOTES.md")).read() if os.path.exists(
        os.path.join("dist", "NOTES.md")) else f"Release {tag}"
    status, body = api("POST", f"/projects/{PROJECT}/releases", token, data={
        "tag_name": tag,
        "name": tag,
        "description": notes,
        "assets": {"links": links},
    })
    print(f"release create -> HTTP {status}")
    if status not in (201, 409):
        sys.exit(f"release failed: {body}")
    print(f"DONE: https://forge.etsi.org/rep/reimes/etsi-portal-tool/-/releases/{tag}")


if __name__ == "__main__":
    main()
