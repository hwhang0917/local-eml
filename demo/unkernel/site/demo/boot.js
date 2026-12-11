// Boots unkernel, starts local-eml inside it, and bridges the app's HTTP
// requests from the service worker into the guest.
//
// It opens straight into a pre-imported fictional mailbox. Everything stays in
// this tab and is gone when it closes. Visitors who want their own files go to
// the web version (../app/), which keeps them; ?start=own still starts empty.
//
// unkernel is imported only after the phone check (see isMobile), so a phone
// downloads nothing but this page.

// Firefox (and Zen and other Firefox-based browsers) has no Request.body
// (https://bugzilla.mozilla.org/show_bug.cgi?id=1387483). unkernel's vm.fetch
// reads it to find the body it sends, so without this every POST, PUT or
// PATCH reaches the app empty ("invalid body: EOF"). This getter gives the
// same bytes as a stream, read from a copy so the request itself stays unused.
if (typeof Request !== "undefined" && !("body" in Request.prototype)) {
  Object.defineProperty(Request.prototype, "body", {
    configurable: true,
    get() {
      if (this.method === "GET" || this.method === "HEAD" || this.bodyUsed) return null;
      const copy = this.clone();
      return new ReadableStream({
        async start(c) {
          const bytes = new Uint8Array(await copy.arrayBuffer());
          if (bytes.length) c.enqueue(bytes);
          c.close();
        },
      });
    },
  });
}

const params = new URLSearchParams(location.search);
const MEM = Number(params.get("mem") || 768);
const t0 = performance.now();
const timings = {};
const demo = (window.__demo = { timings, ready: false, dirty: false });

