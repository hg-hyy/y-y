// The ssh tool: runs one command on a remote host over SSH. It authenticates
// with the person's keys (ssh-agent through SSH_AUTH_SOCK, or the private
// keys in ~/.ssh), resolves ~/.ssh/config aliases, and checks the host key
// against ~/.ssh/known_hosts. Passwords are never prompted for: a command
// that needs a TTY or a password fails instead of hanging the turn.
package tools

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/crypto/ssh/knownhosts"
)

// sshDialTimeout bounds how long reaching the host and finishing the handshake
// may take, separate from the command's own timeout.
const sshDialTimeout = 15 * time.Second

// sshTarget is where a call connects and as whom.
type sshTarget struct {
	host     string
	user     string
	port     int
	identity string
}

// RunSSH runs one command on a remote host and returns its combined output
// with the exit code, in the same shape as bash's result.
func RunSSH(ctx context.Context, in SSHInput) (string, error) {
	command := strings.TrimSpace(in.Command)
	if command == "" {
		return "", errors.New("the command is empty")
	}
	target, err := resolveSSH(in.Host, in.Port, in.IdentityFile)
	if err != nil {
		return "", err
	}
	timeout := DefaultTimeout
	if in.TimeoutS > 0 {
		timeout = time.Duration(in.TimeoutS) * time.Second
	}
	if timeout > MaxTimeout {
		timeout = MaxTimeout
	}
	client, err := dialSSH(ctx, target)
	if err != nil {
		return "", err
	}
	defer client.Close()
	addr := sshAddr(target)
	session, err := client.NewSession()
	if err != nil {
		return "", fmt.Errorf("ssh %s@%s: %v", target.user, addr, err)
	}
	defer session.Close()

	var stdout, stderr lockedBuffer
	session.Stdout = &stdout
	session.Stderr = &stderr
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- session.Run(command) }()

	res := ShellResult{}
	select {
	case err := <-done:
		if err != nil {
			var exitErr *ssh.ExitError
			var missing *ssh.ExitMissingError
			switch {
			case errors.As(err, &exitErr):
				res.Code = exitErr.ExitStatus()
			case errors.As(err, &missing):
				return "", fmt.Errorf("ssh %s@%s: the command ended without an exit status (connection lost)", target.user, addr)
			default:
				return "", fmt.Errorf("ssh %s@%s: %v", target.user, addr, err)
			}
		}
	case <-runCtx.Done():
		_ = session.Close()
		_ = client.Close()
		// Let the session's output copies stop before reading the buffers;
		// closing the session does not guarantee Run has returned yet.
		select {
		case <-done:
		case <-time.After(time.Second):
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		res.TimedOut = true
	}
	res.Stdout = decodeOutput(stdout.Bytes())
	res.Stderr = decodeOutput(stderr.Bytes())
	return FormatShellResult(res, timeout, DefaultOutputMaxChars), nil
}

// sshAddr is the host:port a target connects to.
func sshAddr(target sshTarget) string {
	return net.JoinHostPort(target.host, strconv.Itoa(target.port))
}

// dialSSH opens one authenticated SSH connection to target: keys or
// ssh-agent only, the host key checked against known_hosts, and the TCP dial
// and handshake bounded by sshDialTimeout and by ctx. Callers close the
// returned client when they are done. The error messages are the ones the
// ssh tool has always shown.
func dialSSH(ctx context.Context, target sshTarget) (*ssh.Client, error) {
	auths, closeAuth, err := sshAuth(target.identity)
	if err != nil {
		return nil, err
	}
	defer closeAuth()
	hostKey, err := sshHostKeyCallback()
	if err != nil {
		return nil, err
	}
	addr := sshAddr(target)
	dialer := net.Dialer{Timeout: sshDialTimeout}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("cannot reach %s: %v", addr, err)
	}
	cfg := &ssh.ClientConfig{
		User:            target.user,
		Auth:            auths,
		HostKeyCallback: hostKey,
		Timeout:         sshDialTimeout,
	}
	// Let ctx's deadline and cancellation interrupt the handshake too, not
	// just the TCP dial; the deadline is cleared once the handshake is done
	// so a caller's context does not cut off an established connection.
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	stop := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-stop:
		}
	}()
	cc, chans, reqs, err := ssh.NewClientConn(conn, addr, cfg)
	close(stop)
	if err != nil {
		_ = conn.Close()
		if ctx.Err() != nil {
			return nil, fmt.Errorf("cannot reach %s: %v", addr, ctx.Err())
		}
		return nil, fmt.Errorf("ssh %s@%s: %v (only key or ssh-agent login is supported, not a password)", target.user, addr, err)
	}
	_ = conn.SetDeadline(time.Time{})
	return ssh.NewClient(cc, chans, reqs), nil
}

