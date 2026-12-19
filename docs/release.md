# 发布与自动更新

yy 的发布产物由 `go tool mygo build` 生成：安装包（NSIS）、归档、签名后的更新清单
（`update-windows-amd64.json`）与增量更新。应用内的 `mygo.Updater` 用编译进 exe 的公钥校验
签名与 SHA-256，再原地替换文件；启动失败的新版本会被自动回滚。

配置在 `mygo.json` 的 `updates` 段：

```json
"updates": {
  "publicKey": "NXIJSuzttsbNARCa1cilxugmkWUOFA0r3y2O8C9LX5c=",
  "github": "hg-hyy/y-y",
  "tagPrefix": "v"
}
```

`publicKey` 是更新签名公钥（`mygo keygen` 生成）；`github` 指向发布更新的公开仓库；
`tagPrefix: "v"` 表示标签形如 `v0.1.0`，版本号取 `mygo.json` 的 `version`。

## 签名密钥

```bash
go tool mygo keygen
```

默认写到 `%APPDATA%\mygo\update-keys\`：

- `mygo-update.key`：私钥，**不要提交进仓库**。`mygo build` 从环境变量
  `MYGO_UPDATER_PRIVATE_KEY` 读取（`release.cmd` 在变量未设置时会自动读这个默认位置）。
- `mygo-update.pub`：公钥，内容就是 `mygo.json` 的 `updates.publicKey`。

私钥丢失后已安装的 yy 无法再更新；泄露则任何人都能签出 yy 会接受的更新。请备份到密码管理器，
并在 GitHub 仓库里添加 Actions secret `MYGO_UPDATER_PRIVATE_KEY`（内容为私钥文件全文）：

```bash
gh secret set MYGO_UPDATER_PRIVATE_KEY < path/to/mygo-update.key
```

或在仓库 Settings → Secrets and variables → Actions 里手动添加。

## 发一个新版本

1. 改 `mygo.json` 的 `version`（如 `0.2.0`），并在 `CHANGELOG.md` 加 `## 0.2.0` 一节
   （该节成为更新窗口/设置页显示的发布说明；文件存在时缺少对应小节会让构建失败）。
2. 提交并推送 `main`，等 CI 全绿。
3. 打标签并推送：

   ```bash
   git tag v0.2.0
   git push github v0.2.0
   ```

`.github/workflows/release.yml` 随后：

- `draft-release`：校验标签 `v<version>` 与 `mygo.json` 一致，创建草稿 release（正文取 `CHANGELOG.md` 对应小节；小节为空时才回落到 `--generate-notes`，后者只列合并的 PR，直接提交的仓库会得到空正文）；
- `build`：windows-latest 上 `go vet` + `go test`，再 `go tool mygo build -platform "windows/amd64" -upload`，
  把安装包、归档、更新清单与增量更新上传到草稿；随后打包免安装版
  `yy-<version>-windows-amd64-portable.zip`（`yy.exe` + `README.md` + `LICENSE` + `THIRD_PARTY_NOTICES.md`），
  把它的 SHA-256 追加进 `SHA256SUMS` 并重新上传这两个文件；
- `publish`：把草稿转为正式发布。应用检查的就是最新正式发布里的 `update-windows-amd64.json`。

发布前可以在 GitHub 的草稿页检查产物与发布说明；需要人工确认时，删掉 `publish` 作业或先停用它。

若某个作业失败（例如 secret 未设置、上传中断），在 Actions 页面对该次运行点 **Re-run failed jobs**
（或 `gh run rerun <run-id> --failed`）：`draft-release` 发现草稿已存在会跳过创建，`build` 重新构建并上传，
`publish` 再把草稿转正。同一标签的发布不会并发执行（`concurrency: release-<tag>`，后者排队等待）。

## 发布后的人工验证

`release.yml` 只证明构建、签名与上传成功；下面几步需要在一台干净的 Windows 机器（或虚拟机）上人工确认，
结果记到 `docs/handover.md` 与 `CHANGELOG.md`：

