package portal

import (
	"fmt"
	"strings"
	"unicode"
)

// This file implements the portal's own naming rules, verified against live data
// (2026-10-13):
//
//   - Titles: the ASPX handler silently DROPS characters outside printable ASCII
//     (a title posted with percent-encoded "(tm)"/"(R)" comes back without them),
//     and stores whitespace as typed. Sending a title the portal will alter means
//     the document does not say what the caller asked for, so the tool applies the
//     portal's rule itself and reports what it changed.
//   - Published file names (`<UID>_<slug>.<ext>`): the slug is derived from the
//     TITLE. Verified by comparing the portal's own published names against their
//     titles (see tdoc_slug_portal_test.go): take the first SlugMaxLen characters
//     of the *raw* title, then map every character — ASCII letters and digits and
//     the hyphen are kept, everything else (spaces, dots, slashes, parentheses,
//     quotes, ampersands, (tm), non-ASCII) becomes an underscore. Nothing is
//     collapsed, trimmed or dropped, and the extension comes from the uploaded
//     file, not from the title.
//
// Note when comparing titles: the portal's *listing* collapses whitespace, while
// the form field (hidTitle) keeps it. Slug comparisons must use hidTitle.

// SlugMaxLen is how much of a title the portal keeps when building a published
// file name. Longer titles are cut mid-word.
const SlugMaxLen = 60

// TitleChange describes one adjustment SanitiseTitle made, so callers can tell
// the user instead of silently altering a document title.
type TitleChange struct {
	Kind   string // "removed" or "whitespace"
	Detail string
}

// SanitiseTitle applies the portal's title rule: printable ASCII only, with runs
// of whitespace collapsed to single spaces. It returns the title to submit plus
// the changes it made (empty when the input was already acceptable).
func SanitiseTitle(title string) (string, []TitleChange) {
	var b strings.Builder
	b.Grow(len(title))
	var removed []rune
	lastSpace := false
	for _, r := range title {
		switch {
		case r == '\t' || r == '\n' || r == '\r' || r == ' ' || r == '\u00a0':
			if !lastSpace && b.Len() > 0 {
				b.WriteRune(' ')
				lastSpace = true
			}
		case r > 126 || r < 32:
			removed = append(removed, r)
		default:
			b.WriteRune(r)
			lastSpace = false
		}
	}
	out := strings.TrimSpace(b.String())

	var changes []TitleChange
	if len(removed) > 0 {
		changes = append(changes, TitleChange{
			Kind:   "removed",
			Detail: "characters the portal cannot store: " + quoteRunes(removed),
		})
	}
	if out != strings.Join(strings.Fields(title), " ") || out != title {
		changes = append(changes, TitleChange{Kind: "whitespace", Detail: "whitespace collapsed"})
	}
	return out, changes
}

// quoteRunes renders removed runes readably (with code points) for a notice.
func quoteRunes(rs []rune) string {
	seen := map[rune]bool{}
	var parts []string
	for _, r := range rs {
		if seen[r] {
			continue
		}
		seen[r] = true
		parts = append(parts, fmt.Sprintf("%c (U+%04X)", r, r))
	}
	return strings.Join(parts, ", ")
}

// SlugifyFileName reproduces the portal's published-name slug for a title: the
// first SlugMaxLen characters, with letters/digits/hyphens kept and every other
// character turned into an underscore. Callers that append an extension do so
// themselves — the portal takes it from the uploaded file.
func SlugifyFileName(title string) string {
	if len(title) > SlugMaxLen {
		title = title[:SlugMaxLen]
	}
	var b strings.Builder
	b.Grow(len(title))
	for _, r := range title {
		switch {
		case r == '-':
			b.WriteRune(r)
		case r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	return b.String()
}

// sanitiseTitleOrKeep applies the portal's title rule and falls back to the raw
// input when sanitising would leave nothing (the caller already validated it).
func sanitiseTitleOrKeep(title string) string {
	if clean, _ := SanitiseTitle(title); clean != "" {
		return clean
	}
	return title
}
