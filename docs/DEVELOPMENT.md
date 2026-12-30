# Development

## Requirements

- Go ≥ 1.25
- Node ≥ 22
- `jq`

## Build & run

```bash
git clone https://github.com/hwhang0917/local-eml.git
cd local-eml

make install            # npm ci (web/, exact lockfile) + go mod download
make build              # copies VERSION into web/package.json, builds the SPA, then the Go binary
./local-eml serve       # http://localhost:7878
```

Common make targets:

```text
make build        sync-version + web-build + go-build (single self-contained binary)
make web-dev      Vite dev server on :5173 (proxies /api → :7878)
make run          go run ./cmd/local-eml serve
make check        gofmt + go vet + go test ./... -race + the updater's sigstore-go comparison
make cover        go test with coverage; prints the total, writes coverage.out
make layout-test  Playwright: every page in en/ko/ja/zh from 360px up, fails on broken line wraps
make bench        Docker benchmark of import, list and search at 10k/100k emails (bench/README.md)
make cross        Cross-compile all 6 platforms into dist/
```

Before opening a pull request, read [CONTRIBUTING.md](../CONTRIBUTING.md) and fill in the checklist in `.github/pull_request_template.md`. AI coding agents get the same project rules from [AGENTS.md](../AGENTS.md) (`CLAUDE.md` imports it). Conduct: [CODE_OF_CONDUCT.md](../CODE_OF_CONDUCT.md). Security reports: [SECURITY.md](../SECURITY.md).

