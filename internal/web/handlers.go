package web

import (
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/portal"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/csrf"
)

// LoginFunc authenticates the underlying portal.Client using credentials from
// the named vault service. It is injected by the CLI layer so the web package
// has no direct dependency on the vault package. Returns the authenticated
// username on success.
type LoginFunc func(service string) (username string, err error)

// VaultEntry is the web-facing projection of a vault credential entry.
// Password is only used server-side when an edit keeps the existing password.
type VaultEntry struct {
	Service  string
	Username string
	Password string
}

// VaultCallbacks keeps the web package decoupled from internal/vault while
// still allowing the authenticated UI to manage stored credentials.
type VaultCallbacks struct {
	List             func() ([]VaultEntry, error)
	Get              func(service string) (VaultEntry, error)
	Upsert           func(service, username, password string) error
	Delete           func(service string) error
	ChangePassphrase func(newPassphrase string) error
}

// SetLoginFunc registers the vault-backed login callback. Must be called
// before Handler() if /login is to work; if nil, /login always errors.
func (s *Server) SetLoginFunc(fn LoginFunc) { s.loginFn = fn }

// SetVaultCallbacks registers the vault-management callbacks used by /vault.
func (s *Server) SetVaultCallbacks(fns VaultCallbacks) { s.vaultFns = fns }

// loginFn is stored on Server via SetLoginFunc.
// (Field declared via the receiver-method trick to keep server.go focused.)

// SetPreAuthenticated marks the current process as already authenticated against
// the portal (e.g. via a reused on-disk session). The next request will skip
// /login. Called by the serve command after a successful boot-time verify.
func (s *Server) SetPreAuthenticated(username string) {
	s.preAuthedUser = username
}

// baseData is embedded by every page's view-model so the layout has its fields.
type baseData struct {
	Title     string
	User      string
	CSRFField template.HTML
	Flash     string
	FlashKind string // "success", "warning", "error" (mapped to CSS class)
	Active    string // current nav item: tc | meetings | about
	BindAddr  string
}

type tdocCreateDefaults struct {
	Source      string
	SourceType  string
	MainContact string
	For         string
}

type tdocManageData struct {
	ContributionID int
	UID            string
	Title          string
	LongName       string
	Abstract       string
	Source         string
	SourceType     string
	Status         string
	Type           string
	Committee      string
	Meeting        string
	MainContact    string
	For            string
}

func (s *Server) base(r *http.Request, title, active string) baseData {
	flash, kind := s.popFlash(r)
	user := s.currentUser(r)
	if user == "" && s.preAuthedUser != "" && !s.sessions.GetBool(r.Context(), sessKeyAuthed) {
		// Promote the boot-time auth into a session cookie on first request.
		s.sessions.Put(r.Context(), sessKeyAuthed, true)
		s.sessions.Put(r.Context(), sessKeyUser, s.preAuthedUser)
		user = s.preAuthedUser
	}
	return baseData{
		Title:     title,
		User:      user,
		CSRFField: csrf.TemplateField(r),
		Flash:     flash,
		FlashKind: kind,
		Active:    active,
		BindAddr:  s.opts.Addr,
	}
}

