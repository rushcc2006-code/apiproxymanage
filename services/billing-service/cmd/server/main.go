package main

import (
	"log"
	"net/http"

	"github.com/apiplat/platform/packages/go-shared/config"
	"github.com/apiplat/platform/packages/go-shared/envelope"
	"github.com/apiplat/platform/packages/go-shared/errcode"
)

// billing-service：工作区钱包、调用计量（requestId 幂等）、日汇总对账与发票工单。
func main() {
	addr := config.EnvOrDefault("BILLING_HTTP_ADDR", ":8084")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		envelope.WriteJSON(w, http.StatusOK, errcode.OK, "ok", envelope.NewRequestID(), map[string]string{
			"service": "billing-service",
			"status":  "healthy",
		})
	})

	log.Printf("[billing-service] listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("[billing-service] server exited: %v", err)
	}
}
