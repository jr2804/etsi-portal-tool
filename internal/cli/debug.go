// Package cli — debug/RE aids. These commands are not part of the tool's
// supported surface (the MCP tools deliberately do not mirror them, see
// internal/mcp/AGENTS.md): they exist to inspect what the portal really returns
// while a parser is being written.
package cli

import (
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"regexp"
	"strings"
	"time"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/auth"
	"forge.etsi.org/reimes/etsi-portal-tool/internal/scraper"
	"forge.etsi.org/reimes/etsi-portal-tool/internal/session"
	"forge.etsi.org/reimes/etsi-portal-tool/internal/tlsclient"
	"github.com/pterm/pterm"
	"github.com/spf13/cobra"
)

var (
	debugFetchHead     int
	debugFetchGrep     string
	debugFetchLines    int
	debugFetchSave     string
	debugFetchData     string
	debugFetchDataFile string
	debugFetchContent  string

	debugRenderSettle  int
	debugRenderTimeout int
	debugRenderNet     bool
)

var debugCmd = &cobra.Command{
	Use:   "debug",
	Short: "Reverse-engineering aids (not part of the supported surface)",
	Long: `Aids for inspecting the portal while writing or fixing a parser.

These commands are development tools: they talk to the portal with the profile's
cached session and print what comes back, so page structures can be read without a
browser. They are intentionally absent from the MCP surface and may change without
notice.`,
}

var debugFetchCmd = &cobra.Command{
	Use:   "fetch <url>",
	Short: "Fetch a portal URL with the cached session and print the response",
	Long: `Fetch a URL with the profile's cached session cookies and print the response.

Only portal.etsi.org and docbox.etsi.org URLs are accepted: the session cookies must
never be sent to another host.

With --grep the matching lines are printed with context, which is the useful mode
when a page is large and only one table matters. With --data the request is a POST
instead of a GET, which is what the portal's search forms expect:

  etsi-portal-tool -p <profile> debug fetch "<url>" --grep "<pattern>" --context 3
  etsi-portal-tool -p <profile> debug fetch "<url>" --data "LastName=pabst"
`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		target := args[0]
		if err := checkDebugFetchHost(target); err != nil {
			return err
		}

		store, err := session.NewStore(activeProfile)
		if err != nil {
			return fmt.Errorf("creating session store: %w", err)
		}
		if !store.Exists() {
			return fmt.Errorf("no cached session for profile %q — run `auth login` first", activeProfile)
		}

		jar, err := cookiejar.New(nil)
		if err != nil {
			return fmt.Errorf("creating cookie jar: %w", err)
		}
		if err := store.Load(jar, auth.PortalBase); err != nil {
			return fmt.Errorf("loading session: %w", err)
		}

		client, err := tlsclient.NewFirefoxClient()
		if err != nil {
			return fmt.Errorf("creating HTTP client: %w", err)
		}
		client.Jar = jar

		reqBody := debugFetchData
		if debugFetchDataFile != "" {
			raw, err := os.ReadFile(debugFetchDataFile)
			if err != nil {
				return fmt.Errorf("reading --data-file: %w", err)
			}
			reqBody = string(raw)
		}
		req, err := buildDebugRequest(target, reqBody, debugFetchContent)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err != nil {
			return fmt.Errorf("fetching %s: %w", target, err)
		}
		defer resp.Body.Close()

		body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		if err != nil {
			return fmt.Errorf("reading response: %w", err)
		}

		pterm.Info.Printfln("%d %s (%d bytes)", resp.StatusCode, http.StatusText(resp.StatusCode), len(body))
		if resp.Request != nil && resp.Request.URL != nil && resp.Request.URL.String() != target {
			pterm.Info.Printfln("followed redirects to %s", resp.Request.URL.String())
		}
		if debugFetchSave != "" {
			if err := os.WriteFile(debugFetchSave, body, 0644); err != nil {
				return fmt.Errorf("writing %s: %w", debugFetchSave, err)
			}
			pterm.Info.Printfln("saved to %s", debugFetchSave)
			return nil
		}
		printDebugBody(string(body))
		return nil
	},
}

