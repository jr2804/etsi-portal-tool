package mcp

import (
	"strings"
	"testing"
)

// TestWorkitemsToolRejectsUnknownTC: the committee spec must resolve before
// any portal WorkItems call; an unknown spec surfaces the resolver error.
func TestWorkitemsToolRejectsUnknownTC(t *testing.T) {
	d := newStubDeps(t)
	tool := toolByName(t, d.registry(), "etsi_workitems")

	_, err := tool.Handler([]byte(`{"tc":"NOSUCHTC"}`))
	if err == nil {
		t.Fatal("expected error for unknown TC spec")
	}
	if !strings.Contains(err.Error(), "unknown TC") {
		t.Errorf("error = %q, want it to mention 'unknown TC'", err.Error())
	}
}

// TestWorkitemsToolNumericTbid: a numeric TBID resolves without the registry
// and reaches the Portal_WI stub (proving the wire path).
func TestWorkitemsToolNumericTbid(t *testing.T) {
	d := newStubDeps(t)
	tool := toolByName(t, d.registry(), "etsi_workitems")

	out, err := tool.Handler([]byte(`{"tc":"275"}`))
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
	if !strings.Contains(out, `"code":"DEG/STQ-0001"`) || !strings.Contains(out, `"status":"Published"`) {
		t.Errorf("output = %s, want parsed work item fields", out)
	}
}
