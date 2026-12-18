package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

var ErrTokenRevoked = errors.New("token already revoked")

// APIToken 对外展示的 Token 元数据，永不包含明文或哈希。
type APIToken struct {
	ID          int64      `json:"id"`
	WorkspaceID int64      `json:"workspaceId"`
	Name        string     `json:"name"`
	Remark      string     `json:"remark"`
	Suffix      string     `json:"suffix"`
	ExpiresAt   *time.Time `json:"expiresAt,omitempty"`
	RevokedAt   *time.Time `json:"revokedAt,omitempty"`
	LastUsedAt  *time.Time `json:"lastUsedAt,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
}

type CreateTokenInput struct {
	WorkspaceID int64
	Name        string
	Remark      string
	TokenHash   string
	Suffix      string
	ExpiresAt   *time.Time
	ActorID     *int64
}

type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

const tokenColumns = `id, workspace_id, name, remark, token_suffix, expires_at, revoked_at, last_used_at, created_at`

func (s *Store) CreateToken(ctx context.Context, in CreateTokenInput) (APIToken, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return APIToken{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM workspaces WHERE id = $1)`, in.WorkspaceID).Scan(&exists); err != nil {
		return APIToken{}, err
	}
	if !exists {
		return APIToken{}, ErrNotFound
	}

	t, err := insertToken(ctx, tx, in)
	if err != nil {
		return APIToken{}, err
	}
	if err := writeAudit(ctx, tx, in.ActorID, in.WorkspaceID, "api_token.create", "api_token", t.ID,
		nil, map[string]any{"name": t.Name, "suffix": t.Suffix}); err != nil {
		return APIToken{}, err
	}
	return t, tx.Commit()
}

func (s *Store) ListTokens(ctx context.Context, workspaceID int64) ([]APIToken, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT `+tokenColumns+` FROM api_tokens WHERE workspace_id = $1 ORDER BY id DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []APIToken{}
	for rows.Next() {
		t, err := scanToken(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// RevokeToken 幂等吊销：重复调用返回首次吊销时间。
func (s *Store) RevokeToken(ctx context.Context, workspaceID, tokenID int64, actorID *int64) (APIToken, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return APIToken{}, err
	}
	defer func() { _ = tx.Rollback() }()

	t, err := scanToken(tx.QueryRowContext(ctx, `
		UPDATE api_tokens SET revoked_at = COALESCE(revoked_at, NOW())
		WHERE id = $1 AND workspace_id = $2
		RETURNING `+tokenColumns, tokenID, workspaceID))
	if errorsIsNoRows(err) {
		return APIToken{}, ErrNotFound
	}
	if err != nil {
		return APIToken{}, err
	}
	if err := writeAudit(ctx, tx, actorID, workspaceID, "api_token.revoke", "api_token", t.ID,
		nil, map[string]any{"name": t.Name, "suffix": t.Suffix}); err != nil {
		return APIToken{}, err
	}
	return t, tx.Commit()
}

// RotateToken 在同一事务内吊销旧 Token 并签发同名新 Token。
func (s *Store) RotateToken(ctx context.Context, workspaceID, tokenID int64, newHash, newSuffix string, actorID *int64) (APIToken, APIToken, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return APIToken{}, APIToken{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var revokedAt sql.NullTime
	err = tx.QueryRowContext(ctx,
		`SELECT revoked_at FROM api_tokens WHERE id = $1 AND workspace_id = $2 FOR UPDATE`,
		tokenID, workspaceID).Scan(&revokedAt)
	if errorsIsNoRows(err) {
		return APIToken{}, APIToken{}, ErrNotFound
	}
	if err != nil {
		return APIToken{}, APIToken{}, err
	}
	if revokedAt.Valid {
		return APIToken{}, APIToken{}, ErrTokenRevoked
	}

	oldTok, err := scanToken(tx.QueryRowContext(ctx, `
		UPDATE api_tokens SET revoked_at = NOW() WHERE id = $1
		RETURNING `+tokenColumns, tokenID))
	if err != nil {
		return APIToken{}, APIToken{}, err
	}
	newTok, err := insertToken(ctx, tx, CreateTokenInput{
		WorkspaceID: workspaceID,
		Name:        oldTok.Name,
		Remark:      oldTok.Remark,
		TokenHash:   newHash,
		Suffix:      newSuffix,
		ExpiresAt:   oldTok.ExpiresAt,
		ActorID:     actorID,
	})
	if err != nil {
		return APIToken{}, APIToken{}, err
	}
	if err := writeAudit(ctx, tx, actorID, workspaceID, "api_token.rotate", "api_token", newTok.ID,
		map[string]any{"tokenId": oldTok.ID, "suffix": oldTok.Suffix},
		map[string]any{"tokenId": newTok.ID, "suffix": newTok.Suffix}); err != nil {
		return APIToken{}, APIToken{}, err
	}
	return oldTok, newTok, tx.Commit()
}

func (s *Store) TouchToken(ctx context.Context, tokenID int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE api_tokens SET last_used_at = NOW() WHERE id = $1`, tokenID)
	return err
}

func insertToken(ctx context.Context, q querier, in CreateTokenInput) (APIToken, error) {
	return scanToken(q.QueryRowContext(ctx, `
		INSERT INTO api_tokens (workspace_id, created_by, name, remark, token_hash, token_suffix, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING `+tokenColumns,
		in.WorkspaceID, in.ActorID, in.Name, in.Remark, in.TokenHash, in.Suffix, in.ExpiresAt))
}

func scanToken(row interface{ Scan(dest ...any) error }) (APIToken, error) {
	var t APIToken
	var expires, revoked, lastUsed sql.NullTime
	if err := row.Scan(&t.ID, &t.WorkspaceID, &t.Name, &t.Remark, &t.Suffix,
		&expires, &revoked, &lastUsed, &t.CreatedAt); err != nil {
		return t, err
	}
	t.ExpiresAt = nullTimePtr(expires)
	t.RevokedAt = nullTimePtr(revoked)
	t.LastUsedAt = nullTimePtr(lastUsed)
	return t, nil
}

func writeAudit(ctx context.Context, q querier, actorID *int64, workspaceID int64, action, targetType string, targetID int64, before, after any) error {
	beforeJSON, err := jsonOrNil(before)
	if err != nil {
		return err
	}
	afterJSON, err := jsonOrNil(after)
	if err != nil {
		return err
	}
	_, err = q.ExecContext(ctx, `
		INSERT INTO audit_logs (actor_id, workspace_id, action, target_type, target_id, before_json, after_json)
		VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7::jsonb)
	`, actorID, workspaceID, action, targetType, fmt.Sprintf("%d", targetID), beforeJSON, afterJSON)
	return err
}

func jsonOrNil(v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func nullTimePtr(v sql.NullTime) *time.Time {
	if !v.Valid {
		return nil
	}
	t := v.Time
	return &t
}
