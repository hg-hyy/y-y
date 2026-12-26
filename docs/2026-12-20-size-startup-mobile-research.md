# yy 体积、启动速度与手机端可行性实测

> status: reference · date: 2026-12-20 · 基线：`HEAD 4131552`（工作区带未提交改动）· 环境：Windows 10 19044 x64 / go1.27.5 / MyGo v1.0.0-beta.13
>
> 口径声明：本文数字均为**本机实测**（除标注「推算」外），测量使用临时副本，未改动生产代码。复现命令见 §1。

## 0. 结论

1. **体积**：分发体积已经很小（安装包 14.7 MB，约为 exe 的 23%），装完占盘 65.6 MB。exe 里 **47% 是 Go 元数据**（pclntab 20.4 MB + 类型表 8.7 MB + funcdata 3.0 MB），纯压缩空间有限；真正的减法在依赖：把 `run_script` 的 goja 引擎剥离，实测 **-14.9 MB（-22.0%）**，安装包降到 12.3 MB。UPX 能压到 14.7 MB，但窗口出现从 0.30 s 变成 **1.95 s**，不建议。
2. **启动**：热启动（到窗口可交互）约 **0.30 s**，冷启动 0.5–1.1 s，进程+运行时初始化本身只要 27 ms。窗口出现前的时间约四成（123/309 ms）花在**历史会话恢复（56 ms）与最新会话加载（67 ms）**，首帧绘制约 104 ms。把这两块挪到首帧之后，窗口可到约 0.18 s（推算，未实现）。
3. **手机端**：MyGo 框架支持 iOS/Android 原生 UI（Metal / OpenGL ES、触摸、安全区、挂起恢复），yy 的核心代码也基本可跨平台（**Linux 交叉编译通过**：`GOOS=linux CGO_ENABLED=0 go build ./cmd/yy` 退出码 0）。但产品层缺三样：**单栏手机布局**（现最小宽度 1073 px、三栏）、**移动工具面**（bash 是 PowerShell、桌面组仅 Windows、终端库无 android/ios 产物）、**移动平台层**（无 OS 沙箱、DPAPI 退化为明文）。本机 Android 构建只缺 NDK，iOS 必须有 Mac。结论：技术上可行，工作量是「重做 UI + 裁剪工具面 + 新增平台层」，不是加一个 `-platform` 参数。

## 1. 方法（可复现）

| 项 | 命令 | 产物 / 结果 |
|---|---|---|
| 开发构建基线 | `go build -trimpath -ldflags "-s -w -H=windowsgui" -o yy-strip.exe ./cmd/yy` | 67,759,616 B（仓库内 yy.exe 67,719,168 B） |
| 官方打包 | `go tool mygo build -version 0.2.0 -o <tmp>` | yy.exe 66,593,792 B + `yy-setup-0.2.0-amd64.exe` 15,446,336 B |
| 归因（节） | 自写 `debug/pe` 小工具读节表 | §2.2 |
| 归因（包） | `go tool nm -size yy-full.exe`（未剥离副本），按包名汇总、剔除 BSS | §2.2 |
| 压缩对照 | 7-Zip `-t7z -mx=9` / `-tzip -mx=9`；UPX 5.3.1 `--best --lzma` | §2.3 |
| 启动阶段 | 临时副本注入 `profMark()`（写 `%USERPROFILE%\.yy\logs\yy.log`，毫秒时间戳），跑 4 轮 | §3.2 |
| 到窗口时间 | `Start-Process` + 5 ms 轮询 `MainWindowHandle`，每轮结束后强制结束 | §3.1 |
| 交叉编译 | `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build ./cmd/yy`；`GOOS=android …`；`go tool mygo build -platform android|ios` | §4.2 |

说明：`-s -w` 的收益单独测过——未剥离 94,479,360 B → 剥离 67,759,616 B，**省 26.7 MB（28.3%）**，这项已经在用。

## 2. 体积

### 2.1 现状

| 形态 | 字节 | MiB | 说明 |
|---|---:|---:|---|
| 未剥离构建 | 94,479,360 | 90.1 | 仅作对照，DWARF + 符号表占 26.7 MB |
| 开发构建（build.cmd） | 67,759,616 | 64.6 | `-s -w -trimpath -H=windowsgui` |
| **mygo 生产构建** | **66,593,792** | **63.5** | 额外加 `mygo_noinspector`、`mygo_nodownload` 两个 tag（-1.17 MB） |
| **安装包（NSIS/LZMA）** | **15,446,336** | **14.7** | 压缩率 23.2% |
| 装完占盘（exe + ghostty-vt.dll） | 68,767,744 | 65.6 | DLL 2.17 MB 在 exe 内还有一份内嵌副本，见 §2.3 |

