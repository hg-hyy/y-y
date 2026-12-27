# Wails 表格组件取证：有没有 CSV / Excel 表格组件

- 日期：2026-12-26
- 调研对象：`D:\github\wails`（origin `https://github.com/wailsapp/wails`，本地 HEAD `00d01f592`，2026-12-24；最新标签 `v3.2.0` 2026-12-23、`v2.17.4`）
- yy 基线：`HEAD a0d9087`（仅调研与文档登记，未改 yy 生产代码）
- 证据等级：**实测**（本机命令/测试输出）、**代码审读**（file:line）、**文档**（仓库内 README/docs 声明）、**推算**
- 前篇：`docs/_archive/not-doing/2026-12-24-wails-research.md`（同 HEAD 的 Wails 总览，仅泛提 `data-grid`；本文只回答「表格组件：CSV / Excel」）

## §0 结论（先看表）

| # | 问题 | 结论 | 证据等级 / 依据 |
|---|---|---|---|
| 1 | Wails 有没有表格组件 | **有，但只在 v3 的 FluidUI（实验性原生 GPU 工具包）里**：`pkg/fluidui` 提供 `DataGrid`、`DataTable`、`Table`、`TableOf[T]` 4 个数据表格组件，外加 `Renderer.Table` 绘制 API 与 Markdown 只读表格 | 代码审读：`v3/pkg/fluidui/datagrid.go:185`、`data_table.go:88,781`、`table_of.go:50`；文档：`docs/mpress/content/experimental/fluidui/reference/components/data-grid.md:2` |
| 2 | 有没有 **CSV** 表格组件（读写/导入/导出） | **没有**。表格行输入只接受字符串结构（`[]string` / `map[string]string` / `[][]string`）；全仓 `encoding/csv` 只出现在 2 个内部测试工具（性能报告、窗口探针），不是组件或公共 API | 实测（git grep）：`v3/tests/stream-performance/report.go:4,109-115`、`v3/internal/fluidui/wailsui/cmd/resizecheck/probe.go:8,167` |
| 3 | 有没有 **Excel（xlsx/xls）** 组件 | **没有**。`go.mod`/`go.sum` 无 excelize / tealeg / xuri 等依赖；无 zip+xml/OLE 解析代码；`xlsx` 仅作为 Linux MIME 类型、拖放示例的扩展名清单、Lucide 图标名出现 | 实测（git grep + go.mod/go.sum）：`v3/pkg/application/application_linux_gtk4_shared.go:32`、`v3/examples/drag-n-drop/assets/index.html:313`、`v3/pkg/fluidui/lucide/catalog_generated.go:689` |
| 4 | 什么时候进的仓库 / 是否稳定 | FluidUI 于 **2026-12-15** 以「opt-in experiments」合入（`2d03b45a7`）；只随 `v3.2.0`（2026-12-23）发布；API 注释明写 `Experimental: part of FluidUI (WAILS_EXP_FLUIDUI); it may change.` | 实测（git log/tag）+ 代码审读：`v3/internal/features/fluidui.go:6-15`、`v3/pkg/application/fluid_window.go:15` |
| 5 | 能不能给 WebView 前端用 | **不能**。FluidUI 窗口是 Go 原生 GPU 自绘（`app.Window.NewFluidUIWindow`，不建 WebView），表格是 Go 控件而非 HTML/JS 库；传统 Wails（v2 / v3 WebView）路径不附带任何表格前端组件或模板库 | 代码审读：`v3/pkg/application/fluid_window.go:194-208`、`v3/pkg/fluidui/window/doc.go`；实测：见 §2 的 v2/v3 模板检索 |
| 6 | yy 要不要借 | **CSV/Excel 格式层无物可借**（yy 自建 `internal/dsv` + `internal/xlsx` 路线，见 `docs/2026-12-26-table-preview-borrow-plan.md`）；可借的只是 DataGrid 的交互语义：`SortKeys`（显示值与排序键分离）、`Editor`+`Validate` 单元格校验、`ColumnLayout` 列宽/顺序持久化、稳定行 ID 跨分页/过滤保持选中 | 代码审读；**推算**（未改 yy） |

