# Kubai Icons 在 yy / MyGo 中的使用报告：体积与可用性实测（2026-12-18）

> 测量对象：`D:\github\kubai-icons`（`main`，HEAD `7459692`，`package.json` 版本 `kubai-icons@0.8.0`）、`github.com/egoist/mygo@v0.11.1`（GOMODCACHE）。
> 口径：`【实测】`本次命令输出；`【源码】`读过实现并给出行号；`【推断】`基于实测的线性外推，标了外推倍率。
> 结论基线提交：yy `1a6249b`（2026-12-18）。

---

## 0. 结论

1. **会增体积，但两种形态差 4 倍以上**：WebView 形态（tree-shaken JS）10 个图标 gzip **6.09 KB**、50 个 **15.98 KB**，可视为噪声；原生形态（`go:embed` + `ui.MustParseSVG`）每个图标约 **3.42 KB 原始字节**，随二进制未压缩增长。【实测】
2. **原生形态下 Kubai 的视觉卖点会被 MyGo 削掉一半**：`ui/svg.go:33` 明确「leaves out embedded images, patterns and **filters**」，实测 `Unsupported()` 对每个图标都返回 `[filter]`——投影与内高光丢失，形状/颜色/外描边/渐变完全一致。【实测 + 源码】
3. **这件事恰好抵平**：filter 定义占静态 SVG 字节的 **30.2%**，在 MyGo 里本来就是死重；导出后剥掉 filter 省 33.2% 字节，视觉零损失。剥离后单图标 **2.29 KB**，930 个全库约 **2.13 MB**（不剥是 3.18 MB）。【实测 + 推断】
4. **不建议整套入仓**：930 个图标全 embed 会让 62.6 MB 的 yy 二进制 **+5.1%**；按需 20–50 个只增加 70–175 KB（+0.1%–0.3%）。16–24px 的工具条小图标不应换成 Kubai（31×29 画布 + 外描边 + 双层结构，信息密度过高）；原生形态也用不了它的 hover 形变动画（`draw()` 是 JS）。【实测 + 推断】

---

## 1. 测量对象与方法

| 项 | 值 |
|---|---|
| 图标库 | `D:\github\kubai-icons`，`icons/` 957 个文件 / 1,488,250 B |
| 其中图标定义 | 954 个 `.js`（930 个图标 + 24 个 `_*.js` 共享几何模块），1,206,491 B |
| 附属数据 | `categories.json` 1,594 B、`keywords.json` 264,143 B、`versions.json` 16,022 B |
| 徽章 | `badges/` 20 个 / 13,609 B |
| 渲染引擎 | `packages/core/src/` 10 个模块：`render.js` 18,456 B、`kit.js` 10,783 B、`runtime.js` 5,977 B 等 |
| 示例集 | `src/icons.js` 67,068 B（66 个图标，`export.mjs` 只能导出这一集） |
| MyGo | `v0.11.1`；另核 `v1.0.0-beta.13`（2026-12-15 快照）结论相同 |

复现命令（均在本次会话实跑）：

```powershell
# A 路线：JS 体积（本机 esbuild 二进制，minify + ESM + tree-shaking）
& D:\github\agents\pi\node_modules\@esbuild\win32-x64\esbuild.exe e10.js `
  --bundle --minify --format=esm --outfile=e10.min.js
# gzip/brotli 用 node zlib level 9
node -e "const z=require('zlib'),b=require('fs').readFileSync('e10.min.js');console.log(b.length,z.gzipSync(b,{level:9}).length,z.brotliCompressSync(b).length)"

# B 路线：静态 SVG 导出（需 Chrome，无头）
node D:\github\kubai-icons\scripts\export.mjs --out .\svg          # 66 个，彩色/rest/96px

# B 路线：go:embed 增量（Windows amd64，-ldflags="-s -w"）
go build -C . -ldflags="-s -w" -o e.exe .                            # //go:embed svg/*.svg

