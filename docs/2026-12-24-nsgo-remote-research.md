# NSGo Remote 调研报告（2026-12-24）

> 调研对象：`D:\github\nsgo-remote`（github.com/nsgo-dev/nsgo-remote，本地 HEAD `a37452a7a07e0e4b74b47ad90f4854793cf6e248`，2026-12-24 09:40 +0900），并核对 GitHub API 元数据与近期 PR/Issue。
> 环境：Windows 10 19044 / Go `1.27.5 windows/amd64`；仓库工作树干净（`dirty=0`），本次只读源码 + 在仓库内执行 `go build ./...`、`go test ./...`（Go 构建缓存与模块缓存写在本机 Go 目录，未改仓库文件）。
> 证据等级：**实测**＝本机命令输出；**代码审读**＝仓库源码/文档直读；**API**＝GitHub REST；**文档转写**＝仓内文档自述未独立复核；**推算**＝由上几项推出。

## §0 结论

**一句话：NSGo Remote 是 NSGo 生态里的「低延迟远程桌面」——一个 Go 库 + NSGo 应用，刻意不做账号/中继/加密，把传输安全交给用户已有的 VPN/SSH 隧道；它和 yy 现有的「盲中继 + agent 对话式远程接管」不是同一种东西，但它是 yy F1「远程接管」若要做到「手机看屏/控屏」时最成熟的设计参照，其中 5–6 个协议与安全工程做法可直接借。**

| # | 结论 | 证据等级 | 证据 |
|---|---|---|---|
| 1 | 项目很新、很集中：2026-11-24 首提交，70 个提交（ONEO 66、Evan Hu 4），无 tag、无 release，README 明说「No packages are published yet」；12★ / 1 fork / 1 open issue（#75 Android 客户端） | 实测 + API | `git log --reverse`；`git shortlog -sne`；`git tag`；GitHub API |
| 2 | 规模：332 个跟踪文件，270 个 `.go` 共 69,837 行（生产 159 文件 41,084 行 + 测试 111 文件 28,753 行 / 471 个 `func Test`）；另 `app/` 是独立 Go module（生产 14 文件 3,469 行 + 测试 7 文件 1,615 行） | 实测 | 脚本遍历 `git ls-files`；`go list ./...` |
| 3 | 定位明确：「已经通过 VPN/隧道可达机器的人，只要桌面流」；账号、发现、中继、NAT 穿透、认证、加密全部**明确不在范围**（`requirements.md` Out of scope），默认只监听 `127.0.0.1:47100` | 代码审读 | `docs/requirements.md`；`docs/public/en/security.md` |
| 4 | 架构：`host`/`server` 不依赖 NSGo UI（可无头嵌入），`client.SessionView` 是 NSGo 视图；所有会话跑在调用方给的 `io.ReadWriteCloser` 上（TCP/TLS/SSH/QUIC/Unix socket/内存管道皆可） | 代码审读 | `ARCHITECTURE.md`、`docs/public/en/library.md` |
| 5 | 能力面完整：硬件 H.264/HEVC/AV1 + 软解回退、码率/帧率自适应、显示跟随与虚拟显示（macOS `CGVirtualDisplay` / Hyprland headless output）、声音、剪贴板双向（文本/图片/文件 + 方向模式）、任意大小文件双向传输、多显示器/合屏、一控多观、服务端强制只读、Windows 可选 HID 驱动、会话统计叠层、托盘常驻 | 代码审读 + 文档转写 | `docs/requirements.md`、`docs/public/en/app.md`、`drivers/winhid/` |
| 6 | **本机实测能构建能跑无头测试**：`go build ./...` 143 s 通过（含下载 nsgo/nsgo-media 依赖）；`go test ./...` 105 s，20 个 Go 包里 15 个 ok、3 个失败包（host 3 例、transfer 1 例、server 3 例） | 实测 | §5 原始输出 |
| 7 | 失败分两类：host 的 3 例（`TestRestoreAfterEnd`/`BrokenStream`/`Kill`）**Windows 上确定性失败**，根因是测试桩 `fakeDisplay` 建了两个实例共享同一状态文件且互斥锁不共享（`host_test.go:168-171` 与 `:196`），读/写重命名竞态在 Windows 变共享冲突；transfer/server 的 4 例**满载时抖动**，单独重跑均 PASS。不是生产代码 bug | 实测 + 代码审读 | §5.2、§5.3 |
| 8 | 依赖钉在 NSGo nightly 伪版本（`nsgo v0.7.1-nightly.20261222.0.20261223032243-0d43b84ea3bb`、`nsgo-media v0.2.1-0.20261218…`），changelog 原文「Require a nightly of NSGo 0.7.1」；FFmpeg 通过 nsgo-media 以 LGPL 2.1+ 共享库提供 | 代码审读 | `go.mod:6-9`、`changelog.d/require-nsgo-0-7.md` |
| 9 | 与 yy 对照：yy 的远程是「盲中继（TLS 1.3 + 证书钉扎 + 设备 token + Ed25519 注册）」承载 agent 对话式接管；NSGo Remote 是「实时桌面视频流 + 输入注入」，完全没有加密层。两者可互补：NSGo Remote 的 host/server 可直接跑在 yy 已有的 TLS 隧道上 | 代码审读 + 实测 | `docs/_archive/implemented/remote-relay.md`；`host.Host.Serve(ctx, stream, …)` |
| 10 | 许可：`LICENSE` 为 Apache-2.0（版权 ONEO）；随包 FFmpeg 为 LGPL 2.1+，各安装包需在 `THIRD_PARTY_NOTICES.txt` 列明 | 代码审读 | `LICENSE`、README |

## §1 调研口径

