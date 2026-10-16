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
  5. Records the upload's own CDP traffic (Traffic below): every request and
     response of the page, of RadAsyncUpload's staging handler and of the
     postback that consumes the staged file, with the handler's JSON reply.
     bd etsi-5xy: the portal ignores a file posted in the form multipart, so
     this exchange is the only trustworthy description of what it wants.
  6. Waits for the postback and records the outcome: the result page HTML, its
     visible text, the contribution's upload history and its file link.

Everything lands under tmp/trace-upload/<timestamp>/ - gitignored, because the
pages carry personal data. The capture holds no document bytes: multipart parts
are summarised (name, filename, content type, size) and only ASP.NET state
fields keep a value.

Usage
    BU_CDP_WS=... .venv/Scripts/python.exe scripts/trace_upload.py \
        --id 345607 --file "<path to .docx>" [--profile jan] [--dry-run]

STAGING IS NOT A READ, AND THE PAGE PUBLISHES ON ITS OWN. Attaching a file runs
the control's upload, then the page's own success callback, then the postback that
registers - and therefore publishes - what was staged:

    function OnClientFileUploaded(sender, args) {      // RadAsyncUpload's callback
        document.getElementById('hidFileName').value = args.get_fileInfo().FileName;
        updateFileName();                              // -> clicks btnReloadFileName
    }
    function updateFileName() {
        var btn = document.getElementById('btnReloadFileName');
        if (btn) btn.click();
    }

