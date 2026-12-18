# API 代理 / 数据接口平台 — 运行流程文档

- **文档版本**：v1.0
- **编写日期**：2026-12-16
- **对应架构**：`docs/architecture/technical-architecture.md`
- **对应 PRD**：`docs/prd/api-platform-prd.md`

---

## 1. 文档目的

描述系统在运行时的主路径与异常路径：两阶段 API 调用、防越权、计费结算、支付入账、健康摘除、证书巡检、发票工单与客户端容灾行为。供研发、测试、运维按流程编写用例与排障手册。

---

## 2. 端到端主路径：两阶段调用

### 2.1 时序总览

```mermaid
sequenceDiagram
  autonumber
  participant C as Client
  participant D as dispatch-api
  participant A as auth-service
  participant H as health-service
  participant E as edge-gateway (HTTPS IP)
  participant B as billing-service
  participant U as Upstream Adapter

  C->>D: GET /v1/endpoints?token=...&service=ecommerce&region=...
  D->>A: 校验 Token / 读取 workspace.tier / 专属池
  A-->>D: workspace 上下文
  D->>H: 读取健康且证书有效的节点快照
  H-->>D: 候选节点列表
  D-->>C: endpoints[] + ttlSeconds + routeToken + tier

  Note over C: 本地缓存 IP 列表（TTL 内复用）

  C->>E: HTTPS 业务请求 + token + routeToken
  E->>E: 校验 TLS / 池白名单 / routeToken / tier
  E->>A: API Key 鉴权
  E->>B: 余额与限流预检（可选预占）
  E->>U: 按 tier 路由 Standard/Premium 通道
  U-->>E: 上游结果
  E->>B: 按 billingMode 结算（requestId 幂等）
  E-->>C: 统一信封 code/message/data/requestId
```

### 2.2 阶段一：动态端点发现

**入口**：`GET https://dispatch.<domain>/v1/endpoints`

**输入**：
- 必填：`token`
- 可选：`service`（如 `ecommerce`）、`region`

**处理步骤**：
1. 校验 Token 有效且工作区未封禁
2. 读取 `tier`、合同折扣、专属池绑定
3. 按规则选择节点池：
   - `standard` → `shared`
   - `enterprise` 无专属绑定 → `enterprise_shared`
   - `enterprise` 有专属绑定 → `dedicated`（主+备）
4. 过滤：`status=healthy` 且 `cert_status=valid`
5. 按 `region` 亲和 + `weight` 排序
6. 签发 `routeToken`（短 TTL，建议 ≤ 端点 TTL）
7. 返回列表与 `ttlSeconds` / `refreshAfter`

**输出约束**：
- `protocol` 固定为 `https`
- `baseUrl` 形如 `https://<ip>:<port>`
- 一般用户响应中不得出现 `dedicated` / 未授权企业池节点

### 2.3 阶段二：HTTPS IP 直连业务调用

**入口**：`https://<assigned-ip>:<port>/<api-path>`

**边缘管道（严格顺序）**：

| 步骤 | 失败码（示例） | 是否扣费 |
| --- | --- | --- |
| TLS 握手 | 连接失败（客户端侧） | 否 |
| routeToken / 池白名单 | `403` | 否 |
| API Token 鉴权 | `401` | 否 |
| 接口维护/下线 | `503` / `410` | 否 |
| 限流 | `429` | 否 |
| 余额不足 | `402` 或业务约定码 | 否 |
| 上游调用失败（业务） | 4xx/约定业务码 | `on_success` 否；`on_request` 是* |
| 平台网关 5xx / 节点内部错误 | `5xx` | **否** |
| 业务成功 | `0` / `200` 信封 | 是（按定价×折扣） |

\*：`on_request` 仅在请求已被平台受理且非平台自身故障时扣费；文档必须标注。

**统一响应信封**：

```json
{
  "code": 0,
  "message": "ok",
  "data": {},
  "requestId": "req_01H...",
  "recordTime": "2026-12-16T06:00:00+08:00"
}
```

