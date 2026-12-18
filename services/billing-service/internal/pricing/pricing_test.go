package pricing

import "testing"

func TestCalculateAmountFenAndShouldCharge(t *testing.T) {
	if got := CalculateAmountFen(100, 8000); got != 80 {
		t.Fatalf("expected 80 fen, got %d", got)
	}
	if ShouldCharge(BillingModeOnSuccess, false, false) {
		t.Fatalf("on_success must not charge when business failed")
	}
	if !ShouldCharge(BillingModeOnSuccess, false, true) {
		t.Fatalf("on_success must charge when business succeeded")
	}
	if ShouldCharge(BillingModeOnRequest, true, false) {
		t.Fatalf("platform 5xx must never charge even for on_request")
	}
	if !ShouldCharge(BillingModeOnRequest, false, false) {
		t.Fatalf("on_request should charge when accepted without platform 5xx")
	}
}
