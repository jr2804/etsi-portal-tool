package portal

// RadAsyncUpload's staging chain (bd etsi-5xy).
//
// The upload page's control never takes the file from the form. It reads the
// chosen file in its own JavaScript, sends the bytes to its own handler, and
// then posts back only the staged file's identity - so a file carried in the
// form multipart attaches nothing at all (verified live 2026-10-16; the whole
// exchange is written up under "the staging chain" in
// docs/architecture/portal-protocol.md).
//
// Every shape here is captured, not guessed: `scripts/trace_upload.py
// --stage-only` records the real requests, and a request built on a guess
// answers 500 "Index was outside the bounds of the array" (which is what the
// handler says for a body without the serialized-configuration part, and what
// any Telerik-internals assumption costs).

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"mime"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// radAsyncConfig is the part of the control's client configuration that the
// staging request needs, as the page renders it inside
// `$create(Telerik.Web.UI.RadAsyncUpload, {...})`.
type radAsyncConfig struct {
	HandlerURL     string // _handlerUrl (root-relative, carries ?type=rau)
	ProgressURL    string // _progressHandlerUrl (root-relative)
	PageGUID       string // _pageGUID (reported in errors; it is per page load)
	Serialized     string // _serializedConfiguration
	SerializedType string // _serializedConfigurationType
}

// radAsyncFileInfo is the file identity the staging handler echoes back, and
// which the postback then carries in its client state.
type radAsyncFileInfo struct {
	FileName      string `json:"FileName"`
	ContentType   string `json:"ContentType"`
	ContentLength int    `json:"ContentLength"`
	DateJSON      string `json:"DateJson"`
	Index         int    `json:"Index"`
}

// radAsyncUploadedFile is one entry of the control's client state: the handler's
// reply, minus the token's own name.
type radAsyncUploadedFile struct {
	FileInfo radAsyncFileInfo `json:"fileInfo"`
	MetaData string           `json:"metaData"`
}

// radAsyncStageReply is the staging handler's JSON answer.
type radAsyncStageReply struct {
	FileInfo radAsyncFileInfo `json:"fileInfo"`
	MetaData string           `json:"metaData"`
}

// clientState renders the value the postback sends in
// RadUploadContribution_ClientState. Telerik serialises the outer keys with
// single quotes around a JSON file entry; the shape is reproduced verbatim from
// the capture rather than tidied up, since the server parses what its own
// control produced.
func (r *radAsyncStageReply) clientState() (string, error) {
	if r.MetaData == "" {
		return "", fmt.Errorf("the staging handler returned no metaData, so nothing was staged")
	}
	entry, err := json.Marshal(radAsyncUploadedFile{FileInfo: r.FileInfo, MetaData: r.MetaData})
	if err != nil {
		return "", fmt.Errorf("building the upload client state: %w", err)
	}
	return "{'isEnabled':'true','uploadedFiles':[" + string(entry) + "]}", nil
}

// radAsyncConfigField reads one field of the control's `$create` block. The two
// values the staging request needs are plain base64 (the block's escaped JSON
// lives in other fields), so a value regex is exact for them.
func radAsyncConfigField(html, name string) string {
	re := regexp.MustCompile(`"_` + regexp.QuoteMeta(name) + `"\s*:\s*"([^"]*)"`)
	if m := re.FindStringSubmatch(html); m != nil {
		return m[1]
	}
	return ""
}

// parseRadAsyncConfig extracts the staging configuration from an upload page. A
// page without it is not an upload page (it is what the portal answers when the
// contribution is not bound in the query string).
func parseRadAsyncConfig(html string) (radAsyncConfig, error) {
	cfg := radAsyncConfig{
		HandlerURL:     radAsyncConfigField(html, "handlerUrl"),
		ProgressURL:    radAsyncConfigField(html, "progressHandlerUrl"),
		PageGUID:       radAsyncConfigField(html, "pageGUID"),
		Serialized:     radAsyncConfigField(html, "serializedConfiguration"),
		SerializedType: radAsyncConfigField(html, "serializedConfigurationType"),
	}
	if cfg.Serialized == "" || cfg.SerializedType == "" {
		return cfg, fmt.Errorf("the upload page carries no RadAsyncUpload configuration (_serializedConfiguration*)")
	}
	if cfg.HandlerURL == "" {
		cfg.HandlerURL = "/ngppapp/Telerik.Web.UI.WebResource.axd?type=rau"
	}
	return cfg, nil
}

