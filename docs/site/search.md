# Searching

The search box at the top of the **Library** finds anything in your archive. This page covers what you can type there, the filter buttons beside it, and saved searches. For reading, selecting and folder view, see [Reading and organizing mail](./library).

## Search

The search box looks through the sender, recipients, subject, body and attachment file names of every message. When you type several words, a message has to contain all of them, in any field. Korean, Chinese and Japanese text work too, without any setup; see [CJK search](#cjk-search) for what else you can do with them.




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

## CJK search {#cjk-search}

Korean, Chinese and Japanese need nothing extra to be searched like any other text. A Chinese or Japanese word is found even in the middle of a sentence written without spaces: `银行` finds `中国银行对账单`, and `議事録` finds `会議の議事録を共有します`.

You can also search by how words sound: Korean by 초성, Chinese by pinyin (built in), and Japanese by reading (with an optional dictionary download).

### Korean by initial consonants (초성검색) {#초성검색-korean-initial-consonant-search}

You can type just the first consonant of each Korean syllable. `ㅎㄱ` finds `한국`, and `ㅇㅁ` finds `이메일`. This works across your whole library, and on attachment names too: `ㄱㅈㅅ` finds a message with `견적서.pdf` attached, or inside an attached zip.

### Chinese by pinyin {#chinese-by-pinyin}

Chinese can be found by how it sounds, like 초성 for Korean: `bj` or `beijing` finds `北京`, `cq` finds `重庆`, and `yh` finds `银行`. Words are read as a whole, so characters with several readings come out right, and traditional characters work too. It covers the subject, the sender and attachment names, including the files inside zips (`bj` finds `北京会议日程.txt`).

A few Latin letters could just as well be an ordinary word, so pinyin matches aren't mixed into your results on their own. When a search would find more by pronunciation, a line under the search box says how many, and **Show them** adds them. That writes `by:sound` into the search box, which you can also type yourself.

### Japanese by reading {#japanese-by-reading}

## CJK search {#cjk-search}

Korean, Chinese and Japanese need nothing extra to be searched like any other text. A Chinese or Japanese word is found even in the middle of a sentence written without spaces: `银行` finds `中国银行对账单`, and `議事録` finds `会議の議事録を共有します`.

You can also search by how words sound: Korean by 초성, Chinese by pinyin (built in), and Japanese by reading (with an optional dictionary download).

### Korean by initial consonants (초성검색) {#초성검색-korean-initial-consonant-search}

Add filters to the search box to narrow things down. Say you're looking for a receipt Amazon sent you in 2019 that came with a PDF. Type:

### Chinese by pinyin {#chinese-by-pinyin}

```

Click the sliders button at the right of the search box for the full list. Clicking a filter there adds it to your search.

### Japanese by reading {#japanese-by-reading}

## CJK search {#cjk-search}

Korean, Chinese and Japanese need nothing extra to be searched like any other text. A Chinese or Japanese word is found even in the middle of a sentence written without spaces: `银行` finds `中国银行对账单`, and `議事録` finds `会議の議事録を共有します`.

You can also search by how words sound: Korean by 초성, Chinese by pinyin (built in), and Japanese by reading (with an optional dictionary download).

### Korean by initial consonants (초성검색) {#초성검색-korean-initial-consonant-search}

| `is:starred` | you starred |

### Chinese by pinyin {#chinese-by-pinyin}

| `category:red` | is in that category. Use the colour or the name you gave it; `category:none` finds mail with no category |
| `after:2019-03` | was sent on or after that date |
| `before:2020` | was sent before that date |

### Japanese by reading {#japanese-by-reading}

| `"exact phrase"` | contains those words next to each other, in that order |
| `-word` | does **not** contain the word. Works on filters too: `-from:newsletter`, `-has:attachment` |


| `from:alice` | was sent by someone whose name or address contains `alice` |
| `to:bob@example.com` | was sent to that person, including Cc |
| `cc:bob` | has that person in Cc |

Japanese can be found by its reading too, once you download the Japanese dictionary in **Settings → Search** (11.7 MB, nothing else to install): `tokyo`, `toukyou` or `とうきょう` finds `東京`, and `oosaka` finds `大阪`. Long vowels and spelling styles don't matter, so `shucchou`, `syuttyou` and `しゅっちょう` all find `出張`. Like pinyin, it covers the subject, the sender and attachment names (`tokyo` finds `東京出張_日程表.txt`), and the matches come through the same **Show them** line or `by:sound`.