# API 代理 / 数据接口平台（Monorepo）

面向多源数据 API 聚合的动态 HTTPS IP 调度、客户分级 QoS 代理、计费与开发者体验平台。

## 技术栈（MVP 已冻结）

- **后端 / 边缘网关**：Go 1.22+（`go.work` 多模块工作区）
- **前端应用**：TypeScript + React + Vite（`dashboard` / `admin`），VitePress（`docs-site`，`zh` + `en`）
- **数据与基础设施**：PostgreSQL 16 + Redis 7 + NATS JetStream
- **API 契约**：OpenAPI 3.1（SSOT）

## 目录结构

```text
.
├── docs/                   # PRD、架构、运行流程与开发文档
├── apis/                   # OpenAPI 3.1 契约与公共 schema 片段
├── services/               # 8 个 Go 控制面与边缘网关服务
├── adapters/               # 上游通道适配器（一期：电商 Standard / Premium）
├── apps/                   # docs-site (VitePress)、dashboard、admin (React)
├── packages/               # go-shared (Go 共享库) 与 web-shared (TS 共享类型)
├── migrations/             # PostgreSQL SQL 迁移文件
├── deploy/                 # docker-compose、k8s 清单、IP SSL cert-agent
└── scripts/                # 本地校验与开发脚本
```

## 快速开始

1. 复制本地环境变量：
   ```bash
   cp .env.example .env
   ```
2. 启动本地基础设施（PostgreSQL 16 / Redis 7 / NATS JetStream）：
   ```bash
   docker compose -f deploy/compose/docker-compose.yml up -d
   ```
3. 运行 Go 测试，并启动全部服务（需本机安装 Go 1.22+；含 3 个边缘节点实例）：
   ```bash
   bash scripts/go-check.sh test
   bash scripts/dev-services.sh start     # stop / status / build
   bash scripts/smoke-m1.sh               # 两阶段调用、越权 403、Token 吊销冒烟
   ```
   本地演示 Token：`tok_standard_demo`（一般用户）、`tok_enterprise_demo`（大客户，已绑专属池）。
4. 安装并启动前端与文档站（需 Node.js 22+）：
   ```bash
   npm install
   npm run dev --workspace=@apiplat/docs-site
   npm run dev --workspace=@apiplat/dashboard
   npm run dev --workspace=@apiplat/admin
   ```

## 核心文档导航

- 产品与架构索引：[docs/README.md](docs/README.md)
- 冻结版 PRD：[docs/prd/api-platform-prd.md](docs/prd/api-platform-prd.md)
- MVP 验收清单：[docs/prd/mvp-checklist.md](docs/prd/mvp-checklist.md)
- 技术架构：[docs/architecture/technical-architecture.md](docs/architecture/technical-architecture.md)
- 运行流程：[docs/runtime/runtime-flows.md](docs/runtime/runtime-flows.md)
- 开发文档：[docs/development/development-guide.md](docs/development/development-guide.md)
