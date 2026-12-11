// The web version of Local Eml: the same app as the demo, running inside
// unkernel, but its library lives on a disk kept in the browser's own storage
// (OPFS), so mail, stars, categories and settings are still there next visit.
//
// Before anything is stored the visitor sees a warning: browsers can delete
// site data, so this is a convenience copy, not a safe place for an archive.
//
// The unkernel files and the app binary are shared with the demo (../demo/),
// and saved in the browser after the first visit (../demo/cache.js), so a
// visitor who tried the demo has them already. unkernel is
// imported only after the phone check, so a phone downloads nothing else.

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
// The disk grows on demand up to this size; only what is used is stored.
const DISK_BYTES = 8 * 1024 ** 3;
const HOME = "/data/local-eml";
const t0 = performance.now();
const timings = {};
const webapp = (window.__webapp = { timings, ready: false });

// --- page text (en, ko, ja, zh-CN) ---
const TEXT = {
  en: {
    title: "Local Eml web version", beta: "BETA",
    sub: "The real app, running inside this browser tab. Your mail never leaves this device, and it is still here next time you open this page in this browser on this computer.",
    warnTitle: "Your data can be lost in the web version",
    warnLocal: "Your mail stays only in this browser on this computer. Opening this page in another browser or on another computer starts with an empty library: nothing is synced or uploaded.",
    warnIntro: "It is saved inside the browser, not in a file you control, and the browser may delete it without asking, for example when:",
    warnClear: "you clear browsing data, cookies or site data",
    warnPrivate: "you use a private or incognito window (everything is gone when it closes)",
    warnDisk: "your computer runs low on disk space",
    warnSafari: "you use Safari and don't open this page for 7 days",
    warnBeta: "the web version is a beta, and a future update may not be able to read what an older one saved",
    warnAdvice: "Export a copy now and then (Export page), and use the downloaded app for mail you can't afford to lose.",
    moveGuide: "How to move to the desktop app later",
    importNote: "Importing here is slower than the desktop app, so it suits up to a few hundred MB of mail.",
    stored: (mb) => `Saved in this browser now: about ${mb} MB.`,
    go: "I understand, open the app",
    kernel: "Start the Linux computer", download: "Download the app", disk: "Open your saved library",
    server: "Start Local Eml", ui: "Open the app",
    unsupported: "This browser can't run the web version yet. It needs a recent Chrome or Edge (WebAssembly JSPI).",
    noStorage: "This browser won't let the page save anything (a private window does this), so the web version can't keep your mail here. Try the demo instead, which doesn't save anything:",
    othertab: "Local Eml is already open in another tab of this browser. Only one tab can use your saved library at a time, so switch to that tab, or close it and reload this one.",
    download_app: "Download the app instead",
    credit: "Runs on", notices: "third-party notices",
    mobile: "The web version only works on a computer (PC or Mac). Open this page in Chrome or Edge on a computer. Nothing was downloaded on this device.",
    copy: "Copy link", copied: "Link copied",
    cached: "saved copy",
  },
  ko: {
    title: "Local Eml 웹 버전", beta: "베타",
    sub: "이 브라우저 탭 안에서 실제 앱이 실행됩니다. 메일은 이 기기를 떠나지 않으며, 이 컴퓨터의 이 브라우저에서 다시 열면 그대로 남아 있습니다.",
    warnTitle: "웹 버전에서는 데이터가 사라질 수 있습니다",
    warnLocal: "메일은 이 컴퓨터의 이 브라우저에만 남습니다. 다른 브라우저나 다른 컴퓨터에서 이 페이지를 열면 빈 라이브러리로 시작합니다. 동기화되거나 업로드되는 것은 없습니다.",
    warnIntro: "메일은 직접 관리하는 파일이 아니라 브라우저 안에 저장되며, 브라우저는 예를 들어 다음과 같은 경우 묻지 않고 지울 수 있습니다.",
    warnClear: "인터넷 사용 기록, 쿠키 또는 사이트 데이터를 지울 때",
    warnPrivate: "시크릿 창(비공개 창)을 쓸 때 (창을 닫으면 모두 사라집니다)",
    warnDisk: "컴퓨터의 디스크 공간이 부족할 때",
    warnSafari: "Safari에서 7일 동안 이 페이지를 열지 않을 때",
    warnBeta: "웹 버전은 베타라서, 나중 업데이트가 이전 버전이 저장한 데이터를 읽지 못할 수도 있을 때",
    warnAdvice: "가끔 사본을 내보내 두고(내보내기 화면), 잃으면 안 되는 메일은 내려받은 앱을 사용하세요.",
    moveGuide: "나중에 데스크톱 앱으로 옮기는 방법",
    importNote: "여기서 가져오기는 데스크톱 앱보다 느려서, 수백 MB 정도까지의 메일에 알맞습니다.",
    stored: (mb) => `지금 이 브라우저에 저장된 양: 약 ${mb}MB`,
    go: "이해했습니다. 앱 열기",
    kernel: "리눅스 컴퓨터 켜기", download: "앱 내려받기", disk: "저장된 라이브러리 열기",
    server: "Local Eml 시작", ui: "앱 열기",
    unsupported: "이 브라우저에서는 아직 웹 버전을 실행할 수 없습니다. 최신 Chrome이나 Edge가 필요합니다(WebAssembly JSPI).",
    noStorage: "이 브라우저는 페이지가 데이터를 저장하지 못하게 합니다(시크릿 창이 그렇습니다). 그래서 웹 버전이 메일을 보관할 수 없습니다. 아무것도 저장하지 않는 데모를 대신 사용해 보세요.",
    othertab: "Local Eml이 이 브라우저의 다른 탭에서 이미 열려 있습니다. 저장된 라이브러리는 한 번에 한 탭에서만 쓸 수 있으니, 그 탭으로 가거나 그 탭을 닫고 이 탭을 새로 고치세요.",
    download_app: "대신 앱 내려받기",
    credit: "사용한 기술:", notices: "서드파티 고지",
    mobile: "웹 버전은 컴퓨터(PC, Mac)에서만 작동합니다. 컴퓨터의 Chrome이나 Edge에서 이 페이지를 열어 주세요. 이 기기에는 아무것도 내려받지 않았습니다.",
    copy: "링크 복사", copied: "링크를 복사했습니다",
    cached: "저장된 사본",
  },
  ja: {
    title: "Local Eml Web版", beta: "ベータ",
    sub: "このブラウザのタブの中で本物のアプリが動きます。メールはこの端末から出ることはなく、このパソコンのこのブラウザで次に開いたときもそのまま残っています。",
    warnTitle: "Web版ではデータが失われることがあります",
    warnLocal: "メールはこのパソコンのこのブラウザにだけ残ります。別のブラウザや別のパソコンでこのページを開くと、空のライブラリから始まります。同期やアップロードは一切ありません。",
    warnIntro: "メールは自分で管理するファイルではなくブラウザの中に保存され、ブラウザは、たとえば次のような場合に確認なしで削除することがあります。",
    warnClear: "閲覧履歴、Cookie、サイトデータを消去したとき",
    warnPrivate: "プライベートウィンドウ（シークレットモード）を使っているとき（閉じるとすべて消えます）",
    warnDisk: "パソコンのディスク容量が少なくなったとき",
    warnSafari: "Safariで7日間このページを開かなかったとき",
    warnBeta: "Web版はベータ版のため、今後の更新で以前のバージョンが保存したデータを読めなくなる可能性があるとき",
    warnAdvice: "ときどきコピーをエクスポートし（エクスポート画面）、失いたくないメールにはダウンロード版のアプリを使ってください。",
    moveGuide: "あとでデスクトップアプリに移す方法",
    importNote: "ここでのインポートはデスクトップアプリより遅いため、数百MBまでのメールに向いています。",
    stored: (mb) => `現在このブラウザに保存されている量：約${mb}MB`,
    go: "理解しました。アプリを開く",
    kernel: "Linuxコンピューターを起動", download: "アプリをダウンロード", disk: "保存したライブラリを開く",
    server: "Local Emlを起動", ui: "アプリを開く",
    unsupported: "このブラウザではまだWeb版を動かせません。最新のChromeかEdgeが必要です（WebAssembly JSPI）。",
    noStorage: "このブラウザはページによる保存を許可していません（プライベートウィンドウではこうなります）。そのため、Web版はここにメールを保存できません。何も保存しないデモを代わりにお試しください。",
    othertab: "Local Emlはこのブラウザの別のタブですでに開いています。保存したライブラリは一度に1つのタブでしか使えないため、そのタブに切り替えるか、そのタブを閉じてからこのタブを再読み込みしてください。",
    download_app: "代わりにアプリをダウンロード",
    credit: "使用技術:", notices: "サードパーティの表示",
    mobile: "Web版はパソコン（PC・Mac）でのみ動きます。パソコンのChromeかEdgeでこのページを開いてください。この端末には何もダウンロードしていません。",
    copy: "リンクをコピー", copied: "リンクをコピーしました",
    cached: "保存済みのコピー",
  },
  "zh-CN": {
    title: "Local Eml 网页版", beta: "测试版",
    sub: "真正的应用，就运行在这个浏览器标签页中。你的邮件绝不会离开这台设备，下次在这台电脑的这个浏览器中打开此页面时，它们仍然在这里。",
    warnTitle: "网页版中的数据可能会丢失",
    warnLocal: "你的邮件只保留在这台电脑的这个浏览器中。在其他浏览器或其他电脑上打开此页面，会从空的邮件库开始：不会同步或上传任何内容。",
    warnIntro: "邮件保存在浏览器内部，而不是你能掌控的文件里，浏览器可能不经询问就将其删除，例如当：",
    warnClear: "你清除浏览数据、Cookie 或网站数据时",
    warnPrivate: "你使用无痕窗口或隐私窗口时（窗口关闭后一切都会消失）",
    warnDisk: "电脑的磁盘空间不足时",
    warnSafari: "你使用 Safari 且 7 天没有打开此页面时",
    warnBeta: "网页版仍是测试版，今后的更新可能无法读取旧版本保存的内容",
    warnAdvice: "请不时导出一份副本（“导出”页面），不能丢失的邮件请使用下载版应用。",
    moveGuide: "以后如何迁移到桌面应用",
    importNote: "这里的导入比桌面应用慢，适合几百 MB 以内的邮件。",
    stored: (mb) => `目前保存在此浏览器中：约 ${mb} MB。`,
    go: "我已了解，打开应用",
    kernel: "启动 Linux 电脑", download: "下载应用", disk: "打开已保存的邮件库",
    server: "启动 Local Eml", ui: "打开应用",
    unsupported: "此浏览器暂时无法运行网页版。需要较新版本的 Chrome 或 Edge（WebAssembly JSPI）。",
    noStorage: "此浏览器不允许页面保存任何内容（无痕窗口就是这样），所以网页版无法在这里保留你的邮件。请改用不保存任何内容的演示：",
    othertab: "Local Eml 已在此浏览器的另一个标签页中打开。同一时间只有一个标签页可以使用已保存的邮件库，请切换到那个标签页，或关闭它并重新加载此页面。",
    download_app: "改为下载应用",
    credit: "运行于", notices: "第三方声明",
    mobile: "网页版只能在电脑（PC 或 Mac）上运行。请在电脑的 Chrome 或 Edge 中打开此页面。这台设备上没有下载任何内容。",
    copy: "复制链接", copied: "链接已复制",
    cached: "已保存的副本",
  },
};
// The page shares its origin with the landing page, the demo and the app, so
// it reads their saved choices too: the app's "locale", then the landing page's.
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
  try { localStorage.setItem("locale", l); } catch {}
}
let lang = detectLang();
let T = TEXT[lang];
let storedMB = null;
function applyLang(next) {
  lang = next;
  T = TEXT[lang];
  document.documentElement.lang = lang;
  for (const el of document.querySelectorAll("[data-t]")) {
    const v = T[el.dataset.t];
    if (typeof v === "string") el.textContent = v;
  }
  for (const li of document.querySelectorAll("#steps li")) li.firstElementChild.textContent = T[li.dataset.step];
  for (const b of document.querySelectorAll(".lang button")) b.setAttribute("aria-pressed", String(b.dataset.lang === lang));
  document.getElementById("stored").textContent = storedMB ? T.stored(storedMB) : "";
  // The docs keep translated pages under /ko/, /ja/ and /zh/; English is the root.
  const docsLang = { ko: "ko/", ja: "ja/", "zh-CN": "zh/" }[lang] || "";
  const move = document.getElementById("move");
  if (move) move.href = `https://local-eml.runfridge.dev/docs/${docsLang}web-version#web-to-desktop`;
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
if (params.get("lang") === lang) saveLang(lang);

// --- progress list ---
const stepsEl = document.getElementById("steps");
const bar = document.getElementById("bar");
const steps = {};
for (const id of ["kernel", "download", "disk", "server", "ui"]) {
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

// The app binary: the copy saved on an earlier visit, else a download with
// progress (see ../demo/cache.js). Gunzipped natively in the browser.
const progress = { got: 0, total: 0 };
let appCached = false;
async function download(saved, name) {
  const { res, cached, stored } = await cachedFetch(saved, name);
  if (!res.ok) throw new Error(`${name}: HTTP ${res.status}`);
  appCached = cached;
  progress.total += Number(res.headers.get("content-length") || 0);
  const counted = res.body.pipeThrough(new TransformStream({
    transform(c, out) {
      progress.got += c.byteLength;
      if (progress.total) bar.value = Math.round((progress.got / progress.total) * 100);
      mark("download", "run", `${(progress.got / 1e6).toFixed(1)} / ${(progress.total / 1e6).toFixed(1)} MB`);
      out.enqueue(c);
    },
  }));
  const bytes = new Uint8Array(await new Response(counted.pipeThrough(new DecompressionStream("gzip"))).arrayBuffer());
  await stored;
  return bytes;
}

const STOP = Symbol("stop");
// Same rule as the demo and the app (web/src/lib/mobile.ts): by user agent,
// not window size. iPadOS says "Macintosh" but has a touch screen.
function isMobile() {
  if (params.get("force") === "1") return false;
  const ua = navigator.userAgent || "";
  return navigator.userAgentData?.mobile === true ||
    /Android|iPhone|iPad|iPod|Mobile|Silk|Kindle/i.test(ua) ||
    (/Macintosh/.test(ua) && navigator.maxTouchPoints > 1);
}
let createKernel, checkSupport, MemoryFs, dataDiskInfo, opfsAvailable, openDownloads, cachedFetch;
document.getElementById("copy").addEventListener("click", async (ev) => {
  const u = new URL(location.href);
  u.searchParams.delete("force");
  try {
    if (navigator.share) await navigator.share({ title: document.title, url: u.href });
    else { await navigator.clipboard.writeText(u.href); ev.target.textContent = T.copied; }
  } catch {}
});
function showError(msg, link) {
  const el = document.getElementById("err");
  el.textContent = msg;
  if (link) {
    const a = document.createElement("a");
    a.href = link;
    a.textContent = " " + new URL(link, location.href).pathname;
    el.append(a);
  }
}

// Only one tab may use the saved library: the disk can be open in one place
// only, and the service worker hands the app's requests to one page. A Web
// Lock held for the life of the tab says whether another tab has it.
function withTabLock(fn) {
  if (!navigator.locks) return fn();
  return navigator.locks.request("local-eml-webapp", { ifAvailable: true }, async (lock) => {
    if (!lock) {
      document.body.className = "othertab";
      webapp.otherTab = true;
      return;
    }
    await fn();
    await new Promise(() => {}); // keep the lock until the tab closes
  });
}

async function start() {
  if (isMobile()) {
    document.body.className = "mobile";
    webapp.mobile = true;
    throw STOP;
  }
  ({ createKernel, checkSupport, MemoryFs, dataDiskInfo, opfsAvailable } = await import("../demo/unkernel/web.mjs"));
  ({ openDownloads, cachedFetch } = await import("../demo/cache.js"));
  const support = await checkSupport();
  if (!support.ok) {
    document.body.className = "unsupported";
    throw new Error(T.unsupported + "\n" + support.problems.join("\n"));
  }
  if (!(await opfsAvailable())) {
    document.body.className = "unsupported";
    webapp.noStorage = true;
    showError(T.noStorage, "../demo/");
    throw STOP;
  }

  // The splash: what is saved so far, and why it may not stay. The app and
  // kernel downloads start meanwhile (saved after the first visit).
  const info = await dataDiskInfo({ backend: "opfs", bytes: true }).catch(() => null);
  webapp.saved = info;
  if (info?.complete && info.bytes) {
    storedMB = Math.max(1, Math.round(info.bytes / 1e6));
    applyLang(lang);
  }
  const saved = await openDownloads();
  const app = download(saved, "local-eml-arm64.gz");
  app.catch(() => {});
  const kernel = cachedFetch(saved, "unkernel/unkernel.wasm");
  kernel.catch(() => {});
  // The warning comes back a week after it was last accepted, and whenever
  // the browser's site data is gone (the date goes with the library), so a
  // new browser, a private window or a wiped library always sees it.
  if (params.get("ack") !== "1" && !window.__warnedRecently) {
    const go = document.getElementById("go");
    go.focus();
    await new Promise((resolve) => go.addEventListener("click", resolve, { once: true }));
    try { localStorage.setItem("webapp-warned-at", String(Date.now())); } catch {}
  }
  webapp.warned = !window.__warnedRecently;
  document.body.classList.remove("splash");
  // Ask the browser to keep this site's storage unless the visitor deletes
  // it. Chrome and Edge decide on their own (no prompt), Firefox asks.
  webapp.persisted = await navigator.storage.persist?.().catch(() => false);

  mark("kernel", "run");
  mark("download", "run");
  const payload = new MemoryFs();
  let vm;
  const k = await kernel;
  webapp.cached = { kernel: k.cached };
  try {
    vm = await createKernel({
      kernel: k.res,
      memoryMiB: MEM,
      worker: true, // the OPFS disk needs a dedicated worker
      disks: [{ kind: "data", template: "bundled", backend: "opfs", size: DISK_BYTES }],
      mounts: { "/opt/webapp": payload },
    });
  } catch (e) {
    if (e?.name === "DiskInUseError") {
      document.body.className = "othertab";
      webapp.otherTab = true;
      throw STOP;
    }
    throw e;
  }
  webapp.vm = vm;
  await vm.exec("true");
  await k.stored;
  mark("kernel", "done");

  const bin = await app;
  webapp.cached.app = appCached;
  bar.value = 100;
  mark("download", "done", appCached ? T.cached : "");

  // The binary stays in memory (/tmp) and comes from the browser's cache on
  // each visit; the library and big uploads (TMPDIR) go to the saved disk.
  mark("disk", "run");
  payload.writeFile("/local-eml", bin);
  const prep = await vm.exec("sh", ["-c",
    `set -e; cp /opt/webapp/local-eml /tmp/le; chmod +x /tmp/le; mkdir -p ${HOME}/tmp; rm -rf ${HOME}/tmp/*`],
    { user: "root" });
  if (prep.exitCode !== 0) throw new Error("prepare failed: " + prep.stderr);
  payload.rm("/local-eml");
  mark("disk", "done");

  mark("server", "run");
  const srv = await vm.spawn("sh", ["-c",
    `HOME=${HOME} TMPDIR=${HOME}/tmp LOCAL_EML_KEYRING=off LOCAL_EML_DEMO=app exec /tmp/le serve --port 7878 2>&1`],
    { pty: false, user: "root" });
  const dec = new TextDecoder();
  srv.stdout.pipeTo(new WritableStream({ write: (b) => console.log("[local-eml]", dec.decode(b).trimEnd()) }));
  srv.stderr.cancel();
  for (let i = 0; ; i++) {
    try { const r = await vm.fetch("http://localhost:7878/healthz"); if (r.ok) { await r.text(); break; } } catch {}
    if (i > 600) throw new Error("local-eml did not start within 2 minutes");
    await new Promise((r) => setTimeout(r, 200));
  }
  const token = (await vm.exec("cat", [HOME + "/.local-eml/session-token"], { user: "root" })).stdout.trim();
  mark("server", "done");

  // The bridge: requests from the service worker go into the guest (see the
  // demo's boot.js for the details).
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
      const out = [];
      res.headers.forEach((v, k) => out.push([k, v.replaceAll("http://" + GUEST, location.origin).replaceAll(GUEST, location.host)]));
      const stream = res.body;
      port.postMessage({ status: res.status, statusText: res.statusText, headers: out, body: stream }, stream ? [stream] : []);
    } catch (e) {
      port.postMessage({ error: String(e) });
    }
  });

  // Every commit is synced (LOCAL_EML_DEMO=app), so closing the tab is safe;
  // this only pushes the rest of the guest's writes out sooner.
  document.addEventListener("visibilitychange", () => { if (document.hidden) vm.sync?.(); });

  mark("ui", "run");
  await navigator.serviceWorker.register("./sw.js", { scope: "./" });
  await navigator.serviceWorker.ready;
  if (!navigator.serviceWorker.controller) {
    await new Promise((r) => navigator.serviceWorker.addEventListener("controllerchange", r, { once: true }));
  }
  const frame = document.getElementById("app");
  frame.addEventListener("load", () => {
    mark("ui", "done");
    webapp.ready = true;
    document.body.classList.add("ready");
    console.log("web app timings", JSON.stringify(timings));
  }, { once: true });
  frame.src = new URL("./app/", location.href).pathname;
}

withTabLock(() => start().catch((e) => {
  if (e === STOP) return;
  console.error(e);
  showError(String(e?.message || e));
  webapp.error = String(e);
}));
