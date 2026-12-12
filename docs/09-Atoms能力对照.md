# Atom Studio 与 Atoms 的能力对照

[项目说明](07-项目简要说明.md) · [技术规格](03-技术规格.md) · [验证结果](06-实测报告.md) · [Atoms 中文官网](https://atoms.dev/zh)

**对照口径**　2026 年 12 月 12 日，依据 Atoms 公开帮助文章描述的用户操作，逐项核对 Atom Studio 已实现和已验证的能力。以下技术方案都是本项目的设计判断。没有查看 Atoms 的内部实现，也没有在其付费环境逐一实操。

最容易误判的是“已经上线”指哪一层。访问演示网址时，使用的是已部署的生成工作台。用户在预览中拿到的是一份 HTML。若想把它变成多人共用的在线产品，还需为每个作品提供服务、身份、存储、发布和运维。

<a id="chat"></a>

## 1. 沿着项目聊天走一遍

[项目聊天原文](https://help.atoms.dev/zh/articles/12129550-project-chat)包含 14 个页内目录项。下面将相邻章节按用户任务归并，覆盖主流程、异常分支及常见问题。实际例子见[小剧场选座复核](06-实测报告.md#theatre)。

| 用户动作 | Atoms 文档描述的行为 | Atom Studio 的实际表现 | 继续开发需要解决的事 |
| --- | --- | --- | --- |
| 提需求或询问原因 | 可以发起任务，也能直接提问，团队根据需求分工 | 支持生成、修改、澄清与说明超出范围的请求。没有独立通用问答模式 | 区分咨询与变更，纯解释不得改动源码或新增版本 |
| 开始构建 | 任务负责人写简报并交给合适角色 | 相同模型使用两种提示词，固定先规划后开发。首轮可能只问一个关键问题 | 让用户确认关键条件，按需要选取工具与角色，记录各步输入和输出 |
| 跟进进度 | 逐步查看角色、文件或工具操作以及版本摘要 | 可展开计划、阶段、角色、调用次数和核对建议。没有真实终端、仓库读写或逐步运行工具 | 区分已实际执行和建议用户自行验证的步骤，为执行结果附上可复核依据 |
| 继续加需求 | 运行中可发多条后续任务，可编辑、删除和调整顺序 | 允许保留草稿。同一项目有活动任务时暂不接受下一次执行，完成后可追问 | 持久排队、改序、取消、过期基准检查和额度预占时机要一起设计 |
| 中断后补条件 | 可停下、补充条件并沿已完成部分继续 | 刷新能查回已受理任务，已成功版本可用。执行进程退出后，没有继续半成品的能力 | 分阶段保存检查点。区分取消、网络断开、工作进程失联和模型超时 |
| 操作一条消息 | 可按消息执行还原、复制、评价、反馈等操作 | 区分发言者，对成品提供版本卡和历史入口。恢复会另建一版。无逐消息评分、复制、支持工单和时间点回退 | 显式关联消息、执行和版本。界面说明还原的影响范围与可撤销性 |
| 查看问题和通知 | 能展开问题报告，检查错误信息并选择处理方式 | 模型失败有原因提示，预览异常时可回对话或查看其他版本。成功保存源码仍可能发生运行错误 | 仅采集用户授权的诊断信息，去除输入数据和密钥，并显示失败发生在哪一步 |
| 卡住，未出现修复按钮 | 文档给出手动反馈和支持路径 | 可查回状态、保留旧版或另发需求。没有客服工单 | 生成可复制的故障摘要，检查重复请求是否已经成功，避免用户反复发送 |
| 有修复入口，或修复未成功 | 可发起一次 AI 修复、复查结果，必要时提交报告 | 本版没有自动修复。用户描述问题后重发会按新任务计次 | 用失败样本驱动一次有预算上限的修复，复测失败不提升为当前版，保留原始证据 |

## 2. 构建以外，还有哪些产品能力

下表每行的左侧都是从中文项目聊天页可以直接到达的官方文章。标签“部分”表示只能完成其中一部分用户操作。“未做”表示当前工作台没有对应的产品能力。“参考”表示用于理解产品、使用步骤或更新，未作开发承诺。

| 入口 | 对应范围 | 本版的边界与下一步判断 |
| --- | --- | --- |
| [提示词指南](https://help.atoms.dev/zh/articles/12129551-prompting-guide) | 部分 | 示例可编辑，缺关键规则会澄清。下一步提供输入、预期输出和反例三者对应的简短模板。 |
| [输入聊天](https://help.atoms.dev/zh/articles/12129552-input-chat) | 部分 | 支持文本、回车发送与换行。未提供附件、语音、模式切换、多方案比较和选模型。 |
| [可视化编辑](https://help.atoms.dev/zh/articles/12129553-design-and-preview) | 未做 | 用户能用文字追问，不能在预览里选中元素、调整主题或暂存多项视觉草稿。元素与源码稳定对应后再增加局部编辑。 |
| [预览](https://help.atoms.dev/zh/articles/12129554-app-viewer) | 部分 | 真实运行，支持预览和代码切换。工作台能适配窄屏，未提供作品设备模拟工具栏。 |
| [项目概览](https://help.atoms.dev/zh/articles/12129555-overview) | 部分 | 有项目列表、更新记录和当前版本。没有围绕独立站点的访问、发布和分析面板。 |
| [消息时间线](https://help.atoms.dev/zh/articles/12129556-message-timeline) | 部分 | 可重开项目阅读对话。缺少可搜索索引和按消息跳转定位。 |
| [项目历史](https://help.atoms.dev/zh/articles/12129557-project-history) | 部分 | 可浏览旧版，恢复时新增版本。没有从任意版本创建独立分支项目。 |
| [文件与素材](https://help.atoms.dev/zh/articles/12129558-files-and-media) | 未做 | 只接收文字，尚无文件检查、素材复用和项目资源权限。 |
| [代码与文件](https://help.atoms.dev/zh/articles/12129559-code-and-files) | 部分 | 支持单文件只读源码和 HTML 导出。没有多文件查找、编辑、比较或选择片段加入上下文。 |
| [磁盘管理](https://help.atoms.dev/zh/articles/12129560-manage-disk-space) | 未做 | 限制了单版大小，未提供按项目查看占用量、删除和清理策略。 |
| [在作品内使用 AI](https://help.atoms.dev/zh/articles/12129566-use-ai-in-your-app) | 未做 | 模型调用属于工作台生成过程。导出件不会继承工作台的 API 凭据或模型服务。 |
| [Atoms 云](https://help.atoms.dev/zh/articles/12129561-atoms-cloud) | 未做 | 上线的是工作台。每个生成物尚无独立云资源生命周期、服务端函数或运行预算。 |
| [数据库](https://help.atoms.dev/zh/articles/12129562-database) | 未做 | 工作台用 PostgreSQL 保存项目和源码，用户作品不能自行建表、共享记录、导入 CSV 或配置行权限。 |
| [身份验证](https://help.atoms.dev/zh/articles/12129563-authentication) | 未做 | 匿名 Cookie 用来隔离工作台访客。没有给作品配置终端用户登录、找回密码和角色的能力。 |
| [密钥管理](https://help.atoms.dev/zh/articles/12129564-keys-and-secrets) | 未做 | 部署者为单一服务配置私密环境变量。没有给作品提供分环境的凭据托管和受控访问。 |
| [作品存储](https://help.atoms.dev/zh/articles/12129565-app-storage) | 未做 | 每版支持 32 KiB 本机状态，不能保存到共享对象存储或颁发文件访问权限。 |
| [云与 AI 用量](https://help.atoms.dev/zh/articles/12129567-ai-and-cloud-wallet) | 未做 | 展示可用任务数，不能充值、按项目对账或设置云资源消费告警。 |
| [邮件](https://help.atoms.dev/zh/articles/12129618-emails) | 未做 | 生成物不能投递邮件。需要发信授权、模板、频率控制与失败反馈。 |
| [定时任务](https://help.atoms.dev/zh/articles/12129619-jobs) | 未做 | 工作台有超时清理，用户作品没有可配置的调度、暂停和运行历史。 |
| [支付测试](https://help.atoms.dev/zh/articles/12129654-set-up-and-test-payments-in-atoms) | 未做 | 可模拟商品计价，不能创建真实交易。共享订单、事件去重和状态核对先于收款。 |
| [分享](https://help.atoms.dev/zh/articles/12129574-share-a-project) | 部分 | 可手动转交下载件。没有按项目授予只读、编辑或公开访问权限的链接。 |
| [部署并发布](https://help.atoms.dev/zh/articles/12129577-publish-your-project) | 未做 | 开发者将工作台部署到 Render。使用者无法把某版发布成独立站点或配置域名并下线。 |
| [账户设置](https://help.atoms.dev/zh/articles/12129583-account-settings) | 未做 | 免注册降低试用成本，代价是不能跨设备恢复身份、设置资料和偏好。 |
| [套餐与积分](https://help.atoms.dev/zh/articles/12129587-plans-and-credits) | 未做 | 四类用量上限保护演示预算，无付费档位、积分账本或退款处理。 |
| [连接器](https://help.atoms.dev/zh/articles/12129568-integrations) | 未做 | 现有 GitHub 仓库管理工作台源码，没有授权用户项目连接外部服务。 |
| [分析](https://help.atoms.dev/zh/articles/12129580-analytics-overview) | 未做 | 有任务记录和运行日志。没有给作品提供访客、渠道与转化分析。 |
| [社区与支持](https://help.atoms.dev/zh/articles/12129593-community-support) | 未做 | 提供运行说明、测试记录和故障分类。没有内置社区和工单系统。 |
| [构建与预览排障](https://help.atoms.dev/zh/articles/12129598-build-and-preview-troubleshooting) | 部分 | 可区分模型、存储、加载等故障。尚无自动定位、修复、浏览器回归和升级处理链。 |
| [报告问题（英文）](https://help.atoms.dev/en/articles/12129595-report-an-issue) | 部分 | 在预览故障时给出返回对话或查看历史的入口。没有附带日志的报告和专用修复操作。 |
| [入门指南](https://help.atoms.dev/zh/articles/12129543-welcome-to-atoms) | 参考 | 采用免登录、先输入需求再看项目的主路径。 |
| [更新日志](https://help.atoms.dev/zh/articles/12129614-changelog) | 参考 | 产品能力会变化，本次对照以核查日可见文档为准。 |
| [Academy 首页导览（英文）](https://help.atoms.dev/zh/articles/12129620-explore-the-homepage) | 参考 | 借鉴项目入口和典型任务引导。没有把课程中的各类媒体输出纳入本期。 |

## 3. 哪些工作有先后依赖

| 希望增加的用户价值 | 前置设计 | 可以反驳错误实现的测试 |
| --- | --- | --- |
| 改完仍然算对 | 保存用户确认的样例，用独立断言比较主结果和说明。修复只能产生候选版本 | 将“仅代办时要授权书”改坏，或让合计与明细不同，候选版必须被识别并保留原版 |
| 业务数据跟着版本走 | 记录带模式版本。支持导出、字段映射和迁移预览。代码恢复和业务数据恢复分别确认 | 新版删除一个必填字段，不能静默清空旧记录。恢复旧版后仍可读原数据 |
| 任务能暂停、排队和恢复 | 持久任务、租约、检查点、结果去重和明确的计费边界 | 在保存前关闭工作进程并重投同一任务，验证只有一次受理、一个可见结果，旧结果不得覆盖新版 |
| 可以分享并在云端共同使用 | 区分工作台身份与作品使用者身份，按作品隔离执行、存储和预算。先做只读发布与撤销，再做共享写入 | 撤销后原链接失效。两个浏览器争同一座位时只能有一个有效预订，重复请求不能重复占座 |

## 4. 扩展阅读与核查范围

从[中文帮助中心](https://help.atoms.dev/zh)的项目聊天页提取实际渲染的链接，排除桌面与移动导航重复项后有 53 个目标。33 个是文章地址，包括当前页、各栏目入口及英文问题报告。14 个是当前文章内的章节，其余 6 个是帮助中心首页、产品首页及四个社区或外部入口。逐项核对 33 个文章地址和 14 个章节定位。另沿栏目导航打开 71 篇文章，核对标题、章节和相关能力。合计 104 篇文章，按文章编号去重，部分 Academy 文章显示英文。这里只统计帮助文档，不将社区动态、同页图片或官网营销页面算作功能。页脚 X 公开时间线未能读取，不据此作产品判断。

下面按需要做的产品决策索引其余 71 篇文章。资料和条款类页面仅用于识别边界。没有据此推断 Atoms 的数据库选型、队列实现或内部架构。

| 阅读主题 | 官方文章 | 对本项目的影响 |
| --- | --- | --- |
| 协作 | [克隆](https://help.atoms.dev/zh/articles/12129575-remix-a-project) · [访问权限](https://help.atoms.dev/zh/articles/12129576-access-and-permissions) · [团队工作区](https://help.atoms.dev/zh/articles/12129353-team-workspace) | 复制一份代码、共享读写和转移项目归属是三种不同操作。 |
| 站点生命周期 | [域名](https://help.atoms.dev/zh/articles/12129578-domains) · [域名与证书排障](https://help.atoms.dev/zh/articles/12129579-domain-and-ssl-troubleshooting) | 工作台网址和作品发布地址需要分开管理。 |
| 权限边界 | [工作区设置](https://help.atoms.dev/zh/articles/12129584-workspace-settings) · [项目设置](https://help.atoms.dev/zh/articles/12129585-project-settings) · [账户保护](https://help.atoms.dev/zh/articles/12129586-account-security) | 作品进入云端前须区分工作区、项目及外部使用者权限。 |
| 费用 | [积分用量](https://help.atoms.dev/zh/articles/12129588-credits-and-usage) · [积分补偿](https://help.atoms.dev/zh/articles/12129589-credit-compensation) · [订阅](https://help.atoms.dev/zh/articles/12129590-manage-subscription) · [账单与退款](https://help.atoms.dev/zh/articles/12129591-payments-invoices-and-refunds) · [未到账](https://help.atoms.dev/zh/articles/12129592-missing-credits-after-payment) | 简单任务上限不能直接用作商业计费。 |
| 推广合作 | [参与方式](https://help.atoms.dev/zh/articles/12129609-affiliate-participation-guide) · [相关条款](https://help.atoms.dev/zh/articles/12129610-affiliate-terms-of-service) · [营销规则](https://help.atoms.dev/zh/articles/12129611-affiliate-marketing-policies) · [付款提现](https://help.atoms.dev/zh/articles/12129612-payouts-withdrawals) | 商业合作流程暂缓。 |
| 第一次使用 | [注册](https://help.atoms.dev/zh/articles/12129544-create-an-account) · [快速开始](https://help.atoms.dev/zh/articles/12129545-quick-start) · [仪表板](https://help.atoms.dev/zh/articles/12129546-dashboard-overview) · [输出类型](https://help.atoms.dev/zh/articles/12129547-output-types) | 优先验证能交互的网页，未承诺全部输出格式。 |
| 模型与分工 | [智能体协作](https://help.atoms.dev/zh/articles/12129548-working-with-agents) · [模式与模型](https://help.atoms.dev/zh/articles/12129549-choose-an-llm) · [词汇表](https://help.atoms.dev/zh/articles/12129604-key-terms-glossary) | 同一模型固定分工的可控性较强，无法动态选取专家。 |
| 工程连接 | [使用集成](https://help.atoms.dev/zh/articles/15112407-connect-and-use-integrations) · [GitHub](https://help.atoms.dev/zh/articles/12129569-connect-github) · [Supabase](https://help.atoms.dev/zh/articles/12129570-connect-supabase) | 应用的源码托管和替每件作品授权外部资源需要分别设计。 |
| 经营连接 | [GA4](https://help.atoms.dev/zh/articles/12129571-connect-ga4) · [搜索控制台](https://help.atoms.dev/zh/articles/12129572-connect-google-search-console) · [Google广告](https://help.atoms.dev/zh/articles/12129573-connect-google-ads) · [Stripe](https://help.atoms.dev/zh/articles/12129616-connect-stripe) | 外部账户、授权撤回与费用归属需要先明确。 |
| 增长 | [SEO](https://help.atoms.dev/zh/articles/12129581-seo-agent) · [广告](https://help.atoms.dev/zh/articles/12129582-ads-agent) | 独立发布、域名与数据采集应在增长工具之前。 |
| 支持与排查 | [获取支持](https://help.atoms.dev/zh/articles/12129594-get-support) · [社区渠道](https://help.atoms.dev/zh/articles/12129596-community-channels) · [连接排障](https://help.atoms.dev/zh/articles/12129599-integration-troubleshooting) · [文件限制](https://help.atoms.dev/zh/articles/12129597-file-types-and-limits) | 先有诊断信息和上传治理，再开放外部工具与附件。 |
| 研究和使用规则 | [研究资料](https://help.atoms.dev/zh/articles/12129617-academic-resources) · [隐私](https://help.atoms.dev/zh/articles/12129605-privacy-policy) · [服务条款](https://help.atoms.dev/zh/articles/12129606-terms-of-service) · [商用许可](https://help.atoms.dev/zh/articles/12129607-commercial-use-licensing) · [社区机器人隐私](https://help.atoms.dev/zh/articles/12129608-atoms-discord-bot-privacy-policy) | 仅列参考，不对授权范围作判断。 |
| Academy · 入口与协作 | [侧栏](https://help.atoms.dev/zh/articles/12129621-use-the-sidebar) · [项目界面](https://help.atoms.dev/zh/articles/12129622-explore-the-project-interface) · [工作模式](https://help.atoms.dev/zh/articles/12129623-understand-engineer-and-team-modes) · [模型选择](https://help.atoms.dev/zh/articles/12129624-choose-a-model-for-your-task) · [团队角色](https://help.atoms.dev/zh/articles/12129642-meet-and-use-agents) · [构建与计划](https://help.atoms.dev/zh/articles/12129627-choose-build-or-plan-mode) · [深度研究](https://help.atoms.dev/zh/articles/12129628-research-with-deep-research) · [方案比较](https://help.atoms.dev/zh/articles/12129629-compare-approaches-with-race-mode) | 先让角色交接清晰可见。研究、并行试验和选模暂缓。 |
| Academy · 网页迭代 | [准备需求](https://help.atoms.dev/zh/articles/12129630-plan-before-you-prompt) · [描述网站](https://help.atoms.dev/zh/articles/12129631-describe-the-website-you-want-to-create) · [试用首版](https://help.atoms.dev/zh/articles/12129632-explore-the-first-version) · [编辑内容](https://help.atoms.dev/zh/articles/12129633-edit-page-content-and-design) · [版本恢复](https://help.atoms.dev/zh/articles/12129634-view-and-restore-previous-versions) · [站点信息](https://help.atoms.dev/zh/articles/12129635-edit-the-website-name-description-and-favicon) · [云功能](https://help.atoms.dev/zh/articles/12129636-meet-atoms-cloud) · [验证网站](https://help.atoms.dev/zh/articles/12129637-check-that-your-website-works) | 生成后实际操作并保留旧版比扩充模板更重要。 |
| Academy · 发布后 | [上线](https://help.atoms.dev/zh/articles/12129638-publish-your-website) · [域名](https://help.atoms.dev/zh/articles/12129639-connect-a-domain) · [搜索优化](https://help.atoms.dev/zh/articles/12129640-optimize-content-for-seo) · [搜索广告](https://help.atoms.dev/zh/articles/12129641-google-search-ads) | 先验证公开访问和撤销，再考虑流量。 |
| Academy · 视频 | [参考素材](https://help.atoms.dev/zh/articles/12129643-prepare-a-reference-and-describe-your-video) · [设置与生成](https://help.atoms.dev/zh/articles/12129644-choose-settings-and-generate-a-first-video) · [调整与下载](https://help.atoms.dev/zh/articles/12129645-refine-trim-and-download-your-video) | 未做视频生成和编辑。 |
| Academy · 浏览器游戏 | [描述交互](https://help.atoms.dev/zh/articles/12129646-describe-and-build-your-first-browser-game) · [验证一局](https://help.atoms.dev/zh/articles/12129647-change-your-game-and-test-a-complete-round) · [分享给玩家](https://help.atoms.dev/zh/articles/12129648-publish-your-game-and-test-the-player-link) | 可生成简单单页交互，没有专门的游戏构建与发布流程。 |
| Academy · 演示文稿 | [选择模板](https://help.atoms.dev/zh/articles/12129649-choose-a-slide-template-and-prepare-your-notes) · [生成幻灯片](https://help.atoms.dev/zh/articles/12129650-set-up-and-generate-your-first-slide-deck) · [修订与导出](https://help.atoms.dev/zh/articles/12129651-revise-and-export-your-slide-deck) | 未做演示文稿生成与专用导出。 |
