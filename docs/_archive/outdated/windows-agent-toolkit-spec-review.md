# 评审：windows-agent-toolkit-spec.md v0.3.0

> 评审对象：`windows-agent-toolkit-spec.md`（1336 行）
> 方式：逐节读全文 + 用脚本核对 op 枚举数量 + 本机验证 `Global\` 互斥量权限
> 结论口径：区分「结构性错误（必须重做）」「契约 bug（可直接改）」「目标缺口」

## 结论

**作为设计文档：8/10，明显高于同类 agent 工具规格的平均水平。**
上下文经济性（§5.7）、错误契约（hint/retryable）、验收清单（§10.2 的 22 条）这三块是真本事，不是凑字数。

**作为可开工的规格：6/10。**
问题不在细节缺失，而在三处结构：安全模型把"约束"交给了被约束者；`run` 是所有安全承诺的万能旁路；MCP 的审批粒度与工具切分冲突。

**作为安全边界：5/10。**
威胁模型（T1–T8）列得对，但缓解措施的落点错了——`capability` 放在请求体里由模型自带，等于门锁钥匙挂在门上。

一句话：**方向对、品味好，但这版不能直接开工；先修 3 个结构点、砍掉 40% 范围，再补契约。**

---

## 一、做得好的（不要改）

1. **工具少而正交**：9 个工具 + op 分派，比"一百个工具让模型选"务实得多。
2. **上下文在工具侧结算**（§5.7）：默认 `brief`、head-tail 截断、content-addressed artifact、`since` 增量、观察事实卡——这是全篇最有价值的部分，直接决定 agent 跑得久不久。
3. **错误面向自纠**：`code + hint + retryable`，且非 0 退出码不算工具失败（`run` 的语义分得很清）。
4. **边界诚实**：UAC 安全桌面、锁屏、DRM 明确"停下求人"，还写了"必须先 `OpenInputDesktop` 否则返回黑图"这种真踩过的坑。
5. **验收可测**：22 条断言大多能写成测试（尤其 1/4/7/17/21），比"功能正常运行稳定"强一个量级。

---

## 二、结构性问题（必须先解决，否则后面都是装饰）

### S1. capability 由被约束者自己携带 —— 信任边界反了

`ctx.capability` 是请求信封的一部分（:135, :1044）：

```json
"capability": { "ops": ["fs.*","uia.*"], "maxTier": "T2", "pathPrefixes": ["C:\\work"] }
```

模型自己组 JSON，就能自己填 `maxTier:"T4"`、`ops:["*"]`、`pathPrefixes:["C:\\"]`。规格说"由宿主签发"（:155）、"工具不得为自己签发"（:1060），但**协议里没有任何签名或来源证明**。这不是实现漏洞，是协议漏洞：被注入的模型完全可以重写这一段。

修法（二选一）：
- **宿主签名**：capability 带 `sig = HMAC(hostKey, canonical(cap))`，工具侧验签；模型看得到但改不了。
- **握手期建立**：MCP `initialize` 时由宿主下发一次，之后每次调用只带 `capabilityId`，工具侧查表；模型无法伪造新 id。

顺带：`pathPrefixes` 目前对 `run` 完全不起作用（见 S3），即使签名了也拦不住。

### S2. `intentRef` 不可验证 —— 工具看不到"当轮用户原话"

`:1077` 要求 `intentRef = sha256(当轮用户原话)`，"工具侧比对当前轮用户输入"。但工具只收到 stdio 上的 JSON-RPC，**没有任何渠道拿到用户原话**。模型可以哈希任意字符串，`E_INTENT_MISMATCH` 永远不会触发。

修法：由宿主在每轮把 `turnId + intentHash` 作为**签名元数据**注入（同样走握手或独立 notification），工具只验签+比对，不自己算。

### S3. `run` 是全部安全承诺的旁路

规格把"删除进回收站、写前检查点、路径前缀、tier 判定"都做在结构化工具里，但 `run` 一条命令全绕过去：

| 承诺 | 结构化路径 | `run` 的绕过 |
|---|---|---|
| 删除可恢复（§7.3） | `fs.delete` 强制 `FOF_ALLOWUNDO` | `Remove-Item -Recurse`、`del /s` 直接永久删 |
| 改前备份（§7.4） | `fs.write` 自动 checkpoint | `Set-Content`、`copy /y` 无检查点 |
| 路径限制 | `pathPrefixes` 校验 | 命令串里随便写 `C:\Windows\...` |
| 高危拦截 | denylist | 混淆后（`certutil`、`mshta`、`rundll32`、`& ([scriptblock]::Create(...))`）全部绕过 |

而 tier 判定对 `run` 只是"扫字符串"（:910-917），denylist 天生打不过编码与间接调用。**结论：只要 `run` 以现在的形态存在，§7 的大部分保证就是纸面的。**

更直接的矛盾：
- P1 说"所有进程执行只经 `run`，禁止各工具内部私开进程"（:54），但 `proc.process.start` 就是任意 `path + args` 起进程（:747），**直接违反 P1**。
- `run` 的 T0 白名单按前缀短路（:914 第 3 条先于第 6 条），`Get-ChildItem C:\ -Recurse | Remove-Item -Force` 以 `Get-` 开头 → 判 T0。这是提权级误判，不是边角 case。

修法（v1 必须）：
1. `run` 只保留 `mode:exec` + **二进制 allowlist**（winget/git/go/python/pwsh? 逐个列），数组传参，无 shell；
2. `mode:shell/script` 单列为 `T3` 且需显式 `ops:["run.shell"]` + 人工确认；
3. T0 白名单要求"无管道、无重定向、无 `;`/`&&`、无 `$()`"且命令在精确 allowlist；
4. 删掉 `proc.process.start`，并入 `run`。

### S4. 审计的"不可否认"不成立

`:983` / `:1123`：HMAC 密钥用 DPAPI `CurrentUser` 保管。**同一账户下的任何进程都能解出这把钥匙**，包括被注入的 agent 自己；它既是写日志的人，也是持钥匙的人。这叫 tamper-evident，不叫 non-repudiation。

另外三个洞：
- **尾部截断**：删掉最后 N 行，链仍然自洽。哈希链只防"改中间"，不防"砍尾巴"。
- **整段不写**：工具可以选择性不记录某一步，链照样连续。
- **并发写链**：`fs` 允许 4 并发（:1001），审计是单链（:982），`prevHash` 会竞态——除非所有 append 走单一 writer 串行队列，规格没写。
- 崩溃一致性：没提 `fsync` 顺序，断电后 prev 指针可能指向未落盘条目。

修法：
- 每次 run 结束把 `{headHash, entryCount}` 锚定到**工具管不到的地方**（注册表 + DPAPI machine scope、或远端/WORM）；
- 明确降级措辞：对外只说"tamper-evident + 可审计"，别写"不可否认"；
- 审计 append 强制单 writer + 每条 `FlushFileBuffers`（或批量 + 恢复日志）。

### S5. MCP 的审批粒度与工具切分冲突

MCP 客户端（Claude Desktop / Cursor）的权限提示是**按 tool** 给的，不按 op。`fs` 一个工具里同时有 `read`（T0）和 `delete(permanent)`（T4）（:102, :463-485），宿主只能"批准 fs"——等于批准删除。这与 §7.1 的分级在协议层对不上。

修法：按破坏性拆 `fs_read` / `fs_write` / `fs_delete`；`run` / `input` / `audit` 同理。工具数从 9 涨到 12–13，但审批才有意义。配合 MCP `annotations`（`readOnlyHint` / `destructiveHint`）让客户端自动放行只读。

### S6. 单实例锁 + stdio 多客户端 = 互相污染

`:45` 用 `Global\WinAgentKit` 做单实例，第二次启动"只做 IPC 转发"。
- 一台机器上同时开 Claude Desktop 和 Cursor 两个 MCP client 时，第二个的请求会被转发进第一个进程，**两个 run 的审计、artifact、checkpoint 混在一起**；
- `Global\` 跨会话：RDP + 控制台两个用户同时登录会撞名，第二个人转发到别人的管道（ACL 是当前用户，连不上，直接不可用）。

本机实测：Medium 完整性级别下创建 `Global\` 互斥量成功（不需要提权），所以不是权限问题，是**语义选错**。

修法：stdio 模式下**一 client 一进程**；真正的单实例只锁"actor 执行器"，用 per-session + per-user 的命名，队列化执行。

### S7. 双进程 reader/actor 与"单文件单实例"自相矛盾

`:1084` 画了 AppContainer reader + 有权限 actor 的双进程，但 §1.3（:44）说单文件单实例，§3 架构图（:67-87）里没有它，§10 阶段表（:1237-1241）也没有它。这是全文最大的"悬空设计"：要么删，要么写成 P2 并给接口（管道名、消息 schema、失败降级）。

而且它解决不了 S1——被注入的是**模型**，不是 reader 进程；reader 只负责把网页文本转成 JSON，模型照样能自己构造 capability。

---

## 三、契约与实现层 bug（可直接改，按严重度排）

| # | 问题 | 位置 | 后果 | 修法 |
|---|---|---|---|---|
| B1 | `allOf` 注入公共字段 + 工具 schema `additionalProperties:false` | :117, :397 | JSON Schema 语义下，`allOf` 各分支的 `additionalProperties` 只认本分支 `properties`，所有 `ctx.*` 都会被判"多余"→ 全部调用校验失败 | 生成期合并 properties；或顶层用 `unevaluatedProperties:false`（2020-12） |
| B2 | `$defs` 只在 §5.3 声明一次，各工具 schema 内没有 | :236, :536 | `#/$defs/Rect` 相对的是**工具 schema 根**，解析不到 → 引用失效 | 每个 schema 内联 `$defs`，或用绝对 `$id`（`winagentkit/defs#/$defs/Rect`） |
| B3 | `fs` 顶层 `required:["op","path"]`，但 copy/move/delete/zip 允许只给 `paths` | :461, :467 | 合法调用被 schema 拒；反之 `write` 不要求 `content`，非法调用又能过 | 按 op 用 `if/then` 或每 op 独立 schema |
| B4 | `dryRun`/`timeoutMs`/`elevate`/`maxBytes` 在 `ctx` 和 `args` 各有一份，默认值不同 | :147-155, :422, :827, :597 | `run` 120s vs ctx 60s、restore 默认 dryRun vs ctx false——优先级没定义，实现必然分叉 | 定死 `args > ctx > config > default`，并从 ctx 删重复项 |
| B5 | `evidence[]` 与 `artifacts[]` 是同一张表的两视图，但两个数组都回 | :167-173 | 大产物双写，直接违背 §5.7 的省 token 目标 | 只回 `artifacts[]`，evidence 用 `artifactId` 引用 |
| B6 | `data.<field>Truncated` 与顶层 `truncated` 两套截断声明 | :297, :353 | 实现各写一套，验收 13 无法统一 | 只保留顶层 `truncated`，字段级用同一结构 |
| B7 | `untrusted` 规则与真实返回冲突 | :216 vs :503, :605, :656 | 文件名/窗口标题/控件名按规则属 `filename`/`windowTitle`，但出现在结构化字段里，不在 `untrusted[]` | 规则改成"自由文本必须进 untrusted；结构化字段隐式不可信"并加 `tainted:true` 标记 |
| B8 | op 数量与总表不符 | :10, :102-109 | 声称"60 余个"，实际枚举 **96** 个（fs 18 非 19、win 13 非 12、uia 16 非 15、input 14 非 16、proc 16 非 14） | 改数字，或按语义 op 重新计数 |
| B9 | 检查点上限 5GB，但 recursive/>10MB 自动建 filecopy | :954, :959 | 删一个 50GB 目录会先复制 50GB；超限行为未定义 | 删除只靠回收站；checkpoint 只覆盖 overwrite/move，并设单次上限 + 超限拒绝 |
| B10 | `fs.write` 无原子写（temp+rename）与 `O_EXCL` | :501 | 崩溃留半文件，"证据"本身不可信 | 临时文件 + `MoveFileEx(REPLACE_EXISTING)`，`overwrite:false` 用 `CREATE_NEW` |
| B11 | 剪贴板恢复存在竞态 | :711 | `ctrl+v` 后立刻恢复，目标应用尚未读取 → 粘贴为空 | 等目标读取（轮询/延迟）或用 `IDataObject` 快照延迟恢复 |
| B12 | `input` 绝对坐标未提虚拟桌面归一化 | :697, :713 | 多屏（左侧屏负坐标）点击偏移或无效 | `SendInput` 绝对坐标按虚拟桌面 0–65535 归一化 + `MOUSEEVENTF_VIRTUALDESK` |
| B13 | `uia` 未使用 `IUIAutomationCacheRequest` | :615-651 | 跨进程逐属性读，慢 10–100×；大树直接超时 | 一次 cache 批量取 name/type/enabled/rect，再遍历 |
| B14 | `snapshot` 深度优先截断 + 300 节点默认 | :298, :634 | 第一个子树（如 Ribbon）吃掉全部配额，兄弟节点全丢 | 按层 BFS + 每层配额，或返回"地标节点 + 可展开指针" |
| B15 | `budget.approxTokens = bytes/3.2` 宣称 ±15% | :204 | 英文/JSON 偏差 -20%~+25%，代码更差；预算字段失真 | 按模型 tokenizer 实测校准，或标 `estimate:true` 且给区间 |
| B16 | `audit.restore` 一律 T3（需提权） | :805, :907 | 回滚用户目录里的文件也要 UAC，正常用法被劝退 | 按目标路径定级：用户目录 T2，系统目录 T3 |
| B17 | `proc.task.create runAsSystem:true` 仅 T3 | :767, :907 | 创建 SYSTEM 计划任务 = 管理员持久化，等于提权原语 | 提到 T4，双确认 + 不从 MCP 暴露 |
| B18 | `fs.acl` T3 可授权任意主体 | :515, :907 | 可把目录授权给 Everyone，等同于绕过后续所有路径限制 | 限制主体白名单（当前用户/Administrators），或 T4 |

