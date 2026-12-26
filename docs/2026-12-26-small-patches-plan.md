# yy 小补丁收口计划（9 项，基线 `572d83f`）

- **日期**：2026-12-26 · **基线**：`572d83f`（`main`） · **状态**：todo（未执行）
- **来源**：`2026-12-25-runner-research.md`、`2026-12-25-autotest-research.md` 的真收益评估（项 2–5）+ TestStudio 知识型技能对照（项 1）+ `2026-12-25-lody-research.md`（项 6，证据核对于 `ebb139e`）+ 2026-12-26 三轮界面评估（任务监控面板 / 任务摘要 / 工具与技能展示，项 7–9，证据核对于 `6084e19`；不纳入项见 §11）
- **证据分级**：`【源码】` 读过实现与行号；`【实测】` 本机命令结果；`【推断】` 未验证

## 0. 总览

| 项 | 标题 | 价值 | 改动面 | 量级 | 风险 | 依赖 |
|---|---|---|---|---|---|---|
| 1 | `<library>` 索引块（库可见性） | 新会话知道库里有资料，不再先搜网或凭空答 | `internal/library`（新文件）+ `internal/prompt` + `internal/app/context.go` | 约 150 行 + 测试 | 低（默认路径字节不变） | 无 |
| 2 | `YY_HOME` 开发数据目录隔离 | 开发/走查不再污染真实 `~/.yy`（会话、记忆、seal 密钥） | `internal/yyhome` | 约 20 行 + 测试 | 低（仅显式设置时生效） | 无 |
| 3 | 发布回读校验 | 资产缺失/哈希不符时不发正式版 | `.github/workflows/release.yml` + `scripts/test_scripts.py` | 1 个步骤 + 1 条断言 | 低（低频、失败后果高） | 无 |
| 4 | 浏览器快照/回填的敏感输入值置空 | OTP/卡号/token 不再随快照外发 | `internal/runtime/browser_script.go` | 约 30 行 + 测试 | 低 | 无 |
| 5 | F3 Judge 校准验收口径 | 判定方法论落地，不新增功能 | `docs/2026-12-24-remaining-work-plan.md` | 纯文档 | 无 | 无 |
| 6 | Changes 面板行级评论 + 发回对话 | 对 agent 改动逐行留意见，一键带引用回到输入框 | `internal/app/diffcomments.go`（新）+ `diffview.go` + `inlinediff.go` | 约 200 行 + 测试 | 低（仅 chat 源启用，无评论时渲染不变） | 无 |
| 7 | 待办条（任务摘要）可见与持久化 | 设置页可开 `extensions.todo`；重启后待办不丢 | `internal/app/settings*.go` + `todobar.go` + `todostore.go`（新）+ `agent.go` | 约 120 行 + 测试 | 低（默认关时字节不变） | 无 |
| 8 | 上下文面板工具清单补全 | 「当前对话挂载的工具」不再漏扩展工具与 MCP 网关 | `internal/app/contextdetail.go` | 约 45 行 + 测试 | 低（只增展示） | 无 |
| 9 | 设置页「技能」卡片列出技能 | 开着技能提供器也能直接看到有哪些技能、从哪来 | `internal/app/settings.go` + `contextdetail.go` | 约 30 行 + 测试 | 低（只读展示） | 无 |

执行顺序建议：1 → 2 → 3 → 4 → 5 → 6 → 7 → 8 → 9；每项独立提交，互不依赖，可单独取消。

## 1. 通用门禁（每项都要过）

1. `gofmt -l` 无输出、`go build ./...`、`go vet ./...`（纯文档项跳过前两条）。
2. 定向测试 + 相关包回归：`go test ./internal/<pkg> -count=1`。
3. 变异探针：先改坏一处实现确认新测试红，再还原（记在提交信息或交接日志）。
4. 预算：`go test ./internal/archtest -run 'TestProductionFileSize|TestPackageLineBudget|TestBudgetRaisesCarryNote' -count=1`；新增/改动包须在 `internal/archtest/testdata/budget.txt` 上调并写 `# pkg prod X -> Y, test A -> B: 原因`（注释在条目正上方，CRLF 保持）。
5. 新测试文件先 `git add`（`TestDocsFacts` 只统计 tracked）。
6. 改了 Go 代码：`YY_FACTS_UPDATE=1 go test ./internal/archtest -run TestDocsFacts -count=1` 重生成 `docs/generated/facts.md`。
7. `go test ./internal/archtest -count=1` 全量 + `python scripts/verify_fast.py`。
8. 每项完成后在 `docs/2026-12-24-handover-log.md` 末尾追加小节（只追加，D10）。

---

## 2. 项 1：`<library>` 索引块（库可见性）

### 现状（证据）

- `internal/prompt/prompt.go:106` `ContextBlock` 只拼 `<environment>` / `<user_instructions>` / `<project_instructions>` / `<skills>` / `<memory>` / `<mcp>`；`Context`（`prompt.go:75`）没有 library 字段。【源码】
- `internal/app/context.go` 的 `contextBlockFor` 只传 `Memory: a.memoryBlockFor(f, query)`；`memoryBlockFor` 的开关是 `memoryOn() && f.trusted`。【源码】
- `library` 是可选工具组（`internal/toolsurface/groups.go:69`：`library_add` / `library_search` / `library_open` / `library_index`），默认关闭，挂载点 `internal/app/agent_tools.go:336` 的 `toolsOn("library_add")`。【源码】
- `rg` 不传 `--hidden`，默认跳过 `.yy`；库只有 `.yy/library/INDEX.md`（人读表）与 `index.jsonl`（`Item{ID,Title,Source,Origin,FetchedAt,Tags,Summary,Lines,Path,Raw,Chars}`，`internal/library/item.go:15`）。【源码】
- `library.Search` 用 `strings.Fields` 切词（`internal/library/search.go:22`），中文整句当一个词，不能直接拿来做门控。【源码】
- 设计文档 `2026-12-21-openworker-library-github.md` §6 已定「只给索引摘要 + 按需打开」，索引摘要这一半未落地。【源码】

### 阶段目标

开了 library 工具组的会话，首条消息的 `<context>` 里能看见「库存在、有几条、怎么查」，并按首条消息的门控列出最多 8 条摘要；库空、未开组、未 trusted 时一个字节都不输出。

