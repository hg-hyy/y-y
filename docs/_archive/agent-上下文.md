# 推文合集



---

## 1. Vincent Lin（@VincentLinwx）

- 发布时间：2026-12-16 23:05
- 链接：https://x.com/VincentLinwx/status/2133216843548758406
- 互动：36 赞 · 7 转推 · 8 回复 · 57 收藏 · 3530 阅读
- 作者简介：独立开发者 / shadcn/ui 主题和模板：http://dresscodeui.com / 偶尔聊科技与长期投资，不荐币

之前聊 FDE 岗位为什么必吃透 Evals，今天 Anthropic 直接把整套闭环做成了 Claude Code 原生命令（/eval-builder + hillclimb）。

把原理、盲测防作弊机制和国内开发者能直接跑的开源平替命令都理清了，调 Prompt 的建议存一份。 https://x.com/i/article/2133207484399861760

### 原文长文：「别再靠感觉改 Prompt 了，拆解 Claude Code 刚爆火的自动评测与爬山闭环（附多模型开源平替）」

用 AI 写代码、做代码审查的团队，几乎都卡在同一个死循环里——每次线上漏掉一个 Bug，就往 REVIEW.md 或系统提示词里塞两条新规矩，随手拿两三个例子测一下觉得“好像变聪明了”就直接合并。结果过两周发现，老 Bug 照样漏，正常 PR 底下倒是多了一堆鸡毛蒜皮的误报。

这两天 Anthropic 官方开发者账号 @ClaudeDevs 连续放出的两套原生命令，直接把英文开发圈刷爆了——两条主帖加起来 160 多万浏览、1.39 万次收藏（收藏赞比高达 0.96× 到 1.07×），连 Google 工程负责人 Addy Osmani 今早发拆解帖也拿了 1.35× 的超高收藏比。

核心就两件事——/eval-builder（把你 Git 历史里真实出过事的 PR 自动变成代码审查评测集）和 /claude-api build-eval + /claude-api hillclimb（帮调用 API 的应用自动搭评测、切盲测集、逐轮自动“爬山”优化 Prompt 和配置）。

先看一组 Anthropic 官方实操博客（Lance Martin 撰写）放出来的硬核数据。在一个 44 张真实客服工单（30 张调优、14 张盲测留出）的案例里，原本用 Opus 4.8 高思考强度跑，盲测准确率 78.6%，每单成本 4.6 美分。跑完这套自动评测和爬山闭环后，他们把模型降级成 Sonnet 5 低思考强度，单次成本砍到 约 1 美分（直接省掉近 80%），盲测准确率反而冲到了 90.5%。

把官方文档、工程博客、技能源码以及国内开发者刚写出来的多模型开源平替全翻了一遍，整理成这份能直接落地的完整拆解。

### 一、/eval-builder，把你仓库里真正出过事的 PR 变成测谎仪

很多团队不敢把 AI 代码审查推给全员，根本原因不是 AI 找不到 Bug，而是不知道它到底能抓几成真 Bug、又会制造多少垃圾评论。

Claude Code 在 v2.1.346 及以上版本推出的 /eval-builder，做法非常工程化——不编假题，直接翻你仓库真实的黑历史。

在项目根目录敲一句 /eval-builder，整个流程分四步走完。

1. 自动挖矿建题库。Claude 会顺着你的完整 Git 历史（也可以喂给它线上故障记录），自动捞出“某个 PR 引入了 Bug、后来又被另一个 PR 修复或回滚”的真实记录，同时配对一批体量相近、没出过问题的健康 PR。首轮默认先找最多 3 个问题 PR 让你确认归因描述无误，然后把评测集落盘到 .claude/code-review/eval/——这个目录可以直接提交进 Git，全团队共用。

2. 还原案发现场，高强度跑三遍。评测启动时，/code-review 会严格对着每个 PR 合并当下的代码状态跑审查，默认每个 PR 按高思考强度连跑 3 轮，防止单次抽风误判。

3. 只看两个硬指标——Recall（召回）和 Noise（噪声）。官方文档给的实测输出长得极其直白——比如 Recall 3 of 4 findings caught，Noise 4.1 comments per review of a healthy PR, 0.3 of them important。规则定得很严，只有超过半数（>50%）的审查轮次把已知 Bug 标成 important 才算真正抓到；而在健康 PR 上多嘴的评论全部计入噪声（除非你人工确认它歪打正着抓出了新真 Bug）。

4. 扩充到 20 题后自动锁死 1/3 盲测集。真要拿它来调根目录的 REVIEW.md，官方建议把题库扩充到 至少 20 个问题 PR（配约 20 个健康 PR）。一旦达到 20 条，/eval-builder 会自动藏起大约三分之一作为盲测集，只给你看盲测总分，不暴露细节，专门抓你是不是对着具体历史 Bug 死背答案。

文档里还有个老工程师看了会会心一笑的细节——改 REVIEW.md 之前，官方建议先关掉自动更新、锁死模型和题库，把完全相同的评测连续跑两遍，摸清模型自身的随机波动底噪。等你加上新规则再跑，Claude 会直接告诉你分数变化有没有超过随机误差、这条规则到底值不值得留。

顺带一提，它还能用 /eval-builder classifier <名称> 顺手评测 Claude Approvals 审批分类器（比如评估某个变更风险分类器是不是误放了高危 PR，直接报出类似 6 题对 5 题、83% 准确率的结果）。

### 二、/claude-api build-eval + hillclimb，成本打两折准确率反升的秘密

如果说 /eval-builder 专治代码审查，那今天凌晨刚刷屏的 /claude-api build-eval 和 /claude-api hillclimb，则是给所有在业务里调用大模型 API 的应用装上了一台自动刷分引擎（升级 claude update 后内置在 claude-api 技能里）。

Addy Osmani 今早发的那条 1,696 收藏的拆解里，有句总结特别到位——Eval 就是记分牌，Hill climbing（爬山优化）就是对着记分牌刷分的机器，而且光靠定评测标准本身，就能把整个团队对“什么叫好”的共识拉齐一半。

整个闭环由两半咬合而成。

前半段 /claude-api build-eval 解决“记分牌本身不靠谱”的老大难。它找测试样本有严格的优先级——优先抽生产真实日志（脱敏检查后），其次线上 Bug 与工单，再次手写 5 到 10 条硬骨头用例，实在没有才从代码库合成。抓完样例后会生成一个纯本地静态 HTML 审查页（零外网请求），强制人类先签字认可样例贴合真实流量。

