package scraper

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/chromedp/chromedp"
)

// ScrapedMeeting holds meeting data extracted from the SPA-rendered DOM.
type ScrapedMeeting struct {
	TB                 string `json:"tb"`
	Title              string `json:"title"`
	StartDate          string `json:"start_date"`
	EndDate            string `json:"end_date"`
	Location           string `json:"location"`
	Venue              string `json:"venue"`
	F2FParticipants    int    `json:"f2f_participants,omitempty"`
	OnlineParticipants int    `json:"online_participants,omitempty"`
	DocCount           int    `json:"doc_count,omitempty"`
	MeetingID          string `json:"meeting_id,omitempty"`
}

// Scraper provides headless scraping for the ETSI meetings SPA.
type Scraper struct {
	browser *Browser
}

// New creates a new Scraper.
func New(browser *Browser) *Scraper {
	return &Scraper{browser: browser}
}

// ListMeetings loads the meetings tab for a given TBID and extracts
// meetings from the SPA-rendered DOM.
// The SPA loads ALL committees' meetings; filterTB (if non-empty)
// limits results to meetings whose TB field matches.
func (s *Scraper) ListMeetings(ctx context.Context, tbid int, filterTB string) ([]ScrapedMeeting, error) {
	url := fmt.Sprintf("%s/tb.aspx?tbid=%d#/meetings", PortalBase, tbid)

	var bodyHTML string

	err := chromedp.Run(ctx,
		chromedp.Navigate(url),
		chromedp.WaitReady("body"),
		chromedp.Sleep(6*time.Second),
		chromedp.OuterHTML("body", &bodyHTML, chromedp.ByQuery),
	)
	if err != nil {
		return nil, fmt.Errorf("loading meetings page: %w", err)
	}

	if bodyHTML == "" {
		return nil, fmt.Errorf("page returned empty content")
	}

	all, err := parseMeetingHTML(bodyHTML)
	if err != nil {
		return nil, err
	}

	// Filter by TB name if requested (normalised match — ignores
	// spaces, dashes, and case differences between the registry and SPA).
	if filterTB != "" {
		want := normaliseTBName(filterTB)
		var filtered []ScrapedMeeting
		for _, m := range all {
			if normaliseTBName(m.TB) == want {
				filtered = append(filtered, m)
			}
		}
		return filtered, nil
	}

	return all, nil
}

// parseMeetingHTML extracts meeting items from the full page body HTML.
func parseMeetingHTML(html string) ([]ScrapedMeeting, error) {
	// Pre-process: insert newlines before block-level elements so that
	// goquery's .Text() produces line-separated content.
	html = strings.ReplaceAll(html, "<div", "\n<div")
	html = strings.ReplaceAll(html, "<li", "\n<li")
	html = strings.ReplaceAll(html, "<span", "\n<span")
	html = strings.ReplaceAll(html, "<br", "\n<br")
	html = strings.ReplaceAll(html, "<p", "\n<p")

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil, fmt.Errorf("parsing HTML: %w", err)
	}

	var meetings []ScrapedMeeting

	doc.Find("li.meetingInList").Each(func(_ int, sel *goquery.Selection) {
		raw := sel.Text()
		lines := normaliseLines(raw)

		if len(lines) < 3 {
			return
		}

		m := ScrapedMeeting{}

		// Line 0 is always the TB name.
		m.TB = lines[0]

		// Title: find the longest text line before "Starts the".
		m.Title = extractTitleFromLines(lines, m.TB)

		// Dates.
		m.StartDate, m.EndDate = extractDatesFromLines(lines)

		// Location.
		m.Location = extractLocationFromLines(lines)

		// Participants.
		m.F2FParticipants, m.OnlineParticipants = extractParticipantsFromLines(lines)

		// Document count.
		m.DocCount = extractDocCountFromLines(lines)

		// Meeting ID: extract from Contribution.aspx?MeetingId= links.
		m.MeetingID = extractMeetingID(sel)

		if m.Title != "" || m.TB != "" {
			meetings = append(meetings, m)
		}
	})

	return meetings, nil
}

// normaliseTBName strips spaces, dashes, underscores and uppercases.
// Used for fuzzy matching TB names between the registry and SPA DOM.
func normaliseTBName(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "-", "")
	s = strings.ReplaceAll(s, "_", "")
	return s
}

