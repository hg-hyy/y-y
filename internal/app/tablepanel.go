package app

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/egoist/mygo/style"
)

func toolButton(label, tip string, onClick func()) {
	ui.Button(label).Tooltip(tip).OnClick(onClick)
}

func (a *app) tablePanel() {
	if a.tables == nil {
		a.tables = newTableHub(a)
	}
	h := a.tables
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0)).Children(func() {
		ui.Row().Style(style.Height(36), style.Width(style.Fill), style.Gap(2), style.PaddingLeft(6),
			style.PaddingRight(6), style.Align(style.Center), style.Background(bgSidebar)).Children(func() {
			ui.ScrollView().Style(style.Grow(1), style.MinWidth(0), style.Height(32)).Children(func() {
				ui.Row().Style(style.Align(style.Center), style.Gap(4)).Children(func() {
					ui.For(h.tabs, func(t *tableTab) uint64 { return t.id }, func(t *tableTab) {
						ui.Row().Style(style.Align(style.Center), style.Gap(2)).Children(func() {
							ui.ButtonBase().Label(func() string {
								dot := ""
								if t.dirtySig.Get() {
									dot = " ●"
								}
								return filepath.Base(t.path) + dot
							}).Tooltip(t.path).OnClick(func() { h.focusTab(t) }).
								Style(style.Height(26), style.PaddingLeft(8), style.PaddingRight(8), style.Radius(6), style.Cursor(style.CursorPointer))
							ui.Button("×").Tooltip(tr("Close table", "关闭表格")).OnClick(func() { h.closeTab(t.id, false) })
						})
					})
					ui.Button("+").Tooltip(tr("New table", "新建表格")).OnClick(func() { h.newTableInWorkDir() })
				})
			})
		})
		tableToolbarRow1(h)
		tableToolbarRow2(h)
		tablePromptBar(h)
		ui.Show(func() bool { return h.activeTab() == nil }, func() {
			ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center),
				style.Gap(12), style.Padding(24)).Children(func() {
				ui.Text(tr("Open a local CSV or TSV table", "打开本地 CSV 或 TSV 表格")).Style(style.FontSize(15))
				ui.Text(tr("Files in the workspace, or created by the agent. Local only.", "可打开工作区或生成的本地表格文件，不联网。")).Style(style.TextColor(fgMuted))
				ui.Row().Style(style.Gap(10)).Children(func() {
					ui.Button(tr("Open CSV/TSV", "打开 CSV/TSV")).OnClick(h.openDialog)
					ui.Button(tr("New table", "新建表格")).OnClick(func() { h.newTableInWorkDir() })
				})
			})
		}, nil)
		ui.For(func() []*tableTab {
			t := h.activeTab()
			if t == nil {
				return nil
			}
			return []*tableTab{t}
		}, func(t *tableTab) uint64 { return t.id }, func(t *tableTab) {
			h.activeTableBody(t)
		})
	})
}

func tableToolbarRow1(h *tableHub) {
	ui.ScrollView().Style(style.Height(38), style.Width(style.Fill), style.NoShrink(true)).Children(func() {
		ui.Row().Style(style.Gap(6), style.Padding(4, 8), style.Align(style.Center)).Children(func() {
			toolButton(tr("New", "新建"), tr("New table in workspace", "在工作目录新建表格"), func() {
				if t := h.activeTab(); t != nil && t.dirty {
					_ = h.saveNow(t)
				}
				h.newTableInWorkDir()
			})
			toolButton(tr("Open…", "打开…"), tr("Open CSV/TSV file", "打开 CSV/TSV 文件"), h.openDialog)
			toolButton(tr("Save", "保存"), tr("Save table now (Ctrl+S semantics)", "立即保存表格"), func() {
				if t := h.activeTab(); t != nil {
					h.saveNow(t)
				}
			})
			toolButton(tr("Save As…", "另存为…"), tr("Save a copy to a new path", "另存为新文件"), func() {
				if t := h.activeTab(); t != nil {
					h.saveAsDialog(t)
				}
			})
			toolButton(tr("Undo", "撤销"), tr("Undo last edit", "撤销上一步修改"), func() {
				if t := h.activeTab(); t != nil {
					h.undoTable(t)
				}
			})
			toolButton(tr("Redo", "重做"), tr("Redo last undone edit", "重做已撤销的修改"), func() {
				if t := h.activeTab(); t != nil {
					h.redoTable(t)
				}
			})
			toolButton(tr("Text editor", "文本编辑"), tr("Open in text editor (keeps raw CSV text)", "在文本编辑器中打开原文件"), func() {
				if t := h.activeTab(); t != nil {
					if t.dirty {
						h.saveNow(t)
					}
					h.app.openTextFile(t.path)
				}
			})
		})
	})
}

