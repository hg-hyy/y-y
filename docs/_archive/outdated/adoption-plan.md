# yy 借鉴方案：从 Pi / ConeCode / FreeHand / cove 取什么，怎么落

- 性质：**决策 + 设计文档**，不改源码
- 输入：`mygo-research.md`、`harness.md`、`pi-research.md`、`conecode-research.md`、`audit-report.md`、`internal-app-optimization.md`、`sandbox-rules-design.md`
- 证据分级：【实测】本机跑出来的；【源码】读到的代码；【自述】项目文档；【推断】按结构推演
- 缺陷编号沿用 `audit-report.md` 的 N1–N12，包结构沿用 `internal-app-optimization.md` 的 `kit/runtime/ui/platform/app`

---

## 0. 摘要

**一句话：yy 该借的不是"功能"，而是三件"可验证性"——可验证的路径、可验证的权限、可验证的完成。**

| 借 | 出处 | 解决的问题 | yy 现状 |
|---|---|---|---|
| **声明式工具装载**（可执行集合 ≠ 模型可见集合） | Pi `agent-loop.ts:342` | 动态工具/计划模式/MCP 延迟连接 | 工具集一次装配，plan 靠"拒绝调用" |
| **目标冻结 + 外部验证级联** | ConeCode `rsiVerify.ts` / `RSI_TECHNICAL_REPORT.md` §3–5 | "agent 说做完了"不可验收 | 只有 snapshot，没有"完成"的客观定义 |
| **回滚点只在被接受后更新 + 正向存在性证明** | FreeHand `last_good`；ConeCode `rsiBridge.ts` | 回滚误删、坏上下文污染回滚点 | `snapshot.restore` 无条件信任 meta（N1） |

**明确不借**：Pi 的"无审批无沙箱"、ConeCode 的"UI 单层审批"、任何"插件跑主进程"。

**优先级（与审计编号对齐）**

| 阶段 | 内容 | 对应缺陷 |
|---|---|---|
| P0 | 元数据可信化 + 能力级审批 | N1、N2、N3 |
| P1 | run 身份与会话锁；MCP serve 收口 | N6、N7、N5 |
| P2 | 工具契约与声明式装载；脚本折叠工具 | N11、token 成本 |
| P3 | 目标冻结与验证级联；本地 IPC 鉴权；伴生端 | — |

---

## 1. 口径与权威边界

同一主题只留一份权威文档，本方案**只做取用决策**，不重述机制细节：

| 主题 | 权威文档 | 本方案的角色 |
|---|---|---|
| MyGo 能力与生态满足度 | `mygo-research.md` | 引用结论，不重复论证 |
| harness 设计谱系（AF-Go / FreeHand） | `harness.md` | 引用，不重复对照 |
| Pi 的机制与证据 | `pi-research.md` | 取机制，标注出处行号 |
| ConeCode 的机制与安全教训 | `conecode-research.md` | 取"该借的"与"该避免的" |
| yy 的安全缺陷与门禁 | `audit-report.md` | 唯一缺陷编号来源（N1–N12） |
| yy 的包结构目标 | `internal-app-optimization.md` | 唯一包名/依赖方向来源 |
| 规则表模型 | `sandbox-rules-design.md` | 直接复用其 Floor/User/Preset 三层 |

> 漂移风险：`sandbox-rules-design.md` 的规则表与本方案 §3.2 是同一机制的两层（规则表达 vs 能力推导）。实现时以本方案的能力分类为准，路径表仍以该文档为准。

---

## 2. 借鉴矩阵

