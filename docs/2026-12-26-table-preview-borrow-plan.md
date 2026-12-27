# yy 可借方案：CSV/TSV 表格预览 + xlsx 只读表格预览（借鉴 alma ExcelPreview）

- **日期**：2026-12-26 · **状态**：`done`（xlsx 只读预览与 `internal/xlsx` 包已实现，见 `2026-12-24-handover-log.md` §185；CSV 分隔符嗅探差量未做）
- **yy 基线**：`bb5a07a`（工作树含并行会话未提交改动，本方案未触碰）；前置已落地：`24f399d feat: add local CSV and TSV table panel`
- **alma 来源**：`D:\github\alma`（yetone/alma，MIT）HEAD `ffd0e5582` = `0.4.3041`（2026-12-25 08:28 +0800）
- **证据等级**：yy / alma 源码为**代码审读**（file:line）；两仓单测为**本机实测**（命令与输出见 §1）；**本方案未实现、未运行**，xlsx 全链路未实测（§8）
- **与既有方案的关系**：独立于 [`2026-12-25-table-panel-plan.md`](2026-12-25-table-panel-plan.md)（右栏 CSV/TSV **可编辑**表格面板，已实现）。CSV/TSV 编辑不再重复设计，本方案只做差量：**① xlsx 只读表格预览（yy 目前全仓无任何 xlsx 解析）② CSV/TSV 预览相对 alma 的 2 个缺口**

---

## §0 结论先行

| 结论 | 依据 |
|---|---|
| **借什么** | alma 的只读电子表格：自研 xlsx 解析（zip + xml，无第三方库）+ 只读网格（多 Sheet 页签、行号列、首行表头底纹、单元格可选中复制、列宽可拖但不写回）；CSV/TSV 的 `, ; Tab \|` 分隔符嗅探与 20000 行上限 |
| **yy 已有什么** | CSV/TSV **可编辑**表格 tab（`internal/dsv` + `internal/app/table*.go`，提交 `24f399d`）：已覆盖并强于 alma（可编辑、自动保存、外部冲突条、撤销重做、TSV 剪贴板）；本机实测 `internal/dsv` 与 `TestTable*` 全绿（§1） |
| **yy 缺什么** | ① `.xlsx` 打不开：`openFile` 读字节后交 `showFile`，按文本/图片处理，含 NUL 字节直接 toast「does not look like text」（`explorer.go:232-245`）；全仓 grep 无 xlsx 解析 ② CSV 嗅探缺 `\|`（`dsv.go:145-188` 只认 `, \t ;`，且只看首行） ③ 没有「只读」表格态（yy CSV 直接可编辑，不需要降级） |
| **推荐落点** | 新建纯 stdlib 包 `internal/xlsx`（`archive/zip` + `encoding/xml`）→ `Book/Sheet`；复用现有「表格」tab 加**只读模式**（`tableTab.readOnly` + `book` + `sheet`），不新开 tab、不加依赖、不改 `internal/dsv` 核心 |
| **形态** | Files 点击 `.xlsx`（或编辑器打开对话框）→ 右栏「表格」tab 出现只读页签：多 Sheet 页签条 + 只读网格 + 状态条「只读」；工具栏仅保留 Copy/复制单元格；CSV/TSV 路径零变化 |
| **安全上限（比 alma 严）** | 不照搬 alma 的 200000×2000：其 dense 分配上限可达 4 亿格（约 6.4 GB）可被一个合法小文件触发 OOM。yy：文件 ≤32 MiB、单 entry 解压 ≤64 MiB、单 sheet ≤200000 行 × 1024 列且 ≤2,000,000 格、≤64 sheet、总格数 ≤5,000,000；超限**拒绝打开并 toast**（提示用系统程序打开） |
| **首版不做** | 公式重算、样式、合并单元格、日期/数字格式（alma 同样不做，只显示原始存储值）、xlsx 写回、`.xls`（BIFF8，P2 可移植 `az_xls.go`）、alma 的 MyGo 几何/测量代码（yy 用 `ui.Table` 自带列宽/排序/虚拟化） |
| **成本（估）** | 生产 ~550–650 行（`internal/xlsx` ~330 + `internal/app` ~230），测试 ~400–480 行；1–1.5 人日 |

