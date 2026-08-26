#!/usr/bin/env python3
"""Publish built artifacts to ETSI Forge as a GitLab release.

Usage: publish_forge.py <tag>
Env: FORGE_TOKEN (GitLab PAT with api scope).

forge.etsi.org has NO generic package registry (the packages API returns
404 instance-wide). Binaries are therefore uploaded via the project
upload endpoint (POST /projects/:id/uploads, multipart) and attached to
the release as direct asset links. Idempotent-ish: re-uploads orphan old
files but always produce fresh working URLs; an existing release (409)
gets the new links added individually.
"""
import json
import os
import sys
import urllib.error
import urllib.request

BASE = "https://forge.etsi.org/rep/api/v4"
ROOT = "https://forge.etsi.org/rep"
PROJECT = "970"
PROJECT_PATH = "reimes/etsi-portal-tool"


def http_req(method, path, token, body=None, content_type=None):
    req = urllib.request.Request(f"{BASE}{path}", method=method)
    req.add_header("PRIVATE-TOKEN", token)
    if body is not None:
        req.add_header("Content-Type", content_type or "application/json")
    try:
        with urllib.request.urlopen(req, body) as resp:
            payload = resp.read()
            if not payload:
                return resp.status, {}
            try:
                return resp.status, json.loads(payload)
            except ValueError:
                return resp.status, payload.decode(errors="replace")[:300]
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode(errors="replace")[:300]


def head_ok(url):
    req = urllib.request.Request(url, method="HEAD")
    try:
        with urllib.request.urlopen(req) as r:
            return r.status == 200
    except Exception:
        return False


def multipart_upload(field, filename, data):
    boundary = "hermes" + filename.replace(".", "").replace("-", "")[:20] + "7dA"
    parts = [
        (f"--{boundary}\r\n"
         f'Content-Disposition: form-data; name="{field}"; '
         f'filename="{filename}"\r\n'
         f"Content-Type: application/octet-stream\r\n\r\n").encode(),
        data,
        f"\r\n--{boundary}--\r\n".encode(),
    ]
    return b"".join(parts), f"multipart/form-data; boundary={boundary}"


def resolve_url(rel):
    """Find the absolute URL form that actually serves the upload."""
    for cand in dict.fromkeys([f"{ROOT}{rel}", f"{ROOT}/{PROJECT_PATH}{rel}"]):
        if head_ok(cand):
            return cand
    return f"{ROOT}{rel}"  # fallback: first candidate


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

    # 1. upload binaries via project uploads endpoint
    links = []
    for f in files:
        raw = open(os.path.join("dist", f), "rb").read()
        body, ctype = multipart_upload("file", f, raw)
        status, up = http_req("POST", f"/projects/{PROJECT}/uploads", token,
                              body=body, content_type=ctype)
        print(f"upload {f} -> HTTP {status}")
        if status != 201:
            sys.exit(f"upload failed: {up}")
        rel = up.get("url")
        if not rel:
            sys.exit(f"upload response missing url: {up}")
        url = resolve_url(rel)
        print(f"  asset link: {url}")
        links.append({"name": f, "url": url, "direct_asset_link": True})

    # 2. create the release with those links
    notes_path = os.path.join("dist", "NOTES.md")
    notes = open(notes_path).read() if os.path.exists(notes_path) else f"Release {tag}"
    status, rel_body = http_req("POST", f"/projects/{PROJECT}/releases", token, body=json.dumps({
        "tag_name": tag,
        "name": tag,
        "description": notes,
        "assets": {"links": links},
    }).encode())
    print(f"release create -> HTTP {status}")

    # 3. existing release -> attach links individually
    if status == 409:
        print("release exists; adding asset links individually")
        ok = True
        for l in links:
            s, b = http_req(
                "POST", f"/projects/{PROJECT}/releases/{tag}/assets/links", token,
                body=json.dumps(l).encode())
            print(f"link {l['name']} -> HTTP {s}")
            ok = ok and s == 201
        if not ok:
            sys.exit("adding links to existing release failed")

    elif status != 201:
        sys.exit(f"release failed: {rel_body}")

    print(f"DONE: {ROOT}/{PROJECT_PATH}/-/releases/{tag}")


if __name__ == "__main__":
    main()