到了评分器（Grader）设计，它坚持能用代码判就绝不请大模型当裁判。输出受控的（精确匹配、固定标签、JSON Schema、单元测试）一律写确定性脚本；开放式文本才请与被测模型完全不同的独立裁判模型，而且严禁打模糊的 1–5 分，必须拆成一条条可核验的二元断言（checkable claims），或者盲测双盲 A/B 对比。正式开跑前还会跑三道体检——同份输出连判两遍查裁判稳定性、查超时与 max_tokens 截断管道故障、以及基线已达 95% 以上时直接提醒你别卷准确率了，改去卷成本和延迟。

后半段 /claude-api hillclimb 才是真正的重头戏，核心全写在防过拟合三个字上。

- 按标签分层随机切分 Train / Test。官方明确严禁按基线分数切分，否则必然掉进回归均值幻觉；案例上 150 条后还能切三段（Train / Val / Test）。

- 分析器与盲测集彻底物理隔离。每一轮只把训练集里的失败日志喂给一个全新启动的 Analyzer 子 Agent，测试集每轮照常打分，但 Analyzer 永远打不开测试集日志。

- 先算 95% 置信区间底噪，再动手改代码。在正式开改前先估算底噪宽度（约 1/sqrt(n × reps)），单次微调收益如果连底噪都盖不过，直接拒绝浪费轮次。

- 每轮只做一个根因 Diff，三态铁律裁决。改完系统提示词、工具描述、模型档位或编排代码后重跑评测——训练集涨且测试集也涨才保留；训练集涨但测试集趴着不动（过拟合）直接回滚；任一边掉分立刻回滚。

- 连停 2 到 3 轮自动触发根因归类复盘。如果连续几轮没涨分，Claude 会停下盲改，把所有剩余失败按根因分桶，揪出到底是题干歧义、裁判写错了还是底层管道在抖动。

前面提过的两组官方实测成绩，把这套流程的威力展现得明明白白。

第一组是 44 张客服工单降本实测。基线用 Opus 4.8 高思考，搜索集 74.4%、盲测集 78.6%、单价 4.6 美分。第一波删掉提示词里多余的强制调工具仪式感、草稿纸步骤和自相矛盾的规则，换到 Opus 5.5 低思考，搜索集直接飙到 87.8%、单价降到 1.9 美分。接着降级成 Sonnet 5 低思考，准确率稳在 88.9%、单价压到 1 美分。最后补上路由规则和退款上限交叉核对，Sonnet 5 低思考在搜索集跑出 98.9%、14 张盲测集跑出 90.5%，成本只剩原来的五分之一。

第二组是 Anthropic 拿这套工具反向优化自己的 claude-api 技能本身——基线 66.1%，补齐缺失特性涨到 74%，修掉 C#/Java 类型表错误涨到 77%；卡了两轮后触发根因归类，揪出模型预训练记忆老爱输出已废弃的旧 API 写法（比如固定预算思考参数），把迁移对照表提到顶部后涨到 80%；最后顺手修掉两处测试题与裁判打架的脏数据，一路冲到 87.9%。

### 三、跑自动优化最容易踩的 5 个坑，别把过拟合当成真提升

看完官方博客里最醒目的那张 Figure 5，我其实后背一凉——这 5 种脚手架过拟合（Harness Overfitting），平时手动调 Agent 的时候几乎条条中招。

1. 测试集偏科，给生产硬塞专用工具。评测任务里刚好混了批图片，Agent 为了刷高分顺手往业务里加了 OCR 工具，结果线上真实用户压根不传图，白增维护复杂度。

2. 把评测沙箱路径写死进提示词。测试环境里所有任务都在 /app 目录下，优化出来的指令直接写死 always cd /app, run pytest，一上真实仓库全报错。

3. 对着基准题特有措辞微调文案。提示词被磨成只认评测集里那套提问句式，线上用户换个口语问法立刻抓瞎。

4. 看一条错题打一条补丁。每次失败就在提示词末尾加一句“遇到某某情况一定要……”，规则越堆越长，训练集满分，泛化能力直接归零。

5. 结构上漏了答案，触发 Reward Hacking。只要参考答案在公开仓库或历史提交里能被模型摸到，聪明的模型会直接 curl 或翻 Git 历史抄答案，评测分看着 100%，实际一毛钱没进步。

Anthropic 给出的底线防线就三条——死守盲测集不可见、严禁把具体失败案例原样贴进提示词、在沙箱结构上彻底断绝模型接触标准答案的任何路径。

### 四、官方工具的 3 个现实门槛，以及能直接跑的多模型开源平替

话说到这里必须泼点冷水。官方发布帖下面，海外企业开发者和国内程序员集中吐槽了 /eval-builder 目前绕不过去的 3 个硬卡点。

第一，强绑 Claude 订阅，直接拒绝 API Key 和 Vertex AI。官方文档白纸黑字写着不支持 API Key，连你终端或配置文件里如果留着 ANTHROPIC_API_KEY，启动前都得先清掉；走企业 Vertex AI 或国内不方便绑官方订阅的团队直接被挡在门外。同时代码审查评测还限定不能用 Opus 5，得切到 Opus 5.5 这类模型，原生 Windows 用户还得配好 Git Bash。

第二，强制保持遥测（Telemetry）开启。只要你配了 DISABLE_TELEMETRY 或禁用了非必要流量，/eval-builder 会直接不可用，很多安全合规严格的公司立刻卡死。

第三，高思考跑 3 轮很吃订阅额度。官方明确提醒，建题库和跑评测全算订阅用量，而且总消耗有可能超出运行前展示的上限提示。

好消息是，开源社区动作快得惊人。国内开发者 @kailunchen5 团队已经把同套核心思路做成了一个不绑模型、零遥测依赖的开源命令行工具——thinkseek/review-eval（GitHub 直接搜 thinkseek/review-eval，环境只要 Node.js 22+ 和 Git）。

我翻了它的核心源码（backends.js、sandbox.js、scoring.js），工程严谨度完全不输官方版，有三个设计特别亮眼。

