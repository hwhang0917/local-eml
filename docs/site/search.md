# Searching

The search box at the top of the **Library** finds anything in your archive. This page covers what you can type there, the filter buttons beside it, and saved searches. For reading, selecting and folder view, see [Reading and organizing mail](./library).

## Search

The search box looks through the sender, recipients, subject, body and attachment file names of every message. When you type several words, a message has to contain all of them, in any field. Korean, Chinese and Japanese text work too, without any setup; see [CJK search](#cjk-search) for what else you can do with them. Case and accents don't matter either: `cafe` finds Café, `strasse` finds Straße, `lodz` finds Łódź, `елка` finds ёлка and `καλημερα` finds Καλημέρα. The same goes for attachment names.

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
| `ext:pdf,xls` | has an attachment with one of these extensions, including files inside zip attachments. A comma means "or", and the match is exact: `xls` doesn't include `xlsx`. `extension:` works too |
| `has:attachment` | has any attachment |
| `is:starred` | you starred |
| `folder:inbox` / `folder:sent` | is in an Inbox or Sent folder of any account or file; `folder:none` is mail in no folder (Unsorted). Folder view uses it |
| `folder:<name>` | is in a folder of that name in any account or file, such as `folder:Receipts` or `folder:"Sent Items"`. A renamed folder answers to its new name; a whole path (`folder:Takeout/Mail/Starred`) or a file's name works too |
| `is:unread` / `is:read` | you haven't opened / have opened (needs [read tracking](./settings)) |
| `is:signed` | is signed with PGP or S/MIME (see [Signed email](./library#signed-email)) |
| `by:sound` | plain words also match by pronunciation (Chinese pinyin: `bj by:sound` finds 北京; with the Japanese dictionary, `tokyo by:sound` finds 東京) |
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

### Why can't I pick a date before 1971? {#before-1971}

Because that's when email between computers began. In 1971 Ray Tomlinson, an engineer at BBN, sent the first email from one computer to another over the ARPANET, the network that grew into the internet. The two machines sat side by side in the same room, and he picked `@` to separate the person's name from the computer's. Nobody wrote down the day. Tomlinson later said the test messages "were entirely forgettable and I have, therefore, forgotten them", so the picker starts on 1 January 1971.

People were already leaving each other messages on a single shared computer before that, such as MIT's CTSS in 1965, but those never left the machine, so none of them can end up in your archive.

If a message shows a date before 1971, the computer that sent it had its clock set wrong. To find those, type `before:1971` in the search box.

## Saved searches

If you run the same search often, save it. Type the search, or click the filters you want, then open **Saved** (the bookmark button) and choose **Save this search**. Give it a name, such as "Receipts" for `receipt filename:pdf -from:newsletter`.

Next time, open **Saved** and click the name. The button shows the name while that search is on. Saving with a name you already used replaces that search. The × next to a name deletes it after you confirm. Saved searches are kept with your settings, so they're included in a backup.

## CJK search {#cjk-search}

Korean, Chinese and Japanese need nothing extra to be searched like any other text. A Chinese or Japanese word is found even in the middle of a sentence written without spaces: `银行` finds `中国银行对账单`, and `議事録` finds `会議の議事録を共有します`.

You can also search by how words sound: Korean by 초성, Chinese by pinyin (built in), and Japanese by reading (with an optional dictionary download).

### Korean by initial consonants (초성검색) {#초성검색-korean-initial-consonant-search}

You can type just the first consonant of each Korean syllable. `ㅎㄱ` finds `한국`, and `ㅇㅁ` finds `이메일`. This works across your whole library, and on attachment names too: `ㄱㅈㅅ` finds a message with `견적서.pdf` attached, or inside an attached zip.

### Chinese by pinyin {#chinese-by-pinyin}

Chinese can be found by how it sounds, like 초성 for Korean: `bj` or `beijing` finds `北京`, `cq` finds `重庆`, and `yh` finds `银行`. Words are read as a whole, so characters with several readings come out right, and traditional characters work too. It covers the subject, the sender and attachment names, including the files inside zips (`bj` finds `北京会议日程.txt`).

A few Latin letters could just as well be an ordinary word, so pinyin matches aren't mixed into your results on their own. When a search would find more by pronunciation, a line under the search box says how many, and **Show them** adds them. That writes `by:sound` into the search box, which you can also type yourself.

### Japanese by reading {#japanese-by-reading}

Japanese can be found by its reading too, once you download the Japanese dictionary in **Settings → Search** (11.7 MB, nothing else to install): `tokyo`, `toukyou` or `とうきょう` finds `東京`, and `oosaka` finds `大阪`. Long vowels and spelling styles don't matter, so `shucchou`, `syuttyou` and `しゅっちょう` all find `出張`. Like pinyin, it covers the subject, the sender and attachment names (`tokyo` finds `東京出張_日程表.txt`), and the matches come through the same **Show them** line or `by:sound`.

After the download, readings are added to the mail you already have in the background, with progress shown in Settings; new mail gets them as it arrives. The dictionary takes about 90 MB of memory only while it adds readings, and is unloaded afterwards. Given names can be read several ways, so a name like 陽菜 may be missed. **Remove** deletes the dictionary and the readings; your mail is untouched.

## Speed

Browsing, searching and grouping stay quick even with more than 100,000 messages. On a modest 4-core machine with 100,000 messages, a search for a word that's in most of them shows its first page in about 0.17 seconds, a Chinese or Japanese word in about 0.1 seconds, and going back to a search or to its next page takes about a thousandth of a second. Browsing takes about 1 ms at any size.

See [Performance](./performance) for every measurement and how to run them yourself.