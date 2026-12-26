# Kiri 调研报告：Rust 写的轻量容器运行时（Docker Engine API 兼容，自研 VMM + guest PID 1）

- **日期**：2026-12-25 · **仓库**：`D:\github\kiri`（`https://github.com/libracoder/kiri`，全量 clone，工作树干净）
- **基线**：HEAD `22d09eb0`（2026-12-25 13:10 +0100），`v0.3.4`（2026-12-22），Apache-2.0，首提交 `15c6bd7a`（2026-11-02，提交信息 `Kiri 0.1.14`）
- **yy 基线**：`572d83f`（工作树含并行会话改动；`docs/generated/facts.md` 记录：生产 516 文件/99,192 行、测试 84,460 行、50 工具、1,737 Test）
- **证据等级**：规模/许可/git/GitHub 数据/本机测试为**实测**；架构与机制为**代码审读**（主会话复核了 VMM 选择、HVF/Rosetta、Forge pin、sleep 语义、语言数、计数项；其余来自并行只读审查）；README/roadmap/bench 为**文档宣称**。**未构建/未运行 daemon、VM、UI、e2e**；本机只跑了 3 个纯 Rust crate 的测试（§6）。

---

## §0 结论先行

| 项 | 结论 |
|---|---|
| **是什么** | 轻量的 **Docker Desktop 替代品（容器运行时）**：Rust 单二进制 `kiri` 实现 Docker Engine API 1.48 + Compose/buildx 兼容，在 macOS 上把容器跑在自研小 VM（VZ 或自研 HVF），在 Windows 上经由 **WSL2**（`kiri-win.exe` 只是桥），在 Linux 上直接跑宿主内核。没有 runc/shim/dockerd：guest PID 1 是一个约 900 KB 的静态 Rust agent，一次 `clone3`+`CLONE_INTO_CGROUP` 进容器。名字来自伊博语 *ntakịrị*（小） |
| **体量/热度（实测）** | GitHub API：**19,015★ / 952 fork / 106 open issue / 63 contributors / 26.3 MB**；创建于 2026-11-02（约 7.4 周），706 commits，近 30 天 350 commits，17 tags，最新 `v0.3.4`（12-22，20 个资产）；`libracoder` 一人 578/706 commits（≈82%） |
| **代码（实测）** | Rust 生产 **363 文件 / 403,918 行**（`#[test]` 3,216 个主要内联在其中）；另有 UI 测试 JS 194 文件/18,160 行、Python 测试/脚本 21/3,739 行、Go SDK 1/212 行、Swift 94 行；`Cargo.lock` 325 包；9 个 workspace crate |
| **许可** | `LICENSE` 为标准 **Apache-2.0**（全文 202 行，无附加条款；§6 商标条款 + README 请求 fork 改名换标）；guest 内核为 Linux **GPL-2.0**（`guest/kernel` 提供配置/22 个补丁/源码获取方式） |
| **与 yy 关系** | **不同赛道，非竞品**：yy 是 Go+MyGo/WebView 桌面 AI coding agent，Kiri 是容器/VM 运行时，不产出 AI 功能。可借面主要是**工程/安全/评测实践**（回归因果登记、真实 CLI e2e+SOAK、插件沙箱+权限+secret 代次、CI 防自改、i18n 门禁、性能门禁）；「yy 工具沙箱是否可选 Kiri」仅作 P2 评估（Windows 侧依赖 WSL2，不适合直接嵌入） |
| **强项** | 技术密度极高：自研 guest runtime（namespaces/overlayfs/caps/seccomp/rtnetlink+nftables/DNS/DHCP）+ 自研 ARM64 HVF VMM（含 FUSE virtiofs、用户态 TCP/IP NAT）+ 自研 h2c/HPACK 代理接 buildx + redb 状态库；工程化测试（3,216 Rust 测试、UI 194 场景、e2e 911 条断言 + 泄漏 soak、回归表 565+ 具名检查）；最近 3 个 hardening 提交把威胁写进单测名 |
| **风险/短板** | 单人主导（82% 提交）；文档明显滞后于代码（§3 列 10 项）；自研 VMM/内核补丁/网络栈/seccomp 的长期维护与攻击面；`index.html` 15k 行、`compose.rs` 10k 行、`engine.rs` 20.6k 行巨型文件；Windows 硬依赖 WSL2；e2e 不在每个 PR 跑；`docs/fix-registry.md` 415 条但无代码/CI 强制；更新签名在 Windows 编译期可选；`bench/results.json` 停在 VZ 时代（2026-10-24） |

