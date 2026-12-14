---
name: install-local-eml
description: Install Local Eml (a local, offline email archive for .eml, .mbox and .pst files) on this computer. Asks the user which install method they want, then runs it and checks that it works.
---

# Install Local Eml

Local Eml keeps old email on the user's own computer and lets them search and read it offline. It is a single program with no account and no cloud service. Source and releases: <https://github.com/hwhang0917/local-eml>. Full install guide: <https://local-eml.runfridge.dev/docs/install>.

Follow these steps in order. Use only the commands in this file. Don't guess other package names, URLs or flags.

## 1. Look at the computer (read-only)

Find out, without changing anything:

- The operating system: Windows, macOS or Linux. On Linux, the distribution (for example from `/etc/os-release`).
- The CPU: `amd64` (x86_64) or `arm64` (aarch64, Apple silicon).
- Which package managers are already installed: `brew`, `scoop`, `winget`, `yay` (or another AUR helper), `apt`, `dnf`, `zypper`.
- Whether Local Eml is already installed: `local-eml version`. If it is, tell the user the version and ask whether they want to update or reinstall instead (see "Updating" in the install guide).

Local Eml runs on desktop computers only (Windows, macOS, Linux). If this is a phone, a tablet or a server the user can't open a browser on, stop and tell them.

## 2. Ask the user which way to install. Do not skip this.

Don't pick for the user, even if one choice looks obvious. Show them the options that work on this computer, in their language, with a one-line description each, and wait for their answer. Suggest option 1 unless the user says they don't want anything running in the background, and say why.

1. **Background service with the install script (recommended).** Downloads the latest release, checks its SHA-256 checksum, puts `local-eml` on the PATH, and sets it to start with the computer. It stays running at <http://localhost:7878> and keeps fetching new IMAP mail. Updates: **Settings → About → Check for updates** in the app. No administrator rights needed. It updates itself and skips the Windows and macOS warning screens that a downloaded file gets.
2. **Package manager.** Homebrew (macOS, Linux), Scoop or winget (Windows), AUR (Arch, Manjaro), or the .deb / .rpm package (Debian, Ubuntu, Fedora, RHEL, openSUSE). The package manager handles updates. Only offer the ones that fit this OS.
3. **Download and double-click (portable).** Nothing is installed and no service is set up. Local Eml opens in its own window and quits when the window is closed. Good for trying it out, or for someone who never wants it running in the background. Updates: the user downloads the new file.
4. **No install at all.** The demo (<https://local-eml.runfridge.dev/demo/>) and the web version (<https://local-eml.runfridge.dev/app/>) run in Chrome or Edge. They can't use IMAP, S3, backups or AI agents. If the user picks this, give them the links and stop.

If the user picks option 2, ask a second question: **should Local Eml also run as a background service** (start with the computer, always at <http://localhost:7878>, keep fetching IMAP mail), or only when they open it? Suggest yes. Say that they can change this later with `local-eml install` and `local-eml uninstall`.

If the user wants a port other than 7878, ask for it now.

Before running anything that uses `sudo` or changes system settings, say what it does and get a yes.

## 3. Install

In the commands below, replace `amd64` with `arm64` on ARM computers.

### Option 1: Background service with the install script

Linux and macOS:

```bash
curl -fsSL https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/install.sh | sh
```

Windows (PowerShell):

```powershell
irm https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/install.ps1 | iex
```

For another port, set it first: `LOCAL_EML_PORT=9000 curl … | sh` on Linux and macOS, or `$env:LOCAL_EML_PORT=9000` in PowerShell.

On Linux and macOS the script installs to `~/.local/bin`. If it prints a note that this folder isn't on the PATH, tell the user and offer to add it to their shell's rc file.

### Option 2: Package manager

| System | Command |
|---|---|
| macOS, Linux (Homebrew) | `brew install hwhang0917/tap/local-eml` |
| Windows (Scoop) | `scoop bucket add hwhang0917 https://github.com/hwhang0917/scoop-bucket` then `scoop install hwhang0917/local-eml` |
| Windows (winget) | `winget install hwhang0917.LocalEml` |
| Arch Linux, Manjaro (AUR) | `yay -S local-eml-bin` (or the user's own AUR helper) |
| Debian, Ubuntu | `curl -fLO https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-linux-amd64.deb` then `sudo apt install ./local-eml-linux-amd64.deb` |
| Fedora, RHEL | `sudo dnf install https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-linux-amd64.rpm` |
| openSUSE | `sudo zypper install https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-linux-amd64.rpm` |

The winget listing may still be waiting for Microsoft's review. If winget can't find `hwhang0917.LocalEml`, tell the user and offer Scoop or the install script instead.

If the user wants the background service, run this once after the package is installed (add `--port <n>` for another port):

```bash
local-eml install --yes
```

`--yes` skips the confirmation question, so only use it after the user has said yes in step 2.

### Option 3: Download and double-click

Download the file into the user's Downloads folder (or a folder they name):

- Windows: <https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-windows-amd64.exe>
- macOS, Apple silicon: <https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-darwin-arm64.app.zip>
- macOS, Intel: <https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-darwin-amd64.app.zip> (unzip it to get **Local Eml.app**)
- Linux: <https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-linux-amd64> (then `chmod +x` it)

Then tell the user where the file is and what to expect the first time they open it:

- Windows may say **"Windows protected your PC"**. Click **More info**, then **Run anyway**.
- macOS says it can't verify the developer. Open **System Settings → Privacy & Security**, click **Open Anyway** next to the message about Local Eml, and open the app again. (On macOS 14 or earlier, right-click the app and choose **Open**.)
- The window needs the system's web view: WebView2 on Windows (part of Windows 11), nothing extra on macOS, and GTK 4 with WebKitGTK 6.0 on Linux (`libgtk-4-1` and `libwebkitgtk-6.0-4` on Debian 12 / Ubuntu 24.04 or newer). Without it, Local Eml opens in a Chrome or Edge window instead.

Let the user open it themselves. It opens a window, so don't start it from a terminal session that will be closed.

## 4. Check that it works

- `local-eml version` prints the version (options 2 and 3).
- For the background service: `curl -s http://127.0.0.1:7878/healthz` returns JSON with `"app":"local-eml"` and `"status":"ok"`. If the port was taken, the service may have moved to the next free port (up to 7897); its log says which one.

If something fails, read the error, check the troubleshooting page (<https://local-eml.runfridge.dev/docs/troubleshooting>), and tell the user what happened. Don't try other install methods without asking.

## 5. Tell the user how to start

- **Double-click:** open the downloaded file. Local Eml signs them in by itself.
- **Background service:** open <http://localhost:7878>. The first time, the page asks for a session token. They get it by running `local-eml token` in Terminal or Command Prompt and pasting what it prints. The token is a password: don't print it into the chat unless the user asks you to.
- Next steps: import `.eml` files, a folder, a `.zip`, an `.mbox` or a `.pst` on the **Import** page, or connect an IMAP account (<https://local-eml.runfridge.dev/docs/import>).
- Removing it later: <https://local-eml.runfridge.dev/docs/install#uninstall>. Uninstalling keeps their mail unless they ask for it to be deleted.
