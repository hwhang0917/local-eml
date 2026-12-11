# Performance

How fast Local Eml is with a large library, measured on a modest cloud VM with 4 cores (Intel Xeon 2.3 GHz) and 16 GB of memory. A current laptop with an SSD should match or beat these numbers.

For example, with 100,000 emails a search for a word that's in two thirds of them shows its first page in about 0.17 seconds. Going to the next page, or back to that search, takes about a thousandth of a second.

## How it was measured

The test mail is generated: 70% English and Korean, 15% Chinese and 15% Japanese, written without spaces like real mail. Two thirds of the emails carry attachments that are real files of their type (PDF, Word, Excel, PowerPoint, HWP, images and zips, some encrypted or with Korean names), and about a quarter are replies in a conversation. The mail is imported through the app's own import, then each page and search is requested the way the app does it.

- **New search**: the first time you run a search, measured right after a change to the library so nothing is remembered from before.
- **Again**: the same request a second time, for example going back to a search or to the next page. Local Eml keeps the matches of recent searches, so this is almost free.

All times are medians of several tries, measured from the browser's side.

## Browsing and searching

| | 10,000 emails | 100,000 emails |
|---|---|---|
| Browse, newest first | 1 ms | 1 ms |
| Browse, grouped by conversation | 12 ms | 85 ms |
| Jump to a page far down the list | 9 ms | 11 ms |
| Search for a common word (new / again) | 16 ms / 1 ms | 170 ms / 1 ms |
| Search for two words | 27 ms / 1 ms | 290 ms / 1 ms |
| Search for a word, grouped by conversation | 52 ms | 460 ms |
| Search for a Korean word | 15 ms / 1 ms | 180 ms / 1 ms |
| 초성 search (`ㅊㄱㅅ`) | 16 ms | 160 ms |
| Chinese or Japanese word in the middle of a sentence | 13–14 ms / 1 ms | 96–103 ms / 1 ms |
| Rare Chinese or Japanese word | 7–8 ms / 1 ms | 55 ms / 1 ms |
| Pinyin with `by:sound` (`liangzi`, `lzjs`) | 17–18 ms / 1 ms | 200 ms / 1 ms |
| Japanese reading with `by:sound` (`sapporo`) | 23 ms / 1 ms | 270 ms / 2 ms |
| A word that matches nothing | 5 ms | 49 ms |
| Filters only (`from:kim has:attachment after:2022`) | 2 ms | 7 ms |
| A word with a filter (`invoice before:2021`) | 13 ms / 1 ms | 130 ms / 1 ms |
| File name (`filename:pdf`) | 18 ms | 190 ms |
| A file inside a zip | 7 ms / 1 ms | 55 ms / 1 ms |

A word search is quickest for a rare word and slowest for a word that appears in nearly every email. The "N more by pronunciation" line under Chinese-looking results arrives a moment after the list (about 30 ms at 10,000 emails, 0.3 s at 100,000), so it never holds the results back.

## Other pages

| | 10,000 emails | 100,000 emails |
|---|---|---|
| Attachments page, first page | 8 ms | 59 ms |
| Attachments page, sorted by size | 8 ms | 71 ms |
| Attachments page, one file type | 5 ms | 48 ms |
| Attachments page, last page | 26 ms | 220 ms |
| Attachments page, search by name | 23–26 ms | 230 ms |
| Contacts | 1 ms | 2 ms |
| Stats | 14 ms | 80 ms |
| Open an email with many attachments | under 1 ms | under 1 ms |
| List the files in a zip | under 1 ms | under 1 ms |

## Importing, disk and memory

| | 10,000 emails | 100,000 emails |
|---|---|---|
| Import speed | about 510 emails/s | about 450 emails/s |
| Memory while importing | about 225 MB | about 280 MB |
| Index on disk | 22 MB | 216 MB |
| Start with the library already full | 0.04 s | 0.15 s |
| Memory when idle after use | about 55 MB | about 55 MB |
| Adding Japanese readings to existing mail | 3 s | 22 s |

These runs shrink attachments to keep 100,000 emails at 2.4 GB, so their import speed counts emails more than bytes. With full-size attachments, 10,000 emails (3.5 GB) import in about 53 seconds, and a 50,000-email, 24 GB mailbox in about 6 minutes. Attachments stay inside the original `.eml` files, so the library takes up about as much space as your mail does, plus the index above.

## Run it yourself

The numbers come from `make bench` in the [source code](https://github.com/hwhang0917/local-eml). It needs Docker, generates the test mail inside a container, and writes a report like the tables above. It runs 10,000 and 100,000 emails by default (about 25 minutes). Add bigger libraries with, for example, `make bench SIZES="10k 100k 1m"`. See `bench/README.md` for the options.
