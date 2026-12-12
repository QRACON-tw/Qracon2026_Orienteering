// Web Push receiver for QRACON 2026. It only shows notifications and opens the game when one is tapped;
// it caches nothing and never touches page requests.
self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', (event) => event.waitUntil(self.clients.claim()));

self.addEventListener('push', (event) => {
  let data = {};
  try { data = event.data ? event.data.json() : {}; } catch { data = {}; }
  event.waitUntil(self.registration.showNotification(data.title || 'QRACON 2026', {
    body: data.body || '',
    tag: data.tag || 'qracon',
    renotify: true,
    requireInteraction: data.tag === 'promoted',
    vibrate: [200, 100, 200],
  }));
});

self.addEventListener('notificationclick', (event) => {
  event.notification.close();
  event.waitUntil(self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then((list) => {
    for (const client of list) if (client.url.startsWith(self.registration.scope) && 'focus' in client) return client.focus();
    return self.clients.openWindow(self.registration.scope);
  }));
});
