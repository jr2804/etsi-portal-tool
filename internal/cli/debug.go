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

	"forge.etsi.org/reimes/etsi-portal-tool/internal/auth"
	"forge.etsi.org/reimes/etsi-portal-tool/internal/session"
	"forge.etsi.org/reimes/etsi-portal-tool/internal/tlsclient"
	"github.com/pterm/pterm"
	"github.com/spf13/cobra"
)

var (
	debugFetchHead  int
	debugFetchGrep  string
	debugFetchLines int
	debugFetchSave  string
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
when a page is large and only one table matters:

  etsi-portal-tool -p <profile> debug fetch "https://portal.etsi.org/webapp/MeetingManagement/MeetingParticipants.asp?MeetingId=84544" --grep participant --context 3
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

		resp, err := client.Get(target)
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

func init() {
	debugFetchCmd.Flags().IntVar(&debugFetchHead, "head", 0, "Print only the first N lines (default: all)")
	debugFetchCmd.Flags().StringVar(&debugFetchGrep, "grep", "", "Print only lines matching this regular expression")
	debugFetchCmd.Flags().IntVar(&debugFetchLines, "context", 3, "Lines of context around each --grep match")
	debugFetchCmd.Flags().StringVar(&debugFetchSave, "save", "", "Write the body to this file instead of printing it (for bundles and other large responses)")

	debugCmd.AddCommand(debugFetchCmd)
	RootCmd.AddCommand(debugCmd)
}
