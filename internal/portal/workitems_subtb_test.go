package portal

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// The SubTB parameter used to be a hardcoded STQMOBILE (634) value sent for
// every committee; it is now derived from the embedded committee registry.
func TestSubTBsForUsesRegistryHierarchy(t *testing.T) {
	cases := []struct {
		name string
		tbid int
		want string
	}{
		// STQ + its STQMOBILE child — exactly what the old hardcode sent.
		{"STQ expands to its child", 275, "275,634"},
		// ERM has no children in the registry, so only the body itself.
		{"childless committee", 286, "286"},
		// CCS + its four working groups, all registered by hand.
		{"CCS expands to its working groups", 943, "943,945,946,947,948"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := subTBsFor(tc.tbid); got != tc.want {
				t.Errorf("subTBsFor(%d) = %q, want %q", tc.tbid, got, tc.want)
			}
		})
	}
}

// ListWorkItems must carry the derived SubTB on the wire, per committee.
func TestListWorkItemsSendsDerivedSubTB(t *testing.T) {
	cases := []struct {
		name      string
		tbid      int
		wantSubTB string
	}{
		{"STQ includes STQMOBILE", 275, "SubTB=275,634"},
		{"childless committee lists only itself", 286, "SubTB=286"},
		{"CCS includes all working groups", 943, "SubTB=943,945,946,947,948"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotQuery string
			mux := http.NewServeMux()
			mux.HandleFunc("/Portal_WI/form1.asp", func(w http.ResponseWriter, r *http.Request) {
				gotQuery = r.URL.RawQuery
				w.Header().Set("Content-Type", "text/html")
				fmt.Fprint(w, `<table><tr class="BANNER"><th colspan="7">`+
					`<a href="QueryForm.asp?tbid=`+url.QueryEscape(strings.TrimPrefix(tc.wantSubTB, "SubTB="))+`">x</a></th></tr>`+
					`<tr class="ODD"><td><a>DEG/STQ-0001</a><br>Test work item</td><td></td><td></td>`+
					`<td>1.0.0</td><td>Published</td><td></td><td>Doe, John</td></tr></table>`)
			})

			client := newTestPortalClient(t, mux)
			if _, err := client.WorkItems().ListWorkItems(tc.tbid); err != nil {
				t.Fatalf("ListWorkItems(%d): %v", tc.tbid, err)
			}
			if !strings.Contains(gotQuery, "tbid="+fmt.Sprint(tc.tbid)) {
				t.Errorf("query = %q, want it to carry tbid=%d", gotQuery, tc.tbid)
			}
			if !strings.Contains(gotQuery, tc.wantSubTB) {
				t.Errorf("query = %q, want it to carry %q", gotQuery, tc.wantSubTB)
			}
		})
	}
}
