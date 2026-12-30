// Self-protection red line: a local command that would end yy's own process
// is refused in every mode, the same as the other red lines. The 120 Hz
// batch's async tool boundaries do not change that: killing yy stops the
// running turn and drops unsaved replies and state.
package policy

import (
	"os"
	"regexp"
	"strings"
)

// selfProcess is what the running yy process is known by: its PID, the image
// names a kill command may spell (with and without the .exe suffix) and the
// executable paths pkill -f can match. Names and paths are lower-case.
type selfProcess struct {
	pid   int
	names []string
	paths []string
}

// currentSelfProcess reads yy's own identity from the process.
func currentSelfProcess() selfProcess {
	sp := selfProcess{pid: os.Getpid()}
	seen := map[string]bool{}
	addBase := func(p string) {
		base := lowerExecBase(p)
		if base == "" {
			return
		}
		for _, n := range selfNameVariants(base) {
			if !seen[n] {
				seen[n] = true
				sp.names = append(sp.names, n)
			}
		}
	}
	addPath := func(p string) {
		p = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(p), "\\", "/"))
		if p != "" {
			sp.paths = append(sp.paths, p)
		}
	}
	if len(os.Args) > 0 {
		addBase(os.Args[0])
		addPath(os.Args[0])
	}
	if exe, err := os.Executable(); err == nil && exe != "" {
		addBase(exe)
		addPath(exe)
	}
	return sp
}

// lowerExecBase is the file name of p without directory, lower-case, working
// with both separators on every platform the red lines run on.
func lowerExecBase(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	if i := strings.LastIndex(p, "/"); i >= 0 {
		p = p[i+1:]
	}
	return strings.ToLower(strings.TrimSpace(p))
}

// selfNameVariants returns base and its spelling on the other side of the
// .exe suffix, so Stop-Process -Name yy and taskkill /IM yy.exe both match.
func selfNameVariants(base string) []string {
	trimmed := strings.TrimSuffix(base, ".exe")
	if trimmed == base {
		return []string{base, base + ".exe"}
	}
	return []string{base, trimmed}
}

// selfKillProhibition returns the red line for a local command or typed text
// that would end yy's own process.
func selfKillProhibition(text string) *Prohibition {
	if !selfKillText(text, currentSelfProcess()) {
		return nil
	}
	return selfKillRefusal()
}

// selfKillRefusal is the prohibition selfKillProhibition and desktop_procs'
// own-PID refusal share.
func selfKillRefusal() *Prohibition {
	return &Prohibition{
		Code: "SELF_PROCESS_KILL",
		Reason: "这条命令会结束 yy 自身进程（PID 或进程名匹配正在运行的 yy），无论谁批准都不能执行：" +
			"强杀 yy 会中断当前回合，未保存的回复与回合状态都会丢失。",
		Alternative: "清理残留进程前先用 `Get-Process -Id <PID> | Select-Object Id, ProcessName`（或 `tasklist /FI \"PID eq <PID>\"`）" +
			"确认进程身份，只结束确认不是 yy 的 PID；需要重启 yy 时请说明原因，由用户自己关闭或重启。",
	}
}

