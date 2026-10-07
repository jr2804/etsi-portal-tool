// Package vault provides an encrypted credential store using
// Argon2id + AES-256-GCM. Credentials are stored as a JSON blob
// encrypted at ~/.config/etsi-portal-tool/<profile>/vault.enc, where the config
// directory is resolved by internal/config.
//
// File format:
//
//	[0:32]    Argon2id salt (random, per-init)
//	[32:44]   AES-256-GCM nonce (random, per-write)
//	[44:]     AES-256-GCM ciphertext + 16-byte auth tag
//
// Ciphertext decrypts to JSON (version 2):
//
//	{"version":2,"username":"...","password":"..."}
//
// The vault stores exactly one ETSI credential pair — there is only one
// service (the ETSI portal), so the previous per-service entries map was
// dead complexity. Version 1 vaults (with an entries map) are detected at
// load time and rejected with an actionable error pointing at
// `vault init --force`.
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
	"sync"

	"golang.org/x/crypto/argon2"
	"golang.org/x/term"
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

	// currentVersion is the on-disk format version written by this package.
	currentVersion = 2

	// EnvPassphrase is the env var holding the vault master passphrase. When set
	// it is used instead of prompting (headless / agent / CI use).
	EnvPassphrase = "ETSI_PORTAL_TOOL_VAULT_PASSPHRASE"

	// EnvPassphraseDeprecated is the former name of EnvPassphrase. It is still
	// read for one release (with a warning) and then stops working: tool
	// configuration lives in the ETSI_PORTAL_TOOL_* family, so the vault
	// passphrase belongs there with the profile and the config-root override.
	EnvPassphraseDeprecated = "ETSI_VAULT_PASSPHRASE"

	// passphrasePrompt is shown when the passphrase must be read interactively.
	passphrasePrompt = "Vault master passphrase:"
)

// deprecatedWarningOnce keeps the deprecation warning to one line per process
// (the web GUI re-opens the vault for every request).
var deprecatedWarningOnce sync.Once

// ErrOutdatedFormat is returned when the on-disk vault uses the version 1
// per-service entries map. It is a sentinel so callers can detect and
// report the migration path clearly.
var ErrOutdatedFormat = errors.New("vault is in the outdated version 1 format (per-service entries); re-create it with `vault init --force -p <profile>`")

// Entry holds a single username/password pair. It is the return type of
// Get and the input type of Set, keeping the API symmetric.
type Entry struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// IsZero reports whether the entry has no credentials stored.
func (e Entry) IsZero() bool {
	return e.Username == "" && e.Password == ""
}

