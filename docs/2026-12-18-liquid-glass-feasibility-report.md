# Liquid Glass 组件库在 MyGo 上的可行性报告（2026-12-18）

> 对象：`https://liquidglass.onemorethink.dev/`（v3.4 Beta，MIT）+ `github.com/egoist/mygo@v0.11.1`。
> 口径：`【实测】`本次命令/渲染结果；`【源码】`读过实现并给行号；`【推断】`据实测推算，标了推算方式。
> 环境：Windows 10 19044 x64，Go 1.27.x toolchain，mygo 取 GOMODCACHE `D:\CS\go\pkg\mod\github.com\egoist\mygo@v0.11.1`。
> 基线提交：yy `1a6249b`。

---

## 0. 结论

1. **能，而且不需要移植这个库。** MyGo v0.11.1 已内置等价实现：`plugins/glass` 就是 Liquid Glass 材质（`glass.Glass` / `glass.Group` / `glass.Blur` / `glass.ScrollEdge`），底层是自带 shader（Metal / HLSL / GLSL）+ CPU 孪生实现，通过 `ui.Material` 一行挂到任意元素上。【源码】
2. **Windows 上 GPU 路径实测可用**：`go test .../plugins/glass -run TestDirect3D` → PASS（D3D11 与 CPU 参考实现像素对齐）。CPU 离屏渲染出的玻璃面板有背景透出、边缘高光、透镜弯曲，暗色自动压暗。【实测】
3. **真正的差距不在材质，在组件层。** 站点是 React + DOM 组件（shadcn CLI 拷 `.tsx`，行为来自 UI SDK 的 ARIA/键盘/焦点）；MyGo 是 Go 自绘、无 DOM，外观能照搬、代码不能照搬。21 个组件里 17 个能在 `ui` 包直接找到构造器，3 个需组合或自写（Slide to Confirm、Button Group、Date Reel），1 个无对应（Sweep）。【源码 + 推断】
4. **成本可量化，且大头不是玻璃**：引入 glass 让最小程序 +1.74 MB（7.54 MB → 9.29 MB），其中 **1.42 MB 是着色器编译器、玻璃本体仅 ~100 KB**；帧耗上每块 220×64 玻璃约 +12 ms（CPU 回退口径，GPU 未计时），静止时 0；启动 +9.0 ms。对照 yy 62.6 MB ≈ **+2.8%**。`glass.Group` 的 `Merge` 默认 24 与文档描述不符，6 DIP 间隙需 48 才无缝。【实测】

---

## 1. 站点拆解

| 维度 | 事实 | 来源 |
|---|---|---|
| 定位 | “Glass that bends the page.” React 玻璃组件集，v3.4 Beta | 站点首页 |
| 渲染 | **WebGL2**，一个 context 绘制页面上所有玻璃表面；无动静时完全停帧 | 站点首页 Fig 0.2 |
| 降级 | 无 WebGL2 或 `prefers-reduced-motion` 时退回纯 CSS 外观，不出现空白 | 站点首页 Fig 0.3 |
| 分发 | `npx shadcn add .../liquid-glass.json`，文件落到 `components/liquid-glass/` | 站点首页 |
| 行为层 | 键盘、焦点、表单、ARIA 由 UI SDK 提供，“glass 只是仓库里的 TypeScript 文件” | 站点首页 Fig 0.1 |
| 组件数 | 21：Button、Action Button、Tabs、Badge、Slide to Confirm、Card、Slider、Switch、Checkbox、Select、Button Group、Dropdown Menu、Popover、Menu、Search、Input、Dialog、Accordion、Toast、Date Reel、Sweep | 站点组件列表 |
| 其他框架 | Vue/Svelte/Solid/Angular 标注 “Soon” | 站点徽章 |
| 许可 | MIT | 站点页脚 |
| 面向 AI | 提供 `llms.txt` 与 skill | 站点页脚 |

---

## 2. MyGo 侧现有能力

### 2.1 材质挂载点

`ui/material.go:15` 定义 `Material` 接口（`PaintMaterial(p, box, radii)`），`Element.Material(m)` 用材质替代背景色：

```go
ui.Row(c).Padding(8, 16).Radius(22).Material(glass.Glass{})
```

