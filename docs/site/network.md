# Network connections

Local Eml is a program on your computer, not a website. Your mail stays on your disk, and the app only goes online for the few things on this page. There is no account, no analytics, no crash reporting and no telemetry.

## What reaches Local Eml

Local Eml listens on `127.0.0.1` only, so other devices on your network can't connect to it. Every request has to carry the session token, and requests from other websites open in your browser are refused. See [Privacy and your data](./privacy#network).

### Using it from another computer {#remote-access}

Local Eml is meant to be used on the computer it runs on. If it runs on a server or another machine, reach it through an SSH tunnel: on your own computer, run `ssh -L 7878:127.0.0.1:7878 you@server`, then open <http://localhost:7878>. Your browser still talks to a local address, so everything works as usual, session token included. Any tool that forwards a local port the same way works too.

A reverse proxy (nginx, Caddy, Traefik and so on) or opening the port to your network isn't supported and won't work. Local Eml refuses requests addressed to anything but `localhost` or `127.0.0.1`, and changes sent from a page at a different address. That is what keeps other websites away from your library. If the page Microsoft sends you to after signing in doesn't load, use **Page didn't load? Paste its address** (see [Outlook](./import#microsoft)).

## Every connection it can make

This is the complete list. Each one goes through a single gate in the code, and a test fails the build if new code tries to open a connection any other way.

| Connection | Goes to | When |
|---|---|---|
| IMAP import | The mail server of your saved IMAP or Outlook account, on port 993 (TLS) or 143 (STARTTLS) | When you start an IMAP import, or scan for folders on the Import page |
| Background sync | The same mail server | Only for accounts with sync turned on: on every check interval, plus one open connection per account for [instant delivery](./sync#instant-delivery) |
| Microsoft sign-in | `login.microsoftonline.com` | Only for an [Outlook account](./import#microsoft): when you sign in, and about once an hour while it imports or syncs, to renew the access key |
| S3 import and export | Your bucket's endpoint: AWS, or the MinIO, R2 or B2 address you entered | When you start an S3 import or export |
| AWS sign-in | AWS SSO or the cloud instance's metadata address | Only for a saved S3 connection without an access key, if your AWS configuration tells the AWS SDK to sign in that way |
| Update check | `api.github.com` | When the app opens and every 6 hours while it stays open (turn off with **Tell me when a new version is out** in **Settings → About**), when you open **Settings → About**, or when you click **Check for updates**. GitHub is asked at most every 10 minutes. A copy installed with winget also reads the list of versions winget has (the `microsoft/winget-pkgs` repository on the same host), so it only offers a version `winget upgrade` can install |
| Update download | `github.com` release files, and the file's signed build attestation from `api.github.com` | When you click **Update now** |
| Japanese dictionary | `raw.githubusercontent.com` (the kagome-dict project) | When you click **Download** under Japanese readings in **Settings → Search**, once |
| Remote images | The sites that host the pictures in a message | Only after you tick **Load remote images** on that message, or print it with the box ticked |

Each of these also looks up the server's name in DNS first.

Some things look like network features but aren't:

- **Automatic backups** write to a folder you choose. If that folder is on a network drive, your operating system copies the files there, not Local Eml.
- **[AI agents](./ai-agents)** connect to Local Eml on your own computer. Local Eml makes no connection for them, but the agent sends what it reads to its own AI provider.
- **Links in a message** open in your web browser when you click them. That's your browser's connection.
- **The app window** is your system's web view (Edge WebView2 on Windows, WebKit on macOS and Linux), or a browser window on systems without one. Local Eml only points it at `127.0.0.1`. The web view or browser may check for its own updates.
- **Package managers** (winget, Scoop, Homebrew, AUR, apt, dnf) update Local Eml themselves, outside the app.
- **The [web version](https://local-eml.runfridge.dev/app/)** is downloaded from `local-eml.runfridge.dev` once. After that it runs inside your browser tab, and your mail never goes to that site.

## Offline mode

**Settings → Privacy → Offline mode** blocks every connection in the table above. It takes effect at once:

- IMAP and S3 imports and exports that are running stop.
- Background sync pauses, and the open instant-delivery connections close.
- The update check doesn't run, even when you open **Settings → About**.
- A Japanese dictionary download that is running stops, and **Download** is greyed out.
- Remote images stay blocked in the viewer and when printing, whatever the checkbox said.
- The Import and Export pages grey out IMAP and S3, with a link back to the switch.

The block is in the server, not just the page: an attempt to connect is refused before the server's name is even looked up in DNS. Everything that works on your own files keeps working: the library, search, previews, contacts, stats, ZIP export, backups to a local folder and AI agents.

The switch is saved, so Local Eml starts offline the next time too. Turn it off to connect again; background sync picks up where it left off.

### Starting offline

To make sure a copy never connects, start it with `--offline`, or set `LOCAL_EML_OFFLINE=1` in its environment:

```sh
local-eml serve --offline
```

Started this way, Offline mode can't be turned off from Settings. Start the app without the flag to connect again. This is handy for a copy kept on an air-gapped machine, or a background service that should only ever serve files already on disk.
