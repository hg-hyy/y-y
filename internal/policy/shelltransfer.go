package policy

import (
	"net"
	"net/url"
	"strings"
)

// shellTarget is one remote host a shell command reaches, and whether the
// connection is plaintext.
type shellTarget struct {
	host      string
	plaintext bool
}

// shellTargets lists every host a shell command's text names: http(s)
// addresses, then the positional targets of command-line transfer programs,
// whose address may be written without a scheme (curl 1.2.3.4/x).
func shellTargets(command string) []shellTarget {
	var out []shellTarget
	seen := map[string]int{}
	add := func(host string, plaintext bool) {
		host = NormalizeHost(host)
		if host == "" {
			return
		}
		if i, ok := seen[host]; ok {
			if plaintext {
				out[i].plaintext = true
			}
			return
		}
		seen[host] = len(out)
		out = append(out, shellTarget{host: host, plaintext: plaintext})
	}
	for _, t := range shellSegmentTargets(command, 0) {
		add(t.host, t.plaintext)
	}
	return out
}

// shellSegmentTargets reads destinations from each simple command's program
// arguments, so an http URL inside a proxy option, header or request body is
// not mistaken for a transfer target. Non-transfer interpreters fall back to
// literal URLs in their own segment, and shell wrappers are unwrapped.
func shellSegmentTargets(text string, depth int) []shellTarget {
	if depth > maxProgramDepth {
		return nil
	}
	var out []shellTarget
	for _, seg := range shellSegments(text) {
		start := 0
		for start < len(seg) && seg[start].op {
			start++
		}
		if start >= len(seg) {
			continue
		}
		base := shellBase(seg[start].text)
		words := make([]string, 0, len(seg))
		args := make([]string, 0, len(seg))
		for _, t := range seg[start+1:] {
			if !t.op {
				words = append(words, t.text)
				args = append(args, t.text)
			}
		}
		if len(seg[start:]) > 0 {
			words = append([]string{seg[start].text}, words...)
		}
		if inner := wrapperInner(seg); inner != "" {
			out = append(out, shellSegmentTargets(inner, depth+1)...)
			continue
		}
		if isTransferProgram(base) {
			out = append(out, programShellTargets(base, args)...)
			continue
		}
		segText := strings.Join(words, " ")
		if networkProgramPattern.MatchString(segText) {
			for _, raw := range urlPattern.FindAllString(segText, -1) {
				if u, err := url.Parse(raw); err == nil {
					out = append(out, shellTarget{host: u.Hostname(), plaintext: strings.EqualFold(u.Scheme, "http")})
				}
			}
		}
	}
	return out
}

// Options of curl and wget that take a value, so the value is not mistaken
// for the target address.
var (
	curlValueOpts = map[string]bool{
		"-o": true, "-d": true, "-H": true, "-X": true, "-u": true, "-F": true,
		"-A": true, "-e": true, "-b": true, "-c": true, "-T": true, "-x": true,
		"-w": true, "-m": true, "-K": true, "-E": true, "-U": true, "-r": true,
		"-C": true, "-D": true, "-Y": true, "-y": true, "-z": true, "-t": true,
		"-P": true, "-Q": true,
		"--output": true, "--data": true, "--data-raw": true, "--data-binary": true,
		"--data-urlencode": true, "--data-ascii": true, "--header": true,
		"--request": true, "--user": true, "--form": true, "--form-string": true,
		"--user-agent": true, "--referer": true, "--cookie": true,
		"--cookie-jar": true, "--upload-file": true, "--proxy": true,
		"--write-out": true, "--max-time": true, "--connect-timeout": true,
		"--retry": true, "--retry-delay": true, "--retry-max-time": true,
		"--config": true, "--cert": true, "--cacert": true, "--capath": true,
		"--key": true, "--resolve": true, "--connect-to": true,
		"--interface": true, "--limit-rate": true, "--max-filesize": true,
		"--range": true, "--dump-header": true, "--output-dir": true,
		"--proxy-user": true, "--oauth2-bearer": true, "--url": true,
	}
	wgetValueOpts = map[string]bool{
		"-O": true, "-o": true, "-a": true, "-P": true, "-U": true, "-e": true,
		"-t": true, "-T": true, "-w": true, "-Q": true, "-l": true, "-A": true,
		"-R": true, "-D": true, "-I": true, "-X": true, "-B": true, "-i": true,
		"--output-document": true, "--output-file": true, "--append-output": true,
		"--directory-prefix": true, "--user-agent": true, "--execute": true,
		"--tries": true, "--timeout": true, "--wait": true, "--quota": true,
		"--level": true, "--accept": true, "--reject": true, "--domains": true,
		"--include-directories": true, "--exclude-directories": true,
		"--base": true, "--input-file": true, "--header": true, "--user": true,
		"--password": true, "--post-data": true, "--post-file": true,
		"--method": true, "--body-data": true, "--body-file": true,
		"--ca-certificate": true, "--certificate": true, "--private-key": true,
		"--bind-address": true, "--limit-rate": true, "--load-cookies": true,
		"--save-cookies": true, "--referer": true, "--http-user": true,
		"--http-password": true,
	}
	// Options of nc/netcat that take a value before the host argument.
	ncValueOpts = map[string]bool{
		"-p": true, "-s": true, "-w": true, "-q": true, "-x": true, "-X": true,
		"-i": true, "-e": true, "-c": true, "-O": true, "-T": true, "-V": true,
		"-I": true,
	}
	// ftp takes only boolean switches before the host in the usual forms.
	ftpValueOpts = map[string]bool{}
	// Options of scp/sftp that take a value before the host argument.
	scpValueOpts = map[string]bool{
		"-P": true, "-i": true, "-o": true, "-F": true, "-c": true, "-l": true,
		"-S": true, "-J": true, "-D": true, "-X": true, "-b": true, "-B": true,
		"-R": true, "-s": true,
	}
)

