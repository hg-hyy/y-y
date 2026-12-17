// The stdio transport of an MCP server: the server command starts through
// procjob, so it joins a Job Object before its first instruction runs and
// ends with yy; closing the connection waits for the process and releases
// the job.
package mcp

import (
	"context"
	"io"
	"os/exec"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"yy/internal/procjob"
)

// commandTransport starts a stdio MCP server in a Job Object instead of
// letting the SDK start the command directly.
type commandTransport struct {
	cmd       *exec.Cmd
	terminate time.Duration
}

// Connect starts the command and connects to its stdin and stdout.
func (t *commandTransport) Connect(ctx context.Context) (mcp.Connection, error) {
	stdout, err := t.cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stdin, err := t.cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	job, err := procjob.Start(t.cmd)
	if err != nil {
		return nil, err
	}
	inner := &mcp.IOTransport{Reader: io.NopCloser(stdout), Writer: stdin}
	conn, err := inner.Connect(ctx)
	if err != nil {
		job.Kill(t.cmd)
		return nil, err
	}
	td := t.terminate
	if td <= 0 {
		td = 5 * time.Second
	}
	return &jobConn{Connection: conn, cmd: t.cmd, job: job, terminate: td}, nil
}

// jobConn closes the connection, waits for the server process to exit and
// releases its job handle (whose kill-on-close ends any process left).
type jobConn struct {
	mcp.Connection
	cmd       *exec.Cmd
	job       *procjob.Job
	terminate time.Duration
	once      sync.Once
}

func (c *jobConn) Close() error {
	err := c.Connection.Close()
	c.once.Do(func() {
		done := make(chan struct{})
		go func() {
			_ = c.cmd.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(c.terminate):
			c.job.Kill(c.cmd)
			select {
			case <-done:
			case <-time.After(2 * time.Second):
			}
		}
		c.job.Close()
	})
	return err
}
