package portal

import (
	"fmt"
	"strconv"
	"strings"
)

// Committee represents an ETSI technical committee or working group.
type Committee struct {
	TBID int    `json:"tbid"`
	Name string `json:"name"`
	Desc string `json:"desc,omitempty"`
}

// KnownCommittees is the registry of ETSI technical committees.
// Keyed by TBID. Extend as new committees are discovered.
//
// Source: https://portal.etsi.org/TBSiteMap.aspx and portal scraping.
var KnownCommittees = map[int]Committee{
	275: {TBID: 275, Name: "STQ", Desc: "Speech and multimedia Transmission Quality"},
	276: {TBID: 276, Name: "ERM", Desc: "EMC and Radio spectrum Matters"},
	277: {TBID: 277, Name: "AT", Desc: "Access and Terminals"},
	// Working groups and sub-groups are resolved dynamically;
	// only top-level committees are listed here.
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
	var result []Committee
	for _, c := range KnownCommittees {
		result = append(result, c)
	}
	// Simple sort by TBID
	for i := 0; i < len(result); i++ {
		for j := i + 1; j < len(result); j++ {
			if result[i].TBID > result[j].TBID {
				result[i], result[j] = result[j], result[i]
			}
		}
	}
	return result
}

// LookupCommitteeByName resolves a committee name (case-insensitive)
// to its TBID. Returns 0 if not found.
func LookupCommitteeByName(name string) int {
	upper := strings.ToUpper(strings.TrimSpace(name))
	for tbid, c := range KnownCommittees {
		if strings.ToUpper(c.Name) == upper {
			return tbid
		}
	}
	return 0
}

// ResolveTC resolves a single TC specifier to a TBID.
// Accepts:
//   - Numeric TBID: "275"
//   - Short code (case-insensitive): "STQ", "stq", "Stq"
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

	// Try committee short code (case-insensitive).
	if tbid := LookupCommitteeByName(spec); tbid > 0 {
		return tbid, nil
	}

	return 0, fmt.Errorf("unknown TC %q (use a numeric TBID or a known short code; run 'tc list' for options)", spec)
}

// ResolveTCs resolves a comma-separated list of TC specifiers to TBIDs.
// Each element may be a numeric TBID or a short code (case-insensitive).
// Duplicate TBIDs are removed.
//
// Examples:
//
//	"275"         → [275]
//	"STQ"         → [275]
//	"stq"         → [275]
//	"275,276"     → [275, 276]
//	"STQ,276"     → [275, 276]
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