// transferPositional returns the host-like positional arguments of curl or
// wget, skipping option flags and their values. An address written with a
// scheme keeps its scheme's plaintext flag; one written without a scheme is
// plain http, which is what both programs use by default.
func transferPositional(program string, args []string) []shellTarget {
	valueOpts := curlValueOpts
	if program == "wget" {
		valueOpts = wgetValueOpts
	}
	var out []shellTarget
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "-") && a != "-" {
			name := a
			value := ""
			hasValue := false
			if eq := strings.IndexByte(a, '='); eq > 0 && strings.HasPrefix(a, "--") {
				name, value, hasValue = a[:eq], a[eq+1:], true
			}
			if valueOpts[strings.ToLower(name)] {
				if strings.EqualFold(name, "--url") {
					if hasValue {
						if t, ok := transferTarget(value); ok {
							out = append(out, t)
						}
					} else if i+1 < len(args) {
						i++
						if t, ok := transferTarget(args[i]); ok {
							out = append(out, t)
						}
					}
					continue
				}
				if !hasValue {
					i++ // skip the option's value
				}
				continue
			}
			// A glued short option value (-oout.txt, -d@file) has no separate
			// argument to skip, and a long option without a value has nothing
			// to skip either.
			continue
		}
		if a == "-" {
			continue
		}
		if t, ok := transferTarget(a); ok {
			out = append(out, t)
		}
	}
	return out
}

// psWebValueOpts lists PowerShell Invoke-WebRequest / Invoke-RestMethod
// options that take a separate value, so their value is never mistaken for
// the request target (for example the 5 in -TimeoutSec 5 or POST in -Method
// POST). Switch parameters without a value are deliberately absent.
var psWebValueOpts = map[string]bool{
	"-method": true, "-body": true, "-headers": true, "-timeoutsec": true,
	"-contenttype": true, "-credential": true, "-proxy": true,
	"-proxycredential": true, "-useragent": true, "-maximumredirection": true,
	"-outfile": true, "-infile": true, "-sessionvariable": true,
	"-authentication": true, "-token": true,
	"-erroraction": true, "-ea": true, "-errorvariable": true, "-ev": true,
}

// psWebTargets reads the request targets of PowerShell's web cmdlets (and
// their built-in aliases iwr / irm): -Uri in its separate, =-glued or :-glued
// form, plus the first positional target. PowerShell treats a target without
// a scheme such as host:port/x as plain http, which transferTarget records.
func psWebTargets(args []string) []shellTarget {
	var out []shellTarget
	addArg := func(v string) {
		if t, ok := transferTarget(v); ok {
			out = append(out, t)
		}
	}
	positionalSeen := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "-") && a != "-" {
			name := strings.ToLower(a)
			val := ""
			hasInline := false
			if p, v, ok := splitPSFlag(a); ok {
				name, val, hasInline = p, v, true
			}
			if name == "-uri" {
				if hasInline {
					addArg(val)
				} else if i+1 < len(args) {
					i++
					addArg(args[i])
				}
				continue
			}
			if psWebValueOpts[name] && !hasInline && i+1 < len(args) {
				i++ // skip the option's value
			}
			continue
		}
		if !positionalSeen && a != "-" {
			positionalSeen = true
			addArg(a)
		}
	}
	return out
}

