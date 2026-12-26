# yy

**一个用 MyGo 写的 Windows 桌面 Agent。** 

![yy 主界面：左侧会话列表，中间对话与文件改动，右侧产物预览](assets/screenshot.png)

下载与文档：[Releases](https://github.com/hg-hyy/y-y/releases) · [docs/README.md](docs/README.md)

## 目录

| 路径                                        | 内容                                    |
| ----------------------------------------- | ------------------------------------- |
| `cmd/yy/`                                 | 应用与 CLI 入口（`-p`、`mcp`、`skill`、`eval`） |
| `internal/app/`                           | 应用主体：窗口、会话、输入、设置、审批与各面板               |
| `internal/tools/`、`internal/toolsurface/` | 工具实现与工具组注册表（工具挂载的唯一真源）                |
| `internal/`                               | 其余包：运行循环、上下文压缩、记忆、沙箱、审计、远端接管等         |
| `mobile/`                                 | 手机远程接管（Android）                       |
| `docs/`                                   | 文档索引与注册表 `docs/registry.json`         |
| `scripts/`                                | 验证与发布辅助脚本                             |

## 构建

需要 Go 1.27+（mygo 要求 `go 1.27.3`）：

```sh
go run ./cmd/yy          # 直接运行（带控制台）
build.cmd                # go build -trimpath -ldflags "-s -w -H=windowsgui" -o yy.exe ./cmd/yy
release.cmd              # 测试 → mygo 构建 → 打包 dist/
build-mobile.cmd         # Android 手机端
```

## 测试

```sh
go test ./... -count=1 -timeout 30m   # 全量（假 SSE，不调真实模型）
go test ./internal/archtest           # 架构门禁：行数、预算、依赖方向、文档注册表、facts
python scripts/verify_fast.py          # 快验证：gofmt、vet、门禁与改动包测试
python scripts/verify_full.py          # 全验证
```

## 使用

- 配置在 `%USERPROFILE%\.yy\config.json`（API key 在 `auth.json`，DPAPI 加密）；启动后 设置 › 模型 填 Base URL / API key / Model。
- 命令行：`yy -p "问题"`、`yy -p - < prompt.txt`、`yy -p "..." --json`（NDJSON）、`yy mcp …`、`yy skill …`、`yy eval`。
- 会话内输入 `/` 弹出命令菜单（`/plan`、`/compact`、`/memory`、`/schedule` 等）；`/unsafe` 会话级放行，`/tools` 只挂基础工具。
- 审批、沙箱与 112 条红线见 [docs/2026-12-19-security.md](docs/2026-12-19-security.md)；发布见 [docs/2026-12-19-release.md](docs/2026-12-19-release.md)，交接见 [docs/2026-12-24-handover.md](docs/2026-12-24-handover.md)。

<details>

<summary>工具组一览（internal/toolsurface 为唯一真源，门禁校验）</summary>

### 工具一览

| 组（开关）                              | 工具                                                                                                                                                                           |
| ---------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 核心（始终开启）                           | `read_file` `write_file` `edit_file` `bash` `open_artifact` `calculate` `rg` `search_chats` `fetch_url` `web_search` `now` `ask_user` `bash_async` `task_status` `task_stop` |
| 浏览器（`tools.browser`）               | `browser_open` `browser_snapshot` `browser_screenshot` `browser_click` `browser_type` `browser_eval`                                                                         |
| 桌面（`tools.desktop`，仅 Windows）      | `desktop_screenshot` `desktop_windows` `desktop_focus` `desktop_mouse` `desktop_keyboard` `desktop_uia` `desktop_window` `desktop_clipboard` `desktop_procs`                 |
| 记忆（`tools.memory`）                 | `memory_read` `memory_search` `memory_list` `memory_write` `memory_delete` `worklog_search` `worklog_read` `worklog_write`                                                   |
| 远端（`tools.remote`）                 | `ssh` `ssh_file`                                                                                                                                                             |
| 脚本（`tools.script`）                 | `run_script`                                                                                                                                                                 |
| 安装（`tools.install`）                | `skill_install` `mcp_add`                                                                                                                                                    |
| 调研（`tools.research`）               | `research` `fanout`                                                                                                                                                          |
| 资料库（`tools.library`）               | `library_add` `library_search` `library_open` `library_index`                                                                                                                |
| MCP 网关（随 `mcp.mount_tools`）        | `request_tools`                                                                                                                                                              |
| Skills provider（`skills.provider`） | `load_skill` `read_skill_resource` `run_skill_script`                                                                                                                        |

`/tools off` 与 `unsafe` 只挂基础工具（`read_file` `write_file` `edit_file` `bash` `rg`）；`/plan`、`/grill-me` 按只读工具集裁剪挂载。

</details>

## License

MIT — see [LICENSE](LICENSE). Third-party notices are in [THIRD\_PARTY\_NOTICES.md](THIRD_PARTY_NOTICES.md).