// fileContentType is the MIME type the staging request declares for the file.
// The portal stores it and later serves the docbox object with it, so an
// unknown extension falls back to the generic type rather than to a blank one.
func fileContentType(fileName string) string {
	if i := strings.LastIndex(fileName, "."); i >= 0 {
		if ct := mime.TypeByExtension(fileName[i:]); ct != "" {
			return ct
		}
	}
	return "application/octet-stream"
}

// newRadUrid mints the upload id the control generates client-side and carries
// in the postback URL (a lowercase UUIDv4). crypto/rand.Read cannot fail on the
// supported toolchain, so a read error needs no fallback path.
func newRadUrid() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // RFC 4122 variant
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// stageUpload sends the bytes to RadAsyncUpload's handler and returns its reply.
// The parts are in the order the browser sends them and the handler rejects a
// body that lacks them.
func (s *TDocService) stageUpload(cfg radAsyncConfig, fileName string, data []byte, modified time.Time) (*radAsyncStageReply, error) {
	metadata, err := json.Marshal(struct {
		TotalChunks         int    `json:"TotalChunks"`
		ChunkIndex          int    `json:"ChunkIndex"`
		TotalFileSize       int    `json:"TotalFileSize"`
		UploadID            string `json:"UploadID"`
		IsSingleChunkUpload bool   `json:"IsSingleChunkUpload"`
	}{
		TotalChunks:   1,
		TotalFileSize: len(data),
		UploadID:      fmt.Sprintf("%d%s", time.Now().UnixMilli(), fileName),
	})
	if err != nil {
		return nil, fmt.Errorf("building the upload metadata: %w", err)
	}

	parts := []MultipartPart{
		// The handler takes the control's serialized configuration and its type
		// as ONE part, joined by '&': the configuration alone is what makes it
		// answer 500 "Index was outside the bounds of the array" (live).
		{Name: "rauPostData", Value: []byte(cfg.Serialized + "&" + cfg.SerializedType)},
		{Name: "file", FileName: "blob", Value: data},
		{Name: "fileName", Value: []byte(fileName)},
		{Name: "contentType", Value: []byte(fileContentType(fileName))},
		{Name: "lastModifiedDate", Value: []byte(modified.UTC().Format("2006-01-02T15:04:05.000Z"))},
		{Name: "metadata", Value: metadata},
	}

	body, err := s.client.Forms().PostMultipartParts(BaseURL+cfg.HandlerURL, parts)
	if err != nil {
		return nil, fmt.Errorf("staging the file: %w", err)
	}
	var reply radAsyncStageReply
	if err := json.Unmarshal(body, &reply); err != nil {
		return nil, fmt.Errorf("the staging handler answered with something other than JSON: %w (body: %s)",
			err, truncate(string(body), 200))
	}
	if reply.MetaData == "" {
		return nil, fmt.Errorf("the staging handler refused the file (body: %s)", truncate(string(body), 200))
	}
	return &reply, nil
}

