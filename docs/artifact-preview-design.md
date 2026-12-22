# Artifact 预览与安全渲染面：设计与实现（2026-12-19）

> 范围：yy 的 Artifact 卡片从“文件卡片 + 浏览器打开”升级为**独立的不受信任预览页**（`yyart://` + CSP + 版本列表）。
> 口径：`【源码】`读过实现并给行号；`【实测】`本机跑过；`【未验证】`未跑。
> 状态：P0（类型/自动刷新）与 P1（隔离渲染 + 版本）已实现并审计修复；P2（分享/React 编译）不做；2026-12-22 增加受控回写：预览页可用 `window.yy.send(text)` 把一条文本发回打开它的聊天（同源 `POST /a/<id>/act`，见 §1.1）；2026-12-22 晚修复：预览页改为 `yyart://localhost/a/<id>/`，可用相对路径加载同目录资源（修复历史版本里相对路径 logo 不显示），并补上回合结束/撤销后的预览重载与面板「刷新」按钮。
> 产品边界：这是**外壳层**的预览面，不增加模型可见工具/提示词，也不新增存储；是否漂移按产品纪律审计，见 [`product-discipline.md`](product-discipline.md)。

---

## 0. 结论

1. **yy 原本已有 Artifact 的壳**：`write_file`/`edit_file` 成功后在回答下出卡片，点开在面板显示（HTML → Web，Markdown → 编辑器预览）。【源码】
2. **原实现不安全**：页面走 `file://`，而 MyGo 默认把 `file:` 视为**可信 origin**（可调用绑定的 Go 方法）；模型写的 HTML/JS 在应用面板里拥有不该有的能力。【源码 + 实测】
3. **已迁到独立的不受信任预览**：`yyart://localhost/a/<id>` 由 `mygo.Protocol` 的 `http.Handler` 提供，响应带 CSP；预览 WebView 用 `PageOptions{Untrusted: true, DevTools: DevToolsDisabled}`，页面调不到 Go 方法、开不了窗口、跨不了源。【源码 + 实测】
4. **两条路径不共用 WebView**：浏览器页签仍是可信视图；地址栏只把本地 **HTML** 文件当 `file://` 页面打开，本地 SVG 不算（`isHTMLPage` 与 `isPreviewPage` 分开），模型产物只走不受信任预览。【源码】
5. **版本列表复用快照**：卡片显示 `v1..vN`（按内容去重、当前文件即最新版本，>1 个版本时显示，最多最近 6 个），点一版直接预览该版本（历史版本是快照副本，最新版本是当前文件），不新建存储；历史版本是该轮**开始前**的内容；`/undo` 过的快照不列，worktree 聊天按 worktree 根解析。【源码】
6. **实测确认**：CSP 生效（当时 `connect-src 'none'` 下页面 `fetch` 抛 `TypeError`；2026-12-22 起改为 `connect-src 'self'`，只放行同源回写，外站仍被拒）；不受信任页调 `window.mygo.window.close()` 不生效，而可信页同一调用会把窗口关掉（`EvalContext` 报 `window has been destroyed`）。【实测】

---

## 1. 实现分层