// handleHome redirects depending on auth state.
func (s *Server) handleHome(w http.ResponseWriter, r *http.Request) {
	if s.sessions.GetBool(r.Context(), sessKeyAuthed) || s.preAuthedUser != "" {
		http.Redirect(w, r, "/meetings", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// handleLoginGet renders the login form.
func (s *Server) handleLoginGet(w http.ResponseWriter, r *http.Request) {
	if s.sessions.GetBool(r.Context(), sessKeyAuthed) {
		http.Redirect(w, r, "/meetings", http.StatusSeeOther)
		return
	}
	data := struct {
		baseData
		Service string
	}{
		baseData: s.base(r, "Sign in", ""),
		Service:  firstNonEmpty(r.URL.Query().Get("service"), "etsi"),
	}
	s.render(w, "login", data)
}

// handleLoginPost authenticates via the injected LoginFunc.
func (s *Server) handleLoginPost(w http.ResponseWriter, r *http.Request) {
	if s.loginFn == nil {
		s.setFlash(r, "error", "Login is not configured for this server (no vault callback wired). "+
			"Re-run `etsi-portal-tool serve` with vault access.")
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	service := strings.TrimSpace(r.PostFormValue("service"))
	if service == "" {
		service = "etsi"
	}
	username, err := s.loginFn(service)
	if err != nil {
		s.log.Warn("web login failed", "service", service, "err", err)
		s.setFlash(r, "error", "Login failed: "+err.Error())
		http.Redirect(w, r, "/login?service="+service, http.StatusSeeOther)
		return
	}
	s.sessions.Put(r.Context(), sessKeyAuthed, true)
	s.sessions.Put(r.Context(), sessKeyUser, username)
	s.setFlash(r, "success", "Signed in as "+username)

	dest := s.sessions.PopString(r.Context(), "return_to")
	if dest == "" {
		dest = "/meetings"
	}
	http.Redirect(w, r, dest, http.StatusSeeOther)
}

// handleLogout clears the session.
func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if err := s.sessions.Destroy(r.Context()); err != nil {
		s.log.Warn("session destroy failed", "err", err)
	}
	s.preAuthedUser = "" // also forget boot-time auth so login is required again
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// handleAbout renders the about page (publicly accessible).
func (s *Server) handleAbout(w http.ResponseWriter, r *http.Request) {
	data := struct {
		baseData
		Version string
	}{
		baseData: s.base(r, "About", "about"),
		Version:  Version,
	}
	s.render(w, "about", data)
}

// handleVaultGet renders the vault management page.
func (s *Server) handleVaultGet(w http.ResponseWriter, r *http.Request) {
	if s.vaultFns.List == nil || s.vaultFns.Get == nil {
		s.renderError(w, r, http.StatusNotImplemented, "Vault UI is not configured", errors.New("vault callbacks not wired"))
		return
	}

	entries, err := s.vaultFns.List()
	if err != nil {
		s.renderError(w, r, http.StatusBadGateway, "Failed to load vault entries", err)
		return
	}

	selectedService := strings.TrimSpace(r.URL.Query().Get("service"))
	selected := VaultEntry{}
	if selectedService != "" {
		selected, err = s.vaultFns.Get(selectedService)
		if err != nil {
			s.setFlash(r, "warning", "Could not load selected service: "+err.Error())
			http.Redirect(w, r, "/vault", http.StatusSeeOther)
			return
		}
	}

	data := struct {
		baseData
		Entries  []VaultEntry
		Selected VaultEntry
		Editing  bool
	}{
		baseData: s.base(r, "Vault", "vault"),
		Entries:  entries,
		Selected: selected,
		Editing:  selectedService != "",
	}
	s.render(w, "vault", data)
}

// handleVaultSave creates or updates a vault entry.
func (s *Server) handleVaultSave(w http.ResponseWriter, r *http.Request) {
	if s.vaultFns.Upsert == nil || s.vaultFns.Get == nil {
		s.renderError(w, r, http.StatusNotImplemented, "Vault UI is not configured", errors.New("vault callbacks not wired"))
		return
	}

	service := strings.TrimSpace(r.PostFormValue("service"))
	username := strings.TrimSpace(r.PostFormValue("username"))
	password := r.PostFormValue("password")
	if service == "" || username == "" {
		s.setFlash(r, "error", "Service and username are required.")
		http.Redirect(w, r, "/vault", http.StatusSeeOther)
		return
	}

	if password == "" {
		current, err := s.vaultFns.Get(service)
		if err != nil {
			s.setFlash(r, "error", "Password is required for a new service.")
			http.Redirect(w, r, "/vault?service="+service, http.StatusSeeOther)
			return
		}
		password = current.Password
	}

	if err := s.vaultFns.Upsert(service, username, password); err != nil {
		s.setFlash(r, "error", "Could not save vault entry: "+err.Error())
		http.Redirect(w, r, "/vault?service="+service, http.StatusSeeOther)
		return
	}

	s.setFlash(r, "success", "Saved vault entry for "+service+".")
	http.Redirect(w, r, "/vault?service="+service, http.StatusSeeOther)
}

// handleVaultDelete removes a vault entry.
func (s *Server) handleVaultDelete(w http.ResponseWriter, r *http.Request) {
	if s.vaultFns.Delete == nil {
		s.renderError(w, r, http.StatusNotImplemented, "Vault UI is not configured", errors.New("vault callbacks not wired"))
		return
	}

	service := strings.TrimSpace(r.PostFormValue("service"))
	if service == "" {
		s.setFlash(r, "error", "No vault service selected for deletion.")
		http.Redirect(w, r, "/vault", http.StatusSeeOther)
		return
	}

	if err := s.vaultFns.Delete(service); err != nil {
		s.setFlash(r, "error", "Could not delete vault entry: "+err.Error())
		http.Redirect(w, r, "/vault?service="+service, http.StatusSeeOther)
		return
	}

	s.setFlash(r, "success", "Removed vault entry for "+service+".")
	http.Redirect(w, r, "/vault", http.StatusSeeOther)
}

// handleVaultPassphrase rotates the vault master passphrase.
func (s *Server) handleVaultPassphrase(w http.ResponseWriter, r *http.Request) {
	if s.vaultFns.ChangePassphrase == nil {
		s.renderError(w, r, http.StatusNotImplemented, "Vault UI is not configured", errors.New("vault callbacks not wired"))
		return
	}

	newPass := r.PostFormValue("new_passphrase")
	confirm := r.PostFormValue("confirm_passphrase")
	if newPass == "" {
		s.setFlash(r, "error", "New passphrase cannot be empty.")
		http.Redirect(w, r, "/vault", http.StatusSeeOther)
		return
	}
	if newPass != confirm {
		s.setFlash(r, "error", "Passphrase confirmation does not match.")
		http.Redirect(w, r, "/vault", http.StatusSeeOther)
		return
	}

	if err := s.vaultFns.ChangePassphrase(newPass); err != nil {
		s.setFlash(r, "error", "Could not change vault passphrase: "+err.Error())
		http.Redirect(w, r, "/vault", http.StatusSeeOther)
		return
	}

	s.setFlash(r, "success", "Vault passphrase changed.")
	http.Redirect(w, r, "/vault", http.StatusSeeOther)
}

// handleOffline is the PWA offline fallback page.
func (s *Server) handleOffline(w http.ResponseWriter, r *http.Request) {
	data := struct{ baseData }{baseData: s.base(r, "Offline", "")}
	s.render(w, "offline", data)
}

// handleTCList renders the committees list with optional filter query.
func (s *Server) handleTCList(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	all := portal.AllCommittees()
	filtered := filterCommittees(all, q)
	data := struct {
		baseData
		Committees []portal.Committee
		Query      string
	}{
		baseData:   s.base(r, "Committees", "tc"),
		Committees: filtered,
		Query:      q,
	}
	s.render(w, "tc", data)
}

// handleTCListPartial returns just the filtered table body for HTMX swaps.
func (s *Server) handleTCListPartial(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	filtered := filterCommittees(portal.AllCommittees(), q)
	data := struct {
		Committees []portal.Committee
	}{Committees: filtered}
	if err := s.templates.renderPartial(w, "tc", data); err != nil {
		s.renderError(w, r, http.StatusInternalServerError, "Render error", err)
	}
}

// handleMeetingsList renders the meeting list, filtered by TC / dates / past.
func (s *Server) handleMeetingsList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	tcSpec := strings.TrimSpace(q.Get("tc"))
	recursive := q.Get("recursive") == "true"
	includePast := q.Get("past") == "true"
	startDate := strings.TrimSpace(q.Get("start"))
	endDate := strings.TrimSpace(q.Get("end"))

	meetings, err := s.fetchMeetings(tcSpec, recursive, includePast, startDate, endDate)
	if err != nil {
		s.renderError(w, r, http.StatusBadGateway, "Failed to load meetings", err)
		return
	}

	data := struct {
		baseData
		Meetings      []portal.MeetingListItem
		AllCommittees []portal.Committee
		TCName        string
		Recursive     bool
		IncludePast   bool
		StartDate     string
		EndDate       string
	}{
		baseData:      s.base(r, "Meetings", "meetings"),
		Meetings:      meetings,
		AllCommittees: portal.AllCommittees(),
		TCName:        tcSpec,
		Recursive:     recursive,
		IncludePast:   includePast,
		StartDate:     startDate,
		EndDate:       endDate,
	}
	s.render(w, "meetings", data)
}

// handleMeetingsListPartial returns just the meetings table for HTMX.
func (s *Server) handleMeetingsListPartial(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	meetings, err := s.fetchMeetings(
		q.Get("tc"),
		q.Get("recursive") == "true",
		q.Get("past") == "true",
		q.Get("start"),
		q.Get("end"),
	)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	data := struct {
		Meetings []portal.MeetingListItem
	}{Meetings: meetings}
	if err := s.templates.renderPartial(w, "meetings", data); err != nil {
		s.renderError(w, r, http.StatusInternalServerError, "Render error", err)
	}
}

// fetchMeetings resolves the TC spec and calls the meetings service.
func (s *Server) fetchMeetings(tcSpec string, recursive, includePast bool, startDate, endDate string) ([]portal.MeetingListItem, error) {
	tbids, err := resolveMeetingTBIDs(tcSpec)
	if err != nil {
		return nil, err
	}
	opts := portal.ListMeetingsOptions{
		IncludeChildTbs: recursive,
		IncludePast:     includePast,
		StartDate:       startDate,
		EndDate:         endDate,
	}
	return s.portal.Meetings().ListMeetings(tbids, opts)
}

// resolveMeetingTBIDs resolves the TC spec for meeting listing. Sub-committee
// expansion is left to the server-side IncludeChildTbs flag — the spec is
// never pre-expanded client-side (see internal/portal/meetings.go
// ListMeetings). With an empty spec it falls back to STQ (the project's home
// TC); the portal API requires at least one TBID.
func resolveMeetingTBIDs(tcSpec string) ([]int, error) {
	if tcSpec == "" {
		tbid := portal.LookupCommitteeByName("STQ")
		if tbid == 0 {
			return nil, errors.New("no committee selected and STQ fallback not in registry")
		}
		return []int{tbid}, nil
	}
	tbids, err := portal.ResolveTCs(tcSpec)
	if err != nil {
		return nil, fmt.Errorf("resolving TC %q: %w", tcSpec, err)
	}
	return tbids, nil
}

// handleMeetingDetail renders one meeting with its TDocs.
func (s *Server) handleMeetingDetail(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		s.renderError(w, r, http.StatusBadRequest, "Invalid meeting ID", err)
		return
	}
	tbidStr := r.URL.Query().Get("tbid")
	tbid, _ := strconv.Atoi(tbidStr) // 0 if missing; GetMeeting handles it via Tbs lookup

	meeting, err := s.portal.Meetings().GetMeeting(tbid, id)
	if err != nil {
		s.renderError(w, r, http.StatusBadGateway, "Failed to load meeting", err)
		return
	}

	reg, regErr := s.portal.Meetings().GetRegistration(id)
	regErrText := ""
	if regErr != nil {
		regErrText = regErr.Error()
	}

	defaults := tdocCreateDefaults{
		For: "rbForDiscussion",
	}
	if person, err := s.portal.Meetings().GetPersonData(); err == nil {
		defaults.Source = person.OrgaName
		defaults.MainContact = strings.TrimSpace(person.Firstname + " " + person.Lastname)
	}

	// TDoc list is best-effort — if it fails we still render the meeting page
	// with a warning rather than erroring out the whole view.
	var tdocs []portal.ScrapedTDoc
	var tdocsErr string
	docs, err := s.portal.Documents().ListTDocsForMeeting(meeting.ID)
	if err != nil {
		tdocsErr = err.Error()
	} else {
		tdocs = docs
	}

	data := struct {
		baseData
		Meeting         *portal.MeetingListItem
		Registration    *portal.RegistrationInfo
		RegistrationErr string
		CreateDefaults  tdocCreateDefaults
		TDocs           []portal.ScrapedTDoc
		TDocsError      string
	}{
		baseData:        s.base(r, meeting.Title, "meetings"),
		Meeting:         meeting,
		Registration:    reg,
		RegistrationErr: regErrText,
		CreateDefaults:  defaults,
		TDocs:           tdocs,
		TDocsError:      tdocsErr,
	}
	s.render(w, "meeting_detail", data)
}

// handleMeetingRegister signs the current user up for a meeting.
func (s *Server) handleMeetingRegister(w http.ResponseWriter, r *http.Request) {
	meetingID, tbid, ok := parseMeetingRouteAndTBID(r)
	if !ok {
		s.setFlash(r, "error", "Invalid meeting registration request.")
		http.Redirect(w, r, "/meetings", http.StatusSeeOther)
		return
	}

	registered, err := s.portal.Meetings().RegisterForMeeting(meetingID)
	if err != nil {
		s.setFlash(r, "error", "Could not register for meeting: "+err.Error())
	} else if registered {
		s.setFlash(r, "success", fmt.Sprintf("Registered for meeting %d.", meetingID))
	} else {
		s.setFlash(r, "warning", fmt.Sprintf("Registration for meeting %d did not complete.", meetingID))
	}
	http.Redirect(w, r, meetingDetailURL(meetingID, tbid), http.StatusSeeOther)
}

// handleMeetingUnregister deregisters the current user from a meeting.
func (s *Server) handleMeetingUnregister(w http.ResponseWriter, r *http.Request) {
	meetingID, tbid, ok := parseMeetingRouteAndTBID(r)
	if !ok {
		s.setFlash(r, "error", "Invalid meeting deregistration request.")
		http.Redirect(w, r, "/meetings", http.StatusSeeOther)
		return
	}

	if err := s.portal.Meetings().UnregisterFromMeeting(meetingID, nil); err != nil {
		s.setFlash(r, "error", "Could not deregister from meeting: "+err.Error())
	} else {
		s.setFlash(r, "success", fmt.Sprintf("Deregistered from meeting %d.", meetingID))
	}
	http.Redirect(w, r, meetingDetailURL(meetingID, tbid), http.StatusSeeOther)
}

// handleTDocCreate creates a new contribution for a meeting.
func (s *Server) handleTDocCreate(w http.ResponseWriter, r *http.Request) {
	meetingID, tbid, ok := parseMeetingRouteAndTBID(r)
	if !ok {
		s.setFlash(r, "error", "Invalid TDoc creation request.")
		http.Redirect(w, r, "/meetings", http.StatusSeeOther)
		return
	}

	typeValue, err := strconv.Atoi(r.PostFormValue("type"))
	if err != nil || typeValue == 0 {
		s.setFlash(r, "error", "A valid contribution type is required.")
		http.Redirect(w, r, meetingDetailURL(meetingID, tbid), http.StatusSeeOther)
		return
	}

	title := strings.TrimSpace(r.PostFormValue("title"))
	if title == "" {
		s.setFlash(r, "error", "TDoc title is required.")
		http.Redirect(w, r, meetingDetailURL(meetingID, tbid), http.StatusSeeOther)
		return
	}

	input := portal.TDocCreateInput{
		MeetingID:       meetingID,
		TBID:            tbid,
		Type:            portal.ContributionType(typeValue),
		Title:           title,
		LongName:        strings.TrimSpace(r.PostFormValue("long_name")),
		Source:          strings.TrimSpace(r.PostFormValue("source")),
		SourceType:      strings.TrimSpace(r.PostFormValue("source_type")),
		MainContact:     strings.TrimSpace(r.PostFormValue("main_contact")),
		ContributionFor: firstNonEmpty(strings.TrimSpace(r.PostFormValue("contribution_for")), "rbForDiscussion"),
		Abstract:        strings.TrimSpace(r.PostFormValue("abstract")),
	}

	contribID, uid, err := s.portal.TDocs().CreateTDoc(input)
	if err != nil {
		s.setFlash(r, "error", "Could not create TDoc: "+err.Error())
		http.Redirect(w, r, meetingDetailURL(meetingID, tbid), http.StatusSeeOther)
		return
	}

	s.setFlash(r, "success", fmt.Sprintf("Created TDoc %s (ID %d).", uid, contribID))
	http.Redirect(w, r, fmt.Sprintf("/tdocs/%d?meeting=%d&tbid=%d", contribID, meetingID, tbid), http.StatusSeeOther)
}

// handleTDocManageGet renders the edit/upload page for a contribution.
func (s *Server) handleTDocManageGet(w http.ResponseWriter, r *http.Request) {
	contribID, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		s.renderError(w, r, http.StatusBadRequest, "Invalid contribution ID", err)
		return
	}

	form, err := s.portal.Forms().FetchForm(fmt.Sprintf("https://portal.etsi.org/ngppapp/ContributionCreation.aspx?primarykeys=%d", contribID))
	if err != nil {
		s.renderError(w, r, http.StatusBadGateway, "Failed to load TDoc form", err)
		return
	}

	data := struct {
		baseData
		TDoc      tdocManageData
		MeetingID int
		TBID      int
	}{
		baseData: s.base(r, "Manage TDoc", "meetings"),
		TDoc: tdocManageData{
			ContributionID: contribID,
			UID:            form.GetRawField("hidUID"),
			Title:          form.GetRawField("hidTitle"),
			LongName:       form.GetRawField("hidLongName"),
			Abstract:       form.GetRawField("hidAbstract"),
			Source:         form.GetRawField("hidSource"),
			SourceType:     form.GetRawField("hidSourceType"),
			Status:         form.GetRawField("hidStatusValue"),
			Type:           form.GetRawField("hidddlType"),
			Committee:      form.GetRawField("hndCommunityName"),
			Meeting:        form.GetRawField("hidNewMeetingDetails"),
			MainContact:    form.GetRawField("hidddlMainContact"),
			For:            form.GetRawField("hidContributionFor"),
		},
		MeetingID: parseIntOrZero(r.URL.Query().Get("meeting")),
		TBID:      parseIntOrZero(r.URL.Query().Get("tbid")),
	}
	s.render(w, "tdoc_manage", data)
}

// handleTDocEdit edits contribution metadata.
func (s *Server) handleTDocEdit(w http.ResponseWriter, r *http.Request) {
	contribID, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		s.setFlash(r, "error", "Invalid contribution ID.")
		http.Redirect(w, r, "/meetings", http.StatusSeeOther)
		return
	}

	input := portal.TDocEditInput{
		ContributionID: contribID,
		Title:          strings.TrimSpace(r.PostFormValue("title")),
		Abstract:       strings.TrimSpace(r.PostFormValue("abstract")),
		LongName:       strings.TrimSpace(r.PostFormValue("long_name")),
		Source:         strings.TrimSpace(r.PostFormValue("source")),
		Status:         strings.TrimSpace(r.PostFormValue("status")),
	}

	if input.Title == "" && input.Abstract == "" && input.LongName == "" && input.Source == "" && input.Status == "" {
		s.setFlash(r, "error", "At least one field must be changed.")
		http.Redirect(w, r, r.URL.Path+"?meeting="+r.PostFormValue("meeting")+"&tbid="+r.PostFormValue("tbid"), http.StatusSeeOther)
		return
	}

	if err := s.portal.TDocs().EditTDocProperties(input); err != nil {
		s.setFlash(r, "error", "Could not update TDoc: "+err.Error())
	} else {
		s.setFlash(r, "success", fmt.Sprintf("Updated TDoc %d.", contribID))
	}
	http.Redirect(w, r, r.URL.Path+"?meeting="+r.PostFormValue("meeting")+"&tbid="+r.PostFormValue("tbid"), http.StatusSeeOther)
}

