// The phone companion's copy of itself, for when the homelab can't be
// reached (away from home, Tailscale off): its page, script, styles and
// icons, each kept as it was last served. Every request still goes to the
// homelab first, so an update is seen at once; the copy answers only when
// that fails. The API is never kept here: companion.js keeps the last
// Status itself, and nothing else the phone was told. companion.js
// registers it, on the phone only, where the page is served over HTTPS.
// It also shows the homelab's alerts, where they were turned on (Settings ›
// Alerts, web/src/phone/push.ts), the page open or not.
const CACHE = 'homelab-companion';

self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', (e) => e.waitUntil(self.clients.claim()));

self.addEventListener('fetch', (e) => {
  const req = e.request;
  const url = new URL(req.url);
  if (req.method !== 'GET' || url.origin !== self.location.origin || url.pathname.startsWith('/api/') || url.pathname.endsWith('.ics')) return;
  e.respondWith(fetch(req).then((res) => {
    if (res.ok) {
      const copy = res.clone();
      e.waitUntil(caches.open(CACHE).then((c) => c.put(req, copy)));
    }
    return res;
  }, () => caches.open(CACHE).then((c) => c.match(req, { ignoreSearch: true })).then((kept) => kept || Response.error())));
});

// An alert (internal/cli/push.go): shown always, as Safari asks of every one sent; the icon counts those not looked at, unless this
// device was told not to (Settings › Alerts).
self.addEventListener('push', (e) => {
  let m = {};
  try { m = e.data.json() || {}; } catch (err) { /* nothing in it */ }
  e.waitUntil(self.registration.showNotification(m.title || 'Homelab Wizard', { body: m.body || '', icon: 'icon-192.png', silent: !!m.silent, data: { link: m.link || '' } })
    .then(() => self.registration.getNotifications())
    .then((all) => !m.noBadge && self.navigator.setAppBadge?.(all.length))
    .catch(() => {}));
});

// Tapped: its page, in the window that's open, else a new one.
self.addEventListener('notificationclick', (e) => {
  e.notification.close();
  const link = e.notification.data?.link || '';
  e.waitUntil(self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then((open) => {
    const w = open[0];
    if (!w) return self.clients.openWindow('./' + (link ? '#open=' + encodeURIComponent(link) : ''));
    w.postMessage({ open: link });
    return w.focus();
  }));
});
