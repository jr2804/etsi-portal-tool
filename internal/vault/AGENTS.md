# DOX — internal/vault

## Purpose

Encrypted credential storage using **Argon2id** key derivation + **AES-256-GCM**
authenticated encryption. Pure Go, no CGO. Stores service credentials
(username/password) at `~/.config/etsi-portal-tool/<profile>/vault.enc`. Serves as the
**fallback** credential source when SecretSpec cannot resolve credentials
(`internal/secretspec`); see `.agents/POLICIES.md` for the precedence chain.

## Ownership

| Responsibility                              | Owned by                                   |
| ------------------------------------------- | ------------------------------------------ |
| Vault lifecycle (init/open/read/write)      | `Vault` type                               |
| Credential CRUD (get/set/clear)             | `Vault` methods                            |
| Passphrase management (init, change)        | `Vault.Init()`, `Vault.ChangePassphrase()` |
| Passphrase sourcing (env var + interactive) | `defaultPassphrase()` (`WithPassphraseFunc` to override) |
| Config directory discovery                  | `ConfigDir()`                              |

## Local Contracts

- **File format:** `[0:32] Argon2id salt | [32:44] AES-GCM nonce | [44:] ciphertext + 16-byte auth tag`
- **Plaintext JSON (version 2):** `{"version":2,"username":"u","password":"p"}` — one credential
  pair, no per-service entries. Version 1 vaults (entries map) are rejected at load with a
  migration hint.
- **Argon2id params:** time=3, mem=64MB, threads=4, keylen=256 bits.
- **Passphrase reads:** `ETSI_VAULT_PASSPHRASE` env var first (headless/agent mode), otherwise
  an interactive prompt with echo disabled. There is no env-only dead end: an unusable prompt
  surfaces an error naming the env var.
- **`Vault.Set()` flushes immediately** after every write (sync to disk).
- **`Vault.masterPassphrase()`** resolves the passphrase at most once per `Vault` instance (env
  var or one interactive prompt) and `flushLocked()` reuses it. Re-prompting on write was removed
  deliberately: it doubled the prompts of a read-then-write command (`vault set`) and let a typo
  at the second prompt silently re-key the file.
- **Permissions:** vault directory 0700, vault file 0600.
- **Thread safety:** `Vault` uses `sync.Mutex` to protect all read/write operations.

## Work Guidance

- New encryption schemes (e.g. age, age-plugin) belong in a new file, not mixed into `vault.go`.
- When adding a new credential source (e.g. 1Password CLI, system keyring), wire it through the `Option` / `WithPassphraseFunc` pattern.
- Never log or print passphrases or plaintext passwords.

## Verification

- `go vet ./internal/vault/...` — no issues.
- `Vault.Init()` creates a valid, readable vault file on disk.
- `Vault.Set()` + `Vault.Get()` round-trips correctly.
- `Vault.ChangePassphrase()` re-encrypts with new key without data loss.
- Opening with wrong passphrase returns an error.
- Opening non-existent file returns appropriate error (not a panic).

## Child DOX Index

No child AGENTS.md files — this package is a leaf node.
