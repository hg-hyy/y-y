# docs 治理方案 v2：借鉴 TestStudio 文档门禁 + yy 文档整理（2026-12-18）

> 实测口径：`C:\Users\Administrator\Desktop\yy\docs` 整理前 **23 篇顶层 md / 10,463 行 / 1.05 MB**，其中 git 跟踪 9 篇、未跟踪 14 篇；参照对象 `C:\Users\Administrator\Desktop\TestStudio\docs`（`master` `f271b83c`，顶层 84 篇 md，`registry.json` 83 条 + `verify-docs-registry` 门禁 D0–D7）。
> 证据分级：`【实测】`本次命令/统计结果；`【源码】`读过实现；`【推断】`结构推理。

---

## 0. 结论

1. **TestStudio 的文档门禁值得整套借鉴，且比"给每篇加 YAML 状态头"更省事**：它把元数据集中到一个 `docs/registry.json`（单一真源），README 只做人读视图，CI 用 8 条检查（D0–D7）同时抓"注册了但文件没了"和"文件在但没注册"。yy 原 v1 方案的"每篇 8 行 front matter"会产生 20+ 处重复元数据，v2 改为 **registry.json + 可选 front matter**。【实测】
2. **TestStudio 文档里对 yy 真正有用的只有 14 篇（已复制到 `docs/reference/teststudio/`）**：集中在评测指标、技能体系、上下文压缩、工具边界、注入防护、CLI 约定六类；其余 70 篇是 TestStudio 自身的产品/架构/运维文档，或与 yy 已有调研重复。【实测】
3. **yy 的 23 篇处置**：保留 **19 篇**（其中 `active` 6、`implemented` 2、`reference` 10、`log` 1），**合并删 1 篇**（原 `yy-vs-TestStudio-agent-对比.md` 独有内容并入 `2026-12-24-yy-vs-teststudio-agent-compare.md` §19），**归档 3 篇**（原 `yy-调研报告.md`、`Rethinking-Claude-Code-best-practices.md`、`agent-上下文.md`）。整理后：顶层 19 篇 + `reference/` 15 篇（14 篇 TestStudio 冻结参考 + 1 篇 README）+ `_archive/` 3 篇 + `README.md` + `registry.json`（33 条）。【实测】
4. **全部文档名统一为英文 kebab-case、按内容定名**（§5.1）：19 篇顶层文档全部改名（`yy-审计报告.md` → `_archive/implemented/audit-report.md` 等），`_archive/` 3 篇、`reference/teststudio/` 2 篇含中文的文件名同步改英文；外部来源的原文件名记在 `reference/README.md` 与 registry `note`。【实测】
5. **门禁落地在 `internal/archtest/docs_test.go`**：P1 上 D0–D7 + D12（文件名格式，仿 TestStudio 的 8 条并补一条 yy 自己的命名门禁，零新依赖）；P2 再加 D8（同 topic 至多 1 篇 active + `as_of` 可解析）、D9（相对链接存在）、D11（`generated/facts.md` 与现算一致）；P3 加 D10（`log` 只追加）。【推断】
6. **数字漂移靠 `docs/generated/facts.md` 生成器根治**，不靠人记。文档里写"见 `generated/facts.md#tools`"，不再手写"35 个工具 / 712 个 Test*"。【推断】

---

## 1. yy docs 现状实测（整理前）

### 1.1 五种漂移（带证据）