| # | 机制 | 出处 | yy 缺口 | 关联缺陷 | 规模（生产行 / 测试） | 优先级 |
|---|---|---|---|---|---:|---|
| M1 | 元数据封印 + 正向存在性回滚 | Pi `p4/local-pipe.ts`、ConeCode `rsiBridge.ts` | meta 被当可信路径；恢复无条件用 `Root` | N1 | ~600 / 30 | **P0** |
| M2 | 能力级审批（capability × path × op） | ConeCode 的反面教训 + WorkBuddy 规则模型 | 审批按工具名，漏 write/exec/meta/browser | N2、N3、N5 | ~900 / 60 | **P0** |
| M3 | run 身份 + 每会话执行体 + 会话锁 | Pi `p4/worker.ts`、`processLock` | 单 `a.cancel` 槽、running 双递减、GUI 长持锁 | N6、N7 | ~700 / 25 | P1 |
| M4 | 声明式工具装载（loadout delta） | Pi `agent-loop.ts:342` | 工具集固定；plan 靠拒绝 | N11 | ~400 / 20 | P2 |
| M5 | 脚本折叠工具（codemode 思路，goja） | Pi `docs/codemode.md` | 多工具大输出直接进上下文 | — | ~800 / 25 | P2 |
| M6 | 目标向量冻结 + 验证级联 | ConeCode `rsiVerify.ts`、`rsiReward.ts` | "完成"无客观定义 | — | ~700 / 35 | P3 |
| M7 | 管道名即锁 + 密钥证明 + 远程逐条审批 | Pi `local-pipe.ts`；ConeCode 远程 exec 直通的反面 | 本地 IPC 无鉴权；无伴生端 | — | ~500 / 20 | P3 |

**取舍原则**：先做"让现有功能变可信"的三件（M1–M3），再做"让 agent 更省/更准"的两件（M4–M5），最后做"新形态"（M6–M7）。理由：yy 已有 18 个工具、7 页设置、91 条红线，**边界不收敛时增加能力只会扩大攻击面**（审计 §7 已证明这一点）。

---

## 3. 模块设计

### 3.1 M1 元数据封印 + 正向存在性回滚（P0，修 N1）

**借什么**

- Pi 把"可验证的持久化身份"做成机制：daemon 二进制按 SHA-256 命名、启动前校验（`packages/env/docs/agent.md`）；p4 的 key 文件写在数据目录、客户端必须验 HMAC（`apps/p4/src/local-pipe.ts:1-60`）。
- ConeCode 的"正向存在性证明"：读返回 `null` 不等于文件不存在，必须 `stat` 明确 `false` 且父目录列表不含它，才允许记入 `absentPaths`，否则拒绝创建快照（`docs/rsi/RSI_TECHNICAL_REPORT.md` §4.2）。

**yy 的设计**

```go
// internal/trustpath：所有"持久化路径"的唯一入口
package trustpath

// Resolve 把 meta 里的路径限制在允许根内，并解析 junction/symlink 后的真实路径。
func Resolve(allowedRoot, p string) (string, error)

// Seal/Open 给 meta 加 HMAC（密钥由 platform 层用 DPAPI/CNG 提供）。
func Seal(key []byte, v any) ([]byte, error)
func Open(key []byte, b []byte, v any) error
```

```go
// internal/snapshot：恢复必须先证明"要删的东西确实存在过"
type RestorePlan struct {
    Write  []FileWrite  // 写回快照内容
    Delete []string     // 只允许：快照记录过、且当前存在、且已确认不在新快照里
}

// Restore 在写入前逐项校验：target ∈ 会话工作区；target ∉ ~/.yy；不存在歧义。
func Restore(ws string, meta SealedMeta, fs FS) (Report, error)
```

三条硬规则：

1. **meta 里只存相对路径**；绝对路径只在"已 Resolve 且等于会话工作区根"时接受。
2. **`~/.yy` 是 floor deny**，写入/删除都拒绝，不依赖调用方是哪个工具（与 M2 共用同一个判定器）。
3. **删除前必须"正向存在"**：`Lstat` 成功且类型匹配；读失败一律视为"不确定"→ 中止本次恢复。

**验收门禁**