---

## §1 本机实测记录

| 仓 | 命令 | 结果 |
|---|---|---|
| alma (`ffd0e5582`) | `go test ./internal/app -run "TestUx23CsvParse\|TestUx23CsvView\|TestUx24XlCols\|TestAzParseXls" -count=1 -v` | 4 PASS，3.618 s（CSV 分隔符解析/表格渲染、列宽拖动状态、`.xls` BIFF8 解析含 800 行长表） |
| alma | `go test -tags e2e ./internal/app -run TestE2EApFiles -count=1` | **未跑成**：编译 e2e 测试集时 Go 编译器崩溃（疑似内存不足）；xlsx 渲染 e2e 未在本机验证 |
| yy (`bb5a07a`) | `go test ./internal/dsv -count=1` | `ok yy/internal/dsv 0.692s` |
| yy | `go test ./internal/app -run TestTable -count=1` | `ok yy/internal/app 2.579s`（11 个 `TestTable*`） |
| yy | 全仓 grep `xlsx` / `excel` | `internal/` 无 xlsx 解析；仅 `tableio.go:111` 的保存失败 toast 文案提到 Excel 占用 |

---

## §2 现状对照（yy vs alma）

| 能力 | alma（源码证据） | yy（源码证据） | 差量 |
|---|---|---|---|
| 文件点击路由 | `artPreviewKind`：`xlsx/xls` → `artKindExcel`（`artifacts_files_types.go:147-148`）；`ap_preview.go:164-178` 读字节交 `azParseSheetFile` | `openFile`（`explorer.go:198-212`）只把 `.csv/.tsv` 路由到表格 tab（`isTableFilePath` → `openTableBytes`），其余 `showFile`（`explorer.go:232-245`）；`openDocPaths`（`doceditor.go:340-363`）同样只认 csv/tsv | **xlsx 无入口**；两处都要加 xlsx 路由 |
| 表格载体 | MyGo 原生 `apXlsxView`（`ap_preview_office.go:358-464`） | 右栏第 8 个 tab「表格」（`panel.go:17-27,34-60`；`platform/window.go:86-94,145`；`tablepanel.go:18-69`） | 复用 yy 现有 tab |
| CSV/TSV 表格 | `ux23_csv.go:110-121` 表格预览；`artifacts_files_preview.go:87-104` 在文档预览内切表格 | `tablemodel.go:157-188` 解析建 tab；`tablepanel.go:235-262` `ui.Table` 渲染（`EditableText` 可编辑）；`tableops.go:28` 提交、`tableio.go:83` 保存 | yy 已有且更强（可编辑/撤销/冲突条） |
| CSV 分隔符嗅探 | `ux23_csv.go:36-67`：取前 12 行，对 `, ; \t \|` 统计“拆出字段数一致的行数”取最高（`ux23Fields` 引号感知，`:70-81`） | `dsv.go:145-188`：只看**首行**、只统计 `, \t ;` 出现次数（引号感知） | 缺 `\|`；首行计数对引号内/多行字段的鲁棒性弱于 alma |
| 行/字节上限 | CSV 20000 行（`ux23_csv.go:20`）；xlsx 截到 200000 行 × 2000 列（`ap_preview_office.go:305-307`）；预览读取 256 MiB（`ap_preview.go:173`） | CSV/TSV：2 MiB 且 20000 行（`dsv.go:19-21`；`tablemodel.go:145-148`） | xlsx 需另定上限（§4.4） |
| 只读保证 | xlsx 单元格为 `ui.Text(...).Selectable()`（`ap_preview_office.go:447-449`）；列宽拖动「the file is never written」（`ux24_xlcols.go:12-15`） | CSV 全可编辑；无只读态代码 | 新增 readOnly 态 |
| 列宽/排序/选区 | 列宽拖动不持久（`ux24_xlcols.go:12-22`）；自动表格布局 `az_xlsx.go`/`fa3_xlsx.go` | `ui.Table` + `Columns(t.layout)`/`Sort`/`SelectMany`/`CellSelect`（`tablepanel.go:276`） | 用 yy 现有机制，不移植 alma 几何代码 |
| 日期/公式/合并 | 不处理：只读 `<v>`/`<is>` 缓存值，无 numFmt、无 mergeCell、不重算（`ap_preview_office.go:183-293`） | 无 | 保持一致并在状态条标注「只读 · 原值」 |
| 手机端 | Android/iOS 把 xls/xlsx 归为文档类（`ArtifactModels.kt:280`、`ArtifactModels.swift:220`），非表格预览 | 不在本方案范围 | — |