// debugFetchHosts are the only hosts the session cookies may be sent to.
var debugFetchHosts = []string{"portal.etsi.org", "docbox.etsi.org"}

// buildDebugRequest builds the GET (no --data) or POST (--data) request for a
// target the guard already accepted. Many portal pages are search forms that only
// answer a POST, so the RE aid needs both verbs.
func buildDebugRequest(target, data, contentType string) (*http.Request, error) {
	if data == "" {
		return http.NewRequest(http.MethodGet, target, nil)
	}
	if contentType == "" {
		contentType = "application/x-www-form-urlencoded"
	}
	req, err := http.NewRequest(http.MethodPost, target, strings.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("building POST: %w", err)
	}
	req.Header.Set("Content-Type", contentType)
	return req, nil
}

// checkDebugFetchHost rejects a target that would leak the session cookies.
func checkDebugFetchHost(raw string) error {
	lower := strings.ToLower(raw)
	if !strings.HasPrefix(lower, "https://") {
		return fmt.Errorf("only https:// URLs are allowed, got %q", raw)
	}
	rest := strings.TrimPrefix(lower, "https://")
	host := rest
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		host = rest[:i]
	}
	for _, allowed := range debugFetchHosts {
		if host == allowed || strings.HasSuffix(host, "."+allowed) {
			return nil
		}
	}
	return fmt.Errorf("refusing %q: the session cookies may only go to %s", raw, strings.Join(debugFetchHosts, ", "))
}

// printDebugBody prints the response, optionally filtered to the lines matching
// --grep with --context lines around them.
func printDebugBody(body string) {
	lines := strings.Split(body, "\n")
	if debugFetchGrep == "" {
		if debugFetchHead > 0 && len(lines) > debugFetchHead {
			lines = lines[:debugFetchHead]
		}
		fmt.Println(strings.Join(lines, "\n"))
		return
	}

	re, err := regexp.Compile(debugFetchGrep)
	if err != nil {
		pterm.Error.Printfln("invalid --grep pattern: %v", err)
		return
	}
	printed := map[int]bool{}
	pterm.Info.Printfln("lines matching %q (context %d):", debugFetchGrep, debugFetchLines)
	for i, line := range lines {
		if !re.MatchString(line) {
			continue
		}
		from, to := i-debugFetchLines, i+debugFetchLines
		if from < 0 {
			from = 0
		}
		if to >= len(lines) {
			to = len(lines) - 1
		}
		for j := from; j <= to; j++ {
			if printed[j] {
				continue
			}
			printed[j] = true
			fmt.Printf("%5d| %s\n", j+1, strings.TrimRight(lines[j], "\r"))
		}
	}
}