// --- page text (en, ko, ja, zh-CN) ---
const TEXT = {
  en: {
    title: "Local Eml in your browser",
    sub: "A small Linux computer starts inside this tab and runs the real app. Nothing is uploaded, and everything is gone when you close the tab.",
    toApp: "Want to open your own mail and keep it between visits? Use the",
    toAppLink: "web version (beta)",
    kernel: "Start the Linux computer", download: "Download the app", unpack: "Prepare the library",
    server: "Start Local Eml", ui: "Open the app",
    unsupported: "This browser can't run the demo yet. It needs a recent Chrome or Edge (WebAssembly JSPI).",
    download_app: "Download the app instead",
    credit: "Runs on", notices: "third-party notices",
    mobile: "The demo only works on a computer (PC or Mac). Open this page in Chrome or Edge on a computer to try it. Nothing was downloaded on this device.",
    copy: "Copy link", copied: "Link copied",
    cached: "saved copy",
  },
  ko: {
    title: "브라우저에서 바로 쓰는 Local Eml",
    sub: "이 탭 안에서 작은 리눅스 컴퓨터가 켜지고 실제 앱이 실행됩니다. 아무것도 업로드되지 않으며, 탭을 닫으면 모두 사라집니다.",
    toApp: "내 메일을 열고 다음에도 남겨 두고 싶다면 다음을 사용하세요:",
    toAppLink: "웹 버전(베타)",
    kernel: "리눅스 컴퓨터 켜기", download: "앱 내려받기", unpack: "라이브러리 준비",
    server: "Local Eml 시작", ui: "앱 열기",
    unsupported: "이 브라우저에서는 아직 데모를 실행할 수 없습니다. 최신 Chrome이나 Edge가 필요합니다(WebAssembly JSPI).",
    download_app: "대신 앱 내려받기",
    credit: "사용한 기술:", notices: "서드파티 고지",
    mobile: "데모는 컴퓨터(PC, Mac)에서만 작동합니다. 컴퓨터의 Chrome이나 Edge에서 이 페이지를 열어 주세요. 이 기기에는 아무것도 내려받지 않았습니다.",
    copy: "링크 복사", copied: "링크를 복사했습니다",
    cached: "저장된 사본",
  },
  ja: {
    title: "ブラウザで動くLocal Eml",
    sub: "このタブの中で小さなLinuxコンピューターが起動し、本物のアプリが動きます。何もアップロードされず、タブを閉じるとすべて消えます。",
    toApp: "自分のメールを開いて次回も残しておきたい場合は、こちらを使ってください：",
    toAppLink: "Web版（ベータ）",
    kernel: "Linuxコンピューターを起動", download: "アプリをダウンロード", unpack: "ライブラリを準備",
    server: "Local Emlを起動", ui: "アプリを開く",
    unsupported: "このブラウザではまだデモを動かせません。最新のChromeかEdgeが必要です（WebAssembly JSPI）。",
    download_app: "代わりにアプリをダウンロード",
    credit: "使用技術:", notices: "サードパーティの表示",
    mobile: "デモはパソコン（PC・Mac）でのみ動きます。パソコンのChromeかEdgeでこのページを開いてください。この端末には何もダウンロードしていません。",
    copy: "リンクをコピー", copied: "リンクをコピーしました",
    cached: "保存済みのコピー",
  },
  "zh-CN": {
    title: "在浏览器中运行的 Local Eml",
    sub: "一台小型 Linux 电脑会在这个标签页中启动，并运行真正的应用。不会上传任何内容，关闭标签页后一切都会消失。",
    toApp: "想打开自己的邮件，并在下次访问时保留？请使用",
    toAppLink: "网页版（测试版）",
    kernel: "启动 Linux 电脑", download: "下载应用", unpack: "准备邮件库",
    server: "启动 Local Eml", ui: "打开应用",
    unsupported: "此浏览器暂时无法运行演示。需要较新版本的 Chrome 或 Edge（WebAssembly JSPI）。",
    download_app: "改为下载应用",
    credit: "运行于", notices: "第三方声明",
    mobile: "演示只能在电脑（PC 或 Mac）上运行。请在电脑的 Chrome 或 Edge 中打开此页面。这台设备上没有下载任何内容。",
    copy: "复制链接", copied: "链接已复制",
    cached: "已保存的副本",
  },
};
// The page shares its origin with the landing page and the app, so it reads
// their saved choices too: the app's "locale", then the landing page's.
function storedLang(key) {
  try { return localStorage.getItem(key); } catch { return null; }
}
function detectLang() {
  const picks = [params.get("lang"), storedLang("locale"), storedLang("intro-lang"),
    ...(navigator.languages || [navigator.language]).map((l) => l?.slice(0, 2))];
  // Every Chinese tag (zh, zh-CN, zh-TW) gets Simplified, the app's "zh-CN".
  return picks.map((l) => (/^zh\b/i.test(l || "") ? "zh-CN" : l)).find((l) => l && TEXT[l]) || "en";
}
function saveLang(l) {
  // The app reads the same key, so it opens in this language too.
  try { localStorage.setItem("locale", l); } catch {}
}
let lang = detectLang();
let T = TEXT[lang];
function applyLang(next) {
  lang = next;
  T = TEXT[lang];
  document.documentElement.lang = lang;
  for (const el of document.querySelectorAll("[data-t]")) el.textContent = T[el.dataset.t];
  for (const li of document.querySelectorAll("#steps li")) li.firstElementChild.textContent = T[li.dataset.step];
  for (const b of document.querySelectorAll(".lang button")) b.setAttribute("aria-pressed", String(b.dataset.lang === lang));
}
for (const b of document.querySelectorAll(".lang button")) {
  b.addEventListener("click", () => {
    applyLang(b.dataset.lang);
    saveLang(lang);
    const u = new URL(location.href);
    u.searchParams.set("lang", lang);
    history.replaceState(null, "", u);
  });
}
applyLang(lang);
// Opened with ?lang= (from the landing page): start the app in it as well.
if (params.get("lang") === lang) saveLang(lang);

// --- progress list ---
const stepsEl = document.getElementById("steps");
const bar = document.getElementById("bar");
const steps = {};
function step(id) {
  const li = document.createElement("li");
  li.className = "wait";
  li.dataset.step = id;
  li.innerHTML = `<span>${T[id]}</span><span class="t"></span>`;
  stepsEl.append(li);
  steps[id] = li;
}
function mark(id, state, extra = "") {
  const li = steps[id];
  li.className = state;
  if (state === "done") {
    timings[id] = +((performance.now() - t0) / 1000).toFixed(2);
    li.querySelector(".t").textContent = `${timings[id]} s ${extra}`;
  } else li.querySelector(".t").textContent = extra;
}
for (const id of ["kernel", "download", "unpack", "server", "ui"]) step(id);