1. **安装包**：从草稿/正式 release 下载 `yy-setup-<v>-amd64.exe`，安装后运行 `yy --version` 应输出 `yy <v>`；
   托盘、单实例与「设置 › 通用」页能打开。
2. **免安装版**：下载 `yy-<v>-windows-amd64-portable.zip`，解压到任意目录运行 `yy.exe`，`yy --version` 应输出
   `yy <v>`，右侧面板能开终端标签（`ghostty-vt.dll` 已内嵌，目录里没有附带文件）；`SHA256SUMS` 里有该 zip 的一行。
3. **更新检查**：在已安装的旧版本（如 v0.1.0）里打开「设置 › 通用」的更新区域点 `Check for updates`（检查更新），
   应显示新版本号与 `CHANGELOG.md` 对应小节的发布说明；确认前不应下载。
4. **安装与重启**：点 `Install and restart`，应显示下载百分比，校验签名与 SHA-256 通过后自动重启，
   `yy --version` 变为新版本。
5. **回滚**：让新版本在窗口出现前退出（例如临时替换/破坏新版本目录里的 `yy.exe`）后再启动，mygo 应换回旧版本
   并在「通用」页提示被回滚的版本，同一版本不再提示更新。
6. **拒绝篡改**：把 `update-windows-amd64.json` 或更新归档换成改过的文件，检查更新/安装应被签名或校验拒绝并保留旧版本。
7. **发布记录**：把验证日期、版本号与结果写入 `docs/handover.md`（并更新 `docs/roadmap.md` 的 W4 行）。

> 现状（2026-12-19）：`v0.1.0`、`v0.1.1`、`v0.1.2`、`v0.1.3`、`v0.1.4` 均已发布（`https://github.com/hg-hyy/y-y/releases`），
> `release.yml` 的 draft-release / build / publish 全部通过。`v0.1.4` 标签指向 `2505027`，产物：
> `yy-setup-0.1.4-amd64.exe`、`yy-0.1.4-windows-amd64-portable.zip`、`yy-0.1.4-windows-amd64.tar.gz`、
> `yy-0.1.1-to-0.1.4-windows-amd64.delta`、`yy-0.1.2-to-0.1.4-windows-amd64.delta`、
> `yy-0.1.3-to-0.1.4-windows-amd64.delta`、`update-windows-amd64.json`、`install.ps1`、`SHA256SUMS`。
> 已人工确认：v0.1.0 安装与基本功能正常、v0.1.1 → v0.1.2 自更新在一台机器上成功（另一台因到 GitHub 下载端点的连接 `EOF` 失败，
> v0.1.3 起检查会重试并给出连接中断提示）。`v0.1.2` 的 GitHub 发布正文只有 compare 链接（旧 `--generate-notes` 的结果，
> 可在发布页手动粘贴 `CHANGELOG.md` 的 0.1.2 小节）；`v0.1.3` 起 `draft-release` 直接用 CHANGELOG 小节作正文。
> 尚待人工验证：v0.1.4 安装与免安装版解压运行、`v0.1.3 → v0.1.4` 自更新、回滚与拒绝篡改（见上文 7 步与 `docs/roadmap.md` W4）。
>
> **v0.2.0（2026-12-19，源码层已构建，未打标签/未发布）**：`mygo.json` 升到 `0.2.0`，本地 `release.cmd 0.2.0 -notest` 成功——`dist/yy-0.2.0-windows-amd64/` 含 `yy.exe`（`yy --version` 输出 `yy 0.2.0`）、`yy-setup-0.2.0-amd64.exe`、`yy-0.2.0-windows-amd64.tar.gz`、带 `signature`/`signature2` 的 `update-windows-amd64.json`、`install.ps1`、`SHA256SUMS`，另有 `dist/yy-0.2.0-windows-amd64-portable.zip`。本地构建时到 GitHub 取上一版 `update-windows-amd64.json` 连续 TLS 握手超时（`Bad Gateway`），所以**没有生成增量包**；增量包与 `release.yml` 的三作业由推 `v0.2.0` 标签后的 CI 构建/上传。真机走查（安装包、免安装版、`v0.1.4 → v0.2.0` 自更新、回滚、拒绝篡改）与 v0.1.4 遗留人工项均未做，步骤同上 7 步。