func tableToolbarRow2(h *tableHub) {
	ui.ScrollView().Style(style.Height(38), style.Width(style.Fill), style.NoShrink(true)).Children(func() {
		ui.Row().Style(style.Gap(6), style.Padding(4, 8), style.Align(style.Center)).Children(func() {
			toolButton(tr("Copy", "复制"), tr("Copy selected cells as TSV", "以 TSV 复制选中单元格"), func() {
				if t := h.activeTab(); t != nil {
					h.copySelection(t)
				}
			})
			toolButton(tr("Cut", "剪切"), tr("Copy and clear selected cells", "复制并清空选中单元格"), func() {
				if t := h.activeTab(); t != nil {
					h.cutSelection(t)
				}
			})
			toolButton(tr("Paste", "粘贴"), tr("Paste TSV/CSV block from clipboard", "从剪贴板粘贴 TSV/CSV 块"), func() {
				if t := h.activeTab(); t != nil {
					_ = h.pasteClipboard(t, 0, t.cursorCol())
				}
			})
			toolButton(tr("Clear", "清空"), tr("Clear selected cells", "清空选中单元格"), func() {
				if t := h.activeTab(); t != nil {
					h.clearSelectedCells(t, 0, -1)
				}
			})
			toolButton(tr("+Row", "+行"), tr("Insert row below selected row", "在选中行下方插入一行"), func() {
				if t := h.activeTab(); t != nil {
					h.insertRow(t, true)
				}
			})
			toolButton(tr("-Row", "-行"), tr("Delete selected rows", "删除选中行"), func() {
				if t := h.activeTab(); t != nil {
					h.deleteRows(t, nil)
				}
			})
			toolButton(tr("+Col", "+列"), tr("Insert column after cursor column", "在光标列右侧插入一列"), func() {
				if t := h.activeTab(); t != nil {
					h.insertCol(t, t.cursorCol()+1)
				}
			})
			toolButton(tr("-Col", "-列"), tr("Delete cursor column", "删除光标所在列"), func() {
				if t := h.activeTab(); t != nil {
					h.deleteCol(t, t.cursorCol())
				}
			})
			toolButton(tr("Rename col", "重命名列"), tr("Rename cursor column", "重命名当前列"), func() {
				if t := h.activeTab(); t != nil {
					h.startRenameCol(t, t.cursorCol())
				}
			})
			toolButton(tr("Edit cell", "编辑单元格"), tr("Edit selected/cursor cell with multiline support", "多行编辑光标单元格"), func() {
				if t := h.activeTab(); t != nil {
					rows := selectedRowIndices(t, 0)
					if len(rows) > 0 {
						h.startEditCell(t, t.doc.Rows[rows[0]].ID, t.cursorCol())
					}
				}
			})
		})
	})
}

func tablePromptBar(h *tableHub) {
	ui.Show(func() bool { return h.promptKind.Get() != "" }, func() {
		ui.Column().Style(style.Gap(6), style.Padding(8), style.Background(bgSidebar)).Children(func() {
			ui.Text(func() string { return h.promptTitle.Get() }).Style(style.TextColor(fgMuted))
			ui.For(func() []string { return []string{h.promptKind.Get()} }, func(k string) string { return k }, func(kind string) {
				if kind == "discard" {
					ui.Text(tr("Closing will discard unsaved edits to this table. Save failed or is paused by a conflict.", "关闭将放弃未保存修改（当前保存未完成或存在冲突）。"))
					return
				}
				if kind == "cell" {
					ui.TextArea(h.promptText).Lines(3, 6)
				} else {
					ui.TextInput(h.promptText).Label(tr("New column name", "新列名"))
				}
			})
			ui.Row().Style(style.Gap(8)).Children(func() {
				ui.Button(tr("OK", "确定")).OnClick(h.applyPrompt)
				ui.Button(tr("Cancel", "取消")).OnClick(h.cancelPrompt)
			})
		})
	}, nil)
}

func (h *tableHub) activeTableBody(t *tableTab) {
	ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill)).Children(func() {
		ui.Show(func() bool { return t.conflictSig.Get() != "" }, func() {
			ui.Row().Style(style.Gap(6), style.Padding(8), style.Align(style.Center), style.Background(bgField)).Children(func() {
				ui.Text(func() string {
					if t.conflictSig.Get() == "deleted" {
						return tr("Deleted on disk", "文件已被删除")
					}
					return tr("Modified on disk", "文件已被外部修改")
				})
				ui.Button(tr("Reload", "重新加载")).OnClick(func() { h.reloadFromDisk(t) })
				ui.Button(tr("Overwrite", "覆盖保存")).OnClick(func() { h.saveTable(t, true) })
				ui.Button(tr("Save As…", "另存为…")).OnClick(func() { h.saveAsDialog(t) })
			})
		}, nil)
		ui.For(func() []int { return []int{t.rev.Get()} }, func(v int) int { return v }, func(int) {
			buildTableGrid(h, t)
		})
		ui.Box().Style(style.Height(1), style.Width(style.Fill), style.Background(fgLine))
		ui.Text(func() string {
			_ = t.dirtySig.Get()
			_ = t.conflictSig.Get()
			_ = t.rowsSig.Get()
			state := tr("Saved", "已保存")
			if t.dirty {
				state = tr("Unsaved changes", "未保存更改")
			}
			if t.conflict != "" {
				state = tr("Conflict", "冲突未解决")
			}
			if t.notice != "" {
				return fmt.Sprintf("%s · %d × %d · %s — %s", filepath.Base(t.path), len(t.doc.Header), len(t.doc.Rows), state, t.notice)
			}
			return fmt.Sprintf("%s · %d %s × %d %s · %s", filepath.Base(t.path), len(t.doc.Header),
				tr("cols", "列"), len(t.doc.Rows), tr("rows", "行"), state)
		}).Style(style.Padding(6, 10), style.FontSize(12), style.TextColor(fgMuted))
	})
}

