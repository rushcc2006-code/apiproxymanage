package authsdk

import (
	"testing"
	"time"
)

func TestGenerateTokenIsUniqueAndHashed(t *testing.T) {
	a, err := GenerateToken()
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	b, _ := GenerateToken()
	if a == b {
		t.Fatalf("expected unique tokens")
	}
	if HashToken("p", a) == a || HashToken("p", a) == HashToken("p", b) {
		t.Fatalf("hash must not equal plaintext and must differ per token")
	}
	if got := TokenLast4(a); got != a[len(a)-4:] {
		t.Fatalf("unexpected last4 %q", got)
	}
}

func TestRouteTokenRejectsTamperingAndExpiry(t *testing.T) {
	secret := "unit-test-secret"
	now := time.Unix(1765860000, 0)
	tok, _ := SignRouteToken(secret, RouteTokenClaims{WorkspaceID: 1, PoolID: "p", PoolType: PoolShared, Tier: TierStandard, Exp: now.Add(time.Minute).Unix()})

	if _, err := VerifyRouteToken("other-secret", tok, now); err == nil {
		t.Fatalf("expected signature mismatch with wrong secret")
	}
	if _, err := VerifyRouteToken(secret, "rt_forged.sig", now); err == nil {
		t.Fatalf("expected forged token rejected")
	}
	if _, err := VerifyRouteToken(secret, tok, now.Add(2*time.Minute)); err != ErrExpiredRouteToken {
		t.Fatalf("expected expired error, got %v", err)
	}
}

func TestRouteTokenSignVerifyAndPoolAccess(t *testing.T) {
	secret := "unit-test-secret"
	now := time.Unix(1765860000, 0)

	stdToken, err := SignRouteToken(secret, RouteTokenClaims{
		WorkspaceID: 101,
		PoolID:      "pool-shared-01",
		PoolType:    PoolShared,
		Tier:        TierStandard,
		Exp:         now.Add(120 * time.Second).Unix(),
	})
	if err != nil {
		t.Fatalf("sign std token: %v", err)
	}

	stdClaims, err := VerifyRouteToken(secret, stdToken, now)
	if err != nil {
		t.Fatalf("verify std token: %v", err)
	}

	if err := CheckPoolAccess("pool-shared-01", PoolShared, stdClaims); err != nil {
		t.Fatalf("expected standard allowed on shared pool, got %v", err)
	}
	if err := CheckPoolAccess("pool-ent-01", PoolEnterpriseShared, stdClaims); err == nil {
		t.Fatalf("expected standard forbidden on enterprise_shared pool")
	}
	if err := CheckPoolAccess("pool-ded-99", PoolDedicated, stdClaims); err == nil {
		t.Fatalf("expected standard forbidden on dedicated pool")
	}

	entClaims := RouteTokenClaims{
		WorkspaceID: 202,
		PoolID:      "pool-ded-99",
		PoolType:    PoolDedicated,
		Tier:        TierEnterprise,
		Exp:         now.Add(120 * time.Second).Unix(),
	}
	if err := CheckPoolAccess("pool-ded-99", PoolDedicated, entClaims); err != nil {
		t.Fatalf("expected bound enterprise workspace allowed on dedicated pool, got %v", err)
	}
	if err := CheckPoolAccess("pool-ded-other", PoolDedicated, entClaims); err == nil {
		t.Fatalf("expected enterprise workspace forbidden on other dedicated pool")
	}
}
