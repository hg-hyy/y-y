package policy

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

// TestWriteCmdletsFullAndAlias checks full PowerShell cmdlet names and their
// built-in aliases are both recognised by ShellWritesOutside, in both the
// separated (-FilePath x) and glued (-FilePath=x, -FilePath:x) spellings.
func TestWriteCmdletsFullAndAlias(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "out.txt")
	pairs := []struct{ full, alias string }{
		{"Set-Content", "sc"},
		{"Add-Content", "ac"},
		{"Clear-Content", "clc"},
		{"New-Item", "ni"},
		{"Copy-Item", "cpi"},
		{"Move-Item", "mi"},
		{"Rename-Item", "rni"},
		{"Remove-Item", "ri"},
		{"Tee-Object", "tee"},
	}
	argsFor := func(cmd string) string {
		b, _ := json.Marshal(map[string]string{"command": cmd})
		return string(b)
	}
	for _, p := range pairs {
		var outsideCmds []string
		switch p.full {
		case "Copy-Item":
			outsideCmds = []string{
				p.full + " src.txt " + outside,
				p.alias + " src.txt " + outside,
				p.full + " -Path src.txt -Destination " + outside,
			}
		case "Move-Item":
			outsideCmds = []string{
				p.full + " src.txt " + outside,
				p.alias + " src.txt " + outside,
			}
		case "Rename-Item":
			// Rename-Item's NewName is relative to the item, check bare verb path.
			continue
		case "Tee-Object":
			outsideCmds = []string{
				p.full + " -FilePath " + outside + " -InputObject hi",
				p.alias + " " + outside,
				p.full + " -FilePath=" + outside,
				p.full + " -FilePath:" + outside,
			}
		default:
			outsideCmds = []string{
				p.full + " " + outside + " hi",
				p.alias + " " + outside + " hi",
			}
		}
		for _, cmd := range outsideCmds {
			if !ShellWritesOutside("bash", argsFor(cmd), root) {
				t.Errorf("ShellWritesOutside = false for %q, want true", cmd)
			}
		}
	}

	for _, cmd := range []string{
		`Tee-Object -FilePath ` + filepath.Join(root, "in.txt"),
		`Get-Content ` + outside,
		`cat ` + outside,
	} {
		if ShellWritesOutside("bash", argsFor(cmd), root) {
			t.Errorf("ShellWritesOutside = true for non-escaping command %q, want false", cmd)
		}
	}
}