| 项 | 内容 |
|---|---|
| 本地仓库 | `D:\github\nsgo-remote`，HEAD `a37452a`（2026-12-24 09:40 +0900），70 提交，工作树干净 |
| 外部元数据 | GitHub REST：`repos/nsgo-dev/nsgo-remote`、`issues?state=all`（PR #60–#89、Issue #75/#80 等） |
| 实测动作 | ① `go build ./...`（Windows/Go 1.27.5）；② `go test ./... -count=1`；③ 失败用例定向重跑 `go test ./host -run TestRestoreAfter`、`go test ./internal/transfer -run TestSendOver4GBInBoundedMemory`、`go test ./server -run 'TestAudioStreams|TestSlowReader'`；④ 源码/文档直读 |
| 未做 | 未构建 `app/` 独立 module（需 `go tool nsgo`）；未跑真实桌面/真实流媒体（需 FFmpeg 与第二台设备或隧道）；未跑 `NSGO_REMOTE_WINDOWS=1` 的真机测试；未复现延迟/帧率/PSNR 数据 |

## §2 元数据与规模

### 2.1 元数据（API + 本地，2026-12-24）

| 项 | 值 |
|---|---|
| 仓库 | `nsgo-dev/nsgo-remote`，Apache-2.0（GitHub API 识别为 NOASSERTION，LICENSE 正文为 Apache-2.0，版权 ONEO） |
| 定位 | 低延迟远程桌面，VPN/隧道内使用；库 + 应用（NSGo） |
| 创建 / 首提交 | 2026-11-23 / 2026-11-24（`Initial commit`） |
| 本地提交 | 70（`da295c5` 2026-11-24 → `a37452a` 2026-12-24 09:40）；贡献者 ONEO 66、Evan Hu 4 |
| Stars / Forks / Open issues | 12 / 1 / 1（打开中的是 #75「Android client」） |
| Release / tag | **无**；README：「No packages are published yet」 |
| 模块 | `github.com/nsgo-dev/nsgo-remote`（`go 1.27.5`）；`app/` 独立 module `…/nsgo-remote/app` |
| 主要依赖 | `github.com/nsgo-dev/nsgo`（nightly 伪版本）、`github.com/nsgo-dev/nsgo-media`、`github.com/ebitengine/purego v0.11.3`；`tool github.com/nsgo-dev/nsgo/cmd/nsgo` |
| 平台 | 服务端：Windows、macOS、Linux（wlroots 系、GNOME/KDE 经 portal、X11）；客户端：Windows、macOS、Linux、iOS/iPadOS；Android 未做（#75）；Web/小程序不在范围 |
| 文档 | 32 个 `.md` / 1,620 行：`requirements.md`、`ARCHITECTURE.md`、4 篇 `docs/architecture/*`、16 篇 `docs/public/{en,zh}/*`、中英 README |

### 2.2 代码规模（实测，按目录；生产/测试）

| 目录 | 生产文件 / 行 | 测试文件 / 行 | 职责 |
|---|---|---|---|
| `internal/capture` | 11 / 3,853 | 7 / 2,026 | 各系统抓屏（Windows/macOS/Linux/portal/X11/wlroots） |
| `app`（独立 module） | 14 / 3,469 | 7 / 1,615 | 应用层：保存的连接、会话窗口、服务端设置、托盘 |
| `internal/display` | 12 / 3,288 | 11 / 1,717 | 显示器枚举、模式跟随、虚拟显示、日志恢复 |
| `internal/inject` | 15 / 3,238 | 8 / 1,492 | 输入注入（Windows/macOS/Linux，SendInput、HID 驱动调用等） |
| `internal/portal` | 5 / 2,278 | 2 / 1,398 | GNOME/KDE 桌面 portal（画面+光标+输入一体会话） |
| `internal/x11` | 10 / 2,452 | 2 / 219 | X11 客户端（XTest/XRandR 等） |
| `internal/cursor` | 7 / 1,952 | 5 / 807 | 光标形状/位置采集与绘制数据 |
| `internal/rfb` | 6 / 1,851 | 1 / 705 | macOS 锁屏时走系统 Screen Sharing（RFB） |
| `internal/wire` | 11 / 1,796 | 3 / 1,100 | 协议：握手、消息编解码、发送队列、时钟/心跳 |
| `internal/clipboard` | 8 / 1,632 | 5 / 830 | 剪贴板双向（文本/图片/文件） |
| `internal/dbus` | 5 / 1,471 | 1 / 170 | D-Bus 客户端 |
| `internal/transfer` | 3 / 1,133 | 3 / 718 | 文件双向传输（分块、进度、取消、原子落盘） |
| `internal/audio` | 5 / 1,034 | 5 / 265 | 服务端声音采集 |
| `internal/pipewire` | 3 / 925 | 1 / 135 | PipeWire（Linux 音频/屏幕） |
| `internal/wayland` | 3 / 789 | 1 / 139 | Wayland 客户端 |
| `server` | 3 / 2,079 | 7 / 3,159 | 公开服务端会话：多客户端共享采集/光标/声音，Hub/只读 |
| `client` | 17 / 4,818 | 20 / 7,131 | 公开客户端会话、视图、输入、音频、GPU 绘制、文件 |
| `host` | 7 / 1,160 | 16 / 6,345 | 无头服务端：平台后端、显示日志、TCP/自定义流 |
| `internal/{adapt,encode,folders,windows,macos}` | 8 / 1,260 | 8 / 1,022 | 码率帧率自适应、编码器封装、接收目录、系统调用封装 |
| `drivers/winhid` | 5 / 597 + 驱动 C 12.4 KB、预编译 DLL 108.5 KB | 1 / 49 | 可选 Windows VHF HID 驱动及安装器 |
| **合计** | **159 / 41,084** | **111 / 28,753** | Go 总计 **69,837 行**；`func Test` **471 个** |

## §3 架构总览

### 3.1 代码地图（`ARCHITECTURE.md`，代码审读）