| 形态 | 证据 | 后果 |
|---|---|---|
| **归属漂移** | `git ls-files docs` = 9 篇；`git status` 未跟踪 14 篇（全部调研报告、两篇对比、审计、借鉴、评测集设计、sandbox 设计、`agent-上下文`、`Rethinking-*`） | 没有 git 历史，门禁也看不见 |
| **时间漂移** | `2026-12-24-handover.md:3` 写"更新：2026-12-17"，正文已到 §37（2026-12-18）；`2026-12-17-roadmap.md:4` 基线写 `834ef7d`，实际 HEAD `a1f1376` | 读者按头部判断"这份是最新的" |
| **数字漂移** | `2026-12-24-handover.md:14-15` 写"64 个生产文件 / 116 个测试文件 / 497 个测试函数"，实测 **181 生产文件 / 160 测试文件 / 712 个 `Test*`**；`2026-12-16-internal-app-optimization.md` 基线"50 文件 / 12,391 行"已过时（现 99 文件 / 20,898 行）；`_archive/yy-research-report-2026-12-16.md` 写"18 工具 / 62.6 MB"已被取代 | 同一事实多组数字并存 |
| **结论漂移** | 两篇同主题 agent 对比并存（原 `yy-vs-TestStudio-agent-差异比对.md` 577 行 / 原 `yy-vs-TestStudio-agent-对比.md` 361 行，合计 ~104 KB）；`_archive/yy-research-report-2026-12-16.md` 的结论已被 `2026-12-17-roadmap.md` 与 `_archive/outdated/adoption-plan.md` 取代 | 同一问题两个答案 |
| **孤岛漂移** | 整理前 9 篇零入链（除治理方案自身外：`Rethinking-*`、`agent-memory-context`、`agent-上下文`、`antigravity`、`claude-code-best-practice`、两篇对比、`adoption-plan`） | 写时没人看，改时没人知 |

正向事实：整理前相对链接 16 条、死链 0【实测】；说明"链接存在性"检查极便宜，可立刻上。

---

## 2. TestStudio 文档门禁拆解（参照对象）

| 组件 | 内容 | 可借鉴点 |
|---|---|---|
| `docs/registry.json` | 机器可读单一真源，数组元素 `{path, status, title, date}`；83 条（active 56 / implemented 15 / reference 8 / todo 4） | **元数据集中**：加状态只改一处，不用碰每篇正文 |
| `docs/README.md` | 人读视图：按状态分区 + 状态图例（🟢 当前有效 / ✅ 已实现 / 🟡 部分实现 / ⚪ 过期被取代 / 🔵 调研参考）+ 维护约定 | 图例 + 约定写在 README 顶部，新人先读 README |
| `verify-docs-registry`（`src/ChatModule/tools/verify-docs-registry/Program.cs`，161 行 C#） | D0 注册表可解析且条目 ≥ 60；D1 正向：注册 path 存在；D2 `status` ∈ 枚举；D3 `title` 非空；D4 无重复 path；D5 `_archive/` 不登记；D6 **反向**：`docs/*.md` 除 README 全部必须登记；D7 README 反引号文档名必须落到顶层或 `_archive/` 的文档 | **D6 反向检查**是关键：没有它，新文档永远是孤儿；**D7** 保证 README 不写幽灵文档 |
| 接入 | `src/ChatModule/tools/verify-all.sh:130` 调用 | 门禁挂在既有校验脚本里，不新建工具链 |
| 维护约定 | 新文档同步 registry + README；归档用 `git mv`；新 handover 把上一份移入 §6 | 归档保留历史，不做物理删除 |

**刻意不校验**：README 表格顺序与措辞（避免为了过门禁改文案）。

**yy 的差异**：yy 没有 C# 工具链，门禁应放进已有的 `internal/archtest`（已有 `TestProductionFileSize` / `TestPackageLineBudget` / `TestDependencyDirection`，预算只减不增的先例），用 Go 标准库实现。

---

## 3. 从 TestStudio 复制的 14 篇（`docs/reference/teststudio/`）

处理方式：只去 UTF-8 BOM、CRLF→LF，正文一字未改；索引见 `docs/reference/README.md`。两篇含中文的源文件按 §5.1 改英文名，原文件名记在 `reference/README.md` 与 registry `note`。

