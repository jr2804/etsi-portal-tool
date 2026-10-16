# /// script
# requires-python = ">=3.12"
# dependencies = ["jev-ultrafast @ git+https://github.com/browser-use/jev-ultrafast"]
# ///
"""Trace a real upload through the portal UI, with the chair's own session.

Why this exists (bd etsi-bp6): the Go tool's `tdoc upload` reached the
portal's handler and the SERVER threw

    System.InvalidOperationException: Nullable object must have a value.
      at Etsi.Ngpp.Business.ContributionCoverPage.GenerateCoverPage(...)

for a contribution that carries no file yet. The Go tool cannot tell us
whether the portal's own UI succeeds for the same document - and doing the
browser step by hand is exactly what the owner asked to stop doing. So the
browser work lives here, in Python, and the Go binary stays a clean client.

What it does
  1. Launches nothing itself: it attaches to a browser that already exposes
     CDP (set BU_CDP_WS, e.g. from http://127.0.0.1:9333/json/version).
  2. Injects the cached session cookies for the profile (default `jan`).
  3. Opens ContributionCreation.aspx?primarykeys=<id> and records the state.
  4. Finds the RadUpload file input, attaches the file with
     DOM.setFileInputFiles, clicks the page's own upload trigger.
  5. Waits for the postback and records the outcome: the result page HTML,
     its visible text, whether a file link now exists, and a screenshot.

Everything lands under tmp/trace-upload/<timestamp>/ - gitignored, because
the pages carry personal data.

Usage
    BU_CDP_WS=... .venv/Scripts/python.exe scripts/trace_upload.py \
        --id 345607 --file "<path to .docx>" [--profile jan] [--dry-run]

--dry-run stops after step 3 (no write to the portal).
"""
from __future__ import annotations

import argparse
import json
import os
import sys
import time
from datetime import datetime, timezone
from pathlib import Path

from jev_ultrafast import Browser

REPO = Path(__file__).resolve().parent.parent
CONFIG_ROOT = Path.home() / ".config" / "etsi-portal-tool"
PORTAL = "https://portal.etsi.org"
CONTRIBUTION_URL = PORTAL + "/ngppapp/ContributionCreation.aspx?primarykeys={id}"
# The portal's own UI opens the upload page in a RadWindow with the
# contribution in the QUERY STRING (openRadWinUpload() on the contribution
# page). The Go tool instead fetches this page with TBID only and posts
# hidContributionId, which is the difference this trace exists to test.
UPLOAD_URL = (
    PORTAL
    + "/ngppapp/ContributionUpload.aspx?reloadAfter=true&selected={id}&primarykeys={id}&TBID={tbid}"
)


