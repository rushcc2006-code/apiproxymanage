# API 代理 / 数据接口平台 — 测试文档

- **文档版本**：v1.0
- **编写日期**：2026-12-17
- **对应 PRD**：`docs/prd/api-platform-prd.md`
- **对应验收**：`docs/prd/mvp-checklist.md`（AC-01 ~ AC-17）
- **对应架构 / 流程 / 开发**：`docs/architecture/technical-architecture.md`、`docs/runtime/runtime-flows.md`、`docs/development/development-guide.md`

---

## 1. 文档目的与范围

本文定义 MVP 一期的测试策略、环境、用例体系、里程碑准出测试、缺陷分级与回归范围，确保「两阶段动态 HTTPS IP 调用 + 客户分层 QoS + 计费支付」在 M4 正式售卖前可验证、可复现、可对账。

**In Scope**：
- 单元 / 契约 / 集成 / 端到端 / 演练 / 性能 / 安全冒烟
- AC-01 ~ AC-17 全量映射
- 本地脚手架冒烟与 staging 验收

**Out of Scope**：
- 客户自挂网关（二期）完整测试
- 官方多语言 SDK 包测试
- 真实付费上游无节流压测（CI 禁止）

---

## 2. 测试原则

| 原则 | 说明 |
| --- | --- |
| **验收对齐** | 每个 P0 能力至少有一条可自动或可半自动执行的用例，映射到 AC 编号 |
| **契约优先** | OpenAPI 3.1 为 SSOT；契约测试失败即阻断合并 |
| **计费零差错** | 扣费、支付、对账相关缺陷默认 P0；`requestId` 幂等必须覆盖 |
| **防越权优先** | 蹭大客户 IP / 伪造 `routeToken` 必须 100% `403` 且不扣费 |
| **可观测可排障** | 失败用例保留 `requestId`、`workspaceId`、`tier`、`nodeIp`、`channel` |
| **禁止硬编码 IP** | 示例与自动化一律先调发现接口，再直连业务节点 |

---

## 3. 测试金字塔与工具

```text
        ┌─────────────┐
        │  E2E / 演练  │  staging + 真实/专用 HTTPS IP
        ├─────────────┤
        │   集成测试    │  testcontainers / Compose
        ├─────────────┤
        │ 契约 / API   │  OpenAPI + Redocly + 响应断言
        ├─────────────┤
        │   单元测试    │  go test / 前端 typecheck
        └─────────────┘
```

| 层级 | 工具建议 | CI 要求 |
| --- | --- | --- |
| 单元 | `go test`、Jest/Vitest（前端后续） | PR 必跑 |
| 契约 | `@redocly/cli lint`、schemathesis / 自研断言 | PR 必跑 |
| 集成 | Docker Compose + Go 集成测试 | main/develop 或 nightly |
| E2E | 脚本 / Playwright（Try-it） | M2+ staging |
| 性能 | k6 / vegeta | M1 骨架压测、M4 准入 |
| 演练 | 手工 + Runbook | M3/M4 准出报告 |

**现有可立即执行的单测（脚手架已含）**：
- `packages/go-shared/authsdk`：`routeToken` 签发验签、池防越权
- `services/billing-service/internal/pricing`：整数分折扣、`ShouldCharge` 三类口径

```bash
export PATH="$HOME/.local/go/bin:$PATH"
go test ./packages/go-shared/... ./services/billing-service/...
```

---

## 4. 测试环境

| 环境 | 用途 | 数据与支付 | HTTPS IP |
| --- | --- | --- | --- |
| **local** | 开发冒烟、单元/集成 | mock 上游；支付关闭或 mock | 可用 HTTP 回退（仅本地） |
| **dev** | 联调 | mock / 录制流量 | 测试 IP + 公信或临时证书策略按 M0 |
| **staging** | 验收、E2E、演练 | 微信/支付宝**沙箱**；人工入账可用 | **必须**公信 IP SSL |
| **prod** | 小流量试运行（M4） | 真实支付小额；双人复核调账 | 公信 IP SSL + 证书巡检 |

### 4.1 本地冒烟前置

```bash
cp -n .env.example .env
docker compose -f deploy/compose/docker-compose.yml up -d
# 启动 8 个 Go 服务后执行健康检查
curl -s http://127.0.0.1:8081/healthz
curl -s "http://127.0.0.1:8081/v1/endpoints?token=demo-token&service=ecommerce"
```