### 设计

两步，1a 必做、1b 可选：

**1a 指针行**（恒定 ≤ 200 字节）：

```
<library>
3 items in .yy/library; library_search(query, tags) to find, library_open(id="lib:<id>", from, lines) to read. Cite as lib:<id> #L12-L20.
</library>
```

**1b 门控列表**（命中才出）：

- 每行 `- lib:<id> 标题 [tags] — 摘要（≤80 字）`，最多 8 行，整块 ≤ 1500 字节；超出追加 `… +N more; library_search(query=...)`。
- 门控口径与 memory 一致（`internal/memory/gate.go`）：ASCII 词（≥2 字符、去停用词）+ 中文 bigram；标题 3 分、标签 2 分、摘要 2 分，阈值 2。
- 空 query（无消息上下文 / `contextBlock`）只出指针行。
- 只读 `index.jsonl`，不读 `items/*.md` 正文，不创建 `.yy/library`。

**硬约束**（借 TestStudio 的四条教训）：

1. 只在 `toolsOn("library_add") && f.trusted` 时输出——否则模型会被指引去调一个没挂的工具。
2. 提示里的工具名与参数必须与 `internal/tools/inputs.go:142-153` 的 schema 一致（`query` / `tags`、`id` / `from` / `lines`）。
3. 预算封顶且超出明说还有几条，并给出下一步入口。
4. 只注入索引/摘要，正文仍靠 `library_open`。

### 改动点

| 文件 | 改动 |
|---|---|
| `internal/library/indexblock.go`（新，≤120 行） | `func BlockFor(root, query string, maxItems, maxBytes int) string`：`Open(root)` → `Load()` → 打分 → 拼块；`gateTerms` 同口径实现（注释交叉引用 `memory/gate.go`） |
| `internal/library/indexblock_test.go`（新） | 见测试用例 L-T1–L-T6 |
| `internal/prompt/prompt.go` | `Context` 加 `Library string`；`ContextBlock` 在 memory 之后 `if c.Trusted && c.Library != ""` 追加（约 4 行） |
| `internal/app/context.go` | `Context{Library: a.libraryBlockFor(f, query)}`；新函数 `libraryBlockFor(f folderInfo, query string) string`（开关 + trusted + 调 `library.BlockFor(f.cwd, ...)`） |
| `internal/archtest/testdata/budget.txt` | `internal/library`、`internal/prompt`、`internal/app` 三条上调 + 注释 |
| `docs/2026-12-24-handover-log.md` | 追加小节 |

### 验收标准

- 开组 + 库 3 条 + 首条消息含其中一条标题词 → `<context>` 含 `<library>` 且列出该条；行内工具名/参数与 schema 一致。
- 库空 / 未开组 / `trusted=false` → `<context>` 完全不含 `<library>`；默认会话（不开 library 组）的 `<context>` 与改动前**逐字节相同**。
- 50 条库 + 全命中 → 整块 ≤ 1500 字节且以 `+N more` 结尾。
- 缺 `items/` 只有 `index.jsonl` 的库也能出块（证明不读正文）。
- 既有 `internal/prompt`、`internal/app` 的 context 测试不回归；archtest 全绿。

### 测试用例

| 编号 | 步骤 | 预期 |
|---|---|---|
| L-T1 | 工作区无 `.yy/library` | `BlockFor` 返回 `""`，且不创建目录 |
| L-T2 | 3 条库，query 命中第 1 条标题 | 含指针行 + 1 条列表项；不含另 2 条 |
| L-T3 | 3 条库，query 无任何词命中 | 只有指针行，无 `- lib:` 行 |
| L-T4 | query 为空串 | 只有指针行 |
| L-T5 | 50 条库，query 命中全部 | ≤ maxBytes，结尾 `+N more; library_search(...)`，条数 = 8 |
| L-T6 | 中文 query（如「部署 手册」）命中中文摘要 | 命中（验证 bigram 口径） |
| L-T7 | app 层：library 组关 | `contextBlockFor` 不含 `<library>` |
| L-T8 | app 层：`trusted=false` | 不含 `<library>` |
| L-T9 | 默认配置（组关）整块 `<context>` | 与改动前逐字节一致（快照对比） |

### 风险与边界

- 模型看到块后仍可能不查库 → 提示里给准确工具名与参数，已是最小代价；不注入正文。
- `gateTerms` 在 `memory` 与 `library` 各一份 → 口径靠单测锁（两侧用同一组样例断言），不新增共享包，避免动 `internal/memory` 预算与既有测试。
- 库很大（`library.MaxItems` 上限）时 `Load()` 只读 `index.jsonl`，单次首条消息一次读取，可接受。

### 不做

- 不新增「知识型技能」实体、不新增 `library` 工具、不改 `library_search` 切词（`strings.Fields` 的行为属既有 API，改了要动测试）。
- 不在每轮注入（只在首条消息的 `<context>`）。

---

## 3. 项 2：`YY_HOME` 开发数据目录隔离

**现状**：`internal/yyhome/yyhome.go:31` `Dir()` 只走 `os.UserHomeDir()/.yy`（低完整性走 `lowDir()`），`StateDir()`（:46）走 `os.UserCacheDir()/yy`；没有环境变量覆盖。`go run ./cmd/yy` 直接写真实 `~/.yy`（会话、记忆、配置、seal 密钥）。【源码】

**目标**：加 `YY_HOME`，仅开发/走查用。

- `Dir()`：`YY_HOME` 非空 → `filepath.Abs` 后返回；否则原逻辑。
- `StateDir()`：`YY_HOME` 非空 → `filepath.Join(YY_HOME, "state")`；否则原逻辑（seal 密钥、审计 key 跟数据目录一起搬，保持自洽）。
- `Resolve` / `ResolveDir` / `Path` 走 `Dir()` 自然生效；`sandbox.yyOwnedWrite`（`internal/sandbox/sandbox.go:162`）、`guard`（`internal/guard/guard.go:21`）、`userrules`（`internal/sandbox/userrules.go:116`）都取 `yyhome.Dir()`，保护范围自动跟随。
- 优先级：`YY_HOME` > 低完整性 profile > 默认（显式设置即覆盖）。

