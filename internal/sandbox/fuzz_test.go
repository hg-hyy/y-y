package sandbox

import (
	"runtime"
	"strings"
	"testing"
)

// FuzzNormalizePath feeds arbitrary path spellings through the path
// normalizer: it must never panic, must be idempotent, and on Windows must
// not leave a segment ending in a dot or space (Win32 strips those).
func FuzzNormalizePath(f *testing.F) {
	f.Add(`C:\Users\alice\.ssh\id_rsa`)
	f.Add(`\\?\C:\Users\alice\.git\config`)
	f.Add(`\\.\PhysicalDrive0`)
	f.Add(`\\?\GLOBALROOT\Device\Harddisk0\Partition0`)
	f.Add(`\\?\UNC\server\share\a.txt`)
	f.Add(`C:\Users\alice\.env.`)
	f.Add(`C:\Users\alice\.ssh\id_rsa `)
	f.Add(`a\b\..\..\..\c`)
	f.Add(`//server/share/a`)
	f.Add(``)
	f.Fuzz(func(t *testing.T, p string) {
		norm := normalizePath(p)
		if again := normalizePath(norm); again != norm {
			t.Fatalf("normalizePath not idempotent: %q -> %q -> %q", p, norm, again)
		}
		if runtime.GOOS != "windows" {
			return
		}
		for _, seg := range strings.Split(norm, "/") {
			if seg == "" || seg == "." || seg == ".." || (len(seg) == 2 && seg[1] == ':') {
				continue
			}
			if strings.HasSuffix(seg, ".") || strings.HasSuffix(seg, " ") {
				t.Fatalf("normalizePath(%q) = %q leaves a Windows-trailing segment %q", p, norm, seg)
			}
		}
	})
}