var debugRenderCmd = &cobra.Command{
	Use:   "render <url>",
	Short: "Render a portal page in headless Chromium; print the DOM and its requests",
	Long: `Load a URL in a headless Chromium-family browser with the profile's session
cookies and print the DOM after JavaScript ran — plus, with --net, every request
the page made while loading, which reveals the XHR/fetch endpoint an SPA's data
comes from. Once that endpoint is known the data can usually be fetched directly
and no browser is needed at runtime.

Requires a Chromium-family browser (Chrome or Edge are auto-detected; set
CHROMEDP_BROWSER to override). Only portal.etsi.org and docbox.etsi.org URLs are
accepted, exactly like debug fetch.

Examples:

  etsi-portal-tool -p <profile> debug render "https://portal.etsi.org/meetings-management/?mtgId=84544" --net
  etsi-portal-tool -p <profile> debug render "<url>" --grep "(?i)participant" --context 3
`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		target := args[0]
		if err := checkDebugFetchHost(target); err != nil {
			return err
		}

		store, err := session.NewStore(activeProfile)
		if err != nil {
			return fmt.Errorf("creating session store: %w", err)
		}
		if !store.Exists() {
			return fmt.Errorf("no cached session for profile %q — run `auth login` first", activeProfile)
		}

		jar, err := cookiejar.New(nil)
		if err != nil {
			return fmt.Errorf("creating cookie jar: %w", err)
		}
		if err := store.Load(jar, auth.PortalBase); err != nil {
			return fmt.Errorf("loading session: %w", err)
		}
		var cookies []*http.Cookie
		cookies = append(cookies, jar.Cookies(mustParseURL(auth.PortalBase))...)
		cookies = append(cookies, jar.Cookies(mustParseURL("https://docbox.etsi.org"))...)

		result, err := scraper.Render(cmd.Context(), target, cookies, scraper.Options{
			Settle:  time.Duration(debugRenderSettle) * time.Second,
			Timeout: time.Duration(debugRenderTimeout) * time.Second,
		})
		if err != nil {
			return err
		}

		pterm.Info.Printfln("%d request(s) observed", len(result.Requests))
		if debugRenderNet {
			for _, u := range result.SortedRequests() {
				fmt.Println("NET", u)
			}
		}
		if debugFetchSave != "" {
			if err := os.WriteFile(debugFetchSave, []byte(result.HTML), 0644); err != nil {
				return fmt.Errorf("writing %s: %w", debugFetchSave, err)
			}
			pterm.Info.Printfln("saved to %s", debugFetchSave)
			return nil
		}
		printDebugBody(result.HTML)
		return nil
	},
}

func init() {
	debugFetchCmd.Flags().IntVar(&debugFetchHead, "head", 0, "Print only the first N lines (default: all)")
	debugFetchCmd.Flags().StringVar(&debugFetchGrep, "grep", "", "Print only lines matching this regular expression")
	debugFetchCmd.Flags().IntVar(&debugFetchLines, "context", 3, "Lines of context around each --grep match")
	debugFetchCmd.Flags().StringVar(&debugFetchSave, "save", "", "Write the body to this file instead of printing it (for bundles and other large responses)")
	debugFetchCmd.Flags().StringVar(&debugFetchDataFile, "data-file", "", "Read the POST body from this file (for large ASP.NET form bodies that exceed the command line)")
	debugFetchCmd.Flags().StringVar(&debugFetchData, "data", "", "Send a POST body instead of a GET, e.g. --data 'LastName=pabst&FirstName=' (search forms only answer a POST)")
	debugFetchCmd.Flags().StringVar(&debugFetchContent, "content-type", "", "Content-Type for --data (default application/x-www-form-urlencoded)")

	debugRenderCmd.Flags().IntVar(&debugFetchHead, "head", 0, "Print only the first N lines of the rendered DOM (default: all)")
	debugRenderCmd.Flags().StringVar(&debugFetchGrep, "grep", "", "Print only DOM lines matching this regular expression")
	debugRenderCmd.Flags().IntVar(&debugFetchLines, "context", 3, "Lines of context around each --grep match")
	debugRenderCmd.Flags().StringVar(&debugFetchSave, "save", "", "Write the rendered DOM to this file instead of printing it")
	debugRenderCmd.Flags().BoolVar(&debugRenderNet, "net", false, "Print every request the page made (reveals the XHR/fetch endpoints behind an SPA)")
	debugRenderCmd.Flags().IntVar(&debugRenderSettle, "settle", 2, "Seconds to wait after load for late XHR round trips")
	debugRenderCmd.Flags().IntVar(&debugRenderTimeout, "timeout", 30, "Overall timeout in seconds (browser start included)")

	debugCmd.AddCommand(debugFetchCmd)
	debugCmd.AddCommand(debugRenderCmd)
	RootCmd.AddCommand(debugCmd)
}
