package app

import "github.com/egoist/mygo/ui"

// icon draws a 24x24 line icon in currentColor, the way yy's icons are drawn.
func icon(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}

var (
	plusIcon         = icon(`<path d="M12 5v14M5 12h14"/>`)
	minusIcon        = icon(`<path d="M5 12h14"/>`)
	dotsIcon         = icon(`<circle cx="5" cy="12" r="1.1" fill="currentColor" stroke="none"/><circle cx="12" cy="12" r="1.1" fill="currentColor" stroke="none"/><circle cx="19" cy="12" r="1.1" fill="currentColor" stroke="none"/>`)
	sunIcon          = icon(`<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M2 12h2M20 12h2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M19.1 4.9l-1.4 1.4M6.3 17.7l-1.4 1.4"/>`)
	moonIcon         = icon(`<path d="M20 14.5A8.5 8.5 0 0 1 9.5 4a8.5 8.5 0 1 0 10.5 10.5z"/>`)
	checkIcon        = icon(`<path d="M20 6 9 17l-5-5"/>`)
	paperclipIcon    = icon(`<path d="M20.5 11.5 12 20a5.5 5.5 0 0 1-7.8-7.8l8.5-8.5a3.7 3.7 0 0 1 5.2 5.2l-8.5 8.5a1.8 1.8 0 0 1-2.6-2.6l7.8-7.8"/>`)
	globeIcon        = icon(`<circle cx="12" cy="12" r="9"/><path d="M3 12h18"/><path d="M12 3a15 15 0 0 1 0 18 15 15 0 0 1 0-18z"/>`)
	micIcon          = icon(`<rect x="9" y="2.5" width="6" height="11" rx="3"/><path d="M5.5 10.5v1.5a6.5 6.5 0 0 0 13 0v-1.5"/><path d="M12 18.5V22"/>`)
	arrowUpIcon      = icon(`<path d="M12 19.5V5"/><path d="m5.5 11.5 6.5-6.5 6.5 6.5"/>`)
	stopIcon         = icon(`<rect x="8" y="8" width="8" height="8" rx="1.6" fill="currentColor" stroke="none"/>`)
	sparkIcon        = icon(`<path d="M12 3.5 13.9 9l5.6 1.9-5.6 1.9L12 18.5l-1.9-5.7L4.5 10.9 10.1 9z"/>`)
	panelIcon        = icon(`<rect x="3" y="4" width="18" height="16" rx="2.5"/><path d="M9 4v16"/>`)
	gearIcon         = icon(`<circle cx="12" cy="12" r="3.2"/><path d="M19.4 15a1.7 1.7 0 0 0 .3 1.9l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.9-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.9.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.9 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1A1.7 1.7 0 0 0 4.6 8.6a1.7 1.7 0 0 0-.3-1.9l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.9.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.9-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.9V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z"/>`)
	chevronDownIcon  = icon(`<path d="m6 9 6 6 6-6"/>`)
	chevronLeftIcon  = icon(`<path d="m15 5-7 7 7 7"/>`)
	chevronRightIcon = icon(`<path d="m9 5 7 7-7 7"/>`)
	chevronUpIcon    = icon(`<path d="m6 15 6-6 6 6"/>`)
	refreshIcon      = icon(`<path d="M20 12a8 8 0 1 1-2.6-5.9"/><path d="M20 4v5h-5"/>`)
	clockIcon        = icon(`<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>`)
	folderIcon       = icon(`<path d="M3 7.5A1.5 1.5 0 0 1 4.5 6h4l2 2h7A1.5 1.5 0 0 1 19 9.5v8A1.5 1.5 0 0 1 17.5 19h-13A1.5 1.5 0 0 1 3 17.5z"/>`)
	saveIcon         = icon(`<path d="M5 4h11l4 4v11a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V5a1 1 0 0 1 1-1z"/><path d="M8 4v5h7"/><path d="M8 20v-6h8v6"/>`)
	panelRightIcon   = icon(`<rect x="3" y="4" width="18" height="16" rx="2.5"/><path d="M15 4v16"/>`)
	copyIcon         = icon(`<rect x="9" y="9" width="11" height="11" rx="2"/><path d="M15 5.5V4.5A1.5 1.5 0 0 0 13.5 3h-9A1.5 1.5 0 0 0 3 4.5v9A1.5 1.5 0 0 0 4.5 15h1"/>`)
	pencilIcon       = icon(`<path d="M4 20h4L20 8a2.8 2.8 0 0 0-4-4L4 16z"/><path d="m14.5 5.5 4 4"/>`)
	shieldIcon       = icon(`<path d="M12 3.5 20 6v6c0 4.4-3.2 7.6-8 9-4.8-1.4-8-4.6-8-9V6z"/><path d="m8.6 12.2 2.4 2.4 4.4-4.6"/>`)
	docIcon          = icon(`<path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z"/><path d="M14 3v5h5"/><path d="M9 13h6M9 17h4"/>`)
	terminalIcon     = icon(`<path d="m5 17 6-6-6-6"/><path d="M12 19h7"/>`)
	closeIcon        = icon(`<path d="M6 6l12 12M18 6 6 18"/>`)
	eyeIcon          = icon(`<path d="M2.5 12s3.5-7 9.5-7 9.5 7 9.5 7-3.5 7-9.5 7-9.5-7-9.5-7z"/><circle cx="12" cy="12" r="3"/>`)
	diffIcon         = icon(`<rect x="3" y="4" width="18" height="16" rx="2.5"/><path d="M12 4v16"/><path d="M6 9h3M6 13h3M15 9h3M15 13h3"/>`)
	splitIcon        = icon(`<rect x="3" y="4" width="18" height="16" rx="2.5"/><path d="M12 4v16"/>`)
	unifiedIcon      = icon(`<path d="M4 6h16M4 10h16M4 14h16M4 18h10"/>`)
	undoIcon         = icon(`<path d="M9 14 4 9l5-5"/><path d="M4 9h10a6 6 0 0 1 0 12h-3"/>`)
)
