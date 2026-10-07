---
title: Credits
---

## Credits

Third-party components, all of them optional or development-only:

| Component | Used for |
| --------- | -------- |
| [spf13/cobra](https://github.com/spf13/cobra) | CLI command tree |
| [pterm](https://github.com/pterm/pterm) | terminal output, spinners, tables |
| [PuerkitoBio/goquery](https://github.com/PuerkitoBio/goquery) | ASPX/HTML scraping (portlet, forms, work items) |
| [chromedp](https://github.com/chromedp/chromedp) | optional headless-Chrome scraping |
| [golang.org/x/crypto/argon2](https://pkg.go.dev/golang.org/x/crypto/argon2) | vault key derivation |
| [golang.org/x/term](https://pkg.go.dev/golang.org/x/term) | echo-disabled passphrase prompts |
| [cachix/secretspec](https://secretspec.dev/) | credential provider SDK, only with `-tags embed_lib` |
| MkDocs, Material for MkDocs, pymdown-extensions | this documentation site (uv, dev-only) |

[beads](https://github.com/gastownhall/beads) tracks issues for this repository;
[rumdl](https://github.com/rvben/rumdl) formats the Markdown.

The tool speaks to `portal.etsi.org` and `docbox.etsi.org`. It is not
affiliated with or endorsed by ETSI — protocol behaviour was established by
observing the portal's own pages, its JavaScript and live responses, and is
documented in [Portal protocol](../architecture/portal-protocol.md).
