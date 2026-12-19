# Provider 广度评估：非 OpenAI 兼容接口（G8）

> 状态：reference（一页评估，不承诺实现）· `as_of b551181` · 来源：`corecoder-research.md` G8 / `next-phase-plan.md` §6
> 结论：**本阶段不做**。yy 继续只支持 OpenAI Chat Completions 兼容接口；非兼容接口留待有明确用户需求时单独立项。

## 1. 现状

yy 的模型接入是单一通道：`internal/app` 用框架的 OpenAI 兼容 provider 发请求，`base_url` / `api_key` / `model` 来自用户 `config.json`，上下文窗口与价格来自 `internal/models`（内置表 + 用户 `models.json` 覆盖）。因此：

| 类型 | 例子 | 现在能否用 | 说明 |
|---|---|---|---|
| OpenAI 兼容 | OpenAI、DeepSeek、通义千问兼容模式、Moonshot、vLLM、Ollama、LM Studio | 能 | 只需改 `base_url` 与模型名；窗口/价格可在 `models.json` 配 |
| 兼容网关代理 | LiteLLM、OpenRouter 等 | 能 | 由网关把各家协议翻译成 Chat Completions |
| 非 OpenAI 兼容 | Anthropic Messages、Google Gemini 原生、AWS Bedrock、Azure OpenAI（鉴权头不同） | 不能 | 需要新 provider 适配层 |

## 2. 非兼容接口要补什么

1. **协议适配**：请求/响应结构、流式事件、工具调用（tool_use / function call 的字段与结束原因）、系统提示位置、多模态内容块都与 Chat Completions 不同。
2. **计费与窗口**：usage 字段、缓存命中字段、上下文窗口与输出上限各不相同，需进入 `internal/models` 与回合成本上限逻辑。
3. **鉴权与端点**：Azure 用 `api-key` 头与 deployment 路径；Bedrock 用 SigV4 签名；Gemini 用 query key 或 OAuth。任何新增凭据都要走现有 `auth.json` / DPAPI 存储与脱敏规则，不能明文落盘或进日志。
4. **测试与评测**：现有 golden 与假模型都按 Chat Completions 录制，新增协议需要独立假服务与回放层，评测面会显著变宽。

## 3. 收益与成本

- 收益：直接覆盖不使用兼容接口的用户；但这类用户可通过 LiteLLM / OpenRouter 等兼容网关零改动接入，边际收益有限。
- 成本：新增一个 provider 适配层、凭据类型、计费口径、流式与工具调用语义差异处理，以及对应的安全审计与回归测试；属于长期维护面扩张。
- 产品纪律审计：**目标漂移**（低，属于模型接入广度，不改变极简内核与默认工具面）；**安全风险**（中，新增鉴权头/端点/密钥类型，需确保密钥保护、审计脱敏与失败关闭不回退）；**删/并/下线**（无，当前无重复项可删）；**结论**：`reject`（本阶段），保留评估结论。

## 4. 建议的触发条件与最小路径

- 触发条件：有明确用户反馈必须直连 Anthropic / Gemini / Bedrock，且无法通过兼容网关解决。
- 最小路径：先只做**一个**非兼容 provider（优先 Anthropic Messages），复用现有模型选择、成本上限、审批与安全红线；不新增默认工具，不改默认工具面；凭据沿用现有加密存储；补齐独立假服务与评测用例后再谈第二批。
- 在此之前，文档与设置页只承诺「OpenAI 兼容接口」，不暗示原生支持其它协议。