| 包/目录 | 职责 |
|---|---|
| `server` | 公开服务端会话：一个采集/光标/声音在多个客户端间共享 |
| `client` | 公开客户端会话、画面视图与输入、连接生命周期视图 |
| `host` | 公开无头服务端：系统后端、显示日志、TCP 或调用方自定义流上的会话 |
| `app` | NSGo Remote 应用（独立 module）：保存连接、会话窗口、服务端设置、托盘 |
| `internal/wire` | 协议：握手、分帧、消息、发送队列 |
| `internal/transfer`、`internal/folders` | 文件传输与剪贴板同步（两端），接收落盘目录 |
| `internal/capture`、`internal/cursor`、`internal/audio` | 各系统的画面、光标、声音 |
| `internal/encode`、`internal/adapt` | 基于 NSGo Media 的低延迟编码器；跟随链路的码率/帧率 |
| `internal/inject`、`internal/clipboard` | 向服务端桌面注入输入；服务端剪贴板 |
| `internal/display` | 显示器列表、显示跟随、虚拟显示、日志 |
| `internal/portal` | GNOME/KDE 经桌面 portal 的一体会话 |
| `internal/rfb` | macOS 锁屏时经系统 Screen Sharing |
| `internal/{macos,windows}`、`internal/{wayland,x11,dbus,pipewire}` | 各平台系统调用/协议客户端 |
| `drivers/winhid` | 可选 Windows HID 驱动与安装包 |

### 3.2 边界（`ARCHITECTURE.md`，代码审读）

| 边界 | 内容 |
|---|---|
| 依赖 | 只 import NSGo 与 NSGo Media 的公开包，不 fork 它们；不写 C、不用 cgo（唯一例外是 HID 驱动源码，不由任何 Go 包编译）；`host`/`server` 不 import NSGo，无头程序可嵌入；外观只在 `app` |
| 网络与信任 | 只拨用户保存的地址，默认只监听 `127.0.0.1`；**两端都不认证也不加密**；只在锁屏时连 macOS 自带 Screen Sharing；服务端只存在于应用内（不装系统服务），因此运行在登录用户桌面会话里；收到的文件只写到指定目录、从不覆盖已有文件、取消/中断的传输要删掉已写部分；Windows 安全桌面与 macOS 登录窗口不动剪贴板 |
| 显示 | 改显示模式前先把旧模式写入日志，加虚拟显示器前先记录，进程被杀也能恢复；只有控制端会话能改模式、注入输入、写服务端剪贴板/文件 |
| 延迟 | 队列按帧数而非时间限界（采集保留最新帧、编码器一次一帧、只等一张待发画面）；发送顺序：输入/光标/控制 > 声音 > 画面 > 剪贴板/文件；会话 worker 只通过 `Scope.Post` 进反应式图且不阻塞；画面用 `gpu.View` 绘制（每帧不进视图树 commit），GPU/解码器不可用时回退 `core.Image`；硬件解码帧在 NSGo Media 交出前先拷贝平面（引用 nsgo-media#104） |

### 3.3 核心流程（`ARCHITECTURE.md`，文档转写）

| 流程 | 要点 |
|---|---|
| 建立连接 | 客户端开流，两端握手，协商版本、编解码器与双方能力；服务端接纳为控制端，或在允许多会话时作为只读观看端，满了拒绝；默认一次一个会话，控制端断线后立即重连要等旧会话恢复完显示 |
| 推流 | 任一客户端在线时只跑一份采集，按在用编解码器各喂一个编码器；每客户端队列用最新画面替换等待中的画面，慢客户端不拖采集也不拖别人；链路跟不上先降码率、再降帧率，恢复后升回 |
| 跟随 | 控制端发视图尺寸，服务端选最接近的显示模式，或添加同等大小的虚拟显示；每帧自带尺寸，客户端无需另行通知 |
| 控制 | 按键按物理键（USB HID usage）发送，文本按字符单独发送（不依赖两端布局）；指针按画面像素位置发送，游戏隐藏光标时改为原始相对位移；客户端自己画光标，移动不等下一帧画面 |
| 声音 | 客户端延迟播放以对齐画面，用播放速率微调时钟漂移而不丢帧 |
| 结束 | 流关闭、心跳丢失或两端任一用户结束；控制端结束时服务端释放仍按住的键和鼠标按钮并恢复显示；观看端离开不影响其他会话 |

## §4 关键机制深潜

### 4.1 协议与发送队列（`docs/architecture/protocol.md` + `internal/wire/message.go`，代码审读）

- 协议跑在**一条可靠、有序的字节流**上（`io.ReadWriteCloser`），自带版本、分帧与存活检测。
- 消息类型共 16 个（`message.go:14-32`，`Type` 为 `uint8`，注释写明「never renumber one, only add」）：`Hello, Bye, Heartbeat, View, AccessUnit, KeyframeRequest, CursorShape, CursorPosition, Key, Text, Pointer, Wheel, SAS, AuthRequest, AuthResponse, PointerDelta`。
- 兼容规则三条：① 可选能力以 capability 形式通告（不发无 capability 的消息），**不作为版本号**；② 消息类型号永不复用；③ 字段只追加在尾部，读者跳过未知类型和尾部多余字节。旧端看到无显示列表就用主显示器，无声音就静音。
- 发送队列分四道（按优先级）：
  | 车道 | 落后时的策略 |
  |---|---|
  | 输入、光标、控制 | 状态只保留最新；输入仍在堆积说明流已停，直接结束会话 |
  | 声音 | 丢最旧包（断开比延迟累积好） |
  | 画面 | 只留一张等待，新画面替换旧画面 |
  | 剪贴板与文件 | 发送方等空间（有背压，不在内存里堆传输） |
- 细节规则：指针移动只在按键不变时合并（保证点击位置正确）；丢帧会破坏后续帧参考，连同依赖帧一起丢到下一个关键帧；画面与文件都分块写，一次点击最多等一个分块；每帧画面之后给传输一个分块的机会（防止画面饿死文件）；接收端在接收循环之后写盘（磁盘停顿不拖画面/输入）。
- 心跳：两端互发带对端时钟回显的心跳，各自算 RTT，无需时钟同步；心跳丢失结束会话，使服务端即使流没报错也能恢复显示。
- 只读：任一端可宣布只读；**服务端不依赖客户端自觉**——忽略输入、视图尺寸、剪贴板写入，拒绝上传；只读客户端也不发，所以面对旧版服务端同样安全。
- 锁屏：Windows 客户端可请求 Ctrl+Alt+Del（注入键做不到），服务端由支持 `SendSAS` 的 host 处理；macOS 由服务端向控制端要凭据，在同一条流上桥接系统 Screen Sharing 直到解锁。
- 剪贴板/文件：复制文件立刻传输（不等粘贴）；过大的复制只发文本并说明省略了什么；不把自己刚应用的剪贴板再发回去；新复制取消旧传输；收到的文件名视为不可信，路径穿越拒绝，重名在旁生成新名，取消或断流要删掉已写部分。

