package cli

import (
	"strings"
	"testing"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/portal"
)

// `documents get <display-UID>` renders the row the contribution list gave us.
// It must show the Source (the submitting organisation a report needs for the
// TDoc cover) — the numeric-ID branch of the same command already did, so the
// two branches used to disagree about one document.
func TestTDocLookupRowsIncludeSource(t *testing.T) {
	rows := tdocLookupRows(portal.ScrapedTDoc{
		UID: "STQ(26)083012", NumericID: "345395", Type: "Other", Title: "On listening effort in broadcast media",
		Status: "Reserved", Source: "Amazon Web Services", For: "Discussion", Meeting: "STQ#83-Plenary",
	})

	got := map[string]string{}
	for _, r := range rows[1:] {
		got[r[0]] = r[1]
	}
	for field, want := range map[string]string{
		"UID":        "STQ(26)083012",
		"Numeric ID": "345395",
		"Source":     "Amazon Web Services",
		"For":        "Discussion",
		"Meeting":    "STQ#83-Plenary",
	} {
		if got[field] != want {
			t.Errorf("%s = %q, want %q", field, got[field], want)
		}
	}
	if !strings.Contains(got["Download"], "primarykeys=345395") {
		t.Errorf("Download = %q, want the portal viewer link", got["Download"])
	}

	// Empty optional fields stay out of the table rather than showing blanks.
	sparse := tdocLookupRows(portal.ScrapedTDoc{UID: "STQ(26)083003", NumericID: "338669"})
	for _, r := range sparse[1:] {
		if r[0] == "Source" || r[0] == "For" || r[0] == "Meeting" {
			t.Errorf("empty %s row should be omitted: %+v", r[0], sparse)
		}
	}
}