`plugins/glass/glass.go:1-15` 的包注释直接写着 “draws Liquid Glass in native UI, as macOS 26 and later draw it … on every platform”。

### 2.2 glass 插件的能力面

| 类型 | 作用 | 位置 |
|---|---|---|
| `Glass{Style, Tint, Interactive, Native, Clarity}` | 单块玻璃：`Regular`/`Clear`，染色、按下放大、大面板更通透、macOS 26 原生玻璃 | `glass.go:29-51` |
| `Group{Radius, Merge, Gap}` | 相邻面板熔成一片（对应 AppKit `NSGlassEffectContainerView`） | `group.go:38-58` |
| `Blur{Radius, Mask}` | 纯背景模糊，可沿渐变做「渐进模糊」 | `blur.go:15-31` |
| `ScrollEdge{Hard, Bottom, Background}` | macOS 26 滚动边缘：软边渐隐 / 硬边磨砂 | `edge.go:13-31` |

### 2.3 渲染实现（不是 CSS 近似）

- 效果声明 `scene.Effect{Name: "glass", Backdrop: true}`（`effect.go:33-34`），`blur` 同理（`effect.go:45-46`）——**每帧捕获背景**，因此能跟随背后滚动的内容。
- GPU 三套源：`glass.metal` 2,492 B、`glass.hlsl` 1,815 B、`glass.glsl` 1,816 B；`go generate` 预编译为 `shaders_windows.go`（348,765 B）与 `shaders_darwin.go`（313,650 B）。
- CPU 孪生：`pixels.go`（含 1024 级 tone 查表，避免 CPU 上算 pow）+ `blur.go`，与 GPU 结果做像素对齐测试（`gpu_windows_test.go`、`gpu_darwin_test.go`、`gpu_linux_test.go`）。
- 插件规模：28 个文件 / 756,658 B（含测试）。【实测】

### 2.4 自定义着色器（复刻站点“更强弯曲”的工具）

`ui/shader` 用 Go 语法（Kage 派生）编写、编译到各后端，`docs-zh/ui/shaders.md` 的「背景」节给出与本任务直接相关的 API：

| API | 用途 |
|---|---|
| `backdropAt(p)` / `backdropSample(p)` | 读取窗口在它背后绘制的内容（单点 / 邻域混合） |
| `shader.Options{BackdropBlur: σ}` | 先按 σ（DIP）模糊背景，再做自定义计算 |
| `DistortionEffect(pos) vec2` | 逐像素改写采样位置——任意折射/透镜/波纹 |
| `LayerEffect(pos) vec4` + `layerAt/layerSample` | 对元素自身渲染结果做后处理（色差、扫光） |
| `DrawInstances` | 一次绘制成千上万个四边形（粒子、音符、笔画） |

---

## 3. 实测

### 3.1 三种玻璃的离屏渲染（CPU）

用 `ui.NewTester` + `glass.Glass` 渲染 460×220 @2x、三块面板覆盖红/蓝/黄/绿形状，分别出浅色、暗色、合并容器三张图，逐图目检（多模态读图，非像素 diff）：

| 场景 | 观察 |
|---|---|
| Regular / Clear / Tinted | 背后色块清晰透出；面板边缘有 1px 级高光描边；圆角平滑无断裂；文字清晰 |
| 暗色模式 | 同一视图自动压暗、文字转浅色，符合 `Theme.Dark` 语义 |
| Group（Gap 0） | 三块面板熔成一条连续玻璃，连接处是平滑内凹的“腰线”，共享高光 |

### 3.2 Windows GPU 路径

```
go test github.com/egoist/mygo/plugins/glass -run "TestDirect3D|TestBytecode" -count=1 -v
--- PASS: TestDirect3D (1.76s)
--- PASS: TestBytecode (0.00s)
ok  github.com/egoist/mygo/plugins/glass  2.082s
```

`TestDirect3D` 用 `gputest.Compare` 把 D3D11 结果与 CPU 参考逐像素比对；`TestBytecode` 校验预编译字节码与 `glass.hlsl` 同源。也就是说：**这台机器上玻璃是 GPU 画的，不是软件糊的**。

### 3.3 `glass.Group` 的 Merge 行为（与文档不一致）

`group.go:46` 默认 `Merge: 24`，而 README 说“24 可桥接约 12 DIP 间隙”。实测（三排 Gap 全为 6，Merge 分别 24/48/96）：

