// Boots unkernel, starts local-eml inside it, and bridges the app's HTTP
// requests from the service worker into the guest.
import { createKernel, checkSupport, MemoryFs } from "/unkernel/web.mjs";

const params = new URLSearchParams(location.search);
const MEM = Number(params.get("mem") || 768);
const t0 = performance.now();
const timings = {};
const demo = (window.__demo = { timings, ready: false });
const stepsEl = document.getElementById("steps");
const bar = document.getElementById("bar");
const steps = {};

function step(id, label) {
  const li = document.createElement("li");
  li.className = "wait";
  li.innerHTML = `<span>${label}</span><span class="t"></span>`;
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
step("kernel", "Start the Linux kernel");
step("download", "Download the app and a sample mailbox");
step("unpack", "Copy them into the VM");
step("server", "Start Local Eml");
step("ui", "Open the app");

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

try {
  const support = await checkSupport();
  if (!support.ok) throw new Error("This browser can't run the demo yet:\n" + support.problems.join("\n"));

  mark("kernel", "run");
  mark("download", "run");
  const files = Promise.all([download("./local-eml-arm64.gz"), download(params.get("seed") === "full" ? "./seed-full.tar.gz" : "./seed-lite.tar.gz")]);
  const payload = new MemoryFs();
  const vm = await createKernel({
    memoryMiB: MEM,
    mounts: { "/opt/demo": payload },
  });
  demo.vm = vm;
  await vm.exec("true");
  mark("kernel", "done");

  const [bin, seed] = await files;
  demo.download = { appWire: bin.wire, appRaw: bin.bytes.length, seedWire: seed.wire, seedRaw: seed.bytes.length };
  mark("download", "done", `${((bin.wire + seed.wire) / 1e6).toFixed(1)} MB`);

  mark("unpack", "run");
  payload.writeFile("/local-eml", bin.bytes);
  payload.writeFile("/seed.tar", seed.bytes);
  const prep = await vm.exec("sh", ["-c",
    "set -e; cp /opt/demo/local-eml /tmp/le; chmod +x /tmp/le; mkdir -p /tmp/h; tar xf /opt/demo/seed.tar -C /tmp/h; du -sh /tmp/h"],
    { user: "root" });
  if (prep.exitCode !== 0) throw new Error("unpack failed: " + prep.stderr);
  mark("unpack", "done");

  mark("server", "run");
  const srv = await vm.spawn("sh", ["-c",
    "HOME=/tmp/h LOCAL_EML_KEYRING=off LOCAL_EML_DEMO=1 exec /tmp/le serve --port 7878 2>&1"], { pty: false, user: "root" });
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
      const out = [];
      res.headers.forEach((v, k) => out.push([k, v.replaceAll("http://" + GUEST, location.origin).replaceAll(GUEST, location.host)]));
      const stream = res.body;
      port.postMessage({ status: res.status, statusText: res.statusText, headers: out, body: stream }, stream ? [stream] : []);
    } catch (e) {
      port.postMessage({ error: String(e) });
    }
  });

  mark("ui", "run");
  const reg = await navigator.serviceWorker.register("/sw.js", { scope: "/" });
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
  frame.src = "/";
  demo.reg = reg;
} catch (e) {
  console.error(e);
  document.getElementById("err").textContent = String(e?.stack || e);
  demo.error = String(e);
}