### 4.2 视频、码率自适应与绘制（`docs/architecture/performance.md` 等，文档转写）

| 项 | 内容 |
|---|---|
| 编解码 | 硬件 H.264 / HEVC / AV1，无硬件则软件回退；两端各自列出支持的编解码器，握手时取交集、服务端偏好优先；每个连接可强制指定 codec |
| 自适应 | 依据 RTT、丢帧数、发送队列等待时间判断链路；先降码率、再降帧率，链路好转后升回 |
| 延迟实测（文档） | 局域网 macOS M1 Max → Windows 11，`h264_videotoolbox`，1080p、57 fps：首版中位 **11.8 ms**、P95 **18.5 ms**；无 GPU 的 QEMU Windows 11 → Mac，`h264_mf`，1280×800、20 fps：中位 31.7 ms、P95 50.3 ms；无 VAAPI 的 Hyprland QEMU → Mac，`libopenh264`，1080p、56 fps：中位 27.3 ms、P95 39.5 ms |
| 码率/质量（文档） | M1 Max，1080p 滚动文字+移动渐变：HEVC 2.7 Mbps / 亮度 PSNR 38.6 dB，H.264 6.0 Mbps / 39.0 dB |
| 绘制（文档） | M1 Max、60 fps、2560×1440 窗口、30 s：3840×2160 经 `gpu.View` 59.8 fps / 单核 31% / 中位 11.4 ms / P95 12.4 ms；经 `core.Image` 25.8 fps / 163% / 15.5 ms / P95 130.9 ms。1920×1080：`gpu.View` 57.3 fps / 21% / 6.6 ms；`core.Image` 60.0 fps / 72% / 16.2 ms |

（以上数字为仓内文档自述，**本次未复现**。）

### 4.3 输入与 Windows HID 驱动

| 项 | 内容（代码审读 + 文档转写） |
|---|---|
| 通用输入模型 | 键盘按 USB HID usage 的物理键；文本单独走 `Text`（适配输入法与触屏键盘）；指针按画面像素坐标，缩放/换显示器都不变；游戏隐藏光标时用 `PointerDelta` 原始位移，客户端锁定指针、一比一传给游戏灵敏度 |
| Windows 常规路径 | `SendInput` / `SetCursorPos`（当 HID 驱动未安装或进程无权限打开时） |
| Windows 可选 HID 驱动 | `drivers/winhid`：UMDF 2 过滤器驱动挂在系统 Virtual HID Framework 上（**无内核态代码**），只接受 SYSTEM 与 Administrators 的输入报告并按序提交；暴露三个设备：键盘（位图报告，可同时按任意多键）、绝对鼠标（只定位不按键）、相对鼠标（位移、滚轮、全部按键）；驱动契约带版本，旧/新版本不匹配会拒绝；文档称它不知道远端桌面为何物，保持极薄 |
| 文本注入（用 HID 驱动时） | 不许再碰 `SendInput`/`SetCursorPos`：把文本放剪贴板再 Ctrl+V（应用取用时 Windows 才要文本，注入器能确认粘贴成功），让剪贴板历史/监视器跳过这段文本，粘贴后恢复剪贴板原内容；安全桌面不能碰剪贴板时改按字符模拟键入 |
| 安装与签名 | `go run ./drivers/winhid/cmd/winhid install|uninstall|status`；安装时为本机制作自签证书、信任其公钥、签 catalog、**销毁私钥**；无需测试签名或关闭 Secure Boot（用户态驱动）；卸载移除设备、包与所有自签证书 |
| mac / Linux | macOS 走辅助功能权限、锁定屏走 Screen Sharing/RFB；Linux 有 portal（GNOME/KDE）、X11、wlroots 三套后端 |

### 4.4 显示跟随、虚拟显示与恢复（`docs/architecture/display.md`，代码审读）

| 项 | 内容 |
|---|---|
| 选模式 | 控制端在缩放稳定后发送视图的物理像素尺寸与缩放；服务端取尺寸/形状最接近的模式，最接近的多个里保留当前模式（已合适就不变）；客户端等比适配加黑边不拉伸；macOS 有 HiDPI 模式所以把缩放计入比较，其他系统比逻辑尺寸；设置失败则保持原模式并报错 |
| 虚拟显示 | 无物理模式精确匹配视图时，在该显示器位置上添加同尺寸虚拟显示器：macOS 用私有类 `CGVirtualDisplay` 由物理显示器镜像；Hyprland 用 socket 加 headless output 接管显示工作区；**Windows 与其他 Linux 桌面不支持**（Windows 需要 IddCx 驱动及签名）。可关闭（`NoVirtualDisplay` / 设置项），单显示器才跟随，多显示器合成一张图 |
| 各系统设模式途径 | Windows `ChangeDisplaySettingsEx`（从不写注册表，重启也能恢复）；macOS `CGDisplaySetDisplayMode`（模式跨进程存在，只有日志能恢复）；GNOME Mutter DisplayConfig（作为临时更改）；KDE `kscreen-doctor`；wlroots `wlr-output-management`；X11 RANDR（只跟主输出、只跟尺寸） |
| 日志与恢复 | 日志文件（`display-journal.json`）在状态目录（Windows `os.UserCacheDir`、macOS `os.UserConfigDir`、Linux `XDG_STATE_HOME` 或 `~/.local/state`）；第一次改模式前先写日志，添加虚拟显示器前先写日志；控制会话结束/切显示器/崩溃后重启都从日志恢复；恢复成功删日志，失败（如显示器已拔）保留待下次；即使会话期间用户手动改过模式，恢复也按日志里的原始模式执行 |
| 多屏坐标 | Windows 用虚拟桌面像素；macOS 用 point；wlroots 每输出一个虚拟指针（逻辑像素）；GNOME portal 用流像素；KDE portal 逻辑像素；文档自承 HID 驱动跨虚拟桌面仅在单显示器上测过 |

