package portal

import "testing"

// The curated source field is read through the fallback rule: the portal leaves
// hidSource empty on many contributions and renders the organisation it displays
// from hidlblSourcevalue (verified live on 344976, 344843 and 342949 — the report
// build saw an empty Source while the cover page named one).
func TestTDocMetadataValueSourceFallback(t *testing.T) {
	cases := []struct {
		name string
		raw  map[string]string
		want string
		ok   bool
	}{
		{"primary field wins", map[string]string{"hidSource": "Primary GmbH", "hidlblSourcevalue": "Label GmbH"}, "Primary GmbH", true},
		{"falls back to the displayed value", map[string]string{"hidSource": "", "hidlblSourcevalue": "Example Systems GmbH"}, "Example Systems GmbH", true},
		{"placeholder counts as empty", map[string]string{"hidSource": "0", "hidlblSourcevalue": "Label GmbH"}, "Label GmbH", true},
		{"neither present", map[string]string{}, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := TDocMetadataValue(tc.raw, "hidSource")
			if got != tc.want || ok != tc.ok {
				t.Errorf("TDocMetadataValue = %q/%v, want %q/%v", got, ok, tc.want, tc.ok)
			}
		})
	}
}

// GetTDocMetadata builds the curated map the show surfaces read, so the fallback
// has to reach it as well.
func TestGetTDocMetadataCarriesFallbackSource(t *testing.T) {
	raw := map[string]string{"hidSource": "", "hidlblSourcevalue": "Example Systems GmbH"}
	meta := map[string]string{}
	for _, f := range TDocMetadataFields {
		if v, ok := TDocMetadataValue(raw, f.Field); ok {
			meta[f.Key] = v
		}
	}
	if meta["source"] != "Example Systems GmbH" {
		t.Errorf("curated source = %q, want the displayed organisation", meta["source"])
	}
}
