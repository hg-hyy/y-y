# yy 右侧栏本地表格面板（MyGo ui.Table + CSV/TSV）调研与开发方案

- **日期**：2026-12-25 · **状态**：`todo`（仅调研与方案，未改任何生产代码）
- **yy 基线**：`5900b85`（工作树含并行会话改动；`docs/generated/facts.md` 记录：生产 516 文件/98,684 行、测试 83,258 行、50 工具、1,711 Test）
- **需求（用户已确认）**：右侧栏新增「表格」tab；本地 CSV/TSV 文件（由 yy/agent 生成或用户新建），存在工作区或项目目录；第一版**完整编辑**；右栏新 tab + 打开 CSV 自动切换；**不需要在线/联网/协作**
- **证据等级**：yy 现状与 MyGo 能力为**代码审读**（逐条 file:line 见 §2/§3）；行数为**估算**（标「估」）；**本方案未实现、未运行、未做原型**，需按 §8「未验证项」先做 spike。

---

> **进度与原型实测（2026-12-26，基线 `0b182e8` 之后的本地提交）**：`internal/dsv`（解析/写回/行列操作/100 步撤销栈）与右栏表格 tab、`.csv/.tsv` 自动路由、多文件页签、内联/多行编辑、撤销重做、行列增删重命名、TSV 复制剪切粘贴清空、600ms 防抖原子保存与外部冲突条（重新加载/覆盖保存/另存为）、关闭确认与 `beforeQuit` flush 已实现并通过 `TestTable*` 与相邻面板回归。原型实测推翻了 §4/§8 的三处框架假设：① beta.13 的 `VirtualColumns()` 与 `TypeToEdit()` 同时使用会导致行编辑器注册查找失败，本版**不启用 `VirtualColumns()`**（保留行虚拟化）；② `RowHeader` 同时设 `Fixed:true, Frozen:true` 会使点击后 `TypeToEdit` 失效，故行号列用 `Fixed:true` **不设 `Frozen`**；③ `RowLabel` 若返回第 0 列文本会让整行可访问性标签与单元格文本同名、干扰点击命中，本版不设 `RowLabel`。另实测 `Tab` 键将焦点移出表格而非移动单元格光标（游标移动用方向键）。保持 `MinPanelWidth = 400`（tab 条横向滚动）。`CHANGELOG` 的 0.2.2 段为发布冻结段，本功能的变更日志条目留到升版本 0.2.3 时写入；本批代码在本地提交，等 v0.2.2 打 tag 后再推 `main`（或经用户确认推送）。

## §0 结论先行

| 结论 | 依据 |
|---|---|
| **可行，且不需要升级 MyGo** | yy 锁定的 `github.com/egoist/mygo v1.0.0-beta.13.0.20261215151100-922687f5b0d8` 已包含 `ui.Table`、`CellSelect`、`TypeToEdit`、`EditableText`、`Columns(TableLayout)`、`VirtualColumns` 等（§3，实读模块缓存源码）；无需线上服务、无需新增依赖 |
| **形态**：右栏第 8 个 tab「表格」+ 面板内多文件 tab 条 | 现有右栏 `panel.go:17-26,30-60` 已按平台常量分 tab，`platform/window.go:86-94,145` 登记名称并持久化；新增 `TabTable` 是顺着现有机制 |
| **数据唯一真源 = 磁盘上的 .csv/.tsv** | 用户选择「本地 CSV/TSV，存在工作区或项目目录」；不建数据库/JSON 表簿；自动保存写回原文件；外部（agent/Excel）改写时检测并让用户选择，不静默覆盖 |
| **MyGo 只给视图层，其余 yy 自建** | `ui.Table` 提供虚拟化行列、表头排序/列宽/列序、冻结列与行号列、单元格块选、TypeToEdit 内联编辑；**没有** 剪贴板、撤销/重做、增删行列、CSV/TSV 读写、自动保存、冲突检测（§3 对照） |
| **推荐落点** | 新建纯逻辑包 `internal/dsv`（CSV/TSV 解析写回 + 表格模型 + 操作/撤销，stdlib only，可单测）；`internal/app` 新增 `table*.go` 做状态与 UI；复用现有 dialog / clipboard / shortcut / 文件打开路径 |
| **成本（估）** | 生产 ~1,300–1,700 行（分 5–6 个 ≤500 行文件），测试 ~900–1,300 行；约 3–5 人日；需在 `internal/archtest/testdata/budget.txt` 给 `internal/app` 加预算注记并给新包加基线（§6） |
| **首版不做** | 公式/计算、合并单元格、xlsx、条件格式、图表、筛选器、多区域选择、多人/在线、Excel 级格式保真、列宽写回 CSV、GBK 自动转换（提示用户，P2 再议） |

