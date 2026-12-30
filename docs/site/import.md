# Importing mail

All mail comes in through the **Import** page. Local Eml recognises messages it already has and skips them, so importing the same thing twice does no harm. Mail you deleted comes back if you import it again, unless you chose to [keep it out](./library#keep-deleted-mail-out). You can cancel an import at any time.

When the mail is in, see [Export and backup](./backup) for keeping a second copy.

Each import shows up as a card with its progress and a log. If something fails, the log shows the whole error message. Click the × on a finished card to put it away, or **Clear finished** to remove them all. That only tidies the page: the mail stays imported.

![The import page](https://local-eml.runfridge.dev/img/en/import.webp)

## Files and folders

Drag any of these onto the page, or click to choose them:

- `.eml` files, one at a time or a whole folder
- `.zip` files that contain `.eml` or `.mbox` files, such as a Google Takeout export
- `.mbox` files, like the ones Google Takeout, Thunderbird and Apple Mail export
- Outlook `.pst` files

Whatever the format, each message is saved in your library as its own `.eml` file.

## Duplicates

Local Eml skips a message only when the file is exactly the same. The same email can still come in twice by two different routes, because each route stores it a little differently. For example, a Google Takeout `.mbox` adds a label header that IMAP doesn't.

**Settings → Duplicates** finds these copies by their Message-ID and date, shows how much space the extra copies use, and keeps one copy of each. You can pick which copy to keep, or remove every extra copy at once, in which case the oldest import stays. Whatever you did to any copy (a star, read state, a category) moves to the copy that stays.

## IMAP mailbox

IMAP is the standard way mail apps read a mailbox on a server. Enter the server address (host), port, username and password. Most providers use port 993, which is encrypted (TLS). Port 143 also works and switches to encryption with STARTTLS.

### Outlook.com, Hotmail and Microsoft 365 {#microsoft}

Microsoft doesn't accept a password from mail apps anymore, so a Microsoft mailbox signs in a different way. Open the **Outlook** tab on the Import page; it has no server or password boxes, because the server is always `outlook.office365.com`. Click **Sign in with Microsoft**, choose your account on Microsoft's page and allow Local Eml to read your mail. Your address is filled in by itself.

Think of it as a valet key: Microsoft gives Local Eml a key that only reads mail over IMAP, and you never hand over your password. You can take the key back at any time under **Privacy → Apps and services** at [account.microsoft.com](https://account.microsoft.com/privacy/app-access) (for a work or school account, at [myapps.microsoft.com](https://myapps.microsoft.com)).

If the computer running Local Eml has no browser, for example the background service on a server, click **Use a code**. Local Eml shows a short code; open `microsoft.com/devicelogin` on your phone or any computer, type the code and sign in there.

You can also sign in in your usual browser on another computer: after you allow access, the page Microsoft sends you to won't load, because it points at the computer running Local Eml. Copy that tab's whole address, open **Page didn't load? Paste its address** in Local Eml and paste it there.

A work or school account may show "Need admin approval". That means your organization only lets apps its IT team approved read mail. Ask them to approve Local Eml, or export a `.pst` from Outlook instead.

**Folders.** Without a scan, an import takes `INBOX` only. To choose other folders, press **Scan**: Local Eml asks the server for its folders and shows them as checkboxes, with **Check all** at the top. Folders the server marks as Trash, Spam or Gmail's All Mail carry a tag, so you can leave them out. Each mailbox becomes a folder under the account in folder view.

A saved account remembers its folders. If one of them is no longer on the server, the import stops and lists the folders that are.

Local Eml only reads. It downloads copies and never moves, marks or deletes anything on the server.

Click **Save account** to keep the connection details so you don't have to type them again. Saved accounts show up as cards at the top of the tab (IMAP accounts on the IMAP tab, Microsoft accounts on the Outlook tab), and clicking one fills in the form. The password isn't saved; you type it each time. The only exception is if you turn on background sync for that account with the switch on its card. A saved Microsoft account is different: it stays signed in, so you sign in once and later imports and sync just work. Deleting the saved account removes the sign-in. See [Receiving new mail](./sync).

## S3 bucket

Local Eml imports every `.eml` file it finds under a prefix in a bucket. Enter the bucket, region, an optional key prefix, the access key ID and the secret key. If you leave both keys blank, it uses the credentials already set up on your computer, in `~/.aws/credentials` or the `AWS_*` environment variables. The secret key and session token are never saved, so you enter them each time.

The region has to be an AWS region name such as `ap-northeast-2`. Local Eml catches common typos, like `ap-northeast-02` or `Seoul`, before the import starts, and offers the right name with one click. A well-formed name it doesn't know yet only gets a warning, so regions AWS opens later still work. There's no check when you use an S3-compatible service.

### MinIO, Cloudflare R2, Backblaze B2 and others

Amazon isn't the only company that offers S3 storage. MinIO, Cloudflare R2, Backblaze B2, Wasabi and many home NAS boxes understand the same commands, so Local Eml works with them too.

In the **S3-compatible service** box, enter the service's address as the **Endpoint URL**. For example, R2 looks like `https://<account-id>.r2.cloudflarestorage.com`, and a MinIO server on your home network might be `http://nas.local:9000`. Leave it blank for AWS.

For MinIO and most servers you run yourself, also turn on **Path-style addressing**. It changes where the bucket name goes in the address: `nas.local:9000/mail` instead of `mail.nas.local:9000`. If a self-hosted server says the bucket doesn't exist or the connection fails, this switch is the usual fix. When the region is left empty, `us-east-1` is used, which is what most of these services expect.

### Saved connections {#saved-profiles}

Click **Save connection** to keep everything except the secret key. Saved connections appear as cards above the form, on both the **Import** and **Export** pages, so one connection works for both. Each card shows the bucket, prefix, region or endpoint, and whether it uses a saved access key ID or your computer's own credentials. Click a card to fill in the form, then type the secret key.

Deleting a saved connection only forgets the saved details. Nothing in the bucket is touched.
