package remote

import "embed"

// webFS holds the phone page: one HTML file, one stylesheet and three scripts
// (session.js holds the text filters the tests run in node, markdown.js the
// DOM-building Markdown renderer for assistant replies), all served from the
// server's own origin under a strict CSP (no inline script or style, no
// external resources). Each file is embedded gzip-compressed;
// scripts/pack_text.py writes the .gz files and internal/archtest fails when
// one is stale.
//
//go:embed web/index.html.gz web/session.js.gz web/markdown.js.gz web/app.js.gz web/app.css.gz
var webFS embed.FS
