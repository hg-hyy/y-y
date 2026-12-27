// Package packed reads the gzip-compressed text assets yy embeds: the two
// changelogs, the phone page and the prompts. The readable text stays in the
// repository and only its compressed form is linked into the binary.
// scripts/pack_text.py writes the .gz files, and internal/archtest fails when
// one is stale.
package packed

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
)

// Text returns the decompressed text of an embedded gzip asset. name is the
// asset's path in the repository and only appears in the error, which means
// the .gz was corrupted or packed from the wrong file.
func Text(name string, data []byte) string {
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		panic(fmt.Sprintf("embedded asset %s: %v", name, err))
	}
	defer zr.Close()
	out, err := io.ReadAll(zr)
	if err != nil {
		panic(fmt.Sprintf("embedded asset %s: %v", name, err))
	}
	return string(out)
}