| 组件 | 本地地址 |
| --- | --- |
| PostgreSQL / Redis / NATS | `5432` / `6379` / `4222` |
| dispatch-api | `:8081` |
| edge-gateway | `:8443`（本地可无 TLS） |
| auth / catalog / billing / payment / health / admin | `:8082`–`:8087` |

---

## 5. 用例编号与优先级

- **编号格式**：`TC-{模块}-{序号}`，并标注映射 `AC-xx` / 里程碑
- **优先级**：
  - **P0**：防越权、扣费正确性、支付幂等、发现可用性、证书准入
  - **P1**：文档/Try-it、健康展示、发票闭环、性能 SLO
  - **P2**：体验与边界增强

---

## 6. 功能测试用例（映射 AC）

### 6.1 动态发现与分层直连（AC-01 ~ AC-05）

| ID | 映射 | 优先级 | 前置 | 步骤摘要 | 期望 |
| --- | --- | --- | --- | --- | --- |
| TC-DISC-01 | AC-01 | P0 | standard 工作区 Token | `GET /v1/endpoints?token=...&service=ecommerce` | 仅 `poolType=shared`；`protocol=https`；`ttlSeconds`∈[60,300]；含 `refreshAfter`、`weight`、`routeToken`、`baseUrl` |
| TC-DISC-02 | AC-02 | P0 | enterprise + 未绑专属池 | 同上 | 返回 `enterprise_shared`（或高质量池约定值）；含主+备 |
| TC-DISC-03 | AC-02 | P0 | enterprise + 已绑 dedicated | 同上 | 优先/仅返回 `dedicated` 主备；`routeToken.poolId` 匹配 |
| TC-DISC-04 | AC-01 | P0 | 无效/吊销 Token | 调发现接口 | `401`；无节点列表泄露 |
| TC-EDGE-01 | AC-03 | P0 | staging 真实节点 | cURL/Python **不**跳过 TLS 校验直连 `https://<ip>` | 握手成功；证书匹配该 IP |
| TC-EDGE-02 | AC-04 | P0 | standard Token + 已知大客户 IP | 省略/伪造 `routeToken` 直连 | HTTP `403`；无上游转发；无扣费流水 |
| TC-EDGE-03 | AC-04 | P0 | enterprise A Token 访问 enterprise B 专属池 IP | 直连 B 节点 | `403`；不扣费 |
| TC-EDGE-04 | AC-05 | P0 | 同接口 standard vs enterprise | 各调一次电商商品详情 | 日志/响应头：`tier`、`channel=standard|premium`、`nodeIp` 正确；限流配额不同 |

### 6.2 健康、摘除与证书（AC-06 ~ AC-09）

| ID | 映射 | 优先级 | 步骤摘要 | 期望 |
| --- | --- | --- | --- | --- |
| TC-HLTH-01 | AC-06 | P0 | kill 某 edge 进程或断端口；每秒轮询发现接口 | ≤30s 该 IP 从列表消失；客户端切备或刷新成功 |
| TC-HLTH-02 | AC-07 | P0 | 恢复节点后观察权重 | 先低权重回切；错误率无突增；最终恢复正常权重 |
| TC-CERT-01 | AC-08 | P0 | Admin 上架无证书/无效证书节点 | 拒绝上架；不可出现在发现结果 |
| TC-CERT-02 | AC-08 | P0 | 模拟 `cert_not_after` ≤15 天 | 触发告警；`check-cert.sh` 返回非 0 |
| TC-HLTH-03 | AC-09 | P1 | 打开维护模式 | 网关约定维护码（如 503）；文档 Banner 同步；健康 API/页展示合理状态 |

### 6.3 账号、计费、支付、发票（AC-10 ~ AC-14）

