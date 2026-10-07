package vault

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"golang.org/x/term"
)

const testPassphrase = "correct-horse-battery-staple"

// newTestVault creates a Vault in a temp directory without env-var dependency.
func newTestVault(t *testing.T) *Vault {
	t.Helper()
	dir := t.TempDir()
	v := &Vault{
		path: filepath.Join(dir, vaultFile),
		passphraseFunc: func() (string, error) {
			return testPassphrase, nil
		},
	}
	return v
}

func TestInitAndOpen(t *testing.T) {
	v := newTestVault(t)

	if err := v.Init(testPassphrase); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if !v.Exists() {
		t.Fatal("vault file should exist after Init")
	}

	// Open with correct passphrase.
	if err := v.OpenWithPassphrase(testPassphrase); err != nil {
		t.Fatalf("OpenWithPassphrase: %v", err)
	}
}

func TestOpenWrongPassphrase(t *testing.T) {
	v := newTestVault(t)

	if err := v.Init(testPassphrase); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if err := v.OpenWithPassphrase("wrong-passphrase"); err == nil {
		t.Fatal("expected error when opening with wrong passphrase")
	}
}

func TestSetAndGet(t *testing.T) {
	v := newTestVault(t)

	if err := v.Init(testPassphrase); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if err := v.OpenWithPassphrase(testPassphrase); err != nil {
		t.Fatalf("OpenWithPassphrase: %v", err)
	}

	if err := v.Set("myuser", "mypassword"); err != nil {
		t.Fatalf("Set: %v", err)
	}

	entry, err := v.Get()
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if entry.Username != "myuser" {
		t.Errorf("Username = %q, want %q", entry.Username, "myuser")
	}
	if entry.Password != "mypassword" {
		t.Errorf("Password = %q, want %q", entry.Password, "mypassword")
	}
}

func TestSetReplaces(t *testing.T) {
	v := newTestVault(t)
	if err := v.Init(testPassphrase); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if err := v.OpenWithPassphrase(testPassphrase); err != nil {
		t.Fatalf("OpenWithPassphrase: %v", err)
	}

	if err := v.Set("first", "p1"); err != nil {
		t.Fatalf("Set first: %v", err)
	}
	if err := v.Set("second", "p2"); err != nil {
		t.Fatalf("Set second: %v", err)
	}

	entry, err := v.Get()
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if entry.Username != "second" {
		t.Errorf("Username = %q, want %q (Set must replace, not append)", entry.Username, "second")
	}
	if entry.Password != "p2" {
		t.Errorf("Password = %q, want %q", entry.Password, "p2")
	}
}

func TestGetNotSet(t *testing.T) {
	v := newTestVault(t)

	if err := v.Init(testPassphrase); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if err := v.OpenWithPassphrase(testPassphrase); err != nil {
		t.Fatalf("OpenWithPassphrase: %v", err)
	}

	_, err := v.Get()
	if !errors.Is(err, ErrNotSet) {
		t.Fatalf("Get with no credential: err = %v, want ErrNotSet", err)
	}
}

func TestGetBeforeOpen(t *testing.T) {
	v := newTestVault(t)

	_, err := v.Get()
	if err == nil {
		t.Fatal("expected error when getting before Open")
	}
}

func TestSetBeforeOpen(t *testing.T) {
	v := newTestVault(t)

	err := v.Set("u", "p")
	if err == nil {
		t.Fatal("expected error when setting before Open")
	}
}

func TestClear(t *testing.T) {
	v := newTestVault(t)

	if err := v.Init(testPassphrase); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if err := v.OpenWithPassphrase(testPassphrase); err != nil {
		t.Fatalf("OpenWithPassphrase: %v", err)
	}
	if err := v.Set("u", "p"); err != nil {
		t.Fatalf("Set: %v", err)
	}

	if err := v.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}

	_, err := v.Get()
	if !errors.Is(err, ErrNotSet) {
		t.Errorf("Get after Clear: err = %v, want ErrNotSet", err)
	}
}

func TestClearBeforeOpen(t *testing.T) {
	v := newTestVault(t)

	err := v.Clear()
	if err == nil {
		t.Fatal("expected error when clearing before Open")
	}
}

func TestEntryIsZero(t *testing.T) {
	var zero Entry
	if !zero.IsZero() {
		t.Error("zero Entry should report IsZero")
	}
	filled := Entry{Username: "u", Password: "p"}
	if filled.IsZero() {
		t.Error("populated Entry should not report IsZero")
	}
	partial := Entry{Username: "u"}
	if partial.IsZero() {
		t.Error("Entry with only Username should not report IsZero (still has data)")
	}
}

