# yy 表格面板接入 Excel（.xlsx）方案

日期：2026-12-26 ｜ 范围：yy 现有「表格」面板（CSV/TSV）＋ MyGo `ui.Table` ｜ 依赖：`github.com/xuri/excelize/v2@v2.11.1`

## 0. 结论

不引入第二套表格 UI、不新建表格组件。继续用 **MyGo `ui.Table` + 现有 `dsv.Document` 模型**，只在数据进出层新增一个纯数据包 `internal/xlsx`（包 excelize）做 `.xlsx ↔ dsv.Document` 转换。**xlsx 绝不进入现有的 600 ms 自动保存**：先只读（P1）→ 再导出（P2）→ 最后才考虑显式原地回写（P3）。

## 1. 现状（本机代码实测）

| 层 | 现状 | 位置 |
|---|---|---|
| 数据 | CSV/TSV 解析、格式化、行列编辑、100 步撤销；**纯 stdlib**，上限 2 MiB / 20000 行 | `internal/dsv/dsv.go:15-18` `MaxBytes/MaxRows`、`:50` `Parse`、`:208` `Format`、`:43` `IsTableFile` |
| 模型 | `tableTab{path, doc, hist, stamp, dirty, conflict, sort, layout, selRows, cells, cellSlots}` | `internal/app/tablemodel.go:31` |
| 打开 | `openTablePath` / `openTableBytes`（sha256 建档，`samePathIndex` 按路径去重） | `internal/app/tablemodel.go:139` / `:157` |
| 会话 | 原子写（同目录临时文件 + fsync + rename）、600 ms 防抖自动保存、磁盘冲突检测、Save As、Reload | `internal/app/tableio.go:33` `writeTableAtomic`、`:83` `saveTable`、`:143` `saveAsDialog`、`:186` `reloadFromDisk` |
| UI | `ui.Table` + `CellSelect` + `EditableText` 内联编辑，工具栏两行、空态「Open a local CSV or TSV table」 | `internal/app/tablepanel.go:17`、`:51` |
| 路由 | 文件浏览器/文档页打开 CSV/TSV 会转到表格页；失败回退文本编辑器 | `internal/app/explorer.go:205`、`internal/app/doceditor.go:349` |
| 测试 | `ui.NewTester` 走完整 UI 流程 | `internal/app/table_test.go` |

**缺口只有一个**：`.xlsx` 是 zip+XML，`dsv.Parse/Format` 只能处理 UTF-8 文本，接不上。MyGo 侧无需任何改动。

## 2. 目标 / 非目标

目标
- G1 在表格面板打开 `.xlsx`（字节级限制与现有 CSV 一致），共享排序、选择、复制、标签页、Save As。
- G2 任意表格（CSV 来源或 xlsx 来源）可导出为新的 `.xlsx`。
- G3 不破坏原工作簿：默认只读；写回必须是用户显式动作。
- G4 不新增模型可见工具、不改 `internal/prompt/yy.md`。

非目标
- 不做公式引擎、图表渲染、条件格式、合并单元格编辑、透视表。
- 不支持旧版 `.xls`（BIFF，excelize 不读）；提示「旧版 .xls 暂不支持」。
- 不把 excelize 塞进 `internal/dsv`（该包定位 stdlib-only）。
- 不追求对任意复杂 xlsx 的 100% 保真回写。

## 3. 路线选型

| 路线 | 内容 | 保真风险 | 工作量 | 建议 |
|---|---|---|---|---|
| **A 只读接入** | xlsx → `[]Sheet` → `dsv.Document` → 现有 `ui.Table`；不可编辑；Save As CSV/TSV | 无（不写原文件） | 小 | **P1 先做** |
| **B 导出 xlsx** | 任意 `dsv.Document` → 新建 xlsx 工作簿（表头加粗、冻结首行、列宽） | 无（只写新文件） | 小 | **P2 做** |
| C 原地回写 | excelize 打开原文件，只改被编辑的单元格，另存覆盖 | 中（丢图表/宏/条件格式的可能、行列偏移） | 中 | P3 可选，显式保存 |

推荐 **A → B → C** 递进；P1+P2 就能覆盖「看 xlsx」和「导出 xlsx」两个高频诉求，且完全不碰写回风险。

## 4. 目标架构

```
internal/app/tablepanel.go   UI：ui.Table / EditableText / 工具栏 / 只读 banner
internal/app/tablemodel.go   tableTab：path + sheet + mode(readonly/editable) + doc + hist
internal/app/tableio.go      磁盘：sha256 stamp、原子写、冲突检测、Save As 分派
internal/xlsx（新，纯数据）    Read / Build / Patch，只 import stdlib + excelize + dsv
internal/dsv（纯 stdlib）     Document / History / ops（仅加 FromRows）
```

边界：`internal/xlsx` 不碰磁盘、不碰 UI、不 import `app`；`app` 只按扩展名分派。

## 5. 数据契约