---

## §1 实测数据

| 维度 | 实测值 |
|---|---|
| Git | 706 commits（首提交 `15c6bd7a` 2026-11-02 18:32 +0100「Kiri 0.1.14」，**0.1.0–0.1.13 无 git 历史**；`docs/releases` 有 23 篇 release note 从 0.1.0 起）；17 tags（`v0.3.4` … `v0.0.1-signtest.*`、`sdk/go/v0.1.0-alpha.1`）；作者 `git shortlog`：Precious Okwu 575 + 其余 62 人（GitHub API contributors 63，含匿名折算）；近 30 天 350 commits |
| GitHub 发布 | `v0.3.4`（2026-12-22，20 资产，累计下载 4,904）、`v0.3.3`（12-14，8,808）、`v0.3.2`（12-07，10,904）、`v0.3.1`（12-07，2,332） |
| Rust 分 crate（prod 行 / `#[test]`） | `kiri` 215 文件/243,320 行、2,079；`kiri-init` 45/59,524、494；`kiri-win` 28/28,911、214；`kiri-image` 23/25,106、283；`kiri-vmm` 18/20,734、86；`kiri-api-proto` 25/18,261、0；`kiri-proto` 3/4,274、43；`kiri-share-proto` 2/699、14；`kiri-zstd` 1/427、3；测试属性合计 **3,216** |
| 非 Rust 代码 | UI 测试 JS 194 文件/18,160 行 + prod JS 8/3,948；Python prod 14/4,839 + test 21/3,739；Go 测试 5/1,069 + SDK 1/212；Swift 2/94；Go/Python/Rust/TS 插件 SDK 各 1 个测试 |
| 文档/测试资产 | `docs/features.md` 25 KB、`docs/development.md` 10.8 KB、`api/plugins.md` 21 KB、**`docs/fix-registry.md` 240 KB / 2,554 行 / 415 条 `### #` 记录**、`tests/regressions.tsv` 1,135 行、`tests/e2e.sh` 3,993 行 / **911 个 `t` 断言调用**（文档写「~350 checks」口径不同）、`guest/kernel/patches` **22 个 `.patch`**、`NOTICE` 518 KB、UI 语言包 **41 个 JSON + 英文源 = 42 种**（`ui/lang.rs:24` `FILES: [( &str,&str); 41]`） |
| CI | 7 个 workflow：`tests.yml`(27.0 KB)、`release-windows.yml`(7.4 KB)、`release-windows-collect.yml`(8.5 KB)、`perf.yml`、`benchmark.yml`、`codeql.yml`、`ui-tests.yml` |
| 大文件热点 | `daemon/engine.rs` 20,629；`daemon/api.rs` 14,008；`kiri-init/linux/container.rs` 10,140；`ui/compose.rs` 10,128；`daemon/ports.rs` 9,193；`api-proto/gen/runtime.v1.rs` 7,664；`ui/index.html` 约 15.5k 行；`kiri-win` 增量 `daemon`/`ui` 合计 28.9k 行 |

---

## §2 架构与机制（代码审读）

```
docker CLI / compose / buildx / kiri CLI / kiri UI
        │  ~/.kiri/run/docker.sock（Docker Engine API 1.48；Linux 用 /run/kiri/docker.sock）
        ▼
kiri daemon（redb state.db + images.db；镜像/layer 在宿主解包缓存；端口/DNS/CA/更新）
        │  vsock（kiri-proto：no_std、84 种消息、PROTOCOL=17、帧 ≤1 MiB、端口 1024..1043）
        ▼
guest（macOS: VZ 或自研 HVF VM；Linux: 宿主内核直接跑；Windows: WSL2）
  └─ kiri-init（PID 1，~900 KB 静态 musl）单 poll 循环：收 host 请求 / 收尸 / 输出 / 端口 / DNS / DHCP
       └─ clone3 + CLONE_INTO_CGROUP → namespaces → overlayfs + pivot_root → caps(14) + seccomp → exec
```

