// The program blacklist in ~/.yy/program_blacklist.json: program names or
// glob patterns a shell command may not run. A blocked program is refused in
// every approval mode, unsafe included. The check reads the command text, so
// a program started indirectly by a script is not seen there; ProgramBlocker
// is the runtime check for those, applied to every process a command starts.
package guard

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"strings"

	"yy/internal/policy"
)

// programsFile is the program blacklist's file in the person's yy folder.
// programsBackupFile is the last list yy itself wrote and signed: a deny
// list must fail closed, so when the main file is missing, unsigned or
// unreadable the last signed copy (and any entries the main file still
// names) stay enforced instead of nothing being blocked.
const (
	programsFile       = "program_blacklist.json"
	programsBackupFile = "program_blacklist.lastgood.json"
)

// Program is one entry of the program blacklist: a program name or glob
// pattern such as curl, python* or nc.exe.
type Program struct {
	Name     string `json:"name"`
	Note     string `json:"note,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
}

type programFile struct {
	Programs []Program `json:"programs"`
}

var errUnsignedPrograms = errors.New("program_blacklist.json was changed outside yy; confirm it in Settings > Security first")

// normalizeProgram trims a program entry and folds a path or .exe suffix to
// the bare program name.
func normalizeProgram(p Program) (Program, error) {
	name := baseName(p.Name)
	if name == "" {
		return Program{}, errors.New("the program name is empty")
	}
	return Program{Name: name, Note: strings.TrimSpace(p.Note), Disabled: p.Disabled}, nil
}

// baseName lower-cases a program name or path and drops its folder and .exe.
func baseName(w string) string {
	w = strings.ReplaceAll(strings.TrimSpace(w), `\`, "/")
	if i := strings.LastIndex(w, "/"); i >= 0 {
		w = w[i+1:]
	}
	return strings.TrimSuffix(strings.ToLower(w), ".exe")
}

// programMatches reports whether a blacklist pattern covers a program name.
// A plain name matches exactly; a pattern with * ? or [ uses glob matching.
func programMatches(pattern, program string) bool {
	pattern = strings.ToLower(strings.TrimSpace(pattern))
	if pattern == "" {
		return false
	}
	if strings.ContainsAny(pattern, "*?[") {
		ok, err := path.Match(pattern, program)
		return err == nil && ok
	}
	return pattern == program
}

// Programs returns the blacklist entries and whether yy's signature on the
// file verified. A missing file is no entries and signed.
func Programs() (list []Program, signed bool, err error) {
	out, signed, _, err := loadProgramList(programsFile)
	return out, signed, err
}

// loadProgramList reads one program blacklist file and reports whether it
// exists on disk.
func loadProgramList(name string) (list []Program, signed, exists bool, err error) {
	path, err := filePath(name)
	if err != nil {
		return nil, false, false, err
	}
	if _, statErr := os.Stat(path); statErr != nil {
		if errors.Is(statErr, fs.ErrNotExist) {
			return nil, true, false, nil
		}
		return nil, false, false, statErr
	}
	f, signed, err := loadFile[programFile](name)
	if err != nil {
		return nil, signed, true, err
	}
	out := make([]Program, 0, len(f.Programs))
	for _, p := range f.Programs {
		u, err := normalizeProgram(p)
		if err != nil {
			continue
		}
		out = append(out, u)
	}
	return out, signed, true, nil
}

// activePrograms keeps the enabled entries of a list.
func activePrograms(list []Program) []Program {
	out := make([]Program, 0, len(list))
	for _, p := range list {
		if !p.Disabled {
			out = append(out, p)
		}
	}
	return out
}

// effectivePrograms returns the enabled entries the runtime checks enforce,
// failing closed: a signed file is used as written; a missing, unsigned or
// unreadable file never means "nothing is blocked" — the last signed copy yy
// wrote and whatever entries the file still names are all enforced, so
// deleting, rewriting or corrupting the file can neither drop entries nor
// switch them off. Only a fresh install with no file at all blocks nothing.
func effectivePrograms() []Program {
	primary, signed, exists, err := loadProgramList(programsFile)
	if exists && signed && err == nil {
		return activePrograms(primary)
	}
	var out []Program
	if backup, bsigned, bexists, berr := loadProgramList(programsBackupFile); bexists && bsigned && berr == nil {
		out = append(out, activePrograms(backup)...)
	}
	out = append(out, activePrograms(primary)...)
	return out
}

// SavePrograms validates and writes the blacklist and signs it.
func SavePrograms(list []Program) error {
	f := programFile{Programs: make([]Program, 0, len(list))}
	seen := map[string]bool{}
	for i, p := range list {
		u, err := normalizeProgram(p)
		if err != nil {
			return errors.New("program " + itoa(i+1) + ": " + err.Error())
		}
		if seen[u.Name] {
			continue
		}
		seen[u.Name] = true
		f.Programs = append(f.Programs, u)
	}
	if err := saveFile(programsFile, f); err != nil {
		return err
	}
	return saveFile(programsBackupFile, f)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// AddProgram adds a program to the top of the blacklist. A program already
// listed is switched on and its note updated instead of being listed twice.
func AddProgram(name, note string) error {
	list, signed, err := Programs()
	if err != nil {
		return err
	}
	if !signed {
		return errUnsignedPrograms
	}
	u, err := normalizeProgram(Program{Name: name, Note: note})
	if err != nil {
		return err
	}
	kept := make([]Program, 0, len(list)+1)
	for _, existing := range list {
		if existing.Name == u.Name {
			if u.Note == "" {
				u.Note = existing.Note
			}
			continue
		}
		kept = append(kept, existing)
	}
	return SavePrograms(append([]Program{u}, kept...))
}

// RemoveProgram removes a program from the blacklist.
func RemoveProgram(name string) error {
	list, _, err := Programs()
	if err != nil {
		return err
	}
	want := baseName(name)
	kept := make([]Program, 0, len(list))
	for _, p := range list {
		if p.Name != want {
			kept = append(kept, p)
		}
	}
	return SavePrograms(kept)
}

// SetProgramDisabled switches one blacklist entry on or off.
func SetProgramDisabled(name string, disabled bool) error {
	list, signed, err := Programs()
	if err != nil {
		return err
	}
	if !signed {
		return errUnsignedPrograms
	}
	want := baseName(name)
	found := false
	for i := range list {
		if list[i].Name == want {
			list[i].Disabled = disabled
			found = true
		}
	}
	if !found {
		return errors.New("no program " + want + " in the blacklist")
	}
	return SavePrograms(list)
}

// ClearPrograms removes program_blacklist.json, its last signed copy and
// their signatures.
func ClearPrograms() error {
	if err := clearFile(programsFile); err != nil {
		return err
	}
	return clearFile(programsBackupFile)
}

// ConfirmPrograms signs a program_blacklist.json that yy did not sign and
// records the confirmed list as the new last signed copy.
func ConfirmPrograms() error {
	if err := confirmFile(programsFile); err != nil {
		return err
	}
	list, signed, err := Programs()
	if err != nil || !signed {
		return err
	}
	return saveFile(programsBackupFile, programFile{Programs: list})
}

// BlockedProgram returns the program a shell command would run that the
// effective blacklist blocks, or "" when none does. The check fails closed:
// an unsigned, corrupt or missing blacklist file keeps the last signed copy
// enforced instead of letting every program through.
func BlockedProgram(toolName, argsJSON string) string {
	programs := policy.CommandPrograms(toolName, argsJSON)
	if len(programs) == 0 {
		return ""
	}
	for _, p := range effectivePrograms() {
		for _, prog := range programs {
			if programMatches(p.Name, prog) {
				return prog
			}
		}
	}
	return ""
}

// ProgramBlocker returns the runtime check for programs a command starts
// indirectly: given the executable path of a new process, it returns the
// program name the effective blacklist blocks, or "" to let it run. It
// returns nil when nothing is blocked, so the caller pays nothing per
// process in that case. The list is read once and fails closed like
// BlockedProgram.
func ProgramBlocker() func(exePath string) string {
	active := effectivePrograms()
	if len(active) == 0 {
		return nil
	}
	return func(exePath string) string {
		name := baseName(exePath)
		if name == "" {
			return ""
		}
		for _, p := range active {
			if programMatches(p.Name, name) {
				return name
			}
		}
		return ""
	}
}