| Merge | 结果 |
|---:|---|
| 24 | Cut↔Copy 已融合，Copy↔Paste 仍见硬边接缝 |
| 48 | 三块完全连成一片，无接缝 |
| 96 | 同上 |

另测 Gap 0/6/12（默认 Merge 24）：0 无缝、6 有接缝、12 完全独立。**结论：相邻面板要真正熔合，`Merge` 需按间隙放大到 ≥ 2× 间隙，不能照文档的 24 直接用。**【实测】

### 3.4 体积与首帧成本

| 项 | 数值 |
|---|---|
| 最小 ui 程序（`-ldflags="-s -w"`） | 7,543,296 B |
| 同上 + `plugins/glass` | 9,286,656 B |
| 增量 | **1,743,360 B（+23.1%，相对本行上一列的最小程序；相对 yy 62.6 MB 见 §3.6.1）** |
| CPU 首帧，纯色面板 | 7.0 ms |
| CPU 首帧，玻璃面板 | **36.1 ms**（≈5.2×） |
| 重复 `Frame()` | ≈0（静帧缓存命中） |

增量主要来自预编译 HLSL 字节码（348 KB）、Metal 库（313 KB，仅在 darwin 编译）与 `ui/shader` 编译器（`group.go` 为合并容器引入）。【实测 + 源码】

### 3.5 组合控件原型：输入框 + 发送/停止按钮

**目的**：验证玻璃材质落在真实控件组合（胶囊输入框 + 48 px 圆形按钮 + 内联 SVG 图标）上的观感，而不是孤立面板。

**方法**

- 渲染器：`ui.NewTester(view, 560, 320)` + `SetScale(2)` → 1120×640 PNG；暗色版用 `SetDark(true)`。全程离屏 CPU，不开窗。
- 视图结构（自下而上）：
  1. 整屏 `LinearGradient{Angle: 160}`（浅色 `#F0F3F9 → #DBE2EE`，暗色 `#181B22 → #0B0D12`）；
  2. 三个 `Background + Blur(18)` 的色块（玫红/蓝/黄），给玻璃提供可折射的内容；
  3. 两条 `480×64`、`Radius(32)` 的 `glass.Glass{Style: Regular}` 胶囊；
  4. 每条右侧 `48×48`、`Radius(24)` 的圆钮，`Tint: RGBA(38,108,246,235)`；
  5. 图标用 `ui.MustParseSVG` 内联：发送为 `M12 19V5M5.5 11.5L12 5l6.5 6.5`（stroke 2.4、圆头圆角），停止为 `rect 9×9 rx2.2` 实心；`ui.Icon(...).TextColor()` 上色。

```go
ui.Box(c).Absolute().Left(40).Top(108).Size(480, 64).Radius(32).
    Material(glass.Glass{Style: glass.Regular}).Children(func() {
    ui.Text(c, "给 yy 发消息…").Absolute().Left(24).Top(21).FontSize(15).TextColor(muted)
    ui.Box(c).Absolute().Right(8).Top(8).Size(48, 48).Radius(24).
        Material(glass.Glass{Style: glass.Regular, Tint: ui.RGBA(38, 108, 246, 235)}).
        Children(func() {
        ui.Icon(c, ic).Absolute().Left(12).Top(12).Size(24, 24).TextColor(ink)
    })
})
```

**结果**

| 文件 | 尺寸 | 体积 | 内容 |
|---|---|---:|---|
| `docs/assets/liquid-glass-composer-light.png` | 1120×640 | 196,926 B | 浅色：上行发送态、下行停止态 |
| `docs/assets/liquid-glass-composer-dark.png` | 1120×640 | 230,439 B | 暗色：同上 |

目检（多模态读图，非像素 diff）：

| 检查项 | 结论 |
|---|---|
| 胶囊玻璃 | 透出身后色块并带模糊，圆角连续，无内容溢出 |
| 圆钮染色 | 蓝色饱和、边界清晰，两主题一致 |
| 图标 | 箭头 / 方块均白色、几何居中，约占直径 40–50% |
| 文字与标注 | 占位文字、状态标注留白充足，无重叠 |
| 暗色适配 | 玻璃压暗、文字转浅，代码零改动（`Theme.Dark`） |
| 边缘高光 | 有细白描边，但**浅色下明显弱于暗色** |

