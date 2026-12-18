# Export and backup

Local Eml may end up holding the only copy of your old mail, so it's worth keeping a second one. This page covers exporting the whole library or a few messages, scheduled backups to a folder, encrypting them, and restoring.

## Export the whole library {#exporting}

The **Export** page saves your whole library as one `.zip` file, or uploads it to an S3 bucket, on AWS or any of the [S3-compatible services](./import#minio-cloudflare-r2-backblaze-b2-and-others). Files that are already in the bucket are skipped, so you can run the same export again safely.

The `.zip` also contains a copy of the database, minus any saved passwords. After you import the `.eml` files from it, for example on a new computer, **Settings → Backup & restore → Restore → Export file** brings back your stars, categories, settings and saved accounts.

## Export some messages {#exporting-search-results}

You can take some of your mail out of Local Eml, for example to send a lawyer every message from your landlord. There are two ways to do it:

- **Export results** (the download button) appears next to the filters while you're searching. It exports every message that matches, not just the page you're looking at.
- **Export** appears in the header when you've selected messages. It exports just those. With **Group by conversation** on, a selected row exports the whole conversation.

Each one offers three formats:

| Format | What you get |
|---|---|
| **.eml files in a .zip** | One `.eml` file per message, named by date and subject, plus `index.csv`, a list of them all that opens in Excel or Numbers. |
| **One .mbox file** | All the messages in one file that Thunderbird, Apple Mail or another copy of Local Eml can open. |
| **Print or save as PDF** | All the messages in one printout. A contents page comes first, and each message starts on a new page. Choose **Save as PDF** in the print dialog to get one PDF. You can print up to 200 messages at a time. |

Messages come out oldest first. Unlike the full export on the **Export** page, these files don't include your database, so they hold only the messages you picked. Mail marked as spam or phishing is never included.

## Automatic backup

If you've deleted mail from your mailbox after archiving it, Local Eml may hold the only copy. **Automatic backup**, under **Settings → Backup & restore**, copies your library into a folder on a schedule, so one dead disk can't take it with it. The **Export** page shows its status and links there.

1. Click **Browse…** to pick a folder on an external drive, a NAS, or a folder that Dropbox, OneDrive or Google Drive syncs, or type its full path, for example `E:\Mail Backup` or `/Volumes/Backup/Mail`. Local Eml creates the folder if it doesn't exist.
2. Choose **Daily** or **Weekly** and click **Save**. **Back up now** runs one straight away.

Backups run while Local Eml is running: all the time if you installed it as a background service, or while its window is open otherwise. A backup that was due while it was closed runs a couple of minutes after it next starts. The first backup copies everything. After that, each backup copies only new mail, so it usually takes seconds. Nothing is ever deleted from the backup folder, so mail you delete in Local Eml stays in the backup. If a backup fails, for example because the drive isn't plugged in, the card shows why and when the last good backup was, and Local Eml tries again an hour later.

The folder holds an `emails` folder with one `.eml` file per message, and `local-eml.db` with your stars, categories, settings and saved accounts (without passwords). To restore on a new computer, go to **Settings → Backup & restore**, choose **Backup folder** under **Restore**, pick the folder, and click **Restore**. The messages come in as an import, then your stars, categories and settings are merged.

### Encrypted backups {#encrypted-backups}

A backup on a USB drive or in a synced cloud folder is only as private as that drive or account. To lock it, click **Encrypt backups** in the **Encryption** box of the same card and choose a passphrase of at least 12 characters. Pick an empty folder, or one that already holds an encrypted Local Eml backup.

- Local Eml makes a key for the folder and saves it there as `key.age`, locked with your passphrase. From then on each message is written as `emails/<sha>.eml.age` and the database as `local-eml.db.age`.
- The library keeps only the public half of the key. It can add to the backup but can't read it, so someone who takes your computer doesn't get into the backup either.
- You're shown a **recovery key** once. It opens the backup if you forget the passphrase. Keep it somewhere other than the backup drive, such as a password manager or a printout.
- The files use [age](https://age-encryption.org), an open format with its own command-line tool, so you can open a backup without Local Eml: `age -d -o key.txt key.age` asks for the passphrase, then `age -d -i key.txt -o message.eml emails/<sha>.eml.age` decrypts a message.

To restore, pick the folder the same way under **Settings → Backup & restore → Restore → Backup folder**. Local Eml sees that it's encrypted and asks for your passphrase (or the recovery key); then click **Restore**. The messages come in as an import that you can follow on the **Import** page, and then your stars, categories and settings are merged.

Encrypted and unencrypted backups never mix: Local Eml won't write encrypted files into a folder that has unencrypted ones, or the other way round. If you stop encrypting, choose a new folder for the unencrypted backups. File names are each message's SHA-256, so someone who already has a copy of a particular email could tell whether that email is in the backup, but they can't read anything in it.
