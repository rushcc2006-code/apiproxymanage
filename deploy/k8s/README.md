# Kubernetes 部署清单（占位）

- `apiplat-control`：控制面无状态服务（`dispatch-api`、`auth-service`、`catalog-service`、`billing-service`、`payment-service`、`health-service`、`admin-service`）。
- `apiplat-edge`：绑定独立公网 IP 与公信 IP SSL 证书的边缘网关工作负载（`edge-gateway`），按池标签区分 `shared` / `enterprise_shared` / `dedicated`。

M1–M3 实施阶段在此目录补充 Deployment、Service、HPA、NetworkPolicy 与 SecretProviderClass（禁止将明文密钥提交入库）。
