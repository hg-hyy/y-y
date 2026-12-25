// rg: search the workspace with ripgrep. The tool is read-only: the path is
// checked against the same sandbox boundary as read_file, and rg runs with
// the workspace folder as its working directory so every match names a file
// relative to it.
package tools

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"yy/internal/procjob"
	"yy/internal/yyignore"
)

const (
	// DefaultSearchResults is how many matching lines rg returns when the
	// model names no limit.
	DefaultSearchResults = 50
	// MaxSearchResults caps one rg call.
	MaxSearchResults = 200
	// searchTimeout bounds one rg run, so a huge tree cannot hang a turn.
	searchTimeout = 30 * time.Second
)

// Search runs ripgrep for pattern under the workspace and returns the
// matching lines as path:line:text. It stops once maxResults lines have been
// collected, and says so when more were cut off.
func (w Workspace) Search(ctx context.Context, in RGInput) (string, error) {
	if w.Unavailable != nil {
		return "", w.Unavailable
	}
	pattern := in.Pattern
	if strings.TrimSpace(pattern) == "" {
		return "", errors.New("the pattern is empty")
	}
	rg, err := exec.LookPath("rg")
	if err != nil {
		return "", errors.New("rg (ripgrep) is not installed or not on PATH; use bash with grep, or install ripgrep")
	}
	root := w.Root
	if root == "" {
		return "", errors.New("there is no workspace folder to search; open the chat under a project folder or fix the default workspace")
	}
	path := strings.TrimSpace(in.Path)
	if path == "" {
		path = "."
	}
	abs, err := w.guard().CheckRead(path)
	if err != nil {
		return "", fmt.Errorf("search refused: %w", err)
	}
	argPath, err := filepath.Rel(root, abs)
	if err != nil {
		argPath = abs
	}
	if argPath == "" {
		argPath = "."
	}
	max := in.MaxResults
	if max <= 0 {
		max = DefaultSearchResults
	}
	if max > MaxSearchResults {
		max = MaxSearchResults
	}
	args := []string{
		"--line-number", "--no-heading", "--color", "never",
		"--with-filename", "--max-columns", "400", "--max-columns-preview",
	}
	if in.IgnoreCase {
		args = append(args, "--ignore-case")
	}
	if g := strings.TrimSpace(in.Glob); g != "" {
		args = append(args, "--glob", g)
	}
	// The workspace's .yyignore adds to rg's own ignores (.gitignore,
	// hidden files) the way it adds to snapshots and @ mentions.
	if file, ok := yyignore.File(root); ok {
		args = append(args, "--ignore-file", file)
	}
	args = append(args, "-e", pattern, "--", argPath)

	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithTimeout(ctx, searchTimeout)
	defer cancel()
	cmd := exec.CommandContext(runCtx, rg, args...)
	cmd.Dir = root
	procjob.Prepare(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("could not start rg: %v", err)
	}
	var lines []string
	truncated := false
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		if len(lines) >= max {
			truncated = true
			cancel()
			break
		}
		lines = append(lines, scanner.Text())
	}
	scanErr := scanner.Err()
	waitErr := cmd.Wait()
	if truncated {
		return strings.Join(lines, "\n") + fmt.Sprintf("\n… stopped after %d matches; narrow the pattern, glob or path for more", max), nil
	}
	if scanErr != nil && len(lines) == 0 {
		return "", fmt.Errorf("could not read rg output: %v", scanErr)
	}
	if waitErr != nil && len(lines) == 0 {
		code := -1
		if cmd.ProcessState != nil {
			code = cmd.ProcessState.ExitCode()
		}
		// rg exits 1 when nothing matched, which is an answer, not an error.
		if code == 1 {
			return fmt.Sprintf("No matches for %q in %s.", pattern, displaySearchPath(argPath)), nil
		}
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = waitErr.Error()
		}
		return "", fmt.Errorf("rg: %s", msg)
	}
	if len(lines) == 0 {
		return fmt.Sprintf("No matches for %q in %s.", pattern, displaySearchPath(argPath)), nil
	}
	return strings.Join(lines, "\n"), nil
}

// displaySearchPath names the searched path in a no-match answer: the
// workspace itself reads as ".".
func displaySearchPath(path string) string {
	if path == "." || path == "" {
		return "the workspace"
	}
	return path
}
