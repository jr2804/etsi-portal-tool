# /// script
# requires-python = ">=3.12"
# dependencies = ["jev-ultrafast @ git+https://github.com/browser-use/jev-ultrafast"]
# ///
"""Record any portal flow through the UI, and write it down safely.

Why this exists: `trace_upload.py` answers upload questions and is hardcoded to
ContributionCreation.aspx, ContributionUpload.aspx and the RadAsyncUpload
handler. Every other wire question - what a work-item dialog posts, which XHR a
Telerik control fires when a filter changes, what the portal answers for a page
we have never driven - has no recorder, and reading it by hand in DevTools is
exactly what these scripts exist to stop. This is the generic one: navigate
anywhere, optionally drive a small step list, record what the portal does.

What it records
  1. Every CDP Network event after navigation - no URL allow-list. Per request:
     method, URL, resource type, headers, status, and for a non-GET the body's
     SHAPE (multipart parts as name/filename/type/size, a form-urlencoded body
     with its ASP.NET state fields kept and everything else sized). Document and
     file bytes are never written out.
  2. Response headers for everything, plus the response body for text-ish types
     (json/xml/html/plain) up to a bound, with the full byte length noted.
  3. The final page state, in the shape `trace_upload.py` already produces.

Safety, non-negotiable
  A run with no steps only navigates, so what it records is a GET flow read off
  the portal's own traffic. A `--click` or `--fill` step can make the page POST,
  so a write-capable step is refused unless `--allow-writes` is given, and every
  write-capable step prints the URL and method it is about to hit first - taken
  from the form it belongs to, or reported as JS-driven when the target cannot
  be known statically. Session cookies are injected from the cached profile, so
  no login happens and the per-IP login limit is untouched.

Output (git-ignored: the pages carry personal data), tmp/trace-flow/<timestamp>/
  flow.json   HAR-like capture: every request/response, threaded by requestId
  summary.md  the human view - portal POSTs first, with their field names
  final.html  the final page's HTML
  final.json  the final page state (same key shape as trace_upload.py)

Usage
    .venv/Scripts/python.exe scripts/trace_flow.py --url "https://portal.etsi.org/..."
    ... --url "..." --click "#btnDetails" --wait 3 --profile jan
    ... --url "..." --fill "#txtFilter=abc" --click "#btnOK" --allow-writes

Steps run in the order they appear on the command line. The final line on
stdout is the capture directory; everything else goes to stderr.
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
from urllib.parse import parse_qs, urljoin

from browser_harness.helpers import drain_events
from jev_ultrafast import Browser

REPO = Path(__file__).resolve().parent.parent
CONFIG_ROOT = Path.home() / ".config" / "etsi-portal-tool"
OUT_ROOT = REPO / "tmp" / "trace-flow"
PORTAL = "https://portal.etsi.org"
# `mise run browser` publishes the CDP WebSocket URL here, so an agent only has
# to start the browser rather than wire an environment variable.
WS_FILE = Path(os.environ.get("TEMP") or "/tmp") / "etsi-portal-tool-browser" / "ws.txt"

#: A portal endpoint whose POST a human reads first (`.aspx`/`.svc`/`.ashx`).
PORTAL_ENDPOINT = re.compile(r"\.(aspx|svc|ashx|asmx)(\?|$)", re.IGNORECASE)
#: Response bodies are kept for these types only; binary (images, fonts) and
#: script payloads are recorded as a skip with their size.
BODY_TYPES = (
    "application/json",
    "application/xml",
    "text/html",
    "text/plain",
    "text/xml",
    "text/csv",
    "application/xhtml+xml",
)
#: Field names whose value the reader needs; anything else is only sized (the
#: page's own HTML is captured separately, so the bound is about keeping the
#: summary readable, not about secrecy). `__VIEWSTATE` is deliberately absent -
#: it is huge and its value says nothing a shape does not.
KEEP_VALUE = re.compile(
    r"^(hid|txt|ddl|chk|rdo|__EVENTTARGET|__EVENTARGUMENT|metadata|fileName|"
    r"contentType|lastModifiedDate|RadUpload|rauPostData)"
)
#: Cookie values (the session) never belong in a capture file.
REDACTED_HEADERS = ("cookie", "authorization", "set-cookie")
#: `Network.getResponseBody` only reports a request body up to this size, and a
#: ContributionCreation.aspx postback carries ~130 kB of viewstate.
MAX_POST_DATA = 4 << 20
BODY_MAX = 20000
VALUE_MAX = 2100
#: What a step prints before it is allowed to touch a write-capable control.
WRITE_HINT = "re-run with --allow-writes if that is intended"


class StepAction(argparse.Action):
    """Append `--click`/`--fill`/`--wait` to one ordered step list.

    The steps are a sequence, so three separate `append` lists would lose the
    interleaving (`--click a --wait 2 --click b` is not "clicks, then a wait").
    The kind comes from the option string, never from `self.dest`: every option
    shares one destination on purpose.
    """

    def __call__(self, parser, namespace, values, option_string=None):
        kind = (option_string or "").lstrip("-")
        steps = getattr(namespace, "steps", None)
        if steps is None:
            steps = []
            setattr(namespace, "steps", steps)
        if kind == "wait":
            values = parse_duration(values, option_string)
        steps.append((kind, values))


class Recorder:
    """Every request and response after navigation, threaded by requestId.

    Unlike its upload-specific sibling this applies no URL filter: the point is
    to see a flow nobody has described yet, so the interesting request is the
    one no allow-list would have guessed.
    """

    def __init__(self) -> None:
        self.entries: dict[str, dict] = {}
        self.order: list[str] = []
        self.session: str | None = None
        self.seen = 0

    def drain(self, browser: Browser) -> int:
        """Fold the daemon's buffered CDP events into the capture.

        Events are matched on requestId, not on session: the daemon buffers
        every attached target's traffic, and a session filter that disagrees
        with the daemon's notion of "active session" captures nothing silently.
        Each entry records which session it came from instead.
        """
        if self.session is None:
            self.session = browser.session
        added = 0
        for event in drain_events():
            method = event.get("method")
            params = event.get("params") or {}
            request_id = params.get("requestId")
            if method == "Network.requestWillBeSent" and request_id:
                added += self._request(request_id, params, event.get("session_id"))
            elif method == "Network.responseReceived" and request_id in self.entries:
                added += self._response(request_id, params)
            elif method == "Network.loadingFailed" and request_id in self.entries:
                self.entries[request_id]["failure"] = params.get("errorText")
                added += 1
        return added

    def fetch_bodies(self, browser: Browser, timeout: float = 30.0) -> None:
        """Pull each request/response body out of the browser while it lives.

        Both are only readable for a while after the exchange, so this runs
        after navigation and after every step rather than once at the end.
        Bodies stay in flow.json only as text-ish content, bounded, with the
        full length recorded beside them. Every entry is attempted once; a body
        that has gone is recorded as such rather than asked for again.
        """
        for request_id, entry in self.entries.items():
            self._fetch_response_body(browser, request_id, entry, timeout)
            self._fetch_request_body(browser, request_id, entry, timeout)

    def pending(self) -> int:
        """Requests with no terminal state yet - still in flight."""
        return sum(
            1
            for request_id in self.order
            if self._by_id(request_id)["status"] is None
            and not self._by_id(request_id)["failure"]
        )

    def write(self, out_dir: Path) -> Path:
        path = out_dir / "flow.json"
        path.write_text(
            json.dumps(
                {
                    "session": self.session,
                    "entries": [self.entries[k] for k in self.order],
                },
                ensure_ascii=False,
                indent=2,
            ),
            encoding="utf-8",
        )
        return path

    def write_summary(self, out_dir: Path, page_state: dict, meta: dict) -> Path:
        """The human view: portal POSTs first, then the shape of everything else."""
        lines = [f"# Flow trace — {meta['url']}", ""]
        lines += [
            "| | |",
            "| --- | --- |",
            f"| started | {meta['started']} |",
            f"| profile | {meta['profile']} (session injected, no login) |",
            f"| cdp | {meta['cdp']} |",
            f"| steps | {meta['steps'] or '(none — navigate and observe only)'} |",
            f"| writes allowed | {meta['allow_writes']} |",
            f"| requests | {self._counts()} |",
            f"| failures | {len(self._failures())} |",
            "",
        ]
        lines += self._portal_post_section()
        lines += self._other_write_section()
        lines += self._failure_section()
        lines += self._page_state_section(page_state)
        path = out_dir / "summary.md"
        path.write_text("\n".join(lines), encoding="utf-8")
        return path

    def _request(self, request_id: str, params: dict, session_id: str | None) -> int:
        """Record one request, or refresh it when CDP reports it twice.

        A redirect is reported as a second requestWillBeSent for the same
        requestId; keeping the first line and adding the redirect chain keeps
        the capture readable.
        """
        request = params.get("request") or {}
        entry = self.entries.get(request_id)
        if entry is None:
            self.seen += 1
            self.order.append(request_id)
            entry = {
                "seq": self.seen,
                "session": session_id,
                "own_session": session_id == self.session,
                "method": (request.get("method") or "").upper(),
                "url": request.get("url") or "",
                "resource_type": params.get("type"),
                "request_headers": self._headers(request.get("headers")),
                "post_data": None,
                "status": None,
                "mime_type": None,
                "response_headers": None,
                "body": None,
                "body_length": None,
                "body_truncated": False,
                "body_skipped": None,
                "failure": None,
                "redirected_from": None,
                "post_checked": False,
            }
            self.entries[request_id] = entry
        elif entry["method"] == "GET":
            # The real request behind a preflight or a redirect chain.
            entry["method"] = (request.get("method") or entry["method"]).upper()
            entry["redirected_from"] = entry["url"]
            entry["url"] = request.get("url") or entry["url"]
        entry["portal_endpoint"] = bool(PORTAL_ENDPOINT.search(entry["url"]))
        entry["post_data"] = self._post_data(
            request.get("postData"),
            request.get("postDataEntries"),
            entry["request_headers"],
            entry["method"],
        )
        return 1

    def _response(self, request_id: str, params: dict) -> int:
        response = params.get("response") or {}
        entry = self.entries[request_id]
        entry["status"] = response.get("status")
        entry["mime_type"] = response.get("mimeType")
        entry["response_headers"] = self._headers(response.get("headers"))
        entry["from_disk_cache"] = response.get("fromDiskCache")
        return 1

    def _fetch_response_body(self, browser: Browser, request_id: str, entry: dict, timeout: float) -> None:
        if entry["body"] is not None or entry["body_skipped"] is not None:
            return
        mime = (entry["mime_type"] or "").split(";")[0].strip().lower()
        if mime not in BODY_TYPES:
            entry["body_skipped"] = mime or "<no content type>"
            return
        try:
            answer = browser.call(
                "Network.getResponseBody", requestId=request_id, _response_timeout=timeout
            )
        except Exception as exc:  # noqa: BLE001 - a missing body is a finding too
            entry["body"] = f"<unavailable: {exc}>"
            return
        body = answer.get("body") or ""
        if answer.get("base64Encoded"):
            body = base64.b64decode(body).decode("utf-8", "replace")
        entry["body_length"] = len(body)
        if len(body) <= BODY_MAX:
            entry["body"] = body
        else:
            entry["body"] = body[:BODY_MAX] + f"<...{len(body) - BODY_MAX} more chars>"
            entry["body_truncated"] = True

    def _fetch_request_body(self, browser: Browser, request_id: str, entry: dict, timeout: float) -> None:
        """Ask for a body that requestWillBeSent did not report.

        An XHR built from FormData streams its body instead of declaring it, so
        the shape is missing until it is asked for - while the request is still
        known to the browser.
        """
        post = entry["post_data"] or {}
        if entry["method"] == "GET" or post.get("fields") or post.get("parts"):
            return
        if not post.get("content_type") or entry.get("post_checked"):
            return
        entry["post_checked"] = True
        try:
            answer = browser.call(
                "Network.getRequestPostData", requestId=request_id, _response_timeout=timeout
            )
        except Exception:  # noqa: BLE001 - absence is itself the finding
            return
        entry["post_data"] = self._post_data(None, None, entry["request_headers"], entry["method"], answer.get("postData"))

    def _headers(self, headers: dict | None) -> dict | None:
        if not headers:
            return None
        return {
            name: ("<redacted>" if name.lower() in REDACTED_HEADERS else value)
            for name, value in headers.items()
        }

    def _post_data(
        self,
        post_data: str | None,
        post_data_entries: list | None,
        headers: dict | None,
        method: str,
        fallback: str | None = None,
    ) -> dict | None:
        """Describe a request body: its shape, never its bytes."""
        if method == "GET":
            return None
        content_type = (headers or {}).get("Content-Type", "")
        body = post_data
        if body is None and post_data_entries:
            body = "".join(e.get("bytes", "") for e in post_data_entries)
        if body is None:
            body = fallback
        shape: dict = {"content_type": content_type}
        if body is None:
            shape["post_data"] = "<not reported by the browser>"
            return shape
        body = self._decoded(body, content_type)
        shape["length"] = len(body)
        if content_type.startswith("multipart/form-data"):
            shape["parts"] = self._parts(content_type, body)
        elif content_type.startswith("application/x-www-form-urlencoded"):
            shape["fields"] = self._fields(body)
        return shape

    def _decoded(self, body: str, content_type: str) -> str:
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
        if not boundary or boundary in body:
            return body
        try:
            decoded = base64.b64decode(body, validate=False).decode("utf-8", "replace")
        except Exception:  # noqa: BLE001 - not base64 after all
            return body
        return decoded if boundary in decoded else body

    def _parts(self, content_type: str, body: str) -> list[dict]:
        """Summarise a multipart body per part. The bytes are not kept."""
        message = message_from_string(
            f"Content-Type: {content_type}\r\nMIME-Version: 1.0\r\n\r\n{body}"
        )
        parts = []
        for part in message.walk():
            if part.is_multipart():
                continue
            name = part.get_param("name", header="content-disposition") or ""
            payload = part.get_payload()
            payload = payload if isinstance(payload, str) else ""
            part_info = {
                "name": name,
                "filename": part.get_filename(),
                "content_type": part.get_content_type(),
                "size": len(payload),
            }
            if KEEP_VALUE.match(name):
                part_info["value"] = self._value(name, payload)
            parts.append(part_info)
        if not any(p["name"] for p in parts):
            # Telerik's rau body nests a multipart inside a part, which no MIME
            # parser splits for us. The names are still in the text, and the
            # bytes never go into the capture.
            names = re.findall(r'name="([^"]*)"', body)
            filenames = re.findall(r'filename="([^"]*)"', body)
            return [
                {
                    "name": "<unparsed multipart>",
                    "detected_names": sorted(set(names)),
                    "detected_filenames": sorted(set(filenames)),
                    "size": len(body),
                }
            ]
        return parts

    def _fields(self, body: str) -> dict[str, list[str]]:
        fields: dict[str, list[str]] = {}
        for name, values in parse_qs(body, keep_blank_values=True).items():
            for value in values:
                fields.setdefault(name, []).append(self._value(name, value))
        return fields

    def _value(self, name: str, value: str) -> str:
        """Keep the state fields verbatim (bounded); size everything else."""
        if not KEEP_VALUE.match(name):
            return f"<{len(value)} chars>"
        if len(value) <= VALUE_MAX:
            return value
        return value[:VALUE_MAX] + f"<{len(value) - VALUE_MAX} more chars>"

    def _portal_posts(self) -> list[dict]:
        return [self._by_id(rid) for rid in self.order if self._is_portal_post(self._by_id(rid))]

    def _other_writes(self) -> list[dict]:
        return [
            self._by_id(rid)
            for rid in self.order
            if self._by_id(rid)["method"] != "GET" and not self._is_portal_post(self._by_id(rid))
        ]

    def _failures(self) -> list[dict]:
        return [
            self._by_id(rid)
            for rid in self.order
            if self._by_id(rid)["failure"] or (self._by_id(rid)["status"] or 0) >= 400
        ]

    def _by_id(self, request_id: str) -> dict:
        return self.entries[request_id]

    def _is_portal_post(self, entry: dict) -> bool:
        return entry["method"] != "GET" and bool(entry.get("portal_endpoint"))

    def _counts(self) -> str:
        by_method: dict[str, int] = {}
        for request_id in self.order:
            method = self._by_id(request_id)["method"]
            by_method[method] = by_method.get(method, 0) + 1
        total = len(self.order)
        detail = ", ".join(f"{n} {m}" for m, n in sorted(by_method.items()))
        return f"{total} ({detail})" if detail else "0"

    def _portal_post_section(self) -> list[str]:
        """The part a human reads: what the portal's own endpoints were posted."""
        posts = self._portal_posts()
        lines = [f"## Portal POSTs — .aspx/.svc/.ashx ({len(posts)})", ""]
        if not posts:
            lines += [
                "None: this run only read the portal (a GET flow, safe by construction).",
                "",
            ]
            return lines
        for entry in posts:
            lines.append(
                f"### {entry['seq']}. {entry['method']} {entry['url']} → "
                f"{entry['status']} ({entry['mime_type']})"
            )
            post = entry["post_data"] or {}
            lines.append(f"- body: {post.get('length')} bytes, `{post.get('content_type')}`")
            if post.get("fields"):
                lines.append(f"- fields ({len(post['fields'])}):")
                for name, values in post["fields"].items():
                    shown = ", ".join(values)
                    lines.append(f"  - `{name}` = {shown}")
            if post.get("parts"):
                lines.append("- multipart parts:")
                for part in post["parts"]:
                    lines.append(
                        f"  - `{part.get('name')}` filename={part.get('filename')!r} "
                        f"type={part.get('content_type')} size={part.get('size')} "
                        f"{part.get('value', '')}"
                        + ("" if not part.get("detected_names") else
                           f" names={part['detected_names']} files={part['detected_filenames']}")
                    )
            if entry.get("body"):
                lines.append(f"- response body ({entry['body_length']} chars):")
                lines += ["  ```text", *[f"  {ln}" for ln in entry["body"].splitlines()[:12]], "  ```"]
            lines.append("")
        return lines

    def _other_write_section(self) -> list[str]:
        writes = self._other_writes()
        lines = [f"## Other non-GET requests ({len(writes)})", ""]
        for entry in writes:
            post = entry["post_data"] or {}
            lines.append(
                f"- {entry['method']} {entry['url']} → {entry['status']} "
                f"({post.get('length')} bytes, `{post.get('content_type')}`)"
            )
        if writes:
            lines.append("")
        return lines

    def _failure_section(self) -> list[str]:
        failures = self._failures()
        if not failures:
            return []
        lines = [f"## Failures ({len(failures)})", ""]
        for entry in failures:
            reason = entry["failure"] or f"HTTP {entry['status']}"
            lines.append(f"- {entry['method']} {entry['url']} → {reason}")
        lines.append("")
        return lines

    def _page_state_section(self, page_state: dict) -> list[str]:
        lines = ["## Final page state", ""]
        if page_state.get("error"):
            lines += [f"Not captured: {page_state['error']}", ""]
            return lines
        lines += [
            f"- url: {page_state.get('url')}",
            f"- title: {page_state.get('title')!r}",
            f"- error labels: {page_state.get('error_labels')}",
            f"- file link: {page_state.get('file_link')}",
            f"- file inputs: {page_state.get('file_inputs')}",
            f"- hidden fields: {len(page_state.get('hidden_basics') or {})} (see final.json)",
            "",
        ]
        return lines


