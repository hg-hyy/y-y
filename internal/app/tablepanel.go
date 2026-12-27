package app

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/ui/kit"
)

// The default extent of a read-only sheet grid: columns A to Z and 1000
// rows, with blank cells out to it so every cell has its grid lines, as a
// spreadsheet shows. Filler row IDs sit far above any document row ID.
const (
	gridMinCols   = 26
	gridMinRows   = 1000
	fillerRowBase = uint64(1) << 62
)

// isFillerRow reports whether id is a blank display row of a read-only grid.
func isFillerRow(id uint64) bool { return id >= fillerRowBase }

// tableSelectionStyle paints the chosen block of cells in the sidebar's
// chosen-chat background, in both themes. CellText is transparent only to
// keep the toolkit from drawing its cursor border around the block's last
// cell; the grid's cells set their own text colors, so text stays readable.
var tableSelectionStyle = ui.CellsStyle{Cell: bgFieldHover, CellText: style.Transparent}

// gridRowNumber is the row number shown beside a grid row: the sheet's own
// number for a real row, and the next number for a blank filler row.
func (t *tableTab) gridRowNumber(id uint64) int {
	if isFillerRow(id) {
		return len(t.doc.Rows) + int(id-fillerRowBase) + 1
	}
	return t.doc.RowIndex(id) + 1
}

// tableIconButton is a square icon button of the table panel's top bar.
func (a *app) tableIconButton(label, tip string, ic *ui.SVG, fn func()) {
	ui.ButtonBase().Label(label).Tooltip(tip).OnClick(fn).
		Style(style.Width(28), style.Height(28), style.Radius(8), style.Cursor(style.CursorPointer),
			style.Hover(style.Background(bgField))).
		Children(func() { ui.Icon(ic).Style(style.FontSize(17), style.TextColor(fgMuted)) })
}

func (a *app) tablePanel() {
	if a.tables == nil {
		a.tables = newTableHub(a)
	}
	h := a.tables
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0)).Children(func() {
		// One bar on top: the open tables as tabs on the left, the actions
		// for the table on show on the right. The whole height under it is
		// the grid, as a spreadsheet has it.
		ui.Row().Style(style.Height(36), style.Width(style.Fill), style.Gap(2), style.Padding(0, 6),
			style.Align(style.Center), style.Background(bgSidebar), style.NoShrink(true)).Children(func() {
			ui.ScrollView().Style(style.Grow(1), style.MinWidth(0), style.Height(32)).Children(func() {
				ui.Row().Style(style.Height(32), style.Align(style.Center), style.Gap(3)).Children(func() {
					ui.For(h.tabs, func(t *tableTab) uint64 { return t.id }, func(t *tableTab) {
						h.tableTabRow(t)
					})
				})
			})
			ui.Show(func() bool {
				t := h.activeTabTracked()
				return t != nil && !t.readOnly
			}, func() {
				a.tableIconButton(tr("Save", "保存"), tr("Save table", "保存表格"), kit.SaveIcon, func() {
					if t := h.activeTab(); t != nil {
						h.saveNow(t)
					}
				})
			}, nil)
			ui.Show(func() bool {
				t := h.activeTabTracked()
				return t != nil && t.readOnly
			}, func() {
				a.tableIconButton(tr("Save as", "另存为"), tr("Save a copy as CSV or TSV", "另存为 CSV 或 TSV 副本"), kit.SaveIcon, func() {
					if t := h.activeTab(); t != nil {
						h.saveAsDialog(t)
					}
				})
			}, nil)
			ui.Show(func() bool { return h.activeTabTracked() != nil }, func() {
				a.tableIconButton(tr("Export Excel", "导出 Excel"), tr("Export as an Excel workbook", "导出为 Excel 工作簿"), kit.FileIcon, func() {
					if t := h.activeTab(); t != nil {
						h.exportExcelDialog(t)
					}
				})
			}, nil)
			a.tableIconButton(tr("Open table", "打开表格"), tr("Open a CSV, TSV or XLSX file", "打开 CSV、TSV 或 XLSX 文件"),
				kit.FolderIcon, h.openDialog)
		})
		tablePromptBar(h)
		ui.Show(func() bool { return h.activeTabTracked() == nil }, func() {
			ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center),
				style.Gap(12), style.Padding(24)).Children(func() {
				ui.Text(tr("Open a local CSV, TSV or XLSX table", "打开本地 CSV、TSV 或 XLSX 表格")).Style(style.FontSize(15))
				ui.Text(tr("Files in the workspace, or created by the agent. Local only.", "可打开工作区或生成的本地表格文件，不联网。")).Style(style.TextColor(fgMuted))
				ui.Row().Style(style.Gap(10)).Children(func() {
					ui.Button(tr("Open table…", "打开表格…")).OnClick(h.openDialog)
				})
			})
		}, nil)
		ui.For(func() []*tableTab {
			t := h.activeTabTracked()
			if t == nil {
				return nil
			}
			return []*tableTab{t}
		}, func(t *tableTab) uint64 { return t.id }, func(t *tableTab) {
			h.activeTableBody(t)
		})
	})
}