| 层 | 实现 | 位置 |
|---|---|---|
| scheme + handler | `yyart://localhost/a/<id>/`（页面）与 `/a/<id>/<相对路径>`（同目录/子目录的图片、样式、脚本、字体），按 id 查登记表，`os.Open` + 大小上限读取文件并设 `Content-Type` / CSP / `nosniff` / `no-store`；同目录路径逐段校验（拒绝 `..`、反斜杠、符号链接），2 MiB 单文件上限；`byPath` 在 Windows 上按小写路径归一 | `internal/app/artifactpreview.go` |
| 预览 WebView | 独立 `NewWebView`，`PageOptions{Untrusted: true, DevTools: DevToolsDisabled}`（`previewViewOptions`），与浏览器 WebView 分开；创建视图期间的第二次加载只保留最后一个目标（`previewPending`） | 同上 |
| 面板 | 新增 `Artifacts` 页签（`platform.TabPreview`），显示文件名 + `untrusted` 徽标 | `internal/platform/window.go`、`internal/app/panel.go` |
| 打开 | `openArtifact`：HTML/SVG → `previewPage`；Markdown → 编辑器预览；其他 → 编辑器 | `internal/app/artifacts.go` |
| 自动刷新 | 预览正显示该文件时，写入后按同一 URL 重载；同一版本再点一次、面板标题行的「刷新」按钮、回合结束（含 bash 改文件）与 `/undo` 之后都会重载当前预览 | `artifacts.go` 的 `reloadArtifact`、`artifactpreview.go` 的 `reloadPreview`/`reloadOpenPreview`、`chat.go` 的 `done`、`sessions.go` 的 undo |
| 版本 | `snapshotArtifactPath` 定位 `turn-NNNN[-aNN]/files/<rel>`；`artifactVersions` 按内容去重并追加当前文件，卡片渲染 `v1..vN` 按钮（最多 6 个，带 `…`），历史提示「第 N 轮之前」、当前提示「当前版本」 | `internal/app/artifacts_versions.go` |
| 注册时机 | `registerArtifactScheme()` 在 `NewWindow` 之前调用（MyGo 要求 scheme 先注册） | `internal/app/entry.go` |

CSP：

```
default-src 'none'; img-src 'self' data:; style-src 'self' 'unsafe-inline';
font-src 'self' data:; script-src 'self' 'unsafe-inline'; connect-src 'self';
media-src 'self' data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'
```

- `script-src 'self' 'unsafe-inline'` 保留交互式 HTML/SVG 的能力，并允许同目录的脚本文件；只要静态展示可改成 `'none'`。
- `connect-src 'self'` 只让页面访问自己的来源（回写端点 `/a/<id>/act` 与同目录文件）；不能访问外网、不能加载外部资源；`'self'` 的资源只来自同一产物自己的文件夹（`/a/<id>/...`，逐段校验、拒绝 `..`/反斜杠/符号链接、单文件 2 MiB），`img-src`/`font-src`/`media-src` 另允许内联 `data:`；`frame-ancestors 'none'` 禁止被嵌入。
- 2 MiB 上限之外，handler 只认登记过的 id，不接受任意路径（页面地址 `/a/<id>/`，资源只能落在该产物文件所在文件夹内）。

### 1.1 回写：预览页把一条消息发回聊天（2026-12-22）

| 项 | 实现 | 位置 |
|---|---|---|
| 页面 API | `PreloadScript` 注入 `window.yy.send(text)`：`fetch(location.pathname + "/act", POST, JSON {text})`，不返回页面可渲染的内容，非 2xx 抛错 | `artifactaction.go` 的 `artifactPreloadScript`、`artifactpreview.go` 的 `previewViewOptions` |
| 端点 | `POST /a/<id>/act`（`serveArtifact` 路由，非 POST 405，其他动作 404） | `artifactpreview.go`、`artifactaction.go` |
| 校验 | `mygo.CallerPage(r.Context())` 必须等于预览 WebView 的页且预览正显示该 id（否则 403）；id 未登记或没被打开过 404；body ≤4 KB（413）；严格 JSON 只认 `{"text":"..."}`、非空、≤2000 字符（400）；同一产物 1 秒最多一条（429） | `artifactaction.go` 的 `artifactAction`、`artifactActionText` |
| 归属 | 打开预览时记下聊天（`artifactClaim`）；只在那个聊天仍显示时投递，切换聊天清空 `previewID` 并作废旧页面的消息 | `artifactpreview.go`、`conversations.go`、`artifactaction.go` 的 `artifactSend` |
| 投递 | 作为**用户消息**走输入框同一条发送路径（运行中 `steer` 入队、未信任文件夹先问信任、`beginSendIn`），但不经过 `command`/`expandCommand`，`/` 开头的行只当文本 | `artifactaction.go` 的 `artifactSend` |
| 不做什么 | 页面不能指定工具名或参数、不能调用 Go 方法、不能读任何响应；不做 A2UI 组件目录、不做流式解析 | — |

