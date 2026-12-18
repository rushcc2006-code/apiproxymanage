-- 本地/开发种子数据：默认 IP 池、节点、示例工作区与演示 Token
-- Token 明文（仅本地）：tok_standard_demo / tok_enterprise_demo
-- pepper = dev-only-change-me-token-pepper

BEGIN;

INSERT INTO users (id, email, password_hash, display_name, status)
VALUES
  (1, 'admin@apiplat.local', 'local-dev-not-for-login', 'Platform Admin', 'active'),
  (2, 'standard@apiplat.local', 'local-dev-not-for-login', 'Standard User', 'active'),
  (3, 'enterprise@apiplat.local', 'local-dev-not-for-login', 'Enterprise User', 'active')
ON CONFLICT (email) DO NOTHING;

INSERT INTO workspaces (id, name, workspace_type, tier, discount_bps, status)
VALUES
  (1, 'Standard Demo Workspace', 'personal', 'standard', 10000, 'active'),
  (2, 'Enterprise Demo Workspace', 'team', 'enterprise', 8000, 'active')
ON CONFLICT (id) DO NOTHING;

SELECT setval('workspaces_id_seq', (SELECT MAX(id) FROM workspaces));
SELECT setval('users_id_seq', (SELECT MAX(id) FROM users));

INSERT INTO memberships (workspace_id, user_id, role)
VALUES
  (1, 2, 'owner'),
  (2, 3, 'owner'),
  (2, 1, 'admin')
ON CONFLICT (workspace_id, user_id) DO NOTHING;

INSERT INTO wallets (workspace_id, currency, balance_fen, frozen_fen, alert_threshold_fen)
VALUES
  (1, 'CNY', 100000, 0, 1000),
  (2, 'CNY', 1000000, 0, 10000)
ON CONFLICT (workspace_id) DO NOTHING;

INSERT INTO api_tokens (workspace_id, created_by, name, remark, token_hash, token_suffix)
VALUES
  (1, 2, 'standard-demo', 'local demo token',
   '3968d86fab69304f20a6ea5f581e452c5698578c339da97a64ff98794741191a', 'demo'),
  (2, 3, 'enterprise-demo', 'local demo token',
   '0e890795a15c2a02791c22ddc06ba2c1e78bfdc8668ec3f3fcfb374a74dce6f2', 'demo')
ON CONFLICT (token_hash) DO NOTHING;

INSERT INTO ip_pools (id, code, name, pool_type, region, default_ttl_sec, enabled)
VALUES
  (1, 'pool-shared-default', '一般用户共享池', 'shared', 'cn-east', 120, TRUE),
  (2, 'pool-enterprise-shared', '大客户高质量共享池', 'enterprise_shared', 'cn-east', 120, TRUE),
  (3, 'pool-dedicated-ent-demo', 'Enterprise Demo 专属池', 'dedicated', 'cn-east', 180, TRUE)
ON CONFLICT (code) DO NOTHING;

SELECT setval('ip_pools_id_seq', (SELECT MAX(id) FROM ip_pools));

INSERT INTO workspace_dedicated_pools (workspace_id, pool_id)
VALUES (2, 3)
ON CONFLICT (workspace_id, pool_id) DO NOTHING;

INSERT INTO ip_nodes (node_id, pool_id, ip, port, region, weight, health_status, cert_status, cert_not_after, enabled)
VALUES
  ('node-shared-01', 1, '127.0.0.1', 8443, 'cn-east', 100, 'healthy', 'valid', NOW() + INTERVAL '90 days', TRUE),
  ('node-shared-02', 1, '127.0.0.2', 8443, 'cn-east', 80, 'healthy', 'valid', NOW() + INTERVAL '90 days', TRUE),
  ('node-ent-shared-01', 2, '127.0.0.10', 8443, 'cn-east', 100, 'healthy', 'valid', NOW() + INTERVAL '90 days', TRUE),
  ('node-ent-shared-02', 2, '127.0.0.11', 8443, 'cn-east', 90, 'healthy', 'valid', NOW() + INTERVAL '90 days', TRUE),
  ('node-dedicated-01', 3, '127.0.0.20', 8443, 'cn-east', 100, 'healthy', 'valid', NOW() + INTERVAL '90 days', TRUE),
  ('node-dedicated-02', 3, '127.0.0.21', 8443, 'cn-east', 100, 'healthy', 'valid', NOW() + INTERVAL '90 days', TRUE)
ON CONFLICT (node_id) DO NOTHING;

COMMIT;