---

## §1 需求规格（第一版）

| 项 | 规格 |
|---|---|
| **入口** | ① 右栏 header 新 tab「表格」（第 8 个：Web、Files、Editor、Changes、Artifacts、Terminal、Tasks、**Table**）；② Files 面板点击 `.csv` / `.tsv` 文件 → 自动切到表格 tab 并载入；③ 编辑器「打开文件」对话框选 `.csv`/`.tsv` → 走表格 tab；④ 保留「用文本编辑器打开」入口（Files 右键 / 表格工具栏）不强占原文本编辑能力 |
| **新建** | 表格工具栏「新建表格」：在当前会话工作目录（`a.workDir(c)`，见 §2）创建 `table-YYYYMMDD-HHMMSS.csv`（支持 `.tsv`），默认 5 列 × 20 行、列名 `A..E`；文件重名自动加后缀；创建后立即打开 |
| **打开/切换** | 面板内自己的文件 tab 条（参照 `docTabs` 形态）：同一路径只开一个 tab；重复打开切到已有 tab；tab 上 dirty 圆点 + 关闭按钮；关闭前若未保存/冲突未决先提示 |
| **数据格式** | UTF-8（加载时去 BOM 并记住，保存时保留/按原样写回 BOM）；分隔符：`.tsv`→Tab，其余按首行嗅探（逗号优先，其次分号/Tab；`;` 仅嗅探）；换行：保持原文件 LF/CRLF，未知默认 LF；RFC4180 引号/转义/字段内换行；参差行补齐到最大列数；首行为列标题 |
| **上限** | 打开 ≤ 2 MiB 或 ≤ 20,000 行的 CSV/TSV（超限 toast 提示并拒绝）；空文件=1 列 0 行；单单元格文本无硬上限但内联编辑限单行，含换行单元格走多行编辑（§4.4） |
| **编辑（完整版）** | 单元格内联编辑（F2 / 双击 / Enter / 选中后直接键入，`EditChosen` + `TypeToEdit`）；Tab/Shift+Tab 单元格间移动（MyGo 表格是否自带见 §8 未验证，需在 app 层或确认）；增删行（上方/下方/多选整行删除）、增删列（左/右/多列）、重命名列；撤销/重做（≥50 步，快照式）；复制/剪切/粘贴（块，TSV；与 Excel/WPS 互通）；排序（视图排序，不改文件顺序）；列宽拖拽/双击自适应、列序拖动、首列冻结、行号列、列布局会话内保存；右键菜单（表头/单元格） |
| **保存** | 每次编辑/结构操作后 600 ms 防抖自动写回；`Ctrl/Cmd+S` 立即保存；切 tab、关 tab、切会话、关窗口前 flush；写回用**同目录临时文件 + 原子替换**（Windows 上目标被 Excel 占用会失败 → toast + 保持 dirty，可重试） |
| **外部冲突** | 载入/每次保存前记录 `size + mtime + sha256`；保存前重读比对：若磁盘内容已变（agent 或 Excel 改写）→ 顶部冲突条【重新加载】【覆盖保存】【另存为…】，禁止静默覆盖；外部删除时提示另存 |
| **只读/失败** | 目录不可写、路径被锁、超限、非文本 → 面板内横幅提示 + 只读仍可浏览/复制 |
| **i18n** | 全部字符串走 `tr(en, zh)`（`internal/app/i18n.go:22`），中英双写；图标放 `internal/ui/kit/icons.go`（`TestIconsOnlyInKit` 要求，`internal/archtest/icons_test.go`） |
| **存储位置** | 只写用户选择的 CSV/TSV 原路径或 `a.workDir(当前会话)` 下新建文件；不写 `config.json`、不写 `~/.yy` 数据库；列宽/排序/撤销栈仅内存，不跨会话 |

---

## §2 yy 现状证据（右侧栏、打开路径、目录、门禁）

