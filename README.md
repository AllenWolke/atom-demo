# Atom Studio

用自己的话描述一个小工具或单页网站，在浏览器里试用、追问修改、回看版本，再下载成一个可以离线打开的 HTML 文件。

[打开 Atom Studio](https://atom-studio-demo.onrender.com) · [项目简要说明](PROJECT.md) · [AI 协作开发流程](docs/README.md) · [验收结果](docs/06-实测报告.md) · [与 Atoms 对照](docs/09-Atoms能力对照.md) · [查看接口](docs/contracts/openapi.yaml) · [查看数据模型](docs/contracts/schema.sql)

**首次访问**　无需注册或登录。演示站使用 [Render Free](https://render.com/docs/free) 和 [Neon Free](https://neon.com/docs/introduction/scale-to-zero)。闲置后的首次访问请预留约 1 分钟，等待免费实例启动和数据库唤醒。页面显示可用次数后即可试用，平时无需等待。请使用虚构数据。

## 试一试

1. 打开工作台。选一个示例，或输入“做一个读书清单，能添加书名、标记读完、删除书籍并统计未读本数，初始为空”。
2. 点 **生成应用**。检查规划助手复述的规则。网页加载后添加两本书，把其中一本标为读完，核对还剩一本。
3. 继续说“保留原有功能，再让我只看未读书籍”。新版本完成后重新添加两本，标记一本，检查筛选前后的数量。点 **版本记录** 可以回看或恢复旧版。

无需注册。工作台按匿名浏览器身份隔离项目，Cookie 的有效期为 30 天。清除 Cookie、换浏览器或换设备后无法找回原项目，重要作品请及时下载。请只用虚构或已脱敏的需求和测试数据。

## 工作方式与取舍

| 设计 | 解决的问题与限制 |
| --- | --- |
| 规划与编写分两次调用 | 规划助手复述输入、约束与核对方式。关键规则缺失时先问，涉及真实外部操作时说明边界。正常构建再由开发助手结合计划和当前源码生成完整网页。两次请求都用 DeepSeek Flash，增加了可见性和等待时间 |
| 同源工作台 | Next.js 与 TypeScript 静态导出，Go 和 Gin 提供静态文件与 API。一个容器、一个端口。浏览器只获取任务状态和作品，模型凭据留在服务端 |
| 完整版本快照 | PostgreSQL 保存项目、对话和版本。恢复操作新增一版，旧版仍可访问。写入带请求编号与基准版本，服务端用事务避免重复扣次或覆盖新版本。完整快照会占用更多空间 |
| 单页交付 | 生成物包含 HTML、CSS 和原生 JavaScript。隔离预览限制网络与父页面访问。网站可交互、可下载。未提供作品独立云后端、真实支付、多用户协作、自动修复或暂停续写 |

作品中输入的业务数据默认只存在于本次预览。支持记录的作品可以主动打开 **记在本机**，每版最多 32 KiB。记录只保存在当前浏览器，换版、恢复为新版或下载时不会带入这些数据。页面生成后仍需亲手验证业务口径。预览隔离不能保证下载后的文件安全，请仅运行可信内容。

## 有哪些证据可以复查

- 在[需求清单](docs/01-需求与交互.md#scope)和[方案冻结单](docs/00-方案冻结单.md)核对本期的 13 项功能、4 项运行保障和暂缓项。
- [26 项工程与业务验收](docs/06-实测报告.md#baseline)将首次失败与复测分开。六个领域的 12 个代表样例首轮通过 10 个，修正后通过 36 组断言。详见[逐题复核](docs/evidence/作品复核.md)。
- 追加的[小剧场选座](docs/06-实测报告.md#theatre)从短需求开始，验证澄清、改价、刷新和离线使用。案例中也记录了为什么正确的票价还不足以证明保存体验可靠。

## 从源码运行

需要 Docker，或 Go 1.25 及以上、Node.js 22.13 及以上和本地 PostgreSQL。使用 UTF-8 空数据库。服务启动时执行带版本号的迁移。前端构建和手动验证使用同一个 Gin 地址。

以下命令在仓库根目录的 Bash 中执行。示例数据库仅绑定本机，使用一次性的本地测试凭据，勿用于线上。

```bash
docker run -d --name atom-local-db -p 127.0.0.1:55437:5432 \
  -e POSTGRES_DB=atom_studio -e POSTGRES_PASSWORD=local_test_only postgres:16
docker exec atom-local-db pg_isready -U postgres

export DATABASE_URL='postgres://postgres:local_test_only@127.0.0.1:55437/atom_studio?sslmode=disable'
export QUOTA_SALT="$(openssl rand -hex 32)"
export APP_ORIGIN=http://localhost:8080
export GENERATION_ENABLED=false
(cd web && npm ci && npm run build)
(cd server && go run -tags=nomsgpack ./cmd/server)
```

打开 [本地工作台](http://localhost:8080)。默认可检查页面、匿名会话、空项目列表和健康状态。**要生成作品**，先停止本地服务，用以下命令从终端安全输入自己的官方 API Key 并重启。请勿在代码、仓库或任何前端环境变量中填写密钥。真实生成会按服务商定价计费。

```bash
read -rs -p 'DeepSeek API key ' DEEPSEEK_API_KEY
export DEEPSEEK_API_KEY GENERATION_ENABLED=true
(cd server && go run -tags=nomsgpack ./cmd/server)
```

模型接口为 `https://api.deepseek.com/chat/completions`，模型名 `deepseek-flash`。配置和容量如下。

| 环境变量 | 含义 |
| --- | --- |
| `DATABASE_URL` | 必填。线上使用支持 TLS 的 PostgreSQL 连接串 |
| `QUOTA_SALT` | 必填。随机且跨重启稳定，至少 16 字节，用于费用限额的匿名摘要 |
| `APP_ORIGIN` | 浏览器的实际源，含协议和非默认端口。Render 可从 `RENDER_EXTERNAL_URL` 取得 |
| `GENERATION_ENABLED`、`DEEPSEEK_API_KEY` | 开关默认关闭，开启时需要密钥。关闭不影响查看、恢复和下载 |
| `PORT`、`STATIC_DIR` | 默认端口 8080，源码启动默认使用 `../web/out`。容器内的静态目录为 `/app/public` |
| `VISITOR_DAILY_LIMIT`、`IP_DAILY_LIMIT` | 按访客每日 16 次，同一网络来源每日 24 次。页面显示访客和共享额度中最少的剩余次数 |
| `GLOBAL_DAILY_LIMIT`、`GLOBAL_TOTAL_LIMIT` | 全站每日 40 次，累计 120 次。每日额度按北京时间零点更新 |

每次新受理任务用一次额度，含补充、追问和未能生成的任务。同一操作重放、查看、恢复和下载不扣次。每个项目最多一个在途任务，整个实例最多同时执行三个任务，单任务上限 120 秒。浏览器断线后先查询已有进度，后台不自动重试模型调用。

## 构建、测试与部署

```bash
# 指向独立的本机测试数据库，测试仅在随机的临时 schema 中写入
export TEST_DATABASE_URL="$DATABASE_URL"
(cd server && go test -count=1 ./... && go vet ./...)
(cd web && npm run typecheck && npm run lint && npm run build && npm run test:e2e)
docker build -t atom-studio .
```

端到端测试默认使用本机 Chrome，需空闲端口 8787。也可以在 `web` 目录运行 `npx playwright install chromium`，用 `PW_CHANNEL=chromium npm run test:e2e`。浏览器覆盖 15 条流程。其中一条推迟页面脚本和访客会话，检查首屏粘贴的文字、换行与末尾空格在初始化后是否仍在，并确认取消替换不会自动创建项目。另有四条只使用键盘，在桌面、390 与 320 像素窗口，以及临时浏览器配置的 200% 页面缩放下，依次验证澄清、生成、预览、追问、回看、恢复和异常返回。缩放检查断言实际设备像素比及可用宽度。若当前 Chromium 不支持该配置，测试会明确失败。

改用本机 Edge 时，可以在 `web` 目录执行 `PW_CHANNEL=msedge npm run test:e2e`。两种浏览器共用测试端口，依次运行。恢复检查同时核对确认弹窗、HTTP 201、恢复来源、父版本与实际预览。

浏览器测试通过 `go test` 启动独立的可控模型，覆盖接口契约、保存与版本、隔离、重复提交、断线、异常、键盘和窄屏。正式服务不含这个测试入口。不配置 `TEST_DATABASE_URL` 时 Go 仍会执行单元测试，数据库集成测试将跳过。

[接口定义](docs/contracts/openapi.yaml)包含 10 个 HTTP 操作。[数据库定义](docs/contracts/schema.sql)包含 5 张业务表，迁移记录另表保存。`GET /healthz` 检查进程，`GET /readyz` 检查数据库及必要结构。两者均不调用模型。Render 开启生成时，服务启动后单独请求一次 DeepSeek 的模型列表，只在服务端记录状态码、目标模型是否列出与配置格式是否正常。该检查不发送生成任务。

可使用 [Render 蓝图](render.yaml)部署单个免费 Docker Web Service，数据库另配 Neon PostgreSQL。蓝图对应公开演示站，已开启真实生成。自行部署前建议先在副本将 `GENERATION_ENABLED` 改为 `false`，在服务端私密配置填好数据库和模型凭据，确认健康检查与地址后再改为 `true`。免费实例休眠后首访有额外等待。托管额度和模型费用独立。

## 继续投入时的顺序

1. 优先增强业务规则核对，特别是数值边界、日期与多步状态变化，降低生成结果看似合理却计算错误的风险。
2. 补充由用户控制的数据导入、导出和跨版本迁移，避免无意混用旧业务数据。
3. 根据耗时和中断记录决定是否引入队列、断点续写和独立托管。
