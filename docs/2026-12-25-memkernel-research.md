# MemKernel 调研报告：固定字节语义分页记忆内核（C++ 5 区存储 + U>T>A 信任锁 + Ring-0 检索）

- 日期：2026-12-25
- 调研对象：`D:\github\MemKernel`（`flufy3d/MemKernel`，HEAD `25e3995` = 2026-12-23 22:06 +0100；56 commits，6 tags，MIT；GitHub API：243★ / 31 fork / 1 open issue / 1 watcher，2026-12-17 创建，size 682 KB，language C++，homepage YouTube 片）；v1.2.1（pyproject / 最新 release）+ `dsh-memkernel` 0.1.2
- yy 基线：`HEAD 031e4a7`（工作树有并行会话未提交改动，只读核对；facts.md 当前：生产 483 文件 / 92,896 行、测试 362 / 77,400、50 工具、1,585 Test）
- 证据等级：**实测**（本机 uv/venv/wheel/pytest/CLI 原始输出）、**代码审读**（file:line）、**文档**（README / docs / 项目自测基准声明）、**推算**（估算）
- 说明：基准数字均为**项目自测**（作者自跑 DeepSeek `deepseek-v4.1-flash` + OpenCode Go 额度），且在 **v0.5 冻结提交 `0423429`** 上测得，README 明言 v1.1.0 / v1.2.0 / v1.2.1 **未重跑**全量基准（README.md:113）。

## §0 结论（先看表）

