package portal

import "testing"

// The meeting-scoped grid renders different columns depending on authentication:
// anonymous Uid/Title/Status/Source/Type, authenticated
// Uid/Title/Source/Status/Type/For/Meeting (measured 2026-10-13). A positional
// parser silently mis-assigned fields — the Title column read "Available", the
// Type column held the meeting name, and the download manifest inherited those
// wrong titles. Mapping by header caption must be right for BOTH layouts.
func TestParseContributionSearchHTMLMapsColumnsByCaption(t *testing.T) {
	anonymous := `<table>` +
		`<tr class="rgHeader"><th></th><th></th><th>Data pager Data pager</th><th>&nbsp;</th><th></th>` +
		`<th>Uid</th><th>Title</th><th>Status</th><th>Source</th><th>Type</th></tr>` +
		`<tr class="rgRow">` +
		`<td class="rgResizeCol">&nbsp;</td>` +
		`<td><span class="gridChkBox" contribStatus="Reserved" pk="345395"></span></td>` +
		`<td><a>STQ(26)083012</a></td>` +
		`<td>On listening effort in broadcast media</td>` +
		`<td>Reserved</td><td>Amazon Web Services</td><td>Other</td></tr>` +
		`</table>`

	authenticated := `<table>` +
		`<tr class="rgHeader"><th></th><th></th><th>Data pager</th><th>&nbsp;</th><th></th>` +
		`<th>Uid</th><th>Title</th><th>Source</th><th>Status</th><th>Type</th><th>For</th><th>Meeting</th></tr>` +
		`<tr class="rgRow">` +
		`<td class="rgResizeCol">&nbsp;</td>` +
		`<td><span class="gridChkBox" pk="345395"></span></td>` +
		`<td><a>STQ(26)083012</a></td>` +
		`<td>On listening effort in broadcast media</td>` +
		`<td>Amazon Web Services</td><td>Reserved</td><td>Other</td>` +
		`<td>Discussion</td><td>STQ#83-Plenary</td></tr>` +
		`</table>`

	cases := []struct {
		name        string
		html        string
		wantMeeting string
		wantFor     string
	}{
		{"anonymous layout (5 columns, no Meeting/For)", anonymous, "", ""},
		{"authenticated layout (7 columns, Meeting last)", authenticated, "STQ#83-Plenary", "Discussion"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			docs, err := parseContributionSearchHTML([]byte(tc.html))
			if err != nil {
				t.Fatalf("parseContributionSearchHTML: %v", err)
			}
			if len(docs) != 1 {
				t.Fatalf("len(docs) = %d, want 1", len(docs))
			}
			d := docs[0]
			if d.UID != "STQ(26)083012" || d.NumericID != "345395" {
				t.Errorf("identity = %q / %q", d.UID, d.NumericID)
			}
			if d.Title != "On listening effort in broadcast media" {
				t.Errorf("title = %q, want the document title (not a status)", d.Title)
			}
			if d.Status != "Reserved" {
				t.Errorf("status = %q, want Reserved", d.Status)
			}
			if d.Source != "Amazon Web Services" {
				t.Errorf("source = %q, want the submitting organisation", d.Source)
			}
			if d.Type != "Other" {
				t.Errorf("type = %q, want Other", d.Type)
			}
			if d.Meeting != tc.wantMeeting {
				t.Errorf("meeting = %q, want %q", d.Meeting, tc.wantMeeting)
			}
			if d.For != tc.wantFor {
				t.Errorf("for = %q, want %q", d.For, tc.wantFor)
			}
		})
	}
}

// Without a usable header the parser falls back to the authenticated column
// order measured live, so a page that loses its captions degrades instead of
// silently swapping fields.
func TestParseContributionSearchHTMLFallsBackToMeasuredLayout(t *testing.T) {
	html := `<table><tr class="rgRow">` +
		`<td class="rgResizeCol">&nbsp;</td>` +
		`<td><span class="gridChkBox" pk="345395"></span></td>` +
		`<td><a>STQ(26)083012</a></td>` +
		`<td>On listening effort in broadcast media</td>` +
		`<td>Amazon Web Services</td><td>Reserved</td><td>Other</td>` +
		`<td>Discussion</td><td>STQ#83-Plenary</td></tr></table>`

	docs, err := parseContributionSearchHTML([]byte(html))
	if err != nil {
		t.Fatalf("parseContributionSearchHTML: %v", err)
	}
	if len(docs) != 1 {
		t.Fatalf("len(docs) = %d, want 1", len(docs))
	}
	d := docs[0]
	if d.Title != "On listening effort in broadcast media" || d.Status != "Reserved" || d.Type != "Other" ||
		d.Source != "Amazon Web Services" || d.Meeting != "STQ#83-Plenary" {
		t.Errorf("fallback mapping = %+v", d)
	}
}
