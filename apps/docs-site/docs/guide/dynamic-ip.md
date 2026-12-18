# 动态 IP 发现与容灾接入指南

> **重要规范**：严禁在业务代码中硬编码任何业务 IP。业务 IP 仅在发现接口返回的 `ttlSeconds`（默认 60–300s）内有效。

## 两步调用流程

1. 调用 `GET https://dispatch.<domain>/v1/endpoints?token=<API_TOKEN>&service=ecommerce`
2. 缓存返回的 `endpoints[]` 与 `routeToken`，向主节点 `https://<ip>:<port>` 发起 HTTPS 业务请求（节点均部署公信 IP SSL 证书，无需关闭 TLS 校验）。
3. 遇到 TCP/TLS 超时或 `502/503/504` 时切换列表下一备选 IP；全部失败时执行指数退避并重新调用发现接口。
4. 收到响应头 `X-Refresh-Endpoints: true` 时主动触发刷新。

## 客户等级与通道差异

- **一般用户（Standard）**：公共共享池 + Standard 上游通道。
- **大客户（Enterprise）**：默认高质量共享池，支持绑定专属 IP 池 + Premium 独立高 SLA 通道 + 更高 QPS 与合同折扣。
