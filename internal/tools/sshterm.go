// The SSH terminal: an interactive remote shell for the right-panel terminal.
// It is the person's own terminal on another machine, not a model tool: it
// connects with the same ~/.ssh/config aliases, keys/agent and known_hosts
// check as the ssh tool, requests a PTY and passes bytes through unchanged.
package tools

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/crypto/ssh"
)

// SSHTerminal is one remote shell session behind the terminal view. It
// implements io.ReadWriteCloser and Resize(cols, rows) error, which the
// terminal plugin calls as its view changes size.
type SSHTerminal struct {
	client  *ssh.Client
	session *ssh.Session
	in      io.WriteCloser
	out     io.Reader

	mu       sync.Mutex
	cols     int
	rows     int
	addr     string
	closed   bool
	closeErr error
}

// OpenSSHTerminal connects to target (user@host, host:port, ~/.ssh/config
// alias or user@host:port) and starts the remote shell on a PTY of cols x
// rows. identity is an optional private key path.
func OpenSSHTerminal(ctx context.Context, target, identity string, cols, rows int) (*SSHTerminal, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	t, err := resolveSSH(target, 0, identity)
	if err != nil {
		return nil, err
	}
	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 24
	}
	auths, closeAuth, err := sshAuth(t.identity)
	if err != nil {
		return nil, err
	}
	defer closeAuth()
	hostKey, err := sshHostKeyCallback()
	if err != nil {
		return nil, err
	}
	addr := net.JoinHostPort(t.host, strconv.Itoa(t.port))
	dialer := net.Dialer{Timeout: sshDialTimeout}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("cannot reach %s: %v", addr, err)
	}
	cfg := &ssh.ClientConfig{
		User:            t.user,
		Auth:            auths,
		HostKeyCallback: hostKey,
		Timeout:         sshDialTimeout,
	}
	cc, chans, reqs, err := ssh.NewClientConn(conn, addr, cfg)
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("ssh %s@%s: %v (only key or ssh-agent login is supported, not a password)", t.user, addr, err)
	}
	client := ssh.NewClient(cc, chans, reqs)
	session, err := client.NewSession()
	if err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("ssh %s@%s: %v", t.user, addr, err)
	}
	modes := ssh.TerminalModes{
		ssh.ECHO:          1,
		ssh.TTY_OP_ISPEED: 14400,
		ssh.TTY_OP_OSPEED: 14400,
	}
	if err := session.RequestPty("xterm-256color", rows, cols, modes); err != nil {
		_ = session.Close()
		_ = client.Close()
		return nil, fmt.Errorf("ssh %s@%s: the server refused a terminal: %v", t.user, addr, err)
	}
	stdin, err := session.StdinPipe()
	if err != nil {
		_ = session.Close()
		_ = client.Close()
		return nil, err
	}
	stdout, err := session.StdoutPipe()
	if err != nil {
		_ = session.Close()
		_ = client.Close()
		return nil, err
	}
	if err := session.Shell(); err != nil {
		_ = session.Close()
		_ = client.Close()
		return nil, fmt.Errorf("ssh %s@%s: could not start the remote shell: %v", t.user, addr, err)
	}
	return &SSHTerminal{
		client:  client,
		session: session,
		in:      stdin,
		out:     stdout,
		cols:    cols,
		rows:    rows,
		addr:    t.user + "@" + addr,
	}, nil
}

// Addr is the user@host:port the terminal is connected to.
func (t *SSHTerminal) Addr() string {
	if t == nil {
		return ""
	}
	return t.addr
}

// Read reads what the remote shell printed.
func (t *SSHTerminal) Read(p []byte) (int, error) {
	if t == nil || t.out == nil {
		return 0, io.EOF
	}
	return t.out.Read(p)
}

// Write sends what was typed to the remote shell.
func (t *SSHTerminal) Write(p []byte) (int, error) {
	if t == nil || t.in == nil {
		return 0, io.ErrClosedPipe
	}
	return t.in.Write(p)
}

// Resize tells the remote PTY the view's new size. It is what the terminal
// plugin calls through its Conn resize interface.
func (t *SSHTerminal) Resize(cols, rows int) error {
	if t == nil || t.session == nil || cols <= 0 || rows <= 0 {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return nil
	}
	if err := t.session.WindowChange(rows, cols); err != nil {
		return err
	}
	t.cols, t.rows = cols, rows
	return nil
}

// Close ends the remote shell and its connection. It is safe to call twice.
func (t *SSHTerminal) Close() error {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	if t.closed {
		err := t.closeErr
		t.mu.Unlock()
		return err
	}
	t.closed = true
	t.mu.Unlock()
	var errs []string
	if t.in != nil {
		if err := t.in.Close(); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if t.session != nil {
		if err := t.session.Close(); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if t.client != nil {
		if err := t.client.Close(); err != nil &&
			!errors.Is(err, io.EOF) && !strings.Contains(strings.ToLower(err.Error()), "closed") {
			errs = append(errs, err.Error())
		}
	}
	t.mu.Lock()
	if len(errs) > 0 {
		t.closeErr = errors.New(strings.Join(errs, "; "))
	}
	err := t.closeErr
	t.mu.Unlock()
	return err
}
