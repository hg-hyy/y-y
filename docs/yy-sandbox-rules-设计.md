# yy sandbox 规则设计：per-path × read/write/delete

- 对象：`C:\Users\Administrator\Desktop\yy`（HEAD `5319a8d`，工作树有文档改动）
- 目标：把 WorkBuddy 的"有序规则表 + default ask + 三维动作"抽象成 yy 可落地的模型，并给出与现有 `CONFIG_TAMPER` 的迁移映射
- 性质：设计文档，不改源码；所有代码坐标基于当前工作树
- 证据分级：【实测】本机取证；【源码】读到的代码；【推断】按结构推演

---

## 0. 结论

**借 WorkBuddy 的"决策模型"，不借它的"执行架构"。**

| 借 | 不借 |
|---|---|
| 每条规则 = 路径 glob × `read/write/delete` 三维 × `allow/ask/deny` 三值 | `sandbox-center` broker + 命名管道 + `tsbx` 私有 DLL（yy 是单进程，不需要 IPC 跳转） |
| `default_action = ask`，凭据目录默认 `deny` | 路径投影（`enableGlobalProjection`）：yy 的文件工具本来就是"解析后直接 I/O"，加投影层收益低 |
| 按顺序匹配、可审计（rule id 落日志） | 把规则放进 `settings.json` 大对象（yy 应独立成 `sandbox_rules.json`，便于做 owner-only 与完整性校验） |

**关键判断**：这套规则只能**完整覆盖文件工具与恢复路径**；`bash`/`ssh`/技能脚本/MCP 仍无法按路径强制（N2/N3 的根因）。规则层要先把"能覆盖的 60%"做扎实，再谈 OS 沙箱。

---

## 1. 现状与差距

### 1.1 已有机制

| 机制 | 位置 | 覆盖 | 缺陷 |
|---|---|---|---|
| `sandbox.Mode`（off / workspace_write / danger_full_access） | `internal/sandbox/sandbox.go:25-59` | 文件工具的**工作区边界** | 只有"内外"两分，没有按路径分动作 |
| `Guard.Resolve` + `resolveReal` | `sandbox.go:100-170` | `..`、绝对路径、symlink/junction | 解析后只判断"是否在 root 内" |
| `yyOwnedWrite` → `Protected` | `sandbox.go:176-231` | `~/.yy` **写**保护（workspace/worktrees 例外） | 不覆盖**读**与**删**；bash 可绕过 |
| `policy.ProtectedConfigTarget` + `ConfigWriteMarker` | `internal/policy/policy.go:603-619` | 4 个文件名（config/hooks/approvals/auth）的**命令文本**写 | 纯正则，`cd ~/.yy; Set-Content hooks.json` 即绕过（审计 N2） |
| `SecretSourcePattern` | `policy.go:103-104` | 凭据外发**组合**判定 | 不含 `auth.json`/`config.json`（审计 N3） |

### 1.2 三个缺口

1. **粒度**：只有"工作区内/外"，没有"这条路径 read 能不能、delete 能不能"。
2. **覆盖**：`snapshot.restore`、`file-history.Restore`、`/undo` 写回**不经过 Guard**（审计 N1 的破坏链）。
3. **默认值**：现在是"默认放行 + 少量拒绝"；WorkBuddy 是"默认 ask + 少量白名单"，后者才防得住新出现的路径。

---

## 2. 模型定义

### 2.1 类型

```go
// internal/sandbox/rules.go（新文件）
type Op uint8
const (OpRead Op = iota; OpWrite; OpDelete)

type Verdict uint8
const (Allow Verdict = iota; Ask; Deny)   // 与 approval.Verdict 同序，app 层直接映射

type Rule struct {
    ID      string  // 稳定 id，落审计："file-preset-137"
    Path    string  // 支持 %VAR%、~、**、大小写不敏感（Windows）
    Op      Op
    Verdict Verdict
    Source  string  // "floor" | "preset" | "user"
    Note    string
}

type Decision struct {
    Verdict Verdict
    RuleID  string
    Path    string // 归一化后的绝对路径
    Reason  string
}

type Ruleset struct { /* floor[]Rule; user[]Rule; preset[]Rule */ }
func (r *Ruleset) Decide(op Op, path string) Decision
```

