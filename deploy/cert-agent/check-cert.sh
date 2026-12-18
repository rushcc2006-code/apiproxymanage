#!/usr/bin/env bash
set -euo pipefail

# 用法：check-cert.sh <ip> [port=443] [warn_days=15]
TARGET_IP="${1:-}"
TARGET_PORT="${2:-443}"
WARN_DAYS="${3:-15}"

if [[ -z "$TARGET_IP" ]]; then
  echo "Usage: $0 <ip> [port=443] [warn_days=15]" >&2
  exit 2
fi

if ! command -v openssl >/dev/null 2>&1; then
  echo "ERROR: openssl is required" >&2
  exit 2
fi

END_DATE=$(echo | openssl s_client -connect "${TARGET_IP}:${TARGET_PORT}" 2>/dev/null \
  | openssl x509 -noout -enddate 2>/dev/null \
  | cut -d= -f2)

if [[ -z "$END_DATE" ]]; then
  echo "CRITICAL: failed to retrieve TLS certificate from ${TARGET_IP}:${TARGET_PORT}" >&2
  exit 1
fi

END_EPOCH=$(date -d "$END_DATE" +%s)
NOW_EPOCH=$(date +%s)
DAYS_LEFT=$(( (END_EPOCH - NOW_EPOCH) / 86400 ))

echo "IP=${TARGET_IP}:${TARGET_PORT} NOT_AFTER=${END_DATE} DAYS_LEFT=${DAYS_LEFT}"

if (( DAYS_LEFT <= WARN_DAYS )); then
  echo "ALERT: certificate expires in ${DAYS_LEFT} days (threshold=${WARN_DAYS})" >&2
  exit 1
fi