---

## §3 alma 可移植实现拆解（源码证据）

### 3.1 xlsx 读取（`desktop-native/internal/app/ap_preview_office.go`）
- `apParseXlsx`（`:113-181`）：`zip.NewReader` → `xl/workbook.xml` 的 `<sheets><sheet name r:id>` + `xl/_rels/workbook.xml.rels` 解析 target（绝对 `/xl/…` 去前缀，相对 `path.Join("xl", t)`，`r:id` 缺失回落 `xl/worksheets/sheetN.xml`）。
- 共享字符串（`:141-153`）：每个 `<si>` 取所有 `<t>` 文本（`apXMLText :64-92`，跳过 `<rPh>` 注音）。
- `apParseSheet`（`:183-293`）：`<dimension ref>` 取范围；`<row r>`/`<c r t>` 定位；`<v>` 或 `<is>`（inlineStr）；类型 `s`（共享字符串下标）/`inlineStr`/`b`（1→true）/`str`/`e` 原样/默认 `ParseFloat` + `FormatFloat('f', -1, 64)`；`<f>` 等其余元素 `Skip`（公式只拿缓存值）。
- 范围修正与截断（`:295-319`）：`dimension` 比实际单元格小则按实际扩大；`nr > 200000 || nc > 2000` 截断。

### 3.2 xlsx 只读视图（`ap_preview_office.go:358-464`）
- 多 Sheet 页签条（`:372-395`，仅 `len(sheets)>1`）；`ScrollBoth` 横纵滚动（`:410`）；只构建可见行列窗口（`:425-434`）；行号列（`:442-444`）；单元格文本 `ui.Text(...).Selectable()`（`:447-455`，首行 `FontWeight(500)` + 表头底纹）；列宽拖柄 `ux24ColHandles`（`:458-459`）。
- 大表测量：`fa3_xlsx.go:16-17` 每帧最多测 4000 行，`:100-102` 列宽最多看前 20000 行。

### 3.3 老式 `.xls`（`az_xls.go:1-26`，可作 P2）
- 按魔数（OLE2 `D0 CF 11 E0 A1 B1 1A E1`）分派 `azParseXls`：自研 CFB 解析 + BIFF8（共享字符串 SST、LABELSST、NUMBER、RK/MULRK、BOOLERR、FORMULA 缓存结果），产出与 xlsx 相同的 `apXlsx` 模型（484 行）。

### 3.4 CSV/TSV 预览（`ux23_csv.go`、`artifacts_files_preview.go`）
- 规格（`ux23_csv.go:14-20`）：CSV/TSV 以「Preview | Code」切换呈现，Preview 是表格、Code 是原文（可编辑）；分隔符是「找出来的」不是假设的；表读满 20000 行即止（「the table is a preview, not the file」）。
- 切换点：`artifacts_files_preview.go:87-104`（`artIsDelimited && !mdCode` → `ux23CsvView`）。

