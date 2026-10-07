// Package config resolves the tool's per-user, per-profile configuration
// directory.
//
// Layout — identical on every platform, one directory per profile:
//
//	<config root>/etsi-portal-tool/
//	├── <profile>/               (selected by -p / $ETSI_PORTAL_TOOL_PROFILE; NO implicit default)
//	│   ├── vault.enc            (0600, internal/vault)
//	│   ├── session.json         (0600, internal/session)
//	│   └── config.json          (0600, optional, Settings)
//	└── stq/
//	    └── ...
//
// The profile is a directory component, never a filename fragment, and is
// validated by ValidateProfile before use. There is NO implicit default: the
// OS / Windows login name is never used as a profile. ETSI assigns login
// names that have no relation to the local account, so silently picking the
// OS login would leak a personal identity into the vault directory name and
// mask the fact that the user never chose one. A command run without an
// explicit profile fails with an actionable error pointing at -p and
// $ETSI_PORTAL_TOOL_PROFILE.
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
	"path/filepath"
	"regexp"
	"strings"
)

// EnvHome overrides the configuration directory on every platform. Useful on
// Windows/CI where the default location is inconvenient to reach.
const EnvHome = "ETSI_PORTAL_TOOL_HOME"

// DirName is the directory name under the platform config root.
const DirName = "etsi-portal-tool"

// DefaultProfile is the literal profile name "default", used as the directory
// name when a caller chooses "default" explicitly. It is NOT an implicit
// default — see DefaultProfileName.
const DefaultProfile = "default"

// EnvProfile selects the profile (after the -p/--profile flag). Useful for CI
// and headless use, where passing a flag to every invocation is awkward.
const EnvProfile = "ETSI_PORTAL_TOOL_PROFILE"

// SettingsFile is the optional per-profile settings file (JSON).
const SettingsFile = "config.json"

// EnvTDocSource supplies the TDoc source organisation when the caller's
// flag is omitted.
const EnvTDocSource = "ETSI_SOURCE"

// EnvTDocContact supplies the TDoc main contact when the caller's flag is
// omitted.
const EnvTDocContact = "ETSI_CONTACT"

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

// DefaultProfileName returns the profile to use when none is selected. It is
// intentionally empty: the OS / Windows login name is NOT a safe implicit
// default (ETSI login names have no relation to the local account, and
// silently picking the OS login would mask the fact that the user never chose
// a profile). Callers must resolve an explicit profile via the -p/--profile
// flag or $ETSI_PORTAL_TOOL_PROFILE before reaching the filesystem; this
// function exists so the CLI has a single hook for "no profile set".
func DefaultProfileName() string {
	return ""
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

// ResolveTDocIdentity resolves the source organisation and main contact for a
// new TDoc, in order: the explicit flag value, the environment variable
// (EnvTDocSource / EnvTDocContact), then the profile's settings file.
//
// There is deliberately no built-in default — falling back to a hardcoded
// organisation or person would attribute a contribution to whoever wrote the
// binary. An unresolved value is an error.
func ResolveTDocIdentity(profile, flagSource, flagContact string) (string, string, error) {
	settings, err := Load(profile)
	if err != nil {
		return "", "", err
	}

	source := firstNonEmpty(flagSource, os.Getenv(EnvTDocSource), settings.Source)
	contact := firstNonEmpty(flagContact, os.Getenv(EnvTDocContact), settings.Contact)

	switch {
	case source == "":
		return "", "", fmt.Errorf(
			"no source organisation: pass --source, set %s, or add \"source\" to %s",
			EnvTDocSource, SettingsPath(profile))
	case contact == "":
		return "", "", fmt.Errorf(
			"no main contact: pass --contact, set %s, or add \"contact\" to %s",
			EnvTDocContact, SettingsPath(profile))
	}
	return source, contact, nil
}

// CacheRoot returns the download cache root. Like Dir, the layout is the same
// on every platform:
//
//   - $ETSI_PORTAL_TOOL_HOME/cache when that override is set (tests, sandboxes);
//   - $XDG_CACHE_HOME/etsi-portal-tool when XDG_CACHE_HOME is set;
//   - $HOME/.cache/etsi-portal-tool otherwise.
//
// It does not create the directory; callers create only the subdirectories
// they actually write into.
func CacheRoot() (string, error) {
	if p := strings.TrimSpace(os.Getenv(EnvHome)); p != "" {
		return filepath.Join(p, "cache"), nil
	}
	if xdg := strings.TrimSpace(os.Getenv("XDG_CACHE_HOME")); xdg != "" {
		return filepath.Join(xdg, DirName), nil
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".cache", DirName), nil
	}
	// Last resort: the platform-native cache root (Windows %LocalAppData%,
	// macOS ~/Library/Caches). Reached only when the home directory cannot be
	// determined.
	root, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("cannot determine cache directory: %w", err)
	}
	return filepath.Join(root, DirName), nil
}

// firstNonEmpty returns the first non-blank argument, or "".
func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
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
