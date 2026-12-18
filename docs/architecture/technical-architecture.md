# API 代理 / 数据接口平台 — 技术架构文档

- **文档版本**：v1.0
- **编写日期**：2026-12-16
- **对应 PRD**：`docs/prd/api-platform-prd.md`
- **对应验收**：`docs/prd/mvp-checklist.md`
- **关联文档**：`docs/runtime/runtime-flows.md`、`docs/development/development-guide.md`

---

## 1. 文档目的与范围

本文描述 MVP 一期（数据 API 聚合）的技术架构决策、系统边界、组件职责、数据模型、部署拓扑与非功能落地方式。

**范围边界**：
- **In**：动态 HTTPS IP 发现、分层边缘网关、鉴权/计费/支付、电商 Adapter、健康探针、控制面前后端、文档站
- **Out**：客户自挂网关完整实现（仅模型预留）、官方多语言 SDK、私有化交付

---

## 2. 架构原则

| 原则 | 说明 |
| --- | --- |
| **两阶段调用** | 固定域名只做发现；业务流量直连 `https://<ip>:<port>`，避免业务流量单点挤在调度域名 |
| **控制面 / 数据面分离** | 账号、目录、计费、健康、管理配置走控制面；鉴权后转发、计量、上游调用走数据面边缘节点 |
| **分级隔离优先** | IP 池、上游通道、限流队列三者按 `standard` / `enterprise` 隔离；防越权靠强校验而非隐藏 IP |
| **OpenAPI 为 SSOT** | OpenAPI 3.1 同时驱动网关校验、文档站、Try-it 与错误信封契约 |
| **计费可对账** | 每笔调用具备 `requestId` 幂等键；支付回调与人工入账均可日终对账 |
| **故障快速摘除** | 探针发现异常后 ≤ 15–30s 从调度池摘除；客户端本地缓存 + 主备切换 |
| **二期可演进** | 目录与账本预留 `provider_type = platform \| customer`，复用同一调度与边缘层 |

---

## 3. 逻辑架构总览

```mermaid
flowchart TB
  subgraph ClientLayer [Client Layer]
    App[Developer Apps]
    Docs[Docs Site zh/en]
    Dash[Developer Dashboard]
    AdminUI[Admin Console]
  end

  subgraph EdgeIngress [Ingress]
    CDN[CDN / WAF]
  end

  subgraph Discovery [Discovery Plane]
    Dispatch[dispatch-api]
  end

  subgraph EdgeData [Data Plane - HTTPS IP Nodes]
    SharedPool[Shared Pool Nodes]
    EntShared[Enterprise Shared Pool]
    Dedicated[Dedicated Pool Nodes]
  end

  subgraph Control [Control Plane Services]
    AuthSvc[auth-service]
    CatalogSvc[catalog-service]
    BillingSvc[billing-service]
    PaySvc[payment-service]
    HealthSvc[health-service]
    AdminSvc[admin-service]
    NotifySvc[notify-service]
  end

  subgraph DataDeps [Data & Infra]
    PG[(PostgreSQL)]
    Redis[(Redis)]
    MQ[Message Queue]
    Obj[Object Storage]
    Obs[Metrics / Logs / Traces]
  end

  subgraph UpstreamLayer [Upstream Adapters]
    StdCh[Standard Channel]
    PremCh[Premium Channel]
    Ecom[Ecommerce Sources]
  end

  App --> CDN
  Docs --> CDN
  Dash --> CDN
  AdminUI --> CDN
  CDN --> Dispatch
  App -->|HTTPS IP SSL| SharedPool
  App -->|HTTPS IP SSL| EntShared
  App -->|HTTPS IP SSL| Dedicated
  Dispatch --> AuthSvc
  Dispatch --> HealthSvc
  SharedPool --> AuthSvc
  EntShared --> AuthSvc
  Dedicated --> AuthSvc
  SharedPool --> BillingSvc
  EntShared --> BillingSvc
  Dedicated --> BillingSvc
  SharedPool --> StdCh
  EntShared --> PremCh
  Dedicated --> PremCh
  StdCh --> Ecom
  PremCh --> Ecom
  AuthSvc --> PG
  CatalogSvc --> PG
  BillingSvc --> PG
  BillingSvc --> Redis
  PaySvc --> PG
  HealthSvc --> Redis
  HealthSvc --> PG
  AdminSvc --> PG
  BillingSvc --> MQ
  PaySvc --> MQ
  NotifySvc --> MQ
  Docs --> Obj
  Obs -.-> Dispatch
  Obs -.-> SharedPool
  Obs -.-> BillingSvc
```

