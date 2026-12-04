// Service worker for the local-eml in-browser demo.
//
// The app's web UI expects a real HTTP server. In the browser there is no port
// to listen on, so this worker catches the app's requests and hands them to
// the demo page, which owns the unkernel VM and replays each one against
// local-eml inside the guest with vm.fetch().
//
// Layout, relative to this worker's scope (e.g. /local-eml/demo/):
//   <scope>              the demo page itself, its scripts and downloads
//   <scope>app/...       the app; "<scope>app/x" is "/x" inside the VM
// The app also fetches root paths such as /api/... and /assets/...; those
// come through here too while the requesting page is the app.
const SCOPE = new URL(self.registration.scope).pathname;
const APP = SCOPE + "app/";

self.addEventListener("install", () => self.skipWaiting());
self.addEventListener("activate", (e) => e.waitUntil(self.clients.claim()));

self.addEventListener("fetch", (e) => {
  const url = new URL(e.request.url);
  if (url.origin !== location.origin) return;
  if (url.pathname.startsWith(APP)) {
    e.respondWith(forward(e.request, "/" + url.pathname.slice(APP.length) + url.search));
    return;
  }
  if (url.pathname.startsWith(SCOPE)) return; // the demo page's own files
  e.respondWith(
    (async () => {
      const client = e.clientId && (await self.clients.get(e.clientId));
      if (client && new URL(client.url).pathname.startsWith(APP)) {
        return forward(e.request, url.pathname + url.search);
      }
      return fetch(e.request);
    })(),
  );
});

async function hostWindow() {
  const all = await self.clients.matchAll({ type: "window", includeUncontrolled: true });
  return all.find((c) => {
    const p = new URL(c.url).pathname;
    return p.startsWith(SCOPE) && !p.startsWith(APP);
  });
}

async function forward(req, path) {
  const host = await hostWindow();
  if (!host) {
    return new Response("The demo isn't running. Open the demo page again.", { status: 503 });
  }
  const body = req.method === "GET" || req.method === "HEAD" ? null : await req.arrayBuffer();
  const ch = new MessageChannel();
  const reply = new Promise((resolve) => (ch.port1.onmessage = (ev) => resolve(ev.data)));
  host.postMessage(
    { type: "le-fetch", path, method: req.method, headers: [...req.headers], body },
    [ch.port2, ...(body ? [body] : [])],
  );
  const r = await reply;
  if (r.error) return new Response(r.error, { status: 502 });
  const nullBody = r.status === 204 || r.status === 304 || req.method === "HEAD";
  const headers = new Headers(r.headers);
  let respBody = nullBody ? null : r.body;
  // Tell the app where it lives, so its router and download links use the
  // sub-path (see web/src/lib/base.ts). Only the app's own page, not mail.
  if (!nullBody && req.mode === "navigate" && !path.startsWith("/api/") &&
      (headers.get("content-type") || "").startsWith("text/html")) {
    const html = await new Response(r.body).text();
    respBody = html.replace("<head>", `<head><meta name="local-eml-base" content="${APP}">`);
    headers.delete("content-length");
    headers.delete("content-encoding");
  }
  return new Response(respBody, { status: r.status, statusText: r.statusText, headers });
}
