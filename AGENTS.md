# AGENTS.md

yy 是一个本地桌面 coding agent：极简内核 + 默认关闭的外挂工具组，安全边界属于产品内核。

## 必读文档（改代码前）

- [产品纪律与准入审计](docs/2026-12-19-product-discipline.md)：目标漂移、安全风险、删/并/下线清单与 PR 审计格式。
- [安全模型与边界](docs/2026-12-19-security.md)：红线、审批、沙箱与承诺锚点的唯一正文。
- [当前交接状态](docs/2026-12-24-handover.md)：当前批次、门禁命令与下一步；历史批次在 `docs/2026-12-24-handover-log.md`。

## 默认禁改边界

- 不新增/改名模型可见工具或组、不把非 `core` 组改为默认开启、不改 `internal/prompt/yy.md`；确需变更先过产品准入审计与 schema 预算门禁。
- 不削弱审批、红线、OS 沙箱、Untrusted 预览、签名与审计；`security.md` 中的 `commitment:*` 锚点、文字与 `TestSecurityCommitments` 必须同步修改。
- 不替用户 `git commit`、`push`、打 tag 或发布 Release，除非用户明确要求；不自动运行 `git reset --hard` 或清理他人未跟踪文件。
- 不把 `outputs/`、临时探针、个人配置或并行会话的改动混入提交；提交前先看 `git status --short` 并显式暂存本批文件。

## 验证命令（本仓库实测环境）

```bash
gofmt -l cmd internal          # 应无输出
go vet ./...                   # 提交前通过
go test ./internal/archtest -count=1
python -B scripts/verify_fast.py
```

- 改 Go 代码：跑受影响包定向测试；改核心压缩/预算/审批/持久化或一个功能批次收口时，在隔离的 `HOME`/`USERPROFILE`/`APPDATA` 下跑 `go test ./... -count=1 -timeout=30m` 与 `cd mobile && go test ./... -count=1`。
- 新回归测试必须做过变异验证（临时改坏对应实现或用 `go test -overlay` 映射回旧代码时断言失败，而非编译失败）。

## 测试改动约定

- oracle 文件（`internal/eval/testdata/baseline.json`、`docs/generated/facts.md`、`internal/archtest/testdata/budget.txt`、`docs/registry.json`、`scripts/coverage_baseline.json`）的改动必须独立提交并写明理由，不与功能提交混在一起（来源：`docs/_archive/implemented/2026-12-26-gains-development-plan.md` P0 0.2）。
- `fix:` 提交说明必须写 `fail-before:`（指向先失败的新回归测试）或 `no-test:`（说明为何没有测试）。
- 本地跑 `-race` 需要 `CGO_ENABLED=1` 与 C 编译器（gcc/clang）；本机没有 C 编译器时以线上 `Race detector` 作业为准，不声称本地已跑 race。

## 文档与预算门禁

- 新增 `docs/*.md` 必须同时登记 `docs/registry.json`（文件名小写 kebab-case）并在 `docs/README.md` 用反引号引用；只追加日志 `handover-log.md` 不改写旧节。
- 新生产 `.go` 文件 ≤500 行且不入 `allowlist`；`budget.txt` 上调须紧邻注释写 `prod A -> B` / `test A -> B: 原因`，局部编辑保持原换行符。
- facts/预算只统计 `git ls-files` 跟踪的 `.go` 文件：新文件先 `git add -N` 或暂存（`TestUntrackedGoFilesNeedIntentToAdd` 会拦截未索引的新 `.go` 文件），再运行 `YY_FACTS_UPDATE=1 go test ./internal/archtest -run TestDocsFacts -count=1` 刷新 `facts.md`。
- 新增规则/门禁前先查 [踩坑→规则落点清单](docs/2026-12-26-agent-pitfall-rules.md)：同一规则只保留一个权威落点，可机器化的优先落 `internal/archtest`。
- 发布说明：`cmp CHANGELOG.md internal/app/changelog.md` 无差异，`internal/app/changelog.zh.md` 含对应版本中文小节。