// Download a .gz with progress (or read the copy saved on an earlier visit,
// see cache.js), gunzip natively in the browser.
let cachedFetch; // from ./cache.js, imported after the phone check
const progress = { got: 0, total: 0 };
function updateBar() {
  if (progress.total) bar.value = Math.round((progress.got / progress.total) * 100);
  mark("download", "run", `${(progress.got / 1e6).toFixed(1)} / ${(progress.total / 1e6).toFixed(1)} MB`);
}
async function download(saved, name) {
  const { res, cached, stored } = await cachedFetch(saved, name);
  if (!res.ok) throw new Error(`${name}: HTTP ${res.status}`);
  const len = Number(res.headers.get("content-length") || 0);
  progress.total += len;
  const counted = res.body.pipeThrough(
    new TransformStream({ transform(c, out) { progress.got += c.byteLength; updateBar(); out.enqueue(c); } }),
  );
  const raw = await new Response(counted.pipeThrough(new DecompressionStream("gzip"))).arrayBuffer();
  await stored;
  return { bytes: new Uint8Array(raw), wire: cached ? 0 : len, cached };
}

// Phones and tablets: Local Eml is a desktop app, and the demo needs about
// 30 MB and 500 MB of memory, so stop here before downloading anything.
// ?force=1 skips the check. Decided by the user agent, like the app itself
// (web/src/lib/mobile.ts), so a small desktop window still gets the demo.
// iPadOS says "Macintosh" but has a touch screen.
const STOP = Symbol("stop");
function isMobile() {
  if (params.get("force") === "1") return false;
  const ua = navigator.userAgent || "";
  return navigator.userAgentData?.mobile === true ||
    /Android|iPhone|iPad|iPod|Mobile|Silk|Kindle/i.test(ua) ||
    (/Macintosh/.test(ua) && navigator.maxTouchPoints > 1);
}
document.getElementById("copy").addEventListener("click", async (ev) => {
  const u = new URL(location.href);
  u.searchParams.delete("force");
  try {
    if (navigator.share) await navigator.share({ title: document.title, url: u.href });
    else { await navigator.clipboard.writeText(u.href); ev.target.textContent = T.copied; }
  } catch {}
});