**改动点**：`internal/yyhome/yyhome.go`（约 15 行）；`internal/yyhome/yyhome_env_test.go`（新）；`docs/2026-12-19-security.md` 数据目录一句；`docs/2026-12-24-handover-log.md`；`budget.txt`。

**验收标准**：`YY_HOME=/tmp/yy-dev go run ./cmd/yy` 后 sessions/ 等在 `/tmp/yy-dev` 下，真实 `~/.yy` 无新增文件；不设 `YY_HOME` 时行为与基线一致；`YY_HOME=` 空串视同未设置。

**测试用例**：

| 编号 | 步骤 | 预期 |
|---|---|---|
| H-T1 | `t.Setenv("YY_HOME", dir)` | `Dir()==dir`，`StateDir()==dir/state` |
| H-T2 | 未设置 | `Dir()==~/.yy`，`StateDir()==UserCacheDir()/yy` |
| H-T3 | `YY_HOME=""` | 同未设置 |
| H-T4 | `YY_HOME` 为相对路径 | 归一为绝对路径 |
| H-T5 | `ResolveDir("memories")` | 落在 `YY_HOME/memories` |

**风险**：误设导致「配置丢失」错觉 → 只写文档，不进设置 UI；不改变默认路径。

---

## 4. 项 3：发布回读校验

**现状**：`.github/workflows/release.yml:110-117` 的 `publish` 只有 `gh release edit --draft=false`，`build` 上传后无任何回读；`docs/2026-12-19-release.md` 的 7 步校验全靠人工。【源码】

**目标**：`publish` 之前加 `verify` 步骤（新 job 或 build 内末尾一步），失败则 release 保持 draft：

1. `gh release view "$GITHUB_REF_NAME" --json assets` 核对资产齐全：`yy-setup-<v>-amd64.exe`、`yy-<v>-windows-amd64.tar.gz`、`yy-<v>-windows-amd64-portable.zip`、`update-windows-amd64.json`、`install.ps1`、`SHA256SUMS`（实施时先打印实际资产名再定稿清单；delta 包可选）。
2. 下载 `SHA256SUMS`、portable zip 与 tar.gz，`sha256sum -c` 通过。
3. 下载 `update-windows-amd64.json`，`jq -e .version` 等于 `mygo.json` 的 version。
4. 任一失败 → `exit 1`，`publish` 不执行。

**改动点**：`.github/workflows/release.yml`（约 25 行）；`scripts/test_scripts.py` 加一条文本断言（`verify` 步骤存在、在 `publish` 之前、含 `gh release download` 与 `sha256sum -c`）；`docs/2026-12-19-release.md` 步骤说明同步；`docs/2026-12-24-handover-log.md`。

**验收标准**：`scripts/test_scripts.py` 断言通过；删掉 verify 步骤或 `sha256sum -c` 时断言红（变异探针）；`publish` 的 `needs` 指向 verify。本地无法真跑（需推 tag），以静态断言 + 人工复核为准。

**测试用例**：

| 编号 | 步骤 | 预期 |
|---|---|---|
| R-T1 | `scripts/test_scripts.py` 断言 release.yml | 含 `gh release download`、`sha256sum -c`，verify 在 publish 之前 |
| R-T2 | 人为删掉 verify 步骤 | 断言红 |
| R-T3 | verify 内删 `sha256sum -c` | 断言红 |

**风险**：资产名漂移（mygo 升级改资产名）→ 实施时先看一次真实 release 资产列表；校验失败会让发布停在 draft（期望行为，可人工补齐后重跑）。

---

## 5. 项 4：浏览器快照/回填的敏感输入值置空

**现状**：`internal/runtime/browser_script.go:85` 只对 `type === "password"` 把 `value` 置空；`ClickJS`（:102）的 label 也取 `el.value`；`TypeJS`（:145）把 `el.value` 回给模型。OTP、卡号、token 填在 text 输入框会进快照/返回值。【源码】

**目标**：把判定抽成独立 JS 常量 `sensitiveFieldJS`，三段脚本共用：

- 命中条件：`type === "password"`，或 `autocomplete` 含 `one-time-code` / `cc-number` / `cc-csc` / `cc-exp`，或 `name|id|placeholder|aria-label` 命中 `otp|one-time|cvv|cvc|card|secret|token|api[_-]?key|passcode|pin`（大小写不敏感、词边界）。
- 命中时：快照 label 不回填 value；ClickJS label 不回填；TypeJS 返回 `value: ""`。

**改动点**：`internal/runtime/browser_script.go`（约 30 行）；`internal/runtime/browser_script_test.go`（新，用 goja 跑 `sensitiveFieldJS` 的真实断言——goja 已是直接依赖，见 `go.mod`，`internal/tools/script.go` 在用）；`budget.txt`；`docs/2026-12-24-handover-log.md`。

**验收标准**：普通 `input[type=text]` 的 value 仍进 label（不误伤）；password / otp / cc-number / 名字含 token 的输入框 label 与 TypeJS 返回值均为空串；无新增依赖。

**测试用例**（goja 跑纯函数，输入 fake element 对象）：

| 编号 | 输入 | 预期 |
|---|---|---|
| B-T1 | `{type:"password", value:"hunter2"}` | 敏感 → 空 |
| B-T2 | `{type:"text", autocomplete:"one-time-code", value:"123456"}` | 敏感 → 空 |
| B-T3 | `{type:"text", name:"api_token", value:"sk-..."}` | 敏感 → 空 |
| B-T4 | `{type:"text", name:"city", value:"上海"}` | 不敏感 → 保留 |
| B-T5 | `{type:"text", name:"cardholder", value:"张三"}` | 命中 `card` → 空（宁可多置空） |
| B-T6 | 三段脚本都引用 `sensitiveFieldJS`（字符串断言） | 均含 |

**风险**：误置空让模型看不到已填的普通字段（如 `name:"pincode"` 命中 `pin`）→ 可接受，宁可多置空；`TypeJS` 返回值置空不影响输入本身（只影响回显）。

---

## 6. 项 5：F3 Judge 校准验收口径（纯文档）