| # | 问题 | 结论 | 证据等级 |
|---|---|---|---|
| 1 | MemKernel 是什么 | 面向 LLM agent 的**固定字节语义分页记忆内核**：把长期记忆当操作系统虚拟内存管——记忆库存为一个固定大小的 5 区二进制布局（默认 128 KB / 131,023 B，可配 32 KB–4 MB），每次状态变更校验 **8 条物理不变量**并支持原子 Tx 回滚；写入由后台 LLM 抽取成短事实（含 supersede / 日期锚点 / 字面量溯源校验），读取用 `Qwen3-Embedding-0.6B` + `Qwen3-Reranker-0.6B`（本地 GGUF，经自研 llama.cpp 分支）+ Log-Det / 实体扩散 / BM25 + 零注入门，每轮注入 ~1.2–1.6K token；**U > T > A 来源锁**防止工具输出覆盖用户规则 | 文档 + 代码审读 |
| 2 | 形态 | C++17 核心（`memkernel.dll/.so/.dylib`，vendored `miniz`，零 PyTorch / 零数据库 / 零第三方运行时 DLL）；Python 包（nanobind `_native` + `MemKernelSession` / `MemKernelConfig`）与 `memkernel` CLI（`layout / audit / chat / ui / serve`）；纯 C11 ABI（`include/memkernel.h`）；本地 HTTP 服务 `memkernel serve`；DeepSeek Harness（dsh）插件 `integrations/dsh`（TS） | 代码审读 + 实测（CLI --help） |
| 3 | 体量与成熟度（实测） | C++ 19 文件 / 22,025 行（含 vendored miniz 358 KB + 78 KB 头）、`include/memkernel.h` 528 行、Python 11 文件 / 4,816 行、tests 14 / 2,446 行、benchmarks 7 / 3,152 行、`integrations/dsh` 9 文件 / 1,399 行、scripts 3 / 978 行；作者 `flufy3d` 54/56 提交（另 2 位各 1）；2026-12-17 首次提交，**6 天 243★**、单 issue、v1.2.1 发布 12 个资产（4 个 cp312 平台 wheel，1.2.1 约 3.5–4.2 MB/个 + CPU/CUDA SDK 压缩包） | 实测 |
| 4 | 本机 Windows 实测（**有效**） | 本机 Python 3.13.11 无法直装 cp312 wheel → 用 `uv 0.5.4` 拉 CPython 3.12.7 建临时 venv，安装 `v1.2.1` `win_amd64` wheel（3.59 MB）+ numpy/pytest/pyyaml 成功；`memkernel layout --kb 32 128 512 1024` 输出 `32,722 / 131,023 / 524,284 / 1,048,552` 字节，与 README 表**逐项一致**；`memkernel audit` **ok=true**（`total_re_calls=5`≤15、`core_3file_lines=1332`≤2500、`violations=[]`）；把 `tests+configs+benchmarks` 复制到临时目录后 `pytest -q`：**87 passed, 3 skipped**（18.0 s；skip = `test_capi` 未编译、两处缺 Q8_0 GGUF 模型）。**未下载 1.3 GB 模型、未跑真实语义召回/生成**；仓库工作树未改动 | 实测 |
| 5 | 基准怎么说（项目自测，未复核） | ① **LongMemEval-S pilot100**：MemKernel 73.0% = Full-Context 73.0%，但平均输入 **1,567 vs 108,106 token（-98.6%）**；**Full-500 为 67.8%**（Full-Context 未在 500 题上测）；② **LoCoMo 1,986 题**：77.1%（`reply=none`）/78.2%（`reply=low`）**低于 Full-Context 82.0%**，但 token 少 ~95%，对抗题 92.6% vs 66.1%；③ **SWE-Bench-CL 19 题**：MemKernel 12/19 = **NoMem 12/19**（Full-Context 11、LRU-RAG 10），四组都解出的 8 题输入 token 比 Full-Context 少 49.2%——**编码任务上没有超过无记忆，只证明比完整历史稳、比 RAG 略好**；④ 延迟（RTX 5080 Laptop，Q8_0）：k=8 召回 35.8 ms、k=16 55 ms、预取命中 0.19 ms、双模型显存 1,714 MB | 文档（自测）+ 推算 |
| 6 | 营销 vs 实现（审读） | README/pyproject 写「**hardware-enforced** trust isolation (U > T > A)」，代码实际是进程内 C++ `can_override()` 检查与 `SourceLockError` 异常（`cpp/src/mk_store.cpp:1676-1712`，计数 `lock_blocks`），**未见 TEE/MMU/硬件隔离**；「hardware-enforced」属营销措辞。`128 KB` 只是记忆库字节数，嵌入/重排模型（~1.3 GB）与后台写入 LLM 调用另计 | 代码审读 + 文档 |
| 7 | 对 yy 的意义 | MemKernel 是**记忆引擎**不是 agent。yy 现有记忆是 Markdown（global/project）+ 4 KB 索引 + 确定性 AND 扫描，且 `docs/2026-12-24-memory-retrieval-evaluation.md` 明确「当前不建向量库，触发阈值 >50 MB 或 >1000 会话」。MemKernel 给出的价值主要是**可借的设计机制**（U>T>A 来源锁、字面量溯源校验、零注入门、supersede/evict、原子 Tx、`audit` 优雅度门禁），其次是**未来可选的本地记忆服务**（`memkernel serve` HTTP，Python 3.12 + 2 个 GGUF 模型 + 1.71 GB 显存）；**不建议现在替换 yy 记忆**——基准里编码任务 12/19 与无记忆持平，且集成要引入 C++/Python 服务与 1.3 GB 模型 | 对照（§4） |

## §1 仓库速览