| 项 | 规则 |
|---|---|
| 多 sheet | 每个 sheet 一个 tab，标题 `book.xlsx › Sheet1`；tab 去重键从 `path` 改为 `(path, sheet)`（现有 `samePathIndex` 需同步改，否则第二个 sheet 只会聚焦第一个 tab） |
| 表头 | 第一个非空行作 `Header`；其余作 `Rows`，`Row.ID` 从 1 递增 |
| 列数 | 取该 sheet 最大列数，短行补空；尾部全空列裁掉 |
| 单元格取值 | `GetRows` 默认返回**显示值**（数字/日期按单元格格式转成字符串）；不取 `RawCellValue`（日期会变序列号） |
| 公式 | 取工作簿里缓存的最后一次计算结果文本，不重算 |
| 合并单元格 | 只有左上角有值，其余为空；P1 不拆填（`GetMergeCells` 可得，留 P2 可选） |
| 超链接 | 取显示文本，不取目标地址 |
| 上限 | 沿用 `MaxRows=20000`；新增 `MaxCols=256`；原始文件上限 10 MiB；解压上限用 excelize `Options` 限制（字段名以 v2.11.1 文档核对） |
| 错误语义 | 超限/损坏/加密分别返回 `ErrTooLarge` / `ErrCorrupt` / `ErrEncrypted`，UI 给出 toast，不静默截断 |

## 6. 分阶段改动清单

### P1 — xlsx 只读接入

1. 依赖：`go get github.com/xuri/excelize/v2@v2.11.1`；`THIRD_PARTY_NOTICES.md` 直接依赖表加一行（BSD-3-Clause）。
2. 新增 `internal/xlsx/xlsx.go`（≤500 行）：
   ```go
   package xlsx

   type Sheet struct {
       Name string
       Rows [][]string
   }

   var (
       ErrTooLarge  = errors.New("xlsx exceeds the table limit")
       ErrCorrupt   = errors.New("xlsx is corrupt")
       ErrEncrypted = errors.New("xlsx is encrypted")
   )

   // Read parses an .xlsx/.xlsm byte slice into sheets of string rows.
   func Read(data []byte, maxRows, maxCols int) ([]Sheet, error)
   ```
   实现：`excelize.OpenReader(bytes.NewReader(data))` → `GetSheetList()` → 逐 sheet `GetRows(name)` → 校验行/列上限 → 裁剪尾部空行空列。表头上的首行是否为空由调用方决定。
3. `internal/dsv/dsv.go`：加 `FromRows(header []string, rows [][]string) *Document`（补齐列宽、`nextID` 惰性初始化已有 `NextID()` 兜底；纯 stdlib，不动 `Parse/Format`）。
4. `internal/app/tablemodel.go`
   - `tableTab` 加 `sheet string` 与 `readOnly bool`（`:31`）；
   - `openTableBytes`（`:157`）：按扩展名分派，`.xlsx/.xlsm` → `xlsx.Read` → 每 sheet `dsv.FromRows` → 建 tab（`readOnly: true`，`stamp` 用原始字节 sha256，`hist` 照建但 UI 不开放编辑）；
   - `openDialog`（`:196`）：过滤器加 `xlsx`、`xlsm`，标题改「打开 CSV/TSV/Excel 表格」；
   - `parseTableBytes`（`:396`）：`reloadFromDisk` 用，补 xlsx 分支；
   - `samePathIndex`（`:112`）：比较键加 `sheet`。
5. `internal/app/tablepanel.go`
   - 空态文案（`:51`）改「打开本地 CSV / TSV / Excel 表格」；
   - `readOnly` 时：`TypeToEdit`/`OnActivate` 的编辑入口不挂、不显示 Undo/Redo/新建行按钮，顶部加一行只读提示「只读预览 · book.xlsx › Sheet1 · 可另存为 CSV/TSV」；
   - tab 标题显示 `filepath.Base(path) + " › " + t.sheet`。
6. `internal/app/tableio.go`
   - `saveTable`（`:83`）：`readOnly` 直接拒绝写回并提示走 Save As；
   - `saveAsDialog`（`:143`）：过滤器 CSV / TSV / XLSX；`saveAsPath`（`:160`）按目标扩展名选择序列化器（P1 只有 CSV/TSV，xlsx 选项在 P2 打开）。
7. 路由：`dsv.IsTableFile` 保持只认 `.csv/.tsv`，app 层加 `isSheetFilePath`（含 xlsx/xlsm）；`explorer.go:205`、`doceditor.go:349` 改为「新扩展名 → `openTableBytes` 成功则停，失败仍回退 `showFile`」——不要把二进制 xlsx 落进文本编辑器。

### P2 — 导出 xlsx

1. `internal/xlsx/write.go`：
   ```go
   // Build renders a new workbook with one sheet; header row bold + frozen.
   func Build(header []string, rows [][]string, sheetName string) ([]byte, error)
   ```
   实现：`excelize.NewFile()` → `SetSheetName` → `StreamWriter` 逐行 `SetRow`（首行加粗、`SetPanes` 冻结首行、按内容设列宽上限）→ `Flush` → `WriteToBuffer()`。
