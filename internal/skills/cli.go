package skills

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"yy/internal/procjob"
	"yy/internal/yyhome"
)

const usageText = `Usage:
  yy skill list                                     list installed skills
  yy skill add <folder|git-url> [--name <name>] [--force]
                                                    install a skill into the user's skills folder
  yy skill remove <name>                            remove an installed skill

Skills are folders with a SKILL.md, installed under %USERPROFILE%\.yy\skills.
A project's .agents\skills and .yy\skills are also read when the project is
trusted; this command only writes the user's folder.
`

// RunCLI runs the `yy skill` subcommands and returns the process exit code.
func RunCLI(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return cmdList(nil, stdout, stderr)
	}
	switch args[0] {
	case "list", "ls":
		return cmdList(args[1:], stdout, stderr)
	case "add", "install":
		return cmdAdd(args[1:], stdout, stderr)
	case "remove", "rm", "uninstall":
		return cmdRemove(args[1:], stdout, stderr)
	case "help", "-h", "--help":
		io.WriteString(stdout, usageText)
		return 0
	}
	fmt.Fprintf(stderr, "yy skill: unknown command %q\n\n%s", args[0], usageText)
	return 2
}

func usageErr(stderr io.Writer, format string, args ...any) int {
	fmt.Fprintf(stderr, "yy skill: "+format+"\n\n%s", append(args, usageText)...)
	return 2
}

// skillsDir is where installed skills live: %USERPROFILE%\.yy\skills.
func skillsDir() (string, error) {
	return yyhome.Path("skills")
}

func cmdList(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		return usageErr(stderr, "list takes no arguments")
	}
	dir, err := skillsDir()
	if err != nil {
		fmt.Fprintf(stderr, "yy skill: %v\n", err)
		return 1
	}
	found := Discover([]string{dir})
	if len(found) == 0 {
		fmt.Fprintln(stdout, "No skills installed.")
		return 0
	}
	for _, s := range found {
		if s.Description != "" {
			fmt.Fprintf(stdout, "%s\t%s\t%s\n", s.Name, s.Description, s.Path)
			continue
		}
		fmt.Fprintf(stdout, "%s\t%s\n", s.Name, s.Path)
	}
	return 0
}

func cmdAdd(args []string, stdout, stderr io.Writer) int {
	var source, name string
	force := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--name" || strings.HasPrefix(a, "--name="):
			v, ni, ok := takeValue(args, i, a, "--name")
			if !ok {
				return usageErr(stderr, "add: --name needs a value")
			}
			name, i = v, ni
		case a == "--force" || a == "-f":
			force = true
		case strings.HasPrefix(a, "-"):
			return usageErr(stderr, "add: unknown option %q", a)
		default:
			if source != "" {
				return usageErr(stderr, "add takes one source")
			}
			source = a
		}
	}
	if source == "" {
		return usageErr(stderr, "add needs a folder or a git URL")
	}
	if name != "" && !validSkillName(name) {
		return usageErr(stderr, "add: skill name %q is not a safe folder name", name)
	}
	root, err := skillsDir()
	if err != nil {
		fmt.Fprintf(stderr, "yy skill: %v\n", err)
		return 1
	}
	dir, defaultName, cleanup, err := fetchSource(source)
	if err != nil {
		fmt.Fprintf(stderr, "yy skill: %v\n", err)
		return 1
	}
	defer cleanup()

	dirs, err := findSkillDirs(dir)
	if err != nil {
		fmt.Fprintf(stderr, "yy skill: %v\n", err)
		return 1
	}
	if len(dirs) == 0 {
		fmt.Fprintf(stderr, "yy skill: no SKILL.md found in %s\n", source)
		return 1
	}
	if name != "" && len(dirs) > 1 {
		fmt.Fprintf(stderr, "yy skill: --name needs a single skill, but %s holds %d\n", source, len(dirs))
		return 1
	}
	code := 0
	for _, d := range dirs {
		installed, err := installSkill(d, root, name, defaultName, force)
		if err != nil {
			fmt.Fprintf(stderr, "yy skill: %v\n", err)
			code = 1
			continue
		}
		fmt.Fprintf(stdout, "Installed %s -> %s\n", filepath.Base(installed), installed)
	}
	return code
}

func cmdRemove(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		return usageErr(stderr, "remove takes one skill name")
	}
	name := args[0]
	if !validSkillName(name) {
		return usageErr(stderr, "remove: skill name %q is not a safe folder name", name)
	}
	root, err := skillsDir()
	if err != nil {
		fmt.Fprintf(stderr, "yy skill: %v\n", err)
		return 1
	}
	dest := filepath.Join(root, name)
	info, err := os.Stat(dest)
	if err != nil || !info.IsDir() {
		fmt.Fprintf(stderr, "yy skill: skill %q is not installed\n", name)
		return 1
	}
	if _, err := os.Stat(filepath.Join(dest, "SKILL.md")); err != nil {
		fmt.Fprintf(stderr, "yy skill: %s is not a skill folder (no SKILL.md)\n", dest)
		return 1
	}
	if err := os.RemoveAll(dest); err != nil {
		fmt.Fprintf(stderr, "yy skill: could not remove %s: %v\n", dest, err)
		return 1
	}
	fmt.Fprintf(stdout, "Removed %s\n", name)
	return 0
}

// takeValue reads the value of a flag that may be written as --flag value or
// --flag=value.
func takeValue(args []string, i int, arg, name string) (string, int, bool) {
	if strings.HasPrefix(arg, name+"=") {
		v := strings.TrimPrefix(arg, name+"=")
		return v, i, v != ""
	}
	if i+1 >= len(args) {
		return "", i, false
	}
	return args[i+1], i + 1, true
}