**暴露的问题**

1. **浅色高光不足**：`rim` 在浅色内容上被稀释；要更强需自写 effect，或在胶囊顶部叠 1 px 白色渐变描边。
2. **染色过实**：`Tint` α235 让圆钮接近实心蓝，玻璃质感基本看不出来；要“透”得把 α 降到 ~120–160，代价是对比度下降。
3. **静帧缺交互**：不含 `Interactive` 的按下放大、hover 抬升，也不含“停止中”的脉动——这些要真组件里才看得到。
4. **未跑 GPU**：本视图只有 CPU 渲染；`TestDirect3D` 覆盖的是插件自带场景，不是这条组合。按像素对齐机制差异应为 0，但未实测。

### 3.6 成本模型：体积与帧耗

口径：Windows 10 x64、Go 1.27、`-ldflags="-s -w"`、`ui.Tester` 离屏 CPU 渲染、`SetScale(2)`。绝对毫秒含 `Tester` 自身初始化（见 3.6.5），**看增量比看绝对值可靠**。

#### 3.6.1 二进制体积（增量归因）

| 组成 | 大小 | 相对上一行 |
|---|---:|---:|
| `ui` 最小（只调 `ui.RGB`） | 4,647,936 B | — |
| `ui` + `ui.NewTester`（本次测法离屏壳） | 7,543,296 B | +2.90 MB |
| + 空导入 `ui/shader` | 7,764,480 B | +221 KB |
| + 真实调用 `shader.MustCompile` | 9,188,864 B | **+1.42 MB（编译器）** |
| + `plugins/glass` | 9,288,704 B | **+100 KB（材质本体）** |

- **液态玻璃材质本身约 100 KB**（shader 源 + `pixels.go` CPU 孪生 + 预编译字节码）；**1.42 MB 是 Go→着色器编译器**（`ui/shader` 依赖 `internal/shader`、`shaderir` 等）。
- `glass.Group` 在包初始化就 `shader.MustCompile`（`group.go:149` 起），因此 **import glass 就必然带上编译器**；反过来，若应用本来就用自定义 shader，玻璃只再加 ~0.1 MB。
- **动效测不出体积增量**：MyGo 的动画是 `ui` 内的调度与插值代码，没有帧序列/Lottie 资源。
- 对照 yy 当前 62.6 MB：+1.74 MB ≈ **+2.8%**（不是 §3.4 里相对最小程序的 +23.1%）。

#### 3.6.2 帧耗（整窗重绘，保守口径）

用 1 px 尺寸变化模拟「动画/缩放导致的一帧」，取冷帧中位数（7 次）：

| 场景（2× 缩放） | 帧耗时 | 相对纯色 |
|---|---:|---:|
| 560×320 纯色面板 | 20.84 ms | 基准 |
| 560×320 1 块玻璃 | 34.12 ms | +13.3 ms |
| 560×320 3 块玻璃 | 57.64 ms | +36.8 ms |
| 560×320 `Clear` 玻璃 | 35.62 ms | +14.8 ms |
| 560×320 `Blur{18}` | 28.73 ms | +7.9 ms |
| 1120×640 纯色 | 57.43 ms | — |
| 1120×640 1 块玻璃 | 69.31 ms | +11.9 ms |
| 1120×640 3 块玻璃 | 96.32 ms | +38.9 ms |
| 560×320 1 块玻璃 + `ReduceTransparency` | 35.76 ms | 无改善 |

- 边际成本 ≈ **11–13 ms / 块 220×64 面板**（2× 下 ≈56k 像素），与面积近似线性；3 块 → ~37 ms，CPU 路径约 27 fps。
- `Clear` 与 `Regular` 同价；`Blur{18}` 比整块玻璃便宜约 5 ms/块。
- **静止免费**：没有内容变化时 `Frame()` 直接返回（连续 30 次调用总计 0 s），玻璃面板在首帧后不产生新开销。

#### 3.6.3 启动

| 版本 | 进程启动（12 次均值） |
|---|---:|
| 仅 `ui` | 75.31 ms |
| `ui` + `plugins/glass` | 84.30 ms |

**+8.99 ms**，来自 glass 包 init 的着色器编译与预编译字节码装载（`MustCompile` 在 init 跑一次，不在每帧）。

