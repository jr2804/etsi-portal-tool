// Minimal client-side glue for the etsi-portal-tool PWA.
// Just registers the service worker; everything else is HTMX-driven.

(function () {
    if ('serviceWorker' in navigator) {
        window.addEventListener('load', function () {
            navigator.serviceWorker.register('/sw.js', { scope: '/' }).catch(function (err) {
                console.warn('Service worker registration failed:', err);
            });
        });
    }
})();