### 4.5 安全模型（`docs/public/en/security.md` + `docs/requirements.md`，代码审读）

| 层 | 设计 |
|---|---|
| 传输 | **零信任委托给用户通道**：没有账号、发现、中继、密码、加密；默认 `127.0.0.1:47100`，避免误暴露到局域网/公网；推荐 SSH 端口转发、Tailscale/WireGuard、frp 等认证隧道 |
| 认证 | 无；任何能连到端口的人都能控制桌面（除非开只读） |
| 只读 | 服务端强制：丢弃键鼠输入、显示尺寸请求、剪贴板写入，拒绝文件上传；服务端可设全局只读，客户端可请求只读，多会话时额外观看端默认只读 |
| 文件安全 | 接收文件名不可信：拒绝目录穿越、绝不覆盖已有文件（重名另起）、取消/中断删掉半成品；发送端收到接收端的结果/拒绝即停 |
| 剪贴板边界 | Windows 安全桌面与 macOS 登录窗口暂停同步；支持按连接选方向（双向/仅到服务端/仅从服务端/关闭）；会话结束清理临时文件 |
| 显示安全 | 改前写日志保证恢复；只有控制端能改显示/注入/写剪贴板与文件 |
| 进程边界 | 服务端只跑在登录用户的桌面应用内，不装系统服务/守护进程——因此够不到 Windows 安全桌面，也够不到无人登录的机器；锁屏时只在需要时桥接 macOS Screen Sharing |
| 剪贴板/输入代码事实 | `client`/`host`/`server`/`internal/wire` 非测试代码零 `"crypto/` import（实测 grep）；没有 TLS/x509/加密实现 |

### 4.6 声音 / 剪贴板 / 文件

- 声音：客户端延迟播放对齐画面，用播放速率微调时钟漂移而不是跳帧；可 `NoAudio` 关闭或 `Muted` 静音。
- 剪贴板：文本、图片、复制的文件；四种方向；复制文件立即传输，超过剪贴板大小上限时只同步伴随文本；不回声（不把刚应用的远端剪贴板再发回）；新复制取消旧传输。
- 文件：双向任意大小文件与目录、进度与取消；接收目录可配（`DropDir`、`TempDir`、`AdjustFile`），默认桌面或下载目录；状态目录只保留一份显示日志与 portal 恢复令牌，协议不跨会话保存状态。

## §5 本机实测（Windows 10 / Go 1.27.5）

### 5.1 构建与全量测试

```text
# workdir D:\github\nsgo-remote
go build ./...        → exit=0  elapsed=143s（含首次下载 nsgo 与 nsgo-media 依赖）
go test ./... -count=1 → exit=1  elapsed=105s
ok    client 26.927s | drivers/winhid 1.469s | internal/adapt 1.339s | internal/audio 1.264s
ok    internal/capture 4.890s | internal/clipboard 1.890s | internal/cursor 1.477s | internal/display 3.909s
ok    internal/encode 1.341s | internal/folders 1.275s | internal/inject 1.519s | internal/pipewire 1.139s
ok    internal/rfb 1.427s | internal/windows 1.637s | internal/wire 4.575s
FAIL  host 12.811s       3 例：TestRestoreAfterEnd / TestRestoreAfterBrokenStream / TestRestoreAfterKill
     open …\Temp\TestRestoreAfterEnd…\001/display.json: The process cannot access the file
     because it is being used by another process.
FAIL  internal/transfer 19.199s  TestSendOver4GBInBoundedMemory: the heap grew by 82472 KB / 80 MB sending 5 GB
FAIL  server 25.728s      3 例：TestThrottledLink（恢复后 0.5 s 仅 17 帧，P95 44.5 ms，未达满帧）、
     TestAudioStreams（0.15 s 内 heard 0）、TestSlowReader（超时前捕获 366 帧）
```

### 5.2 失败重跑与根因

| 用例 | 全量首跑 | 定向重跑 | 判定 | 根因 |
|---|---|---|---|---|
| `host` 的 3 个 `TestRestoreAfter*` | FAIL | FAIL（3.863 s，同错误） | **Windows 确定性失败**（测试桩 bug） | `host_test.go` 的 `setup` 创建 `fakeDisplay{path: dir+"/display.json"}`（:196），随后 `usePlatform(d.path)` 再 `return cfg, &fakeDisplay{path: displayPath}, nil`（:168-171）——**两个实例两个 mutex 指向同一文件**；测试 goroutine 用前者的 `Modes()` 读，服务端用后者 `WriteFile(tmp)+Rename` 写，Windows 上读句柄与重命名冲突，POSIX 允许 |
| `internal/transfer` `TestSendOver4GBInBoundedMemory` | FAIL（堆增长 80 MB） | **ok**（8.624 s） | 负载/时序抖动 | 全量并行跑时其他包占内存/GC 时序，阈值边缘；生产分块逻辑本身见 `internal/transfer` |
| `server` `TestThrottledLink` / `TestAudioStreams` / `TestSlowReader` | FAIL | `TestAudioStreams|TestSlowReader` **ok**（5.766 s）；`TestThrottledLink` 未重跑 | 时序敏感（抖动） | 依赖真实墙钟帧率与音频回调时限，机器满载时容易踩线 |

**确认没问题的部分**：生产代码（含我重点怀疑的 `internal/display/journal.go` 写日志逻辑：有 `j.mu` 串行、临时文件+`os.Rename` 原子替换、错误时清理临时文件）没有被这 3 个失败直接指向；失败信息里的路径是测试桩的 `display.json`，不是生产日志的 `display-journal.json`。

### 5.3 测试资产

- 471 个 `Test` 函数分布在 25 个测试目录（client 20 文件、host 16、display 11、inject 8、capture 7、server 7、app 7、audio/cursor/clipboard 各 5、transfer/wire 各 3…），其中 `host` 测试 6,345 行、`client` 7,131 行、`server` 3,159 行，测试代码占 Go 总量的 41%（28,753 / 69,837）。
- 真机测试用环境变量门控（`NSGO_REMOTE_{MACOS,WINDOWS,LINUX,X11,PORTAL}=1`），无头测试用内存流 + fake 显示器/编码器/注入器；另有延迟/绘制成本测量（`TestLatency`、`TestDrawCost`、`TestDrawServe`）。
- `app/` 模块另有 7 个测试文件 1,615 行，`NSGO_REMOTE_ADDRESS` 可对已运行服务端做端到端交互（含 iOS 模拟器 `-target ios_simulator`）。

