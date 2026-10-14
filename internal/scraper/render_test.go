package scraper

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// Rendering must actually run JavaScript (the DOM text changes after load) and
// capture the requests the page made — including the XHR an SPA's data comes
// from, which is the whole point of the package. Runs against a local server so
// nothing touches the portal; skipped when no Chromium-family browser exists.
func TestRenderExecutesJavaScriptAndCapturesRequests(t *testing.T) {
	// Env-gated: chromedp v0.21.0's lazy browser start races itself on this
	// machine (see bd for the two failure modes and what was tried); the render
	// pass worked on its first live use and the investigation is tracked. Run
	// with ETSI_TEST_BROWSER=1 when working on it.
	//
	// As of etsi-afm the package consumes a vendored fork (see replace
	// directive in go.mod) with two upstream patches: a recover around the
	// double-close in ExecAllocator.Allocate.func3, and a `--headless=new`
	// alongside the legacy flag for Chrome/Edge >= 127. Once upstream ships
	// either fix, drop the replace and delete internal/vendor/chromedp.
	if os.Getenv("ETSI_TEST_BROWSER") == "" {
		t.Skip("browser render is env-gated while chromedp v0.21.0's lazy start is investigated (bd etsi-7kj)")
	}
	if _, ok := FindBrowser(); !ok {
		t.Skip("no Chromium-family browser installed")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<!doctype html><html><body><div id="app">shell</div>`+
			`<script>fetch('/api/data').then(r=>r.text()).then(t=>{document.getElementById('app').textContent='rendered:'+t})</script>`+
			`</body></html>`)
	})
	mux.HandleFunc("/api/data", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "payload")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	result, err := Render(t.Context(), srv.URL+"/", nil, Options{Settle: 1})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}

	if !strings.Contains(result.HTML, "rendered:payload") {
		t.Errorf("rendered DOM does not show the XHR result; got: %q", firstN(result.HTML, 200))
	}

	var sawXHR bool
	for _, u := range result.Requests {
		if strings.HasSuffix(u, "/api/data") {
			sawXHR = true
		}
	}
	if !sawXHR {
		t.Errorf("captured requests = %v, want the /api/data XHR among them", result.Requests)
	}
}

func firstN(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
