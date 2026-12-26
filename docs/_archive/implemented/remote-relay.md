# yy 盲中继 `yy-relay/1`（最小版）

日期：2026-12-21 ｜ 状态：implemented（最小版已落地；中继经 Cloudflare Tunnel 公网验证主机注册与鉴权，手机 4G/5G 端到端待实测）｜ 相关：`remote-control-plan.md`、`security.md`、`2026-12-20-dsh-go-mobile-gap.md`

目标：**外网手机 → 家里 PC**。桌面主动连中继，手机只知道中继地址与桌面的主机密钥（key hash），中继把两端的二进制帧原样转发；yy 自己的 TLS 1.3 会话、证书指纹钉扎、设备 token 全部跑在隧道里，**中继看不到明文，也不存任何数据**。

---

## 1. 边界

做：

- 主机注册（Ed25519 挑战-响应，`keyHash` 索引）、可选共享令牌 `RELAY_TOKEN`；
- 手机拨号 → 中继下发一次性 ticket（默认 TTL 20 s）→ 主机 attach → 双向透明转发二进制帧；
- 心跳（默认 25 s，连续两次缺失断开）、同 keyHash 新连接替旧（`replaced` / 4003）、每主机与全局流配额（`busy` / 4029）；
- 桌面设置卡片、手机配对页、独立中继程序 `cmd/yyrelay`。

不做（最小版明确拒绝）：WebRTC / ICE / STUN / TURN（不做 P2P 打洞，只走中继）；Noise（端到端加密沿用 yy 现有 TLS）；房间、广播、多设备同时观看；持久化与账号体系；中继侧计费或限速。

---

## 2. 组件

| 位置 | 职责 |
|---|---|
| `internal/relayproto` | `yy-relay/1` 协议：消息类型、错误码与 WebSocket 关闭码、keyHash、Ed25519 证明签名、nonce / ticket / streamId 生成、URL 归一化 |
| `internal/relay` | 中继服务端：`/healthz`、`/v1/host`、`/v1/dial`、`/v1/attach`；主机注册、ticket、转发、心跳、替旧、配额；状态只在内存 |
| `cmd/yyrelay` | 独立中继程序（flag / 环境变量、可选 TLS、优雅退出） |
| `internal/relaytunnel` | WebSocket ↔ `net.Conn`：手机 `Phone`（dial）与主机 `Attach`（attach），错误码映射为 `*RelayError` |
| `internal/relayclient` | 桌面主机代理：`~/.yy/relay.json` 身份（seal 签名）、控制连接（register / prove / 心跳 / incoming）、按 ticket attach 并转发到本机隧道监听器、退避重连、`replaced` 不重连 |
| `internal/remote` | 中继开启时：`ForceTLS` 让环回监听也走 TLS（中继保持盲）；配对 URL 与 `/pair` 响应带 `relay` / `host`；额外开一个仅环回可连的隧道监听器，进来的请求 `RemoteAddr` 置为 `relay-tunnel`（永不继承环回信任） |
| `internal/remoteclient` | 手机客户端：配置了中继时先直连探测（800 ms），失败回退中继；TLS 与指纹钉扎在隧道内端到端；`Pair` 采纳桌面广告的中继 |
| `internal/app` | 设置 › 安全 › 信任与记录 ›「远程接管」卡片：中继地址 / 中继令牌输入、中继状态行（state · 中继地址 · 主机密钥 · 活跃连接数）；令牌只存 `auth.json`（DPAPI 密封），`config.json` 不写 |
| `mobile` | 配对页可选填中继地址、主机密钥、中继令牌；配对响应带回的中继信息写入 `remote.json`，下次启动自动走中继重连 |

数据流（外网手机）：

```
手机 remoteclient ──TLS(桌面证书钉扎)──┐
                                        │ 隧道内
中继 yyrelay  ◄── WS /v1/dial ──── 手机 relaytunnel.Phone
              ◄── WS /v1/attach ── 桌面 relayclient.Host ── 127.0.0.1:随机端口 ── remote.Server（TLS）
              ◄── WS /v1/host ──── 桌面 relayclient.Host（控制连接：注册/心跳/incoming ticket）
```

---

## 3. 协议 `yy-relay/1`

- 控制帧：WebSocket **文本帧**，JSON `{"v":1,"type":"…",…}`。
- 数据帧：WebSocket **二进制帧**，中继逐帧原样转发（不解析、不重组）；单帧上限 1 MiB。
- 流开始后文本帧被忽略（只有 `ready` 之前的控制帧有意义）。
- 端点：`/healthz`（GET，返回 `{"ok":true,"protocol":"yy-relay/1"}`）、`/v1/host?id=<keyHash>`、`/v1/dial?id=<keyHash>`、`/v1/attach?id=<keyHash>`。

