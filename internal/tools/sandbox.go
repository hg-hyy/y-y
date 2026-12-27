package tools

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"yy/internal/ossandbox"
)

// sandboxSpec builds the spec for one sandboxed command: the command's
// folder and the process-wide sandbox temp root (stable, so the probe result
// is cached), plus a fresh per-command temp folder that inherits the root's
// Low label and is removed when the command ends. The credential folders in
// the home directory are hidden from the command.
func sandboxSpec(dir string) (ossandbox.Spec, string, error) {
	if dir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return ossandbox.Spec{}, "", fmt.Errorf("could not find the command's folder: %w", err)
		}
		dir = wd
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return ossandbox.Spec{}, "", fmt.Errorf("could not find the command's folder: %w", err)
	}
	root, err := sandboxTempRoot()
	if err != nil {
		return ossandbox.Spec{}, "", fmt.Errorf("could not make the sandbox temp folder: %w", err)
	}
	tmp, err := os.MkdirTemp(root, "cmd-")
	if err != nil {
		// Something outside yy (a temp sweeper, or a test cleaning %TEMP%)
		// removed the process-wide root while yy kept running. Put the same
		// folder back and try once more: the cached probe result is keyed by
		// the root path and Prepare relabels the folder on every command.
		if mkErr := os.MkdirAll(root, 0o700); mkErr != nil {
			return ossandbox.Spec{}, "", fmt.Errorf("could not make the command's temp folder: %w", err)
		}
		tmp, err = os.MkdirTemp(root, "cmd-")
		if err != nil {
			return ossandbox.Spec{}, "", fmt.Errorf("could not make the command's temp folder: %w", err)
		}
	}
	return ossandbox.Spec{Writable: []string{abs, root}, Hidden: ossandbox.DefaultHidden()}, tmp, nil
}

var (
	sandboxTmpOnce sync.Once
	sandboxTmpDir  string
	sandboxTmpErr  error
)

// sandboxTempRoot is the one temp folder the sandbox makes writable for the
// life of the process; per-command folders are made inside it.
func sandboxTempRoot() (string, error) {
	sandboxTmpOnce.Do(func() {
		sandboxTmpDir, sandboxTmpErr = os.MkdirTemp("", "yy-sandbox-")
	})
	return sandboxTmpDir, sandboxTmpErr
}