---

## 2. MyGo 能力与实测

| 能力 | 事实 | 证据 |
|---|---|---|
| `PageOptions.Untrusted` | 页面不调用任何 Go 方法、不开窗口、不下载、不跨源；自定义 scheme 请求仍到 handler | `page.go:499-516`【源码】 |
| `Protocol.HandleFunc` | 自定义 scheme 由 `http.Handler` 服务，可设响应头；页面可用相对 URL | `protocol.go:57-82`【源码】 |
| 自定义 scheme 的页面地址 | 页面看到 `location.protocol == "http:"`（MyGo 把它映射成 http） | 实测 |
| CSP 生效 | `connect-src` 违规事件触发，`fetch('https://example.com')` 抛 `TypeError` | 实测 |
| `window.mygo.window.close()` | 不受信任页：调用返回、窗口不死；可信页：窗口被关，`EvalContext` 报 destroyed | 实测 |
| 同源 `fetch` | `connect-src 'self'` 下页面 `fetch("/a/<id>/act", POST)` 到达 handler，请求带 `origin=http://yyart.localhost` | 实测（探针，已删） |
| `PreloadScript` | 脚本在页面自身脚本之前运行，`window.yy.send` 可用；页面 `click()` 与 `EvalContext` 调用都能发到 handler | 实测（探针，已删） |
| `navigator.userActivation.isActive` | 页面加载时为 `false`，但脚本自动调用仍能发出：手势检查不可靠，安全只能靠服务端校验 | 实测（探针，已删） |

**结论**：`Untrusted` 足以挡住“页面调 Go 能力”这条主风险（源码行为）；CSP 补上“页面外带数据/加载外部资源”。两者叠加后，模型写的 HTML 只能在自己的页面里画。测试 `TestPreviewViewIsUntrusted` 钉住 `Untrusted` 与禁用 DevTools，回退会红。

---

## 3. 版本与归因

- 归因：`artifact.id` 进程内自增，`artifact.path` 绝对路径；预览 URL `yyart://localhost/a/<id>`，一个路径复用同一个 id（Windows 上大小写不敏感）。
- 版本：快照目录 `snapshots/<session>/turn-<NNNN>[-aNN]/files/<rel>`；`artifactVersions` 从 `snapshot.List(session)` 里筛出包含该文件的 turn，按 turn 去重（重试保留最后一次 attempt），再按内容 hash 去重（同一内容的多个快照只算最早那一轮），最后把**当前文件**在内容与最新快照不同时追加为最新版本（刚改完还没有下一轮快照，所以改完立刻能看到新版本）。
- 命名：按钮按列表序号叫 `v1`、`v2`…，最多显示最近 6 个（更早的前面显示 `…`）；历史版本的 tooltip 是「第 N 轮之前 · 快照路径」，当前版本的 tooltip 是「当前版本 · 文件路径」。
- 刷新：`addArtifact`（写/改文件）、`takeSnapshot`（新快照拍完）、回合结束（`done`，覆盖 bash/构建改文件）和 `/undo` 之后都会重算当前聊天**所有**卡片的版本列表，所以创建卡片也会显示后来新增的版本，不会停在创建时的空列表；回合结束与 `/undo` 还会重载正在显示的预览（面板开着、停在成品页签），同一版本按钮再点一次与面板标题行的「刷新」按钮也会重新读盘；从 transcript 重新打开的聊天在 `turnsFromStore` 重建卡片时也按同一规则算好（每个文件只扫一次快照），不用等下一轮，并且同一轮内对同一路径的多次调用合成一张卡片（保留 `Created` 动作，与实时运行时 `addArtifact` 的合并一致）。列表变化时换成新的 `*artifact` 再 `Update`（`ui.For` 对 `==` 相同的项保留旧行，原地改字段不会重绘卡片）。
- 按钮：版本行在卡片底部、在「打开文件」按钮之外（不嵌套按钮，点偏了不会误开文件）；每个按钮是带 `vN` 文字的胶囊，`Padding(4,10)`，有边框与 hover 背景，不只是一个供辅助技术读的空标签。**高亮跟随预览面板当前显示的版本**（面板开着、停在 Artifacts 页签且 `previewAddr` 等于该版本路径时显示强调色与强调边框，并设 `AccessSelected`），不再固定标在某个按钮上。
- **语义**：历史 `vN` 是**第 N 轮开始前**的快照内容；当前文件（最新版本）就是卡片默认打开的对象。
- 过滤：`m.Undone` 的快照不列；root 取聊天的 worktree（有则用 worktree，否则用 transcript meta 的 `Cwd`）；文件不在 root 内会被拒绝，名为 `..notes.html` 的合法文件不会被误判（按分隔符判定 `..`）。
- 点 `v12` → `previewPage(snapshotFile)`，预览的是那一刻的副本；点「当前版本」→ `previewPage(path)`，预览当前文件。
- 不新增目录/数据库；快照按既有配额淘汰，版本列表随之减少；卡片最多显示最近 6 个版本。

