package main

import (
	"os"
	"path/filepath"

	"yy/internal/approval"
	"yy/internal/prompt"
	"yy/internal/skills"
	"yy/internal/tools"
	"yy/internal/transcript"
)

// ensureStore opens the chat's transcript folder, making it the first time a
// message is sent in the chat.
func (a *app) ensureStore(c *conversation) *transcript.Store {
	if c == nil {
		return nil
	}
	if c.store != nil {
		return c.store
	}
	if c.sid == "" {
		c.sid = newSessionID(c.id)
	}
	dir, err := transcript.SessionDir(c.sid)
	if err != nil {
		dir = filepath.Join(os.TempDir(), "yy", "sessions", c.sid)
	}
	st, err := transcript.Open(dir)
	if err != nil {
		dir = filepath.Join(os.TempDir(), "yy", "sessions", c.sid)
		st, err = transcript.Open(dir)
	}
	if err != nil {
		return nil
	}
	c.store = st
	st.SetMeta(func(m *transcript.Meta) { a.fillMeta(c, m) })
	return st
}

// firstPrompt puts the <context> block in front of a chat's first message.
// Unsafe mode attaches no context; later messages carry none either.
func (a *app) firstPrompt(c *conversation, store *transcript.Store, text string) string {
	if c == nil || store == nil || !store.Empty() {
		return text
	}
	if a.approval != nil && a.mode() == approval.Unsafe {
		return text
	}
	block := a.contextBlock(c)
	if block == "" {
		return text
	}
	return block + text
}

// contextBlock builds the <context> block for a chat's folder: the
// environment, the AGENTS.md files (only when the folder is trusted), the
// skills index and the MCP servers.
func (a *app) contextBlock(c *conversation) string {
	cwd := homeDir()
	trusted := true // a chat without a project works in the home folder
	if p := a.projectByID(c.proj); p != nil && p.path != "" {
		cwd = p.path
		trusted = p.trusted
	}
	if cwd == "" {
		if wd, err := os.Getwd(); err == nil {
			cwd = wd
		}
	}
	gitRoot := tools.GitRoot(cwd)
	shell := ""
	if sh, err := tools.FindShell(""); err == nil {
		shell = sh.Label()
	}
	userFile, userSkills := "", ""
	if dir, err := os.UserConfigDir(); err == nil {
		userFile = filepath.Join(dir, "yy", "AGENTS.md")
		userSkills = filepath.Join(dir, "yy", "skills")
	}
	found := skills.Discover(prompt.SkillDirs(userSkills, cwd, gitRoot, trusted))
	return prompt.ContextBlock(prompt.Context{
		Cwd:          cwd,
		Trusted:      trusted,
		UserFile:     userFile,
		ProjectFiles: prompt.ProjectFiles(cwd, gitRoot),
		Skills:       found,
		Shell:        shell,
		GitRoot:      gitRoot,
	})
}
