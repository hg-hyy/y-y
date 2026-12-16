# yy 调研报告

- 调研对象：`C:\Users\Administrator\Desktop\yy`（Go + MyGo + Agent Framework Go 的桌面 agent，v0.1.0，20 commits，无 tag）
- 调研日期：2026-12-16
- 方式：静态阅读（154 个 .go / 36,816 行）+ 构建实测 + 文档交叉核对；未修改任何文件
- 证据分级：【实测】本机跑出；【源码】直接读到的代码/配置；【自述】README/docs 声称；【推断】由用法反推

---

## 0. 摘要（结论先行）

1. **yy 是一个"自研外壳 + 移植内核"的桌面 agent，不是某个项目的 fork**：UI 用 MyGo 原生自绘，Agent 循环用 Microsoft Agent Framework Go（MAF-Go），安全内核（红线/审批/沙箱/文件工具语义）从 C# `TestStudio Agent` 移植，产品理念借 FreeHand【源码：`docs/port-design.md:3-16,112-121`】。README 全文 0 次提到来源，对外叙事是"原创"。

2. **工程完成度显著高于 v0.1.0 这个版本号**：18 个内置工具 + 3 个技能工具 + 动态 MCP 工具；审批 4 模式；每轮工作区快照；模型可编辑 transcript + `last_good` 回滚；MCP（stdio + streamable HTTP）；skills；签名增量更新 + 失败回滚；74 个测试文件 / 347 个测试函数 / 16,985 行测试【实测】。

3. **本机可直接构建运行**：`go build ./cmd/yy` **30.8 秒成功，产物 62.6 MB**（Go 1.27.5 toolchain 自动拉取、依赖命中缓存）【实测】。仓库自带 `yy.exe` 46.8 MB（发布构建带裁剪）。

4. **最大的结构性风险不在"功能缺"，而在"默认值"**：默认 `approval=auto` 下 `write_file` / `edit_file` / `bash` / `fetch_url` **静默执行不弹窗**（`internal/app/config.go:264`、`internal/approval/approval.go:58-62`）【源码实测】。配合"shell 无沙箱"，等于给模型开了用户权限的直连。【风险 P0】

5. **`internal/sandbox` 不是沙箱，只是"路径字符串是否以 workspace 开头"**：`filepath.Clean` + `filepath.Rel`，**不解析 symlink/junction**（`sandbox.go:94-127`，全仓无 `EvalSymlinks`）【源码实测】。这带来一个文档未提及的逃逸面：仓库里预置一个 junction 指向 `C:\Windows\...`，`write_file` 即可越界写。

6. **三处"文档未覆盖"的新发现**（详见 §6）：① junction 逃逸；② 默认工作区创建失败时回落**用户主目录**（`internal/app/panel.go:115-121`）；③ `hooks`（pre_bash/post_bash/post_turn）从 `config.json` 读 shell 命令**不经任何审批**（`internal/hooks/hooks.go:19-32`、`agent.go:539,750,829`），而 `config.json` 可被无沙箱的 bash 改写 → 持久化后门。

7. **上下文设计是项目最亮的部分，也是最容易"静默出错"的部分**：模型可编辑 `transcript.json`（`transcript/store.go:482-518`）+ API 拒绝时回滚 `last_good`（`344-371`）+ 启动修补孤儿 tool call（`session/repair.go`），这套三件套与 FreeHand 同构【源码】；但**自动压缩在采纳编辑之前执行**（`agent.go:758-762` vs `store.go:482`），本轮触发压缩时模型刚做的编辑会被覆盖。

8. **上下文估值对中文偏低**：`EstimateTokens` 用 `字符数/4`（`transcript/store.go:600-637`、`compact/compact.go:168-177`），中文实际约 1 token/1–1.5 字符 → 压缩触发偏晚，容易直接撞窗口【源码 + 推断】。

9. **文档与实现已出现系统性漂移**：自动更新已实现（`update.go`、`mygo.json:9-13`、`release.yml`），但 `roadmap.md:25` 仍写"无自动更新"、README 功能节无该条目；红线条数"91 条"（roadmap/handover）与"≥50 条"（README/security/测试）两种口径并存【源码】。

10. **横向位置**：在 cove/kero/zfm 这类 MyGo 生产应用里，yy 是**唯一把 agent 运行时、审批、快照、压缩、MCP/Skills 全做进单 exe 的样本**；代码量只有 cove 的 1/5（36.8k vs 168k），但安全模型的完整度已接近 cove 的审批层【源码对比】。

### 评分卡（1–5，工程判断）

