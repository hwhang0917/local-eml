// Tiny static server for the demo (correct MIME types, no compression of .gz).
import http from "node:http";
import { createReadStream, statSync, readFileSync } from "node:fs";
import { gzipSync } from "node:zlib";
const gz = new Map();
import { extname, join, normalize } from "node:path";
const root = new URL(".", import.meta.url).pathname;
const types = { ".html": "text/html", ".js": "text/javascript", ".mjs": "text/javascript", ".wasm": "application/wasm", ".gz": "application/gzip", ".css": "text/css" };
http.createServer((req, res) => {
  let p = decodeURIComponent(new URL(req.url, "http://x").pathname);
  if (p.endsWith("/")) p += "index.html";
  const f = join(root, normalize(p));
  try {
    const st = statSync(f);
    if (/\.(wasm|mjs|js|html)$/.test(f) && /gzip/.test(req.headers["accept-encoding"] || "")) {
      if (!gz.has(f)) gz.set(f, gzipSync(readFileSync(f), { level: 9 }));
      const b = gz.get(f);
      res.writeHead(200, { "Content-Type": types[extname(f)] || "application/octet-stream", "Content-Encoding": "gzip", "Content-Length": b.length, "Cache-Control": "no-cache" });
      return res.end(b);
    }
    res.writeHead(200, { "Content-Type": types[extname(f)] || "application/octet-stream", "Content-Length": st.size, "Cache-Control": "no-cache" });
    createReadStream(f).pipe(res);
  } catch { res.writeHead(404); res.end("not found"); }
}).listen(Number(process.env.PORT || 8080), "127.0.0.1", () => console.log("demo on http://127.0.0.1:" + (process.env.PORT || 8080) + "/demo/"));
