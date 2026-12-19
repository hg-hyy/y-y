// The tools card of the model page: the tool groups the model is given,
// their switches, and how much schema space the default and the full surface
// take.
package app

import (
	"encoding/json"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/microsoft/agent-framework-go/tool"

	"yy/internal/desktop"
	"yy/internal/toolsurface"
)

// settingsTools is the tools card: one row per switchable group from the
// tool surface table, then the schema size the default and the full surface
// take. Core is always on; the MCP gateway follows the mount switch.
func (a *app) settingsTools() {
	ui.Text(tr("Choose the tool groups the model gets. Core tools are always on.",
		"选择模型可用的工具组；核心工具始终开启。")).
		Style(s.FontSize(11.5), s.TextColor(fgFaint))
	for _, g := range toolsurface.All() {
		if !g.Switchable() {
			continue
		}
		disabled := g.Requires == toolsurface.RequiresWindows && !desktop.Supported()
		label := toolGroupLabel(g)
		if disabled {
			label += tr(" (Windows only)", "（仅 Windows）")
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(label).Style(s.FontSize(12.5), s.TextColor(fgText))
				ui.Text(strings.Join(g.Tools, ", ")).Style(s.FontSize(10.5), s.TextColor(fgFaint), s.MaxLines(1))
			})
			el := settingsSwitch(a.toolGroupSignal(g.Name), label)
			if disabled {
				el.Disabled(true)
			}
		})
	}
	def, full := toolSchemaChars(config{}), toolSchemaChars(fullToolConfig())
	ui.Text(fmt.Sprintf(tr("Tool schemas: %d characters by default, %d with every group on.",
		"工具 schema 占用：默认 %d 字符，全开 %d 字符。"), def, full)).
		Style(s.FontSize(11.5), s.TextColor(fgFaint), s.MaxLines(2))
}

// toolGroupLabel names a tool group in the interface language.
func toolGroupLabel(g toolsurface.Group) string {
	switch g.Name {
	case "browser":
		return tr("Browser", "浏览器")
	case "desktop":
		return tr("Desktop", "桌面")
	case "memory":
		return tr("Memory", "记忆")
	case "remote":
		return tr("Remote (SSH)", "远程 (SSH)")
	case "script":
		return tr("Script", "脚本")
	case "install":
		return tr("Install", "安装")
	case "research":
		return tr("Research", "调研")
	}
	return g.Label
}

// toolGroupSignal is the settings signal of a switchable tool group.
func (a *app) toolGroupSignal(name string) *ui.Signal[bool] {
	switch name {
	case "browser":
		return a.fToolBrowser
	case "desktop":
		return a.fToolDesktop
	case "memory":
		return a.fMemory
	case "remote":
		return a.fToolRemote
	case "script":
		return a.fToolScript
	case "install":
		return a.fToolInstall
	case "research":
		return a.fToolResearch
	}
	return nil
}

// fullToolConfig is a config with every switchable tool group on, for the
// full-open schema hint and the tests.
func fullToolConfig() config {
	flag := func() *bool { v := true; return &v }
	return config{Tools: toolConfig{
		Browser: flag(), Desktop: flag(), Memory: flag(), Remote: flag(),
		Script: flag(), Install: flag(), Research: flag(),
	}}
}

// toolSchemaChars is how many characters the mounted tools' descriptions and
// JSON schemas take for cfg.
func toolSchemaChars(cfg config) int {
	a := &app{cfg: cfg}
	total := 0
	for _, tl := range a.tools() {
		st, ok := tl.(tool.SchemaTool)
		if !ok {
			continue
		}
		raw, err := json.Marshal(st.Schema())
		if err != nil {
			continue
		}
		total += len(raw) + len(tl.Description())
	}
	return total
}