# `mise run browser` publishes the CDP WebSocket URL here; taking it from the
# file means an agent only has to start the browser, not wire an env var.
WS_FILE = Path(os.environ.get("TEMP") or "/tmp") / "etsi-portal-tool-browser" / "ws.txt"


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--id", required=True, help="numeric contribution id (e.g. 345607)")
    ap.add_argument("--file", help="local file to upload")
    ap.add_argument("--profile", default="jan")
    ap.add_argument("--tbid", default="275", help="committee TBID for the upload page")
    ap.add_argument(
        "--page",
        choices=("contribution", "upload"),
        default="upload",
        help="which page to drive: the UI's upload window (default) or the contribution page",
    )
    ap.add_argument("--dry-run", action="store_true", help="stop before any write")
    ap.add_argument("--wait", type=float, default=6.0, help="seconds to wait after submit")
    ap.add_argument(
        "--settle",
        type=float,
        default=6.0,
        help="seconds to wait for the RadAsyncUpload control to stage the file",
    )
    args = ap.parse_args()

    if not args.dry_run and not args.file:
        raise SystemExit("--file is required unless --dry-run")

    target_url = UPLOAD_URL.format(id=args.id, tbid=args.tbid) if args.page == "upload" else CONTRIBUTION_URL.format(id=args.id)
    # Fail early with a clear message when no browser is up, before any output
    # directory is created.
    resolve_cdp_target()

    stamp = datetime.now(timezone.utc).strftime("%Y%m%d-%H%M%S")
    out_dir = REPO / "tmp" / "trace-upload" / f"{stamp}-{args.id}"
    out_dir.mkdir(parents=True, exist_ok=True)
    log(f"output: {out_dir}")

    cookies = load_cookies(args.profile)
    log(f"session: {len(cookies)} cookie(s) from profile {args.profile!r}")

    browser = Browser(target_url)
    try:
        browser.call("Network.enable")
        n = inject_cookies(browser, cookies)
        log(f"cookies injected: {n}")
        # Re-navigate now that the jar is populated.
        browser.call("Page.navigate", url=target_url)
        time.sleep(2.0)

        before = snapshot(browser, out_dir, "01-before")
        if args.dry_run:
            log("dry run: stopping before any write")
            return 0

        file_path = Path(args.file).resolve()
        if not file_path.exists():
            raise SystemExit(f"no such file: {file_path}")

        # The RadUpload control renders its file input from script, so find it
        # through the DOM rather than by id.
        node_info = browser.evaluate(
            """(() => {
              const inp = document.querySelector('input[type=file]');
              if (!inp) return null;
              inp.setAttribute('data-jevtrace', '1');
              return {name: inp.name, id: inp.id, accept: inp.accept};
            })()"""
        )
        if not node_info:
            log("no file input on the page - dumping state for inspection")
            snapshot(browser, out_dir, "02-no-file-input")
            return 2
        log(f"file input: {node_info}")

        doc = browser.call("DOM.getDocument", depth=-1)
        root = doc["root"]["nodeId"]
        node_id = browser.call(
            "DOM.querySelector", nodeId=root, selector="input[type=file][data-jevtrace='1']"
        )["nodeId"]
        browser.call("DOM.setFileInputFiles", files=[str(file_path)], nodeId=node_id)
        log(f"attached: {file_path.name}")

        # RadAsyncUpload stages the file through its own handler and only then
        # fills hidFileName, which the form POST sends. Give it the time to
        # finish before triggering the submit, and report what it staged.
        time.sleep(args.settle)
        staged = browser.evaluate(
            "(document.getElementById('hidFileName')||{}).value || null"
        )
        log(f"staged hidFileName: {staged!r}")

        # The page's own trigger: <input type="submit" name="hidUploadDoc" value="">
        clicked = browser.evaluate(
            """(() => {
              const btn = document.querySelector('#hidUploadDoc');
              if (btn && typeof btn.click === 'function') { btn.click(); return 'hidUploadDoc'; }
              const form = document.querySelector('form');
              if (form) { form.submit(); return 'form.submit'; }
              return null;
            })()"""
        )
        log(f"submitted via: {clicked}")
        time.sleep(args.wait)

        after = snapshot(browser, out_dir, "03-after-upload-page")

        # The upload page never shows the file: the evidence lives on the
        # contribution page's file link (and in hidLongName). Re-read that page
        # - checking the upload page itself reports a false negative (it did on
        # the first run of this script, while the file was in fact attached).
        browser.call("Page.navigate", url=CONTRIBUTION_URL.format(id=args.id))
        time.sleep(3.0)
        final = snapshot(browser, out_dir, "04-contribution-after")
        published = browser.evaluate(
            "(document.getElementById('hidLongName')||{}).value || null"
        )

        verdict = {
            "id": args.id,
            "file": str(file_path),
            "dry_run": False,
            "file_link_before": before["file_link"],
            "file_link_after": final["file_link"],
            "published_name": published,
            "upload_page_errors": after["error_labels"],
            "ui_upload_succeeded": bool(
                final["file_link"] and final["file_link"] != before["file_link"]
            )
            or bool(published),
        }
        (out_dir / "verdict.json").write_text(
            json.dumps(verdict, ensure_ascii=False, indent=2), encoding="utf-8"
        )
        log("VERDICT: " + json.dumps(verdict, ensure_ascii=False))
        return 0
    finally:
        browser.close()


