"""Command line for the meeting-report pipeline.

  uv run python -m meeting_report roundtrip  --meeting <meeting.toml> [--workitems <file>] [--reference <report.docx>]
  uv run python -m meeting_report render     --meeting <meeting.toml> --out <file.docx> [--workitems <file>]
  uv run python -m meeting_report crawl      --meeting <meeting.toml> [--out-dir var/<label>]
  uv run python -m meeting_report lead       --meeting <meeting.toml> --out <file.md>

Rules: `render` writes only to the file given; `lead` refuses to overwrite an existing lead document;
crawled output goes under tools/var/ (git-ignored) and is never committed.
"""
from __future__ import annotations

import argparse
import datetime as dt
import sys
from pathlib import Path

from . import lead as lead_mod
from . import model
from . import render

TOOLS = Path(__file__).resolve().parent.parent
TEMPLATE = TOOLS / "templates" / "agenda.docx"


def workitem_rows(meeting: dict, workitems_file: str | None, out_dir: Path | None) -> list[dict]:
    if workitems_file:
        text = Path(workitems_file).read_text(encoding="utf-8")
        rows = model.parse_workitem_table(text)
    else:
        text = model.run_portal(meeting["meeting"]["profile"],
                                ["workitems", "list", "--tc", meeting["meeting"]["tc"], "--json"])
        if out_dir is not None:
            out_dir.mkdir(parents=True, exist_ok=True)
            stamp = dt.datetime.now().strftime("%Y%m%dT%H%M%S")
            (out_dir / f"workitems-{stamp}.json").write_text(text, encoding="utf-8")
        rows = model.parse_workitem_json(text)
    if not rows:
        raise SystemExit("no work items parsed from the portal output")
    return rows


def manifest_for(meeting: dict) -> dict[str, str]:
    path = meeting.get("local", {}).get("manifest")
    return model.manifest_titles(Path(path)) if path else {}


def source_map(meeting: dict) -> dict[str, str]:
    """Official sources per TDoc from `documents list -m <meeting> -t <tc> --json` (no session needed)."""
    m = meeting["meeting"]
    text = model.run_portal(m["profile"], ["documents", "list", "-m", str(m["portal_meeting_id"]),
                                            "-t", m["tc"], "--json"])
    return model.portal_sources(model.parse_documents_json(text))


def cmd_render(args) -> int:
    meeting = model.load_meeting(Path(args.meeting))
    rows = workitem_rows(meeting, args.workitems, None)
    ctx, diagnostics = model.build_context(meeting, rows, manifest_for(meeting), source_map(meeting))
    render.render_agenda(TEMPLATE, ctx, Path(args.out))
    print(f"rendered: {args.out}")
    for d in diagnostics:
        print("  note:", d)
    return 0


def cmd_roundtrip(args) -> int:
    meeting = model.load_meeting(Path(args.meeting))
    out_dir = TOOLS / "var" / meeting["meeting"]["label"].lower().replace("#", "")
    rows = workitem_rows(meeting, args.workitems, out_dir / "raw")
    ctx, diagnostics = model.build_context(meeting, rows, manifest_for(meeting), source_map(meeting))
    rendered = out_dir / "roundtrip.docx"
    render.render_agenda(TEMPLATE, ctx, rendered)
    print(f"rendered (scratch): {rendered}")
    if args.reference:
        diff, n = render.compare(Path(args.reference), rendered)
        print(f"differences vs reference: {n}")
        for line in diff:
            print("  " + line)
    for d in diagnostics:
        print("  portal:", d)
    return 0


def cmd_crawl(args) -> int:
    meeting = model.load_meeting(Path(args.meeting))
    out_dir = Path(args.out_dir) if args.out_dir else TOOLS / "var" / meeting["meeting"]["label"].lower().replace("#", "")
    rows = workitem_rows(meeting, None, out_dir / "raw")
    manifest = manifest_for(meeting)
    norm = [model.normalise_workitem(r, meeting.get("wi_titles", {}), meeting.get("wi_notes", {})) for r in rows]
    norm = [{k: v for k, v in n.items() if not k.startswith("_")} for n in norm]
    out_dir.mkdir(parents=True, exist_ok=True)
    import json
    (out_dir / "normalised.json").write_text(
        json.dumps({"workitems": norm, "manifest_documents": len(manifest)}, ensure_ascii=False, indent=2),
        encoding="utf-8")
    print(f"crawled: {len(rows)} work items, {len(manifest)} manifest documents -> {out_dir}")
    return 0


def cmd_lead(args) -> int:
    meeting = model.load_meeting(Path(args.meeting))
    rows = workitem_rows(meeting, args.workitems, None)
    ctx, _ = model.build_context(meeting, rows, manifest_for(meeting), source_map(meeting))
    lead_mod.render_lead(TOOLS / "templates" / "lead.md.j2", ctx, meeting, Path(args.out))
    print(f"lead document written: {args.out}")
    return 0


def main(argv: list[str] | None = None) -> int:
    p = argparse.ArgumentParser(prog="meeting_report")
    sub = p.add_subparsers(dest="cmd", required=True)
    for name, fn in [("render", cmd_render), ("roundtrip", cmd_roundtrip), ("crawl", cmd_crawl), ("lead", cmd_lead)]:
        s = sub.add_parser(name)
        s.add_argument("--meeting", required=True)
        s.add_argument("--workitems", help="read the workitems table from a file instead of the portal")
        if name == "render":
            s.add_argument("--out", required=True)
        if name == "roundtrip":
            s.add_argument("--reference", help="existing agenda/report to compare the body with")
        if name == "crawl":
            s.add_argument("--out-dir")
        if name == "lead":
            s.add_argument("--out", required=True)
        s.set_defaults(func=fn)
    args = p.parse_args(argv)
    return args.func(args)


if __name__ == "__main__":
    sys.exit(main())