def main() -> int:
    """Run one flow and write its capture; returns a process exit code."""
    if hasattr(sys.stdout, "reconfigure"):
        sys.stdout.reconfigure(encoding="utf-8", errors="replace")
    args = parse_args()
    meta = {
        "url": args.url,
        "profile": args.profile,
        "started": datetime.now(timezone.utc).isoformat(timespec="seconds"),
        "steps": ", ".join(f"{kind} {value}" for kind, value in args.steps),
        "allow_writes": args.allow_writes,
        "cdp": resolve_cdp_target(),
    }
    out_dir = OUT_ROOT / datetime.now(timezone.utc).strftime("%Y%m%d-%H%M%S")
    out_dir.mkdir(parents=True, exist_ok=True)
    log(f"output: {out_dir}")
    cookies = load_cookies(args.profile)
    log(f"session: {len(cookies)} cookie(s) from profile {args.profile!r}")

    recorder = Recorder()
    browser = Browser(args.url)
    state: dict = {"error": "not captured"}
    status = 1
    try:
        browser.call("Network.enable", maxPostDataSize=MAX_POST_DATA)
        log(f"cookies injected: {inject_cookies(browser, cookies)}")
        # Re-navigate now that the jar is populated: the first load had no
        # session, and an unauthenticated portal page redirects to the login.
        browser.call("Page.navigate", url=args.url)
        meta["user_agent"] = evaluate(browser, "navigator.userAgent")
        settle_network(browser, recorder, args.settle)
        status = run_steps(browser, recorder, args.steps, args.allow_writes, args.settle)
        state = snapshot(browser, out_dir, "final")
        status = status or 0
    except Exception as exc:  # noqa: BLE001 - the capture is the evidence
        log(f"run failed: {exc}")
        state = {"error": str(exc)}
    finally:
        try:
            recorder.write(out_dir)
            summary = recorder.write_summary(out_dir, state, meta)
            log(f"capture: {out_dir / 'flow.json'} + {summary} ({len(recorder.order)} request(s))")
        except Exception as exc:  # noqa: BLE001 - never hide the real failure
            log(f"capture failed: {exc}")
        browser.close()
    print(out_dir)
    return status