| 层 | 实现要点（file:line，子审查读码） |
|---|---|
| **无 runc/shim/dockerd** | `kiri-init/src/linux/container.rs:1239-1336` `clone3(CLONE_INTO_CGROUP)`（失败回退 clone+写 `cgroup.procs`）；`:1261-1300` NEWNS/UTS/IPC/CGROUP/NET/PID；`:1805-2010` overlayfs；`:3248-3277` `pivot_root(".", ".")`；`:29-43` Docker 默认 14 caps；`seccomp.rs:1-10` **自研 deny-list BPF**（`io_uring`/`AF_VSOCK` 永久禁，`SPEC_ALLOW`）；`netlink.rs` 4.2k 手写 rtnetlink+nf_tables；`dns.rs` 127.0.0.11:53 嵌入式 DNS + DHCP；大拷贝/`cp` 走 fork 子进程；`--init` 提供 tini 式 PID 1 |
| **VMM 后端** | `kiri-vmm/src/lib.rs:52-57` `resolve_vmm_backend`：auto → **HVF**（支持且未开嵌套）否则 **VZ**；`hvf/` 仅 aarch64、macOS 15+、`hv_gic_*`；Intel 只能 VZ；**Linux 无 hypervisor**（`process.rs` 直接跑 kiri-init）；嵌套虚拟化（`/dev/kvm`）只在 VZ 提供（`hvf/mod.rs:222` 明确拒绝）；**无 GPU 设备**；`usernet.rs` 201 KB 自研以太/ARP/DHCP/ICMP/UDP/TCP NAT（1024 流） |
| **设备/内存** | VZ：vsock、VirtioFS+Rosetta share、VirtioBlk、VZVirtioNet、entropy、balloon、console；HVF 全自研 MMIO：console/rng/blk（APFS `F_PUNCHHOLE`）/vsock/balloon/net/fs（FUSE 7.31，4 worker）；balloon 动态目标 `engine.rs:234-330`；**空闲 60 s 的 `sleep_if_idle` 实为关机 + retire（`engine.rs:4989+`），不是快照恢复** |
| **host↔guest 协议** | `kiri-proto`：`no_std`+`forbid(unsafe_code)`，帧 `len u32|kind u16|payload`，`PROTOCOL=17`，84 个 `Msg` 变体，固定端口 1024–1043；单连接顺序 RPC + Ack/Error，无通用 call id；输出 64 KiB 分片 + `InputConsumed` 4 MiB 流控；`kiri-api-proto` vendored containerd/CRI/DRA v1 + pluginregistration，`cri.sock` 同时服务 containerd API 与 CRI |
| **Docker API** | `API_VERSION="1.48"`（min 1.24）；容器全生命周期 + exec/attach/logs/archive/stats/events/cp/commit/export、images、volumes、networks、`/build`、`/grpc`、`/session`、`/distribution`；swarm/services/nodes/secrets/configs/plugins 未实现（404）；约 60 个私有 `/kiri/*` 端点；`events` 内存历史+广播+过滤；`attach/exec` 用 HTTP upgrade + 8 字节复用帧；调用者身份（容器/WSL/宿主）分级与黑名单 `api.rs:196-235` |
| **状态/持久化** | `state.db`（redb 5.0.1）表 `meta/meta_bytes/containers/volumes/volume_sizes/networks`（`statedb.rs:37-42`），`schema_version=1`，旧 JSON 只读迁移 + `.corrupt` 隔离 + 原子换库；写路径 diff + `Durability::None`，由 `kiri-sync` 100 ms/1 s 后 fsync（`engine.rs:5674-5812`）；`images.db` 表 `meta/meta_bytes/images` + 多进程三层锁（`imagedb.rs:1-40`） |
| **镜像/构建** | `blobs/sha256` + `images.db` + `tmp/`（`store.rs:1-20`）；pull 4 并发、tee 给 guest 边下边解（`engine.rs:2644-2830`）；`save/load` 兼容 Docker `manifest.json` 与 OCI layout；**Forge 不是 Cargo 依赖**：独立 `kiri-forge` worker 二进制，`cli_pins.rs:118-127` 钉 `FORGE_VERSION="0.1.5"`+四平台 SHA-256，`forge_rpc.rs:22-39` 帧 JSON + `SCM_RIGHTS` Unix RPC；`Cargo.lock` 中无 `kiri-forge`（实测）；BuildKit 用钉 digest 的 `moby/buildkit:buildx-stable-1`（`builder.rs:31-40`），空闲 300 s 暂停（`:865-916`）；自研 HTTP/2+HPACK+protobuf 代理接住 buildx `/grpc`,`/session`（`grpc.rs`）；本地只读 registry mirror `127.0.0.1:47391` |
| **网络/端口/DNS** | 默认 bridge `kiri0` 172.17/16，用户网络从 172.18 起（`network.rs:1-20`），IPv6 ULA /48；`*.kiri.local` 由宿主 127.0.0.1:53535 + `/etc/resolver`（`dns.rs`），`domains.rs` 在 80/443 按 Host 路由；`~/.kiri/tls` 自建 CA（rcgen name constraints 限定两后缀）；端口转发优先 guest 内核 DNAT 61000–65535（`ports.rs:2001-2025`），NAT 不可达回退 vsock 中继；会话上限 896/1024、每对端 64；`host.docker.internal=198.19.248.254` |
| **崩溃恢复** | VM 链路 EOF → `Event::Lost`（`vmlink.rs:83-92`）→ 运行中容器 `Exited(255)` → 独立 `kiri-vm-recovery` 线程按 generation 可取消（`engine.rs:4602-4682`）→ 退避 100 ms·2ⁿ ≤60 s（`:959-968,6167`）；旧 VM 先 retire（10 s 正常 + 10 s 强制，`vmlink.rs:1296-1298`）；与 `docs/development.md:155-171` 一致 |
| **平台** | macOS：VZ（objc2-virtualization，12.3+）或自研 HVF；Rosetta 仅 VZ（`hvf/mod.rs:382-383`、`apple.rs:855`）；Windows：`kiri-win.exe` 原生窗口/托盘 + 命名管道 `\\.\pipe\kiri` + 一条长驻 `wsl.exe -u root -- kiri bridge`（`kiri-win/src/main.rs:1-8`），WSL 内是同一 musl Linux `kiri` 二进制，WiX 5 per-user MSI + 钉哈希 WSL MSI；Linux：直接宿主内核，cgroup v2、AppArmor/SELinux 用宿主 LSM，嵌套即 `/dev/kvm` |
| **扩展** | k8s：`kiri k8s` 是钉 digest 的 `rancher/k3s:v1.37.1-k3s1` 特权容器（`k8s.rs:14-24`），真节点模式 `kiri node enable` + `cri.sock`（`docs/kubernetes-node.md`）；`kiri machine` 实为长驻容器（`machine.rs:1-9`）；`kiri share` 自研 `kiri-share-proto`（no_std + TLS 到 `edge.runkiri.com`）；USB(beta) 走 USB/IP over vsock / usbipd-win；GPU(beta) Linux CDI、WSL2 `/dev/dxg`、macOS Metal 桥（`gpu_bridge.rs`，vsock 1043） |

