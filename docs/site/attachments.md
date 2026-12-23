# Browsing attachments

The **Attachments** page lists every file attached to every message in one table, so you can find a file without remembering which email it came in. It is also a quick way to see what is taking up space.

Inline images, such as logos in an email's signature, are not attachments and aren't listed. Neither are attachments of messages marked as spam or phishing.

![The attachments page](https://local-eml.runfridge.dev/img/en/attachments.webp)

## Finding a file

- **Search file names** matches any part of a file name. `invoice` finds `INV-invoice-2291.pdf` and `invoice_march.xlsx`. It looks inside zip files too: a zip whose contents match is listed with the matching files shown under it.
- **Filter by sender** matches any part of the sender's name or address.
- **File type** narrows the list to images, PDFs, documents, spreadsheets, archives, audio and video, or everything else. Each choice shows how many files it holds. The type comes from the file's declared format, or from its extension when the sender didn't declare one.
- **Date range** uses the date the email was sent.

Click a column heading to sort by name, type, size, date or sender. Sorting by size, largest first, shows what takes up the most space. The total count and size of the files that match are shown next to the page title.

## Opening a file

Each row has up to three buttons:

- **Open in a new tab** shows images, PDFs, audio, video and plain text in your browser. Other files can't be opened safely in the browser, so they only have a download button.
- **Download** saves the file.
- **Go to the email** opens the message the file came in, on its **Attachments** tab. For a file that can be previewed, the preview is already open.

Clicking the file name opens a preview right on this page for anything Local Eml can show: images, PDFs, audio, video, text, Hangul, Word, Excel and PowerPoint files, source code with syntax highlighting, formatted Markdown, and zip file lists. The full-screen button (or the **F** key) makes the preview fill the window, and Local Eml remembers that choice for the next file. For any other file, it asks whether to download it.

PDF, Hangul, Word, Excel (XLSX, ODS), PowerPoint and HTML files also have a **Read as text** button. It shows only the words, with a heading for each page, slide or sheet, which is easier to follow with a screen reader than the drawn page. Local Eml remembers this choice too. Scanned pages are pictures, so they have no text to read, and pages set in columns may come out mixed together. Older DOC, XLS and PPT files aren't supported.

## Files inside a zip

A zip file shows a small count next to its name, like a conversation in the library. Click it to list the files inside, with their folders and sizes, right under the zip. To make this list, Local Eml only reads the zip's table of contents.

Password-protected zips list the same way, with a lock next to each locked file. You can see what's inside, but opening a file still needs the password, so download the zip and open it in your archive app. A zip whose list can't be read, because it is damaged or not really a zip, has no count.

Click a file in the list to open it, the same as an attachment of its own, or use its download button to save just that file. In the preview, the arrow at the top goes back to the list. The file is unpacked in memory, never to disk. A zip inside a zip can only be downloaded, and for a file over 50 MB you need to download the whole zip.

Clicking a zip's name previews its full file list.

## After updating

The list is built when mail is imported. Mail imported with an older version of Local Eml, and the contents of its zip files, are added in the background the first time the new version starts. On a large library they may take a moment to appear.