def parse_args(argv: list[str] | None = None) -> argparse.Namespace:
    ap = argparse.ArgumentParser(description="Record any portal flow through the UI")
    ap.add_argument("--url", required=True, help="page to open (http/https)")
    ap.add_argument("--profile", default="jan", help="cached session profile (default: jan)")
    ap.add_argument("--click", action=StepAction, metavar="SELECTOR",
                    help="CSS selector to click; repeat for order")
    ap.add_argument("--fill", action=StepAction, metavar="SELECTOR=VALUE",
                    help="set a field's value and fire input/change; repeat for order")
    ap.add_argument("--wait", action=StepAction, metavar="SECONDS",
                    help="pause; repeat for order")
    ap.add_argument("--allow-writes", action="store_true",
                    help="permit steps that can make the page POST (prints the target first)")
    ap.add_argument("--settle", type=float, default=10.0,
                    help="max seconds to wait for the network to go quiet, after "
                         "navigating and after each step (default: 10)")
    args = ap.parse_args(argv)
    if not args.url.lower().startswith(("http://", "https://")):
        ap.error("--url must be http(s)")
    args.steps = getattr(args, "steps", None) or []
    return args


def run_steps(
    browser: Browser, recorder: Recorder, steps: list[tuple[str, str]], allow_writes: bool, settle: float
) -> int:
    """Drive the step list. Returns 2 when a step needs --allow-writes.

    The capture is written either way: a refusal is a finding about the page,
    and the traffic recorded up to that point is worth keeping.
    """
    for index, (kind, value) in enumerate(steps, 1):
        if kind == "wait":
            log(f"step {index}: wait {value}s")
            time.sleep(value)
        elif kind == "click":
            info = inspect_control(browser, value)
            action = describe_action("click", value, info)
            if is_write_prone(info) and not allow_writes:
                log(f"step {index}: REFUSED — {action}")
                log(f"  a click can make the page POST ({WRITE_HINT})")
                return 2
            log(f"step {index}: {action}")
            click(browser, value, info)
        else:
            selector, _, text = value.partition("=")
            info = inspect_control(browser, selector)
            action = describe_action("fill", selector, info)
            if not allow_writes:
                log(f"step {index}: REFUSED — {action}")
                log(f"  a value change can trigger an autopostback ({WRITE_HINT})")
                return 2
            log(f"step {index}: {action}")
            fill(browser, selector, text)
        # Traffic and bodies are read while the requests are still alive, and
        # the wait is on the network rather than on a guessed sleep.
        settle_network(browser, recorder, settle)
    return 0


