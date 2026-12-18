# API 代理 / 数据接口平台文档（中文）

欢迎使用平台开发者文档。核心接入方式采用 **两阶段动态 HTTPS IP 调用**：

1. 访问固定调度域名 `GET /v1/endpoints` 获取健康可用的 `https://<ip>:<port>` 节点列表、分钟级 TTL 与 `routeToken`。
2. 在 TTL 内本地缓存并直连业务节点，遇瞬态异常自动切换备用节点。

- [动态 IP 发现与容灾接入指南](/guide/dynamic-ip)
- [产品路线图（含二期客户自挂网关）](/roadmap)
- [机器可读索引 `/llms.txt`](/llms.txt)
