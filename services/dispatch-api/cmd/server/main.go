package main

import (
	"log"
	"net/http"
	"time"

	"github.com/apiplat/platform/packages/go-shared/authsdk"
	"github.com/apiplat/platform/packages/go-shared/config"
	"github.com/apiplat/platform/packages/go-shared/db"
	"github.com/apiplat/platform/packages/go-shared/envelope"
	"github.com/apiplat/platform/packages/go-shared/errcode"
	"github.com/apiplat/platform/packages/go-shared/store"
)

type endpointItem struct {
	NodeID   string `json:"nodeId"`
	IP       string `json:"ip"`
	Port     int    `json:"port"`
	Protocol string `json:"protocol"`
	BaseURL  string `json:"baseUrl"`
	Weight   int    `json:"weight"`
	Region   string `json:"region"`
	PoolType string `json:"poolType"`
}

func main() {
	addr := config.EnvOrDefault("DISPATCH_HTTP_ADDR", ":8081")
	hmacSecret := config.EnvOrDefault("ROUTE_TOKEN_HMAC_SECRET", "dev-only-change-me-route-secret")
	pepper := config.EnvOrDefault("TOKEN_PEPPER", "dev-only-change-me-token-pepper")
	databaseURL := config.EnvOrDefault("DATABASE_URL", "postgres://apiplat:apiplat_dev@localhost:5432/apiplat?sslmode=disable")

	sqlDB, err := db.Open(databaseURL)
	if err != nil {
		log.Fatalf("[dispatch-api] database: %v", err)
	}
	defer sqlDB.Close()
	st := store.New(sqlDB)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		envelope.WriteJSON(w, http.StatusOK, errcode.OK, "ok", envelope.NewRequestID(), map[string]string{
			"service": "dispatch-api",
			"status":  "healthy",
		})
	})

	mux.HandleFunc("GET /v1/endpoints", func(w http.ResponseWriter, r *http.Request) {
		reqID := envelope.NewRequestID()
		rawToken := r.URL.Query().Get("token")
		if rawToken == "" {
			envelope.WriteJSON(w, http.StatusUnauthorized, errcode.Unauthorized, "missing token", reqID, nil)
			return
		}

		tw, err := st.FindWorkspaceByTokenHash(r.Context(), authsdk.HashToken(pepper, rawToken))
		if err == store.ErrNotFound {
			envelope.WriteJSON(w, http.StatusUnauthorized, errcode.Unauthorized, "invalid token", reqID, nil)
			return
		}
		if err != nil {
			envelope.WriteJSON(w, http.StatusInternalServerError, errcode.InternalError, "token lookup failed", reqID, nil)
			return
		}

		tier := tw.Workspace.Tier
		poolType := authsdk.PoolShared
		if tier == authsdk.TierEnterprise {
			if tw.Workspace.DedicatedPoolID.Valid {
				poolType = authsdk.PoolDedicated
			} else {
				poolType = authsdk.PoolEnterpriseShared
			}
		}

		region := r.URL.Query().Get("region")
		nodes, poolCode, ttlSec, err := st.ListSchedulableNodes(r.Context(), poolType, tw.Workspace.DedicatedPoolID, region)
		if err != nil {
			envelope.WriteJSON(w, http.StatusInternalServerError, errcode.InternalError, "failed to list endpoints", reqID, nil)
			return
		}
		if ttlSec <= 0 {
			ttlSec = 120
		}
		if tw.Workspace.TTLOverrideSeconds.Valid {
			ttlSec = int(tw.Workspace.TTLOverrideSeconds.Int64)
		}
		if poolCode == "" {
			poolCode = "pool-shared-default"
		}

		routeToken, err := authsdk.SignRouteToken(hmacSecret, authsdk.RouteTokenClaims{
			WorkspaceID: tw.WorkspaceID,
			PoolID:      poolCode,
			PoolType:    poolType,
			Tier:        tier,
			Exp:         time.Now().Add(time.Duration(ttlSec) * time.Second).Unix(),
		})
		if err != nil {
			envelope.WriteJSON(w, http.StatusInternalServerError, errcode.InternalError, "failed to sign route token", reqID, nil)
			return
		}

		items := make([]endpointItem, 0, len(nodes))
		for _, n := range nodes {
			items = append(items, endpointItem{
				NodeID:   n.NodeID,
				IP:       n.IP,
				Port:     n.Port,
				Protocol: "https",
				BaseURL:  "https://" + n.IP + ":" + itoa(n.Port),
				Weight:   n.Weight,
				Region:   n.Region,
				PoolType: n.PoolType,
			})
		}

		refreshAfter := ttlSec - 30
		if refreshAfter < 30 {
			refreshAfter = ttlSec / 2
		}

		envelope.WriteJSON(w, http.StatusOK, errcode.OK, "ok", reqID, map[string]any{
			"tier":         tier,
			"ttlSeconds":   ttlSec,
			"refreshAfter": refreshAfter,
			"routeToken":   routeToken,
			"endpoints":    items,
		})
	})

	log.Printf("[dispatch-api] listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("[dispatch-api] server exited: %v", err)
	}
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var b [12]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	return string(b[i:])
}