// tableTabRow is one table tab in the top bar: the file's name, a dot while
// it has unsaved changes, and a close button that always shows.
func (h *tableHub) tableTabRow(t *tableTab) {
	ui.Row().Style(style.Align(style.Center), style.Radius(7),
		style.Background(func() style.Color {
			if h.active.Get() == t.id {
				return bgFieldHover
			}
			return style.Transparent
		})).Children(func() {
		ui.ButtonBase().Label(func() string { return tableTabLabel(t) }).Tooltip(t.path).
			OnClick(func() { h.focusTab(t) }).
			Style(style.Height(24), style.Padding(0, 8), style.Radius(7), style.Cursor(style.CursorPointer),
				style.Hover(style.Background(bgField))).Children(func() {
			ui.Text(func() string { return filepath.Base(t.path) }).
				Style(style.FontSize(11.5), style.MaxLines(1), style.TextColor(fgText))
			ui.Show(func() bool { return t.dirtySig.Get() }, func() {
				ui.Box().Style(style.Width(5), style.Height(5), style.Radius(3), style.MarginLeft(2), style.Background(fgAccent))
			}, nil)
		})
		ui.ButtonBase().Label(tr("Close ", "关闭 ")+filepath.Base(t.path)).Tooltip(tr("Close table", "关闭表格")).
			OnClick(func() { h.closeTab(t.id, false) }).
			Style(style.Width(20), style.Height(20), style.Radius(6), style.Cursor(style.CursorPointer),
				style.Hover(style.Background(bgField))).
			Children(func() { ui.Icon(kit.CloseIcon).Style(style.FontSize(10), style.TextColor(fgMuted)) })
	})
}

func tableTabLabel(t *tableTab) string {
	dot := ""
	if t.dirtySig.Get() {
		dot = " ●"
	}
	return filepath.Base(t.path) + dot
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
		ui.Show(func() bool { return !t.readOnly && t.conflictSig.Get() != "" }, func() {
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
		h.sheetTabBar(t)
		ui.Box().Style(style.Height(1), style.Width(style.Fill), style.Background(gridLine), style.NoShrink(true))
		ui.For(func() []int { return []int{t.rev.Get()} }, func(v int) int { return v }, func(int) {
			buildTableGrid(h, t)
		})
		ui.Box().Style(style.Height(1), style.Width(style.Fill), style.Background(gridLine), style.NoShrink(true))
		ui.Text(func() string { return tableStatusLine(t) }).
			Style(style.Padding(6, 10), style.FontSize(12), style.TextColor(fgMuted))
	})
}

// sheetTabBar lists the sheets of a read-only workbook above its grid, when
// there is more than one to choose from.
func (h *tableHub) sheetTabBar(t *tableTab) {
	ui.Show(func() bool { return t.readOnly && t.book != nil && len(t.book.Sheets) > 1 }, func() {
		ui.ScrollView().Style(style.Height(32), style.Width(style.Fill), style.NoShrink(true), style.Background(bgSidebar)).Children(func() {
			ui.Row().Style(style.Height(32), style.Gap(4), style.Padding(0, 8), style.Align(style.Center)).Children(func() {
				ui.For(func() []int { return []int{t.rev.Get()} }, func(v int) int { return v }, func(int) {
					for i, sheet := range t.book.Sheets {
						i, name := i, sheet.Name
						ui.ButtonBase().Label(name).Tooltip(name).
							OnClick(func() { h.switchSheet(t, i) }).
							Style(style.Height(24), style.Padding(0, 10), style.Radius(6), style.Cursor(style.CursorPointer),
								style.Background(func() style.Color {
									if t.sheet == i {
										return bgFieldHover
									}
									return style.Transparent
								}),
								style.Hover(style.Background(bgField))).Children(func() {
							ui.Text(name).Style(style.FontSize(11.5), style.TextColor(fgText))
						})
					}
				})
			})
		})
	}, nil)
}