| 维度 | 分数 | 依据 |
|---|---|---|
| 架构清晰度 | ★★★★☆ | 17 个职责单一的 internal 包；但 `internal/app` 22.2k 行、三个巨型文件（view 1,152 / agent 1,024 / settings 728） |
| 上下文与恢复 | ★★★★☆ | 模型可编辑 + last_good + Repair + Rewind；扣分在压缩顺序与中文估值 |
| 安全模型 | ★★☆☆☆ | 有红线/审批/日志，但默认免问、沙箱非隔离、hooks 无审批 |
| 工具与扩展 | ★★★★☆ | 18 工具 + MCP + Skills；扣分在 MCP 失败静默、技能脚本无沙箱/无截断 |
| UI 完成度 | ★★★☆☆ | 单窗口四面板 + 流式 + 审批弹窗；缺 Diff/通知/全局热键/状态记忆/命令面板 |
| 工程治理 | ★★★★☆ | CI 含 `-race`、跨平台编译、发布签名；扣分在无 lint/无 UI 视觉回归 |
| 文档 | ★★★☆☆ | 6 份高质量长文（port-design 97KB）；但 6 处过时、4 处矛盾 |

---

## 1. 调研范围与方法

### 1.1 范围

| 层 | 包 | 说明 |
|---|---|---|
| 入口 | `cmd/yy`（3 文件） | `main` 只调 `app.Main` |
| UI + agent 装配 | `internal/app`（90 文件 / 22,223 行） | 单包，无 Go 子包 |
| 工具 | `internal/tools`（13 / 2,963） | 文件、bash、rg、ssh、留底 |
| 安全 | `internal/policy`（4 / 1,101）、`internal/approval`（8 / 1,475）、`internal/sandbox`（2 / 214） | 红线、审批、路径守卫 |
| 上下文 | `internal/transcript`（3 / 1,591）、`internal/compact`（2 / 302）、`internal/prompt`（2 / 603） | 会话、压缩、提示词 |
| 状态 | `internal/session`（4 / 960）、`internal/snapshot`（2 / 616） | 会话目录、快照 |
| 扩展 | `internal/mcp`（7 / 1,748）、`internal/skills`（8 / 1,120）、`internal/hooks`（2 / 238） | MCP、技能、钩子 |
| 基础 | `internal/models`（2 / 320）、`internal/yyhome`（2 / 240）、`internal/applog`（2 / 184） | 价格表、`~/.yy`、日志 |
| 文档 | `README` 512 行、`docs/` 7 份（port-design 673 行、handover 206、security 192、roadmap 141、release 102） | — |

### 1.2 实测口径

- **构建**：`go build -o %TEMP%\yy-build.exe ./cmd/yy`，`GOTOOLCHAIN=auto`（自动取 go1.27.5），记录耗时/产物/退出码。
- **行数**：`Get-Content` 逐文件计数（含空行），生产与测试分开。
- **测试**：统计 `*_test.go` 数量与 `^func Test` 数量；**未执行**（见 §11）。
- **仓库状态**：调研时 `git status` 干净，HEAD `6080193`，20 commits，无 tag。
- **安全结论的取证方式**：每条都回到源码确认（approval 判定、sandbox `Resolve`、`commandTools` 仅 bash/ssh、`defaultWorkspace` 回落 home、hooks 执行点），不依赖文档自述。

---

## 2. 定位与来源

### 2.1 一句话定位

**一个"决定留给模型"的桌面通用 agent**：单窗口、原生自绘、工具不过度封装、上下文交给模型编辑、安全靠审批 + 红线双保险。

### 2.2 三方来源（`docs/port-design.md` 自述）

```
FreeHand（MSR，2026）         MAF-Go（Microsoft）        TestStudio Agent（C#）
  最小模型面 / 上下文归模型       agent 循环 / 审批中间件      红线策略 / 审批流 / 文件语义
  ↓                            ↓                          ↓
  └──────────────  yy  ────────┴──────────────────────────┘
                 UI / 分发 / 会话 / 快照 自研（MyGo）
```

| 来源 | 借了什么 | 明确不借 |
|---|---|---|
| FreeHand | 202 词式的最小提示词、transcript 可编辑、每轮账本 | 无沙箱、无审批（yy 反而重做审批） |
| MAF-Go | agent 循环、流式、tool approval middleware、compaction、skills provider、MCP 适配 | 不用 `harness.AgentConfig` 默认装配（避免 Todo/plan 强加） |
| TestStudio（C#） | 红线 91 条、四模式审批、`ApplyTextEdit` 语义、文件留底、unsafe 双保险 | SOS/企微/知识库/RAG/子 agent/32 中间件 40 provider |
| MyGo | 窗口、Split、Markdown 流式、editor、WebView、terminal 插件、Updater、打包 | — |

**这意味着**：yy 的安全设计不是"从零想出来的"，而是把 C# 侧踩过的坑搬过来；而它的产品面则是 MyGo 生态里少见的"完整 agent 壳"。

---

## 3. 量化基线【实测】

### 3.1 代码

| 指标 | 值 |
|---|---|
| Go 文件 | 154（生产 80 / 测试 74） |
| Go 行数 | **36,816**（生产 19,831 / 测试 16,985，测试占比 46%） |
| 测试函数 | 347 |
| 最大包 | `internal/app`：90 文件 / 22,223 行（生产 11,730 + 测试 10,493） |
| 最大文件 | `view.go` 1,152、`agent.go` 1,024、`settings.go` 728、`sidebar.go` 722、`chat.go` 625 |
| 文档 | README 512 行；docs 合计约 1,500 行（port-design 673 最长） |
| 二进制 | 自带 `yy.exe` 46.8 MB；本机新构建 62.6 MB（未 strip） |

