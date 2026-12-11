# Benchmarks

`make bench` measures local-eml end to end on generated mail, inside Docker,
so a run doesn't touch your own library and two machines run the same thing.

```sh
make bench                         # 10k and 100k emails (about 25 minutes)
make bench SIZES="10k 100k 1m"     # add a million-email run
make bench SIZES=2.5m BENCH_ENV="STORE_BENCH=0"
```

Results land in `bench-results/<UTC time>/` (set `BENCH_OUT` to change it):

- `SUMMARY.md`: every size side by side.
- `<size>/results.md` and `results.json`: one size in detail, with p95 times and hit counts.
- `<size>/store-bench.txt`: `go test -bench` output for `internal/store` at that size.
- `<size>/server.log`: the server's own log, for errors.

## What a run does

For each size:

1. **Generate mail** (`bench/gen`). About 70% of the emails mix English and
   Korean, 15% are Chinese and 15% Japanese, written without spaces like real
   mail. 65% carry attachments that are valid files of their type (PDF, DOCX,
   XLSX, PPTX, HWP, images, zips, some encrypted or with CP949 names). About
   25% are replies in a thread. Rare probe words (`量子计算`, `札幌`,
   `zebra-ledger`, `감사증빙`) give the search cases a selective target.
2. **Import it** (`bench/run`) into a fresh library through `POST /api/imports`,
   the same path as dropping a zip on the Import page, and record wall time,
   emails/s and peak memory.
3. **Restart** on the full library with the Japanese reading pack in place and
   time how long the startup pass takes to add readings to existing mail.
4. **Time each request** the web app makes for browsing, search (words, 초성,
   Chinese/Japanese mid-sentence, pinyin and Japanese readings with
   `by:sound`, operators, file names), the Attachments page, Contacts, Stats
   and opening an email: 3 warm-ups, then the median of up to 25 requests
   (fewer when one case would take longer than 20 s). Library and search
   requests are also timed right after a small write (marking one email read
   and unread), which empties the server's search cache: that "first" time is
   what typing a new search costs, while the repeat is paging back to it.
5. **Store micro-benchmarks**: `BenchmarkListEmails` and
   `BenchmarkListAttachments` on a catalog of the same size. These skip HTTP
   and parsing and are the numbers the README speed table quotes.

## Options

| Variable | Default | |
|---|---|---|
| `SIZES` | `10k 100k` | Sizes to run, smallest first. `k` and `m` suffixes, decimals allowed (`2.5m`). |
| `BENCH_OUT` | `./bench-results` | Host folder for the results. |
| `BENCH_ENV` | | Space-separated `NAME=value` settings for the container: |
| `SCALE` | `0.02` | Attachment size factor. 1 is a realistic mailbox (about 0.35 MB per email); 0.02 keeps 1M emails to about 24 GB. Query times depend on row counts, not attachment bytes, so the default is fine for them. Import MB/s is only realistic at 1. |
| `STORE_BENCH` | `1` | 0 skips the `go test -bench` step (it builds its own catalog, about 30 minutes at 1M). |
| `JA` | `1` | 0 skips the Japanese reading pack. |
| `SEED` | `1` | Seed for the generator. |

Example: `make bench SIZES=10k BENCH_ENV="SCALE=1"` measures import speed on
full-size mail.

## Disk and time

The generated zip parts are deleted as each one is imported, so a run needs
about twice the mail size in free space for Docker at its peak, plus the
database. At the default scale:

| Size | Mail | Run time (4 vCPU) |
|---|---:|---:|
| 10k | 0.24 GB | ~4 min |
| 100k | 2.4 GB | ~20 min |
| 1M | ~24 GB | a few hours (estimate) |

## Running without Docker

The pieces are plain Go programs:

```sh
go run ./bench/gen -n 10000 -size-scale 0.02 -out /tmp/mail
go build -o /tmp/local-eml ./cmd/local-eml
go run ./bench/run -bin /tmp/local-eml -data /tmp/mail -home /tmp/bench-home -out /tmp/results
go run ./bench/run -summarize /tmp   # compares every /tmp/*/results.json
```

`bench/run` wipes the `-home` folder first. Never point it at your own home.
