// Package portal — TDoc contact and work-item resolvers.
//
// The portal's ContributionCreation form is dropdown-driven: the contact and
// work-item fields carry a <select name="hidddlMainContact"> and
// <select name="hidddlWIReference"> respectively. The portal stores the
// chosen option's VALUE (a numeric WKI id; a "Name - Organisation" string
// for contacts) and renders the option's TEXT alongside it. Submitting a
// value that the form doesn't list is silently mis-attributed: a bare
// "Jan Sample" goes to a contact the portal doesn't know about and the
// contribution ends up routed to no real person.
//
// These resolvers close that hole by matching the user-supplied identifier
// against the form's options, and refusing to submit on a non-match or an
// ambiguous match. The match is by **exact canonical forms** -- no
// leading-prefix substring on any sub-form (a prefix like "Jan" would
// match every Jan* contact, and "TS 104" would match every standard 104
// in a multi-option form; the reporter's principle: a wrong attribution
// is worse than an error). The accepted canonical forms are:
//
//   - contact: the full option VALUE (e.g. "Jan Sample - Example Systems
//     GmbH") or the name part of the option TEXT (the text before " - ",
//     trimmed -- e.g. "Jan Sample").
//   - work item: the option VALUE when normalised to digits only
//     ("78261"); the full option TEXT ("DTS/STQ-332 (TS 104 650)"); the
//     WI code (text up to the canonical " (", e.g. "DTS/STQ-332"); or
//     the parent standard (text inside "()", e.g. "TS 104 650").
//
// Both sides are normalised before comparison: lowercase, then strip
// every rune in { whitespace, '-', '/' }. Everything else is preserved
// (dots, parens, digits, letters). So the user can type any
// hyphen/slash/space variation -- "dts stq 332", "DTS-STQ-332",
// "TS 104 650", "Jan Sample - Example Systems GmbH" -- and all reach
// the same canonical form as the option text. The name part of a
// contact label is extracted *before* normalisation, so the " - "
// boundary is preserved (no risk of "Jan - Surname" collapsing oddly).
//
// The matching operates on the already-fetched form's options (no extra
// server roundtrip), in line with the TDoc-mutation "no GetPermissions"
// load-bearing test contract.
package portal

import (
	"fmt"
	"strconv"
	"strings"
)

// contactSeparator is the literal " - " between name and organisation in
// the contact option text (e.g. "Jan Sample - Example Systems GmbH"). The
// portal renders with a single space each side of the hyphen.
const contactSeparator = " - "

// wiParenSeparator is the canonical " (" between a WI code and its
// parent standard in the work-item option text (e.g.
// "DTS/STQ-332 (TS 104 650)").
const wiParenSeparator = " ("

