package portal

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// CommitteeType classifies an ETSI technical body.
type CommitteeType string

const (
	// TypeTB is a Technical Committee or ISG — the bodies delegates most often work with.
	TypeTB CommitteeType = "tb"
	// TypeGovernance is a governance body (Board, GA, OCG, committees).
	TypeGovernance CommitteeType = "governance"
	// TypeExternal is a partnership project hosted by ETSI (3GPP, oneM2M).
	TypeExternal CommitteeType = "external"
	// TypeOther is any other body type returned by the portal.
	TypeOther CommitteeType = "other"
)

// Committee represents an ETSI technical committee or sub-group.
type Committee struct {
	TBID    int           `json:"tbid"`
	Name    string        `json:"name"`
	Desc    string        `json:"desc,omitempty"`
	Type    CommitteeType `json:"type,omitempty"`
	Parent  int           `json:"parent_tbid,omitempty"` // 0 for top-level committees
	Aliases []string      `json:"aliases,omitempty"`     // additional short codes
	SubTBs  []int         `json:"sub_tbs,omitempty"`     // child TBIDs (self first), from the portal selector
}

// BaseURL is the ETSI portal root URL.
const BaseURL = "https://portal.etsi.org"

// KnownCommittees is the offline registry of ETSI technical bodies, keyed by TBID.
//
// It is a fallback for name→TBID resolution (so `--tc CYBER` works without
// network) and for `tc list`/`tc get` when the portal is unreachable. For the
// current, complete list always prefer FetchCommittees() (live from tb.aspx).
//
// The bulk of this block is GENERATED from the portal TB selector — refresh it
// with: curl -sS "https://portal.etsi.org/tb.aspx?tbid=275" | node scripts/gen_committees.go.js
// A handful of commonly-referenced sub-committees (e.g. STQ Mobile) are kept by hand.
var KnownCommittees = map[int]Committee{
	// BEGIN GENERATED (portal TB selector)
	6:   {TBID: 6, Name: "BOARD", Desc: "Board", Type: TypeGovernance},
	19:  {TBID: 19, Name: "DECT", Desc: "Digital Enhanced Cordless Telecommunications (DECT)", Type: TypeTB},
	28:  {TBID: 28, Name: "EE", Desc: "Environmental Engineering", Type: TypeTB},
	78:  {TBID: 78, Name: "GA", Desc: "General Assembly", Type: TypeGovernance},
	80:  {TBID: 80, Name: "HF", Desc: "Human Factors", Type: TypeTB},
	92:  {TBID: 92, Name: "BROADCAST", Desc: "EBU/CENELEC/ETSI on Broadcasting", Type: TypeTB},
	97:  {TBID: 97, Name: "MTS", Desc: "Methods for Testing & Specification", Type: TypeTB},
	160: {TBID: 160, Name: "SAGE", Desc: "Security Algorithms Group of Experts", Type: TypeTB},
	162: {TBID: 162, Name: "SES", Desc: "Satellite Earth Stations & Systems", Type: TypeTB},
	218: {TBID: 218, Name: "TCCE", Desc: "TETRA and Critical Communications Evolution", Type: TypeTB},
	242: {TBID: 242, Name: "USER", Desc: "User Group", Type: TypeTB},
	275: {TBID: 275, Name: "STQ", Desc: "Speech and multimedia Transmission Quality", Type: TypeTB},
	283: {TBID: 283, Name: "OCG", Desc: "Operational Co-ordination Group", Type: TypeGovernance},
	286: {TBID: 286, Name: "ERM", Desc: "EMC and Radio Spectrum Matters", Type: TypeTB},
	287: {TBID: 287, Name: "BRAN", Desc: "Broadband Radio Access Networks", Type: TypeTB},
	362: {TBID: 362, Name: "SAFETY", Desc: "Safety", Type: TypeTB},
	369: {TBID: 369, Name: "3GPP", Desc: "Third Generation Partnership Project", Type: TypeExternal},
	394: {TBID: 394, Name: "FC", Desc: "Finance Committee", Type: TypeGovernance},
	520: {TBID: 520, Name: "MSG", Desc: "Mobile Standards Group", Type: TypeTB},
	534: {TBID: 534, Name: "SET", Desc: "Secure Element Technologies", Type: TypeTB},
	549: {TBID: 549, Name: "RT", Desc: "Railway telecommunications", Type: TypeTB},
	607: {TBID: 607, Name: "ESI", Desc: "Electronic Signatures and Trust Infrastructures", Type: TypeTB},
	608: {TBID: 608, Name: "LI", Desc: "Lawful Interception", Type: TypeTB},
	658: {TBID: 658, Name: "EMTEL", Desc: "Emergency Communications", Type: TypeTB},
	684: {TBID: 684, Name: "IPR", Desc: "Intellectual Property Rights", Type: TypeGovernance},
	689: {TBID: 689, Name: "ATTM", Desc: "Access, Terminals, Transmission and Multiplexing", Type: TypeTB},
	696: {TBID: 696, Name: "eHEALTH", Desc: "eHEALTH", Type: TypeTB},
	702: {TBID: 702, Name: "ITS", Desc: "Intelligent Transport Systems", Type: TypeTB},
	713: {TBID: 713, Name: "RRS", Desc: "Reconfigurable Radio Systems", Type: TypeTB},
	715: {TBID: 715, Name: "INT", Desc: "Core Network and Interoperability Testing", Type: TypeTB},
	723: {TBID: 723, Name: "QKD", Desc: "Quantum Key Distribution", Type: TypeOther},
	773: {TBID: 773, Name: "OEU", Desc: "Operational energy Efficiency for Users", Type: TypeOther},
	786: {TBID: 786, Name: "CABLE", Desc: "Integrated broadband cable telecommunication networks", Type: TypeTB},
	787: {TBID: 787, Name: "oneM2M", Desc: "oneM2M", Type: TypeExternal},
	789: {TBID: 789, Name: "NFV", Desc: "Network Functions Virtualisation", Type: TypeOther},
	804: {TBID: 804, Name: "SmartBAN", Desc: "Smart Body Area Network", Type: TypeTB},
	824: {TBID: 824, Name: "CYBER", Desc: "Cyber Security", Type: TypeTB},
	826: {TBID: 826, Name: "MEC", Desc: "Multi-access Edge Computing", Type: TypeOther},
	845: {TBID: 845, Name: "OSM", Desc: "Open Source MANO", Type: TypeOther},
	854: {TBID: 854, Name: "CIM", Desc: "cross-cutting Context Information Management", Type: TypeOther},
	857: {TBID: 857, Name: "ENI", Desc: "Experiential Networked Intelligence", Type: TypeOther},
	858: {TBID: 858, Name: "ARF", Desc: "Augmented Reality Framework", Type: TypeOther},
	862: {TBID: 862, Name: "ZSM", Desc: "Zero-touch network and Service Management", Type: TypeOther},
	885: {TBID: 885, Name: "F5G", Desc: "Fifth Generation Fixed Network", Type: TypeOther},
	900: {TBID: 900, Name: "RIS", Desc: "Reconfigurable Intelligent Surfaces", Type: TypeOther},
	901: {TBID: 901, Name: "TSA", Desc: "TETRA security algorithms", Type: TypeTB},
	905: {TBID: 905, Name: "TFS", Desc: "TeraFlowSDN", Type: TypeOther},
	907: {TBID: 907, Name: "E3MAG", Desc: "ETSI 3GPP meeting Hosting Advisory Group", Type: TypeGovernance},
	908: {TBID: 908, Name: "THz", Desc: "TeraHertz technology", Type: TypeOther},
	911: {TBID: 911, Name: "OSL", Desc: "OpenSlice", Type: TypeOther},
	912: {TBID: 912, Name: "ISAC", Desc: "Integrated Sensing And Communications", Type: TypeOther},
	913: {TBID: 913, Name: "SAI", Desc: "Securing Artificial Intelligence TC", Type: TypeTB},
	914: {TBID: 914, Name: "OCF", Desc: "OpenCAPIF", Type: TypeOther},
	920: {TBID: 920, Name: "MAT", Desc: "Multiple Access Techniques", Type: TypeOther},
	922: {TBID: 922, Name: "DATA", Desc: "Data Solutions", Type: TypeTB},
	924: {TBID: 924, Name: "OOP", Desc: "OpenOP", Type: TypeOther},
	927: {TBID: 927, Name: "QT", Desc: "Quantum Technologies", Type: TypeTB},
	943: {TBID: 943, Name: "CCS", Desc: "Critical Communications Systems", Type: TypeTB},
	// END GENERATED

	// Commonly-referenced sub-committees not listed as top-level selector entries.
	634: {TBID: 634, Name: "STQMOBILE", Desc: "STQ Mobile", Parent: 275, Aliases: []string{"STQM"}},
	// CCS working groups only appear in the CCS body page's sub-selector, not in
	// the top-level TB selector that FetchCommittees parses. Without these the
	// live index leaves them as placeholder "TB945"…"TB948" entries, and work
	// items for CCS are queried without its sub-committees.
	945: {TBID: 945, Name: "CCS WG4", Desc: "TETRA systems", Type: TypeTB, Parent: 943},
	946: {TBID: 946, Name: "CCS WG6", Desc: "Security", Type: TypeTB, Parent: 943},
	947: {TBID: 947, Name: "CCS WG10", Desc: "User requirements", Type: TypeTB, Parent: 943},
	948: {TBID: 948, Name: "CCS WG11", Desc: "Architecture and protocols", Type: TypeTB, Parent: 943},
}