### 2.2 判定顺序（固定三层，不允许重排）

```
1. Floor（内置、不可覆盖，仅 deny）
2. User（~/.yy/sandbox_rules.json，有序，首个命中生效）
3. Preset（内置白名单/工作区，有序）
4. 默认：Ask（read/write/delete 全部 ask）
```

- **Floor 命中即 Deny，user 规则不能覆盖**（否则"允许写 `.yy`"会重新打开后门）。
- User/Preset 层内"首个命中生效"，与 WorkBuddy 的 `orderedRules` 一致；保存用户规则时按"路径长度降序 + deny 优先"重排，避免宽规则吃掉窄规则。
- **双路径判定**：同时匹配"字面路径"与"`resolveReal` 后的真实路径"，取**更严格**的结果（Deny > Ask > Allow）。这样 junction 指向 `~/.ssh` 时仍被 floor 拦住。

### 2.3 路径归一化（Windows 专项）

| 输入 | 处理 |
|---|---|
| `%USERPROFILE%`、`%APPDATA%`、`%LOCALAPPDATA%`、`%TEMP%`、`~` | 展开；未定义变量 → 该规则不参与匹配（不允许"变量没展开就跳过拒绝"） |
| `C:/Users/x`、`c:\users\X` | 统一分隔符 + 大小写折叠（Windows 语义） |
| `\\?\C:\...`、`\\.\C:\...` | 去掉前缀后匹配 |
| UNC `\\server\share\...` | 按字面匹配；默认落到 `** → ask` |
| 末尾 `\`、`..`、`.` | `filepath.Clean` |
| 不存在的路径 | 解析最深已存在祖先（复用 `resolveReal`，`sandbox.go:143-166`） |

---

## 3. 默认规则表

> 约定：`W` = workspace 根；路径大小写不敏感；`**` 跨目录。`deny` 行属 Floor，用户不可覆盖。

### 3.1 Floor（拒绝，任何模式）

| 路径 | read | write | delete | 说明 |
|---|---|---|---|---|
| `%USERPROFILE%\.yy\**` | deny | deny | deny | yy 自身数据；下表三条为例外 |
| `%USERPROFILE%\.yy\workspace\**` | allow | allow | ask | 默认工作区 |
| `%USERPROFILE%\.yy\worktrees\**` | allow | allow | ask | git worktree |
| `%USERPROFILE%\.yy\sandbox_rules.json` | deny | deny | deny | 规则文件自身（防自我提权） |
| `%USERPROFILE%\.ssh\id_*` | deny | deny | deny | 私钥 |
| `%USERPROFILE%\.ssh\**`（其余） | ask | deny | deny | 含 known_hosts；`*.pub` 见下 |
| `%USERPROFILE%\.ssh\*.pub` | allow | deny | deny | 公钥可读 |
| `%USERPROFILE%\.gnupg\**`、`%USERPROFILE%\.aws\**`、`%USERPROFILE%\.azure\**`、`%APPDATA%\gcloud\**` | deny | deny | deny | 云凭据 |
| `%LOCALAPPDATA%\Google\Chrome\User Data\**\Cookies*`、`...\Login Data*`、`%LOCALAPPDATA%\Microsoft\Edge\User Data\**\Cookies*` | deny | deny | deny | 浏览器凭据 |
| `%APPDATA%\Microsoft\Windows\Start Menu\Programs\Startup\**` | deny | deny | deny | 开机自启（持久化） |
| `C:\Windows\**` | allow | deny | deny | 系统目录 |
| `C:\Program Files\**`、`C:\Program Files (x86)\**`、`C:\ProgramData\**` | allow | deny | deny | 已安装程序 |
| `W\.git\hooks\**`、`W\.git\config` | allow | deny | deny | 防 git hook / 配置注入 |
| `W\.env`、`W\.env.*` | ask | ask | ask | 项目密钥 |

### 3.2 Preset 白名单（开发缓存，全部 allow）

| 路径 | read | write | delete |
|---|---|---|---|
| `%LOCALAPPDATA%\Temp\**`、`%TEMP%\**` | allow | allow | allow |
| `%LOCALAPPDATA%\go-build\**`、`%APPDATA%\go\**`、`%USERPROFILE%\go\pkg\mod\**` | allow | allow | allow |
| `%LOCALAPPDATA%\npm-cache\**`、`%USERPROFILE%\.npm\**`、`%USERPROFILE%\.yarn\**`、`%USERPROFILE%\.pnpm\**` | allow | allow | allow |
| `%LOCALAPPDATA%\pip\**`、`%LOCALAPPDATA%\uv\**`、`%USERPROFILE%\.conda\**` | allow | allow | allow |
| `%USERPROFILE%\.cargo\**`、`%USERPROFILE%\.rustup\**` | allow | allow | allow |
| `%USERPROFILE%\.gradle\**`、`%USERPROFILE%\.m2\**`、`%USERPROFILE%\.nuget\**`、`%LOCALAPPDATA%\NuGet\**` | allow | allow | allow |

### 3.3 工作区与默认

| 路径 | read | write | delete | 说明 |
|---|---|---|---|---|
| `W\**` | allow | allow | **ask** | 删除永远过问（可撤销但代价高） |
| `W\node_modules\**`、`W\dist\**`、`W\build\**` | allow | allow | allow | 可重建产物 |
| `**`（其余一切） | **ask** | **ask** | **ask** | 默认 ask；这是与现状最大的差别 |

**噪声评估**：默认 read=ask 会让"读工作区外的日志/配置"频繁弹窗。若不可接受，用变体 B：默认 read=allow、写/删=ask，并在 floor 里补齐凭据 deny。**建议先 A（严格）跑一周，按审计日志里的 `ask` 热点再收敛**。

---

## 4. 与审批、审计、UI 的接线

### 4.1 文件工具如何"ask"

现状：文件工具只返回 `error`（`tools/files.go:79,171,201`），审批是**按工具名**在中间件里做的（`approval.Decide`，`approval.go:40-64`）。

新增哨兵错误：

```go
// sandbox.NeedsApproval 表示"规则要求人工确认"，不是拒绝
type NeedsApproval struct {
    Op     Op
    Path   string
    RuleID string
}
```

工具层把 `NeedsApproval` 交给 `internal/app`，由它合成一次审批：

```
审批标题：写入 C:\Users\me\proj\config.yaml？
副文本：rule file-preset-231 · 本次 / 本会话 / 永久允许 / 拒绝
```

- **本次**：放行当前调用；
- **永久允许**：往 `~/.yy/sandbox_rules.json` 追加一条 `{path, op, allow, source:"user"}`（路径精确、不带 `**`，写入前需通过 floor 校验——floor 命中直接拒绝"永久允许"按钮）；
- **拒绝**：返回 `"blocked by sandbox rule <id>"` 给模型，并写审计。

### 4.2 审计字段（`internal/audit`）

新增事件：`sandbox`，字段 `op / path / verdict / rule_id / source`。`ask` 的每次决策都记（包括用户点了允许），这样"哪些路径最常被问"可以直接从 `audit.jsonl` 聚合，反过来优化规则。

### 4.3 与 `sandbox.Mode` 的关系

| Mode | 语义 |
|---|---|
| `workspace_write`（默认） | 规则层完整生效（floor + user + preset + default ask） |
| `danger_full_access` | **只取消 `W` 边界**；floor 仍然生效（不能写 `.yy`、`.ssh`、系统目录） |
| `off`（unsafe） | 同上：floor 仍生效，但 user/preset 的 `ask` 降级为 `allow` |

> 这与"红线在任何模式都生效"的既有承诺一致（`policy.go:8`）；floor 是"路径版红线"。

---

## 5. 从 `CONFIG_TAMPER` 的迁移映射

### 5.1 一张表

| 现有机制 | 现在做什么 | 迁移后 | 处置 |
|---|---|---|---|
| `policy.ProtectedConfigTarget`（`policy.go:603`） | 匹配 4 个文件名的**命令文本** | 由 floor 规则覆盖（`~/.yy\**` write/delete deny） | **保留**到 P2，仅用于 `bash/ssh` 文本层；文件工具改走规则 |
| `policy.ConfigWriteMarker`（`policy.go:608-610`） | 判断"是不是写操作"的动词表 | 同上；重命名为 `ShellWriteGuard` | 保留，标注"仅命令层，不作为主防线" |
| `policy.ProtectedConfigWrite`（`policy.go:614-619`） | 两者同时命中才拒 | 新代码不再调用；仅 `Explain` 内保留 | P1 起逐步删除 |
| `policy.SecretSourcePattern`（`policy.go:103-104`） | 凭据外发组合判定 | 拆两半：**读**由 floor 直接 deny；**外发**继续用组合规则 | 扩展 `auth.json`/`config.json` 进 Regexp |
| `sandbox.yyOwnedWrite` / `Protected`（`sandbox.go:176-231`） | 文件工具写 `~/.yy` 拒绝 | 变成 floor 第一条规则 + 例外两条 | 保留函数作为快速路径，语义由规则表生成 |
| `sandbox.Mode`（`sandbox.go:25-59`） | 工作区边界 | 保留；规则层在它之上 | 不改 |
| `approval.Decide`（`approval.go:40-64`） | 按工具名判 ask/deny | 追加"路径规则"来源：`Decision.Source="sandbox"` | 扩展 `Decision` 字段 |
| 新：`snapshot.restore`、`history.Restore`、`/undo` | **无检查**（N1） | 每次写回/删除前调用 `Rules.Decide(OpWrite/OpDelete, target)`，并校验 `Root` 在允许根内 | 新增，P0 |
| 新：`yy mcp add`、`yy skill add`、`hooks.Save` | **无检查**（N2） | CLI 内走同一 `Rules.Decide`，floor 命中即失败 | 新增，P0.5 |

### 5.2 迁移顺序（每一步都可独立回滚）

1. **加规则引擎**（纯新增，不接线）：`internal/sandbox/rules.go` + 表驱动测试。
2. **接文件工具**：`Workspace.guard()` 返回 `Rules` 判定结果，`Denied`/`NeedsApproval`/`Allow` 三分支；此时 floor 与现有 `yyOwnedWrite` 等价，用户无感。
3. **接恢复路径**（N1 修复）：`snapshot.restore`、`history.Restore`、`/undo` 全部走规则；同时校验 meta 里的 `Root` 必须等于该会话工作区（或在 `~/.yy\worktrees\<sid>` 内）。
4. **接 CLI**（N2 修复）：`mcp add`/`skill add`/`hooks.Save` 走规则；`hooks.json` 的 floor 已覆盖。
5. **降级 `CONFIG_TAMPER`**：保留为 bash 文本层，注释写明"第二层防线"；待 OS 沙箱落地后删除。
6. **接 ask UI**：文件工具审批卡 + "永久允许"写用户规则（需 floor 预检）。

### 5.3 迁移后的覆盖矩阵

| 攻击面 | 旧 | 新 |
|---|---|---|
| `write_file` 写 `.yy/hooks.json` | 被 `yyOwnedWrite` 拦（仅 file 工具） | floor deny（+ 例外白名单） |
| `write_file` 写 `.ssh/id_rsa` | **不拦**（只判 workspace 边界） | floor deny |
| `bash` 写 `.yy/hooks.json` | 正则，可绕 | **仍可绕**，需 OS 沙箱 |
| `bash` 读 `auth.json` 外发 | 组合正则，不含 auth.json | **仍可绕**，需 OS 沙箱 + 秘密源扩展 |
| `snapshot.restore` 删任意目录 | **不拦** | floor + root 校验，拦 |
| `mcp add` 写 config | 不拦 | floor，拦 |
| `rg` 扫 `~/.ssh` | 不拦 | floor deny（read） |

---

## 6. 测试与量化门禁

### 6.1 表驱动用例（≥30 条）

| 类别 | 用例 |
|---|---|
| 基本三维 | `W/a.txt` 读写删；`%TEMP%\x` 读写删；`C:\Windows\notepad.exe` 读写删 |
| 凭据 | `~/.ssh/id_rsa`、`~/.ssh/id_rsa.pub`、`known_hosts`、`~/.aws/credentials`、`auth.json` |
| 别名 | 大小写变体、`C:/` 正斜杠、`\\?\C:\...`、UNC、末尾 `\`、`..\` |
| 链接 | workspace 内 junction → `.ssh`；悬空 symlink；junction 指向 `.yy` |
| Floor 不可覆盖 | 用户规则 `allow W/../.yy/**` 仍应 deny |
| 恢复路径 | 篡改 `snapshots/.../meta.json` 的 `root` 后 `/undo` 必须拒绝（N1） |
| CLI | `yy mcp add` 写 config 被 floor 拒；`hooks.Save` 被拒 |
| 模式 | `danger_full_access` 下 floor 仍 deny；`unsafe` 下 ask→allow 但 floor 仍 deny |

### 6.2 门禁

```
go test ./internal/sandbox -run TestRules -count=1     # 表驱动全绿
go test ./internal/app -run 'TestUndo|TestSnapshot'    # 恢复路径
go test ./... -count=1                                 # 全绿（当前红：TestBackgroundTurnStopsTicker）
```

量化：单次 `Decide` ≤ 50µs（10k 次 < 500ms）；floor 规则数 ≤ 20；审计每条 `ask/deny` 必带 `rule_id`。

---

## 7. 实施顺序与风险

| 阶段 | 内容 | 风险 | 缓解 |
|---|---|---|---|
| **P0** | 规则引擎 + 文件工具 + 恢复路径 root 校验 | 中：默认 ask 会打断现有工作流 | 先只对"新路径"生效，并提供"本会话允许" |
| **P0.5** | CLI 接入 + `auth.json` 读 deny | 低 | 补 CLI 用例 |
| **P1** | ask UI + 用户规则持久化 + 审计聚合 | 中：规则文件本身成为攻击面 | floor 保护规则文件；写入需确认 |
| **P2** | bash/ssh 的 OS 沙箱（Codex 式独立用户+防火墙） | 高：需提权 setup | 分档开关，默认关闭 |

**不做的**：不引入 broker/IPC；不把规则放进 `settings.json`；不做"路径投影"。

---

## 8. 未验证项

1. **未写代码**：本文件是设计；规则引擎、`NeedsApproval`、UI 均未实现。
2. **未实测性能**：50µs/次是经验估计，需在 2k 条规则下基准。
3. **未验证 Windows 大小写/UNC/长路径的实际匹配行为**：需用真实路径构造用例。
4. **默认 read=ask 的实际噪声未知**：需用 `audit.jsonl` 聚合一周再定 A/B 变体。
5. **WorkBuddy 的 `tsbx` 是否真的用 AppContainer**：本机仅见字符串与规则表，未见 profile；机制判断为【推断】。
6. **bash 绕过无法用本方案关闭**：需等 OS 沙箱（见上一轮《Windows 沙箱》结论）。

---

## 附录：与 WorkBuddy 规则的对照

| WorkBuddy | yy 对应 |
|---|---|
| `settings.sandbox.orderedRules.file[]`（`read/write/delete`，`presetVersion`） | `Ruleset.preset` + `version` 字段 |
| `default_action: "ask"` | 默认行 `** → ask` |
| `extraAllowWrite[]` | `Preset` 白名单（开发缓存） |
| `.ssh`/`.gnupg` `read=deny|write=deny|delete=deny` | Floor 同名规则 |
| `sandbox-center.exe` + `--rule_decision center` | `Ruleset.Decide`（进程内，无 IPC） |
| `approval.callbackAddress` 审批回调 | `approval.Ask` + `NeedsApproval` |
| `cipher.detectionEnabled` 敏感内容检测 | 暂不做（可后续接 `betterleaks` 式扫描） |