try {
  if (isMobile()) {
    document.body.classList.add("mobile");
    demo.mobile = true;
    throw STOP;
  }
  const { createKernel, checkSupport, MemoryFs } = await import("./unkernel/web.mjs");
  const { openDownloads, cachedFetch: cf } = await import("./cache.js");
  cachedFetch = cf;
  const support = await checkSupport();
  if (!support.ok) {
    document.body.classList.add("unsupported");
    throw new Error(T.unsupported + "\n" + support.problems.join("\n"));
  }

  mark("kernel", "run");
  mark("download", "run");
  const saved = await openDownloads();
  const app = download(saved, "local-eml-arm64.gz");
  const payload = new MemoryFs();
  // The kernel (unkernel.wasm, about 13 MB) comes from the saved copy too.
  const kernel = await cachedFetch(saved, "unkernel/unkernel.wasm");
  demo.kernelCached = kernel.cached;
  const booting = createKernel({ kernel: kernel.res, memoryMiB: MEM, mounts: { "/opt/demo": payload } });
  booting.then(() => kernel.stored).then(() => mark("kernel", "done"));

  const mode = params.get("start") === "own" ? "own" : "sample";
  demo.mode = mode;
  const seedName = params.get("seed") === "full" ? "seed-full.tar.gz" : "seed-lite.tar.gz";
  const seed = mode === "sample" ? download(saved, seedName) : Promise.resolve(null);

  const vm = await booting;
  demo.vm = vm;
  await vm.exec("true");

  const [bin, seedFile] = await Promise.all([app, seed]);
  demo.download = { appWire: bin.wire, appRaw: bin.bytes.length, seedWire: seedFile?.wire ?? 0,
    appCached: bin.cached, seedCached: seedFile?.cached ?? null };
  const wire = bin.wire + (seedFile?.wire ?? 0);
  bar.value = 100;
  mark("download", "done", wire ? `${(wire / 1e6).toFixed(1)} MB` : T.cached);

  mark("unpack", "run");
  payload.writeFile("/local-eml", bin.bytes);
  let unpack = "set -e; cp /opt/demo/local-eml /tmp/le; chmod +x /tmp/le; mkdir -p /tmp/h";
  if (seedFile) {
    payload.writeFile("/seed.tar", seedFile.bytes);
    unpack += "; tar xf /opt/demo/seed.tar -C /tmp/h";
  }
  const prep = await vm.exec("sh", ["-c", unpack], { user: "root" });
  if (prep.exitCode !== 0) throw new Error("unpack failed: " + prep.stderr);
  payload.rm("/local-eml");
  if (seedFile) payload.rm("/seed.tar");
  mark("unpack", "done");

  mark("server", "run");
  const demoEnv = mode === "own" ? "own" : "1";
  const srv = await vm.spawn("sh", ["-c",
    `HOME=/tmp/h LOCAL_EML_KEYRING=off LOCAL_EML_DEMO=${demoEnv} exec /tmp/le serve --port 7878 2>&1`],
    { pty: false, user: "root" });
  const dec = new TextDecoder();
  srv.stdout.pipeTo(new WritableStream({ write: (b) => console.log("[local-eml]", dec.decode(b).trimEnd()) }));
  srv.stderr.cancel();
  for (let i = 0; ; i++) {
    try { const r = await vm.fetch("http://localhost:7878/healthz"); if (r.ok) { await r.text(); break; } } catch {}
    if (i > 600) throw new Error("local-eml did not start within 2 minutes");
    await new Promise((r) => setTimeout(r, 200));
  }
  const token = (await vm.exec("cat", ["/tmp/h/.local-eml/session-token"], { user: "root" })).stdout.trim();
  mark("server", "done");

  // Unsaved work: everything lives in this tab, so once the visitor has changed
  // something (imported mail, starred, categorized, deleted...), closing or
  // leaving the page asks first. Browsers show their own wording for this.
  // Requests that only read, or that the app makes on its own when a message
  // is opened (read state, lazy indexing), don't count.
  const NOT_A_CHANGE = [/^\/api\/emails\/[^/]+\/(read|index)$/, /^\/api\/exports\/selection$/,
    /^\/api\/session\//, /^\/api\/jobs\//];
  function isChange(method, path) {
    if (method === "GET" || method === "HEAD" || method === "OPTIONS") return false;
    const p = path.split("?")[0];
    return p.startsWith("/api/") && !NOT_A_CHANGE.some((re) => re.test(p));
  }
  window.addEventListener("beforeunload", (ev) => {
    if (!demo.dirty) return;
    ev.preventDefault();
    ev.returnValue = "";
  });

  // The bridge: requests from the service worker go into the guest.
  const GUEST = "localhost:7878";
  navigator.serviceWorker.addEventListener("message", async (ev) => {
    if (ev.data?.type !== "le-fetch") return;
    const port = ev.ports[0];
    const { path, method, headers, body } = ev.data;
    try {
      const h = new Headers(headers);
      h.set("Authorization", "Bearer " + token);
      if (h.has("Origin")) h.set("Origin", "http://" + GUEST);
      h.delete("Referer");
      const res = await vm.fetch("http://" + GUEST + path, { method, headers: h, body });
      if (res.ok && isChange(method, path)) demo.dirty = true;
      const out = [];
      res.headers.forEach((v, k) => out.push([k, v.replaceAll("http://" + GUEST, location.origin).replaceAll(GUEST, location.host)]));
      const stream = res.body;
      port.postMessage({ status: res.status, statusText: res.statusText, headers: out, body: stream }, stream ? [stream] : []);
    } catch (e) {
      port.postMessage({ error: String(e) });
    }
  });

  mark("ui", "run");
  const reg = await navigator.serviceWorker.register("./sw.js", { scope: "./" });
  await navigator.serviceWorker.ready;
  if (!navigator.serviceWorker.controller) {
    await new Promise((r) => navigator.serviceWorker.addEventListener("controllerchange", r, { once: true }));
  }
  const frame = document.getElementById("app");
  frame.addEventListener("load", () => {
    mark("ui", "done");
    demo.ready = true;
    document.body.classList.add("ready");
    console.log("demo timings", JSON.stringify(timings));
  }, { once: true });
  // Own files: land on the Import page, where the drop zone is.
  const appBase = new URL("./app/", location.href).pathname;
  frame.src = appBase + (mode === "own" ? "import" : "");
  demo.reg = reg;
} catch (e) {
  if (e !== STOP) {
    console.error(e);
    document.getElementById("err").textContent = String(e?.message || e);
    demo.error = String(e);
  }
}
