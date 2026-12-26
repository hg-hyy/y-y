# yy 图标规格（v1）

> 适用范围：yy 桌面端（Windows）、Android 遥控端、托盘、打包与文档用图。
> 依据：仓库现有资产实测 + MyGo 打包规则（`validateIcon`、`pngToICO`/`pngToICNS`）+ Windows 图标结构。
> 基线提交：`81585e0`。本规格不含设计稿本身，只规定"什么算合格"。
> 2026-12-26 更新：已换用 `icon-out/` 的三叶芽资产，`TestIcon` 生成器已由 `TestIconAssets` 资产校验取代，落地细节见 §15；§1/§11 描述的是换标前的流程。

## §0 结论

1. 现有母版（1024×1024 ARGB、圆角透明、104 KB）**已符合本规格**；打包链路和托盘是薄弱处。
2. 三个明确缺口：**ICO 缺 20/24 两档**、**`syso` 无重建脚本且本机未装 `rsrc`**、**托盘用的是缩小版 App 图标而非单色 glyph**。
3. Android 只配了 legacy mipmap（`mobile/mygo.json` 只有 `splash`），未配 adaptive icon。
4. 换任何插画型 Logo 前，必须先出一套 16/24 的简化图；一张 1024 缩到底必然糊（已实测：树叶图 16px 糊成色块，简化过的角色图 16px 仍有轮廓）。

## §1 资产矩阵（谁用哪份）

| 场景 | 文件 | 尺寸/格式 | 生成方式 | 现状 |
|---|---|---|---|---|
| 母版（关于页、README、打包源图） | `internal/app/resources/icon.png` | 1024×1024 PNG RGBA | `YY_ICON=1 go test ./internal/app -run TestIcon` | ✅ 合规 |
| Windows exe / 任务栏 / 资源管理器 | `cmd/yy/app.ico` → `cmd/yy/rsrc_windows_amd64.syso` | ICO 多尺寸 16–256 | 同上生成 ico；**syso 需手工重建** | ⚠️ 缺 20/24，且无重建脚本 |
| 系统托盘 | `internal/platform/resources/tray.png` | 32×32 PNG RGBA | 同上 | ⚠️ 缩小版 App 图标，非单色 glyph |
| MyGo 打包（桌面） | `mygo.json` → `internal/app/resources/icon.png` | 正方形 PNG | 构建时派生 ico/icns/linux png | ✅ |
| Android 遥控端 | `mobile/resources/icon.png` + `mobile/mygo.json` | 正方形 PNG，建议 ≥432 | 构建时派生 mipmap 5 档 | ✅（无 adaptive 配置） |
| 界面内图标 | `internal/ui/kit/icons.go` | **不是图片**：内联 SVG path，24×24 currentColor | 手写 | ✅ |

实测基线：

| 资产 | 实测值 |
|---|---|
| `icon.png` | 1024×1024、`Format32bppArgb`、四角 `A=0`、104,022 B、采样 923 种颜色 |
| `tray.png` | 32×32、`Format32bppArgb`、四角 `A=0`、1,100 B、60 种颜色 |
| `app.ico` | 6 条目：16/32/48/64 为 32bpp BMP，128/256 为 PNG 负载；55,177 B |
| `rsrc_windows_amd64.syso` | 55,728 B |
| `mobile/resources/icon.png` | 1024×1024、104,022 B（与桌面母版字节数相同，同一张图复制） |

## §2 母版硬性要求

| 项 | 要求 |
|---|---|
| 尺寸 | 1024×1024（最低 512，否则 256 档发软） |
| 格式 | PNG，32bpp RGBA，sRGB |
| 画布 | 正方形；圆角必须烘进 alpha（Windows 不会替你裁切） |
| 圆角半径 | 沿用现风格 22.37%（1024 下约 229px），四角 `alpha=0` |
| 主体占比 | 72–76%，四周留 12–14% 安全区；视觉重心居中（不是几何居中） |
| 最小特征 | 1024 画布上 ≥64px（才能在 16px 下保留约 1px） |
| 线宽 | ≥2% 画布（1024 下 20px），不得有细于 1px 的收尾 |
| 文字 | 禁止，除非 ≤3 个字母且 16px 仍可读 |
| 颜色 | ≤3 个语义色；背景允许平滑渐变，不得有噪点、纹理、暗角 |
| 体积 | `icon.png` ≤300 KB（现 104 KB） |
| 禁止 | 外部投影、发光、1px 描边、玻璃拟态、照片质感、<90° 尖角、细碎装饰 |

## §3 尺寸清单与逐档规则

