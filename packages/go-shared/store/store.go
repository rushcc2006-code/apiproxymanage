package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

type Store struct {
	DB *sql.DB
}

func New(db *sql.DB) *Store {
	return &Store{DB: db}
}

func (s *Store) FindWorkspaceByTokenHash(ctx context.Context, tokenHash string) (TokenWorkspace, error) {
	var tw TokenWorkspace
	err := s.DB.QueryRowContext(ctx, `
		SELECT t.id, t.workspace_id,
		       w.id, w.name, w.tier, w.discount_bps, w.ttl_override_seconds, w.status,
		       d.pool_id, p.code
		FROM api_tokens t
		JOIN workspaces w ON w.id = t.workspace_id
		LEFT JOIN workspace_dedicated_pools d ON d.workspace_id = w.id
		LEFT JOIN ip_pools p ON p.id = d.pool_id
		WHERE t.token_hash = $1
		  AND t.revoked_at IS NULL
		  AND (t.expires_at IS NULL OR t.expires_at > NOW())
		  AND w.status = 'active'
		LIMIT 1
	`, tokenHash).Scan(
		&tw.TokenID, &tw.WorkspaceID,
		&tw.Workspace.ID, &tw.Workspace.Name, &tw.Workspace.Tier, &tw.Workspace.DiscountBps,
		&tw.Workspace.TTLOverrideSeconds, &tw.Workspace.Status,
		&tw.Workspace.DedicatedPoolID, &tw.Workspace.DedicatedPoolCode,
	)
	if errorsIsNoRows(err) {
		return tw, ErrNotFound
	}
	return tw, err
}

func (s *Store) ListSchedulableNodes(ctx context.Context, poolType string, dedicatedPoolID sql.NullInt64, region string) ([]IPNode, string, int, error) {
	var (
		rows *sql.Rows
		err  error
	)

	if poolType == "dedicated" && dedicatedPoolID.Valid {
		rows, err = s.DB.QueryContext(ctx, `
			SELECT n.id, n.node_id, n.pool_id, p.code, p.pool_type, host(n.ip)::text, n.port, n.region,
			       n.weight, n.health_status, n.cert_status, n.cert_not_after, n.enabled, p.default_ttl_sec
			FROM ip_nodes n
			JOIN ip_pools p ON p.id = n.pool_id
			WHERE n.pool_id = $1
			  AND p.enabled = TRUE
			  AND n.enabled = TRUE
			  AND n.health_status = 'healthy'
			  AND n.cert_status IN ('valid', 'expiring')
			  AND ($2 = '' OR n.region = $2)
			ORDER BY n.weight DESC, n.id ASC
		`, dedicatedPoolID.Int64, region)
	} else {
		rows, err = s.DB.QueryContext(ctx, `
			SELECT n.id, n.node_id, n.pool_id, p.code, p.pool_type, host(n.ip)::text, n.port, n.region,
			       n.weight, n.health_status, n.cert_status, n.cert_not_after, n.enabled, p.default_ttl_sec
			FROM ip_nodes n
			JOIN ip_pools p ON p.id = n.pool_id
			WHERE p.pool_type = $1
			  AND p.enabled = TRUE
			  AND n.enabled = TRUE
			  AND n.health_status = 'healthy'
			  AND n.cert_status IN ('valid', 'expiring')
			  AND ($2 = '' OR n.region = $2)
			ORDER BY n.weight DESC, n.id ASC
		`, poolType, region)
	}
	if err != nil {
		return nil, "", 0, err
	}
	defer rows.Close()

	var (
		nodes  []IPNode
		ttl    int
		code   string
		gotTTL bool
	)
	for rows.Next() {
		var n IPNode
		var certNotAfter sql.NullTime
		var defaultTTL int
		if err := rows.Scan(
			&n.ID, &n.NodeID, &n.PoolID, &n.PoolCode, &n.PoolType, &n.IP, &n.Port, &n.Region,
			&n.Weight, &n.HealthStatus, &n.CertStatus, &certNotAfter, &n.Enabled, &defaultTTL,
		); err != nil {
			return nil, "", 0, err
		}
		if certNotAfter.Valid {
			t := certNotAfter.Time
			n.CertNotAfter = &t
		}
		nodes = append(nodes, n)
		if !gotTTL {
			ttl = defaultTTL
			code = n.PoolCode
			gotTTL = true
		}
	}
	return nodes, code, ttl, rows.Err()
}