// tableStatusLine is the line under the grid: the file, for a workbook the
// sheet on show, the size and the save state or the read-only note.
func tableStatusLine(t *tableTab) string {
	_ = t.dirtySig.Get()
	_ = t.conflictSig.Get()
	_ = t.rowsSig.Get()
	if t.readOnly {
		total, name := 1, ""
		if t.book != nil {
			total = len(t.book.Sheets)
			if t.sheet >= 0 && t.sheet < len(t.book.Sheets) {
				name = t.book.Sheets[t.sheet].Name
			}
		}
		return fmt.Sprintf("%s · %s %d/%d \"%s\" · %d %s × %d %s · %s", filepath.Base(t.path),
			tr("Sheet", "工作表"), t.sheet+1, total, name,
			len(t.doc.Header), tr("cols", "列"), len(t.doc.Rows), tr("rows", "行"),
			tr("Read-only (raw values)", "只读（原值）"))
	}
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
}

// cellInBlock reports whether the cell of row id and table column col is in
// the chosen block, whose cells paint their own highlight without the grid
// lines, so the cursor's border stays whole.
func cellInBlock(t *tableTab, id uint64, col int) bool {
	if !t.selRows.PeekHas(id) {
		return false
	}
	r := t.cells.Peek()
	if r.All {
		return true
	}
	if col <= 0 {
		return false
	}
	c := col - 1
	cur, anc := parseColID(r.Cursor), parseColID(r.Anchor)
	if cur < 0 || cur >= len(t.doc.Header) {
		cur = 0
	}
	if anc < 0 || anc >= len(t.doc.Header) {
		anc = cur
	}
	return c >= min(cur, anc) && c <= max(cur, anc)
}