| 事项 | 现状（file:line） | 对方案的含义 |
|---|---|---|
| 右栏 tab 常量与视图 | `internal/app/panel.go:17-26`（`tabWeb…tabTasks`）；`panelView()` `panel.go:30-60`（tab 条在 `ScrollView` 内、`tabButton` 于 `:40-46`、内容 `ui.Show` 于 `:52-58`）；`tabButton()` `:95-120` | 新增 `tabTable = platform.TabTable` + 一枚 `a.tabButton(...)` + 一行 `ui.Show(... a.tablePanel ...)` |
| tab 名称/持久化 | `internal/platform/window.go:86-94`（iota 常量）；`:123` `PanelTab string`；`:145` `PanelTabNames`；`:148-152` `PanelTabName`；`:157-165` `PanelTabIndex`（未知名回落 `TabWeb`）；`internal/app/state.go:114` 写 `PanelTab`；`:128-160` 300 ms 防抖写 `config.json` | 加 `"table"` 进 `PanelTabNames` 即可持久化；旧版读到 `"table"` 安全回落 web；新版读到旧名不变 |
| 右栏最小宽度注释 | `platform/window.go:103-108` 注释按 **7 个 28px tab** 算出 398 → `MinPanelWidth = 400` | 第 8 个 tab 合计 428 > 400：tab 条本身可横向滚动（`panel.go:38`），需同步改注释与宽度计算，并核对窄窗展示 |
| 文件点击 → 打开 | `internal/app/explorer.go:63,89` 调 `openFile(path)`；`openFile` `:198-208`（`os.ReadFile` → `showFile` → `panelTab.Set(tabDoc)`）；`showFile` `:211-228`（图片解码；>1 MiB 拒；NUL 拒；`loadDoc`） | CSV 自动切表 tab 的钩子应放 `showFile`（所有入口共用）或 `openFile`；`.csv` / `.tsv` 分支到 `openTableFile`，切 `tabTable` |
| 编辑器打开对话框 | `internal/app/doceditor.go:316-338` 的 `openDoc` 过滤器已含 `"csv"`（`:327`）；`openDocPaths` `:340-355` 读文件 → `showFile` → 切 `tabDoc` | 选 `.csv` 将自动走表 tab；对话框可补 `tsv` 过滤项；`loadDoc` 仍是「用文本编辑器打开」的后端 |
| 其他打开入口 | `chatdetail.go:346`（步骤文件）、`openartifact.go:133`、`notify.go:107`、`tasks.go:156` 都走 `a.openFile` | 这些入口未来打开 CSV 也会进表 tab；若要强制文本需显式调用文本路径 |
| 当前工作目录 | `internal/app/chatworkspace.go:52-66` `workDir(c)`：worktree → 项目目录 → 该会话 `wsDir` → `defaultWorkspace()`；`panel.go:137-147` `defaultWorkspaceDir()` = `%USERPROFILE%\.yy\workspace`（低完整性时用 low profile）；`:152-155` `defaultWorkspace` | 「新建表格」默认落点 = `a.workDir(当前会话)`；远程会话/无目录时给明确提示或回退到默认工作区（§8 未决） |
| 文件对话框 | `explorer.go:180-196`（`mygo.Dialog.Open`）；`doceditor.go:321-336`（Open）；`:360-370`（Save）；`images.go:350` | 表格「打开 / 另存为」直接复用 `mygo.Dialog` 的 Filters（csv/tsv） |
| 剪贴板 | 写：`a.c.WriteClipboard(text)`（如 `chatworkspace.go:214`、`selection.go:227`）；读：`a.c.Clipboard().Data(transfer.PNG).Read(transfer.PNG)`（`images.go:77`） | 粘贴读文本用同一 `Clipboard()` 接口，失败（无文本/非文本）toast 提示 |
| 全局快捷键 | `internal/app/prefs.go:151-178`：`ui.Shortcut(ui.Cmd, ui.KeyN, …)`、`bindShortcut` 绑定用户可配键；`shortcuts.go:138-143` 面板开关（默认 `ctrl+j`） | 表内 `Cmd/Ctrl+C/V/X/Z/Shift+Z/S` 用 `ui.Shortcut` 注册在 `tablePanel()` 构建作用域内（仅表 tab 可见时生效）；与输入框的优先级需 spike |
| 测试写法 | `internal/app/tasks_test.go:14-35`：`isolateProfile` + `newTestApp` + `ui.NewTester(a.view,1200,760)` + `tt.Frame()/HasText/Find/Click`；`:39-58` 断言 `panelTab` 与空态 | 新表测试照此写：`a.panelTab.Set(tabTable)`、`tt` 驱动；数据用 `t.TempDir()` 下的 CSV |
| 门禁（必须遵守） | `internal/archtest/archtest_test.go:18-21`（生产文件 >500 行需 allowlist，新文件不可入 allowlist：`:128-153`）；`testdata/budget.txt` `internal/app 51355 52574` + `TestBudgetRaisesCarryNote`（`:223-273` 要求 `prod A -> B, test A -> B: 原因` 注记）+ `TestPackageLineBudget`（`:275-315`，新包也要基线行）；`TestDependencyDirection`（`:363+`，`internal/app` 为图顶，新叶子包 stdlib-only 合法） | 新文件每个 ≤500 行；`internal/app` 需在同一提交抬高预算并写注记；新 `internal/dsv` 要加 budget.txt 基线；图标仅在 kit |
| 文档门禁 | `docs/README.md` 索引 + `registry.json`（status/topic/as_of 唯一）；`TestDocs` D0–D13（`docs_test.go`）；D13 只针对 active 文档 | 本方案登记为 `todo`，topic 唯一 |

