package remote

import "embed"

// webFS holds the phone page: one HTML file, one stylesheet and one script,
// all served from the server's own origin under a strict CSP (no inline
// script or style, no external resources).
//
//go:embed web/index.html web/app.js web/app.css
var webFS embed.FS
