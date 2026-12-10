# Importing mail

All mail comes in through the **Import** page. Local Eml recognises messages it already has and skips them, so importing the same thing twice does no harm. You can cancel an import at any time.

Each import shows up as a card with its progress and a log. If something fails, the log shows the whole error message. Click the × on a finished card to put it away, or **Clear finished** to remove them all. That only tidies the page: the mail stays imported.

![The import page](https://local-eml.runfridge.dev/img/en/import.webp)

## Files and folders

Drag any of these onto the page, or click to choose them:

- `.eml` files, one at a time or a whole folder
- `.zip` files that contain `.eml` files
- `.mbox` files, like the ones Google Takeout, Thunderbird and Apple Mail export
- Outlook `.pst` files

Whatever the format, each message is saved in your library as its own `.eml` file.

## Duplicates

Local Eml skips a message only when the file is exactly the same. The same email can still come in twice by two different routes, because each route stores it a little differently. For example, a Google Takeout `.mbox` adds a label header that IMAP doesn't.

**Settings → Duplicates** finds these copies by their Message-ID and date, shows how much space the extra copies use, and keeps one copy of each. You can pick which copy to keep, or remove every extra copy at once, in which case the oldest import stays. Whatever you did to any copy (a star, read state, a category) moves to the copy that stays.

## IMAP mailbox

IMAP is the standard way mail apps read a mailbox on a server. Enter the server address (host), port, username and password. Most providers use port 993, which is encrypted (TLS). Port 143 also works and switches to encryption with STARTTLS.

**Folders.** Leave the folder box empty to import `INBOX` only, or type folder names separated by commas (`INBOX, Sent, Work`). To pick from a list instead, press **Scan**: Local Eml asks the server for its folders and shows them as checkboxes, with **Check all** at the top. Folders the server marks as Trash, Spam or Gmail's All Mail carry a tag, so you can leave them out. Each mailbox becomes a folder under the account in folder view.

Typed names are checked against the server before anything is downloaded. Case doesn't matter when only one folder fits (`sent` finds `Sent`), and a name that isn't on the server stops the import with the list of folders that are.

Local Eml only reads. It downloads copies and never moves, marks or deletes anything on the server.

You can save the connection details as a **profile** so you don't have to type them again. Saved profiles show up as cards at the top of the IMAP tab, and clicking one fills in the form. The password isn't saved; you type it each time. The only exception is if you turn on background sync for that profile with the switch on its card. See [Receiving new mail](./sync).

## S3 bucket

Local Eml imports every `.eml` file it finds under a prefix in a bucket. Enter the bucket, region, an optional key prefix, the access key ID and the secret key. If you leave both keys blank, it uses the credentials already set up on your computer, in `~/.aws/credentials` or the `AWS_*` environment variables. The secret key and session token are never saved, so you enter them each time.

The region has to be an AWS region name such as `ap-northeast-2`. Local Eml catches common typos, like `ap-northeast-02` or `Seoul`, before the import starts, and offers the right name with one click. A well-formed name it doesn't know yet only gets a warning, so regions AWS opens later still work. There's no check when you use an S3-compatible service.

### MinIO, Cloudflare R2, Backblaze B2 and others

Amazon isn't the only company that offers S3 storage. MinIO, Cloudflare R2, Backblaze B2, Wasabi and many home NAS boxes understand the same commands, so Local Eml works with them too.

In the **S3-compatible service** box, enter the service's address as the **Endpoint URL**. For example, R2 looks like `https://<account-id>.r2.cloudflarestorage.com`, and a MinIO server on your home network might be `http://nas.local:9000`. Leave it blank for AWS.

For MinIO and most servers you run yourself, also turn on **Path-style addressing**. It changes where the bucket name goes in the address: `nas.local:9000/mail` instead of `mail.nas.local:9000`. If a self-hosted server says the bucket doesn't exist or the connection fails, this switch is the usual fix. When the region is left empty, `us-east-1` is used, which is what most of these services expect.

### Saved profiles

Everything except the secret key can be saved as a profile. Saved profiles appear as cards above the form, on both the **Import** and **Export** pages, so one profile works for both. Each card shows the bucket, prefix, region or endpoint, and whether it uses a saved access key ID or your computer's own credentials. Click a card to fill in the form, then type the secret key.

Deleting a profile only forgets the saved details. Nothing in the bucket is touched.

## Exporting

The **Export** page saves your whole library as one `.zip` file, or uploads it to an S3 bucket, on AWS or any of the S3-compatible services above. Files that are already in the bucket are skipped, so you can run the same export again safely.

To export only some messages, such as one search's results, use the export buttons in the library. See [Exporting search results](./search#exporting-search-results).

The `.zip` also contains a copy of the database, minus any saved passwords. After you import the `.eml` files from it, for example on a new computer, **Settings → Backup & restore → Restore → Export file** brings back your stars, categories, settings and profiles.

## Automatic backup

If you've deleted mail from your mailbox after archiving it, Local Eml may hold the only copy. **Automatic backup**, under **Settings → Backup & restore**, copies your library into a folder on a schedule, so one dead disk can't take it with it. The **Export** page shows its status and links there.

1. Click **Browse…** to pick a folder on an external drive, a NAS, or a folder that Dropbox, OneDrive or Google Drive syncs, or type its full path, for example `E:\Mail Backup` or `/Volumes/Backup/Mail`. Local Eml creates the folder if it doesn't exist.
2. Choose **Daily** or **Weekly** and click **Save**. **Back up now** runs one straight away.

Backups run while Local Eml is running: all the time if you installed it as a background service, or while its window is open otherwise. A backup that was due while it was closed runs a couple of minutes after it next starts. The first backup copies everything. After that, each backup copies only new mail, so it usually takes seconds. Nothing is ever deleted from the backup folder, so mail you delete in Local Eml stays in the backup. If a backup fails, for example because the drive isn't plugged in, the card shows why and when the last good backup was, and Local Eml tries again an hour later.

The folder holds an `emails` folder with one `.eml` file per message, and `local-eml.db` with your stars, categories, settings and profiles (without passwords). To restore on a new computer, go to **Settings → Backup & restore**, choose **Backup folder** under **Restore**, pick the folder, and click **Restore**. The messages come in as an import, then your stars, categories and settings are merged.

### Encrypted backups {#encrypted-backups}

A backup on a USB drive or in a synced cloud folder is only as private as that drive or account. To lock it, click **Encrypt backups** in the **Encryption** box of the same card and choose a passphrase of at least 12 characters. Pick an empty folder, or one that already holds an encrypted Local Eml backup.

- Local Eml makes a key for the folder and saves it there as `key.age`, locked with your passphrase. From then on each message is written as `emails/<sha>.eml.age` and the database as `local-eml.db.age`.
- The library keeps only the public half of the key. It can add to the backup but can't read it, so someone who takes your computer doesn't get into the backup either.
- You're shown a **recovery key** once. It opens the backup if you forget the passphrase. Keep it somewhere other than the backup drive, such as a password manager or a printout.
- The files use [age](https://age-encryption.org), an open format with its own command-line tool, so you can open a backup without Local Eml: `age -d -o key.txt key.age` asks for the passphrase, then `age -d -i key.txt -o message.eml emails/<sha>.eml.age` decrypts a message.

To restore, pick the folder the same way under **Settings → Backup & restore → Restore → Backup folder**. Local Eml sees that it's encrypted and asks for your passphrase (or the recovery key); then click **Restore**. The messages come in as an import that you can follow on the **Import** page, and then your stars, categories and settings are merged.

Encrypted and unencrypted backups never mix: Local Eml won't write encrypted files into a folder that has unencrypted ones, or the other way round. If you stop encrypting, choose a new folder for the unencrypted backups. File names are each message's SHA-256, so someone who already has a copy of a particular email could tell whether that email is in the backup, but they can't read anything in it.