### 3.5 不要照抄的 alma 实现缺陷（yy 须改正）
| 缺陷 | 位置 | 后果 |
|---|---|---|
| 截断后仍做 dense 分配 | `ap_preview_office.go:304-319`：先 clamp `nr/nc` 再 `make([][]string, nr)` + `make([]string, nr*nc)` | 200000×2000 = 4 亿格（`[]string` 16 B/格 ≈ 6.4 GB）可被一个几十 KB 的 xlsx 触发 OOM |
| 单 entry 256 MiB、sharedStrings 无上限 | `ap_preview_office.go:49-62`、`:141-153` | zip 炸弹 / 超大 SST 可拖垮进程 |
| 无总解压量/压缩比校验 | 逐个读 sheet XML | 同上 |

---

## §4 yy 目标设计

### 4.1 分层与归属

```
internal/xlsx（新，stdlib only：archive/zip、encoding/xml、strconv、strings）
  type Sheet struct { Name string; Rows [][]string }   // 原始值，首行即表格首行（alma 同语义，不做表头推断）
  type Book  struct { Sheets []Sheet }
  func IsSheetFile(name string) bool                   // .xlsx（v1；.xls 留给 P2）
  func Open(data []byte) (*Book, error)                // ErrNotXLSX / ErrTooLarge（带人类可读原因）

internal/app（沿用现有表格 tab，不新开 tab）
  tablesheet.go（新 ≤500 行）  xlsx → *dsv.Document 视图适配（首行 Header、其余 Rows 依次分配 rowID）；
                               openXlsxPath / openXlsxBytes / switchSheet；只读守卫辅助
  tablemodel.go              tableTab 增字段：readOnly bool、book *xlsx.Book、sheet int；closeTab 只读不弹 dirty
  tablepanel.go              buildTableGrid 只读分支（cell 用 ui.Text，不加 EditableText/Watch，不挂 TypeToEdit/OnActivate；
                             HeaderMenu/CellMenu 只留 Copy cell）；工具栏/右键只读态；多 Sheet 页签条；状态条「只读」
  explorer.go                openFile 开头（os.ReadFile 之前）：xlsx.IsSheetFile(path) → a.openXlsxPath(path)
  doceditor.go               openDocPaths 同样分派（或统一收口为 a.routeOpenedFile(path) 供两处调用）
```

- **不改 `internal/dsv` 核心**：`dsv.Document` 的 `Header/Rows/RowID` 全是导出字段，只读适配在 app 层拼装即可；CSV/TSV 全部路径零改动（`TestTable*` 回归即可）。
- **不引入第三方库**：只读 xlsx 用 `archive/zip`+`encoding/xml` 足够（alma 同样自研，未用 SheetJS）；`internal/xlsx` 为纯 stdlib 叶子包，符合依赖方向门禁。
- **不新开 tab**：8 个右栏 tab 不变（`platform/window.go:145` `PanelTabNames` 不动），xlsx 只是「表格」tab 的一种只读页签。

### 4.2 解析语义（与 alma 对齐，逐项可测）

| 项 | 规则 | 相对 alma |
|---|---|---|
| Sheet 顺序/名称 | `xl/workbook.xml` `<sheets>` 顺序 + rels 解析（绝对/相对路径，缺失回落 `sheetN.xml`） | 同 |
| 共享字符串 | `<si>` 下所有 `<t>` 拼接，跳过 `<rPh>` | 同 |
| 单元格 | `r` 属性定位；无 `r` 按行列递推；`<v>`/`<is>`；类型 `s`/`inlineStr`/`b`/`str`/`e`/数字 `ParseFloat`+`FormatFloat('f',-1,64)` | 同 |
| 维度 | 读 `<dimension>`；与实际单元格不符时取并集 | 同 |
| 公式 | 只显示 `<v>` 缓存值，不重算；无缓存值则空串 | 同 |
| 日期/时间 | 原始序列号（不读 styles.xml / numFmt） | 同（在 UI 状态条标「原值」） |
| 合并单元格 | 不合并，左上格有值其余为空 | 同 |
| 上限 | 见 §4.4；流式解析时边读边计数，**超限立即中止**，不做 alma 式先分配再截断 | **改进** |
| 错误 | 非 zip / 缺 workbook → `ErrNotXLSX`；超限 → `ErrTooLarge`；UI toast 并提示可在资源管理器中打开 | 改进 |

