"""Build templates/agenda.docx: the STQ#83 report with its agenda body (1.2 to 4.4) replaced
by docxtpl tags. The head of the document (cover, schedule, IPR and Code of Conduct) is kept
unchanged. Run when the template changes; the output is a skill asset, not meeting data.

    uv run python build_template.py <current-report.docx> <templates/agenda.docx>

Styles: regular text uses the document's Normal style (no direct font). TDoc title lines use
Header; the key lines (Source, Presenter, Summary, Outcome) use EX with a tab after the key, so
the values align (the EX hanging indent is the tab stop).
"""
from __future__ import annotations

import sys
from copy import deepcopy
from pathlib import Path

from docx import Document
from docx.enum.table import WD_TABLE_ALIGNMENT
from docx.enum.text import WD_ALIGN_PARAGRAPH
from docx.oxml.ns import qn
from docx.shared import Cm, Pt

ANCHOR = "Shall acknowledge that consensus-building"  # last paragraph before the agenda body
EX_VALUE_TAB = Cm(3.0)  # EX: left indent 3.0 cm; the title line tab stop matches it


def style_obj(doc, name: str):
    for s in doc.styles:
        if s.name.lower() == name.lower():
            return s
    raise SystemExit(f"style not found in the document: {name}")


def truncate_after_anchor(doc) -> None:
    body = doc.element.body
    anchor = next((p._p for p in doc.paragraphs if p.text.startswith(ANCHOR)), None)
    if anchor is None:
        raise SystemExit(f"anchor not found: {ANCHOR!r}")
    sect = body.find(qn("w:sectPr"))
    el = anchor.getnext()
    while el is not None and el is not sect:
        nxt = el.getnext()
        body.remove(el)
        el = nxt


def para(doc, text: str = "", style: str = "Normal", bold: bool = False, italic: bool = False):
    """A paragraph in the given style. No direct font: the style decides the look."""
    p = doc.add_paragraph()
    p.style = style_obj(doc, style)
    if text:
        run = p.add_run(text)  # python-docx turns \t into a real tab element
        if bold:
            run.bold = True
        if italic:
            run.italic = True
    return p


def header_line(doc, text: str):
    """TDoc title line: UID, tab, title. Header style; tab stop aligned with the EX values."""
    p = para(doc, text, style="Header")
    p.paragraph_format.tab_stops.add_tab_stop(EX_VALUE_TAB)
    p.paragraph_format.space_before = Pt(10)
    return p


def table(doc, rows: list[list[str]], header_style: str, body_style: str, centred: bool = True,
          body_align=WD_ALIGN_PARAGRAPH.CENTER):
    """A table with the borders of the document's schedule table, AutoFit to Contents."""
    t = doc.add_table(rows=len(rows), cols=len(rows[0]))
    src = doc.tables[1]._tbl.tblPr  # the schedule table: same borders as the rest of the report
    t._tbl.remove(t._tbl.tblPr)
    t._tbl.insert(0, deepcopy(src))
    tblPr = t._tbl.tblPr
    tblW = tblPr.find(qn("w:tblW"))
    if tblW is not None:
        tblW.set(qn("w:w"), "0")
        tblW.set(qn("w:type"), "auto")
    layout = tblPr.find(qn("w:tblLayout"))  # the schedule uses a fixed layout; AutoFit needs autofit
    if layout is not None:
        layout.set(qn("w:type"), "autofit")
    for gc in t._tbl.tblGrid.findall(qn("w:gridCol")):
        gc.attrib.pop(qn("w:w"), None)
    for tcW in t._tbl.iter(qn("w:tcW")):
        tcW.set(qn("w:w"), "0")
        tcW.set(qn("w:type"), "auto")
    if centred:
        t.alignment = WD_TABLE_ALIGNMENT.CENTER
    for r, values in enumerate(rows):
        for c, value in enumerate(values):
            cell = t.rows[r].cells[c]
            cell.text = value
            cell.paragraphs[0].style = style_obj(doc, header_style if r == 0 else body_style)
            if r > 0:
                cell.paragraphs[0].alignment = body_align
    return t


def tdoc_block(doc, loop_var: str, loop_expr: str):
    """One loop over documents: title line, then Source, Presenter, Summary, Outcome in EX."""
    para(doc, f"{{%p for {loop_var} in {loop_expr} %}}")
    header_line(doc, f"{{{{ {loop_var}.uid }}}}\t{{{{ {loop_var}.title }}}}")
    para(doc, f"Source:\t{{{{ {loop_var}.source }}}}", style="EX")
    para(doc, f"Presenter:\t{{{{ {loop_var}.presenter }}}}", style="EX")
    para(doc, f"Summary:\t{{{{ {loop_var}.summary }}}}", style="EX")
    para(doc, f"Outcome:\t{{{{ {loop_var}.outcome }}}}", style="EX")
    para(doc, "{%p endfor %}")


