// Service worker for the local-eml in-browser demo.
//
// The app's web UI expects a real HTTP server at "/". In the browser there is
// no port to listen on, so this worker catches every request the app makes and
// hands it to the demo page, which owns the unkernel VM and replays the request
// against local-eml inside the guest with vm.fetch().
const PASS = /^\/(demo\/|unkernel\/|sw\.js$)/;

self.addEventListener("install", () => self.skipWaiting());
self.addEventListener("activate", (e) => e.waitUntil(self.clients.claim()));

self.addEventListener("fetch", (e) => {
  const url = new URL(e.request.url);
  if (url.origin !== location.origin || PASS.test(url.pathname)) return;
  e.respondWith(forward(e.request, url));
});

async function hostWindow() {
  const all = await self.clients.matchAll({ type: "window", includeUncontrolled: true });
  return all.find((c) => new URL(c.url).pathname.startsWith("/demo/"));
}

async function forward(req, url) {
  const host = await hostWindow();
  if (!host) return new Response("The demo VM is not running. Open /demo/ first.", { status: 503 });
  const body = req.method === "GET" || req.method === "HEAD" ? null : await req.arrayBuffer();
  const ch = new MessageChannel();
  const reply = new Promise((resolve) => (ch.port1.onmessage = (ev) => resolve(ev.data)));
  host.postMessage(
    { type: "le-fetch", path: url.pathname + url.search, method: req.method, headers: [...req.headers], body },
    [ch.port2, ...(body ? [body] : [])],
  );
  const r = await reply;
  if (r.error) return new Response(r.error, { status: 502 });
  const nullBody = r.status === 204 || r.status === 304 || req.method === "HEAD";
  return new Response(nullBody ? null : r.body, { status: r.status, statusText: r.statusText, headers: r.headers });
}