| ID | 映射 | 优先级 | 步骤摘要 | 期望 |
| --- | --- | --- | --- | --- |
| TC-TEAM-01 | AC-10 | P0 | 团队成员调用扣团队钱包；移除成员后再调 | 扣团队余额；移除后鉴权失败/策略失效 |
| TC-PAY-01 | AC-11 | P0 | 微信/支付宝沙箱下单→支付→回调 | 订单 `paid`；钱包入账一次 |
| TC-PAY-02 | AC-11 | P0 | 同一回调重放 3 次 | 余额只增加一次（幂等） |
| TC-PAY-03 | AC-11 | P0 | Admin 人工入账/调账 | 余额正确；审计日志含操作者与前后值 |
| TC-BILL-01 | AC-12 | P0 | `on_success` + 上游业务失败 | `charged=false` |
| TC-BILL-02 | AC-12 | P0 | `on_request` 例外接口成功受理 | `charged=true`；文档/OpenAPI 有标注 |
| TC-BILL-03 | AC-12 | P0 | 模拟网关 5xx / 节点切换失败 | **不扣费**；同 `requestId` 不重复扣 |
| TC-BILL-04 | AC-13 | P0 | enterprise 合同折扣 8000 bps 调用 | 流水：`list_price`、`discount_bps`、`amount`、`tier`、`channel` |
| TC-BILL-05 | AC-13 | P0 | 余额不足 | 明确错误码拒呼；不产生错误扣费 |
| TC-INV-01 | AC-14 | P1 | 导出流水 vs 日汇总 vs 渠道账单 | 三方一致，差额为 0 |
| TC-INV-02 | AC-14 | P1 | Billing 提交发票→后台签发/驳回 | 状态机 `pending→issued/rejected` 闭环 |

### 6.4 文档与 OpenAPI（AC-15 ~ AC-17）

| ID | 映射 | 优先级 | 步骤摘要 | 期望 |
| --- | --- | --- | --- | --- |
| TC-DOC-01 | AC-15 | P1 | lint OpenAPI；抽样对比网关行为 | releaseId/ETag、信封、扣费标注一致；`/llms.txt`、`.md`、CORS OK |
| TC-DOC-02 | AC-16 | P1 | 切换 zh/en | 接入指南、分级说明、Roadmap（含二期自挂）完整 |
| TC-DOC-03 | AC-17 | P1 | Try-it 登录选 Key（仅 suffix）或手填 Token | UI 展示 Step1→Step2；回显 `nodeIp`；6 语言模板可跑 |

---

## 7. 非功能与安全测试

### 7.1 性能（对齐 PRD SLO）

| ID | 指标 | 目标 | 方法 |
| --- | --- | --- | --- |
| TC-PERF-01 | 发现接口可用性 / 延迟 | ≥99.95%；P99 &lt; 30ms | staging 压测 + 监控 |
| TC-PERF-02 | 边缘附加延迟 | P99 &lt; 50ms | 对比直连 mock 上游 vs 经网关 |
| TC-PERF-03 | 故障摘除时效 | ≤15–30s | 与 TC-HLTH-01 合并 |
| TC-PERF-04 | 限流准确性 | 超限返回 `429`；大客户优先 | 双工作区并发 |

### 7.2 安全冒烟（P0）

| ID | 场景 | 期望 |
| --- | --- | --- |
| TC-SEC-01 | 日志/响应不含 Token 明文与上游密钥 | 抽样日志与错误 `message` 脱敏 |
| TC-SEC-02 | 支付回调篡改签名 | 拒绝入账并告警 |
| TC-SEC-03 | 管理后台未授权改 `tier`/调账 | `401/403`；无审计误记成功 |
| TC-SEC-04 | 发现接口刷接口 | 限频 + 退避，防雪崩 |

---

## 8. 按里程碑的测试准出

| 里程碑 | 必跑用例集 | 准出门槛 |
| --- | --- | --- |
| **M0** | 证书单节点 TLS 手工验证；OpenAPI 草案评审 | 测试 IP 标准 TLS 通过；契约冻结 |
| **M1** | TC-DISC-01~04、TC-EDGE-02~04、TC-PERF-01/02（骨架） | 两阶段调通；越权 100% `403`；发现/附加延迟达标 |
| **M2** | TC-BILL-01~05、TC-PAY-01~03、TC-DOC-01~03、AC-05 | 三类扣费 + 支付幂等 + Try-it 联调通过 |
| **M3** | TC-HLTH-01~03、TC-CERT-01~02、TC-INV-02、Admin 回归 | 摘除 ≤30s；无效证书不可上架；发票闭环 |
| **M4** | **AC-01~AC-17 全量** + 演练报告 + 对账 | Checklist 全勾选；试运行对账 0 差额 |

---

## 9. 本地脚手架冒烟清单（当前可执行）

> 适用于 Monorepo 骨架已启动时的日冒烟；**不替代** AC 全量验收。