---

## §3 文档漂移与代码不一致（代码审读 + 抽核；写作「宣称作交付前须核实」的依据）

| # | 文档/README 宣称 | 代码实况（证据） | 影响 |
|---|---|---|---|
| 1 | `README.zh-CN.md:19,108` 写 **38 种语言** | `README.md:19,110` 写 42；`ui/lang.rs:24` `FILES` 41 个 JSON + 英文源 = **42** | 中文 README 过时 |
| 2 | `docs/development.md:105` VM 用 **Virtualization.framework** | v0.3.4 起 `resolve_vmm_backend`（`kiri-vmm/src/lib.rs:52-57`）auto 默认 **HVF**（未开嵌套时），提交 `140d5bc`「Graduate HVF to default macOS backend」 | 架构文档滞后 |
| 3 | README「Apple 芯片上可通过 Rosetta 运行 amd64 镜像」 | HVF 下 Rosetta 不可用：`hvf/mod.rs:382-383` 仅打印 note「Apple Rosetta directory share is unavailable under HVF」，`apple.rs:855` 同；只有 VZ 共享 Rosetta（默认后端 HVF 下 amd64 行为**未运行验证**） | 可能的功能缺口/口径冲突 |
| 4 | 「VM 空闲 60 s 后自动休眠，唤醒约 150 ms」 | `sleep_if_idle`（`engine.rs:4989+`）做 `shutdown`+retire，即关机；"唤醒"是冷启动（VZ 实测 112 ms，`bench/results.json`） | 不是快照/休眠恢复 |
| 5 | `docs/development.md:133`/`CONTRIBUTING.md:78`：Forge 是「pinned tag 的库，`buildports.rs` 为其插口」 | 实为外部 `kiri-forge` 二进制：`cli_pins.rs:118-127`（版本 0.1.5+四平台 SHA）、`forge_rpc.rs:22-39`（帧 JSON + SCM_RIGHTS），`Cargo.lock` 无该包（主会话实测 0 命中） | 构建依赖描述失真 |
| 6 | `docs/features.md`「Forge off by default」 | 子审查：`builder.rs:194-201`、`kiribuild.rs:4` 默认开启（未主会话复核） | 默认行为描述反了 |
| 7 | `docs/features.md` BuildKit 空闲「stopped」 | 子审查：`builder.rs:865-916` 实际是 **paused** | 资源语义不同 |
| 8 | `ROADMAP.md`「Now: 0.3.0…0.2.2 is out」 | 实际 `v0.3.4`（12-22）已发布 | 路线图过期约 10 个版本 |
| 9 | `README` 基准 2.55 ms / 112 ms 等 | `bench/results.json` `updated: 2026-10-24`（VZ 时代，HVF 成为默认后无独立基准） | 基准与当前默认后端错位 |
| 10 | 文档「e2e ~350 checks」 | `tests/e2e.sh` 3,993 行、**911 个 `t` 调用**（静态计数） | 规模口径不一致 |
| 11 | `docs/development.md` 布局表 | 缺 `kiri-win`、`kiri-api-proto`、`kiri-share-proto`、`kiri-zstd` | 文档不全 |