// pollUploadProgress polls the control's progress handler until it reports that
// the upload is no longer in progress, the way the control's own JavaScript does
// between staging and the submit. The server tracks the staged upload under the
// upload id this poll names, and it answers `var rawProgressData =
// {InProgress:…}`; a submit that arrives while the staging is still in progress
// (or without any poll at all) is refused with the page's own "An Error occured
// during upload !" (observed live, bd etsi-5xy).
func (s *TDocService) pollUploadProgress(cfg radAsyncConfig, radUrid string) error {
	path := cfg.ProgressURL
	if path == "" {
		path = "/ngppapp/Telerik.RadUploadProgressHandler.ashx"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/ngppapp/" + path
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		pageURL := fmt.Sprintf("%s%s?RadUrid=%s&RadUploadTimeStamp=%d&", BaseURL, path, radUrid, time.Now().UnixMilli())
		body, err := s.client.doGet(pageURL)
		if err != nil {
			return fmt.Errorf("polling the upload progress: %w", err)
		}
		if !strings.Contains(string(body), "InProgress:true") {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the portal still reports the upload in progress after 30s (%s)", truncate(string(body), 120))
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// scriptManagerField renders the hidden field ASP.NET's ScriptManager writes when
// the page's JavaScript submits a partial postback. It is in no page HTML - the
// client creates it at submit time - and a RadAjax postback that omits it makes
// the server answer AppErrorPages/GeneralError.aspx instead of the pipe response
// (verified live 2026-10-16, bd etsi-5xy; the same request with the field is
// accepted). Its value is the ScriptManager's client id and the control that
// triggered the postback, both of which the page's own _initialize(...) call
// names, so the value is read, not guessed:
//
//	SearchFormScriptManager1|btnReloadFileName
func scriptManagerField(pageHTML, eventTarget string) (name, value string, ok bool) {
	m := scriptManagerInitRe.FindStringSubmatch(pageHTML)
	if m == nil || eventTarget == "" {
		return "", "", false
	}
	return m[1], m[1] + "|" + eventTarget, true
}

var scriptManagerInitRe = regexp.MustCompile(`_initialize\('([^']*)'`)

// registerStagedUpload runs the control's own btnReloadFileName postback: the
// RadAjax partial postback that hands the page the staged file. It is what mints
// the published file name and extension - the submit alone attaches the bytes but
// leaves the name the portal already had (verified live: a staged .bin stayed
// .bin across a submit-only run) - and its reply carries the refreshed viewstate
// the submit then uses, so the form is updated in place rather than returned.
//
// It deliberately posts the page's OWN RadUploadContribution_ClientState: both
// the browser's own registration and a browser-equivalent reproduction send the
// page's value here, and the staged file's identity only in the submit.
func (s *TDocService) registerStagedUpload(form *ASPXForm, pageURL, scriptManager string) error {
	fields := formFields(form)
	fields["SearchFormScriptManager1"] = scriptManager

	body, err := s.postRadAjax(pageURL, fields, nil, "btnReloadFileName")
	if err != nil {
		return fmt.Errorf("registering the staged file: %w", err)
	}
	hidden := radAjaxHiddenFields(body)
	if hidden["__VIEWSTATE"] == "" {
		return fmt.Errorf("the upload page did not return a refreshed viewstate for the staged file (%s)", pageURL)
	}
	form.ViewState = hidden["__VIEWSTATE"]
	if v := hidden["__EVENTVALIDATION"]; v != "" {
		form.EventValidation = v
	}
	return nil
}

// radUploadPageURL is the upload page as the portal's own openRadWinUpload()
// builds it: the contribution is bound by the QUERY STRING, and fetching the
// page with TBID alone binds nothing (the server then answers with its "No
// contribution Id found" page and renders no upload control at all).
func radUploadPageURL(contributionID, tbid int) string {
	return fmt.Sprintf(
		"%s/ngppapp/ContributionUpload.aspx?reloadAfter=true&selected=%d&primarykeys=%d&TBID=%d",
		BaseURL, contributionID, contributionID, tbid)
}

// withRadUrid appends the client-generated upload id the control's JS puts on
// the page URL once a file is staged; the registration and the submit both
// carry it.
func withRadUrid(pageURL, radUrid string) (string, error) {
	parsed, err := url.Parse(pageURL)
	if err != nil {
		return "", fmt.Errorf("parsing the upload page URL: %w", err)
	}
	query := parsed.Query()
	query.Set("RadUrid", radUrid)
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}
