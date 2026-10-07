package portal

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// formHTMLWith builds a minimal ASPX page whose form carries the given hidden
// fields. Shared by the TDoc mutation tests.
func formHTMLWith(fields map[string]string) string {
	var b strings.Builder
	b.WriteString(`<html><body><form action="ContributionCreation.aspx" method="post">`)
	for k, v := range fields {
		fmt.Fprintf(&b, `<input type="hidden" name="%s" value="%s"/>`, k, v)
	}
	b.WriteString(`</form></body></html>`)
	return b.String()
}

// permMux serves the GetPermissions endpoint with permBody and records whether
// the request carried a body.
func permMux(t *testing.T, permBody string) (*http.ServeMux, *bool) {
	t.Helper()
	sawBody := false
	mux := http.NewServeMux()
	mux.HandleFunc("/webservices/Rest/Meetings.svc/GetPermissions", func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength > 0 {
			sawBody = true
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, permBody)
	})
	return mux, &sawBody
}

// The endpoint answers with a flat array of SCREAMING_CASE capability tokens.
// The real authenticated response captured live 2026-10-07 was
// ["CREATE_MEETING"]; the earlier {"d":[...]} / object-permission model was
// fiction from the M2 reverse engineering (etsi-35i).
func TestGetPermissionsParsesTokens(t *testing.T) {
	mux, sawBody := permMux(t, `["CREATE_MEETING","VIEW_MEETINGS"]`)
	client := newTestPortalClient(t, mux)

	tokens, err := client.Meetings().GetPermissions()
	if err != nil {
		t.Fatalf("GetPermissions: %v", err)
	}
	if len(tokens) != 2 || tokens[0] != "CREATE_MEETING" || tokens[1] != "VIEW_MEETINGS" {
		t.Errorf("tokens = %v, want [CREATE_MEETING VIEW_MEETINGS]", tokens)
	}
	if *sawBody {
		t.Errorf("GetPermissions must be sent without a body (the service ignores it)")
	}
}

// An empty array is a valid answer (no tokens for this account).
func TestGetPermissionsAcceptsEmptyTokenList(t *testing.T) {
	mux, _ := permMux(t, `[]`)
	client := newTestPortalClient(t, mux)

	tokens, err := client.Meetings().GetPermissions()
	if err != nil {
		t.Fatalf("GetPermissions: %v", err)
	}
	if len(tokens) != 0 {
		t.Errorf("tokens = %v, want none", tokens)
	}
}

// The old object-shaped model must fail loudly rather than silently produce
// zero tokens: if the portal ever changes shape again we want an error, not a
// silently empty permission list.
func TestGetPermissionsRejectsNonTokenShape(t *testing.T) {
	mux, _ := permMux(t, `{"d":[{"ItemID":82821,"CanWrite":true}]}`)
	client := newTestPortalClient(t, mux)

	if _, err := client.Meetings().GetPermissions(); err == nil {
		t.Fatal("expected an error for a non-token response shape")
	} else if !strings.Contains(err.Error(), "parsing permissions response") {
		t.Errorf("err = %v, want a parse error", err)
	}
}