> 这些不改变「项目含金量高」的判断，但说明它迭代极快、文档与 7 周内 3 次大改（VZ→HVF、Forge 库→独立 worker、KV 换 redb）不同步；引用其文档结论前必须回读代码。

---

## §4 工程质量、安全与测试（子审查 + 主会话实测计数）

| 维度 | 实况 |
|---|---|
| **Rust 测试** | `#[test]` **3,216**（`kiri` 2,079、`kiri-init` 494、`kiri-image` 283、`kiri-win` 214、`kiri-vmm` 86、`kiri-proto` 43、`kiri-share-proto` 14、`kiri-zstd` 3；`kiri-api-proto` 0），多为 `#[cfg(test)]` 内联在各巨型源文件里（如 `engine.rs`/`container.rs`/`hvf/*`） |
| **UI 测试** | `tests/ui` 194 个 JS（17,290 行），`scripts/ui-test.py` 用 headless Chrome 打开真实 `index.html`+fixture，支持 `// parity: macos windows linux`、`// lang:`、`// window:`、页面指令；**CSP 违规即失败**；`ui-tests.yml` 每 PR 跑 + `scripts/i18n-check.py` 键集/占位符/HTML 白名单/双引号校验 |
| **e2e/回归** | `tests/e2e.sh` 3,993 行、911 `t` 断言（走真实 `docker` CLI；`SOAK=N` 500 轮查 cgroup/veth/fd/内存泄漏；`K8S=1` 独立段；`KIRI_TEST_ONLY`/`KIRI_TEST_STRICT`）；`tests/regressions.tsv` 1,135 行（子审查：634 Rust、44 UI 具名检查）由 `check-regressions.py` 校验；`apparmor-probes.sh` 同机对照 Docker；`linux-host.sh` 259 项；`docs/fix-registry.md` 415 条（含 `Caused`/`Caused by` 双向链，62 条 `Caused by`）**但 `rg fix-registry` 全仓 0 引用 → 纯文档约定，无 CI 强制** |
| **CI** | `tests.yml`：`scope`（按 `#[cfg]`/模块树裁剪 job，脚本取自 main 防 PR 自改）→ `unit`、`windows-build`、`mac-build`（macos-15 只单测+探测，不跑 VM）、`scripts`、`page-scan`（页面新增地址/网络/隐藏代码需维护者 `page-read` 标签）、`e2e-linux`、`linux-host`、`kernel-build`（`--fuzz=0`）；**e2e/linux-host 普通 PR 默认不跑，需 `run-tests` 标签（fork 无 secret）**；`perf.yml` 每 PR 与 main 对照 docker run/API/RSS/syscall；`codeql.yml` 周扫 4 语言 `security-extended`；`benchmark.yml` 仅 release/dispatch；`deny.toml` 仅 license allowlist（无 advisory/dependabot 任务）；`release-windows.yml`→SignPath 两阶段（collect 取回签名，token 只在私有仓） |
| **安全加固（12-24 同日 3 提交）** | `5c4904d`：`daemon/access.rs` 统一 Gate 管 `docker.sock`+`cri.sock`（每 5 s 复核组成员、踢出被移出者 `:1700,:1708`），`caller.rs:63` 用 `/proc/<pid>/cgroup` 识别容器调用者防伪装宿主；插件 secret 代次隔离（`plugins/mod.rs:97-126,1833`，重装变发布者/sites 即清密钥，`safe_upgrade:564` 要求同签名且不新增 share/scan 能力）。`a88db32`：cgroup 委派不误判共享 scope（`kiri-init/src/linux/mod.rs:1057`）、`enable_icc=false` 桥丢 L3 hairpin（`netlink.rs:1532`）、`--internal` 容器封禁宿主已发布端口（`netlink.rs:1716`）。`894a93b`：构建 URL 取数地址策略+逐跳重定向校验（`buildfetch.rs:561,729`）、`domains.rs:611` 同源/Sec-Fetch-Site 校验、WSL hostrelay `OPEN_HOST=11` + 每连接 2 s 重判（`hostrelay.rs:52,719`）。`22d09eb` HVF 线程 QoS、`140d5bc` HVF 默认+vsock/NAT 加固、`38281fb`/`c0b4bf8` VirtioFS/Blk/vsock 队列有界 |
| **隔离基线** | Docker 默认 14 caps；自研 seccomp deny-list BPF（`seccomp=unconfined` 时仍保留宿主边界 `io_uring`/`AF_VSOCK` 拒绝并告警，e2e:3360）；支持 userns、`no_new_privs`、只读 rootfs；AppArmor `kiri-default`（无 `apparmor_parser` 则告警后 unconfined）、SELinux `container_t`+MCS（缺策略则 unconfined）→ **LSM 不可用时降级而非拒绝**；HVF/VirtioFS/自研 NAT 解析不可信 guest 是新攻击面 |
| **插件模型** | `api/plugins.md`（21 KB）+ 代码：清单 `kiri-plugin.toml`（api=1，未知键报错）；双运行时——Wasmtime 36 进程内（无 fs/socket、内存+epoch 超时，`plugins/wasm.rs:66-81`）或容器（只读根、无网络、drop caps）；JSON job/call（超时 10s/2s/60s）；**插件零 HTML 进 WebView**，宿主用 Kiri 样式渲染声明位置（`plugins.js`）；权限按清单授予；SDK Go/Python/Rust/TS 均为 alpha 薄封装（各 1 测试，无样例插件） |
| **法律/供应链** | Apache-2.0 标准文本；`CLA.md` 向 Canestack Labs 授版权+专利；`NOTICE` 518 KB（98 处 "Used by"，含 guest GPL 内核源码 offer，由 `scripts/ci/notices.sh` 生成）；`kiri-forge` 二进制按版本+SHA pin，测试数据在私有外部仓（`tests/test-data.pin`，缺失时**静默 SKIP**）；Mac/Linux 正式发布构建在私有仓（`RELEASES.md`），公仓不可完整复现 |

