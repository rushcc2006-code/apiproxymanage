# API Proxy Platform Docs (English)

Welcome to the developer documentation. Integration follows a **two-stage dynamic HTTPS IP flow**:

1. Resolve healthy `https://<ip>:<port>` edge endpoints, minute-level TTL, and `routeToken` from `GET /v1/endpoints`.
2. Cache locally within TTL, call edge nodes directly over HTTPS with trusted IP SSL certificates, and fail over on transient errors.

- [Dynamic IP Discovery & Failover Guide](/en/guide/dynamic-ip)
- [Public Roadmap (Phase 2 BYO API Gateway)](/en/roadmap)
- [Machine-readable `/llms.txt`](/llms.txt)
