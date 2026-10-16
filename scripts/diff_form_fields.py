# /// script
# requires-python = ">=3.12"
# dependencies = []
# ///
"""Diff two contributions' hidden fields, from the tool's own JSON.

Why: comparing a Reserved contribution with an Available one is how the portal's
missing file link was found (bd etsi-bp6), and doing that comparison by eye twice
is enough. Both sides come from `tdoc show --json`, which prints the portal's
`form.RawFields` map verbatim - so this compares what the portal sent, not a
table rendering of it.

Usage
    .venv/Scripts/python.exe scripts/diff_form_fields.py 345607 339463
    ... --profile jan [--bin path/to/etsi-portal-tool[.exe]] [--names-only]

Values are previewed (bounded): viewstate and other blobs differ by megabytes of
noise, and their shape is what matters.

stdout carries portal personal data - contact names, organisations and portal
person ids are real people's records. This is a terminal tool: redirect it into a
tracked file and you have committed personal data, which `.agents/POLICIES.md`
forbids. Nothing here writes a file.
"""
from __future__ import annotations

import argparse
import json
import os
import subprocess
import sys
from pathlib import Path

REPO = Path(__file__).resolve().parent.parent
DEFAULT_BIN = REPO / "bin" / ("etsi-portal-tool.exe" if os.name == "nt" else "etsi-portal-tool")
PREVIEW_MAX = 90


def main() -> int:
    if hasattr(sys.stdout, "reconfigure"):
        sys.stdout.reconfigure(encoding="utf-8", errors="replace")
    args = parse_args()
    left = fetch_fields(args, args.id_a)
    right = fetch_fields(args, args.id_b)
    print_diff(args, left, right)
    return 0


def parse_args(argv: list[str] | None = None) -> argparse.Namespace:
    ap = argparse.ArgumentParser(description="Diff two contributions' hidden fields")
    ap.add_argument("id_a", metavar="ID-A", help="first contribution id (e.g. 345607)")
    ap.add_argument("id_b", metavar="ID-B", help="second contribution id")
    ap.add_argument("--profile", default="jan", help="cached session profile (default: jan)")
    ap.add_argument("--bin", default=str(DEFAULT_BIN), help="path to the etsi-portal-tool binary")
    ap.add_argument("--names-only", action="store_true", help="list differing names, no values")
    args = ap.parse_args(argv)
    if not Path(args.bin).exists():
        raise SystemExit(f"no binary at {args.bin} - run `mise run build` first")
    return args


def fetch_fields(args: argparse.Namespace, contrib_id: str) -> dict[str, str]:
    """`tdoc show <id> --json` prints the portal's raw field map."""
    proc = subprocess.run(
        [args.bin, "tdoc", "show", str(contrib_id), "--json", "--profile", args.profile],
        capture_output=True,
        text=True,
        encoding="utf-8",
    )
    if proc.returncode != 0:
        raise SystemExit(f"tdoc show {contrib_id} failed: {proc.stderr.strip()}")
    fields = json.loads(proc.stdout)
    if not isinstance(fields, dict):
        raise SystemExit(f"unexpected JSON from tdoc show {contrib_id}: {type(fields).__name__}")
    return {name: value for name, value in fields.items() if value != ""}


def print_diff(args: argparse.Namespace, left: dict[str, str], right: dict[str, str]) -> None:
    """Only the differences - the identical fields are what the two share."""
    print(f"# hidden fields: {args.id_a} ({len(left)}) vs {args.id_b} ({len(right)})")
    changed = sorted(n for n in left.keys() & right.keys() if left[n] != right[n])
    print(f"\n## differing values ({len(changed)})")
    for name in changed:
        if args.names_only:
            print(f"- {name}")
        else:
            print(f"- {name}: {preview(left[name])} -> {preview(right[name])}")
    only_left = sorted(left.keys() - right.keys())
    only_right = sorted(right.keys() - left.keys())
    print(f"\n## only in {args.id_a} ({len(only_left)})")
    for name in only_left:
        print(f"- {name}" + ("" if args.names_only else f" = {preview(left[name])}"))
    print(f"\n## only in {args.id_b} ({len(only_right)})")
    for name in only_right:
        print(f"- {name}" + ("" if args.names_only else f" = {preview(right[name])}"))


def preview(value: str) -> str:
    if len(value) <= PREVIEW_MAX:
        return repr(value)
    return f"<{len(value)} chars, starts {value[:40]!r}>"


if __name__ == "__main__":
    sys.exit(main())