That click is the btnReloadFileName postback, the registration, the PUBLISH step
(bd etsi-5xy). So --stage-only disarms the chain before it attaches anything (the
trigger element is removed, __doPostBack is replaced by one that only records the
attempt, and the upload page's postbacks are blocked at the network layer),
refuses to attach a file when that fails, and checks afterwards that no postback
reached the page. --dry-run attaches nothing at all and is the mode for
inspection: it loads the page, disarms the chain and proves the disarm by
attempting the page's own trigger and showing that no request left the browser.
"""
from __future__ import annotations

import argparse
import base64
import json
import os
import re
import sys
import time
from datetime import datetime, timezone
from email import message_from_string
from pathlib import Path
from urllib.parse import parse_qs

from browser_harness.helpers import cdp as raw_cdp, drain_events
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

# The upload's own exchanges (Traffic): the page itself (the RadAjax postback that
# registers the staged file), RadAsyncUpload's staging handler and its progress
# handler. Plain WebResource.axd css/js/image traffic is skipped.
UPLOAD_PATH = "ContributionUpload.aspx"
CAPTURE_URL_SUBSTRINGS = (
    UPLOAD_PATH,
    "type=rau",
    "RadUploadProgressHandler",
)

# The page's own publish chain, quoted from its rendered HTML. Attaching a file
# runs the control's upload, then its success callback, then updateFileName():
#
#     function OnClientFileUploaded(sender, args) {
#         document.getElementById('hidFileName').value = args.get_fileInfo().FileName;
#         updateFileName();
#     }
#     function updateFileName() {
#         var btn = document.getElementById('btnReloadFileName');
#         if (btn) btn.click();
#     }
#
# and that click is the btnReloadFileName postback - the registration, which is the
# PUBLISH step (bd etsi-5xy). Staging alone therefore writes unless this chain is
# disarmed first.
DISARM_JS = """(() => {
  const btn = document.getElementById('btnReloadFileName');
  if (btn) btn.remove();
  window.__jevtracePostbacks = [];
  window.__doPostBack = function (target) {
    window.__jevtracePostbacks.push(String(target));
  };
  return {
    trigger_removed: !document.getElementById('btnReloadFileName'),
    postback_replaced: String(window.__doPostBack).includes('__jevtracePostbacks'),
  };
})()"""


# `mise run browser` publishes the CDP WebSocket URL here; taking it from the
# file means an agent only has to start the browser, not wire an env var.
WS_FILE = Path(os.environ.get("TEMP") or "/tmp") / "etsi-portal-tool-browser" / "ws.txt"


class Traffic:
    """The upload's own CDP traffic, with bodies pulled from the browser.

    bd etsi-5xy: the portal accepts a file posted in the form multipart and
    attaches nothing, so the bytes have to go through RadAsyncUpload's staging
    handler first. Nothing documents what that handler wants, so the tracer
    records the real exchange instead: the request line, the query string, the
    request headers, the shape of the body, and the handler's own reply.

    Document bytes are never written down - a multipart body is summarised per
    part (name, filename, content type, size), and only the ASP.NET state fields
    the postback contract turns on keep a value.
    """

    #: Field names whose value the postback contract turns on; everything else
    #: is only sized (values can be huge, and the page holds personal data).
    #: `file` is deliberately absent - its value is the document itself.
    KEEP_VALUE = re.compile(
        r"^(hid|RadUpload|__EVENTTARGET|__EVENTARGUMENT|"
        r"SearchFormScriptManager1|rauPostData|metadata|fileName|contentType|lastModifiedDate)$"
    )
    VALUE_MAX = 2100
    BODY_MAX = 4000
    #: Cookie values (the session) never belong in a capture file.
    REDACTED_HEADERS = ("cookie", "authorization", "set-cookie")

    def __init__(self) -> None:
        self.entries: dict[str, dict] = {}
        self.order: list[str] = []
        self.session: str | None = None
        self.seen = 0

    def drain(self, browser: Browser) -> int:
        """Fold the daemon's buffered CDP events into the capture.

        Events are matched on URL, not on session: the daemon buffers every
        attached target's traffic, and a session filter that happens to differ
        from the daemon's notion of "active session" would silently capture
        nothing. Each entry records which session it came from instead.
        """
        if self.session is None:
            self.session = browser.session
        added = 0
        for event in drain_events():
            method = event.get("method")
            params = event.get("params") or {}
            request_id = params.get("requestId")
            if method == "Network.requestWillBeSent":
                request = params.get("request") or {}
                url = request.get("url") or ""
                if not any(s in url for s in CAPTURE_URL_SUBSTRINGS):
                    continue
                self.seen += 1
                if request_id not in self.entries:
                    self.order.append(request_id)
                session_id = event.get("session_id")
                self.entries[request_id] = {
                    "seq": self.seen,
                    "session_id": session_id,
                    "own_session": session_id == self.session,
                    "method": request.get("method"),
                    "url": url,
                    "resource_type": params.get("type"),
                    "request_headers": self._headers(request.get("headers")),
                    "post_data": self._post_data(
                        request.get("postData"), request.get("headers")
                    ),
                    "status": None,
                    "mime_type": None,
                    "response_headers": None,
                    "body": None,
                }
                added += 1
            elif method == "Network.responseReceived" and request_id in self.entries:
                response = params.get("response") or {}
                entry = self.entries[request_id]
                entry["status"] = response.get("status")
                entry["mime_type"] = response.get("mimeType")
                entry["response_headers"] = self._headers(response.get("headers"))
                added += 1
        return added

    def fetch_bodies(self, browser: Browser, timeout: float = 30.0) -> None:
        """Pull each captured exchange's bodies out of the browser.

        The staging handler's reply is the point: it carries the staged file's
        identity, which the postback then sends back. Bodies are read while the
        request is still alive, so this runs before the next navigation - and
        with a generous timeout, because a postback in flight keeps the browser
        busy for seconds (the client's own default is 5 s).
        """
        for request_id, entry in self.entries.items():
            if entry["body"] is None:
                try:
                    body = browser.call(
                        "Network.getResponseBody", requestId=request_id, _response_timeout=timeout
                    )["body"]
                except Exception as exc:  # noqa: BLE001 - a missing body is a finding too
                    entry["body"] = f"<unavailable: {exc}>"
                else:
                    if len(body) <= self.BODY_MAX:
                        entry["body"] = body
                    else:
                        entry["body"] = (
                            body[: self.BODY_MAX] + f"<{len(body) - self.BODY_MAX} more chars>"
                        )
            if (entry["post_data"] or {}).get("parts") or (entry["post_data"] or {}).get("fields"):
                continue
            # A streamed body (XHR with FormData) is not reported in
            # requestWillBeSent; ask for it while the request is still known.
            try:
                post_data = browser.call(
                    "Network.getRequestPostData", requestId=request_id, _response_timeout=timeout
                )["postData"]
            except Exception:  # noqa: BLE001 - absence is itself the finding
                continue
            entry["post_data"] = self._post_data(post_data, entry["request_headers"])

    def write(self, out_dir: Path) -> Path:
        path = out_dir / "capture.json"
        path.write_text(
            json.dumps(
                {
                    "session": self.session,
                    "exchanges": [self.entries[k] for k in self.order],
                },
                ensure_ascii=False,
                indent=2,
            ),
            encoding="utf-8",
        )
        return path

    def _headers(self, headers: dict | None) -> dict | None:
        if not headers:
            return None
        return {
            name: ("<redacted>" if name.lower() in self.REDACTED_HEADERS else value)
            for name, value in headers.items()
        }

    def _post_data(self, post_data: str | None, headers: dict | None) -> dict | None:
        """Describe the request body: its shape, never the document bytes."""
        content_type = (headers or {}).get("Content-Type", "")
        if post_data is None:
            return {"content_type": content_type, "post_data": "<not reported>"}
        post_data = self._decoded(post_data, content_type)
        if content_type.startswith("multipart/form-data"):
            parts = self._parts(content_type, post_data)
            return {
                "content_type": content_type,
                "length": len(post_data),
                "parts": parts,
                # Telerik's rau body can nest a multipart inside the part, which
                # no parser splits for us; keep the header region (bounded) so the
                # shape stays readable without writing the document out.
                "raw_head": None if any(p["name"] for p in parts) else post_data[:600],
            }
        if content_type.startswith("application/x-www-form-urlencoded"):
            fields: dict[str, list[str]] = {}
            for name, values in parse_qs(post_data, keep_blank_values=True).items():
                for value in values:
                    fields.setdefault(name, []).append(self._value(name, value))
            return {
                "content_type": content_type,
                "length": len(post_data),
                "fields": fields,
            }
        return {"content_type": content_type, "length": len(post_data)}

    def _decoded(self, post_data: str, content_type: str) -> str:
        """Undo Chrome's base64 for a binary body.

        Network.getRequestPostData has no base64 flag, and a multipart body that
        carries a document comes back encoded. The tell is that the declared
        boundary is absent from the reported string while base64-decoding it
        produces one that contains it.
        """
        boundary = ""
        for param in content_type.split(";")[1:]:
            if param.strip().startswith("boundary="):
                boundary = param.split("=", 1)[1].strip().strip('"')
        if not boundary or boundary in post_data:
            return post_data
        try:
            decoded = base64.b64decode(post_data, validate=False).decode("utf-8", "replace")
        except Exception:  # noqa: BLE001 - not base64 after all
            return post_data
        return decoded if boundary in decoded else post_data

    def _parts(self, content_type: str, post_data: str) -> list[dict]:
        message = message_from_string(
            f"Content-Type: {content_type}\r\nMIME-Version: 1.0\r\n\r\n{post_data}"
        )
        parts = []
        for part in message.walk():
            if part.is_multipart():
                continue
            name = part.get_param("name", header="content-disposition") or ""
            payload = part.get_payload()
            payload = payload if isinstance(payload, str) else ""
            parts.append(
                {
                    "name": name,
                    "filename": part.get_filename(),
                    "content_type": part.get_content_type(),
                    "size": len(payload),
                    "value": self._value(name, payload),
                }
            )
        return parts

    def _value(self, name: str, value: str) -> str:
        """Keep the state fields verbatim (bounded); size everything else."""
        if not self.KEEP_VALUE.match(name):
            return f"<{len(value)} chars>"
        if len(value) <= self.VALUE_MAX:
            return value
        return value[: self.VALUE_MAX] + f"<{len(value) - self.VALUE_MAX} more chars>"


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
    ap.add_argument(
        "--dry-run",
        action="store_true",
        help="attach nothing: load the page, disarm the publish chain and prove the disarm",
    )
    ap.add_argument(
        "--stage-only",
        action="store_true",
        help="stage the bytes and stop; disarms the page's own publish postback first "
        "and refuses to attach when that fails",
    )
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
    traffic = Traffic()
    try:
        # maxPostDataSize: the upload's multipart body is small, and its shape is
        # the point of the capture (bd etsi-5xy).
        browser.call("Network.enable", maxPostDataSize=1 << 20)
        n = inject_cookies(browser, cookies)
        log(f"cookies injected: {n}")
        # Re-navigate now that the jar is populated.
        browser.call("Page.navigate", url=target_url)
        time.sleep(2.0)
        traffic.drain(browser)

        before = snapshot(browser, out_dir, "01-before")
        if args.dry_run:
            # Nothing is staged in this mode, so nothing can be published even if a
            # guard fails: disarm the chain, then prove it by running the page's own
            # registration trigger and showing that no request left the browser.
            guard = disarm_publish_chain(browser)
            log(f"guard: {guard or 'NOT ARMED'}")
            attempted = evaluate(
                browser,
                "(() => {"
                " if (typeof updateFileName === 'function') { updateFileName(); }"
                " __doPostBack('btnReloadFileName', '');"
                " return window.__jevtracePostbacks; })()",
            )
            time.sleep(1.0)
            traffic.drain(browser)
            leaked = page_postbacks(traffic)
            log(f"page trigger attempt: {attempted!r}; postbacks that left the browser: {len(leaked)}")
            if not guard or leaked:
                log("the publish chain could not be disarmed - do not treat a staging run as safe")
                return 3
            log("guard verified: the page's publish trigger is inert")
            return 0

        file_path = Path(args.file).resolve()
        if not file_path.exists():
            raise SystemExit(f"no such file: {file_path}")

        # The RadUpload control renders its file input from script, so find it
        # through the DOM rather than by id.
        node_info = evaluate(
            browser,
            """(() => {
              const inp = document.querySelector('input[type=file]');
              if (!inp) return null;
              inp.setAttribute('data-jevtrace', '1');
              return {name: inp.name, id: inp.id, accept: inp.accept};
            })()""",
        )
        if not node_info:
            log("no file input on the page - dumping state for inspection")
            snapshot(browser, out_dir, "02-no-file-input")
            return 2
        log(f"file input: {node_info}")

        if args.stage_only:
            # The page publishes on upload success (see DISARM_JS), so the file is
            # only attached once that chain is inert: no disarm, no attach.
            guard = disarm_publish_chain(browser)
            if not guard:
                log("stage-only: the page's publish chain could not be disarmed - refusing to attach")
                snapshot(browser, out_dir, "02-guard-failed")
                return 3
            log(f"stage-only: publish chain disarmed {guard}")

        doc = browser.call("DOM.getDocument", depth=-1)
        root = doc["root"]["nodeId"]
        node_id = browser.call(
            "DOM.querySelector", nodeId=root, selector="input[type=file][data-jevtrace='1']"
        )["nodeId"]
        browser.call("DOM.setFileInputFiles", files=[str(file_path)], nodeId=node_id)
        log(f"attached: {file_path.name}")

        # RadAsyncUpload stages the file through its own handler and only then
        # fills hidFileName, which the form POST sends. Give it the time to
        # finish, then record what it staged: the control puts the staged file's
        # identity into its own hidden fields, which is what the postback sends.
        time.sleep(args.settle)
        traffic.drain(browser)
        staged_page = snapshot(browser, out_dir, "02-staged")
        staged = staged_page["hidden_basics"].get("hidFileName")
        log(f"staged hidFileName: {staged!r} radupload: {staged_page['radupload_state']!r}")
        # The staging reply is only readable while its request is alive.
        traffic.fetch_bodies(browser)
        if args.stage_only:
            # The guard's second half: the page stages and then registers by itself
            # (see DISARM_JS). Nothing was attached without the disarm above, so any
            # postback that still reached the page is a defect worth failing on.
            leaked = page_postbacks(traffic)
            if leaked:
                log(
                    "STAGE-ONLY GUARD FAILED: "
                    f"{len(leaked)} postback(s) reached the upload page ({leaked[0]['url'][:120]}) - "
                    "the portal may have published what was staged"
                )
                return 4
            log("stage only: staged, disarmed, and stopped - no postback reached the upload page")
            return 0

        # The page's own trigger: <input type="submit" name="hidUploadDoc" value="">
        clicked = evaluate(
            browser,
            """(() => {
              const btn = document.querySelector('#hidUploadDoc');
              if (btn && typeof btn.click === 'function') { btn.click(); return 'hidUploadDoc'; }
              const form = document.querySelector('form');
              if (form) { form.submit(); return 'form.submit'; }
              return null;
            })()""",
        )
        log(f"submitted via: {clicked}")
        # The postback occupies the browser (and the daemon) for seconds, and the
        # page closes its own window when it is done, so the result has to be
        # read while it arrives and the final state from a fresh tab.
        outcome = wait_for_submit(browser, traffic)
        log(f"postback: {outcome}")
        traffic.drain(browser)
        traffic.fetch_bodies(browser)

        if outcome == "closed":
            after_labels: list[str] = []
            after_link = None
            log("the upload page closed its own window; reading the result in a new tab")
            result_browser = Browser(CONTRIBUTION_URL.format(id=args.id))
            try:
                time.sleep(3.0)
                traffic.drain(result_browser)
                final = snapshot(result_browser, out_dir, "04-contribution-after")
                published = evaluate(
                    result_browser,
                    "(document.getElementById('hidLongName')||{}).value || null",
                )
            finally:
                result_browser.close()
        else:
            after = snapshot(browser, out_dir, "03-after-upload-page")
            after_labels = after["error_labels"]
            after_link = after["file_link"]
            # The upload page never shows the file: the evidence lives on the
            # contribution page's file link (and in hidLongName). Re-read that
            # page - checking the upload page itself reports a false negative (it
            # did on the first run of this script, while the file was attached).
            browser.call("Page.navigate", url=CONTRIBUTION_URL.format(id=args.id))
            time.sleep(3.0)
            traffic.drain(browser)
            final = snapshot(browser, out_dir, "04-contribution-after")
            published = evaluate(
                browser, "(document.getElementById('hidLongName')||{}).value || null"
            )

        before_rows = before.get("upload_history") or []
        after_rows = final.get("upload_history") or []
        row_added = len(after_rows) > len(before_rows)

        verdict = {
            "id": args.id,
            "file": str(file_path),
            "dry_run": False,
            "postback": outcome,
            "tab_closed_by_page": outcome == "closed",
            "file_link_before": before["file_link"],
            "file_link_after": final["file_link"],
            "published_name": published,
            "upload_page_errors": after_labels,
            "upload_page_file_link": after_link,
            # The upload history is the portal's own event log and only a real
            # attach appends to it. A file link and hidLongName only say that a
            # payload EXISTS, which a dropped replacement leaves untouched (that
            # false positive is what bd etsi-hro is about).
            "upload_history_rows_before": len(before_rows),
            "upload_history_rows_after": len(after_rows),
            "upload_history_added": row_added,
            "ui_upload_succeeded": row_added,
            "traffic_exchanges": len(traffic.order),
        }
        (out_dir / "verdict.json").write_text(
            json.dumps(verdict, ensure_ascii=False, indent=2), encoding="utf-8"
        )
        log("VERDICT: " + json.dumps(verdict, ensure_ascii=False))
        return 0
    finally:
        # The capture is evidence even when the run stops early: the staging
        # handler's reply is what describes the contract. Bodies were taken at
        # each point where they were still readable.
        try:
            log(f"capture: {traffic.write(out_dir)} ({len(traffic.order)} exchange(s))")
        except Exception as exc:  # noqa: BLE001 - never hide the real failure
            log(f"capture failed: {exc}")
        browser.close()


def disarm_publish_chain(browser: Browser) -> dict:
    """Make the page's own publish chain inert. An empty dict means it did not work.

    A caller that is about to attach a file must refuse to attach when this returns
    empty, because the page publishes on upload success (see DISARM_JS).
    """
    network_block = False
    try:
        # Belt as well as braces: a JavaScript guard is only as good as the page's
        # script, so the upload page's own postbacks are blocked at the network
        # layer too. setBlockedURLs is deprecated but is the command that drops a
        # request outright; where a browser refuses it, the JS guard is what stands
        # and the run says so.
        browser.call("Network.setBlockedURLs", urls=[f"*{UPLOAD_PATH}*"])
        network_block = True
    except Exception as exc:  # noqa: BLE001 - report it, never hide it
        log(f"network block unavailable ({exc}); relying on the page-side guard")
    state = evaluate(browser, DISARM_JS) or {}
    state["network_block"] = network_block
    if state.get("trigger_removed") and state.get("postback_replaced"):
        return state
    return {}


def page_postbacks(traffic: Traffic) -> list[dict]:
    """The requests that reached the upload page itself: its own postbacks."""
    return [
        entry
        for entry in traffic.entries.values()
        if entry["method"] == "POST" and UPLOAD_PATH in entry["url"]
    ]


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


def wait_for_submit(browser: Browser, traffic: Traffic, seconds: float = 60.0) -> str:
    """Wait for the upload postback. Returns "closed", "settled" or "timeout".

    Bodies are taken while the loop runs: the submit's response is the page the
    portal returns, and it is gone for good once the tab closes itself.
    """
    deadline = time.time() + seconds
    while time.time() < deadline:
        traffic.drain(browser)
        traffic.fetch_bodies(browser, timeout=5.0)
        if not target_alive(browser):
            return "closed"
        try:
            if evaluate(browser, "document.readyState", timeout=5.0) == "complete":
                return "settled"
        except Exception:  # noqa: BLE001 - the postback is still in flight
            pass
        time.sleep(0.5)
    return "timeout"


def target_alive(browser: Browser) -> bool:
    """Is the traced tab still there? The upload page closes its own window.

    ContributionUpload.aspx is a RadWindow in the portal's UI and closes itself
    once the postback is done; a tab opened over CDP really does close, after
    which every call on its session hangs until it times out (observed live).
    """
    try:
        infos = raw_cdp("Target.getTargets").get("targetInfos", [])
    except Exception:  # noqa: BLE001 - cannot tell, so keep going
        return True
    return any(info.get("targetId") == browser.target for info in infos)


def snapshot(browser: Browser, out_dir: Path, tag: str) -> dict:
    """Record the page: URL, title, visible text, file-link state, HTML."""
    state = {
        "tag": tag,
        "url": evaluate(browser, "location.href"),
        "title": evaluate(browser, "document.title"),
        "text": evaluate(browser, "document.body.innerText"),
        "error_labels": evaluate(
            browser,
            "(Array.from(document.querySelectorAll('[id*=lblError],[id*=lblMessage],[id*=lblInfo]'))"
            ".map(e => e.innerText).filter(t => t && t.trim()))",
        ),
        "file_link": evaluate(
            browser, "(document.querySelector('#Tabs_TabGeneral_hlinkFile')||{}).href || null"
        ),
        "file_inputs": evaluate(
            browser,
            "(Array.from(document.querySelectorAll('input[type=file]'))"
            ".map(i => ({id: i.id, name: i.name, visible: !!(i.offsetWidth||i.offsetHeight)})))",
        ),
        "hidden_basics": evaluate(
            browser,
            "(Object.fromEntries(Array.from(document.querySelectorAll('input[type=hidden]'))"
            ".filter(i => /hid(ContributionId|Action|FileName|UploadDoc|LongName|StatusValue|UID)$/.test(i.id))"
            ".map(i => [i.id, i.value])))",
        ),
        # The control's own state: what the postback sends back for a staged
        # file (bd etsi-5xy). Read for every RadUploadContribution* element.
        "radupload_state": evaluate(
            browser,
            "(Object.fromEntries(Array.from(document.querySelectorAll('[id*=RadUploadContribution]'))"
            ".map(e => [e.id, e.value ?? (e.innerHTML || '').slice(0, 200)])))",
        ),
        # The portal's own upload event log: a real attach appends a row, a
        # dropped one appends nothing (bd etsi-hro).
        "upload_history": evaluate(
            browser,
            "(() => [...document.querySelectorAll('td')]"
            ".filter(td => /Contribution\\s*<b>Uploaded/.test(td.innerHTML))"
            ".map(td => { const tr = td.closest('tr');"
            " return (tr ? tr.innerText : td.innerText).replace(/\\s+/g, ' ').trim(); }))()",
        ),
    }
    (out_dir / f"{tag}.html").write_text(
        evaluate(browser, "document.documentElement.outerHTML") or "", encoding="utf-8"
    )
    (out_dir / f"{tag}.json").write_text(
        json.dumps(state, ensure_ascii=False, indent=2), encoding="utf-8"
    )
    log(f"  [{tag}] title={state['title']!r} file_link={state['file_link']!r} "
        f"errors={state['error_labels']!r} file_inputs={state['file_inputs']!r}")
    return state


def evaluate(browser: Browser, expression: str, timeout: float = 20.0):
    """Evaluate an expression with an explicit daemon timeout.

    The upload's postback keeps the browser busy for seconds, and the client's
    own 5 s default turns that into a timeout instead of a slow read - which is
    how the first run of this script lost the result of its own upload.
    """
    response = browser.call(
        "Runtime.evaluate",
        expression=expression,
        returnByValue=True,
        _response_timeout=timeout,
    )
    if response.get("exceptionDetails"):
        raise RuntimeError("document changed during evaluation")
    return response.get("result", {}).get("value")


def log(msg: str) -> None:
    print(msg, file=sys.stderr, flush=True)


if __name__ == "__main__":
    sys.exit(main())
