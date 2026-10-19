package portal

import (
	"testing"
)

func TestCommitteeNameKnown(t *testing.T) {
	tests := []struct {
		tbid int
		want string
	}{
		{275, "STQ"},
		{824, "CYBER"},
		{702, "ITS"},
		{369, "3GPP"},
		{78, "GA"},
	}
	for _, tc := range tests {
		got := CommitteeName(tc.tbid)
		if got != tc.want {
			t.Errorf("CommitteeName(%d) = %q, want %q", tc.tbid, got, tc.want)
		}
	}
}

func TestCommitteeNameUnknown(t *testing.T) {
	got := CommitteeName(99999)
	want := "TB99999"
	if got != want {
		t.Errorf("CommitteeName(99999) = %q, want %q", got, want)
	}
}

func TestAllCommitteesSorted(t *testing.T) {
	all := AllCommittees()
	if len(all) == 0 {
		t.Fatal("AllCommittees returned empty")
	}

	// Should be sorted: top-level (Parent == 0) first, then children, by TBID.
	var prevParent int
	var prevTBID int
	first := true
	for _, c := range all {
		if first {
			prevParent = c.Parent
			prevTBID = c.TBID
			first = false
			continue
		}
		if c.Parent != prevParent {
			if c.Parent != 0 && prevParent == 0 {
				// Transition from top-level to children — valid.
				prevParent = c.Parent
				prevTBID = c.TBID
				continue
			}
		}
		// Within same parent group, TBIDs should be ascending.
		if c.Parent == prevParent && c.TBID < prevTBID {
			t.Errorf("AllCommittees out of order: TBID %d before %d (parent %d)",
				prevTBID, c.TBID, prevParent)
		}
		prevParent = c.Parent
		prevTBID = c.TBID
	}

	// Every committee should have a non-empty name.
	for _, c := range all {
		if c.Name == "" {
			t.Errorf("committee TBID %d has empty name", c.TBID)
		}
	}

	// Should include some well-known entries.
	found := make(map[int]bool)
	for _, c := range all {
		found[c.TBID] = true
	}
	for _, want := range []int{275, 824, 78, 369} {
		if !found[want] {
			t.Errorf("AllCommittees missing TBID %d", want)
		}
	}
}

func TestSubCommittees(t *testing.T) {
	children := SubCommittees(275) // STQ
	if len(children) == 0 {
		t.Fatal("SubCommittees(275) returned 0 children, expected at least STQMOBILE (634)")
	}

	found := false
	for _, c := range children {
		if c.TBID == 634 {
			found = true
			if c.Name != "STQMOBILE" {
				t.Errorf("STQMOBILE name = %q, want %q", c.Name, "STQMOBILE")
			}
			if c.Parent != 275 {
				t.Errorf("STQMOBILE parent = %d, want %d", c.Parent, 275)
			}
		}
	}
	if !found {
		t.Error("SubCommittees(275) missing STQMOBILE (634)")
	}

	// Top-level committee should have no children.
	if children := SubCommittees(99999); len(children) != 0 {
		t.Errorf("SubCommittees(99999) = %v, want empty", children)
	}
}

func TestSubCommitteesCCSWorkingGroups(t *testing.T) {
	children := SubCommittees(943)
	want := map[int]struct {
		name string
		desc string
	}{
		945: {"CCS WG4", "TETRA systems"},
		946: {"CCS WG6", "Security"},
		947: {"CCS WG10", "User requirements"},
		948: {"CCS WG11", "Architecture and protocols"},
	}
	if len(children) != len(want) {
		t.Fatalf("SubCommittees(943) returned %d children, want %d: %v", len(children), len(want), children)
	}
	for _, c := range children {
		w, ok := want[c.TBID]
		if !ok {
			t.Errorf("unexpected CCS child %d (%q)", c.TBID, c.Name)
			continue
		}
		if c.Name != w.name {
			t.Errorf("CCS child %d name = %q, want %q", c.TBID, c.Name, w.name)
		}
		if c.Desc != w.desc {
			t.Errorf("CCS child %d desc = %q, want %q", c.TBID, c.Desc, w.desc)
		}
		if c.Parent != 943 {
			t.Errorf("CCS child %d parent = %d, want 943", c.TBID, c.Parent)
		}
	}
}

