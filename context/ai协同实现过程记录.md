# PRD
使用claude opus4.5
1. 新建代码仓库，pdf转md扔到目录下，顺便帮我理解下需求目标，非标产品直接让ai理解。chatgpt获得部分insight：
- 根据需求：传入目标地址与请求内容 -> 通知谁、通知什么
- mvp的收敛：发消息->消费消息&落库 -> cronjob重放 -> 多种异常保护和补偿  变成 多线程落库 -> cronjob发送&简单重放

2. 列出自己对需求的理解和工程的思考. context/personal_insight.md

3. 使用开发套件，进入需求设计阶段，ai获取需求文档，沟通对齐边界完善mvp，基于苏格拉底式提问方式来澄清需求。

4. 给出自己的insight，让ai比对，查缺补漏。多轮确认后产出prd.md。同时让AI基于对话整理“AI使用说明”

5.使用codex对prd交叉review，发现设计问题，考虑过但由于是mvp不在此次设计范围之内没有采纳。比如租户鉴权问题。

# 技术方案
1. 基于prd，ai通过提问理清细节，对齐认知。

2. 不好选型的技术点，让AI进行成本和优缺点分析。

3. AI产出技术方案，人工review，补充细节和缺失模块。

# 实施
1. codex tdd拆解任务，确认好验收标准。补充自己的验收case。并用claude sonnet4.5 review 补充部分细节。

2. codex逐步完成任务，通过验收标准，通过冒烟测试

3. claude交叉code review & 人工review，调整部分代码架构风格

# 发布
1. 通过ci

2. 提交rc版本