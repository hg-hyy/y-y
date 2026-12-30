# yy 朗读（mili-tts）与本地语音对话（STT + mili-tts）开发计划

- 日期：2026-12-30；`as_of a48db50`
- 范围：两步——① yy 内置「朗读」接入可配置 TTS 后端（mili-tts）；② 在现有语音输入（STT）基础上做「STT + mili-tts」本地语音对话模式。
- 性质：仅开发计划，**未改生产代码、未实现未运行**；唯一已在本机验证的前置事实是 mili-tts 的 Node 桥（见 §2 阶段 1.0）。
- 约束（来源：`docs/2026-12-19-product-discipline.md`、`docs/2026-12-19-security.md`、`AGENTS.md`）：
  - 不新增/改名模型可见工具或组，不改 `internal/prompt/yy.md` 与默认面；
  - 不新增第三方 Go 模块、不把 Node/PyTorch/mili-tts 权重打进 `yy.exe` 或安装包；
  - 不削弱审批、红线、OS 沙箱、STT 端点确认、审计与签名；语音对话不自动批准审批/提问；
  - 新能力默认关闭；默认朗读保持系统语音（System.Speech），默认语音输入保持只填输入框不自动发送；
  - 远程/手机端不在本次范围（`ToolScopes()` 与两端白名单不变）。

## 1. 方案总览

| 步骤 | 目标 | 核心做法 | 默认行为 |
|---|---|---|---|
| ① yy 朗读 | 回复上的「朗读」按钮可用 mili-tts 声音（苏晴/陆川/林溪），保留系统语音 | 新增 `tts` 配置（`engine: system \| command`）；`command` 引擎直接 `exec` 用户配置的本地合成命令（`mili-speak.mjs`，不经 shell），文本走 stdin、WAV 写 `{out}` 临时文件，平台层用 `winmm` `PlaySoundW` 播放，Stop 同时杀合成进程与播放 | `engine` 留空 = 现状 System.Speech，零行为变化 |
| ② 本地语音对话 | 语音输入 → 本地 STT → 自动发送 → 回复 → mili-tts 自动朗读（可选免提续听） | STT 沿用现有 OpenAI 兼容通道，只配本机 `http://127.0.0.1:<port>/v1` 端点（loopback http 已允许）；新增 `voice.conversation`（自动发送 + 自动朗读）与 `voice.handsFree`（朗读完自动再录，可打断） | 两个开关默认 `false`，现有「Voice 填输入框」不变 |

不采用的路线与理由：
- **把 mili-tts WASM/GGUF 内嵌进 yy**：~23 MB 资产 + 需 Go WASM 运行时依赖（或 Node），违反「不新增依赖、默认关闭」；mili-tts 本体已部署在 `D:\github\mili-tts`，作为外部可选命令更符合 yy 极简内核。
- **调用 8765 浏览器页面**：演示页只有 Worker 页面、无 HTTP API；且每次要浏览器常驻。
- **把 mili-tts 填进「语音转写（STT）」**：STT 是 `/audio/transcriptions` 入口，mili-tts 是 TTS，方向相反，不可用。

## 2. 现状证据（代码审读，HEAD `a48db50`）

| 能力 | 入口与行为 | 证据 |
|---|---|---|
| 朗读按钮 | 回复操作栏「朗读 / 停止朗读」，点击走 `toggleSpeak`，文本取 `replyPlain(t)` | `internal/app/replyactions.go:54-63`、`:280-313` |
| 朗读注入点 | `a.speak` 字段（测试可替换），生产初始化为 `platform.SpeakFunc` | `internal/app/newapp.go:88`、`internal/app/replyactions_test.go:31` |
| 朗读实现 | `Speak(text)` → `speakCommand`（Windows：`powershell` + `System.Speech`，文本经 stdin UTF-8）→ `cmd.Start`；`Stop` 杀进程；无 TTS 配置项 | `internal/platform/speak.go:23-46`、`:52-61`、`:65-71`、`:76-93`；`speak_test.go` 2 例 |
| 语音输入 | Voice 按钮/快捷键录音 16 kHz PCM → `finishVoice` 只把转写文本写入/追加输入框（**不发送**） | `internal/app/voice.go:1-9`、`:97`、`:106`、`:159`、`:203`、`:237-243`；`composerbar.go:40` |
| STT 配置 | `sttConfig{baseURL, model, apiKey, confirmedURL}`；自定义端点须 `https`（loopback 允许 `http`），首次/改址弹确认框，发送写审计；默认回退模型端点 + `whisper-1` | `internal/app/config.go:209`、`voice.go:313`、`:332`、`:355`、`:383`、`:411`、`:422` |
| 设置页 | 「语音转写」卡片：base URL / model / API key；索引在 `settingsindex.go` | `internal/app/settings.go:214-217`；`settingsindex.go:135-141` |
| 审计 | `audit.TypeVoice = "voice"`，录音发送写 `voice/stt/send`、确认写 `voice/stt/confirmed` | `internal/audit/audit.go:41`；`voice.go:280`、`:422` |
| 现有测试 | 录音填框、自定义 STT 确认、https/loopback、自有 key、实时转写、STT 端点确认 | `voice_test.go`、`voice_endpoint_test.go`、`voicelive_test.go`（共 10 个 `TestVoice*`） |