#### 3.6.4 成本模型与缓解

| 场景 | 结论 | 依据 |
|---|---|---|
| 几块静态玻璃（工具栏、卡片、按钮） | 可忽略 | 首帧一次性，之后 0 |
| 玻璃后面有滚动列表 / 视频 / 大图在动 | 每帧重新捕获背景，按「面积 × 块数」付费 | 3.6.2 线性增量 |
| 玻璃自身在动（拖拽、展开） | 同上，GPU 下也多一次 pass | 同上 |
| 全屏玻璃 + 持续动画 | 最危险，CPU 回退掉到个位数 fps | 1120×640 三块已 96 ms |
| 低端机 / 远程桌面 / 无 GPU | 走 CPU 路径，3.6.2 的数字就是实际帧率 | 同上 |

缓解手段（按性价比排序）：

1. **缩小面积、减少块数**——主因子是像素数 × 面板数。
2. **用 `glass.Blur` 代替整块玻璃**——省约 5 ms/块，视觉上只需“磨砂”的层级够用。
3. **把玻璃限定在静态浮层**（标题栏、悬浮按钮），别盖大面积动画内容。
4. **依赖 GPU 默认路径**，不要在无 GPU 环境承诺同等流畅度（GPU 帧耗未计时，见 3.6.5）。
5. `ReduceTransparency` 可作无障碍降级，但**本用例无提速**，不要当性能开关。

#### 3.6.5 本节的未验证项

1. **GPU 帧耗未测**：只验证了 D3D11 与 CPU 像素一致，没有 GPU 计时；真实应用大概率走 GPU。
2. **部分重绘未测**：本次用「整窗 1 px 变化」保守模拟，不知道 MyGo 是否会只重绘玻璃区域。
3. **`ReduceTransparency` 降级路径未证实生效**：35.76 ms vs 34.12 ms，无差异。
4. **内存/显存未测**：玻璃需要背景纹理，占用随窗口尺寸增长，未量化。
5. **绝对毫秒偏悲观**：`Tester` 壳自身 +2.9 MB 与初始化开销都算在内，跨机器只能比增量。

---

## 4. 能力对照矩阵

| 站点特性 | MyGo 对应 | 覆盖度 |
|---|---|---|
| 玻璃面板 + regular/clear | `glass.Glass{Style: glass.Regular|Clear}` | ✅ 直接可用 |
| tinted / interactive | `Tint` / `Interactive` | ✅ |
| backdrop-filter 磨砂 | `Backdrop: true` + `BackdropBlur` | ✅ |
| 边缘折射（bends the page） | bezel / refraction / rim 内部参数 | 🟡 同族，强度需调 |
| 边缘高光 | `rim` / `rimWidth`（高对比自动加强） | ✅ |
| 面板合并容器 | `glass.Group`（`Merge` 要调大） | 🟡 可用但有坑 |
| 滚动边缘 | `glass.ScrollEdge{Soft|Hard}` | ✅ |
| 单渲染器 / 空闲停帧 | 一个 scene 渲染器 + 静帧缓存 | ✅ 实测重复帧 ≈0 |
| 无 WebGL2 退 CSS | CPU 渲染器（逐像素对齐 GPU） | ✅ 更强（不是降级外观） |
| 自定义强弯曲 / 色差 / 扫光 | `ui/shader` 的 `DistortionEffect`/`LayerEffect` + `backdropSample` | 🟡 有能力，需自写 |
| React 组件 API / shadcn 分发 | 无对应（Go 构造器 + 自建组件层） | ❌ 结构性差异 |
| ARIA / DOM 语义 / CSS 主题 | `ui` 自带可访问性语义 + `Theme`，无 CSS | 🟡 等价但不同 |

---

## 5. 组件映射（站点 21 个 → `ui` 包）

`ui/api_gen.go` 里以 `*Context` 为首参的导出构造器共 **111 个**（含 `*Base`、`*State` 变体）。【实测】

