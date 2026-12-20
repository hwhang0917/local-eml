# Local Eml

[English](README.md) · [한국어](README_ko.md) · [日本語](README_ja.md) · [简体中文](README_zh.md) · **[Documentation](https://local-eml.runfridge.dev/docs/)** · **[Try the demo](https://local-eml.runfridge.dev/demo/)** · **[Web version (beta)](https://local-eml.runfridge.dev/app/)**

[![CI](https://github.com/hwhang0917/local-eml/actions/workflows/ci.yml/badge.svg)](https://github.com/hwhang0917/local-eml/actions/workflows/ci.yml)
[![Coverage](https://img.shields.io/endpoint?url=https%3A%2F%2Fraw.githubusercontent.com%2Fhwhang0917%2Flocal-eml%2Fbadges%2Fcoverage.json)](https://github.com/hwhang0917/local-eml/actions/workflows/ci.yml?query=branch%3Amain)
[![Release](https://github.com/hwhang0917/local-eml/actions/workflows/release.yml/badge.svg)](https://github.com/hwhang0917/local-eml/actions/workflows/release.yml)
[![License: GPL v3](https://img.shields.io/badge/License-GPLv3-blue.svg)](LICENSE)
[![Downloads](https://img.shields.io/github/downloads/hwhang0917/local-eml/total)](https://github.com/hwhang0917/local-eml/releases)

**Open and search old Outlook `.pst`, Gmail and `.eml` mail without Outlook, fully offline.**

Local Eml is a free desktop app that gathers your old mail into one archive on your own computer, so you can search and read it years later without the program it came from.

- **Search Korean, Chinese and Japanese the way you type them.** 초성 (`ㅎㄱ` finds 한국), pinyin (`bj` finds 北京) and Japanese readings (`tokyo` finds 東京), on top of ordinary full-text search.
- **Read-only by design.** It never changes your mailbox. IMAP import only reads, and a test on every build fails if it ever sends a command that writes ([how to check](https://local-eml.runfridge.dev/docs/read-only)).
- **Free and open source.** GPL-3.0. No account, no paid tier, no telemetry.

![The Local Eml library](docs/intro/img/en/library.webp)

It's an archive, not an email client: you can't write, send or reply. If your mailbox is full, copy the old messages out, keep them as ordinary `.eml` files, and still find them later. It runs on desktop computers only, and only your own computer can connect to it.

**Try it without installing.** Both of these run the real app inside your browser. They need a recent Chrome or Edge and download about 30 MB, and nothing is uploaded.

- The [live demo](https://local-eml.runfridge.dev/demo/) comes with a sample mailbox, or opens your own files. Everything resets when you close the tab.
- The [web version (beta)](https://local-eml.runfridge.dev/app/) keeps your mail in that browser on that computer between visits (another browser or computer starts empty). The browser can still delete it (for example when you clear browsing data), so keep a copy, and use the downloaded app for mail you can't lose.

## What you can do

- **Bring in mail from anywhere.** `.eml` files, a folder, a `.zip`, an `.mbox` (Google Takeout, Thunderbird) or an Outlook `.pst`, or pull mail from an IMAP account (Outlook.com and Microsoft 365 just sign in with Microsoft) or an S3 bucket (AWS or an S3-compatible service such as MinIO, Cloudflare R2 or Backblaze B2). Your mail never leaves your machine, unless you choose to let an AI agent read it.
- **Search all your mail at once.** Sender, recipients, subject, body and attachment names, with filters like `from:alice`, `has:attachment` or `after:2019`. Korean, Japanese and Chinese work out of the box, and you can also search them by sound: 초성 for Korean (`ㅎㄱ` finds 한국), pinyin for Chinese (`bj` finds 北京), and readings for Japanese (`tokyo` finds 東京, with an optional dictionary download). Save the searches you use often.
- **Browse by folder, if you like.** Folder view puts accounts and folders on the left, the folder's mail in the middle and the open email on the right, like a desktop mail app. Folders follow where the mail came from: the IMAP folders you import, or the folders inside a `.pst`, `.mbox` or `.zip`.
- **Read old mail without telling anyone.** Many emails hide a tiny image that tells the sender when you open them, and it keeps working for years. Local Eml blocks remote images by default, and remote styles, fonts and scripts can't load either, so trackers stay silent, even in emails from years ago. Pictures sent inside the email still show, and you can load the rest when you want them.
- **Read safely.** HTML mail opens in a locked-down frame, links show where they really go, and messages that look like phishing get a warning. Hangul (HWP, HWPX), Word, Excel and PowerPoint attachments open right in the app, source code and Markdown files are shown formatted, and you can see what's inside a zip without unpacking it. You can also download any message as its original `.eml` file.
- **Find any attachment.** The Attachments page lists every file in every message, so you can find that PDF by name, type, sender or date without remembering which email it came in. File name searches look inside zip attachments too.
- **See who you talk to.** The Contacts page lists everyone in your archive, most mail first. Each person's page shows your conversations, the files they sent and when you were in touch, and `with:`, `from:me` or `to:me` find the same mail in a search.
- **Keep up with new mail.** Turn on background sync for a saved IMAP or Outlook account and new mail arrives within seconds on servers that support IMAP IDLE, with an optional desktop notification. The password or Microsoft sign-in is stored encrypted, and its key sits in your system's keychain (Credential Manager, Keychain or the Linux secret service), or in a private file where there isn't one.
- **Tidy up.** Put messages in colour categories, including ones you make yourself. Select many messages (Shift-click selects a whole run) to categorize them, mark them read or unread or delete them, or delete one while you read it. Print a whole message, or save it as a PDF. Settings → Duplicates finds mail you imported twice and keeps one copy.
- **See what you have.** The Stats page charts your mail over time, shows when mail arrives, who sends the most, and what takes up space.
- **Take it with you.** Export everything as one `.zip`, or upload it to AWS S3 or an S3-compatible service. To hand over just some mail, export a search's results or your selection as `.eml` files, one `.mbox` or a PDF.
- **Ask an AI agent.** If you want, Claude or another agent that supports MCP can search and read your archive for you, read-only. It's off until you turn it on, and passwords and keys found in your mail are masked before the agent sees them.
- **Back it up.** Automatic backup copies new mail into a folder on an external drive, a NAS or a synced cloud folder, daily or weekly, encrypted with a passphrase if you like ([age](https://age-encryption.org) format, so the backup opens even without Local Eml).
- **Stay offline.** No account, no analytics, no telemetry. The app only goes online for IMAP, S3, the update check and remote images you choose to load, and [every connection is listed](https://local-eml.runfridge.dev/docs/network). Offline mode, or starting with `--offline`, blocks all of them.

The app has light and dark themes (or follows your computer). For easier reading, a Colour vision setting adds letters and patterns where colours carry meaning, and you can pick the text size, a reading font (Atkinson Hyperlegible or OpenDyslexic) and wider spacing; see [`ACCESSIBILITY.md`](ACCESSIBILITY.md). The app and the documentation are available in English, Korean, Japanese and Simplified Chinese.

## Performance

Measured on a modest 4-core cloud VM with generated mail in English, Korean, Chinese and Japanese, with real attachments:

| | 10,000 emails | 100,000 emails |
|---|---|---|
| Browse / change page | about 1 ms | about 1 ms |
| Search for a word | about 5–30 ms | about 50–290 ms |
| Chinese or Japanese word | about 7–20 ms | about 55–140 ms |
| 초성, pinyin or Japanese reading | about 15–25 ms | about 160–270 ms |
| Attachments page | about 5–30 ms | about 50–230 ms |
| Memory while importing | about 225 MB | about 280 MB |

Going back to a search or to its next page takes about 1 ms at any size. Importing 10,000 emails with full-size attachments (3.5 GB) takes about a minute, and the library takes up about as much space as your mail plus a small index. Every measurement is on the [Performance](https://local-eml.runfridge.dev/docs/performance) page; reproduce them with `make bench` (Docker).

## Install

**Download and double-click.** Get the file for your system and open it. Local Eml opens in its own window and quits when you close it. There's no installer and no account.

- Windows: [`local-eml-windows-amd64.exe`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-windows-amd64.exe)
- macOS: [`local-eml-darwin-arm64.app.zip`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-darwin-arm64.app.zip) (Apple silicon) or [`-amd64.app.zip`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-darwin-amd64.app.zip) (Intel)
- Linux and other builds: the [latest release](https://github.com/hwhang0917/local-eml/releases/latest)

Windows and macOS warn you the first time you open it. The [install guide](https://local-eml.runfridge.dev/docs/install#download-and-double-click) shows how to get past that.

**Run it in the background.** One command installs Local Eml as a service that starts with your computer and keeps fetching new IMAP mail:

```bash
# Linux / macOS
curl -fsSL https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/install.sh | sh
```

```powershell
# Windows (PowerShell)
irm https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/install.ps1 | iex
```

Then go to <http://localhost:7878>. The first time, the page asks for a session token and shows the command that prints it.

**Or use your package manager**, then run `local-eml install` to start it in the background:

| System | Command |
|---|---|
| macOS, Linux | `brew install hwhang0917/tap/local-eml` |
| Windows (Scoop) | `scoop bucket add hwhang0917 https://github.com/hwhang0917/scoop-bucket`<br>`scoop install hwhang0917/local-eml` |
| Windows (winget) | `winget install hwhang0917.LocalEml` |
| Arch Linux | `yay -S local-eml-bin` |
| Debian, Ubuntu, Fedora | `.deb` and `.rpm` on the [release page](https://github.com/hwhang0917/local-eml/releases/latest) |

**Or ask your AI agent to install it.** Paste this into Claude Code, Codex or another AI agent that can run commands. It asks which way you want (double-click, background service or a package manager) before it changes anything:

```text
Read https://local-eml.runfridge.dev/SKILL.md and install Local Eml on this machine.
```

The [install guide](https://local-eml.runfridge.dev/docs/install) covers ports, updating, checking downloads and uninstalling.

## Documentation

Step-by-step guides:

- [Open .eml files](https://local-eml.runfridge.dev/docs/how-to/open-eml-files)
- [View a Google Takeout .mbox](https://local-eml.runfridge.dev/docs/how-to/takeout-mbox)
- [Open a .pst without Outlook](https://local-eml.runfridge.dev/docs/how-to/pst-without-outlook)
- [Free up Gmail storage](https://local-eml.runfridge.dev/docs/how-to/free-up-gmail)

The [full documentation](https://local-eml.runfridge.dev/docs/) also explains [importing](https://local-eml.runfridge.dev/docs/import), [exports and backups](https://local-eml.runfridge.dev/docs/backup), [search](https://local-eml.runfridge.dev/docs/search) (including Korean 초성검색), [browsing attachments](https://local-eml.runfridge.dev/docs/attachments), [contacts](https://local-eml.runfridge.dev/docs/contacts), [library stats](https://local-eml.runfridge.dev/docs/stats), [receiving new mail](https://local-eml.runfridge.dev/docs/sync), [spam and phishing warnings](https://local-eml.runfridge.dev/docs/spam-phishing), [connecting AI agents over MCP](https://local-eml.runfridge.dev/docs/ai-agents), [where your data is kept](https://local-eml.runfridge.dev/docs/privacy), [settings](https://local-eml.runfridge.dev/docs/settings), [the command line](https://local-eml.runfridge.dev/docs/cli), and [troubleshooting](https://local-eml.runfridge.dev/docs/troubleshooting).

## Contributing

[`docs/DEVELOPMENT.md`](docs/DEVELOPMENT.md) explains how to build and run from source. Please read [`CONTRIBUTING.md`](CONTRIBUTING.md) before opening an issue or pull request. [`ACCESSIBILITY.md`](ACCESSIBILITY.md) covers accessibility: what we aim for, known limits, and how to report a barrier. Licenses for the libraries Local Eml uses are listed in the app under **Settings → About**.

## License

[GNU General Public License v3.0](LICENSE)