## 3. Part 1：yy 朗读（可配置 TTS 后端）

### 阶段 1.0：mili-tts 朗读桥（`scripts/mili-speak.mjs`，可选外部前置）

- **阶段目标**：在 yy 仓库提供 `scripts/mili-speak.mjs`（Node ≥22/24，不嵌入 `yy.exe`、不进安装包）：
  - 文本从 **stdin** 读 UTF-8；参数 `--voice suqing|luchuan|linxi`、`--speed 0.6..1.6`、`--out <wav>`；
  - 复用 `D:\github\mili-tts\web\dist` 的 `files.json` + `relaxed`/`simd` wasm + GGUF（或 `MILI_TTS_DIST` 环境变量指定目录），输出 24 kHz 单声道 16-bit WAV；
  - 参数非法/文件缺失/wasm 异常时非零退出并写 stderr；不联网、不写除 `--out` 外文件。
  - 已在本机验证的原型事实：Node 24.16 直接加载 `web/dist` 的 WASM + GGUF，suqing 合成「你好，欢迎使用中文语音合成。」得 3.10 s / 24 kHz WAV，耗时 323 ms（无需浏览器与 PyTorch）。
- **验收标准**：
  - [ ] `echo 文本 | node scripts/mili-speak.mjs --voice suqing --out x.wav` 生成合法 RIFF/WAVE（24 kHz、16-bit、单声道），三个声音均可合成。
  - [ ] 缺失 `--out`、非法声音名、mili-tts dist 不存在时退出码非 0 且 stderr 可读。
  - [ ] 同一文本两次合成输出均为有效 WAV（seed 固定，允许字节差异但时长接近）；不访问网络。
- **测试用例**：
  - TC-BR-01：脚本带固定中文文本 + suqing/luchuan/linxi → WAV 头字段、时长范围断言（本地 smoke，可用 `node --test` 或 `scripts/` 自检，不进 Go 单测）。
  - TC-BR-02：非法参数/缺文件 → 非零退出。
  - TC-BR-03：stdin 含引号、换行、空文本 → 不崩、空文本明确报错。
- **门禁**：不进 `verify_fast.py` 与 CI（需要 Node + mili-tts 资产）；在 `scripts/README` 或计划实施记录登记实测命令与输出；未安装时 yy 行为不受影响。

### 阶段 1.1：TTS 配置与双引擎朗读（系统语音 / 命令）

- **阶段目标**：
  1. `internal/app/config.go` 新增 `ttsConfig`（`config.json` 键 `tts`）：
     - `engine`: `""`/`"system"`（默认） | `"command"`；
     - `command`: 可执行文件（绝对路径或 PATH 中的 `node`）；
     - `args`: 字符串数组，支持占位符 `{out}`（必填，yy 生成临时 WAV 路径）、`{voice}`、`{speed}`；
     - `voice`: `suqing|luchuan|linxi`（默认 `suqing`）；`speed`: 数值 0.6–1.6（默认 1.0）。
  2. 新增纯逻辑包 `internal/tts`（stdlib，无第三方依赖，生产文件各 ≤500 行）：`ValidateConfig`、`BuildArgv`（占位符替换；`{out}` 必须出现；`{voice}` 只允许 `[a-z0-9_-]{1,32}`；`{speed}` 格式化为 `%.1f`；**不经过 shell**）、`MaxInputRunes`（默认 8000，超出截断并记录日志）、临时 WAV 路径生成（`os.TempDir()/yy-tts-*`）。
  3. `internal/platform` 增加：
     - `SpeakCommand(cfg, text)`：`exec.Command(program, argv...)`，stdin 写 UTF-8 文本，`hideWindow`；等待合成子进程退出（超时 60 s 可杀）；校验输出 WAV 存在、RIFF 头、大小上限 64 MiB、非空；返回 `*Speech`（`Done()`/`Stop()`，`Stop` 杀子进程并清理临时文件）；
     - `PlayFile(path)`：Windows 用 `winmm.dll` 的 `PlaySoundW(SND_FILENAME|SND_NO_DEFAULT|SND_SYNC)`（`syscall`，无新依赖），`Stop` 调 `PlaySoundW(nil, 0, 0)`；非 Windows 首版仍只支持系统语音；
     - 适配 `SpeakFunc` / `Speak` 兼容现有调用：`engine=command` 时合成与播放串联，`Done()` 在两者结束或 `Stop()` 后关闭；`engine=system` 走原 `speakCommand`。
  4. `internal/app/newapp.go` 的 `a.speak` 改为一个按配置分派的函数（`a.speakFunc()`），`toggleSpeak` 的错误提示与状态清理沿用 `replyactions.go:295-312`；再次点击/另起朗读先 `stopSpeak()`。
  5. 审计：合成/播放成功或失败写 `audit.TypeVoice`（`voice/tts/speak`、`voice/tts/failed`），只记 **engine、voice、字符数、WAV 字节数、耗时、错误类别**，**不记回复正文/文本内容**。
  6. 安全：`command` 是用户显式配置；必须直连可执行文件、禁止 `cmd /c`/`powershell -Command` 拼接；若用户把 shell 写进 `command` 属自担配置，设置页给出提示；路径/参数不做网络访问；临时 WAV 权限仅当前用户，播完/停止/启动清理过期文件。