def settle_network(browser: Browser, recorder: Recorder, timeout: float, idle_ms: int = 500) -> bool:
    """Drain until the page goes quiet, feeding the recorder as it waits.

    browser_harness ships `wait_for_network_idle()`, but it consumes the same
    one-shot CDP event buffer this capture reads from: a recorder cannot call it
    without discarding the very traffic it exists to record. This is the same
    algorithm, with `drain_events()` feeding the recorder instead of a discard
    pile.
    """
    deadline = time.time() + timeout
    last_event = time.time()
    while time.time() < deadline:
        if recorder.drain(browser):
            last_event = time.time()
        recorder.fetch_bodies(browser, timeout=5.0)
        quiet_ms = (time.time() - last_event) * 1000
        if recorder.pending() == 0 and quiet_ms >= idle_ms:
            return True
        time.sleep(0.2)
    log(f"  network still busy after {timeout:g}s ({recorder.pending()} request(s) in flight)")
    return False


def inspect_control(browser: Browser, selector: str) -> dict:
    """Describe what a step would touch, and whether it can only navigate.

    "Provably read-only" means a plain `<a href>`: no `javascript:`, no
    `__doPostBack`, no onclick/onchange. Everything else on an ASP.NET page can
    reach the server with a POST, so anything else is treated as a write.
    """
    expression = f"""(() => {{
      const el = document.querySelector({json.dumps(selector)});
      if (!el) return {{found: false}};
      const form = el.form || el.closest('form');
      const href = el.getAttribute('href') || '';
      const plain = el.tagName.toLowerCase() === 'a' && !!href
        && !/^\\s*javascript:/i.test(href) && !/doPostBack/i.test(href)
        && !el.hasAttribute('onclick') && !el.hasAttribute('onchange');
      return {{
        found: true,
        tag: el.tagName.toLowerCase(),
        id: el.id || null,
        name: el.name || null,
        type: (el.getAttribute('type') || '').toLowerCase() || null,
        href: href || null,
        form_action: form ? (form.getAttribute('action') || null) : null,
        form_method: form ? (form.getAttribute('method') || 'get').toLowerCase() : null,
        plain_link: plain
      }};
    }})()"""
    return evaluate(browser, expression) or {"found": False}


