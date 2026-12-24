# 变更记录

<!-- 复制到采用本框架的产品项目根目录，按日期倒序记录 SPEC 基线变化。 -->

## 2026-12-24

- 初始化 SPEC 基线（AC-01 ~ AC-06）；采用 ai-dev-framework 框架文档（AGENTS.md、project-conventions.md、TASK.md）。
- 站点品牌统一为 Flandern：前台标题、页头/兜底配置、留言默认昵称、后台标题、种子 SQL 配置（对应 AC-02）。
- 安全：服务端真实配置 `gin-blog-server/configs/config.yml` 移出 git 跟踪并加入忽略；`config.yaml.example` 重写为与代码一致的占位模板（T-02）。
- 安全：重写旧提交历史（去除 `config.yml`、`config.docker.yml` 的旧凭据）并强制推送 `main`（T-02）；旧凭据轮换由 owner 另行完成。