var (
	// stopProcessRe finds Stop-Process and its aliases (spps, kill) as a
	// command word; "kill.txt" is not a verb.
	stopProcessRe = regexp.MustCompile("(?i)\\b(stop-process|spps)\\b|(?:^|[\\s|;&({`\"'])kill(?:\\s|$)")
	taskkillRe    = regexp.MustCompile(`(?i)\btaskkill\b`)
	getProcessRe  = regexp.MustCompile(`(?i)\b(get-process|gps)\b`)
	pkillRe       = regexp.MustCompile(`(?i)\b(pkill|killall)\b`)

	// killActionRe matches a kill operation in the text after a Get-Process:
	// a stop verb, taskkill or a .Kill() call on a process object.
	killActionRe = regexp.MustCompile("(?i)(\\bstop-process\\b|\\bspps\\b|\\btaskkill\\b|\\.kill\\s*\\(|(?:^|[\\s|;&({`\"'])kill(?:\\s|$))")

	stopIDFlagRe   = regexp.MustCompile(`(?i)[-/](?:id|pid)\b`)
	stopNameFlagRe = regexp.MustCompile(`(?i)[-/]name\b`)
	digitsRe       = regexp.MustCompile(`\d+`)
	flagCutRe      = regexp.MustCompile(`\s+[-/][a-z]`)

	// killProbeRe matches kill -0 / kill -s 0, which only test whether a
	// process exists and do not end it.
	killProbeRe = regexp.MustCompile(`(?i)^\s*(?:-0\b|-s\s+0\b|-n\s+0\b|--signal\s+0\b)`)

	taskPidRe      = regexp.MustCompile(`(?i)[/-]pid\s+(\d+)`)
	taskImageRe    = regexp.MustCompile(`(?i)[/-]im\s+("[^"]*"|'[^']*'|[^\s/"]+)`)
	taskFilterPID  = regexp.MustCompile(`(?i)\bpid\s+eq\s+(\d+)`)
	taskFilterName = regexp.MustCompile(`(?i)\bimagename\s+eq\s+("[^"]*"|'[^']*'|[^\s"]+)`)

	whereRe    = regexp.MustCompile(`(?i)\b(where-object|where)\b|\?`)
	whereCmpRe = regexp.MustCompile(`(?i)(?:name|processname|image)\s*(?:-eq|-like|-match|-contains|-ceq)\s*("[^"]*"|'[^']*'|[^\s}]+)`)
	wherePIDRe = regexp.MustCompile(`(?i)\b(?:processid|process_id|id|pid)\s*(?:-eq|-in)\s*(\d+)`)

	wmiPIDRe        = regexp.MustCompile(`(?i)(?:processid|process_id|pid)\s*(?:=|(?:-eq|-like)\s*)\s*['"]?(\d+)`)
	wmiNameQuoted   = regexp.MustCompile(`(?i)\b(?:name|processname|imagename)\s*(?:=|(?:-eq|-like)\s*)\s*(?:"([^"]*)"|'([^']*)')`)
	wmiNameBare     = regexp.MustCompile(`(?i)\bwmic\b[^\n]*\b(?:name|processname)\s*=\s*([a-z0-9_.*?-]+)`)
	wmicProcRe      = regexp.MustCompile(`(?i)\bwmic\b[^\n]*\bprocess\b`)
	wmicDeleteRe    = regexp.MustCompile(`(?i)\bdelete\b`)
	getProcByIDRe   = regexp.MustCompile(`(?i)getprocessbyid\s*\(\s*(\d+)\s*\)`)
	getProcByNameRe = regexp.MustCompile(`(?i)getprocessesbyname\s*\(\s*["']([^"']+)["']\s*\)`)
	directStopRe    = regexp.MustCompile(`(?i)^\s*\|\s*(stop-process|spps|kill)\b`)
)

// selfKillText reports whether text runs a local command that would kill the
// process described by self: Windows PowerShell Stop-Process/kill aliases,
// taskkill, Get-Process piped to a stop verb or .Kill(), WMI/CIM Terminate,
// .NET Process.Kill, Unix kill/pkill/killall. Pure text heuristics, but a
// spelling change alone is no longer a way past them.
func selfKillText(text string, self selfProcess) bool {
	if strings.TrimSpace(text) == "" {
		return false
	}
	low := strings.ToLower(text)
	for _, loc := range stopProcessRe.FindAllStringSubmatchIndex(low, -1) {
		verb, ok := submatch(low, loc, 1)
		if !ok {
			verb = "kill"
		}
		args := killArgs(low[loc[1]:])
		if verb == "kill" && killProbeRe.MatchString(args) {
			continue
		}
		if stopArgsTargetSelf(args, self) {
			return true
		}
	}
	for _, loc := range taskkillRe.FindAllStringIndex(low, -1) {
		if taskkillArgsTargetSelf(killArgs(low[loc[1]:]), self) {
			return true
		}
	}
	for _, loc := range getProcessRe.FindAllStringIndex(low, -1) {
		if getProcessKillsSelf(low[loc[1]:], self) {
			return true
		}
	}
	for _, loc := range pkillRe.FindAllStringSubmatchIndex(low, -1) {
		args := killArgsNoPipe(low[loc[1]:])
		if pkillArgsTargetSelf(args, self) {
			return true
		}
	}
	if wmiKillsSelf(low, self) {
		return true
	}
	return dotNetKillsSelf(low, self)
}