| 站点组件 | MyGo | 说明 |
|---|---|---|
| Button | `ui.Button` / `ui.PrimaryButton` | |
| Action Button | `ui.Button`（图标 + 圆形 Radius） | |
| Tabs | `ui.Tabs` / `ui.Segmented` | Segmented 更接近胶囊 Tabs |
| Badge | `ui.Badge` | |
| Slide to Confirm | `ui.Slider` + 自写吸附/确认 | ⚠️ 非 1:1 |
| Card | `ui.Box` / `ui.Row` + `Radius` + `Material` | |
| Slider | `ui.Slider` / `ui.RangeSlider` | |
| Switch | `ui.Switch` | |
| Checkbox | `ui.Checkbox` / `ui.CheckboxGroup` | |
| Select | `ui.Select` / `ui.Combobox` | |
| Button Group | `ui.SplitButton` / `ui.Segmented` | ⚠️ 需组合 |
| Dropdown Menu | `ui.MenuBase` / `ui.PopoverMenuButton` | |
| Popover | `ui.Popover` / `ui.PopoverBase` | |
| Menu | `ui.MenuBase` / `ui.ContextMenuBase` | |
| Search | `ui.SearchField` | |
| Input | `ui.TextInput` / `ui.TextArea` | |
| Dialog | `ui.DialogBase` / `ui.AlertDialog` / `ui.Modal` | |
| Accordion | `ui.Accordion` / `ui.Collapsible` | |
| Toast | `ui.ToastBase` / `ui.ToastViewportBase` | |
| Date Reel | `ui.DateInput` / `ui.Calendar` | ⚠️ 观感差距最大 |
| Sweep | 无对应 | ❌ 需自写 |

统计：✅ 直接对应 17、🟡 需组合/自写 3（Slide to Confirm、Button Group、Date Reel）、❌ 无对应 1（Sweep）。

---

## 6. 三条实现路径

| 路径 | 做法 | 成本 | 风险 |
|---|---|---|---|
| **A. 复用 `plugins/glass`**（推荐） | 给现有控件加 `.Material(glass.Glass{...})`，做一个 glass 主题层；需要逐组件调 Padding/Radius/字色 | 低：材质免费，主要工作是视觉调参与逐组件验收 | `Group` 的 Merge 需实测校准；CPU 回退下大面板帧率待测 |
| **B. 自写 shader 逼近站点视觉** | `ui/shader` 写 `DistortionEffect`/`LayerEffect`，用 `backdropSample` 做自定义折射、色差、扫光，编译到 Metal/HLSL/GLSL | 中高：一个效果 ≈ 一套 shader + CPU 孪生 + 三后端对齐 | 三后端像素一致要自建对照；调参靠目检 |
| **C. WebView 嵌入站点组件** | `ui.WebView` 里跑 React 版，保留原 API | 低（集成）/ 高（长期） | 非原生、玻璃与原生窗口不同源、主题/焦点/快捷键割裂、离线与 CSP 问题 |

**不推荐 D：把 GLSL 直接搬进 MyGo。** MyGo 的着色器是 Kage 风格 Go 语法（`package main` + `Fragment/ColorEffect/DistortionEffect/LayerEffect`），与 GLSL ES 不通用，只能照思路重写。

---

## 7. 落地建议

**P0（1 天量级，可验证）**
- 在 yy 里加 `internal/ui/glass` 薄封装：`GlassBar()` / `GlassButton()` / `GlassPanel()` 三个预设，内部固定 Radius/Tint/Clarity 组合。
- 选 1 个真实页面（对话框 + 工具栏）替换，出浅色/暗色两张截图存档。
- 已完成一次前置原型（§3.5，输入框 + 发送/停止两态，浅/暗两张），P0 可直接以它为目标复刻。

**P1（按需）**
- 用 `glass.ScrollEdge` 替换现有工具栏下的渐变遮罩；用 `glass.Blur{Mask}` 做列表顶部渐进模糊。
- 用 `glass.Group` 做按钮簇，**Merge 设 48**（而不是默认 24），并在 archtest 里加一条“Group 必须显式设 Merge”的约定，避免踩 3.3 的坑。
- 按 §3.6.4 的成本模型定边界：玻璃只放在静态浮层与少量控件上，不要盖住大面积滚动/视频内容；需要“磨砂”而非折射时用 `glass.Blur` 省约 5 ms/块。

**P2（可选）**
- 若确需站点的强折射，写一个自定义 `Effect`：`backdropSample` + 圆角 SDF 求 bezel 内法线 → 偏移采样 → 高光叠加；CPU 孪生留一份，用 `gputest.Compare` 对齐。
- macOS 26 上开 `Glass{Native: true}` 走系统玻璃（本机无法验证）。