| 项 | 值 | 证据等级 |
|---|---|---|
| 仓库 / 版本 | `flufy3d/MemKernel`，MIT，pyproject name `memkernel` v**1.2.1**，`requires-python >=3.10`，唯一运行依赖 `numpy>=1.24`；可选 `build`（nanobind/cmake）、`yaml`、`dev`（pytest） | 代码审读 |
| 社区（GitHub API） | 243★ / 31 fork / 1 open issue / 1 watcher；`created_at` 2026-12-17T21:25:30Z、`pushed_at` 2026-12-23T21:06:45Z；size 682 KB；language C++ | 实测（API） |
| 提交 / 标签 | 56 commits（`flufy3d` 54，另 2 位各 1）；首提交 `feat: initial release of MemKernel v0.1.0`（2026-12-17）；tags：`v1.0.0 / v1.1.0 / v1.2.0 / v1.2.1 / dsh-v0.1.1 / dsh-v0.1.2` | 实测 |
| 发布物（v1.2.1） | 12 资产：`memkernel-1.2.1-cp312-cp312-{linux_aarch64,linux_x86_64,macosx_14_0_arm64,win_amd64}.whl`（3.5–4.2 MB）、`memkernel-1.2.1-linux-{aarch64,x86_64}-cpu.tar.gz`、`win-x64-cpu.zip`、`win-x64-cuda13-sm86_120-py312.zip`（108.8 MB）、`linux-x86_64-cuda13-sm86_120-py312.tar.gz`（110 MB）、`macos-arm64-metal.tar.gz`、源码 `memkernel-1.2.1.tar.gz`、`SHA256SUMS.txt` | 实测（API） |
| 许可与依赖 | MIT；`cpp/third_party/miniz`（vendored，压缩解压，`.npz` 零 zlib 依赖）；源码构建需 `github.com/flufy3d/llama.cpp` 特定提交 `1ca68f57…`（上游缺 per-context stream priority API）；预编译 wheel 的 Python 必须 **3.12**；dsh 插件 README 警告 **PyPI 上的 `memkernel` 是另一个项目，勿 `pip install memkernel`** | 文档 + 代码审读 |
| 目录（体积） | `cpp` 0.93 MB（19 文件）、`memkernel` 0.19 MB（11）、`tests` 0.10 MB（14）、`benchmarks` 0.13 MB（7）、`integrations` 0.15 MB（20）、`docs` 0.06 MB（5）、`configs` 8 个 JSON、`scripts` 3、`.github/workflows` 3（build / dsh-plugin / dsh-release） | 实测 |

## §2 架构拆解

### 2.1 设计主张（README.md:53-73、docs/v05_ring0_math.md）

- 问题陈述：1M+ 上下文 + 85% 自动压缩的四个结构性失败——旧决策干扰（stale-state）、压缩「电话游戏」丢失精确标识（端口/路径/约束/偏好）、提示注入（工具输出与用户规则混在一起）、线性成本。
- 主张：给 agent 一个 **OS MMU 式记忆**：严格 5 区固定字节布局、每次状态转换校验 8 条物理不变量、原子 Tx 快照/回滚；「128 KB 是默认不是上限」（32 KB–4 MB 同一套检索逻辑）；**U > T > A** 信任环；零语义正则（`memkernel audit` 统计 `re.*` 调用 ≤ 15，核心 `store.py/ops.py/session.py` 为 0）；零 PyTorch / 零数据库 / 零第三方运行时 DLL。
- Ring-0 数学（`docs/v05_ring0_math.md:6-30`，自述实现于 `cpp/src/mk_store.cpp`）：
  - 读路径：Log-Det 前向增量（Woodbury / Gram-Schmidt, K=24）+ 查询条件化的实体图扩散（仅向未选邻居传播，带 U/T 防拥挤占位 `max_a_slots = max(1, K/3)`）+ 无锁 BM25；临时内存缓存使并发读 0 反分词调用；
  - 重排后选择：Stage-1 轻量认知门（`max_i r_i < τ_gate=0.10` → **zero-inject**，不硬凑）→ Stage-2 一步 Max 桥接 + 归一化设施选址（语义 + 实体 + 时间覆盖的子模最大化，B=640, M=14）；
  - 淘汰：Log-Det 留一杠杆 `h_i = α ρ_i v_iᵀ A⁻¹ v_i`（128×128 Cholesky 仅淘汰时算）+ 唯一实体/字面量结构损失 ÷ 5 区物理字节成本 `b_i`，得到 `ψ_i = Δ_i / b_i` 与影子价格 `λ_B`；低水位以下 `λ_B=0`；
  - 写入：`kExtractSys` 抽取 12–16 词短事实，保留 `src=A` 建议/列表；日历年份（1900–2100）/ ISO 日期须落在 `source_texts` 年份 ±5 年内，其余硬字面量（端口/路径/错误码/非日期数字）须原文出现（`check_hard_literal_provenance`）；残差审计仅在 `|Y_t|>0` 且 `λ_B=0` 时后台触发。