// transferTarget parses one curl or wget operand as a host and its
// plaintext flag.
func transferTarget(arg string) (shellTarget, bool) {
	h := hostFromBareURL(arg)
	if h == "" {
		return shellTarget{}, false
	}
	plaintext := true
	if strings.Contains(arg, "://") {
		u, err := url.Parse(arg)
		plaintext = err != nil || strings.EqualFold(u.Scheme, "http")
	}
	return shellTarget{host: h, plaintext: plaintext}, true
}

// transferHostArg returns the first positional host argument of nc or ftp.
func transferHostArg(args []string, valueOpts map[string]bool) string {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "-") && a != "-" {
			if valueOpts[a] && i+1 < len(args) {
				i++
			}
			continue
		}
		if h := hostAlias(a); h != "" {
			return h
		}
	}
	return ""
}

// scpHosts returns the remote hosts named by the arguments of scp or sftp:
// scp takes [user@]host:path, sftp takes [user@]host or sftp://host/path.
func scpHosts(program string, args []string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "-") && a != "-" {
			if scpValueOpts[a] && i+1 < len(args) {
				i++
			}
			continue
		}
		if strings.Contains(a, "://") {
			if h := hostOf(a); h != "" {
				out = append(out, h)
			}
			continue
		}
		s := a
		if at := strings.LastIndex(s, "@"); at > 0 {
			s = s[at+1:]
		}
		if program == "scp" {
			// A remote operand carries a colon before any slash; a Windows
			// drive path (C:\x) is local.
			colon := strings.IndexByte(s, ':')
			if colon <= 0 || strings.ContainsAny(s[:colon], `/\`) {
				continue
			}
			// Windows drive paths (C:\x, C:/x or bare C:) are local even
			// though they carry a colon right after one letter.
			if colon == 1 && s[1] == ':' && ((s[0] >= 'A' && s[0] <= 'Z') || (s[0] >= 'a' && s[0] <= 'z')) &&
				(len(s) == 2 || s[2] == '\\' || s[2] == '/') {
				continue
			}
			if h := hostAlias(s[:colon]); h != "" {
				out = append(out, h)
			}
			continue
		}
		if colon := strings.IndexByte(s, ':'); colon > 0 && !strings.ContainsAny(s[:colon], `/\`) {
			s = s[:colon]
		}
		if h := hostAlias(s); h != "" {
			out = append(out, h)
		}
	}
	return out
}

// bareHost extracts a host from an address that may omit the scheme and may
// carry userinfo, a port or a path: example.com, example.com:80/x,
// user@1.2.3.4/x, [2001:db8::1]:8080/x.
func bareHost(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || strings.ContainsAny(s, `\`) {
		return ""
	}
	if strings.Contains(s, "://") {
		return hostOf(s)
	}
	if at := strings.LastIndex(s, "@"); at > 0 {
		s = s[at+1:]
	}
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "[") {
		end := strings.IndexByte(s, ']')
		if end < 0 {
			return ""
		}
		return NormalizeHost(s[1:end])
	}
	hadPort := false
	if i := strings.LastIndexByte(s, ':'); i > 0 {
		port := s[i+1:]
		if port == "" || allDigits(port) {
			s = s[:i]
			hadPort = true
		} else if strings.Count(s, ":") < 2 {
			// A single colon with a non-numeric port is not host:port;
			// multiple colons may still be an unbracketed IPv6 literal.
			return ""
		}
	}
	if s == "" {
		return ""
	}
	if !hadPort && net.ParseIP(s) == nil && !strings.Contains(s, ".") && !strings.EqualFold(s, "localhost") {
		return ""
	}
	return NormalizeHost(s)
}

// hostFromBareURL is bareHost for transfer targets: a host without a dot is
// accepted only when it is an IP literal, localhost or carries a port.
func hostFromBareURL(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || strings.ContainsAny(s, `\`) {
		return ""
	}
	if strings.Contains(s, "://") {
		return hostOf(s)
	}
	return bareHost(s)
}

// hostAlias normalizes a host operand that is known to be a host name, such
// as the host part of scp's host:path; a short alias without a dot is
// accepted.
func hostAlias(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || strings.ContainsAny(s, `/\ `) {
		return ""
	}
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		s = s[1 : len(s)-1]
	}
	return NormalizeHost(s)
}