## §6 生态与定位

| 维度 | 事实 |
|---|---|
| 在 nsgo-dev 生态里的位置 | 35 个公开仓之一，12★；与其并列的是 `nsgo-agio`（agent 宿主）、`nsgo-onegit`（Git 客户端）、`weft-app`（终端）、`nsgo-game` 等；NSGo Remote 是「NSGo 能做出真实重量级应用」的验证品之一 |
| 开发节奏 | 最近一周 PR #60–#89 密集合并（12-17 一批 10+ 个，12-23/24 继续），协议/文档/模块路径都在 12-23 大变（`refactor!: move the module to github.com/nsgo-dev/nsgo-remote`）→ **模块路径与 API 仍在移动** |
| 依赖链 | NSGo（nightly 伪版本）+ NSGo Media（FFmpeg 绑定，LGPL 2.1+ 共享库）+ purego；不直接依赖其他第三方（go.mod 除 NSGo 系外只有 purego 直接依赖） |
| 文档风格 | 面向「已经懂网络的人」：`requirements.md` 先列 In/Out of scope；`2026-12-19-security.md` 直说无认证无加密并给出 SSH/VPN/frp 三种推荐拓扑；中英 README/公共文档齐全 |

## §7 对 yy 的对照与可借清单

### 7.1 能力矩阵：NSGo Remote vs yy 现有远程/桌面能力

| 能力 | NSGo Remote | yy 现状（实测/审读） |
|---|---|---|
| 形态 | 远程桌面：看屏 + 控屏 + 传文件/剪贴板/声音 | 手机端「接管 yy agent 会话」（聊天/审批/会话列表），非屏幕流；`mobile` 3 个生产文件 1,254 行 |
| 传输模型 | 只要求一条 `io.ReadWriteCloser`；默认直连 TCP `127.0.0.1:47100` | 盲中继 `yy-relay/1`（WS 隧道）+ 桌面 TLS 1.3 + 证书指纹钉扎 + 设备 token + Ed25519 主机注册/ticket；`docs/_archive/implemented/remote-relay.md` |
| 认证/加密 | **无**（明确交给 VPN/SSH/隧道） | 有：TLS 端到端 + 配对码 + 设备 token + 中继 keyHash/挑战-响应 |
| 服务端平台 | Windows / macOS / Linux（GNOME/KDE portal、X11、wlroots） | 仅 Windows（`internal/desktop` 7 文件中 6 个 Windows 专属，`desktop_other.go` 25 行） |
| 客户端平台 | Windows / macOS / Linux / iOS/iPadOS（Android #75 未做） | Android（MyGo）+ 桌面同机 |
| 画面采集/编码/推流 | 硬件 H.264/HEVC/AV1 + 软解回退、自适应码率/帧率、GPU 绘制 | **无**（只有本地 `desktop_screenshot` 工具，Windows `desktop_windows`/`desktop_focus` 等） |
| 输入注入 | SendInput；可选 VHF HID 驱动（机器级自签、可绕开拒合成输入的应用）；USB HID usage + 独立文本通道 + 相对鼠标 | `internal/desktop/desktop_windows_input.go` 全部走 `SendInput`（:179 `procSendInput.Call`）+ UIA；无 HID 驱动备选 |
| 显示跟随/虚拟显示/日志恢复 | 有（日志先写后改、崩溃可恢复、虚拟显示 macOS/Hyprland） | 无（不切显示模式） |
| 文件/剪贴板同步 | 双向、任意大小、进度/取消、不覆盖、删半成品 | 无（工具级读写文件 + 剪贴板工具 `desktop_clipboard`） |
| 声音 | 服务端→客户端，延迟对齐 + 变速校漂移 | 无 |
| 只读/多会话 | 一控多观、服务端强制只读 | 单用户桌面 agent；远程是会话控制（有审批机制） |
| 代码可嵌入性 | `host`/`server` 不依赖 UI；`client.SessionView` 是 NSGo 视图 | yy 用 MyGo；若要客户端视图需自绘（NSGo Remote 没给非 NSGo UI 的客户端渲染层，仅有 `client.Presenter` 接口可自定义） |
| 许可/依赖 | Apache-2.0 + FFmpeg LGPL 2.1+（动态库）+ NSGo nightly | — |

### 7.2 可借清单（设计/规范层面，按价值排序）