### 3.1 主机身份与注册

- `keyHash = base64url_nopad(SHA256(Ed25519 公钥 32 字节))`，43 个字符 `^[A-Za-z0-9_-]{43}$`。
- 主机身份保存在 `~/.yy/relay.json`（`0600`，seal 签名）；**校验失败时报错并保留原文件**（不静默换新身份，否则手机记住的主机密钥会失效）。
- 注册流程：
  1. 主机连 `/v1/host?id=<keyHash>`，发 `register{v, pubkey, token?}`；
  2. 中继校验 `KeyHash(pubkey) == id`、令牌（若有，常量时间比较），回 `challenge{nonce}`（32 字节随机）；
  3. 主机回 `prove{sig}`，签名内容为 `"yy-relay/1:register:" + nonce`；
  4. 中继验签通过后回 `registered{v, heartbeatMs}`。

### 3.2 拨号、ticket 与转发

1. 手机连 `/v1/dial?id=<keyHash>`，发 `dial{token?}`；主机不在线 → `error{code:"host-offline"}` + 关闭 4004；配额满 → `error{code:"busy"}` + 4029。
2. 中继生成 `streamId`（16 字节随机）与一次性 `ticket`（32 字节随机），启动 TTL 定时器，向主机的控制连接发 `incoming{streamId, ticket}`。
3. 主机收到 `incoming` 后连 `/v1/attach?id=<keyHash>`，发 `attach{streamId, ticket}`；中继常量时间比较并**一次性消费** ticket（重放/错票 → `invalid-ticket` + 4001；TTL 过期后流已结束，同样拒绝）。
4. 认领成功后中继分别向手机与主机数据连接发 `ready{streamId}`，之后双方开始二进制转发。
5. TTL 内主机没 attach → 手机收到 `error{code:"timeout"}`（"host did not answer"）+ 4008；`ready` 之前手机发二进制帧视为违规，流立即结束。
6. 任一端断开或违规，中继关闭该流的两端并从内存删除；主机控制连接断开时，等待中的拨号回 `timeout`，已配对流随之结束。

### 3.3 心跳与替旧

- `registered.heartbeatMs`（默认 25 s）。中继每个周期向主机控制连接发 `ping{t}`，主机回 `pong{t}`；主机也可发 `ping{t}`，中继回 `pong{t}`。
- 连续 **2 个周期**内中继没收到主机任何帧 → 发 `error{code:"heartbeat-timeout"}` 并以 4008 关闭。
- 同一 `keyHash` 有新连接注册成功时：映射切到新连接，旧连接先收到 `error{code:"replaced"}`，随后被以 4003 关闭；桌面主机代理收到 `replaced`（或 4003）后进入 `replaced` 状态并**停止重连**（避免两台桌面互相顶掉）。

### 3.4 错误码与关闭码

| code | 关闭码 | 含义 |
|---|---|---|
| `bad-request` / `invalid-ticket` | 4000 / 4001 | 请求非法 / ticket 错、过期或已用 |
| `unauthorized` / `auth-failed` | 4001 | 令牌缺失或不匹配 / 主机证明失败 |
| `replaced` | 4003 | 同 keyHash 被更新的连接取代 |
| `host-offline` | 4004 | 主机不在线 |
| `timeout` / `heartbeat-timeout` | 4008 | 主机未在 TTL 内 attach / 心跳超时 |
| `busy` | 4029 | 流配额已满 |

超时与上限：握手 10 s、控制帧写 5 s、转发写 30 s、单帧 1 MiB、每主机默认 64 条流、全局默认 1024 条流。

---

## 4. 安全模型

**中继看不到明文。** 桌面开启中继后 `remote.Options.ForceTLS = true`：即使监听 `127.0.0.1` 也用自签证书起 TLS 1.3；中继转发的是 TLS 密文字节。手机端仍在 TLS 层做桌面证书指纹钉扎（配对时显示指纹，与桌面卡片比对），设备 token 与 MCP 请求都在 TLS 内。

**隧道监听器不继承环回信任。** `remote.Server` 为中继额外开一个 `127.0.0.1:0` 的监听器，其 handler 把请求的 `RemoteAddr` 改成 `relay-tunnel` 再交给主 mux；`remoteIsLoopback` 因此为 false，隧道来的 `GET /devices`、`DELETE /devices/<id>` 仍是 403，配对与设备鉴权规则与直连完全一致。