func TestMergeChildSeedsFromKnownCommittees(t *testing.T) {
	// A child inferred from the parent's SubTB list starts empty and must pick
	// up the registry name, description and type.
	got := mergeChild(Committee{}, 945, 943)
	if got.Name != "CCS WG4" {
		t.Errorf("mergeChild name = %q, want %q", got.Name, "CCS WG4")
	}
	if got.Desc != "TETRA systems" {
		t.Errorf("mergeChild desc = %q, want %q", got.Desc, "TETRA systems")
	}
	if got.Type != TypeTB {
		t.Errorf("mergeChild type = %q, want %q", got.Type, TypeTB)
	}
	if got.Parent != 943 || got.TBID != 945 {
		t.Errorf("mergeChild parent/tbid = %d/%d, want 943/945", got.Parent, got.TBID)
	}

	// A placeholder produced before the registry entry was known is upgraded.
	got = mergeChild(Committee{Name: "TB946", Type: TypeOther}, 946, 943)
	if got.Name != "CCS WG6" {
		t.Errorf("placeholder name = %q, want %q", got.Name, "CCS WG6")
	}
	if got.Desc != "Security" || got.Type != TypeTB {
		t.Errorf("placeholder desc/type = %q/%q, want %q/%q", got.Desc, got.Type, "Security", TypeTB)
	}

	// Real live data wins over the registry.
	got = mergeChild(Committee{Name: "CCS WG4", Desc: "Live description"}, 945, 943)
	if got.Desc != "Live description" {
		t.Errorf("live desc overwritten: %q", got.Desc)
	}

	// Unknown children keep the placeholder.
	got = mergeChild(Committee{}, 99999, 943)
	if got.Name != "TB99999" {
		t.Errorf("unknown child name = %q, want %q", got.Name, "TB99999")
	}
}

func TestParentCommittee(t *testing.T) {
	// STQMOBILE (634) should have parent STQ (275).
	parent := ParentCommittee(634)
	if parent == nil {
		t.Fatal("ParentCommittee(634) returned nil")
	}
	if parent.TBID != 275 {
		t.Errorf("parent TBID = %d, want %d", parent.TBID, 275)
	}
	if parent.Name != "STQ" {
		t.Errorf("parent Name = %q, want %q", parent.Name, "STQ")
	}

	// Top-level committee should return nil.
	if p := ParentCommittee(275); p != nil {
		t.Errorf("ParentCommittee(275) = %v, want nil", p)
	}

	// Unknown TBID should return nil.
	if p := ParentCommittee(99999); p != nil {
		t.Errorf("ParentCommittee(99999) = %v, want nil", p)
	}
}

