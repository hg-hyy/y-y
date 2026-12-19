# Demorei pra confiar em agente abrindo e mergeando PR sozinho…

**作者**：Very Normal Dev（@verynormaldev）
**发布**：2026-12-18 22:32 UTC
**链接**：https://x.com/verynormaldev/status/2134054182923489617
**互动**：赞 122 · 评论 3 · 浏览 4,809
**语言**：葡萄牙语（长文 / note tweet，2525 字符）
**媒体**：2 张图（流程图）

---

## 原文

Demorei pra confiar em agente abrindo e mergeando PR sozinho, mas finalmente fechei um fluxo que senti confiança suficiente pra me tirar do loop (16 PRs hoje 🤯):

1. Começo conversando com a IA usando as skills grill-with-docs, to-spec e to-tickets do @mattpocockuk pra fechar a spec e quebrar tudo em issues no GitHub. Implemento uma issue por PR.

2. Antes de codar, aprovo de uma vez o que depende de mim (copy, componentes, decisões técnicas) e isso já fica registrado na issue.

3. O agente pega uma issue por vez num worktree separado, usa /implement e /tdd também do Matt Pocock pra escrever os testes antes e implementar. Quando mexe em animação, um hook exige carregar a skill de animação da @expo (e uso também as skills de UI/animação do Emil Kowalski, @emilkowalski).

4. Pra validar, rodo uma skill de /verify completamente inspirada na base de verificação do pstack da @poteto que sobe o app no simulador do iPhone, navega pelas telas com Maestro, tira prints de antes e depois e confere o banco local, enquanto um /code-review roda em paralelo.

5. Ele fecha o ciclo com /full-stop, /file-pr e /babysit-pr do tstack do @theo / @t3dotcodes, abrindo o PR com os prints e critérios atendidos (o CI trava se faltar evidência) e acompanhando as checks.

6. Se for risco baixo ou médio, ele mesmo faz merge. Se mexer em CI, hooks ou migração de banco, um hook bloqueia e fica comigo.

7. No fim de cada ticket rola a skill /retro do Matt Pocock, e erro que se repete vira um PR de /correct (do pstack) pra criar um check automático e não acontecer de novo.

O que mais mudou o jogo aqui foi dar ferramentas reais pra IA testar e validar o próprio código (simulador, Maestro, banco, prints e CI).

Quando ela consegue ver se quebrou alguma coisa de verdade, a qualidade do PR sobe muito.

Só hoje foram 16 PRs mergeados assim (96 nos últimos 10 dias) comigo completamente fora do loop. Eu sei que muita gente vai rir desses 96 PRs em 10 dias, mas estou preferindo ir mais devagar construindo o fluxo tendo confiança nele e adaptando as skills para as minhas necessidades.

Daqui mais algumas centenas de PRs pretendo analisar as últimas centenas de PRs para evoluir o fluxo para implementação em paralelo.

Tenho usado o T3Code, mas apenas com os modelos do Claude.

Acompanhem os blog posts do @ClaudeDevs e @build porque os times estão entregando todo o ouro nesses posts.

Se não entendeu nada do que eu falei ou quer testar aí também é só mandar esse post pra sua IA e pedir pra ela te ensinar/ajudar/implementar.

---

## 中文翻译

我花了很久才敢信任「让 agent 自己开 PR、自己合并」这件事，但终于跑通了一套流程，让我有足够信心把自己从 loop 里摘出去（今天 16 个 PR 🤯）：

1. **先和 AI 对话定规格**：用 @mattpocockuk 的 `grill-with-docs`、`to-spec`、`to-tickets` 三个 skill 把 spec 敲定，拆成 GitHub issues。**一个 issue 对应一个 PR。**

2. **写码之前，一次性把我该拍板的东西批完**（文案、组件、技术决策），批完就记录在 issue 里——不再中途打断。

3. **agent 一次只领一个 issue**，在独立的 worktree 里干活，用 Matt Pocock 的 `/implement` 和 `/tdd`：先写测试再实现。涉及动画时，有个 hook 强制要求加载 @expo 的动画 skill（我也用 Emil Kowalski 的 UI/动画 skills）。

4. **验证**：我写了一个 `/verify` skill，完全参考 @poteto 的 pstack 验证体系——把 app 跑进 iPhone 模拟器，用 Maestro 走一遍各页面，截「改前/改后」对比图，再核对本地数据库；同时并行跑一个 `/code-review`。

5. **收尾**用 @theo / @t3dotcodes 的 tstack：`/full-stop`、`/file-pr`、`/babysit-pr`，开 PR 时附上截图和已满足的验收标准（**CI 会因为缺证据而失败**），然后盯着 checks。

6. **低风险/中风险由 agent 自己合并**；一旦碰 CI、hooks、数据库迁移，hook 会拦下来交给我。