一句话：**Wails 有通用表格控件（仅 FluidUI），没有任何 CSV 或 Excel 表格组件；CSV/Excel 解析与导出需要应用自己做。**

## §1 表格组件清单（v3 `pkg/fluidui`）

| 组件 | 入口（file:line） | 数据模型 | 关键能力 | 边界 / 备注 |
|---|---|---|---|---|
| **DataGrid** | `NewDataGrid` / `UI.AddDataGrid`（`datagrid.go:178-187`） | `Columns []DataGridColumn`；`Rows []DataGridRow{ID, Cells []string, SortKeys, Link}`（`datagrid.go:20-64`） | 表头排序（数字按数值、其余忽略大小写 `compareCells` `:543-556`；`SortKeys` 覆盖排序键 `:535-540`）；全局子串过滤 `:515-525`；分页（默认 25 行，可选 10/25/50/100 `:78-81,198-200`）；列宽拖动/重排/持久化（`OnColumnsChange`、`ColumnLayout`/`SetColumnLayout` `:303-372`）；单元格内联编辑（Enter/F2/双击 `:38-40`；`DataGridTextEditor`/`DataGridNumberEditor` `datagrid_edit.go:12,19`；`Validate` `:41-44`；`OnCellCommit` `:96-99`）；单选/激活/hover/RTL/无障碍；状态快照 `CaptureComponentState`/`RestoreComponentState`（`datagrid_state.go:12,20`） | 只画可见行（`VirtualList`，`:111-117`）；官方文档称可承载数千行（`data-grid.md:2`，未压测） |
| **DataTable** | `NewDataTable` / `UI.AddDataTable`（`data_table.go:82-90`） | `Columns []DataTableColumn{ID, Label, Width, Right, Sortable, Filterable, Compare}`；`Rows []DataTableRow{ID, Cells map[string]string}`（`:15-25`） | 稳定行 ID；排序（`Compare` 自定义数值排序）；全局+逐列过滤（`SetColumnFilter :600`）；分页（PageSize 默认 10，范围 1..1000 `:48`）；列可见性（`SetColumnVisible :673`）；多选（`SetRowSelected :692`、`SelectPage :718`）；`SetRows :737`；`OnChange(DataTableState)` 快照 | 保留式原生控件树，翻页复用 slot；官方文档：适合几百行，更多用 DataGrid（`data-table.md:2`） |
| **Table**（plain） | `NewTable` / `UI.AddTable`（`data_table.go:762-801`） | `Columns []TableColumn`；`Rows [][]string`（`:765-770`） | 纯文本表格；`SetRows :818`；列最小宽超出视口时横向滚动（`:762-764`） | 上限 **1000 行**（`:826-827` 超限报错并提示用 DataTable）；内部包装 `DataTable` |
| **TableOf[T]** | `TableOf[T](rows Ref[[]T])`（`table_of.go:50`） | `Ref[[]T]`（Go 结构体切片的响应式集合） | 反射导出简单类型字段（string/数字/bool/time/fmt.Stringer）或带 `ui` tag 的字段；`ui:"-"` 隐藏、`ui:"标题"` 改名（`:30-49,94-109`）；点表头排序（`:142-170`）；`List` 行池虚拟化（`:44-45,66`） | 行高统一（`what-to-expect.md:12-13`）；纯展示，无单元格编辑/列宽拖拽 |
| **Renderer.Table** | `Renderer.Table(b, columns, rows)` | 立即模式绘制 `[]TableColumn` + `[][]string` | 底层绘制 API（`pkg/fluidui/testdata/api.txt`） | 无交互控件 |
| **MarkdownView 表格** | `markdown.go:27,301-352` | GFM Markdown 管道表 | 只读表格，方向键在单元格间移动（`:309`） | 只读，无编辑/导出 |

名称带 Grid 但不是数据表格的两个：`VirtualGrid`（卡片网格虚拟化，`internal/fluidui/docs/components.md:91`）、`PixelGrid`（像素画网格）。文件查看器只有 PDF（`pdf_viewer.go`）、Markdown、文本/diff/终端——**没有 CSV/Excel/Office 查看器**，这是仓库内格式支持面的直接对照。

## §2 CSV / Excel 取证（全仓检索，实测）