### 4.3 路由与交互

| 项 | 规格 |
|---|---|
| 入口 | ① Files 列表点 `.xlsx`（`explorer.go:63,89` → `openFile`）② 编辑器「打开文件」（`doceditor.go:316-336` 过滤器新增 `"xlsx"` 项 → `openDocPaths`）③ 聊天/通知/产物里的文件链接走 `openFile`（`chatdetail.go:346`、`notify.go:107`、`openartifact.go:133`）——统一在 `openFile` 与 `openDocPaths` 两处分派 |
| 已有同路径 tab | `tableHub.samePathIndex` 复用（`tablemodel.go:112-121`）：再次打开只聚焦 |
| 多 Sheet | `len(book.Sheets) > 1` 时表格上方一行页签（按钮复刻表格文件 tab 条样式 `tablepanel.go:26-40`）；切 Sheet：`t.sheet=i`、重建 `doc`、`syncSlots` 清空、`rev++` |
| 只读工具栏 | 不渲染 新建/打开/保存/另存为/撤销/重做/文本编辑器/Cut/Paste/Clear/+Row/-Row/+Col/-Col/Rename col/Edit cell；仅保留 **Copy**（复制选区 TSV）与状态条；不改 `tableToolbarRow1/2`（`tablepanel.go:71-171`）的 CSV 分支，按 `t.readOnly` 分流 |
| 状态条 | `report.xlsx · Sheet 2/3 "Sales" · 12 列 × 340 行 · 只读（原值）`；超限/解析失败时 toast（tr(en, zh) 双写） |
| 右键菜单 | 只读：`HeaderMenu`/`CellMenu` 只给「Copy cell」；不挂编辑项 |
| 关闭 | `closeTab`（`tablemodel.go:253-295`）只读页签不进入 dirty/discard 分支；不计入 `hasUnsaved`/`flushAll`（`tableio.go:213-224`） |
| 外部变更 | v1 不监听；页签关闭重开即重读（P2 再加「Reload」按钮） |
| 编辑守卫 | 表驱动：`commitCellSignal`（`tableops.go:28`）、`undoTable:44`、`redoTable:54`、`insertRow:114`、`deleteRows:131`、`insertCol:147`、`deleteCol:156`、`startRenameCol:166`、`startEditCell:176`、`clearSelectedCells:284`、`cutSelection:302`、`pasteClipboard:310`、`saveNow/saveTable`（`tableio.go:81-83`）首行 `if t.readOnly { return }`；`buildTableGrid` 只读分支见 §4.1 |

### 4.4 上限与安全（v1 默认值，可在 `internal/xlsx` 常量里调）

| 限制 | 值 | 理由 |
|---|---|---|
| 文件字节 | 32 MiB | `openFile` 整文件读入内存；比 alma 256 MiB 保守 |
| 单 zip entry 解压 | 64 MiB | 防 zip 炸弹（`io.LimitReader` + 超限报错） |
| 单 Sheet | 200,000 行、1,024 列、**2,000,000 格** | 行列分别上限之外**加总格数预算**，避免 alma 的 4 亿格 dense 分配 |
| Sheet 数 | 64 | — |
| 全书总格数 | 5,000,000 | 约 80 MB 级字符串表头预算，12 GB 机器可控 |
| XML 实体 | Go `encoding/xml` 不展开外部实体；不落盘、不执行任何内容 | 安全 |

### 4.5 只读网格渲染（复用 `ui.Table`，不移植 alma 几何代码）
- `buildTableGrid`（`tablepanel.go:235-262`）只读分支：数据格直接 `ui.Text(cell)`（与行号列 `:255` 同一写法），**不创建** `cellSlot`/`EditableText`/`Watch`；不挂 `TypeToEdit()`/`OnActivate(EditChosen)`（`:276-278`），保留 `SelectMany/CellSelect/Sort/Columns`（`:276`）做浏览/复制/排序。
- 列宽拖拽/列序/排序状态复用 `ui.TableColumn`（`:236-248`）与 `t.layout`；无需任何自动列宽测量码（alma 的 `az_xlsx.go`/`fa3_xlsx.go`/`ux24_xlcols.go` 全部不借）。