### 2.2 存储与不变量（`cpp/src/mk_store.cpp:667-806`，实测与审读）

5 区固定字节布局（`layout` 实测：128 KB → Layout 131,023 B、Tx 4,096 B、Pages 754、Idx 433、Items 451、Ents 451、Edges 781、≈12,064 事实 token；32 KB → 32,722 B）。8 条物理不变量：

1. 物理字节预算：`buffer_bytes() == layout_bytes && <= capacity_bytes`；
2. 无环、不共享的 page 链 + 精确 token 计数（含 FREE 项不得持有 page/index、reachable page 必带 `PF_USED`、page id 越界、共享/环、孤立页标记一致）；
3. 稠密 index 引用一致（index 槽不得指向非活跃 item，item `n_index` 匹配）；
4-6. 实体表 / Name Arena 边界 / `canonical_id` 有效 / 边无悬挂、无重复、degree 一致（源码注释把这组写为 "4, 5, 6"）；
8. `STYLE_FOCUS` 单例（源码注释未单列编号 7，逐项检查共有 8 组断言）。

另有：`begin_tx / tx_charge / commit_tx / rollback_tx`（支持同线程嵌套）、`snapshot_bytes / restore_bytes`、`snapshot_hash`、`verify_every_op` 每次操作校验；`WriteGuard` 写锁 + 并发 `ReadGuard` 读。

### 2.3 信任与来源锁（`cpp/src/mk_store.cpp:1676-1712`、`include/memkernel.h:58`、`README.md:69`）

- `ItemSrc`：`U=0`（用户，最高）、`T=1`（工具/CI/子代理）、`A=2`（助手）；`can_override(src, old_src)` 不通过则抛 `SourceLockError` 并计 `lock_blocks`——T/A **不能覆盖或合并 U**；`trust_retention_weight(src, tier, is_hist)` 参与淘汰打分。
- 测试与 dsh 插件都按此分层：`serve.py:6-8` 明确 `/v1/ingest/turn` 只把用户原话记 `[U]`、助手回复 `[A]`，`/v1/ingest/report` 的工具/子代理文本**只能**成为 `[T]`；dsh 插件中「子代理提示词、定时提示、插件消息」**不入库**，经 SDK/ACP 送来的 prompt 因无法确认是否人键入默认不信任（`trustClientPrompts: false` 可改）。

### 2.4 对外接口

| 接口 | 内容（证据） |
|---|---|
| Python | `MemKernelConfig.from_file/from_preset`、`MemKernelSession.from_config`；`chat / chat_stream`、`recall / prefetch / wait_prefetch`、`ingest_turn`、`ingest_subagent_report`、`build_subagent_brief`、`advance_day / end_day / end_session / sleep_now`、`pause / resume`、`set_gpu_priority(-1..)`、`set_cpu_affinity([...])`、`save("*.npz")`（整个库一个文件）（README.md:393-413；`memkernel/session.py` 函数清单） |
| CLI | `memkernel layout --kb …`、`memkernel audit`、`memkernel chat`、`memkernel ui --config … --port 8847`（Glass-Box WebUI）、`memkernel serve --provider deepseek|opencode_go|llama_cpp|vllm|… --port …`（实测 `--help`） |
| 本地服务 | `memkernel serve`：默认端口 8849；端点 `GET /v1/health`、`/v1/state`、`/v1/profile`、`POST /v1/recall`、`/v1/ingest/turn`、`/v1/ingest/report`、`/v1/flush`；数据目录含每项目一个 `.npz`（128 KB）与访问 token（`load_or_create_token`、`project_key`、目录权限收紧）；写入失败入队重试、状态在 `/v1/state` 与 `/v1/health` 可见；只接受 POST 的 6 条路径（`memkernel/serve.py:6-8, 406-422`） |
| C11 ABI | `include/memkernel.h` 528 行：`MK_SRC_U/T/A`、`mk_store_verify_invariants`、`mk_session_verify_invariants`、host 回调或借用 `llama_model *`、`prefetch/recall`、`pause/resume`、GPU 优先级/CPU 亲和；例程见 `examples/c_embed_example.c`、`host_model_example.c`、`py_realtime_example.py` |
| dsh 插件 | `integrations/dsh`（`dsh-memkernel@0.1.2`）：`dsh plugin --profile … add dsh-memkernel`；每条发给 dsh 的消息自动附上匹配记忆；每个 git 仓库独立记忆（worktree 共享），非 git 按目录；`maxToolChars` 默认 4000（可 0 不外发工具输出）、`timeoutMs` 8000；服务不在时 dsh 正常工作并打印 `[memkernel]` 警告；提取失败重试 >1 小时，服务停机期间的回合不补记（`docs/dsh.md`、`integrations/dsh/README.md`） |