### 3.2 依赖（`go.mod:6-10`）

| 依赖 | 版本 | 用途 |
|---|---|---|
| `github.com/egoist/mygo` | v1.0.0-beta.13.0.20261215151100 | UI/窗口/WebView/terminal/Updater |
| `github.com/microsoft/agent-framework-go` | v0.4.1-0.20261215144827 | agent 循环、审批、compaction、skills |
| `modelcontextprotocol/go-sdk` | v1.9.1 | MCP 客户端 |
| `openai-go/v3` | v3.111.0 | 模型调用（Chat Completions） |
| tool `mygo/cmd/mygo` | 同 mygo 版本 | 构建/打包 |

两个框架都**钉死伪版本、无本地 replace**（`go.mod:6-7`）——可复现，但升级需手动。

### 3.3 版本与发布

- `mygo.json`：`version 0.1.0`、`updates.publicKey`（Ed25519）、`github: hg-hyy/y-y`、`tagPrefix: v`
- `CHANGELOG.md` 只有 0.1.0 一节，7 条要点；粒度远粗于 README
- 发布链：`release.cmd`（版本解析 → 私钥 → 全量测试 → `go tool mygo build` → 收集安装包/更新清单/SHA256SUMS → zip）；CI `release.yml`（tag 校验版本 → 草稿 release → 签名构建上传 → publish）

---

## 4. 架构

### 4.1 进程与线程模型

```
cmd/yy/main.go
  └─ app.Main(os.Args[1:])                       entry.go:20
       ├─ CLI 分支：mcp / skill / --version       entry.go:39-56（不建窗、不取单实例锁）
       ├─ headless 分支：-p / --print / --json / -c  headless.go:43-81
       │    └─ runCore()  ← 与 GUI 共用同一套 transcript/压缩/快照/hooks
       └─ GUI：单实例锁 → NewWindow → mygo.App.Run   entry.go:73-129
            ├─ 主线程：ui.Signal 森林（77 个）→ 视图
            ├─ 后台 goroutine：Bridge.Run（agent 轮次）
            │    └─ 每个回调 a.c.Post(...) 回主线程写 Signal
            └─ 右侧面板：WebView / 只读文件树 / editor / terminal(ConPTY)
```

要点：
- **同一二进制四形态**（GUI / headless / CLI / version），headless 复用桌面同一套核心（`headless.go:208`）。
- **主线程写模型**：全仓 0 处 `win.Update`，统一用 `Context.Post` / `After`（`chat.go:420-425`）。
- **单窗口**（`entry.go:92`），无多窗口、无 `serve`（roadmap P3 才有）。

### 4.2 一次对话的时序

```
用户发送
 → conversation.busy=true, ctx=WithCancel            chat.go:170-173
 → runCore:                                           agent.go:752
     ├─ snapshot.Take(turn)                           agent.go:752-754（失败仅记日志）
     ├─ hooks: pre_bash/…（按事件）
     ├─ compact 自动（若开启，且 items 估算 > 窗口-预留） agent.go:758-762
     ├─ bridge.Run(ctx, agent, …, onUpdate)            agent.go:793
     │    ├─ 流式 text → sink.text → Post(Signal.Set)  agent.go:770-780
     │    ├─ tool call → 审批中间件 → 弹窗 channel    sidebar.go:627-668
     │    ├─ 工具执行 → 结果回填 transcript           agent.go:781-789
     │    └─ API 拒绝编辑 → Revert(last_good) → 重试   agent.go:794-808
     ├─ StopTurn / DiscardTurn（停止或失败）           agent.go:809-821
     └─ hooks: post_turn                               agent.go:829
```

### 4.3 模块职责表

| 模块 | 职责 | 关键文件:行号 |
|---|---|---|
| `internal/app` | 窗口、聊天、面板、设置、agent 装配、审批弹窗、更新页 | `entry.go:80-129`、`view.go:416-450`、`agent.go:283-449` |
| `internal/tools` | 文件读写/精确替换、bash、rg、ssh、文件留底 | `files.go:68-238`、`bash.go:160-233`、`ssh.go:41-131`、`history.go:35-94` |
| `internal/approval` | 四模式判定、审批桥、外部工具识别 | `approval.go:40-64`、`mode.go:8-23` |
| `internal/policy` | 红线正则 + 分词器（rm/Remove-Item/凭据外泄） | `policy.go:87-147`、`211-291`、`402-526` |
| `internal/sandbox` | 路径守卫（Clean+Rel 前缀） | `sandbox.go:94-127` |
| `internal/transcript` | 会话存储、模型编辑采纳、last_good、token 估算 | `store.go:482-518`、`344-371`、`600-637` |
| `internal/session` | 会话目录、Repair、journal、trash、fork | `session.go:114-224`、`repair.go:34-177` |
| `internal/snapshot` | 每轮整目录快照 + UndoLast | `snapshot.go:25-46`、`168-255` |
| `internal/compact` | 摘要式压缩（唯一策略） | `compact.go:33-48`、`119-145` |
| `internal/prompt` | 系统提示组装 + `<context>` 块 | `prompt.go:28-123`、`yy.md:1-13` |
| `internal/mcp` | stdio/HTTP 传输、工具映射、persistent | `client.go:243-348` |
| `internal/skills` | 发现、安装、CLI | `skills.go:27-70`、`install.go:15-68` |
| `internal/hooks` | 生命周期 shell 钩子 | `hooks.go:19-32` |
| `internal/yyhome` | `~/.yy` 布局与迁移、0700/0600 | `yyhome.go:14-95` |

