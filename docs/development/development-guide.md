# API 代理 / 数据接口平台 — 开发文档

- **文档版本**：v1.0
- **编写日期**：2026-12-16
- **对应架构**：`docs/architecture/technical-architecture.md`
- **对应流程**：`docs/runtime/runtime-flows.md`
- **对应 PRD**：`docs/prd/api-platform-prd.md`

---

## 1. 目标读者与文档用途

面向即将进入 **M1+** 编码的研发、测试与 DevOps：约定仓库结构、本地环境、分支与提交规范、服务开发约定、OpenAPI 工作流、测试策略、按里程碑的实施顺序与 Definition of Done。

> 当前仓库已冻结需求文档；编码启动前请确认 M0 细化项（证书 CA、支付商户、电商首批接口清单、大客户门槛参数）。

---

## 2. 推荐仓库与目录结构

建议 Monorepo（可按团队习惯拆多仓，但边界保持一致）：

```text
.
├── docs/
│   ├── prd/                          # 产品需求与验收
│   ├── architecture/                 # 技术架构
│   ├── runtime/                      # 运行流程
│   └── development/                  # 本文档
├── apis/
│   ├── openapi/
│   │   ├── dispatch.openapi.yaml     # 发现 API
│   │   ├── ecommerce.openapi.yaml    # 电商业务 API（servers 动态 baseUrl）
│   │   └── platform.openapi.yaml     # 控制台/管理 API（可分拆）
│   └── fragments/                    # 公共 schema / 错误码
├── services/
│   ├── dispatch-api/
│   ├── edge-gateway/
│   ├── auth-service/
│   ├── catalog-service/
│   ├── billing-service/
│   ├── payment-service/
│   ├── health-service/
│   └── admin-service/                # 或与 BFF 合并
├── adapters/
│   └── ecommerce/
│       ├── standard/
│       └── premium/
├── apps/
│   ├── docs-site/                    # VitePress zh/en
│   ├── dashboard/
│   └── admin/
├── packages/                         # 共享库：errors、auth-sdk、otel、openapi gen
├── deploy/
│   ├── compose/                      # 本地依赖
│   ├── helm/ 或 k8s/
│   └── cert-agent/                   # IP SSL 申请续期
├── scripts/
└── README.md
```

---

## 3. 技术栈与工具链（默认建议）

| 类别 | 建议 |
| --- | --- |
| 后端语言 | Go 1.22+ 或 Java 21+（团队统一即可） |
| 前端 | TypeScript + React/Vue；文档站 VitePress |
| DB | PostgreSQL 16 |
| 缓存 | Redis 7 |
| 队列 | Kafka / RabbitMQ / NATS（三选一，全项目统一） |
| API 契约 | OpenAPI 3.1 + Spectral/Redocly lint |
| 迁移 | golang-migrate / Flyway |
| 容器 | Docker + Compose；部署 Kubernetes |
| 可观测 | OpenTelemetry + Prometheus |
| 质量门禁 | unit test、契约测试、OpenAPI breaking check、lint |

---

## 4. 本地开发环境

### 4.1 依赖启动

```bash
# 示例：启动 PG / Redis / MQ
docker compose -f deploy/compose/docker-compose.yml up -d
```

### 4.2 环境变量（示例）

```bash
APP_ENV=local
HTTP_ADDR=:8080
DATABASE_URL=postgres://app:app@localhost:5432/apiplat?sslmode=disable
REDIS_URL=redis://localhost:6379/0
ROUTE_TOKEN_HMAC_SECRET=dev-only-change-me
TOKEN_PEPPER=dev-only-pepper
PAYMENT_WECHAT_ENABLED=false
PAYMENT_ALIPAY_ENABLED=false
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4317
```

### 4.3 数据库迁移

```bash
# 示例
make migrate-up
make migrate-down
```

规则：
- 所有 schema 变更必须有迁移文件
- 禁止手工改生产库表结构
- 预留字段一期即可建好：`provider_type`、自动升级规则位等

### 4.4 本地模拟边缘 IP

开发期可用：
- `edge-gateway` 监听 `127.0.0.1:8443`，使用 mkcert/自签 **仅限 local**
- staging/prod 必须走公信 IP SSL；CI 应用例区分 `InsecureSkipVerify`（禁止带入生产配置）

---

## 5. 分支、提交与 Code Review

| 分支 | 用途 |
| --- | --- |
| `main` | 稳定可发布 |
| `develop`（可选） | 集成分支 |
| `feat/*` `fix/*` `chore/*` | 特性 / 修复 / 杂项 |