### 3.1 入口划分

| 入口 | 职责 | 协议 |
| --- | --- | --- |
| `dispatch.<domain>` | 动态端点发现、控制台/调试辅助 API、Try-it 中转兜底 | HTTPS 域名证书 |
| `https://<ip>:<port>` | 业务数据 API 直连（按池分层） | HTTPS **IP SSL 证书** |
| `docs.<domain>` | SSG 文档、OpenAPI、llms.txt、Try-it | HTTPS |
| `dashboard.<domain>` | 开发者控制台 | HTTPS |
| `admin.<domain>` | 平台管理后台 | HTTPS + 强认证 |

---

## 4. 组件设计

### 4.1 dispatch-api（发现服务）

**职责**：
- `GET /v1/endpoints`：鉴权 → 读工作区 `tier` / 专属池绑定 → 过滤健康且证书有效节点 → 按权重/地域排序返回
- 签发短期 `routeToken`（HMAC/JWT，绑定 `workspaceId`、`poolId`、`tier`、`nodeSetHash`、`exp`）
- 返回 `ttlSeconds`（默认 60–300s）、`refreshAfter`、`tier`、`endpoints[]`

**性能目标**：可用性 ≥ 99.95%，P99 < 30ms；多活部署，本地缓存「健康节点快照」+ Redis 兜底。

**关键返回字段**：

```json
{
  "tier": "enterprise",
  "ttlSeconds": 120,
  "refreshAfter": 90,
  "routeToken": "rt_xxx",
  "endpoints": [
    {
      "ip": "203.0.113.10",
      "port": 443,
      "protocol": "https",
      "baseUrl": "https://203.0.113.10:443",
      "weight": 100,
      "region": "cn-east",
      "poolType": "enterprise_shared",
      "nodeId": "node_01"
    }
  ]
}
```

### 4.2 edge-gateway（边缘数据面）

部署在每个对外业务 IP 上，核心管道（按顺序）：

1. TLS 终止（IP SSL 证书）
2. 解析 `routeToken` + Token → 校验池白名单 / `tier`（失败 `403`，不计量、不转发）
3. API Key 鉴权与工作区状态校验
4. 接口目录匹配（版本、维护态、禁用）
5. 限流：工作区等级 × 接口 × Token 双层令牌桶
6. 余额/配额预检（及可选余额预占）
7. 按 `tier` 选择 Standard / Premium Adapter
8. 上游调用（超时/重试/熔断/降级策略按通道配置）
9. 按 `billingMode` 结算（`on_success` / `on_request`）+ `requestId` 幂等
10. 统一响应信封 + 可选 `X-Refresh-Endpoints`、`X-Node-Id`、`X-Tier`

**性能目标**：自身附加延迟 P99 < 50ms；一般用户池可用性 ≥ 99.5%–99.9%，大客户池 ≥ 99.95%（不含不可控上游）。

### 4.3 auth-service

- 用户账号、会话、邮件邀请
- 工作区 / 成员 / 角色（Owner / Admin / Developer / Billing）
- API Token：创建、轮换、吊销；**仅存哈希**（如 `sha256(pepper + raw)`），返回明文仅一次
- 工作区 `tier`：`standard` / `enterprise`；人工开通记录有效期与合同折扣
- 专属池绑定表：`workspace_id ↔ pool_id`

### 4.4 catalog-service

- 接口分组、路径、方法、版本、状态、定价、`billingMode`
- 通道绑定：每个逻辑接口 → Standard / Premium 上游配置（超时、重试、上游资源池 ID）
- OpenAPI 3.1 发布产物：`releaseId`、`ETag`、按语言/接口切片
- 预留字段：`provider_type`、`provider_workspace_id`

### 4.5 billing-service

- 工作区钱包（分位整数存最小货币单位，默认 CNY）
- 调用计量流水：`requestId` 唯一、原价、折扣、实扣、`tier`、`channel`、`nodeIp`
- 日汇总对账表：工作区 × 接口 × 等级
- 余额阈值告警事件
- 发票抬头与开票工单状态机

**扣费模式**：

| billingMode | 行为 |
| --- | --- |
| `on_success`（默认） | 上游业务成功才扣；失败/平台 5xx 不扣 |
| `on_request`（例外） | 请求受理后扣；平台自身故障仍不扣；文档必须显式标注 |