| 文档 | 行数 | 主题 | 对 yy 的用途 |
|---|---:|---|---|
| `agent-harness-cross-validation.md` | 927 | 8 个主流 harness 的五层质量闸门 | 对照 yy 门禁补缺 |
| `agent-eval-metrics-2026-11-30.md` | 182 | 10 个评测指标 + 46 条纪律 | 扩 `internal/eval`（LLM Judge、工具调用准确率/F1、步数效率） |
| `agent-discipline-2026-11-16.md` | 82 | 对话纪律判据 | `internal/prompt` 纪律条款 |
| `agent-budget-2026-11-17.md` | 284 | token 估算自校准、输出预算联动、卡住检测 | `contextmeter` / `limits` |
| `system-prompts-leaks-research.md` | 240 | 9 条行为规约写法 | `internal/prompt` |
| `skills-over-mcp-2026-12-13.md` | 282 | MCP Skills 扩展 SEP-2640 | `internal/skills` + `internal/mcp` |
| `agent-skills-deep-research-2026-12-12.md` | 447 | 技能六部件 / 四原则 / CI 级触发度量 | `internal/skills` |
| `cross-agent-shared-memory-2026-12-13.md` | 203 | 跨 agent 共享记忆实测 | 全局记忆选型 |
| `compaction-enhancement-2026-12-08.md` | 163 | 摘要应保留什么 | `internal/compact` |
| `tool-boundaries-research-2026-12-08.md` | 120 | 工具边界五层 | `request_tools` / MCP 网关 / 审批 |
| `prompt-injection-and-permission-isolation-2026-12-08.md` | 117 | OWASP LLM01 / NIST / Rule of Two | `2026-12-19-security.md` 补充 |
| `agent-form-assessment-2026-12-14.md` | 263 | 薄内核 + 厚产品 + 开放生态 | yy 形态定位 |
| `claude-code-tool-coverage-check-2026-12-08.md` | 101 | Claude Code 13 工具覆盖 | 35 工具对标 |
| `mcp-cli-2026-12-07.md` | 102 | `mcp add/list/get/remove`、两个 scope、用户级技能根 | `yy mcp` / `yy skill` CLI |

**未复制的 70 篇，理由分三类**：
- **TestStudio 专属**（~45 篇）：a2a/agui、QA-ICM、electrical/plc/sos、tui/nsh、wecom、data-root、operations-manual、ai-protocols、provider-compat、gitee-go、ci/build、handover、kernel-decoupling、multi-instance、protocol-audit、iframe-probe、web-selection、sut-gap、测试 Agent 架构设计方案、功能特性总览、optimization-plan、work-plan、ai-testing-agent-landscape 等——讲的是 TestStudio 产品本身。
- **与 yy 已有调研重复**（~13 篇）：cross-check-pi-freehand、freehand-verification-and-landing、freehand-webui-tui-borrowing、agent-vs-mainstream、agent-gap-assessment、agent-gap-verification、agent-deep-audit-vs-claude-code、agent-cross-validation、两份 `agent-architecture*.html`（297 KB）。
- **中等价值待补**（~12 篇，可后续按需复制）：Claude 智能体 8 模式调研、multi-agent-design-v1、artifacts-and-scheduling-research、agent-audit-framework（73 KB）、agent-implementation-deep-dive、agent-host-deploy-and-usage、EGM/mote/claude-cookbooks 调研、agent-evidence-and-accounting、agent-cross-source-version。
- **安全排除**：`agent-audit-framework-2026-11-17.md` 含已泄露凭据说明；`Full Compaction.txt` 含注入式元指令——均未复制。

敏感扫描：14 篇候选对 `sk-*` / `ghp_*` / PRIVATE KEY / `password=` / `token=` / 内网 IP 正则 **0 命中**【实测】。

---

## 4. yy docs 23 篇处置清单