### 4.6 CSV/TSV 差量（已实现部分的两个小补丁，P2）
1. `dsv.sniffDelimiter`（`dsv.go:145-188`）补 `|` 候选；把「只看首行计数」升级为 alma 的「前若干行一致性打分」（`ux23_csv.go:36-67` 语义），避免单一分隔符误判。需同步改 `internal/dsv/dsv_test.go` 现有用例，风险低。
2. 无（「只读预览 + Code 切换」在 yy 对应「表格 tab ↔ 工具栏 Text editor 按钮」`tablepanel.go:107-112` + `openTextFile` `explorer.go:214-229`，能力等价且 CSV 更强）。

---

## §5 落地拆分（建议按提交）

| 提交 | 文件 | 内容 | 估行数 |
|---|---|---|---|
| 1 | `internal/xlsx/xlsx.go`、`xlsx_test.go`（+ 测试内构造最小 xlsx zip 的 helper，不落二进制夹具） | 解析语义 §4.2、上限 §4.4、错误类型；单测覆盖 §6 | 生产 ~330 / 测试 ~260 |
| 2 | `internal/app/tablesheet.go`（新）、`tablemodel.go`、`tablepanel.go`、`tableops.go`、`tableio.go`、`explorer.go`、`doceditor.go`、`table_sheet_test.go`（新） | `tableTab` 只读字段、`openXlsxPath/Bytes`、Sheet 切换、只读守卫、Sheet 页签条、状态条、路由分派、i18n 字符串；单测/UI 测试 | 生产 ~230 / 测试 ~180 |
| 3 | `internal/archtest/testdata/budget.txt`、`internal/app/tablepanel.go` 内文字互链、必要时 handover | `internal/app` 预算抬高注记（同提交写 `# internal/app prod A -> B, test C -> D: xlsx 只读表格预览…`）+ 新包基线 `internal/xlsx A B`；本方案文档状态更新 | — |

> 预算格式参照现有条目：`budget.txt:589`（`internal/app 53288 54722`）、`budget.txt:937-938`（`# internal/dsv: new pure stdlib CSV/TSV …` + `internal/dsv 564 170`）；规则：`internal/archtest/archtest_test.go:19`（生产文件 >500 行须 allowlist）、`TestPackageLineBudget`、`TestBudgetRaisesCarryNote`、`TestDependencyDirection`。

---

## §6 测试与验收

| 层 | 用例 |
|---|---|
| `internal/xlsx` 单测 | 多 `<t>` 拼接 + `<rPh>` 跳过；`inlineStr`；`b` true/false；数字（含负数/小数）；`str`/`e` 原样；公式缓存 `<v>` 取到、无缓存为空；`dimension` 偏小/缺失时按实际单元格扩边；多 Sheet 顺序由 rels 决定（含绝对/相对 target、`rId` 缺失回落）；空 sheet；非 zip / 缺 `workbook.xml` → `ErrNotXLSX`；超行列/格数/Sheet/大小 → `ErrTooLarge` 且不分配大内存（`testing.AllocsPerRun` 或直接断言快速返回） |
| `internal/app` 测试（仿现有 `table*_test.go`：`newTestApp`+`ui.NewTester`，`t.TempDir()`） | `openFile(x.xlsx)` → 切 `tabTable`、只读页签：表头/单元格文本可见、无 `EditableText`、工具栏无 Save/Undo/+Row、右键无编辑项；`openDocPaths([]string{x.xlsx})` 同路由；多 Sheet 切页签后网格文本变化；xlsx 与 csv 两页签并存且 csv 仍可编辑保存（回归）；坏 xlsx → toast 且不改 tab；超限 xlsx → toast；关闭只读页签不弹确认；`hasUnsaved` 不受只读页签影响 |
| 回归 | `go test ./internal/dsv ./internal/app -run 'TestTable'`、`go build ./...`、`go test ./internal/archtest`、`gofmt` |
| 手动验收（Windows 实机） | 真实 Excel 导出 `.xlsx`（中文/多 Sheet/公式/日期/合并单元格）打开核对：数值与 Excel 显示值一致（公式看缓存值、日期为序列号已在状态条注明）；10 万行级表滚动、内存占用；与 Excel 同时打开时只读不冲突 |

