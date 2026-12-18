#!/usr/bin/env bash
# M1 冒烟：两阶段调用、分级通道、越权 403、Token 创建/吊销即时生效
# 前置：scripts/dev-services.sh start（含 3 个边缘节点实例）且已写入 000002 种子数据
set -uo pipefail

DISPATCH="${DISPATCH:-http://127.0.0.1:8081}"
AUTH="${AUTH:-http://127.0.0.1:8082}"
STD_TOKEN="${STD_TOKEN:-tok_standard_demo}"
ENT_TOKEN="${ENT_TOKEN:-tok_enterprise_demo}"
ENT_SHARED_BASE="${ENT_SHARED_BASE:-https://127.0.0.10:8443}"
# 本地边缘节点没有 IP SSL 证书，默认把下发的 https 改为 http 访问；staging 设为 0
SMOKE_PLAIN_HTTP="${SMOKE_PLAIN_HTTP:-1}"

BODY="$(mktemp)"
trap 'rm -f "$BODY"' EXIT
PASS=0
FAIL=0

jget() {
  python3 -c '
import json, sys
d = json.load(sys.stdin)
for k in sys.argv[1].split("."):
    if d is None:
        break
    d = d[int(k)] if isinstance(d, list) and int(k) < len(d) else (d.get(k) if isinstance(d, dict) else None)
print("" if d is None else d)
' "$1" 2>/dev/null
}

expect() {
  if [[ "$2" == "$3" ]]; then
    PASS=$((PASS + 1))
    printf 'PASS  %s\n' "$1"
  else
    FAIL=$((FAIL + 1))
    printf 'FAIL  %s (want=%s got=%s)\n' "$1" "$2" "$3"
  fi
}

to_local() {
  local url="$1"
  if [[ "$SMOKE_PLAIN_HTTP" == "1" ]]; then
    url="${url/https:/http:}"
  fi
  echo "$url"
}

# 用法：edge_call <baseUrl> <apiToken> <routeToken>，输出 HTTP 状态码，响应体写入 $BODY
edge_call() {
  local base
  base="$(to_local "$1")"
  local args=(-s -o "$BODY" -w '%{http_code}')
  if [[ -n "$3" ]]; then
    args+=(-H "X-Route-Token: $3")
  fi
  curl "${args[@]}" "$base/v1/ecommerce/products/p1001?platform=demo_mall&token=$2"
}

echo "== 阶段一：动态端点发现 =="
std_json="$(curl -s "$DISPATCH/v1/endpoints?token=$STD_TOKEN&service=ecommerce")"
ent_json="$(curl -s "$DISPATCH/v1/endpoints?token=$ENT_TOKEN&service=ecommerce")"
std_base="$(jget data.endpoints.0.baseUrl <<<"$std_json")"
std_rt="$(jget data.routeToken <<<"$std_json")"
ent_base="$(jget data.endpoints.0.baseUrl <<<"$ent_json")"
ent_rt="$(jget data.routeToken <<<"$ent_json")"

expect "AC-01 一般用户 tier=standard" standard "$(jget data.tier <<<"$std_json")"
expect "AC-01 一般用户只拿到共享池节点" shared "$(jget data.endpoints.0.poolType <<<"$std_json")"
expect "AC-02 大客户 tier=enterprise" enterprise "$(jget data.tier <<<"$ent_json")"
expect "AC-02 已绑专属池的大客户拿到专属节点" dedicated "$(jget data.endpoints.0.poolType <<<"$ent_json")"
expect "发现接口拒绝无效 Token" 401 "$(curl -s -o /dev/null -w '%{http_code}' "$DISPATCH/v1/endpoints?token=tok_not_exist")"

echo "== 阶段二：直连边缘节点与分级通道 =="
expect "一般用户直连共享节点成功" 200 "$(edge_call "$std_base" "$STD_TOKEN" "$std_rt")"
expect "AC-05 一般用户走 standard 通道" standard "$(jget data.channel <"$BODY")"
expect "大客户直连专属节点成功" 200 "$(edge_call "$ent_base" "$ENT_TOKEN" "$ent_rt")"
expect "AC-05 大客户走 premium 通道" premium "$(jget data.channel <"$BODY")"

echo "== AC-04 防越权 =="
expect "一般用户拿自己的 routeToken 直连专属节点 -> 403" 403 "$(edge_call "$ent_base" "$STD_TOKEN" "$std_rt")"
expect "一般用户盗用大客户 routeToken 直连专属节点 -> 403" 403 "$(edge_call "$ent_base" "$STD_TOKEN" "$ent_rt")"
expect "一般用户直连大客户高质量共享节点 -> 403" 403 "$(edge_call "$ENT_SHARED_BASE" "$STD_TOKEN" "$std_rt")"
expect "缺少 routeToken -> 403" 403 "$(edge_call "$std_base" "$STD_TOKEN" "")"
expect "伪造 routeToken -> 403" 403 "$(edge_call "$std_base" "$STD_TOKEN" "rt_forged.signature")"
expect "routeToken 有效但 API Token 无效 -> 401" 401 "$(edge_call "$std_base" "tok_not_exist" "$std_rt")"

echo "== Token 生命周期（创建 / 吊销即时生效）=="
create_json="$(curl -s -X POST "$AUTH/v1/workspaces/1/tokens" \
  -H 'Content-Type: application/json' \
  -d '{"name":"smoke-m1","remark":"scripts/smoke-m1.sh"}')"
new_token="$(jget data.token <<<"$create_json")"
new_id="$(jget data.item.id <<<"$create_json")"
expect "创建 Token 返回明文（tok_ 前缀）" tok_ "${new_token:0:4}"

list_json="$(curl -s "$AUTH/v1/workspaces/1/tokens")"
leaked=0
if [[ -n "$new_token" && "$list_json" == *"$new_token"* ]]; then
  leaked=1
fi
expect "Token 列表不回显明文" 0 "$leaked"

new_disc="$(curl -s "$DISPATCH/v1/endpoints?token=$new_token&service=ecommerce")"
new_rt="$(jget data.routeToken <<<"$new_disc")"
expect "新 Token 可调用发现接口" 0 "$(jget code <<<"$new_disc")"
expect "新 Token 可直连业务节点" 200 "$(edge_call "$std_base" "$new_token" "$new_rt")"

revoke_json="$(curl -s -X POST "$AUTH/v1/workspaces/1/tokens/$new_id/revoke")"
expect "吊销 Token 成功" 0 "$(jget code <<<"$revoke_json")"
expect "吊销后发现接口 -> 401" 401 "$(curl -s -o /dev/null -w '%{http_code}' "$DISPATCH/v1/endpoints?token=$new_token")"
expect "吊销后持未过期 routeToken 直连 -> 401" 401 "$(edge_call "$std_base" "$new_token" "$new_rt")"

echo
echo "结果：PASS=$PASS FAIL=$FAIL"
[[ "$FAIL" -eq 0 ]]
