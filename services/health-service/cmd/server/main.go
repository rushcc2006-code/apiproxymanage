package main

import (
	"log"
	"net/http"

	"github.com/apiplat/platform/packages/go-shared/config"
	"github.com/apiplat/platform/packages/go-shared/envelope"
	"github.com/apiplat/platform/packages/go-shared/errcode"
)

// health-service：IP 节点探针（≤15-30s 自动摘除与灰度回切）、接口×等级通道探针、IP SSL 证书有效期巡检。
func main() {
	addr := config.EnvOrDefault("HEALTH_HTTP_ADDR", ":8086")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		envelope.WriteJSON(w, http.StatusOK, errcode.OK, "ok", envelope.NewRequestID(), map[string]string{
			"service": "health-service",
			"status":  "healthy",
		})
	})

	log.Printf("[health-service] listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("[health-service] server exited: %v", err)
	}
}