---

## §5 与 yy 对照 + 可借 / 不借

| 维度 | Kiri | yy（`572d83f`；facts：516 文件/99,192 行、50 工具） |
|---|---|---|
| 定位 | 容器运行时/VM 管理（Docker Desktop 替代） | 本地 AI coding agent 桌面应用 |
| 语言/UI | Rust + 系统 WebView 壳（WKWebView/WebKitGTK/WebView2）+ 单文件 `index.html`(1.24 MB/15.5k 行) | Go + MyGo + WebView2(Vite/TS) + goja |
| 平台 | macOS 12.3+（VZ/HVF）、Windows 10/11（WSL2）、Linux（原生内核） | Windows 桌面 + Android 遥控 |
| 隔离/沙箱 | 自研容器隔离（namespaces/caps/seccomp/overlayfs/自研 VMM） | 审批/红线/OS 沙箱（`internal/ossandbox`）/审计 |
| 扩展 | 自研 Wasm/容器双运行时插件 + 4 语言 SDK（alpha） | skills + MCP 客户端 + 单文件 skill_install |
| 许可/体量 | Apache-2.0；Rust 403,918 行 + 3,216 测试 | 私有单仓（Go 99k 行 + 84k 测试行、1,737 Test） |

**可借清单**

| 编号 | 可借 | 依据 | yy 落点建议 |
|---|---|---|---|
| **P0-1** | **回归因果登记 + 具名回归检查**：每个修复登记 `Fixes/Caused/Caused by/Check`，`Caused` 与 `Caused by` 双向链，`Check` 指向 `tests/regressions.tsv` 的具名检查；Kiri 自己未做 CI 强制（`rg` 0 引用）→ yy 版必须强制 | `docs/fix-registry.md`（415 条/2,554 行）、`tests/regressions.tsv`（1,135 行）、`scripts/ci/check-regressions.py` | 在 yy 的 `docs/` 与 `internal/archtest` 加「修复↔fence 映射」登记：修复类提交必须列出守卫检查名（yy 已有 archtest fence / golden，可建立双向索引） |
| **P0-2** | **真实二进制 e2e + 泄漏 soak + strict/跳过统计**：911 条断言走真实 `docker` CLI（非 mock），`SOAK=N` 500 轮查 fd/cgroup/veth/内存泄漏，`KIRI_TEST_STRICT`/跳过原因计数，`KIRI_TEST_ONLY` 精准子集 | `tests/e2e.sh`（3,993 行/911 `t`）、`docs/features.md`/`docs/development.md:59` | yy 已有 CLI/桌面测试；可借「每个 smoke 运行带 SOAK 轮次 + 严格模式禁止静默跳过 + 仅跑子集」的模板，补一个 `YY_E2E_ONLY`/`YY_E2E_SOAK` 式入口 |
| **P0-3** | **插件权限清单 + secret 代次隔离 + 宿主渲染**：清单声明能力/位置/权限，Wasm/容器双沙箱，secret 绑定 `secret_gen` 重装即清，插件不产 HTML | `api/plugins.md`、`plugins/mod.rs:97-126,1833`、`plugins/wasm.rs:66-81`、`plugins/runtime.rs:126` | yy skill/MCP 管理可借「清单化权限 + 每次重装/升级轮换密钥 + 不允许扩展直接把 HTML/脚本注入 yy UI」 |
| **P0-4** | **CI 防自改 + 标签门禁 + 两阶段签名**：PR 的 CI 脚本取自 main 副本（`python3 -I`）、按改动裁剪 job、重任务需 `run-tests` 标签且 fork 无 secret、page-scan 审新地址/外联、签名与上传 token 拆两 workflow | `.github/workflows/tests.yml:38-70`、`release-windows.yml`/`release-windows-collect.yml` | yy CI 可借「main 副本执行脚本」「标签触发重任务」「签名与发布凭据分离」；对 yy 的远程/更新签名同理 |
| **P1-1** | **i18n 门禁 + headless 真实页面测试**：英文原文即 key、41 语言包按需懒加载（避开 WebView 体积上限）、`i18n-check.py` 校验键集/占位符/HTML 白名单/双引号；UI 194 场景带 `parity/lang/window` 指令、CSP 违规即失败 | `ui/lang.rs:24`、`scripts/i18n-check.py`、`scripts/ui-test.py`、`tests/ui` | yy 现为中英内联 `tr()`；可借「键集漂移校验 + 页面级 smoke 拦截 CSP/外联违规 + 懒加载」（若将来多语言） |
| **P1-2** | **性能门禁（每 PR 对比 main）**：`perf.yml` 在 PR 与 main 上跑同一组 docker run/API/RSS/syscall 指标对照；`bench/results.json` 区分 `measured` 与 `target` | `.github/workflows/perf.yml`、`bench/results.json` | yy 也可设「每 PR 与 main 的启动/内存/工具往返」对照，并把「实测/目标」分开标（与用户偏好一致） |
| **P1-3** | **更新安全对照**：每 OS/arch 独立 feed（version/url/sha256/signature/notes）、版本单调/禁跨架构、macOS `codesign -R=` 身份钉死+notarization 复验；Windows 更新签名在 `kiri-win` 为编译期可选（若无公钥则只剩 HTTPS+sha256） | `update.rs:37-52,948-986`、`kiri-win/src/update.rs:4-26` | 对照 yy 更新链路：至少确认「降级/换源/签名缺失」三态处理；把 Kiri 的「签名可选」当反例 |
| **P2-1** | **Kiri 作 yy 的外部沙箱/容器后端评估**：Kiri 提供 CLI 可调用的 Docker 兼容 socket；但 Windows 侧依赖 WSL2 + WSL 内 Linux 引擎，且 0.3.4 仍是 0.x | `kiri-win/src/main.rs:1-8`、`docs/development.md:41-48` | 仅立项评估：yy 在 Windows 已有 `ossandbox`；若需要「真 Linux 容器」隔离，优先检测用户已有 Docker/WSL2 再考虑 Kiri，不内置、不捆绑 |
| **P2-2** | **回归/修复记录的文档写法**：每条含 issue 号、症状因果、守卫检查名、版本；本仓 415 条形成可追溯链 | `docs/fix-registry.md` §Adding an entry | 借格式到 yy 的 fix/audit 记录；不必搬 240 KB 体量 |