// TestOutdatedFormatRejected is the regression guard for the v1 → v2
// migration: a vault written by the old per-service code must be detected
// and refused with ErrOutdatedFormat, not silently parsed as empty.
func TestOutdatedFormatRejected(t *testing.T) {
	v := newTestVault(t)

	// Write a version 1 vault directly (the old format).
	if err := os.WriteFile(v.path, buildOldFormatVault(t), 0600); err != nil {
		t.Fatalf("writing old-format vault: %v", err)
	}

	err := v.OpenWithPassphrase(testPassphrase)
	if !errors.Is(err, ErrOutdatedFormat) {
		t.Fatalf("OpenWithPassphrase on old vault: err = %v, want ErrOutdatedFormat", err)
	}
}

// buildOldFormatVault encrypts the v1 per-service JSON layout with the
// test passphrase so the test can probe readLocked's migration detection.
func buildOldFormatVault(t *testing.T) []byte {
	t.Helper()
	salt := make([]byte, saltLen)
	for i := range salt {
		salt[i] = byte(i)
	}
	key := deriveKey(testPassphrase, salt)
	nonce := make([]byte, nonceLen)
	for i := range nonce {
		nonce[i] = byte(i)
	}
	old := struct {
		Version int               `json:"version"`
		Entries map[string]*Entry `json:"entries"`
	}{
		Version: 1,
		Entries: map[string]*Entry{
			"etsi": {Username: "old-user", Password: "old-pass"},
		},
	}
	plaintext, err := marshalForTest(old)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	ciphertext, err := encryptAESGCM(key, nonce, plaintext)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	out := make([]byte, 0, saltLen+nonceLen+len(ciphertext))
	out = append(out, salt...)
	out = append(out, nonce...)
	out = append(out, ciphertext...)
	return out
}

func TestChangePassphrase(t *testing.T) {
	v := newTestVault(t)
	newPass := "new-passphrase"

	if err := v.Init(testPassphrase); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if err := v.OpenWithPassphrase(testPassphrase); err != nil {
		t.Fatalf("OpenWithPassphrase: %v", err)
	}
	v.Set("user", "pass")

	if err := v.ChangePassphrase(newPass); err != nil {
		t.Fatalf("ChangePassphrase: %v", err)
	}

	// Create a new vault instance pointing to the same file and open with new passphrase.
	v2 := &Vault{
		path: v.path,
		passphraseFunc: func() (string, error) {
			return newPass, nil
		},
	}
	if err := v2.OpenWithPassphrase(newPass); err != nil {
		t.Fatalf("OpenWithPassphrase with new passphrase: %v", err)
	}

	entry, err := v2.Get()
	if err != nil {
		t.Fatalf("Get after ChangePassphrase: %v", err)
	}
	if entry.Username != "user" || entry.Password != "pass" {
		t.Errorf("got %+v, want user/pass", entry)
	}

	// Old passphrase should no longer work.
	v3 := &Vault{path: v.path}
	if err := v3.OpenWithPassphrase(testPassphrase); err == nil {
		t.Fatal("expected error opening with old passphrase")
	}
}

func TestChangePassphraseBeforeOpen(t *testing.T) {
	v := newTestVault(t)

	err := v.ChangePassphrase("new")
	if err == nil {
		t.Fatal("expected error when changing passphrase before Open")
	}
}

func TestDeriveKeyDeterministic(t *testing.T) {
	salt := make([]byte, saltLen)
	for i := range salt {
		salt[i] = byte(i)
	}

	k1 := deriveKey(testPassphrase, salt)
	k2 := deriveKey(testPassphrase, salt)
	if len(k1) != keyLen {
		t.Fatalf("key length = %d, want %d", len(k1), keyLen)
	}
	for i, b := range k1 {
		if b != k2[i] {
			t.Fatal("deriveKey not deterministic")
			break
		}
	}
}

func TestEncryptDecryptRoundTrip(t *testing.T) {
	key := make([]byte, keyLen)
	for i := range key {
		key[i] = byte(i)
	}
	nonce := make([]byte, nonceLen)
	for i := range nonce {
		nonce[i] = byte(128 + i)
	}
	plaintext := []byte("hello vault")

	ciphertext, err := encryptAESGCM(key, nonce, plaintext)
	if err != nil {
		t.Fatalf("encryptAESGCM: %v", err)
	}

	decrypted, err := decryptAESGCM(key, nonce, ciphertext)
	if err != nil {
		t.Fatalf("decryptAESGCM: %v", err)
	}

	if string(decrypted) != string(plaintext) {
		t.Errorf("decrypted = %q, want %q", string(decrypted), string(plaintext))
	}
}

