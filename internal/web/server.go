// Package web hosts the local web GUI (M4) for etsi-portal-tool.
//
// It wraps the existing internal/portal client behind an HTTP server using:
//   - go-chi/chi/v5 router
//   - html/template-based views (PicoCSS shell + HTMX partials)
//   - alexedwards/scs/v2 cookie session manager
//   - gorilla/csrf for form CSRF tokens
//
// The server is intended for local, single-user use on the loopback interface
// (127.0.0.1). Binding to a public interface is opt-in via Options.AllowPublic
// and produces a startup warning; do NOT expose this server to the LAN/internet
// without putting it behind a reverse proxy with proper authentication.
package web

import (
	"crypto/rand"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/jr2804/etsi-portal-tool/internal/portal"

	"github.com/alexedwards/scs/v2"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/gorilla/csrf"
)

//go:embed all:static
var staticFS embed.FS

// all: keeps the _partial_*.html files, which embed's directory pattern would
// otherwise exclude (names starting with "_").
//
//go:embed all:templates
var templatesFS embed.FS

// Version is the build-time version string; overridden at link time via
// -ldflags "-X github.com/jr2804/etsi-portal-tool/internal/web.Version=…".
var Version = "dev"

// Options configures a Server.
type Options struct {
	// Addr is the listen address, e.g. "127.0.0.1:8080".
	Addr string

	// AllowPublic must be true for non-loopback bind addresses. Otherwise the
	// server refuses to start.
	AllowPublic bool

	// Logger is the structured logger; if nil, slog.Default() is used.
	Logger *slog.Logger
}

// Server is the M4 web GUI HTTP server.
type Server struct {
	portal        *portal.Client
	templates     *templates
	sessions      *scs.SessionManager
	csrfKey       []byte
	opts          Options
	log           *slog.Logger
	loginFn       LoginFunc // injected by SetLoginFunc; may be nil
	vaultFns      VaultCallbacks
	searchFn      SearchFunc      // injected by SetSearchFunc; nil = the portal client's search
	specFn        SpecSearchFunc  // injected by SetSpecSearchFunc; nil = the portal client's search
	specFiltersFn SpecFiltersFunc // injected by SetSpecFiltersFunc; nil = the portal client's vocabulary
	draftFn       DraftFunc       // injected by SetDraftFunc; nil = the portal client's download
	preAuthedUser string          // set by SetPreAuthenticated when boot-time auth succeeded
}

// New constructs a Server. The portal.Client must be non-nil; it provides the
// data layer that all read handlers proxy through.
func New(p *portal.Client, opts Options) (*Server, error) {
	if p == nil {
		return nil, errors.New("web.New: portal client is nil")
	}
	if opts.Addr == "" {
		opts.Addr = "127.0.0.1:8080"
	}

	if err := validateBindAddr(opts.Addr, opts.AllowPublic); err != nil {
		return nil, err
	}

	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}

	tpls, err := loadTemplates()
	if err != nil {
		return nil, fmt.Errorf("loading templates: %w", err)
	}

	// Session manager: in-memory store (default), cookie name "etsi_web_session",
	// 24h lifetime, HttpOnly. Secure=false because the local-only server runs
	// over plain HTTP; if TLS is later added, flip this to true.
	sm := scs.New()
	sm.Lifetime = 24 * time.Hour
	sm.IdleTimeout = 2 * time.Hour
	sm.Cookie.Name = "etsi_web_session"
	sm.Cookie.HttpOnly = true
	sm.Cookie.SameSite = http.SameSiteStrictMode
	sm.Cookie.Secure = false
	sm.Cookie.Path = "/"

	// CSRF key: random per process. This means form submissions don't survive
	// a server restart, which is acceptable for a local dev tool.
	csrfKey := make([]byte, 32)
	if _, err := rand.Read(csrfKey); err != nil {
		return nil, fmt.Errorf("generating CSRF key: %w", err)
	}

	return &Server{
		portal:    p,
		templates: tpls,
		sessions:  sm,
		csrfKey:   csrfKey,
		opts:      opts,
		log:       logger,
	}, nil
}

