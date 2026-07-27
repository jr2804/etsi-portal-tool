package portal

import (
	"testing"
)

func TestResolveURL(t *testing.T) {
	tests := []struct {
		base string
		rel  string
		want string
	}{
		// Absolute URL unchanged.
		{
			base: "https://portal.etsi.org/page.aspx",
			rel:  "https://example.com/other",
			want: "https://example.com/other",
		},
		// Protocol-relative URL (starts with //).
		{
			base: "https://portal.etsi.org/page.aspx",
			rel:  "//cdn.example.com/lib.js",
			want: "https://cdn.example.com/lib.js",
		},
		// Relative path with parent dir.
		{
			base: "https://portal.etsi.org/foo/page.aspx",
			rel:  "../other/file.aspx",
			want: "https://portal.etsi.org/other/file.aspx",
		},
		// Relative path same directory.
		{
			base: "https://portal.etsi.org/foo/page.aspx",
			rel:  "file.aspx",
			want: "https://portal.etsi.org/foo/file.aspx",
		},
		// Root-relative path.
		{
			base: "https://portal.etsi.org/foo/page.aspx",
			rel:  "/root/file.aspx",
			want: "https://portal.etsi.org/root/file.aspx",
		},
		// Empty relative returns base.
		{
			base: "https://portal.etsi.org/page.aspx",
			rel:  "",
			want: "https://portal.etsi.org/page.aspx",
		},
		// Query params on relative URL.
		{
			base: "https://portal.etsi.org/page.aspx",
			rel:  "other.aspx?a=1&b=2",
			want: "https://portal.etsi.org/other.aspx?a=1&b=2",
		},
		// Fragment in relative URL.
		{
			base: "https://portal.etsi.org/page.aspx",
			rel:  "#section",
			want: "https://portal.etsi.org/page.aspx#section",
		},
	}
	for _, tc := range tests {
		got := resolveURL(tc.base, tc.rel)
		if got != tc.want {
			t.Errorf("resolveURL(%q, %q) = %q, want %q", tc.base, tc.rel, got, tc.want)
		}
	}
}

func TestContributionViewerURL(t *testing.T) {
	tests := []struct {
		numericID string
		want      string
	}{
		{"339450", "https://portal.etsi.org/ngppapp/ContributionCreation.aspx?primarykeys=339450"},
		{"0", "https://portal.etsi.org/ngppapp/ContributionCreation.aspx?primarykeys=0"},
		{"", "https://portal.etsi.org/ngppapp/ContributionCreation.aspx?primarykeys="},
	}
	for _, tc := range tests {
		got := ContributionViewerURL(tc.numericID)
		if got != tc.want {
			t.Errorf("ContributionViewerURL(%q) = %q, want %q", tc.numericID, got, tc.want)
		}
	}
}

func TestIsZIPFile(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{"document.zip", true},
		{"DOCUMENT.ZIP", true},
		{"Document.Zip", true},
		{"document.pdf", false},
		{"document.zipx", false},
		{"archive.tar.gz", false},
		{"", false},
		{".zip", true},
	}
	for _, tc := range tests {
		got := isZIPFile(tc.name)
		if got != tc.want {
			t.Errorf("isZIPFile(%q) = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestExtractFormFieldWithQuotes(t *testing.T) {
	// Test with double-quoted values (standard HTML).
	html := `<input type="hidden" name="__VIEWSTATE" value="abc123" />`
	got := extractFormField(html, "__VIEWSTATE")
	if got != "abc123" {
		t.Errorf("extractFormField = %q, want %q", got, "abc123")
	}
}

func TestExtractFormFieldEmptyValue(t *testing.T) {
	html := `<input type="hidden" id="__VIEWSTATE" value="" />`
	got := extractFormField(html, "__VIEWSTATE")
	if got != "" {
		t.Errorf("expected empty, got %q", got)
	}
}

func TestGetRawField(t *testing.T) {
	f := &ASPXForm{RawFields: map[string]string{"hidTitle": "Test", "hidSource": "ETSI"}}
	if f.GetRawField("hidTitle") != "Test" {
		t.Errorf("GetRawField hidTitle = %q, want %q", f.GetRawField("hidTitle"), "Test")
	}
	if f.GetRawField("nonexistent") != "" {
		t.Errorf("GetRawField nonexistent = %q, want empty", f.GetRawField("nonexistent"))
	}
}