# C：MyGo 解析与渲染
go run .   # ui.ParseSVG + s.Unsupported() + s.Image(96,96,color.Black)
```

---

## 2. A 路线：WebView 形态（Go 后端 + TS/Vite 前端）

esbuild 打包源码（`icons/*.js` → `packages/core/src/kit.js`，按 import 做 tree-shaking）：

| 入口 | raw | gzip | brotli |
|---|---:|---:|---:|
| 仅核心 API（`createIcon`+动画，0 图标） | 4,509 | 2,255 | 1,998 |
| 1 个图标（带 hover 动效） | 6,679 | 3,239 | 2,899 |
| 1 个图标（只要静态 `toSvg`） | 3,371 | 1,744 | 1,566 |
| 10 个图标 | 14,887 | 6,088 | 5,462 |
| 50 个图标 | 48,496 | 15,980 | 14,103 |
| 全库 930 个 | 744,723 | 213,800 | 163,579 |

- **边际成本**：`(744,723 − 4,509) / 930 ≈ 796 B/图标`（minify 后），gzip 约 227 B/图标。固定成本是一次性的核心 4.5 KB（`packages/core/src` 10 个模块共 52,481 B 源码压缩而来）。
- **关键**：`icons/` 每个图标是独立 ESM，`packages/core/package.json` 的 `exports` 提供 `./icons/*` 子路径；只要不 `import * as all`，未引用的图标不进包。全库 745 KB 只在「做图标选择器 / 展示页」时才会出现。
- **对比**：静态 SVG 每图标 3.42 KB，而 JS 每图标 0.8 KB——因为 SVG 把渐变 + 两个 filter + mask 的 `<defs>` 每个图标都内联一遍，JS 则是运行时生成。**同一套图标，WebView 路线比原生 embed 路线小 4 倍。**

---

## 3. B 路线：原生形态（`ui.SVG` + `go:embed`）

kero 就是这条路，模式固定：

```go
// icons.go:14
//go:embed icons/*.svg
var iconFiles embed.FS

// icons.go:18
func glyph(name string) *ui.SVG {
    b, err := iconFiles.ReadFile("icons/" + name + ".svg")
    if err != nil { panic("kero: no icon " + name) }
    return ui.MustParseSVG(b)   // 调用方存成包级 var（如 sidebarIcon），进程内只解析一次
}
```

### 3.1 单图标字节数（`export.mjs` 导出 66 个示例，彩色/rest/96px）

| 指标 | 值 |
|---|---:|
| 合计 | 225,704 B |
| 均值 / 中位 | 3,420 B / 3,333 B |
| 最小 / 最大 | 1,982 B（Wi-Fi）/ 5,521 B（设置） |
| gzip 合计 / brotli 合计 | 65,653 B / 57,868 B |
| `<defs>` 占比 | 61.4%（138,584 B） |
| 其中 filter 定义 | **30.2%**（68,258 B） |
| 其中 mask 定义 | 18.4%（41,461 B） |
| 剥掉 filter 后 | **150,838 B（−33.2%）**，均值 2,286 B；gzip 43,120 B |

每个图标都带两个 filter：`u.sh`（投影：`feGaussianBlur`+`feOffset`+`feColorMatrix`+`feMerge`）和 `u.hi`（内高光：`feComposite`+`feBlend` overlay），id 唯一（`ki-<rand>-i<n>`），**跨图标无法去重**，这是 3.4 KB 均值的直接来源。

### 3.2 `go:embed` 的真实增量（不是 1:1）

Windows amd64、`-ldflags="-s -w"`、只 embed `svg/*.svg`：

| 例 | SVG 合计 | exe | 相对空壳增量 |
|---|---:|---:|---:|
| 空壳 | 0 | 1,489,408 | — |
| n=5 | 16,473 | 1,604,608 | +115,200 |
| n=20 | 64,008 | 1,653,248 | +163,840 |
| n=66 | 225,704 | 1,819,136 | +329,728 |

线性回归斜率 **≈1.025×原始字节**，另有一次性 **≈98 KB** 固定开销（`embed.FS` 拉入 `io/fs` 等符号，与图标数无关）。

### 3.3 外推到 yy 的规模

| 图标数 | 未剥 filter | 剥 filter |
|---:|---:|---:|
| 20 | 70 KB（+0.11%） | 47 KB（+0.08%） |
| 50 | 175 KB（+0.28%） | 117 KB（+0.19%） |
| 200 | 701 KB（+1.12%） | 468 KB（+0.75%） |
| 930（全库） | 3.18 MB（+5.1%） | 2.13 MB（+3.4%） |

百分比的分母是 yy 现有 62.6 MB 二进制的历史基线（本次未重新构建，见 §9.4）。

---

## 4. 关键约束：MyGo 不支持 SVG filter（实测 A/B）

`ui/svg.go:33`：

> MyGo draws the paths and basic shapes of SVG, with groups, use and symbol elements, transforms, colors, gradients, strokes and their dashes, opacity, clip paths, **masks**, markers, text … It leaves out embedded images, patterns and **filters**, which `Unsupported` lists.

`internal/svg/svg.go:11` 同义；`v1.0.0-beta.13` 仍是同一句（未修）。

实测 4 个导出 SVG（设置/日历/信封/星形）：

| 检查项 | Chrome 渲染原 SVG | MyGo `ui.SVG.Image(96,96)` |
|---|---|---|
| 几何形状 | 基准 | 一致 |
| 颜色 / 渐变 | 基准 | 一致 |
| 外描边（mask 实现） | 基准 | 一致 |
| 投影（`u.sh`） | 有 | **无** |
| 内高光（`u.hi`） | 柔和过渡 | **变平** |
| `Unsupported()` | — | `[filter]` |

结论：**Kubai 的「厚度带渐变 + 投影 + 内发光」三件套里，渐变和描边能留，投影和内高光一定丢。** 这也是「剥 filter 不亏」的技术依据——反正 MyGo 不画。

附带数据：66 个导出里 **66 个用渐变、65 个用 mask**，说明剥离脚本只能删 filter，mask 与渐变必须保留（否则外描边和层次一起没了）。

---

## 5. 运行时成本（原生形态必须缓存）

70 个 SVG（66 个导出 + 4 个放大样本）实测：

| 阶段 | 每图标 | 930 个外推 |
|---|---:|---:|
| `ui.ParseSVG`（含 mask/渐变编译、样式表解析） | ≈288 µs | ≈268 ms |
| 32px 首次栅格 `Image(32,32,…)` | ≈430 µs | ≈400 ms |

`ui/svg.go:277` 的 `Image` 是纯 CPU 软件栅格（内部 `scene`），所以：

- **必须包级解析一次**（kero 的做法），不要在 view/layout/每帧里 `ParseSVG`；
- 同一图标多尺寸会重复栅格，建议缓存 24/32/48 三档 RGBA；
- 若图标随主题换色，注意 `Image(w,h,current)` 的 `current` 只影响 `currentColor`，而 Kubai 是硬编码色 + 渐变，**换色等于换图标**（`--accent` 重新导出，或 WebView 路线用 `data-color`）。

---

## 6. 与现有实现的体积对照

| 图标集 | 个数 | 总量 | 均值 | 形态 |
|---|---:|---:|---:|---|
| kero 现用（Framework7 / Simple Icons / Pierre 文件图标） | 181 个文件 = 177 SVG（63 主图标 + 114 文件图标）+ README + 2 PNG | SVG 合计 130,681 B | 738 B | 单色线性 SVG，16px 设计 |
| Kubai 静态导出 | 66 | 225,704 B | 3,420 B | 彩色分层 + 描边 + filter |
| Kubai 剥离 filter 后 | 66 | 150,838 B | 2,286 B | 同上，无投影/高光 |
| Kubai JS（WebView 打包） | 930 | 744,723 B | 796 B | 运行时生成 + 动效 |
| MyGo 内置图标（`ui/combobox.go:502` 等） | 抽样 1 例 | ≈0.2 KB 内联字符串 | ≈215 B | 24 viewBox 单色 `currentColor` |

**倍数**：Kubai 静态 ≈ kero 的 **4.6 倍**、剥离后 **3.1 倍**；但 Kubai 的 JS 形态与 kero 的静态 SVG 基本持平（796 B vs 738 B）且带动效。

---

## 7. 选型建议

| 场景 | 结论 | 依据 |
|---|---|---|
| WebView 前端、10–50 个图标 | **用** | gzip 6–16 KB；tree-shaking 生效；动效免费 |
| WebView 前端、整套 930 | 可用但别默认全量 | 745 KB raw / 214 KB gzip，仅展示页需要 |
| 原生主界面、20–50 个按钮/入口图标 | **可用**，需两步预处理 | 剥 filter（−33%）、包级缓存（省 268 ms 冷启动） |
| 原生、整套 930 入二进制 | **不建议** | +3.18 MB（+5.1%），且解析/栅格冷启动 0.7 s |
| 16–24px 工具栏、树视图 | **不建议** | 31×29 画布 + 外描边 + 双层结构，小尺寸糊；kero 的 16px 线性图标更合适 |
| 需要 hover 形变 | **仅 WebView 可行** | `draw()` 是 JS（`icons/mail.js` `draw(p,E)`），原生需把插值逻辑移植成 Go |
| 需要主题换色 | WebView 用 `data-color`；原生需按色板重新导出 | 颜色在 SVG 里硬编码 + 渐变，`currentColor` 只覆盖少数描边 |
| 许可 | 图标与包 **MIT**，可商用 | `LICENSING.md`：`icons/`、`badges/`、`packages/` 为 MIT；`site/`、`tools/`、`docs/` 与 skill 本体（`SKILL.md`/`PROMPT.md`/`src/`/`scripts/`）另有约束，不要连带拷走 |

---

## 8. 若要落地：原生形态的四步流程

> 落地前先注意一处分轨：`scripts/export.mjs` 的 `--only` 认的是 `src/icons.js` 里的 **66 个中文名示例**（文件夹、邮件、下载…），而 `icons/` 那 930 个库图标用的是**英文文件名**（`mail.js`、`download.js`…）。两套名字不通用，`--only mail` 会直接报 `Unknown icon names`。【实测】

```text
# 1) 导出静态 SVG
#    1a) 只用示例集：现成脚本可直接跑（名字用中文）
node scripts/export.mjs --only 文件夹,邮件,下载,搜索 --palette 彩色 --size 96 --out .\out\icons
#    1b) 用全量库：需自建导出器——`icons/<name>.js` 默认导出 `{name, svg(u)}`，
#        用 `renderInner(def, { k:'__K__', paint:'template' })`（render.js:309）渲染模板，
#        再由 `fillTemplate({name, markup}, {accent})`（template.js:9）拼成独立 SVG，纯 Node、不需要浏览器；
#        等价于 export.mjs 的浏览器内联路径

# 2) 剥 filter（MyGo 不画，纯瘦身）；保留 mask/渐变
node tools/strip-filters.mjs .\out\icons

# 3) 校验：剥完 Unsupported() 必须为空（见下方 Go 片段里的 panic）
# 4) 生成 Go 常量表（kero 模式：包级变量 + 解析一次）
```

剥离脚本（约 12 行，本次已在 66 个导出文件上验证等价正则）：

```js
import fs from 'node:fs';
for (const f of fs.readdirSync(dir).filter((f) => f.endsWith('.svg'))) {
  const p = `${dir}/${f}`;
  const s = fs.readFileSync(p, 'utf8')
    .replace(/<filter[\s\S]*?<\/filter>/g, '')
    .replace(/\sfilter="url\(#[^)]*\)"/g, '');
  fs.writeFileSync(p, s);
}
```

生成侧建议（与 kero 一致，但加显式校验）：

```go
//go:embed assets/icons/*.svg
var iconFiles embed.FS

var icons = map[string]*ui.SVG{}

func init() {
    entries, _ := iconFiles.ReadDir("assets/icons")
    for _, e := range entries {
        b, _ := iconFiles.ReadFile("assets/icons/" + e.Name())
        s := ui.MustParseSVG(b)
        if u := s.Unsupported(); len(u) > 0 {   // 剥 filter 后应为空，防回退
            panic(e.Name() + ": unsupported " + strings.Join(u, ","))
        }
        icons[strings.TrimSuffix(e.Name(), ".svg")] = s
    }
}
```

验收：`go build` 后对比 exe 增量应 ≈ `Σ SVG × 1.025`；`go test ./internal/archtest -count=1` 全绿（不含本报告引入的依赖）。

---

## 9. 未验证项与风险

1. **930 个的静态总量是外推**：`export.mjs` 只覆盖 `src/icons.js` 的 66 个示例，`icons/` 全量导出需自建导出器（`renderInner` + `fillTemplate` 路径已确认可行，见 §8 步骤 1b），本次未实跑；3.18 MB 由 66 个均值 × 930 得出（§3.3）。
2. **embed 斜率只在 66 个文件上验证**：930 个时链接器常量表比例可能微变，误差预计 <5%。
3. **24px 可读性未逐图标验收**：本次只看了 96px 与 32px；`PROMPT.md` 要求 24/28px 目检，落地前需对入选图标逐个截图确认。
4. **yy 62.6 MB 是历史基线**：本次未重新构建 yy，`+5.1%` 的分母待用当前 `yy.exe` 复核。
5. **未测 WebView 前端整体基线**：只测了图标自身增量，React/Vue 运行时不计入。
6. **Kubai 仍在活跃迭代**：HEAD 是 `feat(site)` 类提交，图标数会变；`versions.json` 可作版本锚点。
7. **未评估把 Kubai 的 filter 用 Go 手写复刻**（阴影可用 `ui` 的绘制能力画）：若原生一定要投影，这是唯一正路，成本另算。
8. **静态均值来自示例集，可能不等于全库均值**：3,420 B 是 `src/icons.js` 66 个示例（复杂图标偏多：设置 5.5 KB、日历 5.0 KB）的均值；`icons/` 930 个里若有大量简单几何图标，全库均值会偏低，3.18 MB 属偏保守（高估）的上界。

---

## 附录 A：本次原始测量输出

```
# A 路线（esbuild --minify --format=esm，node zlib）
e0.min.js   raw=4509   gzip=2255  brotli=1998
e1.min.js   raw=6679   gzip=3239  brotli=2899
e1s.min.js  raw=3371   gzip=1744  brotli=1566
e10.min.js  raw=14887  gzip=6088  brotli=5462
e50.min.js  raw=48496  gzip=15980 brotli=14103
eall.min.js raw=744723 gzip=213800 brotli=163579

# B 路线（66 个静态 SVG）
files=66 total=225704 gzip=65653 brotli=57868
strippedFilters raw=150838 (-33.2%) gzip=43120
withMask=65 withGradient=66
defs=138584 (61.4%) filterDefs=68258 (30.2%) maskDefs=41461 (18.4%)

# go:embed（-ldflags="-s -w"）
base=1489408
n=5  exe=1604608 svgSum=16473  delta=115200
n=20 exe=1653248 svgSum=64008  delta=163840
n=66 exe=1819136 svgSum=225704 delta=329728

# MyGo 运行时（70 个图标）
icons=70 parse_per_set=20.18ms parse_each=288us first_raster_per_set=30.0ms
```

## 附录 B：引用位置

| 事实 | 位置 |
|---|---|
| 不支持 filter | `ui/svg.go:33`、`internal/svg/svg.go:11`（`mygo@v0.11.1`；beta.13 相同） |
| `Unsupported()` / `Image()` | `ui/svg.go:152`、`ui/svg.go:277` |
| kero embed 模式 | `kero/icons.go:14`、`kero/icons.go:18`、`kero/fileicons.go:17` |
| MyGo 内置单色图标写法 | `ui/combobox.go:502`（`parseIcon` + 24 viewBox + `currentColor`） |
| Kubai 图标定义/共享几何 | `icons/mail.js`、`icons/_arrows.js` |
| 外描边用 mask | `packages/core/src/kit.js`（`OL`：2-wide stroke 被自身形状遮罩） |
| 静态导出口径 | `scripts/export.mjs`（`--palette/--state/--size/--pad`） |
| 许可边界 | `LICENSING.md`、`LICENSE-ICONS`（MIT） |