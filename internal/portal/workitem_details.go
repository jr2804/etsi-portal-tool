package portal

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// WorkItemDetails is the detailed record the portal publishes for a single work
// item on its (public) report page,
// `/webapp/WorkProgram/Report_WorkItem.asp?WKI_ID=<id>`.
//
// It exists because the work-item list is lossy in three ways the reports kept
// tripping over (bd etsi-8bh): it truncates nothing but publishes a *short*
// title, it renders the rapporteur surname-first while this page renders the same
// person given-first (matching the contacts page), and it carries neither the
// technical officer nor the supporting organisations.
type WorkItemDetails struct {
	WKIID                   string   `json:"wki_id"`
	ReportURL               string   `json:"report_url"`
	Reference               string   `json:"reference,omitempty"`
	Number                  string   `json:"number,omitempty"`
	TechnicalBody           string   `json:"technical_body,omitempty"`
	CurrentStatus           string   `json:"status,omitempty"`
	CreationDate            string   `json:"creation_date,omitempty"`
	Rapporteur              string   `json:"rapporteur,omitempty"`
	TechnicalOfficer        string   `json:"technical_officer,omitempty"`
	HarmonisedStandard      string   `json:"harmonised_standard,omitempty"`
	Title                   string   `json:"title,omitempty"`
	Scope                   string   `json:"scope,omitempty"`
	SupportingOrganizations []string `json:"supporting_organizations,omitempty"`
	Keywords                []string `json:"keywords,omitempty"`
}

// workItemReportLabels maps a report page label (normalised: lower case, single
// spaces, a <br>-derived "|" treated as a space) to the field it fills. Labels whose
// value the struct does not model are listed too: the parser needs to recognise
// them to tell a label row from a value row. The page mixes two layouts — label and
// value inside one row (Title, Scope, Supporting Organizations) and a row of labels
// with the values beneath it (Work Item Reference, Current Status, …) — and it
// decorates some labels ("Current Status (Click to View Full Schedule)"), which is
// why labels are matched by prefix.
var workItemReportLabels = map[string]string{
	"work item reference":            "reference",
	"etsi doc. number":               "number",
	"technical body in charge":       "technical_body",
	"current status":                 "status",
	"creation date":                  "creation_date",
	"rapporteur":                     "rapporteur",
	"technical officer":              "technical_officer",
	"harmonised standard":            "harmonised_standard",
	"title":                          "title",
	"scope and field of application": "scope",
	"supporting organizations":       "supporting_organizations",
	"keywords":                       "keywords",
	// Recognised for structure detection only (the struct models no field):
	// "type" is what the portal labels the document-type column when a work item
	// has no ETSI number yet ("DTS/STQ-328" / "TS"), and without it in the map the
	// same-row rule read the *next label* as the previous label's value — which is
	// how "Type" ended up as a work item's reference.
	"type":                   "",
	"stf":                    "",
	"standard":               "",
	"not ready for download": "",
	"latest version":         "",
	"cover date":             "",
	"standstill":             "",
	"projects":               "",
	"clusters":               "",
	"frequencies":            "",
	"mandates":               "",
	"directives":             "",
	"official journal":       "",
	"remarks":                "",
}

// labelField returns the field a cell's text names, if any. Some labels carry extra
// decoration in the same cell ("Current Status (Click to View Full Schedule)"), so an
// exact match is tried first and then a prefix match, longest label winning.
func labelField(cell string) (string, bool) {
	norm := normaliseLabel(cell)
	if norm == "" {
		return "", false
	}
	best, found := "", false
	for label := range workItemReportLabels {
		if norm == label || strings.HasPrefix(norm, label+" ") || strings.HasPrefix(norm, label+"(") {
			if !found || len(label) > len(best) {
				best, found = label, true
			}
		}
	}
	if !found {
		return "", false
	}
	return workItemReportLabels[best], true
}

// workItemRefRe matches the "Details of 'RTS/STQ-331' Work Item" heading, which
// carries the reference even when the label table is not parsed.
var workItemRefRe = regexp.MustCompile(`Details of '([^']+)' Work Item`)

// WorkItemDetails fetches and parses the report page of one work item. The page
// is public, so no session is required (the client's cookies are sent anyway,
// which the portal tolerates).
func (s *WorkItemService) WorkItemDetails(wkiID string) (*WorkItemDetails, error) {
	wkiID = strings.TrimSpace(wkiID)
	if wkiID == "" || !isDigits(wkiID) {
		return nil, fmt.Errorf("WorkItemDetails: WKI_ID must be numeric, got %q", wkiID)
	}

	url := fmt.Sprintf("%s/webapp/WorkProgram/Report_WorkItem.asp?WKI_ID=%s", s.client.authURL(""), wkiID)
	html, err := s.client.doGetHTML(url)
	if err != nil {
		return nil, fmt.Errorf("fetching work item %s: %w", wkiID, err)
	}

	details, err := parseWorkItemReport(html)
	if err != nil {
		return nil, fmt.Errorf("parsing work item %s: %w", wkiID, err)
	}
	details.WKIID = wkiID
	details.ReportURL = url
	return details, nil
}

