# 变更记录

<!-- 复制到采用本框架的产品项目根目录，按日期倒序记录 SPEC 基线变化。 -->

## 2026-12-29

- 功能：后台删除用户（AC-12），新增 `DELETE /api/user/:id`（软删除 `user_auth` 与 `user_info` 的 `deleted_at`、清理 `user_auth_role` 与 Redis 在线状态/下线标记/token 白名单），保留评论展示，禁止删除 `superadmin` 与当前登录账号，被删用户名/邮箱释放可重新注册；后台用户列表操作列新增「删除」按钮与 NDialog 确认。

## 2026-12-28

- 修复：删除用户时给 email（varchar(50)）追加过长后缀触发 MySQL Error 1406（改为 username 用紧凑 `deleted_<id>` 占位、email 保留原值置 deleted_at）；修复注册密码明文入库导致新用户无法登录（service 层入库前 bcrypt 加密）；默认昵称改为用户名（同步 AC-11/AC-12 验收说明）。
- 新增：后台用户列表支持删除用户（AC-12，软删除 + 角色绑定/在线状态清理 + superadmin 与自身保护），owner 2026-12-28 对话确认。
- 修复：注册时后端丢弃前端传入的 `username`、用邮箱充当登录名（导致用户按填写的用户名登录失败）；改为 `username` 作登录名、邮箱写入 `user_info.email`，增加用户名/邮箱查重并新增 AC-11。
- 分层整改：仓储层新增统一哨兵错误 `repository.ErrRecordNotFound` 屏蔽底层 GORM 细节，`service` 层移除全部 `gorm` import 仅依赖 `repository` 抽象（同步修正 AC-10 描述）。
- 修复：注册接口误把所有未注册邮箱判为已注册（6104）的问题（GORM 未命中返回非 nil 空结构体指针，service 改为 `err == nil` 才判已存在，仓储层未命中统一返回 `nil`），补充回归测试并新增 AC-10。
- 工程基线：修复根目录 `Makefile` 的 `MAIN_PATH` 指向实际入口 `gin-blog-server/cmd/main.go`（build/test/vet 目标改用 `go -C gin-blog-server`），`make build` 本地验证通过（T-05）。
- 治理文档：移除仓库根 `AGENTS.md`、`TASK.md`、`project-conventions.md`（T-05）。
- 基线：新增 AC-07（忘记密码邮箱验证码重置）、AC-08（双 token 登录）、AC-09（操作日志粒度优化），owner 对话确认；实现开工前基线。

## 2026-12-24

- 初始化 SPEC 基线（AC-01 ~ AC-06）；采用 ai-dev-framework 框架文档（AGENTS.md、project-conventions.md、TASK.md）。
- 站点品牌统一为 Flandern：前台标题、页头/兜底配置、留言默认昵称、后台标题、种子 SQL 配置（对应 AC-02）。
- 安全：服务端真实配置 `gin-blog-server/configs/config.yml` 移出 git 跟踪并加入忽略；`config.yaml.example` 重写为与代码一致的占位模板（T-02）。
- 安全：重写旧提交历史（去除 `config.yml`、`config.docker.yml` 的旧凭据）并强制推送 `main`（T-02）；旧凭据轮换由 owner 另行完成。
- 部署：新增 GitHub Actions CI（`.github/workflows/ci.yml`：后端 go vet / test / 构建，前台与后台构建）与 CD（`.github/workflows/cd.yml` + `.github/scripts/deploy.sh`：push `main` 或手动触发，备份 → 替换二进制与 dist → 重启 systemd → 本机与公开站点健康检查 → 失败回滚）；按 Termix 只读盘点核实并更新线上部署基线（宿主机 systemd + `aa_nginx`，API 端口 `:8084`，MySQL 库 `flandern_blog`，后台 base `/admin`）（T-03）。
- 测试：修复 `gin-blog-server/internal/repository` 过时测试的构造与方法签名调用，使 `go vet ./...` / `go test ./...` 通过（T-03）。
- 部署：T-03 CI/CD 首次上线成功（release `20261224-062520`，本机与公网健康检查均 200）；`TASK.md` 回填 T-03（`d681a88..38efb4b`，PR #1）。
