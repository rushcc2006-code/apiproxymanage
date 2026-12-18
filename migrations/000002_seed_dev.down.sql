BEGIN;

DELETE FROM ip_nodes WHERE node_id LIKE 'node-%';
DELETE FROM workspace_dedicated_pools WHERE workspace_id IN (1, 2);
DELETE FROM ip_pools WHERE code IN ('pool-shared-default', 'pool-enterprise-shared', 'pool-dedicated-ent-demo');
DELETE FROM api_tokens WHERE name IN ('standard-demo', 'enterprise-demo');
DELETE FROM wallets WHERE workspace_id IN (1, 2);
DELETE FROM memberships WHERE workspace_id IN (1, 2);
DELETE FROM workspaces WHERE id IN (1, 2);
DELETE FROM users WHERE email IN ('admin@apiplat.local', 'standard@apiplat.local', 'enterprise@apiplat.local');

COMMIT;