- **验收标准**：
  - [ ] `engine` 空/`system`：朗读与 HEAD 完全一致（System.Speech，`TestSpeakCommand` 不变）。
  - [ ] `engine=command` + mili-tts 配置：点击「朗读」用所选声音朗读回复；长回复超过 8000 rune 截断不报错；试听与朗读均可用。
  - [ ] 「停止朗读」立即停止播放并杀掉合成进程；`speaking` 状态归零，可再次朗读（无残留子进程、无残留临时 WAV）。
  - [ ] 命令不存在、退出码非 0、输出缺失/非 WAV/超 64 MiB、合成超时 → toast「无法朗读：…」，状态归零，不崩不挂。
  - [ ] 参数注入用例：`voice` 带 `;`/空格/引号被 `ValidateConfig` 拒绝；文本含引号/换行/`$`/反引号只经 stdin，不进入 argv。
  - [ ] `config.json` 保存/加载 roundtrip，旧配置无 `tts` 时按默认 system；未知 `engine` 报错并回退 system。
  - [ ] 审计事件存在且不含回复正文（用唯一标记串断言不出现在 audit.jsonl）。
- **测试用例**：
  - TC-TTS-01：`tts.ValidateConfig` 默认值/非法 engine/缺少 `{out}`/非法 voice/越界 speed/空 command 表驱动。
  - TC-TTS-02：`tts.BuildArgv` 占位符替换、voice 白名单、speed 格式化、纯文本只走 stdin（无 shell 字符）。
  - TC-TTS-03：命令引擎正向：测试辅助进程（`os.Args[0]` 的 `TestHelperProcess` 模式或临时 `.exe`）从 stdin 读文本写最小合法 WAV → `Speak` 返回 `Done()` 关闭，输出被校验并清理。
  - TC-TTS-04：失败路径（退出码 1 / 不写文件 / 写非 WAV / 超时 / 超过大小上限）→ 返回错误、无泄漏、临时文件清理。
  - TC-TTS-05：`Stop()` 幂等，杀子进程并阻止后续播放；重复调 `toggleSpeak` 先停旧朗读。
  - TC-TTS-06：`toggleSpeak`（`a.speak` 注入伪实现）：朗读文本为 `replyPlain`、错误 toast、停止后 `speaking=0`、错误后状态归零。
  - TC-TTS-07：配置 load/save roundtrip（`tts` 字段、默认值、损坏值回退）与 `settingsindex` 新条目（`TestSettingsIndexMatchesPages` 等）。
  - TC-TTS-08：审计脱敏：回复正文唯一标记不出现在 `audit.jsonl`，事件含 voice/bytes/耗时。
  - TC-TTS-09（手动/本机 smoke，可跳过）：真实 mili-tts 命令 → WAV 24 kHz、时长 0.5–10 s、可听到苏晴/陆川/林溪。
  - TC-TTS-10：临时文件生命周期（成功/停止/错误后目录无 `yy-tts-*` 残留）。
- **门禁**：
  - `gofmt -l cmd internal` 无输出；`go vet ./...`；
  - `go test ./internal/tts ./internal/platform ./internal/app -run 'TTS|Speak|ToggleSpeak|SettingsIndex' -count=1`；
  - `go test ./internal/archtest -count=1`（新生产文件 ≤500 行、行预算、facts、依赖方向；新 `.go` 文件先 `git add -N`）；
  - `python -B scripts/verify_fast.py`；
  - 纯逻辑（`internal/tts`）关键返回值做变异验证（手工改坏占位符/校验后对应测试必须失败）；
  - oracle/budget/facts 独立提交并写明 `prod/test A -> B: 原因`；`fix:`/`feat:` 提交带 `fail-before:` 或 `no-test:`；
  - 同步 `docs/2026-12-19-security.md`「语音」段（可选外部 TTS 命令：无 shell、stdin 文本、审计脱敏、临时文件清理），如新增 `commitment:*` 锚点须同步 `TestSecurityCommitments`。

### 阶段 1.2：设置页「朗读（TTS）」与试听收口

- **阶段目标**：
  1. `internal/app/settings.go` 在「语音转写」卡下新增「朗读（TTS）」卡：引擎（系统语音 / 本地命令）、程序、参数（每行一个，提示支持 `{out}`/`{voice}`/`{speed}`）、声音、语速、`试听` 按钮（固定中文示例句，试听中再点变为停止）；
  2. `settingsindex.go` 登记所有新标签（中/英），保持搜索可直达；
  3. 保存失败/校验失败的提示；未配置 `engine=command` 时其余字段折叠或置灰，不干扰现有设置页布局；
  4. 设置页只走主题 token/kit 图标，不留字面颜色/内联样式；不新增页签/弹窗（并入模型页现有卡片）。