| 整理前名称 | 整理后名称 | 行数 | 动作 | status | topic |
|---|---|---|---:|---|---|---|
| `2026-12-17-port-design.md` | `2026-12-17-port-design.md` | 678 | 保留 | active | `design` |
| `2026-12-19-security.md` | `2026-12-19-security.md` | 330 | 保留 | active | `security` |
| `2026-12-19-release.md` | `2026-12-19-release.md` | 125 | 保留 | active | `release` |
| `2026-12-17-roadmap.md` | `2026-12-17-roadmap.md` | 417 | 保留+修基线 | active | `roadmap` |
| `2026-12-24-handover.md` | `2026-12-24-handover.md` | 641 | 保留+修头部 | log | `handover` |
| `2026-12-18-docs-治理方案.md` | `2026-12-18-docs-governance.md` | 本文 | 重写 v2 + 改名 | active | `docs-governance` |
| `2026-12-18-yy-agent-评测集设计.md` | `_archive/implemented/eval-set-design.md` | 238 | 保留 + 改名 | implemented | `eval-set` |
| `yy-vs-TestStudio-agent-差异比对.md` | `2026-12-24-yy-vs-teststudio-agent-compare.md` | 577 | 保留 + 并 §19 + 改名 | active | `agent-compare` |
| `yy-sandbox-rules-设计.md` | `_archive/implemented/sandbox-rules-design.md` | 291 | 保留 + 改名 | implemented | `sandbox-rules` |
| `yy-审计报告.md` | `_archive/implemented/audit-report.md` | 373 | 保留 + 改名 | reference | `audit-2026-12` |
| `yy-借鉴方案.md` | `_archive/outdated/adoption-plan.md` | 457 | 保留 + 改名 | reference | `adopt-plan` |
| `yy-internal-app-优化方案.md` | `2026-12-16-internal-app-optimization.md` | 292 | 保留 + 改名 | reference | `app-optimize` |
| `mygo-调研报告.md` | `2026-12-16-mygo-research.md` | 832 | 保留 + 改名 | reference | `research-mygo` |
| `harness-调研报告.md` | `2026-12-16-harness-research.md` | 510 | 保留 + 改名 | reference | `research-harness` |
| `pi-调研报告.md` | `_archive/outdated/pi-research.md` | 402 | 保留 + 改名 | reference | `research-pi` |
| `conecode-调研报告.md` | `_archive/outdated/conecode-research.md` | 422 | 保留 + 改名 | reference | `research-conecode` |
| `antigravity-调研报告.md` | `_archive/outdated/antigravity-research.md` | 486 | 保留 + 改名 | reference | `research-antigravity` |
| `claude-code-best-practice-调研报告.md` | `_archive/outdated/claude-code-best-practice-research.md` | 512 | 保留 + 改名 | reference | `research-ccbp` |
| `agent-memory-context-仓库调研.md` | `_archive/outdated/agent-memory-context-research.md` | 383 | 保留 + 改名 | reference | `research-memory` |
| `yy-vs-TestStudio-agent-对比.md` | —（已删） | 361 | **合并后删除** | — | — |
| `yy-调研报告.md` | `_archive/yy-research-report-2026-12-16.md` | 457 | **归档 + 改名** | — | — |
| `Rethinking-Claude-Code-best-practices.md` | `_archive/rethinking-claude-code-best-practices.md` | 860 | **归档 + 改名** | — | — |
| `agent-上下文.md` | `_archive/agent-context-notes.md` | 601 | **归档 + 改名** | — | — |

- 合并：原 `yy-vs-TestStudio-agent-对比.md` 的独有 §4.1–§4.4、§6.2 并入 `2026-12-24-yy-vs-teststudio-agent-compare.md` §19 后删除。
- 归档：结论已被取代的 `yy-调研报告.md`、原文摘录 `Rethinking-*`、推文合集 `agent-上下文.md`，移入 `_archive/`（只读、不登记）。
- `docs/reference/` 下 14 篇 TestStudio 文档在 registry 中登记为 `reference`（topic 统一 `ts-ref-*`），`docs/reference/README.md` 与 `docs/README.md` 是索引不计入注册表。

---

## 5. 目标结构与 `registry.json` schema

### 5.1 命名规则（D12 强制）

| 规则 | 判据 / 说明 | 例 |
|---|---|---|
| 顶层统一「日期+名称」 | `docs/*.md`（`README.md` 除外）匹配 `^\d{4}-\d{2}-\d{2}-[a-z0-9]+(-[a-z0-9]+)*\.md$`；日期取 registry `date`（创建/基线日期），`<name>` 全小写 ASCII kebab-case | `2026-12-17-port-design.md`、`2026-12-19-security.md`、`2026-12-26-small-patches-plan.md` |
| 子目录只要求 kebab-case | `reference/`、`auto-pr/`、`_archive/`、`generated/` 下匹配 `^[a-z0-9]+(-[a-z0-9]+)*\.md$`，**不强制日期前缀**；归档保持归档时的原名 | `reference/teststudio/agent-harness-cross-validation.md`、`_archive/implemented/eval-set-design.md` |
| 按内容定名 | 名字是内容的短标题；不加 `yy-` 前缀（仓库即 yy）；不写 `final` / `v2` / `最新` | `2026-12-19-release.md` 不叫 `yy-release-final.md` |
| 日期前缀 ≠ 更新日期 | 日期前缀是文档创建/基线日期，改名后不再变动；最后更新看 registry `date`，代码基线看 `as_of` | `2026-12-19-security.md` 的 `date` 可随内容更新 |
| 一次性文档带类别后缀 | `-research`（调研）/ `audit-report`（审计）/ `-plan`（方案）/ `-optimization` / `-compare`（对比） | `2026-12-16-mygo-research.md`、`2026-12-24-yy-vs-teststudio-agent-compare.md` |
| 来源参考保留原名 | `reference/<来源>/` 冻结不改；来源名含非 ASCII 时改英文并记原文件名 | `agent-harness-cross-validation.md`、`system-prompts-leaks-research.md` |
| 归档三分类、不改名 | `_archive/<outdated\|implemented\|not-doing>/<原文件名>`（D14）；归档文档不登记 registry（D5） | `_archive/outdated/adoption-plan.md`、`_archive/not-doing/2026-12-24-wails-research.md` |