def resolve_cdp_target() -> str:
    """Make sure browser_harness can find the browser before it is used."""
    ws = (os.environ.get("BU_CDP_WS") or "").strip()
    if ws:
        return ws
    if WS_FILE.exists():
        ws = WS_FILE.read_text(encoding="utf-8").strip()
        if ws:
            os.environ["BU_CDP_WS"] = ws
            log(f"using the debug browser from {WS_FILE}")
            return ws
    raise SystemExit(
        "no debug browser: run `mise run browser` first (or set BU_CDP_WS to a "
        "CDP WebSocket URL)"
    )


def load_cookies(profile: str) -> list[dict]:
    path = CONFIG_ROOT / profile / "session.json"
    if not path.exists():
        raise SystemExit(f"no session for profile {profile!r} at {path}")
    cookies = json.loads(path.read_text(encoding="utf-8"))
    if not isinstance(cookies, list):
        raise SystemExit(f"unexpected session shape in {path}")
    return cookies


def inject_cookies(browser: Browser, cookies: list[dict]) -> int:
    """CDP Network.setCookie per cookie. The jar must cover portal.etsi.org."""
    set_count = 0
    for c in cookies:
        params = {
            "name": c["name"],
            "value": c["value"],
            "domain": c.get("domain") or ".etsi.org",
            "path": c.get("path") or "/",
            # httpOnly + secure are what the portal sets; CDP needs them to
            # send the cookie on the authenticated requests.
            "httpOnly": True,
            "secure": True,
        }
        try:
            browser.call("Network.setCookie", **params)
            set_count += 1
        except Exception as exc:  # noqa: BLE001 - report and keep going
            log(f"  cookie {c['name']} rejected: {exc}")
    return set_count


def snapshot(browser: Browser, out_dir: Path, tag: str) -> dict:
    """Record the page: URL, title, visible text, file-link state, HTML."""
    state = {
        "tag": tag,
        "url": browser.evaluate("location.href"),
        "title": browser.evaluate("document.title"),
        "text": browser.evaluate("document.body.innerText"),
        "error_labels": browser.evaluate(
            "(Array.from(document.querySelectorAll('[id*=lblError],[id*=lblMessage],[id*=lblInfo]'))"
            ".map(e => e.innerText).filter(t => t && t.trim()))"
        ),
        "file_link": browser.evaluate(
            "(document.querySelector('#Tabs_TabGeneral_hlinkFile')||{}).href || null"
        ),
        "file_inputs": browser.evaluate(
            "(Array.from(document.querySelectorAll('input[type=file]'))"
            ".map(i => ({id: i.id, name: i.name, visible: !!(i.offsetWidth||i.offsetHeight)})))"
        ),
        "hidden_basics": browser.evaluate(
            "(Object.fromEntries(Array.from(document.querySelectorAll('input[type=hidden]'))"
            ".filter(i => /hid(ContributionId|Action|FileName|UploadDoc|LongName|StatusValue|UID)$/.test(i.id))"
            ".map(i => [i.id, i.value])))"
        ),
    }
    (out_dir / f"{tag}.html").write_text(
        browser.evaluate("document.documentElement.outerHTML") or "", encoding="utf-8"
    )
    (out_dir / f"{tag}.json").write_text(
        json.dumps(state, ensure_ascii=False, indent=2), encoding="utf-8"
    )
    log(f"  [{tag}] title={state['title']!r} file_link={state['file_link']!r} "
        f"errors={state['error_labels']!r} file_inputs={state['file_inputs']!r}")
    return state


def log(msg: str) -> None:
    print(msg, file=sys.stderr, flush=True)


if __name__ == "__main__":
    sys.exit(main())
