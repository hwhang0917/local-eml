<!-- Thanks for the PR. See CONTRIBUTING.md for build, test and commit conventions. -->

## What and why

<!-- What does this change, and which issue does it address? "Fixes #123" closes the issue on merge. -->

## Checklist

Tick what applies, and say why in the PR when a box can't be ticked.

- [ ] `make check` passes (and `cd web && npx vue-tsc --noEmit` for web changes).
- [ ] Tests added or updated for changed behaviour.
- [ ] Go dependencies changed: ran `go run scripts/gen-go-notices.go` and committed `web/third-party/go-notices.txt`.
- [ ] No new outbound network calls, or they go through `internal/netguard` and respect Offline mode.
- [ ] Import stays read-only: nothing writes, flags, moves or deletes on the IMAP / Gmail / Outlook side.
- [ ] Email HTML sanitizing, CSP and iframe sandboxing are unchanged, or the change is explained below.
- [ ] New code or dependencies are compatible with GPL-3.0.
- [ ] UI changes: screenshots below, `make layout-test` passes, and new strings are in both `en.json` and `ko.json`.

## Screenshots

<!-- For UI changes. Delete this section otherwise. -->