---

## 4. 测试

| 测试 | 验证 |
|---|---|
| `TestArtifactKind` | 网页 / SVG / Markdown 识别，源码/图片无类型 |
| `TestSVGArtifactOpensInPreview` | SVG 卡片进预览页，`previewAddr` 指向文件 |
| `TestArtifactOpenInPreview` | 只有“面板开着 + Preview 页签 + 正显示该文件”才重载 |
| `TestArtifactPreviewServesWithPolicy` | handler 返回文件、`text/html`、CSP 三项、`nosniff`；同一路径复用 id |
| `TestPreviewViewIsUntrusted` | 预览视图 `Untrusted: true` 且 `DevToolsDisabled` |
| `TestPreviewNeverUsesTrustedBrowser` | 产物不进可信浏览器；本地 SVG 不是地址栏页面，本地 HTML 是 |
| `TestReloadArtifactReloadsOnlyShownPage` | 只重载正在显示的那一页 |
| `TestReloadOpenPreviewOnlyWhenShown` | 回合结束/撤销触发的重载只在成品页签显示时生效 |
| `TestTurnEndRefreshesShellEditedArtifact` | bash 改过的页面在回合结束后卡片版本出现「当前文件」，预览也重载 |
| `TestArtifactPreviewServesSiblingFiles` | 页面可按相对路径加载同目录/子目录文件；`..`、反斜杠编码、目录、缺失文件一律 404 |
| `TestServeArtifactBoundaries` | 未知 id / 超 2 MiB → 404；非 GET/HEAD → 405；HEAD 无 body；CSP 含 `frame-ancestors 'none'`；`/act` 只收 POST、未知动作与未打开的 id 404 |
| `TestArtifactActionOnlyFromPreviewPage` | 只有显示该产物的预览页能发（无调用者/别的页/未显示 → 403）、未知 id 404、1 秒内第二条 429 |
| `TestArtifactActionBodyLimits` | 非 JSON、数组、空/空白文本、未知字段、尾随内容、超长文本 → 400；超 4 KB → 413；合法 `{text}` → 204 |
| `TestArtifactActionDeliversToItsChat` | 页面消息作为用户消息进模型请求并得到回复；`/new` 只当文本、不执行命令 |
| `TestArtifactActionQueuesWhileRunIsGoing` | 运行中页面消息作为 steer 入队并进下一次模型调用 |
| `TestArtifactActionDroppedAfterChatSwitch` | 切换聊天清空预览归属（403），旧聊天的待投递消息被丢弃 |
| `TestSnapshotArtifactPath` | turn 目录、attempt 后缀、root 外拒绝、`..notes.html` 不误伤 |
| `TestArtifactVersionsFromSnapshots` | 版本列表读快照、序号 v1/v2、撤销的快照不列、撤销后当前文件成为最新版本 |
| `TestArtifactVersionsSameContentAndCurrent` | 同内容快照只算一个版本；改完还没新快照时当前文件立即成为新版本（v1、v2） |
| `TestArtifactVersionsWorktreeRoot` | worktree 聊天按 worktree 根解析版本 |
| `TestArtifactCardShowsVersions` | 同一文件写两次后两张卡片都出现 `v1`、`v2` 按钮（各一个，首轮卡片随刷新重绘）、按钮尺寸可点（≥24×20），点 `v1` 打开第 2 轮快照且只有 `v1` 被标记，点 `v2` 打开当前文件且只有 `v2` 被标记；从 transcript 重开聊天时卡片也带 `v1`/`v2` |
| `TestReopenedChatKeepsOneCardPerFile` | 从 transcript 重开聊天时，同一轮内对同一文件的 3 次 `edit_file` 合成一张卡片，`write_file` 后接 `edit_file` 仍保留 `Created` |
| 原有 `TestArtifact*` | 写文件/编辑/恢复/默认工作区行为不变（断言从 `tabWeb` 改为 `tabPreview`） |

