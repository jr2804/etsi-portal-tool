package scraper

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
)

// DumpPageHTML loads the meetings page and writes the full HTML to a file.
// This is a debugging tool to inspect the SPA-rendered DOM structure.
func DumpPageHTML(ctx context.Context, tbid int, outputPath string) error {
	url := fmt.Sprintf("%s/tb.aspx?tbid=%d#/meetings", PortalBase, tbid)

	var pageHTML string

	err := chromedp.Run(ctx,
		chromedp.Navigate(url),
		chromedp.WaitReady("body"),
		chromedp.Sleep(5*time.Second),
		chromedp.ActionFunc(func(ctx context.Context) error {
			// First, get information about the page structure
			var info struct {
				Title    string
				URL      string
				Iframes  []string
				BodyLen  int
			}

			chromedp.Evaluate(`document.title`, &info.Title).Do(ctx)
			chromedp.Evaluate(`window.location.href`, &info.URL).Do(ctx)
			var iframeInfo []string
			chromedp.Evaluate(`Array.from(document.querySelectorAll('iframe')).map(f => f.id + '|' + f.src.substring(0,100))`, &iframeInfo).Do(ctx)
			info.Iframes = iframeInfo

			fmt.Fprintf(os.Stderr, "DEBUG: Title=%q URL=%q Iframes=%v\n", info.Title, info.URL, info.Iframes)

			// Get the full body HTML
			chromedp.OuterHTML("body", &pageHTML, chromedp.ByQuery).Do(ctx)
			info.BodyLen = len(pageHTML)
			fmt.Fprintf(os.Stderr, "DEBUG: Body HTML length=%d\n", info.BodyLen)

			// Also check for the meetings iframe
			for _, ifr := range info.Iframes {
				if strings.Contains(ifr, "MeetingsFrame") || strings.Contains(ifr, "meeting") {
					var iframeHTML string
					parts := strings.SplitN(ifr, "|", 3)
					if len(parts) >= 1 {
						frameID := parts[0]
						js := fmt.Sprintf(`document.getElementById('%s').contentDocument.body.innerHTML`, frameID)
						chromedp.Evaluate(js, &iframeHTML).Do(ctx)
						if len(iframeHTML) > len(pageHTML) {
							pageHTML = iframeHTML
						}
					}
				}
			}

			return nil
		}),
	)
	if err != nil {
		return fmt.Errorf("page dump: %w", err)
	}

	if outputPath == "" {
		outputPath = "/tmp/etsi-page-dump.html"
	}
	return os.WriteFile(outputPath, []byte(pageHTML), 0644)
}

// DumpPageToWriter is like DumpPageHTML but writes to io.Writer.
func DumpPageToWriter(ctx context.Context, tbid int, w io.Writer) error {
	url := fmt.Sprintf("%s/tb.aspx?tbid=%d#/meetings", PortalBase, tbid)

	var pageHTML string

	err := chromedp.Run(ctx,
		chromedp.Navigate(url),
		chromedp.WaitReady("body"),
		chromedp.Sleep(5*time.Second),
		chromedp.OuterHTML("body", &pageHTML, chromedp.ByQuery),
	)
	if err != nil {
		return fmt.Errorf("page dump: %w", err)
	}

	_, err = io.WriteString(w, pageHTML)
	return err
}