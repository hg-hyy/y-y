# Third-party notices / 第三方声明

yy 的源码与随附二进制包含或借鉴了以下项目。**没有复制** AGPL-3.0 的 zfm 或无
LICENSE 的 repi 中的任何代码。

## 直接依赖（Go modules）

| 模块 | 版本 | 许可证 |
|---|---|---|
| `github.com/microsoft/agent-framework-go` | `v0.4.1-0.20261215144827-6bb694456d3c` | MIT |
| `github.com/egoist/mygo` | `v1.0.0-beta.13.0.20261215151100-922687f5b0d8` | 见其仓库 LICENSE |
| `github.com/openai/openai-go/v3` | `v3.111.0` | Apache-2.0 |
| `github.com/modelcontextprotocol/go-sdk` | `v1.9.1` | MIT |
| `github.com/pkg/sftp` | `v1.13.13` | BSD-2-Clause |
| `github.com/kr/fs`（间接，由 `pkg/sftp` 引入） | `v0.1.0` | BSD-3-Clause |
| `golang.org/x/crypto` | `v0.60.0` | BSD-3-Clause |
| `golang.org/x/net` | `v0.63.0` | BSD-3-Clause |
| `golang.org/x/text` | `v0.44.0` | BSD-3-Clause |
| `golang.org/x/sys` | `v0.50.0` | BSD-3-Clause |

完整依赖树见 `go.mod` / `go.sum`。

## 内嵌的终端库

- **libghostty-vt**（`ghostty-vt.dll`，SHA-256
  `53e8e2dd979702e8f2c48107af19be5a76efc2e88eb7cf1097218e899665da41`）：
  来自 `github.com/egoist/mygo` 的 `libghostty-vt-befcdfd2c3a1` 发布（Ghostty，MIT）。
  以 `//go:embed` 内嵌在 `yy.exe` 中，启动时校验并释放到用户缓存。

## 设计参考（仅借鉴语义与思路，未复制代码）

- **cove**（MIT）：长会话、附件与桌面交互的设计参考。
- **kero**（MIT）：SSH 终端插件 `Options.Conn` / 重连界面思路的设计参考。
- **FreeHand**（MIT，Alpha，无原生 Windows 支持）：大输出落盘、截断视图与压缩兜底等
  语义参考。
- **harness-调研报告 / yy-调研报告 / yy-internal-app-优化方案**：内部调研文档，
  只作设计依据。

## 明确未使用

- **zfm**：AGPL-3.0，不复制其代码。
- **repi**：仓库无 LICENSE，不复制其代码。

新增借鉴自上述 MIT 项目的代码时，请在本文件与对应源文件注释中注明来源。