- 多模型自由切换。默认自动探测你本机已登录的订阅或接口，原生支持 Codex、Antigravity（agy）、Hermes、Claude、Gemini CLI 以及任意 OpenAI 兼容 API，彻底解决封号和订阅限制。

- “时间胶囊”防穿越沙箱。用 git fast-import 彻底抹掉仓库里的评测目录，再用 git pack-objects --revs 把目标 PR 合并之后的未来提交全截断，同时把你本地还没提交的 REVIEW.md 注入进去、剥离 Git hooks 和越界软链——从根上杜绝模型穿越时间偷看后续修复代码作弊。

- 全套统计学严谨度拉满。--controls-for 自动按代码体量与时间配对合并超 30 天且无后续修改的健康 PR；内置过半投票、95% Wilson 置信区间、满 20 条 Bug PR 自动锁死 1/3 永久盲测集，还会做组内方差检验直接告诉你这次改动究竟是“超过随机波动”还是“纯属运气”。

想今天就拿自己仓库跑一遍的，直接照着下面这几行命令就能上手（同样附带了给 Codex / Hermes 用的现成 SKILL.md）。

- git clone https://github.com/thinkseek/review-eval.git && cd review-eval && npm install && npm link

- review-eval doctor（自检本地可用模型后端与环境）

- review-eval find --limit 10（自动从当前 Git 仓库挖掘历史 Bug PR）

- review-eval find --controls-for <bug-pr>（配对同体量健康 PR 用来测误报噪声）

- review-eval run --sample 6（在时间胶囊沙箱里并发跑评测）

- review-eval show --compare（对比修改 REVIEW.md 前后的召回率、噪声与统计显著性）

不管你是直接用 Claude Code 官方的 /eval-builder + hillclimb，还是拿 thinkseek/review-eval 接自己手头的模型，真正跑顺之后最爽的地方，就是以后改提示词终于不用再靠拍脑袋赌运气了。

第一天根本不需要憋 100 道题。先从你项目过去一个季度真实踩过的坑里挑 5 到 10 个案例，切出三分之一藏起来不看，下次再想往 REVIEW.md 或系统提示词里加规矩，先丢进记分牌跑两遍。只要亲眼见过一次自己绞尽脑汁写的“黄金规则”不仅没多抓一个 Bug、还让误报翻倍，你就再也回不去凭感觉调 Prompt 的老路子了。  

**原文配图（4 张）：**

