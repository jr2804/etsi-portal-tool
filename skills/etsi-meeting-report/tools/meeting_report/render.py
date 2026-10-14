"""Render the agenda body from the template, and compare a rendered document with a reference."""
from __future__ import annotations

import difflib
from pathlib import Path

from docx import Document
from docx.oxml.ns import qn
from docx.table import Table
from docx.text.paragraph import Paragraph
from docxtpl import DocxTemplate


def render_agenda(template: Path, context: dict, out: Path) -> None:
    tpl = DocxTemplate(template)
    tpl.render(context)
    out.parent.mkdir(parents=True, exist_ok=True)
    tpl.save(out)


def body_lines(path: Path) -> list[str]:
    """The agenda body (from 'Approval of agenda' to the end) as comparable lines."""
    doc = Document(path)
    out: list[str] = []
    started = False
    for el in doc.element.body.iterchildren():
        if el.tag == qn("w:p"):
            p = Paragraph(el, doc)
            if not started:
                if p.text.strip() == "Approval of agenda":
                    started = True
                else:
                    continue
            out.append(f"P[{p.style.name}] {p.text}")
        elif el.tag == qn("w:tbl") and started:
            for row in Table(el, doc).rows:
                out.append("T| " + " | ".join(c.text for c in row.cells))
    return out


def compare(reference: Path, rendered: Path) -> tuple[list[str], int]:
    a, b = body_lines(reference), body_lines(rendered)
    diff = list(difflib.unified_diff(a, b, "reference", "rendered", lineterm="", n=1))
    return diff, sum(1 for line in diff if line[:1] in "+-" and not line.startswith(("+++", "---")))