7. **每个 ticket 结束跑 `/retro`**（Matt Pocock 的）；重复出现的错误就提一个 `/correct` 的 PR（来自 pstack），把它做成自动检查，避免再犯。

真正改变局面的是：**给 AI 真实的工具去测试和验证它自己写的代码**（模拟器、Maestro、数据库、截图、CI）。

当它能真的看见自己有没有搞坏东西，PR 的质量会大幅提升。

光今天就以这种方式合了 16 个 PR（近 10 天 96 个），我完全不在 loop 里。我知道很多人会嘲笑「10 天 96 个 PR」，但我宁可慢一点，把流程建起来、对它建立信任，并把 skills 调整成适合我的样子。

再攒几百个 PR 之后，我打算复盘最近这几百个 PR，把流程进化到并行实现。

我在用 T3Code，但只用 Claude 的模型。

建议关注 @ClaudeDevs 和 @build 的博客，这两个团队在这些文章里把干货全交出来了。

如果你完全没看懂，或者也想试试，就直接把这条推文丢给你的 AI，让它教你 / 帮你 / 给你实现。

---

## 配图 1：一张 ticket 的旅程（流程图）

图例：🟣 所有者（Dona） 🔵 Agent（Claude） 🟢 CI 🟡 Hook

| # | 角色 | 步骤 | 对应命令 / 说明 |
|---|---|---|---|
| 1 | 🟣 所有者 | 批准 issue | `to-tickets` |
| 2 | 🔵 Agent | 领取 ticket | `npm run next-ticket` |
| 3 | 🔵 Agent | 建 worktree | 从 `origin/main` 拉分支 |
| 4 | 🔵 Agent | 读 issue | 只对「意外情况」提问 |
| 5 | 🔵 Agent | 写代码 | `implement + tdd` |
| 6 | 🔵 Agent | 在模拟器里证明 | `verify`，后台跑 |
| 7 | 🔵 Agent | 审代码 | `/code-review high` |
| 8 | 🔵 Agent | 应用修正 | verify 之后 |
| 9 | 🔵 Agent | 验收标准表格 | verify 结束时产出 |
| 10 | 🔵 Agent | 开 PR | `file-pr` |
| 11 | 🟢 CI | CI 检查 | lint、类型、测试、PR 正文 |
| 12 | 🔵 Agent | 处理 CI | `babysit-pr` |

## 配图 2：风险分流与失败处理

流程续接：

| # | 角色 | 步骤 | 说明 |
|---|---|---|---|
| 13 | 🟡 Hook | 风险等级判定 | `risk-tier.mjs`，分 high / low·medium |
| 14 | 🔵 Agent | low/medium：agent 自己合并 | checks 全绿 |
| 15 | 🟣 所有者 | high：由所有者合并 | PR 就绪 |
| 16 | 🔵 Agent | ticket 复盘 | `retro → #310` |
| 17 | 🟣 所有者 | spec 验收 | 在 iPhone 上实测（spec 的最后一个 ticket） |
| 18 | 🔵 Agent | spec 复盘 | 一个 PR |

**按风险分流**：脚本只看 PR 改动的**文件路径**，取其中最高的等级。

- **Low**（绿）：文档、Maestro flow、其他脚本 → agent 自行合并
- **Medium**（橙）：app 本体——`src/`、assets、`app.json`、经文文本 → agent 自行合并
- **High**（红）：CI、skills、`AGENTS.md`、hooks、检查脚本、lint/测试配置、依赖、数据库迁移 → **hook 拦截，所有者合并**

> 为什么 high 必须等所有者：**一个 PR 不能放松自己的裁判标准。**（"um PR não pode afrouxar o próprio juiz"）

**失败处理**：某处失败（flow / CI / review）→ 第 1 次修正重跑 → 第 2 次修正重跑 → 第 3 次失败就停 → 转成草稿 PR 并推送 + 通知。

底部还有两个守护机制：e2e **静默看门狗**（3 分钟无日志就报警）、每 30 分钟扫一次 tickets。

---

## 归纳：这套流程的四个可迁移设计

1. **规格先行 + 一 issue 一 PR**：把「需求不确定性」在写码前消化掉，避免 agent 中途返工。
2. **一次性批量审批**：把人类决策集中到一个时间点，并在 issue 里留痕，换来 agent 全程不被打断。
3. **给 AI 可验证的反馈回路**：模拟器 + Maestro + 数据库 + 截图 + CI，让 agent 能自己判断「有没有搞坏」——作者认为这是质量提升的主因。
4. **按改动路径做风险分级 + 裁判不可自审**：碰 CI / hooks / 迁移这类「能改变规则本身」的文件，必须人来合。这条是整套自动化的安全底线。

---

*抓取时间：2026-12-19；数据来源：api.fxtwitter.com（FxTwitter 公开接口，返回 note tweet 全文）。*