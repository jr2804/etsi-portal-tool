// Minimal client-side glue for the etsi-portal-tool PWA.
// Registers the service worker and wires a lightweight install prompt UX.

(function () {
    var deferredInstallPrompt = null;
    var installButton = null;

    function updateInstallButtonVisibility() {
        if (!installButton) {
            installButton = document.getElementById('install-app');
        }
        if (!installButton) {
            return;
        }

        var standalone = window.matchMedia && window.matchMedia('(display-mode: standalone)').matches;
        if (standalone || !deferredInstallPrompt) {
            installButton.hidden = true;
            return;
        }
        installButton.hidden = false;
    }

    window.addEventListener('beforeinstallprompt', function (event) {
        event.preventDefault();
        deferredInstallPrompt = event;
        updateInstallButtonVisibility();
    });

    window.addEventListener('appinstalled', function () {
        deferredInstallPrompt = null;
        updateInstallButtonVisibility();
    });

    if ('serviceWorker' in navigator) {
        window.addEventListener('load', function () {
            navigator.serviceWorker.register('/sw.js', { scope: '/' }).catch(function (err) {
                console.warn('Service worker registration failed:', err);
            });

            installButton = document.getElementById('install-app');
            if (installButton) {
                installButton.addEventListener('click', async function () {
                    if (!deferredInstallPrompt) {
                        return;
                    }
                    deferredInstallPrompt.prompt();
                    try {
                        await deferredInstallPrompt.userChoice;
                    } catch (err) {
                        console.warn('Install prompt failed:', err);
                    }
                    deferredInstallPrompt = null;
                    updateInstallButtonVisibility();
                });
            }
            updateInstallButtonVisibility();
        });
    } else {
        window.addEventListener('load', updateInstallButtonVisibility);
    }
})();