**现状**：`internal/eval/judge.go` 已是「确定性检查管行为、Judge 只判最终答案质量、失败 fail-closed」（`judgeSystemPrompt`、`OpenAIJudge` 注释）；`verify_fast` / `verify_full` 快慢分层已落地；`docs/2026-12-24-remaining-work-plan.md` F3 仍待做（20 条标注一致率）。【源码】

**目标**：不新增功能，把方法论写进 F3 的验收口径：

1. 确定性检查管行为（工具顺序、文件、拒绝），Judge 只管答案质量；
2. 一致率阈值 ≥ 0.8 才启用 Judge 判分；0.6–0.8 灰区记 `unverified`，不算通过；
3. 仲裁/复判模型与生成模型异源；
4. 20 条标注样本冻结在 `internal/eval/testdata/`，改样本须记版本号。

**改动点**：`docs/2026-12-24-remaining-work-plan.md` F3 段（补 4 条口径 + 改写验收标准）；`docs/2026-12-24-handover-log.md`。不改 Go 代码。

**验收标准**：F3 段含 4 条口径；`docs/registry.json` 不变；archtest 全绿（D13 只扫 active，本文件 todo 豁免）。

---

## 7. 项 6：Changes 面板行级评论 + 发回对话

### 现状（证据）

- 右侧 Diff/Changes 面板的详情走 `diffViewer`（`internal/app/diffview.go:407`）：mygo `editor.DiffView(d)` 只读渲染，`DiffState` 没设任何交互钩子；`internal/app` 里没有 `OnGutterButton` / `Annotations` / `RenderAnnotation` / `LineSelection` 的引用。【源码】
- 聊天内联 diff（`internal/app/inlinediff.go:311`）已有「点行引用」：`quoteDiffLine`（:365）把 `> path:line text` 追加到 composer 末尾（相对 chat root，`quoteFilePath` :388；>200 字截断为 200 + `…`）；测试 `TestQuoteDiffLine`（`inlinediff_test.go:175`）。【源码】
- mygo（go.mod 钉 `mygo@v1.0.0-beta.13.0.20261215151100-922687f5b0d8`）`ui/editor/diffview.go` 已提供：`OnGutterButton func(DiffLineRange)`（:122，悬停行号槽出 +，点击回调）、`Annotations []DiffAnnotation` + `RenderAnnotation`（:127-128，行下注释位，`Height` DIP、`Key` 保元素跨行移动）、`DiffAnnotation{Side, Line, Height, Key}`（:300，`Line` 从 0）、`DiffSide` = `DiffOld`/`DiffNew`（:283）。不用改 mygo、不升依赖，只接线。【源码】
- 聊天目录 `sessions/<id>/`（`chatDir`，`internal/app/context.go:88`），已有子目录记录先例（`sessions/<id>/research/`，`research_record.go`）。【源码】

### 目标

- 仅 chat 变更源（`hunkActions` / `diffGitSig().src == srcChat`）：Diff 面板查看器行号槽点 +，在该行下方开评论框；保存后评论显示在行下，同一行多条按添加顺序叠放。
- 每条评论可「发送到对话」、整个文件可「全部发送到对话」：把 `> 相对路径:行号 原文` 引用行 + 评论正文追加进 composer（复用 `quoteFilePath` 与 200 字截断），不自动发送。
- 评论随 chat 存 `sessions/<id>/diff-comments.json`（原子写，load 失败按空处理），key = `ChangeID` + 相对路径 + side + 行号：不同版本（v1→v2 与 v2→v3）同路径同行的评论互不串。
- git 只读源（工作区/暂存/HEAD/分支/对比）不出 + 按钮、不渲染评论，也不落盘。
- 纯本地：不写 git、不调 `gh`、不同步 PR/MR。

### 设计

评论记录：

```
{"id":"dc-1","file":"internal/app/x.go","change_id":"...","side":"new","line":11,"text":"…","at":"2026-12-26T08:00:00+08:00"}
```

- `line` 从 0（与 mygo `DiffAnnotation.Line` / `DiffLineRange.Start` 一致）；引用行里显示 1-based（+1，与 `quoteDiffLine` 一致）。
- 注释高度：单行输入框 34 DIP；纯文本展示每 60 字一行、上下各 6 DIP；`Key` = 评论 ID。
- 发送格式（多条按 side 再按行号升序，空行分隔）：

```
> internal/app/x.go:12  return nil
这里应该先判 err
```

- 发送后评论保留（不自动清除），由用户点删除。

### 改动点

| 文件 | 改动 |
|---|---|
| `internal/app/diffcomments.go`（新，≤200 行） | `diffComment`、`diffCommentStore`（load/save）、`annotationsFor(change diffChange, comments []diffComment) []editor.DiffAnnotation`、`commentQuoteText(...)`、`commentHeight(text)`、新增/删除/发送动作 |
| `internal/app/diffview.go` | `diffViewer`：chat 源且 `hunkActions` 时设 `d.OnGutterButton`、`d.Annotations`、`d.RenderAnnotation`（约 15 行）；文件头注释补一句 |
| `internal/app/inlinediff.go` | 从 `quoteDiffLine` 抽出 `quoteLineRef(root, path string, line int, text string) string`，内联 diff 与评论发送共用（行为不变，`TestQuoteDiffLine` 仍绿） |
| `internal/app/diffcomments_test.go`（新） | C-T1–C-T8 |
| `internal/archtest/testdata/budget.txt` | `internal/app` 上调 + 注释 |
| `docs/2026-12-24-handover-log.md` | 追加小节 |

### 验收标准

- chat 源点某行 + → 行下出输入框；保存后该行下显示评论；重开面板/重启后仍在（读 `diff-comments.json`）。
- v1→v2 的评论不出现在 v2→v3 的同路径同行（按 `ChangeID` 隔离）。
- 「发送到对话」后 composer 含 `> 相对路径:行号 原文` 与评论正文，不自动发送；>200 字原文截断；多条按行号升序、空行分隔。
- git 只读源：`a.diffState.OnGutterButton == nil` 且 `Annotations` 为空；不写 `diff-comments.json`。
- 无评论时 diff 渲染与改动前一致（`Annotations` 为空、不设 `RenderAnnotation`）；mygo 版本不变；`go test ./internal/app`、archtest 全绿。