**不借**：自研 VMM/HVF/用户态 TCP-IP NAT/内核补丁（22 个）——yy 不做虚拟化；无 runc 的 clone3 容器运行时；15k–20k 行级单文件（`engine.rs`/`api.rs`/`index.html`/`compose.rs`）；Windows 必须装 WSL2 的部署前提；外部私有测试数据 + 静默 SKIP；单人 82% 提交 + 私有发布仓的治理结构；`docs/fix-registry` 这种不落 CI 的纯文档约定（要借就强制）。

---

## §6 本机 Windows 实测

| 探针 | 结果 |
|---|---|
| 环境 | Windows 10 x64；`rustc 1.98.1` / `cargo 1.98.1`（仓库无 `rust-toolchain`，edition 2024）；`CARGO_TARGET_DIR` 指到临时目录；`D:\github\kiri` 无 `target/`，工作树保持干净 |
| `cargo test -p kiri-proto -p kiri-zstd --locked` | **exit 0，16.1 s**：`kiri-proto` 42 passed / 0 failed（2.07 s）；`kiri-zstd` 3 passed / 0 failed（0.02 s） |
| `cargo test -p kiri-image --locked --lib` | **exit 0，总 89 s**：`running 258 tests` → **257 passed, 1 ignored, 0 failed**（88.42 s；其中 `archive::tests::loads_and_removals_of_images_sharing_a_layer_do_not_race` 超过 60 s） |
| 未做 | 未构建 `kiri`/`kiri-init`/`kiri-vmm`/`kiri-win`（需完整工具链与平台条件）；未运行 daemon/VM/UI/e2e；未确认本机 WSL 状态（Windows 版 Kiri 需 WSL2）；未跑 `kiri bench`；临时编译目录（约 1.4 GB）已删 |

