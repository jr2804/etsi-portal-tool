# AGENTS.md — FILES

Single source of truth for paths, config keys, and naming conventions.
Kept compact — agents hallucinate less when they know where definitions live.

## Pattern

- One file owns each class of definition (paths, config defaults, enums).
- Import from that file. Never hard-code values in other modules.
- Variables that address files get `_file` suffix; directories get `_dir`.

## Project-specific sources of truth

| What                        | Where                                          | Key names                                                           |
| --------------------------- | ---------------------------------------------- | ------------------------------------------------------------------- |
| SecretSpec declaration      | `secretspec.toml` (repo root, committed)       | `[secrets] ETSI_USERNAME`, `ETSI_PASSWORD`; provider/profile        |
| SecretSpec Go SDK wrapper   | `internal/secretspec/`                         | `LoadETSI()`, `Credentials`, `ErrNotConfigured`, `ErrMissingSecret` |
| SecretSpec native lib stage | `lib/` (gitignored)                            | `libsecretspec_ffi.{so,dylib,dll}`, build tag `-tags embed_lib`     |
| Config dir + settings file | `internal/config/config.go`                | `Dir()`, `File()`, `Load()`, `Settings`; `EnvHome`, `SettingsFile`  |
| Download cache root         | `internal/config/config.go`                | `CacheRoot()`; `$ETSI_PORTAL_TOOL_HOME/cache` → `$XDG_CACHE_HOME` → `~/.cache/etsi-portal-tool` |
| Download cache layout       | `internal/portal/cache.go`                 | `meetings/<YYYY-MM-DD>-<MeetingID>/<UID>.<ext>`, cache hits, ZIP extraction |
| Documentation site config   | `mkdocs.yml` (repo root)                   | `nav`, `theme.name = material`, plugins, `exclude_docs: **/AGENTS.md`; `site_url` = the GitHub Pages address, deployed by `.github/workflows/pages.yml` |
| Docs toolchain              | `pyproject.toml`, `uv.lock` (repo root)    | dependency group `docs`; tasks `docs`, `docs-serve` |
| Architecture decisions      | `docs/architecture/decisions/`             | `NNNN-kebab-title.md` (Nygard), `index.md` table + add-a-record workflow |
| Vault file                  | `internal/vault/vault.go`                      | `Open(configDir)`, `vault.enc`                                      |
| Vault on-disk format        | `internal/vault/vault.go`                      | `[salt 32][nonce 12][ciphertext+tag]`, Argon2id params              |
| Credential sources          | `internal/cli/auth.go` (`resolveCredentials`)  | SecretSpec → vault → `auth login --cookies "<header>"` (browser import); `ETSI_PORTAL_TOOL_VAULT_PASSPHRASE` (vault only)   |
| Session cache               | `internal/session/store.go`                    | `~/.config/etsi-portal-tool/<profile>/session.json`                           |
| TLS impersonation profiles  | `internal/tlsclient/tlsclient.go`              | SURF (Chrome/Firefox)                                               |
| Portal REST endpoints       | `internal/portal/client.go`, `meetings.go`     | `Meetings.svc/GetMeetings`, `IsLoggedIn`                            |
| Committee registry + TBIDs  | `internal/portal/committee.go`                 | `KnownCommittees`, `FetchCommittees()`                              |
| TDoc scrape / download URLs | `internal/portal/documents.go`, `download.go`  | `/tb.aspx?...`, `/TDocOutput/TDoc.aspx?uid=N`                       |
| Work-programme scrape URL   | `internal/portal/workitems.go`                 | `/Portal_WI/form1.asp?tbid=N&SubTB=N,634&Alone=1`                   |
| Portal types                | `internal/portal/types.go`                     | `Committee`, `TBID`, meeting/TDoc structs                           |
| Standards catalogue feed    | `internal/portal/standards.go`                 | `www.etsi.org/custom/standardssearch/data.php` (JSON, 50/page); vocabulary `standardssearch.php` |
| Work-item Word source URL   | `internal/portal/workitem_word.go`             | `LogonRedirection.asp?wki_id=N` (member-only)                      |
| Standards web page          | `internal/web/standards.go`                    | `/standards`, `/standards/partials/results`, `/standards/draft/{wki}` |
| Web routes + middleware     | `internal/web/server.go`                       | chi router, `requireAuth`, CSRF, session cookie `etsi_web_session`  |
| HTTP handlers + view-models | `internal/web/handlers.go`                     | `baseData`, `{{ .CSRFField }}`                                      |
| Template loader             | `internal/web/templates.go`                    | `//go:embed templates/*`                                            |
| Vendored web libs           | `internal/web/static/vendor/`                  | `pico.min.css` v2.0.6, `htmx.min.js` v2.0.4                         |
| PWA assets                  | `internal/web/static/`                         | `manifest.webmanifest`, `sw.js`, `app.js`                           |
| README banner               | `assets/readme/banner.png`                     | 1680×360 PNG, referenced from the README header                    |
| Cobra command tree          | `internal/cli/*.go`                            | root, auth, serve, meetings, tdoc, …                                |
| TDoc identity defaults      | `internal/config/config.go` (`ResolveTDocIdentity`) | flag → `ETSI_SOURCE`/`ETSI_CONTACT` → `config.json`; no built-in default |
| Build/test tasks            | `.config/mise/conf.d/go.toml`                  | `mise run build\|vet\|test`                                         |
| Python structural sorter    | `pyreorder.toml`, `.config/mise/conf.d/format.toml` | `mise run pyreorder-check\|pyreorder-run`; pin in `.config/mise/config.toml` (`"pyreorder" = "latest"`) |
| Release build + publish     | `scripts/release_build.sh`, `scripts/build_wheels.py`, `scripts/release_notes.py`, `.github/workflows/release.yml`, `.github/workflows/publish_forge.py` | `mise run release` bumps, tests, tags and pushes; the workflow builds, publishes (GitHub + PyPI) and mirrors |
| Go module                   | `go.mod`                                       | `module github.com/jr2804/etsi-portal-tool`, Go 1.27.1          |
| Issue tracker (beads)       | `.beads/`                                      | `config.yaml` (`issue-prefix: etsi`, `sync.remote` = GitHub); `issues.jsonl` + `interactions.jsonl` = tracked export; `embeddeddolt/` = the Dolt DB (gitignored), history on `origin` ref `refs/dolt/data` |