func TestEncryptWrongKey(t *testing.T) {
	key := make([]byte, keyLen)
	nonce := make([]byte, nonceLen)
	plaintext := []byte("test")

	ciphertext, _ := encryptAESGCM(key, nonce, plaintext)

	wrongKey := make([]byte, keyLen)
	wrongKey[0] = 0xFF
	_, err := decryptAESGCM(wrongKey, nonce, ciphertext)
	if err == nil {
		t.Fatal("expected error decrypting with wrong key")
	}
}

// marshalForTest is a test helper around json.Marshal — local to the test
// file so production code stays free of the dep.
func marshalForTest(v any) ([]byte, error) {
	return json.Marshal(v)
}

func TestDefaultPassphrasePrefersEnv(t *testing.T) {
	t.Setenv(EnvPassphrase, "from-env")
	p, err := defaultPassphrase()
	if err != nil {
		t.Fatalf("defaultPassphrase: %v", err)
	}
	if p != "from-env" {
		t.Errorf("got %q, want %q", p, "from-env")
	}
}

// The new name wins when both are set; the deprecated former name still works
// (with a one-time warning) so released docs, mise configs and agent recipes
// keep functioning for the deprecation window.
func TestPassphraseEnvPrecedence(t *testing.T) {
	t.Run("new name wins over the deprecated one", func(t *testing.T) {
		t.Setenv(EnvPassphrase, "new")
		t.Setenv(EnvPassphraseDeprecated, "old")
		p, err := defaultPassphrase()
		if err != nil {
			t.Fatalf("defaultPassphrase: %v", err)
		}
		if p != "new" {
			t.Errorf("got %q, want the new variable's value", p)
		}
	})

	t.Run("deprecated name still works and warns once", func(t *testing.T) {
		t.Setenv(EnvPassphrase, "")
		t.Setenv(EnvPassphraseDeprecated, "legacy")

		// The warning is emitted once per process; reset the guard so this test
		// observes it regardless of earlier calls.
		deprecatedWarningOnce = sync.Once{}
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		orig := os.Stderr
		os.Stderr = w
		defer func() { os.Stderr = orig }()

		p, err := defaultPassphrase()
		p2, err2 := defaultPassphrase() // second call must stay quiet
		_ = w.Close()
		os.Stderr = orig
		out, _ := io.ReadAll(r)

		if err != nil || err2 != nil {
			t.Fatalf("defaultPassphrase: %v / %v", err, err2)
		}
		if p != "legacy" || p2 != "legacy" {
			t.Errorf("got %q / %q, want the deprecated variable's value", p, p2)
		}
		warnings := strings.Count(string(out), "deprecated")
		if warnings != 1 {
			t.Errorf("deprecation warnings = %d, want exactly 1 (stderr %q)", warnings, out)
		}
		if !strings.Contains(string(out), EnvPassphrase) {
			t.Errorf("warning %q does not name the replacement variable", out)
		}
	})
}

// Regression guard: without the env var the provider must fall back to an
// interactive prompt. It used to fail outright with "no interactive prompt
// available", which made every vault command unusable after `vault init`.
// With no TTY the error must still name the env var so the headless route is
// discoverable.
func TestDefaultPassphraseWithoutEnvFallsBackToPrompt(t *testing.T) {
	t.Setenv(EnvPassphrase, "")
	if term.IsTerminal(int(os.Stdin.Fd())) {
		t.Skip("stdin is a terminal here; the interactive prompt would block")
	}

	_, err := defaultPassphrase()
	if err == nil {
		t.Fatal("expected an error when stdin is not a terminal")
	}
	if !strings.Contains(err.Error(), EnvPassphrase) {
		t.Errorf("error = %q, want it to mention %s", err.Error(), EnvPassphrase)
	}
}

// A read-then-write command (vault set = Open + Set) must resolve the
// passphrase exactly once. The duplicate prompt was not just noisy: the second
// answer was used to re-encrypt the file, so a typo there silently re-keyed the
// vault and locked the user out of the credential they had just stored.
func TestPassphraseResolvedOncePerInstance(t *testing.T) {
	dir := t.TempDir()
	calls := 0
	v, err := Open(dir, WithPassphraseFunc(func() (string, error) {
		calls++
		return testPassphrase, nil
	}))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := v.Init(testPassphrase); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if err := v.Open(); err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := v.Set("user", "pw"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if calls != 1 {
		t.Errorf("passphrase provider calls = %d, want 1 (Open and Set must share one answer)", calls)
	}

	// Later writes in the same command must not prompt again either.
	if err := v.Set("user2", "pw2"); err != nil {
		t.Fatalf("second Set: %v", err)
	}
	if calls != 1 {
		t.Errorf("passphrase provider calls = %d after a second Set, want 1", calls)
	}
}