改名流程：`git mv` → 同步 `registry.json`、`docs/README.md`、正文相对链接（D9）与全仓 `docs/<file>` 引用 → `go test ./internal/archtest -count=1 -run TestDocs`。不要留旧名副本或跳转文件。

### 5.2 目录结构

```
docs/
  README.md                 # 唯一人读索引（状态分区 + 图例 + 命名规则 + 维护约定 + 归档表）
  registry.json             # 机器可读单一真源
  YYYY-MM-DD-*.md           # 顶层文档：宪法/路线/日志/计划/当前调研，全部「日期+名称」
  reference/
    README.md               # 复制说明与用途表（含改名文档的原文件名）
    teststudio/*.md         # 14 篇冻结参考（不改正文，仅同步指向 yy 文档的链接）
  auto-pr/*.md              # 推文整理，子目录不强制日期前缀
  _archive/
    README.md               # 归档总表（只读，不登记）
    outdated/*.md           # 过时：被取代 / 早期调研 / 未推进草案
    implemented/*.md        # 已实现：计划、设计、审计、差距清单已收口
    not-doing/*.md          # 明确不做：否决 / 不迁移 / 不采纳
  generated/                # P2：facts.md（生成物，不手改，不登记）
```

### 5.3 `registry.json` 每条

```json
{
  "path": "docs/2026-12-19-security.md",
  "status": "active",
  "title": "yy 安全模型",
  "date": "2026-12-17",
  "topic": "security",
  "as_of": "a1f1376",
  "note": "可选：适用范围 / 取代关系"
}
```

- 必填：`path`（相对仓库根）、`status`、`title`、`date`。
- 可选：`topic`（同主题唯一性，D8）、`as_of`（结论适用的提交，D8 校验可解析）、`note`（改名文档写原文件名）。
- `status` 枚举：`active`（当前有效）/ `implemented`（已实现的设计，追溯用）/ `todo`（计划中）/ `reference`（调研/审计/冻结参考）/ `log`（只追加日志）。

---

## 6. 门禁：`internal/archtest/docs_test.go`

