#!/usr/bin/env python3
"""Publish built artifacts to ETSI Forge as a GitLab release.

Usage: publish_forge.py <tag> [--notes <file>]
Env: ETSI_FORGE_TOKEN (GitLab PAT with api scope, or write_registry).

Binaries go to the project's **generic package registry**
(PUT /projects/:id/packages/generic/:name/:version/:file) and are attached
to the release as asset links pointing at the registry's download URL.

Asset links use the **API route** (`/api/v4/projects/<path>/packages/generic/
...`), not the web route (`/<ns>/<proj>/-/packages/generic/...`). Verified on
this forge: the web route 302s to /users/sign_in even though the project is
public, so it is useless as a public download link; the API route serves the
file anonymously (HTTP 200, Content-Disposition: attachment).

Note on the alternatives, both verified dead ends on forge.etsi.org:
  - POST /projects/:id/uploads (project uploads endpoint) returns
    HTTP 413 "entity is too large" for the ~40 MB binaries: the instance's
    attachment size limit is a few MB.
  - Release assets uploaded through the CLI/API's own asset-upload use the
    generic package registry anyway, so going direct is equivalent and
    skips a size check.

Re-running is safe: re-uploading an identical file for the same version is
reported by the API as a duplicate and treated as success here.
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
PACKAGE = "etsi-portal-tool"
# Path form for URLs; the numeric PROJECT is used for API calls.
PROJECT_REF = "reimes%2Fetsi-portal-tool"

# Files that make up a release. release_build.sh produces the binaries plus
# SHA256SUMS.txt; a missing checksum file is not fatal (older tags used
# "checksums.txt").
REQUIRED_PREFIX = "etsi-portal-tool-"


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


def upload_package_file(tag, filename, path, token):
    """PUT one file into the generic package registry. Returns (ok, message)."""
    with open(path, "rb") as fh:
        data = fh.read()
    status, body = http_req(
        "PUT",
        f"/projects/{PROJECT}/packages/generic/{PACKAGE}/{tag}/{filename}",
        token,
        body=data,
        content_type="application/octet-stream",
    )
    if status in (200, 201):
        return True, f"HTTP {status}"
    # Re-publishing the same version+filename is rejected as a duplicate;
    # that is the desired state, so treat it as success.
    if "Duplicate" in str(body) or "already exists" in str(body):
        return True, "already present"
    return False, f"HTTP {status}: {body}"


def download_url(tag, filename):
    """Public download URL: the API route serves the file anonymously, the
    web route (/<ns>/<proj>/-/packages/generic/...) redirects to sign-in."""
    return f"{BASE}/projects/{PROJECT_REF}/packages/generic/{PACKAGE}/{tag}/{filename}"


def main():
    args = sys.argv[1:]
    if not args or not args[0].startswith("v"):
        sys.exit(f"usage: {sys.argv[0]} <tag> [--notes <file>]  (tag must start with 'v')")
    tag = args[0]
    notes_path = None
    if len(args) == 3 and args[1] == "--notes":
        notes_path = args[2]
    elif len(args) != 1:
        sys.exit(f"unexpected arguments: {args}")
    token = os.environ.get("ETSI_FORGE_TOKEN")
    if not token:
        sys.exit("ERROR: ETSI_FORGE_TOKEN is not set")

    if not os.path.isdir("dist"):
        sys.exit("ERROR: ./dist not found - run `mise run build-release` first")

    names = sorted(os.listdir("dist"))
    files = [f for f in names if f.startswith(REQUIRED_PREFIX)]
    checksums = [f for f in names if f in ("SHA256SUMS.txt", "checksums.txt")]
    if len(files) < 5:
        sys.exit(f"ERROR: expected >=5 binaries in ./dist, found {files}")
    files += checksums

    # 1. upload to the generic package registry
    links = []
    for filename in files:
        ok, msg = upload_package_file(tag, filename, os.path.join("dist", filename), token)
        print(f"  {filename:<40} {msg}")
        if not ok:
            sys.exit(f"ERROR: uploading {filename} failed: {msg}")
        links.append({"name": filename, "url": download_url(tag, filename), "direct_asset_link": True})

    # 2. create (or update) the release with those asset links. With
    # --notes, the deterministic changelog (scripts/release_notes.py)
    # becomes the description header; without it, the static fallback
    # keeps the old single-arg call shape (e.g. GitHub workflow) working.
    boilerplate = (
        f"Cross-platform `etsi-portal-tool` {tag}.\n\n"
        "Per-platform archives for linux/darwin (amd64, arm64) and windows-amd64, "
        "each containing the tool under `bin/` and the matching documentation "
        "under `site/` (open `site/index.html` in a browser — it works offline), "
        "plus `SHA256SUMS.txt` for verifying the downloads."
    )
    if notes_path:
        with open(notes_path, encoding="utf-8") as fh:
            notes = fh.read().strip()
        description = f"{notes}\n\n---\n\n{boilerplate}"
    else:
        description = boilerplate
    status, body = http_req(
        "POST",
        f"/projects/{PROJECT}/releases",
        token,
        body=json.dumps(
            {"tag_name": tag, "name": tag, "description": description, "assets": {"links": links}}
        ).encode(),
    )
    if status == 409:
        # Release already exists: add any missing asset links one by one.
        print("release already exists; adding asset links individually")
        for link in links:
            st, bd = http_req(
                "POST", f"/projects/{PROJECT}/releases/{tag}/assets/links", token,
                body=json.dumps(link).encode(),
            )
            print(f"  link {link['name']:<40} HTTP {st}" + ("" if st in (200, 201) else f" {bd}"))
    elif status not in (200, 201):
        sys.exit(f"release creation failed: HTTP {status}: {body}")
    else:
        print(f"release created (HTTP {status})")

    print(f"DONE: {ROOT}/{PROJECT_PATH}/-/releases/{tag}")


if __name__ == "__main__":
    main()
