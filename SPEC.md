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
- 部署形态：根目录 `Dockerfile` 构建 front/admin 静态资源进 nginx 镜像；后端 Go 服务独立运行（端口 `:8764`，见 `gin-blog-server/configs/config.yml`）。`Dockerfile` 引用的 `deploy/build/web/` 模板在本仓库不存在，线上部署方式待核实。
- 运行责任：在线站点 https://blog.flandern.net/ ；部署入口与运行手册待补。
- 环境与数据：MySQL（库 `gvb`）+ Redis（DB 7）；配置文件 `gin-blog-server/configs/config.yml`。
- 可用性与恢复：待补。
- 失败与回滚：待补。
- 部署入口：待补（`Dockerfile` 存在但模板文件缺失）。
- 运行手册：待建立 RUNBOOK。
- 关键取舍：沿用 gin-vue-blog 的三端分离结构；前台品牌信息从后端 `config` 表读取，前端 store 保留默认值作为首屏兜底。

## 4. 契约与数据模型

- API 契约：沿用已有 swag 生成的 `gin-blog-server/docs/swagger.yaml`（`swagger.json` 同步），为 API 形状的权威来源（owner 2026-12-24 确认）。
- 命令/事件：无 CLI；服务入口 `go run ./cmd -c ./configs/config.yml`（`gin-blog-server/cmd/main.go`）。注意 `Makefile` 的 `MAIN_PATH=cmd/server/main.go` 与实际入口不符（技术债）。
- 数据模型：文章（article，软删除）、分类、标签、页面、评论、留言、用户、站点 `config` 键值（website_name / website_author / website_intro / website_notice 等）等，详见 `gin-blog-server/assets/gvb.sql` 与 `internal/model`。
- 外部写：前台留言、评论、注册、发验证码邮件。
- 敏感数据：管理员账号密码（JWT + session cookie）。服务端真实配置在 `gin-blog-server/configs/config.yml`（本地文件，已移出 git 跟踪并忽略，模板为 `config.yaml.example`）；2026-12-24 前该文件曾随公开仓库推送，含真实 MySQL 密码、JWT Secret、SMTP 授权码。旧提交历史已于 2026-12-24 重写并强制推送 main（旧对象可能仍在 GitHub 服务端缓存中按 SHA 可访问，待 GitHub GC）；凭据轮换仍待 owner。

## 5. 未决问题

| 问题 | 影响 | 负责人 | 截止时间 |
| --- | --- | --- | --- |
| 已外传凭据仍待 owner 轮换：MySQL 密码、JWT Secret、SMTP 授权码，并同步更新服务器 `config.yml`（仓库历史已于 2026-12-24 清理并强推 main） | 安全：凭据曾公开，删除文件/重写历史不等于作废 | owner | 尽快 |
| 线上部署方式 / 运行手册（`deploy/build/web/` 模板缺失） | 运行责任与发布流程 | owner | — |
| 前台/后台无自动化测试；README 为空；`Makefile` `MAIN_PATH` 错误 | 工程基线完善 | — | — |
