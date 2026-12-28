# Flandern 的个人博客 规格

<!-- 复制到产品根目录。维护方式见 AGENTS.md。 -->

- 状态：当前基线
- 更新时间：2026-12-24
- 变更记录：`CHANGELOG.md`
- 产品文档：已确认不单设 PRD（范围与验收以本 SPEC 为准，owner 2026-12-24 确认）
- 采用画像：独立开发
- 运行责任：持续运行（站点 https://blog.flandern.net/ ，部署细节待补 RUNBOOK）
- 权威来源：本仓库

## 1. 范围与非目标

### 范围

- 公开博客前台（`gin-blog-front`）：首页、文章详情、归档、分类、标签、关于我、留言、个人中心、搜索。
- 管理后台（`gin-blog-admin`）：文章、分类、标签、页面、评论、留言、用户、站点配置管理。
- 后端 API（`gin-blog-server`，Go + Gin）：提供前台与后台所需的 REST 接口，存储于 MySQL，缓存于 Redis。

### 非目标

- 不做多租户、多站点。
- 不做原框架 (gin-vue-blog) 以外的商业化功能。

## 2. 需求与验收

| 编号 | 需求 | 验收标准 |
| --- | --- | --- |
| `AC-01` | 前台首页可访问并展示站点信息 | 打开 https://blog.flandern.net/ ，页面加载完成，站点名、作者、公告、文章列表显示正常，无报错。 |
| `AC-02` | 前台风站品牌为 Flandern | 浏览器标签页标题为「Flandern 的博客」；页头作者显示 Flandern；不再出现「阵、雨」。 |
| `AC-03` | 文章浏览与阅读体验 | 打开任意文章：正文 Markdown 渲染、目录、上下篇、评论正常。 |
| `AC-04` | 站内搜索 | 首页搜索框输入关键词，返回匹配文章列表。 |
| `AC-05` | 管理后台可用 | 管理员登录后台后可新建/编辑/删除文章并在前台看到结果。 |
| `AC-06` | 留言板 | 游客可在留言页浏览与发送留言。 |

端到端检查点（按需）：

- `AC-02`：浏览器加载 `index.html` 的静态 `<title>`（「Flandern 的博客」）→ Vue 路由挂载后 `router.afterEach` 设置标题，保持一致；观察来源：浏览器标签页。

## 3. 架构边界与关键决策

