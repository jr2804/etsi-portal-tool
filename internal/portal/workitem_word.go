package portal

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path"
	"strings"

	"github.com/jr2804/etsi-portal-tool/internal/auth"
	"github.com/jr2804/etsi-portal-tool/internal/tlsclient"
)

// WorkItemWordURL is the portal link behind which the member-only editable
// source of a work item is served. It is the same link the public standards
// search labels "Download Word Document" (verified 2026-12-12): anonymous
// requests are redirected to the NTaccount login page, so a session is needed.
func WorkItemWordURL(wkiID string) string {
	return auth.PortalBase + "/webapp/workprogram/LogonRedirection.asp?wki_id=" + wkiID
}

// ErrNoWordSource reports that the portal answered the Word-source link without
// a document: the work item exists but publishes no editable source.
var ErrNoWordSource = errors.New("the work item publishes no Word source")

// wordSourceLoginPath is where the portal sends an unauthenticated request for
// the Word source. Unlike the portal's usual LoginRedirection.aspx it is not
// caught by the transport's redirect policy, so it is recognised here.
const wordSourceLoginPath = "/webapp/protect/ntaccount.asp"

// DownloadWordSource fetches the editable Word source (typically .docx) of the
// work item with the given WKI id and returns its bytes and file name. The
// caller must hold an authenticated session. A login wall is reported as
// ErrLoginRedirect, a work item without a source as ErrNoWordSource.
func (s *WorkItemService) DownloadWordSource(wkiID string) ([]byte, string, error) {
	wkiID = strings.TrimSpace(wkiID)
	if wkiID == "" || !isDigits(wkiID) {
		return nil, "", fmt.Errorf("DownloadWordSource: WKI_ID must be numeric, got %q", wkiID)
	}
	req, err := http.NewRequest(http.MethodGet, WorkItemWordURL(wkiID), nil)
	if err != nil {
		return nil, "", err
	}
	s.client.SetUserAgent(req)
	req.Header.Set("Accept", "*/*")
	resp, err := s.client.auth.HTTP.Do(req)
	if err != nil {
		if errors.Is(err, tlsclient.ErrLoginRedirect) {
			return nil, "", err
		}
		return nil, "", fmt.Errorf("fetching Word source of work item %s: %w", wkiID, err)
	}
	defer resp.Body.Close()

	if resp.Request != nil && strings.EqualFold(path.Clean(resp.Request.URL.Path), wordSourceLoginPath) {
		return nil, "", fmt.Errorf("%w: the Word source of work item %s is member-only", tlsclient.ErrLoginRedirect, wkiID)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("fetching Word source of work item %s: HTTP %d", wkiID, resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 100<<20))
	if err != nil {
		return nil, "", fmt.Errorf("reading Word source of work item %s: %w", wkiID, err)
	}
	name, kind := wordSourceName(wkiID, resp.Header.Get("Content-Disposition"), resp.Header.Get("Content-Type"), body)
	if kind == "" {
		return nil, "", fmt.Errorf("%w (work item %s)", ErrNoWordSource, wkiID)
	}
	return body, name, nil
}

// wordSourceName derives the file name from Content-Disposition, then from the
// content type, then from the bytes' magic number. It returns "" as the kind
// when the answer is not a Word document at all (HTML means a message page).
func wordSourceName(wkiID, disposition, contentType string, body []byte) (name, kind string) {
	kind = wordSourceKind(contentType, body)
	if kind == "" {
		return "", ""
	}
	if _, params, err := mime.ParseMediaType(disposition); err == nil {
		if n := path.Base(strings.ReplaceAll(params["filename"], `\`, "/")); n != "." && n != "/" && !isDigits(n) {
			return n, kind
		}
	}
	return "wki-" + wkiID + "." + kind, kind
}

// wordSourceKind maps an answer to "docx" (a zip package), "doc" (the legacy
// OLE container) or "" when it is neither.
func wordSourceKind(contentType string, body []byte) string {
	ct := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	switch ct {
	case "application/msword":
		return "doc"
	case "application/vnd.openxmlformats-officedocument.wordprocessingml.document":
		return "docx"
	}
	switch {
	case hasMagic(body, []byte("D0CF11E0")):
		return "doc"
	case hasMagic(body, []byte("PK\x03\x04")):
		return "docx"
	}
	return ""
}

func hasMagic(body, magic []byte) bool {
	return len(body) >= len(magic) && string(body[:len(magic)]) == string(magic)
}