func TestLookupCommitteeByName(t *testing.T) {
	tests := []struct {
		name string
		want int
	}{
		{"STQ", 275},
		{"stq", 275},
		{"Stq", 275},
		{"CYBER", 824},
		{"cyber", 824},
		{"3GPP", 369},
		{"STQ-MOBILE", 634}, // alias
		{"STQMOBILE", 634},  // name
		{"unknown", 0},
	}
	for _, tc := range tests {
		got := LookupCommitteeByName(tc.name)
		if got != tc.want {
			t.Errorf("LookupCommitteeByName(%q) = %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestNormaliseName(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"STQ", "STQ"},
		{"stq", "STQ"},
		{"STQ-MOBILE", "STQMOBILE"},
		{" STQ ", "STQ"},
		{"cyber_security", "CYBERSECURITY"},
		{"", ""},
		{"  ", ""},
	}
	for _, tc := range tests {
		got := normaliseName(tc.in)
		if got != tc.want {
			t.Errorf("normaliseName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestResolveTCByNumber(t *testing.T) {
	tbid, err := ResolveTC("275")
	if err != nil {
		t.Fatalf("ResolveTC(\"275\"): %v", err)
	}
	if tbid != 275 {
		t.Errorf("got %d, want %d", tbid, 275)
	}
}

func TestResolveTCByName(t *testing.T) {
	tbid, err := ResolveTC("STQ")
	if err != nil {
		t.Fatalf("ResolveTC(\"STQ\"): %v", err)
	}
	if tbid != 275 {
		t.Errorf("got %d, want %d", tbid, 275)
	}
}

func TestResolveTCUnknown(t *testing.T) {
	_, err := ResolveTC("UNKNOWNCOMMITTEE")
	if err == nil {
		t.Fatal("expected error for unknown TC")
	}
}

func TestResolveTCEmpty(t *testing.T) {
	_, err := ResolveTC("")
	if err == nil {
		t.Fatal("expected error for empty TC")
	}
}

func TestResolveTCs(t *testing.T) {
	tests := []struct {
		spec string
		want []int
	}{
		{"275", []int{275}},
		{"STQ", []int{275}},
		{"stq,erm", []int{275, 286}},
		{"275,634", []int{275, 634}},
		{"CYBER, ITS, STQ", []int{824, 702, 275}},
	}
	for _, tc := range tests {
		got, err := ResolveTCs(tc.spec)
		if err != nil {
			t.Fatalf("ResolveTCs(%q): %v", tc.spec, err)
		}
		if len(got) != len(tc.want) {
			t.Fatalf("ResolveTCs(%q) = %v, want %v", tc.spec, got, tc.want)
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("ResolveTCs(%q)[%d] = %d, want %d", tc.spec, i, got[i], tc.want[i])
			}
		}
	}
}

func TestResolveTCsEmpty(t *testing.T) {
	_, err := ResolveTCs("")
	if err == nil {
		t.Fatal("expected error for empty spec")
	}
}

func TestResolveTCsDuplicates(t *testing.T) {
	got, err := ResolveTCs("275,275,STQ")
	if err != nil {
		t.Fatalf("ResolveTCs: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 unique TBID, got %d: %v", len(got), got)
	}
	if got[0] != 275 {
		t.Errorf("got %d, want %d", got[0], 275)
	}
}

func TestResolveTCsWithChildren(t *testing.T) {
	// STQ (275) has STQMOBILE (634) as a child.
	tbids, err := ResolveTCsWithChildren("275", true)
	if err != nil {
		t.Fatalf("ResolveTCsWithChildren: %v", err)
	}

	found := make(map[int]bool)
	for _, tbid := range tbids {
		found[tbid] = true
	}
	if !found[275] {
		t.Error("missing STQ (275)")
	}
	if !found[634] {
		t.Error("missing STQMOBILE (634)")
	}
}

func TestResolveTCsWithChildrenNoRecurse(t *testing.T) {
	tbids, err := ResolveTCsWithChildren("275", false)
	if err != nil {
		t.Fatalf("ResolveTCsWithChildren(noRecurse): %v", err)
	}
	if len(tbids) != 1 || tbids[0] != 275 {
		t.Fatalf("expected [275], got %v", tbids)
	}
}

func TestKnownCommitteesHasMandatoryEntries(t *testing.T) {
	mandatory := []int{6, 78, 275, 286, 287, 362, 369, 394, 520, 607,
		702, 786, 789, 824, 826, 854, 857, 858, 862, 885,
		901, 907, 912, 913, 922, 927, 943, 945, 946, 947, 948}
	for _, tbid := range mandatory {
		if _, ok := KnownCommittees[tbid]; !ok {
			t.Errorf("KnownCommittees missing mandatory TBID %d", tbid)
		}
	}
}
