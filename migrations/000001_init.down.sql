BEGIN;

DROP TABLE IF EXISTS audit_logs;
DROP TABLE IF EXISTS invoice_requests;
DROP TABLE IF EXISTS invoice_profiles;
DROP TABLE IF EXISTS payment_orders;
DROP TABLE IF EXISTS call_meters;
DROP TABLE IF EXISTS wallets;
DROP TABLE IF EXISTS api_channel_bindings;
DROP TABLE IF EXISTS api_definitions;
DROP TABLE IF EXISTS ip_nodes;
DROP TABLE IF EXISTS workspace_dedicated_pools;
DROP TABLE IF EXISTS ip_pools;
DROP TABLE IF EXISTS api_tokens;
DROP TABLE IF EXISTS memberships;
DROP TABLE IF EXISTS workspaces;
DROP TABLE IF EXISTS users;

COMMIT;