---

## 5. 子系统深度

### 5.1 Agent 运行时：MAF-Go 的"选择性装配"

- 用 `openaiprovider.NewChatCompletionsAgent`，只接 OpenAI 兼容 Chat Completions（`agent.go:73-76,126-143`）；`baseURL` 可改（本机实际用 `maas-api.unisound.com/v1` + `u2-flash`）。
- 显式开启/关闭框架扩展：todo / plan(mode) / file memory / skills / llm_classifier / otel **默认全关**（`agent.go:85-107`），与 AF-Go `harness` 默认全开相反——这是刻意的"最小面"选择。
- 自定义 `HistoryProvider` 指向 `transcript.Store`，并设 `RequirePerServiceCallHistoryPersistence`（`agent.go:126-143`）。
- 三层中间件：`toolapproval`（AutoRule）、`Guard`（二次查红线 + 补报自动放行）、`OnInvoke→toolInvoked`（`agent.go:111-121,622-651`）。

### 5.2 工具层

**清单**（18 内置 + 3 技能 + 动态 MCP + 3 组可选扩展）：

| 组 | 工具 |
|---|---|
| 文件 | `read_file`（8000 rune）、`write_file`（覆盖 + 留底）、`edit_file`（精确唯一匹配 + `replace_all`） |
| 命令 | `bash`（pwsh/git-bash，120s 默认 / 30min 上限，杀进程树）、`ssh`（单条命令、known_hosts、禁密码） |
| 搜索 | `rg`（ripgrep，50–200 行、30s、只读） |
| 网络 | `fetch_url`（512KB/6000 字符）、`web_search`（DDG HTML）、5 个 `browser_*`（驱动面板 WebView2，含 `browser_eval` 任意 JS） |
| 交互 | `ask_user`（选项按钮 + 自定义，10min） |
| 杂项 | `calculate`、`now` |
| 安装 | `skill_install`、`mcp_add`（写 `~/.yy`，**在沙箱之外**） |
| 技能 | `load_skill`、`read_skill_resource`、`run_skill_script` |
| MCP | `mcp__<server>__<tool>` |
| 扩展（默认关） | todos_* / mode_get|set / file_memory_* |

**执行管线**（同步串行，整轮在 goroutine）：

```
tool_call → policy.Explain（仅 bash/ssh）──命中──▶ Deny（不进弹窗）
          → Mode.Decide（auto/network/always/unsafe）
          → Ask → UI Dialog（channel 阻塞，10min 超时）
          → Guard（二次红线）→ 工具体
          → sandbox（仅文件类）→ 执行 → 截断 → 结果入 transcript
          → approvals.json（含 auto:true 的自动放行记录）
```

**截断与超时**：bash 默认 20,000 字符（头 3/5、尾 2/5）、`read_file` 8,000、`rg` 200 行、`fetch` 6,000、`browser_eval` 8,000；MCP 结果**不截断**（仅 base64 取前 120）、技能脚本 `CombinedOutput` **不截断**——两处是上下文爆掉的潜在入口。

### 5.3 审批与红线

| 模式 | 行为 | 证据 |
|---|---|---|
| `auto`（默认） | 仅危险命令/外部工具弹窗；**写文件、bash、fetch 静默** | `approval.go:58-62`、`config.go:264` |
| `network` | 网络类 + 危险 + 外部工具弹窗 | `approval.go:53-57` |
| `always` | `RequiresApproval` 全覆盖（bash/ssh/写文件/fetch/browser_*/mcp__*/脚本/安装器） | `approval.go:48-52,70-74` |
| `unsafe` | 仅红线；沙箱置 Off；工具裁到 4 个；会话级不落盘 | `approval.go:46-47`、`agent.go:288-304,503-506` |

红线覆盖 7 类不可逆（mkfs/dd/format/diskpart/rd/del/shutdown/fork bomb）+ rm/Remove-Item 无界目标 + 凭据外泄（源+网络同时命中），**只对 `bash`/`ssh` 生效**（`policy.go:50-53,163-166`）。另有"会话级记住此工具"与"项目信任（只影响读 AGENTS.md/skills/commands）"。

### 5.4 沙箱的真实能力边界

| 做 | 不做 |
|---|---|
| workspace 内路径判定（`Clean`+`Rel`） | 不解析 symlink/junction |
| 三档 off/workspace_write/danger_full_access | 无只读子目录、无命令 allowlist、无网络限制 |
| 只管 `read_file/write_file/edit_file/rg` | 不管 bash/ssh/技能脚本/MCP/hooks |
| 越界即 Denied | 无 Job Object、无内存/CPU 限额 |