def build_body(doc) -> None:
    # 1.2 approval of agenda
    para(doc, "Approval of agenda", style="Heading 2")
    para(doc, "{{ agenda.line }}")
    para(doc, "{{ agenda.decision }}", italic=True)
    # 1.3 work programme status
    para(doc, "Work Programme status", style="Heading 2")
    para(doc, "The Technical Officer regularly looks after this agenda item throughout the meeting. "
              "The status of the open work items is in section 3.")
    # 1.4 liaison statements IN (blocks) and OUT
    para(doc, "Liaison Statements IN/OUT", style="Heading 2")
    para(doc, "LS IN:", bold=True)
    tdoc_block(doc, "d", "ls.docs")
    para(doc, "{{ ls.out }}", italic=True)
    # 1.5 ETSI matters
    para(doc, "Report from ETSI Board, General Assembly and any other ETSI matters", style="Heading 2")
    para(doc, "{{ board.heading }}", style="Heading 3")
    para(doc, "[Report by the Technical Officer]", italic=True)
    para(doc, "GA", style="Heading 3")
    para(doc, "[Report by the Technical Officer]", italic=True)
    # 1.6 STQ Mobile
    para(doc, "STQ Mobile update on work programme, report from last meeting, AOB", style="Heading 2")
    para(doc, "{{ stqmobile.report_heading }}", style="Heading 3")
    para(doc, "{{ stqmobile.report_line }}")
    para(doc, "STQ Mobile WIs for approval/publication", style="Heading 3")
    para(doc, "[To be provided by the STQ Mobile chair]", italic=True)
    # 1.7 officials, 1.8 plugtest
    para(doc, "TC STQ / STQ Mobile officials renewal", style="Heading 2")
    para(doc, "{{ officials.intro }}")
    para(doc, "{%p for line in officials.lines %}")
    para(doc, "{{ line }}")
    para(doc, "{%p endfor %}")
    para(doc, "{{ officials.etsi_note }}")
    para(doc, "Bluetooth LE Audio Plug Test", style="Heading 2")
    para(doc, "{{ plugtest.text }}")
    para(doc, "[Presenter and outcome — to be recorded during the meeting]", italic=True)
    # section 2: contributions grouped by topic (loops)
    para(doc, "Meeting Contributions", style="Heading 1")
    para(doc, "{%p for topic in topics %}")
    para(doc, "{{ topic.title }}", style="Heading 2")
    tdoc_block(doc, "d", "topic.docs")
    para(doc, "{%p endfor %}")
    # section 3: open work items
    para(doc, "Open Work Items' status", style="Heading 1")
    para(doc, "This agenda item is to ensure that the STQ group keeps track of ongoing work, "
              "and work which needs to progress or to be stopped.")
    para(doc, 'NB: Clause 1.6.5, Stopping an ETSI Work Item, of the ETSI Directives, established by the ETSI '
              'Membership, indicates that "Any ETSI Work Item shall automatically be stopped, if no progress has '
              'been achieved in a period of one (1) year". The ETSI Secretariat is requested to strictly enforce '
              'this rule. Said that, once a WI is stopped, a new one can be opened on the same or similar subject '
              'matter, when time and situation is more appropriate to ensure good progress.')
    para(doc, "NB: For Reference to check a document progress (and any published ETSI standards): go to the ETSI "
              "work programme search, type the ETSI number e.g. 123 567, search, click Details and Download, click "
              "below Current Status (Click to View Full Schedule). This is globally visible by everybody, not by "
              "ETSI Members only.")
    para(doc, "Key status codes", style="TH")
    table(doc, [["Code", "Meaning"], ["0a", "Work item adopted"], ["1", "Start of work"], ["2", "Early draft"],
                ["4", "Stable draft"], ["6", "Final draft for approval"], ["8", "TB approval"],
                ["12", "Published"]], "TAH", "TAC")
    para(doc, "Open work items (portal work programme, committee STQ)", style="TH")
    wi = table(doc, [["ETSI and WI Numbers", "Title", "Rapporteur", "Last Draft and Status",
                      "Next Step", "Notes on Status"],
                     ["{%tr for w in wi %}", "", "", "", "", ""],
                     ["{{ w.number }}", "{{ w.title }}", "{{ w.rapporteur }}", "{{ w.last_draft }}",
                      "{{ w.next }}", "{{ w.note }}"],
                     ["{%tr endfor %}", "", "", "", "", ""]], "TAH", "TAC", body_align=WD_ALIGN_PARAGRAPH.LEFT)
    wi.rows[0].cells[0].paragraphs[0].alignment = None
    # section 4: wrap-up and closure
    para(doc, "Wrap-up and closure", style="Heading 1")
    para(doc, "Approvals", style="Heading 2")
    for label, tag in [("Final drafts", "{{ wrapup.final_drafts }}"), ("LSs OUT", "{{ wrapup.lss_out }}"),
                       ("STF/TTF Reports", "{{ wrapup.stf }}"), ("New WIs", "{{ wrapup.new_wis }}"),
                       ("Stopped WIs", "{{ wrapup.stopped }}")]:
        para(doc, label, bold=True)
        para(doc, tag, italic=True)
    para(doc, "Future Meetings / Events", style="Heading 2")
    para(doc, "{%p for f in wrapup.future %}")
    para(doc, "{{ f.name }}\t{{ f.text }}")
    para(doc, "{%p endfor %}")
    para(doc, "Any Other Business", style="Heading 2")
    para(doc, "{{ wrapup.aob }}", italic=True)
    para(doc, "Closure", style="Heading 2")
    para(doc, "{{ wrapup.closure }}", italic=True)


def main(argv: list[str]) -> int:
    if len(argv) != 3:
        print(__doc__)
        return 2
    src, out = Path(argv[1]), Path(argv[2])
    doc = Document(src)
    truncate_after_anchor(doc)
    build_body(doc)
    out.parent.mkdir(parents=True, exist_ok=True)
    doc.save(out)
    print(f"template written: {out}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv))
