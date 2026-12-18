package store

import (
	"context"
	"database/sql"
)

// FindNodeByNodeID 返回边缘节点的登记信息；Enabled 同时考虑节点与所属池的启用状态。
func (s *Store) FindNodeByNodeID(ctx context.Context, nodeID string) (IPNode, error) {
	var n IPNode
	var certNotAfter sql.NullTime
	err := s.DB.QueryRowContext(ctx, `
		SELECT n.id, n.node_id, n.pool_id, p.code, p.pool_type, host(n.ip)::text, n.port, n.region,
		       n.weight, n.health_status, n.cert_status, n.cert_not_after, (n.enabled AND p.enabled)
		FROM ip_nodes n
		JOIN ip_pools p ON p.id = n.pool_id
		WHERE n.node_id = $1
	`, nodeID).Scan(
		&n.ID, &n.NodeID, &n.PoolID, &n.PoolCode, &n.PoolType, &n.IP, &n.Port, &n.Region,
		&n.Weight, &n.HealthStatus, &n.CertStatus, &certNotAfter, &n.Enabled,
	)
	if errorsIsNoRows(err) {
		return n, ErrNotFound
	}
	if err != nil {
		return n, err
	}
	n.CertNotAfter = nullTimePtr(certNotAfter)
	return n, nil
}