### 5.5 会话、transcript 与恢复

- 一次对话 = `~/.yy/sessions/<id>/`：`transcript.json`、`transcript.last_good.json`、`meta.json`、`journal.jsonl`（`store.go:32-36`）。
- **模型可编辑上下文**：sha 变化即采纳，`items = 编辑版 + 本轮 tail`，坏 JSON 保留旧历史并提示（`store.go:482-518`）；被 API 拒绝时 `Revert` 回 `last_good` 后重试一次（`agent.go:794-808`）。
- **崩溃恢复**：启动 `session.Repair` 给孤儿 tool_call 补 `[harness] ... no result` 或成对丢弃（`repair.go:34-177`）；`/stop` 用 `StopTurn` 保留已发生上下文；失败回合 `DiscardTurn`。
- **缺口**：`Open` 遇到损坏 JSON 静默当空历史（`store.go:108-121`），下一次成功回合会覆盖原文件；`journal.jsonl` 只写不读，不参与回放。

### 5.6 快照与撤销

- **每轮一次**整目录复制到 `~/.yy/snapshots/<sid>/turn-NNNN/files/`（`agent.go:689-694,752-754`、`snapshot.go:121-134`）；`/undo` 从最新 turn 往前，恢复差异文件、删除该轮新建文件（`snapshot.go:168-255`）。
- 限额：单文件 2 MiB / 2000 文件 / 64 MiB，**任一超限整轮快照失败**（`snapshot.go:25-35`）；保留 20 轮。
- 忽略 `.git/.yy/node_modules/.hg/.svn`；不保留权限位（统一 0600）；不拍 symlink。
- **失败回合陷阱**：失败/停止不递增 `Turn`，下次仍写同一 `turn-NNNN` 目录且目录先 `RemoveAll`（`snapshot.go:117-124`）→ "失败前"的快照被覆盖，`/undo` 回不到失败前。

### 5.7 压缩

- 默认关（`config.go:143-154`）；开启后 `EstimateTokens > 窗口 - 预留` 触发，窗口默认 128K、百分比默认 87（可 50–95）、保留最近约 20K token（`compact.go:119-145`）。
- 只用**摘要**策略（`compact.go:138-144`），摘要提示词 3 段（Goal/Progress/Next Steps，`compact.go:33-48`）；摘要请求直接调模型，**不计入 token/费用**（`llm.go:15-46`）。
- **两个风险**：① 中文按 `runes/4` 低估 → 触发偏晚；② 自动压缩在采纳模型编辑之前执行（`agent.go:758-762` vs `store.go:482`）→ 本轮编辑被覆盖。
- 无二级兜底（摘要失败 → 继续用原历史，可能直接超窗）；自动路径 `_, _ =` 吞错（`agent.go:760-762`）。

### 5.8 提示词与上下文注入

- 系统提示是 `//go:embed` 的 `yy.md`（**223 词 / 1,306 字符**，`prompt.go:28-34`），两处占位：`{{tools}}` 工具名列表、`{transcript_path}`。
- 三套变体：默认、`BasicInstructions`（4 工具）、`UnsafeInstructions`（≤500 字符、4 行 ≤78 列，中文）；测试锁上限 1,600 字符（`prompt_test.go:13-49`）。
- `<context>` 块只注入首条消息：环境（cwd/os/shell/date/git root）、用户/项目 `AGENTS.md`（仅 trusted，单文件 40K 上限）、skills 索引、MCP server 名（`prompt.go:99-209`、`context.go:45-59`）。
- 模型侧语言：默认/基础提示、摘要提示、审批分类器都是英文；只有 unsafe 提示是中文。

### 5.9 UI（MyGo 用法）

| 能力 | 实现 | MyGo API |
|---|---|---|
| 三栏布局 | 左 252 / 中 room / 右 400，可折叠可拖宽可复位 | `ui.Split(...).Collapsed().Limits().Reset()`（`view.go:424-443`） |
| 聊天流式 | 每次回调整段替换，MyGo 增量 diff + `Options.Reveal` 渐显 | `markdown.Stream`（`view.go:612`） |
| 列表虚拟化 | `ui.List(a.turns, id, row)` | `ui/list.go` |
| 滚动跟随 | `pinned` + `OnScroll(DY<0)` 取消 + `ScrollToEnd` | `view.go:536-564` |
| 审批弹窗 | `ui.Dialog` + 记住本工具 + 10min 超时 | `sidebar.go:604-668` |
| 编辑器 | 单文件、脏点、Markdown 预览 | `ui/editor`（`doceditor.go:60-98`） |
| 终端 | ConPTY 多标签、Nerd Font 探测、内嵌 DLL | `plugins/terminal`（`terminal.go:171-336`） |
| 浏览器 | 面板 WebView2 + `EvalContext` 驱动工具 | `win.NewWebView`（`browser.go:176`） |
| 主题/语言 | 双值色板 + `SetThemes`；`tr(en,zh)` + 整树重建 | `theme.go:11-89`、`view.go:363-366` |
| 更新页 | `mygo.Updater` + 进度 + 重启 + 回滚提示 | `update.go:33-178` |

