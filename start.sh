#!/bin/bash
set -euo pipefail

CRON_SCHEDULE="${ASSET_HUB_CRON_SCHEDULE:-0 * * * *}"
CRON_DISABLED="${ASSET_HUB_CRON_DISABLE:-0}"
CRON_TARGET_URL="${ASSET_HUB_CRON_OVERDUE_URL:-http://127.0.0.1:3000/apps/asset-hub/api/assets/borrows/overdue}"

# 定时任务调用逾期提醒接口用的密钥：未配置时启动时随机生成。
# cron 任务不继承容器环境变量，所以写进只有 root 可读的文件，定时任务从文件读取。
CRON_SECRET_FILE="/run/asset-hub-cron-secret"

run_overdue() {
  if [[ ! -r "${CRON_SECRET_FILE}" ]]; then
    echo "[asset-hub] overdue cron skipped: ${CRON_SECRET_FILE} not found"
    exit 0
  fi
  curl -sS -X POST \
    -H "x-cron-secret: $(cat "${CRON_SECRET_FILE}")" \
    -H "Content-Length: 0" \
    "${CRON_TARGET_URL}" \
    || echo "[asset-hub] overdue cron request failed"
  exit 0
}

if [[ "${1:-}" == "overdue" ]]; then
  run_overdue
fi

setup_cron() {
  if [[ "${CRON_DISABLED}" == "1" ]]; then
    echo "[asset-hub] cron disabled via ASSET_HUB_CRON_DISABLE=1"
    return
  fi

  export ASSET_HUB_CRON_SECRET="${ASSET_HUB_CRON_SECRET:-$(head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n')}"
  (umask 077 && printf '%s' "${ASSET_HUB_CRON_SECRET}" > "${CRON_SECRET_FILE}")

  local cron_file="/etc/cron.d/asset-hub"
  echo "${CRON_SCHEDULE} root /start.sh overdue >> /var/log/cron.log 2>&1" > "${cron_file}"
  chmod 0644 "${cron_file}"
  crontab "${cron_file}"

  if command -v cron >/dev/null 2>&1; then
    cron
  elif command -v crond >/dev/null 2>&1; then
    crond
  else
    /usr/sbin/cron || true
  fi

  echo "[asset-hub] cron configured: ${CRON_SCHEDULE}"
}

setup_cron

exec node node_modules/next/dist/bin/next start -p "${PORT:-3000}"
