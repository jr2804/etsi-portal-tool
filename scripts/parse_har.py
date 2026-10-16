#!/usr/bin/env python3
"""Summarise the interesting request chain from a DevTools HAR capture.

Designed for ASP.NET WebForms flows on portal.etsi.org: keeps only .aspx/.svc
document traffic, prints one line per request, and for POSTs the form fields
that matter for postback replay (event targets, hidden WI/contact fields,
Telerik client state).

Usage:
    python scripts/parse_har.py <capture.har> [--bodies N]

With --bodies N, additionally dumps the first N matching POST bodies verbatim.
"""
from __future__ import annotations

import argparse
import html
import json
import sys
import urllib.parse
from pathlib import Path

INTERESTING_SUBSTRINGS = (
    ".aspx",
    ".svc",
    ".ashx",
)
SKIP_URL_PARTS = (
    "/App_Themes/",
    "/WebResource.axd",
    "/ScriptResource.axd",
    "/Telerik.Web.UI.WebResource",
    "/Img/",
    "/images/",
    ".css",
    ".js?",
    ".js ",
    ".png",
    ".gif",
    ".woff",
)

# Form fields whose values matter when replaying a postback chain.
FIELD_SUBSTRINGS = (
    "__EVENTTARGET",
    "__EVENTARGUMENT",
    "hidWorkItemIds",
    "hidSaveButton",
    "selectedWIs",
    "lstWI",
    "tbFilter",
    "hndWiId",
    "hndfkContribution",
    "hidDone",
    "btnOK",
    "btnFilter",
    "ChangeRWI",
    "hidddlWI",
    "hidNewReleatedWIs",
    "hidRelatedWI",
    "RadAjaxManager",
    "RadAjaxPanel",
    "ClientState",
    "hidContributionId",
    "hidUID",
    "hidPersonId",
    "hidMainContactChangedValue",
    "hidchkNotification",
    "hidddlMainContact",
    "hidAction",
    "hidTbId",
    "hidPopupEventName",
    "hidAddButtonClick",
    "hidCurrentSelection",
    "hidFullView",
    "hidNotifyOnSave",
)


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("har", type=Path)
    ap.add_argument("--bodies", type=int, default=0, help="dump first N matching POST bodies verbatim")
    args = ap.parse_args()

    data = json.loads(args.har.read_text(encoding="utf-8", errors="replace"))
    entries = data.get("log", {}).get("entries", [])
    rows, dumped = [], 0
    for e in entries:
        rd = request_data(e)
        if rd is None:
            continue
        rows.append(rd)
        if args.bodies and rd["method"] == "POST" and dumped < args.bodies:
            txt = rd["post_data"].get("text")
            if txt:
                print(f"--- BODY {rd['started']} {rd['url'].split('?')[0].split('/')[-1]}\n{txt[:4000]}\n")
                dumped += 1

    print(f"{args.har.name}: {len(entries)} entries, {len(rows)} interesting\n")
    for r in rows:
        loc = r["url"].split("portal.etsi.org")[-1]
        loc = loc.split("?")[0]
        qs = ("?" + r["url"].split("?", 1)[1][:100]) if "?" in r["url"] else ""
        line = f"{r['started']} {r['type'][:4]:4} {r['status']:3} {r['method']:4} {loc}{qs}"
        print(line)
        if r["method"] == "POST":
            fields = summarise_fields(r["post_data"])
            if fields:
                print(f"        -> {fields}")
    return 0


def request_data(entry: dict) -> dict | None:
    req = entry.get("request", {})
    url = req.get("url", "")
    if not any(s in url for s in INTERESTING_SUBSTRINGS):
        return None
    if any(s in url for s in SKIP_URL_PARTS):
        return None
    pd = entry.get("_resourceType", "")
    return {
        "started": entry.get("startedDateTime", "")[11:23],  # HH:MM:SS.mmm
        "type": pd,
        "method": req.get("method", ""),
        "url": url,
        "status": entry.get("response", {}).get("status", 0),
        "post_data": req.get("postData", {}),
    }


def summarise_fields(post: dict) -> str:
    params = post.get("params") or []
    if not params and post.get("text"):
        params = [
            {"name": kv.split("=", 1)[0], "value": urllib.parse.unquote_plus(kv.split("=", 1)[1]) if "=" in kv else ""}
            for kv in post["text"].split("&")
        ]
    keep = []
    for p in params:
        name = p.get("name", "")
        if any(s in name for s in FIELD_SUBSTRINGS):
            value = html.unescape(p.get("value", ""))
            if len(value) > 60:
                value = value[:57] + "..."
            keep.append(f"{name}={value}" if value else name)
    if len(keep) > 18:
        shown = keep[:18]
        return ", ".join(shown) + f" … (+{len(keep) - 18} more fields)"
    return ", ".join(keep)


if __name__ == "__main__":
    sys.exit(main())