| 尺寸 | 用途 | 规则 |
|---|---|---|
| **16** | 任务栏（100%）、资源管理器小图标、Alt-Tab | **单独绘制**：叶数 ≤5、无叶脉、枝干加粗 1.5–2×、主体放大到 80% |
| **20** | 任务栏（125%） | 16 的放大版，单独检查 |
| **24** | 任务栏（150%）、开始菜单 | 16 的简化版微调（现 ICO 缺） |
| **32** | 任务栏（200%）、托盘、桌面中图标 | 可留 1 条叶脉，不得细于 1px |
| **48** | 资源管理器大图标 | 完整版，允许叶脉 |
| **64** | 详情页 | 完整版 |
| **128/256** | 大图标、快速启动 | 完整版 + 全部细节 |
| **512/1024** | macOS、商店、文档 | 完整版 |

原则：**≤32 单独画，≥48 从母版缩**。一张图缩所有尺寸是这类图标最常见的失败原因。

## §4 Windows 细则

| 项 | 要求 |
|---|---|
| ICO 条目 | 16/20/24/32/48/64/128/256（现 6 档，缺 20/24） |
| 编码 | ≤64 用 32bpp BMP（兼容老工具），128/256 用 PNG 负载（现结构正确） |
| 体积 | 整个 ico ≤120 KB（现 55 KB） |
| 任务栏 | 16/20/24/32 由系统按 DPI 挑，四档都要目视 |
| 深浅主题 | 深色、浅色任务栏各看一次，主体与底 ≥3:1 |
| 托盘 | 32×32 PNG、透明底、**不画圆角底板**；建议单色或双色 glyph，16px 可辨，≤4 KB |
| exe 生效 | 改 `app.ico` 后必须重建 `.syso`；MyGo 检测到自带 syso 会跳过生成 |
| 安装包 | 若用 MyGo/NSIS 打包，安装包图标同样取自该 ico |

## §5 Android 细则

| 项 | 要求 |
|---|---|
| Legacy 图标 | 源图派生 mdpi 48 / hdpi 72 / xhdpi 96 / xxhdpi 144 / xxxhdpi 192 |
| 源图 | ≥432×432（建议 1024），主体占 80%，避免 48px 丢失 |
| Adaptive（8.0+） | 前景 PNG ≥432，内容限制在中间 72/108 ≈ 66.7%；背景纯色（`background`），不放渐变细节 |
| 主题图标（13+） | MyGo 配置未见 monochrome 字段，当前不支持；要做需单独提供单色层 |
| 启动图 | `splash` 现为 `#0F1115`，图标不得依赖该底色 |

## §6 其他平台

| 平台 | 现状 | 要求 |
|---|---|---|
| Linux | CI 只交叉编译 `linux/amd64`，未打包 | 若出包：hicolor 256/512 PNG + `.desktop` 的 `Icon=yy`（MyGo 自动写） |
| macOS | 不发布 | 若将来发布：MyGo 由同一 PNG 生成 icns（32–1024），母版必须含 1024 |
| 网页 favicon | 无 | 若做：16/32/180(apple-touch)/512，独立于 App 图标 |

## §7 视觉规范

| 维度 | 要求 |
|---|---|
| 轮廓 | 单一连续外形，4–7 个大形状；纯黑填充的剪影仍可辨识 |
| 对比 | 主体/背景 ≥4.5:1；关键识别特征与主体其余部分 ≥3:1 |
| 颜色 | ≤3 语义色；浅色与深色任务栏都能分离 |
| 单色版 | 必须能出（托盘、通知、水印），只保留剪影 |
| 可缩放 | 任何细节不得依赖抗锯齿才看得见 |

## §8 16px 专项

1. 16px 画布上最小可辨特征 ≥2px（对应 1024 上 128px）。
2. 叶片类图形：16px 最多 5 片，7 片必然糊成一块。
3. 去掉所有内部线条（叶脉、分割线），只留外轮廓 + 眼睛级大色块。
4. 验收：缩到 16px → 最近邻放大 16 倍目视；或用 IcoFX 的 16px 视图。

## §9 验收清单

