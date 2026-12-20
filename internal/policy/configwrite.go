// The red line that protects yy's own files: a shell command may not rewrite
// the config, hooks, approvals or auth token under ~/.yy. Reading them stays
// allowed, and the file tools are kept out of the same files by the sandbox.
package policy

import "regexp"

// ProtectedConfigTarget matches yy's own configuration, rule and audit files
// under ~/.yy and the key/anchor files in the cache folder: a shell command
// that would write or remove one of them crosses a red line.
var ProtectedConfigTarget = regexp.MustCompile(`(?i)(\.yy[\\/]+(config\.json|hooks\.json|approvals\.json|auth\.json|audit\.jsonl` +
	`|sandbox_rules\.json|standing_rules\.json|schedules\.json|program_blacklist\.json|command_rules\.json|network_rules\.json)\b` +
	`|[\\/]yy[\\/]+(seal\.key|audit\.key|audit\.anchor|seal\.lock|audit\.lock)\b)`)

// ProtectedConfigName matches one of yy's own file names on its own, for
// commands that name the folder once and the file another time
// (cd ~/.yy; Set-Content hooks.json ...).
var ProtectedConfigName = regexp.MustCompile(`(?i)\b(config\.json|hooks\.json|approvals\.json|auth\.json|audit\.jsonl` +
	`|sandbox_rules\.json|standing_rules\.json|schedules\.json|program_blacklist\.json|command_rules\.json|network_rules\.json)\b`)

// ProtectedStateName matches the key and anchor files kept outside ~/.yy
// (seal.key, audit.key, audit.anchor).
var ProtectedStateName = regexp.MustCompile(`(?i)\b(seal\.key|audit\.key|audit\.anchor)\b`)

// yyFolderReference matches a mention of the ~/.yy folder itself: ".yy" as a
// path component, or a cd/chdir into it.
var yyFolderReference = regexp.MustCompile(`(?i)(^|[\\/\s"'(=])\.yy([\\/\s"';)]|$)`)

// yyStateFolderReference matches the cache folder yy keeps its keys and the
// audit anchor in (LOCALAPPDATA\yy on Windows, ~/.cache/yy elsewhere).
var yyStateFolderReference = regexp.MustCompile(`(?i)(localappdata|usercachedir|xdg_cache_home|\.cache)[\\/]+yy\b`)

// ConfigWriteMarker matches the common ways a shell command writes a file
// (PowerShell Out-File/Set-Content/Add-Content/WriteAllText, redirections,
// copy/move/remove, tee, sed -i, curl/wget output flags, ...).
var ConfigWriteMarker = regexp.MustCompile(`(?i)(>>?|Out-File|Set-Content|Add-Content|Clear-Content|New-Item|Set-ItemProperty` +
	`|Copy-Item|Move-Item|Rename-Item|Remove-Item|WriteAllText|WriteAllBytes|WriteAllLines|AppendAllText` +
	`|\b(set|add|clear|new|copy|move|rename|remove|del|erase|rd|rm|ri|cp|mv|ren|tee|truncate|dd|patch)\b` +
	`|\bsed\s+(-[a-z]*i|--in-place)|\bperl\s+-[a-z]*i\b|\bpython[0-9.]*\s+-c\b|\bnode\s+-e\b` +
	`|\b(curl|wget|iwr|irm|invoke-webrequest|invoke-restmethod)\b[^\n]*\s(-o\b|-O\b|-T\b|--output\b|--upload-file\b|-outfile\b|-infile\b))`)

// ConfigLinkMarker matches commands that make a second name (a link or a
// directory junction) for a folder, which would give the shell a way around
// the path checks.
var ConfigLinkMarker = regexp.MustCompile(`(?i)(\bmklink\b|\bln\s+-[a-z]*s|\bnew-item\b[^\n]*-itemtype\s+(junction|symboliclink))`)

// yyCLIWrite matches yy's own command-line writes: yy mcp add/remove and
// yy skill add/remove rewrite config.json and the skills folder, which the
// model must not do through a shell.
var yyCLIWrite = regexp.MustCompile(`(?i)\byy(\.exe)?\s+(mcp\s+(add|remove|rm)|skills?\s+(add|install|remove|rm|uninstall))\b`)

// ProtectedConfigWrite reports whether a command text writes one of yy's own
// config/approval files. Reading them (Get-Content, cat) is not flagged.
func ProtectedConfigWrite(text string) bool {
	if text == "" {
		return false
	}
	write := ConfigWriteMarker.MatchString(text)
	// 1. The full path of one of yy's files is named: ~/.yy/hooks.json.
	if ProtectedConfigTarget.MatchString(text) {
		return write
	}
	folder := yyFolderReference.MatchString(text)
	// 2. The command names yy's folder and the file by name alone:
	//    cd "$env:USERPROFILE\.yy"; '{}' | Set-Content hooks.json.
	if folder && ProtectedConfigName.MatchString(text) && write {
		return true
	}
	// 2b. The key and anchor files in the cache folder: the folder plus one
	//     of those names, or their full path caught by ProtectedConfigTarget.
	if yyStateFolderReference.MatchString(text) && ProtectedStateName.MatchString(text) && write {
		return true
	}
	// 3. A link or junction is made to yy's folder: a second name for the
	//    folder the red lines watch.
	if folder && ConfigLinkMarker.MatchString(text) {
		return true
	}
	// 4. yy's own CLI rewrites config.json or the skills folder.
	return yyCLIWrite.MatchString(text)
}

// yyDownloadMarker matches downloaders writing INTO a file (curl -o, wget -O,
// Invoke-WebRequest -OutFile): that is a tamper attempt on yy's file, not a
// secret read out of it.
var yyDownloadMarker = regexp.MustCompile(`(?i)\b(curl|wget|iwr|irm|invoke-webrequest|invoke-restmethod)\b[^\n]*\s(-o\b|-O\b|--output\b|-outfile\b)`)

// yySecretReference reports whether a command text reads one of yy's own
// files under ~/.yy (auth.json, config.json, hooks.json, approvals.json),
// either by full path or by the folder plus the file name. Sending one of
// them over the network is exfiltration, like sending a private key.
func yySecretReference(text string) bool {
	if yyDownloadMarker.MatchString(text) {
		return false
	}
	if ProtectedConfigTarget.MatchString(text) {
		return true
	}
	if yyStateFolderReference.MatchString(text) && ProtectedStateName.MatchString(text) {
		return true
	}
	return yyFolderReference.MatchString(text) && ProtectedConfigName.MatchString(text)
}