可选响应头：`X-Request-Id`、`X-Node-Id`、`X-Tier`、`X-Refresh-Endpoints: true`。

---

## 3. 客户分层与防越权流程

```mermaid
flowchart TD
  A[请求到达某 HTTPS IP 节点] --> B{节点所属 poolType}
  B -->|shared| C[允许 standard / enterprise]
  B -->|enterprise_shared| D{workspace.tier == enterprise?}
  B -->|dedicated| E{workspace 绑定该 poolId?}
  D -->|否| F[403 Forbidden]
  D -->|是| G[继续鉴权管道]
  E -->|否| F
  E -->|是| G
  C --> G
```

**规则**：
1. 不可仅靠「不公开 IP」做隔离
2. 即使攻击者获知大客户 IP，无匹配 `tier` / 专属绑定 / 合法 `routeToken` 也必须 `403`
3. `403` 路径不写计费流水（可写安全审计日志）

---

## 4. 计费与扣费流程

### 4.1 on_success（默认）

```mermaid
flowchart TD
  A[预检余额 ≥ 预估费用] --> B[可选：预占 hold]
  B --> C[调用上游]
  C --> D{业务成功?}
  D -->|是| E[确认扣费 / 释放差额]
  D -->|否| F[释放预占，不扣费]
  C --> G{平台 5xx / 超时熔断?}
  G -->|是| H[释放预占，不扣费，返回 5xx]
```

### 4.2 on_request（例外接口）

```mermaid
flowchart TD
  A[预检余额] --> B[受理请求并记账扣费]
  B --> C[调用上游]
  C --> D[返回上游或映射结果]
  B --> E{平台自身故障无法受理?}
  E -->|是| F[不扣费 / 回滚]
```

### 4.3 幂等与防重复扣费

- 客户端与网关均传播 `requestId`（网关可补发生成）
- `call_meters.request_id` 唯一约束
- 同一 `requestId` 重试：返回首次结算结果，不二次扣款
- 节点切换导致的客户端重试：应使用**新** `requestId`；若客户端复用同一 id，服务端幂等保护仍生效

### 4.4 分等级定价计算

```text
amount = list_price(api, tier) * workspace.discount_bps / 10000
```

流水同时落：`list_price`、`discount_bps`、`amount`、`tier`、`channel`、`node_ip`。

---

## 5. 支付与充值流程

### 5.1 微信 / 支付宝自助充值

```mermaid
sequenceDiagram
  participant U as User (Dashboard)
  participant P as payment-service
  participant CH as WeChat/Alipay
  participant W as Wallet

  U->>P: 创建充值单(amount, channel)
  P->>CH: 统一下单
  CH-->>U: 扫码/拉起支付
  CH->>P: 异步回调
  P->>P: 验签 + 金额校验 + 幂等键
  P->>W: 入账 credit
  P-->>CH: success
  U->>P: 查询订单状态
```

**异常**：
- 重复回调：幂等，不重复加款
- 超时未支付：关单
- 验签失败：拒绝并告警

### 5.2 人工入账

1. 财务在 Admin 提交入账（工作区、金额、凭证号、备注）
2. 写审计日志（操作者、前后余额）
3. 钱包入账 + 可选关联发票申请

---

## 6. 健康探针与自动摘除

```mermaid
flowchart LR
  Probe[Probe Workers] --> Eval{连续失败 / 错误率超阈?}
  Eval -->|是| Quarantine[标记 unhealthy]
  Quarantine --> Snap[更新 Redis 健康快照]
  Snap --> Dispatch[dispatch 不再下发]
  Eval -->|恢复| Gray[低权重灰度回切]
  Gray --> Full[恢复正常权重]
```

**时效要求**：发现异常后 **≤ 15–30 秒** 从发现接口消失。

**客户端配合**：
1. TTL 内使用缓存列表
2. 连接失败 / TLS 失败 / `502/503/504` → 切下一个 endpoint
3. 全部失败 → 退避后强制刷新发现接口（防雪崩）
4. 收到 `X-Refresh-Endpoints: true` → 主动刷新