| 用例 | 期望 |
|---|---|
| 篡改 `meta.json` 的 `worktree` 指向 `Documents` | `/worktree off` 拒绝，且审计留痕 |
| 篡改快照 `root` + 清空 `files` | `/undo` 拒绝（不是"删空目录"） |
| meta 的 MAC 缺失/错误 | 拒绝，提示"元数据损坏"，不自动修复 |
| junction 指向 `~/.yy` 的写 | 拒绝（复用现有 `resolveReal`） |
| 正常 `/undo` / 失败回合回滚 | 行为不变（回归） |

---

### 3.2 M2 能力级审批（P0，修 N2/N3/N5）

**为什么不能只加规则**

ConeCode 的实证：它有 43 个工具、三种审批模式、默认"确认每一步"，但 `create_file`（任意绝对路径、自动应用）、`open_app`（`shell.openExternal`）、`download`（dest 任意）、`mcp_call`、`computer`、`page_eval` **全部绕过审批**（`conecode-research.md` §5 P0-1）。根因不是漏配，而是**审批模型按"工具名"建，而权限按"能力"生效**。

yy 当前更弱：默认模式 `Network` 只对"联网/危险/外部"询问，普通 `write_file`、`bash` 静默执行（`internal/approval/mode.go:28`、`approval.go:53-57`）。

**设计：能力由工具声明，裁决由策略做**

```go
package approval

type Capability uint8

const (
    CapFSRead Capability = 1 << iota
    CapFSWrite
    CapExec
    CapNet
    CapScreen   // 截屏/桌面控制
    CapCred     // 读凭据、改认证
    CapMeta     // 写 ~/.yy 元数据（永远 deny）
)

// 每个工具必须声明能力；未声明 = 编译期不允许注册。
type Tool interface {
    Name() string
    Caps() Capability
    // 可选：按参数细化（例如 bash 只有出现网络命令时才算 CapNet）
    CapsFor(args json.RawMessage) Capability
}
```

裁决顺序（替代现有"按工具名 + 命令文本"）：

```
1. CapMeta 或路径命中 floor        → Deny（任何模式，含 Unsafe）
2. 路径命中 user/preset 规则表      → 按规则 verdict
3. 默认：按能力 × 模式             → 见下表
4. 用户点击"允许"                  → 只放行本次（或按用户规则持久化）
```

| 能力 | Auto | Network（默认） | Always | Unsafe |
|---|---|---|---|---|
| CapFSRead（工作区内） | allow | allow | allow | allow |
| CapFSRead（工作区外） | ask | ask | ask | allow |
| **CapFSWrite** | **ask** | **ask** | **ask** | allow |
| CapExec | ask | ask | ask | allow |
| CapNet | allow | **ask** | ask | allow |
| CapScreen | ask | **ask** | ask | allow |
| **CapMeta** | **deny** | **deny** | **deny** | **deny** |
| 红线命中 | deny | deny | deny | deny |

> 关键改动：**默认模式不再"写文件静默执行"**。这是与 `sandbox-rules-design.md` 的 `default: ask` 对齐，也是修 N2 的前提——只要"写 `~/.yy`"在能力层被 deny，`cd ~/.yy; Set-Content`、`WriteAllText`、`curl -o`、junction 别名这些文本绕过全部失效。

**配套三件事**

1. **秘密源升级**：`~/.yy/{auth,config}.json` 纳入 `CapCred` 的读取源；API key 迁到 DPAPI（修 N3）。
2. **MCP 工具的默认能力**：外部 MCP server 的工具一律 `CapExec | CapNet`（保守），首次调用必须 ask；`yy mcp serve` 默认关闭（修 N5）。
3. **browser_eval**：`CapExec | CapNet`；`screenshot`/`computer`：`CapScreen`。

**验收门禁**

- 表驱动 ≥60 条：18 个工具 × 4 模式 × 3 类路径（工作区内 / 工作区外 / `~/.yy`）。
- N2 的 6 个绕过变体（`cd`+`Set-Content`、`WriteAllText`、`curl -o`、junction、`yy mcp add`、`write_file` 指向 `.yy`）全部 deny。
- `Network` 模式下，"写工作区文件"必须出现审批卡（行为变更，需在 UI 文案说明）。

