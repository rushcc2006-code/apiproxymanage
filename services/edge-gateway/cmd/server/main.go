package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/apiplat/platform/adapters/ecommerce"
	"github.com/apiplat/platform/adapters/ecommerce/premium"
	"github.com/apiplat/platform/adapters/ecommerce/standard"
	"github.com/apiplat/platform/packages/go-shared/authsdk"
	"github.com/apiplat/platform/packages/go-shared/config"
	"github.com/apiplat/platform/packages/go-shared/db"
	"github.com/apiplat/platform/packages/go-shared/envelope"
	"github.com/apiplat/platform/packages/go-shared/errcode"
	"github.com/apiplat/platform/packages/go-shared/httpx"
	"github.com/apiplat/platform/packages/go-shared/store"
)

const nodeReloadInterval = 15 * time.Second

// edge-gateway 严格按开发文档 6.3 节管道顺序处理业务请求：
// 1. 恢复/生成 requestId（节点被下架时直接 503 + 提示刷新）
// 2. 校验 routeToken + 池归属（防越权蹭大客户 IP，失败返回 403 且不扣费）
// 3. API Token 鉴权，并核对 Token 所属工作区与 routeToken 一致、当前仍有权访问该池
// 4. 目录与维护态检查
// 5. 限流
// 6. 余额预检/预占
// 7. 按 tier 选择 Standard / Premium Adapter 调用上游
// 8. 按 billingMode (默认 on_success) 结算计量（requestId 幂等）
// 9. 统一信封响应 + 节点元信息响应头
func main() {
	nodeID := config.EnvOrDefault("EDGE_NODE_ID", "node-shared-01")
	hmacSecret := config.EnvOrDefault("ROUTE_TOKEN_HMAC_SECRET", "dev-only-change-me-route-secret")
	pepper := config.EnvOrDefault("TOKEN_PEPPER", "dev-only-change-me-token-pepper")
	databaseURL := config.EnvOrDefault("DATABASE_URL", "postgres://apiplat:apiplat_dev@localhost:5432/apiplat?sslmode=disable")
	certFile := config.EnvOrDefault("EDGE_TLS_CERT_FILE", "")
	keyFile := config.EnvOrDefault("EDGE_TLS_KEY_FILE", "")

	sqlDB, err := db.Open(databaseURL)
	if err != nil {
		log.Fatalf("[edge-gateway] database: %v", err)
	}
	defer sqlDB.Close()
	st := store.New(sqlDB)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	node, err := st.FindNodeByNodeID(ctx, nodeID)
	cancel()
	if errors.Is(err, store.ErrNotFound) {
		log.Fatalf("[edge-gateway] node %q is not registered; add it in the admin console first", nodeID)
	}
	if err != nil {
		log.Fatalf("[edge-gateway] load node %q: %v", nodeID, err)
	}

	var current atomic.Pointer[store.IPNode]
	current.Store(&node)
	go reloadNode(st, nodeID, &current)

	addr := config.EnvOrDefault("EDGE_HTTP_ADDR", net.JoinHostPort(node.IP, strconv.Itoa(node.Port)))

	stdAdapter := standard.New()
	premAdapter := premium.New()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		n := current.Load()
		envelope.WriteJSON(w, http.StatusOK, errcode.OK, "ok", envelope.NewRequestID(), map[string]any{
			"service":  "edge-gateway",
			"nodeId":   n.NodeID,
			"nodeIp":   n.IP,
			"poolId":   n.PoolCode,
			"poolType": n.PoolType,
			"enabled":  n.Enabled,
		})
	})

	mux.HandleFunc("GET /v1/ecommerce/products/{productId}", func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &httpx.StatusRecorder{ResponseWriter: w, Status: http.StatusOK}
		n := current.Load()
		var workspaceID int64
		tier, channel := "-", "-"

		// Step 1: 恢复或生成 requestId
		reqID := r.Header.Get("X-Request-Id")
		if reqID == "" {
			reqID = envelope.NewRequestID()
		}
		defer func() {
			log.Printf("access request_id=%s workspace=%d tier=%s node_id=%s node_ip=%s pool=%s channel=%s status=%d latency_ms=%d",
				reqID, workspaceID, tier, n.NodeID, n.IP, n.PoolCode, channel, rec.Status, time.Since(start).Milliseconds())
		}()
		rec.Header().Set("X-Node-Id", n.NodeID)

		if !n.Enabled {
			rec.Header().Set("X-Refresh-Endpoints", "true")
			envelope.WriteJSON(rec, http.StatusServiceUnavailable, errcode.NodeUnavailable, "node is not schedulable, refresh endpoints", reqID, nil)
			return
		}

		// Step 2: 防越权校验（routeToken 验签 + 节点池白名单）
		claims, err := authsdk.VerifyRouteToken(hmacSecret, r.Header.Get("X-Route-Token"), time.Now())
		if err != nil {
			if errors.Is(err, authsdk.ErrExpiredRouteToken) {
				rec.Header().Set("X-Refresh-Endpoints", "true")
			}
			envelope.WriteJSON(rec, http.StatusForbidden, errcode.ForbiddenPool, "invalid or expired route token", reqID, nil)
			return
		}
		if err := authsdk.CheckPoolAccess(n.PoolCode, n.PoolType, claims); err != nil {
			envelope.WriteJSON(rec, http.StatusForbidden, errcode.ForbiddenPool, "pool access forbidden for workspace tier", reqID, nil)
			return
		}

		// Step 3: API Token 鉴权
		rawToken := r.URL.Query().Get("token")
		if rawToken == "" {
			envelope.WriteJSON(rec, http.StatusUnauthorized, errcode.Unauthorized, "missing api token", reqID, nil)
			return
		}
		tw, err := st.FindWorkspaceByTokenHash(r.Context(), authsdk.HashToken(pepper, rawToken))
		if errors.Is(err, store.ErrNotFound) {
			envelope.WriteJSON(rec, http.StatusUnauthorized, errcode.Unauthorized, "invalid, expired or revoked api token", reqID, nil)
			return
		}
		if err != nil {
			envelope.WriteJSON(rec, http.StatusInternalServerError, errcode.InternalError, "token lookup failed", reqID, nil)
			return
		}
		workspaceID = tw.WorkspaceID
		tier = tw.Workspace.Tier

		// routeToken 只能由签发给的工作区使用；等级被降级或专属池被解绑后立即失去访问权
		if claims.WorkspaceID != tw.WorkspaceID {
			envelope.WriteJSON(rec, http.StatusForbidden, errcode.ForbiddenPool, "route token was issued to another workspace", reqID, nil)
			return
		}
		entitled := authsdk.RouteTokenClaims{
			WorkspaceID: tw.WorkspaceID,
			Tier:        tw.Workspace.Tier,
			PoolID:      tw.Workspace.DedicatedPoolCode.String,
		}
		if err := authsdk.CheckPoolAccess(n.PoolCode, n.PoolType, entitled); err != nil {
			rec.Header().Set("X-Refresh-Endpoints", "true")
			envelope.WriteJSON(rec, http.StatusForbidden, errcode.ForbiddenPool, "workspace is no longer entitled to this pool", reqID, nil)
			return
		}
		rec.Header().Set("X-Tier", tier)
		go touchToken(st, tw.TokenID)

		// Step 4-6: 目录维护态、限流、余额预检（M1/M2 接入 catalog-service 与 billing-service）

		// Step 7: 按工作区 tier 分流至 Standard / Premium 上游通道
		var adapter ecommerce.Adapter = stdAdapter
		if tier == authsdk.TierEnterprise {
			adapter = premAdapter
		}
		channel = adapter.ChannelName()
		res, err := adapter.Invoke(r.Context(), ecommerce.Request{
			RequestID: reqID,
			APIID:     "ecommerce.product.detail",
			Tier:      tier,
			Params: map[string]string{
				"productId": r.PathValue("productId"),
				"platform":  r.URL.Query().Get("platform"),
			},
		})
		if err != nil {
			// 平台或上游异常：on_success 模式下严禁扣费
			envelope.WriteJSON(rec, http.StatusBadGateway, errcode.UpstreamError, "upstream request failed", reqID, nil)
			return
		}

		// Step 8: 计费结算占位（M2 接入 billing-service 按 requestId 幂等落账）

		// Step 9: 统一响应信封
		envelope.WriteJSON(rec, http.StatusOK, errcode.OK, "ok", reqID, res.Payload)
	})

	if certFile != "" && keyFile != "" {
		log.Printf("[edge-gateway] listening TLS on %s (node=%s pool=%s/%s)", addr, node.NodeID, node.PoolCode, node.PoolType)
		if err := http.ListenAndServeTLS(addr, certFile, keyFile, mux); err != nil {
			log.Fatalf("[edge-gateway] TLS server exited: %v", err)
		}
		return
	}

	log.Printf("[edge-gateway] local HTTP fallback on %s (node=%s pool=%s/%s; 生产环境必须配置公信 IP SSL 证书 EDGE_TLS_CERT_FILE/KEY_FILE)",
		addr, node.NodeID, node.PoolCode, node.PoolType)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("[edge-gateway] server exited: %v", err)
	}
}

// reloadNode 周期性同步管理后台对节点的启停 / 改池操作；节点被删除时视为下架。
func reloadNode(st *store.Store, nodeID string, current *atomic.Pointer[store.IPNode]) {
	ticker := time.NewTicker(nodeReloadInterval)
	defer ticker.Stop()
	for range ticker.C {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		n, err := st.FindNodeByNodeID(ctx, nodeID)
		cancel()
		switch {
		case errors.Is(err, store.ErrNotFound):
			disabled := *current.Load()
			disabled.Enabled = false
			current.Store(&disabled)
		case err != nil:
			log.Printf("[edge-gateway] reload node %q: %v", nodeID, err)
		default:
			current.Store(&n)
		}
	}
}

func touchToken(st *store.Store, tokenID int64) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := st.TouchToken(ctx, tokenID); err != nil {
		log.Printf("[edge-gateway] touch token %d: %v", tokenID, err)
	}
}
