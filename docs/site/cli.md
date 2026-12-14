# Command line

You don't need the command line for everyday use. It's here for the background service and for scripting. For the switches in the app, see [Settings](./settings).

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
  mcp [--port N]           connect an AI agent over stdio (see AI agents)
  version | -V | --version
```

Running the program with no command is the same as `app`. That's what happens when you double-click it.

If you run `serve` without `--port` and another program is already using 7878, it moves to the next free port, trying up to 7897, and the log says which one it picked. The background service works the same way unless you installed it with a different port. If you do pass `--port`, that port is used as given, and the server stops with an error if it's taken. See [Port 7878 is already in use](./troubleshooting#port-7878-is-already-in-use).

`install` and `uninstall` ask you to confirm first. Add `--yes` to skip the question in scripts. Running `install` again replaces the service installed earlier and keeps its port, unless you pass `--port`. Do that after updating with a package manager, or to change the port.

## Session token

Only your own computer can connect to Local Eml, but that includes every program and every user account on it. So the server also asks for a token: a random password stored in a file called `session-token` in the data folder, which only you can read.

- Double-clicking signs you in automatically. The program gives the browser a one-time sign-in link made from the token, never the token itself. The browser stays signed in for 30 days after you last used it.
- If you open the address in a browser yourself, you'll see a sign-in page the first time. It shows how to open Command Prompt or Terminal and has a **Copy** button for the `local-eml token` command. Run it and paste the token it prints.
- Scripts send it in a header: `curl -H "Authorization: Bearer $(local-eml token)" http://127.0.0.1:7878/api/stats`.

A [temporary session](./privacy#temporary-sessions) gets its own token, and double-clicking handles it for you in the same way.

## Environment variables

| Variable | What it does |
|---|---|
| `LOCAL_EML_PORT` | The port the install script sets up. Default `7878`. |
| `LOCAL_EML_SYNC_INTERVAL` | How often background sync checks for new IMAP mail, for example `5m`, or `off`. A value set in the app takes priority. |
| `LOCAL_EML_EPHEMERAL` | `1` starts a [temporary session](./privacy#temporary-sessions). The background service ignores it. |
| `LOCAL_EML_OFFLINE` | `1` starts in [Offline mode](./network#offline-mode), the same as `--offline`: no IMAP, S3, update check or remote images, and the Settings switch can't turn it off. |
| `LOCAL_EML_WINDOW` | `browser` opens the app in a Chrome or Edge window instead of its own window. Use it if the app's own window misbehaves on your desktop. |
| `LOCAL_EML_KEYRING` | `off` keeps the key that encrypts saved IMAP passwords in a file instead of your system's secure storage, and moves it back out if it was there. See [What happens to your password](./sync#what-happens-to-your-password). |
| `LOCAL_EML_MMAP` | `off` or `on` decides whether the app reads its database through memory mapping, overriding **Settings > Maintenance**. Mapping is faster, but if the disk stops answering mid-read the app quits instead of showing an error. Turn it off if your data folder is on a network share or a removable drive. Unset, the Settings switch decides (on by default). |
| `LOCAL_EML_LOG_LEVEL` | `debug`, `info`, `warn` or `error`. Default `info`. |

For the background service, set these in the service's own configuration: the systemd unit on Linux, the LaunchAgent plist on macOS, or the Windows service settings.