**未接线的框架能力**（框架有、yy 0 引用）：`ui/editor.DiffView`、`NewNotification`、`GlobalShortcut`、`WindowOptions.StateKey`。

### 5.10 MCP / Skills / Hooks

- **MCP**：配置只来自用户 `config.json`（项目文件不能加），支持 stdio 与 streamable HTTP（禁 standalone SSE），persistent 按 server 缓存、空闲 300s 关闭；工具名 `mcp__server__tool`；**列表失败静默跳过**（`mcptools.go:72-88`），一个挂死 server 最多拖 30s 且不报错。
- **Skills**：`<dir>/*/SKILL.md`，用户级常开、项目级仅 trusted；`disable-model-invocation` 不进上下文；脚本按扩展名挑解释器、argv 传参、无 shell 拼接——但**不套沙箱、无超时、不截断、无进程树清理**。
- **Hooks**：`pre_bash/post_bash/post_turn/on_session_start` 从 `config.json` 读 shell 命令，pre_bash 可拒绝命令；**不经过任何审批**。

### 5.11 分发与更新

- `ghostty-vt.dll` 内嵌 exe（SHA-256 校验后释放到 `%LOCALAPPDATA%\yy\natives\<sha>`）；`go tool mygo build` 产出 exe + NSIS + tar.gz + `update-windows-amd64.json` + `install.ps1` + SHA256SUMS。
- 更新：Ed25519 签名 + SHA-256，启动 4 秒静默检查、托盘/设置入口、失败回滚提示（`update.go:33-178`、`docs/release.md:85-102`）。
- CI：`gofmt` 硬门禁 → `vet` → `test -count=1` → `-race ./internal/...`（强制 MinGW gcc）→ Windows 构建冒烟 → Ubuntu 交叉编译；release workflow 校验 tag==version、强制签名私钥。

---

## 6. 安全评估

> 免责：以下均为"默认配置下的风险"，不代表已被利用。文档已自认"shell 无沙箱"（`security.md:34-36`），标 ★ 的是**文档未覆盖**的新发现。

| 级别 | 问题 | 证据 | 影响 | 建议（收益/代价） |
|---|---|---|---|---|
| **P0** | 默认 `auto` 下写文件/bash/fetch **静默执行** | `config.go:264`、`approval.go:58-62` | 提示词注入一次即可改代码/跑命令 | 默认改 `network` 或对 `write_file/edit_file` 强制 Ask（1 行判定 + 测试；代价是有感打扰） |
| **P0** | `sandbox` 只是路径字符串检查，**不解析 junction/symlink** ★ | `sandbox.go:94-127`；`files.go:168,229` | 仓库内预置 junction → 越界写系统目录 | `Resolve` 里加 `EvalSymlinks` 再 `Rel`（≈10 行 + 测试；代价是每次 I/O 一次 syscall） |
| **P0** | 默认工作区创建失败 → 回落**用户主目录** ★ | `panel.go:115-121` | 沙箱根变 `%USERPROFILE%`，`read_file .ssh/id_ed25519` 属"工作区内"且免审批 | 失败即禁用文件工具并明示，不回落（10 行；代价是启动更易失败需提示） |
| **P1** | `hooks` 从 `config.json` 读命令、**不经审批** ★ | `hooks.go:19-32`、`agent.go:539,750,829` | bash 可写 `config.json` → 持久化后门，跨会话执行 | hooks 写入需审批 + 与 config 分离为只读文件（半天） |
| **P1** | 红线只覆盖 `bash/ssh`；技能脚本/MCP/`browser_eval` 不受约束 ★ | `policy.go:50-53,163-166` | unsafe 会话里 `run_skill_script` 可删任意目录 | 给"执行类"工具统一前置红线（1 天；代价是误报） |
| **P1** | `~/.yy/approvals.json`、`config.json` 可被无沙箱 bash 改写 ★ | 目录在 home，bash 无路径限制 | 清空审计、改审批/沙箱/hooks | 审计日志改 append-only + 启动校验哈希链（2 天） |
| **P2** | 自动压缩覆盖模型本轮的 transcript 编辑 | `agent.go:758-762` vs `store.go:482` | 编辑静默丢失 | 调换顺序：先采纳编辑再判断压缩（20 行） |
| **P2** | 失败回合覆盖同一 `turn-NNNN` 快照 | `snapshot.go:117-124` | `/undo` 回不到失败前 | 目录名带 attempt 序号（10 行） |
| **P2** | GUI 与 `yy -c` 可同时写同一会话，last-writer-wins | `entry.go:39-66`、`store.go:71-99` | transcript/meta 互相覆盖 | 会话级 flock（照 FreeHand `agent.py:1585`） |
| **P3** | 中文 token 按 `runes/4` 低估 | `store.go:600-637` | 压缩偏晚、易撞窗 | 中文按 1.5 字符/token 估算（10 行） |
| **P3** | 红线条数口径 91 vs ≥50 | `roadmap.md:19` vs `policy_test.go:17` | 回退到 50 条无人发现 | 测试断言精确条数 |

