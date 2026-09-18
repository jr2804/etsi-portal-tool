// Package config resolves the tool's per-user, per-profile configuration
// directory.
//
// Layout — identical on every platform, one directory per profile:
//
//	<config root>/etsi-portal-tool/
//	├── default/                 (the profile used when none is selected)
//	│   ├── vault.enc            (0600, internal/vault)
//	│   ├── session.json         (0600, internal/session)
//	│   └── config.json          (0600, optional, Settings)
//	└── stq/
//	    └── ...
//
// The profile is a directory component, never a filename fragment, and is
// validated by ValidateProfile before use.
//
// Config root resolution (first non-empty wins):
//
//  1. $ETSI_PORTAL_TOOL_HOME — explicit override, any platform
//  2. $XDG_CONFIG_HOME/etsi-portal-tool — when XDG_CONFIG_HOME is set
//  3. ~/.config/etsi-portal-tool — Linux, and the documented default everywhere
//  4. os.UserConfigDir()/etsi-portal-tool — Windows (%AppData%), macOS
//     (~/Library/Application Support), only when ~ cannot be determined
//
// The profile directory is created on demand with 0700 permissions; the files
// inside are written 0600 by their owners (the vault and the session store hold
// credentials and auth tickets).
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"strings"
)

// EnvHome overrides the configuration directory on every platform. Useful on
// Windows/CI where the default location is inconvenient to reach.
const EnvHome = "ETSI_PORTAL_TOOL_HOME"

// DirName is the directory name under the platform config root.
const DirName = "etsi-portal-tool"

// DefaultProfile is the profile used when neither the -p flag, EnvProfile, nor
// the OS login name yields a usable name.
const DefaultProfile = "default"

// EnvProfile selects the profile (after the -p/--profile flag). Useful for CI
// and headless use, where passing a flag to every invocation is awkward.
const EnvProfile = "ETSI_PORTAL_TOOL_PROFILE"

// SettingsFile is the optional per-profile settings file (JSON).
const SettingsFile = "config.json"

// Settings holds non-secret per-profile defaults. Empty fields mean "not
// configured" — callers must not invent a value.
type Settings struct {
	// Source is the organisation credited as the source of a new TDoc.
	Source string `json:"source"`
	// Contact is the main contact person for a new TDoc.
	Contact string `json:"contact"`
}

// profileRE constrains a profile name to a single safe directory component:
// it must start alphanumerically (which alone rules out "." and "..") and may
// contain only [A-Za-z0-9._-]. Separators cannot appear, so a profile can never
// escape its directory.
var profileRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// maxProfileLen keeps the name a sane directory component.
const maxProfileLen = 64

// DefaultProfileName returns the profile to use when none is selected: the OS
// login name, sanitized into a valid profile name. Falls back to DefaultProfile
// when the login name cannot be determined or cannot be made valid.
func DefaultProfileName() string {
	return ProfileNameFromLogin(CurrentLoginName())
}

// CurrentLoginName returns the operating system login name, falling back to
// $USER / $USERNAME (which is what is typically available in containers and CI
// images that have no passwd entry).
func CurrentLoginName() string {
	if u, err := user.Current(); err == nil && u.Username != "" {
		return u.Username
	}
	if n := strings.TrimSpace(os.Getenv("USER")); n != "" {
		return n
	}
	return strings.TrimSpace(os.Getenv("USERNAME"))
}

// ProfileNameFromLogin turns an arbitrary login name into a valid profile name.
// Returns DefaultProfile if the result would not be valid.
func ProfileNameFromLogin(login string) string {
	// Windows reports "DOMAIN\user" (or "MACHINE\user"); keep the user part.
	if i := strings.LastIndexAny(login, `\/`); i >= 0 {
		login = login[i+1:]
	}

	var b strings.Builder
	for _, r := range login {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
			r == '.', r == '_', r == '-':
			b.WriteRune(r)
		default:
			// Replace rather than drop: "jan@corp" and "jan+corp" are
			// different people and must not collapse into one profile.
			b.WriteByte('-')
		}
	}

	// A profile must start alphanumerically; this also rules out "." and "..".
	s := strings.TrimLeft(b.String(), "._-")
	if len(s) > maxProfileLen {
		s = s[:maxProfileLen]
	}
	if ValidateProfile(s) != nil {
		return DefaultProfile
	}
	return s
}

// ValidateProfile reports whether profile may be used as a directory component.
func ValidateProfile(profile string) error {
	switch {
	case profile == "":
		return errors.New("profile name is empty")
	case len(profile) > maxProfileLen:
		return fmt.Errorf("profile name %q is longer than %d characters", profile, maxProfileLen)
	case !profileRE.MatchString(profile):
		return fmt.Errorf("invalid profile name %q: use letters, digits, '.', '_' or '-', starting with a letter or digit", profile)
	}
	return nil
}

// Dir returns the directory for profile, creating it (0700) if needed.
func Dir(profile string) (string, error) {
	if err := ValidateProfile(profile); err != nil {
		return "", err
	}
	root, err := resolveRoot()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, profile)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", fmt.Errorf("creating config dir %s: %w", dir, err)
	}
	return dir, nil
}

// File returns the path of name inside profile's directory, creating the
// directory (0700) if needed.
func File(profile, name string) (string, error) {
	dir, err := Dir(profile)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, name), nil
}

// Load reads Settings from Dir(profile)/config.json. A missing file is not an
// error: the zero Settings is returned so callers fall through to their own
// defaults.
func Load(profile string) (Settings, error) {
	path, err := File(profile, SettingsFile)
	if err != nil {
		return Settings{}, err
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Settings{}, nil
	}
	if err != nil {
		return Settings{}, fmt.Errorf("reading %s: %w", path, err)
	}
	var s Settings
	if err := json.Unmarshal(raw, &s); err != nil {
		return Settings{}, fmt.Errorf("parsing %s: %w", path, err)
	}
	return s, nil
}

// SettingsPath returns the path Load reads, for use in error messages.
func SettingsPath(profile string) string {
	path, err := File(profile, SettingsFile)
	if err != nil {
		return SettingsFile
	}
	return path
}

func resolveRoot() (string, error) {
	if p := strings.TrimSpace(os.Getenv(EnvHome)); p != "" {
		return p, nil
	}
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(xdg, DirName), nil
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".config", DirName), nil
	}
	// Last resort: the platform-native config root (Windows %AppData%,
	// macOS ~/Library/Application Support). Reached only when the home
	// directory cannot be determined.
	root, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolving config dir (%s, XDG_CONFIG_HOME and home dir all unavailable): %w", EnvHome, err)
	}
	return filepath.Join(root, DirName), nil
}