| # | 规则 | 判据 | 失败信息（照抄可修） | 阶段 |
|---|---|---|---|---|
| D0 | 注册表可解析 | `docs/registry.json` 是合法 JSON 数组，条目 ≥ 25，每条必填字段非空 | `docs/registry.json: parse failed / entry missing field` | P1 |
| D1 | 正向 | 每条 `path` 在磁盘存在 | `registry: docs/x.md does not exist` | P1 |
| D2 | 状态合法 | `status` ∈ 5 个枚举值 | `docs/x.md: unknown status "draft"` | P1 |
| D3 | 标题非空 | `title` 去空白后非空 | `docs/x.md: empty title` | P1 |
| D4 | 无重复 | `path` 不重复 | `registry: duplicate path docs/x.md` | P1 |
| D5 | 归档不登记 | `_archive/` 下的文件不得出现在 registry | `registry: archived file must not be registered: docs/_archive/x.md` | P1 |
| D6 | **反向** | `docs/*.md` 与 `docs/reference/**/*.md` 除 `README.md`、`_archive/`、`generated/` 外必须登记 | `docs/x.md: not in docs/registry.json` | P1 |
| D7 | README 覆盖 | `docs/README.md` 反引号里的文档名（含 `.md` 或 `20\d\d-\d\d`）必须落到 registry path 或 `_archive/**` 的 stem（递归扫描） | `docs/README.md: mentions x.md but no such registered doc` | P1 |
| D12 | 文件名格式 | 顶层 `docs/*.md`（`README.md` 除外）必须匹配 `^\d{4}-\d{2}-\d{2}-[a-z0-9]+(-[a-z0-9]+)*\.md$`；子目录（`_archive/`、`reference/`、`auto-pr/`、`generated/`）必须匹配 `^[a-z0-9]+(-[a-z0-9]+)*\.md$` | `top-level doc name must be YYYY-MM-DD-<kebab-name>.md` / `file name must be lowercase kebab-case ASCII (.md)` | P1 |
| D8 | 权威唯一 + as_of | 同 `topic` 至多 1 篇 `active`；`as_of` 必须被 `git rev-parse --verify <as_of>^{commit}` 解析 | `topic agent-compare has 2 active docs: a.md, b.md` / `docs/x.md: as_of "abc" is not a commit` | P2 |
| D9 | 链接存在 | 已登记文档里的相对 `.md` 链接目标存在（`_archive/**` 下同名 stem 算存在；`log` 跳过） | `docs/x.md -> y.md: no such file` | P2 |
| D10 | 日志只追加 | `log` 文档：`git show HEAD:<path>` 归一 CRLF 后必须是工作区内容前缀；改写历史即失败 | `docs/2026-12-24-handover.md: history was rewritten` | P3 |
| D11 | facts 一致 | `docs/generated/facts.md` 的数字与现算一致（先 warning 30 天，再 error） | `docs/generated/facts.md: tools 35 != 36` | P3 |
| D14 | 归档三分类 | `docs/_archive/` 下每个 `.md`（`README.md` 除外）必须直接位于 `outdated/`、`implemented/`、`not-doing/` 之一，且 `docs/_archive/README.md` 按 `<分类>/<文件名>` 列出；未知分类目录报错 | `docs/_archive/x.md: unknown archive category` / `not listed in docs/_archive/README.md` | P1 |
| D13 | 正文数字不手写 | `status=active` 的文档正文不得手写现状数字（`N 个工具`、`N 条 golden`、`N 个 Test*`、`N 文件 / M 行`、`N 个包`）；同行含 `facts.md`/`实测`/`历史`/`目标`/`≤`/`≥`/`当时`/`取代`/`后改为`/`原为`/`快照` 或 `<!-- facts:ignore -->` 时豁免 | `D13: docs/x.md:12: hand-written current number "43 个工具" in an active doc; cite generated/facts.md instead` | P1 |

实现要点：
- 用 `repoRoot(t)`（已有 helper）定位仓库根；读文件用 `os.ReadFile`；调 git 用 `exec.Command("git", "-C", root, ...)`。
- `go test` 在非 git 环境（如解压源码包）时，D8/D10 应 `t.Skip` 而不是失败。
- D6 递归遍历 `docs/`，跳过 `README.md`、`_archive/`、`generated/` 目录、`reference/README.md`。
- D7 复用 TestStudio 的跳过清单：`_archive/`、纯日期、`YYYY`、`README`、`MEMORY`。
- 不校验 README 表格顺序/措辞（同 TestStudio）。
- D12 区分两层：顶层 `docs/*.md` 必须「日期+名称」；子目录（`_archive/`、`reference/`、`auto-pr/`、`generated/`）只查 kebab-case，归档保持原名；`reference/<来源>/` 若来源名含非 ASCII，须改英文并在索引记原名。
- D9 的归档兜底递归扫描 `docs/_archive/**`（归档在 `_archive/<分类>/` 下，链接可直接写 `_archive/<分类>/<file>`）。
- D14 与 D5 互补：D5 禁止归档登记 registry，D14 保证归档不丢、分类合法、总表有行。
- D13 只扫 `active` 文档（`implemented`/`reference`/`log` 是设计记录、调研或历史）；历史快照行在行尾加 `<!-- facts:ignore -->` 或写明“历史/当时/实测”。
- 测试文件行数受 `budget.txt` 约束：每次改 `docs_test.go` 须同次上调 `internal/archtest` 测试行预算并写 `#` 注释说明。

---

## 7. 数字不手写：`docs/generated/facts.md`（P2）

