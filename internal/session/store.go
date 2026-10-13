// Package session provides persistent cookie storage so the tool doesn't
// need to re-authenticate on every invocation.
//
// Cookies are stored as JSON at `<profile config dir>/session.json`, where the
// config directory is resolved by internal/config. The file holds auth tickets,
// so it is written 0600 inside a 0700 directory.
package session

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"time"

	"forge.etsi.org/reimes/etsi-portal-tool/internal/config"
)

// Store manages persistent session cookies.
type Store struct {
	path string
}

// NewStore creates a session store at `<profile config dir>/session.json`.
// Each profile keeps its own session, so two accounts stay logged in at once.
func NewStore(profile string) (*Store, error) {
	path, err := config.File(profile, "session.json")
	if err != nil {
		return nil, fmt.Errorf("resolving session path: %w", err)
	}
	return &Store{path: path}, nil
}

// etsiSSODomain is the domain the portal login spans: one session authenticates
// portal.etsi.org AND docbox.etsi.org (the only two hosts the tool speaks to).
// Go's cookiejar never reports Domain on the cookies it returns, so a session
// saved through jar.Cookies() loses its domain and comes back host-only for
// portal.etsi.org — restored sessions were then refused by docbox even though
// the identical in-memory session (a fresh login) worked. Both Save and Load pin
// the SSO scope explicitly; the load-side backfill also repairs session files
// written before this existed.
const etsiSSODomain = ".etsi.org"

// docboxBase is the second host of the SSO domain; a session file must carry its
// cookies too (the download payloads live there).
const docboxBase = "https://docbox.etsi.org"

// cookieEntry is a serializable cookie representation.
type cookieEntry struct {
	Name     string    `json:"name"`
	Value    string    `json:"value"`
	Domain   string    `json:"domain,omitempty"`
	Path     string    `json:"path,omitempty"`
	Expires  time.Time `json:"expires,omitempty"`
	Secure   bool      `json:"secure,omitempty"`
	HttpOnly bool      `json:"httpOnly,omitempty"`
}

// Save serialises the session's cookies to the session file, collecting them from
// both hosts of the SSO domain so a docbox-issued cookie survives a restart too.
func (s *Store) Save(jar http.CookieJar, portalURL string) error {
	u, err := url.Parse(portalURL)
	if err != nil {
		return err
	}
	docboxURL, err := url.Parse(docboxBase)
	if err != nil {
		return err
	}

	type key struct{ name, domain string }
	seen := map[key]bool{}
	var entries []cookieEntry
	for _, host := range []*url.URL{u, docboxURL} {
		for _, c := range jar.Cookies(host) {
			k := key{c.Name, c.Domain}
			if seen[k] {
				continue
			}
			seen[k] = true
			entry := cookieEntry{
				Name:     c.Name,
				Value:    c.Value,
				Domain:   c.Domain,
				Path:     c.Path,
				Secure:   c.Secure,
				HttpOnly: c.HttpOnly,
			}
			// The jar reports neither Domain nor Path, so pin the SSO scope here:
			// a cookie without a domain must not come back host-only, or docbox
			// refuses the restored session.
			if entry.Domain == "" {
				entry.Domain = etsiSSODomain
			}
			if entry.Path == "" {
				entry.Path = "/"
			}
			entries = append(entries, entry)
		}
	}
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, data, 0600)
}

// Load reads cookies from the session file and populates the jar.
// Returns nil if no session file exists (not an error).
func (s *Store) Load(jar http.CookieJar, portalURL string) error {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // No saved session — fine
		}
		return err
	}
	var entries []cookieEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return fmt.Errorf("parsing session file: %w", err)
	}

	u, err := url.Parse(portalURL)
	if err != nil {
		return err
	}

	cookies := make([]*http.Cookie, len(entries))
	for i, e := range entries {
		domain, path := e.Domain, e.Path
		if domain == "" {
			domain = etsiSSODomain // legacy session files: scope host-less cookies to the SSO domain
		}
		if path == "" {
			path = "/"
		}
		cookies[i] = &http.Cookie{
			Name:     e.Name,
			Value:    e.Value,
			Domain:   domain,
			Path:     path,
			Secure:   e.Secure,
			HttpOnly: e.HttpOnly,
		}
	}
	jar.SetCookies(u, cookies)
	return nil
}

// Clear removes the session file.
func (s *Store) Clear() error {
	err := os.Remove(s.path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// Exists returns true if a session file exists.
func (s *Store) Exists() bool {
	_, err := os.Stat(s.path)
	return err == nil
}