### 2.5 已知的自测基准（文档，未复核）

| 基准 | 方案 | 分数 | 平均输入 Token | 备注 |
|---|---|---:|---:|---|
| LongMemEval-S pilot100（100 题） | Full-Context | 73.0% | 108,106 | 全文历史 |
| | LRU-RAG 128 KB | 68.0% | 855 | |
| | **MemKernel 128 KB** | **73.0%** | **1,567** | -98.6% token |
| LongMemEval-S Full 500 | MemKernel | 67.8% | 1,568 | Full-Context 未测 |
| LoCoMo（1,986 题） | Full-Context | **82.02%** | 25,122 | 对抗子集 66.1% |
| | LRU-RAG 128 KB | 59.87% | 800 | |
| | MemKernel（`reply=none` / `low`） | 77.09% / **78.15%** | 1,231 / 1,256 | 对抗 92.6% |
| SWE-Bench-CL 19 题（pytest） | Full-Context | 11/19 | 187,336（共解 8 题） | 前 9 题 9/9 → 后 10 题 2/10 |
| | NoMem | **12/19** | 150,056 | |
| | LRU-RAG 128 KB | 10/19 | 141,862 | |
| | **MemKernel 128 KB** | **12/19** | **95,241** | 与 NoMem 持平，比 FC -49.2% |
| 延迟（RTX 5080 Laptop，Q8_0） | MemKernel | k=8 35.8 ms / k=16 55.0 ms / k=32 100.6 ms；缓存命中 0.19/0.28 ms；异步 ingest ~2 µs；显存 1,714 MB | | 自述 |

**读法**：标题「128 KB 记忆让 DeepSeek 少读 98.6% 输入 Token，分数一样」只在 **LongMemEval-S pilot100 抽样 100 题** 成立；Full-500 无 Full-Context 对照、LoCoMo 低于全上下文、SWE-Bench-CL 与无记忆持平。所有分数来自作者自测（judge 模板对齐官方 `evaluate_qa.py` 与 LoCoMo 协议，但评审与被测同一 backend；OpenCode Go 额度结算 `allowance` 非第三方独立评测），且冻结在 v0.5。

## §3 本机 Windows 实测（2026-12-25，全部在 `%TEMP%\memkernel-probe`，仓库未改）

环境：Windows 10 x64，系统 Python **3.13.11**（wheel 只有 cp312）；`uv 0.5.4`。