// handleTDocUpload uploads a file to an existing contribution.
func (s *Server) handleTDocUpload(w http.ResponseWriter, r *http.Request) {
	contribID, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		s.setFlash(r, "error", "Invalid contribution ID.")
		http.Redirect(w, r, "/meetings", http.StatusSeeOther)
		return
	}

	file, header, err := r.FormFile("upload_file")
	if err != nil {
		s.setFlash(r, "error", "Choose a file to upload.")
		http.Redirect(w, r, r.URL.Path+"?meeting="+r.PostFormValue("meeting")+"&tbid="+r.PostFormValue("tbid"), http.StatusSeeOther)
		return
	}
	defer file.Close()

	if err := s.portal.TDocs().UploadFile(contribID, header.Filename, file); err != nil {
		s.setFlash(r, "error", "Could not upload file: "+err.Error())
	} else {
		s.setFlash(r, "success", fmt.Sprintf("Uploaded %s to TDoc %d.", header.Filename, contribID))
	}
	http.Redirect(w, r, r.URL.Path+"?meeting="+r.PostFormValue("meeting")+"&tbid="+r.PostFormValue("tbid"), http.StatusSeeOther)
}

// handleDownload streams a TDoc through the authenticated portal client.
func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	uid := chi.URLParam(r, "uid")
	if uid == "" {
		http.Error(w, "missing uid", http.StatusBadRequest)
		return
	}
	body, filename, err := s.portal.Documents().DownloadTDoc(uid)
	if err != nil {
		s.renderError(w, r, http.StatusBadGateway, "Download failed", err)
		return
	}
	if filename == "" {
		filename = "tdoc-" + uid
	}
	w.Header().Set("Content-Disposition", `attachment; filename="`+sanitizeFilename(filename)+`"`)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(body)
}

