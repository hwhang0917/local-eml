// Same requests against native local-eml and local-eml inside unkernel.
// Run after build.sh, with Node 24+: node bench.mjs (needs `npm i unkernel` in out/).
import { createKernel, nodeFs } from "unkernel";
import { spawn, execSync } from "node:child_process";
import { readFileSync, rmSync, mkdirSync, cpSync } from "node:fs";
const OUT = process.env.OUT || new URL("./out", import.meta.url).pathname;
const EPS = ["/api/emails?limit=50", "/api/emails?limit=50&q=invoice", "/api/emails?limit=50&q=" + encodeURIComponent("결제"),
  "/api/emails?limit=50&q=" + encodeURIComponent("from:alex has:attachment"), "/api/stats", "/api/attachments?limit=50", "/api/emails/SHA", "/api/emails/SHA/html"];
async function run(fetchFn, H, label) {
  const out = {};
  const list = await (await fetchFn("/api/emails?limit=1&q=" + encodeURIComponent("Invoice INV-74"), { headers: H })).json();
  const sha = list.items[0].sha256 || list.items[0].sha;
  for (const ep0 of EPS) { const ep = ep0.replace("SHA", sha); const ts = [];
    for (let i = 0; i < 5; i++) { const a = performance.now(); const r = await fetchFn(ep, { headers: H }); await r.arrayBuffer(); ts.push(performance.now() - a); }
    ts.sort((a,b)=>a-b); out[ep0] = +ts[2].toFixed(1); }
  console.log(label, JSON.stringify(out)); return out;
}
async function importZip(fetchFn, H, zip) {
  const fd = new FormData(); fd.append("file", new Blob([zip]), "eml.zip");
  const a = performance.now();
  const { import_id } = await (await fetchFn("/api/imports", { method: "POST", headers: H, body: fd })).json();
  for (;;) { const j = await (await fetchFn("/api/imports/" + import_id, { headers: H })).json();
    if (["done","completed","failed","error","finished"].includes(j.status || j.state)) return { ms: performance.now() - a, j: JSON.stringify(j).slice(0, 200) };
    await new Promise(r => setTimeout(r, 100)); }
}
const zip = readFileSync(OUT + "/seed/eml.zip");
// native
rmSync("/tmp/nh", { recursive: true, force: true }); mkdirSync("/tmp/nh"); cpSync(OUT + "/home-full/.local-eml", "/tmp/nh/.local-eml", { recursive: true });
const p = spawn(OUT + "/bin/local-eml-native", ["serve", "--port", "7979"], { env: { ...process.env, HOME: "/tmp/nh", LOCAL_EML_KEYRING: "off" }, stdio: "ignore" });
await new Promise(r => setTimeout(r, 1500));
const ntok = readFileSync("/tmp/nh/.local-eml/session-token", "utf8").trim();
const nf = (u, i) => fetch("http://127.0.0.1:7979" + u, i);
const native = await run(nf, { Authorization: "Bearer " + ntok }, "native");
rmSync("/tmp/nh2", { recursive: true, force: true }); mkdirSync("/tmp/nh2");
const p2 = spawn(OUT + "/bin/local-eml-native", ["serve", "--port", "7980"], { env: { ...process.env, HOME: "/tmp/nh2", LOCAL_EML_KEYRING: "off" }, stdio: "ignore" });
await new Promise(r => setTimeout(r, 1500));
const ntok2 = readFileSync("/tmp/nh2/.local-eml/session-token", "utf8").trim();
console.log("native import", JSON.stringify(await importZip((u, i) => fetch("http://127.0.0.1:7980" + u, i), { Authorization: "Bearer " + ntok2 }, zip)));
p.kill(); p2.kill();
// guest
const vm = await createKernel({ memoryMiB: 1024, mounts: { "/opt/le": nodeFs(OUT + "/bin"), "/opt/seed": nodeFs(OUT + "/home-full") } });
await vm.exec("sh", ["-c", "cp /opt/le/local-eml-arm64 /tmp/le; mkdir -p /tmp/h /tmp/h2; cp -a /opt/seed/.local-eml /tmp/h/"], { user: "root" });
vm.spawn("sh", ["-c", "HOME=/tmp/h LOCAL_EML_KEYRING=off /tmp/le serve --port 7878 >/dev/null 2>&1"], { pty: false, user: "root" });
vm.spawn("sh", ["-c", "HOME=/tmp/h2 LOCAL_EML_KEYRING=off /tmp/le serve --port 7879 >/dev/null 2>&1"], { pty: false, user: "root" });
for (;;) { try { const r = await vm.fetch("http://localhost:7879/healthz"); if (r.ok) break; } catch {} await new Promise(r => setTimeout(r, 200)); }
await new Promise(r => setTimeout(r, 500));
const gtok = (await vm.exec("cat", ["/tmp/h/.local-eml/session-token"], { user: "root" })).stdout.trim();
const gtok2 = (await vm.exec("cat", ["/tmp/h2/.local-eml/session-token"], { user: "root" })).stdout.trim();
const guest = await run((u, i) => vm.fetch("http://localhost:7878" + u, i), { Authorization: "Bearer " + gtok }, "guest");
console.log("guest import", JSON.stringify(await importZip((u, i) => vm.fetch("http://localhost:7879" + u, i), { Authorization: "Bearer " + gtok2 }, zip)));
console.log("rss MB", (process.memoryUsage().rss / 1e6).toFixed(0));
console.log((await vm.exec("sh", ["-c", "free -m; ps -o pid,rss,args | grep le"], { user: "root" })).stdout);
process.exit(0);
