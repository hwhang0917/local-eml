# Reading and organizing mail

The **Library** page is where you'll spend most of your time. It lists your mail, with search and filters at the top. Click a message to read it.

![The library](https://local-eml.runfridge.dev/img/en/library.webp)

## Reading a message

HTML email is shown in a locked-down frame so scripts in the email can't run. Images hosted on the internet are blocked until you click to load them, which stops senders from seeing that you opened the message. Before a link opens, Local Eml shows you where it really goes.

Images, PDFs, audio, video, text, Hangul (HWP, HWPX), Word (DOCX), Excel (XLSX, XLS) and PowerPoint (PPTX) attachments can be previewed. Zip files show the list of files inside, and clicking one opens it. A password-protected zip shows only the list. Source code files are shown with syntax highlighting and line numbers, and Markdown files are shown formatted, with a switch to see the source. Other attachments are downloaded when you click them.

Every image, SVG included, opens in a viewer where you can zoom (buttons, **+** and **-**, pinch, **Ctrl** and the wheel, or a double-click), drag to move around, and turn it with **R**. The background button (**B**) switches between a checkerboard, light and dark, so transparent images are easy to see. None of this changes the file. An SVG is only ever drawn as a picture: scripts inside it don't run and it can't load anything from the internet.

![Reading a message](https://local-eml.runfridge.dev/img/en/viewer.webp)

The buttons at the top right of a message, from left to right, set its category, mark it as spam or phishing, star it, mark it read or unread (when read tracking is on), download it, print it and delete it.

- **Download** saves the original `.eml` file, named after the subject. In Chrome and Edge a Save As window opens so you can choose the folder and file name. Other browsers save it to your usual downloads folder (or ask, if you've set them to). The file opens in Outlook, Thunderbird and most other mail apps, and can be imported into Local Eml again.
- **Print** prints the whole message: subject, sender, date, the list of attachments, and the full body, however long it is. `Ctrl+P` (`⌘P` on a Mac) does the same while you're reading. Your browser's print window opens, so you can also choose **Save as PDF** there. If you're on the **Plain text** or **Raw** tab, that's what gets printed.
- **Delete** removes this one message and its `.eml` file from your computer, after asking you first. Like **Delete all** in the list, this can't be undone. Afterwards you move on to the next message. The button is hidden in a [temporary session](./privacy#temporary-sessions), since everything is deleted when you close it anyway. Tick **Don't bring back on sync or import** in the dialog to [keep it out for good](#keep-deleted-mail-out).

### Signed email {#signed-email}

When a message is signed, a line under its details says so, and the list shows a small pen icon next to its subject. Search with `is:signed` to find them all.

- **S/MIME** signatures are checked on your computer, against the certificate that comes inside the message and a built-in copy of the list of certificate authorities Mozilla trusts for email. Nothing is sent anywhere, so there's no check for revoked certificates. A green **Signature verified** means the message is exactly what the sender signed and a recognised authority vouched for their certificate when they signed it, so mail from a certificate that has since expired still verifies. The line also says who signed and warns when the certificate belongs to a different address than the one in **From**.
- If the message was changed after it was signed, the line turns red. If the signature is intact but nobody recognised vouches for the certificate (one the sender made themselves, a company's own authority, or an authority that has since been retired), it says the certificate can't be vouched for.
- Signatures made with SHA-1, which most mail used until about 2017, are checked and can show as verified, but in amber with a note that the check isn't fully safe: since 2020 SHA-1 signatures can be forged with enough computing money. Hover the **?** for the details. Thunderbird refuses these outright. Signatures made with MD5, DSA or a key that's too short aren't checked at all.

Old certificate chains that were themselves signed with SHA-1 can't be followed, so such mail shows the certificate as not vouched for.
- **PGP** signatures, both PGP/MIME and the inline `BEGIN PGP SIGNED MESSAGE` kind, are recognised but not checked: that needs the sender's public key, which the message doesn't carry.

Encrypted mail can't be read in Local Eml.

Use the arrows to step to the previous or next message in your list, or click another message in the **Conversation** box. However far you wander, **← Back to library** takes you back to the list just as you left it, with the same search, filters and page. Pressing `u` or `Esc` does the same.

## Folder view {#folder-view}

If you're used to a mail app with folders on the left, switch the Library to **Folder view** under **Settings → General → Mail layout**. The window then splits into three columns:

- **Accounts and folders** on the left. Each IMAP account (with every folder you chose to import), and each `.pst`, `.mbox` or `.zip` file you imported, shows the folders its mail came from, such as Inbox, Sent or Projects. **All inboxes** and **All sent** gather those folders from every account. Click an account's arrow to fold it away, or the collapse button to shrink the column to a strip of icons (hover one to see its name).
- **The folder's mail** in the middle, with its own search box, checkboxes and the same bulk actions as the classic list. Clicking a row opens it; Shift-click selects a run of rows, and Ctrl-click (⌘-click on a Mac) adds or removes one.
- **The open email** on the right. **Open full page** shows it on its own page as before. If the same email is also in another account, for example a message you sent from work to your personal address, a link takes you to the other copy.

Drag the line between the list and the email to resize them; double-click it to go back to the default. Folder view needs a wide window. In a narrower one, the Library goes back to the classic list until you widen it again.

Each folder, account and imported file has a **⋯** button that shows when you point at it; right-clicking the row opens the same menu. From there you can mark everything in it as read or unread, categorize it all (Ctrl+Z undoes both), export it, rename it or remove it. **Rename** only changes the name shown in Local Eml: the file on disk and the mail server keep theirs. **Remove from library** deletes the folder, its subfolders and the mail only they hold from Local Eml, after asking; mail that is also in another folder stays there, and importing the file again brings everything back. Folders of an account with background sync on can't be removed, since the next sync would bring them back; turn sync off or delete the saved account on the **Import** page first. With the sidebar collapsed, the same menu is the **⋯** beside the folder's name above the list.

Folders mirror where your mail came from, so you can't make your own or move mail between them. Use [categories](./search#filters) for that. Mail imported before folder view existed is in **Unsorted**. To sort it, import the same file or account again: mail you already have is filed into its folders, not stored twice. For an IMAP account, run a one-time import on the **Import** page, because background sync only fetches new mail.

The layout is saved in that browser, and the classic list stays the default. The `folder:` [filter](./search#search-filters) does the same in a search.

## Selecting several messages

Tick the box at the start of a row to select a message, or press `x` on the highlighted one. To select a run of rows, tick one, then hold Shift and tick another: every row in between gets the same state as the first one, so Shift works for clearing a run too. `Shift`+`x` does the same from the keyboard. The box in the header selects everything on the current page. Once something is selected, the header shows what you can do with it:

- **Mark all as read** and **Mark all as unread**, if read tracking is on (see [Settings](./settings)).
- **Categorize**, which puts every selected message in one category, or clears it with **No category**.
- **Delete all**, which asks you to confirm first. The messages and their `.eml` files are removed from your computer, and this can't be undone. If you import from the same source again, they'll come back, unless you tick [Don't bring back on sync or import](#keep-deleted-mail-out).

With **Group by conversation** on, selecting a row selects the whole conversation, and the action applies to every message in it.

### Keep deleted mail out {#keep-deleted-mail-out}

Deleted mail can come back: if you import from the same source again, Local Eml sees a message it doesn't have and adds it. Tick **Don't bring back on sync or import** in the delete dialog and imports and background sync skip those messages from then on. The import card counts them as skipped.

This leaves some metadata behind. Local Eml keeps the SHA-256 hash of each of those messages in its database, because that's how it recognizes them. The hash is a fingerprint of the whole file, so the same email from a different kind of source, such as a Google Takeout file instead of IMAP, has a different one and isn't skipped.

To allow them again, click **Allow them again** under **Settings → Maintenance**, then import from the source again. **Delete all data** clears the hashes too.

### Undo and redo

Press `Ctrl`+`Z` (`⌘Z` on a Mac) to undo your last star, read/unread or category change, whether you made it on one message or on a whole selection. The bulk action's message also has an **Undo** button. `Ctrl`+`Shift`+`Z` (`⌘⇧Z`) or `Ctrl`+`Y` redoes it. Undo puts back only what the action changed: if 3 of the 10 messages you marked as read were already read, undo leaves those 3 read.

Up to 50 steps are kept, for this browser tab only; they're gone when you reload. While you're typing in a box, `Ctrl`+`Z` undoes your typing as usual. **Delete all** can't be undone, because the files are removed from disk.

In a [temporary session](./privacy#temporary-sessions) there's no **Delete all**, because the whole library is deleted when you close it anyway.