func buildTableGrid(h *tableHub, t *tableTab) {
	cols := make([]ui.TableColumn, 0, len(t.doc.Header)+1)
	cols = append(cols, ui.TableColumn{
		Title: "#", ID: "row", Width: 48, MinWidth: 40,
		// Fixed without Frozen: beta.13 Frozen+RowHeader breaks TypeToEdit mapping.
		RowHeader: true, Fixed: true,
	})
	for i, name := range t.doc.Header {
		title := name
		if title == "" {
			title = tr("Column ", "列 ") + strconv.Itoa(i+1)
		}
		cols = append(cols, ui.TableColumn{Title: title, ID: colID(i), Width: 150, MinWidth: 60, Sortable: true})
	}
	ui.Watch(t.sort.Get, func(ui.SortOrder, ui.SortOrder) {
		refreshTableRows(t)
	})
	var tb *ui.TableElement[uint64, uint64]
	tb = ui.Table(t.rowsSig, func(id uint64) uint64 { return id }, cols, func(id uint64, col int) {
		if col == 0 {
			ui.Text(strconv.Itoa(t.doc.RowIndex(id) + 1)).Style(style.TextColor(fgMuted))
			return
		}
		c := col - 1
		if c < 0 || c >= len(t.doc.Header) {
			return
		}
		ri := t.doc.RowIndex(id)
		if ri < 0 {
			return
		}
		if strings.ContainsAny(t.doc.Rows[ri].Cells[c], "\r\n") {
			v := strings.ReplaceAll(t.doc.Rows[ri].Cells[c], "\r\n", "\n")
			ui.Text(strings.ReplaceAll(v, "\n", " ⏎ ")).Tooltip(tr("Multiline cell — use Edit cell to modify", "多行单元格——请用「编辑单元格」修改"))
			return
		}
		slot := t.slot(id, c)
		ui.EditableText(slot.sig)
		ui.Watch(slot.sig.Get, func(v, _ string) {
			h.commitCellSignal(t, id, c, v)
		})
	}).SelectMany(t.selRows).CellSelect(t.cells).Sort(t.sort).Columns(t.layout).
		TypeToEdit().RowHeight(32).
		OnActivate(func(id uint64) { tb.EditChosen() }).
		HeaderMenu(func(m *ui.Menu, col int) {
			c := col - 1
			if c < 0 {
				m.Item(tr("Insert row below", "在下方插入行")).OnClick(func() { h.insertRow(t, true) })
				return
			}
			m.Item(tr("Insert column left", "在左侧插入列")).OnClick(func() { h.insertCol(t, c) })
			m.Item(tr("Insert column right", "在右侧插入列")).OnClick(func() { h.insertCol(t, c+1) })
			m.Item(tr("Rename column…", "重命名列…")).OnClick(func() { h.startRenameCol(t, c) })
			m.Item(tr("Delete column", "删除列")).OnClick(func() { h.deleteCol(t, c) })
		}).
		CellMenu(func(m *ui.Menu, id uint64, col int) {
			c := col - 1
			m.Item(tr("Copy cell", "复制此单元格")).OnClick(func() {
				ri := t.doc.RowIndex(id)
				if ri >= 0 && c >= 0 && c < len(t.doc.Header) {
					_ = h.writeClipboard(t.doc.Rows[ri].Cells[c])
				}
			})
			m.Item(tr("Paste here", "粘贴到此单元格")).OnClick(func() {
				if c >= 0 {
					_ = h.pasteClipboard(t, id, c)
				}
			})
			if c >= 0 {
				m.Item(tr("Edit multiline…", "多行编辑…")).OnClick(func() { h.startEditCell(t, id, c) })
				m.Item(tr("Clear cell", "清空此单元格")).OnClick(func() { h.clearSelectedCells(t, id, c) })
			}
			m.Separator()
			m.Item(tr("Insert row above", "在上方插入行")).OnClick(func() { h.insertRow(t, false) })
			m.Item(tr("Insert row below", "在下方插入行")).OnClick(func() { h.insertRow(t, true) })
			m.Item(tr("Delete this row", "删除此行")).OnClick(func() { h.deleteRows(t, []int{t.doc.RowIndex(id)}) })
		}).
		Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0))
}