对照：免安装 zip 若用 deflate，67.7 MB 的 exe 实测压到 20.0 MB；用 7z/LZMA 是 13.75 MB。也就是说**分发环节已经没有多少水分**，能省的是「解压后的盘上体积」。

### 2.2 构成（剥离后 67.76 MB 的 PE 节）

| 节 | 字节 | MiB | 内容 |
|---|---:|---:|---|
| .text | 28,198,912 | 26.9 | 编译后的机器码 |
| .rdata | 33,471,488 | 31.9 | 只读数据：`runtime.pclntab` 20.4 MB、类型符号 8.7 MB（`type:*` 本体 8.4 MB）、`go:func.*` 3.0 MB、字符串 0.7 MB、内嵌 DLL 2.17 MB、其余 rodata |
| .data | 4,701,696 | 4.5 | 可写数据（虚拟大小 39.0 MB，其中 BSS 34.3 MB） |
| .pdata + .reloc + .rsrc + .idata | 1,384,960 | 1.3 | 异常表、重定位、图标/版本资源 |

要点：

- **元数据占 32.1 MB（47.3%）**：pclntab（GC / 栈回溯 / panic）与类型表是 Go 运行时的必需项，`-s -w` 也删不掉；这是 60 MB 级体积的主因，不是「依赖太多」。
- **BSS 里 33.6 MB（33,554,432 B，32 MiB）来自 `crypto/internal/fips140/drbg.memory`**（Go 1.27 的 FIPS 模块预留）。它不占磁盘，但计入进程提交内存——实测私有内存 78–80 MB，工作集 68 MB。
- 文件支撑的包体积（text + data，剔除 BSS）：`runtime`（含 pclntab）22.1 MB、`mygo` 全家 7.5 MB、`openai-go` 全家 8.7 MB（顶层包 1.3 + param 1.1 + responses 0.9 + live 0.4 + 其余）、`x/text` 2.0 MB、`goja` 2.1 MB、`agent-framework-go` 0.77 MB、`mcp` 0.40 MB。

### 2.3 可选手段（实测 / 推算）

| 手段 | 实测结果 | 代价 / 风险 | 评价 |
|---|---|---|---|
| `-s -w -trimpath`（已在用） | 94.48 → 67.76 MB | 无 | 已榨干 |
| mygo 生产 tags（已在用） | 67.76 → 66.59 MB | 丢 inspector / 内置下载器 | 已榨干 |
| **剥离 `run_script`（goja）** | **67.76 → 52.86 MB（-14.90 MB，-22.0%）**；生产构建 51.85 MB；安装包 15.45 → **12.29 MB** | 失去 JS 脚本折叠工具；需 build tag 或改为可选组件 | **性价比最高**，见 §6-1 |
| 内嵌 DLL 压缩 | DLL 2,173,952 B → LZMA 671,611 B（-1.50 MB） | 首启解压一次（几 ms）；需改 `native_windows.go` | 可做，收益中等 |
| 安装包不带 ghostty-vt.dll | 装完占盘 -2.17 MB；安装包约 -0.67 MB（DLL 的 LZMA 体积） | DLL 已在 exe 内嵌并由首启释放到缓存，双份基本冗余；但 exe 旁这份是「缓存写入失败」时的回退（`native_windows.go`） | 需改 release 脚本/打包规则 |
| UPX 5.3.1 `--best --lzma` | 67.76 → **14.66 MB（21.6%）** | 窗口 0.30 → **1.95 s**（+1.6 s，3 轮稳定）；裸机杀软/企业策略误报风险；将来上 Authenticode 会破签 | **不建议** |
| 分发改 7z/LZMA | 67.7 MB exe → 13.75 MB（现 zip 20.0 MB） | 用户需 7-Zip 解压 | 可选，收益 -6 MB 下载量 |

> 关于签名：仓库内 yy.exe 与 UPX 后副本 `Get-AuthenticodeSignature` 均为 NotSigned；更新包走 Ed25519（mygo.json 公钥），所以 UPX 目前不破坏「更新验签」，但会挡住以后给 exe 做代码签名。

**下限推算**：现有依赖集下，32.1 MB 元数据 + 26.9 MB 代码 ≈ 59 MB 是「不删功能」的地板；去 goja 后实测 52.9 MB，与推算吻合。