// --- helpers ------------------------------------------------------------

// render is the shared "render full page or fall through to error page" helper.
func (s *Server) render(w http.ResponseWriter, name string, data any) {
	if err := s.templates.renderPage(w, name, data); err != nil {
		s.log.Error("template render failed", "template", name, "err", err)
		http.Error(w, "template render failed", http.StatusInternalServerError)
	}
}

// renderError shows a friendly error page with the given code/message.
func (s *Server) renderError(w http.ResponseWriter, r *http.Request, code int, message string, cause error) {
	s.log.Warn("request error",
		"path", r.URL.Path, "status", code, "msg", message, "err", cause)
	w.WriteHeader(code)
	detail := ""
	if cause != nil {
		detail = cause.Error()
	}
	data := struct {
		baseData
		Code    int
		Message string
		Detail  string
	}{
		baseData: s.base(r, "Error", ""),
		Code:     code,
		Message:  message,
		Detail:   detail,
	}
	if err := s.templates.renderPage(w, "error", data); err != nil {
		// Last resort: plain text. Don't swallow the original error.
		http.Error(w, fmt.Sprintf("%d %s: %s", code, message, detail), code)
	}
}

func filterCommittees(in []portal.Committee, q string) []portal.Committee {
	out := make([]portal.Committee, 0, len(in))
	if q == "" {
		out = append(out, in...)
	} else {
		q = strings.ToLower(q)
		for _, c := range in {
			if strings.Contains(strings.ToLower(c.Name), q) ||
				strings.Contains(strings.ToLower(c.Desc), q) {
				out = append(out, c)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func sanitizeFilename(name string) string {
	// Strip path separators and quote chars from a Content-Disposition value.
	rep := strings.NewReplacer(`"`, `_`, `\`, `_`, `/`, `_`, "\r", "_", "\n", "_")
	return rep.Replace(name)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func parseMeetingRouteAndTBID(r *http.Request) (int, int, bool) {
	meetingID, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		return 0, 0, false
	}
	tbid := parseIntOrZero(r.PostFormValue("tbid"))
	return meetingID, tbid, true
}

func meetingDetailURL(meetingID, tbid int) string {
	if tbid > 0 {
		return fmt.Sprintf("/meetings/%d?tbid=%d", meetingID, tbid)
	}
	return fmt.Sprintf("/meetings/%d", meetingID)
}

func parseIntOrZero(v string) int {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return 0
	}
	return n
}

// keep debug.ReadBuildInfo available for the about page's Version fallback
// even if Version is the link-time default. Currently unused but kept so we
// don't drop the dependency if a follow-up wires it in.
var _ = debug.ReadBuildInfo