**主机身份不可冒充。** 中继只认 `keyHash`，而注册必须证明持有对应 Ed25519 私钥（挑战-响应）；私钥文件受 seal 签名保护，篡改即拒绝启动。

**共享令牌。** 中继设置 `RELAY_TOKEN` 后，主机与手机都必须带同一令牌（常量时间比较）。桌面把令牌密封保存在 `auth.json`（与 API key 同样的 DPAPI 保护，`config.json` 中不出现，保存时主动剥离并迁移旧字段）；令牌**不会**进入配对 URL、`/pair` 响应或审计日志。

**一次性 ticket 与配额。** ticket 32 字节随机、TTL 20 s、常量时间比较、用后即废；每主机与全局流配额防止内存被耗尽。

**中继的信任边界（半可信即可）：**

- 中继能看到：`keyHash`、streamId、ticket、来源 IP、连接时间与流量大小/时序、密文；
- 中继不能看到：聊天内容、工具调用、审批、设备 token（都在端到端 TLS 内）；
- 中继不能冒充主机（拿不到私钥过不了 `prove`）、不能伪造设备（拿不到设备 token，且 TLS 指纹钉扎在手机侧）；
- 中继仍可拒绝服务、丢包、限速——可用性信任在中继上，机密性与完整性不依赖它。

**部署注意。** 中继自身也应在 TLS 下（反代终止或 `-tls-cert/-tls-key`）：虽然聊天内容始终是端到端密文，但明文 HTTP 首跳会让 `RELAY_TOKEN` 与 ticket 暴露给路径上的攻击者。程序在非环回监听且未开 TLS 时会打印警告。

**审计。** 中继与主机代理的 `Audit` 回调只记录事件类型与截短 keyHash（前 8 字符），不含 ticket、令牌、正文；中继不落盘。

---

## 5. 使用

外网访问有三条路，按条件选一条：

| 方案 | 需要 | 说明 |
|---|---|---|
| A. 自建 yyrelay（VPS + 域名 + 反代） | 公网 VPS、域名、TLS 证书（Caddy/nginx 或 `-tls-cert`） | 自己的中继，长期稳定；手机与桌面都填中继地址与令牌 |
| B. Cloudflare Tunnel + 本机 yyrelay | 托管在 Cloudflare 的域名 + `cloudflared` | 没有公网 IP、不想开端口，月费 0；Cloudflare 只做外层 TLS，隧道内仍是桌面自签 TLS 1.3 + 指纹钉扎 |
| C. Tailscale 直连 | 电脑与手机装 Tailscale 并登录同一 tailnet | **不经过中继**，手机直接拨电脑的 Tailscale 地址；不需要域名、证书、端口映射、`RELAY_TOKEN` |

### 5.1 中继程序 yyrelay

```bash
# 反代后面（方案 A 的 Caddy/nginx，或方案 B 的 cloudflared）
RELAY_TOKEN=<随机长串> yyrelay -listen 127.0.0.1:8787

# 直接由 yyrelay 提供 TLS（方案 A，需域名证书）
RELAY_TOKEN=<随机长串> yyrelay -listen 0.0.0.0:8787 -tls-cert cert.pem -tls-key key.pem
```

可用 flag：`-listen`（默认 `127.0.0.1:8787`）、`-token`（默认 `$RELAY_TOKEN`）、`-tls-cert` / `-tls-key`、`-heartbeat`（默认 25 s）、`-ticket-ttl`（默认 20 s）、`-max-streams-per-host`（默认 64）、`-max-streams`（默认 1024）、`-quiet`。`GET /healthz` 返回 `{"ok":true,"protocol":"yy-relay/1"}` 可用于探活。令牌用 `openssl rand -hex 24` 生成，只放启动脚本/服务环境变量，不要提交进仓库或贴进截图。

### 5.2 桌面（中继方案 A / B）

设置 › 安全 › 信任与记录 ›「远程接管」：

1. 打开「启用远程接管」；
2. 监听地址保持 `127.0.0.1:8765`（桌面主动出站连中继，不需要端口映射或入站防火墙）；
3. 填「中继地址」（如 `https://relay.example.com`，不带路径）与「中继令牌」（中继没有令牌则留空）；
4. 保存。卡片出现 `Relay: online — <中继地址> · host key <keyHash>` 状态行，记下这串 43 位主机密钥；配对 URL 追加 `&relay=<中继地址>&host=<keyHash>`。