| 步骤 | 命令 | 结果 | 证据等级 |
|---|---|---|---|
| 建 3.12 venv | `uv venv --python 3.12 .venv` | 自动取得 **CPython 3.12.7**，32 s 内完成建 venv + 安装 wheel 与依赖（`memkernel 1.2.1`、`numpy 2.5.5`、`pytest 9.2.0`、`pyyaml 6.0.5`） | 实测 |
| 布局检查 | `python -m memkernel.cli layout --kb 32 128 512 1024` | 32722 / 131023 / 524284 / 1048552 B；Pages 178/754/3017/6031、Items 106/451/1804/3608、Ents 同、Edges 184/781/3125/6251、~FactTok 2848/12064/48272/96496 —— 与 README.md:185-191 完全一致；exit 0 | 实测 |
| 优雅度审计 | `python -m memkernel.cli audit` | `ok: true`，`total_re_calls=5`（≤15），`core_3file_lines=1332`（≤2500），`violations= []`；exit 0 | 实测 |
| 单元测试 | 复制 `tests/ + configs/ + benchmarks/ + .env.example` 到临时目录后 `python -m pytest -q` | **87 passed, 3 skipped in 18.03 s**；skip 原因：`test_capi` 二进制未构建；`Q8_0 GGUF models not present` ×2 | 实测 |
| 未做 | 未下载 Qwen3-Embedding/Reranker GGUF（~1.3 GB）；未跑真实召回/生成/WebUI/`serve`/dsh 插件；未编译 C++ 源码；未跑 benchmarks（需 API key、数据集、Docker/udocker） | 未验证 | 未验证 |

## §4 yy 现状 × MemKernel 对照

yy 数字来自 `docs/generated/facts.md`（生产 483 文件 / 92,896 行、测试 362 / 77,400、50 工具、1,585 Test）；yy 记忆现状来自 `README.md` 与 `docs/2026-12-24-memory-retrieval-evaluation.md`（47 会话 / 2.83 MB、记忆 59 KB / 19 文件；`memory_search`/`search_chats` 全词 AND；明确当前不建向量库、阈值 >50 MB 或 >1000 会话）。

| # | 能力面 | MemKernel（HEAD `25e3995`） | yy（HEAD `031e4a7`） | 判定 |
|---|---|---|---|---|
| 1 | 定位 | 记忆内核/库/本地服务（可嵌入任何 agent，已有 dsh 插件与 EchoBridge 语音引擎接入） | 完整 Windows 桌面 agent（自带记忆为 Markdown + 工具） | 不同层：MemKernel 是 yy 的**可选部件**，不是替代品 |
| 2 | 语言/依赖 | C++17 核心 + nanobind Python 包 + C11 ABI + Python CLI/WebUI；需 **Python 3.12 wheel** 或自建（llama.cpp 分支 + MSVC/CUDA/Ninja）；2 个本地 GGUF 模型 ~1.3 GB、GPU 双模型 1.71 GB 显存 | 单 Go 二进制 + MyGo；零运行时依赖；50 工具默认 15；本地 Markdown | 直接集成代价高（yy 要跨进程 HTTP 或 cgo）；**不替换现有记忆** |
| 3 | 存储形态 | 固定字节 5 区二进制（默认 128 KB，32 KB–4 MB）+ `.npz` 单文件 + 8 物理不变量 + 原子 Tx/快照 + MVCC 冷历史；无数据库 | `~/.yy/memories/` Markdown（global/project 两域）+ `MEMORY.md` 索引（≤4 KB）+ worklog；无固定字节/无事务 | 路线相反：yy「原始记录 + 可读文件」优先；MemKernel「固定预算 OS 分页」优先 |
| 4 | 检索 | Log-Det + 实体扩散 + 无锁 BM25 → Qwen3-Reranker 0.6B（0 次解码 yes/no head）→ Stage-1 零注入门（τ=0.10）→ Stage-2 设施选址子模选择；每轮 ~1.2–1.6K token | `search_chats` 全量扫描 + 全词 AND（42 会话/1 MB 实测 79 ms）；记忆索引注入 4 KB；确定性、无模型 | MemKernel 提供语义检索与**相关性门控**；yy 的触发阈值尚未达到 |
| 5 | 写入 | 后台 LLM 抽取（额外模型调用）→ 短事实；ADD/SUPERSEDE；日历锚点 ±5 年；硬字面量（端口/路径/错误码）须原文出现；延迟批处理（commit-delay）+ 残差审计；失败入队重试 | 模型调 `memory_write`/`worklog_write`（或 `/remember` 直写）；无抽取流水线/无字面量校验；`/memory tidy` 合并去重（已知会丢版本，MEM-03 待修） | 可借「字面量溯源」「supersede 链」「失败重试/可见状态」 |
| 6 | 信任/防注入 | **U > T > A 来源锁**（T/A 不能覆盖 U，`SourceLockError`，`lock_blocks` 计数）；零注入门；工具输出限 4000 字符且可关；SDK/ACP prompt 默认不可信 | 目录信任只控制读 AGENTS.md/skills/记忆；记忆写入无来源分级，工具输出与模型笔记同样走 `memory_write` | **P0 可借**：给 yy 记忆条目加来源等级 + 禁止工具压低用户规则 + 校验后写入 |
| 7 | 基准 | 自测：LongMemEval-S pilot100 73%=全上下文 @1,567 tok；Full-500 67.8%；LoCoMo 77.1–78.2% vs 82.0%；SWE-Bench-CL 12/19 = NoMem；未在 v1.2.1 重跑 | 无记忆基准；有 `docs/2026-12-24-memory-retrieval-evaluation.md` 的规模/耗时基线与触发阈值 | 引用其数据时必须注明「作者自测、v0.5、pilot100 口径」 |
| 8 | 集成方式 | `memkernel serve` 本地 HTTP（token 文件、每项目 `.npz`、队列重试）；dsh 插件自动把匹配记忆附到每条消息 | yy 可经 MCP/HTTP 工具或 skill 接外部服务；已有 `mcp_add`/`request_tools` 网关 | **P1 可选**：等 yy 会话规模过阈值后做旁路 A/B，不绑主流程 |
| 9 | 工程质量门 | `memkernel audit`：AST 静态检查 `re.*` ≤15、核心 3 文件 ≤2500 行、禁用符号/动态提示 0、`violations=[]`（实测通过）；tests 87 过；C11 ABI 测试 `test_capi` 需自建 | `internal/archtest` 文档/预算门禁 + golden eval + 1,585 Test | 互相印证；可借「正向预算 + 禁用符号」写法做补充门禁 |
| 10 | 隐私/外发 | 记忆文件与召回全本地；但抽取模型可配 DeepSeek/OpenAI 兼容（会发消息/回复/≤4000 字符工具输出），亦可 llama.cpp/vLLM 全本地 | 模型端点由用户配置（通常云端）；本地数据直接由用户持有；红线 SECRET_EXFIL/配置防篡改 | 两者都需要明确「哪些内容发给抽取模型」；MemKernel 的 dsh 文档给了逐项清单，yy 可照写 |