func (s *Store) ListPools(ctx context.Context) ([]IPPool, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT p.id, p.code, p.name, p.pool_type, p.region, p.default_ttl_sec, p.enabled, p.created_at,
		       COUNT(n.id) AS node_count,
		       COUNT(n.id) FILTER (
		         WHERE n.enabled AND n.health_status = 'healthy' AND n.cert_status IN ('valid', 'expiring')
		       ) AS healthy_nodes
		FROM ip_pools p
		LEFT JOIN ip_nodes n ON n.pool_id = p.id
		GROUP BY p.id
		ORDER BY p.id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []IPPool
	for rows.Next() {
		var p IPPool
		if err := rows.Scan(
			&p.ID, &p.Code, &p.Name, &p.PoolType, &p.Region, &p.DefaultTTLSec, &p.Enabled, &p.CreatedAt,
			&p.NodeCount, &p.HealthyNodes,
		); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) CreatePool(ctx context.Context, code, name, poolType, region string, ttl int) (IPPool, error) {
	var p IPPool
	err := s.DB.QueryRowContext(ctx, `
		INSERT INTO ip_pools (code, name, pool_type, region, default_ttl_sec, enabled)
		VALUES ($1, $2, $3, $4, $5, TRUE)
		RETURNING id, code, name, pool_type, region, default_ttl_sec, enabled, created_at
	`, code, name, poolType, region, ttl).Scan(
		&p.ID, &p.Code, &p.Name, &p.PoolType, &p.Region, &p.DefaultTTLSec, &p.Enabled, &p.CreatedAt,
	)
	return p, err
}

func (s *Store) ListNodes(ctx context.Context, poolID int64) ([]IPNode, error) {
	query := `
		SELECT n.id, n.node_id, n.pool_id, p.code, p.pool_type, host(n.ip)::text, n.port, n.region,
		       n.weight, n.health_status, n.cert_status, n.cert_not_after, n.enabled
		FROM ip_nodes n
		JOIN ip_pools p ON p.id = n.pool_id
	`
	args := []any{}
	if poolID > 0 {
		query += ` WHERE n.pool_id = $1`
		args = append(args, poolID)
	}
	query += ` ORDER BY n.pool_id, n.weight DESC, n.id`

	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []IPNode
	for rows.Next() {
		var n IPNode
		var certNotAfter sql.NullTime
		if err := rows.Scan(
			&n.ID, &n.NodeID, &n.PoolID, &n.PoolCode, &n.PoolType, &n.IP, &n.Port, &n.Region,
			&n.Weight, &n.HealthStatus, &n.CertStatus, &certNotAfter, &n.Enabled,
		); err != nil {
			return nil, err
		}
		if certNotAfter.Valid {
			t := certNotAfter.Time
			n.CertNotAfter = &t
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

type CreateNodeInput struct {
	NodeID       string
	PoolID       int64
	IP           string
	Port         int
	Region       string
	Weight       int
	HealthStatus string
	CertStatus   string
	Enabled      bool
}

func (s *Store) CreateNode(ctx context.Context, in CreateNodeInput) (IPNode, error) {
	if in.HealthStatus == "" {
		in.HealthStatus = "unknown"
	}
	if in.CertStatus == "" {
		in.CertStatus = "pending"
	}
	var n IPNode
	var certNotAfter sql.NullTime
	err := s.DB.QueryRowContext(ctx, `
		INSERT INTO ip_nodes (
		  node_id, pool_id, ip, port, region, weight, health_status, cert_status, cert_not_after, enabled
		) VALUES ($1,$2,$3::inet,$4,$5,$6,$7,$8, NOW() + INTERVAL '90 days', $9)
		RETURNING id, node_id, pool_id, host(ip)::text, port, region, weight, health_status, cert_status, cert_not_after, enabled
	`, in.NodeID, in.PoolID, in.IP, in.Port, in.Region, in.Weight, in.HealthStatus, in.CertStatus, in.Enabled).Scan(
		&n.ID, &n.NodeID, &n.PoolID, &n.IP, &n.Port, &n.Region, &n.Weight, &n.HealthStatus, &n.CertStatus, &certNotAfter, &n.Enabled,
	)
	if err != nil {
		return n, err
	}
	if certNotAfter.Valid {
		t := certNotAfter.Time
		n.CertNotAfter = &t
	}
	_ = s.DB.QueryRowContext(ctx, `SELECT code, pool_type FROM ip_pools WHERE id = $1`, n.PoolID).Scan(&n.PoolCode, &n.PoolType)
	return n, nil
}

func (s *Store) UpdateNodeStatus(ctx context.Context, id int64, enabled *bool, healthStatus, certStatus *string, weight *int) (IPNode, error) {
	_, err := s.DB.ExecContext(ctx, `
		UPDATE ip_nodes SET
		  enabled = COALESCE($2, enabled),
		  health_status = COALESCE($3, health_status),
		  cert_status = COALESCE($4, cert_status),
		  weight = COALESCE($5, weight),
		  updated_at = NOW()
		WHERE id = $1
	`, id, enabled, healthStatus, certStatus, weight)
	if err != nil {
		return IPNode{}, err
	}
	nodes, err := s.ListNodes(ctx, 0)
	if err != nil {
		return IPNode{}, err
	}
	for _, n := range nodes {
		if n.ID == id {
			return n, nil
		}
	}
	return IPNode{}, ErrNotFound
}

func (s *Store) ListWorkspaces(ctx context.Context, q string) ([]WorkspaceSummary, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT w.id, w.name, w.workspace_type, w.tier, w.discount_bps, w.tier_expires_at, w.status,
		       d.pool_id, COALESCE(p.code, ''), COALESCE(wa.balance_fen, 0)
		FROM workspaces w
		LEFT JOIN workspace_dedicated_pools d ON d.workspace_id = w.id
		LEFT JOIN ip_pools p ON p.id = d.pool_id
		LEFT JOIN wallets wa ON wa.workspace_id = w.id
		WHERE ($1 = '' OR w.name ILIKE '%' || $1 || '%' OR CAST(w.id AS TEXT) = $1)
		ORDER BY w.id
	`, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []WorkspaceSummary
	for rows.Next() {
		var ws WorkspaceSummary
		var expires sql.NullTime
		var poolID sql.NullInt64
		if err := rows.Scan(
			&ws.ID, &ws.Name, &ws.WorkspaceType, &ws.Tier, &ws.DiscountBps, &expires, &ws.Status,
			&poolID, &ws.DedicatedCode, &ws.BalanceFen,
		); err != nil {
			return nil, err
		}
		if expires.Valid {
			t := expires.Time
			ws.TierExpiresAt = &t
		}
		if poolID.Valid {
			v := poolID.Int64
			ws.DedicatedPoolID = &v
		}
		out = append(out, ws)
	}
	return out, rows.Err()
}

type UpdateTierInput struct {
	Tier            string
	DiscountBps     int
	ExpiresAt       *time.Time
	DedicatedPoolID *int64
	ActorID         *int64
}

func (s *Store) UpdateWorkspaceTier(ctx context.Context, workspaceID int64, in UpdateTierInput) (WorkspaceSummary, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return WorkspaceSummary{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var beforeTier string
	var beforeDiscount int
	err = tx.QueryRowContext(ctx, `SELECT tier, discount_bps FROM workspaces WHERE id = $1 FOR UPDATE`, workspaceID).
		Scan(&beforeTier, &beforeDiscount)
	if errorsIsNoRows(err) {
		return WorkspaceSummary{}, ErrNotFound
	}
	if err != nil {
		return WorkspaceSummary{}, err
	}

	_, err = tx.ExecContext(ctx, `
		UPDATE workspaces
		SET tier = $2, discount_bps = $3, tier_expires_at = $4, updated_at = NOW()
		WHERE id = $1
	`, workspaceID, in.Tier, in.DiscountBps, in.ExpiresAt)
	if err != nil {
		return WorkspaceSummary{}, err
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM workspace_dedicated_pools WHERE workspace_id = $1`, workspaceID); err != nil {
		return WorkspaceSummary{}, err
	}
	if in.DedicatedPoolID != nil {
		var poolType string
		err = tx.QueryRowContext(ctx, `SELECT pool_type FROM ip_pools WHERE id = $1`, *in.DedicatedPoolID).Scan(&poolType)
		if errorsIsNoRows(err) {
			return WorkspaceSummary{}, fmt.Errorf("%w: dedicated pool", ErrNotFound)
		}
		if err != nil {
			return WorkspaceSummary{}, err
		}
		if poolType != "dedicated" {
			return WorkspaceSummary{}, fmt.Errorf("pool %d is not dedicated", *in.DedicatedPoolID)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO workspace_dedicated_pools (workspace_id, pool_id) VALUES ($1, $2)
		`, workspaceID, *in.DedicatedPoolID); err != nil {
			return WorkspaceSummary{}, err
		}
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO audit_logs (actor_id, workspace_id, action, target_type, target_id, before_json, after_json)
		VALUES ($1, $2, 'workspace.tier.update', 'workspace', $3,
		        jsonb_build_object('tier', $4::text, 'discountBps', $5::int),
		        jsonb_build_object('tier', $6::text, 'discountBps', $7::int, 'dedicatedPoolId', $8::bigint))
	`, in.ActorID, workspaceID, fmt.Sprintf("%d", workspaceID),
		beforeTier, beforeDiscount, in.Tier, in.DiscountBps, in.DedicatedPoolID)
	if err != nil {
		return WorkspaceSummary{}, err
	}

	if err := tx.Commit(); err != nil {
		return WorkspaceSummary{}, err
	}

	list, err := s.ListWorkspaces(ctx, fmt.Sprintf("%d", workspaceID))
	if err != nil {
		return WorkspaceSummary{}, err
	}
	if len(list) == 0 {
		return WorkspaceSummary{}, ErrNotFound
	}
	return list[0], nil
}

func errorsIsNoRows(err error) bool {
	return err == sql.ErrNoRows
}