- **验收标准**：
  - [ ] 设置页可切换引擎、填写命令/参数/声音/语速并保存；重启后保留；切回「系统语音」立即生效。
  - [ ] 试听可播放/停止，失败有明确 toast；`{out}` 未配置时保存前提示。
  - [ ] 索引测试覆盖新标签（中英文），新标签可在设置搜索中命中并跳到模型页。
  - [ ] 不新增页签/面板/模型可见项：`TestDefaultSurfaceBudget`、`TestToolSurfaceMatrix` 仍通过。
- **测试用例**：
  - TC-TTS-11：设置 UI 信号初值来自 config；修改→保存→config.json 内容与内存一致；非法值不保存并提示。
  - TC-TTS-12：试听按钮调用朗读路径（伪 speaker 注入），第二次点击停止。
  - TC-TTS-13：设置索引匹配（`TestSettingsIndexMatchesPages` 扩展）与中英文检索。
- **门禁**：同阶段 1.1 的 `go test ./internal/app -run 'Settings|TTS'`、`archtest`、`verify_fast.py`；UI 契约若有 `archtest` 断言同步更新；预算/facts 刷新。

## 4. Part 2：本地语音对话（STT + mili-tts）

### 阶段 2.0：本地 STT 接入（沿用现有通道，零/极小代码）

- **阶段目标**：
  - 确认并验证现有 STT 通道接本地 OpenAI 兼容服务：`stt.baseURL = http://127.0.0.1:<port>/v1`（loopback `http` 已允许）、`stt.model` 按本地服务名、`stt.apiKey` 可空；首次/改址仍弹确认框，发送仍写审计。
  - 本地 STT 服务作为**外部前置**（任选 OpenAI 兼容 `/v1/audio/transcriptions` 实现，不随 yy 分发、不新增依赖）；在实施记录写清推荐服务的启动方式与健康检查（`curl http://127.0.0.1:<port>/v1/models` 等）。
  - 代码侧只补：STT 端点错误信息对本地服务更可读（连接拒绝提示「本地 STT 服务未启动」——仅 UI 文案，不改变网络策略）；确认 `voiceTarget` 对本机端点的 key 为空时正常无 Authorization 发送。
- **验收标准**：
  - [ ] 本机 `stt.baseURL=http://127.0.0.1:<port>/v1` 经确认框确认后可完成一次录音→转写→填入输入框。
  - [ ] 非 loopback 的 `http://` 仍被拒；`https` 远程端点仍要求确认；发送仍写 `voice/stt/send` 审计。
  - [ ] 本地服务未启动/404/500/非 JSON/超时 → 明确 toast，不崩、不挂 UI、不改变现有重试/时长限制。
- **测试用例**：
  - TC-STT-01：loopback 端点（`127.0.0.1`/`localhost`/`[::1]`）通过 `checkVoiceURL`，非 loopback `http` 拒绝。
  - TC-STT-02：本地端点空 key 不发送 Authorization；自有 key 只来自 `auth.json`，不用模型 key。
  - TC-STT-03：确认框首次/改址出现、取消不发音频、确认后发送并写审计。
  - TC-STT-04：本地 STT 错误映射（连接拒绝、404、500、坏 JSON、超时）toast 文案与状态恢复。
  - TC-STT-05（手动 smoke）：本地服务真实转写一段 WAV → 文本正确进入输入框。
- **门禁**：`go test ./internal/app -run 'Voice' -count=1`（现有 10 例 + 新增）、`archtest`、`verify_fast.py`；不改 `ToolScopes()`/远程白名单/模型工具面；`security.md` 语音段若文案变化同步锚点。

### 阶段 2.1：语音对话基础模式（自动发送 + 自动朗读）

- **阶段目标**：
  1. `internal/app/config.go` 新增 `voiceConfig`（键 `voice`，字段默认零值=false）：`conversation bool`（语音对话：STT 完成后自动发送；回复完成后自动朗读）；设置页「语音转写」卡或模型页加开关（并入现有卡片，不新增页签）。
  2. 行为（`conversation=true`）：
     - 按下 Voice 按钮/快捷键录音 → 停止 → 最终转写文本：
       - 若录音开始前输入框为空且当前 `a.busy` 空闲、无排队消息、无待审批/提问 → 将最终文本填入输入框并**自动发送**（复用现有发送入口 `sendMessage`/`runTurn`，不绕过审批、沙箱与审计）；
       - 若输入框已有文本、或回合运行中、或已排队 → 退回现有行为（只填/追加输入框），toast 说明未自动发送，不启动对话循环；
       - 实时转写（`voicelive.go`）仍只写草稿，**不得**触发自动发送；只以最终转写为准。
     - 回合正常结束（无失败、非取消、有可见回复）→ 取 `replyPlain`（与手动朗读同一函数）自动朗读（走 `a.speak`，自动使用当前 TTS 引擎）；朗读期间可手动点「停止朗读」或再点 Voice。
     - 回合失败/取消/空回复 → 不朗读，toast 提示，回到空闲。
     - 回合中需要审批或 `ask_user` → **不自动批准/不自动回答**；对话态置为暂停，审批/提问 UI 照常弹出；用户手动处理后不自动续播（由用户再按 Voice 继续）。
  3. 状态机：`voiceConv`（idle / recording / transcribing / running / speaking / paused）；只允许一轮在途；所有入口（Voice 按钮、快捷键、Esc、停止生成、切会话、退出）都能把状态归位；`Finish`/`Stop` 清理定时器与 goroutine。
  4. 设置保存/加载：`voice.conversation` roundtrip，默认 false；设置索引/搜索同步。
