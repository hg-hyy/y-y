package app

import (
	"context"

	"yy/internal/runtime"
)

// webSearch searches the web and returns a short text of the top results.
func webSearch(ctx context.Context, query string, max int) (string, error) {
	return runtime.WebSearch(ctx, query, max)
}

// cleanSearchURL unwraps a search result's redirect URL into the real one.
func cleanSearchURL(href string) string { return runtime.CleanSearchURL(href) }