| # | 检查 | 方法 | 判定 |
|---|---|---|---|
| 1 | 母版是正方形 PNG | 同 MyGo `validateIcon`：`png.DecodeConfig` + 宽高相等 | 必须过 |
| 2 | 生成三件套 | `YY_ICON=1 go test ./internal/app -run TestIcon` | 退出码 0 |
| 3 | ico 档位齐全 | 解析 ICONDIR（脚本见下） | 含 16/20/24/32/48/64/128/256 |
| 4 | ico 编码正确 | 同上：≤64 非 PNG、≥128 PNG | 符合 |
| 5 | 16px 可辨 | 缩图目视 | 能认出轮廓 |
| 6 | 体积 | `icon.png ≤300 KB`、`app.ico ≤120 KB`、`tray.png ≤8 KB` | 达标 |
| 7 | exe 生效 | 重建 syso → `go build ./cmd/yy` → 看 exe 属性/任务栏 | 图标已换 |
| 8 | 深浅任务栏 | 切换主题截图对比 | 都能分离 |
| 9 | DPI 缩放 | 100/125/150/200% 各看一次 | 无糊边 |
| 10 | 手机端 | MyGo 构建后看 launcher 5 档 | 48px 可辨 |

ICO 自检脚本（本机实测可用）：

```powershell
$b=[IO.File]::ReadAllBytes("cmd\yy\app.ico")
$n=[BitConverter]::ToUInt16($b,4); "entries=$n"
for($i=0;$i -lt $n;$i++){
  $o=6+$i*16; $w=$b[$o]; $len=[BitConverter]::ToUInt32($b,$o+8); $off=[BitConverter]::ToUInt32($b,$o+12)
  $png=($b[$off] -eq 0x89 -and $b[$off+1] -eq 0x50)
  $s=if($w -eq 0){"256"}else{"$w"}; "${s}px png=$png bytes=$len"
}
```

## §10 命名与目录

```
internal/app/resources/icon.png        母版（打包与 README 共用）
internal/app/resources/icon-dev.png    可选：开发版图标（MyGo 支持同名 -dev）
internal/platform/resources/tray.png   托盘（32）
cmd/yy/app.ico                         Windows 图标（多档）
cmd/yy/rsrc_windows_amd64.syso         资源（含 ico，签入）
mobile/resources/icon.png              Android 源图
```

## §11 变更流程（5 步）

1. 改源：`internal/app/icon_test.go` 的 `iconView`（或替换一张合规 PNG）。
2. 生成：`YY_ICON=1 go test ./internal/app -run TestIcon`。
3. **重建 syso**（当前仓库无脚本、本机无工具，这是本规格指出的缺口）：
   ```powershell
   go install github.com/akavel/rsrc@latest
   rsrc -ico cmd\yy\app.ico -arch amd64 -o cmd\yy\rsrc_windows_amd64.syso
   ```
4. 构建：`go build ./cmd/yy`，确认 exe 图标、任务栏、托盘。
5. 同步 `mobile/resources/icon.png`（现为母版副本），跑一次 Android 构建看 launcher。

## §12 现状差距

| 项 | 现状 | 差距 |
|---|---|---|
| 母版 | 1024 ARGB、透明圆角、104 KB | ✅ 全合格 |
| ico 尺寸 | 16/32/48/64/128/256 | ❌ 缺 20/24 |
| ico 编码 | 16–64 BMP，128/256 PNG | ✅ 符合 |
| 托盘 | 32 PNG，缩小版 App 图标（60 色、紫色底、透明四角） | ⚠️ 16px 下与任务栏图标易混，建议改单色 glyph |
| syso 流程 | 无脚本、无文档、`rsrc`/`windres` 不在 PATH | ❌ 换图标最大的坑 |
| Android adaptive | 未配置（只有 splash 色） | ⚠️ Android 8+ 显示未适配方块 |
| 16px 简化版 | 现图标为代码绘制的字标，无小尺寸专用图 | ⚠️ 换插画型 Logo 必须补 |

## §13 未验证

1. `rsrc_windows_amd64.syso` 内部就是 `app.ico`（按命名与 MyGo 跳过逻辑推断，未反编译确认）。
2. MyGo 是否支持 Android 13 主题图标（monochrome）；配置结构未见字段。
3. Linux 是否真的出包（CI 只交叉编译，未见打包脚本）。
4. Windows 20/24px 是否由系统从 16/32 缩放且质量可接受（未实测，可因此不加这两档）。

## §14 下一步

1. 补 16/24 两档简化图并写进 `writeICO`，同时补 20 档，重打 syso 验证任务栏。
2. 把 syso 重建写进 `justfile`（`just icon`），避免下次换图标再踩。
3. 托盘改单色 glyph（与 App 图标解耦），深/浅任务栏各验一次。
4. 若确定用新的树叶 Logo，先按 §2/§8 出母版与 16/24 简化版，再走 §11 流程。

## §15 2026-12-26 换标落地（icon-out 三叶芽）

