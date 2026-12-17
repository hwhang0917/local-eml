# Settings

Open **Settings** from the top bar. The book icon at the right of the top bar opens this documentation in a new tab.

The menu has three groups, with **About** at the bottom: **Preferences** (how the app looks and behaves for you), **Library** (keeping your archive in shape) and **Privacy & AI** (what can see your mail or leave this computer).

| Page | What you can do there |
|---|---|
| **General** | Choose the interface language, whether dates show as "Mar 3, 2024" or "2 years ago", and which day starts the week. Pick a theme: System (follows your computer), Light or Dark. **Colour vision** (Default, Red–green, Blue–yellow) adds a second cue for colour-blind eyes: category dots show the first letter of their name, chart parts get patterns, and your own category colours that would look alike are shown further apart. The built-in colours already stay distinct for everyone. Make the interface text larger or smaller (XS to XL); HTML emails keep their own sizes, so use your browser's zoom for those. Choose the mail layout: **Classic** (one list) or [Folder view](./library#folder-view) (accounts, folders and the open email side by side). |
| **Reading** | Turn on read tracking (off by default). Unread subjects then show in bold, opening a message marks it read, and the list gets an **Unread** filter and a read/unread button on each row. When you first turn it on, you choose whether your existing mail starts as read or unread. After a big import, **Mark all as read** clears the backlog. |
| **Search** | Download or remove the optional Japanese dictionary (`tokyo` finds 東京). Chinese pinyin (`bj` finds 北京) is built in. See [Chinese by pinyin](./search#chinese-by-pinyin) and [Japanese by reading](./search#japanese-by-reading). |
| **Categories** | Name the colour categories, and add or delete your own. If a new colour would look like an existing one, for everyone or for people with colour blindness, a note says so. |
| **My addresses** | Tell Local Eml which addresses are yours. They're left out of Contacts and used by the `from:me`, `to:me` and `with:me` filters. See [My addresses](./contacts#my-addresses). |
| **Maintenance** | **Rescan library** adds any `.eml` files in the data folder that the library doesn't know about yet. **Verify library** re-reads every message and checks it against the SHA-256 fingerprint taken at import; see [Verify your library](./read-only#verify-your-library). **Database reading** decides whether the database is read through memory mapping (on by default, faster); turn it off for a data folder on a network share or removable drive. That one takes effect after a restart. |
| **Duplicates** | Find emails stored more than once, for example after importing a Takeout `.mbox` and then syncing the same account over IMAP, and keep one copy of each. Stars, read state and categories carry over. See [Duplicates](./import#duplicates). |
| **Spam & phishing** | See the messages you've marked, and turn phishing warnings on or off. |
| **Backup & restore** | Set up [automatic backups](./backup#automatic-backup) to a folder and [encrypt them](./backup#encrypted-backups), and restore a backup folder (encrypted or not) or bring back stars, categories, settings and profiles from an exported `.zip`. |
| **Privacy** | [Offline mode](./network#offline-mode), temporary sessions, Delete all data, and where the key for saved IMAP passwords is kept. |
| **AI agents** | Let an AI agent such as Claude search and read your archive over MCP, with setup steps for each agent and sample prompts. Off by default. See [AI agents](./ai-agents). |
| **About** | See the version and check for updates. Background service installs can update from here, with a progress bar. When a new version is out, a banner at the top of the app says so: **Later** hides it for 3 days, **Skip this version** hides it until the next one. Links to this documentation, GitHub and the issue tracker, and the licenses of the open-source libraries Local Eml uses. |

## Window size {#desktop-only}

Local Eml works in a desktop window of any width, from a full screen down to a window snapped to a corner. As the window narrows, some list columns step aside: the library drops the size column and shows dates without the time (hover a date for the full one), and the attachments list drops the email column first, then the type and size columns. Below 640 pixels the page links fold into a menu at the top left, and each library row stacks the sender and date above the subject. Phones and tablets get a message to open Local Eml on a computer instead. They can't reach your own copy anyway, since only your computer can connect to it.
