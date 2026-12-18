# IP SSL Cert Agent（公信 IP 证书管理）

根据已冻结 PRD 决策（Q2）：
- 所有对外业务 IP 节点必须通过 `https://<ip>:<port>` 提供服务，并配备公信 CA 签发的 IP SSL 证书。
- 未完成证书部署与检验的节点**禁止上架**到可调度节点池。
- 证书剩余有效期 **≤ 15 天** 必须触发运维告警并启动自动续期/热加载流程。

## 巡检脚本

```bash
bash deploy/cert-agent/check-cert.sh 203.0.113.10 443 15
```

M0 完成公信 CA 供应商选型后，在此目录补充 ACME IP / 商业 CA API 签发与无缝热加载实现。
