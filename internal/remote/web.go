package remote

import "embed"

// webFS holds the phone page: one HTML file, one stylesheet and one script,
// all served from the server's own origin under a strict CSP (no inline
// script or style, no external resources). Each file is embedded
// gzip-compressed; scripts/pack_text.py writes the .gz files and
// internal/archtest fails when one is stale.
//
//go:embed web/index.html.gz web/app.js.gz web/app.css.gz
var webFS embed.FS
