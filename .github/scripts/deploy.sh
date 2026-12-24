#!/usr/bin/env bash
# 远端部署脚本：由 .github/workflows/cd.yml 通过 SSH 在服务器上以 bash 执行。
# 只替换后端二进制与 front/admin 的 dist；不触碰 service/configs、service/assets、public/uploaded 与 nginx 配置。
#
# 用法：
#   deploy.sh deploy   <base_dir> <release_ts> <archive_path> <local_health_url>
#   deploy.sh rollback <base_dir> <release_ts> <local_health_url>
#
# 线上约定目录（Termix 只读盘点 2026-12-24）：
#   <base_dir>/service/flandern_blog   后端二进制，systemd 服务 flandern-blog
#   <base_dir>/front/dist              前台静态
#   <base_dir>/admin/dist              后台静态

set -euo pipefail

MODE="${1:?usage: deploy.sh <deploy|rollback> ...}"
BASE="${2:?base dir required}"
TS="${3:?release timestamp required}"

SERVICE_DIR="$BASE/service"
BIN="$SERVICE_DIR/flandern_blog"
BACKUP_TAG="bak-$TS"
SERVICE_NAME="flandern-blog"
RETAIN=5

log() { printf '[%s] %s\n' "$(date -u +%H:%M:%S)" "$*"; }

# 失败诊断：只输出服务状态与脱敏后的近期日志（仓库为公开仓库，Actions 日志公开可见）
diag() {
  log "diag: systemctl is-active -> $(systemctl is-active "$SERVICE_NAME" 2>&1 || true)"
  systemctl status "$SERVICE_NAME" --no-pager -l 2>&1 | head -n 30 || true
  if command -v journalctl >/dev/null 2>&1; then
    log "diag: recent journal (redacted)"
    journalctl -u "$SERVICE_NAME" -n 40 --no-pager 2>&1 \
      | sed -E 's/((password|passwd|pwd|secret|token|salt|smtppass|jwt)[^:=[:space:]]*[:=][[:space:]]*)[^[:space:],;}]+/\1<redacted>/Ig' \
      | tail -n 40 || true
  fi
  log "diag: disk -> $(df -h "$BASE" | tail -n 1)"
}

wait_local_health() {
  local url="$1" attempt code=""
  for attempt in $(seq 1 30); do
    code="$(curl -sS -o /dev/null -w '%{http_code}' --max-time 5 "$url" 2>/dev/null || true)"
    if [ "$code" = "200" ] && systemctl is-active --quiet "$SERVICE_NAME"; then
      log "local health OK: $url -> 200 (attempt $attempt)"
      return 0
    fi
    sleep 3
  done
  log "ERROR: local health failed: $url -> ${code:-no-response} after 30 attempts"
  return 1
}

restore_dir() {
  local target="$1" backup="$1.$BACKUP_TAG"
  if [ -d "$backup" ]; then
    if [ -d "$target" ]; then
      mv "$target" "$target.failed-$TS"
    fi
    mv "$backup" "$target"
    log "restored $target"
  fi
}

# 还原备份并重启；只有备份存在时才覆盖对应目标
rollback() {
  log "ROLLBACK: restoring release tag $BACKUP_TAG"
  if [ -f "$BIN.$BACKUP_TAG" ]; then
    cp -a "$BIN.$BACKUP_TAG" "$BIN.rollback-$TS"
    chmod 755 "$BIN.rollback-$TS"
    mv -f "$BIN.rollback-$TS" "$BIN"
    log "restored $BIN"
  fi
  restore_dir "$BASE/front/dist"
  restore_dir "$BASE/admin/dist"
  rm -rf "$BASE/front/dist.new-$TS" "$BASE/admin/dist.new-$TS" \
         "$SERVICE_DIR/flandern_blog.new-$TS" \
         "$BASE/front/dist.failed-$TS" "$BASE/admin/dist.failed-$TS"
  systemctl restart "$SERVICE_NAME" || log "WARN: systemctl restart returned non-zero"
  if [ -n "$HEALTH_URL" ]; then
    wait_local_health "$HEALTH_URL"
  fi
}

