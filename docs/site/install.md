# Install

There are two ways to run Local Eml:

- **[Download and double-click](#download-and-double-click).** Nothing to install. Local Eml runs while its window is open. This is the easiest choice on Windows and macOS.
- **[Run it in the background](#background-service).** It starts with your computer, keeps fetching new IMAP mail, and is always at <http://localhost:7878>. Use the install script or your package manager.

If you're not sure, start with the first one. You can switch later, and your mail stays where it is.

## Download and double-click {#download-and-double-click}

**Windows:** download [`local-eml-windows-amd64.exe`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-windows-amd64.exe) and double-click it. (Use [`-arm64`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-windows-arm64.exe) on ARM laptops.) The first time, Windows may say **"Windows protected your PC"**, as it does for any new program it hasn't seen many people use. Click **More info**, then **Run anyway**.

**macOS:** download [`local-eml-darwin-arm64.app.zip`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-darwin-arm64.app.zip) for Apple silicon or [`local-eml-darwin-amd64.app.zip`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-darwin-amd64.app.zip) for Intel. Unzip it and double-click **Local Eml**. The app isn't notarized by Apple, so macOS says it can't verify the developer. Open **System Settings → Privacy & Security**, click **Open Anyway** next to the message about Local Eml, and open the app again. (On macOS 14 or earlier, right-click the app and choose **Open**.)

**Linux:** download [`local-eml-linux-amd64`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-linux-amd64) (or [`-arm64`](https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-linux-arm64)), make it executable with `chmod +x`, and run it.

Local Eml opens in a window of its own. Close the window and it quits; nothing is left running. Double-clicking while it is open brings that window forward instead of starting a second copy. A tray icon offers **Open Local Eml** and **Exit**.

The window needs the system's web view: the WebView2 Runtime on Windows (part of Windows 11, and installed with Edge on Windows 10), nothing extra on macOS, and GTK 4 with WebKitGTK 6.0 on Linux (`libgtk-4-1` and `libwebkitgtk-6.0-4` on Debian 12 / Ubuntu 24.04 or newer). Where that is missing, Local Eml opens in a Chrome or Edge window instead and quits about 15 seconds after you close it. Set `LOCAL_EML_WINDOW=browser` to always use the browser window. If the background service is already running, double-clicking opens a window onto it instead of starting a second copy. To start empty each time and leave nothing behind, see [temporary sessions](./privacy#temporary-sessions).

## Run it in the background {#background-service}

### Install script (recommended) {#install-script}

One command downloads the latest release, checks it wasn't altered, and sets Local Eml to start with your computer.

```bash
# Linux / macOS
curl -fsSL https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/install.sh | sh
```

```powershell
# Windows (PowerShell)
irm https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/install.ps1 | iex
```

Then open <http://localhost:7878>. The first time, the page asks for a session token and shows you the command that prints it. You copy the command into Terminal (or Command Prompt), run it, and paste the token back. See [session token](./settings-cli#session-token) for why it's needed.

To use another port, set `LOCAL_EML_PORT` first: `LOCAL_EML_PORT=9000 curl … | sh`, or `$env:LOCAL_EML_PORT=9000` in PowerShell. Whatever the port, only your own computer can connect.

### Package managers {#package-managers}

If you'd rather install with your package manager, it also handles updates for you:

| System | Command |
|---|---|
| macOS, Linux (Homebrew) | `brew install hwhang0917/tap/local-eml` |
| Windows (Scoop) | `scoop bucket add hwhang0917 https://github.com/hwhang0917/scoop-bucket`<br>`scoop install hwhang0917/local-eml` |
| Windows (winget)¹ | `winget install hwhang0917.LocalEml` |
| Arch Linux, Manjaro (AUR) | `yay -S local-eml-bin` |
| Debian, Ubuntu, Fedora² | Download the .deb or .rpm, see below |

On Debian and Ubuntu:

```bash
curl -fLO https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-linux-amd64.deb
sudo apt install ./local-eml-linux-amd64.deb
```

On Fedora and RHEL:

```bash
sudo dnf install https://github.com/hwhang0917/local-eml/releases/latest/download/local-eml-linux-amd64.rpm
```

Then run this once to have it start with your computer:

```bash
local-eml install
```

¹ The winget listing is still waiting for Microsoft's review. Until then, use Scoop or the install script.<br>
² On ARM, replace `amd64` with `arm64`. On openSUSE, use `sudo zypper install` with the .rpm link.

## Use it in a browser, without installing

Two versions run the real app inside a browser tab. Both need a recent Chrome or Edge on a computer, download about 30 MB, and upload nothing.

| | [Demo](https://local-eml.runfridge.dev/demo/) | [Web version (beta)](https://local-eml.runfridge.dev/app/) |
|---|---|---|
| Starts with | A sample mailbox, or your own files | Your own files |
| After you close the tab | Everything is gone | Your mail is still there next time, in this browser on this computer |
| In another browser or on another computer | | Starts empty: nothing is synced |
| IMAP, S3, backups, updates, AI agents | Not available | Not available |

The web version keeps your mail in the browser's own storage, not in a file you control. The browser can delete it, for example when you clear browsing data, use a private window, run low on disk space, or (in Safari) don't open the page for 7 days. Export a copy now and then, and use the downloaded app for mail you can't lose. To move your library from the web version to the downloaded app, see [the FAQ](/faq#web-to-desktop).

## Updating

| How you installed | How to update |
|---|---|
| Install script | **Settings → About → Check for updates**. The service restarts by itself. |
| Double-click | Download the new file and use it instead of the old one. |
| Homebrew | `brew upgrade local-eml` |
| Scoop | Quit Local Eml, then `scoop update local-eml` |
| winget | `winget upgrade hwhang0917.LocalEml` |
| AUR | Your AUR helper, for example `yay -Syu` |
| .deb / .rpm | Run the install commands again |

For copies a package manager installed, the in-app updater is turned off and tells you which command to use. If you also ran `local-eml install`, run it again after updating so the service picks up the new version.

## Checking a download

You can confirm that a file really came from this project's release process. Each release file has a [build provenance attestation](https://docs.github.com/en/actions/security-for-github-actions/using-artifact-attestations), which you can check with the GitHub CLI:

```bash
gh attestation verify local-eml-linux-amd64 --repo hwhang0917/local-eml
```

Each release also includes a `SHA256SUMS` file listing the checksums of all its files.

For Linux and Windows there is also a `.zip` of each program (for example `local-eml-windows-amd64.zip`) that holds it together with its license (`LICENSE.txt`), the licenses of the open-source parts it includes (`THIRD_PARTY_NOTICES.txt`) and a `README.txt` that links to the source code of that version. Use it when you pass Local Eml on to someone else. The macOS app keeps the same files inside **Local Eml.app/Contents/Resources**, and `local-eml license` prints them from any copy.

## Uninstall

If you connected AI agents, [remove Local Eml from them](./ai-agents#disconnecting-an-agent) first. Uninstalling keeps your mail unless you ask for it to be deleted.

**Installed with the install script:**

```bash
# Linux / macOS
curl -fsSL https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/uninstall.sh | sh
```

```powershell
# Windows
irm https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/uninstall.ps1 | iex
```

To delete your mail and settings too, add `--purge`: `… | sh -s -- --purge` on Linux and macOS, or `& ([scriptblock]::Create((irm https://raw.githubusercontent.com/hwhang0917/local-eml/main/scripts/uninstall.ps1))) -Purge` on Windows.

**Installed with a package manager:** run `local-eml uninstall` if you set up the background service. Then remove the package: `brew uninstall local-eml`, `scoop uninstall local-eml`, `winget uninstall hwhang0917.LocalEml`, `sudo pacman -R local-eml-bin`, `sudo apt remove local-eml` or `sudo dnf remove local-eml`.
