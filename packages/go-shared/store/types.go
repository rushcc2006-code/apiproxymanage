package store

import (
	"database/sql"
	"errors"
	"time"
)

var ErrNotFound = errors.New("not found")

type Workspace struct {
	ID                 int64
	Name               string
	Tier               string
	DiscountBps        int
	TTLOverrideSeconds sql.NullInt64
	Status             string
	DedicatedPoolID    sql.NullInt64
	DedicatedPoolCode  sql.NullString
}

type TokenWorkspace struct {
	TokenID     int64
	WorkspaceID int64
	Workspace   Workspace
}

type IPPool struct {
	ID            int64     `json:"id"`
	Code          string    `json:"code"`
	Name          string    `json:"name"`
	PoolType      string    `json:"poolType"`
	Region        string    `json:"region"`
	DefaultTTLSec int       `json:"defaultTtlSec"`
	Enabled       bool      `json:"enabled"`
	CreatedAt     time.Time `json:"createdAt"`
	NodeCount     int       `json:"nodeCount"`
	HealthyNodes  int       `json:"healthyNodes"`
}

type IPNode struct {
	ID           int64      `json:"id"`
	NodeID       string     `json:"nodeId"`
	PoolID       int64      `json:"poolId"`
	PoolCode     string     `json:"poolCode"`
	PoolType     string     `json:"poolType"`
	IP           string     `json:"ip"`
	Port         int        `json:"port"`
	Region       string     `json:"region"`
	Weight       int        `json:"weight"`
	HealthStatus string     `json:"healthStatus"`
	CertStatus   string     `json:"certStatus"`
	CertNotAfter *time.Time `json:"certNotAfter,omitempty"`
	Enabled      bool       `json:"enabled"`
}

type WorkspaceSummary struct {
	ID              int64      `json:"id"`
	Name            string     `json:"name"`
	WorkspaceType   string     `json:"workspaceType"`
	Tier            string     `json:"tier"`
	DiscountBps     int        `json:"discountBps"`
	TierExpiresAt   *time.Time `json:"tierExpiresAt,omitempty"`
	Status          string     `json:"status"`
	DedicatedPoolID *int64     `json:"dedicatedPoolId,omitempty"`
	DedicatedCode   string     `json:"dedicatedPoolCode,omitempty"`
	BalanceFen      int64      `json:"balanceFen"`
}