### 测试用例

| 编号 | 步骤 | 预期 |
|---|---|---|
| C-T1 | 无评论 | `annotationsFor` 返回 nil |
| C-T2 | 1 条 `{side:"new", line:11}` | 1 个 annotation：`Side==DiffNew`、`Line==11`、`Height>0`、`Key==id` |
| C-T3 | 同行 2 条 | 2 个 annotation，同 Side/Line，顺序 = 添加顺序 |
| C-T4 | 存 → 读往返（`diff-comments.json`） | 字段/顺序/ID 一致；文件损坏时按空处理不 panic |
| C-T5 | `commentQuoteText` 1 条，原文 >200 字 | 首行 `> x.go:12 ` + 200 字 + `…`，次行评论正文 |
| C-T6 | 同文件 3 条（行 30/12/12） | 升序 12、12、30；空行分隔；末尾换行 |
| C-T7 | git 只读源打开 `diffViewer` | `a.diffState.OnGutterButton == nil`，`Annotations` 空 |
| C-T8 | 删除一条评论 | store 少一条、文件更新、annotations 相应减少 |

### 风险与边界

- mygo `Annotations` 在 split 视图另一侧留空（mygo 既有行为）→ 接受，不自定义布局。
- 行号漂移：评论绑在 `ChangeID` 上，同一变更内文件不变；撤销（`Undone`）后该变更详情不渲染，评论保留不显示。
- 只做「评论 + 发回对话」；`@` 引用评论、PR/MR 同步、多人协作、`npx lody review` 式 HTML 报告都不做。

---

## 8. 项 7：待办条（任务摘要）可见与持久化

### 现状（证据）

- 待办条已存在：`internal/app/todobar.go`（148 行）在输入框上方渲染框架 todo 扩展的待办：`todoSummary`（:67）显示 `done/total · 正在：当前项` 或 `全部完成`，`todoBar()`（:78）可折叠（`todoOpen` 跨聊天与回合保持），`todoRow`（:121）显示勾选圈 + 标题 + 描述；`refreshTodos()`（:33）在工具步结束、回合结束、切换/新建/清空聊天、切换模型、保存设置后刷新（`agent.go:848,861`、`chat.go:363`、`conversations.go:172`、`modelsconfig.go:346`、`sessions.go:191`）；`len(items)==0` 时整条不渲染（`todobar.go:81-83`）。【源码】
- 默认不可见：`extensions.todo` 默认关（`config.go:297-310`：Every switch is off by default，`todo()` 走 `on(v)`）；设置页没有任何扩展开关（`settings.go` 的模型页只有 Models / Speech-to-text / MCP servers / Skills / Long-term memory / Tools 六张卡），只能手改 `config.json`。【源码】
- 状态只在内存：`agent.go:117-120` 挂 `todo.New(nil)`；框架 `agent/harness/todo/todo.go` 的 state（`stateKey = "todoProviderState"`，`state{NextID, Items}`，`Item{ID,Title,Description,IsComplete}` 均带 json tag，:29、:54-57、:70-72）存在 `agent.Session` 的 state map；yy 的 `internal/session/state.go` 的 `State{SessionID,Turn,Goal,Plan,Open,StartedAt,UpdatedAt,Completed}` 不含它，重启即丢（`docs/_archive/implemented/2026-12-20-long-running-harness-gap.md` 项 23）。【源码】
- 框架 `agent.Session` 可 JSON 往返：`MarshalJSON`（`agent/session.go:172`）把每个 state 值按原始 JSON 保存，`UnmarshalJSON`（:186）重建，`readInto`（`agent/value.go:42`）对 raw 值 `json.Unmarshal` 到目标类型；`ServiceID()`/`SetServiceID()`（:150、:162）可读出并还原。【源码】
- 会话目录：`transcript.SessionDir(sid)`（`internal/transcript/store.go:813`）给出 `sessions/<id>/`；已有子目录落盘先例（`sessions/<id>/research/`，`research_record.go:110-116`）。【源码】

### 目标

- **7a**：设置 → 模型页新增「待办列表」卡片，一个开关（`使用待办列表`），写入 `config.json` 的 `extensions.todo`；开启后待办条按现有逻辑显示（无待办仍隐藏，不加空状态占位）。
- **7b**：待办随 chat 持久化到 `sessions/<id>/todos.json`；重启后该 chat 的待办条与模型的 `todos_get_all` 都恢复。

### 设计

**7a 开关**（仿 `fSkillsProv` 现有模式）：

- `view.go` 加 `fTodo *ui.Signal[bool]`（初值 `cfg.Extensions.todo()`，对应 `fSkillsProv` :647）；`settingsio.go` 读初值（对应 :37）并在保存时写 `a.cfg.Extensions.Todo = &v`（对应 :138-139），保存后走既有 rebuild 链路，`refreshTodos()` 随 `sessions.go:191` 刷新。
- `settings.go` 的 `settingsModel`（:220 附近）在 Skills 与 Long-term memory 之间加 `settingsCard(tr("Todo list", "待办列表"), a.settingsTodo)`；`settingsTodo()` 只放 `ui.Checkbox(a.fTodo, tr("Use the todo list", "使用待办列表"))` + 一行说明（待办条在输入框上方，无待办时隐藏）。
- `settingsindex.go`（:142-144 附近，模型页）同步登记卡片与行，否则 `TestSettingsIndexMatchesPages` 与搜索不完整。
- **不改默认值**：`extensions.todo` 仍默认关，保持「默认构建 = P3 提示词与工具集」（`agent.go:112-113` 注释）。

**7b 持久化**：

- 文件 `sessions/<sid>/todos.json`，内容为框架 todo state 的镜像（字段名按框架 JSON tag）：
  `{"nextId":3,"items":[{"id":1,"title":"…","description":"…","isComplete":true}]}`