prune_old_backups() {
  find "$SERVICE_DIR" -maxdepth 1 -type f -name 'flandern_blog.bak-*' -printf '%T@ %p\n' 2>/dev/null \
    | sort -rn | tail -n +$((RETAIN + 1)) | cut -d' ' -f2- | xargs -r rm -f || true
  for dir in front admin; do
    find "$BASE/$dir" -maxdepth 1 -type d -name 'dist.bak-*' -printf '%T@ %p\n' 2>/dev/null \
      | sort -rn | tail -n +$((RETAIN + 1)) | cut -d' ' -f2- | xargs -r rm -rf || true
  done
}

do_deploy() {
  local stage="/tmp/blog-deploy-$TS"

  # ---- 前置检查：任何一项不满足都不做改动 ----
  [ -d "$SERVICE_DIR" ] || { log "ERROR: missing $SERVICE_DIR"; exit 1; }
  [ -f "$BIN" ] || { log "ERROR: missing $BIN"; exit 1; }
  [ -d "$BASE/front/dist" ] || { log "ERROR: missing $BASE/front/dist"; exit 1; }
  [ -d "$BASE/admin/dist" ] || { log "ERROR: missing $BASE/admin/dist"; exit 1; }
  [ -f "$ARCHIVE" ] || { log "ERROR: missing archive $ARCHIVE"; exit 1; }

  rm -rf "$stage"
  mkdir -p "$stage"
  tar -xzf "$ARCHIVE" -C "$stage"
  rm -f "$ARCHIVE"
  [ -f "$stage/backend/flandern_blog" ] || { log "ERROR: archive missing backend/flandern_blog"; exit 1; }
  [ -f "$stage/front-dist/index.html" ] || { log "ERROR: archive missing front-dist/index.html"; exit 1; }
  [ -f "$stage/admin-dist/index.html" ] || { log "ERROR: archive missing admin-dist/index.html"; exit 1; }

  # ---- 备份旧二进制；新文件先放到目标同分区，再原子替换 ----
  log "backing up current release as $BACKUP_TAG"
  cp -a "$BIN" "$BIN.$BACKUP_TAG"
  chmod +x "$BIN.$BACKUP_TAG"
  cp -a "$stage/backend/flandern_blog" "$SERVICE_DIR/flandern_blog.new-$TS"
  chmod 755 "$SERVICE_DIR/flandern_blog.new-$TS"
  cp -a "$stage/front-dist" "$BASE/front/dist.new-$TS"
  cp -a "$stage/admin-dist" "$BASE/admin/dist.new-$TS"
  chmod -R u+rwX,go+rX "$BASE/front/dist.new-$TS" "$BASE/admin/dist.new-$TS"

  # 中途任何一步失败（含重启失败）都自动还原并重启
  trap 'rc=$?; trap - EXIT; if [ "$rc" -ne 0 ]; then log "deploy step failed (exit $rc); rolling back"; diag; rollback || true; fi; exit "$rc"' EXIT

  log "swapping binary"
  mv -f "$SERVICE_DIR/flandern_blog.new-$TS" "$BIN"

  log "swapping front/admin dist"
  for dir in front admin; do
    mv "$BASE/$dir/dist" "$BASE/$dir/dist.$BACKUP_TAG"
    mv "$BASE/$dir/dist.new-$TS" "$BASE/$dir/dist"
  done

  log "restarting $SERVICE_NAME"
  systemctl restart "$SERVICE_NAME"

  if ! wait_local_health "$HEALTH_URL"; then
    trap - EXIT
    diag
    rollback || true
    exit 1
  fi

  trap - EXIT
  prune_old_backups
  rm -rf "$stage"
  log "deploy OK: release $TS is live"
}

case "$MODE" in
  deploy)
    ARCHIVE="${4:?archive required}"
    HEALTH_URL="${5:?health url required}"
    do_deploy
    ;;
  rollback)
    HEALTH_URL="${4:?health url required}"
    diag
    if rollback; then
      log "rollback finished and local health is OK"
    else
      log "ERROR: rollback finished but local health check FAILED"
      diag
      exit 1
    fi
    ;;
  *)
    echo "unknown mode: $MODE" >&2
    exit 2
    ;;
esac
