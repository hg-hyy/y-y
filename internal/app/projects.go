package app

import (
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// project is a folder yy keeps chats under: it shows in the sidebar, and the
// panel's explorer shows its folder while one of its chats is on show.
type project struct {
	id   int
	name *ui.Signal[string]
	path string
	open *ui.Signal[bool] // whether this project's chats are listed
	// trusted is whether yy may read the folder's AGENTS.md and skills;
	// trustAsked is whether the person has answered the trust question yet.
	trusted    bool
	trustAsked bool
}

// title is the project's name as it reads now.
func (p *project) title() string { return p.name.Peek() }

// shortPath is the folder with the home folder as "~", as the row shows it.
func (p *project) shortPath() string {
	path := p.path
	if home := homeDir(); home != "" && strings.HasPrefix(path, home) {
		path = "~" + strings.TrimPrefix(path, home)
	}
	return path
}

// loadProjects fills the list from the config.
func (a *app) loadProjects(cfg config) {
	list := make([]*project, 0, len(cfg.Projects))
	for _, pc := range cfg.Projects {
		if pc.Path == "" {
			continue
		}
		name := pc.Name
		if name == "" {
			name = filepath.Base(pc.Path)
		}
		a.projSeq++
		p := &project{id: a.projSeq, name: ui.NewSignal(name), path: pc.Path, open: ui.NewSignal(true)}
		if pc.Trusted != nil {
			p.trusted = *pc.Trusted
			p.trustAsked = true
		}
		list = append(list, p)
	}
	a.projects.Set(list)
}

// newProject adds a project to the list, and to the config.
func (a *app) newProject(name, path string) *project {
	a.projSeq++
	p := &project{id: a.projSeq, name: ui.NewSignal(name), path: path, open: ui.NewSignal(true)}
	a.projects.Update(func(ps []*project) []*project { return append(ps, p) })
	a.saveProjects()
	return p
}

// saveProjects keeps the list in the config, names and folders as they are.
func (a *app) saveProjects() {
	cfg := make([]projectConfig, 0, len(a.projects.Peek()))
	for _, p := range a.projects.Peek() {
		pc := projectConfig{Name: p.name.Peek(), Path: p.path}
		if p.trustAsked {
			trusted := p.trusted
			pc.Trusted = &trusted
		}
		cfg = append(cfg, pc)
	}
	a.cfgMu.Lock()
	a.cfg.Projects = cfg
	a.cfgMu.Unlock()
	if err := a.cfg.save(); err != nil && a.c != nil {
		a.c.Toast(tr("Could not save the projects: ", "无法保存项目：") + err.Error())
	}
}

// projectByID finds a project, or nil.
func (a *app) projectByID(id int) *project {
	if id == 0 {
		return nil
	}
	for _, p := range a.projects.Peek() {
		if p.id == id {
			return p
		}
	}
	return nil
}

// newChatTip says where a new chat will go: into the project the sidebar is
// scoped to, or into the default workspace. It reads the signals with Get so
// the button's tooltip follows the project the sidebar moves to.
func (a *app) newChatTip() string {
	id := a.projID.Get()
	for _, p := range a.projects.Get() {
		if p.id == id {
			return tr("New chats go into the project ", "新聊天将创建在项目 ") + p.name.Get() + " · " + p.path
		}
	}
	return tr("New chats go into the default workspace", "新聊天将创建在默认工作区")
}

// addProject asks for a folder, and keeps it as a project.
func (a *app) addProject() {
	win := a.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:     tr("Add a folder as a project", "添加文件夹作为项目"),
			Parent:    win,
			Directory: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		path := paths[0]
		a.post(func() { a.addProjectFolder(path) })
	}()
}

// addProjectFolder adds a folder, unless it is a project already.
func (a *app) addProjectFolder(path string) {
	path = filepath.Clean(path)
	for _, p := range a.projects.Peek() {
		if strings.EqualFold(p.path, path) {
			a.selectProject(p)
			if a.c != nil {
				a.c.Toast(tr("That folder is a project already", "该文件夹已经是项目"))
			}
			return
		}
	}
	p := a.newProject(filepath.Base(path), path)
	a.selectProject(p)
	if a.c != nil {
		a.c.Toast(tr("Project ", "项目 ") + p.title())
	}
	// Ask about trust as soon as the folder is added, so the choice is made
	// before any chat in it is started.
	a.askTrust(p, "")
}

// selectProject works in a project: its chats in the list, its folder in the
// explorer, and one of its chats on show. Entering a project only shows what
// it already has; it never makes a chat on its own. A chat is made only when
// the user asks for one, so an empty project stays empty and the chat kept
// alive outside projects is not swept into the project when it is reopened.
func (a *app) selectProject(p *project) {
	if p == nil {
		return
	}
	if latest := a.latestChat(p.id); latest != nil {
		a.openConversation(latest)
	} else {
		a.projID.Set(p.id)
		a.refreshChats()
	}
	a.requestDir(p.path)
	a.showFiles()
}

// clearProject goes back to every chat, the projects' ones among them.
func (a *app) clearProject() {
	if a.projID.Peek() == 0 {
		return
	}
	a.projID.Set(0)
	a.refreshChats()
}

// latestChat is the project's most recently active chat, or nil.
func (a *app) latestChat(proj int) *conversation {
	var best *conversation
	var at time.Time
	for _, c := range a.convs.Peek() {
		if c.proj != proj || c.side {
			continue
		}
		if t := a.lastActive(c); best == nil || t.After(at) {
			best, at = c, t
		}
	}
	return best
}

