# 交接检查点（L3 handoff）

> 更新：2026-12-16 · HEAD `1fd09c2` · 工作区干净 · `go build/vet/test ./...` 全绿
> 完整交接文档：`docs/handover.md`；项目记忆：`.ai-memory/project_memory.md`

## 当前阶段

- 移植设计 Phase 0–8 全部完成并提交（`ab63295` … `b893d61`）。
- 后续整理：`5b8ffbe` 按 Go 标准布局迁到 `cmd/yy` + `internal/app`；`1fd09c2` 新增 `release.cmd` 一键发布与版本注入。
- 无进行中的未提交改动；`dist/` 为 gitignore 的发布产物目录。

## 未完成检查点

1. **`-race`（DoD 1）**：需在有 gcc 的环境执行 `go test -race ./...`（至少 `internal/policy ./internal/approval ./internal/sandbox ./internal/transcript`），结果回写 `docs/port-design.md` Phase 8。
2. **真机 GUI 六场景走查（DoD 6）**：unsafe 放行、红线拒绝、`edit_file`+`/undo`、MCP 调用、SKILL.md 技能索引、重启续聊；步骤与对应自动化测试见 `docs/handover.md` §3.1。
3. **`internal/agentx` 偏差**：设计稿要求框架类型隔离在适配层，实际未建；决定补层或改文档口径。
4. **可选增强**：API key 拆 `auth.json`（0600）；每轮目录快照覆盖 shell 改动的 `/undo`；`mcpskills` 可选来源。
5. **交付注意**：`go.mod` 本地绝对路径 replace 需换机调整；仅验证 Windows 桌面构建。

## 接手第一步

```bash
go build ./... && go vet ./... && go test ./...
```

然后读 `docs/port-design.md`（Phase 8 状态段）、`docs/security.md`、`docs/handover.md` §3。