def is_write_prone(info: dict) -> bool:
    return bool(info.get("found")) and not info.get("plain_link")


def describe_action(kind: str, selector: str, info: dict) -> str:
    """Say what the step will hit, before it hits anything."""
    if not info.get("found"):
        return f"{kind} {selector!r} -> no element matches (the step will fail)"
    target = info.get("tag") or "?"
    if info.get("id"):
        target += f"#{info['id']}"
    if info.get("type"):
        target += f"[type={info['type']}]"
    if info.get("plain_link"):
        return f"{kind} {selector!r} ({target}) -> GET {urljoin(PORTAL, info.get('href') or '')}"
    if info.get("form_action"):
        return (
            f"{kind} {selector!r} ({target}) -> {info.get('form_method', 'post').upper()} "
            f"{info.get('form_action')}"
        )
    return f"{kind} {selector!r} ({target}) -> JS-driven: target URL not statically knowable"


def click(browser: Browser, selector: str, info: dict) -> None:
    """Click through the DOM. A plain link is followed by its URL.

    `element.click()` is what the upload tracer uses and is enough for the
    controls here; a control that only reacts to real mouse events would need
    `Input.dispatchMouseEvent` with its box, which no page has needed yet.
    """
    if info.get("plain_link"):
        browser.call("Page.navigate", url=urljoin(PORTAL, info["href"] or ""))
        return
    ok = evaluate(browser, f"(() => {{ const el = document.querySelector({json.dumps(selector)});"
                           f" if (!el) return false; el.click(); return true; }})()")
    if not ok:
        raise RuntimeError(f"no element matches {selector!r}")


