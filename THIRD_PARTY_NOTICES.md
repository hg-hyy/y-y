# Third-party notices / 第三方声明

yy 的源码与随附二进制包含或借鉴了以下项目。**没有复制** AGPL-3.0 的 zfm 或无
LICENSE 的 repi 中的任何代码。

## 直接依赖（Go modules）

| 模块 | 版本 | 许可证 |
|---|---|---|
| `github.com/microsoft/agent-framework-go` | `v0.4.1-0.20261215144827-6bb694456d3c` | MIT |
| `github.com/egoist/mygo` | `v1.0.0-beta.13.0.20261215151100-922687f5b0d8` | MIT |
| `github.com/openai/openai-go/v3` | `v3.111.0` | Apache-2.0 |
| `github.com/modelcontextprotocol/go-sdk` | `v1.9.1` | MIT |
| `github.com/pkg/sftp` | `v1.13.13` | BSD-2-Clause |
| `github.com/dop251/goja`（`run_script` 的 JS 解释器） | `v0.0.0-20261216232457-32574441cf84` | MIT |
| `golang.org/x/crypto` | `v0.60.0` | BSD-3-Clause |
| `golang.org/x/image`（截图降采样） | `v0.46.0` | BSD-3-Clause |
| `golang.org/x/net` | `v0.63.0` | BSD-3-Clause |
| `golang.org/x/text` | `v0.44.0` | BSD-3-Clause |
| `golang.org/x/sys` | `v0.50.0` | BSD-3-Clause |

## 间接依赖（随 `yy.exe` 编译进二进制的模块）

| 模块 | 版本 | 许可证 | 引入途径 |
|---|---|---|---|
| `github.com/kr/fs` | `v0.1.0` | BSD-3-Clause | `pkg/sftp` |
| `github.com/dlclark/regexp2/v2` | `v2.11.0` | MIT | `goja` |
| `github.com/go-sourcemap/sourcemap` | `v2.1.3+incompatible` | BSD-3-Clause | `goja` |
| `github.com/google/pprof` | `v0.0.0-20230207041349-798e818bf904` | Apache-2.0 | `goja` |
| `github.com/google/jsonschema-go` | `v0.4.4` | MIT | `modelcontextprotocol/go-sdk` |
| `github.com/google/uuid` | `v1.6.0` | BSD-3-Clause | `modelcontextprotocol/go-sdk` |
| `github.com/tidwall/gjson` / `match` / `pretty` / `sjson` | `v1.20.6` / `v1.2.0` / `v1.3.0` / `v1.2.5` | MIT | `modelcontextprotocol/go-sdk` |
| `github.com/segmentio/encoding` / `asm` | `v0.5.4` / `v1.1.3` | MIT | `modelcontextprotocol/go-sdk` |
| `github.com/yosida95/uritemplate/v3` | `v3.0.2` | BSD-3-Clause | `modelcontextprotocol/go-sdk` |
| `github.com/coder/websocket` | `v1.8.16` | ISC | `modelcontextprotocol/go-sdk` |
| `github.com/go-text/typesetting` | `v0.3.5` | Unlicense OR BSD-3-Clause | `mygo` |
| `github.com/ebitengine/purego` | `v0.11.3` | Apache-2.0 | `mygo` |
| `github.com/cespare/xxhash/v2` | `v2.3.0` | MIT | `openai-go` / `mygo` |
| `github.com/go-logr/logr` / `stdr` | `v1.4.4` / `v1.2.2` | Apache-2.0 | `otel` |
| `go.opentelemetry.io/otel`（`log`/`metric`/`trace`） | `v1.48.0` | Apache-2.0 | `agent-framework-go` |
| `go.opentelemetry.io/auto/sdk` | `v1.2.2` | Apache-2.0 | `otel` |
| `golang.org/x/oauth2` / `sync` / `time` | `v0.36.0` / `v0.25.0` / `v0.15.0` | BSD-3-Clause | `openai-go` / `agent-framework-go` |

完整依赖树见 `go.mod` / `go.sum`；仅测试或构建工具使用、未编入 `yy.exe` 的模块
（如 `go.digitalxero.dev/rpm`、`github.com/ProtonMail/go-crypto`、
`github.com/klauspost/compress`、`github.com/ulikunitz/xz`）不随二进制分发。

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
- **harness-research / yy-research-report-2026-12-16 / internal-app-optimization**：内部调研文档，
  只作设计依据。

## 明确未使用

- **zfm**：AGPL-3.0，不复制其代码。
- **repi**：仓库无 LICENSE，不复制其代码。

新增借鉴自上述 MIT 项目的代码时，请在本文件与对应源文件注释中注明来源。