---

### 3.3 M3 run 身份 + 会话锁（P1，修 N6/N7）

**借什么**

- Pi 的 run 身份不是"当前会话"，而是 `AbortController`：`ownsRun()` 每步校验，切换会话不得改写旧 run 的状态（`packages/coding-agent` 的 `chat.store.ts:2760` 一带的做法）。
- Pi p4 的 worker：**先取 `processLock` 再打开 store**；关闭超过 3 秒强制退出（`apps/p4/src/worker.ts:1-30`）。

**yy 的设计**

```go
// internal/runtime
type Run struct {
    ID     string
    ConvID string
    cancel context.CancelFunc
    done   chan struct{}
}

type Runs struct{ mu sync.Mutex; byConv map[string]*Run }

func (r *Runs) Start(convID string) (*Run, error) // 同会话并发 → ErrBusy
func (r *Runs) Cancel(convID string) bool          // 只停该会话
func (r *Runs) Owns(run *Run) bool
```

- 删除会话：`Cancel(convID)` → 等 `<-run.done` → 再删存储（顺序反了就是 N6）。
- `running` 计数只由 `Run.done` 的收尾递减一次；UI 只读投影。
- 会话锁：**打开会话不持锁，运行才持锁**；`yy -c` 用"只读打开 + 提示当前 GUI 在运行"。

**验收门禁**

| 用例 | 期望 |
|---|---|
| 两个会话并行发送，点 B 的停止 | 只停 B，A 仍在跑 |
| 删除"运行中的当前会话" | 先取消，`running` 归零，且只递减一次（`-race`） |
| GUI 打开会话时 `yy -c` 同会话 | 明确提示"正在被 GUI 使用"，不静默失败 |
| 100 次并发启停 | 无 panic、无负计数 |

---

### 3.4 M4 声明式工具装载（P2，修 N11）

**借什么**

Pi 的核心区分：`context.tools` 是"运行时能执行什么"，transcript 里的 system message 才是"模型以为能调用什么"；每轮用 `toolsAdded/toolsRemoved` 的 delta 声明变化（`agent-loop.ts:342 declareToolChanges`）。好处：中途换工具不破坏前缀缓存，也不会让模型对着已删除的工具乱调。

**yy 的设计**

```go
type Set struct {
    all        []tool.Tool   // 可执行
    declared   []tool.Tool   // 本轮声明给模型
    version    int
}

// 每轮请求前计算差异：
type Delta struct { Added, Removed []string }
func (s *Set) Loadout(planMode bool, mcpReady map[string]bool) Delta
```

- **Plan 模式改成"不声明写工具"**，执行层仍兜底拒绝（双保险，替代现在"声明了再拒绝"造成的无效轮次）。
- **MCP 延迟连接**：未就绪的 server 只声明 namespace 名，工具就绪后下一轮以 `Added` 出现。
- 在 `runtime` 构建请求时过滤 tools 列表（AF-Go 的工具集按 run 传入，逐轮构建即可）【源码 + 推断：需 spike 确认 AF-Go 允许每轮改工具列表而不重置会话】。

**验收门禁**

- 切到 plan 再切回：第二轮请求的 `tools` 字节前缀与第一轮一致（缓存友好）。
- 模型对"已移除工具"的调用率 < 2%（用 faux provider 跑 50 轮统计）。
- MCP server 连接完成的下一轮，工具出现在声明中且可直接调用。

---

### 3.5 M5 脚本折叠工具（P2）

**借什么**

Pi 的 `codemode`：模型写一段 JS，在 QuickJS 里并行调工具、过滤大结果，**只有脚本输出回上下文**（`docs/codemode.md`）。它把"20 次工具调用 + 20 段大输出"压成"1 次调用 + 1 段摘要"。

