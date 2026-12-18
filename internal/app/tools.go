package app

import (
	"context"
	"time"

	"yy/internal/runtime"
)

// formatNumber prints a result without a needless fraction.
func formatNumber(v float64) string { return runtime.FormatNumber(v) }

// nowText is the now tool's answer: the local date, time, weekday and UTC
// offset.
func nowText(t time.Time) string { return runtime.NowText(t) }

// eval evaluates an arithmetic expression.
func eval(expr string) (float64, error) { return runtime.Eval(expr) }

// browserAddress turns what the person typed into a URL the page can load.
func browserAddress(raw string) (string, error) { return runtime.BrowserAddress(raw) }

// fetchText fetches a URL and returns its body as text.
func fetchText(ctx context.Context, rawURL string) (string, error) {
	return runtime.FetchText(ctx, rawURL)
}

// htmlText turns an HTML page into readable text.
func htmlText(s string) string { return runtime.HTMLText(s) }

// normalizeURL turns what the user typed into an address: one already, or a
// search of what reads as words.
func normalizeURL(raw string) string { return runtime.NormalizeURL(raw) }
