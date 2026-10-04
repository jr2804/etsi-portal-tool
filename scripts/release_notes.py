#!/usr/bin/env python3
# /// script
# requires-python = ">=3.10"
# dependencies = []
# ///
"""Deterministic changelog generator for the release pipeline.

Usage: release_notes.py <since-ref> [<until-ref>]   (until-ref defaults to HEAD)

Reads `git log --no-merges <since>..<until> --pretty=%s` and renders a
Markdown changelog grouped by conventional-commit type. Deterministic by
design: same commit range in, same bytes out — no network, no LLM, no
clock. The mise `release`/`release-check` tasks feed the output to
.github/workflows/publish_forge.py as the release description.

Grouping (repo types included):
  Breaking  — "type!:" markers
  Added     — feat, skill (skills are user-facing capabilities here)
  Fixed     — fix
  Changed   — perf, refactor, revert
  Docs      — docs
  Internal  — chore, build, ci, test, style
  Other     — anything non-conventional (kept, never silently dropped)

Merge commits are excluded (--no-merges): this repo lands features via
--no-ff merges whose subjects duplicate the branch commits' content.
Subjects may carry emoji prefixes ("🔧 chore: ..."); the parser strips
leading non-word bytes before matching the type.
"""
import re
import subprocess
import sys

# (section title, conventional types) — order is the output order.
GROUPS: list[tuple[str, tuple[str, ...]]] = [
    ("Breaking", ()),
    ("Added", ("feat", "skill")),
    ("Fixed", ("fix",)),
    ("Changed", ("perf", "refactor", "revert")),
    ("Docs", ("docs",)),
    ("Internal", ("chore", "build", "ci", "test", "style")),
]

# Strip emoji prefixes / leading punctuation-space noise before type matching.
LEADING_NOISE = re.compile(r"^[^\w()\[\]]+")
SUBJECT_RE = re.compile(r"^(?P<type>[a-z][a-z0-9_-]*)(\((?P<scope>[^)]*)\))?(?P<bang>!)?:\s+(?P<desc>.+)$")


def classify(subject: str) -> tuple[str, str, bool, str]:
    """Return (group, scope, breaking, description) for one subject line."""
    cleaned = LEADING_NOISE.sub("", subject).strip()
    m = SUBJECT_RE.match(cleaned)
    if not m:
        return ("Other", "", False, subject.strip())
    typ = m.group("type").lower()
    breaking = bool(m.group("bang")) or typ == "break"
    for group, types in GROUPS:
        if typ in types:
            return (group, m.group("scope") or "", breaking, m.group("desc"))
    return ("Other", "", breaking, cleaned)


def main() -> None:
    # UTF-8 both ways: git subjects contain emoji/dashes, and Windows consoles
    # and pipes default to cp1252 which mangles them.
    sys.stdout.reconfigure(encoding="utf-8")
    if len(sys.argv) < 2:
        sys.exit(f"usage: {sys.argv[0]} <since-ref> [<until-ref>]")
    since = sys.argv[1]
    until = sys.argv[2] if len(sys.argv) > 2 else "HEAD"
    range_spec = f"{since}..{until}"

    out = subprocess.run(
        ["git", "log", "--no-merges", "--pretty=%s", range_spec],
        capture_output=True, text=True, encoding="utf-8", check=True,
    )
    subjects = [s for s in out.stdout.splitlines() if s.strip()]

    entries: dict[str, list[str]] = {title: [] for title, _ in GROUPS}
    entries["Other"] = []
    for s in subjects:
        group, scope, breaking, desc = classify(s)
        target = "Breaking" if breaking else group
        prefix = f"**{scope}**: " if scope else ""
        entries[target].append(f"- {prefix}{desc}")

    print(f"### Changes since {since}")
    print()
    for title, _ in GROUPS + [("Other", ())]:
        lines = entries[title]
        if not lines:
            continue
        print(f"**{title}**")
        print()
        for line in lines:
            print(line)
        print()
    if not any(entries.values()):
        print("_No changes._")
        print()


if __name__ == "__main__":
    main()
