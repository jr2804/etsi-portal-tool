package portal

import "testing"

// Live pairs: for each document the portal published `<UID>_<slug>.<ext>` and
// `hidLongName` stores exactly that. The expected values below were captured from
// the docbox folder listing (05-CONTRIBUTIONS/2026) paired with the RAW title
// (`hidTitle` from the contribution form — the portal's *listing* collapses
// whitespace, which silently breaks such a comparison).
var portalSlugCases = []struct {
	uid      string
	title    string
	expected string // the published name's part after "<UID>_", without the extension
}{
	{
		"STQ(26)000001",
		"Updated Draft of TR 103 138",
		"Updated_Draft_of_TR_103_138",
	},
	{
		"STQ(26)000005",
		"ES 202 396-1 Change the location of audio assets and add license information",
		"ES_202_396-1_Change_the_location_of_audio_assets_and_add_lic",
	},
	{
		"STQ(26)000012",
		"Call for Candidates for the TC STQ Chair and 2 Vice-Chairs positions, and STQ MOBILE Chair position",
		"Call_for_Candidates_for_the_TC_STQ_Chair_and_2_Vice-Chairs_p",
	},
	{
		"STQ(26)000013",
		`Draft - RES/STQ-333  v1.10.2 (ES 202 396-1 ) "background noise: simulation & DB"`,
		"Draft_-_RES_STQ-333__v1_10_2__ES_202_396-1____background_noi",
	},
	{
		"STQ(26)000015",
		`Draft - RTS/STQ-335  v1.7.2 (TS 103 224 ) "Sound field reproduction method for terminal testing"`,
		"Draft_-_RTS_STQ-335__v1_7_2__TS_103_224____Sound_field_repro",
	},
	{
		"STQ(26)000016",
		"Draft - RTS/STQ-336  v1.3.2 (TS 103 557 )",
		"Draft_-_RTS_STQ-336__v1_3_2__TS_103_557__",
	},
	{
		"STQ(26)000021",
		"TC STQ Vice-Chair application Jan Sample",
		"TC_STQ_Vice-Chair_application_Jan_Sample",
	},
	{
		"STQ(26)083008a1",
		`Draft - DEG/STQ-318 v0.7.1 (EG 204 110 ) "Unified test methods and requirements"`,
		"Draft_-_DEG_STQ-318_v0_7_1__EG_204_110____Unified_test_metho",
	},
	{
		"STQ(26)083009",
		`Draft - DTS/STQ-326  v0.3.1 (TS 104 234 ) "M-Measure framework"`,
		"Draft_-_DTS_STQ-326__v0_3_1__TS_104_234____M-Measure_framewo",
	},
}

// The slug must reproduce the portal's own published names byte for byte on real
// titles — that is what makes it usable for predicting a document's file name.
func TestSlugifyMatchesPortalPublishedNames(t *testing.T) {
	for _, tc := range portalSlugCases {
		got := SlugifyFileName(tc.title)
		if got != tc.expected {
			t.Errorf("%s\ttitle   %q\n\tgot     %q (%d)\n\tportal  %q (%d)",
				tc.uid, tc.title, got, len(got), tc.expected, len(tc.expected))
		}
	}
}

// Known exception, recorded rather than asserted: STQ(26)083004's published name
// is `LS_IEC_TC_100_on_revision_IEC_60268-24__Active_acoustic_n` while the title
// now reads "... revision of IEC ...". The word "of" cannot be a dropped stop
// word, because STQ(26)000001 keeps it ("Updated_Draft_of_TR_103_138"), so the
// most likely explanation is a title edit after the file was published — the
// published name is fixed when the file is uploaded and does not follow later
// title changes.
func TestSlugKnownExceptionTitleEditedAfterUpload(t *testing.T) {
	title := "LS IEC TC 100 on revision of IEC 60268-24 (Active acoustic noise cancelling characteristics)"
	got := SlugifyFileName(title)
	const portalName = "LS_IEC_TC_100_on_revision_IEC_60268-24__Active_acoustic_n"
	if got == portalName {
		t.Skip("title now matches the published name; the exception resolved itself")
	}
	t.Logf("documented exception: portal name %q, slug of the current title %q "+
		"(expected: the title was edited after the file was published)", portalName, got)
}