// vaultData is the on-disk JSON structure (encrypted).
type vaultData struct {
	Version  int    `json:"version"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
}

// Vault manages the encrypted credential store.
type Vault struct {
	mu             sync.Mutex
	path           string // path to vault.enc
	passphraseFunc func() (string, error)
	data           *vaultData
	dirty          bool

	// passMu guards the resolved passphrase cache. It is separate from mu
	// because resolution happens both outside (Open) and inside (flushLocked)
	// the data lock.
	passMu          sync.Mutex
	cachedPass      string
	hasCachedPass   bool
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
//
// The master passphrase is resolved by defaultPassphrase: the
// ETSI_PORTAL_TOOL_VAULT_PASSPHRASE env var when set, otherwise an interactive prompt.
func Open(configDir string, opts ...Option) (*Vault, error) {
	v := &Vault{
		path:           filepath.Join(configDir, vaultFile),
		passphraseFunc: defaultPassphrase,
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

// Path returns the vault file path, for messages and diagnostics.
func (v *Vault) Path() string {
	return v.path
}

// Init creates a new encrypted vault with the given master passphrase.
// It will overwrite any existing vault file.
func (v *Vault) Init(passphrase string) error {
	v.mu.Lock()
	defer v.mu.Unlock()

	v.data = &vaultData{Version: currentVersion}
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
	passphrase, err := v.masterPassphrase()
	if err != nil {
		return fmt.Errorf("getting passphrase: %w", err)
	}
	return v.OpenWithPassphrase(passphrase)
}

// masterPassphrase resolves the master passphrase, asking the provider at most
// once per Vault instance.
//
// Without this cache a single command that both reads and writes (vault set)
// prompted for the passphrase twice, and the second answer was used to
// re-encrypt the file: a typo there silently re-keyed the vault to the typo,
// locking the user out of the credential they had just stored.
func (v *Vault) masterPassphrase() (string, error) {
	v.passMu.Lock()
	defer v.passMu.Unlock()

	if v.hasCachedPass {
		return v.cachedPass, nil
	}
	p, err := v.passphraseFunc()
	if err != nil {
		return "", err
	}
	v.cachedPass = p
	v.hasCachedPass = true
	return p, nil
}

// Get returns the stored credential entry. If the entry has never been
// set (Username and Password are both empty), returns ErrNotSet so callers
// can distinguish "no credential" from a real read error.
func (v *Vault) Get() (Entry, error) {
	v.mu.Lock()
	defer v.mu.Unlock()

	if v.data == nil {
		return Entry{}, errors.New("vault not opened")
	}
	if v.data.Username == "" && v.data.Password == "" {
		return Entry{}, ErrNotSet
	}
	return Entry{Username: v.data.Username, Password: v.data.Password}, nil
}

// ErrNotSet is returned by Get when the vault has no credential stored.
var ErrNotSet = errors.New("no credential stored in vault (run `vault set <username>`)")

// Set stores the credential pair, replacing any previous value.
func (v *Vault) Set(username, password string) error {
	v.mu.Lock()
	defer v.mu.Unlock()

	if v.data == nil {
		return errors.New("vault not opened")
	}
	v.data.Username = username
	v.data.Password = password
	v.dirty = true
	return v.flushLocked()
}

// Clear removes the stored credential pair. The vault file is rewritten
// without it. The vault itself is not deleted; passwd / re-init still work.
func (v *Vault) Clear() error {
	v.mu.Lock()
	defer v.mu.Unlock()

	if v.data == nil {
		return errors.New("vault not opened")
	}
	v.data.Username = ""
	v.data.Password = ""
	v.dirty = true
	return v.flushLocked()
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
	// Re-encrypt with the passphrase this Vault already resolved (one prompt
	// per command), so the file stays keyed to what the user opened it with.
	passphrase, err := v.masterPassphrase()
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

	// First decode into a generic shape so we can detect the version 1
	// per-service entries map and reject it with a clear migration path.
	var probe struct {
		Version int             `json:"version"`
		Entries map[string]any  `json:"entries"`
	}
	if err := json.Unmarshal(plaintext, &probe); err != nil {
		return fmt.Errorf("parsing vault data: %w", err)
	}
	if probe.Version == 1 && probe.Entries != nil {
		return fmt.Errorf("%w (current version is %d)", ErrOutdatedFormat, currentVersion)
	}

	var vd vaultData
	if err := json.Unmarshal(plaintext, &vd); err != nil {
		return fmt.Errorf("parsing vault data: %w", err)
	}
	if vd.Version != currentVersion {
		return fmt.Errorf("unknown vault version %d (this build expects %d)", vd.Version, currentVersion)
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

// defaultPassphrase resolves the vault master passphrase: EnvPassphrase when set
// (headless / agent / CI use), then the deprecated former name with a one-time
// warning, otherwise an interactive prompt with echo disabled. The passphrase is
// never echoed and never written to disk.
func defaultPassphrase() (string, error) {
	if p := os.Getenv(EnvPassphrase); p != "" {
		return p, nil
	}
	if p := os.Getenv(EnvPassphraseDeprecated); p != "" {
		deprecatedWarningOnce.Do(func() {
			fmt.Fprintf(os.Stderr,
				"WARNING: %s is deprecated and stops working in the next release - use %s instead\n",
				EnvPassphraseDeprecated, EnvPassphrase)
		})
		return p, nil
	}

	fmt.Fprintf(os.Stderr, "%s ", passphrasePrompt)
	pw, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", fmt.Errorf("reading vault passphrase: %w (set %s for headless use)", err, EnvPassphrase)
	}
	if len(pw) == 0 {
		return "", errors.New("vault master passphrase cannot be empty")
	}
	return string(pw), nil
}