| 段 | 字段 | 来源 |
|---|---|---|
| `#code` | 生产/测试文件数、行数、包数、最大文件 | 同 `archtest_test.go` 的统计逻辑 |
| `#tools` | 原生工具数 + 清单、MCP 网关阈值 | 工具注册点 |
| `#tests` | `Test*` 函数数、测试文件数 | 遍历 `*_test.go` |
| `#build` | exe 大小、go 版本、依赖版本 | `go version -m yy.exe` / `go.mod` |
| `#commit` | HEAD 短 hash、日期 | `git log -1` |

写法：`工具数见 docs/generated/facts.md#tools`（不手写数字）。生成器已落地在 `internal/archtest/facts.go`，更新命令：

```bash
YY_FACTS_UPDATE=1 go test ./internal/archtest -run TestDocsFacts -count=1
```

- 生成内容：`#code`（生产/测试文件数、行数、包数、最大文件）、`#tools`（原生工具数 + 完整清单 + MCP 网关阈值）、`#tests`（顶层 `Test*` 函数数）、`#build`（module、go.mod 的 go 指令、直接依赖版本）、`#commit`（生成时 HEAD 短 hash 与日期）。
- `commit.*` 只记录生成时 HEAD，不参与 D11 校验（否则每个提交都要重生成）；其余键与现算逐项比对，不一致即失败（facts.md 与生成器同次落地，因此直接按 error 生效，无需 30 天 warning 期）。
- 原生工具清单取自 `prompt.DefaultInstructions(true,true,true,true,"")` 的 `Tools:` 行，MCP 阈值取自 `internal/app/config.go` 的 `DefaultMCPGatewayThreshold`，因此不会与模型实际拿到的工具表漂移。

---

## 8. 实施顺序与验收

**P0 整理（2026-12-18 已执行）**
- [x] 复制 14 篇到 `docs/reference/teststudio/` + `docs/reference/README.md`
- [x] `docs/registry.json`（33 条）+ `docs/README.md`
- [x] 原 `对比.md` §4.1–§4.4 / §6.2 并入 `2026-12-24-yy-vs-teststudio-agent-compare.md` §19，删除原文件
- [x] `_archive/`：`_archive/outdated/yy-research-report-2026-12-16.md`、`_archive/outdated/rethinking-claude-code-best-practices.md`、`_archive/outdated/agent-context-notes.md` + `_archive/README.md`
- [x] 修 `2026-12-24-handover.md` 头部日期、`2026-12-17-roadmap.md` 基线说明
- [x] 全部未跟踪文档 `git add` 入库
- [x] 全部文档名统一为英文 kebab-case（§5.1、§4 对照表）：19 篇顶层 + 3 篇归档 + 2 篇参考改名；同步 registry、README、正文链接
- **验收**：`git ls-files docs` 覆盖全部；D0–D7、D12 全绿。

**P1 门禁（2026-12-18 已执行）**
- [x] `internal/archtest/docs_test.go` 实现 D0–D7 + D12
- [x] `budget.txt` 同步上调 + 注释
- **验收**：删一条注册 → D1 红；删一篇登记 → D6 红；改坏 status → D2 红；中文/大写文件名 → D12 红。

**P2（2026-12-18 已执行）**
- [x] D8 / D9 / D11：`internal/archtest/docs_test.go` 的 `TestDocsTopicsAndAsOf`、`TestDocsLinks`、`TestDocsFacts`
- [x] `generated/facts.md` 生成器：`internal/archtest/facts.go` + `TestDocsFacts`（`YY_FACTS_UPDATE=1` 重新生成）
- **验收**：改 registry 的 `topic` 使同主题出现两篇 active → D8 红；`as_of` 写不存在的提交 → D8 红；把已登记文档里的相对链接改坏 → D9 红；改代码后不重新生成 facts → D11 红（报出具体键的旧值与新值）。