**提交信息**：约定式提交，例如：

```text
feat(dispatch): return dedicated pool endpoints for enterprise workspaces
fix(billing): skip charge on gateway 5xx for on_success APIs
docs(openapi): mark billingMode on ecommerce product detail
```

**CR 必查**：
- 是否破坏 OpenAPI / 错误码兼容
- 计费路径是否可能重复扣费
- 边缘是否存在未鉴权池访问
- 日志是否含 Token 明文或上游敏感字段
- 迁移是否可回滚

---

## 6. 服务开发约定

### 6.1 API 设计

- 对外业务 API 与发现 API 必须先改 OpenAPI，再写实现（Contract-first）
- 统一信封：`code` / `message` / `data` / `requestId` / `recordTime`
- 破坏性变更：升路径版本；弃用期默认 ≥ 30 天
- 业务 `servers` 不得写死 IP；文档注明由发现接口替换 `baseUrl`

### 6.2 鉴权与 Token

- 原始 Token 仅创建时返回一次；DB 存 `token_hash` + `token_suffix`
- 边缘与 dispatch 共用同一套 Token 校验逻辑（抽到 `packages/auth-sdk`）
- `routeToken`：HMAC/JWT，声明含 `workspaceId`、`poolId`、`tier`、`exp`；边缘本地验签

### 6.3 边缘网关管道（实现检查清单）

开发 `edge-gateway` 时按固定中间件顺序，禁止调换「鉴权/防越权」与「上游调用」顺序：

1. 恢复/生成 `requestId`
2. 校验 `routeToken` + 池归属 → 否则 `403`
3. API Token 鉴权
4. 目录与维护态
5. 限流
6. 余额预检/预占
7. Adapter 调用
8. 计费结算（幂等）
9. 响应封装

### 6.4 计费开发要点

| 场景 | 期望 |
| --- | --- |
| `on_success` + 上游业务失败 | `charged=false` |
| `on_success` + 平台 5xx | `charged=false` |
| `on_request` + 已受理 | `charged=true`（平台自身故障除外） |
| 相同 `requestId` 重放 | 不二次扣费 |
| 余额不足 | 拒呼，明确错误码 |
| enterprise 折扣 | 流水含原价/折扣/实扣 |

集成测试必须覆盖以上矩阵（对齐 AC-12 / AC-13）。

### 6.5 Adapter 开发

```text
adapters/ecommerce/
  contract.go|java     # Invoke 接口与结果类型
  standard/...         # 成本优先实现
  premium/...          # 高 SLA 实现 + fallback
  mapping/...          # 上游错误 → 平台错误码
```

要求：
- 超时、重试次数读通道配置，不写死在代码常量散落各处
- 禁止把上游 Token、代理账号写入对外错误 `message`
- 每个样板接口补充契约测试（请求夹具 + 响应黄金文件）

### 6.6 支付开发

- 回调处理器：先验签再改状态；入账与订单状态同一事务或 outbox
- 所有渠道订单号做唯一幂等
- local/dev 可用 mock provider；staging 走沙箱

---

## 7. OpenAPI 与文档站工作流

```text
修改 apis/openapi/*.yaml
        │
        ├─> spectral/redocly lint
        ├─> 生成服务端类型 / 校验路由
        ├─> 生成 docs-site 接口页与 Try-it
        └─> 发布 releaseId + ETag 产物到对象存储
```

**命令示例（落地后由 Makefile 统一）**：

```bash
make openapi-lint
make openapi-gen
make docs-dev          # 本地 VitePress
make docs-build
```

文档站交付检查：
- [ ] zh + en 路由与 hreflang
- [ ] 动态 IP 接入指南 + 分级说明 + Roadmap（含二期客户自挂）
- [ ] `/llms.txt` 与接口 `.md` 直出
- [ ] Try-it 两步 UI + 中转兜底开关
- [ ] `billingMode` 例外接口高亮

---

## 8. 测试策略

| 层级 | 范围 | 最低要求 |
| --- | --- | --- |
| 单元测试 | 计价、折扣、routeToken 验签、错误映射 | 核心包 ≥ 合理覆盖率门禁 |
| 契约测试 | OpenAPI 请求/响应 | CI 必跑 |
| 集成测试 | dispatch → edge → billing → adapter（testcontainers） | 覆盖 AC-01~AC-05、AC-12 |
| 端到端 | staging 真实 HTTPS IP（或专用测试 IP） | M4 前通过 AC-01~AC-17 |
| 演练 | 杀节点、越权、支付重复回调、证书临期 | M3/M4 演练报告 |
| 性能 | 发现 P99、边缘附加延迟、限流 | 对齐 SLO |

