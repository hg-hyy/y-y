package snapshot

import (
	"path/filepath"
	"strings"
)

// generatedDirs are dependency, cache and build output folders a snapshot
// skips like ignoredDirs: tools recreate them and they are not the person's
// work.
// Unlike ignoredDirs they stay accepted in metadata written before they
// were skipped, so old snapshots keep working; undo and turn diffs leave
// their files alone.
var generatedDirs = map[string]bool{
	".npm":          true,
	".npm-cache":    true,
	".yarn":         true,
	".pnpm-store":   true,
	".cache":        true,
	".parcel-cache": true,
	".turbo":        true,
	".next":         true,
	".nuxt":         true,
	".svelte-kit":   true,
	".angular":      true,
	".vite":         true,
	".venv":         true,
	"venv":          true,
	// .pydeps is where pip install --target .pydeps puts packages; like a
	// venv its native libraries run well past MaxFileBytes.
	".pydeps":          true,
	"__pycache__":      true,
	".pytest_cache":    true,
	".mypy_cache":      true,
	".ruff_cache":      true,
	".tox":             true,
	".gradle":          true,
	".dart_tool":       true,
	"bower_components": true,
	// Build output folders: a build or dev server writes them, and they are
	// not the person's work either.
	"dist":      true,
	"build":     true,
	"out":       true,
	"coverage":  true,
	"target":    true,
	".output":   true,
	".vercel":   true,
	".netlify":  true,
	".astro":    true,
	".firebase": true,
}

// skippedDir reports whether a folder is left out of snapshots and turn
// diffs: an ignored folder, a known dependency, cache or build output
// folder, or a hidden folder named like a cache (".npm-cache",
// ".yarn-cache", ".pnpm-store").
func skippedDir(name string) bool {
	if ignoredDirs[name] || generatedDirs[name] {
		return true
	}
	return strings.HasPrefix(name, ".") &&
		(strings.Contains(name, "cache") || strings.HasSuffix(name, "-store"))
}

// skippedRel reports whether a snapshot-relative path lies inside a
// skipped folder.
func skippedRel(rel string) bool {
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		if skippedDir(part) {
			return true
		}
	}
	return false
}