---

## 8. 未验证项与风险

1. **真实窗口未测**：所有渲染都在 `ui.Tester` 离屏 + D3D11 离屏完成，没有开窗跑连续动画，帧率/功耗/撕裂未知。
2. **目检非像素 diff**：3.1 的结论来自多模态读图，属主观目检；与站点做像素级 A/B 尚未做。
3. **Merge 文档偏差**：README 称默认 24 桥接 12 DIP，实测 6 DIP 就露缝；是否为样本特例（面板高度/圆角）未穷举。
4. **CPU 回退成本**：36.1 ms 首帧、重复帧 ≈0 说明有静帧缓存，但**动画期间**的 CPU 成本未测；大面板（侧栏级）更贵。
5. **+1.74 MB 是最小程序口径**：yy 若已链接 `ui/shader` 编译器，实际增量会更小；反之若 yy 只用 `glass.Glass` 不碰 `Group`，也许能裁掉编译器（需实测拆分）。
6. **macOS 26 原生玻璃路径**（`NativeGlassMaterial`、`Surface.PlaceGlass`）未验证。
7. **站点视觉强度能否逼平**未做对照；其“bend”可能强于 MyGo 的 bezel 折射默认值。
8. **许可**：站点 MIT，但其 `site/` 文案与品牌不在本次核对范围；复用 MyGo 插件则为框架自带，无额外授权问题。
9. **组合视图未跑 GPU**：§3.5 的输入框原型只有 CPU 渲染；`TestDirect3D` 覆盖的是插件自带场景，不是这条组合。按像素对齐机制差异应为 0，但未实测。
10. **浅色高光与染色强度未调优**：§3.5 用的是首版参数（`rim` 默认、`Tint α235`），尚未做参数扫描。
11. **体积/帧耗的边界**：GPU 帧耗未计时、部分重绘未测、`ReduceTransparency` 未见提速、内存/显存未量化——详见 §3.6.5。

---

## 附录 A：复现命令

```powershell
# 1) GPU 一致性（Windows）
go test github.com/egoist/mygo/plugins/glass -run "TestDirect3D|TestBytecode" -count=1 -v

# 2) 离屏渲染（需自建模块，require github.com/egoist/mygo v0.11.1）
#    ui.NewTester(view, 460, 220).SetScale(2) → Frame() → Image() → png
#    view 内：ui.Row(c).Padding(10,18).Radius(24).Material(glass.Glass{Style: glass.Regular})

# 3) 体积增量
go build -ldflags="-s -w" -o u.exe ./uionly     # 7,543,296 B
go build -ldflags="-s -w" -o g.exe ./glasscost  # 9,286,656 B
```

## 附录 B：原始输出

```
--- PASS: TestDirect3D (1.76s)
--- PASS: TestBytecode (0.00s)
ok  github.com/egoist/mygo/plugins/glass  2.082s

uionly:   7,543,296 B
glasscost:9,286,656 B   delta=1,743,360 B (+23.1%)
plain: first_frame=7.00468ms (460x220 @2x)
glass: first_frame=36.1234ms (460x220 @2x)
```

## 附录 C：引用位置

| 事实 | 位置 |
|---|---|
| `Material` 接口 | `ui/material.go:15-18` |
| 材质挂载 | `ui/material.go:33` |
| glass 包注释（Liquid Glass、全平台） | `plugins/glass/glass.go:1-15` |
| `Glass` 字段 | `plugins/glass/glass.go:29-51` |
| 效果声明 `Backdrop: true` | `plugins/glass/effect.go:33-34`、`45-46` |
| `Group` 默认 `Merge: 24` | `plugins/glass/group.go:38`、`46` |
| 渐进模糊 | `plugins/glass/blur.go:15-31` |
| 滚动边缘 | `plugins/glass/edge.go:13-31` |
| 背景采样 / 自定义效果 | `docs-zh/ui/shaders.md`「背景」「对元素的效果」 |
| 原生 macOS 玻璃 | `ui/nativeglass.go:21` |
| UI 构造器总数 111 | `ui/api_gen.go`（`^func X(c *Context` 去重统计） |