| # | 检查项 | 命令 / 操作 | 通过标准 |
| --- | --- | --- | --- |
| S-01 | Compose 三件套 | `docker compose -f deploy/compose/docker-compose.yml ps` | postgres/redis/nats Up（healthy） |
| S-02 | 八服务健康 | `curl` 各 `:8081`–`:8087`、`:8443` 的 `/healthz` | `code=0` |
| S-03 | 发现骨架 | `GET /v1/endpoints?token=demo-token` | 返回 `endpoints`、`ttlSeconds`、`routeToken` |
| S-04 | 防越权单测 | `go test ./packages/go-shared/authsdk/...` | PASS（含专属池拒绝） |
| S-05 | 计费口径单测 | `go test ./services/billing-service/internal/pricing/...` | PASS（成功才扣 / 5xx 不扣） |
| S-06 | OpenAPI lint | `make openapi-lint` 或 Redocly | 无 error |
| S-07 | 脚手架完整性 | `npm run verify:scaffold` | 31 项路径 + JSON/Shell OK |
| S-08 | M1 两阶段调用 / 越权 / Token 生命周期 | `bash scripts/dev-services.sh start && bash scripts/smoke-m1.sh` | 22 项全部 PASS，退出码 0 |

**一键冒烟示例**：

```bash
export PATH="$HOME/.local/go/bin:$PATH"
npm run verify:scaffold
go test ./packages/go-shared/... ./services/billing-service/...
for p in 8081 8443 8082 8083 8084 8085 8086 8087; do
  curl -sf "http://127.0.0.1:${p}/healthz" >/dev/null && echo "OK :$p" || echo "FAIL :$p"
done
curl -s "http://127.0.0.1:8081/v1/endpoints?token=demo-token&service=ecommerce" | head -c 400
```

---

## 10. 缺陷分级与处理

| 级别 | 定义 | 示例 | 处理 |
| --- | --- | --- | --- |
| **P0** | 资金/安全/核心不可用 | 重复扣费、越权进大客户池、支付入账错误、发现全挂 | 阻断发布；24h 内修复或回滚 |
| **P1** | 主流程受损但有规避 | 摘除超时、Try-it 失败、折扣流水缺字段 | 当前里程碑准出前必须关闭 |
| **P2** | 体验/文案/非阻断 | 文档错别字、次要 UI | 可进技术债，跟踪迭代 |
| **P3** | 建议项 | 观测面板优化 | 按需 |

缺陷报告必填：`环境`、`AC/TC 编号`、`requestId`、`复现步骤`、`期望/实际`、`日志片段（已脱敏）`。

---

## 11. 回归范围建议

| 变更类型 | 最小回归 |
| --- | --- |
| 边缘管道 / `routeToken` / 池模型 | TC-DISC-*、TC-EDGE-02~04、S-04 |
| 计费 / 定价 / 折扣 | TC-BILL-*、S-05、对账抽样 |
| 支付回调 | TC-PAY-01~02 |
| 健康探针 / 证书 | TC-HLTH-*、TC-CERT-* |
| OpenAPI / 文档 | TC-DOC-*、openapi-lint |
| 任意合并到 `main` | S-01~S-08 + 相关 P0 自动化 |

---

## 12. 测试数据约定

| 数据 | 约定 |
| --- | --- |
| 金额 | 一律整数**分**；断言禁用浮点相等 |
| 时区 | 展示 `Asia/Shanghai`；比较可用 UTC |
| Token | 仅测试库；日志断言「无完整明文」 |
| 上游 | CI 用 mock；staging 可用录制流量；禁止无节流打真实付费源 |
| `requestId` | 幂等用例固定复用；成功重试用例使用新 ID |

---

## 13. 交付物与报告

每个里程碑准出需归档：

1. 本测试文档版本号 + 执行记录（通过/失败用例表）
2. 自动化报告（CI 链接或 `go test` 输出）
3. M3/M4：**演练报告**（杀节点、越权、支付重放、证书临期）
4. M4：**对账报告**（工作区 × 接口 × 等级，差额 0）
5. 未关闭 P0/P1 缺陷列表（应为空）

---

## 14. 相关文档索引

| 文档 | 路径 |
| --- | --- |
| MVP 验收 AC | `docs/prd/mvp-checklist.md` |
| 运行流程（排障字段） | `docs/runtime/runtime-flows.md` |
| 开发测试策略摘要 | `docs/development/development-guide.md` §8 |
| 技术架构 SLO | `docs/architecture/technical-architecture.md` §8 |