- **验收标准**：
  - [ ] `voice.conversation=false`（默认）：现有语音输入与朗读行为零变化。
  - [ ] 开启后：语音 → 文本 → 自动发送一次（只一次，实时片段不触发）→ 回复结束后自动朗读一次；手动再按 Voice 开始下一轮。
  - [ ] 输入框预有文本/回合运行中/已排队时：不自动发送，文本按原逻辑进输入框并 toast。
  - [ ] 回合失败/取消/空回复：不朗读、状态归 idle；朗读失败：toast、不挂起、状态归 idle。
  - [ ] 审批/提问出现时对话暂停，不产生任何自动批准/自动回答调用。
  - [ ] Esc 或停止按钮可停掉正在进行的生成与朗读；切走会话不把旧回复读出来。
- **测试用例**：
  - TC-VC-01：配置默认值/roundtrip/旧配置缺 `voice` 时 false。
  - TC-VC-02：对话模式 happy path（伪录音、伪 STT、伪模型流、伪 speaker）：最终转写后自动发送恰好 1 次，回复后自动朗读恰好 1 次、读的是 `replyPlain`。
  - TC-VC-03：实时转写中间结果不触发自动发送；最终结果替换live文本后发送。
  - TC-VC-04：输入框已有文本 → 只追加不发送；`a.busy` 或 queued 时 → 不发送并提示。
  - TC-VC-05：失败/取消/空回复不朗读；TTS 返回错误时状态归 idle 且 toast 一次。
  - TC-VC-06：审批待处理/ask_user 待回答时对话暂停，不调用 approver/不提交答案；批准后不自动朗读。
  - TC-VC-07：Esc/停止生成/切换到其他会话会停止朗读并复位状态机（goroutine 无泄漏，`-count` 重跑稳定）。
  - TC-VC-08：状态机单测（表驱动：各状态 × Voice/Stop/Esc/turnEnd/approval 事件的迁移矩阵）。
  - TC-VC-09：设置开关 UI 保存/加载与设置索引匹配。
- **门禁**：
  - `go test ./internal/app -run 'Voice|Conversation' -count=1`、`go test ./internal/platform -count=1`（如涉及）、`go test ./internal/archtest -count=1`；
  - `python -B scripts/verify_fast.py`；`gofmt -l cmd internal`、`go vet ./...`；
  - `TestDefaultSurfaceBudget`/`TestToolSurfaceMatrix` 不变（无模型可见面变化）；
  - 状态机与自动发送守卫做变异验证（删守卫对应测试必须失败）；
  - oracle/budget/facts 刷新；`security.md` 语音段补「语音对话不自动批准审批/提问、不自动发送已有草稿」。

### 阶段 2.2：免提续听与打断（hands-free，P1）

- **阶段目标**：
  1. `voice.handsFree bool`（依赖 `conversation=true`，否则忽略并在设置页提示）：自动朗读完成且未被打断 → 自动开始下一轮录音（显示录音中状态）；
  2. 打断（barge-in）：朗读中按 Voice 按钮/快捷键 → 立即停止朗读并开始录音；点击停止生成/Esc → 停止回合、朗读与循环；
  3. 循环守卫：连续自动续听上限（常量，如 10 轮或 5 分钟）→ 到达上限自动停止并 toast；转写为空/失败、回合失败、审批/提问、窗口失焦（可选）→ 结束循环，避免无限热麦；
  4. 用户手动点「停止朗读/停止」结束循环；不发送任何「继续」类合成文本，不调用模型确认。
- **验收标准**：
  - [ ] hands-free 开启后，一次按键进入「录 → 发 → 回 → 读 → 再录」循环，朗读结束才自动开录；任意时刻点 Voice/停止/Esc 可立即打断并停止循环。
  - [ ] 连续空转写/失败/回合失败/出现审批或提问/达到轮数或时长上限 → 循环停止并 toast，不自动重试。
  - [ ] 打断录音期间不再朗读旧内容；旧 `Done()` 晚到不清掉新状态（按会话/轮次 ID 校验）。
  - [ ] 关闭 handsFree 或 conversation 时所有行为退回阶段 2.1/现状。