// validateBindAddr enforces the loopback-only default. To bind a public
// interface, callers must opt in via Options.AllowPublic.
func validateBindAddr(addr string, allowPublic bool) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("invalid bind address %q: %w", addr, err)
	}
	if allowPublic {
		return nil
	}
	if host == "" {
		return fmt.Errorf("bind address must be loopback (got empty host); use --bind-public to override")
	}
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return nil
	}
	ip := net.ParseIP(host)
	if ip != nil && ip.IsLoopback() {
		return nil
	}
	return fmt.Errorf("refusing to bind to non-loopback address %q without --bind-public", addr)
}

// Handler builds the chi router with all middleware wired up. It is exported
// for testing — callers in main code should use ListenAndServe.
func (s *Server) Handler() http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(slogRequestLogger(s.log))
	r.Use(middleware.Recoverer)
	r.Use(securityHeaders)

	// Static and PWA assets — no session, no CSRF.
	staticSub, err := fs.Sub(staticFS, "static")
	if err != nil {
		// Embedded FS — this should never fail in production.
		panic(fmt.Sprintf("embed sub fs failed: %v", err))
	}
	r.Handle("/static/*", http.StripPrefix("/static/", cacheStatic(http.FileServer(http.FS(staticSub)))))
	r.Get("/manifest.webmanifest", serveEmbedFile(staticSub, "manifest.webmanifest", "application/manifest+json"))
	r.Get("/sw.js", serveEmbedFile(staticSub, "sw.js", "application/javascript"))
	r.Get("/favicon.ico", serveEmbedFile(staticSub, "icons/favicon.png", "image/png"))

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	// Everything else gets sessions + CSRF.
	r.Group(func(r chi.Router) {
		r.Use(s.sessions.LoadAndSave)
		r.Use(csrf.Protect(
			s.csrfKey,
			csrf.Secure(false), // local HTTP only; flip when TLS added
			csrf.Path("/"),
			csrf.SameSite(csrf.SameSiteStrictMode),
		))

		r.Get("/", s.handleHome)
		r.Get("/login", s.handleLoginGet)
		r.Post("/login", s.handleLoginPost)
		r.Post("/logout", s.handleLogout)
		r.Get("/about", s.handleAbout)
		r.Get("/offline", s.handleOffline)

		// Authenticated read views.
		r.Group(func(r chi.Router) {
			r.Use(s.requireAuth)
			r.Get("/vault", s.handleVaultGet)
			r.Post("/vault/save", s.handleVaultSave)
			r.Post("/vault/delete", s.handleVaultDelete)
			r.Post("/vault/passphrase", s.handleVaultPassphrase)
			r.Get("/tc", s.handleTCList)
			r.Get("/tc/partials/list", s.handleTCListPartial)
			r.Get("/meetings", s.handleMeetingsList)
			r.Get("/meetings/partials/list", s.handleMeetingsListPartial)
			r.Get("/meetings/{id}", s.handleMeetingDetail)
			r.Post("/meetings/{id}/register", s.handleMeetingRegister)
			r.Post("/meetings/{id}/unregister", s.handleMeetingUnregister)
			r.Post("/meetings/{id}/tdocs/create", s.handleTDocCreate)
			r.Get("/tdocs/{id}", s.handleTDocManageGet)
			r.Post("/tdocs/{id}/edit", s.handleTDocEdit)
			r.Post("/tdocs/{id}/upload", s.handleTDocUpload)
			r.Get("/download/{uid}", s.handleDownload)
			r.Get("/search", s.handleSearch)
			r.Get("/search/partials/results", s.handleSearchPartial)
			r.Get("/standards", s.handleStandards)
			r.Get("/standards/partials/results", s.handleStandardsPartial)
			r.Get("/standards/draft/{wki}", s.handleWorkItemDraft)
		})
	})

	return r
}

