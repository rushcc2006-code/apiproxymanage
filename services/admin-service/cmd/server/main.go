package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/apiplat/platform/packages/go-shared/authsdk"
	"github.com/apiplat/platform/packages/go-shared/config"
	"github.com/apiplat/platform/packages/go-shared/db"
	"github.com/apiplat/platform/packages/go-shared/envelope"
	"github.com/apiplat/platform/packages/go-shared/errcode"
	"github.com/apiplat/platform/packages/go-shared/httpx"
	"github.com/apiplat/platform/packages/go-shared/store"
)

func main() {
	addr := config.EnvOrDefault("ADMIN_HTTP_ADDR", ":8087")
	databaseURL := config.EnvOrDefault("DATABASE_URL", "postgres://apiplat:apiplat_dev@localhost:5432/apiplat?sslmode=disable")

	sqlDB, err := db.Open(databaseURL)
	if err != nil {
		log.Fatalf("[admin-service] database: %v", err)
	}
	defer sqlDB.Close()
	st := store.New(sqlDB)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		envelope.WriteJSON(w, http.StatusOK, errcode.OK, "ok", envelope.NewRequestID(), map[string]string{
			"service": "admin-service",
			"status":  "healthy",
		})
	})

	mux.HandleFunc("GET /v1/admin/ip-pools", func(w http.ResponseWriter, r *http.Request) {
		reqID := envelope.NewRequestID()
		pools, err := st.ListPools(r.Context())
		if err != nil {
			envelope.WriteJSON(w, http.StatusInternalServerError, errcode.InternalError, err.Error(), reqID, nil)
			return
		}
		envelope.WriteJSON(w, http.StatusOK, errcode.OK, "ok", reqID, map[string]any{"items": pools})
	})

	mux.HandleFunc("POST /v1/admin/ip-pools", func(w http.ResponseWriter, r *http.Request) {
		reqID := envelope.NewRequestID()
		var body struct {
			Code          string `json:"code"`
			Name          string `json:"name"`
			PoolType      string `json:"poolType"`
			Region        string `json:"region"`
			DefaultTTLSec int    `json:"defaultTtlSec"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			envelope.WriteJSON(w, http.StatusBadRequest, errcode.InvalidArgument, "invalid json", reqID, nil)
			return
		}
		if body.Code == "" || body.Name == "" || body.PoolType == "" {
			envelope.WriteJSON(w, http.StatusBadRequest, errcode.InvalidArgument, "code/name/poolType required", reqID, nil)
			return
		}
		if body.Region == "" {
			body.Region = "cn-east"
		}
		if body.DefaultTTLSec == 0 {
			body.DefaultTTLSec = 120
		}
		pool, err := st.CreatePool(r.Context(), body.Code, body.Name, body.PoolType, body.Region, body.DefaultTTLSec)
		if err != nil {
			envelope.WriteJSON(w, http.StatusBadRequest, errcode.InvalidArgument, err.Error(), reqID, nil)
			return
		}
		envelope.WriteJSON(w, http.StatusOK, errcode.OK, "ok", reqID, pool)
	})

	mux.HandleFunc("GET /v1/admin/ip-nodes", func(w http.ResponseWriter, r *http.Request) {
		reqID := envelope.NewRequestID()
		var poolID int64
		if v := r.URL.Query().Get("poolId"); v != "" {
			poolID, _ = strconv.ParseInt(v, 10, 64)
		}
		nodes, err := st.ListNodes(r.Context(), poolID)
		if err != nil {
			envelope.WriteJSON(w, http.StatusInternalServerError, errcode.InternalError, err.Error(), reqID, nil)
			return
		}
		envelope.WriteJSON(w, http.StatusOK, errcode.OK, "ok", reqID, map[string]any{"items": nodes})
	})

	mux.HandleFunc("POST /v1/admin/ip-nodes", func(w http.ResponseWriter, r *http.Request) {
		reqID := envelope.NewRequestID()
		var body store.CreateNodeInput
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			envelope.WriteJSON(w, http.StatusBadRequest, errcode.InvalidArgument, "invalid json", reqID, nil)
			return
		}
		// 证书准入门禁：未 valid/expiring 的节点禁止直接 enabled 上架
		if body.Enabled && body.CertStatus != "valid" && body.CertStatus != "expiring" {
			envelope.WriteJSON(w, http.StatusBadRequest, errcode.InvalidArgument,
				"node with invalid/pending cert cannot be enabled for scheduling", reqID, nil)
			return
		}
		if body.Port == 0 {
			body.Port = 443
		}
		if body.Region == "" {
			body.Region = "cn-east"
		}
		if body.Weight == 0 {
			body.Weight = 100
		}
		node, err := st.CreateNode(r.Context(), body)
		if err != nil {
			envelope.WriteJSON(w, http.StatusBadRequest, errcode.InvalidArgument, err.Error(), reqID, nil)
			return
		}
		envelope.WriteJSON(w, http.StatusOK, errcode.OK, "ok", reqID, node)
	})

	mux.HandleFunc("PATCH /v1/admin/ip-nodes/{id}", func(w http.ResponseWriter, r *http.Request) {
		reqID := envelope.NewRequestID()
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		var body struct {
			Enabled      *bool   `json:"enabled"`
			HealthStatus *string `json:"healthStatus"`
			CertStatus   *string `json:"certStatus"`
			Weight       *int    `json:"weight"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			envelope.WriteJSON(w, http.StatusBadRequest, errcode.InvalidArgument, "invalid json", reqID, nil)
			return
		}
		if body.Enabled != nil && *body.Enabled {
			// 上架前再查一次证书状态
			nodes, err := st.ListNodes(r.Context(), 0)
			if err != nil {
				envelope.WriteJSON(w, http.StatusInternalServerError, errcode.InternalError, err.Error(), reqID, nil)
				return
			}
			var found *store.IPNode
			for i := range nodes {
				if nodes[i].ID == id {
					found = &nodes[i]
					break
				}
			}
			if found == nil {
				envelope.WriteJSON(w, http.StatusNotFound, errcode.NotFound, "node not found", reqID, nil)
				return
			}
			cert := found.CertStatus
			if body.CertStatus != nil {
				cert = *body.CertStatus
			}
			if cert != "valid" && cert != "expiring" {
				envelope.WriteJSON(w, http.StatusBadRequest, errcode.InvalidArgument,
					"cannot enable node without valid IP SSL certificate", reqID, nil)
				return
			}
		}
		node, err := st.UpdateNodeStatus(r.Context(), id, body.Enabled, body.HealthStatus, body.CertStatus, body.Weight)
		if errors.Is(err, store.ErrNotFound) {
			envelope.WriteJSON(w, http.StatusNotFound, errcode.NotFound, "node not found", reqID, nil)
			return
		}
		if err != nil {
			envelope.WriteJSON(w, http.StatusInternalServerError, errcode.InternalError, err.Error(), reqID, nil)
			return
		}
		envelope.WriteJSON(w, http.StatusOK, errcode.OK, "ok", reqID, node)
	})

	mux.HandleFunc("GET /v1/admin/workspaces", func(w http.ResponseWriter, r *http.Request) {
		reqID := envelope.NewRequestID()
		items, err := st.ListWorkspaces(r.Context(), strings.TrimSpace(r.URL.Query().Get("q")))
		if err != nil {
			envelope.WriteJSON(w, http.StatusInternalServerError, errcode.InternalError, err.Error(), reqID, nil)
			return
		}
		envelope.WriteJSON(w, http.StatusOK, errcode.OK, "ok", reqID, map[string]any{"items": items})
	})

	mux.HandleFunc("PUT /v1/admin/workspaces/{workspaceId}/tier", func(w http.ResponseWriter, r *http.Request) {
		reqID := envelope.NewRequestID()
		workspaceID, _ := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
		var body struct {
			Tier            string  `json:"tier"`
			DiscountBps     int     `json:"discountBps"`
			ExpiresAt       *string `json:"expiresAt"`
			DedicatedPoolID *int64  `json:"dedicatedPoolId"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			envelope.WriteJSON(w, http.StatusBadRequest, errcode.InvalidArgument, "invalid json", reqID, nil)
			return
		}
		if body.Tier != authsdk.TierStandard && body.Tier != authsdk.TierEnterprise {
			envelope.WriteJSON(w, http.StatusBadRequest, errcode.InvalidArgument, "tier must be standard or enterprise", reqID, nil)
			return
		}
		if body.DiscountBps <= 0 || body.DiscountBps > 10000 {
			envelope.WriteJSON(w, http.StatusBadRequest, errcode.InvalidArgument, "discountBps must be 1..10000", reqID, nil)
			return
		}
		var expires *time.Time
		if body.ExpiresAt != nil && *body.ExpiresAt != "" {
			t, err := time.Parse(time.RFC3339, *body.ExpiresAt)
			if err != nil {
				envelope.WriteJSON(w, http.StatusBadRequest, errcode.InvalidArgument, "expiresAt must be RFC3339", reqID, nil)
				return
			}
			expires = &t
		}
		actor := int64(1)
		ws, err := st.UpdateWorkspaceTier(r.Context(), workspaceID, store.UpdateTierInput{
			Tier:            body.Tier,
			DiscountBps:     body.DiscountBps,
			ExpiresAt:       expires,
			DedicatedPoolID: body.DedicatedPoolID,
			ActorID:         &actor,
		})
		if errors.Is(err, store.ErrNotFound) {
			envelope.WriteJSON(w, http.StatusNotFound, errcode.NotFound, "workspace or pool not found", reqID, nil)
			return
		}
		if err != nil {
			envelope.WriteJSON(w, http.StatusBadRequest, errcode.InvalidArgument, err.Error(), reqID, nil)
			return
		}
		envelope.WriteJSON(w, http.StatusOK, errcode.OK, "ok", reqID, ws)
	})

	log.Printf("[admin-service] listening on %s", addr)
	if err := http.ListenAndServe(addr, httpx.CORS(mux)); err != nil {
		log.Fatalf("[admin-service] server exited: %v", err)
	}
}
