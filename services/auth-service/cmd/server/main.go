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

const maxTokenNameLen = 64

// auth-service：账号、团队成员角色、API Token（仅哈希存储）、工作区等级（人工开通）与专属池绑定。
func main() {
	addr := config.EnvOrDefault("AUTH_HTTP_ADDR", ":8082")
	pepper := config.EnvOrDefault("TOKEN_PEPPER", "dev-only-change-me-token-pepper")
	databaseURL := config.EnvOrDefault("DATABASE_URL", "postgres://apiplat:apiplat_dev@localhost:5432/apiplat?sslmode=disable")

	sqlDB, err := db.Open(databaseURL)
	if err != nil {
		log.Fatalf("[auth-service] database: %v", err)
	}
	defer sqlDB.Close()
	st := store.New(sqlDB)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		envelope.WriteJSON(w, http.StatusOK, errcode.OK, "ok", envelope.NewRequestID(), map[string]string{
			"service": "auth-service",
			"status":  "healthy",
		})
	})

	mux.HandleFunc("GET /v1/workspaces/{workspaceId}/tokens", func(w http.ResponseWriter, r *http.Request) {
		reqID := envelope.NewRequestID()
		wsID, ok := pathID(w, r, "workspaceId", reqID)
		if !ok {
			return
		}
		items, err := st.ListTokens(r.Context(), wsID)
		if err != nil {
			envelope.WriteJSON(w, http.StatusInternalServerError, errcode.InternalError, "list tokens failed", reqID, nil)
			return
		}
		envelope.WriteJSON(w, http.StatusOK, errcode.OK, "ok", reqID, map[string]any{"items": items})
	})

	mux.HandleFunc("POST /v1/workspaces/{workspaceId}/tokens", func(w http.ResponseWriter, r *http.Request) {
		reqID := envelope.NewRequestID()
		wsID, ok := pathID(w, r, "workspaceId", reqID)
		if !ok {
			return
		}
		var body struct {
			Name      string `json:"name"`
			Remark    string `json:"remark"`
			ExpiresAt string `json:"expiresAt"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			envelope.WriteJSON(w, http.StatusBadRequest, errcode.InvalidArgument, "invalid json", reqID, nil)
			return
		}
		name := strings.TrimSpace(body.Name)
		if name == "" || len(name) > maxTokenNameLen {
			envelope.WriteJSON(w, http.StatusBadRequest, errcode.InvalidArgument, "name is required (max 64 chars)", reqID, nil)
			return
		}
		expiresAt, err := parseFutureTime(body.ExpiresAt)
		if err != nil {
			envelope.WriteJSON(w, http.StatusBadRequest, errcode.InvalidArgument, err.Error(), reqID, nil)
			return
		}

		raw, err := authsdk.GenerateToken()
		if err != nil {
			envelope.WriteJSON(w, http.StatusInternalServerError, errcode.InternalError, "generate token failed", reqID, nil)
			return
		}
		item, err := st.CreateToken(r.Context(), store.CreateTokenInput{
			WorkspaceID: wsID,
			Name:        name,
			Remark:      strings.TrimSpace(body.Remark),
			TokenHash:   authsdk.HashToken(pepper, raw),
			Suffix:      authsdk.TokenLast4(raw),
			ExpiresAt:   expiresAt,
		})
		if errors.Is(err, store.ErrNotFound) {
			envelope.WriteJSON(w, http.StatusNotFound, errcode.NotFound, "workspace not found", reqID, nil)
			return
		}
		if err != nil {
			envelope.WriteJSON(w, http.StatusInternalServerError, errcode.InternalError, "create token failed", reqID, nil)
			return
		}
		envelope.WriteJSON(w, http.StatusOK, errcode.OK, "ok", reqID, map[string]any{
			"token":  raw,
			"item":   item,
			"notice": "token plaintext is shown only once; store it securely",
		})
	})

	mux.HandleFunc("POST /v1/workspaces/{workspaceId}/tokens/{tokenId}/revoke", func(w http.ResponseWriter, r *http.Request) {
		reqID := envelope.NewRequestID()
		wsID, ok := pathID(w, r, "workspaceId", reqID)
		if !ok {
			return
		}
		tokenID, ok := pathID(w, r, "tokenId", reqID)
		if !ok {
			return
		}
		item, err := st.RevokeToken(r.Context(), wsID, tokenID, nil)
		if errors.Is(err, store.ErrNotFound) {
			envelope.WriteJSON(w, http.StatusNotFound, errcode.NotFound, "token not found", reqID, nil)
			return
		}
		if err != nil {
			envelope.WriteJSON(w, http.StatusInternalServerError, errcode.InternalError, "revoke token failed", reqID, nil)
			return
		}
		envelope.WriteJSON(w, http.StatusOK, errcode.OK, "ok", reqID, item)
	})

	mux.HandleFunc("POST /v1/workspaces/{workspaceId}/tokens/{tokenId}/rotate", func(w http.ResponseWriter, r *http.Request) {
		reqID := envelope.NewRequestID()
		wsID, ok := pathID(w, r, "workspaceId", reqID)
		if !ok {
			return
		}
		tokenID, ok := pathID(w, r, "tokenId", reqID)
		if !ok {
			return
		}
		raw, err := authsdk.GenerateToken()
		if err != nil {
			envelope.WriteJSON(w, http.StatusInternalServerError, errcode.InternalError, "generate token failed", reqID, nil)
			return
		}
		oldTok, newTok, err := st.RotateToken(r.Context(), wsID, tokenID, authsdk.HashToken(pepper, raw), authsdk.TokenLast4(raw), nil)
		switch {
		case errors.Is(err, store.ErrNotFound):
			envelope.WriteJSON(w, http.StatusNotFound, errcode.NotFound, "token not found", reqID, nil)
			return
		case errors.Is(err, store.ErrTokenRevoked):
			envelope.WriteJSON(w, http.StatusConflict, errcode.InvalidArgument, "token already revoked", reqID, nil)
			return
		case err != nil:
			envelope.WriteJSON(w, http.StatusInternalServerError, errcode.InternalError, "rotate token failed", reqID, nil)
			return
		}
		envelope.WriteJSON(w, http.StatusOK, errcode.OK, "ok", reqID, map[string]any{
			"token":   raw,
			"item":    newTok,
			"revoked": oldTok,
			"notice":  "token plaintext is shown only once; store it securely",
		})
	})

	log.Printf("[auth-service] listening on %s", addr)
	if err := http.ListenAndServe(addr, httpx.CORS(mux)); err != nil {
		log.Fatalf("[auth-service] server exited: %v", err)
	}
}

func pathID(w http.ResponseWriter, r *http.Request, name, reqID string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id <= 0 {
		envelope.WriteJSON(w, http.StatusBadRequest, errcode.InvalidArgument, "invalid "+name, reqID, nil)
		return 0, false
	}
	return id, true
}

func parseFutureTime(v string) (*time.Time, error) {
	if strings.TrimSpace(v) == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return nil, errors.New("expiresAt must be RFC3339")
	}
	if !t.After(time.Now()) {
		return nil, errors.New("expiresAt must be in the future")
	}
	return &t, nil
}
