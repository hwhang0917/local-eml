// Boots unkernel, starts local-eml inside it, and bridges the app's HTTP
// requests from the service worker into the guest.
//
// Two ways in: "sample" loads a pre-imported fictional mailbox, "own" starts
// with an empty library so visitors can open their own .eml/.mbox/.pst files.
// Either way everything stays in this tab and is gone when it closes.
import { createKernel, checkSupport, MemoryFs } from "./unkernel/web.mjs";

const params = new URLSearchParams(location.search);
const MEM = Number(params.get("mem") || 768);
const t0 = performance.now();
const timings = {};
const demo = (window.__demo = { timings, ready: false, dirty: false });

// --- page text (en, ko, ja) ---
const TEXT = {
  en: {
    title: "Local Eml in your browser",
    sub: "A small Linux computer starts inside this tab and runs the real app. Nothing is uploaded, and everything is gone when you close the tab.",
    sample: "Try with sample mail", sampleHint: "About 30 MB. A fictional mailbox to click around in.",
    own: "Open my own files", ownHint: "About 30 MB. Start empty and open your .eml, .mbox, .pst or .zip files. They never leave this device.",
    ownNote: "Importing here is slower than the desktop app, so it suits up to a few hundred MB of mail.",
    kernel: "Start the Linux computer", download: "Download the app", unpack: "Prepare the library",
    server: "Start Local Eml", ui: "Open the app",
    unsupported: "This browser can't run the demo yet. It needs a recent Chrome or Edge (WebAssembly JSPI).",
    download_app: "Download the app instead",
    credit: "Runs on", notices: "third-party notices",
    mobile: "Local Eml is made for computers, and so is this demo. Open this page in Chrome or Edge on a computer to try it.",
    copy: "Copy link", copied: "Link copied",
  },
  ko: {
    title: "브라우저에서 바로 쓰는 Local Eml",
    sub: "이 탭 안에서 작은 리눅스 컴퓨터가 켜지고 실제 앱이 실행됩니다. 아무것도 업로드되지 않으며, 탭을 닫으면 모두 사라집니다.",
    sample: "예시 메일로 체험하기", sampleHint: "약 30MB. 둘러보기 좋은 가상의 메일함입니다.",
    own: "내 파일 열기", ownHint: "약 30MB. 빈 라이브러리에서 시작해 .eml, .mbox, .pst, .zip 파일을 엽니다. 파일은 이 기기를 떠나지 않습니다.",
    ownNote: "여기서 가져오기는 데스크톱 앱보다 느려서, 수백 MB 정도까지의 메일에 알맞습니다.",
    kernel: "리눅스 컴퓨터 켜기", download: "앱 내려받기", unpack: "라이브러리 준비",
    server: "Local Eml 시작", ui: "앱 열기",
    unsupported: "이 브라우저에서는 아직 데모를 실행할 수 없습니다. 최신 Chrome이나 Edge가 필요합니다(WebAssembly JSPI).",
    download_app: "대신 앱 내려받기",
    credit: "사용한 기술:", notices: "서드파티 고지",
    mobile: "Local Eml은 컴퓨터용 앱이라 이 데모도 컴퓨터에서만 열립니다. 컴퓨터의 Chrome이나 Edge에서 이 페이지를 열어 주세요.",
    copy: "링크 복사", copied: "링크를 복사했습니다",
  },
  ja: {
    title: "ブラウザで動くLocal Eml",
    sub: "このタブの中で小さなLinuxコンピューターが起動し、本物のアプリが動きます。何もアップロードされず、タブを閉じるとすべて消えます。",
    sample: "サンプルのメールで試す", sampleHint: "約30MB。自由に触れる架空のメールボックスです。",
    own: "自分のファイルを開く", ownHint: "約30MB。空のライブラリから始めて、.eml、.mbox、.pst、.zipファイルを開けます。ファイルはこの端末から出ません。",
    ownNote: "ここでのインポートはデスクトップアプリより遅いため、数百MBまでのメールに向いています。",
    kernel: "Linuxコンピューターを起動", download: "アプリをダウンロード", unpack: "ライブラリを準備",
    server: "Local Emlを起動", ui: "アプリを開く",
    unsupported: "このブラウザではまだデモを動かせません。最新のChromeかEdgeが必要です（WebAssembly JSPI）。",
    download_app: "代わりにアプリをダウンロード",
    credit: "使用技術:", notices: "サードパーティの表示",
    mobile: "Local Emlはパソコン向けのアプリなので、このデモもパソコンでのみ動きます。パソコンのChromeかEdgeでこのページを開いてください。",
    copy: "リンクをコピー", copied: "リンクをコピーしました",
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
  return picks.find((l) => l && TEXT[l]) || "en";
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

// Download a .gz with progress, gunzip natively in the browser.
const progress = { got: 0, total: 0 };
function updateBar() {
  if (progress.total) bar.value = Math.round((progress.got / progress.total) * 100);
  mark("download", "run", `${(progress.got / 1e6).toFixed(1)} / ${(progress.total / 1e6).toFixed(1)} MB`);
}
async function download(url) {
  const res = await fetch(url);
  if (!res.ok) throw new Error(`${url}: HTTP ${res.status}`);
  const len = Number(res.headers.get("content-length") || 0);
  progress.total += len;
  const counted = res.body.pipeThrough(
    new TransformStream({ transform(c, out) { progress.got += c.byteLength; updateBar(); out.enqueue(c); } }),
  );
  const raw = await new Response(counted.pipeThrough(new DecompressionStream("gzip"))).arrayBuffer();
  return { bytes: new Uint8Array(raw), wire: len };
}

// The visitor picks sample mail or their own files; ?start= skips the question.
function choose() {
  const preset = params.get("start");
  if (preset === "sample" || preset === "own") return Promise.resolve(preset);
  document.body.classList.add("choosing");
  return new Promise((resolve) => {
    for (const b of document.querySelectorAll("[data-start]")) {
      b.addEventListener("click", () => resolve(b.dataset.start), { once: true });
    }
  });
}

// Phones and tablets: the app itself needs a computer-sized window (640 px
// and up) and a mouse, and the demo needs about 30 MB and 500 MB of memory,
// so stop here before downloading anything. ?force=1 skips the check.
const STOP = Symbol("stop");
function isMobile() {
  const touchOnly = matchMedia("(hover: none) and (pointer: coarse)").matches;
  const smallScreen = Math.min(screen.width, screen.height) < 640;
  return (touchOnly || smallScreen) && params.get("force") !== "1";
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
  const support = await checkSupport();
  if (!support.ok) {
    document.body.classList.add("unsupported");
    throw new Error(T.unsupported + "\n" + support.problems.join("\n"));
  }

  // Start the kernel and the app download right away; they don't depend on
  // the choice, so the wait after a click is shorter.
  mark("kernel", "run");
  mark("download", "run");
  const app = download("./local-eml-arm64.gz");
  const payload = new MemoryFs();
  const booting = createKernel({ memoryMiB: MEM, mounts: { "/opt/demo": payload } });
  booting.then(() => mark("kernel", "done"));

  const mode = await choose();
  demo.mode = mode;
  document.body.classList.remove("choosing");
  const seedUrl = params.get("seed") === "full" ? "./seed-full.tar.gz" : "./seed-lite.tar.gz";
  const seed = mode === "sample" ? download(seedUrl) : Promise.resolve(null);

  const vm = await booting;
  demo.vm = vm;
  await vm.exec("true");

  const [bin, seedFile] = await Promise.all([app, seed]);
  demo.download = { appWire: bin.wire, appRaw: bin.bytes.length, seedWire: seedFile?.wire ?? 0 };
  mark("download", "done", `${((bin.wire + (seedFile?.wire ?? 0)) / 1e6).toFixed(1)} MB`);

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
