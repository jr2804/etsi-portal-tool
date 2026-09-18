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

	got, err := Dir(DefaultProfile)
	if err != nil {
		t.Fatalf("Dir: %v", err)
	}
	if want := filepath.Join(dir, DefaultProfile); got != want {
		t.Errorf("Dir = %q, want %q (%s must win)", got, want, EnvHome)
	}
}

func TestDirXDGConfigHome(t *testing.T) {
	t.Setenv(EnvHome, "")
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)

	got, err := Dir(DefaultProfile)
	if err != nil {
		t.Fatalf("Dir: %v", err)
	}
	if want := filepath.Join(xdg, DirName, DefaultProfile); got != want {
		t.Errorf("Dir = %q, want %q", got, want)
	}
}

// The cross-platform contract: with no overrides the directory is
// ~/.config/etsi-portal-tool/<profile> on every OS — Windows included, rather
// than the deeper %AppData% that os.UserConfigDir() would pick.
func TestDirDefaultIsDotConfigOnEveryPlatform(t *testing.T) {
	t.Setenv(EnvHome, "")
	t.Setenv("XDG_CONFIG_HOME", "")

	got, err := Dir(DefaultProfile)
	if err != nil {
		t.Fatalf("Dir: %v", err)
	}
	want := filepath.Join(".config", DirName, DefaultProfile)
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

func TestDirIsPerProfile(t *testing.T) {
	root := t.TempDir()
	t.Setenv(EnvHome, root)

	a, err := Dir("acct-a")
	if err != nil {
		t.Fatalf("Dir(acct-a): %v", err)
	}
	b, err := Dir("acct-b")
	if err != nil {
		t.Fatalf("Dir(acct-b): %v", err)
	}
	if a == b {
		t.Fatalf("two profiles resolved to the same directory %q", a)
	}
	if filepath.Dir(a) != filepath.Dir(b) {
		t.Errorf("profiles should be siblings: %q vs %q", a, b)
	}
	for _, p := range []string{"acct-a", "acct-b"} {
		if _, err := os.Stat(filepath.Join(root, p)); err != nil {
			t.Errorf("profile dir %s not created: %v", p, err)
		}
	}
}

func TestFileKeepsVaultSessionAndSettingsPerProfile(t *testing.T) {
	root := t.TempDir()
	t.Setenv(EnvHome, root)

	for _, name := range []string{"vault.enc", "session.json", SettingsFile} {
		p, err := File("stq", name)
		if err != nil {
			t.Fatalf("File(stq, %s): %v", name, err)
		}
		if want := filepath.Join(root, "stq", name); p != want {
			t.Errorf("File = %q, want %q", p, want)
		}
	}
}

func TestDirCreatesWith0700(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not report POSIX mode bits")
	}
	dir := filepath.Join(t.TempDir(), "nested", "stq")
	t.Setenv(EnvHome, dir)

	got, err := Dir("stq")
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

func TestLoadUsesProfileSettings(t *testing.T) {
	t.Setenv(EnvHome, t.TempDir())

	path, err := File("acct-a", SettingsFile)
	if err != nil {
		t.Fatalf("File: %v", err)
	}
	if err := os.WriteFile(path, []byte(`{"source":"acct-a org","contact":"a person"}`), 0600); err != nil {
		t.Fatalf("seeding settings: %v", err)
	}

	got, err := Load("acct-a")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.Source != "acct-a org" || got.Contact != "a person" {
		t.Errorf("Load = %+v, want the acct-a values", got)
	}

	// A different profile must not see them.
	other, err := Load("acct-b")
	if err != nil {
		t.Fatalf("Load(acct-b): %v", err)
	}
	if other != (Settings{}) {
		t.Errorf("Load(acct-b) = %+v, want the zero Settings", other)
	}
}

func TestLoadMissingFileIsNotAnError(t *testing.T) {
	t.Setenv(EnvHome, t.TempDir())

	got, err := Load(DefaultProfile)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got != (Settings{}) {
		t.Errorf("Load = %+v, want the zero Settings", got)
	}
}

func TestValidateProfile(t *testing.T) {
	valid := []string{"default", "acct1", "stq", "ETSI-3GPP", "a.b_c-d", "1234"}
	for _, p := range valid {
		if err := ValidateProfile(p); err != nil {
			t.Errorf("ValidateProfile(%q) = %v, want nil", p, err)
		}
	}

	// Path traversal and separators are the reason this check exists.
	invalid := []string{"", ".", "..", "../etc", "a/b", `a\b`, "/abs", "-flag", "_x", ".hidden", strings.Repeat("a", maxProfileLen+1)}
	for _, p := range invalid {
		if err := ValidateProfile(p); err == nil {
			t.Errorf("ValidateProfile(%q) = nil, want an error", p)
		}
	}
}

// A rejected profile must never reach the filesystem.
func TestDirRejectsTraversal(t *testing.T) {
	root := t.TempDir()
	t.Setenv(EnvHome, root)

	if _, err := Dir("../../etc"); err == nil {
		t.Fatal("Dir accepted a traversal profile")
	}
	if _, err := Dir("a/b"); err == nil {
		t.Fatal("Dir accepted a profile containing a separator")
	}
	if entries, _ := os.ReadDir(root); len(entries) != 0 {
		t.Errorf("Dir created %d entries for invalid profiles, want 0", len(entries))
	}
}

func TestProfileNameFromLogin(t *testing.T) {
	cases := map[string]string{
		"jan.reimes": "jan.reimes",
		"Jan.Reimes": "Jan.Reimes",
		"jdoe":       "jdoe",
		// Windows reports DOMAIN\user (and sometimes MACHINE\user).
		`CORP\jdoe`: "jdoe",
		`CORP/jdoe`: "jdoe",
		// Unusable characters are replaced, not dropped, so distinct logins
		// stay distinct.
		"jan@corp.example": "jan-corp.example",
		"jan+corp":         "jan-corp",
		"jan corp":         "jan-corp",
		// Leading non-alphanumerics are trimmed, so the accent is dropped too.
		"\u00e9lodie": "lodie",
		// A profile must start alphanumerically.
		".hidden": "hidden",
		"_svc":    "svc",
		"-flag":   "flag",
		// Nothing usable -> the fallback.
		"":      DefaultProfile,
		"..":    DefaultProfile,
		`CORP\`: DefaultProfile,
		"@":     DefaultProfile,
	}
	for login, want := range cases {
		if got := ProfileNameFromLogin(login); got != want {
			t.Errorf("ProfileNameFromLogin(%q) = %q, want %q", login, got, want)
		}
	}
}

func TestProfileNameFromLoginTruncatesAndStaysValid(t *testing.T) {
	long := strings.Repeat("a", maxProfileLen+20)
	got := ProfileNameFromLogin(long)
	if len(got) != maxProfileLen {
		t.Errorf("len = %d, want %d", len(got), maxProfileLen)
	}
	if err := ValidateProfile(got); err != nil {
		t.Errorf("truncated name is invalid: %v", err)
	}
}

func TestProfileNameFromLoginIsAlwaysValid(t *testing.T) {
	for _, login := range []string{"a", "Z9", "x.y_z-1", `A\B`, "%%%", "0", strings.Repeat(".", 5)} {
		if got := ProfileNameFromLogin(login); ValidateProfile(got) != nil {
			t.Errorf("ProfileNameFromLogin(%q) = %q, which ValidateProfile rejects", login, got)
		}
	}
}

func TestCurrentLoginNameIsUsable(t *testing.T) {
	if got := CurrentLoginName(); got == "" {
		t.Error("CurrentLoginName returned empty")
	}
	if name := DefaultProfileName(); ValidateProfile(name) != nil {
		t.Errorf("DefaultProfileName = %q, which ValidateProfile rejects", name)
	}
}
