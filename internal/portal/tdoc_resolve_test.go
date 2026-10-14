package portal

import (
	"strings"
	"testing"
)

// mkContactOptions builds []FormOption where each option's Value and Text are
// the same canonical "Name - Organisation" string. The portal renders
// options in this canonical form (verified live 2026-10-13).
func mkContactOptions(vs ...string) []FormOption {
	opts := make([]FormOption, 0, len(vs))
	for _, v := range vs {
		opts = append(opts, FormOption{Value: v, Text: v})
	}
	return opts
}

func TestResolveContact(t *testing.T) {
	single := mkContactOptions("Jan Sample - Example Systems GmbH")
	ambiguous := mkContactOptions(
		"Jan Sample - Example Systems GmbH",
		"Jan Sample - Another Corp",
	)
	others := mkContactOptions(
		"Maximilian Sampleton - Example Systems GmbH",
		"Valeriya Samplefield - Example Systems GmbH",
		"Andre Sampleman - Example Systems GmbH",
	)
	exactName := mkContactOptions(
		"Jan Sample - Example Systems GmbH",
		"Some One - Other Org",
	)

	tests := []struct {
		name    string
		options []FormOption
		input   string
		want    string // expected resolved VALUE
		wantErr string // substring expected in error, "" for no error
	}{
		{"empty input short-circuits", single, "", "", ""},
		{"empty options + bare name: rejected (reporter's silent-mis-attribute bug 2026-10-13)", nil, "Jan Sample", "", "is a bare name and the form offers no contact list"},
		{"empty options + full label: verbatim pass-through", nil, "Jan Sample - Example Systems GmbH", "Jan Sample - Example Systems GmbH", ""},
		{"empty options + hyphen variant (no spaces) is a bare name: rejected", nil, "Jan Sample-Example Systems GmbH", "", "bare name"},

		{"exact value match (full label)", single, "Jan Sample - Example Systems GmbH", "Jan Sample - Example Systems GmbH", ""},
		{"exact value match, hyphen variant normalises", single, "Jan Sample-Example Systems GmbH", "Jan Sample - Example Systems GmbH", ""},
		{"exact value match, extra spaces normalise", single, "  Jan  Sample  -  Example Systems  GmbH  ", "Jan Sample - Example Systems GmbH", ""},
		{"exact value match, lowercase (case-insensitive after normalise)", single, "jan sample - example systems gmbh", "Jan Sample - Example Systems GmbH", ""},

		{"name part exact match (bare name)", single, "Jan Sample", "Jan Sample - Example Systems GmbH", ""},
		{"name part case-insensitive exact match (uppercase input)", single, "JAN SAMPLE", "Jan Sample - Example Systems GmbH", ""},
		{"name part with extra whitespace exact match", single, "  Jan  Sample  ", "Jan Sample - Example Systems GmbH", ""},

		// The new contract: must equal a complete canonical form. A bare
		// "Maximilian" is a prefix of "Maximilian Sampleton" but does
		// not equal the name part after normalisation -- the resolver
		// must refuse.
		{"name prefix (Maximilian) does NOT match Maximilian Sampleton",
			mkContactOptions("Maximilian Sampleton - Example Systems GmbH"),
			"Maximilian", "", "not found in form options"},
		{"name prefix (Jan Sampl) does NOT match Jan Sample",
			single, "Jan Sampl", "", "not found in form options"},
		{"bare first name (Jan) does NOT match (not found; no prefix matching)",
			mkContactOptions(
				"Jan Sample - Example Systems GmbH",
				"Jan Example - Other Corp",
			), "Jan", "", "not found in form options"},

		{"ambiguous name part (two contacts with same name at different orgs) fails with options listed",
			ambiguous, "Jan Sample", "", "matches 2 options"},

		{"bare name that does not exist fails with first few options", others, "Nobody", "", "not found in form options"},

		{"full label among others resolves", exactName, "Jan Sample - Example Systems GmbH", "Jan Sample - Example Systems GmbH", ""},
		{"name part among others resolves", exactName, "Jan Sample", "Jan Sample - Example Systems GmbH", ""},
		{"non-matching name part fails", exactName, "Some Other", "", "not found in form options"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			form := &ASPXForm{Selects: map[string][]FormOption{
				"hidddlMainContact": tc.options,
			}}
			got, err := resolveContact(form, tc.input)
			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("resolveContact(%q): expected error containing %q, got nil (value %q)", tc.input, tc.wantErr, got)
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("resolveContact(%q): error %q does not contain %q", tc.input, err.Error(), tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveContact(%q): unexpected error %v", tc.input, err)
			}
			if got != tc.want {
				t.Errorf("resolveContact(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

// The RadComboBox for the WKI control never populates `form.Selects` at GET
// time, so the resolver's two paths are: numeric input is passed through
// (the portal accepts hidddlWIReference=<id> on save), and a code is resolved
// against the committee's work-item list (a local lookup). The form's options
// are only consulted as a last-resort fallback.
func TestResolveWorkItem(t *testing.T) {
	one := []FormOption{
		{Value: "78261", Text: "DTS/STQ-332 (TS 104 650)"},
	}
	ambiguousStandard := []FormOption{
		{Value: "78261", Text: "DTS/STQ-332 (TS 104 650)"},
		{Value: "99999", Text: "DTS/STQ-999 (TS 104 650)"},
	}
	others := []FormOption{
		{Value: "1", Text: "DTS/STQ-001 (TS 100 001)"},
		{Value: "2", Text: "DTS/STQ-002 (TS 100 002)"},
		{Value: "3", Text: "DTS/STQ-003 (TS 100 003)"},
	}
	bare := []FormOption{{Value: "100", Text: "DTS/STQ-100"}}

	committee := []WorkItem{
		{WKIID: "78261", Code: "DTS/STQ-332 (TS 104 650)"},
		{WKIID: "75375", Code: "DTS/STQ-326 (TS 104 234)"},
		{WKIID: "99999", Code: "DTS/STQ-999"},
	}
	lookupCode := func(code string) (string, bool) {
		for _, it := range committee {
			// The input can be a bare code, a parent standard, or a full option
			// text; match against any of those forms of the committee's stored code.
			normalised := normaliseIDLabel(code)
			for _, form := range []string{it.Code, extractWICode(it.Code), extractParentStandard(it.Code)} {
				if form != "" && normaliseIDLabel(form) == normalised {
					return it.WKIID, true
				}
			}
		}
		return "", false
	}
	noLookup := func(string) (string, bool) { return "", false }

	tests := []struct {
		name    string
		options []FormOption
		input   string
		lookup  func(code string) (string, bool)
		wantID  string
		wantTxt string
		wantErr string
	}{
		// Empty input short-circuits.
		{"empty input short-circuits", one, "", lookupCode, "", "", ""},

		// Numeric input passes through (no lookup needed, no options needed).
		{"numeric id passes through with no options", nil, "78261", noLookup, "78261", "78261", ""},
		{"numeric id passes through with options", one, "78261", noLookup, "78261", "78261", ""},
		{"numeric id passes through even when unknown to the committee", nil, "99999", lookupCode, "99999", "99999", ""},

		// Code resolution via the committee lookup.
		{"code resolved via committee lookup", nil, "DTS/STQ-332", lookupCode, "78261", "DTS/STQ-332", ""},
		{"code with hyphen variant resolves via lookup", nil, "DTS-STQ-326", lookupCode, "75375", "DTS-STQ-326", ""},
		{"code with space variant resolves via lookup", nil, "DTS STQ 332", lookupCode, "78261", "DTS STQ 332", ""},
		{"code with parent standard resolves via lookup", nil, "TS 104 650", lookupCode, "78261", "TS 104 650", ""},
		{"unknown code with no options errors", nil, "DTS/STQ-XXX", lookupCode, "", "", "not found in the committee"},
		{"unknown code with options falls through to the options and errors", others, "DTS/STQ-XXX", lookupCode, "", "", "work item"},

		// Code resolution with no lookup, options populated (the legacy path).
		{"WI code alone matches the option's WI code", one, "DTS/STQ-332", noLookup, "78261", "DTS/STQ-332 (TS 104 650)", ""},
		{"WI code with hyphen variant matches", one, "DTS-STQ-332", noLookup, "78261", "DTS/STQ-332 (TS 104 650)", ""},
		{"WI code case-insensitive", one, "dts/stq-332", noLookup, "78261", "DTS/STQ-332 (TS 104 650)", ""},
		{"parent standard alone matches", one, "TS 104 650", noLookup, "78261", "DTS/STQ-332 (TS 104 650)", ""},
		{"parent standard case-insensitive", one, "ts 104 650", noLookup, "78261", "DTS/STQ-332 (TS 104 650)", ""},
		// No prefix matching.
		{"parent standard prefix (TS 104) does NOT match", one, "TS 104", noLookup, "", "", "not found"},
		{"parent standard prefix (TS 104 6) does NOT match", one, "TS 104 6", noLookup, "", "", "not found"},
		{"WI code prefix (DTS/) does NOT match", one, "DTS/", noLookup, "", "", "not found"},
		{"WI code prefix (DTS/STQ) does NOT match", one, "DTS/STQ", noLookup, "", "", "not found"},
		{"parent standard middle substring (104 650) does NOT match", one, "104 650", noLookup, "", "", "not found"},
		// Full text.
		{"full text matches (with parens)", one, "DTS/STQ-332 (TS 104 650)", noLookup, "78261", "DTS/STQ-332 (TS 104 650)", ""},
		{"full text case-insensitive", one, "dts/stq-332 (ts 104 650)", noLookup, "78261", "DTS/STQ-332 (TS 104 650)", ""},
		// No-parens option.
		{"bare text matches when no parens", bare, "DTS/STQ-100", noLookup, "100", "DTS/STQ-100", ""},
		{"bare text prefix does NOT match (must equal complete form)", bare, "DTS", noLookup, "", "", "not found"},
		// Ambiguity.
		{"ambiguous parent standard fails with candidates listed", ambiguousStandard, "TS 104 650", noLookup, "", "", "matches 2 options"},
		// Not found in options (no lookup involved).
		{"numeric id not in list passes through (portal validates on save)", others, "99999", noLookup, "99999", "99999", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			form := &ASPXForm{Selects: map[string][]FormOption{
				"hidddlWIReference": tc.options,
			}}
			gotID, gotTxt, err := resolveWorkItem(form, tc.input, tc.lookup)
			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("resolveWorkItem(%q): expected error containing %q, got nil (id %q, text %q)", tc.input, tc.wantErr, gotID, gotTxt)
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("resolveWorkItem(%q): error %q does not contain %q", tc.input, err.Error(), tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveWorkItem(%q): unexpected error %v", tc.input, err)
			}
			if gotID != tc.wantID {
				t.Errorf("resolveWorkItem(%q) id = %q, want %q", tc.input, gotID, tc.wantID)
			}
			if gotTxt != tc.wantTxt {
				t.Errorf("resolveWorkItem(%q) text = %q, want %q", tc.input, gotTxt, tc.wantTxt)
			}
		})
	}
}

func TestNormaliseIDLabel(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		// Contact labels.
		{"", ""},
		{"   ", ""},
		{"Jan Sample - Example Systems GmbH", "jansampleexamplesystemsgmbh"},
		{"Jan Sample-Example Systems GmbH", "jansampleexamplesystemsgmbh"},
		{"  Jan   Sample  -  Example  Systems  GmbH  ", "jansampleexamplesystemsgmbh"},
		{"JAN SAMPLE - EXAMPLE SYSTEMS GMBH", "jansampleexamplesystemsgmbh"},
		// WI codes / parent standards.
		{"DTS/STQ-332 (TS 104 650)", "dtsstq332(ts104650)"},
		{"  DTS/STQ-332  (TS  104  650)  ", "dtsstq332(ts104650)"},
		{"DTS-STQ-332", "dtsstq332"},
		{"DTS STQ 332", "dtsstq332"},
		{"TS 104 650", "ts104650"},
		// Plain numerics (already digits).
		{"78261", "78261"},
		// Dots and parens preserved.
		{"Acme Inc.", "acmeinc."},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			if got := normaliseIDLabel(tc.in); got != tc.want {
				t.Errorf("normaliseLabel(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