- **测试用例**：
  - TC-VC-10：hands-free 正向循环（伪时钟/伪录音，朗读 Done 后自动 beginVoiceRecording；可连续 2 轮）。
  - TC-VC-11：朗读中打断 → `stopSpeak` 被调用、开始新录音、旧 Done 回调不覆盖新状态。
  - TC-VC-12：循环守卫：空转写/STT 失败/回合失败/审批/ask_user/达最大轮数或时长 → 停止循环并 toast。
  - TC-VC-13：Esc/停止生成/切换会话中断循环与所有 goroutine。
  - TC-VC-14：设置校验：handsFree=true 且 conversation=false 时忽略并提示；保存 roundtrip。
- **门禁**：同阶段 2.1 全部命令 + `go test ./internal/app -run 'Voice|Conversation|HandsFree' -count=1`；状态机/定时器/监听器无泄漏（重复运行 + `-race` 由 CI Race job）；变异验证；budget/facts 刷新。

### 阶段 2.3：句子级流式朗读与延迟收口（P2，可选）

- **阶段目标**：把回复按句切分，首句合成播放未完时预合成后续句（顺序播放、可打断）；记录首音频延迟/合成耗时（仅日志，不新增遥测/UI 面板）；不对本地 mili-tts 做缓存持久化（保持无新存储）。
- **验收标准**：首句开始播放时间早于整段合成；打断/停止清理预合成子进程与临时 WAV；默认引擎（系统语音）不受影响。
- **测试用例**：TC-VC-15 句子切分与拼接（中文标点、英文句号、空句）；TC-VC-16 预合成并发上限=1、打断清理、错误时停止后续句并 toast。
- **门禁**：同阶段 2.2；并发/清理路径 `-race`；变异验证；如涉及新日志字段不得含回复正文。

## 5. 统一门禁、提交与同步清单

每个实现批次按以下顺序收口（与 `AGENTS.md` 一致）：

1. **先红后绿**：新增/修复测试先在旧代码上失败并记录（`fail-before:`）；随后实现转绿；`fix:`/`feat:` 提交说明含 `fail-before:` 或 `no-test:`。
2. **必要命令**：
   - `gofmt -l cmd internal`（无输出）
   - `go vet ./...`
   - 定向：`go test ./internal/tts ./internal/platform ./internal/app -count=1`（按改动包）
   - 门禁：`go test ./internal/archtest -count=1`（文件 ≤500 行、包预算、facts、文档注册、依赖方向、无字面颜色/图标归 kit 等）
   - 快验证：`python -B scripts/verify_fast.py`
   - 涉及核心/状态机/并发时：隔离 `HOME`/`USERPROFILE`/`APPDATA` 下 `go test ./... -count=1 -timeout=30m`（`-race` 由 CI 或本机有 C 编译器时执行）
3. **oracle 与预算**：新 `.go` 先 `git add -N`；`internal/archtest/testdata/budget.txt` 调整须紧邻注释写 `prod A -> B` / `test A -> B: 原因`；`YY_FACTS_UPDATE=1 go test ./internal/archtest -run TestDocsFacts -count=1` 刷新 `docs/generated/facts.md`；oracle/budget/facts 改动独立提交并写理由。
4. **安全与文档同步**：
   - `docs/2026-12-19-security.md` 语音段（现有 STT 录音段落 `:38-39`、`:395` 附近）补充 TTS 命令/语音对话边界；如新增 `commitment:*` 锚点必须文字、锚点、`TestSecurityCommitments` 三处同步；
   - 新文档登记 `docs/registry.json` + `docs/README.md`（本计划已登记）；实施记录追加到本文件或 `docs/2026-12-24-handover-log.md`（只追加日志，不改旧节）；
   - 不新增模型可见工具/组：确认 `TestDefaultSurfaceBudget`、`TestToolSurfaceMatrix` 与 `internal/toolsurface` 无变化。
5. **测试质量**：新回归测试必须做变异验证（临时改坏对应实现或用 `go test -overlay` 映射旧代码时断言失败而非编译失败）；纯逻辑/状态机表驱动；不无限堆测试（测试/生产行比现状约 0.85）。
6. **手动真机走查（不计入自动门禁，写入实施记录）**：Windows 真实麦克风 + 本地 STT + mili-tts：① 朗读三个声音；② 停止/打断；③ 一轮语音对话；④ 审批场景不自动批准；⑤ 组合键/远程桌面无麦克风错误提示。

### 新增配置/设置落点清单（Part 1 + Part 2 共用）

1. `internal/app/config.go`：`ttsConfig`、`voiceConfig` 结构体 + `config` 字段（`tts`、`voice`，omitempty），默认零值；保存走既有 `cfg.save()` 签名机制。
2. `internal/app/settings.go` + `settingsindex.go`：模型页「朗读（TTS）」卡、语音转写卡内的「语音对话」开关；中英文标签 + 搜索索引。
3. `internal/app/newapp.go` / `replyactions.go` / `voice.go`：`a.speak` 分派、`voiceConv` 状态机；不改 `internal/prompt/yy.md` 与工具注册表。
4. `internal/platform/speak.go`（及 Windows 播放实现）、`internal/tts`（新包）：纯逻辑与平台执行分离，便于无设备单测。
5. `internal/audit`：沿用 `TypeVoice`，仅新增 action 子类（`tts/speak`、`tts/failed`），不新增审计字段存正文。
6. `docs/2026-12-19-security.md` 语音段；`docs/README.md` + `docs/registry.json`（本计划）。