---

## §3 MyGo `ui.Table` 能力与缺口（对照 yy 已锁定的 beta.13 模块缓存）

| 能力 | 状态 | 证据（`…/mygo@v1.0.0-beta.13…`） |
|---|---|---|
| 表格构造 `ui.Table(items, key, columns, cell)` | 有 | `ui/table.go:171`；items 为切片或信号/memo/函数；文档 `docs-zh/ui/table.md:5` |
| 行虚拟化 / 列虚拟化 | 有 | `docs-zh/ui/table.md:5,67`；`VirtualColumns()` `ui/table.go:576`（每列须有 `Width`） |
| 列属性 `Title/ID/Width/MinWidth/MaxWidth/Align/Sortable/Fixed/Frozen/RowHeader` | 有 | `ui/table.go:14-58`（`RowHeader` `:40`、`Frozen` `:48`）；`docs-zh/ui/table.md:37-57` |
| 列宽拖拽/双击自适应、列拖动换序、布局保存恢复 | 有 | `Columns(*Signal[TableLayout])` `ui/table.go:558`；`docs-zh/ui/table.md:51-65` |
| 单列/多列排序（表头点击、Shift/Cmd 连点，箭头编号） | 有（**只提供交互与排序状态信号，排序切片由应用派生**） | `docs-zh/ui/table.md:69-96`；`Sort`/`SortBy`（`ui/table.go`） |
| 整行选择/多行/拖动/行重排 | 有 | `Select`/`SelectMany`（`ui/table.go:607`）/`DragSelect`/`Reorder`/`DragRows` |
| 单元格块选择（电子表格式，单块） | 有 | `CellSelect(*Signal[ColumnRange])` `ui/cellselect.go:79`；`ColumnRange{Cursor,Anchor,All}` `:38-44`；`CellsStyle{Cell,CellText,Row,Stripe}` `:23-33`；`CellSelected` `:593`；`SelectedColumns/SelectColumns`（docs :147）；`ui` 自己处理方向键/Shift/Cmd-click/Cmd+A（`cellselect.go:497-545`） |
| 表头/单元格菜单与追加内容 | 有 | `HeaderMenu` `ui/table.go:484`、`HeaderCell` `:492`、`CellMenu` `:508` |
| 单元格内联编辑 | 有（配合 `EditableText`） | `TypeToEdit()` `ui/table_typeedit.go:18`、`EditChosen()` `:29`；`EditableText(value *Signal[string])` `ui/editable.go:82`：F2/Enter/双击进入、**编辑结束才写信号**、Escape 放弃、内部是单行 `TextInput`（`:146` 附近）；`docs-zh/ui/editable-text.md` |
| 多行单元格编辑 | 需自定义 | `EditableText` 为单行；yy 已有 `ui.TextArea(sig).Lines(min,max)`（`internal/app/approvaldialog_view.go:174` 用法），可做「多行编辑弹窗」 |
| 行高/表头分组/斑马纹/无障碍 | 行高 `RowHeight`；`RowHeader` 行号列；`CellsStyle.Stripe`；Role 表/列头/行/单元格 | `docs-zh/ui/table.md:126,139-150,178-180` |
| **剪贴板（块复制/粘贴/剪切）** | **无**（`table*.go`/`cellselect.go` 无 clipboard/`KeyC` 处理；仅 `richtext` 表格有粘贴） | `rg` 结果 0 命中（审读） |
| **撤销/重做** | **无** | 同上；需应用层快照栈 |
| **增删行列 / 重命名列** | **无**（表格只是行列的渲染；items 与 cols 由应用给） | 需应用层维护行/列模型并改内存切片 |
| **CSV/TSV 解析/写回、自动保存、冲突检测** | **无** | 需 `internal/dsv` + app 保存层 |
| 筛选器 / 合并单元格 / 公式 / 条件格式 / 冻结行 | **无**（`HeaderCell` 可放自定义筛选按钮，但过滤逻辑自写；无行冻结，仅列 `Frozen`） | `docs-zh/ui/table.md` 无对应章节 |

