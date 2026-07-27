package portal

import (
	"testing"
)

func TestCleanTitle(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"  Hello   World  ", "Hello World"},
		{"", ""},
		{"  ", ""},
		{"Single", "Single"},
		{"\tLine\n Breaks\t", "Line Breaks"},
	}
	for _, tc := range tests {
		got := cleanTitle(tc.in)
		if got != tc.want {
			t.Errorf("cleanTitle(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestExtractFormField(t *testing.T) {
	html := `<input type="hidden" id="__VIEWSTATE" value="abc123" />
<input type="hidden" id="__EVENTVALIDATION" value="def456" />
<input type="hidden" id="__VIEWSTATEGENERATOR" value="CAFEBABE" />`

	tests := []struct {
		field string
		want  string
	}{
		{"__VIEWSTATE", "abc123"},
		{"__EVENTVALIDATION", "def456"},
		{"__VIEWSTATEGENERATOR", "CAFEBABE"},
		{"__NONEXISTENT", ""},
	}
	for _, tc := range tests {
		got := extractFormField(html, tc.field)
		if got != tc.want {
			t.Errorf("extractFormField(%q) = %q, want %q", tc.field, got, tc.want)
		}
	}
}

func TestExtractFormFieldNoMatch(t *testing.T) {
	got := extractFormField("<html></html>", "__VIEWSTATE")
	if got != "" {
		t.Errorf("expected empty, got %q", got)
	}
}

func TestParseForm(t *testing.T) {
	html := []byte(`
<html>
<body>
<form action="/ngppapp/ContributionCreation.aspx" method="post">
<input type="hidden" name="__VIEWSTATE" value="view123" />
<input type="hidden" name="__VIEWSTATEGENERATOR" value="gen456" />
<input type="hidden" name="__EVENTVALIDATION" value="val789" />
<input type="hidden" name="hidTitle" value="Test Document" />
<input type="hidden" name="hidSource" value="ETSI" />
<input type="text" name="notahidden" value="skip" />
</form>
</body>
</html>`)

	form, err := parseForm(html, "https://portal.etsi.org/page.aspx")
	if err != nil {
		t.Fatalf("parseForm: %v", err)
	}

	if form == nil {
		t.Fatal("parseForm returned nil")
	}

	if form.ViewState != "view123" {
		t.Errorf("ViewState = %q, want %q", form.ViewState, "view123")
	}
	if form.ViewStateGenerator != "gen456" {
		t.Errorf("ViewStateGenerator = %q, want %q", form.ViewStateGenerator, "gen456")
	}
	if form.EventValidation != "val789" {
		t.Errorf("EventValidation = %q, want %q", form.EventValidation, "val789")
	}

	if form.RawFields["hidTitle"] != "Test Document" {
		t.Errorf("hidTitle = %q, want %q", form.RawFields["hidTitle"], "Test Document")
	}
	if form.RawFields["hidSource"] != "ETSI" {
		t.Errorf("hidSource = %q, want %q", form.RawFields["hidSource"], "ETSI")
	}

	// Hidden fields only — text input should not be in RawFields.
	if _, ok := form.RawFields["notahidden"]; ok {
		t.Error("found 'notahidden' in RawFields, expected hidden-only")
	}
}

func TestParseFormNoForm(t *testing.T) {
	_, err := parseForm([]byte("<html></html>"), "https://portal.etsi.org/")
	if err == nil {
		t.Fatal("expected error for page with no form")
	}
}

func TestParseFormEmpty(t *testing.T) {
	_, err := parseForm([]byte{}, "https://portal.etsi.org/")
	if err == nil {
		t.Fatal("expected error for empty page")
	}
}

func TestParseFormRelativeAction(t *testing.T) {
	html := []byte(`
<html>
<form action="relative.aspx">
<input type="hidden" name="__VIEWSTATE" value="abc" />
</form>
</html>`)

	// With base URL, relative action is resolved to absolute.
	form, err := parseForm(html, "https://portal.etsi.org/base/")
	if err != nil {
		t.Fatalf("parseForm: %v", err)
	}
	if form.Action != "https://portal.etsi.org/base/relative.aspx" {
		t.Errorf("Action = %q, want %q", form.Action, "https://portal.etsi.org/base/relative.aspx")
	}
}

func TestParseFormNoAction(t *testing.T) {
	html := []byte(`
<html>
<form>
<input type="hidden" name="__VIEWSTATE" value="abc" />
</form>
</html>`)

	form, err := parseForm(html, "https://portal.etsi.org/page.aspx")
	if err != nil {
		t.Fatalf("parseForm: %v", err)
	}
	if form.Action != "https://portal.etsi.org/page.aspx" {
		t.Errorf("Action = %q, want original URL", form.Action)
	}
}

func TestParseContributionHTML(t *testing.T) {
	html := `<table>
<tr class="oddrow">
<td class="colUID">STQ(26)082029</td>
<td class="colTYPE">Draft</td>
<td class="colTITLE">  Test   Contribution  </td>
<td class="colSTATUS">Available</td>
<td class="colFOR">Decision</td>
<td class="colMTG">STQ#26</td>
<td><img onclick="viewContribution(339450)" src="view.gif" /></td>
</tr>

<tr class="evenrow">
<td class="colUID">STQ(26)082030</td>
<td class="colTYPE">Report</td>
<td class="colTITLE">Meeting Report</td>
<td class="colSTATUS">Noted</td>
<td class="colFOR">Info</td>
<td class="colMTG">STQ#26</td>
<td><a onclick="viewContribution(339451)">view</a></td>
</tr>
</table>`

	docs, err := parseContributionHTML(html)
	if err != nil {
		t.Fatalf("parseContributionHTML: %v", err)
	}

	if len(docs) != 2 {
		t.Fatalf("expected 2 docs, got %d", len(docs))
	}

	// First doc.
	d0 := docs[0]
	if d0.UID != "STQ(26)082029" {
		t.Errorf("UID = %q, want %q", d0.UID, "STQ(26)082029")
	}
	if d0.NumericID != "339450" {
		t.Errorf("NumericID = %q, want %q", d0.NumericID, "339450")
	}
	if d0.Type != "Draft" {
		t.Errorf("Type = %q, want %q", d0.Type, "Draft")
	}
	if d0.Title != "Test Contribution" {
		t.Errorf("Title = %q, want %q", d0.Title, "Test Contribution")
	}
	if d0.Status != "Available" {
		t.Errorf("Status = %q, want %q", d0.Status, "Available")
	}
	if d0.For != "Decision" {
		t.Errorf("For = %q, want %q", d0.For, "Decision")
	}
	if d0.Meeting != "STQ#26" {
		t.Errorf("Meeting = %q, want %q", d0.Meeting, "STQ#26")
	}

	// Second doc.
	d1 := docs[1]
	if d1.UID != "STQ(26)082030" {
		t.Errorf("UID = %q, want %q", d1.UID, "STQ(26)082030")
	}
	if d1.NumericID != "339451" {
		t.Errorf("NumericID = %q, want %q", d1.NumericID, "339451")
	}
	if d1.Type != "Report" {
		t.Errorf("Type = %q, want %q", d1.Type, "Report")
	}
	if d1.Meeting != "STQ#26" {
		t.Errorf("Meeting = %q, want %q", d1.Meeting, "STQ#26")
	}
}

func TestParseContributionHTMLEmpty(t *testing.T) {
	docs, err := parseContributionHTML("<html><body><table></table></body></html>")
	if err != nil {
		t.Fatalf("parseContributionHTML empty: %v", err)
	}
	if len(docs) != 0 {
		t.Errorf("expected 0 docs, got %d", len(docs))
	}
}

func TestParseContributionHTMLMalformed(t *testing.T) {
	// Missing UID — rows without colUID should be skipped.
	html := `<table>
<tr class="oddrow">
<td>No UID here</td>
<td class="colTYPE">Draft</td>
</tr>
</table>`
	docs, err := parseContributionHTML(html)
	if err != nil {
		t.Fatalf("parseContributionHTML malformed: %v", err)
	}
	if len(docs) != 0 {
		t.Errorf("expected 0 docs (no UID), got %d", len(docs))
	}
}

func TestContributionIDRegex(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"viewContribution(339450)", "339450"},
		{"viewContribution(0)", "0"},
		{"viewContribution(123456)", "123456"},
		{"no match here", ""},
		{"viewContribution(abc)", ""},
	}
	for _, tc := range tests {
		m := contributionIDRe.FindStringSubmatch(tc.input)
		got := ""
		if len(m) > 1 {
			got = m[1]
		}
		if got != tc.want {
			t.Errorf("contributionIDRe.FindStringSubmatch(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}