- **母版**：`internal/app/resources/icon.png`、`mobile/resources/icon.png` 换成 `icon-out/yy-icon-1024.png`（1024×1024 RGBA、223,752 B、圆角烘进 alpha；透明像素带主体色而非纯黑，缩小时四角不出黑边）。
- **ICO**：`cmd/yy/app.ico` 换成 `icon-out/yy-icon.ico`：16/20/24/32/48/64 为 32bpp BMP（AND 掩码角落为 clear），128/256 为 PNG，8 档齐全，74,558 B（≤120 KB）。
- **syso**：`rsrc v0.10.2` 重建 `cmd/yy/rsrc_windows_amd64.syso`：`rsrc -ico cmd\yy\app.ico -arch amd64 -o cmd\yy\rsrc_windows_amd64.syso`。
- **托盘（通知栏不糊）**：四张按像素对齐的小图 `internal/platform/resources/tray-{16,20,24,32}.png`；`platform.TrayIcon()` 用 `GetDpiForSystem` 算出系统小图标边长（16×dpi/96），由 `trayIconAt` 取「不小于目标的最小已绘档」，系统不再缩放 32px 单图。
- **界面 Logo**：侧栏底部 24×24 DIP（按钮 32×32）、回复头 20×20 DIP、审批/提问对话框 16×16 DIP，均改为从 1024 母版解码到 128px 的 `ui.Bitmap`（`logoPNG` + `DecodeBitmapScaled`），不再复用托盘 32px 图；任意 DPI 由渲染器从母版平滑缩小。
- **小尺寸重绘（同日修正）**：`icon-out` 里的 16/20/24/32 是另画的简化版——只画了一个白色 Y 加三个方块，与 48+ 和界面 Logo 的「双 Y + 三片叶」不是同一个图形，而托盘与任务栏挑的正是这几档，所以只看到一个 y。现 16/20/24/32 改为从 1024 母版派生：预乘 alpha 盒式缩小后把颜色吸附回三个平色（背景紫 `#4F02B1`、白、叶青 `#3CC8EB`），再写入托盘 PNG 与 `app.ico` 的同名档位；48/64/128/256 原样保留，`syso` 同步重建。派生脚本是一次性的，母版仍是唯一真源。
- **小尺寸改用 mygo-icons 套图（同日二次修正）**：平色吸附版在 16/20 下叶块发锯齿、底部弧线断成横条；`C:\Users\Administrator\Desktop\mygo-icons` 给的是从同一母版平滑缩小（保留叶面渐变与边缘抗锯齿）的整套资源，逐像素对比后全量采用：`tray/tray-{16,20,24,32,40,48}.png` → `internal/platform/resources/`（16/32 四角原带 alpha 14/2 的紫边，已清零以守「四角透明」）；`art/app.ico` 十档（16/20/24/32/40/48/64 为 BMP，96/128/256 为 PNG，118,002 B）→ `cmd/yy/app.ico` 并重建 syso。
- **托盘选档**：扩为 16/20/24/32/40/48（对应 100/125/150/200/250/300%），`trayIconAt` 超出 48 取 48，`tray_other.go` 最大档改 `tray48`。
- **母版**：mygo-icons 的 `resources/icon.png` 与 `icon-out/yy-icon-1024.png` 是同一图形重渲染（差异只在轮廓抗锯齿，逐像素平均差 20.9/255），母版维持不变。
- **校验**：`TestIcon` 代码生成器已删除；`internal/app/icon_test.go` 改为 `TestIconAssets`（母版/ICO 十档/托盘六档的尺寸与四角透明，BMP 同时校验 AND 掩码，PNG 档位阈值 ≥96），`internal/platform/tray_test.go` 新增 `TestTrayIconAt`。
- **预算**：`internal/app` prod 51893→51903；`internal/platform` prod 958→1017、test 112→135（`budget.txt` 已注明）。
- **任务栏 / 任务管理器 / 「应用」列表的图标（同日三次核对）**：`yy.exe` 的 RT_ICON 十档（md5 与 `cmd/yy/app.ico` 逐档一致）、运行中窗口的类图标（32px）、任务栏按钮（24px）本就来自新套图；任务管理器与设置「应用」走的是 Windows shell 图标缓存（`%LOCALAPPDATA%\Microsoft\Windows\Explorer\iconcache_*.db`，原地覆盖 exe 不会刷新，仍是 12-24 的旧档）。处理：`SHChangeNotify(SHCNE_ASSOCCHANGED)` 触发重建并重启 Explorer，核对 `iconcache_256.db` 已写入新 256px 图标、`iconcache_32.db` 出现新 32px 条目；之后再打开任务管理器即为新图标。另：改 `resources/icon.png` 母版只影响界面 Logo，不影响 exe 图标；exe 图标只随 `app.ico` + syso 重建变化。