---

## §4 目标设计

### 4.1 分层

```
internal/dsv（新，stdlib only，无 UI/磁盘/时间）
  Document{Delimiter byte, Header []string, Rows []Row{ID uint64, Cells []string}, HasBOM bool, Newline string}
  Parse(data []byte, ext string) (*Document, error)     // encoding/csv，FieldsPerRecord=-1，嗅探分隔符/换行/BOM
  Format(doc) []byte                                     // 保持分隔符/换行/BOM；RFC4180 引号
  Ops: SetCell / InsertRow(s) / DeleteRows / InsertCol(s) / DeleteCol(s) / RenameCol / MoveCol
  Snapshot/Restore + UndoStack（限 100 步；同格连续编辑合并）

internal/app（表 tab 状态与 UI，每文件 ≤500 行）
  tablepanel.go    tabTable 常量、panel 入口、tab 条、工具栏、空态、状态条、冲突条
  tablemodel.go    tableState/tableTab、路径↔tab 注册、cellSignals 缓存、排序 memo、打开/新建/关闭
  tableops.go      编辑提交、撤销/重做、行列操作、剪贴板、菜单、快捷键
  tableio.go       原子写、600 ms 自动保存、磁盘指纹、外部冲突与对话框
```

- **行键**：加载时按行分配稳定 `rowID uint64`（自增，重载/新建重置）；排序、增删行都不改行身份；`SelectMany(*ui.Set[uint64])`、`CellSelect(*ui.Signal[ui.ColumnRange])`。
- **列键**：列 ID 用稳定 `c<colID>`（不是标题），标题在 `TableColumn.Title` 显示；`ColumnRange.Cursor/Anchor` 使用该 ID，重命名列不破坏选区/排序；排序 `SortOrder.Column` 也存列 ID。
- **单元格信号**：每格一个 `*ui.Signal[string]`（懒建，`map[cellKey]*ui.Signal[string]`，仅视口内会创建）；`EditableText` 编辑结束写信号 → 用 `ui.Watch(sig.Get, func(v, prev){})` 捕获提交（`Watch` 首次 apply 的 prev 为零值，需 `if prev == "" && !seen` 守卫防误记；`ui/reactive.go:174` 及注释）。提交时与模型值比较：不同则入撤销栈、更新模型、标 dirty、排自动保存。
- **UI 骨架**（示意，非最终代码）：

```go
ui.Table(sortedRows, func(r *tableRow) uint64 { return r.ID }, cols, func(r *tableRow, col int) {
    if col == 0 { ui.Text(strconv.Itoa(rowNo(r.ID))) ; return }      // RowHeader 行号列
    sig := t.cellSig(r.ID, col-1)
    ui.EditableText(sig)                                              // 单行内联编辑
}).Sort(t.sortOrder).SelectMany(t.selRows).CellSelect(t.selCols).
    CellsStyle(cellStyle).Columns(t.layout).VirtualColumns().
    TypeToEdit().RowHeight(rowH).Label("Table").
    HeaderMenu(t.headerMenu).CellMenu(t.cellMenu)
// cols[0] = TableColumn{Title:"#", ID:"row", RowHeader:true, Fixed:true, Frozen:true, Width:48}
// cols[1] = TableColumn{Title:header[0], ID:"c<id>", Width:160, MinWidth:60, Sortable:true}
```

### 4.2 打开 / 新建 / 切换路由

1. `showFile(path, data)`（`explorer.go:211`）开头判 `isTableFile(path)`（`.csv`/`.tsv`）且非图片、≤上限、非二进制 → `a.openTableFile(path, data)`；`openFile` 不再统一 `panelTab.Set(tabDoc)`。
2. `openTableFile`：已有同路径 tab → 切 `tableSel`；否则解析 → 建 `tableTab`（若解析失败，toast 并回落文本编辑器）→ `panel.Set(true)`、`panelTab.Set(tabTable)`。
3. `openDocPaths`（`doceditor.go:340`）同样走 `showFile`，天然生效；「用文本编辑器打开」显式调用 `openDocPaths` 的文本分支（或新增 `openTextFile(path)`）。
4. 新建：`a.workDir(当前会话)` → `table-YYYYMMDD-HHMMSS.csv`（或用 Save 对话框选位置），写初始 CSV 后走 `openTableFile`。
5. 表格工具栏「打开…」：`mygo.Dialog.Open`（Filters: CSV/TSV）→ `openTableFile`。