---

## 四、目标与工具对不上（功能缺口）

| 目标（§1.1） | 现状 | 缺口 |
|---|---|---|
| **网页操作** | P1 完全没有浏览器通道；P2 只写"浏览器 CDP 通道"一句（:1241），无 op、无 schema；而 `uia` 对 Chrome 直接返回 `E_UIA_UNAVAILABLE`（:681） | 最常见的一类 computer-use 任务在 P1 不可用，P2 也没定义 |
| **Office 文档生成** | 只有 P2 的"Office COM"四个字（:1241） | 无工具、无验收；建议单列 `doc` 工具（docx/xlsx/pptx）或明确"走 run + python-docx"并给验证方式 |
| **OCR** | `capabilities.ocr`、P2 提到（:885, :1241） | 无 op、无 `shot` 的 OCR 参数，截图里的文字模型只能"看"，不能取结构化文本 |
| **故障排查** | 有 `proc` + `run(Get-WinEvent)` | 可用，但事件日志需要专门的解析与去重，否则一次返回几千条 |

这三条不是"以后再说"，是**验收时无法证明目标达成**。要么从 §1.1 删掉，要么给出最小可验收路径。

---

## 五、建议的 v1 范围（砍掉约 40%）

| 处置 | 内容 | 理由 |
|---|---|---|
| **保留** | `run`(exec + allowlist)、`fs`(read/write/list/stat/glob/search/delete→回收站)、`shot`、`win`(list/get/focus)、`uia`(snapshot/find/invoke/setValue/getValue/waitFor)、`input`(ref click/type/clipboard/key)、`proc.process`(list/get/kill)、`audit`(append/list/verify/checkpoint/restore)、`env`(profile/doctor) | 覆盖 90% 真实任务，验收可写 |
| **延后** | `fs.acl/link/zip/unzip/diff`、`proc.service/task`、`audit.replay/prune`、shadow 检查点、`--serve` HTTP、双进程 | 高危或低频，先把主干跑稳 |
| **删除** | `proc.process.start`、`run` 默认 shell、T4 over MCP | 与 P1/安全模型冲突 |

