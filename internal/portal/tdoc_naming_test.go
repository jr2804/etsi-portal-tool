package portal

import "testing"

func TestSanitiseTitle(t *testing.T) {
	tests := []struct {
		name        string
		in          string
		want        string
		wantRemoved bool
	}{
		{"clean title untouched", "Draft - DTS/STQ-326 v0.3.1", "Draft - DTS/STQ-326 v0.3.1", false},
		{"trademark removed", "ETSI Plugtests\u2122 event for Bluetooth\u00ae LE Audio", "ETSI Plugtests event for Bluetooth LE Audio", true},
		{"double blanks collapsed", "Considerations  on   a possible", "Considerations on a possible", false},
		{"tabs and newlines collapsed", "A\tB\nC", "A B C", false},
		{"leading/trailing whitespace trimmed", "   Padded Title   ", "Padded Title", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, changes := SanitiseTitle(tc.in)
			if got != tc.want {
				t.Errorf("SanitiseTitle(%q) = %q, want %q", tc.in, got, tc.want)
			}
			if tc.wantRemoved && len(changes) == 0 {
				t.Errorf("expected a removal notice for %q", tc.in)
			}
		})
	}
}

// The slug rule is verified against real published names in
// tdoc_slug_portal_test.go; these cases pin the rule's edges.
func TestSlugifyFileNameRule(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"hyphens survive, spaces do not", "Draft - DTS/STQ-326", "Draft_-_DTS_STQ-326"},
		{"runs are not collapsed", "A  B", "A__B"},
		{"dots and slashes become underscores", "v0.3.1", "v0_3_1"},
		{"decorations become underscores", `(TS 104 234 ) "Quote"`, `_TS_104_234____Quote_`},
		{"non-ASCII becomes an underscore", "Plugtests\u2122", "Plugtests_"},
		{"nothing is trimmed", " Title ", "_Title_"},
		{"empty stays empty", "", ""},
		{"truncated mid-word at SlugMaxLen", "0123456789012345678901234567890123456789012345678901234567890abc", "012345678901234567890123456789012345678901234567890123456789"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := SlugifyFileName(tc.in); got != tc.want {
				t.Errorf("SlugifyFileName(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