### 4.3 面板布局（线框）

```
┌─ 表格 tab（右栏）────────────────────────────────────────────┐
│ [budget.csv ●] [plan.tsv]   +   −撤销 +重做  新建 打开 保存 ⋯ │  ← 文件 tab 条 + 工具
├──────────────────────────────────────────────────────────────┤
│ # │ Name        │ Kind   │ Size ▲                            │  ← 表头（可点排序/拖列宽/拖换列）
│ 1 │ budget.csv  │ csv    │ 9.4 KB                            │  ← 行号列（RowHeader，冻结）
│ 2 │ notes.md    │ md     │ 1.2 KB                            │
├──────────────────────────────────────────────────────────────┤
│ budget.csv · 3 列 × 42 行 · CSV · 已保存 / 正在保存… / 冲突⚠  │  ← 状态条
└──────────────────────────────────────────────────────────────┘
```

- 空态（无表）：图标 + 「打开 CSV/TSV」（`Files` 面板点选）+「新建表格」。
- 顶部冲突条（仅冲突时出现）：`文件已被外部修改（磁盘与上次读取不一致）` +【重新加载】【覆盖保存】【另存为…】。
- 工具栏按钮全部走 `kit` 现有图标（`AddIcon/RemoveIcon/SaveIcon/FolderIcon/UndoIcon` 等）；需要新图标时只加在 `internal/ui/kit/icons.go`。

### 4.4 编辑、撤销、保存、冲突

| 动作 | 规格 |
|---|---|
| 单元格编辑 | F2 / Enter（macOS Return）/ 双击 / `TypeToEdit` 直接键入 → `EditableText` 内单行编辑；编辑中 Cmd/Ctrl+C/V/Z 应交给输入框（需 spike 验证 `ui.Shortcut` 优先级）；**含换行的单元格**：表格里单行显示（换行渲染为 `⏎`），双击时打开 `ui.TextArea` 弹窗多行编辑（保存保留真实换行）；取消不改值 |
| 撤销/重做 | 快照式：`{Header, Rows, colOrder}` 深拷贝栈上限 100；粒度：一次「编辑提交 / 粘贴 / 剪切 / 增删行列 / 重命名 / 清空」各一步；同一格连续编辑只记首尾（合并）；撤销/重做后重算视图并标 dirty |
| 增删行列 | 行：右键行号/工具栏「在上方插入/在下方插入/删除所选行」；列：右键表头/工具栏「向左插入/向右插入/删除列/重命名…/冻结此列」；删列不可删到 0 列（至少保留 1 列）；删除多行/多列 = 1 步撤销；排序激活时插入位置按**显示顺序**取相邻行锚点 |
| 排序 | 仅视图排序：`order *ui.Signal[ui.SortOrder]` + `sorted := ui.NewMemoFunc(...)`；保存仍按原文件顺序；排序时编辑写回原 `rowID`；状态条提示「排序为视图排序，保存不改行序」 |
| 复制/剪切/粘贴 | 选区 = `SelectMany` 行 × `ColumnRange` 列（行号列不计）；`Cmd/Ctrl+C` → TSV 文本（`\t` 分列、`\r\n` 行尾、末行也带换行）写剪贴板并 toast「已复制 RxC」；`Cmd/Ctrl+V` 读剪贴板文本，按 TSV 解析（无 Tab 且含逗号时按 CSV 试解析），锚点=当前光标格（无选区则 A1），自动扩行扩列，一次撤销；`Cmd/Ctrl+X` = 复制 + 清空选中格（置空字符串）；`Delete/Backspace` 清空选中格（先只放右键菜单，键位作为 spike 项） |
| 自动保存 | 每次 dirty 置位后 600 ms 防抖（仿 `state.go:128-160` 的 `saveLayoutSoon`）；`Cmd/Ctrl+S` 立即；切 tab / 关 tab / 切会话 / 窗口关闭前 flush（找现有 quit flush 钩子，如 `docquit_test.go` 所示模式）；写失败保留 dirty 并 toast 错误 |
| 原子写 | 同目录 `.<name>.tmp-<rand>` → `os.Rename` 覆盖（Windows `Rename` 可覆盖？Go `os.Rename` 在 Windows 走 `MoveFileEx(REPLACE_EXISTING)`）；保留原文件权限 0644；写前 flush 到磁盘而非留在内存 |
| 外部冲突 | tab 记 `diskStamp{size, mtime, sha256}`；自动保存/手动保存前重读文件：文件不存在 → 冲突条「文件已删除」；hash 不同 → 冲突条三选一，未决期间暂停自动保存；「重新加载」丢弃未保存改动需二次确认；「另存为」走 Save 对话框写新路径并改 tab 的 path |
| 上限/错误 | >2 MiB 或 >20,000 行：只提示不打开（或只读前 20,000 行并明示，MVP 选拒绝）；解析失败（引号错乱等）：toast + 回落文本编辑器；非 UTF-8（含 NUL 或无效 UTF-8）：toast「可能是 GBK/二进制，请用文本编辑器/转码后打开」 |

