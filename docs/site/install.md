# Install

Local Eml is a single program file. You can run it in three ways:

| | Double-click | Background service | Package manager |
|---|---|---|---|
| Needs a terminal | No | Once, to install | Once, to install |
| Starts with the computer | No | Yes | If you run `local-eml install` |
| Fetches new IMAP mail | While the window is open | All the time | All the time, after `local-eml install` |

If you're not sure, use the first one.

## Download and double-click

Download the file for your system from the [latest release](https://github.com/hwhang0917/local-eml/releases/latest) and open it. Local Eml opens in its own browser window. A few minutes after you close the window, the program quits, and nothing is left running.

**Windows:** download `local-eml-windows-amd64.exe` (or `-arm64` for ARM laptops). The first time you open it, Windows may say **"Windows protected your PC"**. It does this for any new program it hasn't seen many people use. Click **More info**, then **Run anyway**.

**macOS:** download `local-eml-darwin-arm64.app.zip` for Apple silicon Macs or `local-eml-darwin-amd64.app.zip` for Intel Macs. Unzip it and double-click **Local Eml**. macOS will say it can't verify the developer, because the app isn't from the App Store and isn't notarized by Apple. Open **System Settings → Privacy & Security**, scroll down to the message about Local Eml, click **Open Anyway**, and then open the app again. On macOS 14 or earlier, right-click the app and choose **Open** instead.

**Linux:** download `local-eml-linux-amd64` or `-arm64`, make it executable with `chmod +x`, and run it. It opens in your default browser.

When you run it this way, new mail is only fetched while the window is open. If the background service is already running, double-clicking opens a window onto the service instead of starting a second copy.

If you want each double-click to start empty and leave nothing behind, see [temporary sessions](./privacy#temporary-sessions).

## Background service (Linux, macOS, Windows)

**Linux / macOS**

```bash
curl -fsSL https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/install.sh | sh
```

**Windows (PowerShell)**

```powershell
irm https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/install.ps1 | iex
```

The script downloads the latest release, checks that the file wasn't corrupted or altered, and sets Local Eml up to start automatically. When it's done, open <http://localhost:7878>. The first time, the page asks for a session token. The page walks you through getting one: open Command Prompt (Windows) or Terminal (macOS), copy the command with the **Copy** button, paste it there and press Enter, then paste the token it prints back into the page. Double-clicking the program also works and signs you in automatically. See [session token](./settings-cli#session-token) for why this is needed.

To use a port other than 7878, set `LOCAL_EML_PORT` before running the script, for example `LOCAL_EML_PORT=9000 curl … | sh`, or `$env:LOCAL_EML_PORT=9000` in PowerShell. Whichever port you choose, only your own computer can connect to it.

## Package managers

Each of these installs the program and adds the `local-eml` command. The package manager takes care of updates, so the app's own updater is turned off for copies installed this way. To have Local Eml start with the computer and keep fetching IMAP mail, run `local-eml install` once afterwards.

**macOS and Linux: Homebrew**

```bash
brew install hwhang0917/tap/local-eml
```

**Windows: Scoop**

```powershell
scoop bucket add hwhang0917 https://github.com/hwhang0917/scoop-bucket
scoop install hwhang0917/local-eml
```

Scoop also adds Local Eml to the Start menu. Quit Local Eml before you run `scoop update`, because Windows can't replace a program while it's running.

**Windows: winget**

```powershell
winget install hwhang0917.LocalEml
```

::: info
The winget listing is still waiting for review. Until it's approved, use Scoop or one of the methods above.
:::

**Arch Linux and Manjaro: AUR**

```bash
yay -S local-eml-bin
```

Any AUR helper works, as does `makepkg -si` in a clone of `https://aur.archlinux.org/local-eml-bin.git`.

**Debian, Ubuntu and Linux Mint: .deb**

```bash
curl -fLO https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-linux-amd64.deb
sudo apt install ./local-eml-linux-amd64.deb
```

**Fedora and RHEL: .rpm**

```bash
sudo dnf install https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-linux-amd64.rpm
```

On openSUSE, use `sudo zypper install` with the same link. On ARM computers, replace `amd64` with `arm64`. The .deb and .rpm files come from the release page, not from a package repository, so `apt upgrade` and `dnf upgrade` won't see new versions: to update, run the same commands again. Both also add Local Eml to your applications menu.

::: info
The .deb and .rpm files are included from version 0.19.0 on.
:::

## Use it in a browser, without installing

Two versions run the real app inside a browser tab. Both need a recent Chrome or Edge on a computer, download about 30 MB, and upload nothing.

| | [Demo](https://hwhang0917.github.io/local-eml/demo/) | [Web version (beta)](https://hwhang0917.github.io/local-eml/app/) |
|---|---|---|
| Starts with | A sample mailbox, or your own files | Your own files |
| After you close the tab | Everything is gone | Your mail is still there next time, in this browser on this computer |
| In another browser or on another computer | | Starts empty: nothing is synced |
| IMAP, S3, backups, updates, AI agents | Not available | Not available |

The web version keeps your mail in the browser's own storage, not in a file you control. The browser can delete it, for example when you clear browsing data, use a private window, run low on disk space, or (in Safari) don't open the page for 7 days. Export a copy now and then, and use the downloaded app for mail you can't lose. To move your library from the web version to the downloaded app, see [the FAQ](/faq#web-to-desktop).

## Updating

- Background service: go to **Settings → About**, check for updates, and install. The service restarts on its own.
- Double-click: download the new file from the releases page and use it instead of the old one.
- Homebrew: `brew upgrade local-eml`.
- Scoop: `scoop update local-eml`.
- winget: `winget upgrade hwhang0917.LocalEml`.
- AUR: your AUR helper's update, for example `yay -Syu`.
- .deb or .rpm: run the install commands again.

If you also ran `local-eml install`, restart the service after a package-manager update so it runs the new version: run `local-eml install` again.

## Checking a download

You can confirm that a file really came from this project's release process. Each release file has a [build provenance attestation](https://docs.github.com/en/actions/security-for-github-actions/using-artifact-attestations), which you can check with the GitHub CLI:

```bash
gh attestation verify local-eml-linux-amd64 --repo hwhang0917/local-eml
```

Each release also includes a `SHA256SUMS` file listing the checksums of all its files.

## Uninstall

```bash
# Linux / macOS
curl -fsSL https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/uninstall.sh | sh

# Windows
irm https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/uninstall.ps1 | iex
```

If you connected AI agents, [remove Local Eml from them](./ai-agents#disconnecting-an-agent) first.

If you installed with a package manager, run `local-eml uninstall` to remove the background service (if you set one up), then remove the program the same way you installed it: `brew uninstall local-eml`, `scoop uninstall local-eml`, `winget uninstall hwhang0917.LocalEml`, `sudo pacman -R local-eml-bin`, `sudo apt remove local-eml` or `sudo dnf remove local-eml`. Your mail stays where it is. Otherwise use the scripts above.

This removes the program and the service but keeps your mail. To delete your mail and settings as well, use these instead:

```bash
# Linux / macOS
curl -fsSL https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/uninstall.sh | sh -s -- --purge
```

```powershell
# Windows
& ([scriptblock]::Create((irm https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/uninstall.ps1))) -Purge
```