- 系统边界：三个子项目 + 外部依赖 MySQL、Redis、本地/对象存储上传、SMTP 邮件、腾讯验证码（可选）。
- 组件职责：`gin-blog-front`（Vue 3 + Vite + Pinia + UnoCSS，前台 SPA）；`gin-blog-admin`（Vue 3 + Vite + Naive UI，管理后台 SPA）；`gin-blog-server`（Go 1.24 + Gin + GORM，`internal/` 分 api/app/global/middleware/model/repository/service/utils 层）。
- 部署形态：宿主机直跑（非 Docker，2026-12-24 Termix 只读盘点核实）：后端 `/home/flandern/blog/service/flandern_blog`（systemd `flandern-blog.service`，监听 `:8084`，`WorkingDirectory=/home/flandern/blog/service`，默认 `-c ./configs/config.yml`），前台静态 `/home/flandern/blog/front/dist`，后台静态 `/home/flandern/blog/admin/dist`（Vite base `/admin`，独立子域 `admin.blog.flandern.net` 下仍挂 `/admin/`）；Nginx 为 `aa_nginx`（`conf.d/blog_flandern_ssl.conf`、`conf.d/admin_blog_ssl.conf`），替换静态文件无需 reload；`/api/` 与 `/public/uploaded/` 反代到本机 `8084`。服务器上的 `service/configs/config.yml`、`service/assets`、`public/uploaded` 不入库、部署不覆盖。根目录 `Dockerfile` 为历史遗留，不是线上部署方式。
- 运行责任：在线站点 https://blog.flandern.net/ （前台，API 前缀 `/api/`）与 https://admin.blog.flandern.net/ （后台）；CI `.github/workflows/ci.yml`、CD `.github/workflows/cd.yml`。
- 环境与数据：MySQL（本机 `localhost:3306`，库 `flandern_blog`，`DbAutoMigrate=true`）+ Redis（本机 `localhost:6379`，DB 7）；服务端配置为服务器本地 `config.yml`（模板 `gin-blog-server/configs/config.yaml.example`，不入库）。
- 可用性与恢复：systemd `Restart=always`（`RestartSec=5`）；CD 部署后检查本机 `http://127.0.0.1:8084/api/front/home` 与两个公开站点均返回 200；首次部署前人工备份 MySQL `flandern_blog`。
- 失败与回滚：CD 部署前备份旧二进制（`service/flandern_blog.bak-<ts>`）与 `front/dist`、`admin/dist`（`dist.bak-<ts>`），保留最近 5 份；本机健康检查失败由远端脚本自动还原并重启，公开站点检查失败由 runner 触发还原；还原后复检本机健康。
- 部署入口：`.github/workflows/cd.yml`（push `main` 自动部署 / `workflow_dispatch` 手动触发；构建 Linux/amd64 静态链接后端二进制与前台、后台 `dist`；secrets：`SSH_HOST`、`SSH_USERNAME`、`SSH_PRIVATE_KEY`，可选 `SSH_KNOWN_HOSTS`）。
- 运行手册：待建立 RUNBOOK（首次上线步骤、回滚方式与待决事项见 PR #1；2026-12-24 首次 CD 上线成功，release `20261224-062520`）。
- 关键取舍：沿用 gin-vue-blog 的三端分离结构；前台品牌信息从后端 `config` 表读取，前端 store 保留默认值作为首屏兜底。

## 4. 契约与数据模型

- API 契约：沿用已有 swag 生成的 `gin-blog-server/docs/swagger.yaml`（`swagger.json` 同步），为 API 形状的权威来源（owner 2026-12-24 确认）。
- 命令/事件：无 CLI；服务入口 `go run ./cmd -c ./configs/config.yml`（`gin-blog-server/cmd/main.go`）。根目录 `Makefile` 的 build/test/vet 目标已指向 `gin-blog-server` 模块（`go build -C gin-blog-server`），`make build` 本地验证通过。
- 数据模型：文章（article，软删除）、分类、标签、页面、评论、留言、用户、站点 `config` 键值（website_name / website_author / website_intro / website_notice 等）等，详见 `gin-blog-server/assets/gvb.sql` 与 `internal/model`。
- 外部写：前台留言、评论、注册、发验证码邮件。
- 敏感数据：管理员账号密码（JWT + session cookie）。服务端真实配置在 `gin-blog-server/configs/config.yml`（本地文件，已移出 git 跟踪并忽略，模板为 `config.yaml.example`）；2026-12-24 前该文件曾随公开仓库推送，含真实 MySQL 密码、JWT Secret、SMTP 授权码。旧提交历史已于 2026-12-24 重写并强制推送 main（旧对象可能仍在 GitHub 服务端缓存中按 SHA 可访问，待 GitHub GC）；凭据轮换仍待 owner。

## 5. 未决问题

| 问题 | 影响 | 负责人 | 截止时间 |
| --- | --- | --- | --- |
| 已外传凭据仍待 owner 轮换：MySQL 密码、JWT Secret、SMTP 授权码，并同步更新服务器 `config.yml`（仓库历史已于 2026-12-24 清理并强推 main） | 安全：凭据曾公开，删除文件/重写历史不等于作废 | owner | 尽快 |
| 运行手册（RUNBOOK）待建立 | 运行责任与发布流程 | owner | — |
| T-03 待 owner 决定项：SSH deploy key 复用已有或新建专用、后台 base 保持 `/admin` 或改根路径、CD 是否加 `production` environment 人工审批与路径过滤、回滚阈值与备份保留份数、公开仓库 Actions 日志可见性 | 运行责任与发布流程 | owner | — |
| 前台/后台无自动化测试；README 为空 | 工程基线完善 | — | — |
