package skills

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// isolateSkillsHome points the user's home at a temp folder, so the CLI
// installs under its .yy/skills there.
func isolateSkillsHome(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("USERPROFILE", dir)
	t.Setenv("HOME", dir)
	return dir
}

func writeTestSkill(t *testing.T, dir, name, description, body string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	text := "---\nname: " + name + "\ndescription: " + description + "\n---\n\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func runSkillCLI(args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := RunCLI(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

// TestSkillCLIAddListRemove installs a folder skill, lists it and removes it.
func TestSkillCLIAddListRemove(t *testing.T) {
	home := isolateSkillsHome(t)
	src := filepath.Join(t.TempDir(), "raw")
	writeTestSkill(t, src, "demo-skill", "Demo skill", "body")
	if err := os.MkdirAll(filepath.Join(src, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "scripts", "hello.py"), []byte("print(1)\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, out, errOut := runSkillCLI("add", src)
	if code != 0 {
		t.Fatalf("add = %d, stderr %q", code, errOut)
	}
	dest := filepath.Join(home, ".yy", "skills", "demo-skill")
	if !strings.Contains(out, "Installed demo-skill -> "+dest) {
		t.Fatalf("add output = %q, want the installed path %s", out, dest)
	}
	for _, f := range []string{"SKILL.md", filepath.Join("scripts", "hello.py")} {
		if _, err := os.Stat(filepath.Join(dest, f)); err != nil {
			t.Fatalf("installed skill is missing %s: %v", f, err)
		}
	}

	code, out, errOut = runSkillCLI("list")
	if code != 0 {
		t.Fatalf("list = %d, stderr %q", code, errOut)
	}
	for _, want := range []string{"demo-skill", "Demo skill", dest} {
		if !strings.Contains(out, want) {
			t.Fatalf("list output = %q, want %q", out, want)
		}
	}

	code, out, errOut = runSkillCLI("remove", "demo-skill")
	if code != 0 || !strings.Contains(out, "Removed demo-skill") {
		t.Fatalf("remove = %d, out %q, stderr %q", code, out, errOut)
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatalf("the skill folder stayed after remove: %v", err)
	}
	code, _, errOut = runSkillCLI("remove", "demo-skill")
	if code != 1 || !strings.Contains(errOut, "is not installed") {
		t.Fatalf("second remove = %d, stderr %q", code, errOut)
	}
}

// TestSkillCLINameAndForce installs under --name, refuses to overwrite without
// --force, and replaces the skill with it.
func TestSkillCLINameAndForce(t *testing.T) {
	home := isolateSkillsHome(t)
	src := filepath.Join(t.TempDir(), "raw")
	writeTestSkill(t, src, "first-name", "First description", "one")

	code, _, errOut := runSkillCLI("add", src, "--name", "custom-name")
	if code != 0 {
		t.Fatalf("add --name = %d, stderr %q", code, errOut)
	}
	dest := filepath.Join(home, ".yy", "skills", "custom-name")
	if _, err := os.Stat(filepath.Join(dest, "SKILL.md")); err != nil {
		t.Fatalf("--name did not pick the folder: %v", err)
	}

	writeTestSkill(t, src, "first-name", "Second description", "two")
	code, _, errOut = runSkillCLI("add", src, "--name", "custom-name")
	if code != 1 || !strings.Contains(errOut, "already installed") {
		t.Fatalf("add over an existing skill = %d, stderr %q", code, errOut)
	}
	data, _ := os.ReadFile(filepath.Join(dest, "SKILL.md"))
	if !strings.Contains(string(data), "First description") {
		t.Fatalf("the skill changed without --force: %s", data)
	}

	code, _, errOut = runSkillCLI("add", src, "--name", "custom-name", "--force")
	if code != 0 {
		t.Fatalf("add --force = %d, stderr %q", code, errOut)
	}
	data, _ = os.ReadFile(filepath.Join(dest, "SKILL.md"))
	if !strings.Contains(string(data), "Second description") {
		t.Fatalf("--force did not replace the skill: %s", data)
	}

	for _, bad := range []string{"../evil", ".hidden", "a/b", `a\b`} {
		if code, _, _ := runSkillCLI("add", src, "--name", bad); code != 2 {
			t.Errorf("add --name %q = %d, want a usage error", bad, code)
		}
	}
}

// TestSkillCLIMultipleAndErrors covers a repository with several skills under
// skills/, --name with several, and the error paths.
func TestSkillCLIMultipleAndErrors(t *testing.T) {
	home := isolateSkillsHome(t)
	repo := t.TempDir()
	writeTestSkill(t, filepath.Join(repo, "skills", "one"), "one", "Skill one", "body one")
	writeTestSkill(t, filepath.Join(repo, "skills", "two"), "two", "Skill two", "body two")

	code, out, errOut := runSkillCLI("add", repo)
	if code != 0 {
		t.Fatalf("add repo = %d, stderr %q", code, errOut)
	}
	for _, name := range []string{"one", "two"} {
		if _, err := os.Stat(filepath.Join(home, ".yy", "skills", name, "SKILL.md")); err != nil {
			t.Fatalf("%s was not installed: %v (out %q)", name, err, out)
		}
	}

	if code, _, errOut := runSkillCLI("add", repo, "--name", "solo"); code != 1 || !strings.Contains(errOut, "single skill") {
		t.Fatalf("--name with several skills = %d, stderr %q", code, errOut)
	}
	empty := t.TempDir()
	if code, _, errOut := runSkillCLI("add", empty); code != 1 || !strings.Contains(errOut, "no SKILL.md") {
		t.Fatalf("add empty = %d, stderr %q", code, errOut)
	}
	missing := filepath.Join(t.TempDir(), "nope")
	if code, _, errOut := runSkillCLI("add", missing); code != 1 || !strings.Contains(errOut, "not a folder or a git URL") {
		t.Fatalf("add missing = %d, stderr %q", code, errOut)
	}
	if code, _, _ := runSkillCLI("remove", "../outside"); code != 2 {
		t.Fatalf("remove unsafe name = %d, want a usage error", code)
	}
	if code, _, errOut := runSkillCLI("add", repo, "--bogus"); code != 2 || !strings.Contains(errOut, "unknown option") {
		t.Fatalf("add unknown option = %d, stderr %q", code, errOut)
	}
	if code, _, errOut := runSkillCLI("nope"); code != 2 || !strings.Contains(errOut, "unknown command") {
		t.Fatalf("unknown command = %d, stderr %q", code, errOut)
	}
}

// TestSkillCLIGitSource installs a skill from a git repository.
func TestSkillCLIGitSource(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	home := isolateSkillsHome(t)
	repo := filepath.Join(t.TempDir(), "skill-repo")
	writeTestSkill(t, repo, "git-skill", "From git", "body")
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Skipf("git %v: %v: %s", args, err, out)
		}
	}
	git("init")
	git("config", "user.email", "test@example.com")
	git("config", "user.name", "test")
	git("add", "-A")
	git("commit", "-m", "init")

	url := "file:///" + strings.TrimPrefix(filepath.ToSlash(repo), "/")
	code, out, errOut := runSkillCLI("add", url)
	if code != 0 {
		t.Fatalf("add git = %d, stderr %q", code, errOut)
	}
	if !strings.Contains(out, "Installed git-skill") {
		t.Fatalf("add git output = %q", out)
	}
	dest := filepath.Join(home, ".yy", "skills", "git-skill", "SKILL.md")
	data, err := os.ReadFile(dest)
	if err != nil || !strings.Contains(string(data), "From git") {
		t.Fatalf("git skill not installed at %s: %v %s", dest, err, data)
	}
	if _, err := os.Stat(filepath.Join(home, ".yy", "skills", "git-skill", ".git")); !os.IsNotExist(err) {
		t.Fatalf("the clone's .git folder was copied into the skills folder")
	}
}