**yy 的形态（Go）**

- 运行时用 `goja`（纯 Go，无 CGO，符合 MyGo 的单二进制取向）建沙箱；**不承诺安全边界**（goja 无系统调用隔离，必须写明）。
- 暴露 `tools.read_file/list_dir/grep/web_fetch` 等只读子集 + `store/load`（跨调用，落会话目录）。
- 限制：内存 64MB、墙钟 30s、输出 32KB（超出留头尾）。
- 定位：**上下文折叠器**，不是新执行面；首版只开放只读工具。

```go
// internal/tools/script.go
type ScriptTool struct{ ReadOnly []tool.Tool }
func (s *ScriptTool) Caps() Capability { return CapFSRead | CapNet } // 继承子工具的最小集
```

**验收门禁**（用 faux provider 量化，不调真模型）

- 任务"扫描 20 个文件并汇总 TODO"：token 消耗降 ≥40%，工具轮次降 ≥50%。
- 脚本超时/超内存：返回结构化错误，不挂进程。
- 脚本内调 `write_file`：返回"该工具在脚本中不可用"。

---

### 3.6 M6 目标冻结 + 验证级联（P3）

**借什么（只借两件）**

1. **目标向量冻结**：ConeCode 把目标与 2–5 个指标写进 `GOAL_VECTOR.md`，用哈希在每轮前校验；改了就中止（`RSI_TECHNICAL_REPORT.md` §3.2）。
2. **验证级联 + 硬门控**：类型检查 → 定向测试 → 全量测试 → 冻结指标命令，首个非零即早停；未通过不得宣称完成（§5.1）。

**不借**：四模式 UI、Pareto 归档、DREAM 回放、自动 full-auto——yy 没有对应的评测基础设施，先借最小闭环。

**yy 的设计**

```jsonc
// <会话工作区>/.yy/goal.json（写一次，哈希存 ~/.yy/goals/<sid>.mac）
{
  "charter": "把 typecheck 错误降到 0，且不削弱测试",
  "metrics": [
    {"id": "tsc", "cmd": "go vet ./...", "dir": "lower", "baseline": 3, "floor": 0},
    {"id": "tests", "cmd": "go test ./... -count=1", "dir": "higher", "baseline": 0.82, "floor": 0.82}
  ],
  "nonGoals": ["不改 internal/app 之外的文件", "不删测试"]
}
```

- `yy goal run`：先跑基线 → 冻结 → 每轮改完跑级联 → 只有全部通过才允许 `finish`。
- 失败：回滚到 attempt 快照（复用现有 snapshot 机制）。
- 哈希不符：立刻中止并提示"目标被修改"。

**验收门禁**

- 手工改 `goal.json` 后继续 → 必须中止。
- 级联第二步失败 → 不再跑第三步（早停），且不产生"完成"消息。
- 成本上限（$0.5/次）触发 → 停止并报告已花费。

---

### 3.7 M7 本地 IPC 鉴权 + 伴生端（P3，可选）

**借什么**

Pi p4 的 Windows 方案值得整段抄：管道名 = socket 路径小写 SHA-256 前 32 位；**名字本身是锁**（首监听者持有，进程退出内核释放）；监听后写新密钥到数据目录，客户端发请求前服务器必须证明持有该密钥（HMAC + nonce + `timingSafeEqual`）。别的用户可以抢占造成 DoS，但无法冒充（`apps/p4/src/local-pipe.ts:1-20`）。

**yy 现状**：GUI 与 `yy -c` 之间只有文件锁；没有 IPC 鉴权概念。

**若做伴生端**：直接采用 ConeCode 的反面约束——

- 远程默认**只读镜像**（看进度、看审批卡）；
- 写操作必须"手机发起 → 桌面逐条确认"；
- token 不进 URL query；比较用 `subtle.ConstantTimeCompare`。

**验收门禁**