**P4 整理（2026-12-26 已执行）**
- [x] 顶层 28 篇无日期前缀文档改 `YYYY-MM-DD-<name>.md`（日期取 registry `date`）；`reference/teststudio/`、`_archive/`、`auto-pr/` 保留原名
- [x] 逐篇判定并归档 45 篇：`_archive/implemented/` 26 篇（设计/计划/审计/差距清单已收口）、`_archive/not-doing/` 7 篇（否决/不迁移/不采纳）、`_archive/outdated/` 12 篇（早期调研/未推进草案 + 原有 4 篇归档）；registry 107 → 66 条，`docs/README.md` 索引与归档表按三类重排
- [x] 门禁改造：D12 顶层日期+名称 / 子目录 kebab-case；D9 归档兜底递归 `_archive/**`；新增 D14 归档三分类 + 总表覆盖；`budget.txt` 同步上调
- [x] 全仓 `docs/<file>` 引用同步（29 个 docs 外文件：README、AGENTS、`.agents`、`.yy`、测试、脚本、workflow、CHANGELOG、`.ai-memory`）；14 篇冻结 TestStudio 参考仅同步指向 `2026-12-24-yy-vs-teststudio-agent-compare.md` 的链接
- [x] `.gitignore` 增加 `tweets/`、`icon-out/`（`icon-out/` 用 `git rm --cached -r` 移出跟踪，本地文件保留）
- **验收**：`go test ./internal/archtest -count=1` 全绿；D12 顶层缺日期 → 红；D14 未知分类/未列入总表 → 红。

**P3（2026-12-18 已执行）**
- [x] D10：`TestDocsAppendOnly`，`log` 文档的 HEAD 版本（CRLF 归一）必须是工作区内容前缀；新 log 未入库时跳过
- [x] `2026-12-24-handover.md` 切分：`docs/2026-12-24-handover.md` 改为 active 的当前状态（入口、门禁命令、下一步），§1–§67 历史批次迁入 `docs/2026-12-24-handover-log.md`（`log`，只追加）；registry 两条目 + README 同步
- **验收**：删改 `2026-12-24-handover-log.md` 已有段落 → D10 红；末尾追加新 § → D10 绿。

---

## 9. 反例（这些做法一定会再漂）

- 靠"记得更新"头部日期——已证伪（`handover` 头部落后正文一天）。
- 每篇写 changelog——git 就是 changelog，只留 `date` / `as_of`。
- 手写索引——README 索引靠 D7 锁住，生成物靠 D11 锁住。
- 用"最终版 / v2 / 最新"命名——用 `status` + `as_of` 表达。
- 中文/大写/空格文件名——D12 直接红；顶层缺日期前缀——D12 直接红；改名后旧名残留或链接不跟着改——D7/D9 直接红。
- 归档直接堆在 `_archive/` 顶层或只 `rm` 不记总表——D14 直接红。
- 把一次性调研改成"保持最新"——冻结为 `reference` + `as_of` 才是正确形态。
- 归档用 `rm`——用 `git mv` 进 `_archive/`，历史可追。

---

## 10. 未验证项

1. **D8–D11 已实现**：D8 的 `as_of` 与 D10 的只追加检查在非 git 环境（无 `.git` 或无 `git` 命令）记录日志后跳过；D11 的 `commit.*` 段不校验（只记录生成时 HEAD）。
2. **D7 正则口径**：TestStudio 的跳过清单按本仓 README 措辞调整，可能漏掉中文书名号引用（如 `「安全模型」`），首版只查反引号。
3. **`as_of` 取值**：`_archive/implemented/audit-report.md` / `2026-12-16-internal-app-optimization.md` 的基线提交是凭历史记录填的（`5319a8d` / `6080193`），未逐一 `git show` 核对内容。
4. **归档 3 篇是否可彻底删除**：`_archive/outdated/rethinking-claude-code-best-practices.md`（原文摘录）与 `_archive/outdated/agent-context-notes.md`（推文素材）价值低，先归档保留，确认无人引用后可删。
5. **TestStudio 中等价值 12 篇**未复制，是否补取决于后续是否做多子 Agent / 审计框架。
6. **`review_by` 周期**未启用（registry schema 暂不含该字段）。
7. **D12 是否过严**：`reference/<来源>/` 冻结参考保留来源原名，若以后复制来源文件名含大写/中文需改名并记原名；当前 14 篇已满足。
8. **归档判定是人工结论**：`outdated/implemented/not-doing` 三分类依据各篇结论与登记状态逐篇判定（2026-12-26），其中"差距清单已收口"类（如 `2026-12-22-diff-capability.md` 的 D5/D7/D8 搁置、`2026-12-20-multi-agent-cost-benefit.md` 的 T2 暂缓）仍有明确不做项，只是不再有未落地的主项；若后续重启其中某项，从 `_archive/` 取回并重新登记即可。
