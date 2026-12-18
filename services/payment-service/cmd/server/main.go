package main

import (
	"log"
	"net/http"

	"github.com/apiplat/platform/packages/go-shared/config"
	"github.com/apiplat/platform/packages/go-shared/envelope"
	"github.com/apiplat/platform/packages/go-shared/errcode"
)

// payment-service：微信支付 + 支付宝线上充值、回调验签幂等入账、后台人工入账与日终对账。
func main() {
	addr := config.EnvOrDefault("PAYMENT_HTTP_ADDR", ":8085")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		envelope.WriteJSON(w, http.StatusOK, errcode.OK, "ok", envelope.NewRequestID(), map[string]string{
			"service": "payment-service",
			"status":  "healthy",
		})
	})

	log.Printf("[payment-service] listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("[payment-service] server exited: %v", err)
	}
}