## 3. 启动速度

### 3.1 现状（生产构建，热启动）

| 指标 | 实测 | 备注 |
|---|---:|---|
| 进程 + 运行时 + 命令分发（`yy --version`） | 25.7–28.4 ms（中位 27.2） | 不含窗口，纯初始化地板 |
| 到窗口句柄出现（热） | 296 / 296 / 345 ms | 3 轮，生产构建 |
| 到窗口句柄出现（冷，首次/新文件） | 0.52–1.08 s | 受磁盘与 Defender 首扫影响，未做清缓存 A/B |
| 工作集 / 私有内存 | 67.8–68.9 MB / 78.2–79.9 MB | 窗口出现后 1.5 s |

### 3.2 阶段分解（4 轮中位，Main → 窗口就绪 ≈ 309 ms）

| 阶段 | 中位 (ms) | 区间 (ms) | 占比 | 说明 |
|---|---:|---:|---:|---|
| 配置加载 + 验签 | 15.7 | 14.4–20.9 | 5% | config.json + seal 校验 |
| 终端库校验 | 6.6 | 6.0–12.0 | 2% | 每次启动读 2.17 MB + SHA-256 |
| 历史会话恢复 | 55.9 | 49.5–88.1 | 18% | `session.List` + 逐个 `session.Repair`（20 个会话） |
| 最新会话加载 | 67.3 | 63.1–98.4 | 22% | 读 transcript 并建 turn（当前聊天仅 3.5 KB，仍 60+ ms） |
| 其余 newApp | ~10 | — | 3% | 图标解码、项目、定时任务等 |
| 窗口创建 + 视图构建 | 46.9 | 42.1–64.0 | 15% | `mygo.NewWindow` + `view()`（视图函数本身约 6–9 ms） |
| **首帧布局 + 绘制** | **103.9** | 88.1–118.1 | **34%** | `syncWindowButtons` 到首帧呈现，含字体/图集/布局 |
| 托盘 | 2.1 | 1.1–2.1 | <1% | `mygo.NewTray` 本身只要 2 ms |

和「进程 27 ms 地板」相加，与测得的 0.30 s 窗口时间对得上。

### 3.3 可优化项

| 手段 | 依据（实测） | 预计收益 | 风险 |
|---|---|---:|---|
| 会话懒恢复：先只读 meta 列表，正文进首帧后补 | 恢复 56 ms | **-50 ms** | 侧栏秒开、标题需先用 meta |
| 最新会话延后加载（骨架屏 → 填充） | 67 ms | **-60 ms** | 需处理「首帧空白 vs 已读」状态 |
| 终端库校验改按缓存目录名（目录名就是 SHA） | 6.6 ms | -5 ms | 缓存被替换时不再发现（可加 size+mtime 兜底） |
| 首帧专项：延迟侧栏/面板/历史 turn 渲染 | 104 ms | 未拆解，**估算 -30~-60 ms** | 需 mygo 侧指标，风险中 |
| 登录启动常驻托盘（已有开关） | 二次激活 0 ms（单实例锁直接前置窗口） | 感知启动≈0 | 常驻内存 68 MB |
| 异步化托盘/快捷键/更新检查 | 已只占 2 ms + 后台 | ≈0 | 无 |

把前两项做完，窗口约 **0.18–0.20 s**（推算）；再叠首帧优化才有机会进 0.15 s。

**不建议**：UPX（+1.6 s/次）、`-gcflags` 激进参数（体积/性能反向）、把 exe 拆多个 DLL（Go 在 Windows 不支持 plugin，加载器改造大）。

## 4. 手机端

### 4.1 框架层：支持

MyGo 自带手机目标（`docs-zh/mobile/`）：同一套 Go 代码 + 原生 UI 在 iOS（Metal）与 Android（OpenGL ES）绘制，网页窗口走系统 WebView；提供触摸（`FingerDown/Move/Up`）、安全区布局、软键盘、TalkBack/VoiceOver、`suspend/resume`、状态恢复（`mygo.KeepState`）。手机上没有的桌面能力（菜单栏、托盘、Dock、全局快捷键、更新器）是**空操作**。

### 4.2 实测构建

