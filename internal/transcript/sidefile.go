// Caching of the parsed side files kept beside a transcript.
package transcript

import (
	"os"
	"time"
)

// sideFile is a parsed side file and the size and modification time it was
// read at.
type sideFile[T any] struct {
	loaded bool
	size   int64
	mod    time.Time
	data   T
}

// readSideFile returns path parsed by parse, reusing c while the file's size
// and modification time are unchanged. An unreadable file returns the zero
// value and is not cached.
func readSideFile[T any](c *sideFile[T], path string, parse func([]byte) T) T {
	var zero T
	fi, err := os.Stat(path)
	if err != nil {
		return zero
	}
	size, mod := fi.Size(), fi.ModTime()
	if c.loaded && c.size == size && c.mod.Equal(mod) {
		return c.data
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return zero
	}
	data := parse(raw)
	if fi2, serr := os.Stat(path); serr == nil && fi2.Size() == size && fi2.ModTime().Equal(mod) {
		*c = sideFile[T]{loaded: true, size: size, mod: mod, data: data}
	}
	return data
}