`go test ./internal/app -run 'TestArtifact|TestSVGArtifact|TestPreview|TestReloadArtifact|TestServeArtifact|TestSnapshotArtifactPath'` 与 `-run 'TestArtifactAction'` 全过。

---

## 5. 未验证与限制

1. **`Untrusted` 的 Go 方法隔离只实测到 `window.close`**：绑定服务在测试程序里两种模式都未出现（未生成 TS 客户端），不能用它证明“绑定不可见”；结论以 `page.go:499-516` 源码为准，仍需在真实前端里再验一次。
2. **CSP 在 WebView2/WebKitGTK 的 `yyart://` 响应上是否 100% 强制**：Windows 实测生效，其他平台未跑。
3. **`EvalContext` 与 `Untrusted` 的组合**：本次只用于 `close()` 对照，未测更多 API。
4. **预览页的资源**：同目录及子目录的相对资源（图片/CSS/JS/字体，`/a/<id>/<相对路径>`）可加载，受 2 MiB 单文件上限约束；`../`、绝对路径（`/xx.png`）、外部 URL 与 `file://` 仍被拒（CSP `'self'` 只覆盖本产物文件夹）；需要跨文件夹或联网的资源仍需内联或走开发服务器（可信网页页签）。
5. **版本列表的 UI 密度**：超过 6 个版本只显示最近 6 个（前面显示 `…`），更早的版本不可点；历史版本是轮前快照，最新版本（当前文件）指向当前文件；版本按内容 hash 去重，不按 diff 展示变化。
6. **Markdown** 仍走编辑器预览，没有进 untrusted 预览；若将来走 WebView，需要先做 Markdown → HTML。
7. **回写只到聊天，不到工具**：页面不能调工具、不能读响应；`navigator.userActivation` 不可靠，手势限制不做，靠服务端校验（预览页身份、`{text}` 白名单、4 KB、1 秒一条、聊天归属）。真机手验用探针做过（同源 fetch + 预加载脚本），完整 UI 流程（点按钮 → 对话出现用户消息 → 模型回复）仍需人工验收。

---

## 6. 下一步（3 选）

1. 在真实前端里补一次 Go 绑定隔离验证（生成 TS 客户端后调一个 bound 方法）
2. 把 Markdown 也迁到 untrusted 预览（内置 Markdown → HTML）
3. 给版本列表加 diff / 轮后快照（目前不做；先守住 P2 不做的边界）