// normaliseLines splits the text content into clean, non-empty lines,
// stripping &nbsp; and collapsing whitespace.
func normaliseLines(raw string) []string {
	// Replace &nbsp; with space, collapse whitespace.
	cleaned := strings.ReplaceAll(raw, "\xa0", " ")
	cleaned = strings.TrimSpace(cleaned)
	// Split on newlines that the HTML-to-text conversion produces.
	parts := strings.Split(cleaned, "\n")
	var lines []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		// Skip empty, nbsp-only, and "New" markers.
		if p == "" || p == "&nbsp;" || p == "New" {
			continue
		}
		lines = append(lines, p)
	}
	return lines
}

// extractTitleFromLines finds the meeting title from the normalised lines.
func extractTitleFromLines(lines []string, tb string) string {
	// Collect title candidates: lines after TB that appear before "Starts the".
	var candidates []string
	for i := 1; i < len(lines); i++ {
		line := lines[i]
		if strings.HasPrefix(line, "Starts the") || strings.HasPrefix(line, "Ends the") {
			break
		}
		// Skip the TB name itself and pure date lines.
		if line == tb {
			continue
		}
		// Skip bare date strings.
		if isDateOnly(line) {
			continue
		}
		candidates = append(candidates, line)
	}

	if len(candidates) == 0 {
		return ""
	}

	// Return the longest candidate (most complete title).
	longest := candidates[0]
	for _, c := range candidates[1:] {
		if len(c) > len(longest) {
			longest = c
		}
	}
	return longest
}

// isDateOnly checks if a line is just a date like "2026-06-22".
func isDateOnly(s string) bool {
	re := regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	return re.MatchString(s)
}

// extractDatesFromLines scans for "Starts the YYYY-MM-DD" lines.
func extractDatesFromLines(lines []string) (string, string) {
	startRe := regexp.MustCompile(`Starts the (\d{4}-\d{2}-\d{2})`)
	endRe := regexp.MustCompile(`Ends the (\d{4}-\d{2}-\d{2})`)

	start := ""
	end := ""

	for _, line := range lines {
		if start == "" {
			if m := startRe.FindStringSubmatch(line); len(m) > 1 {
				start = m[1]
			}
		}
		if end == "" {
			if m := endRe.FindStringSubmatch(line); len(m) > 1 {
				end = m[1]
			}
		}
	}

	return start, end
}

// extractLocationFromLines scans for "City, CC" or "Online" in later lines.
func extractLocationFromLines(lines []string) string {
	cityRe := regexp.MustCompile(`^[A-Z][a-zA-Zéèêëàâäùûüôöîï\-]+(?:[-/\s][A-Z][a-zA-Zéèêëàâäùûüôöîï\-]+)?,\s*[A-Z]{2}$`)

	// Scan from the end (location appears after dates).
	for i := len(lines) - 1; i >= 0; i-- {
		line := lines[i]
		// "Online" standalone.
		if line == "Online" || line == "online" {
			return "Online"
		}
		// "location TBC" literal.
		if strings.EqualFold(line, "location TBC") {
			return "TBD"
		}
		// "City, CC" pattern.
		if cityRe.MatchString(line) {
			return line
		}
	}
	return ""
}

// extractParticipantsFromLines scans for "(f2f,online)" pattern.
func extractParticipantsFromLines(lines []string) (int, int) {
	re := regexp.MustCompile(`^\((\d+),(\d+)\)$`)
	for _, line := range lines {
		if m := re.FindStringSubmatch(line); len(m) > 2 {
			f2f, _ := strconv.Atoi(m[1])
			online, _ := strconv.Atoi(m[2])
			return f2f, online
		}
	}
	return 0, 0
}

// extractDocCountFromLines scans for "(N)" document count.
func extractDocCountFromLines(lines []string) int {
	re := regexp.MustCompile(`^\((\d+)\)$`)
	// Scan from end — doc count appears after participants.
	for i := len(lines) - 1; i >= 0; i-- {
		if m := re.FindStringSubmatch(lines[i]); len(m) > 1 {
			// Skip the participant pattern "(f2f,online)" — that has a comma.
			if n, err := strconv.Atoi(m[1]); err == nil && n >= 0 && n < 10000 {
				return n
			}
		}
	}
	return 0
}

// extractMeetingID extracts the portal meeting ID from the Contribution.aspx link.
// The link href is: Contribution.aspx?MeetingId=82821
var meetingIDRe = regexp.MustCompile(`MeetingId=(\d+)`)

func extractMeetingID(sel *goquery.Selection) string {
	var meetingID string
	sel.Find("a[href]").Each(func(_ int, s *goquery.Selection) {
		if meetingID != "" {
			return
		}
		href, _ := s.Attr("href")
		if m := meetingIDRe.FindStringSubmatch(href); len(m) > 1 {
			meetingID = m[1]
		}
	})
	return meetingID
}