---

## §7 风险与决策点

| 风险/未决 | 说明 | 建议 |
|---|---|---|
| 只读 `ui.Table` 用法 | 现有 `buildTableGrid` 一直挂 `EditableText+TypeToEdit`；去掉后选择/排序/列宽/复制是否全部正常 | 先做 1 个 spike，再落提交 2（migGo `TypeToEdit()` 是可选链式方法，源码 `ui/table_typeedit.go:18`） |
| 日期/数字显示为原值 | 用户看到日期是 `45292` 之类可能误以为 bug | 状态条标注「只读 · 原值（公式为缓存值，日期为序列号）」；`numFmt` 解析留 P2 |
| xlsx 内嵌大表 | 单文件 32 MiB 解压后仍可能很大 | §4.4 总格数预算 + 流式计数即停；超限提示用系统程序打开 |
| 与 CSV 会话交互 | 只读页签混入 `tabs` 后，`flushAll`/`hasUnsaved`/`closeTab`/`TableHub` 工具条要逐处判 readOnly | §4.3 守卫清单表驱动 + 回归测试 |
| 与 `table-panel-plan` 文档关系 | 该文档把 xlsx 列为「首版不做」；本方案是独立的增量 | 在 `table-panel-plan` §9 或 handover 加一行指向本文（实现时做） |

---

## §8 未验证项

1. **未实现、未运行、未做原型**：§4 所有行为（只读 `ui.Table` 渲染、Sheet 切换、只读守卫、路由分派）未经实跑；`ui.Table` 去掉 `TypeToEdit` 后的行为需 spike 确认。
2. **xlsx 全链路未实测**：alma 的 xlsx 渲染 e2e 在本机因 e2e 编译崩溃未跑通；本文 xlsx 解析语义全部来自 alma 源码审读（仅 `.xls` 解析、CSV 解析/渲染/列宽有本机 PASS 证据）。
3. **alma xlsx 解析器对真实 Excel 文件的行为未验证**（共享公式、数组公式、内联富文本多 `<r>` 拼接、`<v>` 空白等边界）。
4. **上限数值未经压测**：32 MiB / 2,000,000 格 / 5,000,000 总格对内存与打开耗时的影响为推算，未实测。
5. **`.xls`（BIFF8）未纳入 v1**；如要做，移植 `az_xls.go`（484 行，MIT，需保留版权声明/来源注释）。
6. **`dsv` 嗅探改动未评估对既有 `internal/dsv` 测试与用户已有 CSV 行为的影响**（只读首行 vs 多行一致性打分的差异）。
7. **移动端 / 远程会话**不在范围；远程会话打开本机 xlsx 的路径与本地一致（未核对 `remote` 路径语义）。

---

## §9 下一步（回数字即可）

1. 先做只读 `ui.Table` spike（不挂 `EditableText/TypeToEdit` 后选择/排序/列宽/复制是否正常，临时用例不进仓库）。
2. 落提交 1：`internal/xlsx` 解析器 + 单测（含上限与错误类型）。
3. 落提交 2：表格 tab 只读模式 + `openFile`/`openDocPaths` 路由 + 多 Sheet 页签 + 测试。
4. 落提交 3：门禁/预算/文档/走查；顺带做 `dsv` 的 `|` 嗅探与多行一致性打分（P2）。
5. 追加 `.xls`（BIFF8）移植与真实 Excel 文件样本集验收。
