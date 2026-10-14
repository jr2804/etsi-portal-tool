module forge.etsi.org/reimes/etsi-portal-tool

go 1.27.1

// Vendored chromedp fork (etsi-afm) — see internal/vendor/github.com/chromedp/chromedp/allocate.go
// for the "close of closed channel" recover patch on Windows teardown. Once
// chromedp upstream ships a fix, drop the replace and delete the vendor tree.
replace github.com/chromedp/chromedp => ./internal/vendor/github.com/chromedp/chromedp

require (
	github.com/PuerkitoBio/goquery v1.12.0
	github.com/alexedwards/scs/v2 v2.9.0
	github.com/bogdanfinn/fhttp v0.6.9
	github.com/bogdanfinn/tls-client v1.16.0
	github.com/cachix/secretspec/secretspec-go v0.21.1
	github.com/chromedp/cdproto v0.157.8
	github.com/chromedp/chromedp v0.21.0
	github.com/go-chi/chi/v5 v5.3.0
	github.com/gorilla/csrf v1.7.3
	github.com/mattn/go-isatty v0.0.22
	github.com/pterm/pterm v0.12.83
	github.com/spf13/cobra v1.10.2
	golang.org/x/crypto v0.49.0
	golang.org/x/term v0.41.0
)

require (
	atomicgo.dev/cursor v0.2.0 // indirect
	atomicgo.dev/keyboard v0.2.9 // indirect
	atomicgo.dev/schedule v0.1.0 // indirect
	github.com/andybalholm/brotli v1.2.1 // indirect
	github.com/andybalholm/cascadia v1.3.3 // indirect
	github.com/bdandy/go-errors v1.2.2 // indirect
	github.com/bdandy/go-socks4 v1.2.3 // indirect
	github.com/bogdanfinn/quic-go-utls v1.0.10-utls // indirect
	github.com/bogdanfinn/utls v1.7.8-barnius // indirect
	github.com/bogdanfinn/websocket v1.5.6-barnius // indirect
	github.com/clipperhouse/uax29/v2 v2.7.0 // indirect
	github.com/cloudflare/circl v1.6.2 // indirect
	github.com/containerd/console v1.0.5 // indirect
	github.com/ebitengine/purego v0.8.2 // indirect
	github.com/go-json-experiment/json v0.0.0-20260213210345-44df1a37e875 // indirect
	github.com/gookit/color v1.6.0 // indirect
	github.com/gorilla/securecookie v1.1.2 // indirect
	github.com/inconshreveable/mousetrap v1.1.0 // indirect
	github.com/klauspost/compress v1.18.5 // indirect
	github.com/lithammer/fuzzysearch v1.1.8 // indirect
	github.com/mattn/go-runewidth v0.0.20 // indirect
	github.com/quic-go/qpack v0.6.0 // indirect
	github.com/spf13/pflag v1.0.9 // indirect
	github.com/tam7t/hpkp v0.0.0-20160821193359-2b70b4024ed5 // indirect
	github.com/xo/terminfo v0.0.0-20220910002029-abceb7e1c41e // indirect
	golang.org/x/net v0.52.0 // indirect
	golang.org/x/sys v0.42.0 // indirect
	golang.org/x/text v0.35.0 // indirect
)
