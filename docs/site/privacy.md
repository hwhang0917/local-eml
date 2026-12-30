# Privacy and your data

## Where your data is kept

Everything is in one folder: `~/.local-eml/` on Linux and macOS, and `%USERPROFILE%\.local-eml\` on Windows.

| Path | What it holds |
|---|---|
| `eml/` | Your messages, as ordinary `.eml` files |
| `db/local-eml.db` | The database: message details, the search index, saved accounts and connections, settings, and the hashes of [deleted mail you chose to keep out](./library#keep-deleted-mail-out) |
| `logs/local-eml.log` | The log file. It includes subjects and email addresses. Each day's log moves to `local-eml-YYYY-MM-DD.log` at midnight, and logs older than 30 days are deleted |
| `keys/secret.key` | The key used to encrypt saved IMAP passwords, when your system has no secure storage. Otherwise the key is in Credential Manager, the Keychain or the Linux secret service, under `local-eml`, and `keys/` holds only a note saying so |
| `session-token` | The password your browser uses to sign in. See [session token](./cli#session-token) |
| `prefs.json` | Launch preferences (for now, only the temporary sessions switch) |
| `mcp.json` | Whether AI agents may connect, and their token. See [AI agents](./ai-agents#the-agent-token) |

The folder is created so that other user accounts on the same computer can't open it.

## Network

Local Eml only accepts connections from your own computer (`127.0.0.1`). Other devices on your network can't reach it, and other websites open in your browser can't talk to it. It only connects to the internet for IMAP and S3 imports and exports, background sync, the update check under **Settings → About**, and remote images you choose to load. [Network connections](./network) lists every one, and **Offline mode** blocks them all.

If you turn on [AI agents](./ai-agents), Local Eml still makes no new connections itself, but whatever an agent reads is sent on by that agent to its AI provider.

## Your mailbox and files stay untouched

Importing only reads. Local Eml never deletes, moves or marks read anything on an IMAP server, in an S3 bucket or in your own files, and a test in CI fails if its IMAP code ever sends a command that could. **Settings → Maintenance → Verify library** checks that every stored message is still byte for byte what was imported. See [Read-only by design](./read-only).

## Passwords and keys

- The S3 secret key and session token are never saved.
- IMAP passwords are only saved if you turn on background sync for a saved account, and then they're encrypted with a key kept in your system's secure storage (Credential Manager, the Keychain or the Linux secret service), or in a file where there is none. See [Receiving new mail](./sync#what-happens-to-your-password).
- Server names, bucket names, usernames and access key IDs are saved as plain text, since they aren't secret.

### What protects your saved logins {#what-protects-your-saved-logins}

The key keeps saved passwords and sign-ins safe when only the database or a backup is copied. Local Eml's own backups never include them. It can't protect them from someone who gets your whole `.local-eml` folder and its key (on systems where the key is a file), or from a program running as you. Most mail apps have the same limit. To stay safe:

- **Turn on disk encryption:** BitLocker on Windows, FileVault on macOS, LUKS on Linux. It also protects your emails, which are stored as ordinary files.
- **Use an app password or sign-in, not your main password,** where your mail provider offers one. You can revoke it on its own without changing your password.
- **If you think the folder was copied,** revoke the app password or sign-in ([Microsoft](https://account.live.com/consent/Manage), [Google](https://myaccount.google.com/permissions)) or change the mailbox password.

## Google user data {#google-user-data}

If you sign in with a Google account to import Gmail, Local Eml asks Google for read-only access to your mail (`gmail.readonly`) and for your email address.

- **What it reads:** your list of labels, and the full messages in the labels you choose to import. Your email address names the account in your library.
- **Where it goes:** only onto your computer, into the folder above. Local Eml has no server of its own, so no Google data reaches the developer or anyone else. It never changes, sends or deletes anything in your Gmail.
- **What it keeps:** the imported messages and label names. If you save the account, it also keeps the sign-in's refresh token, encrypted like a saved password, so the account can import and sync without signing in again. Deleting the saved account deletes the token. The access token stays in memory only.
- **What it never does:** use your data for advertising, sell it, or use it to train AI models.
- **AI agents:** if you turn on [AI agents](./ai-agents) (off by default), the agents you connect can read your library, Gmail messages included, and send what they read to their AI provider. That happens only because you set it up.
- **Removing it:** deleting the saved account removes the stored sign-in and, unless you untick the option in the delete dialog, also revokes Local Eml's access in your Google account (skipped when another saved account uses the same Google login), and **Delete all data** removes the imported messages. Revoke Local Eml's access at any time at [myaccount.google.com/permissions](https://myaccount.google.com/permissions).

Local Eml's use and transfer of information received from Google APIs adheres to the [Google API Services User Data Policy](https://developers.google.com/terms/api-services-user-data-policy), including the Limited Use requirements.

## Temporary sessions

Use this when you want to open some `.eml` files, look through them, and leave nothing behind.

Turn on **Settings → Privacy → Double-click sessions are temporary**. From the next launch, each double-click starts with an empty library in a temporary folder, and that folder is deleted when you close the app. If the app crashes, the leftover folder is deleted the next time it starts. A banner at the top of the page reminds you that the session is temporary.

The only file kept is `prefs.json`, which remembers that the switch is on. It holds no mail and no passwords.

To keep what you have in a temporary window, turn the switch off from inside it, or tick **Keep the mail from this window** on the same page. When you close the window, its mail, stars, read marks and categories are added to your regular library instead of being deleted. Mail that was already in your library keeps its own marks, and saved accounts come along without their passwords, with background sync off. If the app can't finish this when it closes, it finishes the next time it starts.

You can't use this switch while the background service is running, because the service never closes. On that computer, either stop the service, or start Local Eml with `--ephemeral` (or set `LOCAL_EML_EPHEMERAL=1`). That gives you a temporary session that doesn't touch the service's library.

## Deleting all data

**Settings → Privacy → Delete all data now** deletes every message, the search index, the import history, the hashes of [deleted mail kept out](./library#keep-deleted-mail-out) and the logs. It also turns off background sync so the library doesn't fill up again. Your saved accounts and connections (without passwords), categories, settings and the encryption key are kept. You have to type a confirmation word first.

::: warning Deleted data can't be restored
Temporary sessions and Delete all data can't be undone. Local Eml can't bring deleted data back, so keep a backup of anything you need.
:::
