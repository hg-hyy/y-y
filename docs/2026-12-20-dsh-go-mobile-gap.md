# dsh-Go 对比 yy 手机端：差距表与可借鉴清单

日期：2026-12-20（2026-12-21 交叉验证修正 + 中继最小版落地更新）｜ yy `as_of 984322a` ｜ 状态：reference（对标调研）
对象：`D:\github\dsh-Go`（community client for DeepSeek Harness，Flutter 多端，AGPL-3.0）vs `C:\Users\Administrator\Desktop\yy\mobile`（Go + MyGo 遥控端）
证据等级：dsh 列＝**读其文档/目录结构**（未编译、未运行）；yy 列＝**代码**（file:line）；两者对比结论＝**判断**，已在 §6 单列未验证项。

---

## 0. 结论

| 问题 | 结论 |
|---|---|
| 两者定位 | dsh 的手机是**控制端 + 执行端**；yy 的手机只是**控制端**。方向不同，不能整包对标 |
| yy 真正的硬缺口 | **① 公网可达性**：2026-12-21 已落地最小版 `yy-relay/1`（`docs/_archive/implemented/remote-relay.md`，透明转发 + 一次性 ticket + 心跳，TLS 端到端）；**② 应用内更新**仍未做——这条决定"能不能自己升级" |
| yy 不算落后 | 设备 scope 分级、事件 cursor 补拉、审批/追问闭环、体积（17 MB vs 约 205 MB，实测 dsh 整包 205,180,162 字节）反而更干净 |
| 值得借鉴 | 中继协议（P0）、应用内更新但不做增量（P0）、断线恢复实测（P1）、审批通知（P1）、手机语音（P2） |
| 不该照搬 | 手机执行端（无障碍 DSL）、ACP 多后端、Live2D/鲸屿/桌宠/论坛；且 **AGPL 代码不能直接抄进 yy** |

---

## 1. 定位差异

| 维度 | dsh-Go | yy mobile |
|---|---|---|
| 技术栈 | Flutter（4,600 个 `.dart`）+ Kotlin 平台通道（1,009 个 `.kt`） | Go + MyGo 一套 UI 跨端渲染 |
| 平台 | Android / iOS / 鸿蒙 / Windows / Linux（`README.zh.md:13`） | Android（`mobile/dist/android`）+ 桌面 |
| 手机角色 | 控制端 + **执行端**（无障碍驱动 App、特权通道） | 仅控制端（`mobile/app.go:76`：pair / sessions / chat 三屏） |
| 连接方式 | 局域网 + SSH + **公网盲中继** | 局域网 HTTPS + 证书钉扎 + Ed25519 设备密钥（`mobile/app.go:43-57`）+ 公网盲中继 `yy-relay/1` 最小版（`internal/relay*`、`cmd/yyrelay`，2026-12-21） |
| 体积 | 约 205 MB APK（内置 rootfs 运行时；实测整包 205,180,162 字节） | **17 MB APK / 8 MB AAB** |
| 许可 | AGPL-3.0 | 自有 |

---

## 2. yy 手机端差距表（10 项）