**防超刷建议（M0 技术方案细化）**：余额低于安全水位时采用「短时预占 + 成功确认 / 失败释放」；预占键与 `requestId` 绑定，TTL 略大于接口超时。

### 4.6 payment-service

- 微信 / 支付宝：下单、回调验签、幂等入账、超时关单
- 人工入账 / 调账：双人复核或审计日志强制留痕
- 日终渠道账单拉取与差异工单

### 4.7 health-service

三类巡检：

| 维度 | 内容 | 动作 |
| --- | --- | --- |
| IP 节点 | 存活、TLS 握手、延迟、错误率 | 异常 ≤ 15–30s 摘除；恢复灰度回切 |
| 接口 × 等级 | 成功率、延迟分位 → HEALTHY/DEGRADED/PARTIAL/ZERO/UNKNOWN | 文档展示 + 告警 |
| IP SSL 证书 | 有效性、IP 匹配、剩余天数 | ≤ 15 天告警；无效证书禁止上架 |

健康节点快照写入 Redis，供 `dispatch-api` 热读。

### 4.8 adapter 层（电商）

- `StandardChannel`：成本优先上游、共享队列、更长缓存 TTL
- `PremiumChannel`：独立高质量资源池、独立队列、更优重试与 Fallback
- Adapter 接口统一：`Invoke(ctx, apiId, params) -> Result`；内部屏蔽上游差异
- 错误映射：上游敏感信息脱敏后转为平台错误码

### 4.9 前端应用

| 应用 | 技术取向（建议） | 说明 |
| --- | --- | --- |
| docs | VitePress / SSG | zh + en；OpenAPI 驱动；Try-it |
| dashboard | React/Vue SPA | 余额、Keys、用量、充值、发票、团队 |
| admin | React/Vue SPA | 节点池、证书、通道、等级、支付对账、发票、公告 |

---

## 5. 数据架构

### 5.1 存储选型

| 组件 | 用途 |
| --- | --- |
| **PostgreSQL** | 账号、工作区、目录、钱包、流水、支付单、发票、节点/池配置、审计日志（事务强一致） |
| **Redis** | Token 热缓存、限流计数、余额水位缓存、健康节点快照、`routeToken` 黑名单/吊销、分布式锁 |
| **消息队列**（Kafka / RabbitMQ / NATS 择一） | 计量异步落账补偿、支付回调后置处理、告警通知、对账任务 |
| **对象存储** | OpenAPI 产物、电子发票 PDF、导出流水文件 |
| **可观测性** | Prometheus + Grafana + Loki/ELK + OpenTelemetry |

### 5.2 核心实体（逻辑模型）

```text
User ──< Membership >── Workspace
                          ├── tier (standard|enterprise)
                          ├── contract_discount
                          ├── Wallet / Ledger
                          ├── ApiToken[]
                          └── DedicatedPoolBinding?

IpNode ──> IpPool (shared|enterprise_shared|dedicated)
IpPool ── WorkspaceBinding? (dedicated only)
IpNode ── Certificate (ip_ssl, not_after, status)

ApiDefinition ── ApiVersion
ApiVersion ── ChannelBinding (standard|premium)
ApiVersion ── Pricing (by tier)
ApiVersion ── billing_mode

PaymentOrder ──> WalletCredit
InvoiceRequest ── InvoiceProfile
CallMeter (request_id UNIQUE)
```

### 5.3 关键表字段要点（示意）

**workspaces**：`id`, `name`, `tier`, `tier_expires_at`, `discount_bps`, `status`, `provider_type`(预留)

**api_tokens**：`id`, `workspace_id`, `name`, `token_hash`, `token_suffix`, `expires_at`, `revoked_at`, `last_used_at`

**ip_nodes**：`id`, `ip`, `port`, `region`, `pool_id`, `weight`, `status`, `cert_not_after`, `cert_status`

**route 相关不落长表**：`routeToken` 为签名短凭证，边缘本地验签；吊销时可写 Redis 黑名单

**call_meters**：`request_id`, `workspace_id`, `api_id`, `tier`, `channel`, `node_ip`, `billing_mode`, `list_price`, `discount_bps`, `amount`, `charged`, `result_code`, `latency_ms`, `created_at`

---

## 6. 安全架构

