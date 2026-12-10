# Settings

Open **Settings** from the top bar. The book icon at the right of the top bar opens this documentation in a new tab.

The menu has three groups, with **About** at the bottom: **Preferences** (how the app looks and behaves for you), **Library** (keeping your archive in shape) and **Privacy & AI** (what can see your mail or leave this computer).

| Page | What you can do there |
|---|---|
| **General** | Choose the interface language, whether dates show as "Mar 3, 2024" or "2 years ago", and which day starts the week. Pick a theme: System (follows your computer), Light or Dark. Make the interface text larger or smaller (XS to XL); HTML emails keep their own sizes, so use your browser's zoom for those. Choose the mail layout: **Classic** (one list) or [Folder view](./library#folder-view) (accounts, folders and the open email side by side). |
| **Reading** | Turn on read tracking (off by default). Unread subjects then show in bold, opening a message marks it read, and the list gets an **Unread** filter and a read/unread button on each row. When you first turn it on, you choose whether your existing mail starts as read or unread. After a big import, **Mark all as read** clears the backlog. |
| **Categories** | Name the colour categories, and add or delete your own. |
| **My addresses** | Tell Local Eml which addresses are yours. They're left out of Contacts and used by the `from:me`, `to:me` and `with:me` filters. See [My addresses](./contacts#my-addresses). |
| **Maintenance** | **Rescan library** adds any `.eml` files in the data folder that the library doesn't know about yet. **Verify library** re-reads every message and checks it against the SHA-256 fingerprint taken at import; see [Verify your library](./read-only#verify-your-library). **Database reading** decides whether the database is read through memory mapping (on by default, faster); turn it off for a data folder on a network share or removable drive. That one takes effect after a restart. |
| **Duplicates** | Find emails stored more than once, for example after importing a Takeout `.mbox` and then syncing the same account over IMAP, and keep one copy of each. Stars, read state and categories carry over. See [Duplicates](./import#duplicates). |
| **Spam & phishing** | See the messages you've marked, and turn phishing warnings on or off. |
| **Backup & restore** | Set up [automatic backups](./backup#automatic-backup) to a folder and [encrypt them](./backup#encrypted-backups), and restore a backup folder (encrypted or not) or bring back stars, categories, settings and profiles from an exported `.zip`. |
| **Privacy** | [Offline mode](./network#offline-mode), temporary sessions, Delete all data, and where the key for saved IMAP passwords is kept. |
| **AI agents** | Let an AI agent such as Claude search and read your archive over MCP, with setup steps for each agent and sample prompts. Off by default. See [AI agents](./ai-agents). |
| **About** | See the version and check for updates. Background service installs can update from here. Links to this documentation, GitHub and the issue tracker, and the licenses of the open-source libraries Local Eml uses. |

## Window size {#desktop-only}

The window needs to be at least 640 pixels wide, so a vertical monitor or a window snapped to half the screen works fine. In a narrower window some list columns step aside: the library drops the size column and shows dates without the time (hover a date for the full one), and the attachments list drops the email column first, then the type and size columns. If the window is narrower than 640 pixels, you'll see a message asking you to widen it. Phones can't connect anyway, since only your own computer can reach Local Eml.
