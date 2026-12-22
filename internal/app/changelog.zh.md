# 更新日志

yy 每个版本的变化。版本小节会作为更新窗口与设置页显示的发布说明。

## 0.2.1

加固红线、审批与上下文压缩，并让测试门禁更快、更诚实。

- 红线绕过：匹配红线前先规范化命令文本，`$IFS`/`${IFS}` 分词与反斜杠续行不再能隐藏破坏性命令，`Start-Process`/`saps` 的内层命令会被拆开递归检查（例如 `Start-Process cmd -ArgumentList '/c','shutdown','/s'` 会像 `shutdown` 本身一样被拒绝）。红线用例从 106 条增至 112 条，`TestSecurityCommitments` 增加了新的写法。
- 工作区外的 shell 写入：`.NET` 写入调用（`[System.IO.File|Directory]::WriteAllText/WriteAllBytes/Create/Copy/Move/...`）与 PowerShell 的 `-Path:`/`-LiteralPath:`/`-Destination:` 参数现在都算工作区外的 shell 写入并询问，同时说明目标路径；有界写入仍停留在询问级别。
- `fetch_url` 凭据：URL 看起来带有凭据（`token=`、`password=`、`key=`、`secret=`、`.env`、`id_rsa` 等）时，除 `unsafe` 外的所有模式都会询问，包括 `auto`，且不能记住为本次会话允许或始终允许。
- 路径规则无根目录时失败关闭：即使工作区根目录为空，`approval.DecideCall` 仍执行路径规则，底线规则（系统目录、密钥、yy 自身数据）照常拒绝，未匹配的写入会询问而不是静默放行。
- 压缩：只做剪枝时保留原来的 `<context>` 消息，不再在其后叠加一份新副本；没有摘要的硬折叠不再静默无操作——保留系统分组与最新消息，并插入 `[Summary]` 提示说明旧历史在没有摘要时被丢弃；强制压缩在已有摘要时直接折叠，不再停在摘要层。
- 门禁：`internal/archtest` 只统计 `internal/` 和 `cmd/` 下受 git 跟踪的文件（在非检出目录时退回遍历目录树），未跟踪的探针不再改变预算或 facts；上调行数预算必须在条目上方的注释块写明原因，`TestBudgetRaisesCarryNote` 检查最后一个箭头与条目一致并带有原因。
- 测试门禁：`TestGoldenEval` 只在第一遍运行三个真实的 `go test` 验证用例，其余两遍方差测试与回归测试回放已记录的结果（真实子进程从 28 次降到 7 次）；`TestHookRunsAreAudited` 带截止时间等待回复文本，`waitTurnDone` 要求可见文本连续多帧保持稳定；CI、框架检查与发布工作流把 `go test` 超时提高到 `-timeout 30m`。
- 文档：`docs/security.md` 记录新的红线与审批行为，以及对话记录保存失败时写入 `yy.log` 而不在聊天内提示（下次启动读取最后保存的版本）。
