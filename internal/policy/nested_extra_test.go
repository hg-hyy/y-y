package policy

import "testing"

func TestBuildStartProcessAndQuotedArgBranches(t *testing.T) {
	if got := buildStartProcess(nil); got != "" {
		t.Fatalf("empty tokens should give empty program, got %q", got)
	}
	toks := []shellToken{
		{text: "-FilePath"}, {text: "cmd.exe"}, {text: "-NoLogo"},
		{text: "-ArgumentList"}, {text: "/c"}, {text: "dir"},
	}
	if got := buildStartProcess(toks); got != "cmd.exe /c dir" {
		t.Fatalf("buildStartProcess space flags = %q", got)
	}
	eq := []shellToken{{text: "-FilePath:pwsh.exe"}, {text: "-args:whoami"}}
	if got := buildStartProcess(eq); got != "pwsh.exe whoami" {
		t.Fatalf("buildStartProcess glued flags = %q", got)
	}
	// Non-flag value operands switch into list mode after first program.
	pos := []shellToken{{text: "python"}, {text: "script.py"}, {text: "arg1"}}
	if got := buildStartProcess(pos); got != "python script.py arg1" {
		t.Fatalf("buildStartProcess positional args = %q", got)
	}
	// Value-taking non-special flag consumes its value; switch does not.
	mix := []shellToken{{text: "-WorkingDirectory"}, {text: "C:\\work"}, {text: "prog.exe"}, {text: "-x"}, {text: "v"}}
	if got := buildStartProcess(mix); got != "prog.exe v" {
		t.Fatalf("buildStartProcess workingdir filter = %q", got)
	}
	if firstQuotedArg("no quotes here") != "" || firstQuotedArg(` a "first" 'second' `) != "first" {
		t.Fatal("firstQuotedArg failed")
	}
	if !dotNetDeleteIsIrreversible(`[System.IO.Directory]::Delete($path, $true)`) {
		t.Fatal("runtime target recursive delete should be irreversible")
	}
	if dotNetDeleteIsIrreversible(`[System.IO.Directory]::Delete($path, $false)`) {
		t.Fatal("non-recursive runtime delete should not match irreversible branch")
	}
}