// lockedBuffer is a bytes.Buffer that stays safe to read while the SSH
// session's copy goroutines are still writing to it, as they may be when a
// command times out and the call returns early.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) Bytes() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]byte(nil), b.buf.Bytes()...)
}

// resolveSSH turns the call's host into a target: user@host, host:port and
// ~/.ssh/config aliases are understood; an explicit port or identity_file
// wins over the config.
func resolveSSH(input string, port int, identity string) (sshTarget, error) {
	t := sshTarget{port: 22}
	alias := strings.TrimSpace(input)
	if alias == "" {
		return sshTarget{}, errors.New("host is empty")
	}
	if at := strings.LastIndex(alias, "@"); at > 0 {
		t.user = alias[:at]
		alias = alias[at+1:]
	}
	if h, p, ok := splitSSHPort(alias); ok {
		alias = h
		t.port = p
	}
	t.host = alias
	if c := sshConfigLookup(alias); c.hostName != "" || c.user != "" || c.port > 0 || c.identity != "" {
		if c.hostName != "" {
			t.host = c.hostName
		}
		if c.user != "" && t.user == "" {
			t.user = c.user
		}
		if c.port > 0 {
			t.port = c.port
		}
		if c.identity != "" {
			t.identity = expandHome(c.identity)
		}
	}
	if port > 0 {
		t.port = port
	}
	if strings.TrimSpace(identity) != "" {
		t.identity = expandHome(strings.TrimSpace(identity))
	}
	if t.user == "" {
		t.user = currentUsername()
	}
	if t.host == "" {
		return sshTarget{}, errors.New("host is empty")
	}
	if t.user == "" {
		return sshTarget{}, errors.New("no user: write the host as user@host")
	}
	return t, nil
}

// splitSSHPort splits host:port (or [v6]:port); a bare host has no port.
func splitSSHPort(s string) (string, int, bool) {
	h, p, err := net.SplitHostPort(s)
	if err != nil {
		return s, 0, false
	}
	n, err := strconv.Atoi(p)
	if err != nil || n <= 0 {
		return s, 0, false
	}
	return h, n, true
}

// currentUsername is the local account's name without its domain.
func currentUsername() string {
	if u, err := user.Current(); err == nil && u.Username != "" {
		name := u.Username
		if i := strings.LastIndexAny(name, `\/`); i >= 0 {
			name = name[i+1:]
		}
		return name
	}
	for _, key := range []string{"USER", "USERNAME"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}
	return ""
}

// sshConfigEntry is what ~/.ssh/config says about one host.
type sshConfigEntry struct {
	hostName string
	user     string
	port     int
	identity string
}

// sshConfigLookup reads ~/.ssh/config and returns the options set for host:
// a Host block matches by alias, hostname or glob pattern (with ! negation),
// global options before the first Host apply to every host, and the first
// value found for an option wins, as in OpenSSH.
func sshConfigLookup(host string) sshConfigEntry {
	home, err := os.UserHomeDir()
	if err != nil || host == "" {
		return sshConfigEntry{}
	}
	data, err := os.ReadFile(filepath.Join(home, ".ssh", "config"))
	if err != nil {
		return sshConfigEntry{}
	}
	var out sshConfigEntry
	active := true
	for _, raw := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value := splitSSHConfigLine(line)
		if key == "" {
			continue
		}
		switch strings.ToLower(key) {
		case "host":
			active = sshHostMatches(value, host)
			continue
		case "match":
			// Match blocks use criteria this resolver does not evaluate.
			active = false
			continue
		}
		if !active {
			continue
		}
		switch strings.ToLower(key) {
		case "hostname":
			if out.hostName == "" {
				out.hostName = sshFirstField(value)
			}
		case "user":
			if out.user == "" {
				out.user = sshFirstField(value)
			}
		case "port":
			if out.port == 0 {
				if n, err := strconv.Atoi(sshFirstField(value)); err == nil && n > 0 {
					out.port = n
				}
			}
		case "identityfile":
			if out.identity == "" {
				out.identity = value
			}
		}
	}
	return out
}