`make build` and the release builds pass `-tags wails,production,purego`: app mode then opens in a window of its own ([Wails](https://wails.io) v3, `cmd/local-eml/window_wails.go`), still with `CGO_ENABLED=0`. `purego` selects Wails' CGO-free backend on macOS and Linux, which Wails marks experimental. A plain `go build ./cmd/local-eml` and `go test` leave the tags out; that binary opens a browser window instead, the same fallback a tagged build uses when the system web view is missing.

## CLI

```text
local-eml <command> [flags]

  app [--ephemeral] [--offline]
                           open in its own window; stops when the window closes (default)
  serve [--port 7878] [--ephemeral] [--offline]
                           run the local web server (loopback only)
  install [-y|--yes] [--port 7878]
                           start in the background at sign-in (systemd/launchd/Windows startup)
  uninstall [-y|--yes]     stop and unregister the background service
  token                    print the session token the API and a browser need
  mcp [--port N]           connect an AI agent over stdio (turn it on in Settings > AI agents)
  license [--third-party]  print the GPL-3.0 license, or the third-party notices
  version | -V | --version
```

`--offline` (or `LOCAL_EML_OFFLINE=1`) makes no network connections at all until the next start
without it: IMAP, S3, sign-in and the update check are refused in `internal/netguard`, before any
DNS lookup. Every outbound connection is built there, and `internal/netguard/outbound_test.go`
fails when code anywhere else dials on its own.

`--ephemeral` (or `LOCAL_EML_EPHEMERAL=1`) runs a temporary session: the data folder is a fresh
`local-eml-session-*` directory under the OS temp dir, removed on shutdown, and leftovers from
crashed sessions are swept on the next launch. It is ignored when running as a service.

`install` / `uninstall` prompt `[Y/n]` (Enter accepts) by default; `--yes` skips for automation.

## Experimental features

Some features ship in every build but stay hidden until they are released. Turn them on for one
run with `LOCAL_EML_EXPERIMENTAL` (comma-separated names, or `all`):

```sh
LOCAL_EML_EXPERIMENTAL=gmail-oauth local-eml serve
```

The log says `experimental features on` at startup when one is. A background service doesn't
inherit your shell's variables: on Linux add `Environment=LOCAL_EML_EXPERIMENTAL=gmail-oauth`
with `systemctl --user edit local-eml`; on Windows run `setx LOCAL_EML_EXPERIMENTAL gmail-oauth`
and restart Local Eml.

Releasing one is a one-line change: set it to `true` in `released` in
`internal/experiment/experiment.go`.

| Name | What it turns on |
| --- | --- |
| `gmail-oauth` | **Google account** under IMAP import → Sign in with. Reads Gmail read-only over the Gmail API. Waits on Google's verification of the restricted `gmail.readonly` scope. |

### Gmail sign-in (`gmail-oauth`)

Google sign-in reads the mailbox over the Gmail API with `gmail.readonly`, not IMAP: Gmail's IMAP
only accepts the full-access `https://mail.google.com/` scope (read, write, send and permanently
delete). Labels are the folders (system labels named as Gmail's IMAP names them, plus
`[Gmail]/All Mail`), background sync follows the History API, and there is no live push (the
interval poll picks up new mail). It needs a Google Cloud project with the **Gmail API** turned
on and an OAuth client of type **Desktop app**. Local Eml's own client (Google Cloud project
`local-eml`) has its ID in `internal/mailauth/providers.go`. Its secret is never committed (GitHub
push protection blocks it, and Google may disable a client whose secret shows up in public code):
release builds bake it in with `-ldflags -X .../mailauth.GoogleClientSecret=` from the
`GOOGLE_CLIENT_SECRET` Actions secret, `make build` does the same from
`LOCAL_EML_GOOGLE_CLIENT_SECRET`, and that variable also works at run time:

```sh
LOCAL_EML_EXPERIMENTAL=gmail-oauth \
LOCAL_EML_GOOGLE_CLIENT_SECRET=GOCSPX-... \
local-eml serve
```

`LOCAL_EML_GOOGLE_CLIENT_ID` swaps in another client.

A desktop client's secret isn't secret: it ships in every copy, and Google says so for installed
apps. Sign-in uses the browser with PKCE and a redirect to `http://127.0.0.1:<port>`; there is no
device code, because Google's device flow doesn't allow the Gmail scope. While the consent screen
is in **Testing**, only the listed test users can sign in, and Google expires their refresh tokens
after 7 days, so background sync then asks for a new sign-in.

## Data layout

- `~/.local-eml/eml/<sha256>.eml`: raw messages, named by content hash
- `~/.local-eml/db/local-eml.db`: SQLite with FTS5
- `~/.local-eml/logs/local-eml.log`: append-only log, same as stderr. Rotates daily to `local-eml-YYYY-MM-DD.log`; rotated days older than 30 days are deleted (`internal/logrotate`)
- `~/.local-eml/keys/secret.key`: key for stored IMAP passwords, only when no OS keychain answers. Otherwise the key is in the keychain (service `local-eml`, account = absolute key file path) and `keys/secret.key.in-keychain` marks that. `LOCAL_EML_KEYRING=off` forces the file; temporary sessions always use the file (`internal/secret`)
- `~/.local-eml/session-token`: API session token
- `~/.local-eml/prefs.json`: launch preferences that must survive a library wipe (`internal/prefs`)
- `~/.local-eml/mcp.json`: AI-agent (MCP) switch and its token, kept out of the database so backups never carry it (`internal/mcpconf`)
- `~/.local-eml/packs/`: optional downloads such as the Japanese reading dictionary, created on first use

`%USERPROFILE%\.local-eml\` on Windows.

## Inspecting logs

```bash
# Linux (systemd user)
journalctl --user -u local-eml -f
journalctl --user -u local-eml -o json | jq

# macOS (launchd)
log show --predicate 'process == "local-eml"' --info --last 1h

# Anywhere
tail -F ~/.local-eml/logs/local-eml.log
```

Set `LOCAL_EML_LOG_LEVEL=debug|info|warn|error` in the service environment to tune verbosity.

The database is read through a 256 MB memory map (`mmap_size` in the DSN, `internal/store/sqlite.go`). Settings > Maintenance turns it off for the next start (`database_mmap_off` in `prefs.json`); `LOCAL_EML_MMAP=off|on` overrides that switch. Off means `store.NoMmap()`, for a data folder on a network share or removable drive, where a failed read under a map kills the process (SIGBUS) instead of returning an error. The browser app always runs without it.

## Architecture

```
┌────────────────────────────────────────────────────────────────┐
│ local-eml (single Go binary, loopback-only)                    │
│                                                                │
│   Vue 3 SPA  ←  go:embed web/dist                              │
│       │                                                        │
│       │ /api/...   /api/imports/:id/events (SSE)               │
│       ▼                                                        │
│   HTTP server (chi router)                                     │
│       │                                                        │
│       ├─► Importer — pluggable Sources behind one              │
│       │     driver: file/dir/zip, mbox, PST, S3, IMAP, Gmail;  │
│       │     SHA-256 dedup, async via Hub pub-sub (SSE)         │
│       │                                                        │
│       ├─► Exporter — writes the library to a streaming         │
│       │     zip, or uploads to S3 (skip-existing)              │
│       │                                                        │
│       ├─► Sanitizer (bluemonday + remote-image gating; cid     │
│       │     and large inline images get URLs of their own)     │
│       │                                                        │
│       └─► Store (SQLite + FTS5, folded side index for          │
│             accents and letters like ß, ł, ё)                  │
└────────────────────────────────────────────────────────────────┘
```

| Layer | Stack |
|---|---|
| Backend | Go, chi, `modernc.org/sqlite` (pure-Go), enmime, bluemonday, kardianos/service, aws-sdk-go-v2 (S3), go-imap/v2 (IMAP) |
| Frontend | Vue 3, Vite, TypeScript, Tailwind v4, reka-ui (shadcn-vue primitives), vue-i18n, vue-sonner; attachment previews: rhwp (HWP/HWPX, WASM), docx-preview, pptx-to-html (PPTX), SheetJS (vendored in `web/vendor/`, from cdn.sheetjs.com), highlight.js + marked + DOMPurify (code and Markdown) |
| Service | systemd user-unit (Linux), LaunchAgent (macOS), per-user Run key at sign-in (Windows) |

## Third-party license notices

`npm run build` writes `web/dist/THIRD_PARTY_NOTICES.txt`: the license texts and NOTICE files of every npm package in the bundle (found from the bundle itself, see `web/third-party/notices.ts`) and every Go module compiled into the binary. It also copies the root `LICENSE` to `web/dist/LICENSE.txt`. The binary embeds both: the app serves them from **Settings → About** and **Attributions**, and `local-eml license [--third-party]` prints them. Each GitHub release attaches both files, packs them with every Linux and Windows binary into `local-eml-<os>-<arch>.zip` together with a `README.txt` pointing at the tagged source (`scripts/release-zip.sh`), and puts them in the macOS app's `Contents/Resources` (`scripts/macos-bundle.sh`). The bare binaries stay as they are because the install scripts, the in-app updater and the package managers download them by name.

The Go half comes from `web/third-party/go-notices.txt`, which is committed because the web build has no Go toolchain in CI. After changing `go.mod`, regenerate it:

```sh
go run scripts/gen-go-notices.go
```

CI only warns when it is stale (Dependabot bumps `go.mod` without it), and the release workflow regenerates it before building, so a release never ships stale notices. Regenerating it in the PR that changes `go.mod` is still preferred. An npm package published without a license file fails the web build until its upstream license is added as `web/third-party/licenses/<name>.txt` (scoped names use `__` for `/`).

## Bundled trust data

Two checks run without asking the operating system, so the lists they trust are committed and need a refresh now and then:

- **S/MIME signatures** (`internal/mailsig`) trust the certificate authorities in `internal/mailsig/data/smime-roots.pem`, Mozilla's list for email. The header of `scripts/gen-smime-roots.go` says how to download the source and regenerate it.
- **In-app updates** (`internal/updater/sigstore.go`) verify each release file's Sigstore build provenance against `internal/updater/sigstore_trusted_root.json`, a copy of [`trusted_root.json`](https://github.com/sigstore/root-signing/blob/main/targets/trusted_root.json). Replace it when Sigstore announces new keys; no test warns when it is out of date. The verifier is hand-written on the standard library to keep sigstore-go out of `go.mod`. `internal/updater/sigstoreoracle` is a separate module that compares it with sigstore-go on real and tampered attestations; `make test` and CI run it.

## CI

`.github/workflows/ci.yml` runs on pushes to `main` and on pull requests, except changes that touch only Markdown, `docs/` or issue templates:

- **go**: Go license notices check (warning only), `go vet` (also with the release build tags), the read-only guard (`TestIMAPImportNeverWritesToTheMailbox`, `TestReadOnlyGuardCatchesWrites`, `TestGmailReadOnly`: IMAP and the Gmail API never write), `go test -race`, the updater's signature check against sigstore-go, coverage, `govulncheck`.
- **web**: syncs `VERSION`, installs from the lockfile and builds the SPA.
- **layout**: `make layout-test`, only when the change touches `web/` or `ci.yml` (a `changes` job reads the file list; `go-notices.txt` alone doesn't count), so Go-only and Dependabot PRs skip it.
- **coverage-badge**: on `main`, pushes the coverage badge JSON to the orphan `badges` branch.

## Releasing

`VERSION` at the repo root is the single source of truth; binaries take their version from it, not from the tag. `main` is squash-merge only, so a release goes through a pull request:

1. Branch `release/vX.Y.Z` from `main` and bump `VERSION`, `web/package.json` and the two version fields in `web/package-lock.json` in one `chore: release vX.Y.Z` commit. `scripts/release.sh <major|minor|patch>` does the bump, but it also makes a local tag: delete that tag, because the commit it points at won't land on `main`.
2. Open and squash-merge the PR.
3. Push a signed, annotated tag `vX.Y.Z` on the squash commit on `main` (check that `VERSION` there is the new version).

The tag push runs `.github/workflows/release.yml`: it regenerates the Go license notices, cross-compiles six binaries (`linux|darwin|windows`-`amd64|arm64`), generates `SHA256SUMS`, signs build provenance attestations (`gh attestation verify <file> --repo hwhang0917/local-eml`), and publishes a Release whose notes [git-cliff](https://git-cliff.org) writes from the commits since the previous stable tag (`cliff.toml`). A tag with a suffix (`v0.19.0-rc.1`) becomes a pre-release, never marked latest; because releases are immutable, it is created as a draft, then published once its assets are uploaded.

The release also carries `.deb` and `.rpm` packages for Linux amd64/arm64, built from `packaging/nfpm.yaml` with [nfpm](https://nfpm.goreleaser.com) and installed on Ubuntu and Fedora before publishing.

### Package managers

For a stable tag, `release.yml` then calls `.github/workflows/packages.yml`, which renders the Homebrew formula, Scoop manifest and AUR `PKGBUILD` with `packaging/render.sh`, installs each one on its own platform, and pushes them. It also opens a winget pull request:

| Channel | Where | Secret |
|---|---|---|
| Homebrew | `hwhang0917/homebrew-tap`, `Formula/local-eml.rb` | `TAP_GITHUB_TOKEN` |
| Scoop | `hwhang0917/scoop-bucket`, `bucket/local-eml.json` | `TAP_GITHUB_TOKEN` |
| AUR | `aur.archlinux.org/local-eml-bin` | `AUR_SSH_PRIVATE_KEY` |
| winget | pull request to `microsoft/winget-pkgs` (`hwhang0917.LocalEml`) from the owner's fork | `WINGET_TOKEN` (classic PAT, `public_repo` + `workflow`) |

`TAP_GITHUB_TOKEN` is a fine-grained personal access token with Contents read and write on the two repositories. A channel whose secret is missing is tested and then skipped. To publish a tag that's already released, or to retry, run **Actions → Packages → Run workflow** with the tag (for example `v0.19.0`); pushing the same version twice changes nothing on Homebrew, Scoop and the AUR, but winget opens a new pull request each time, so re-run it only when winget failed. Pre-releases are never sent to these channels.

Copies installed by any package manager (and anything in `/usr/bin`) turn the in-app updater off and say which command updates them (`internal/updater/managed.go`). `local-eml install` and the AI-agent setup use the path that survives upgrades: Homebrew's `opt/local-eml` instead of the versioned `Cellar` folder, Scoop's `current` instead of the version folder.