- 保存点：`refreshTodos()` 末尾（已有全部刷新调用点）在 UI goroutine 把 `a.model.todos(conv)` 写成上述 JSON（`MkdirAll 0o700`，临时文件 + rename 原子写）；`items` 为空且文件存在时删除。
- 恢复点：chat 的框架 session 首次创建后（`model.session`，`agent.go:305` 的 `CreateSession` 之后由 app 侧触发一次 `restoreTodos(conv)`）读 `todos.json`，包成 `{"State":{"todoProviderState":<raw>}}` 后 `json.Unmarshal` 到该 `*agent.Session`（`Session.UnmarshalJSON`），先记下 `sess.ServiceID()` 解完再 `SetServiceID` 还原（`UnmarshalJSON` 会替换整个 state 与 serviceID）；随后 `refreshTodos()`。`model.sessions` 已有缓存则跳过（每 chat 只恢复一次）。
- 恢复后 `NextID` 取文件值；文件缺失/损坏按空处理，不 panic、不阻塞发送。

### 改动点

| 文件 | 改动 |
|---|---|
| `internal/app/settings.go` | `settingsModel` 加「待办列表」卡片；新 `settingsTodo()`（约 10 行） |
| `internal/app/view.go` | `fTodo` 信号（初值 `cfg.Extensions.todo()`） |
| `internal/app/settingsio.go` | 读初值 + 保存写 `cfg.Extensions.Todo` |
| `internal/app/settingsindex.go` | 模型页卡片与行登记（中英文） |
| `internal/app/todostore.go`（新，≤120 行） | `todosPath(dir)`、`saveTodos(dir string, items []todoItem) error`、`loadTodos(dir string) (json.RawMessage, bool)`、`restoreTodoState(sess *agent.Session, raw json.RawMessage)` |
| `internal/app/todobar.go` | `refreshTodos()` 末尾调 `a.saveTodosFor(conv)`（约 6 行） |
| `internal/app/agent.go` | chat 的框架 session 首次创建后调 `a.restoreTodos(conv)`（约 8 行） |
| `internal/app/todobar_test.go` | 新增 T-T1–T-T7（已有两条保留） |
| `internal/archtest/testdata/budget.txt` | `internal/app` 上调 + 注释 |
| `docs/2026-12-24-handover-log.md` | 追加小节 |

### 验收标准

- 设置 → 模型页出现「待办列表」卡片与开关；开/关写入 `config.json` 的 `extensions.todo`；关闭时待办条不显示（现有 `TestTodoBarHiddenWithoutExtension` 仍绿）。
- 开扩展 + 模型调用 `todos_add` 两条、完成一条 → 待办条 `1/2 · 正在：…`；`sessions/<sid>/todos.json` 与 UI 一致。
- 同一 sid 新建 app 实例（模拟重启）→ 待办条恢复同样条目，`todos_get_all` 返回同样条目。
- 未开扩展 / 无待办时：不产生 `todos.json`，不创建 `sessions/<sid>` 目录；UI 与改动前一致。
- 设置搜索索引测试、archtest 全绿。

### 测试用例

| 编号 | 步骤 | 预期 |
|---|---|---|
| T-T1 | 默认配置打开设置 → 模型页 | 有「待办列表」卡片与「使用待办列表」开关；`settingsIndex()` 含该条目 |
| T-T2 | 开关打开 → 保存 | `cfg.Extensions.Todo` 为 true 并写入 config.json；rebuild 后 `a.model.todo != nil` |
| T-T3 | `todos_add` 2 条、完成 1 条 | `todos.json` 含 2 条、1 条 `isComplete`；`todoSummary` = `1/2 · 正在：…` |
| T-T4 | 同一 sid 新建 app 实例并恢复 | `todos_get_all` 返回 2 条；待办条显示 `1/2` |
| T-T5 | `todos.json` 损坏（截断 / 非法 JSON） | 恢复为空列表，不 panic；发送消息不受阻 |
| T-T6 | `todos_remove` 全部条目 | `todos.json` 被删除或 `items` 为空；待办条隐藏 |
| T-T7 | 未开扩展时 `refreshTodos` / 恢复 | 不写 `todos.json`，不创建 `sessions/<sid>` 目录 |

### 风险与边界

- `todoProviderState` 键名与 `nextId`/`items`/`id`/`title`/`description`/`isComplete` 字段是框架内部契约，升级框架依赖时要跑 T-T4 防漂移；实施时以 `agent/harness/todo/todo.go` 实际 JSON 为准。
- 恢复时 `json.Unmarshal` 会替换整个 session state 与 serviceID：必须先记 `ServiceID()`，解完 `SetServiceID` 还原；若同 session 已有其他 state（当前 yy 没有），改为只合并 `todoProviderState` 一个键。
- 重启后模型侧与 UI 读同一份框架 state，不另存镜像，避免分叉。
- 不做：空状态占位（无待办仍隐藏）；research/fanout 写待办；改默认 `extensions.todo`。

---

## 9. 项 8：上下文面板工具清单补全

### 现状（证据）

- 上下文用量面板（composer 下方，`contextmeter.go:390` 打开 popover，`contextpanel.go:17`）分段：系统提示词 / 工具 / 消息 / 连接器与 MCP / 技能（`contextmeter.go:186-190`）；点「工具」下钻 `contextDetailTools`（`contextdetail.go:165-189`）遍历 `a.tools()`，显示「N tools mounted for this chat: name, description and schema.」+ 每行工具名与 `toolSchemaTokens`，按 token 降序。【源码】
- `a.tools()`（`agent_tools.go:149`）只含 core + 启用组（只读模式返回 `planTools()`，`/tools on` 或 unsafe 返回 basic 5 个）；**不含**：
  - `request_tools` 与 MCP deferred 工具——它们在 `agent.go:96-104` 才 append 到 agent 的 Tools（`requestToolsOn()` 为真时），不在 `a.tools()`。【源码】
  - 框架扩展工具：todo 5 个（`todos_add/complete/remove/get_remaining/get_all`，`agent.go:117-120`）、plan 2 个（`mode_set`/`mode_get`，`agent.go:122-124`）、file_memory 7 个（`agent.go:126-132`）、技能 3 个（`load_skill`/`read_skill_resource`/`run_skill_script`，`agent.go:106-109`）。【源码】
- 「连接器与 MCP」下钻（`contextdetail.go:233-268`）只列服务器名 / 开关 / 类型与挂载开关，不列工具名。【源码】
- 已有测试 `TestContextDetailToolsList`（`contextdetail_test.go:73`）断言下钻含 `"tools mounted for this chat"` 与 `a.toolNames()` 首项。【源码】