// splitSSHConfigLine splits "Key Value" or "Key=Value" and strips quotes.
func splitSSHConfigLine(line string) (string, string) {
	i := strings.IndexAny(line, " \t=")
	if i < 0 {
		return line, ""
	}
	key := strings.TrimSpace(line[:i])
	value := strings.TrimSpace(strings.TrimLeft(line[i:], "= \t"))
	if len(value) >= 2 {
		if (value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'') {
			value = value[1 : len(value)-1]
		}
	}
	return key, value
}

func sshFirstField(s string) string {
	if f := strings.Fields(s); len(f) > 0 {
		return f[0]
	}
	return ""
}

// sshHostMatches reports whether any Host pattern matches host, honoring !
// negations.
func sshHostMatches(patterns, host string) bool {
	host = strings.ToLower(host)
	matched := false
	for _, p := range strings.Fields(patterns) {
		neg := strings.HasPrefix(p, "!")
		p = strings.TrimPrefix(p, "!")
		ok, err := filepath.Match(strings.ToLower(p), host)
		if err != nil {
			continue
		}
		if ok {
			if neg {
				return false
			}
			matched = true
		}
	}
	return matched
}

// expandHome turns ~ and ~/x into the user's home folder.
func expandHome(p string) string {
	if p != "~" && !strings.HasPrefix(p, "~/") && !strings.HasPrefix(p, `~\`) {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return p
	}
	if p == "~" {
		return home
	}
	return filepath.Join(home, p[2:])
}

// sshAuth collects the ways this call can authenticate: an agent through
// SSH_AUTH_SOCK when one is set, and the private keys in ~/.ssh (or the one
// identity_file names). closeAuth releases the agent connection.
func sshAuth(identity string) ([]ssh.AuthMethod, func(), error) {
	var auths []ssh.AuthMethod
	closeAuth := func() {}
	if sock := strings.TrimSpace(os.Getenv("SSH_AUTH_SOCK")); sock != "" {
		if conn, err := net.Dial("unix", sock); err == nil {
			ag := agent.NewClient(conn)
			auths = append(auths, ssh.PublicKeysCallback(ag.Signers))
			closeAuth = func() { _ = conn.Close() }
		}
	}
	var problems []string
	for _, p := range sshKeyFiles(identity) {
		data, err := os.ReadFile(p)
		if err != nil {
			problems = append(problems, p+": "+err.Error())
			continue
		}
		signer, err := ssh.ParsePrivateKey(data)
		if err != nil {
			var missing *ssh.PassphraseMissingError
			if errors.As(err, &missing) {
				problems = append(problems, p+": needs a passphrase (load it into ssh-agent and set SSH_AUTH_SOCK)")
			} else {
				problems = append(problems, p+": "+err.Error())
			}
			continue
		}
		auths = append(auths, ssh.PublicKeys(signer))
	}
	if len(auths) == 0 {
		closeAuth()
		if len(problems) > 0 {
			return nil, nil, fmt.Errorf("no usable SSH key: %s", strings.Join(problems, "; "))
		}
		return nil, nil, errors.New("no SSH key found: create ~/.ssh/id_ed25519, pass identity_file, or start ssh-agent")
	}
	return auths, closeAuth, nil
}

// sshKeyFiles is the private keys to try: identity when given, otherwise the
// usual key names in ~/.ssh that exist.
func sshKeyFiles(identity string) []string {
	if strings.TrimSpace(identity) != "" {
		return []string{expandHome(strings.TrimSpace(identity))}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	var out []string
	for _, name := range []string{"id_ed25519", "id_ecdsa", "id_rsa"} {
		p := filepath.Join(home, ".ssh", name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			out = append(out, p)
		}
	}
	return out
}

// sshHostKeyCallback verifies the host against ~/.ssh/known_hosts (and
// known_hosts2 when present). Without a known_hosts file the call is refused
// with the way to trust the host, so a first connection never trusts blindly.
func sshHostKeyCallback() (ssh.HostKeyCallback, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("cannot find the home folder: %v", err)
	}
	var paths []string
	for _, name := range []string{"known_hosts", "known_hosts2"} {
		p := filepath.Join(home, ".ssh", name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			paths = append(paths, p)
		}
	}
	if len(paths) == 0 {
		return nil, errors.New("no ~/.ssh/known_hosts: connect once with the ssh command to trust the host first")
	}
	cb, err := knownhosts.New(paths...)
	if err != nil {
		return nil, fmt.Errorf("known_hosts: %v", err)
	}
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		if err := cb(hostname, remote, key); err != nil {
			return fmt.Errorf("host key check failed for %s: %v", hostname, err)
		}
		return nil
	}, nil
}