---

## 六、如果只改 3 处

1. **capability 改成宿主签名 + 握手期建立**（连带 `intentRef` 一起走签名元数据）。不改这条，§7.11 整套是自欺。
2. **`run` 收成 `exec + 二进制 allowlist`**，shell 单列 T3。不改这条，回收站/检查点/路径前缀三个承诺全部可绕。
3. **拆 `fs` 为 read/write/delete 三个工具，并修 B1/B2/B3**。不改这三条，规格无法通过自己的 schema 校验，也过不了宿主的权限提示。

## 七、验收清单建议补 5 条

23. 模型伪造 `capability`（改 `maxTier`/加 `ops`/放宽 `pathPrefixes`）→ `E_CAPABILITY_DENIED`，且无副作用。
24. `run("Get-ChildItem C:\\ -Recurse | Remove-Item -Force")` 不得判为 T0；`run("Remove-Item x")` 要么进回收站，要么被拒。
25. `run` 写 `pathPrefixes` 之外的路径 → 拒绝（当前必然失败）。
26. 审计尾部删除 N 行 → 可检测（`entryCount`/head 锚定不符）。
27. 两个 MCP 客户端并发 → 各自独立 run，审计不混。

---

## 附：本机验证记录

- `Global\QwenMutexProbe` 在 Medium 完整性级别、非提权进程下创建**成功** → 单实例本身不缺权限，问题是跨会话语义（S6）。
- op 枚举用脚本从文档中抽取计数：fs 18、win 13、uia 16、input 14、proc 16、audit 9、env 8，加 `run`/`shot` 各 1，合计 **96**，与"60 余个"不符（B8）。
- 其余结论基于文本与 JSON Schema / Win32 / UIA 的既定行为，未逐条写测试验证；标注为"推断"的部分欢迎反驳。