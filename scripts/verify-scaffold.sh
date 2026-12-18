#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

echo "==> 1. 检查必需目录与根文件"
REQUIRED_PATHS=(
  "README.md"
  ".gitignore"
  ".env.example"
  "go.work"
  "package.json"
  "Makefile"
  "docs/README.md"
  "apis/openapi/dispatch.openapi.yaml"
  "apis/openapi/ecommerce.openapi.yaml"
  "apis/openapi/platform.openapi.yaml"
  "apis/fragments/common.yaml"
  "packages/go-shared/go.mod"
  "packages/web-shared/package.json"
  "adapters/ecommerce/go.mod"
  "services/dispatch-api/go.mod"
  "services/edge-gateway/go.mod"
  "services/auth-service/go.mod"
  "services/catalog-service/go.mod"
  "services/billing-service/go.mod"
  "services/payment-service/go.mod"
  "services/health-service/go.mod"
  "services/admin-service/go.mod"
  "apps/docs-site/package.json"
  "apps/dashboard/package.json"
  "apps/admin/package.json"
  "migrations/000001_init.up.sql"
  "migrations/000001_init.down.sql"
  "deploy/compose/docker-compose.yml"
  "deploy/k8s/namespace.yaml"
  "deploy/cert-agent/check-cert.sh"
  ".github/workflows/ci.yml"
)

for p in "${REQUIRED_PATHS[@]}"; do
  if [[ ! -e "$p" ]]; then
    echo "MISSING: $p" >&2
    exit 1
  fi
done
echo "OK: 所有 ${#REQUIRED_PATHS[@]} 项核心脚手架路径均已就位"

echo "==> 2. 校验所有 JSON 文件语法"
node -e '
const fs = require("fs");
const files = [
  "package.json",
  "packages/web-shared/package.json",
  "packages/web-shared/tsconfig.json",
  "apps/docs-site/package.json",
  "apps/dashboard/package.json",
  "apps/dashboard/tsconfig.json",
  "apps/admin/package.json",
  "apps/admin/tsconfig.json"
];
for (const f of files) {
  JSON.parse(fs.readFileSync(f, "utf8"));
  console.log("JSON OK:", f);
}
'

echo "==> 3. 检查 Shell 脚本语法"
bash -n deploy/cert-agent/check-cert.sh
bash -n scripts/verify-scaffold.sh
echo "OK: Shell 脚本语法通过"

echo "==> 4. 可选工具检查"
if command -v go >/dev/null 2>&1; then
  bash scripts/go-check.sh vet
  bash scripts/go-check.sh test
else
  echo "SKIP: 本机未安装 go，已跳过 go vet / go test"
fi

echo "==> 脚手架校验完成"
