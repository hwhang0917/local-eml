// Tiny static server for the demo: correct MIME types, gzip for wasm/js, and
// the .gz payloads sent as-is (the page gunzips them itself).
import http from "node:http";
import { createReadStream, statSync, readFileSync } from "node:fs";
import { gzipSync } from "node:zlib";
const gz = new Map();
import { extname, join, normalize } from "node:path";
const root = new URL(".", import.meta.url).pathname;
const types = { ".html": "text/html", ".js": "text/javascript", ".mjs": "text/javascript", ".wasm": "application/wasm", ".gz": "application/gzip", ".css": "text/css", ".json": "application/json" };
http.createServer((req, res) => {
  let p = decodeURIComponent(new URL(req.url, "http://x").pathname);
  // The app itself lives at "/" behind the service worker; a direct visit
  // there (before the worker is installed) goes to the demo's boot page.
  if (p === "/" || p === "/index.html") { res.writeHead(302, { Location: "/demo/" }); return res.end(); }
  // Under /demo/app/ the service worker answers; reaching here means it is
  // not installed yet (a reload of a deep link), so start from the demo page.
  if (p.startsWith("/demo/app/")) { res.writeHead(302, { Location: "/demo/" }); return res.end(); }
  if (p.startsWith("/app/app/")) { res.writeHead(302, { Location: "/app/" }); return res.end(); }
  if (p.endsWith("/")) p += "index.html";
  const f = join(root, normalize(p));
  try {
    const st = statSync(f);
    if (st.isDirectory()) { res.writeHead(302, { Location: p + "/" }); return res.end(); }
    if (/\.(wasm|mjs|js|html)$/.test(f) && /gzip/.test(req.headers["accept-encoding"] || "")) {
      // Keyed on the modification time, so an edited page is served fresh.
      const key = f + ":" + st.mtimeMs;
      if (!gz.has(key)) gz.set(key, gzipSync(readFileSync(f), { level: 9 }));
      const b = gz.get(key);
      res.writeHead(200, { "Content-Type": types[extname(f)] || "application/octet-stream", "Content-Encoding": "gzip", "Content-Length": b.length, "Cache-Control": "no-cache" });
      return res.end(b);
    }
    res.writeHead(200, { "Content-Type": types[extname(f)] || "application/octet-stream", "Content-Length": st.size, "Cache-Control": "no-cache" });
    createReadStream(f).on("error", () => res.destroy()).pipe(res);
  } catch { res.writeHead(404); res.end("not found"); }
}).listen(Number(process.env.PORT || 8080), "127.0.0.1", () => console.log("demo on http://127.0.0.1:" + (process.env.PORT || 8080) + "/demo/"));
