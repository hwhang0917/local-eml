# AGENTS.md

Guidance for AI coding agents (Claude Code, Codex, Copilot, Cursor and others) working in this repository or a fork of it. Humans: [CONTRIBUTING.md](CONTRIBUTING.md) and [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md) say the same things at more length.

Local Eml is a local-only archive for `.eml` mail: one pure-Go binary that serves a Vue SPA on `127.0.0.1`. People trust it with years of private mail, so the rules below are guardrails, not style preferences. If a task would break one, stop and tell the person you are working for instead of working around it.

## Guardrails

1. **It is an archive, not a mail client.** No composing, sending, replying or forwarding. Never add SMTP or any send path.
2. **Imports are read-only.** IMAP uses `EXAMINE` and `BODY.PEEK`; the Gmail API path only reads. Never add code that flags, moves, deletes, appends or otherwise writes to a remote mailbox. CI runs a wire-level guard for this: `go test ./internal/importer -run 'TestIMAPImportNeverWritesToTheMailbox|TestReadOnlyGuardCatchesWrites|TestGmailReadOnly'`. Never weaken or skip it.
3. **Loopback only.** The server listens on `127.0.0.1`. Do not add an option to bind `0.0.0.0` or another interface.
4. **Every outbound connection goes through `internal/netguard`.** It is how Offline mode refuses all network access in one place, and `internal/netguard/outbound_test.go` fails when code elsewhere dials on its own. No telemetry, analytics, crash reporting, CDN fonts or remote scripts. A new outbound feature needs the person's explicit go-ahead and must honour Offline mode.
5. **Email HTML stays contained.** Mail is untrusted input. Keep the sanitizer (`internal/sanitize`, bluemonday + remote-image gating), the Content-Security-Policy headers and the iframe sandbox in `internal/server/handlers_emails.go` as strict as they are. Remote images stay blocked until the user allows them. If a change must touch these, explain why in the PR.
6. **AI access stays opt-in and masked.** MCP is off by default and read-only. Text handed to an agent goes through `internal/redact` secret masking; don't add a tool or field that bypasses it.
7. **Pure Go, no CGO.** Release builds use `CGO_ENABLED=0` for six platforms. Don't add a dependency that needs CGO.
8. **License: GPL-3.0.** Only add code or dependencies with compatible licenses. After changing `go.mod`, run `go run scripts/gen-go-notices.go` and commit `web/third-party/go-notices.txt`.
9. **Don't touch user data you weren't asked to.** Never delete or rewrite `~/.local-eml` (the library, database, keys, logs) or a user's original mail files. Never print, log or commit IMAP passwords, OAuth tokens, the app token or mail content.

## Build and check

```bash
make install                    # npm ci + go mod download
make build                      # SPA + binary
make check                      # gofmt + go vet + go test ./... -race
cd web && npx vue-tsc --noEmit  # type-check the SPA
make layout-test                # UI changes: en/ko/ja/zh line breaks from 360px up
```

Run `make check` (and `vue-tsc` for web changes) before you call a change done. Add or update a test next to the code you change.

## Conventions

- [Conventional Commits](https://www.conventionalcommits.org/): `type(scope): message`.
- New UI strings go into both `web/src/locales/en.json` and `ko.json` (English under the Korean key if you can't translate it, and say so).
- One concern per PR. Don't commit `web/dist/` output or `VERSION` bumps.
- Fill in `.github/pull_request_template.md` when you open a PR; its checklist mirrors the guardrails above.
- Security issues go to the repository's **Security → Report a vulnerability** form, never a public issue.