def fill(browser: Browser, selector: str, text: str) -> None:
    """Set a value and let the page react (input + change, as a user would)."""
    ok = evaluate(
        browser,
        f"""(() => {{
          const el = document.querySelector({json.dumps(selector)});
          if (!el) return false;
          el.focus();
          el.value = {json.dumps(text)};
          el.dispatchEvent(new Event('input', {{bubbles: true}}));
          el.dispatchEvent(new Event('change', {{bubbles: true}}));
          return true;
        }})()""",
    )
    if not ok:
        raise RuntimeError(f"no element matches {selector!r}")


def snapshot(browser: Browser, out_dir: Path, tag: str) -> dict:
    """Record the page: URL, title, visible text, links, hidden fields, HTML.

    The key shape is `trace_upload.py`'s, so a reader can compare a flow capture
    with an upload capture. `hidden_basics` carries every hidden field rather
    than that script's curated `hid*` subset: a generic page has no contract to
    curate against, and the hidden fields are where ASP.NET keeps its state.
    """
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
            ".map(i => [i.id || i.name || '<unnamed>', i.value])))",
        ),
        # Kept from the upload tracer so both captures share one shape; empty on
        # a page without the RadUpload control.
        "radupload_state": evaluate(
            browser,
            "(Object.fromEntries(Array.from(document.querySelectorAll('[id*=RadUploadContribution]'))"
            ".map(e => [e.id, e.value ?? (e.innerHTML || '').slice(0, 200)])))",
        ),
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
    log(
        f"  [{tag}] title={state['title']!r} hidden={len(state['hidden_basics'] or {})} "
        f"errors={state['error_labels']!r}"
    )
    return state


