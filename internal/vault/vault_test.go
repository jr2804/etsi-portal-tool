package vault

import (
	"os"
	"path/filepath"
	"testing"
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

	if err := v.Set("etsi", "myuser", "mypassword"); err != nil {
		t.Fatalf("Set: %v", err)
	}

	entry, err := v.Get("etsi")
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

func TestGetNonexistent(t *testing.T) {
	v := newTestVault(t)

	if err := v.Init(testPassphrase); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if err := v.OpenWithPassphrase(testPassphrase); err != nil {
		t.Fatalf("OpenWithPassphrase: %v", err)
	}

	_, err := v.Get("nonexistent")
	if err == nil {
		t.Fatal("expected error when getting nonexistent service")
	}
}

func TestGetBeforeOpen(t *testing.T) {
	v := newTestVault(t)

	_, err := v.Get("etsi")
	if err == nil {
		t.Fatal("expected error when getting before Open")
	}
}

func TestSetBeforeOpen(t *testing.T) {
	v := newTestVault(t)

	err := v.Set("etsi", "u", "p")
	if err == nil {
		t.Fatal("expected error when setting before Open")
	}
}

func TestDelete(t *testing.T) {
	v := newTestVault(t)

	if err := v.Init(testPassphrase); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if err := v.OpenWithPassphrase(testPassphrase); err != nil {
		t.Fatalf("OpenWithPassphrase: %v", err)
	}

	v.Set("a", "u1", "p1")
	v.Set("b", "u2", "p2")

	if err := v.Delete("a"); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	_, err := v.Get("a")
	if err == nil {
		t.Fatal("expected error for deleted service")
	}

	// b should still be there.
	entry, err := v.Get("b")
	if err != nil {
		t.Fatalf("Get b after delete: %v", err)
	}
	if entry.Username != "u2" {
		t.Errorf("Username = %q, want %q", entry.Username, "u2")
	}
}

func TestDeleteBeforeOpen(t *testing.T) {
	v := newTestVault(t)

	err := v.Delete("etsi")
	if err == nil {
		t.Fatal("expected error when deleting before Open")
	}
}

func TestList(t *testing.T) {
	v := newTestVault(t)

	if err := v.Init(testPassphrase); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if err := v.OpenWithPassphrase(testPassphrase); err != nil {
		t.Fatalf("OpenWithPassphrase: %v", err)
	}

	v.Set("b", "u1", "p1")
	v.Set("a", "u2", "p2")
	v.Set("c", "u3", "p3")

	services, err := v.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}

	want := []string{"a", "b", "c"}
	if len(services) != len(want) {
		t.Fatalf("List = %v, want %v", services, want)
	}
	for i, s := range services {
		if s != want[i] {
			t.Errorf("List[%d] = %q, want %q", i, s, want[i])
		}
	}
}

func TestListBeforeOpen(t *testing.T) {
	v := newTestVault(t)

	_, err := v.List()
	if err == nil {
		t.Fatal("expected error when listing before Open")
	}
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
	v.Set("etsi", "user", "pass")

	// Reconfigure passphrase func for flush (called during Set → flushLocked).
	// It currently calls passphraseFunc to re-encrypt. We need it to keep
	// returning the current passphrase during Set, then after ChangePassphrase
	// the new one should work.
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

	entry, err := v2.Get("etsi")
	if err != nil {
		t.Fatalf("Get after ChangePassphrase: %v", err)
	}
	if entry.Username != "user" || entry.Password != "pass" {
		t.Errorf("got %+v, want user/pass", entry)
	}

	// Old passphrase should no longer work.
	v3 := &Vault{
		path: v.path,
	}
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

func TestConfigDir(t *testing.T) {
	dir, err := ConfigDir()
	if err != nil {
		t.Fatalf("ConfigDir: %v", err)
	}
	if dir == "" {
		t.Fatal("ConfigDir returned empty path")
	}
	// Should be an absolute path under the user's home directory.
	if !filepath.IsAbs(dir) {
		t.Errorf("ConfigDir = %q, want absolute path", dir)
	}
}

func TestEnvPassphrase(t *testing.T) {
	const envName = "ETSI_VAULT_PASSPHRASE"
	orig := os.Getenv(envName)
	defer os.Setenv(envName, orig)

	t.Setenv(envName, "from-env")
	p, err := envPassphrase()
	if err != nil {
		t.Fatalf("envPassphrase: %v", err)
	}
	if p != "from-env" {
		t.Errorf("got %q, want %q", p, "from-env")
	}
}

func TestEnvPassphraseNotSet(t *testing.T) {
	const envName = "ETSI_VAULT_PASSPHRASE"
	orig := os.Getenv(envName)
	defer os.Setenv(envName, orig)

	os.Unsetenv(envName)
	_, err := envPassphrase()
	if err == nil {
		t.Fatal("expected error when ETSI_VAULT_PASSPHRASE is not set")
	}
}
