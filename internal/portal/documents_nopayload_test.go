package portal

import (
	"errors"
	"fmt"
	"net/http"
	"testing"
)

// A contribution without a downloadable file (a Reserved report TDoc) must be
// reported as ErrNoPayload so the downloader can classify it as "skipped"
// rather than a failed download.
func TestResolveDocboxURLNoPayload(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/ngppapp/ContributionCreation.aspx", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<html><body><div id="Tabs_TabGeneral"></div></body></html>`)
	})

	client := newTestPortalClient(t, mux)
	_, err := client.Documents().ResolveDocboxURL("338669")
	if err == nil {
		t.Fatal("expected an error for a contribution without a download link")
	}
	if !errors.Is(err, ErrNoPayload) {
		t.Errorf("err = %v, want ErrNoPayload", err)
	}
}

// DownloadTDoc must propagate the sentinel unchanged, so callers can classify.
func TestDownloadTDocNoPayloadPropagatesSentinel(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/ngppapp/ContributionCreation.aspx", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<html><body><div id="Tabs_TabGeneral"></div></body></html>`)
	})

	client := newTestPortalClient(t, mux)
	if _, _, err := client.Documents().DownloadTDoc("338669"); !errors.Is(err, ErrNoPayload) {
		t.Errorf("err = %v, want ErrNoPayload", err)
	}
}