def evaluate(browser: Browser, expression: str, timeout: float = 20.0):
    """Evaluate with an explicit daemon timeout (the client's default is 5 s)."""
    response = browser.call(
        "Runtime.evaluate", expression=expression, returnByValue=True, _response_timeout=timeout
    )
    if response.get("exceptionDetails"):
        raise RuntimeError("the page changed during evaluation")
    return response.get("result", {}).get("value")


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
    for cookie in cookies:
        params = {
            "name": cookie["name"],
            "value": cookie["value"],
            "domain": cookie.get("domain") or ".etsi.org",
            "path": cookie.get("path") or "/",
            # httpOnly + secure are what the portal sets; CDP needs them to send
            # the cookie on the authenticated requests.
            "httpOnly": True,
            "secure": True,
        }
        try:
            browser.call("Network.setCookie", **params)
            set_count += 1
        except Exception as exc:  # noqa: BLE001 - report and keep going
            log(f"  cookie {cookie['name']} rejected: {exc}")
    return set_count


def parse_duration(text: str, option_string: str | None = None) -> float:
    try:
        seconds = float(text)
    except ValueError:
        raise SystemExit(f"{option_string or '--wait'} wants seconds, got {text!r}") from None
    if seconds < 0:
        raise SystemExit(f"{option_string or '--wait'} wants a positive number, got {text!r}")
    return seconds


def log(msg: str) -> None:
    print(msg, file=sys.stderr, flush=True)


if __name__ == "__main__":
    sys.exit(main())