---

## §5 落地拆分（建议按提交）

| 提交 | 文件 | 内容 | 估行数（估） |
|---|---|---|---|
| 1 | `internal/dsv/dsv.go`、`dsv_ops.go`、`dsv_test.go`；`internal/archtest/testdata/budget.txt`（新包基线） | 解析/写回/嗅探、行列操作、撤销栈、单测 | 生产 ~480 / 测试 ~340 |
| 2 | `internal/platform/window.go`、`internal/app/panel.go`、`internal/app/tablepanel.go`、`internal/ui/kit/icons.go`、`internal/app/table_test.go` | `TabTable` + `"table"` 名称 + 第 8 tab + 空态 + 只读表渲染（`ui.Table` + `RowHeader/Frozen/Sort/Columns/VirtualColumns`）+ tab 持久化/宽度注释测试 | 生产 ~340 / 测试 ~160 |
| 3 | `internal/app/explorer.go`、`doceditor.go`、`tablemodel.go`、`table_test.go` | `.csv/.tsv` 自动路由到表 tab；打开/新建/多文件 tab 条/关闭 | 生产 ~360 / 测试 ~200 |
| 4 | `internal/app/tableops.go`、`internal/app/tableio.go`、`table_edit_test.go` | 单元格提交、撤销/重做、增删行列、重命名、剪贴板、自动保存、原子写、外部冲突 | 生产 ~520 / 测试 ~360 |
| 5 | 文档/预算/走查 | `budget.txt` 加 `internal/app` 预算注记；`docs/` 入口说明（若做用户文档）；`make verify` + archtest；实机走查记录 | — |

> 预算注记格式（`archtest_test.go:223-273`）：在 `internal/app` 条目上方写 `# internal/app prod A -> B, test C -> D: 表格面板（tablepanel/tablemodel/tableops/tableio）…`，并在 `budget.txt` 给 `internal/dsv` 加一行基线（`TestPackageLineBudget`）。

---

## §6 测试与验收

| 层 | 用例 |
|---|---|
| `internal/dsv` 单测 | CSV/TSV 往返（引号、逗号、字段内换行、CRLF/LF、BOM、参差行、空文件）；分隔符嗅探；增删行列/重命名/移动列的边界（删到 1 列拒绝、越界索引）；撤销/重做 50 步回放与合并语义；序列化与 Excel/WPS 互读（手写夹具） |
| `internal/app` UI 测试（`newTestApp` + `ui.NewTester`，仿 `tasks_test.go:14-58`） | `PanelTabNames` 含 `"table"` 且 `PanelTabIndex("table")==TabTable`；`a.openFile(tmp.csv)` 切 `tabTable` 且表头/单元格文本可见；`.tsv` 同理；`a.openDocPaths([]{"x.csv"})` 走表 tab；「文本编辑器打开」仍进 `tabDoc`；编辑单元格→模型变→文件落盘（`t.TempDir` 读回）；撤销/重做；增行/删列；复制→剪贴板文本=Tsv；粘贴扩行；排序不改保存顺序；外部改写文件→冲突态且不覆盖；`panelTab` 持久化 `WindowConfig{Normalized}` 往返；关闭有未保存改动/冲突的 tab 有确认 |
| 门禁 | `go test ./internal/archtest`（文件 ≤500、budget 注记、依赖方向、图标、docs）；`go test ./internal/app -run 'TestTable'`；`go build ./...`；`gofmt` |
| 手动验收（Windows 实机） | 用 Excel/WPS 打开写回的 CSV 核对含引号/换行单元格；中文文件名/路径；20,000 行滚动流畅度；撤销 50 次；编辑中被外部程序改写→覆盖保存失败提示（Excel 占用）；中英切换；窄窗第 8 tab 可滚动可见 |

---

## §7 风险与决策点

