package policy

import "strings"

// CommandPrograms lists the program names a shell command tool call runs,
// lower-cased and without folder or .exe, including the commands nested in a
// shell wrapper (powershell -Command, cmd /c, bash -c). It is a heuristic
// over the command text: a program named by a variable or built at run time
// is not seen.
func CommandPrograms(name, argsJSON string) []string {
	if !IsShellCommandTool(name) {
		return nil
	}
	return shellPrograms(commandText(argsJSON), 0)
}

const maxProgramDepth = 4

func shellPrograms(text string, depth int) []string {
	if depth > maxProgramDepth || strings.TrimSpace(text) == "" {
		return nil
	}
	var out []string
	for _, seg := range shellSegments(text) {
		out = append(out, segmentPrograms(seg, depth)...)
	}
	return out
}

// segmentPrograms finds the program of one simple command, skipping leading
// environment assignments, flags and prefix words such as sudo or nohup.
func segmentPrograms(seg []shellToken, depth int) []string {
	start := 0
	for start < len(seg) {
		t := seg[start].text
		if seg[start].op || isEnvAssignment(t) || strings.HasPrefix(t, "-") || isPrefixProgram(shellBase(t)) {
			start++
			continue
		}
		break
	}
	if start >= len(seg) || seg[start].op {
		return nil
	}
	base := shellBase(seg[start].text)
	if base == "" {
		return nil
	}
	out := []string{base}
	if isShellWrapper(base) {
		for i := start + 1; i < len(seg); i++ {
			if seg[i].op || !shellCommandFlag(seg[i].text) {
				continue
			}
			var parts []string
			for _, t := range seg[i+1:] {
				if !t.op {
					parts = append(parts, t.text)
				}
			}
			if len(parts) > 0 {
				out = append(out, shellPrograms(strings.Join(parts, " "), depth+1)...)
			}
			break
		}
	}
	return out
}

// isEnvAssignment reports a NAME=value word that sets an environment variable
// for the command after it.
func isEnvAssignment(w string) bool {
	i := strings.IndexByte(w, '=')
	return i > 0 && !strings.HasPrefix(w, "-") && !strings.ContainsAny(w[:i], `/\`)
}

// isPrefixProgram reports a word that runs the program after it: sudo curl,
// env FOO=1 curl, nohup python, time go test.
func isPrefixProgram(b string) bool {
	switch b {
	case "sudo", "doas", "env", "nohup", "command", "exec", "time", "start", "runas":
		return true
	}
	return false
}
