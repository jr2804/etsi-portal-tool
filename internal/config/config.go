// Package config resolves the tool's per-user configuration directory.
//
// One directory holds the credential vault and the cached session:
// vault.enc, session.json, and the optional config file.
//
// Resolution order (first non-empty wins):
//
//  1. $ETSI_PORTAL_TOOL_HOME — explicit override, any platform
//  2. $XDG_CONFIG_HOME/etsi-portal-tool — when XDG_CONFIG_HOME is set
//  3. ~/.config/etsi-portal-tool — Linux, and the documented default everywhere
//  4. os.UserConfigDir()/etsi-portal-tool — Windows (%AppData%), macOS
//     (~/Library/Application Support), only when ~ cannot be determined
//
// The directory is created on demand with 0700 permissions; the files inside
// are written 0600 by their owners (the vault and the session store hold
// credentials and auth tickets).
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// EnvHome overrides the configuration directory on every platform. Useful on
// Windows/CI where the default location is inconvenient to reach.
const EnvHome = "ETSI_PORTAL_TOOL_HOME"

// DirName is the directory name under the platform config root.
const DirName = "etsi-portal-tool"

// SettingsFile is the optional per-user settings file inside Dir() (JSON).
const SettingsFile = "config.json"

// Settings holds non-secret per-user defaults. Empty fields mean "not
// configured" — callers must not invent a value.
type Settings struct {
	// Source is the organisation credited as the source of a new TDoc.
	Source string `json:"source"`
	// Contact is the main contact person for a new TDoc.
	Contact string `json:"contact"`
}

// Load reads Settings from Dir()/config.json. A missing file is not an error:
// the zero Settings is returned so callers fall through to their own defaults.
func Load() (Settings, error) {
	path, err := File(SettingsFile)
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
func SettingsPath() string {
	path, err := File(SettingsFile)
	if err != nil {
		return SettingsFile
	}
	return path
}

// Dir returns the configuration directory, creating it (0700) if needed.
func Dir() (string, error) {
	dir, err := resolveDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", fmt.Errorf("creating config dir %s: %w", dir, err)
	}
	return dir, nil
}

// File returns the path of name inside the configuration directory, creating
// the directory (0700) if needed.
func File(name string) (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, name), nil
}

func resolveDir() (string, error) {
	if p := os.Getenv(EnvHome); p != "" {
		return p, nil
	}
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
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
