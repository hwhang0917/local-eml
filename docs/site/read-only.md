# Read-only by design

Local Eml is an archive, not a mail client. It reads mail from wherever it lives now and never changes the source: no message is deleted, moved, marked read or rewritten. This page lists what each import does, and how you can check both guarantees yourself.

## What each import does

| Source | What Local Eml does | What it never does |
|---|---|---|
| IMAP mailbox | Opens each folder with `EXAMINE`, the read-only way to open a folder in IMAP, and downloads each message with `BODY.PEEK[]`, which leaves it unread. Background sync and live push (IDLE) open `INBOX` the same way. | Send `SELECT`, `STORE` (flags such as read or starred), `EXPUNGE`, `MOVE`, `COPY`, `APPEND`, or create, rename or delete a folder. |
| `.eml` files and folders | Your browser hands Local Eml a copy of each file you drop or choose. | Move, rename or delete the originals. Local Eml never even learns where they are on your disk. |
| `.zip`, `.mbox`, `.pst` | Reads the uploaded copy from start to end, then deletes that temporary copy. | Write to the archive. A `.pst` is read by Local Eml itself, so Outlook never opens it either. |
| S3 bucket | Lists the bucket (`ListObjectsV2`) and downloads each `.eml` (`GetObject`). | Upload, overwrite or delete anything in the bucket it imports from. |

Stars, read marks and categories you set in Local Eml are kept in Local Eml's own database. They never go back to the server, so reading your archive leaves your mailbox exactly as it was. Deleting a message in Local Eml removes Local Eml's copy only.

Local Eml writes in only two places outside its own data folder, and only when you ask: [exports](./backup#exporting) (a `.zip` download or an S3 bucket you name) and [automatic backups](./backup#automatic-backup) to a folder you choose.

## The test that backs the IMAP guarantee

A guarantee written in a document can drift from the code. This one is checked on every change by a test, [`imap_readonly_test.go`](https://github.com/hwhang0917/local-eml/blob/main/internal/importer/imap_readonly_test.go), which runs as its own step, **Read-only guard (IMAP never writes)**, in [CI](https://github.com/hwhang0917/local-eml/actions/workflows/ci.yml).

The test starts a mock IMAP server over TLS and runs Local Eml's real IMAP code against it: the folder scan, a full import of two folders, an incremental sync after new mail arrives, and the live push watcher. It watches two layers:

- **Every command the client sends.** Only read commands are allowed (`LOGIN`, `LIST`, `EXAMINE`, `UID SEARCH`, `UID FETCH`, `IDLE`, `LOGOUT` and a few more). Anything else fails the test, and so does a `FETCH` that would mark a message read.
- **The server's mailbox.** The methods that change a mailbox refuse and record a violation. At the end, every message must still be on the server and still unread, and the library must hold each one under the SHA-256 of exactly the bytes the server sent.

A second test, `TestReadOnlyGuardCatchesWrites`, connects a client that does write (`SELECT`, `STORE \Seen`, `COPY`, `MOVE`, `EXPUNGE`, `APPEND`, a `FETCH` without `PEEK`) and checks that the guard catches every one. So the first test can't pass just because the guard sees nothing.

To run both on your own machine:

```sh
go test ./internal/importer -run 'TestIMAPImportNeverWritesToTheMailbox|TestReadOnlyGuardCatchesWrites' -v
```

## Verify your library

Each message is stored as `eml/<sha256>.eml`, named after the SHA-256 of its bytes as they arrived. That fingerprint is taken at import and is also the message's key in the database, so it can't be changed without the file and its name disagreeing.

**Settings → Maintenance → Verify library** reads every message again and compares it with its fingerprint. The result looks like this:

> 10,412 of 10,412 messages unchanged.

A match proves the file hasn't changed by a single byte since it was imported. Verifying only reads; it writes nothing but its own result. If something doesn't match, the page lists the messages:

| Result | What it means | What to do |
|---|---|---|
| Changed | The `.eml` file was edited after import, by another program or by disk damage. | Restore it from a [backup](./backup#automatic-backup), or import it again from the original. |
| Missing | The file was deleted or moved out of the `eml/` folder. | The same. **Delete** on the message removes the empty entry. |
| Unreadable | The file is there but couldn't be read, usually because of permissions. | Check the file's permissions and verify again. |

A mail client can't offer this, because it changes messages all the time. An archive that only reads can.