| 检索 | 命中 | 判定 |
|---|---|---|
| `xlsx\|excel\|excelize\|spreadsheet`（v2+v3） | MIME `.xlsx`（`v3/pkg/application/application_linux_gtk4_shared.go:32`）；拖放 demo 把 `.xls/.xlsx/.csv` 列为「文档」扩展名（`v3/examples/drag-n-drop/assets/index.html:313`、`v3/test/dnd-npm-runtime/frontend/main.js:21`）；Lucide 图标 `FileSpreadsheet`（`catalog_generated.go:689`、`testdata/api.txt:6809`）；其余是 HTML 内嵌 base64 图的偶合串 | 无解析/写入实现 |
| `encoding/csv` | 仅 `v3/tests/stream-performance/report.go:4,109-115`（性能报告写 CSV）与 `v3/internal/fluidui/wailsui/cmd/resizecheck/probe.go:8,167`（窗口尺寸探针读 CSV） | 内部测试工具，非组件 |
| `.csv` 文本 | `resizecheck/main.go:100,105` 探针参数；demo 任务文案 `v3/internal/templates/demo-tasks/views/assets/sample-tasks.json:5`「Add an export to CSV」；`docs/mpress/content/features/dialogs/file.md:124` 等处 `SetFilename("export.csv")` 仅演示原生保存对话框（解析归应用）；社区 showcase `xensql.md:18` 是第三方应用功能 | 无组件 |
| 依赖 | `v3/go.mod`、`v2/go.mod` 无 Excel/CSV 库；`v3/go.sum` 的 `excel` 子串是哈希偶合（`shellescape …XlsXyho=`） | 无第三方依赖 |
| 仓库内文件 | `git ls-files '*.csv' '*.tsv' '*.xlsx' '*.xls'` → **0 个**（HEAD） | 无样例/资源 |
| v2 | `v2/pkg`、`v2/internal` 的 Go 文件对 `csv\|excel\|xlsx\|spreadsheet` **0 命中**；模板目录无 `<table`、无表格 JS 库（仅有 runtime `package.json` 与脚手架） | v2 无表格组件 |
| v3 模板 | `v3/internal/templates` 前端模板无 `<table`、无 JS 表格库；`fluid-components/AGENTS.md:121,168,306` 只教 `fluidui.NewDataTable` / `TableOf` | 模板也没有 CSV/Excel |
| 组件输入类型 | `DataGridRow.Cells []string`（`datagrid.go:56-58`）；`DataTableRow.Cells map[string]string`（`data_table.go:22-25`）；`TableOptions.Rows [][]string`（`:765-770`） | 吃 CSV/Excel 需应用先解析成这些字符串结构 |

## §3 架构边界（为什么没有 CSV/Excel 组件）

- v3 两条 UI 路径：① 传统 Wails = Go 后端 + 系统 WebView 前端，UI 组件由用户选的前端框架决定，Wails 仓库不提供前端表格库；② FluidUI = Go 写元素树 + GPU 自绘、无 WebView（`v3/pkg/application/fluid_window.go:9-31`、`v3/internal/fluidui/README.md`、`v3/pkg/fluidui/window/doc.go`）。
- FluidUI 状态：`v3/internal/features/fluidui.go:6-15` 默认关闭（`WAILS_EXP_FLUIDUI`，按模板名选用或 FluidUI 项目自动置 1，`=0/false` 强制关）；`NewFluidUIWindow` 注释标 `Experimental`（`fluid_window.go:15,30,207`）；官方 `what-to-expect.md:8`：「FluidUI is an experiment, and its file formats may change」；组件目录映射 64 个 shadcn 家族（`internal/fluidui/docs/components.md:244-316`）；公开文档在 `v3.wails.io/experimental/fluidui/`（`v3/examples/fluidui-starter/README.md:5`）。
- 文件能力只有 PDF 查看器（`v3/pkg/fluidui/pdf_viewer.go`）、Markdown 渲染、文本/diff/终端查看器；CSV/Excel/Office 一律没有。

## §4 本机实测（2026-12-26，Windows 10，Go 1.27.5）

