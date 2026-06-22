package portal

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Committee represents an ETSI technical committee or sub-group.
type Committee struct {
	TBID    int      `json:"tbid"`
	Name    string   `json:"name"`
	Desc    string   `json:"desc,omitempty"`
	Parent  int      `json:"parent_tbid,omitempty"` // 0 for top-level committees
	Aliases []string `json:"aliases,omitempty"`     // additional short codes
}

// BaseURL is the ETSI portal root URL.
const BaseURL = "https://portal.etsi.org"

// KnownCommittees is the registry of ETSI technical committees.
// Keyed by TBID. Sub-committees have Parent set to their parent's TBID.
//
// Source: https://portal.etsi.org/TBSiteMap.aspx and portal scraping.
var KnownCommittees = map[int]Committee{
	// STQ
	275: {TBID: 275, Name: "STQ", Desc: "Speech and multimedia Transmission Quality"},
	634: {TBID: 634, Name: "STQMOBILE", Desc: "STQ Mobile", Parent: 275, Aliases: []string{"STQM"}},

	// ERM
	276: {TBID: 276, Name: "ERM", Desc: "EMC and Radio spectrum Matters"},

	// AT
	277: {TBID: 277, Name: "AT", Desc: "Access and Terminals"},
}

// CommitteeName returns the short name for a TBID, or "TB{tbid}" if unknown.
func CommitteeName(tbid int) string {
	if c, ok := KnownCommittees[tbid]; ok {
		return c.Name
	}
	return fmt.Sprintf("TB%d", tbid)
}

// AllCommittees returns all known committees sorted by TBID.
func AllCommittees() []Committee {
	result := make([]Committee, 0, len(KnownCommittees))
	for _, c := range KnownCommittees {
		result = append(result, c)
	}
	sort.Slice(result, func(i, j int) bool {
		// Sort by parent first (top-level committees first), then by TBID.
		if result[i].Parent != result[j].Parent {
			return result[i].Parent == 0
		}
		return result[i].TBID < result[j].TBID
	})
	return result
}

// SubCommittees returns the sub-committees of a given parent TBID.
func SubCommittees(parentTBID int) []Committee {
	var result []Committee
	for _, c := range KnownCommittees {
		if c.Parent == parentTBID {
			result = append(result, c)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].TBID < result[j].TBID })
	return result
}

// ParentCommittee returns the parent committee of the given TBID,
// or nil if the committee is top-level or unknown.
func ParentCommittee(tbid int) *Committee {
	c, ok := KnownCommittees[tbid]
	if !ok || c.Parent == 0 {
		return nil
	}
	parent, ok := KnownCommittees[c.Parent]
	if !ok {
		return nil
	}
	return &parent
}

// ResolveTCsWithChildren resolves a comma-separated TC list and optionally
// expands each parent to include all its sub-committees.
// Duplicate TBIDs are removed.
func ResolveTCsWithChildren(spec string, recursive bool) ([]int, error) {
	tbids, err := ResolveTCs(spec)
	if err != nil {
		return nil, err
	}
	if !recursive {
		return tbids, nil
	}

	expanded := make([]int, 0)
	seen := make(map[int]bool)
	add := func(tbid int) {
		if !seen[tbid] {
			seen[tbid] = true
			expanded = append(expanded, tbid)
		}
	}
	for _, tbid := range tbids {
		add(tbid)
		for _, sub := range SubCommittees(tbid) {
			add(sub.TBID)
		}
	}
	return expanded, nil
}

// LookupCommitteeByName resolves a committee name or alias (case-insensitive)
// to its TBID. Returns 0 if not found.
//
// The lookup tries the Name field and any Aliases, with normalised matching:
// "STQMOBILE", "STQ MOBILE", "STQ-Mobile", "stqm" all resolve to the same entry.
func LookupCommitteeByName(name string) int {
	normalised := normaliseName(name)
	for tbid, c := range KnownCommittees {
		if normaliseName(c.Name) == normalised {
			return tbid
		}
		for _, alias := range c.Aliases {
			if normaliseName(alias) == normalised {
				return tbid
			}
		}
	}
	return 0
}

// normaliseName strips spaces, dashes, underscores and lowercases.
func normaliseName(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "-", "")
	s = strings.ReplaceAll(s, "_", "")
	return s
}

// ResolveTC resolves a single TC specifier to a TBID.
// Accepts:
//   - Numeric TBID: "275"
//   - Short code (case-insensitive, space/dash-insensitive): "STQ", "stq", "STQ-Mobile"
//
// Returns an error if the specifier cannot be resolved.
func ResolveTC(spec string) (int, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return 0, fmt.Errorf("empty TC specifier")
	}

	// Try numeric first.
	if n, err := strconv.Atoi(spec); err == nil {
		if n > 0 {
			return n, nil
		}
		return 0, fmt.Errorf("invalid TBID: %d", n)
	}

	// Try committee short code (case-insensitive, normalised).
	if tbid := LookupCommitteeByName(spec); tbid > 0 {
		return tbid, nil
	}

	return 0, fmt.Errorf("unknown TC %q (use a numeric TBID or a known short code; run 'tc list' for options)", spec)
}

// ResolveTCs resolves a comma-separated list of TC specifiers to TBIDs.
// Each element may be a numeric TBID or a short code (case-insensitive).
// Duplicate TBIDs are removed.
//
// When a parent committee is specified, its sub-committees are NOT automatically
// included — the caller must explicitly list them (e.g. "STQ,STQMOBILE").
// However, "STQ" and "stqmobile" can be specified independently.
//
// Examples:
//
//	"275"         → [275]
//	"STQ"         → [275]
//	"stq"         → [275]
//	"STQMOBILE"   → [634]
//	"stq mobile"  → [634]
//	"275,634"     → [275, 634]
//	"STQ,STQMOBILE" → [275, 634]
func ResolveTCs(spec string) ([]int, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, fmt.Errorf("empty TC specifier")
	}

	parts := strings.Split(spec, ",")
	var tbids []int
	seen := make(map[int]bool)

	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		tbid, err := ResolveTC(part)
		if err != nil {
			return nil, err
		}
		if !seen[tbid] {
			seen[tbid] = true
			tbids = append(tbids, tbid)
		}
	}

	if len(tbids) == 0 {
		return nil, fmt.Errorf("no valid TCs in %q", spec)
	}
	return tbids, nil
}