2. `internal/app/tablepanel.go`：工具栏加「导出 Excel…」按钮（`readOnly` 也可用），Save 对话框过滤器 `xlsx` → `xlsx.Build` → `writeTableAtomic`（复用临时文件+fsync+rename）。
3. 空表/单列表格、sheet 名非法字符（`[]:*?/\`，≤31 字符）做清洗。

### P3 — 原地回写（可选）

1. `internal/xlsx/patch.go`：`type Edit struct{ Row, Col int; Value string }`；`func Patch(orig []byte, sheet string, edits []Edit) ([]byte, error)` = `OpenReader` → 仅 `SetCellValue` 被改单元格 → `WriteToBuffer`。
2. app：`scheduleSave` 对 xlsx 一律跳过自动保存；Ctrl+S 收集 dirty 单元格（复用 `hist` 的 `cell:rowID:col` 记录）→ `Patch` → `writeTableAtomic`；冲突检测语义不变（原始字节 sha256）。
3. **P3 限制**：只允许改单元格，禁止插入/删除行列（行号列号会偏移）；`xlsm` 宏能否保留未验证，默认拒绝写 `.xlsm`。
4. 验收用例：带样式+公式+第二个 sheet 的工作簿，改一个单元格后其余单元格样式、公式、sheet 全部完好。

## 7. 测试与门禁

- `internal/xlsx` 单测：用 `Build` 现场造夹具（不提交二进制 testdata）；覆盖中文/多行文本/逗号引号、空 sheet、多 sheet、合并单元格、超行/超列、非 zip 损坏、截断。
- `internal/dsv` 单测：`FromRows` 补齐列宽、`Row.ID` 唯一、`Clone` 不共享底层数组。
- `internal/app` 流程测试（参照 `table_test.go` 的 `ui.NewTester`）：打开 xlsx → tab 出现 → 只读无法输入 → Save As CSV 内容与单元格一致。
- 新回归测试按 AGENTS.md 做变异验证（例如 `xlsx.Read` 去掉上限校验后断言失败）。
- 门禁：`gofmt -l cmd internal`、`go vet ./...`、`go test ./internal/xlsx ./internal/dsv ./internal/app -run 'Table|Xlsx' -count=1`、`go test ./internal/archtest -count=1`、`python -B scripts/verify_fast.py`。
- 新包入库前：`budget.txt` 新增 `internal/xlsx` 条目（带用途注释），`internal/app` 上调 prod/test 行数并写 `prod A -> B` 注释；新文件 `git add -N` 后 `YY_FACTS_UPDATE=1 go test ./internal/archtest -run TestDocsFacts -count=1` 刷新 `facts.md`。

## 8. 风险清单

| 风险 | 影响 | 对策 |
|---|---|---|
| 回写丢图表/宏/条件格式 | 用户原文件被改坏 | P1 只读、P2 只写新文件；P3 仅 patch 被改单元格且不自动保存 |
| zip 解压炸弹 / 超大表 | 内存暴涨、卡死 | 原始文件上限 + 解压上限 + `MaxRows/MaxCols`，超限报错不截断 |
| 文件被 Excel 占用 | 覆盖失败 | 现有 `writeTableAtomic` 失败提示可复用（`tableio.go:109-113`） |
| excelize 旧版 advisory（GHSA-mx22-3794-2vpv） | 解析恶意 xlsx 时 panic | 锁 `>= v2.11.1` |
| 一个 xlsx 多 sheet 共用路径 | 现有 `samePathIndex` 误去重 | 键改为 `(path, sheet)` |
| 二进制体积 / 编译时间上升 | 发布包变大 | 待实测：加依赖前后 `go build` 对比 `yy.exe` 大小 |
| 日期/公式显示值与原值不同 | 导出 CSV 与 Excel 期望有差异 | 文档写明：P1 取显示值，不重算公式 |
| 旧版 `.xls` | 打不开 | 明确提示不支持（如需再做，用 `extrame/xls` 只读，P4） |

## 9. 如果只做 3 件事

1. 新增 `internal/xlsx.Read`（excelize v2.11.1，受 `MaxRows/MaxCols` 与解压上限约束），xlsx 打开成只读 tab，多 sheet 各一个 tab，去重键 `(path, sheet)`。
2. `tablepanel` 加只读提示并屏蔽编辑/自动保存；Save As 支持 CSV/TSV。
3. 新增 `internal/xlsx.Build` + 工具栏「导出 Excel…」，复用 `writeTableAtomic` 落盘。

## 10. 口径与未验证

- 已核实（本机代码 / pkg.go.dev / GitHub）：`internal/dsv`、`internal/app/table*.go` 的行号与现状；dsv 上限 2 MiB / 20000 行；excelize v2.11.1（2026-11-02，BSD-3-Clause，要求 Go ≥1.26，yy 为 go1.27.5）；GHSA-mx22-3794-2vpv 修复版本；excelize 接口名 `OpenReader / GetSheetList / GetRows / NewFile / StreamWriter / WriteToBuffer`。
- 未验证：excelize `Options` 中解压上限的确切字段名（以 v2.11.1 文档为准）；`GetRows` 对日期格式单元格的显示值细节；`xlsm` 宏保留行为；加依赖后的二进制体积与耗时（未实测，方案里不写数字）。
- 未验证：本方案未编译、未运行，属于设计文档。