**已做对、值得保留的**：红线在中间件短路（不进审批流，避免"用户可批准不可逆命令"）、审批记录含 `auto:true` 的自动放行、`auth.json` 独立 0600、DLL 内嵌校验、unsafe 不落盘且裁工具、快照与留底双保险。

---

## 7. 横向对比（与工作区其它 MyGo 样本）

| 维度 | yy | cove | kero | zfm | FreeHand |
|---|---|---|---|---|---|
| 定位 | 桌面通用 agent | 多 agent × worktree | agent 终端 | 文件管理器 | harness 研究 |
| Go 行数 | 36.8k（46% 测试） | 168k | 68k | 58k | — |
| UI 形态 | 单窗口三栏 + 右侧面板 | 多 tab/分屏 | 多窗口 + 托盘 | 单窗口多 tab | TUI/Web/Electron |
| agent 运行时 | **自带**（MAF-Go） | 外接 CLI | 外接 CLI | 无 | 自带 |
| 审批 | **四模式 + 91 条红线** | 工具卡审批 | 无 | 无 | 无 |
| 上下文 | **模型可编辑 + last_good + 压缩** | Journal 重放 | daemon 单一事实源 | JSON 状态 | **模型可编辑 + last_good** |
| 撤销 | **每轮目录快照 + 文件留底** | 无 | 无 | 无 | `/undo` 有上限 |
| 分发 | **签名更新 + 回滚** | 自研脚本 | `mygo.json` + Ed25519 | `mygo.json` + delta | pip / curl |

**结论**：yy 在"安全 + 撤销 + 上下文所有权"三项上是这批仓库里最完整的；差在 UI 完成度（cove/kero 的 tab、分屏、通知、Diff 都更全）和代码分层（cove 分了 10+ 子包，yy 的 UI 与 agent 同包）。

---

## 8. 本机（Windows 10）可运行性

| 项 | 结论 | 证据 |
|---|---|---|
| 编译 | ✅ **30.8 秒成功**，62.6 MB | 【实测】 |
| 依赖获取 | ✅ Go 1.27.5 toolchain 自动下载；mygo/af-go 命中缓存 | 【实测】 |
| GUI 启动 | ⚠️ 未实测（会占桌面）；仓库自带 `yy.exe` 与构建产物均可直接双击 | 【推断】 |
| 终端功能 | 需内嵌 `ghostty-vt.dll`（仓库自带，`internal/app/native/windows_amd64/`） | 【源码】 |
| headless | `yy -p "..."` / `--json` 可无窗口跑；`-c` 续最近会话 | 【源码】`headless.go:43-122` |
| 需要的东西 | 至少一个 OpenAI 兼容 endpoint + API key（本机配置是 `maas-api.unisound.com/v1` + `u2-flash`） | 【源码】`config.json` |
| 平台限制 | 只验证 Windows 桌面；`headless_other.go` 空实现未构建验证 | 【自述】handover |

**一句话**：这台机器能编、能跑；真正门槛是模型 endpoint 与 key，以及 GUI 交互要人工验。

---

## 9. 文档与工程治理

### 9.1 治理做得好的地方

- CI 三件套齐全：`gofmt` 硬门禁、`vet`、`test -count=1`、`-race ./internal/...`（强制 MinGW gcc 规避 LLVM 20 lld-link 不兼容）、Windows 构建冒烟、Ubuntu 交叉编译。
- **文档被测试锁定**：`phase8_test.go` 读 README 与 `docs/security.md`，校验构建/边界/工具 schema 预算/提示词预算——这是防止"文档漂移"的正确做法（虽然仍有漏网，见下）。
- 每轮交付纪律写进 roadmap（gofmt + vet + test + `-race` + 重建 exe）。
- 发布链有签名私钥强制校验，缺密钥直接失败。

### 9.2 文档漂移（6 处，建议一次性回填）

| # | 位置 | 问题 |
|---|---|---|
| 1 | `roadmap.md:25` | 仍写"无自动更新"，实际已实现（`update.go`、`mygo.json:9-13`、`release.yml`） |
| 2 | `README.md:69,206,391` | 设置页仍写"六页"，实际有第 7 页 Updates |
| 3 | `README.md:15-76` | 功能节缺自动更新条目（只在构建节提到） |
| 4 | `roadmap.md:21`、`handover.md:195`、`port-design.md:501` | 仍写发布用 `-skip-installer`，release.cmd 已产出安装包 |
| 5 | `port-design.md:17-19` | §0 结论写"默认 5 个工具"，实际 18 个（同文件 `:632-634` 已更新） |
| 6 | `roadmap.md:19` / `README.md:55` | 红线"91 条"与"≥50 条"两种口径；测试只断言 ≥50 |

---

## 10. 阶段目标与验收门禁

### P0（安全默认值，1 周内）