| 尝试 | 结果 |
|---|---|
| `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build ./cmd/yy` | **通过**（exit 0）——非 UI 代码的平台抽象齐全 |
| `GOOS=android GOARCH=arm64 CGO_ENABLED=0 go build` | 失败：mobile 宿主需要 cgo（`undefined: cgo.Dlopen`、`onUIThread`、`hostLog`） |
| `go tool mygo build -platform android` | 失败：**no Android NDK**（本机已装 SDK API 37、adb、JDK 17、模拟器；只缺 NDK） |
| `go tool mygo build -platform ios` | 失败：**iOS apps build on a Mac with Xcode**（本机 Windows，无法产出 .ipa） |

### 4.3 移植阻塞清单

| 维度 | 现状（可查证据） | 移动端后果 |
|---|---|---|
| 布局 | `minWidth = 252+500+320+1 = 1073 px`，三栏（会话列表 / 聊天 / 面板），`internal/app` 非测试 125 文件、24,765 行 | 手机 360–430 pt 宽放不下；需单栏 + 手势抽屉 + 面板改全屏页 |
| 桌面工具组 | `toolsurface` 中 `desktop` 组 `Requires: windows`；`bash` 在 Windows 是 PowerShell；`rg`、`install`、`script` 依赖本地进程 | 手机上 bash/桌面/安装类工具无意义，须按平台隐藏 |
| 终端 | `ghostty-vt` 只有 darwin/linux/windows 六种产物，**没有 android/ios**；`native_windows.go` 只内嵌 windows-amd64 | 移动端没有终端面板（除非自行交叉编译 libghostty-vt） |
| 沙箱 | `ossandbox` 只有 Windows（Low 完整性 + Job）与 Linux（Landlock）后端，其他平台 `Supported()=false` 且**fail closed** | 手机上 bash 沙箱不可用，安全模型降级为「不给 shell」 |
| 密钥密封 | `dpapi` 非 Windows 实现是**明文透传**（仅靠 0600） | 配置文件/审批记录的密封强度下降 |
| 桌面外壳 | 托盘、全局快捷键、更新器、单实例前置 | mygo 在手机上是空操作/商店更新，需产品口径说明 |
| 生命周期 | 手机是「单屏 + 可被系统杀死」 | 需 `OnSaveState` 保存草稿/滚动位置；长任务要可恢复 |

### 4.4 路线对比

| 路线 | 做法 | 代价 | 适用 |
|---|---|---|---|
| A. 原生手机版（同一套 Go） | 装 NDK（Android）/ 备 Mac（iOS）→ 单栏响应式视图 → 工具面按平台裁剪 → 平台层（无终端/无沙箱/密钥改用 Keychain/Keystore） | 大：UI 重做为主，工具面/平台层次之 | 手机是产品目标时唯一「一套代码」路线 |
| B. 瘦客户端 | 桌面 yy 增加 `serve`（HTTP/WS，复用 headless 核心），手机用 PWA/浏览器 | 中：需要新的远程鉴权 + 传输层 + 审批交互；不碰 UI | 只要「手机上看进度/批准/继续对话」 |
| C. 不做 | 手机浏览器打开产物 HTML / 用桌面远程工具 | 0 | 手机不是目标用户 |

## 5. 未验证项

1. **真机/模拟器运行**：本机无 NDK，Android 只验证到「构建前置检查」；iOS 无 Mac，完全未验证。
2. **UPX 的启动开销构成**：1.95 s 里有多少是解压、多少是 Defender 实时扫描，未拆分；也未测企业 AV 策略下的误报率。
3. **安装包 DLL 双份**：已用 7z 列包确认安装包含 `ghostty-vt.dll`（2,173,952 B，与 `yy.exe`、`.mygo-files` 同装）；exe 内另有一份内嵌副本并首启释放到缓存；删除随包 DLL 后「缓存写不进去」的回退路径失效，未实测。
4. **首帧 104 ms 的内部归因**：字体栅格化 / 字形图集 / 着色器 / 布局各占多少，未插桩到 mygo 内部。
5. **冷启动分布**：未做「清空文件缓存 → 冷/热 A/B」，0.52–1.08 s 只是首次启动观察值。
6. **去 goja 的产品影响**：`run_script` 是可选工具组（默认关闭），但删除后 prompt/评测/golden 需同步；只做了体积变体，未跑测试与评测。

## 6. 下一步

