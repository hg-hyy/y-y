package main

import (
	"path/filepath"
	"sort"
	"strings"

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
	a.cfg.Projects = cfg
	if err := a.cfg.save(); err != nil && a.c != nil {
		a.c.Toast("Could not save the projects: " + err.Error())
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

// addProject asks for a folder, and keeps it as a project.
func (a *app) addProject() {
	win := a.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:     "Add a folder as a project",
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
				a.c.Toast("That folder is a project already")
			}
			return
		}
	}
	p := a.newProject(filepath.Base(path), path)
	a.selectProject(p)
	if a.c != nil {
		a.c.Toast("Project " + p.title())
	}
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
	a.loadDir(p.path)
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

// latestChat is the project's newest chat, or nil.
func (a *app) latestChat(proj int) *conversation {
	for _, c := range a.convs.Peek() {
		if c.proj == proj {
			return c
		}
	}
	return nil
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
	if a.c != nil {
		a.c.Toast("Removed " + name + ". The folder is untouched.")
	}
}

// recentChats is the five chats touched most lately, across every project and
// outside them, newest first. It backs the RECENT group at the top of the list.
func (a *app) recentChats() []*conversation {
	all := append([]*conversation(nil), a.convs.Get()...)
	sort.SliceStable(all, func(i, j int) bool { return all[i].began.After(all[j].began) })
	if len(all) > 5 {
		all = all[:5]
	}
	return all
}

// orderChats puts the pinned chats first, newest of each group first.
func orderChats(cs []*conversation) []*conversation {
	out := make([]*conversation, 0, len(cs))
	for _, c := range cs {
		if c.pinned {
			out = append(out, c)
		}
	}
	for _, c := range cs {
		if !c.pinned {
			out = append(out, c)
		}
	}
	return out
}

// refreshChats is what the CHATS list shows: the chats in no project. A
// project's chats sit under their project's row instead, in chatsIn.
func (a *app) refreshChats() {
	all := a.convs.Peek()
	out := make([]*conversation, 0, len(all))
	for _, c := range all {
		if c.proj == 0 {
			out = append(out, c)
		}
	}
	a.chats.Set(orderChats(out))
	// Membership and pinning live on the conversation, not on a signal the
	// nested rows already read. Wake them when a chat moves or is pinned.
	a.convs.Notify()
}

// chatsIn is a project's chats, pinned first. It reads the signal so the
// nested rows follow chats added to, moved into or pinned in the project.
func (a *app) chatsIn(proj int) []*conversation {
	if proj == 0 {
		return nil
	}
	out := []*conversation{}
	for _, c := range a.convs.Get() {
		if c.proj == proj {
			out = append(out, c)
		}
	}
	return orderChats(out)
}

// followProject puts a project's folder in the explorer, for the chat on
// show.
func (a *app) followProject() {
	p := a.projectByID(a.projID.Peek())
	if p == nil || p.path == "" || a.dirPath.Peek() == p.path {
		return
	}
	a.loadDir(p.path)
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
		ui.Text("Rename the project").Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(fgText))
		a.textField("Name", a.renameText, "yy", false)
		ui.Row().Style(s.Justify(s.End), s.Gap(8), s.PaddingTop(2)).Children(func() {
			ui.Button("Cancel").OnClick(func() { a.renameOpen.Set(false) })
			ui.PrimaryButton("Save").OnClick(a.saveRename)
		})
	})
}

// convRenameDialog names a chat.
func (a *app) convRenameDialog() {
	ui.Dialog(a.convRenameOpen, func(panel ui.Element) {
		panel.Style(s.Width(380), s.Padding(20), s.Gap(14), s.Background(bgCard), s.Radius(18),
			s.BorderWidth(1), s.BorderColor(fgLine))
		ui.Text("Rename the chat").Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(fgText))
		a.textField("Name", a.convRenameText, "New chat", false)
		ui.Row().Style(s.Justify(s.End), s.Gap(8), s.PaddingTop(2)).Children(func() {
			ui.Button("Cancel").OnClick(func() { a.convRenameOpen.Set(false) })
			ui.PrimaryButton("Save").OnClick(a.saveConvRename)
		})
	})
}