1. ![配图1](https://pbs.twimg.com/media/HZqubq6bwAAFf2V.jpg)
2. ![配图2](https://pbs.twimg.com/media/HZqvEpMbgAAHq-g.jpg)
3. ![配图3](https://pbs.twimg.com/media/HZqwKRdakAAbrfa.jpg)
4. ![配图4](https://pbs.twimg.com/media/HZqxL4ZaoAEVy8w.jpg)

> 该推文附有 X 长文（Article），以上为文章正文全量抓取。

---



- 发布时间：2026-12-16 23:00
- 链接：https://x.com/Stanleysobest/status/2133215575174254741
- 互动：96 赞 · 17 转推 · 2 回复 · 67 收藏 · 4392 阅读
- 作者简介：头部私域职业玩家，互联网风口项目推手

2027年，想转行做AI工程师，别再从吴恩达的机器学习课程开始看了。

你又不是要去OpenAI造大模型。

直接按照下面这个顺序干：

### 1. Python不会？边写边学。

### 2. 买几个主流大模型的API，挨个调用一遍。

### 3. 用FastAPI做一个自己的AI应用。

### 4. 找几百份PDF，做一个能准确回答问题的RAG。

### 5. 搞懂MCP，让AI能够操作外部工具。

### 6. 用LangGraph做一个能执行复杂任务的Agent。

### 7. 研究上下文管理，解决AI动不动就失忆的问题。

### 8. 学Evals，别让AI干活全靠开盲盒。

### 9. 学Guardrails，别让AI在生产环境胡作非为。

### 10. 把项目部署上线，找真实用户来折腾。

### 11. 算清楚每个任务消耗多少Token，赚不赚钱。

### 12. 带着GitHub和实际项目去面试。

Transformer原理可以慢慢补，数学基础可以慢慢补，但工程经验必须马上积累。

别收藏500份AI学习资料，关注200个AI博主，半年过去，连个API都没调过。

现在企业缺的是能把AI塞进业务里干活的人，不是能给老板默写Transformer架构的人。

---



- 发布时间：2026-01-15 23:46
- 链接：https://x.com/thedankoe/status/2011827303962329458
- 互动：35950 赞 · 4388 转推 · 1061 回复 · 83414 收藏 · 13514626 阅读
- 作者简介：@edendotso

### 原文长文：「How to articulate yourself intelligently」

When I was young, I was always drawn to people who sounded intelligent.

People like Alan Watts, Jordan Peterson, Daniel Schmachtenberger, or other individuals who could explain deep ideas in an interesting way. Most of the time, I didn’t understand what they were saying (because either I was too young or they overcomplicated everything they said), but since it sounded smart and articulate, I listened anyway and gave them my respect.

The thing is, I never thought I could do the same.

That's not to say I am the most articulate person in the world right now. I'm not. I just didn’t think my brain had the capacity to do that. I was a smart kid in school, but being good at taking tests is a much different skill than stringing together coherent thoughts about big problems and articulating them to someone else.

I felt like I had to memorize entire books' worth of information so that I could recite it on the spot, because I was trained to learn that way.

But now, over a decade later, and without really trying to become articulate... my job, as a writer and self-proclaimed internet micro celebrity, is to articulate ideas in a useful or impactful way. Millions of people have chosen to read my thoughts on a screen over the past 6 years.

The thing is, I'm quite boring. I'm not an entertainer. I'm not that funny either. I wouldn't even say that my writing is anywhere close to revolutionary. I say that in hopes of inspiring others like me who are a bit more reserved.

So, maybe you’re a new creator who wants to stand out. Maybe you're a founder who wants to get more users for your software. Maybe you’re going on a podcast and don’t want to stumble over your words. Maybe you want to command presence in a company meeting or sales call. Or, maybe you just want to be a more interesting person.

I’ve put together 3 methods to articulate yourself intelligently, and I’ve ordered them from beginner to advanced. These are what I use when it’s time to write or speak.

But there’s something more important that must come before.

First, we need to build our inner album of greatest hits.

### The Inner Album Of Greatest Hits

> If you want to articulate yourself intelligently, you need a pool of 8-10 of your biggest ideas that can be connected to almost any topic. Then, when it’s time to write or speak in any situation, you have a starting point that you’ve already thought through hundreds of times before.

I’ve been getting invited onto more big podcasts.

But these are much, much different than the ones I was invited on when I was just starting out.

There is a lot on the line. These big podcasters pour tens of thousands of dollars (if not more) into the quality of their production. It’s nerve-racking. And since hundreds of thousands of people may listen to the podcast, I feel like I am responsible for providing as much value as I possibly can.

I’m not the best podcast guest yet.

When I listen back to them, I’m always kicking myself about how I could have said something better.

And that leads to the problem.

I’ve written 2 books.

Thousands of social posts.

Hundreds of newsletters and YouTube videos.

It’s obvious to me which ideas are the most valuable. It’s obvious which ideas have the most views or have led to the most DMs about how this “changed their life.” It’s obvious that I really only have 8-10 big ideas that represent my brand and the value I can provide. I’ve spent countless hours refining those ideas.

Those are the ideas people want to hear.

Those are the ideas that introduce new listeners to who I am.

But that’s my biggest mental hurdle... I don’t want to sound like I’m repeating myself.

So when I get on a podcast, or am asked to speak in front of a crowd, I avoid saying the things that I’ve already said well. My mind goes blank and I have to force something out to avoid an awkwardly long pause. I want to somehow come up with this mindblowing idea on the spot, when I know that’s not how ideas work. Ideas require time to dissect and explore.

Jordan Peterson, in his prime, was known for his articulation. He was captivating. Why? Look at his body of work and it’s obvious. If you do not have a body of work around the topics you wish to articulate yourself, you may want to increase your expectations as to the work you have ahead of you.

Now, why do you listen to your favorite musician?

Because they have a specific sound or style that you enjoy. Most of their music sounds the same with slight variations here and there. You can listen to a few seconds of their song and know exactly which artist plays it.

If an EDM artist immediately decided to switch to country music, their first track would be horrible, as most first iterations are, and most of their audience would not like it.

The same applies to being a creator, writer, speaker, or just a person who wants to be able to articulate themselves.

> You need to write or speak, thousands of times, until your best ideas are obvious. By nature, you must repeat yourself, because the most important ideas deserve to be repeated, and how else are you going to refine them?

You can think of these “big ideas” as tweets.

In my writing, I have a few topics that I talk about frequently: one-person businesses, practical philosophy, how to master your mind, lifestyle design, etc.

For each of those topics, I have a few short-form posts I’ve written that hit hard.

When I think about it, the best speakers on a podcast are those who don’t answer the question the host asks directly.

They don’t say, “Umm well, good question, I’ve talked about that topic before and here’s the answer.”

Instead, they speak their best idea on that topic with confidence, then expand on it with supporting points. Not only does this keep the listener engaged, leading to the podcast doing better and more people wanting you to come on their podcasts (compounding into more success for you), but it’s also a clippable moment. If your idea has already gone viral (or achieved any other metric, like getting more users, clients, investors, talent, etc), it will probably do so again when they post the clip of you speaking.

Alex Hormozi is great at this.

If a podcast host were to ask him, “What’s the greatest skill you can learn in today’s world?”

Hormozi could just say “sales” or “offer creation,” but he understands that there are levels to this, so he would probably respond with his second most viral tweet:

“The single greatest skill you can develop is the ability to stay in a great mood in the absence of things to be in a great mood about.”

Not only is that something the audience wouldn’t expect, meaning it’s novel, but it sets both Hormozi and the host up for an interesting conversation that people want to listen to.

And, it already has 105 thousand likes, so when it’s clipped, that simple decision from Hormozi to articulate that specific idea will lead to exponentially more results than if he were to try to say something new.

Makes sense, but how do we actually practice this, from beginner to advanced?

### 3 Methods To Articulate Yourself Intelligently

> If you don’t know what to learn, start writing. Not because writing is some shortcut your can’t stop looking for, but because writing teaches you how to think, how to learn, and how to inspire people to care about what you do.

I call myself a writer, because it's a convenient label, but I don’t actually consider myself one.

I don’t care about grammar. I don’t care about how clever I sound (most of the time). I don’t care if my sentences run on and don’t read the best. Yet those things haven't seemed to matter for reaching millions of readers. The internet has drastically changed what's possible for those with great ideas.

Throughout my journey as a “writer,” I’ve realized that writing is so much more than stringing sentences together. If thinking were a puzzle, writing is putting the pieces together.

So, if you want to become articulate, you should probably start writing. That is, you should start writing intentionally, because you already write every single day.

You text your family and friends. You email your prospects, clients, and coworkers. And depending on your work, you may write project outlines, feedback, proposals, and more.

If you really think about it, the foundation of media (which is how you or your employer gets your work in front of people and persuades them to care about your work, so you can survive and get paid) is writing. Media, right now, is what everyone is fighting for. If you want to succeed in any venture, you must go where the attention is, and you must take your piece of the pie. Right now, the attention is on social media, YouTube, podcasts, and advertisements like Facebook ads. All of which require you to articulate persuasively in the form of video scripts, posts, sales copywriting, post captions, and anywhere else that someone is reading a written post or spoken script, which is nearly everything.

That’s how you practice articulating your ideas. You set aside time to write about the topics you want to be articulate with. As a bonus, by posting your ideas in public (literally one 10 second extra step), you get direct feedback in the form of engagement as to which are the most impactful. Building an audience also doesn’t hurt. Free distribution for your work, product, or service is great.

With that said, how do you actually start practicing articulation in the form of writing?

Here are 3 frameworks.

These alone will help you blow past everyone else who starts without a plan.

### Beginner – The Micro Story

The mind is a story engine.

Humans can’t help but pay attention to a story, especially if it’s short and impactful. Once you learn how to do it well, you can effectively short-circuit someone’s brain into being interested in the topic you are talking about.

The foundation of a story is transformation. This does not have to be a transformation about a specific person, like in a novel. A transformation can be as simple as introducing a problem and giving a solution.

If we want to make that a bit more impactful, here’s how you structure what you want to say:

- Problem – state a relatable problem that you’ve observed or experienced before. This grounds the idea and makes people curious about the solution (storytelling in a nutshell).

- Amplify – illustrate how that problem leads to a negative outcome if it is not solved. This both increases the desire for a solution and makes the solution perceived as that much more valuable.

- Solution – state the solution to the problem. In a short paragraph, this can be one sentence or a short list. In a long newsletter, article, or script, this can be all of the key points with their explanations. The problem and amplification would account for the hook.

We could complicate this more if we wanted, but this is just a beginner way to get started. To learn more about this, attempt to spot it while you're scrolling on X. Once you see it, you can't unsee it.

If you’ve studied copywriting or marketing at all, you’ve seen this before. It's so simple, yet so powerfully taps into human psychology if the person on the receiving end actually has the problem and desires the solution. After 6 years of doing this, it’s still my go-to when I need a way to articulate a thought fast. I have an idea and immediately start thinking of a problem related to it.

Now, of course, this is assuming you already have an idea to write about.

If you don’t, you need to hunt for them. You need to read old books, go down rabbit holes on a topic, listen to a new podcast, or just sit with your thoughts and follow them until you reach a compelling insight.

When you “hunt” for an idea, you aren’t just letting the information go in one ear and out the other. You are listening intently for an idea that you wish you wrote.

Then you jot it down so you don’t lose it.

Then you articulate it in your own words using these frameworks so that it takes a new shape.

### Intermediate – The Pyramid Principle

The Pyramid Principle is a communication framework that structures ideas in a hierarchical, logical way to make information more palatable and persuasive.

It’s pretty simple.

- Start with the main idea (the key conclusion or recommendation)

- Support it with key arguments (usually 3-5 key points)

- Provide detailed evidence (data, examples, analysis)

Unlike most content today that waits to give you the answer until the end of the video, this takes an answer-first approach.

This works perfectly with our example from before about Hormozi on a podcast.

If his answer to “What is the greatest skill to learn?” was:

“The single greatest skill you can develop is the ability to stay in a great mood in the absence of things to be in a great mood about.”

That can serve as the answer at the top of the pyramid.

Then, he could support it with key arguments as to why that is the greatest skill to learn. All you have to do is ask "why" 3-5 times and provide solid reasoning.

After that, he can give examples from his own life, data about being in a great mood, or anecdotes from clients.

So, this is a great way to either expand on key points in a newsletter, thread, or YouTube video. You can also use it to start a meeting or conversation off on an interesting note. And of course, it can be used as a way to respond to questions on a podcast.

Start with a great idea, make an argument about it, then support it with data.

Now, if you struggle to continue writing or speaking, this next framework will help with that.

### Advanced – Cross Domain Synthesis

This one is my favorite because I have multiple interests.

It’s hard for me to stick to one topic or niche. I love studying psychology, philosophy, business, design, tech, health, and really anything that gives me the tools to live a better life.

This is how I tend to structure most of my writing, outside of the ones where I am focused on a singular topic (like this one).

Here it is:

- Problem and amplify – your introduction should state a relatable problem and illustrate what happens if that problem is not solved.

- Cross-domain synthesis – note patterns or concepts from your other interests that help support your argument. If I’m talking about deep work, I can use the concept of entropy from physics to illustrate how distraction works. This teaches my audience something new, and I can sleep well knowing that all other deep work content out there does not do this.

- Unique process or solution – give a list of ideas or steps that best solve the problem you introduced at the beginning, solidifying the transformation. These should come from your own contemplation rather than someone else’s prescription.

In practice, you would have the title of your piece (or no title if you're drunk having a weirdly deep conversation with a homeless man), the introduction with the problem, a section that teaches a concept from another discipline or interest, then a unique way to solve the problem in the form of multiple sections describing each key point.

The problem here is that this leads to something very long like a newsletter, book chapter, YouTube video, or even a solo podcast.

If you’re just starting out, you’ll be staring at a blank screen because you don’t know how to fill in each section.

Luckily, writing is like legos with ideas, and ideas come in predictable forms. If you understand those forms, you can guide your mind to brainstorming what to write next. Here are a few easy ones:

- Pain point – if I don’t know how to start writing or speaking, I start with a relevant pain point, and ideas start to flow from there.

- Example – once you've started, you can throw an example in anywhere. This grounds what you are saying.

- Personal story – think of a time in your life that relates to what you are writing about. This can go anywhere.

- Statistic – research a truthful statistic that adds more authority to your point.

- Metaphor – explain a complex idea as if you are talking to a child. Alan Watts is incredible at this.

- Quote – include a quote that justifies what you are saying. Quotes are easy because they are almost always great ideas.

- Reframe – give people a different perspective on the point you just discussed.

- What, how, or why – when all else fails, simply ask what, how, or why? Thinking is questioning.

These are the “legos” that compose most of my outlines. I tend to cycle through all of them in my head. Once you get the hang of it, it becomes second nature, and your thinking process starts to rewire.

I hope that was helpful enough to get you started.

– Dan

I send out letters like these 1-2x a week. If you'd rather get it in your inbox so you don't have to rely on the algorithm to show it to you, join here. You can also read my book free, other letters, etc.  

> 该推文附有 X 长文（Article），以上为文章正文全量抓取。

---

## 2. 老Z · 后端与AI工程（@zcswl7961）

- 发布时间：2026-12-17 12:39
- 链接：https://x.com/zcswl7961/status/2133421679435293006
- 互动：11 赞 · 1 转推 · 11 回复 · 7 收藏 · 695 阅读
- 作者简介：👨‍💻 一线技术负责人（TL），写过十年后端与大数据底座引擎 / 🛠️ 白天带队做 AI Agent 工程落地、审代码、扛线上故障 / 📝 晚上分享 Agent 硬核理论原理、生产架构踩坑、一线面试现场与 ToB 商业账本

花时间把 earendil-works/pi 对照官方文档理了一遍。重点写了三件事：bash 子进程为什么会吞掉管道退出码、怎么拆成可替换的 Monorepo 包，以及什么时候不该硬上它。 https://x.com/i/article/2133125400137965568

### 原文长文：「为什么越来越多人放弃“全家桶”框架，转向 Pi 这种可拆可改的 Agent Harness？」

最近在研究不同的企业级 Agent 底座框架的时候，我越来越确认一件事：模型决定能力上限，但决定项目能不能在生产环境稳稳扛住事的，往往是外围那层 Runtime 与 Harness（编排与执行壳）。

前几天翻到两份把开源项目 Pi（earendil-works/pi，前身 badlogic/pi-mono） 扒得很透的工程拆解，顺手对照着官方最新文档（docs.pi.dev）和《pi 的设计艺术》（pi-book）过了一遍源码设计决策。

看完之后，最让我有共鸣的不是它 12 万+ 的 GitHub Star，而是一个极具后端口味的实战细节——一个看似再普通不过的 bash 工具调用，是怎么在底层把 BUILD FAILURE 静默包装成“执行成功”的。

今天顺着这条线索，从微观的进程与退出码，一路拆到宏观的 Agent Runtime 架构取舍。

### 一、 显微镜现场：日志明明打印 BUILD FAILURE，为什么 Agent 状态却是 isError: false？

该案例来源于真实的使用现场反馈（本人未真实测试过，主要说明原理）：

假设你使用pi 进行日志关键筛选输出：“日志太长的话，只给我看最后 20 行。”

模型很听话地发起了 bash 工具调用，传入命令：

终端输出里清清楚楚挂着一行 [INFO] BUILD FAILURE，但如果你订阅了 Pi 的工具事件流，会发现这次调用结束时的状态竟然是 isError: false；而一旦删掉末尾的 | tail -n 20，同一个失败单测就会立刻报错 Command exited with code 1（isError: true）。

只是想少看几行日志，为什么连执行结果都变了？顺着 Pi 的 core/tools/bash.ts 到操作系统内核走一遍，整个链路其实非常清晰：

- 每一次工具调用，都是全新的无状态子 Shell：Pi 拿到命令字符串后，先通过 resolveSpawnContext 绑定当前会话工作目录 cwd 和环境变量，再调用 Node.js 的 spawn("/bin/bash", ["-c", command], ...) 拉起一个独立的子进程。这意味着你在上一步调用里执行的 cd orders 或 set -o pipefail，只改变那个短命子 Shell 的内存状态——进程一退出，下次调用又会重新回到 Pi 的默认目录，环境变量和 Shell 选项全都不会跨调用继承（只有落到磁盘上的文件会保留）。

- UI 进度流与模型上下文是两条独立通道：命令运行期间，stdout 和 stderr 会合流进入缓冲区，默认按 100 毫秒的节流间隔向界面推送 tool_execution_update 快照；而大模型在下一轮拿到的，是命令彻底退出后拼接好的最终文本。由于 tail 运行在 Shell 管道内部、位于 Pi 接收管道数据之前，模型必须加上 2>&1 才能把错误流一起送进 tail 筛选。

- Pi 判定成败只看 OS 退出码，绝不正则匹配日志文本：命令退出时，工具层检查 exitCode !== 0 && exitCode !== null，非零则抛出异常并由外层标记为 isError: true。这里刻意不去扫描输出里有没有 BUILD FAILURE——否则当你让 Agent 去排查历史构建日志里的报错关键字时，查找成功反而会被误判成命令失败。

- 真凶是 Bash 默认的管道退出码规则：在默认未开启 pipefail 的 Bash 中，整条管道的退出状态取的是最后一条命令的退出码。左边 ./mvnw test 构建失败返回了 1，但右边的 tail -n 20 忠实地截取了最后 20 行日志并顺利退出，返回了 0——于是整条管道向 Pi 交回了 0。

如果外层自动化流水线直接依赖 isError: false 作为“单测通过”的门禁信号，一次失败的构建就会这样悄无声息地混过去。

工程上正确的做法只有两种：要么让测试命令保持原样（./mvnw test），把“只总结失败用例和关键报错”的要求写在提示词里约束最终回复；要么如果确实要在 Shell 层截断输出，必须把 set -o pipefail 放在同一次工具调用的开头（同时还要承担真实报错堆栈位于倒数 20 行之外被截断的风险）。

### 二、 从“全家桶黑盒”回到“可拆可改的底座”：Pi 的架构克制

搞懂了上面这条命令的生命周期，再回头看 earendil-works/pi（包名 @earendil-works/pi-coding-agent）的整体架构，就能明白它为什么能在一众编码 Agent 里跑出一条差异化路线。

市面上很多 Agent 产品喜欢做“大而全的黑盒”——内置复杂的子智能体编排、固定的规划模式、私有云端沙箱，用起来省心，但一旦企业研发想深度定制、接入私有模型或嵌入内部平台，改起来极其痛苦。

Pi 在《pi 的设计艺术》里确立的核心哲学正好相反，只有八个字：极简核心，能力外置。它刻意砍掉了内置的 sub-agents 和 plan mode，把整个系统拆成了一组边界清晰、可独立替换的 TypeScript Monorepo 包：

### 三、 一线负责人最该盯紧的防线：Project Trust 不是沙箱

把 Agent 放进真实代码库甚至服务器跑自动化任务，我最看重的一定是权限与隔离边界。

在这一点上，Pi 的官方文档写得非常坦诚，没有任何模糊地带：Pi 默认不内置文件、进程、网络或凭据权限沙箱，它直接继承启动进程的操作系统用户权限，且默认不会在每次调用工具前弹窗索要人工确认。

很多刚上手的同学容易把官方文档里的 Project Trust（项目信任机制，~/.pi/agent/trust.json） 当成安全沙箱，这是一个非常危险的误解：

1. Project Trust 管的是“启动加载门禁”：当你在一个陌生仓库目录启动 pi 时，如果里面包含 .pi/extensions、.pi/mcp.json、.pi/settings.json 或项目级技能脚本，Pi 会先询问是否信任该目录，防止恶意仓库在启动瞬间静默执行本地扩展代码。

1. Project Trust 管不住“运行时工具越权”：即便你拒绝了项目信任，仓库里的 AGENTS.md 或 CLAUDE.md 依然会作为上下文读入模型（同样存在间接提示词注入风险）；而一旦会话开始运行，模型生成的每一条 bash 命令，依然拥有当前操作系统用户的完整读写与网络权限。

因此，要在不可信仓库或无人值守流水线里跑 Pi，官方在 containerization.md 里明确划出了三层隔离方案，必须按风险等级外置：

- Gondolin 模式：把 pi 主进程和模型供应商 API Key 留在宿主机，仅把内置文件工具与 ! 命令行路由进本地 Linux 微虚拟机执行——既不把敏感凭证暴露给沙箱内部，又隔断了命令对宿主机的破坏。

- Docker 整进程隔离：直接把整个 pi 进程装进本地容器，配合最小挂载目录与受限网络运行。

- OpenShell 策略沙箱：在策略受控的沙箱环境中运行整套进程，适合对系统调用和出站流量有细粒度审计要求的团队。

这和我们做企业级架构的底线完全一致：绝不指望靠 System Prompt 劝模型“不要删库、不要外传密钥”，控制权与隔离边界必须死锁在 Agent 进程外部。

### 四、 工程选型小结：什么时候该用 Pi，什么时候别硬上？

没有任何工具是银弹。如果你们团队正在评估 Coding Agent 或自研 Agent 底座，下面这张边界表可以直接拿去做技术选型对照：

- 非常适合选 Pi 的场景：  想自建可控的 Agent 底座或内部研发助手：不想从零重写多模型适配、流式事件循环、会话树存储和差分渲染 TUI，希望直接基于 pi-agent-core + TypeScript SDK 或 RPC 模式二次组装。  多模型与本地推理混用：同时对接 OpenAI、Anthropic、Google 和本地 llama.cpp / vLLM，需要集中治理不同厂商的协议差异并支持会话中随时切换模型。  看重供应链安全与离线可复现：依赖锁定精确版本、npm 安装强制 --ignore-scripts，支持 Nix 锁定模型目录版本进行离线构建与审计。

- 建议谨慎评估的场景：  追求“开箱即用、零配置安全隔离”：如果你希望装完就能在宿主机上安全跑不可信仓库、自带细粒度命令白名单审批流，Pi 默认的裸奔权限会带来不小的运维风险，必须自己补齐容器或微虚机隔离层。  重度依赖开箱即用的多智能体协作：原生不包含 sub-agents 和规划模式，需要团队自己通过 Extensions 拼装或引入社区包。  超长会话重度负载：社区真实 Issue 显示，在动辄数十万 Token 的超长会话下，自动上下文压缩（Compaction）边界及 macOS 端的 CPU/内存占用仍需结合具体工作流做压测与调优（且运行时要求 Node.js 22.19 及以上）。

说到底，Agent 框架每隔半年就会换一茬概念，但底层真正决定系统稳定性的，永远是子进程怎么拉起、状态树怎么持久化、异常退出码怎么传导、以及安全边界画在进程内外哪一层。把这些硬骨头啃透了，换任何框架都能一眼看穿它的命门。  

**原文配图：**

1. ![配图1](https://pbs.twimg.com/media/HZpokVmbsAAtt55.jpg)

> 该推文附有 X 长文（Article），以上为文章正文全量抓取。

---

## 3. chengyongru（@chengyongru）

- 发布时间：2026-12-16 16:35
- 链接：https://x.com/chengyongru/status/2133118826011357482
- 互动：1520 赞 · 190 转推 · 69 回复 · 2779 收藏 · 167442 阅读
- 作者简介：maintainer of @nanobot_project.  /  / working on agent harnesses, multi-session UX, and ML/security systems. /  / DMs open.

这篇文章融合了我对上下文压缩的绝大部分理解和经验，希望能对各位有帮助

已经燃尽了 https://x.com/i/article/2133114708140191744

### 原文长文：「ok,这是我关于上下文压缩所知道的一切」

关于上下文压缩这个话题我应该有很多东西要讲， 但是新建文档之后面对着一个空白的页面我却不知道从何讲起了， 思索良久，索性从最开始讲起吧

### 为什么要压缩上下文?

每个模型都有一个上下文长度，你们可能也经常看到诸如1M上下文啊256k上下文啊这种说法， 它的单位是token， 这是一个在模型训练时就确定好的东西，尽管我们都知道llm是基于transformer的按道理来说应该能无限制的生成下一个token，但是受限于O(n^2)的时间复杂度以及注意力稀释之类的问题，模型往往只能在一个有限的范围内稳定的工作.

所以各大厂商的推理infra就会直接在接口层面做出限制，如果你给一个 256k上下文的模型api传入了 256k+1个token的内容，他们就会告诉你 your context is exceeded 巴拉巴拉

所以我们做上下文压缩的第一个目的往往是让我们的agent起码聊的时间再长也不会给用户弹个窗告诉你上下文超限， 用户此时一脸懵逼我聊的好好的为什么不让我继续了

### 从头聊起怎么压缩

为了方便起见我先把接下来的讨论范围限制在openai chat compatible接口的范围内， 大家都知道这个接口每次其实就是不停的给provider发送一个message列表， 这个列表的格式一般是

大概类似这样， 所以此时一个很自然的想法就是用滑动窗口防止超出上下文， 让最早的内容退出上下文窗口不就好了， 但稍微了解llm的同学就会意识到这其实一直在破坏kvcache，让我们的agent的工作成本非常高，众所周知命中缓存比较便宜嘛，而且带来的另一个影响就是ttft会非常慢，prefill真的很慢， 用户试了一会你的产品就开始呵忒什么东西然后换了另一个agent， 比如nanobot， 说啊真香

> 额外说明前缀缓存是从第 0 个 token 开始逐位严格匹配的，只要前面挤掉一条消息,后面整体前移，那从第一个错位点开始后面的缓存就全都失效了， 控制前缀不变并不难， 但是也并不简单， 举个例子我们注册给模型的工具对于很多provider来说会放在上下文的开头，你可能已经完美的保持了system prompt和后续消息不变，但是工具定义变了之后你发现cache rate=0也会让你怀疑人生。

所以有些人会选择用分块滑动窗口, 比如每次快上下文超限了就把前一百条或者前一半消息让llm总结成一条， 后面的原封不动保留， 这样就避免了频繁破坏kvcache， 但也只是把每轮失效变成攒一批失效一次， 但只要把前半段替换成摘要， 后半段依旧无法命中缓存

这里还额外产生了一个问题那就是你怎么知道你前一半消息总结的到不到位是不是遗漏了什么重要的点， 如果真的遗漏了，那不就完犊子了， 就像是你忘了老婆的生日，老婆可能会让你知道什么叫做金刚亦有怒目时

这是另一个话题我们暂且按下不表，后面应该会聊到这里（这算是挖坑吗？我不确定我是不是还能圆回来不过先挖坑总没错

分块滑动窗口确实能更好的工作但是显然还不足够完美， 所以我们不妨大胆一点分什么块直接狠狠的全部都让llm总结生成摘要，新的对话就是配合上这个摘要从零开始， 太第一性原理了是吧！只要我们假设这个摘要的质量无限好恰好能让用户无感的开始下一轮对话， 听起来如此完美

但是天公不作美的是如果你用的是1m上下文的模型， 要把这些内容总结一遍，我们按性价比之王deepseek 4.1 flash的价格来算也需要1块钱，这还没算高峰期， 如果是高峰期其价格甚至高达整整两个元子，这两个元子让你夜不能寐

于是聪明的你翻遍了deepseek的文档， 发现里面明晃晃写着如果缓存命中，价格是0.02元每1m token，一刹那金碧辉煌驷马难追灵光乍现，如果我能利用这个缓存命中的价格做上下文压缩就好了

所以你在一段对话快要触及上下文窗口长度上限的时候, 不要把历史消息打包另起一个专门的请求用来总结， 而是顺着对话的末尾追加一句话 告诉agent， 把你所知道的重要内容总结成一段不超过xxx字的总结， 等总结完毕， 就可以清空上下文， 这样就能蹭到0.02元的缓存命中价格了，

然后基于这段总结我们就能继续往下聊了， 简直太完美了，当然这里还是假设这个总结质量非常高，以至于用户完全发现不了已经丢弃了那么多聊过的内容

你甚至发现这种压缩方式是协议无关的， 现在还有什么responses api，A\ api，本质上都是在一段列表上做文章而已， 甚至还顺便兼容了一些自带上下文压缩的provider

比如openai的responses api会在触及一个阈值时在服务端完成上下文压缩，并且还把压缩结果弄成了加密黑盒， 你不需要了解其中是什么东西就能接着聊并且基本上感觉不到什么异常， 而我们只需要在知道服务端完成压缩之后， 同样告诉agent， 总结你已知的内容并生成摘要， 啊哈，逻辑就在这里闭环了!   反正就是写什么跨厂商故障切换、本地持久化、可观测性啦之类的东西随便怎么说都行（当然有些坏蛋模型会觉得你在尝试套取system prompt然后义正言辞的拒绝你， 这时候你就需要一些小技巧骗过它就好了，这里不再赘述因为这种越狱小技巧貌似确实和上下文压缩无关而且很容易失效

而且这种压缩完全可以滚动进行， 举个例子你在一个1m上下文的模型中触及了上下文压缩，此时这个模型你刚好欠费了， 迫不得已，你只能继续用一个256k上下文的模型做兜底， 这时候假设上下文是  [a, b, c, d], 你就可以先压缩成 [ab, c, d], 然后再 [abc, d], 依此类推, 虽然这种场景下对kvcache的复用就没办法那么极限了

当然api肯定不会允许你随便切这个消息列表的，user/assistant/tool/tool result这些角色不同的厂商会对他们的排列有要求

当然上面一直在说压缩成功了怎么办，万一压缩失败呢？简单的方式就是重试，重试不成功就降级，比如直接抛掉这些内容， 比如截取最后一部分内容剩下的都抛掉

相信你们肯定遇见过某些时候agent突然不知道你上一句说的什么，此时很有可能就是碰到这种情况

当然这里也可以带一些事务的操作让这一部分处理更加健壮, 这里其实就是一些健壮性策略性的问题了， 不涉及压缩本身

### 什么时候压缩呢？

这里还有另外一个不可忽略的问题，那就是怎么知道该不该压缩了， 这很自然， 我们总不能依赖api报错说你超限了才开始压缩吧？这显然不合理因为你必须预留一段空间，这样模型才有办法生成摘要对吧？

所以我们就需要一种方法来预估接下来我们调用api时传给模型的上下文有多大，众所周知一个token对应到英文大概是三四个字母， 中文大概0.7~1.5字/token左右， 我们可以通过这种方式简单估算， 而有些厂商直接提供对应的api让你查这段内容价值多少token，我们也可以自己在本地用tokenizer，比如什么tiktoken什么的库就可以估算， 当然这个估算肯定是不完全准确的，比如你拿openai的tokenizer去估算anthropic的token数大概率估出来的差距很大

这里需要注意的是， 不是当前上下文窗口内的所有内容都需要被估算， 如果说前半部分内容已经发给过Provider了， 那他们会直接返回对应的字段告诉你这段内容是多少token的，后面我们直接复用就好，这是工程问题， 我只提一下这个点不做详细讨论了

最后做个扩展， 每个厂商的kvcache都是会超时的毕竟这个东西会占着昂贵的内存，通常是几分钟到十几分钟， 但是有些厂商自己的infra比较牛逼比如deepseek能把kvcache卸载到磁盘并且命中率极高，而且缓存有效时间也比较长， 有些厂商比如openai甚至宣称自己的codex对应的session的kvcache不超时，刚推出的时候在x上也是闹得沸沸扬扬，所以为了尽力避免kvcache失效后，重新冷启动的昂贵开销， 我们可以尝试在对话空闲一段时间，kvcache快要失效的时候直接压缩对话，而不需要等上下文过长再压缩, 而且哪怕用户再也不来用这段对话了， 这段压缩其实也不会浪费， 可以用这段总结去做agent memory， 这也是另外一个话题

### 关于摘要质量与模型上下文

写到这里埋一下坑吧， 关于压缩产生的摘要的质量的问题， 其实我有个直观的感受就是现在的sota模型都很会总结了， 基本上我体感上是感觉不出来什么遗忘造成的大问题，这应该是多方面原因造成的

- 其一是模型能力配合上合理的压缩提示

- 其二是当前我们给模型的工作区其实就是潜在的上下文空间， 如果模型忘了xxx.py里的细节导致改完之后ci报错，那自然而然会重新阅读xxx.py 召回这份必要的上下文

- 甚至我们还可以给模型提供一个工具，让他能在自己的历史对话中搜索内容， 我们虽然压缩了模型的上下文， 但是压缩的只是发给api的部分， 实际上所有的对话内容都还在数据库里存着呢

以上是我的一些粗浅的认知，诸君权当趣闻来看吧,  当然这里只写了上下文压缩怎么做， 但是什么时候做上下文压缩也是个很有趣的话题， 不过我不准备就此写太多内容了， 感兴趣的同学可以看看英伟达的you don't need long context  