| 威胁 | 对策 |
| --- | --- |
| 蹭大客户 IP | 边缘强制 `Token → tier/pool` + `routeToken` 校验；失败 `403` |
| Token 泄露 | 哈希存储、可吊销轮换、文档仅 suffix、传输全 HTTPS |
| 支付回调伪造 | 渠道验签、金额/商户号校验、幂等入账 |
| 日志泄露上游/隐私 | 脱敏、保留周期可配、控制面安全响应头 |
| 调度雪崩 | 客户端退避刷新；发现服务多活 + 本地健康快照 |
| 证书失效 | 上架门禁 + 临期告警 + 自动续期流程 |

控制面与数据面均强制 TLS；管理后台额外要求强会话、IP 允许列表（可选）与操作审计。

---

## 7. 部署拓扑

### 7.1 建议环境

| 环境 | 用途 |
| --- | --- |
| `local` | 开发者本机 Docker Compose |
| `dev` | 联调 |
| `staging` | 预发、支付沙箱、演练 |
| `prod` | 生产多活 |

### 7.2 生产拓扑要点

```text
                    ┌──────── CDN/WAF ────────┐
                    │  docs / dashboard /     │
                    │  admin / dispatch       │
                    └───────────┬─────────────┘
                                │
              ┌─────────────────┼─────────────────┐
              ▼                 ▼                 ▼
        dispatch-api      control-plane      edge nodes
        (多活 K8s)        (K8s Services)     (独立公网 IP)
                                │                 │
                                ▼                 ▼
                          PG / Redis / MQ    Upstream Adapters
```

- **边缘节点**：每台绑定独立公网 IP + IP SSL 证书；按池标签调度（shared / enterprise_shared / dedicated）
- **控制面**：无状态服务水平扩展；PostgreSQL 主从；Redis 集群
- **证书**：CI/CD 或专用 cert-agent 负责申请/续期/热加载；未通过检验禁止加入调度

### 7.3 配置与密钥

- 应用配置：环境变量 + 配置中心（或 K8s ConfigMap/Secret）
- 密钥：支付商户密钥、`routeToken` HMAC 密钥、DB 凭证进 Secret Manager
- 禁止将密钥写入镜像或前端包

---

## 8. 可观测性与 SLO

| 信号 | 关键指标 |
| --- | --- |
| RED（服务） | QPS、错误率、P50/P99 延迟（dispatch / edge / billing） |
| 节点池 | 每池可用 IP 数、摘除次数、灰度回切次数 |
| 证书 | 临期数量、校验失败次数 |
| 计费 | 扣费成功率、幂等冲突、余额不足拒呼率、支付入账延迟 |
| 通道 | Standard vs Premium 成功率/延迟分位差异 |
| 追踪 | `requestId` 贯穿发现→边缘→Adapter→计费 |

**SLO 对齐 PRD**：发现 ≥ 99.95% / P99 < 30ms；边缘附加延迟 P99 < 50ms；摘除时效 ≤ 30s。

---

## 9. 技术选型建议（MVP）

> 下列为推荐默认栈，可在 M0 评审替换，但需保持组件边界不变。

| 层级 | 建议 |
| --- | --- |
| 语言 | 控制面 / 边缘网关：**Go** 或 **Java（Spring）**；前端：**TypeScript** |
| API | REST + OpenAPI 3.1 |
| 网关实现 | 自研轻量边缘进程（或基于 Envoy/自研 Filter，MVP 优先自研可控） |
| ORM/迁移 | Go: sqlc/ent + golang-migrate；Java: MyBatis/JPA + Flyway |
| 文档 | VitePress + openapi-typescript / Redocly |
| CI | GitHub Actions / 同类：lint、单测、镜像构建、OpenAPI breaking change 检查 |

---

## 10. 二期演进预留

1. `provider_type = customer`：客户上传 OpenAPI、注册 Upstream、代理 Path
2. 抽成分账字段接入现有 `call_meters` / 钱包流水
3. 复用现有三级 IP 池与 `dispatch-api`，无需推倒调度层
4. Webhook、沙箱环境与 ISV 市场在控制面扩展，不侵入边缘核心管道

---

## 11. 文档索引

| 文档 | 路径 |
| --- | --- |
| PRD | `docs/prd/api-platform-prd.md` |
| MVP Checklist | `docs/prd/mvp-checklist.md` |
| 决策记录 | `docs/prd/open-questions.md` |
| 运行流程 | `docs/runtime/runtime-flows.md` |
| 开发文档 | `docs/development/development-guide.md` |