### 目标

「工具」下钻显示本次对话模型真正拿到的工具全集：原有组工具之外，追加「扩展工具」段（按配置开关决定显示哪些）与一行 MCP 说明（`request_tools` + 由 MCP 服务按组解锁）。

### 设计

- `contextDetailTools` 在排序后的组工具列表之后追加：
  - 小标题（`扩展工具` / `Extension tools`）+ 每个启用来源的工具名（`—` 作 token 列，不估算、排在末尾）：
    - `cfg.Extensions.todo()` 且非只读 / 非 basic → 5 个 `todos_*`
    - `cfg.Extensions.plan()` 且非只读 → `mode_set`、`mode_get`
    - `cfg.Extensions.fileMemory()` 且非只读 / 非 basic → 7 个文件记忆工具（名字取框架 `filememory` 导出常量，不硬编码猜）
    - `cfg.Skills.provider()` 且非只读 → `load_skill`、`read_skill_resource`、`run_skill_script`
  - 若 `requestToolsOn()`：追加一行说明（`request_tools + MCP tools (per group, see Connectors & MCP)` / 中文），**不调用 `ListTools`**（UI 线程不发起网络 / 进程调用），详情指向「连接器与 MCP」段。
- 抽纯函数 `extensionToolNames(cfg config, readOnly, minimal bool) []string` 便于单测；`detailLine` 对 token 0 显示 `—`（或新增 `detailNameLine`）。

### 改动点

| 文件 | 改动 |
|---|---|
| `internal/app/contextdetail.go` | `contextDetailTools` 追加扩展工具段与 MCP 说明（约 25 行）；新 `extensionToolNames`（约 15 行）；`detailLine` token 0 显示 `—` |
| `internal/app/contextdetail_test.go` | 新增 E-T1–E-T4；`TestContextDetailToolsList` 不回归 |
| `docs/2026-12-24-handover-log.md` | 追加小节 |

### 验收标准

- 默认配置（全扩展关、无 MCP）：「工具」下钻与原输出一致（core 15 行 + 说明行），无「扩展工具」段。
- 开 `extensions.todo` + `skills.provider`：下钻多出 5 个 `todos_*` 与 3 个技能工具名；token 列 `—`。
- 配置 MCP 且挂载：多一行 `request_tools` 说明；打开下钻不触发 MCP 连接（测试用不可达 server 断言不报错不阻塞）。
- 只读 / 规划模式与 `/tools on`：不列扩展工具（与挂载一致）。

### 测试用例

| 编号 | 步骤 | 预期 |
|---|---|---|
| E-T1 | 默认配置 `extensionToolNames` | 空 |
| E-T2 | todo + plan + file_memory + skills 全开 | 17 个名字，顺序固定；与框架常量一致 |
| E-T3 | 开 todo 后打开「工具」下钻 | 文本含「扩展工具」与 `todos_add`…`todos_get_all`；`read_file` 等原行仍在 |
| E-T4 | 配置 MCP 挂载（server 不可达）打开下钻 | 含 `request_tools` 说明行；不报错不阻塞 |

### 风险与边界

- 扩展工具名 / 数量随框架版本变 → 用框架导出常量，未导出的用测试锁定，升级时红；不猜名字。
- 不把 MCP 工具逐个列名（需 `ListTools` 连接服务器，UI 线程不可接受）；指向「连接器与 MCP」段。
- 不改 `a.tools()` / `a.toolNames()` 的语义（提示词与 doctor / handover 依赖它们），只改展示。

---

## 10. 项 9：设置页「技能」卡片列出技能

### 现状（证据）

- `settings.go:432-434` 的 `settingsSkills` 只有一个复选框 `Use the skills provider`；卡片在模型页 MCP 与长期记忆之间（`settings.go:220`）。【源码】
- 技能已有三处入口：`/skills` 命令（`skillscommand.go:8-26`：名字、描述、是否仅斜杠）、`/` 菜单（`slash.go:60` 技能排最前）、上下文面板「技能」下钻（`contextdetail.go:273-306`：名字、来源 用户/项目、是否进入模型上下文、路径、provider 开关、打开设置）。【源码】
- 技能索引 `<skills>`（≤1000 字符，名字 + 描述 + 路径）**始终**注入首条消息的 `<context>`（`context.go:174` 直接 `Discover`，不看 `skills.provider()`）；`/技能名` 始终可用（`commandargs.go:19` 展开为 `Use the NAME skill.`）；provider 开关只决定是否挂 `load_skill` 等三个工具（`agent.go:106-109`）。【源码】
- 设置搜索索引 `settingsindex.go:142-144` 已登记该卡片与那一行。【源码】

### 目标

设置 → 模型页「技能」卡片在开关下方列出当前聊天文件夹发现的技能（名字 + 来源 用户/项目 + 是否仅斜杠），无技能时一行提示；提供器关闭时加一句说明「索引仍注入、`/名称` 仍可用，模型用 read_file 读 SKILL.md」。只读展示，不新增技能开关 / 编辑 / 安装。

### 设计

- `settingsSkills()` 追加：列表来自 `a.skillsFor(a.cur)`（与 `/skills` 同源），每行 `name · 用户|项目 [· 仅斜杠命令]`；无技能显示 `未找到技能…`（与 `/skills` 文案一致）；下方一行目录提示（用户目录与受信任项目的 `.agents/skills`、`.yy/skills`）。
- 提供器关闭时加说明句；开启时不显示。
- 抽出 `skillSourceLabel(sk skills.Skill, userRoot string) string`（`contextdetail.go:287-293` 已有同逻辑），`contextDetailSkills` 改调它共用。

### 改动点

| 文件 | 改动 |
|---|---|
| `internal/app/settings.go` | `settingsSkills` 追加列表、提示与说明（约 25 行） |
| `internal/app/contextdetail.go` | 抽出 `skillSourceLabel` 共用（约 6 行） |
| `internal/app/contextdetail_test.go` / `settings_test.go` | S-T1–S-T4 |
| `docs/2026-12-24-handover-log.md` | 追加小节 |

### 验收标准

