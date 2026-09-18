package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDirOverrideWins(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(EnvHome, dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(t.TempDir(), "xdg"))

	got, err := Dir()
	if err != nil {
		t.Fatalf("Dir: %v", err)
	}
	if got != dir {
		t.Errorf("Dir = %q, want %q (%s must win)", got, dir, EnvHome)
	}
}

func TestDirXDGConfigHome(t *testing.T) {
	t.Setenv(EnvHome, "")
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)

	got, err := Dir()
	if err != nil {
		t.Fatalf("Dir: %v", err)
	}
	if want := filepath.Join(xdg, DirName); got != want {
		t.Errorf("Dir = %q, want %q", got, want)
	}
}

// The cross-platform contract: with no overrides the directory is
// ~/.config/etsi-portal-tool on every OS — Windows included, rather than
// the deeper %AppData% that os.UserConfigDir() would pick.
func TestDirDefaultIsDotConfigOnEveryPlatform(t *testing.T) {
	t.Setenv(EnvHome, "")
	t.Setenv("XDG_CONFIG_HOME", "")

	got, err := Dir()
	if err != nil {
		t.Fatalf("Dir: %v", err)
	}
	want := filepath.Join(".config", DirName)
	if !strings.HasSuffix(got, want) {
		t.Errorf("Dir = %q, want it to end with %q", got, want)
	}
	if !filepath.IsAbs(got) {
		t.Errorf("Dir = %q, want an absolute path", got)
	}
	if strings.Contains(got, "AppData") || strings.Contains(got, "Application Support") {
		t.Errorf("Dir = %q, want the ~/.config layout, not the platform-native root", got)
	}
}

func TestDirCreatesWith0700(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not report POSIX mode bits")
	}
	dir := filepath.Join(t.TempDir(), "nested", DirName)
	t.Setenv(EnvHome, dir)

	got, err := Dir()
	if err != nil {
		t.Fatalf("Dir: %v", err)
	}
	fi, err := os.Stat(got)
	if err != nil {
		t.Fatalf("stat %s: %v", got, err)
	}
	if perm := fi.Mode().Perm(); perm != 0700 {
		t.Errorf("mode = %o, want 0700 (holds vault.enc and session.json)", perm)
	}
}

func TestFileJoinsIntoDir(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(EnvHome, dir)

	got, err := File("session.json")
	if err != nil {
		t.Fatalf("File: %v", err)
	}
	if want := filepath.Join(dir, "session.json"); got != want {
		t.Errorf("File = %q, want %q", got, want)
	}
}
