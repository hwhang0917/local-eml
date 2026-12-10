# Web version and demo

Two versions run the real app inside a browser tab. Both need a recent Chrome or Edge on a computer, download about 30 MB, and upload nothing.

| | [Demo](https://local-eml.runfridge.dev/demo/) | [Web version (beta)](https://local-eml.runfridge.dev/app/) |
|---|---|---|
| Starts with | A sample mailbox, or your own files | Your own files |
| After you close the tab | Everything is gone | Your mail is still there next time, in this browser on this computer |
| In another browser or on another computer | | Starts empty: nothing is synced |
| IMAP, S3, backups, updates, AI agents | Not available | Not available |

The web version keeps your mail in the browser's own storage, not in a file you control. The browser can delete it, for example when you clear browsing data, use a private window, run low on disk space, or (in Safari) don't open the page for 7 days. Export a copy now and then, and use the downloaded app for mail you can't lose. To move your library to the downloaded app, see [below](#web-to-desktop).

## How do I move from the web version to the desktop app? {#web-to-desktop}

The [web version](https://local-eml.runfridge.dev/app/) keeps its library in your browser, and the desktop app keeps its own library on your disk. They don't sync. To move, export everything from the web version and bring it into the desktop app. It takes two steps on the desktop side: an import brings the messages, and a restore brings your stars, categories and the rest.

**In the web version**

1. Open **Export**, choose **Download ZIP**, then click **Download .zip**.
2. Keep the file it saves, `local-eml-export-<date>.zip`. It holds every message as an `.eml` file, plus a copy of the library database with your stars, read marks, categories, spam and phishing marks, saved searches and settings.

**In the desktop app**

1. [Install the desktop app](/install) and open it.
2. Go to **Import** and drop the `.zip` on the page, or click **Choose files…** and pick it. Wait until the import shows as done in the log. This brings the messages in, but none of their marks yet.
3. Go to **Settings → Backup & restore**, choose **Export file** under **Restore**, pick the same `.zip`, and click **Restore**. Stars, read marks, categories, spam and phishing marks, saved searches and settings now match the web version.

The restore only adds marks to messages that are already in the library, and it never deletes anything. If you restore before the import has finished, run the restore again afterwards. Doing either step twice is safe: duplicate messages are skipped.

Once everything is in the desktop app, you can clear the web version: clear the site data for `local-eml.runfridge.dev` in your browser's settings. That also clears the demo.

::: tip Moving the other way
The same steps work from the desktop app to the web version: **Export → Download .zip** in the desktop app, then **Import** and **Settings → Backup & restore** in the web version. The web version is slower to import, so it suits up to a few hundred MB of mail.
:::

## Does the web version sync with the desktop app, or between browsers?

No. The web version keeps your mail only in the browser you use it in, on that computer. Another browser, another computer, and the desktop app each have their own separate library. To carry your mail across, [export and import it](#web-to-desktop).

## Why is the web version empty after the address change? {#new-address}

In December 2026 the site moved from `hwhang0917.github.io/local-eml` to `local-eml.runfridge.dev`. Browsers keep each address's storage apart, so a library saved in the web version at the old address doesn't show up at the new one, and the old address now forwards here. Import your files again in the [web version](https://local-eml.runfridge.dev/app/), or use the [desktop app](/install) so this can't happen again.

## Does the web version upload my mail anywhere?

No. The page downloads the app once (about 30 MB) and runs it inside the browser tab. Your files are read in the tab and saved in the browser's own storage on your computer. Nothing is sent to a server.

## Can I lose mail in the web version?

Yes. The browser can delete a site's storage without asking, for example when you clear browsing data, use a private window, run low on disk space, or (in Safari) don't open the page for 7 days. Export a copy now and then, and [move to the desktop app](#web-to-desktop) for mail you can't afford to lose.
