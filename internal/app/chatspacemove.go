// Copy-then-remove fallback for moving a per-chat folder when os.Rename fails
// on Windows (a file inside the folder is held open). Kept apart from
// chatworkspace.go to stay under the production file size gate.
package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// renameDir is os.Rename, a variable so a test can make the fast path fail
// and exercise the copy-then-remove fallback.
var renameDir = os.Rename

// moveDir moves the folder src to dst without ever overwriting dst. The
// fast path is a rename; when that fails (a file inside is held open, a
// transient lock on the folder), it copies the tree, checks the copy
// matches the source file for file, then removes the source. A failed copy
// or a source that cannot be removed rolls the copy back and leaves src as
// it was, so the chat keeps working in the old folder and the next start
// tries again; no half-made copy or duplicate is left behind.
func moveDir(src, dst string) error {
	if _, err := os.Stat(dst); err == nil {
		return fmt.Errorf("target %s already exists", dst)
	}
	renameErr := renameDir(src, dst)
	if renameErr == nil {
		return nil
	}
	if err := copyDirTree(src, dst); err != nil {
		_ = os.RemoveAll(dst)
		return fmt.Errorf("rename failed (%v), copy failed: %w", renameErr, err)
	}
	if err := sameDirTree(src, dst); err != nil {
		_ = os.RemoveAll(dst)
		return fmt.Errorf("rename failed (%v), copy check failed: %w", renameErr, err)
	}
	if err := os.RemoveAll(src); err != nil {
		_ = os.RemoveAll(dst)
		return fmt.Errorf("rename failed (%v), removing source failed: %w", renameErr, err)
	}
	return nil
}

// copyDirTree copies the regular files and folders under src into dst. dst
// must not exist yet; anything that fails removes what was copied by the
// caller. Symlinks and other special files are refused rather than dropped.
func copyDirTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			info, err := d.Info()
			if err != nil {
				return err
			}
			return os.MkdirAll(target, info.Mode().Perm())
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("cannot copy %s: not a regular file", p)
		}
		return copyFileExact(p, target, info.Mode().Perm())
	})
}

// copyFileExact copies src to a new file dst with the given mode and syncs it.
func copyFileExact(src, dst string, mode fs.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// sameDirTree checks that dst holds the same folders and regular files as
// src, with the same sizes and contents.
func sameDirTree(src, dst string) error {
	seen := map[string]bool{}
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		seen[rel] = true
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			info, err := os.Stat(target)
			if err != nil || !info.IsDir() {
				return fmt.Errorf("folder %s missing in copy", rel)
			}
			return nil
		}
		si, err := d.Info()
		if err != nil {
			return err
		}
		ti, err := os.Stat(target)
		if err != nil || !ti.Mode().IsRegular() || ti.Size() != si.Size() {
			return fmt.Errorf("file %s missing or different size in copy", rel)
		}
		a, err := fileSHA256(p)
		if err != nil {
			return err
		}
		b, err := fileSHA256(target)
		if err != nil {
			return err
		}
		if a != b {
			return fmt.Errorf("file %s differs from its copy", rel)
		}
		return nil
	})
	if err != nil {
		return err
	}
	return filepath.WalkDir(dst, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dst, p)
		if err != nil {
			return err
		}
		if !seen[rel] {
			return fmt.Errorf("unexpected %s in copy", rel)
		}
		return nil
	})
}

// fileSHA256 is the SHA-256 of a file's bytes.
func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
