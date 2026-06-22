// Package vault provides an encrypted credential store using
// Argon2id + AES-256-GCM. Credentials are stored as a JSON blob
// encrypted at ~/.etsi-portal-tool/vault.enc.
//
// File format:
//
//	[0:32]    Argon2id salt (random, per-init)
//	[32:44]   AES-256-GCM nonce (random, per-write)
//	[44:]     AES-256-GCM ciphertext + 16-byte auth tag
//
// Ciphertext decrypts to JSON:
//
//	{"version":1,"entries":{"service":{"username":"u","password":"p"}}}
//
// No CGO required — pure Go via golang.org/x/crypto.
package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"golang.org/x/crypto/argon2"
)

const (
	// vaultFile is the filename inside the config directory.
	vaultFile = "vault.enc"

	// saltLen is the Argon2id salt length in bytes.
	saltLen = 32
	// nonceLen is the AES-256-GCM nonce length in bytes.
	nonceLen = 12
	// keyLen is the AES-256 key length (256 bits).
	keyLen = 32

	// argon2Time is the Argon2id time parameter.
	argon2Time = 3
	// argon2Memory is the Argon2id memory parameter (64 MB).
	argon2Memory = 64 * 1024
	// argon2Threads is the Argon2id parallelism.
	argon2Threads = 4
)

// Entry holds credentials for a single service.
type Entry struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// vaultData is the on-disk JSON structure (encrypted).
type vaultData struct {
	Version int                `json:"version"`
	Entries map[string]*Entry  `json:"entries"`
}

// Vault manages the encrypted credential store.
type Vault struct {
	mu       sync.Mutex
	path     string // path to vault.enc
	passphraseFunc func() (string, error)
	data     *vaultData
	dirty    bool
}

// Option configures the vault.
type Option func(*Vault)

// WithPassphraseFunc sets a custom passphrase provider (e.g., prompt or env var).
func WithPassphraseFunc(fn func() (string, error)) Option {
	return func(v *Vault) {
		v.passphraseFunc = fn
	}
}

// Open opens or creates a vault in the given directory.
// If the vault file doesn't exist yet, call Init() to create it.
func Open(configDir string, opts ...Option) (*Vault, error) {
	v := &Vault{
		path: filepath.Join(configDir, vaultFile),
		passphraseFunc: envPassphrase,
	}
	for _, o := range opts {
		o(v)
	}
	return v, nil
}

// Exists returns true if the vault file exists on disk.
func (v *Vault) Exists() bool {
	_, err := os.Stat(v.path)
	return err == nil
}

// Init creates a new encrypted vault with the given master passphrase.
// It will overwrite any existing vault file.
func (v *Vault) Init(passphrase string) error {
	v.mu.Lock()
	defer v.mu.Unlock()

	v.data = &vaultData{
		Version: 1,
		Entries: make(map[string]*Entry),
	}
	if err := v.writeLocked(passphrase); err != nil {
		return fmt.Errorf("writing initial vault: %w", err)
	}
	v.dirty = false
	return nil
}

// OpenWithPassphrase decrypts the vault using the given passphrase.
func (v *Vault) OpenWithPassphrase(passphrase string) error {
	v.mu.Lock()
	defer v.mu.Unlock()

	return v.readLocked(passphrase)
}

// Open decrypts the vault, obtaining the passphrase via the configured function.
func (v *Vault) Open() error {
	passphrase, err := v.passphraseFunc()
	if err != nil {
		return fmt.Errorf("getting passphrase: %w", err)
	}
	return v.OpenWithPassphrase(passphrase)
}

// Get returns a credential entry by service name.
func (v *Vault) Get(service string) (*Entry, error) {
	v.mu.Lock()
	defer v.mu.Unlock()

	if v.data == nil {
		return nil, errors.New("vault not opened")
	}
	e, ok := v.data.Entries[service]
	if !ok {
		return nil, fmt.Errorf("no entry for service %q", service)
	}
	return &Entry{Username: e.Username, Password: e.Password}, nil
}

// Set adds or updates a credential entry.
func (v *Vault) Set(service, username, password string) error {
	v.mu.Lock()
	defer v.mu.Unlock()

	if v.data == nil {
		return errors.New("vault not opened")
	}
	v.data.Entries[service] = &Entry{Username: username, Password: password}
	v.dirty = true
	return v.flushLocked()
}

// Delete removes a credential entry.
func (v *Vault) Delete(service string) error {
	v.mu.Lock()
	defer v.mu.Unlock()

	if v.data == nil {
		return errors.New("vault not opened")
	}
	delete(v.data.Entries, service)
	v.dirty = true
	return v.flushLocked()
}

// List returns all service names stored in the vault.
func (v *Vault) List() ([]string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()

	if v.data == nil {
		return nil, errors.New("vault not opened")
	}
	services := make([]string, 0, len(v.data.Entries))
	for s := range v.data.Entries {
		services = append(services, s)
	}
	sort.Strings(services)
	return services, nil
}