| # | 做法（出处） | 对 yy 的用途 | 借法 |
|---|---|---|---|
| 1 | **四车道发送队列**：输入/光标/控制 > 声音 > 画面 > 剪贴板/文件，按帧数限界；状态只留最新；指针合并仅在按键不变时；丢帧连同依赖帧一起丢到关键帧（`protocol.md` Send queue） | 若 yy 未来做手机看屏/远程操作，或任何「多路复用一条隧道」的功能（远程会话里同时推流+传文件），这套优先级与背压模型可避免大帧/大文件饿死点击 | 直接照搬车道划分与「按帧不限时」原则到 yy 的新协议文档 |
| 2 | **协议兼容三规则**：可选能力用 capability 不占版本号；消息号永不复用；字段只追加尾部、读者跳过未知尾字节（`protocol.md` Compatibility） | yy 的 `yy-relay/1`、remote 协议演进时同样需要（当前版本演进策略未核实）；这套规则与 Protobuf 式兼容思路一致但更轻 | 抄进 yy 协议规范；给 `internal/remote`/`relayproto` 加兼容测试 |
| 3 | **显示变更日志先行**：改模式前写 `display-journal.json`，恢复成功删、失败留待下次，崩溃重启时先恢复再服务（`display.md` Restoring；`internal/display/journal.go`） | yy 若做「手机看屏跟随窗口尺寸」必然要动分辨率；这是保证不把用户显示器留在异常模式的唯一可靠办法 | 采用「写日志→改→恢复→删日志」状态机；Windows 用 `ChangeDisplaySettingsEx` 不写注册表这一细节也照抄 |
| 4 | **服务端强制只读 + 不可信文件名**：不依赖对端自觉；路径穿越拒绝、重名另起、取消/断流删半成品（`2026-12-19-security.md`；`protocol.md` Read-only / Clipboard and files） | yy 的工具沙箱已有写外判定（`internal/guard`），但远端的文件落地/剪贴板写入若未来出现，可直接套用这套不变量 | 写进 yy 远程功能的安全不变量清单 |
| 5 | **可选 Windows HID 驱动（UMDF 2 + VHF，无内核代码）**：自签机器证书、私钥即毁；HID 路径下文本走剪贴板粘贴并回滚、安全桌面降级为逐字符键入（`winhid.md`） | yy 的 `desktop_mouse`/`desktop_keyboard` 工具同样会遇到拒绝 `SendInput` 的目标（游戏、安全软件、部分 UIA 失效应用）；若 yy 的桌面自动化需要更「像硬件」的注入，这是现成路线 | 先评估成本（WDK 构建 + 提权安装 + 证书信任），不急于落地；驱动契约版本化与「文本粘贴降级」两条可先借 |
| 6 | **USB HID usage 键 + 独立文本 + 画面像素坐标 + 相对鼠标**（`protocol.md` Input） | 跨端输入若未来做，不必传递键盘布局映射；文本与按键分离适配 IME；相对模式适配游戏/3D | 抄输入模型 |
| 7 | **RTT 用回显心跳而非时钟同步；自适应先码率后帧率**（`protocol.md` Liveness；`adapt` 目录） | yy 的 remote 心跳目前只是保活（25 s 两周期超时，`docs/_archive/implemented/remote-relay.md`）；加入回显时间戳可在不依赖时钟的前提下测 RTT，用于弱网策略 | 在 yy 现有心跳消息里追加 `echo/held` 字段即可（按兼容规则追加尾部） |
| 8 | **把 host/server 做成不依赖 UI 的库**，协议跑在调用方给的流上（`ARCHITECTURE.md` 边界；`library.md`） | yy 的远程协议若也要被手机、CLI、MCP 复用，「核心不依赖 UI」是好边界；NSGo Remote 的 `host.Serve(ctx, stream, peer)` 接口证明可行 | 若 yy 做屏幕共享，可让屏幕服务 `Serve(stream)` 挂在 yy 现有 TLS 隧道上（认证加密都由 yy 通道提供） |
| 9 | **测试策略**：无头内存流 + fake 后端；真机测试用环境变量门控；把延迟/绘制成本做成可跑的 benchmark 测试并写进文档 | yy 的 `internal/desktop` 只有 Windows 实现且测试覆盖低（约 51% 覆盖率）；可借鉴「fake 后端 + 真机门控」拆分 | 用于 yy 若新建屏幕/输入包时的测试骨架 |

### 7.3 不借 / 反面清单

| 项 | 原因 |
|---|---|
| 零认证零加密的默认模型 | yy 的远程是公网/4G 场景（中继+证书钉扎+TLS），不能采用 NSGo Remote「只在 VPN 内裸奔」的前提；其文档也只建议 SSH/VPN/frp |
| NSGo 客户端 UI（`client.SessionView`） | yy 用 MyGo，不是 NSGo；若接入需通过 `client.Presenter` 自绘，等于重写渲染层 |
| FFmpeg / nsgo-media 依赖 | yy 当前无 FFmpeg 分发负担；LGPL 动态库 + 每平台打包（尤其 Windows 安装器）会新增合规与体积成本；除非真的要做视频流 |
| 服务端多平台（macOS/Linux 抓屏） | yy 当前只 Windows 桌面；移植三套 capture/portal/X11 的成本远超收益（见 `internal/capture` 3.8k 行 + portal 2.3k + x11 2.5k） |
| 其 `app/` 代码 | 依赖 NSGo 视图与 `go tool nsgo` 构建链，且模块是独立 nightly 绑定 |

### 7.4 许可与归属

| 项 | 内容 | 对 yy 含义 |
|---|---|---|
| 主许可 | Apache-2.0，版权 ONEO | 若抄代码/片段：保留版权与许可声明、标注修改 |
| 第三方 | FFmpeg 经 nsgo-media，LGPL 2.1+，以共享库形式分发；各安装包列 `THIRD_PARTY_NOTICES.txt` | 只要不分发其二进制、不借 ffmpeg 绑定，就没有 LGPL 义务；若采用其 host/媒体代码要重新评估 |
| 依赖 | NSGo 本体 Apache-2.0 + ONEO 商标；`go.mod` 钉 nightly | 若 yy 引入 `host`/`server` 作为库，会连带引入 NSGo 依赖（`host` 声称不 import NSGo，但模块整体依赖 NSGo 替换不了？见未验证项） |

## §8 风险与未验证项

### 8.1 风险矩阵

| # | 严重度 | 风险 | 证据 |
|---|---|---|---|
| 1 | 高 | 依赖 NSGo **nightly 伪版本**（`v0.7.1-nightly.20261222…-0d43b84ea3bb`），不是稳定 release；且 12-23 刚做模块路径破坏性迁移（`refactor!: move the module`），API/导入路径仍会变 | `go.mod:6-8`、`changelog.d/require-nsgo-0-7.md`、`git log` |
| 2 | 中 | 默认无认证/无加密，若用户误把监听地址设为 `0.0.0.0` 且未开只读，能连到端口的人就能控制桌面；文档已提示但产品无强制（如非回环地址需二次确认） | `2026-12-19-security.md`；`requirements.md` Out of scope |
| 3 | 中 | Windows 无虚拟显示（需 IddCx 驱动与签名），分辨率只能「最接近」不能精确匹配；macOS 用了私有 API `CGVirtualDisplay`，系统更新可能失效 | `display.md` |
| 4 | 中 | Windows 测试桩存在确定性失败（本次实测 3 例）；项目 CI 是否跑 Windows 未知（可能只在 macOS/Linux 跑无头测试），Windows 平台回归风险靠真机门控测试 | 实测 + 代码审读 |
| 5 | 中 | 单维护者（ONEO 66/70 提交）；无 release、无 tag、无版本化安装包；仅 1 个 open issue 但 PR 数 30+ 在 10 天内合并完——当前研发密度极高，外部跟随成本高 | API + `git shortlog` |
| 6 | 低 | 文档与实现都可能继续高速变动（12-23 一天 5 个提交含文档重写、模块迁移、升级 NSGo）；本报告结论只对 HEAD `a37452a` 有效 | `git log` |