func buildTableGrid(h *tableHub, t *tableTab) {
	ncols := len(t.doc.Header)
	if ncols < gridMinCols {
		ncols = gridMinCols
	}
	cols := make([]ui.TableColumn, 0, ncols+1)
	cols = append(cols, ui.TableColumn{
		Title: "#", ID: "row", Width: 48, MinWidth: 40,
		// Fixed without Frozen: beta.13 Frozen+RowHeader breaks TypeToEdit mapping.
		RowHeader: true, Fixed: true,
	})
	for i := 0; i < ncols; i++ {
		title := sheetColName(i)
		if i < len(t.doc.Header) {
			title = t.doc.Header[i]
			if title == "" {
				if t.readOnly {
					title = sheetColName(i)
				} else {
					title = tr("Column ", "列 ") + strconv.Itoa(i+1)
				}
			}
		}
		// No Sortable: sorting only reordered the view while the row numbers
		// stayed with the document's rows, so the # column read out of order.
		cols = append(cols, ui.TableColumn{Title: title, ID: colID(i), Width: 150, MinWidth: 60})
	}
	// gridCell wraps a body cell's content and draws its grid lines in the
	// theme's line color: every cell its top edge and its right edge, which
	// is the column edge its header draws its short separator on. The box is
	// the cell's content box, 10 units in from the cell's left and right
	// edges (the cell's horizontal padding at the fixed row height), so the
	// lines are moved back out to the cell's own edges. Cells of the chosen
	// block draw none, keeping the block a clean fill.
	//
	// Every cell sets its own text color because the chosen block's cell
	// style uses a transparent text color (see selectionStyle below).
	gridCell := func(id uint64, col int, body func()) {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Justify(style.Center)).Draw(func(p *ui.Painter, r ui.Rect) {
			if cellInBlock(t, id, col) {
				return
			}
			c := gridLine
			p.Fill(ui.Rect{X: r.X - 10, Y: r.Y, W: r.W + 20, H: 1}, c, 0)
			p.Fill(ui.Rect{X: r.X + r.W + 9, Y: r.Y, W: 1, H: r.H}, c, 0)
		}).Children(body)
	}
	var tb *ui.TableElement[uint64, uint64]
	tb = ui.Table(t.rowsSig, func(id uint64) uint64 { return id }, cols, func(id uint64, col int) {
		if col == 0 {
			gridCell(id, col, func() {
				ui.Text(strconv.Itoa(t.gridRowNumber(id))).Style(style.TextColor(fgMuted))
			})
			return
		}
		c := col - 1
		if c < 0 || c >= ncols {
			return
		}
		if isFillerRow(id) || c >= len(t.doc.Header) {
			// Blank cells out to the sheet's default extent: bordered and
			// empty on every table, as a spreadsheet shows them.
			gridCell(id, col, func() {})
			return
		}
		ri := t.doc.RowIndex(id)
		if ri < 0 {
			return
		}
		raw := t.doc.Rows[ri].Cells[c]
		if strings.ContainsAny(raw, "\r\n") {
			v := strings.ReplaceAll(raw, "\r\n", "\n")
			tip := tr("Multiline cell — use Edit cell to modify", "多行单元格——请用「编辑单元格」修改")
			if t.readOnly {
				tip = tr("Multiline cell — shown on one line", "多行单元格——单行显示")
			}
			gridCell(id, col, func() {
				ui.Text(strings.ReplaceAll(v, "\n", " ⏎ ")).Tooltip(tip).Style(style.TextColor(fgText))
			})
			return
		}
		if t.readOnly {
			gridCell(id, col, func() { ui.Text(raw).Style(style.TextColor(fgText)) })
			return
		}
		slot := t.slot(id, c)
		gridCell(id, col, func() {
			ui.EditableText(slot.sig).Style(style.TextColor(fgText))
			ui.Watch(slot.sig.Get, func(v, _ string) {
				h.commitCellSignal(t, id, c, v)
			})
		})
	}).SelectMany(t.selRows).CellSelect(t.cells).Columns(t.layout).RowHeight(32).
		CellsStyle(tableSelectionStyle)
	if !t.readOnly {
		tb = tb.TypeToEdit().OnActivate(func(id uint64) { tb.EditChosen() })
	}
	tb.HeaderMenu(func(m *ui.Menu, col int) {
		if t.readOnly {
			if col > 0 {
				m.Item(tr("Copy column", "复制此列")).OnClick(func() { h.copyColumn(t, col-1) })
			}
			return
		}
		c := col - 1
		if c < 0 {
			m.Item(tr("Insert row below", "在下方插入行")).OnClick(func() { h.insertRow(t, true) })
			return
		}
		if c >= len(t.doc.Header) {
			// A blank column beyond the table: the only edit it takes is
			// adding a column at the end.
			m.Item(tr("Insert column", "插入列")).OnClick(func() { h.insertCol(t, len(t.doc.Header)) })
			return
		}
		m.Item(tr("Insert column left", "在左侧插入列")).OnClick(func() { h.insertCol(t, c) })
		m.Item(tr("Insert column right", "在右侧插入列")).OnClick(func() { h.insertCol(t, c+1) })
		m.Item(tr("Rename column…", "重命名列…")).OnClick(func() { h.startRenameCol(t, c) })
		m.Item(tr("Delete column", "删除列")).OnClick(func() { h.deleteCol(t, c) })
	}).
		CellMenu(func(m *ui.Menu, id uint64, col int) {
			c := col - 1
			ri := t.doc.RowIndex(id)
			real := ri >= 0 && c >= 0 && c < len(t.doc.Header)
			m.Item(tr("Copy cell", "复制此单元格")).OnClick(func() {
				if real {
					_ = h.writeClipboard(t.doc.Rows[ri].Cells[c])
				}
			})
			if t.readOnly || !real {
				return
			}
			m.Item(tr("Paste here", "粘贴到此单元格")).OnClick(func() {
				_ = h.pasteClipboard(t, id, c)
			})
			m.Item(tr("Edit multiline…", "多行编辑…")).OnClick(func() { h.startEditCell(t, id, c) })
			m.Item(tr("Clear cell", "清空此单元格")).OnClick(func() { h.clearSelectedCells(t, id, c) })
			m.Separator()
			m.Item(tr("Insert row above", "在上方插入行")).OnClick(func() { h.insertRow(t, false) })
			m.Item(tr("Insert row below", "在下方插入行")).OnClick(func() { h.insertRow(t, true) })
			m.Item(tr("Delete this row", "删除此行")).OnClick(func() { h.deleteRows(t, []int{ri}) })
		}).
		Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0))
}
