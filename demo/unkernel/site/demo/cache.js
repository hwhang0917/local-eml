// Keeps the big downloads (the Linux kernel, the app and the sample mailbox,
// about 30 MB together) in the browser's Cache Storage, so a refresh or a
// later visit starts from the saved copy instead of downloading them again.
// Shared by the demo (./boot.js) and the web version (../app/boot.js).
//
// GitHub Pages lets browsers keep files for only 10 minutes, so the browser's
// own HTTP cache isn't enough. Instead, build.sh writes files.json with a
// hash of each file's content. A file is saved under its name plus that hash
// ("local-eml-arm64.gz?v=<hash>"), so:
//   - a deploy that changes the app gets a new hash, and the new file is
//     downloaded once;
//   - a deploy that leaves a file alone (the kernel, usually) keeps using the
//     saved copy;
//   - saved copies whose hash no longer matches files.json are deleted.
// files.json itself is always checked with the server (a small request).
//
// Anything that fails here (no Cache Storage, private windows, a missing
// files.json) falls back to a plain download.

const CACHE = "local-eml-downloads";
const BASE = new URL("./", import.meta.url); // the demo folder, e.g. /demo/

async function loadManifest() {
  try {
    const res = await fetch(new URL("files.json", BASE), { cache: "no-cache" });
    if (res.ok) return await res.json();
  } catch {}
  return null;
}

async function openCache() {
  try {
    return await caches.open(CACHE);
  } catch {
    return null;
  }
}

// Deletes saved files from earlier deploys: those whose name or hash is not
// in the current files.json.
async function prune(cache, files) {
  try {
    for (const req of await cache.keys()) {
      const u = new URL(req.url);
      const name = u.pathname.startsWith(BASE.pathname) ? u.pathname.slice(BASE.pathname.length) : null;
      if (!name || files[name] !== u.searchParams.get("v")) await cache.delete(req);
    }
  } catch {}
}

/** Reads files.json and opens the cache; pass the result to cachedFetch. */
export async function openDownloads() {
  const [files, cache] = await Promise.all([loadManifest(), openCache()]);
  if (files && cache) prune(cache, files);
  return { files, cache };
}

/**
 * The file `name` (relative to the demo folder): the saved copy when there
 * is one, else a download that is saved for next time. Returns the Response,
 * whether it came from the saved copy, and `stored`, which settles once a new
 * download is saved (wait for it before the page may be left, so a quick
 * refresh doesn't cut the save short).
 */
export async function cachedFetch(state, name) {
  const v = state?.files?.[name];
  const none = Promise.resolve();
  if (!v || !state.cache) return { res: await fetch(new URL(name, BASE)), cached: false, stored: none };
  const url = new URL(`${name}?v=${v}`, BASE);
  try {
    const hit = await state.cache.match(url);
    if (hit) return { res: hit, cached: true, stored: none };
  } catch {}
  // The ?v= also makes the browser skip a stale HTTP-cached copy.
  const res = await fetch(url);
  // Saved only once the whole body has arrived; a download cut short is not
  // kept. Errors (a full disk, a closed tab) just mean no saved copy.
  const stored = res.ok ? state.cache.put(url, res.clone()).catch(() => {}) : none;
  return { res, cached: false, stored };
}