// renameProject opens the dialog that names a project.
func (a *app) renameProject(p *project) {
	if p == nil {
		return
	}
	a.renameFor = p
	a.renameText.Set(p.title())
	a.renameOpen.Set(true)
}

// saveRename keeps the name the dialog holds.
func (a *app) saveRename() {
	p := a.renameFor
	a.renameOpen.Set(false)
	if p == nil {
		return
	}
	name := strings.TrimSpace(a.renameText.Peek())
	if name == "" || name == p.title() {
		return
	}
	p.name.Set(name)
	a.saveProjects()
}

// removeProject takes a project off the list, keeping its folder and its
// chats: they go back to the chats without a project.
func (a *app) removeProject(p *project) {
	if p == nil {
		return
	}
	name := p.title()
	for _, c := range a.convs.Peek() {
		if c.proj == p.id {
			c.proj = 0
			a.persistMeta(c)
		}
	}
	a.projects.Update(func(ps []*project) []*project {
		out := make([]*project, 0, len(ps))
		for _, x := range ps {
			if x.id != p.id {
				out = append(out, x)
			}
		}
		return out
	})
	if a.projID.Peek() == p.id {
		a.projID.Set(0)
	}
	a.refreshChats()
	a.saveProjects()
	a.refreshHandoverCard()
	if a.c != nil {
		a.c.Toast(tr("Removed ", "已移除 ") + name + tr(". The folder is untouched.", "。文件夹本身未受影响。"))
	}
}

// orderChats puts the pinned chats first, then the most recently active
// first; chats touched at the same time keep their order.
func (a *app) orderChats(cs []*conversation) []*conversation {
	at := make(map[*conversation]time.Time, len(cs))
	for _, c := range cs {
		at[c] = a.lastActive(c)
	}
	out := make([]*conversation, 0, len(cs))
	for _, pinned := range []bool{true, false} {
		group := make([]*conversation, 0, len(cs))
		for _, c := range cs {
			if c.pinned == pinned {
				group = append(group, c)
			}
		}
		sort.SliceStable(group, func(i, j int) bool {
			return at[group[i]].After(at[group[j]])
		})
		out = append(out, group...)
	}
	return out
}

// refreshChats is what the CHATS list shows: the chats in no project, pinned
// first and then the most recently active. A project's chats sit under their
// project's row instead, in chatsIn.
func (a *app) refreshChats() {
	all := a.convs.Peek()
	out := make([]*conversation, 0, len(all))
	for _, c := range all {
		if c.proj == 0 && !c.side {
			out = append(out, c)
		}
	}
	a.chats.Set(a.orderChats(out))
	// Membership, pinning and last activity live on the conversation, not on
	// a signal the nested rows already read. Wake them when a chat moves, is
	// pinned or was just used.
	a.convs.Notify()
}

// chatsIn is a project's chats, pinned first and then the most recently
// active. It reads the signal so the nested rows follow chats added to,
// moved into, pinned in or used in the project.
func (a *app) chatsIn(proj int) []*conversation {
	if proj == 0 {
		return nil
	}
	out := []*conversation{}
	for _, c := range a.convs.Get() {
		if c.proj == proj && !c.side {
			out = append(out, c)
		}
	}
	return a.orderChats(out)
}

// followProject puts the chat's folder in the explorer: its worktree when
// the chat works in one, otherwise its project folder.
func (a *app) followProject() {
	dir := ""
	if c := a.cur; c != nil {
		dir = a.chatDir(c)
	}
	if dir == "" {
		if p := a.projectByID(a.projID.Peek()); p != nil {
			dir = p.path
		}
	}
	if dir == "" || a.dirPath.Peek() == dir {
		return
	}
	// The folder's entries are read off the window's thread: switching chats
	// must not wait for a directory scan.
	a.requestDir(dir)
}

// showFiles brings the panel up on the explorer.
func (a *app) showFiles() {
	a.panel.Set(true)
	a.panelTab.Set(tabFiles)
}

// renameDialog names a project.
func (a *app) renameDialog() {
	ui.Dialog(a.renameOpen, func(panel ui.Element) {
		panel.Style(s.Width(380), s.Padding(20), s.Gap(14), s.Background(bgCard), s.Radius(18),
			s.BorderWidth(1), s.BorderColor(fgLine))
		ui.Text(tr("Rename the project", "重命名项目")).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(fgText))
		a.textField(tr("Name", "名称"), a.renameText, "yy", false)
		ui.Row().Style(s.Justify(s.End), s.Gap(8), s.PaddingTop(2)).Children(func() {
			ui.Button(tr("Cancel", "取消")).OnClick(func() { a.renameOpen.Set(false) })
			ui.PrimaryButton(tr("Save", "保存")).OnClick(a.saveRename)
		})
	})
}

// convRenameDialog names a chat.
func (a *app) convRenameDialog() {
	ui.Dialog(a.convRenameOpen, func(panel ui.Element) {
		panel.Style(s.Width(380), s.Padding(20), s.Gap(14), s.Background(bgCard), s.Radius(18),
			s.BorderWidth(1), s.BorderColor(fgLine))
		ui.Text(tr("Rename the chat", "重命名聊天")).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(fgText))
		a.textField(tr("Name", "名称"), a.convRenameText, tr("New chat", "新聊天"), false)
		ui.Row().Style(s.Justify(s.End), s.Gap(8), s.PaddingTop(2)).Children(func() {
			ui.Button(tr("Cancel", "取消")).OnClick(func() { a.convRenameOpen.Set(false) })
			ui.PrimaryButton(tr("Save", "保存")).OnClick(a.saveConvRename)
		})
	})
}
