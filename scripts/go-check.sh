#!/usr/bin/env bash
# 对 go.work 中的每个模块执行 go vet / go test
# （工作区模式不支持 ./services/... 这类跨模块通配）
# 用法：scripts/go-check.sh {vet|test} [额外 go 参数，如 -race]
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"
export PATH="$HOME/.local/go/bin:$PATH"

cmd="${1:-}"
if [[ "$cmd" != "vet" && "$cmd" != "test" ]]; then
  echo "Usage: $0 {vet|test} [go flags...]" >&2
  exit 2
fi
shift

while read -r dir; do
  (cd "$dir" && go "$cmd" "$@" ./...)
done < <(go list -m -f '{{.Dir}}')