| 风险/未决 | 说明 | 建议 |
|---|---|---|
| 单元格 `Watch` 检测提交 | `EditableText` 只在编辑结束写信号；在虚拟化行 builder 里注册 `ui.Watch` 是否随行回收重复/丢失、首次 apply 语义（prev 零值）需实测 | 先做 spike；备选：单元格信号写入后由 250 ms 定时器比对「模型 vs 信号」标 dirty |
| 快捷键与输入框冲突 | 表 tab 内的 `ui.Shortcut(Cmd, C/V/X/Z/S)` 在 `EditableText` 编辑态是否会先于 `TextInput` 截获 | spike 验证；必要时按「是否 inCell/有焦点输入框」动态不绑定 |
| 排序 + 编辑/插入 | 视图排序不改文件顺序，插入位置用显示邻行锚点；删行按 `rowID` | 已定语义；测试覆盖「排序中编辑/插入/删除后取消排序，文件行序符合预期」 |
| 含换行单元格 | `EditableText` 单行；需 TextArea 弹窗 | v1 就做（否则 20% 真实 CSV 失真）；否则降级为只读该格 |
| Windows 文件占用 | Excel 打开时 `os.Rename` 覆盖失败 | toast + 保持 dirty +「另存为」，不丢数据 |
| GBK/ANSI 编码 CSV | Windows 中文 Excel 常导出 GBK | v1 只支持 UTF-8 并明确 toast；`internal/charset` 可作 P2 转码入口 |
| 远程会话 `workDir` | `c.remote` 会话的工作目录可能在远端，本机表 tab 不可写 | 新建时检测 `c.remote`/路径不在本机 → 提示并回退到默认工作区，或仅允许打开对话框选本地文件 |
| 第 8 tab 与窄窗 | `MinPanelWidth=400` 按 7 tab 计算（`window.go:103-108`） | 同步改注释/计算（8×28+7×2=238 → 总 428），或依赖 `ScrollView` 并补窄窗测试 |
| 大表/内存 | 20,000 行 × 20 列 = 40 万格信号若全建会重 | 懒建 cellSignals；上限 20,000 行 / 2 MiB；必要时降 10,000 行 |
| 预算与门禁 | `internal/app` 预算必涨；新包要基线；文档要登记 | 同提交写注记；`make verify` + `go test ./internal/archtest` |
| 与 agent 写同文件 | agent 可随时 `write_file` 改写已打开的 CSV | 外部冲突检测 + 冲突条；不做自动合并 |

---

## §8 未验证项

1. 未实现、未运行、未做原型：本方案所有行为（`EditableText`+`Watch` 提交、`TypeToEdit`、`CellSelect`、`Shortcut` 优先级、`TextArea` 弹窗、原子写）未经实跑；`ui.Table` 的 Tab 键单元格间移动/Delete 键行为以实际运行确认（文档未承诺 Tab 移动）。
2. 未核对 MyGo 本地新仓（`D:\github\go\mygo` `v1.0.0-beta.15-28-gd4eda7e94`）与 yy 锁定 beta.13 的 API 差异；本方案只保证 beta.13 已读到的 API。
3. 未实测 20,000 行 / 2 MiB 的滚动、内存、自动保存耗时；行数/成本为估算。
4. 未实测 Excel/WPS 往返（引号、换行、BOM、CRLF）；GBK 文件只提出提示策略。
5. 未核对 `c.remote` 会话下 `workDir` 是否可能为远端路径（仅按 `chatworkspace.go:52-66` 推断）。
6. 未核对窗口关闭时现有 flush 钩子（仅知 `docquit_test.go` 存在文档退出测试模式）；需在实现时接入同一处。
7. 未确认 `mygo` 剪贴板读文本的确切 API 形态（只看到 `Clipboard().Data(transfer.PNG).Read(transfer.PNG)` 用法，文本格式常量待查）。

---

## §9 下一步（回数字即可）

1. 先做 1 个 spike（临时 demo，不进仓库）：在 yy 锁定 mygo 版本上验证 `ui.Table + EditableText + Watch` 提交、快捷键优先级、`TextArea` 弹窗、剪贴板 TSV、20,000 行滚动。
2. 按 §5 提交 1 落 `internal/dsv`（解析/写回/ops/撤销 + 单测 + budget 基线）。
3. 落提交 2–3：第 8 tab「表格」+ 只读渲染 + `.csv/.tsv` 自动路由 + 多文件 tab 条（先只读）。
4. 落提交 4：完整编辑（提交/撤销/增删行列/剪贴板/自动保存/冲突条）。
5. 补测试、预算注记、实机验收并更新 handover（若用户要，再补用户文档页）。