| # | 能力 | dsh-Go 做法（证据） | yy 现状（证据） | 判定 |
|---|---|---|---|---|
| 1 | **公网可达** | 盲中继 `dsh-go-relay/1`：`keyHash = base64url(SHA256(hostPubKey))` 索引主机；`/v1/host` `/v1/dial` `/v1/attach` 三条 WS；一次性 20 s ticket；主机注册为 X25519 挑战-响应 proof（`keyHash` 由公钥派生）；**Noise_IK_25519_ChaChaPoly_SHA256 端到端**，中继看不到明文；可选 `RELAY_TOKEN` 与可选 STUN/TURN（`docs/design/gateway-relay.md:1-70`）；Node 与 Cloudflare Workers 双实现 | 2026-12-21 已落地最小版 `yy-relay/1`（`docs/_archive/implemented/remote-relay.md`）：同 `keyHash` 索引 + Ed25519 挑战-响应注册 + `/v1/host` `/v1/dial` `/v1/attach` 三条 WS + 一次性 20 s ticket + 心跳 25 s（两次缺失断开）+ 替旧 4003 + 配额 4029 + 可选 `RELAY_TOKEN`；**不引入 Noise**，用 yy 现有 TLS 1.3 + 证书钉扎在隧道内端到端（中继只转发密文字节）；`cmd/yyrelay` 独立中继，桌面设置卡片与手机配对页已接通 | **已补（最小版）**；不做 WebRTC/ICE/STUN/TURN、房间、广播、持久化 |
| 2 | 手机当执行器 | 计划 DSL：`open/tap/type/scroll/key/wait/collect/read` + `expect/optional/timeout_ms`（`docs/design/phone-runtime.md`） | 无 | 缺（定位外） |
| 3 | 悬浮岛/进度可视 | 小球/胶囊/卡片三态，键盘与确认卡避让（`phone-control.md:13-19`） | 无 | 缺 |
| 4 | 手机技能学习 | 五节自然语言技能，起草与生效分离，试用→常用→自动停用（`phone-control.md:21-26`） | 无 | 缺 |
| 5 | 多后端 | ACP 接 Claude Code / Codex / Antigravity / Gemini CLI / OpenCode / Qwen Code / Goose / Pi + 自定义 ACP（`README.zh.md:44-47`，交叉验证时补上 Qwen Code） | 自家 agent + MCP 客户端（`internal/mcp`） | 缺 |
| 6 | 多设备协作 | 蜂巢：设备平权、共享任务板、集中审批（`docs/design/agent-hive.md`） | `fanout` 只是单机内 3 路并行（`internal/app/fanout.go`） | 缺 |
| 7 | **应用内更新/增量** | `DSHDLT01` 增量：文档写"约 6–8% 字节"（`delta-update.md:76-88`，**这是估算，不是实测**）；交叉验证实测 1.0.7→1.0.8 补丁 175,478,829 字节＝整包 205,180,162 字节的 **85.5%**（超过其 60% 阈值，所以该版本实际发整包）；apply 0.3 s、峰值内存 22 MB 为文档数字，未复核 | APK 手动安装，无更新检查 | **缺** |
| 8 | 原生通知/后台 | Flutter 原生通道（`app/lib/notify`） | 无通知通道；审批靠前台事件流（`internal/remote/protocol.go:87`） | 缺 |
| 9 | 语音输入 | 流式 ASR（Sherpa-ONNX 本地 / 云端，`docs/design/voice-speech.md`） | 桌面已有可选 STT 端点（`internal/app/authfile.go:1`），手机端未接 | 部分 |
| 10 | 平台覆盖 | 五端 | Android + 桌面 | 缺（iOS/鸿蒙无） |

---

## 3. yy 不落后、甚至更好的地方

| 项 | yy 证据 | 说明 |
|---|---|---|
| 设备权限分级 | 每台配对设备带 scope（读/聊/写/桌面），token 只存 SHA-256（`internal/remote/protocol.go:13-22,63-70`） | dsh 文档强调"盲中继"，但设备级 scope 在 yy 更显式 |
| 断线可补拉 | 事件流带 cursor；缓冲被裁返回 `reset` 让客户端重读会话（`protocol.go:139-147`） | 移动网络抖动下比"纯实时流"更稳 |
| 审批/追问闭环 | 12 类事件含 `approval_request/answer`、`ask_user_*`（`protocol.go:79-92`） | dsh 有集中审批，但 yy 的闭环已完整 |
| 体积 | 17 MB APK / 8 MB AAB | dsh 约 205 MB 是因为内置运行时；yy 无此负担 |
| 入口清晰 | `/pair` `/events` `/mcp` `/devices`（`internal/remote/server.go:234-240`） | 协议面小，好审计 |

---

## 4. 可借鉴清单