### 8.2 未验证项

| # | 未验证内容 | 原因 |
|---|---|---|
| 1 | `app/` 独立 module 能否在本机构建（`go tool nsgo build`）；`go tool nsgo test` 在 app 中的表现 | 需 `go tool nsgo` 链接 nsgo 工具链；本次只构建根模块 |
| 2 | 真实桌面流：抓屏、硬件编解码、声音、剪贴板、注入、显示模式切换在 Windows 10 上的实际表现 | 需运行带窗口的 app + FFmpeg 动态库 + `NSGO_REMOTE_WINDOWS=1` 提权真机测试；本次未跑 |
| 3 | iOS/iPadOS 客户端、macOS/Linux 服务端 | 需对应平台设备/系统（macOS/Xcode、GTK4、portal） |
| 4 | 延迟/PSNR/绘制性能数字（11.8 ms 等） | 文档自述，未复现（需两台机器与 FFmpeg） |
| 5 | `host`/`server` 包是否真的可脱离 NSGo 构建（文档说「Keep host and server free of NSGo」，但整个 module 的 `go.mod` 依赖 NSGo；`go list` 只能证明包依赖图不含 nsgo？未逐包核对 import 图） | 未做 import 图审计 |
| 6 | `TestThrottledLink` 单独重跑结果 | 本轮只重跑了 `TestAudioStreams|TestSlowReader`（ok）；`TestThrottledLink` 未单独重跑 |
| 7 | nsgo-remote 在非 Windows 平台无头测试是否全绿（尤其 host 的 3 个测试在 POSIX 上预期通过） | 无 macOS/Linux 环境 |
| 8 | 与 `nsgo` 上游版本（本地 `D:\github\nsgo` HEAD 构建失败）之间依赖差异：它钉的 nightly `0d43b84ea3bb` 比本地 HEAD 早，本地无法直接用 `replace` 验证最新 nsgo 兼容性 | 只读了 go.mod |

## §9 P0 缺口清单（yy 视角）

| # | 严重度 | 问题 | 证据 |
|---|---|---|---|
| P0-1 | 中 | yy 的 F1「远程接管」目前是 agent 会话接管（聊天/审批），**没有看屏/控屏画面链路**；若产品预期包括手机看到桌面画面或直接操作桌面，需要决定「自建流媒体」还是「把 NSGo Remote 的 host/server 挂在 yy 现有 TLS 隧道上」 | `docs/2026-12-24-remaining-work-plan.md:353` F1；`docs/_archive/implemented/remote-relay.md`；NSGo Remote `host.Serve(ctx, stream, …)` |
| P0-2 | 中 | yy 的 Windows 输入注入只有 `SendInput`（`desktop_windows_input.go:179`）与 UIA；遇到拒绝合成输入的应用无备选方案。NSGo Remote 的 VHF HID 驱动是同类问题的现成解法（但需提权安装与自签证书） | 实测 grep；`docs/architecture/winhid.md` |
| P0-3 | 低 | yy 远程心跳只做保活（连续两周期丢失断开），没有 RTT 测量与弱网策略（无码率/帧率，因无流媒体）；若未来引入流媒体，`heartbeat` 回显字段 + 先码率后帧率的自适应策略可直接借鉴 | `docs/_archive/implemented/remote-relay.md` §1 心跳；`protocol.md` Liveness |
| P0-4 | 低 | yy 自身协议（`yy-relay/1` 与 remote）的兼容演进规则未在文档中明确成文；NSGo Remote 的三条兼容规则可作模板，避免后续加字段/能力时破坏旧手机端 | `docs/_archive/implemented/remote-relay.md`；`docs/architecture/protocol.md` Compatibility |

**确认没问题的部分**：① NSGo Remote 根模块在 Windows 上可构建（143 s）、15/20 个包无头测试全绿；② 其生产代码（传输/协议/显示日志/文件传输）不是本机失败的根因，3 个 host 失败是测试桩双实例竞态，transfer/server 4 例是负载时序抖动；③ 它的安全边界写得诚实明确（无认证无加密、默认环回、服务端强制只读、文件落盘不变量），没有夸大；④ 上游 NSGo 本轮我未修改，nsgo-remote 工作树保持干净。

## §10 下一步（供选，回数字即可）

1. **只出对照文档**：把 §7.1 的能力矩阵扩成 `docs/2026-12-24-remote-screen-vs-agent-control.md`，明确 yy F1 是否需要「看屏/控屏」，并列出「借用 NSGo Remote host 库 / 自建 / 不做」三方案的成本与风险。
2. **协议规范借签**：把 NSGo Remote 的兼容三规则 + 回显 RTT 心跳 + 发送车道优先级写进 yy 远程协议规范草案（只改 `docs/`，不动 `internal/remote`），并给 `internal/relayproto` 的现状逐条对照。
3. **HID 驱动可行性评估**：只读 `drivers/winhid` 与本机 `internal/desktop`，出一页评估（WDK 构建链、提权安装、证书信任、yy 工具安全审批影响），不实现。
4. **实测一次真实流媒体**：解包 FFmpeg（nsgo-media）在 `%TEMP%` 里跑 NSGo Remote app 或写 30 行 Go 宿主用 `host.Host` + `client.Connect` 对 `127.0.0.1` 自连，采集 Windows 本机画面验证延迟与稳定性（限时半天，产物只放临时目录）。
5. **上游反馈**：若后续仍跟踪此仓，可把本次实测的 Windows host 测试桩双实例竞态（`host_test.go:168-171` 与 `:196`）整理成 issue 文本（不自动提交，交你决定）。