- 另一本地用户创建同名管道：yy 拒绝启动并给出明确错误（不静默降级）。
- 伪造客户端（无 key）：握手失败率 100%。
- 远程：未在桌面确认的写操作 0 次生效。

---

## 4. 落位：包与依赖

与 `internal-app-optimization.md` 的目标结构对齐（不新增横向依赖）：

| 模块 | 目标包 | 新增/修改 | 依赖约束 |
|---|---|---|---|
| M1 | `internal/trustpath`（新）+ `internal/snapshot`、`internal/session` | 新包 ~250 行；改 `snapshot.go`、`worktree.go`、`history.go` | trustpath 只依赖 `yyhome` + stdlib |
| M2 | `internal/approval`（扩）、`internal/policy`（收窄为"命令层第二防线"） | `approval/capability.go` 新增；`tools/*` 实现 `Caps()` | approval 不许 import tools（工具声明接口，由 runtime 注入） |
| M3 | `internal/runtime`（Phase 3 抽出时一并做） | `runtime/run.go`、`runtime/locks.go` | runtime → session/approval/tools |
| M4 | `internal/runtime` + `internal/tools` | `tools/set.go` | 不碰 ui |
| M5 | `internal/script`（新） | ~800 行 + goja 依赖 | 只依赖 tools 的只读接口 |
| M6 | `internal/goal`（新）+ `internal/snapshot` | ~700 行 | 只依赖 tools.exec 与 snapshot |
| M7 | `internal/platform/ipc`（新） | Windows 专用文件 + unix 占位 | 只依赖 yyhome |

**编译期断言**（与优化方案的 `archtest` 同一条）：

```go
// archtest: approval 不得 import internal/tools；runtime 不得 import ui/*
```

---

## 5. 路线图

### 阶段 0：先把门禁变绿（无功能变更）

| 项 | 动作 | 完成判据 |
|---|---|---|
| 0.1 | 修 `TestBackgroundTurnStopsTicker`：假模型改成"闸门式"（测试放行才继续），不用墙钟余量 | `-count=10` 稳定通过 |
| 0.2 | 加 `archtest`：包行数上限、依赖方向、**审批覆盖表**（每个 CapFSWrite/CapExec 工具必须在表里） | CI/本地 `go test ./internal/archtest` |
| 0.3 | 把审计 §3 的 12 条 N 项写成表驱动回归（先 red） | 12 条全 red 且可复现 |

### 阶段 1：P0 安全（M1 + M2）

- M1 先行（不动 UI）：`trustpath` + meta 封印 + 恢复计划。
- M2 随后：能力声明 → 策略裁决 → 审批卡接线。
- 收尾：API key 迁 DPAPI；`~/.yy/{auth,config}.json` 进秘密源；`yy mcp serve` 默认关闭。

**出口判据**：审计的 N1/N2/N3/N5 全部转为"已修复"，且 N2 的 6 个绕过变体全 deny。

### 阶段 2：P1 并发正确性（M3）

- 与 `internal/app` 的 Phase 3（抽 `runtime`）合并做，避免两次改同一批文件。
- 出口：N6/N7 关闭；`go test -race ./internal/runtime` 100 次无失败。

### 阶段 3：P2 效率与契约（M4 + M5）

- M4 先做（无新依赖），M5 后做（引 goja）。
- 出口：plan 模式无效轮次下降；脚本任务 token 降 ≥40%。

### 阶段 4：P3 新形态（M6 + M7）

- M6 面向"可验收自动修复"，先在 yy 自己仓库上 dogfood（与 ConeCode 的 `Update via ConeCode` 同思路，但必须走外部验证）。
- M7 只在确定做伴生端时启动。

### 总门禁（每阶段都必须满足）

```
gofmt -l cmd internal           → 空
go vet ./...                    → exit 0
go test ./... -count=1          → 全绿
go test ./internal/app -count=10 → 全绿
go build ./...                  → exit 0
审批覆盖表                      → 100% 工具声明能力
```