---

## §7 未验证项

1. **未构建完整 workspace、未运行 daemon/VM/UI/e2e**；Windows 上 `kiri-win` + WSL2 链路、macOS 上 VZ/HVF 的 VM 启动与 Rosetta、Linux 原生 cgroup/AppArmor/SELinux 均未实跑。
2. **性能宣称未复测**：2.55 ms API p50、112 ms VM 冷启动、~15 MB 空闲内存、31 µs vsock RTT、Linux 188 ms 等均引自 README/`bench/results.json`（`updated 2026-10-24`，VZ 时代）；HVF 成为默认后无独立基准。
3. **文档漂移项**（§3 表）：主会话抽核了 #1（38 vs 42、`lang.rs:24`）、#2（`kiri-vmm/src/lib.rs:52-57`）、#3（`hvf/mod.rs:382-383`）、#4（`engine.rs:4989+`）、#5（`cli_pins.rs:118-127`、`Cargo.lock` 0 命中）、#8（`ROADMAP.md`）、#9（`bench/results.json`）、#10（`tests/e2e.sh` 911 个 `t`）、#11；**#6（Forge 默认开启）与 #7（BuildKit paused）仅来自子审查行号，未逐行复核**。
4. 子审查给出的若干细节未独立复核：e2e 的「38 section/54 code」计数、`fix-registry` 62 条 `Caused by`、`regressions.tsv` 634 Rust/44 UI 分类、cred 的 `~/.kiri/tls` name constraints、`usernet.rs` 1024 流等。
5. 未验证 `kiri-forge` 二进制下载地址/校验、私有 test-data 仓的可用性（缺失时测试静默 SKIP）；未验证 Critest v1.37、DRA、Metal 桥、USB/share/GPU beta 的运行行为。
6. GitHub 19,015★/952 fork/106 issue/63 contributors 为 GitHub API 单点快照，未核增长曲线与 star 质量。
7. 未验证 `kiri` 在 Windows 上是否可仅靠 `cargo test -p kiri-win` 通过（含 GUI/托盘/WSL 探测，本机未跑）。

---

## §8 下一步（回数字即可）

1. 出「yy 回归因果登记 + 具名 fence」方案（对照 Kiri `fix-registry.md` + `regressions.tsv`，设计成 `internal/archtest` 强制版）。
2. 出「yy e2e 模板 + 泄漏 soak + strict/跳过统计」设计（对照 `tests/e2e.sh` 的 `t/code` 断言、`SOAK`、`KIRI_TEST_ONLY`）。
3. 出「yy 插件/技能权限清单 + secret 代次 + 宿主渲染」设计（对照 `api/plugins.md`、`plugins/wasm.rs`）。
4. 评估「yy 工具沙箱接外部容器运行时（Kiri/Docker/WSL2）」的收益与成本，先给决策表不改码。
5. 出一份「Kiri 文档漂移清单」（§3 的 11 项，标注已复核/待复核），可用于给上游提 PR/issue 或仅内部留档。
