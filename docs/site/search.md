# Searching and browsing

The **Library** page is where you'll spend most of your time. It lists your mail, with search and filters at the top. Click a message to read it.

![The library](https://local-eml.runfridge.dev/img/en/library.webp)

## Search

The search box looks through the sender, recipients, subject, body and attachment file names of every message. Korean, Japanese and Chinese text work without any setup. When you type several words, a message has to contain all of them, in any field.

### 초성검색 (Korean initial-consonant search)

You can type just the first consonant of each Korean syllable. `ㅎㄱ` finds `한국`, and `ㅇㅁ` finds `이메일`. This works across your whole library.

![Search results](https://local-eml.runfridge.dev/img/en/search.webp)

### Search filters

Add filters to the search box to narrow things down. Say you're looking for a receipt Amazon sent you in 2019 that came with a PDF. Type:

```
receipt from:amazon filename:pdf after:2019 before:2020
```

Click the sliders button at the right of the search box for the full list. Clicking a filter there adds it to your search.

| Filter | Finds mail that… |
|---|---|
| `from:alice` | was sent by someone whose name or address contains `alice` |
| `to:bob@example.com` | was sent to that person, including Cc |
| `cc:bob` | has that person in Cc |
| `with:ann@example.com` | has that exact address in From, To or Cc; `with:@example.com` covers everyone at that domain. Contact pages use it |
| `from:me` `to:me` `with:me` | was sent by, to, or with one of your own addresses (set them in **Settings → My addresses**) |
| `subject:invoice` | has the word in its subject |
| `filename:pdf` | has an attachment whose file name contains `pdf`, including files inside zip attachments |
| `has:attachment` | has any attachment |
| `is:starred` | you starred |
| `folder:inbox` / `folder:sent` | is in an Inbox or Sent folder of any account or file; `folder:none` is mail in no folder (Unsorted). Folder view uses it |
| `is:unread` / `is:read` | you haven't opened / have opened (needs [read tracking](./settings-cli#settings)) |
| `category:red` | is in that category. Use the colour or the name you gave it; `category:none` finds mail with no category |
| `after:2019-03` | was sent on or after that date |
| `before:2020` | was sent before that date |
| `on:2024-05-17` | was sent on that day, month or year |
| `until:2024-05-31` | was sent on or before that date, including that day |
| `larger:5M` / `smaller:100K` | is bigger / smaller than that size (K, M or G) |
| `"exact phrase"` | contains those words next to each other, in that order |
| `-word` | does **not** contain the word. Works on filters too: `-from:newsletter`, `-has:attachment` |

Dates can be a year (`2019`), a month (`2019-03`) or a day (`2019-03-05`), so `after:2019 before:2020` covers all of 2019. Dates use your computer's time zone, like the date range picker. You can use the filters together with the buttons and the date range picker; everything has to match.

If a filter is misspelled or not finished yet, such as `from:` with nothing after it, it's ignored rather than emptying your results.

## Filters

The buttons next to the search box are shortcuts for search filters. Clicking one writes its filter into the search box, so the box always shows everything you're filtering by, and you can edit it there too. Most of these buttons show only an icon until they're in use; hold the mouse over one to see its name.

- **Starred** adds `is:starred`. Click it again to take it out.
- **Unread** adds `is:unread`.
- **Me** (the person icon) adds `from:me`, `to:me` or `-from:me`: mail sent by you, sent to you, or not sent by you. It uses your [own addresses](./contacts#my-addresses).
- **Date range** adds `after:` and `until:` with the days you pick.
- **Categories** are coloured labels. Seven are built in: give them names under **Settings → Categories**. You can add your own there too, picking one of the suggested colours or any colour you like, and delete them later. Assign one to a message from the list, while reading it, or to many at once with **Categorize** (see below). Picking one in the filter adds `category:` with its colour, such as `category:blue` or `category:#14b8a6` for one you added, so the filter keeps working if you rename it.
- **Reset** clears the search box and the sort order.
- **Group by conversation** shows each conversation as one row, using its newest message. Click the count to see the rest.

## Saved searches

If you run the same search often, save it. Type the search, or click the filters you want, then open **Saved** (the bookmark button) and choose **Save this search**. Give it a name, such as "Receipts" for `receipt filename:pdf -from:newsletter`.

Next time, open **Saved** and click the name. The button shows the name while that search is on. Saving with a name you already used replaces that search. The × next to a name deletes it after you confirm. Saved searches are kept with your settings, so they're included in a backup.

## Exporting search results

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

## Selecting several messages

Tick the box at the start of a row to select a message, or press `x` on the highlighted one. To select a run of rows, tick one, then hold Shift and tick another: every row in between gets the same state as the first one, so Shift works for clearing a run too. `Shift`+`x` does the same from the keyboard. The box in the header selects everything on the current page. Once something is selected, the header shows what you can do with it:

- **Mark all as read** and **Mark all as unread**, if read tracking is on (see [Settings](./settings-cli#settings)).
- **Categorize**, which puts every selected message in one category, or clears it with **No category**.
- **Delete all**, which asks you to confirm first. The messages and their `.eml` files are removed from your computer, and this can't be undone. If you import from the same source again, they'll come back.

With **Group by conversation** on, selecting a row selects the whole conversation, and the action applies to every message in it.

### Undo and redo

Press `Ctrl`+`Z` (`⌘Z` on a Mac) to undo your last star, read/unread or category change, whether you made it on one message or on a whole selection. The bulk action's message also has an **Undo** button. `Ctrl`+`Shift`+`Z` (`⌘⇧Z`) or `Ctrl`+`Y` redoes it. Undo puts back only what the action changed: if 3 of the 10 messages you marked as read were already read, undo leaves those 3 read.

Up to 50 steps are kept, for this browser tab only; they're gone when you reload. While you're typing in a box, `Ctrl`+`Z` undoes your typing as usual. **Delete all** can't be undone, because the files are removed from disk.

In a [temporary session](./privacy#temporary-sessions) there's no **Delete all**, because the whole library is deleted when you close it anyway.

## Reading a message

HTML email is shown in a locked-down frame so scripts in the email can't run. Images hosted on the internet are blocked until you click to load them, which stops senders from seeing that you opened the message. Before a link opens, Local Eml shows you where it really goes.

Images, PDFs, audio, video, text, Hangul (HWP, HWPX), Word (DOCX), Excel (XLSX, XLS) and PowerPoint (PPTX) attachments can be previewed. Zip files show the list of files inside, even when the zip is password-protected. Source code files are shown with syntax highlighting and line numbers, and Markdown files are shown formatted, with a switch to see the source. Other attachments are downloaded when you click them.

![Reading a message](https://local-eml.runfridge.dev/img/en/viewer.webp)

The buttons at the top right of a message, from left to right, set its category, mark it as spam or phishing, star it, mark it read or unread (when read tracking is on), download it, print it and delete it.

- **Download** saves the original `.eml` file, named after the subject. In Chrome and Edge a Save As window opens so you can choose the folder and file name. Other browsers save it to your usual downloads folder (or ask, if you've set them to). The file opens in Outlook, Thunderbird and most other mail apps, and can be imported into Local Eml again.
- **Print** prints the whole message: subject, sender, date, the list of attachments, and the full body, however long it is. `Ctrl+P` (`⌘P` on a Mac) does the same while you're reading. Your browser's print window opens, so you can also choose **Save as PDF** there. If you're on the **Plain text** or **Raw** tab, that's what gets printed.
- **Delete** removes this one message and its `.eml` file from your computer, after asking you first. Like **Delete all** in the list, this can't be undone. Afterwards you move on to the next message. The button is hidden in a [temporary session](./privacy#temporary-sessions), since everything is deleted when you close it anyway.

Use the arrows to step to the previous or next message in your list, or click another message in the **Conversation** box. However far you wander, **← Back to library** takes you back to the list just as you left it, with the same search, filters and page. Pressing `u` or `Esc` does the same.

## Folder view {#folder-view}

If you're used to a mail app with folders on the left, switch the Library to **Folder view** under **Settings → Appearance → Mail layout**. The window then splits into three columns:

- **Accounts and folders** on the left. Each IMAP account (with every folder you chose to import), and each `.pst`, `.mbox` or `.zip` file you imported, shows the folders its mail came from, such as Inbox, Sent or Projects. **All inboxes** and **All sent** gather those folders from every account. Click an account's arrow to fold it away, or the collapse button to shrink the column to a strip of icons (hover one to see its name).
- **The folder's mail** in the middle, with its own search box, checkboxes and the same bulk actions as the classic list. Clicking a row opens it; Shift-click selects a run of rows, and Ctrl-click (⌘-click on a Mac) adds or removes one.
- **The open email** on the right. **Open full page** shows it on its own page as before. If the same email is also in another account, for example a message you sent from work to your personal address, a link takes you to the other copy.

Drag the line between the list and the email to resize them; double-click it to go back to the default. Folder view needs a wide window. In a narrower one, the Library goes back to the classic list until you widen it again.

Folders mirror where your mail came from, so you can't make your own or move mail between them. Use [categories](#filters) for that. Mail imported before folder view existed is in **Unsorted**. To sort it, import the same file or account again: mail you already have is filed into its folders, not stored twice. For an IMAP account, run a one-time import on the **Import** page, because background sync only fetches new mail.

The layout is saved in that browser, and the classic list stays the default. The `folder:` [filter](#search-filters) does the same in a search.

## Speed

Browsing and searching stay instant even with more than 100,000 messages. The one exception is **Group by conversation**, which can take about a second per page on a very large library. If that bothers you, turn grouping off.

| Action | 10,000 messages | 100,000 messages |
|---|---|---|
| Browse / change page | under 1 ms | under 1 ms |
| Search for a typical word | under 1 ms | about 2 ms |
| 초성 search | about 5 ms | about 50 ms |
| Search with filters such as `from:` and `has:attachment` | under 1 ms | about 10 ms |
| Grouped by conversation | about 85 ms | about 0.9 s |

Matching a word against attachment names adds a few milliseconds on a very large library. These were measured on an ordinary laptop with generated test mail, timing one page of 50 messages including the total count.