中继地址与令牌都留空时行为与以前完全一致（仅局域网直连）。令牌只存 `auth.json`（DPAPI 密封），`config.json` 不写。

### 5.3 手机（中继方案 A / B）

配对页填「桌面地址」（任意合法地址即可，外网时直连探测 800 ms 失败后自动回退中继；也可填 `https://127.0.0.1:8765`）、「配对码」，以及桌面卡片上的「中继地址」「主机密钥」；中继要求令牌时再填「中继令牌」。配对成功后中继信息写入 `remote.json`，以后启动自动走中继。核对手机显示的证书指纹与桌面卡片一致。

### 5.4 方案 B：Cloudflare Tunnel（零公网 IP）

1. 编译并启动 `yyrelay`（见 5.1，监听 `127.0.0.1:8787`，带 `RELAY_TOKEN`）。
2. 在 `cloudflared` 的 ingress 配置里加一条主机名（默认配置 `%USERPROFILE%\.cloudflared\config.yml`；若另用 `--config` 的自定义文件，两份都改并先备份）：

   ```yaml
   ingress:
     - hostname: yy.example.com
       service: http://127.0.0.1:8787
     # 原有的其它 hostname 与末尾兜底规则保持不变
   ```

3. 为子域名建 DNS 路由（CNAME 指向隧道）：`cloudflared tunnel route dns <隧道名> yy.example.com`。
4. 启动隧道：`cloudflared tunnel run <隧道名>`（自定义配置加 `--config <路径>`）。
5. 验证：`curl -i https://yy.example.com/v1/host?id=bad` 应返回 `400 bad key hash`；`curl https://yy.example.com/healthz` 应返回 `{"ok":true,"protocol":"yy-relay/1"}`。
6. 桌面与手机按 5.2 / 5.3 填中继地址 `https://yy.example.com` 与同一个 `RELAY_TOKEN`。

注意：

- **反代目标是 yyrelay（8787），不要直接反代桌面 8765**。直接反代 8765 时手机在 TLS 层钉扎的是 Cloudflare 边缘证书（轮换即断，且与桌面卡片指纹不一致）；反代 yyrelay 时外层 TLS 由 Cloudflare 提供，隧道内仍是桌面自签 TLS 1.3 + 端到端指纹钉扎，中继只转发密文。
- 云朵保持代理（橙色）；Cloudflare 默认支持 WebSocket 升级。
- Cloudflare 约 100 s 无数据会断开空闲 WebSocket：主机控制连接有 25 s 心跳不受影响；数据流空闲后手机首次操作若报错，重试一次即可。
- 本机若设了 `HTTP_PROXY` / `HTTPS_PROXY`，命令行测试加 `--noproxy '*'`；yy 进程若走系统代理，把中继域名加入直连。
- 新建子域名刚建 CNAME 时，本机 DNS 解析器可能缓存 NXDOMAIN（SOA 负缓存），可用 DoH（`https://dns.alidns.com/resolve?name=yy.example.com&type=A`）确认权威解析；等缓存过期或重启解析器即可。
- 临时验证可用 `cloudflared tunnel --url http://127.0.0.1:8787` 拿 `https://xxx.trycloudflare.com`（证书有效但每次重启 URL 都变，需重填桌面与手机的中继地址）。

### 5.5 方案 C：Tailscale 直连（不经中继）

前提：电脑与手机都装 Tailscale 并登录同一账号，手机状态栏 VPN 钥匙图标保持开启。两端在同一 tailnet 里可直接互拨，**不需要** `yyrelay`、域名、证书、`RELAY_TOKEN`，`~/.yy/relay.json` 也不会生成。

1. 查电脑的 Tailscale IP：`tailscale ip -4`（形如 `100.x.y.z`）。
2. 桌面：设置 › 安全 › 信任与记录 ›「远程接管」→ 启用；**监听地址**填 `<电脑 Tailscale IP>:8765`（只绑 Tailscale 网卡，不要填 `0.0.0.0`）；中继地址与中继令牌留空；保存。非环回监听自动启用自签 TLS 1.3，卡片显示配对码、地址与证书指纹。
3. 放行防火墙：卡片上的「放行 Windows 防火墙」只加 `profile=private remoteip=localsubnet`，对 Tailscale 虚拟网卡（`100.64.0.0/10`）通常不匹配，需以管理员身份手动加一条只允许 tailnet 网段的入站规则：

   ```powershell
   netsh advfirewall firewall add rule name="yy remote tailscale" dir=in action=allow protocol=TCP localport=8765 remoteip=100.64.0.0/10 profile=any
   # 或
   New-NetFirewallRule -DisplayName "yy remote tailscale" -Direction Inbound -Protocol TCP -LocalPort 8765 -RemoteAddress 100.64.0.0/10 -Action Allow
   ```

