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

## 6. 功能增量基线（2026-12-28，owner 对话确认）

下表三项由 owner 2026-12-28 在对话中确认开工；实现于独立分支，全部完成后统一 push（owner 届时最终确认）。

| AC 编号 | 契约描述 | 验收办法 | 人工 / 集成验证要求 |
| --- | --- | --- | --- |
| `AC-07` | 忘记密码：邮箱验证码重置。接口 `POST /api/password/reset`（参数 email、code、password），复用现有验证码邮件能力；`POST /api/code` 发送重置验证码 | ①邮箱不存在时报错且不泄露邮箱是否注册；②验证码 5 分钟有效、一次性；③同邮箱 60s 内只发 1 封（限频）；④重置成功后可用新密码登录，旧密码失效 | 部署后人工走一遍：忘记密码→收码→重置→用新密码登录 |
| `AC-08` | 双 token：登录返回 access token（短命，默认 2h）与 refresh token（长命，默认 30 天）；新增 `POST /api/auth/refresh`（入参 refresh token，返回新 access/refresh）；前端 401 时静默换新，refresh 失效才跳登录；退出登录使 refresh token 失效 | ①登录响应含两种 token；②access 过期后带旧 access 请求返回 401，前端自动刷新重放成功；③refresh 过期跳登录页；④`/api/auth/refresh` 用已失效 refresh token 返回 401 | 部署后人工：登录→等待 access 过期→确认无感刷新；改短过期时间在本地验证 |
| `AC-09` | 操作日志优化：API 路径格式化（handler 名解析健壮，不再依赖脆弱的字符串切片）；文件上传操作可记录（请求体过长时记录摘要而非全文，避免日志膨胀） | ①任意后台写操作产生的日志 OptUrl/OptMethod/OptDesc 格式正确；②上传接口操作生成一条日志且记录文件名/大小摘要；③记录失败不影响主流程（返回正常响应，仅记 error 日志） | 部署后人工：后台改一篇文章 + 上传一张图片，查操作日志列表 |
| `AC-10` | 注册可用性：邮箱未注册时（仓储查询返回 `ErrRecordNotFound`）不得误报 `CodeEmailExist`(6104)；校验邮箱验证码通过后创建账号；已注册邮箱正确返回 6104 | 仓储层统一返回哨兵错误 `repository.ErrRecordNotFound`（内部转换 GORM 错误）且查不到返回 `nil`；service 层不 import GORM，仅依赖 `errors.Is(err, repository.ErrRecordNotFound)` 与 `err == nil` 判断存在性；单测覆盖未注册邮箱成功注册、已注册邮箱 6104 两条路径（mock 模拟 GORM 非 nil 指针行为） | 部署后人工：用一个未注册过的邮箱真实收码并完成注册 |
| `AC-11` | 注册用户名契约：`RegisterReq` 接收 `username`（必填 2~20 字符）作为登录名，`email` 存入 `user_info.email`；用户名重复返回 6103、邮箱已注册返回 6104 | 登录名使用 `username`（不是 email）；昵称默认值为注册时用户昵称或用户名；密码必须经 bcrypt 加密后入库（可用原密码 BcryptCheck 校验通过），默认昵称 = 用户名；单测覆盖自定义 username 成功注册并可用该 username 登录校验、用户名重复 6103 | 部署后人工：用自定义用户名注册后用该用户名登录 |
| `AC-12` | 后台删除用户：新增 `DELETE /api/user/:id`（软删除 `deleted_at` 置位），联动清理角色绑定（`user_auth_role`）与 Redis 在线状态/token 白名单；评论数据保留（评论展示不受影响）；禁止删除 `superadmin` 与当前登录用户；被删用户的用户名/邮箱视为未注册，可重新注册 | 单测覆盖：删除后 `GetUserAuthInfoByName` 查不到、删除 superadmin 被拒、评论数据仍在；部署后人工：删测试用户→前台评论仍在→同邮箱重新注册成功 |

实现约束：`AC-08` 基于现有 `pkg/jwt`（已有 `RefreshToken` 雏形）扩展；`AC-07` 复用现有邮件验证码服务。三个 AC 相互独立，可并行实现。