| 项目 | 命令 / 结果 |
|---|---|
| 仓库基线 | `HEAD 00d01f592`（2026-12-24）；FluidUI 合入提交 `2d03b45a7`（2026-12-15）；含该提交的标签只有 `v3.2.0`（2026-12-23）；HEAD 领先 `v3.2.0` 10 个提交、落后 1 个 |
| 规模实测 | `v3/pkg/fluidui` 递归 948 个 `.go`，其中生产 442 个 / 非空 120,227 行；`datagrid.go` 1,060 行、`data_table.go` 834 行、`table_of.go` 290 行（`Get-Content` 计数） |
| 表格单测 | `GOFLAGS=-mod=readonly go test -count=1 -run 'TestDataGridPagesSortsAndFilters\|TestDataGridColumnResizeEnforcesBoundsAndReports\|TestDataTableRealControlsSortFilterAndPage\|TestTableColumnsComeFromTheStruct\|TestATableShowsAndFormatsItsRows\|TestATableSorts' ./pkg/fluidui` → `ok github.com/wailsapp/wails/v3/pkg/fluidui 1.523s`（6 个用例覆盖 DataGrid/DataTable/TableOf；无需 GPU 窗口） |
| 检索实测 | 上述 `git grep`、`go.mod/go.sum`、`git ls-files` 全部执行；检索覆盖 v2/v3 源码、模板、fluidui 内部工具 |
| 副作用 | wails 工作树 `git status --short` 洁净（未改其文件，只用 `-mod=readonly` 读测） |

## §5 与 yy 对照（可借 / 不借）

| 维度 | Wails v3 FluidUI | yy（现状/方案） | 结论 |
|---|---|---|---|
| CSV/TSV 表格 | 无任何组件，只有通用字符串行模型 | 自建 `internal/dsv` + MyGo `ui.Table` 可编辑表格（`docs/2026-12-26-table-preview-borrow-plan.md` 记载已落地） | 格式层 yy 已自给，wails 无物可借 |
| Excel/xlsx | 无，依赖表里也没有 | `internal/xlsx` 只读预览方案（同文档） | 不借；wails 也没有可抄的实现 |
| 表格交互 | DataGrid：`SortKeys`、`Editor`+`Validate`、`ColumnLayout` 持久化、`OnCellCommit`、稳定行 ID、RTL/无障碍 | yy 表格面板按 plan 已有单元格编辑、撤销/重做、块粘贴 TSV、排序、列宽/冻结列 | 只作补强参考（单元格校验、列布局持久化、无障碍角色可对照 `datagrid.go:20-100`），**推算**收益小 |
| 架构 | FluidUI 原生 GPU、实验性、Go 1.26+、`pkg/fluidui` 生产 442 个文件 | yy 已深度使用 MyGo | 不迁移、不引入 |

## §6 未验证项

1. 未打开任何 FluidUI 真实窗口目视/手测 DataGrid 交互与输入法（只跑 headless 单测）。
2. 未压测 DataGrid「数千行」/ DataTable「几百行」的实际性能与内存（结论来自官方文档与代码审读）。
3. 未检索 GitHub 上 Wails 第三方社区插件/模板是否另有 Excel/CSV 表格组件（范围仅限本仓库）。
4. 未验证 `TableOf` 大切片性能与行池细节；未验证 FluidUI 在 Windows 真机 GPU 的渲染稳定性。
5. 未逐一审读 v3 全部文件；CSV/Excel「无」的结论来自全仓 `git grep`、`go.mod/go.sum`、模板与 `git ls-files` 检索。

## §7 下一步（回数字继续）

1. 出一页「Wails DataGrid × yy 表格面板」交互差距表（仅对照 `SortKeys`/`Validate`/`ColumnLayout`/a11y，不改码）。
2. 若要给 yy 的 WebView/预览侧补表格选型：调研前端表格库 + Excel 解析后端（不含 Wails/FluidUI 迁移）。
3. 做一次 ~50 行 spike：`fluid-starter` + `encoding/csv` 读 CSV → `fluidui.DataGrid`，实测万行性能与真实窗口。
4. 持续跟踪 FluidUI 去实验化（v3.3+）与是否新增 spreadsheet/CSV/Excel 组件。
5. 不需要做：为 CSV/Excel 能力引入 Wails/FluidUI（不同 UI 栈，收益低）——登记为不做即可。
