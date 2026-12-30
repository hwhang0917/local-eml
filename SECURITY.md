# Security policy

## Supported versions

Only the latest stable release gets security fixes. Fixes ship as a new
release, so update through the app's update banner, your package manager,
or the download on the [releases page](https://github.com/hwhang0917/local-eml/releases).

## Reporting a vulnerability

Please **don't open a public issue** for a security problem.

Report it privately through GitHub instead:
[Report a vulnerability](https://github.com/hwhang0917/local-eml/security/advisories/new).
Only the maintainer can see the report.

A useful report includes:

- the local-eml version (`local-eml version`) and your OS
- what an attacker can do, and what they need first (for example, a crafted
  `.eml` or backup file, a web page open in the same browser, or a local user
  account on the same machine)
- steps or a sample file that reproduce it

This is a one-person project, so replies are best effort. You can expect a
first answer within a week. Once a fix is released, the advisory is
published with credit to you, unless you'd rather stay anonymous.

## Scope

local-eml runs on your own computer and keeps your mail there. Good things
to report include:

- an email, attachment, mailbox, or backup file that runs script, reads
  files, or writes outside the library when imported or opened
- a web page or another program on the same machine reaching the local
  server or its data without signing in
- the IMAP, Gmail or Outlook import changing anything on the mail server
  (it's meant to be [read-only](https://local-eml.runfridge.dev/docs/read-only))
- leaks of stored passwords, OAuth tokens, or the MCP secret masking
- the updater installing a file that doesn't match the release checksums, or
  whose signed build provenance doesn't show it came from this repository's
  release workflow

Out of scope: problems that need someone who already controls your OS
account, and the docs site's build tools (they never run for visitors).
