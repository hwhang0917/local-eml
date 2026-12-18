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
make check        gofmt + go vet + go test ./... -race
make cover        go test with coverage; prints the total, writes coverage.out
make cross        Cross-compile all 6 platforms into dist/
```

`make build` and the release builds pass `-tags wails,production,purego`: app mode then opens in a window of its own ([Wails](https://wails.io) v3, `cmd/local-eml/window_wails.go`), still with `CGO_ENABLED=0`. `purego` selects Wails' CGO-free backend on macOS and Linux, which Wails marks experimental. A plain `go build ./cmd/local-eml` and `go test` leave the tags out; that binary opens a browser window instead, the same fallback a tagged build uses when the system web view is missing.

## CLI

```text
local-eml <command> [flags]

  app [--ephemeral]        open in its own window; stops when the window closes (default)
  serve [--port 7878] [--ephemeral]
                           run the local web server (loopback only)
  install [-y|--yes] [--port 7878]
                           start in the background at sign-in (systemd/launchd/Windows startup)
  uninstall [-y|--yes]     stop and unregister the background service
  token                    print the session token the API and a browser need
  version | -V | --version
```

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
│       │     driver: local file/dir/zip, AWS S3, IMAP;          │
│       │     SHA-256 dedup, async via Hub pub-sub (SSE)         │
│       │                                                        │
│       ├─► Exporter — writes the library to a streaming         │
│       │     zip, or uploads to S3 (skip-existing)              │
│       │                                                        │
│       ├─► Sanitizer (bluemonday + cid rewrite +                │
│       │     remote-image gating)                               │
│       │                                                        │
│       └─► Store (SQLite + FTS5)                                │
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

CI fails when it is stale. An npm package published without a license file fails the web build until its upstream license is added as `web/third-party/licenses/<name>.txt` (scoped names use `__` for `/`).

## Releasing

`VERSION` at the repo root is the single source of truth. `scripts/release.sh` bumps it, propagates the new version into `web/package.json` and `web/package-lock.json` (via `npm version`), then asks `[y/N]` and creates a single `Release version vX.X.X` commit with a matching annotated tag. It does not push.

```bash
scripts/release.sh patch       # 0.0.1 -> 0.0.2   (also: minor, major)
git push --follow-tags         # push the commit + tag when ready
```

GitHub Actions (`.github/workflows/release.yml`) then builds the release: it cross-compiles six binaries (`linux|darwin|windows`-`amd64|arm64`), generates `SHA256SUMS`, and attaches everything to a Release whose body is auto-generated from PR titles since the previous tag.

The release also carries `.deb` and `.rpm` packages for Linux amd64/arm64, built from `packaging/nfpm.yaml` with [nfpm](https://nfpm.goreleaser.com) and installed on Ubuntu and Fedora before publishing.

### Package managers

For a stable tag, `release.yml` then calls `.github/workflows/packages.yml`, which renders the Homebrew formula, Scoop manifest and AUR `PKGBUILD` with `packaging/render.sh`, installs each one on its own platform, and pushes them:

| Channel | Where | Secret |
|---|---|---|
| Homebrew | `hwhang0917/homebrew-tap`, `Formula/local-eml.rb` | `TAP_GITHUB_TOKEN` |
| Scoop | `hwhang0917/scoop-bucket`, `bucket/local-eml.json` | `TAP_GITHUB_TOKEN` |
| AUR | `aur.archlinux.org/local-eml-bin` | `AUR_SSH_PRIVATE_KEY` |

`TAP_GITHUB_TOKEN` is a fine-grained personal access token with Contents read and write on the two repositories. A channel whose secret is missing is tested and then skipped. To publish a tag that's already released, or to retry, run **Actions → Packages → Run workflow** with the tag (for example `v0.19.0`); pushing the same version twice changes nothing. Pre-releases are never sent to these channels.

Copies installed by any package manager (and anything in `/usr/bin`) turn the in-app updater off and say which command updates them (`internal/updater/managed.go`). `local-eml install` and the AI-agent setup use the path that survives upgrades: Homebrew's `opt/local-eml` instead of the versioned `Cellar` folder, Scoop's `current` instead of the version folder.