// ChangePassphrase re-encrypts the vault with a new master passphrase.
func (v *Vault) ChangePassphrase(newPassphrase string) error {
	v.mu.Lock()
	defer v.mu.Unlock()

	if v.data == nil {
		return errors.New("vault not opened")
	}
	return v.writeLocked(newPassphrase)
}

// flushLocked writes the current data if dirty.
func (v *Vault) flushLocked() error {
	if !v.dirty {
		return nil
	}
	// Re-encrypt using the current passphrase (we don't cache it,
	// so we prompt again). This is a trade-off: we ask for the
	// passphrase on each write for security.
	passphrase, err := v.passphraseFunc()
	if err != nil {
		return fmt.Errorf("getting passphrase for write: %w", err)
	}
	if err := v.writeLocked(passphrase); err != nil {
		return fmt.Errorf("writing vault: %w", err)
	}
	v.dirty = false
	return nil
}

// readLocked decrypts and loads the vault file.
func (v *Vault) readLocked(passphrase string) error {
	data, err := os.ReadFile(v.path)
	if err != nil {
		return fmt.Errorf("reading vault file: %w", err)
	}
	if len(data) < saltLen+nonceLen+1 {
		return errors.New("vault file too short")
	}

	salt := data[:saltLen]
	nonce := data[saltLen : saltLen+nonceLen]
	ciphertext := data[saltLen+nonceLen:]

	key := deriveKey(passphrase, salt)
	plaintext, err := decryptAESGCM(key, nonce, ciphertext)
	if err != nil {
		return fmt.Errorf("decrypting vault (wrong passphrase?): %w", err)
	}

	var vd vaultData
	if err := json.Unmarshal(plaintext, &vd); err != nil {
		return fmt.Errorf("parsing vault data: %w", err)
	}
	if vd.Version != 1 {
		return fmt.Errorf("unknown vault version %d", vd.Version)
	}
	if vd.Entries == nil {
		vd.Entries = make(map[string]*Entry)
	}
	v.data = &vd
	return nil
}

// writeLocked encrypts and writes the vault file.
func (v *Vault) writeLocked(passphrase string) error {
	if v.data == nil {
		return errors.New("vault not initialized")
	}

	plaintext, err := json.Marshal(v.data)
	if err != nil {
		return fmt.Errorf("marshalling vault data: %w", err)
	}

	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return fmt.Errorf("generating salt: %w", err)
	}

	nonce := make([]byte, nonceLen)
	if _, err := rand.Read(nonce); err != nil {
		return fmt.Errorf("generating nonce: %w", err)
	}

	key := deriveKey(passphrase, salt)
	ciphertext, err := encryptAESGCM(key, nonce, plaintext)
	if err != nil {
		return fmt.Errorf("encrypting vault: %w", err)
	}

	out := make([]byte, 0, saltLen+nonceLen+len(ciphertext))
	out = append(out, salt...)
	out = append(out, nonce...)
	out = append(out, ciphertext...)

	if err := os.MkdirAll(filepath.Dir(v.path), 0700); err != nil {
		return fmt.Errorf("creating config dir: %w", err)
	}
	if err := os.WriteFile(v.path, out, 0600); err != nil {
		return fmt.Errorf("writing vault file: %w", err)
	}
	return nil
}

// deriveKey derives a 32-byte AES key from the passphrase via Argon2id.
func deriveKey(passphrase string, salt []byte) []byte {
	return argon2.IDKey([]byte(passphrase), salt, argon2Time, argon2Memory, argon2Threads, keyLen)
}

// encryptAESGCM encrypts plaintext with AES-256-GCM using the given key and nonce.
// Returns ciphertext + 16-byte GCM auth tag.
func encryptAESGCM(key, nonce, plaintext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return gcm.Seal(nil, nonce, plaintext, nil), nil
}

// decryptAESGCM decrypts ciphertext (with 16-byte auth tag) using AES-256-GCM.
func decryptAESGCM(key, nonce, ciphertext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return gcm.Open(nil, nonce, ciphertext, nil)
}

// envPassphrase reads the passphrase from the ETSI_VAULT_PASSPHRASE env var.
func envPassphrase() (string, error) {
	if p := os.Getenv("ETSI_VAULT_PASSPHRASE"); p != "" {
		return p, nil
	}
	return "", errors.New("ETSI_VAULT_PASSPHRASE not set and no interactive prompt available")
}

// ConfigDir returns the default config directory (~/.etsi-portal-tool).
func ConfigDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("getting home dir: %w", err)
	}
	return filepath.Join(home, ".etsi-portal-tool"), nil
}

// PromptPassphrase returns a passphrase-reading function that tries the env var
// first, then falls back to prompting on the terminal. The prompt argument is
// the text to display (e.g. "Vault passphrase:").
func PromptPassphrase(prompt string) func() (string, error) {
	return func() (string, error) {
		if p := os.Getenv("ETSI_VAULT_PASSPHRASE"); p != "" {
			return p, nil
		}
		fmt.Fprintf(os.Stderr, "%s ", prompt)
		var pass string
		n, err := fmt.Scanln(&pass)
		if err != nil || n == 0 || pass == "" {
			return "", errors.New("no passphrase provided")
		}
		return strings.TrimSpace(pass), nil
	}
}