**禁止**：在 CI 中对真实付费上游做无节流压测；使用 mock/录制流量。

---

## 9. 按里程碑的开发顺序（实施指南）

### M0（编码前）
- [ ] 冻结电商首批接口 OpenAPI 草案
- [ ] 选定 IP SSL CA 与续期方案，打通 1 台测试 IP
- [ ] 确认微信/支付宝商户与大客户门槛表
- [ ] 敲定语言栈与 Monorepo 脚手架

### M1
- [ ] `auth-service`：用户/工作区/角色/Token/`tier` 人工开通
- [ ] `dispatch-api`：`GET /v1/endpoints` + 分钟级 TTL + `routeToken`
- [ ] `edge-gateway`：HTTPS、防越权 `403`、统一信封、限流骨架
- [ ] `dashboard` 壳：登录、Keys、一键测发现
- **DoD**：一般用户/大客户两阶段调通；越权 `403`；基础压测达标

### M2
- [ ] `billing-service` + 预占/幂等
- [ ] `payment-service`：微信+支付宝+人工入账
- [ ] Adapter 双通道路由联调（可用 mock 上游）
- [ ] OpenAPI SSOT + docs zh/en + Try-it + 6 语言模板 + Roadmap
- **DoD**：支付闭环、三类扣费用例、文档 Try-it 真联调

### M3
- [ ] `health-service`：节点摘除 ≤30s、灰度回切、证书巡检
- [ ] 发票工单 + Admin 全量（池/专属绑定/折扣/对账/审计）
- [ ] 维护 Banner 联动
- **DoD**：演练达标；无效证书不可上架

### M4
- [ ] 电商真实上游 Standard/Premium Adapter
- [ ] 全链路演练与小流量计费试运行
- **DoD**：AC-01~AC-17 全通过；对账 0 差额

---

## 10. 编码规范（摘要）

1. **不要硬编码业务 IP**（测试 fixture 除外，且不得进入 docs 示例的可复制主路径）
2. **所有对外错误**走统一错误码表；新增错误码需更新 OpenAPI 与文档
3. **钱用整数分**（或最小货币单位），禁止 `float` 运算金额
4. **时区**默认 `Asia/Shanghai`；存储建议 UTC，展示按国内时区
5. **日志字段**必带：`requestId`、`workspaceId`、`apiId`、`tier`、`nodeIp`（边缘）
6. **配置与密钥**分离；示例 `.env.example` 不含真实密钥
7. **二期预留字段**允许写库，但 API 不暴露客户自挂能力开关给外部用户

---

## 11. 安全开发清单

- [ ] Token 明文不落库、不进日志
- [ ] 管理后台变更 `tier` / 调账 / 发票回传必须审计
- [ ] 支付回调 URL 仅 HTTPS；验签失败告警
- [ ] SSRF：Adapter 出网目标白名单
- [ ] 管理 API 与边缘数据面网络隔离
- [ ] 依赖漏洞扫描纳入 CI

---

## 12. 发布与回滚

1. 迁移向前兼容优先（先加列后发代码；废弃列延后删除）
2. 边缘节点滚动更新：先摘流（健康服务标记）→ 更新 → 探针通过 → 灰度回切
3. OpenAPI `releaseId` 与网关版本同步发布；不兼容变更走版本路径
4. 回滚：服务镜像回滚 + 必要时执行 down migration（需预先演练）

---

## 13. 新人上手 30 分钟路径

1. 阅读 `docs/prd/api-platform-prd.md` 第 0、3、4.4、5、8 节  
2. 阅读本文第 2、6、9 节与 `docs/runtime/runtime-flows.md` 第 2、4、6 节  
3. `docker compose up` + 跑通 `GET /v1/endpoints` 与本地 edge 的示例请求  
4. 在 staging（或 local mock）验证一次「成功才扣」与一次「越权 403」  

---

## 14. 相关文档索引

| 文档 | 路径 |
| --- | --- |
| PRD | `docs/prd/api-platform-prd.md` |
| MVP 验收 | `docs/prd/mvp-checklist.md` |
| 决策记录 | `docs/prd/open-questions.md` |
| 技术架构 | `docs/architecture/technical-architecture.md` |
| 运行流程 | `docs/runtime/runtime-flows.md` |