- [ ] `auto` 模式对 `write_file/edit_file` 强制 Ask（或默认模式改 `network`）
- [ ] `sandbox.Resolve` 增加 symlink/junction 解析后再判定
- [ ] 移除 `defaultWorkspace` 的 home 回落，改为禁用文件工具 + 明确报错
- [ ] hooks 写入需审批，并将 hooks 从 `config.json` 拆到只读文件
- 门禁：新增 4 个安全用例（junction 逃逸、home 回落、hooks 注入、auto 静默写）；`go test ./internal/{approval,sandbox,policy,hooks}/...` 全绿

### P1（上下文正确性，2 周）

- [ ] 压缩前先采纳 transcript 编辑（顺序修正），并加用例
- [ ] 失败回合快照目录带 attempt，`/undo` 能回到失败前
- [ ] 会话级 flock（GUI 与 `-c` 互斥）
- [ ] 中文 token 估算修正（1.5 字符/token），压缩阈值用真实 usage 校准
- 门禁：`TestCompactionDoesNotDropEdit`、`TestUndoAfterFailedTurn`、`TestConcurrentSessionLock` 三条新测试

### P2（体验补齐，4 周）

- [ ] `ui/editor.DiffView` 接线替换 `/diff` 文本
- [ ] `mygo.NewNotification` + `GlobalShortcut`（后台完成/待审批）
- [ ] `WindowOptions.StateKey` 持久化窗口与面板宽度
- [ ] `ui/golden` 视觉回归 + 长对话性能基准
- 门禁：三条 UI 行为测试 + 一次 200 轮对话的 p95 帧耗时 < 16ms

**总门禁**：`gofmt -l` 空、`go vet ./...` 零告警、`go test ./... -count=1` 全绿、`-race ./internal/...` 全绿、`yy.exe --version` 与 `mygo.json` 版本一致。

---

## 11. 未验证项

1. **GUI 未启动**：构建成功但未实跑窗口；拖拽分栏、审批弹窗、终端、WebView 均未人验。
2. **测试未执行**：347 个测试函数只统计未运行（本机无模型 endpoint/key，且 `-race` 需 gcc/clang 环境）。
3. **安全风险未复现**：junction 逃逸、home 回落、hooks 后门均为静态推断，未构造 PoC。
4. **中文 token 低估幅度未量化**：`runes/4` 与真实 tokenizer 的偏差未用样本测量。
5. **更新链路未跑**：Ed25519 签名与回滚只在代码/文档层确认，未执行 `release.cmd`。
6. **未对比 v1.0.0-beta.13 的 MyGo API 变更**：`ui.Split` 等调用是否与最新 beta 有破坏性差异未核。
7. **调研期间仓库被编辑**：文档子调研发现 22:2x 有未提交改动；本报告落笔时 `git status` 已干净（HEAD `6080193`），但行号以该 HEAD 为准。

---

## 附录 A：关键文件行号索引

| 事实 | 坐标 |
|---|---|
| 入口四形态分流 | `internal/app/entry.go:39-129` |
| headless 契约 | `internal/app/headless.go:43-122,155-307` |
| agent 装配（模型/中间件/工具） | `internal/app/agent.go:73-143,283-449` |
| 工具 schema 与顺序 | `internal/app/agent.go:311-449`、`tools_schema_test.go:18-23` |
| 审批判定 | `internal/approval/approval.go:40-64`；模式 `mode.go:8-23` |
| 默认审批值 | `internal/app/config.go:264` |
| 红线集合 | `internal/policy/policy.go:87-147`；仅 bash/ssh `:50-53,163-166` |
| 沙箱路径判定 | `internal/sandbox/sandbox.go:94-127` |
| 默认工作区回落 | `internal/app/panel.go:115-121` |
| 模型编辑采纳 | `internal/transcript/store.go:482-518` |
| last_good 回滚 | `internal/transcript/store.go:344-371`、`agent.go:794-808` |
| 崩溃修复 | `internal/session/repair.go:34-177` |
| 快照与撤销 | `internal/snapshot/snapshot.go:25-46,168-255` |
| 压缩触发与策略 | `internal/compact/compact.go:119-145,33-48` |
| 提示词与 context 块 | `internal/prompt/prompt.go:28-123`、`context.go:45-59` |
| hooks 执行点 | `internal/hooks/hooks.go:19-32`、`agent.go:539,750,829` |
| MCP 传输与映射 | `internal/mcp/client.go:243-348`、`app/mcptools.go:72-88` |
| 更新实现 | `internal/app/update.go:33-178`、`mygo.json:9-13` |
| `~/.yy` 布局 | `internal/yyhome/yyhome.go:14-95` |
| 发布链 | `release.cmd:24-112`、`.github/workflows/release.yml:3-59` |

## 附录 B：一句话总结

**yy 用 36.8k 行把"FreeHand 的上下文所有权 + TestStudio 的安全内核 + MyGo 的原生 UI"拼成了一个能签名更新的单 exe；它现在最该做的不是加功能，而是把三处默认值（auto 免问、路径沙箱、home 回落）改掉。**