// CommitteeName returns the short name for a TBID, or "TB{tbid}" if unknown.
func CommitteeName(tbid int) string {
	if c, ok := KnownCommittees[tbid]; ok {
		return c.Name
	}
	return fmt.Sprintf("TB%d", tbid)
}

// AllCommittees returns all known committees sorted: top-level first (by type
// then TBID), then their children.
func AllCommittees() []Committee {
	result := make([]Committee, 0, len(KnownCommittees))
	for _, c := range KnownCommittees {
		result = append(result, c)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Parent != result[j].Parent {
			return result[i].Parent == 0
		}
		return result[i].TBID < result[j].TBID
	})
	return result
}

// SubCommittees returns the sub-committees of a given parent TBID from the
// offline registry. For the full, current hierarchy use FetchCommittees().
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

// ParentCommittee returns the parent committee of the given TBID, or nil if the
// committee is top-level or unknown.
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
// expands each parent to include all its sub-committees (offline registry).
// Duplicate TBIDs are removed.
//
// Note: for meeting listing the server-side IncludeChildTbs flag is preferred
// (see MeetingService.ListMeetings); this helper remains for client-side needs.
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
// to its TBID using the offline registry. Returns 0 if not found.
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
// Accepts a numeric TBID ("275") or a short code (case/space/dash-insensitive:
// "STQ", "stq", "STQ-Mobile"). Returns an error if it cannot be resolved.
func ResolveTC(spec string) (int, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return 0, fmt.Errorf("empty TC specifier")
	}

	if n, err := strconv.Atoi(spec); err == nil {
		if n > 0 {
			return n, nil
		}
		return 0, fmt.Errorf("invalid TBID: %d", n)
	}

	if tbid := LookupCommitteeByName(spec); tbid > 0 {
		return tbid, nil
	}

	return 0, fmt.Errorf("unknown TC %q (use a numeric TBID or a known short code; run 'tc list' for options)", spec)
}

