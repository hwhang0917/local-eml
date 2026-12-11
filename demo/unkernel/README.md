# In-browser demo (proof of concept)

Runs the real local-eml binary inside [unkernel](https://github.com/pithings/unkernel),
a Linux kernel compiled to WebAssembly, so the app works in a browser tab with a
fictional sample mailbox. Nothing leaves the visitor's device, and everything
resets when the tab closes.

This is a prototype. It is not published anywhere yet.

## Try it locally

You need Go, Node.js (any recent version for the build; the page itself runs in the
browser), python3 with venv, zip and curl. The build installs Pillow into `out/venv` for the
sample mailbox generator. On WSL, run the build inside WSL and open the page
in Chrome or Edge on Windows.

```sh
sh demo/unkernel/build.sh             # about 1-2 minutes; everything goes to demo/unkernel/out/
node demo/unkernel/out/site/serve.mjs  # static server on 127.0.0.1:8080
```

Open <http://127.0.0.1:8080/demo/> in Chrome or Edge 137 or newer. These need
WebAssembly JSPI, which unkernel requires. The demo opens straight into the sample
mailbox and points visitors who want their own mail to the web version (`/app/`).
On phones and tablets both pages show a "computers only" message and load nothing
else (unkernel is imported only after that check). URL options:

- `?start=own`: start with an empty library on the Import page instead
- `?force=1`: skip the phone check
- `?seed=full`: the bigger mailbox (204 emails, large attachments, 17 MB) instead of the lite one (155 emails, only the ones under 150 KB). Only when built with `FULL_SEED=1`
- `?mem=384`: guest memory in MiB (default 768)

If the page seems stuck after a rebuild, hard-reload it, or unregister the
service worker in DevTools > Application > Service workers.

## How it works

- The guest runs with `LOCAL_EML_DEMO=1` (sample mail) or `LOCAL_EML_DEMO=own`, which
  turns off IMAP, S3, backups, updates and MCP and shows a demo banner.
- `site/demo/boot.js` boots unkernel's base system, which needs no distro download
  and no network. It downloads `local-eml-arm64.gz` and a seeded `~/.local-eml`
  tarball, mounts them into the guest with a `MemoryFs`, and runs
  `local-eml serve --port 7878` inside the VM.
- The big files (the kernel `unkernel/unkernel.wasm`, the binary and the seed) are
  downloaded once and kept in Cache Storage (`site/demo/cache.js`). Pages lets
  browsers keep files for only 10 minutes, so the HTTP cache alone re-downloads
  them. `build.sh` writes `files.json` with a content hash of each; a file is saved
  as `<name>?v=<hash>`, so a deploy that changes it downloads it once more, and
  saved copies that no longer match `files.json` are deleted.
- `site/demo/sw.js` is a service worker that catches every request the app makes and
  posts it to the page. The page replays the request into the guest with
  `vm.fetch()`. It adds the session token and rewrites `Host` and `Origin` to
  `localhost:7878`, so the app's loopback and CSRF guards pass unchanged.
- The app is served under `<demo>/app/` (for example `/demo/app/` on
  GitHub Pages). The worker adds `<meta name="local-eml-base">` to the app's page,
  and the app uses it for its router and its download and message-frame URLs
  (`web/src/lib/base.ts`). Without the tag, the app lives at `/` as usual.

## The web version (/app/)

`site/app/` is the same app, but it keeps its library between visits. It opens
<http://127.0.0.1:8080/app/> locally and differs from the demo in these ways:

- It boots unkernel in a Web Worker with its persistent data disk in OPFS
  (`{ kind: "data", template: "bundled", backend: "opfs" }`), an ext4 disk at
  `/data`. local-eml runs with `HOME=/data/local-eml` and `TMPDIR` on the same
  disk, so the library and large uploads live there, not in guest memory.
- local-eml runs with `LOCAL_EML_DEMO=app`. That keeps the demo's refusals, shows
  a "saved in this browser only" banner and footer warning, and opens SQLite with
  `synchronous(FULL)`. The guest writes its page cache out about 1 s later, so
  with NORMAL, a tab closed right after a change lost that change.
- A warning screen comes first, at most once a week (`webapp-warned-at` in
  localStorage, set when accepted): browsers can delete site data
  (clearing data, private windows, low disk, Safari after 7 days without a visit).
- Only one tab can use the library: a Web Lock (`local-eml-webapp`) is held for
  the life of the tab, and a second tab says so.
- It loads unkernel and the binary from `../demo/` through the same cache, so a
  visitor who tried the demo downloads nothing again.

To start over locally, clear the site's data in DevTools (Application > Storage).

## Publishing

The Pages workflow builds this with `build.sh` and publishes `out/site/demo/` at
<https://local-eml.runfridge.dev/demo/> and `out/site/app/` at
<https://local-eml.runfridge.dev/app/>. The build is cached and keyed on
the app's sources and this folder, so a change that only touches the landing
page or the guide reuses the last build.

## Benchmarks

`bench.mjs` compares the same API requests natively and inside unkernel. Run it
after `build.sh`, with Node 24 or newer:
`OUT=demo/unkernel/out node demo/unkernel/bench.mjs`.

Measured on 2026-12-04:

- Reads and searches are 12 to 16 times slower than native, but still take 30 to 85 ms.
- An import is about 13 times slower than native.
- The download is about 32 MB with the lite mailbox.
- The app is usable about 1.3 s after the files arrive.