1. **把 `run_script` 变成可选构建**（`-tags` 或独立组件）：体积 -14.9 MB、安装包 -3.2 MB；同步 toolsurface/prompt/eval 与 docs 门禁。
2. **启动优化原型**：会话懒恢复 + 首聊延后到首帧后 + DLL 校验按目录名；目标窗口 ≤0.20 s，并加一个启动基准测试防回归。
3. **首帧专项测量**：给 mygo 首帧插桩，拆字体/着色器/布局；再决定是否延迟渲染侧栏与历史 turn。
4. **Android 空壳验证**：装 NDK，在现有模拟器上跑 mygo 空壳 + yy 核心（只读工具、无终端/沙箱），估算单栏 UI 的真实工作量。
5. **打包口径收口**：免安装包改 7z/LZMA（20.0 → 13.8 MB），并确认安装包是否还需要随带 ghostty-vt.dll。

## 7. 交叉验证（2026-12-20 12:45–12:50，同一工作区）

复验方式：核对源码/依赖源码，重新运行 PE 节表与 `go tool nm -size` 归因，重算压缩产物，重跑 `GOOS=linux` 交叉编译，7z 列安装包内容。**未能复验**的是依赖插桩或真机/长时间运行的项（启动各阶段耗时、冷启动分布、内存、UPX 启动开销、Android/iOS 构建失败、首帧内部归因、去 goja 后的测试/评测），这些仍按原文口径保留。

| 项 | 原文 | 复验结果 | 结论 |
|---|---|---|---|
| 开发构建 | 67,759,616 B | 同树重编 67,759,104 B（差 512 B） | ✓ |
| 生产构建 / 安装包 / 装完占盘 | 66,593,792 / 15,446,336 / 68,767,744 B | 一致；7z 列包：`yy.exe` + `ghostty-vt.dll` + `.mygo-files` | ✓ |
| 安装包含 DLL（§5-3） | 未实测 | 已确认含 `ghostty-vt.dll` 2,173,952 B | 已补 |
| 去 goja | 52.86 MB（-14.9 MB）/ 生产 51.85 / 安装包 12.29 MB | 52,859,904 / 51,850,752 / 12,292,221 B，差值 14.90 MB（-22.0%） | ✓（百分比已改） |
| 压缩产物 | 7z 13.75 / zip 20.0 / UPX 14.66 MB | 13,753,597 / 20,040,074 / 14,656,512 B | ✓ |
| 签名 | 均 NotSigned | `Get-AuthenticodeSignature` 均 NotSigned | ✓ |
| 生产 tags | `mygo_noinspector`、`mygo_nodownload` | mygo v1.0.0-beta.13 `cmd/mygo/build.go` 中确实设置；差值 1.17 MB | ✓ |
| 元数据 | 19.9 + 8.2 + 2.9 = 31.0 MB（45.8%） | 20,387,960 + 8.66 MB + 2,989,320 = 32.06 MB（47.3%） | 已改 |
| BSS / drbg | 32.7 MB | `drbg.memory` 33,554,432 B（33.6 MB / 32 MiB）；BSS 34,258,016 B | 已改 |
| 包体积 | openai-go 4.3 / mygo 6.4 / runtime 21.0 MB | openai-go 全家 8.68（顶层 1.28+param 1.08+responses 0.92+live 0.36+…）、mygo 7.50、runtime 含 pclntab 22.07 | 已改 |
| 安装包去 DLL 收益 | -2.17 MB 安装体积 | 安装包只省 DLL 的压缩体积（≈0.67 MB），占盘才省 2.17 MB | 已改 |
| `internal/app` 规模 | 125 文件 / 23,246 行 | 125 文件 / 24,765 行（HEAD 为 118 / 23,040） | 已改 |
| Linux 交叉编译 | exit 0 | 本次重跑 exit 0（23 s） | ✓ |
| 移动端事实 | minWidth 1073；desktop 组 RequiresWindows；bash=pwsh；ghostty 六产物无 android/ios；ossandbox 仅 win/linux 其余 fail-closed；dpapi 非 Windows 透传；SDK API 37 + adb + JDK17 + 无 NDK | 逐项核对源码与依赖源码，一致 | ✓ |
| 启动 `yy --version` 地板 | 25.7–28.4 ms | 仓库 `yy.exe`（开发构建）复测 39.5 ms 中位（Go 父进程计时，含 spawn 开销，受负载影响） | 量级一致，未精确复现 |

复验中发现的原文内部矛盾（已在上文修正）：§0 写安装包「降到 11.7 MB」而 §2.3 写 12.29 MB（11.7 是 MiB）；§0 写会话恢复+加载占「一半以上」，实为 123/309 ≈ 四成；§2.3 把「装完占盘 -2.17 MB」写成「安装包 -2.17 MB」。