// ListenAndServe starts the HTTP server, blocking until the listener errors.
func (s *Server) ListenAndServe() error {
	srv := &http.Server{
		Addr:              s.opts.Addr,
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      0, // streaming downloads need this unbounded
		IdleTimeout:       120 * time.Second,
	}
	s.log.Info("web server listening", "addr", s.opts.Addr, "url", "http://"+s.opts.Addr)
	return srv.ListenAndServe()
}

// --- middleware helpers -------------------------------------------------

// slogRequestLogger logs each request at INFO; matches chi's middleware.Logger
// shape but uses slog so format matches the rest of the binary.
func slogRequestLogger(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)
			log.Info("http",
				"method", r.Method,
				"path", r.URL.Path,
				"status", ww.Status(),
				"bytes", ww.BytesWritten(),
				"dur_ms", time.Since(start).Milliseconds(),
				"req_id", middleware.GetReqID(r.Context()),
			)
		})
	}
}

// securityHeaders sets a small, conservative set of security response headers.
// CSP is intentionally permissive for inline styles (PicoCSS uses none, but
// :host attributes from HTMX can trigger noise) but blocks third-party scripts.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Permissions-Policy", "geolocation=(), camera=(), microphone=()")
		// CSP: self only. HTMX swaps inline event handlers via hx-* attributes,
		// which are HTML attributes and not blocked by script-src.
		h.Set("Content-Security-Policy",
			"default-src 'self'; "+
				"script-src 'self'; "+
				"style-src 'self' 'unsafe-inline'; "+
				"img-src 'self' data:; "+
				"connect-src 'self'; "+
				"manifest-src 'self'; "+
				"frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

// cacheStatic adds a long-lived cache header for /static/*. Vendored libraries
// are versioned by path so this is safe; for app.css/app.js a deploy reloads
// the page anyway. Keep the TTL modest (1h) to allow iterations.
func cacheStatic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=3600")
		next.ServeHTTP(w, r)
	})
}

// serveEmbedFile returns a handler that serves a single file from the given
// fs.FS with the supplied Content-Type.
func serveEmbedFile(fsys fs.FS, name, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f, err := fsys.Open(name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			http.Error(w, "stat: "+err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", contentType)
		http.ServeContent(w, r, name, info.ModTime(), f.(interface {
			Seek(int64, int) (int64, error)
			Read([]byte) (int, error)
		}))
	}
}

// --- session helpers ----------------------------------------------------

const (
	sessKeyAuthed   = "authenticated"
	sessKeyUser     = "username"
	sessKeyFlash    = "flash"
	sessKeyFlashKnd = "flash_kind"
)

// requireAuth blocks unauthenticated requests by redirecting to /login.
func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.sessions.GetBool(r.Context(), sessKeyAuthed) {
			// Preserve the requested path so we can return after login.
			s.sessions.Put(r.Context(), "return_to", r.URL.RequestURI())
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// currentUser returns the username stored in session, or empty.
func (s *Server) currentUser(r *http.Request) string {
	return s.sessions.GetString(r.Context(), sessKeyUser)
}

// popFlash pulls a flash message + kind from the session (one-shot).
func (s *Server) popFlash(r *http.Request) (msg, kind string) {
	msg = s.sessions.PopString(r.Context(), sessKeyFlash)
	kind = s.sessions.PopString(r.Context(), sessKeyFlashKnd)
	return
}

// setFlash stashes a one-shot message for the next page render.
func (s *Server) setFlash(r *http.Request, kind, msg string) {
	s.sessions.Put(r.Context(), sessKeyFlash, msg)
	s.sessions.Put(r.Context(), sessKeyFlashKnd, "article "+kindClass(kind))
}

func kindClass(k string) string {
	switch strings.ToLower(k) {
	case "success", "warning", "error":
		return strings.ToLower(k)
	default:
		return ""
	}
}
