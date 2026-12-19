package tools

import "strings"

// gitBashSandboxConflict reports whether a sandboxed Git Bash died in the
// msys2 runtime's startup: msys2 keeps its shared memory in a directory
// object under \BaseNamedObjects. A copy created by an ordinary (Medium)
// MSYS2 process carries a Medium label, which the Low sandbox token cannot
// open (STATUS_ACCESS_DENIED); without another MSYS2 process the sandboxed
// copy creates it itself and runs.
func gitBashSandboxConflict(res ShellResult) bool {
	if res.Code == 0 || res.Stdout != "" {
		return false
	}
	for _, marker := range []string{
		"NtCreateDirectoryObject(",
		"prefork: couldn't create pipe process tracker",
		"cygheap_user::init: NtSetInformationToken",
	} {
		if strings.Contains(res.Stderr, marker) {
			return true
		}
	}
	return false
}