## §5 可借项与不借项

### P0（零依赖、直接改 yy 现有 Markdown 记忆的规则层）

1. **记忆来源分级与写闸（借 U > T > A）**：yy 记忆条目与 worklog 增加 `source`（user / assistant / tool），规则：`tool/assistant` 条目永不能改写或合并 `user` 规则条目（写入时拒绝并计数）；`/remember` 与用户手写视为最高级。
2. **字面量溯源校验**：对包含端口、路径、错误码、版本号、非日期数字的写入，要求原文（来源回合/文件）出现过才落盘；日期允许在来源年份 ±5 年内。直接防住「模型把配置记错」这类脏记忆。
3. **零注入门（zero-inject gate）**：记忆检索低于相关性阈值时什么都不注入，而不是硬凑 4 KB 索引；对 yy 的 `memory_read`/首条消息索引注入都适用。
4. **supersede 链与写前归档**：新决定覆盖旧决定时保留旧版（可追溯/可删除），与 `memory-retrieval-evaluation` 的 MEM-03 对齐，而不是直接 `os.Remove` 或覆盖。

### P1（评估/触发后）

5. **`memkernel serve` 作为可选外部记忆后端做 A/B**：不改 yy 主流程——写一个 MCP 或 skill 包装 `http://127.0.0.1:8849/v1/{recall,ingest/turn,ingest/report,health}`（token 文件鉴权），只在用户开启「实验记忆内核」时生效；先核对触发阈值（>50 MB / >1000 会话或 `search_chats` p95 >1 s）；必须接受额外成本：Python 3.12 环境、2 个 GGUF 模型 ~1.3 GB、GPU 1.71 GB 显存、后台抽取 LLM 调用；可用 llama.cpp/vLLM 全本地。
6. **`audit` 式优雅度门禁**：把 `memkernel audit` 的思路（`re.*` 调用上限、核心文件行数上限、禁用符号 0、输出 JSON `violations`）加到 yy `internal/archtest` 的补充门禁，与现有文档/预算门禁并列。
7. **dsh 式「外发清单 + 失败降级」**：`docs/dsh.md` 把「发送给抽取模型 / 发送给主模型 / 永不外发」逐项列清，并规定服务不可用时 agent 正常继续 + 一行警告 + 失败重试 >1h；yy 任何记忆外发功能照此写。

