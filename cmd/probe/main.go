package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/jan-reimes/etsi-portal-tool/internal/auth"
	"github.com/jan-reimes/etsi-portal-tool/internal/session"
)

func main() {
	a, err := auth.NewClient()
	if err != nil {
		fmt.Fprintf(os.Stderr, "client: %v\n", err)
		return
	}

	s, _ := session.NewStore()
	if s.Exists() {
		s.Load(a.HTTP.Jar, "https://portal.etsi.org")
	}

	req, _ := http.NewRequest("GET", "https://portal.etsi.org/tb.aspx?tbid=275&SubTB=275,634", nil)
	req.Header.Set("Accept", "text/html,*/*")
	resp, err := a.HTTP.Do(req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "err: %v\n", err)
		return
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 50000))
	resp.Body.Close()
	html := string(body)

	// Dump to file for analysis
	os.WriteFile("/tmp/tb.aspx.html", body, 0644)
	fmt.Printf("Wrote %d bytes to /tmp/tb.aspx.html\n", len(html))

	// Search for meeting-related scripts/URLs
	keywords := []string{".svc", "GetMeeting", "meeting", "WebResource", "ScriptResource", "ServiceUrl", "webapi", "WebAPI", "API", "api/", "ajax", "__doPostBack"}
	for _, kw := range keywords {
		count := strings.Count(strings.ToLower(html), strings.ToLower(kw))
		if count > 0 {
			fmt.Printf("  '%s': %d occurrences\n", kw, count)
		}
	}

	// Extract script src references
	for _, line := range strings.Split(html, "\n") {
		l := strings.TrimSpace(line)
		if strings.Contains(l, "<script") && strings.Contains(l, "src=") {
			fmt.Printf("SCRIPT: %.200s\n", l)
		}
	}
}