## 6. 里程碑与依赖

| 里程碑 | 内容 | 前置 | 出口 |
|---|---|---|---|
| M0a | 阶段 1.0 `scripts/mili-speak.mjs` | `D:\github\mili-tts\web\dist` 可用 + Node ≥22 | 三条声音 shell smoke 通过 |
| M1 | 阶段 1.1 + 1.2：`tts` 配置、`internal/tts`、平台命令/播放、设置页、审计 | M0a（仅真机 smoke 需要） | Part 1 验收全绿；默认 system 不变 |
| M2 | 阶段 2.0：本地 STT 端点接入与错误文案 | 本机 OpenAI 兼容 STT 服务（外部） | 录音→转写→填框真机走查通过 |
| M3 | 阶段 2.1：语音对话基础模式 | M1（自动朗读可用）+ M2 | 一键对话（自动发送 + 自动朗读）验收全绿 |
| M4 | 阶段 2.2：免提续听与打断 | M3 | 循环/打断/守卫验收全绿 |
| M5 | 阶段 2.3：句子级流式（可选） | M4 | 首音延迟改善、清理无泄漏 |

相对顺序与依赖如上；不写日历工期，按仓库批次节奏与评审结果排期。

## 7. 明确不做（删/并/下线清单）

- 不新增模型可见工具、工具组、默认开启项、提示词或 schema；不新增 slash 命令（语音对话开关只进设置页）。
- 不把 mili-tts（WASM/GGUF/PyTorch）或 Node 运行时打进 `yy.exe`/安装包；`scripts/mili-speak.mjs` 是可选外部命令，不默认启用。
- 不新增第三方 Go 依赖：播放用 Windows stdlib `syscall` + `winmm.dll`，非 Windows 首版不做命令引擎。
- 不做云端 TTS/云语音会话、不新增账号/云同步/遥测；语音对话不改变现有 STT 端点确认与审计边界，不自动批准审批/不自动回答 ask_user。
- 不新增持久化录音/缓存（临时 WAV 每次清理）；不新增独立语音设置页或右侧面板。
- 合并项：朗读（TTS）设置并入模型页现有「语音转写」卡片下方；语音对话开关并入同一卡片；不加新页签。
- 下线项：无（保留 System.Speech 作为默认引擎，不删除现有 `Speak` 路径）。

## 8. 未验证事项与风险

1. `PlaySoundW` 阻塞与 `Stop()` 跨线程调用（`PlaySound(nil)` 是否能在另一 goroutine 立即打断同步播放）需 spike 验证；不行则改用 `SND_ASYNC` + 轮询/事件，或 `mciSendString`，或 PowerShell `SoundPlayer` 子进程（保持可杀进程）。
2. 本机只验证了 Node 加载 mili-tts WASM 合成 WAV（3.10 s / 323 ms，suqing）；luchuan/linxi、语速/音高参数、长文本分句与多句拼接时长尚未实测。
3. 实际本地 STT 服务选型、中文识别质量与端到端延迟未在本计划测量；yy 现有 60 s 转写超时、5 分钟录音上限是否满足对话节奏待走查。
4. 设置页新增卡片/字段对 500 行文件上限与 `internal/app` 预算的影响未估算（实施时可能需拆 `settings_voice.go` 等文件）。
5. `voiceConv` 状态机与现有 `voice`/`voicelive`/`replyactions` 并发路径（Esc、切会话、停止生成、审批弹窗）的完整交互拍平需实现时用 fake 时钟/伪后端压测；`-race` 仅由 CI/有 C 编译器环境执行。
6. 移动端/Web 远程端是否需要朗读与语音对话未定（本计划明确不做；若要做需走远程工具准入与安全建模）。
7. `scripts/mili-speak.mjs` 依赖 Node 与 mili-tts `web/dist` 的目录布局（`files.json` 的 wasm/gguf 文件名含哈希）；mili-tts 重新构建后路径变化需脚本按 `files.json` 解析而不是写死文件名。

## 9. 真实收益评估与裁剪建议（2026-12-30 补充，不改上文计划正文）

> 结论：**Part 1 有真实收益但只对少数已配置 Node + mili-tts 的用户，建议裁剪后做；Part 2 完整「语音对话」真实收益很低，不建议按 2.1–2.3 投入，只保留 2.0「配置本地 STT 端点」这一零代码收益。** 若目的是演示/展示（yy × mili-tts 联调），展示价值大于日常使用价值，用零改动 skill/脚本演示即可，不写入核心长期维护。

### 9.1 本机与代码证据（2026-12-30 只读实测）