### P2 或不借

8. **不借**：5 区固定字节 C++ 存储与 `.npz` 二进制格式（yy 的 Markdown 可读可编辑、零依赖）；vendored `llama.cpp` 分支 + 双 GGUF 模型（1.3 GB，对 yy 用户太重）；C11 ABI / prefetch / pause / GPU 优先级（语音实时场景，yy 无此宿主）；dsh 插件本身。
9. 观望：如果未来 yy 要做「跨项目语义记忆」且已过触发阈值，可将 MemKernel 作为一个独立可卸载的记忆服务做对照，而不是写进 Go 主程序。

## §6 未验证项

1. 未下载 `Qwen3-Embedding-0.6B` / `Qwen3-Reranker-0.6B` GGUF 模型：**真实语义召回、生成、延迟、显存数字均未复核**；pytest 的 3 个 skipped 中 2 个即缺模型。
2. 未编译 C++ 源码、未跑 `test_capi`（skip 1）；安装的是预编译 `v1.2.1` wheel，**未核对 wheel 二进制与 HEAD 源码是否一致**。
3. 未运行 `memkernel serve` / `memkernel ui` / `memkernel chat` / dsh 插件（未装 dsh，未跑 `integrations/dsh` 的 e2e）；服务端口/端点仅读 `serve.py` 与文档。
4. 未运行任何 benchmark（需要 DeepSeek/OpenCode Go key、`data/` 数据集、Docker/udocker、模型）；基准数字全为 README 转写（作者自测、v0.5 冻结提交、judge 与被测同 backend）。
5. 「hardware-enforced trust isolation」只确认代码为 C++ 进程内 `can_override` + `SourceLockError`（`mk_store.cpp:1676-1712`）；**未发现 TEE/硬件隔离实现**，也未查作者是否有其他硬件相关分支。
6. PyPI `memkernel` 同名冲突为 dsh README 警告，未上 PyPI 核实。
7. 未核查 56 条提交之外的历史（仓库 2026-12-17 新建，无更早记录）；未审 5 个 docs 的全部内容（抽读 v05 数学、industry_comparison 标题与表、dsh.md 全文、c_api.md 仅目录）。
8. 未核对 MemKernel 与 EchoBridge / DeepSeek Harness 的集成现状（仅 README / dsh 文档自述）。

## §7 下一步（编号选一个，可连续做）

1. 出「yy 记忆来源分级 + 字面量溯源 + 零注入门 + supersede 归档」设计方案（改 `internal/memory` 与写工具门，含回归测试清单），先评审不改码。
2. 给 yy 写一份「记忆外发清单 + 记忆服务降级规则」文档（对照 `docs/dsh.md` 的三张清单），并检查现有 `memory_write`/模型端点的外发面。
3. 出「MemKernel 可选外部记忆服务」实验方案：MCP/skill 包装 `/v1/{recall,ingest/turn,ingest/report,health}`、触发阈值、A/B 指标（命中率 / 首字 token / 延迟）、卸载路径。
4. 出 `internal/archtest` 补充「优雅度门禁」提案（正则调用/核心文件行数/禁用符号，输出 JSON violations），对照 `memkernel audit` 实测输出。
5. 写一份对比笔记：yy 现行 Markdown 记忆 vs MemKernel 固定字节内存（按 LongMemEval-S/LoCoMo 口径列出哪些数字可引用、哪些是作者自测/未重跑）。
