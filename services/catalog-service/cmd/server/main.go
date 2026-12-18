package main

import (
	"log"
	"net/http"

	"github.com/apiplat/platform/packages/go-shared/config"
	"github.com/apiplat/platform/packages/go-shared/envelope"
	"github.com/apiplat/platform/packages/go-shared/errcode"
)

// catalog-service：接口目录、版本、定价、billingMode、双质量通道绑定与 OpenAPI 3.1 发布元数据。
func main() {
	addr := config.EnvOrDefault("CATALOG_HTTP_ADDR", ":8083")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		envelope.WriteJSON(w, http.StatusOK, errcode.OK, "ok", envelope.NewRequestID(), map[string]string{
			"service": "catalog-service",
			"status":  "healthy",
		})
	})

	log.Printf("[catalog-service] listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("[catalog-service] server exited: %v", err)
	}
}
