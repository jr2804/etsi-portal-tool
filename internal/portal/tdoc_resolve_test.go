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
	single := mkContactOptions("Jan Reimes - HEAD acoustics GmbH")
	ambiguous := mkContactOptions(
		"Jan Reimes - HEAD acoustics GmbH",
		"Jan Reimes - Another Corp",
	)
	others := mkContactOptions(
		"Maximilian Kentgens - HEAD acoustics GmbH",
		"Valeriya Tarasova - HEAD acoustics GmbH",
		"Andre Schevciw - HEAD acoustics GmbH",
	)
	exactName := mkContactOptions(
		"Jan Reimes - HEAD acoustics GmbH",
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
		{"empty options + bare name: rejected (reporter's silent-mis-attribute bug 2026-10-13)", nil, "Jan Reimes", "", "is a bare name and the form offers no contact list"},
		{"empty options + full label: verbatim pass-through", nil, "Jan Reimes - HEAD acoustics GmbH", "Jan Reimes - HEAD acoustics GmbH", ""},
		{"empty options + hyphen variant (no spaces) is a bare name: rejected", nil, "Jan Reimes-HEAD acoustics GmbH", "", "bare name"},

		{"exact value match (full label)", single, "Jan Reimes - HEAD acoustics GmbH", "Jan Reimes - HEAD acoustics GmbH", ""},
		{"exact value match, hyphen variant normalises", single, "Jan Reimes-HEAD acoustics GmbH", "Jan Reimes - HEAD acoustics GmbH", ""},
		{"exact value match, extra spaces normalise", single, "  Jan  Reimes  -  HEAD acoustics  GmbH  ", "Jan Reimes - HEAD acoustics GmbH", ""},
		{"exact value match, lowercase (case-insensitive after normalise)", single, "jan reimes - head acoustics gmbh", "Jan Reimes - HEAD acoustics GmbH", ""},

		{"name part exact match (bare name)", single, "Jan Reimes", "Jan Reimes - HEAD acoustics GmbH", ""},
		{"name part case-insensitive exact match (uppercase input)", single, "JAN REIMES", "Jan Reimes - HEAD acoustics GmbH", ""},
		{"name part with extra whitespace exact match", single, "  Jan  Reimes  ", "Jan Reimes - HEAD acoustics GmbH", ""},

		// The new contract: must equal a complete canonical form. A bare
		// "Maximilian" is a prefix of "Maximilian Kentgens" but does
		// not equal the name part after normalisation -- the resolver
		// must refuse.
		{"name prefix (Maximilian) does NOT match Maximilian Kentgens",
			mkContactOptions("Maximilian Kentgens - HEAD acoustics GmbH"),
			"Maximilian", "", "not found in form options"},
		{"name prefix (Jan Reime) does NOT match Jan Reimes",
			single, "Jan Reime", "", "not found in form options"},
		{"bare first name (Jan) does NOT match (not found; no prefix matching)",
			mkContactOptions(
				"Jan Reimes - HEAD acoustics GmbH",
				"Jan Example - Other Corp",
			), "Jan", "", "not found in form options"},

		{"ambiguous name part (two contacts with same name at different orgs) fails with options listed",
			ambiguous, "Jan Reimes", "", "matches 2 options"},

		{"bare name that does not exist fails with first few options", others, "Nobody", "", "not found in form options"},

		{"full label among others resolves", exactName, "Jan Reimes - HEAD acoustics GmbH", "Jan Reimes - HEAD acoustics GmbH", ""},
		{"name part among others resolves", exactName, "Jan Reimes", "Jan Reimes - HEAD acoustics GmbH", ""},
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

func TestResolveWorkItem(t *testing.T) {
	one := []FormOption{
		{Value: "78261", Text: "DTS/STQ-332 (TS 104 650)"},
	}
	// Two options with the same parent standard -- resolves "TS 104 650" to
	// both, so the user would have to disambiguate.
	ambiguousStandard := []FormOption{
		{Value: "78261", Text: "DTS/STQ-332 (TS 104 650)"},
		{Value: "99999", Text: "DTS/STQ-999 (TS 104 650)"},
	}
	others := []FormOption{
		{Value: "1", Text: "DTS/STQ-001 (TS 100 001)"},
		{Value: "2", Text: "DTS/STQ-002 (TS 100 002)"},
		{Value: "3", Text: "DTS/STQ-003 (TS 100 003)"},
	}
	// Options without the " (" separator -- whole text is the single
	// canonical form.
	bare := []FormOption{
		{Value: "100", Text: "DTS/STQ-100"},
	}

	tests := []struct {
		name    string
		options []FormOption
		input   string
		wantID  string
		wantTxt string
		wantErr string
	}{
		{"empty input short-circuits", one, "", "", "", ""},

		// Path 1: VALUE (numeric, normalised to digits only).
		{"numeric id matches value exactly", one, "78261", "78261", "DTS/STQ-332 (TS 104 650)", ""},

		// Path 2: WI code alone (text up to " (").
		{"WI code alone matches the option's WI code", one, "DTS/STQ-332", "78261", "DTS/STQ-332 (TS 104 650)", ""},
		{"WI code with hyphen variant matches (per the owner-approved normaliser)", one, "DTS-STQ-332", "78261", "DTS/STQ-332 (TS 104 650)", ""},
		{"WI code with space variant matches (per the owner-approved normaliser)", one, "DTS STQ 332", "78261", "DTS/STQ-332 (TS 104 650)", ""},
		{"WI code case-insensitive", one, "dts/stq-332", "78261", "DTS/STQ-332 (TS 104 650)", ""},

		// Path 3: Parent standard alone (text inside "()").
		{"parent standard alone matches the option's parent standard", one, "TS 104 650", "78261", "DTS/STQ-332 (TS 104 650)", ""},
		{"parent standard case-insensitive", one, "ts 104 650", "78261", "DTS/STQ-332 (TS 104 650)", ""},

		// Must equal a complete canonical form. No prefix matching.
		{"parent standard prefix (TS 104) does NOT match TS 104 650", one, "TS 104", "", "", "not found in form options"},
		{"parent standard prefix (TS 104 6) does NOT match TS 104 650", one, "TS 104 6", "", "", "not found in form options"},
		{"WI code prefix (DTS/) does NOT match DTS/STQ-332", one, "DTS/", "", "", "not found in form options"},
		{"WI code prefix (DTS/STQ) does NOT match DTS/STQ-332", one, "DTS/STQ", "", "", "not found in form options"},
		{"parent standard middle substring (104 650) does NOT match", one, "104 650", "", "", "not found in form options"},

		// Path 4: full TEXT.
		{"full text matches (with parens)", one, "DTS/STQ-332 (TS 104 650)", "78261", "DTS/STQ-332 (TS 104 650)", ""},
		{"full text case-insensitive", one, "dts/stq-332 (ts 104 650)", "78261", "DTS/STQ-332 (TS 104 650)", ""},

		// No-parens option: whole text is the single canonical form.
		{"bare text matches when no parens", bare, "DTS/STQ-100", "100", "DTS/STQ-100", ""},
		{"bare text prefix does NOT match (must equal complete form)", bare, "DTS", "", "", "not found in form options"},

		// Ambiguity: two options share a parent standard.
		{"ambiguous parent standard fails with candidates listed", ambiguousStandard, "TS 104 650", "", "", "matches 2 options"},

		// Not found.
		{"numeric id not in list fails with options listed", others, "99999", "", "", "work item \"99999\" not found"},
		{"text not in list fails with options listed", others, "DTS/STQ-Nope", "", "", "work item \"DTS/STQ-Nope\" not found"},

		// Empty options fails loudly (no fallback -- the user is binding).
		{"empty options fails loudly (no fallback)", nil, "78261", "", "", "no work-item options"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			form := &ASPXForm{Selects: map[string][]FormOption{
				"hidddlWIReference": tc.options,
			}}
			gotID, gotTxt, err := resolveWorkItem(form, tc.input)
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
		{"Jan Reimes - HEAD acoustics GmbH", "janreimesheadacousticsgmbh"},
		{"Jan Reimes-HEAD acoustics GmbH", "janreimesheadacousticsgmbh"},
		{"  Jan   Reimes  -  HEAD  acoustics  GmbH  ", "janreimesheadacousticsgmbh"},
		{"JAN REIMES - HEAD ACOUSTICS GMBH", "janreimesheadacousticsgmbh"},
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