---

## 6. 不借鉴清单（含理由）

| 不借 | 出处 | 理由 |
|---|---|---|
| 无审批 + 无沙箱 | Pi | Pi 的用户定位是"能在容器里跑的人"，且文档反复声明不是边界；yy 面向终端用户 |
| UI 单层审批（按工具名） | ConeCode | 已被自身代码证伪：6 条等价权限通道绕过审批 |
| 渲染进程持有全量 fs/exec | ConeCode | yy 是原生壳，没理由复制这个单点 |
| Autopilot 改全局 fullAuto | ConeCode | 全局单例会波及其它会话；yy 若做，必须 run 级 |
| 扩展/插件跑主进程 | Pi / ConeCode | 装插件 = 交出一切；yy 若做插件，独立进程 + 能力清单 |
| 单文件 5,000 行 store | ConeCode | 新增工具的默认路径变成"直通"，这正是审批缺口的成因 |
| "弱模型不管上下文" | FreeHand | yy 面向多模型，必须有兜底压缩 |
| 会话 JSONL 树（整棵搬） | Pi | yy 已有 snapshot/turn 语义，搬树会重写 undo；只借"分支摘要"思想 |

---

## 7. 风险与未验证项

1. **未写代码**：本方案是设计，所有行数为估算（【推断】）。
2. **M4 依赖 AF-Go 的每轮工具集能力**：需一个 spike 确认"逐轮换 tools 不重置会话/不破坏缓存"，否则退化为"启动时按模式装配"。
3. **M5 的 goja 不是安全边界**：只能当折叠器；若模型能在脚本里触达写工具，等于绕过 M2，因此首版必须只读。
4. **M1 的密钥存储**：DPAPI 绑定当前用户；若 yy 支持多用户/漫游配置，需要额外设计（未验证）。
5. **M2 的行为变更会打断现有工作流**：`Network` 默认下写文件开始弹窗，需要一次性迁移提示 + "本会话允许"。
6. **M6 的指标解析**：`go test`/`go vet` 输出解析对多包、并行测试的鲁棒性未验证。
7. **数字均为目标值**：token 降 40%、无效轮次降 50% 是验收阈值，不是已测结果。

---

## 8. 附录：机制—证据索引

| 机制 | 证据位置 |
|---|---|
| 声明式工具装载 | `pi-research.md` §4.1；`packages/agent/src/agent-loop.ts:342` |
| 会话树 / 分支摘要 | `pi-research.md` §4.2；`packages/coding-agent/docs/session-format.md` |
| 每会话 worker + 进程锁 | `pi-research.md` §4.9；`apps/p4/src/worker.ts:1-40` |
| 管道名即锁 + HMAC 证明 | `pi-research.md` §4.10；`apps/p4/src/local-pipe.ts:1-60` |
| codemode 折叠 | `pi-research.md` §4.4；`packages/coding-agent/docs/codemode.md` |
| 正向存在性快照 | `conecode-research.md` §4.3；`docs/rsi/RSI_TECHNICAL_REPORT.md` §4.2 |
| 目标冻结 + 哈希 | 同上 §3.2；`rsiPersistence.ts:32` |
| 验证级联 + 早停 | 同上 §5.1；`rsiVerify.ts` |
| 奖励硬门控 | 同上 §5.2；`rsiReward.ts:52,126` |
| 审批缺口（反面） | `conecode-research.md` §5 P0-1；`chat.store.ts:3819/3861/3946/3961/4366` |
| 远程 exec 直通（反面） | 同上 §5 P0-2；`src/core/remote/bridge.ts:689` |
| last_good 语义 | `harness.md` §2.6；`FreeHand/src/freehand/runtime/agent.py:1009-1011` |
| 规则表三层 | `sandbox-rules-design.md` §2.2 |
| yy 缺陷编号 | `audit-report.md` §3（N1–N12） |
| yy 目标包结构 | `internal-app-optimization.md` §3 |