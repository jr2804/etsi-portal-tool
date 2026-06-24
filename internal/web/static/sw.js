// Service worker for the etsi-portal-tool web GUI (PWA).
//
// Strategy:
//   - App shell + static assets (icons, css, js, vendored libs): cache-first.
//   - GET HTML pages under /, /tc, /meetings: network-first with cache fallback,
//     then an `/offline` shell as last resort.
//   - Everything else (POST, /login, /logout, /download/*): network-only.
//
// Cache name is versioned so a deploy invalidates old assets on activate.

const CACHE_VERSION = 'etsi-portal-tool-v2';
const APP_SHELL = [
    '/login',
    '/about',
    '/offline',
    '/manifest.webmanifest',
    '/static/app.css',
    '/static/app.js',
    '/static/vendor/pico.min.css',
    '/static/vendor/htmx.min.js',
    '/static/icons/icon-192.png',
    '/static/icons/icon-512.png',
    '/static/icons/apple-touch-icon.png',
    '/static/icons/favicon.png',
];

self.addEventListener('install', (event) => {
    event.waitUntil(
        caches.open(CACHE_VERSION).then((cache) => cache.addAll(APP_SHELL)).then(() => self.skipWaiting())
    );
});

self.addEventListener('activate', (event) => {
    event.waitUntil(
        caches.keys()
            .then((keys) => Promise.all(keys.filter((k) => k !== CACHE_VERSION).map((k) => caches.delete(k))))
            .then(() => self.clients.claim())
    );
});

function isStatic(url) {
    return url.pathname.startsWith('/static/')
        || url.pathname === '/manifest.webmanifest'
        || url.pathname === '/favicon.ico';
}

function isNavigationGET(request, url) {
    if (request.method !== 'GET') return false;
    const p = url.pathname;
    if (p.startsWith('/static/')) return false;
    if (p.startsWith('/download/')) return false;
    if (p === '/login' || p === '/logout') return false;
    return request.headers.get('accept')?.includes('text/html') ?? false;
}

self.addEventListener('fetch', (event) => {
    const url = new URL(event.request.url);

    // Only handle same-origin GET requests.
    if (url.origin !== self.location.origin) return;
    if (event.request.method !== 'GET') return;

    // Cache-first for static assets.
    if (isStatic(url)) {
        event.respondWith(
            caches.match(event.request).then((cached) => cached || fetch(event.request).then((resp) => {
                if (resp.ok) {
                    const copy = resp.clone();
                    caches.open(CACHE_VERSION).then((c) => c.put(event.request, copy));
                }
                return resp;
            }).catch(() => cached))
        );
        return;
    }

    // Network-first with cache fallback for HTML navigations.
    if (isNavigationGET(event.request, url)) {
        event.respondWith(
            fetch(event.request).then((resp) => {
                if (resp.ok) {
                    const copy = resp.clone();
                    caches.open(CACHE_VERSION).then((c) => c.put(event.request, copy));
                }
                return resp;
            }).catch(() => caches.match(event.request).then((cached) => cached || caches.match('/offline')))
        );
        return;
    }

    // Default: network only; if it fails, let the browser show its own error.
});