// normaliseIDLabel applies the owner-approved canonicalisation for
// contact and work-item identifiers: lowercase the whole string, then
// strip every rune in { whitespace, '-', '/' }. Everything else (dots,
// parens, digits, letters) is preserved. So "DTS-STQ-332", "dts/stq
// 332", "DTS STQ-332" all become "dtsstq332"; "Jan Sample - HEAD
// acoustics GmbH" and "jan sample-example systems gmbh" both become
// "jansampleexamplesystemsgmbh". Comparison is by == on the normalised
// form (case has already been lowered).
//
// Distinct from workitem_details.go's normaliseIDLabel, which is a
// different concern (cell-text matching with "|" as a space).
func normaliseIDLabel(s string) string {
	s = strings.ToLower(s)
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch r {
		case ' ', '\t', '\n', '\r', '-', '/':
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// isAllDigits reports whether s is a non-empty run of decimal digits (a
// portal numeric WKI id). Display codes like "DTS/STQ-332" need
// resolution against the option TEXT.
func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// contactNamePart returns the name part of a contact option text (the
// text before " - ", trimmed). The separator is the canonical
// " - " (with a single space each side of the hyphen); when the form
// carries a non-canonical label without that separator the whole text
// is the name. Extraction runs *before* normalisation so the " - "
// boundary is preserved (the normaliser would otherwise strip the
// hyphen and collapse "Jan - Surname" into the same string as
// "Jan Surname").
func contactNamePart(text string) string {
	if idx := strings.Index(text, contactSeparator); idx >= 0 {
		return strings.TrimSpace(text[:idx])
	}
	return text
}

// extractParentStandard returns the parent standard token of a work-item
// option text (the substring between the first " (" and the first ")").
// Returns "" when the text has no " (" -- in that case the WI code /
// parent standard split doesn't apply and the full text is the single
// canonical form.
func extractParentStandard(text string) string {
	idx := strings.Index(text, wiParenSeparator)
	if idx < 0 {
		return ""
	}
	inside := text[idx+len(wiParenSeparator):]
	if endIdx := strings.Index(inside, ")"); endIdx >= 0 {
		inside = inside[:endIdx]
	}
	return strings.TrimSpace(inside)
}

// extractWICode returns the WI code (text up to the canonical " (") of a
// work-item option text. Returns "" when the text has no " (".
func extractWICode(text string) string {
	idx := strings.Index(text, wiParenSeparator)
	if idx < 0 {
		return ""
	}
	return strings.TrimSpace(text[:idx])
}

// resolveContact matches input against the form's hidddlMainContact
// options and returns the option VALUE to send. Returns ("", nil) when
// input is empty so the caller can keep the form's default. Matching
// is by exact canonical forms (full VALUE; or the name part of the
// option TEXT -- the text before " - ", trimmed). The name part is
// extracted before normalisation so the " - " boundary is preserved.
// Both sides are normalised via normaliseIDLabel (lowercase, strip
// whitespace, '-', '/').
//
// Zero or ambiguous matches return an error with the available option
// VALUES listed (the reporter's principle: a wrong attribution is worse
// than an error). The form carrying no contact options triggers a
// deliberate permissive fallback -- a fresh creation form may carry no
// contacts until the committee scope is set, and refusing the submit
// would block a legitimate create. In that case the input is passed
// verbatim.
func resolveContact(form *ASPXForm, input string) (string, error) {
	if input == "" {
		return "", nil
	}
	normalisedInput := normaliseIDLabel(input)
	options := form.Selects["hidddlMainContact"]
	if len(options) == 0 {
		// No contact options on the form (the create form's RadComboBox loads them
		// via a web-service on typing, so the source form is empty). A bare name
		// cannot be resolved here, and passing it verbatim silently mis-attributes the
		// contribution (reporter hit this 2026-10-13: "--contact \"Jan Sample\"" was
		// accepted by the create flow and stored as the raw first name; the portal
		// wants the canonical "Name - Organisation" string). A full label with the
		// " - " separator is a verbatim pass-through, by design.
		if strings.Contains(input, " - ") {
			return input, nil
		}
		return "", fmt.Errorf("main contact %q is a bare name and the form offers no contact list to resolve it against; pass the full label as it appears on the contribution page, e.g. \"Jan Sample - Example Systems GmbH\"", input)
	}
	var matches []FormOption
	for _, opt := range options {
		// Path 1: exact match against the full option VALUE (the
		// canonical "Name - Organisation" string).
		if normaliseIDLabel(opt.Value) == normalisedInput {
			matches = append(matches, opt)
			continue
		}
		// Path 2: exact match against the name part of TEXT (text
		// before " - ", trimmed -- preserves the " - " boundary by
		// extracting before normalisation).
		namePart := contactNamePart(opt.Text)
		if namePart != "" && normaliseIDLabel(namePart) == normalisedInput {
			matches = append(matches, opt)
		}
	}
	switch len(matches) {
	case 0:
		return "", fmt.Errorf("main contact %q not found in form options; first few: %s",
			input, summariseContactOptions(options))
	case 1:
		return matches[0].Value, nil
	default:
		return "", fmt.Errorf("main contact %q matches %d options; specify the full label or disambiguate by name: %s",
			input, len(matches), summariseContactOptions(matches))
	}
}

// resolveWorkItem matches input against the form's hidddlWIReference
// options and returns the option VALUE (WKI id) and TEXT to send.
// Returns ("", "", nil) when input is empty so the caller can keep the
// form's default. Matching is by exact canonical forms -- no
// leading-prefix substring on any sub-form. The accepted canonical
// forms (in this order):
//
//   - the option VALUE (e.g. "78261"), normalised to digits only;
//   - the WI code (text up to the canonical " (", e.g. "DTS/STQ-332"),
//     when the option has a " (" separator;
//   - the parent standard (text inside "()", e.g. "TS 104 650"),
//     when the option has a " (" separator;
//   - the full option TEXT (e.g. "DTS/STQ-332 (TS 104 650)").
//
// Both sides are normalised via normaliseIDLabel (lowercase, strip
// whitespace, '-', '/'). Zero or ambiguous matches return an error
// with the candidates listed as "WKI <id>: <code> (<standard>)" so
// the next invocation can be precise. The form carrying no work-item
// options fails loudly (no fallback; the user is explicitly binding a
// WKI, and silently passing an unbound WKI is the failure mode this
// resolver exists to prevent).
func resolveWorkItem(form *ASPXForm, input string, lookupWI func(code string) (id string, ok bool)) (value, text string, err error) {
	if input == "" {
		return "", "", nil
	}
	// The create form's WKI control is a RadComboBox, so `form.Selects["hidddlWIReference"]`
	// is empty at GET time — the real options load via a web-service. The portal
	// accepts `hidddlWIReference=<id>` directly on save (same hidden-field pattern as
	// committee/source/title), so a numeric id is passed through, and a code is
	// resolved locally against the committee's WI list.
	if isAllDigits(input) {
		return input, input, nil
	}
	// A code can be given with or without the parent standard ("DTS/STQ-332" or
	// "TS 104 650"); the lookup receives the code-shaped form only (it strips the
	// parent-standard suffix from the committee's stored codes before comparing).
	// The input may be a bare code ("DTS/STQ-332") or a full option text
	// ("DTS/STQ-332 (TS 104 650)"). The committee data stores full option text;
	// the lookup compares the code-shaped form of both, so we pass either the
	// input as-is (if it's already a bare code) or the code extracted from it.
	wiCode := extractWICode(input)
	lookupKey := input
	if wiCode != "" {
		lookupKey = wiCode
	}
	if lookupWI != nil {
		if id, ok := lookupWI(lookupKey); ok {
			return id, input, nil
		}
		// Fall through: the form's options are the last resort; if the
		// committee has no such WI we error with a list of what it DOES have.
		if options := form.Selects["hidddlWIReference"]; len(options) == 0 {
			return "", "", fmt.Errorf("work item %q not found in the committee's work items", input)
		}
	}
	normalisedInput := normaliseIDLabel(input)
	var matches []FormOption
	for _, opt := range form.Selects["hidddlWIReference"] {
		// Path 1: exact match against the option VALUE (normalised
		// to digits only; only ever matches numeric input).
		if normaliseIDLabel(opt.Value) == normalisedInput {
			matches = append(matches, opt)
			continue
		}
		// Path 2: exact match against the WI code (text up to " (").
		if wiCode := extractWICode(opt.Text); wiCode != "" &&
			normaliseIDLabel(wiCode) == normalisedInput {
			matches = append(matches, opt)
			continue
		}
		// Path 3: exact match against the parent standard (text
		// inside "()").
		if standard := extractParentStandard(opt.Text); standard != "" &&
			normaliseIDLabel(standard) == normalisedInput {
			matches = append(matches, opt)
			continue
		}
		// Path 4: exact match against the full option TEXT.
		if normaliseIDLabel(opt.Text) == normalisedInput {
			matches = append(matches, opt)
		}
	}
	switch len(matches) {
	case 0:
		return "", "", fmt.Errorf("work item %q not found in form options; available: %s",
			input, summariseWorkItemOptions(form.Selects["hidddlWIReference"]))
	case 1:
		return matches[0].Value, matches[0].Text, nil
	default:
		return "", "", fmt.Errorf("work item %q matches %d options; specify the code (e.g. %q) or the id: %s",
			input, len(matches), matches[0].Text, summariseWorkItemOptions(matches))
	}
}

// summariseContactOptions formats up to the first five options for an
// error message. The full VALUE (the canonical "Name - Organisation"
// string) is what the user would need to retype, so we quote each.
func summariseContactOptions(opts []FormOption) string {
	if max := 5; len(opts) > max {
		opts = opts[:max]
	}
	parts := make([]string, 0, len(opts))
	for _, opt := range opts {
		parts = append(parts, strconv.Quote(opt.Value))
	}
	return strings.Join(parts, ", ")
}

// summariseWorkItemOptions formats each option as
// "WKI <id>: <code> (<standard>)" so the next invocation can be
// precise -- either the WKI id (exact VALUE) or one of the four
// canonical forms (full text, WI code, parent standard).
func summariseWorkItemOptions(opts []FormOption) string {
	parts := make([]string, 0, len(opts))
	for _, opt := range opts {
		parts = append(parts, fmt.Sprintf("WKI %s: %s", opt.Value, opt.Text))
	}
	return strings.Join(parts, ", ")
}