| 事实 | 数据 | 含义 |
|---|---|---|
| 系统已有中文朗读 | `System.Speech` 已装 `Microsoft Huihui Desktop (zh-CN)` + `Microsoft Zira Desktop (en-US)`，均 enabled | 现有朗读现在就能用中文；mili-tts 是**音质/音色升级**，不是从 0 到 1 |
| 语音输入实际使用量 | `~/.yy/audit.jsonl` 覆盖 2026-12-17～2026-12-30 共 8,777 条，事件类型 `voice` **0 条**（`voice/stt/send` 对所有 STT 端点都写审计）；`config.json` 的 `stt` 为空 | 语音输入早完成但本机近两周**从未实际发送过一次**；语音对话需求未经验证 |
| 语音输入已有投入 | 生产 565 行（`voice.go` 459 + `voicelive.go` 106）；测试 666 行（`voice_test.go` 224、`voice_endpoint_test.go` 269、`voicelive_test.go` 138、`voicelive_interval_test.go` 35），10 个 `TestVoice*` | 录音、确认框、审计、实时转写都齐；part 2 的新增价值只在自动发送/自动朗读/免提循环 |
| mili-tts 接入前提 | Node ≥22/24 + `D:\github\mili-tts\web\dist` 约 23 MB 资产（3 声音 + yomi + 双 wasm）；不随 yy 分发，安装包用户默认没有 | 只有手动配置的用户受益；不能当作普遍产品能力 |
| 场景与配置 | yy 是本地桌面 coding agent；本机 `approval=auto`；回复长且含代码/路径/英文标识符 | 长回复自动朗读价值有限；语音误识别后**自动发送**可能把错文本直接送进可自动执行工具的回合，风险大于便利 |
| 流程约束 | 任一代码改动都牵动 config/设置/settingsindex/audit/`security.md`/archtest 预算/facts/变异验证/`fail-before` | 新增面有长期维护成本，不适合低使用率功能 |

### 9.2 分项收益/成本判断（相对刻度，不写工期）

| 项 | 真实收益 | 成本 | 风险 | 判断 |
|---|---|---|---|---|
| Part 1 朗读（mili-tts） | 2/5：音质/音色可感知，但仅对已装 Node + mili-tts 的用户，朗读在 coding 场景低频 | 3/5：`internal/tts` + 平台命令/播放 + config/设置/审计/门禁；`PlaySoundW` 停止需 spike | 2/5：外部命令执行面（无 shell、stdin 文本、临时文件清理、审计脱敏） | **裁剪后做**：保留 1.0 + 1.1 command 引擎与 Stop/清理；1.2 设置页只加最小字段（引擎/命令/声音），试听卡与索引大改缓做 |
| Part 2.0 本地 STT 配置 | 4/5（相对成本）：隐私（音频不出本机）+ 零代码，现有 loopback `http`/确认框/审计已支持 | ≈0：只改配置 + 文档/实施记录（错误文案可后补） | 1/5：沿用现有确认框与审计；模型仍是云端 `maas-api`，隐私收益有限 | **做**（无需改 yy 代码即可先验证） |
| Part 2.1 自动发送 + 自动朗读 | 1/5：语音输入 0 使用记录；自动朗读长代码回复价值低；自动发送误识别风险高 | 4/5：跨 `voice`/`voicelive`/`runTurn`/审批/ask_user/Esc/切会话的状态机与测试面 | 3/5：误发送进 `approval=auto` 回合；并发/打断竞态 | **不做**；若只想方便，可另立更小项「新回复完成时自动朗读」单开关（不碰 STT 与自动发送） |
| Part 2.2 hands-free 免提续听 | 0–1/5：更像电话/语音助手，对 coding agent 是负体验（长朗读、热麦、打断竞态） | 4/5 | 3/5 | **不做** |
| Part 2.3 句子级流式 | 仅 2.1/2.2 高频才有意义 | 3/5 | 2/5 | **不做**（随 2.1/2.2 一并搁置） |

### 9.3 建议的最终范围（替代 §6 的投入优先级）

| 优先级 | 内容 | 对应阶段 |
|---|---|---|
| P0 | mili-tts Node 桥 + yy 可配置 command 引擎（默认 system 不变、Stop/清理/审计脱敏/失败提示） | 1.0 + 裁剪版 1.1（§3 的 1.1 去掉非必要扩展，只保留命令引擎、播放、Stop、失败路径） |
| P0 | 本地 STT 端点接入：只做配置与真机走查（loopback `http://127.0.0.1:<port>/v1` + 确认框 + 审计），不改代码 | 2.0 |
| P1（可选） | 设置页最小字段（引擎/命令/声音）+「新回复完成自动朗读」单开关 | 1.2 裁剪 + 新单开关（不涉及 STT 交互） |
| 不做 | 自动发送、hands-free 循环、句子级流式、独立试听 UI/索引大改、内嵌 mili-tts/Node、移动端/远程语音 | 2.1、2.2、2.3 |

**实施前验证建议（零源码）**：先用 `scripts/mili-speak.mjs` + `~/.yy/skills` 里的 skill（或手动运行脚本）验证一周真实朗读频率与音质收益；若仍低频，P0 的 1.1 也可只做配置字段而不改设置 UI。**未验证**：朗读使用频率无法从现有审计测得（现有 `Speak` 不写审计），以上频率判断基于语音输入 0 使用与 coding 场景推断，不是 A/B 实验结论。