// ResolveTCs resolves a comma-separated list of TC specifiers to TBIDs,
// removing duplicates. Examples: "275", "STQ", "stq,erm", "275,634".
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

// FetchCommittees downloads the current ETSI technical-body list from the
// portal's TB selector (tb.aspx — a public, unauthenticated page) and parses
// name, description, type and the full parent/child hierarchy (from the SubTB
// query parameter).
//
// This is the authoritative, always-current source; KnownCommittees is only a
// fallback. Returns the bodies sorted: top-level first, then children.
//
// Note: the page is fetched with a plain browser-UA client, not the SURF auth
// client — the auth client triggers a "selected body" rendering that hides the
// active committee from the anchor list.
func (c *Client) FetchCommittees() ([]Committee, error) {
	body, err := fetchPublicHTML(BaseURL + "/tb.aspx?tbid=275")
	if err != nil {
		return nil, fmt.Errorf("fetching TB selector: %w", err)
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(body)))
	if err != nil {
		return nil, fmt.Errorf("parsing TB selector HTML: %w", err)
	}

	parsed := make(map[int]Committee)
	doc.Find("a[href]").Each(func(_ int, sel *goquery.Selection) {
		href, _ := sel.Attr("href")
		// Selector cells look like: /tb.aspx?tbid=275&SubTB=275,634
		// (also /3gpp.aspx, /board.aspx, … — match any *.aspx?tbid=…&SubTB=…)
		if !strings.Contains(href, "tbid=") || !strings.Contains(href, "SubTB=") {
			return
		}
		q := sel.AttrOr("href", "")
		u, err := urlParse(q)
		if err != nil {
			return
		}
		tbid, _ := strconv.Atoi(u.tbid)
		if tbid <= 0 {
			return
		}
		name := strings.TrimSpace(sel.Text())
		if name == "" || isControlName(name) {
			return
		}
		desc, _ := sel.Attr("title")
		c := Committee{
			TBID:   tbid,
			Name:   name,
			Desc:   strings.TrimSpace(desc),
			Type:   typeFromCell(sel),
			SubTBs: u.subTBs,
		}
		// SubTB list: first entry is the body itself; the rest are children.
		for _, child := range u.subTBs[1:] {
			parsed[child] = mergeChild(parsed[child], child, tbid)
		}
		// On TBID collision (e.g. an "All of these" control sharing a body's
		// TBID), keep the entry that carries a description.
		if existing, dup := parsed[tbid]; dup && existing.Desc != "" && c.Desc == "" {
			return
		}
		parsed[tbid] = c
	})

	result := make([]Committee, 0, len(parsed))
	for _, c := range parsed {
		result = append(result, c)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Parent != result[j].Parent {
			return result[i].Parent == 0
		}
		return result[i].TBID < result[j].TBID
	})
	if len(result) == 0 {
		return nil, fmt.Errorf("no committees parsed from TB selector (portal HTML structure may have changed)")
	}
	return result, nil
}

