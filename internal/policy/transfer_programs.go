package policy

import "strings"

// isTransferProgram reports whether base has a structured destination parser
// in programShellTargets, so its non-target arguments must not be scanned for
// stray http URLs.
func isTransferProgram(base string) bool {
	switch base {
	case "curl", "wget", "invoke-webrequest", "invoke-restmethod", "iwr", "irm",
		"nc", "netcat", "ftp", "scp", "sftp", "ssh", "git":
		return true
	}
	return false
}

func programShellTargets(base string, args []string) []shellTarget {
	switch base {
	case "curl", "wget":
		return transferPositional(base, args)
	case "invoke-webrequest", "invoke-restmethod", "iwr", "irm":
		return psWebTargets(args)
	case "nc", "netcat":
		if h := transferHostArg(args, ncValueOpts); h != "" {
			return []shellTarget{{host: h, plaintext: true}}
		}
	case "ftp":
		if h := transferHostArg(args, ftpValueOpts); h != "" {
			return []shellTarget{{host: h, plaintext: true}}
		}
	case "scp", "sftp":
		var out []shellTarget
		for _, h := range scpHosts(base, args) {
			out = append(out, shellTarget{host: h, plaintext: false})
		}
		return out
	case "ssh":
		return sshShellTargets(args)
	case "git":
		return gitShellTargets(args)
	}
	return nil
}

var sshShellValueOpts = map[string]bool{
	"-b": true, "-c": true, "-D": true, "-E": true, "-F": true, "-I": true,
	"-i": true, "-J": true, "-L": true, "-l": true, "-m": true, "-O": true,
	"-o": true, "-p": true, "-Q": true, "-R": true, "-S": true, "-W": true, "-w": true,
}

// sshShellTargets reads the destination host of an OpenSSH client command,
// including its ssh_config HostName alias resolution. Remote command words
// after the destination are not treated as more hosts.
func sshShellTargets(args []string) []shellTarget {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "-") && a != "-" {
			if sshShellValueOpts[a] && i+1 < len(args) {
				i++
			}
			continue
		}
		var out []shellTarget
		for _, h := range sshHosts(a) {
			out = append(out, shellTarget{host: h, plaintext: false})
		}
		return out
	}
	return nil
}

// gitShellTargets reads explicit http(s):// remote URLs from git arguments;
// scp-style git@host:path and host:path remotes use SSH, not plain HTTP.
func gitShellTargets(args []string) []shellTarget {
	var out []shellTarget
	for _, a := range args {
		for _, raw := range urlPattern.FindAllString(a, -1) {
			if t, ok := transferTarget(raw); ok {
				out = append(out, t)
			}
		}
	}
	return out
}