4. 手机：配对页「桌面地址」填 `100.x.y.z:8765`（填 IP，不要用 MagicDNS 短名，Android 上 Go 的域名解析不一定吃 Tailscale DNS）、「配对码」填卡片的 6 位数字；中继三项留空；配对并连接，核对证书指纹与桌面卡片一致。
5. 验证外网：手机关 Wi-Fi 只留 4G/5G（Tailscale 开启），重连或发消息应正常；电脑上 `tailscale ping <手机 IP>` 显示 `via <ip>:port` 为打洞直连，`via DERP(...)` 为走 Tailscale 中继（仍是 WireGuard 端到端加密，延迟略高），两种都能用。

注意：

- **不要用 `tailscale serve` 反代 8765**：它会用自己的证书终止 TLS，手机钉扎的指纹变成 Tailscale 证书（90 天轮换），连接会失效；直连 `100.x:8765` 才是桌面自己的证书。
- 电脑睡眠即断线：长期远程请在 Windows 电源计划关闭睡眠，或开卡片里的「远程期间阻止休眠」（仅在有连接时生效）。
- 重装 Tailscale 才换 IP，届时手机改桌面地址重新配对；电脑重启不影响。
- 安全层次：WireGuard 外层 + 桌面自签 TLS 1.3 内层 + 手机证书指纹钉扎 + 设备令牌，且监听只绑 Tailscale IP。

---

## 6. 验证

| 测试 | 覆盖 |
|---|---|
| `internal/relay/relay_test.go` | `/healthz`、注册校验（错 keyHash / 坏签名 / 错令牌）、`RELAY_TOKEN`、替旧 4003、心跳 ping/pong 与超时、主机 ping 得 pong |
| `internal/relay/stream_test.go` | 主机离线 4004、拨号 → attach 二进制转发（含 64 KiB 大帧与关闭联动）、ticket 重放/错票拒绝、TTL 超时 4008、配额 4029、主机掉线让等待拨号失败、ready 前二进制结束流 |
| `internal/relaytunnel/tunnel_test.go` | 拒绝场景返回带类型的错误（host-offline / unauthorized / 非法 key / 不可达） |
| `internal/relayclient/host_test.go` | 身份生成/持久化/篡改拒绝、选项校验、经中继转发到本地 HTTP 服务、replaced 后停止、中继不可达 offline、错令牌拒绝 |
| `internal/remote/relay_test.go` | 中继选项校验、配对 URL 与 `/pair` 广告中继、隧道监听器永不获环回信任、`ForceTLS` 在环回用自签证书 |
| `internal/remoteclient/relay_test.go` | 手机只知中继：Health（指纹钉扎 = 桌面证书）、Pair 采纳中继、Ask/Turn 全链路；中继选项必须成对 |
| `internal/app/remoterelay_test.go` | 设置卡片保存中继后主机上线、手机经中继 Health、卡片状态行、令牌密封进 `auth.json` 且不在 `config.json`、关闭远程后主机代理停止、非法中继地址启动失败 |
| `mobile/relay_test.go` | 手机配对页带中继字段完成配对（外网路径）、保存中继信息、下次启动预填并经中继重连 |

命令：

```bash
go test ./internal/relay/... ./internal/relaytunnel/... ./internal/relayclient/... ./internal/relayproto/... -count=1
go test ./internal/remote ./internal/remoteclient -count=1
go test ./internal/app -run 'TestRemote' -count=1
(cd mobile && go test ./... -count=1)
```

---

## 7. 未做与后续

- **公网实测进度**：中继已在 Cloudflare Tunnel 后跑通公网链路（`/v1/host` 400 校验、WebSocket 101 升级、错令牌 4001、正确令牌 challenge → prove → registered，yyrelay 日志 online/offline）；单元测试仍在回环（httptest 中继 + 真实 TLS 会话）。**手机 4G/5G 从外网经中继聊天、切网、中继重启、主机睡眠唤醒后的重连时序尚未实测**。
- 不做 P2P / STUN / TURN；不做中继间联邦或高可用；不做中继侧限速与配额持久化。
- 中继日志/指标只有事件行（stdout/stderr），没有 Prometheus 指标或管理接口。
- 手机端配对页目前是手填中继地址与主机密钥，尚未解析/扫码桌面配对 URL（`&relay=…&host=…` 已在 URL 里）。
