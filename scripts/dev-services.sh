#!/usr/bin/env bash
# 本地开发：编译并启停全部 Go 服务（含 3 个边缘节点实例）
# 用法：scripts/dev-services.sh {build|start|stop|status}
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

export PATH="$HOME/.local/go/bin:$PATH"
export GOPROXY="${GOPROXY:-https://goproxy.cn,direct}"

BIN_DIR="tmp/bin"
LOG_DIR="tmp/logs"
SERVICES=(dispatch-api auth-service catalog-service billing-service payment-service health-service admin-service)
SERVICE_PORTS=(8081 8082 8083 8084 8085 8086 8087 8443)
# 必须与 migrations/000002_seed_dev.up.sql 中登记的节点一致，每个实例监听自己登记的 IP:Port
EDGE_NODES=(node-shared-01 node-ent-shared-01 node-dedicated-01)
EDGE_ADDRS=(127.0.0.1:8443 127.0.0.10:8443 127.0.0.20:8443)

mkdir -p "$BIN_DIR" "$LOG_DIR"

build() {
  for svc in "${SERVICES[@]}" edge-gateway; do
    go build -o "$BIN_DIR/$svc" "./services/$svc/cmd/server"
  done
  echo "build ok"
}

stop() {
  for name in "${SERVICES[@]}" edge-gateway "${EDGE_NODES[@]/#/edge-}"; do
    local pidfile="$LOG_DIR/$name.pid"
    if [[ -f "$pidfile" ]]; then
      kill "$(cat "$pidfile")" 2>/dev/null || true
      rm -f "$pidfile"
    fi
  done
  # 兜底：清理未写 pid 文件的旧进程（如早期 go run 启动的子进程）
  if command -v fuser >/dev/null 2>&1; then
    for port in "${SERVICE_PORTS[@]}"; do
      fuser -k "$port/tcp" >/dev/null 2>&1 || true
    done
  fi
  sleep 1
  echo "stopped"
}

start() {
  build
  stop
  set -a
  # shellcheck disable=SC1091
  source .env
  set +a
  for svc in "${SERVICES[@]}"; do
    nohup "$BIN_DIR/$svc" >"$LOG_DIR/$svc.log" 2>&1 &
    echo $! >"$LOG_DIR/$svc.pid"
  done
  # 每个实例显式绑定登记的 IP:Port，避免继承外部 EDGE_HTTP_ADDR（如 :8443）互相抢端口
  for i in "${!EDGE_NODES[@]}"; do
    node="${EDGE_NODES[$i]}"
    EDGE_NODE_ID="$node" EDGE_HTTP_ADDR="${EDGE_ADDRS[$i]}" \
      nohup "$BIN_DIR/edge-gateway" >"$LOG_DIR/edge-$node.log" 2>&1 &
    echo $! >"$LOG_DIR/edge-$node.pid"
  done
  sleep 2
  status
}

# probe <addr> <label> [expected nodeId]
probe() {
  local body
  if ! body="$(curl -sf "http://$1/healthz")"; then
    echo "DOWN  $1 $2"
  elif [[ -n "${3:-}" && "$body" != *"\"nodeId\":\"$3\""* ]]; then
    echo "WRONG $1 $2 (端口被其他实例占用)"
  else
    echo "UP    $1 $2"
  fi
}

status() {
  local i=0
  for svc in "${SERVICES[@]}"; do
    probe "127.0.0.1:${SERVICE_PORTS[$i]}" "$svc"
    i=$((i + 1))
  done
  for i in "${!EDGE_NODES[@]}"; do
    probe "${EDGE_ADDRS[$i]}" "edge-gateway(${EDGE_NODES[$i]})" "${EDGE_NODES[$i]}"
  done
}

case "${1:-}" in
  build | start | stop | status) "$1" ;;
  *)
    echo "Usage: $0 {build|start|stop|status}" >&2
    exit 2
    ;;
esac