// parseWorkItemReport reads the label/value cells of a work item report page.
//
// The page mixes two layouts, so both are handled: label and value inside one row
// (Title, Scope, Supporting Organizations), and a row of labels with the values in
// the row beneath it (Work Item Reference, Current Status, Rapporteur, …). Cells
// span columns, so rows are expanded into a column grid first, and everything is
// matched by label name — the column order changes between work items.
func parseWorkItemReport(html []byte) (*WorkItemDetails, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(html)))
	if err != nil {
		return nil, fmt.Errorf("parsing HTML: %w", err)
	}

	details := &WorkItemDetails{}
	if m := workItemRefRe.FindStringSubmatch(doc.Text()); m != nil {
		details.Reference = strings.TrimSpace(m[1])
	}

	doc.Find("table").Each(func(_ int, table *goquery.Selection) {
		grid := expandTableGrid(table)
		for i, row := range grid {
			// Same-row pairs: a label immediately followed by its value.
			for j, cell := range row {
				field, ok := labelField(cell)
				if !ok || field == "" || j+1 >= len(row) {
					continue
				}
				if _, isLabel := labelField(row[j+1]); isLabel || row[j+1] == "" {
					continue
				}
				details.assign(field, row[j+1])
			}

			// Label row whose values sit in the row below. Only attempted when the row
			// holds labels and no value of its own, otherwise the row above would steal
			// the next label as its value.
			if i+1 >= len(grid) || !rowIsLabelsOnly(row) {
				continue
			}
			for j, cell := range row {
				field, ok := labelField(cell)
				if !ok || field == "" || j >= len(grid[i+1]) {
					continue
				}
				if v := grid[i+1][j]; v != "" {
					details.assign(field, v)
				}
			}
		}
	})

	return details, nil
}

// rowIsLabelsOnly reports whether every non-empty cell names a known label, i.e.
// the row is a label row whose values follow beneath it. Cells that normalise to
// nothing (markup spilling "| | |", non-breaking spaces) are ignored: they are
// layout noise, and treating them as unknown text used to disqualify label rows
// such as the keywords one.
func rowIsLabelsOnly(row []string) bool {
	seen := false
	for _, cell := range row {
		if normaliseLabel(cell) == "" {
			continue
		}
		if _, ok := labelField(cell); !ok {
			return false
		}
		seen = true
	}
	return seen
}

// assign stores one parsed value on the field it belongs to.
func (d *WorkItemDetails) assign(field, value string) {
	switch field {
	case "reference":
		d.Reference = value
	case "number":
		d.Number = value
	case "technical_body":
		d.TechnicalBody = value
	case "status":
		d.CurrentStatus = value
	case "creation_date":
		d.CreationDate = value
	case "rapporteur":
		d.Rapporteur = value
	case "technical_officer":
		d.TechnicalOfficer = value
	case "harmonised_standard":
		d.HarmonisedStandard = value
	case "title":
		d.Title = value
	case "scope":
		d.Scope = value
	case "supporting_organizations":
		d.SupportingOrganizations = splitList(value, ",")
	case "keywords":
		d.Keywords = splitList(value, "|")
	}
}

// normaliseLabel prepares cell text for the label lookup: lower case with single
// spaces and a <br>-derived "|" treated as a space, so "ETSI Doc. | Number" and
// "ETSI Doc.  Number" both match.
func normaliseLabel(s string) string {
	s = strings.ReplaceAll(s, "|", " ")
	return strings.Join(strings.Fields(strings.ToLower(s)), " ")
}

// splitList splits a portal list cell and trims the parts, dropping empties.
func splitList(value, sep string) []string {
	parts := strings.Split(value, sep)
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// expandTableGrid returns a table's rows as column grids: a cell spanning n
// columns occupies n positions, so a label row and the value row beneath it line
// up column by column. <br> inside a cell becomes a space, because the portal
// breaks labels over lines ("ETSI Doc.<br>Number").
func expandTableGrid(table *goquery.Selection) [][]string {
	var grid [][]string
	table.Find("tr").Each(func(_ int, tr *goquery.Selection) {
		var row []string
		tr.Find("td, th").Each(func(_ int, cell *goquery.Selection) {
			span := 1
			if c, ok := cell.Attr("colspan"); ok {
				if n, err := strconv.Atoi(strings.TrimSpace(c)); err == nil && n > 0 {
					span = n
				}
			}
			row = append(row, cellText(cell))
			for i := 1; i < span; i++ {
				row = append(row, "")
			}
		})
		grid = append(grid, row)
	})
	return grid
}

// cellText returns a cell's visible text with line breaks kept visible as " | ".
// The page uses <br> both inside labels ("ETSI Doc.<br>Number") and to separate list
// items and title lines, so the separator is preserved here and collapsed again for
// labels in normaliseLabel.
func cellText(cell *goquery.Selection) string {
	clone := cell.Clone()
	clone.Find("br").ReplaceWithHtml(" | ")
	return strings.Join(strings.Fields(clone.Text()), " ")
}
