package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"regexp"
	"strings"
)

func main() {
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	password := os.Getenv("ETSI_PASSWORD")
	base := "https://portal.etsi.org"

	// Login
	req0, _ := http.NewRequest("GET", base+"/ETSIPages/LoginEOL.ashx", nil)
	req0.Header.Set("User-Agent", "Mozilla/5.0")
	resp0, _ := client.Do(req0)
	resp0.Body.Close()

	loginPayload := `{"username":"reimes","password":"` + password + `"}`
	req, _ := http.NewRequest("POST", base+"/ETSIPages/LoginEOL.ashx", strings.NewReader(loginPayload))
	req.Header.Set("Content-Type", "application/json; charset=UTF-8")
	req.Header.Set("Accept", "application/json, text/javascript, */*; q=0.01")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Referer", base+"/ETSIPages/LoginEOL.ashx")
	resp, _ := client.Do(req)
	io.ReadAll(resp.Body)
	resp.Body.Close()

	// Test WITHOUT tbid
	u := base + "/ngppapp/ContributionPortlet.aspx?searchText=STQ(26)082032"
	req2, _ := http.NewRequest("GET", u, nil)
	req2.Header.Set("User-Agent", "Mozilla/5.0")
	resp2, err := client.Do(req2)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}
	body, _ := io.ReadAll(resp2.Body)
	resp2.Body.Close()
	b := string(body)

	// Find all table rows
	trRe := regexp.MustCompile(`(?i)<tr[^>]*>(.*?)</tr>`)
	matches := trRe.FindAllStringSubmatch(b, -1)
	fmt.Printf("Total <tr> elements: %d\n", len(matches))
	for i, m := range matches {
		if i > 20 {
			break
		}
		// Check if this row has any content
		content := strings.TrimSpace(regexp.MustCompile(`<[^>]+>`).ReplaceAllString(m[1], " "))
		content = regexp.MustCompile(`\s+`).ReplaceAllString(content, " ")
		if len(content) > 5 {
			fmt.Printf("  Row %d: %s\n", i, content[:min(200, len(content))])
		}
	}

	// Also check for the UID in the body
	uidIdx := strings.Index(b, "STQ(26)082032")
	if uidIdx >= 0 {
		fmt.Printf("\nUID found at offset %d\n", uidIdx)
		// Check if it's in a table cell
		before := b[max(0, uidIdx-200):uidIdx]
		after := b[uidIdx:min(len(b), uidIdx+200)]
		fmt.Printf("Before: %s\n", before)
		fmt.Printf("After: %s\n", after)
	}
}