// fetchSource turns a folder path or a git URL into a folder on disk. A git
// source is cloned shallowly into a temporary folder; cleanup removes it.
func fetchSource(source string) (dir, defaultName string, cleanup func(), err error) {
	cleanup = func() {}
	if info, statErr := os.Stat(source); statErr == nil {
		if !info.IsDir() {
			return "", "", cleanup, fmt.Errorf("%s is not a folder", source)
		}
		abs, absErr := filepath.Abs(source)
		if absErr != nil {
			abs = source
		}
		return abs, filepath.Base(abs), cleanup, nil
	}
	if !isGitSource(source) {
		return "", "", cleanup, fmt.Errorf("%s is not a folder or a git URL", source)
	}
	parent, err := os.MkdirTemp("", "yy-skill-src-")
	if err != nil {
		return "", "", cleanup, err
	}
	cleanup = func() { _ = os.RemoveAll(parent) }
	target := filepath.Join(parent, "src")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.Command("git", "clone", "--depth", "1", "--", source, target)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	job, err := procjob.Start(cmd)
	if err != nil {
		return "", "", cleanup, fmt.Errorf("git clone %s: %v", source, err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	var waitErr error
	select {
	case waitErr = <-done:
	case <-ctx.Done():
		job.Kill(cmd)
		waitErr = <-done
		if waitErr == nil {
			waitErr = ctx.Err()
		}
	}
	job.Close()
	if waitErr != nil {
		text := strings.TrimSpace(out.String())
		if text == "" {
			text = waitErr.Error()
		}
		return "", "", cleanup, fmt.Errorf("git clone %s: %s", source, text)
	}
	return target, repoName(source), cleanup, nil
}

// isGitSource reports whether source names a repository rather than a folder.
func isGitSource(source string) bool {
	l := strings.ToLower(source)
	for _, prefix := range []string{"git@", "http://", "https://", "ssh://", "git://", "file://"} {
		if strings.HasPrefix(l, prefix) {
			return true
		}
	}
	return strings.HasSuffix(l, ".git")
}

// repoName is the last part of a repository address, without .git.
func repoName(source string) string {
	s := strings.TrimRight(strings.ReplaceAll(source, "\\", "/"), "/")
	if i := strings.IndexByte(s, '#'); i >= 0 {
		s = s[:i]
	}
	if i := strings.LastIndexAny(s, "/:"); i >= 0 {
		s = s[i+1:]
	}
	s = strings.TrimSuffix(s, ".git")
	if s == "" {
		return "skill"
	}
	return s
}

// findSkillDirs finds the skills in a source folder: the folder itself when
// its SKILL.md is at the top, otherwise the immediate subfolders with one, and
// when there are none, a skills/ folder's subfolders.
func findSkillDirs(root string) ([]string, error) {
	if hasSkillMD(root) {
		return []string{root}, nil
	}
	dirs := childSkillDirs(root)
	if len(dirs) == 0 {
		dirs = childSkillDirs(filepath.Join(root, "skills"))
	}
	return dirs, nil
}

func childSkillDirs(root string) []string {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var dirs []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		p := filepath.Join(root, e.Name())
		if hasSkillMD(p) {
			dirs = append(dirs, p)
		}
	}
	sort.Strings(dirs)
	return dirs
}

func hasSkillMD(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, "SKILL.md"))
	return err == nil && !info.IsDir()
}

// installSkill copies one skill folder into the user's skills folder. The
// folder is named after --name, the SKILL.md name, or defaultName.
func installSkill(srcDir, destRoot, nameOverride, defaultName string, force bool) (string, error) {
	data, err := os.ReadFile(filepath.Join(srcDir, "SKILL.md"))
	if err != nil {
		return "", fmt.Errorf("%s has no readable SKILL.md: %w", srcDir, err)
	}
	meta := FrontMatter(string(data))
	name := nameOverride
	if name == "" {
		name = strings.TrimSpace(meta["name"])
	}
	if name == "" {
		name = defaultName
	}
	if !validSkillName(name) {
		return "", fmt.Errorf("skill name %q is not a safe folder name; pass --name with a safe name", name)
	}
	dest := filepath.Join(destRoot, name)
	srcAbs, _ := filepath.Abs(srcDir)
	destAbs, _ := filepath.Abs(dest)
	if srcAbs == destAbs || strings.HasPrefix(srcAbs, destAbs+string(filepath.Separator)) {
		return "", fmt.Errorf("skill %q: %s is already the installed folder", name, srcDir)
	}
	if _, err := os.Stat(dest); err == nil {
		if !force {
			return "", fmt.Errorf("skill %q is already installed at %s; use --force to replace it", name, dest)
		}
		if err := os.RemoveAll(dest); err != nil {
			return "", fmt.Errorf("could not replace %s: %w", dest, err)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if err := os.MkdirAll(destRoot, 0o755); err != nil {
		return "", err
	}
	if err := copySkillDir(srcDir, dest); err != nil {
		_ = os.RemoveAll(dest)
		return "", fmt.Errorf("could not install %q: %w", name, err)
	}
	return dest, nil
}

// copySkillDir copies a skill folder, skipping .git and links.
func copySkillDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return os.MkdirAll(dst, 0o755)
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		perm := os.FileMode(0o644)
		if info, err := d.Info(); err == nil {
			perm = info.Mode().Perm()
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, data, perm)
	})
}

// validSkillName reports whether name is a safe single folder name.
func validSkillName(name string) bool {
	if name == "" || name == "." || name == ".." || strings.HasPrefix(name, ".") {
		return false
	}
	if len([]rune(name)) > 64 {
		return false
	}
	for _, r := range name {
		if r < 0x20 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return false
		}
	}
	if strings.HasSuffix(name, " ") || strings.HasSuffix(name, ".") {
		return false
	}
	return true
}
