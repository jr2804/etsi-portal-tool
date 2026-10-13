package portal

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode"
)

// This file implements the portal's own naming rules, verified against the live
// forms (2026-10-13):
//
//   - Titles: the ASPX handler silently DROPS characters outside printable
//     ASCII (a title posted with percent-encoded "(tm)"/"(R)" comes back without
//     them), and stores whitespace as typed. Sending a title the portal will
//     alter means the document does not say what the caller asked for, so the
//     tool applies the portal's rule itself and reports what it changed.
//   - Filenames: the contribution upload form's `hidFileName` field is the
//     trailing half of the published file name (`<UID>_<filename>`; the manual
//     flow fills it from the uploaded file). The portal's convention there is a
//     slug: spaces become underscores, special characters are dropped, case is
//     preserved.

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

// SlugifyFileName turns a title or file name into the portal's filename slug:
// letters and digits are kept with their case, whitespace becomes a single
// underscore, every other character is dropped, and runs of underscores collapse.
// A file extension is preserved.
func SlugifyFileName(s string) string {
	dir, ext := splitExt(s)
	_ = dir
	var b strings.Builder
	b.Grow(len(s))
	lastUnderscore := false
	for _, r := range s[:len(s)-len(ext)] {
		switch {
		case unicode.IsLetter(r) && r < 128, unicode.IsDigit(r) && r < 128:
			b.WriteRune(r)
			lastUnderscore = false
		case r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '_' || r == '-' || r == '.' ||
			r == '/' || r == '\\' || r == ':' || r == '|':
			// Separator-ish characters become a single underscore; a path separator
			// must not survive into a file name.
			if !lastUnderscore && b.Len() > 0 {
				b.WriteByte('_')
				lastUnderscore = true
			}
		default:
			// dropped: parentheses, commas, (tm), (R), slashes, everything else
		}
	}
	return strings.Trim(b.String(), "_") + ext
}

// sanitiseTitleOrKeep applies the portal's title rule and falls back to the raw
// input when sanitising would leave nothing (the caller already validated it).
func sanitiseTitleOrKeep(title string) string {
	if clean, _ := SanitiseTitle(title); clean != "" {
		return clean
	}
	return title
}

// splitExt returns a trailing file extension and the stem it belongs to. A dot is
// only treated as an extension separator when what follows looks like one (ASCII
// letters/digits, at most five of them) — otherwise a title such as
// "DTS/STQ-326 v0.3.1 (TS 104 234)" would lose everything after "v0.3".
func splitExt(s string) (string, string) {
	ext := filepath.Ext(s)
	if ext == "" {
		return s, ""
	}
	body := ext[1:]
	if body == "" || len(body) > 5 {
		return s, ""
	}
	for _, r := range body {
		if r > 127 || !(unicode.IsLetter(r) || unicode.IsDigit(r)) {
			return s, ""
		}
	}
	return s[:len(s)-len(ext)], ext
}
