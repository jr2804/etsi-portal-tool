// Debug script to probe ETSI portal API endpoints.
// Temporarily placed here for diagnostics.
// Usage: go run ./internal/portal/cmd/debug_endpoints.go
package main

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/jan-reimes/etsi-portal-tool/internal/auth"
)

type nopCloseReader struct{ io.Reader }

func (nopCloseReader) Close() error { return nil }

func main() {
	client, err := auth.NewClient()
	if err != nil {
		fmt.Printf("Error creating client: %v\n", err)
		return
	}

	// Reload session (we already logged in via tool)
	fmt.Println("Testing endpoints...")

	type endpoint struct {
		name   string
		method string
		url    string
		body   string
	}

	// Note: we need to have .ASPXAUTH cookie from the session file
	// Let's try loading from the session store
	// Actually, let's manually warmup and login again
	// For now just test which endpoints are reachable

	endpoints := []endpoint{
		{"IsLoggedIn", "GET", "https://portal.etsi.org/webservices/Rest/Meetings.svc/IsLoggedIn?t=" + fmt.Sprintf("%d", time.Now().UnixMilli()), ""},
		{"GetMeetings POST tbid:int", "POST", "https://portal.etsi.org/webservices/Rest/Meetings.svc/GetMeetings", `{"tbid":275}`},
		{"DeskMod Meetings", "GET", "https://portal.etsi.org/DesktopModules/API/Meetings/GetMeetings?tbid=275", ""},
		{"API meetingsv1", "GET", "https://portal.etsi.org/api/meetings/v1?tbid=275", ""},
	}

	for _, ep := range endpoints {
		var body io.Reader
		if ep.body != "" {
			body = nopCloseReader{strings.NewReader(ep.body)}
		}

		req, err := http.NewRequest(ep.method, ep.url, body)
		if err != nil {
			fmt.Printf("  %s: req err=%v\n", ep.name, err)
			continue
		}
		req.Header.Set("Accept", "*/*")
		if ep.body != "" {
			req.Header.Set("Content-Type", "application/json; charset=UTF-8")
		}
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:137.0) Gecko/20100101 Firefox/137.0")

		resp, err := client.HTTP.Do(req)
		if err != nil {
			fmt.Printf("  %s: do err=%v\n", ep.name, err)
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		resp.Body.Close()
		fmt.Printf("  %s: HTTP %d (%d bytes): %.200s\n", ep.name, resp.StatusCode, len(b), strings.TrimSpace(string(b)))
	}
}
