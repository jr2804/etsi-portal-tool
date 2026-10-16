package portal

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

// searchFixtures mirror the live shapes: the two meetings a "STQ#82" query legitimately
// matches (STQ#82-Plenary and the sub-committee's STQMOBILE#82), an older plenary, a 2022
// meeting whose id (43824) happens to contain the fragment "82" while its title does not
// — that row guards the first-cut bug where the id was part of the searchable text and
// "STQ#82" matched ten meetings live — and one that has not started yet.
const searchFixtures = `[
  {"Id":82821,"TBId":275,"TB":"STQ","Title":"STQ#82-Plenary","ShortTitle":"STQ#82-Plenary","MeetingPeriod":"ENDED","StartDate":"2026-06-22 13:00:00","EndDate":"2026-06-24 17:00:00"},
  {"Id":82986,"TBId":634,"TB":"STQ MOBILE","Title":"STQMOBILE#82","ShortTitle":"STQMOBILE#82","MeetingPeriod":"ENDED","StartDate":"2026-06-25 09:00:00","EndDate":"2026-06-25 17:00:00"},
  {"Id":48166,"TBId":275,"TB":"STQ","Title":"STQ#78","ShortTitle":"STQ#78","MeetingPeriod":"ENDED","StartDate":"2025-02-24 14:00:00","EndDate":"2025-02-26 17:00:00"},
  {"Id":43824,"TBId":275,"TB":"STQ","Title":"STQ#71","ShortTitle":"STQ#71","MeetingPeriod":"ENDED","StartDate":"2022-04-29 13:00:00","EndDate":"2022-04-29 17:00:00"},
  {"Id":85819,"TBId":275,"TB":"STQ","Title":"STQ#83-Plenary","ShortTitle":"STQ#83-Plenary","MeetingPeriod":"NOT_STARTED","StartDate":"2026-12-01 13:00:00","EndDate":"2026-12-03 17:00:00"}
]`

// stubMeetingSearch serves the fixture list and hands the request body back, so a test can
// assert which window the search actually asked the portal for.
func stubMeetingSearch(t *testing.T, fixture string) (*http.ServeMux, *string) {
	t.Helper()
	var sent string
	mux := http.NewServeMux()
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetMeetings", func(w http.ResponseWriter, r *http.Request) {
		if raw, err := io.ReadAll(r.Body); err == nil {
			sent = string(raw)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, fixture)
	})
	return mux, &sent
}

// searchMeetingIDs runs a query against the fixture list and returns the matched ids,
// which is what every case below is actually about.
func searchMeetingIDs(t *testing.T, query string) []int {
	t.Helper()
	mux, _ := stubMeetingSearch(t, searchFixtures)
	matches, err := newTestPortalClient(t, mux).Meetings().FindMeetings([]int{275}, query, true)
	if err != nil {
		t.Fatalf("FindMeetings(%q): %v", query, err)
	}
	ids := make([]int, 0, len(matches))
	for _, m := range matches {
		ids = append(ids, m.ID)
	}
	return ids
}

// A title that appears once resolves to exactly one meeting.
func TestFindMeetingsMatchesAUniqueTitle(t *testing.T) {
	ids := searchMeetingIDs(t, "STQ#78")
	if len(ids) != 1 || ids[0] != 48166 {
		t.Errorf("matching %q returned %v, want [48166]", "STQ#78", ids)
	}
}

// The crux: "STQ#82" is ambiguous (the plenary and the sub-committee's meeting), so a
// single-result lookup would be silently wrong for one of them.
func TestFindMeetingsReturnsBothMatchesForTheAmbiguousQuery(t *testing.T) {
	ids := searchMeetingIDs(t, "STQ#82")
	if len(ids) != 2 {
		t.Fatalf("matching %q returned %v, want both 82821 and 82986", "STQ#82", ids)
	}
	seen := map[int]bool{}
	for _, id := range ids {
		seen[id] = true
	}
	for _, want := range []int{82821, 82986} {
		if !seen[want] {
			t.Errorf("matching %q returned %v, missing %d", "STQ#82", ids, want)
		}
	}
}

// An id, a number fragment, and the punctuation-stripped spelling of the same meeting all
// have to work: a caller who does not know the exact title must still land on it.
func TestFindMeetingsAcceptsAnIDAndANumberFragment(t *testing.T) {
	for _, tc := range []struct {
		query string
		want  []int
	}{
		{"82821", []int{82821}},
		{"82", []int{82821, 82986}},
		{"stq82", []int{82821}},
		{"plenary", []int{82821, 85819}},
	} {
		ids := searchMeetingIDs(t, tc.query)
		if len(ids) != len(tc.want) {
			t.Errorf("matching %q returned %v, want %v", tc.query, ids, tc.want)
			continue
		}
		for i, want := range tc.want {
			if ids[i] != want {
				t.Errorf("matching %q returned %v, want %v", tc.query, ids, tc.want)
				break
			}
		}
	}
}

// Nothing matching is not an error from the search itself: the surface decides how to say
// it, and the caller needs to hear that the scope was searched, not see an empty table.
func TestFindMeetingsFindsNothingForAnUnrelatedQuery(t *testing.T) {
	ids := searchMeetingIDs(t, "ERM#99")
	if len(ids) != 0 {
		t.Errorf("matching %q returned %v, want no matches", "ERM#99", ids)
	}
}

// The feature exists because a past meeting could not be reached without knowing the window
// flag: the search must ask the portal for the whole history, with no date hint from the
// caller.
func TestFindMeetingsSearchesTheWholeHistoryWithoutADateHint(t *testing.T) {
	mux, sent := stubMeetingSearch(t, searchFixtures)
	client := newTestPortalClient(t, mux)

	matches, err := client.Meetings().FindMeetings([]int{275}, "STQ#78", true)
	if err != nil {
		t.Fatalf("FindMeetings: %v", err)
	}
	if len(matches) != 1 || matches[0].ID != 48166 {
		t.Errorf("a 2025 meeting was not found: %v", matches)
	}
	if !strings.Contains(*sent, "2000-01-01") {
		t.Errorf("the search did not ask for the past window: %q", *sent)
	}
}

// An empty query is a mistake, not a match-everything.
func TestFindMeetingsRejectsAnEmptyQuery(t *testing.T) {
	mux, _ := stubMeetingSearch(t, searchFixtures)
	if _, err := newTestPortalClient(t, mux).Meetings().FindMeetings([]int{275}, "   ", true); err == nil {
		t.Error("an empty search term was accepted")
	}
}