| 优先级 | 借鉴点 | 怎么接 | 不照搬的部分 | 理由 |
|---|---|---|---|---|
| **P0** | 盲中继协议（**已做最小版，2026-12-21**，见 `docs/_archive/implemented/remote-relay.md`） | 复用 yy 现有 TLS + Ed25519 身份，加一层 WS 盲转发：`keyHash` 索引、一次性 ticket、心跳与替旧连接 | **不做 WebRTC/ICE/STUN/TURN**，不做 Noise（TLS 已够） | 这是"出门也能用"的唯一硬缺口 |
| **P0** | 应用内更新 | 版本接口 + 全量 APK 下载 + SHA256 校验 + 安装 Intent | **不做 DSHDLT01 增量**：yy 只有 17 MB，增量收益抵不上实现与测试成本 | 手机上装一次后能自更新 |
| P1 | 移动网络断线恢复 | 现有 cursor + reset 已具备，补切网/后台回来的重试与退避；用评测固定场景 | —— | 低成本高收益 |
| P1 | 审批到达通知 | Android 本地通知（不引 Flutter）；`approval_request` 事件已在流里 | 不做常驻悬浮窗 | 手机不在前台也能批 |
| P2 | 手机语音输入 | 复用桌面 STT 端点，手机只录音上传 | 不在手机端跑本地 ASR | 体感提升，成本低 |
| P2 | ACP 多后端 | 若确实要用手机驱动 Claude Code/Codex 再引入 | 不做"一次接 8 个后端" | 与 yy"自家 agent"定位冲突 |
| P3 | 手机执行端 | 若做，照 `phone-runtime` 的 7 动作 + `expect/optional/timeout_ms` 契约设计 | 不引入无障碍悬浮岛与技能学习（先做最小闭环） | 定位外，需独立权限与合规评估 |
| 不借鉴 | Live2D 伙伴、鲸屿、桌宠、论坛、分享码 | —— | —— | 与 yy 无关，且膨胀体积 |

**许可证**：dsh-Go 是 **AGPL-3.0**。协议与设计可读、可按文档重写；**直接复制其代码进 yy 会把 AGPL 传染过来**。

---

## 5. 两个 P0 的最小实现要点（供立项）

### 5.1 中继（最小版）——已落地（2026-12-21）

> 实现与协议细节见 [`_archive/implemented/remote-relay.md`](_archive/implemented/remote-relay.md)：`internal/relayproto`（协议）、`internal/relay`（中继服务端）、`internal/relaytunnel`（WS↔net.Conn）、`internal/relayclient`（桌面主机代理）、`cmd/yyrelay`（独立中继程序），桌面 `internal/remote` 与手机 `internal/remoteclient`/`mobile` 已接通。与下面要点的唯一差异：端到端加密沿用 yy 的 TLS 1.3 + 证书钉扎，不引入 Noise。

1. 桌面启动时向中继注册：`hostPub = Ed25519 公钥`，`keyHash = base64url(SHA256(hostPub))`（与 yy 现有配对密钥同源）。
2. 手机扫码/输入 `keyHash` 拨号 → 中继生成一次性 `ticket`（TTL 20 s）→ 桌面 `attach` 后两端配对。
3. 配对成功后**原样转发字节流**，中继不解析；yy 的 TLS 会话在隧道内跑，证书钉扎照旧。
4. 心跳与替旧连接：新连接顶掉旧连接并回 `replaced`；连续两次心跳缺失即断。
5. 拒绝清单：不做房间、不做广播、不做持久化。

### 5.2 应用内更新（最小版）

1. 桌面/官网提供 `latest.json`：`{version, url, sha256, size, notes}`。
2. 手机启动或设置页检查；有新版则提示体积与更新说明。
3. 下载到应用私有目录 → 校验 SHA256 → 交给系统安装器（Android 8+ 需 `REQUEST_INSTALL_PACKAGES`，并处理未知来源授权）。
4. 失败回滚：保留旧 APK 直到新版本首次启动成功。

---

## 6. 未验证

1. dsh 中继在公网的真实表现（**只读文档与实现说明，未部署**）；yy 自己的 `yy-relay/1` 也只在本机回环/测试里验证，未在真实公网中继上跑过（**未实测**）。
2. yy 手机端在 4G/5G 切换、后台被杀后的重连行为（**未实测**）。
3. dsh 的 ACP 适配层代码质量与维护成本（未读源码，只读了文档目录）。
4. 鸿蒙/iOS 在 yy 的 MyGo 栈上是否可行（MyGo 目前只出 Android）。
5. yy 手机端通知能力：Android 上 MyGo 是否暴露通知 API **未核实**；若不暴露，需要平台通道或换壳。
6. dsh 的约 205 MB（实测整包 205,180,162 字节）与 yy 17 MB 的对比是"APK 文件大小"，不是安装后占用。

## 7. 下一步

1. ~~先做 P0 中继最小版（§5.1），跑通"外网手机 → 家里 PC"一条链路。~~ 已落地（2026-12-21）；下一步是在真实公网中继上实测（4G/5G 切网、中继重启、主机掉线重连）。
2. 再做 P0 应用内更新（§5.2），全量 + 校验，不做增量。
3. 补两项实测：切网/后台恢复、审批通知到达率（含 MyGo 是否支持通知的核实）。
4. 之后再评估 ACP 多后端与手机执行端是否作为独立产品线。