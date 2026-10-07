package config

import (
	"os"
	"path/filepath"
	"testing"
)

// The download cache root is the same layout on every platform, and the
// ETSI_PORTAL_TOOL_HOME override (tests, sandboxes) moves it under that root so
// a sandbox never writes into the real user cache.
func TestCacheRoot(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skipf("no home directory: %v", err)
	}

	t.Run("home override wins", func(t *testing.T) {
		t.Setenv(EnvHome, filepath.Join("sandbox", "state"))
		t.Setenv("XDG_CACHE_HOME", filepath.Join("xdg", "cache"))
		got, err := CacheRoot()
		if err != nil {
			t.Fatalf("CacheRoot: %v", err)
		}
		want := filepath.Join("sandbox", "state", "cache")
		if got != want {
			t.Errorf("CacheRoot = %q, want %q", got, want)
		}
	})

	t.Run("xdg cache home", func(t *testing.T) {
		t.Setenv(EnvHome, "")
		t.Setenv("XDG_CACHE_HOME", filepath.Join("xdg", "cache"))
		got, err := CacheRoot()
		if err != nil {
			t.Fatalf("CacheRoot: %v", err)
		}
		want := filepath.Join("xdg", "cache", DirName)
		if got != want {
			t.Errorf("CacheRoot = %q, want %q", got, want)
		}
	})

	t.Run("default is ~/.cache", func(t *testing.T) {
		t.Setenv(EnvHome, "")
		t.Setenv("XDG_CACHE_HOME", "")
		got, err := CacheRoot()
		if err != nil {
			t.Fatalf("CacheRoot: %v", err)
		}
		want := filepath.Join(home, ".cache", DirName)
		if got != want {
			t.Errorf("CacheRoot = %q, want %q", got, want)
		}
	})
}