## 本地发布

```bash
release.cmd                 # 版本取 mygo.json；先跑全量测试，再 mygo build，打包到 dist/
release.cmd 0.2.0 -notest   # 指定版本、跳过测试
```

`release.cmd` 默认生成安装包与（有私钥时）签名更新文件，并复制到
`dist\yy-<version>-windows-amd64\`，同时把免安装版打包成
`dist\yy-<version>-windows-amd64-portable.zip`（解压即用的 `yy.exe` + `README.md` + `LICENSE` + `THIRD_PARTY_NOTICES.md`）：

```
yy.exe
yy-setup-<version>-amd64.exe       # NSIS 安装包
yy-<version>-windows-amd64.tar.gz  # 更新归档
update-windows-amd64.json          # 更新清单（有签名私钥时）
install.ps1
SHA256SUMS
```

免安装版与安装包用的是同一个 `yy.exe`（终端库已内嵌），区别只在安装包会注册安装目录、开始菜单与卸载项。

没有私钥时 `mygo build` 会警告 `Not signing an update`，仍生成安装包，但不生成签名更新文件。
上传到 GitHub 发布请用 `go tool mygo build -upload`（需要 `GH_TOKEN`/`GITHUB_TOKEN` 与
私钥，以及 PATH 里的 `gh`），一般交给 `release.yml` 完成。

## 应用内的更新体验

- **自动检查**：窗口打开约 4 秒后静默检查一次；发现新版本时弹一条 Toast 提示到
  “设置 › 通用”安装，不打断当前操作。
- **检查失败的重试**：一次检查在 60 秒内最多重试 3 次（间隔 2、5、10 秒），只对瞬时故障重试
  （连接被重置/断开、`EOF`、超时、网关 5xx/429）；仍失败时手动检查显示“与更新服务器的连接中断，
  请稍后重试。”，原始错误写入 `yy.log`。
- **设置 › 通用 › 更新**：显示当前版本（`yy v<version>`）、“检查更新”“安装并重启”按钮，
  以及更新说明（发布说明整理为列表，截断在 100 字以内）；发现新版本时显示该版本的说明，
  没有待装更新时显示当前版本在 `CHANGELOG.md` 里的小节（`internal/app/changelog.md` 是
  嵌入的副本，由 `internal/archtest` 校验与根目录 `CHANGELOG.md` 一致；开发构建显示最新一节）。
- **托盘菜单**：“检查更新…”打开设置 › 通用。
- **安装**：下载并显示百分比进度；校验签名通过后替换文件，成功后自动重启进新版本。
  失败时保留旧版本并在页面上显示原因（可重试）。
- **回滚提示**：新版本若在窗口出现前退出，mygo 会在下次启动时换回旧版本并记住失败的版本；
  yy 启动后在页面上显示回滚提示（同一版本只提示一次），之后的检查不再提供该版本。
- **不支持的构建**：`go build` 的本地构建（非 `mygo build` 发布版）没有更新公钥，
  `mygo.Updater.Enabled()` 为假，手动检查会说明“此版本无法自动更新”。

相关代码：`internal/app/update.go`（检查、安装、进度、回滚提示、通用页更新区域）、
`internal/app/generalsettings.go`（通用页布局与外观/语言/快捷键区域）、
`internal/app/settings.go`（设置弹窗入口）、`internal/app/tray.go`（托盘项）、
`internal/app/version.go`（`go tool mygo build` 未注入 `Version` 时回落到 `mygo.json` 的版本，
保证 `yy --version` 与更新器比较的版本一致）。