// fetchPublicHTML GETs a public portal page with a browser User-Agent. Used for
// unauthenticated pages (e.g. the TB selector) where the SURF auth client would
// alter the rendered HTML.
func fetchPublicHTML(u string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 5<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return body, nil
}

// isControlName reports whether a selector link's text is a UI control rather
// than a committee name (e.g. "All", "All of these"). No real ETSI body name
// starts with "all".
func isControlName(name string) bool {
	low := strings.ToLower(strings.TrimSpace(name))
	return low == "all" || strings.HasPrefix(low, "all ")
}

// typeFromCell maps the portal's <td class="…"> to a CommitteeType.
func typeFromCell(sel *goquery.Selection) CommitteeType {
	if td := sel.Closest("td"); td.Length() > 0 {
		switch strings.ToUpper(td.AttrOr("class", "")) {
		case "GOVERNANCE":
			return TypeGovernance
		case "TB":
			return TypeTB
		case "EXTERNAL":
			return TypeExternal
		}
	}
	return TypeOther
}

// mergeChild fills in a minimal child entry (preserving any richer data already set).
//
// The TB selector only names top-level bodies; children are inferred from a
// parent's SubTB list and would otherwise remain placeholder "TB<n>" entries.
// Seed them from KnownCommittees when it has an entry (e.g. the CCS working
// groups), without overwriting any real data already parsed from the portal.
func mergeChild(existing Committee, tbid, parent int) Committee {
	existing.TBID = tbid
	existing.Parent = parent
	placeholder := fmt.Sprintf("TB%d", tbid)

	if known, ok := KnownCommittees[tbid]; ok &&
		(existing.Name == "" || existing.Name == placeholder) {
		if known.Name != "" {
			existing.Name = known.Name
		}
		if existing.Desc == "" {
			existing.Desc = known.Desc
		}
		if known.Type != "" && (existing.Type == "" || existing.Type == TypeOther) {
			existing.Type = known.Type
		}
		if len(existing.Aliases) == 0 {
			existing.Aliases = known.Aliases
		}
	}

	if existing.Name == "" {
		existing.Name = placeholder
	}
	return existing
}

type parsedHref struct {
	tbid   string
	subTBs []int
}

// urlParse extracts tbid and the SubTB list from a selector href fragment
// (which may be a relative path with a leading slash).
func urlParse(href string) (parsedHref, error) {
	if i := strings.Index(href, "?"); i >= 0 {
		href = href[i+1:]
	}
	vals, err := url.ParseQuery(href)
	if err != nil {
		return parsedHref{}, err
	}
	out := parsedHref{tbid: vals.Get("tbid")}
	for _, s := range strings.Split(vals.Get("SubTB"), ",") {
		if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil && n > 0 {
			out.subTBs = append(out.subTBs, n)
		}
	}
	return out, nil
}