- 有技能（用户 + 项目 + 仅斜杠各一）时，设置 → 模型页「技能」卡片显示 3 行，来源标注正确，仅斜杠标「仅斜杠命令」。
- 无技能时显示提示行，不报错。
- 提供器关时显示说明句；开时不显示。
- `TestSettingsIndexMatchesPages`、`TestContextDetailMCPAndSkillsSettings` 不回归；archtest 全绿。

### 测试用例

| 编号 | 步骤 | 预期 |
|---|---|---|
| S-T1 | 无技能打开设置模型页 | 含「未找到技能」/ `No skills found` 提示 |
| S-T2 | 用户技能 + 项目技能 + 仅斜杠技能 | 卡片含 3 个名字与 用户 / 项目 / 仅斜杠命令 标注 |
| S-T3 | provider 关 | 卡片含说明句；provider 开时不含 |
| S-T4 | `skillSourceLabel` 纯函数 | 用户 / 项目判定与 `contextDetailSkills` 一致（原测试仍绿） |

### 风险与边界

- 设置页打开时读一次技能目录，之后变化不自动刷新 → 可接受，与 `/skills` 一致。
- 不在设置页加安装 / 删除技能按钮（`skill_install` 工具与既有安装流程负责）。
- 不新增独立「技能」面板或产物面板「技能与 MCP 建议」（见 §11）。

---

## 11. 调研结论：评估后不纳入的项

2026-12-26 三轮界面评估（任务监控面板截图 / 任务摘要截图 / 工具与技能展示）的结论留档，真缺口已分别立为项 7、8、9。

- **独立「任务监控面板」：不做。** 依据：yy 编排只在工具调用内同步跑（`runPlan` 仅 `research` 1 任务、`fanout` 1–3 分支，`internal/app/research.go`、`fanout.go`），无跨轮任务队列、无长驻 worker、无用户可编辑 DAG；结束即由工具信封给出 `[research] status · elapsed · tool calls · usage`（`research.go:227`、`fanout.go:180`）；后台命令已有 Tasks 标签页（`internal/app/tasks.go` + `panel.go:46`）与输入框上方运行中折叠条（`background.go:178`）；`sessions/<id>/orchestration/`、`spans.jsonl`、`research/` 只有写入没有读取，属审计文件，非日常界面。三个候选均未纳入执行项：
  - A fanout/research 分支级实时进度（3 分支并行时逐分支 running/ok/failed + 已用时）——未纳入；若多分支并发成为常态可单独立项。
  - B Tasks 标签页聚合其他会话运行中的 turn ——未纳入（折叠条已能跳转）。
  - C 审计记录只读入口 ——未纳入（排查问题用）。
- **待办条空状态占位（「暂无待办 / 复杂任务的进展会显示在这里」）：不做。** yy 没有常驻面板，输入框上方长期空占一条是噪音；保持「无待办即隐藏」（`todobar.go:81-83`）。「复杂任务的进展」不来自 todo，来自工具信封与 Tasks 页。
- **research / fanout 写待办：不做。** 单次 ≤2 分钟的工具调用，结果信封已给状态 / 耗时 / 用量，再套一层待办是重复。
- **独立「技能」面板 / 产物面板「技能与 MCP 建议」：不做。** 技能已有 `/skills`、`/` 菜单、上下文面板「技能」下钻三处展示；推荐类 UI 在单用户本地是噪音。设置页技能列表（项 9）补齐唯一可见性缺口。
- **既有展示已覆盖的部分**：「当前对话加载了哪些工具」有上下文面板「工具」下钻（`contextdetail.go:165`）+ `/tools` 会话开关（`commands.go:341`）+ 设置 → 工具分组卡片（`tools_settings.go`）；缺口仅扩展工具与 MCP 网关未列出，已列项 8。

---

## 12. 不做清单

- GAP-08/19（另立项）、E3/E4/E5、GAP-14/16/17/21、表格面板、agent-desktop、release 人工项（打 tag、真机走查）。
- 不新增「知识型技能」/ SOP / 意图路由（见 2026-12-25 调研评估与 TestStudio 对照结论）。
- 不引入新依赖（goja 已在 `go.mod`）。
- 项 6 的 PR/MR 同步、评论 `@` 引用、HTML 审查报告、预览元素级批注（另评估，见 `2026-12-25-lody-research.md` §6）。
- 独立任务监控面板（含 fanout 分支实时进度、Tasks 聚合其他会话 turn、审计只读入口）、待办条空状态占位、research/fanout 写待办、独立技能面板与「技能与 MCP 建议」类推荐 UI（见 §11）。
- 项 7 不改默认 `extensions.todo`（保持默认关）、不让待办跨 chat 共享；项 8 不在 UI 线程列 MCP 工具名；项 9 不在设置页做技能安装 / 删除。

## 13. 未验证

1. 项 1 的 `gateTerms` 与 memory 完全同分需实施时对照 `internal/memory/gate.go` 逐行核对（本计划只定了口径）。
2. 项 3 的 release 资产名以实际 `gh release view` 为准（本计划依据 `docs/2026-12-19-release.md` 的清单）。
3. 项 4 的 goja 测试需确认 `browser_script.go` 的常量在同包测试中可直接取用。
4. 项 2 的 `YY_HOME` 对低完整性 profile 的优先级（本计划定为 `YY_HOME` 优先），实施时确认 `lowActive()` 分支无副作用。
5. 项 6 的 mygo 注释位在 yy 面板里的实际高度/焦点行为需实机走查（headless 测试只覆盖纯函数与 `DiffState` 字段）。
6. 项 7 的 `todoProviderState` JSON 字段（`nextId`/`items`/`id`/`title`/`description`/`isComplete`）与恢复时 `ServiceID` 还原需实施时按框架 `agent/session.go`、`agent/harness/todo/todo.go` 逐行核对（本计划依据 `session.go:186` `UnmarshalJSON` 与 `value.go:42` `readInto` 的 JSON 往返读法）。
7. 项 8 的 file_memory 工具名以框架 `agent/harness/filememory` 导出常量为准（本计划不硬编码具体名）。
8. 项 9 的设置页技能列表在 `a.cur` 为空时的表现需实施时确认（与 `/skills` 同源即可）。