---

## 7. IP SSL 证书运行流程

```mermaid
flowchart TD
  A[新 IP 扩容] --> B[申请公信 IP SSL 证书]
  B --> C[部署到 edge-gateway 并热加载]
  C --> D{证书校验通过?}
  D -->|否| E[禁止加入可调度池]
  D -->|是| F[节点可上架]
  F --> G[定期巡检剩余有效期]
  G --> H{≤ 15 天?}
  H -->|是| I[告警 + 触发续期]
  I --> C
```

---

## 8. 文档站 Try-it 运行流程

```mermaid
sequenceDiagram
  participant Dev as Browser Docs
  participant Proxy as dispatch debug proxy (optional)
  participant D as dispatch-api
  participant E as edge HTTPS IP

  Dev->>D: Step1 发现 endpoints（登录 Key 或手填 Token）
  D-->>Dev: IP 列表 + routeToken
  alt 浏览器可直连 IP SSL
    Dev->>E: Step2 业务调用
  else CORS/网络受限
    Dev->>Proxy: Step2 同域中转
    Proxy->>E: 真实按工作区等级转发
    E-->>Proxy: 结果
    Proxy-->>Dev: 回显 nodeIp / tier / body
  end
```

要点：中转仅用于文档调试；计费与通道仍按真实工作区等级命中。

---

## 9. 发票工单流程

```mermaid
stateDiagram-v2
  [*] --> Draft: 用户填写抬头/金额来源
  Draft --> Pending: 提交申请
  Pending --> Issued: 财务上传发票并确认
  Pending --> Rejected: 驳回并填写原因
  Rejected --> Pending: 用户修改后再次提交
  Issued --> [*]
```

---

## 10. 大客户开通与专属池绑定（运营流程）

1. 销售/运营确认充值或合同门槛达标
2. Admin 将工作区 `tier` 设为 `enterprise`，配置 `discount_bps` 与有效期
3. （可选）创建/选择 `dedicated` 池并绑定 `workspace_id`（主+备 IP）
4. 审计日志记录操作者与变更前后值
5. 此后发现接口与边缘路由自动切换到对应池与 Premium 通道

降级：到期或人工降级 → 解除专属绑定 → 回落 `shared` + Standard 通道。

---

## 11. 典型故障与排障路径

| 现象 | 优先排查 |
| --- | --- |
| 发现接口返回空列表 | 健康快照是否为空；证书是否大面积失效；池是否误停用 |
| 直连 `403` | 是否越权访问企业/专属池；`routeToken` 是否过期/伪造；工作区是否已降级 |
| 直连 TLS 失败 | IP SSL 是否匹配该 IP；证书是否过期；客户端是否错误关闭 SNI 期望 |
| 余额不足误报 | Redis 余额缓存是否与 DB 不一致；预占是否未释放 |
| 重复扣费投诉 | 查 `request_id` 是否唯一；是否客户端用了不同 requestId 重试成功多次 |
| 支付已扣款未到账 | 回调是否到达、验签是否失败、幂等表是否已有成功记录 |
| 大客户延迟升高 | Premium 通道上游与队列；是否误落 Standard；专属池节点是否被摘除只剩单点 |

**排障关联字段**：`requestId`、`workspaceId`、`tier`、`nodeIp`、`poolId`、`channel`、`billingMode`。

---

## 12. 客户端推荐状态机（容灾）

```text
[Cold] --discover--> [Ready: endpoints cached]
[Ready] --call success--> [Ready]
[Ready] --transient fail--> [Failover next endpoint]
[Failover] --all failed--> [Refresh with backoff]
[Refresh] --ok--> [Ready]
[Ready] --ttl near expiry / X-Refresh--> [Refresh]
```

文档与示例代码（cURL / Python / JS / Go / Java / PHP）必须实现上述两步模板，并明确：**禁止硬编码业务 IP**。
