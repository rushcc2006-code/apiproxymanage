package authsdk

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

const (
	TierStandard   = "standard"
	TierEnterprise = "enterprise"

	PoolShared           = "shared"
	PoolEnterpriseShared = "enterprise_shared"
	PoolDedicated        = "dedicated"
)

var (
	ErrInvalidRouteToken = errors.New("invalid route token")
	ErrExpiredRouteToken = errors.New("expired route token")
	ErrPoolForbidden     = errors.New("pool access forbidden")
)

// HashToken 按开发文档约定对原始 API Token 做带 pepper 的不可逆 SHA-256 哈希。
func HashToken(pepper, rawToken string) string {
	sum := sha256.Sum256([]byte(pepper + ":" + rawToken))
	return hex.EncodeToString(sum[:])
}

// GenerateToken 生成新的 API Token 明文，仅在创建/轮换时返回给调用方一次。
func GenerateToken() (string, error) {
	var b [20]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return "tok_" + hex.EncodeToString(b[:]), nil
}

// TokenLast4 返回入库保存的末 4 位，展示时由前端补掩码。
func TokenLast4(rawToken string) string {
	if len(rawToken) <= 4 {
		return rawToken
	}
	return rawToken[len(rawToken)-4:]
}

// TokenSuffix 返回用于文档站与控制台展示的掩码后缀，不暴露完整明文。
func TokenSuffix(rawToken string) string {
	if len(rawToken) <= 4 {
		return "****"
	}
	return "****" + rawToken[len(rawToken)-4:]
}

// RouteTokenClaims 由 dispatch-api 签发、edge-gateway 本地验签的短期防越权凭证。
type RouteTokenClaims struct {
	WorkspaceID int64  `json:"workspaceId"`
	PoolID      string `json:"poolId"`
	PoolType    string `json:"poolType"`
	Tier        string `json:"tier"`
	Exp         int64  `json:"exp"`
}

func SignRouteToken(secret string, claims RouteTokenClaims) (string, error) {
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding.EncodeToString(payload)
	sig := computeHMAC(secret, enc)
	return "rt_" + enc + "." + sig, nil
}

func VerifyRouteToken(secret, token string, now time.Time) (RouteTokenClaims, error) {
	var claims RouteTokenClaims
	if !strings.HasPrefix(token, "rt_") {
		return claims, ErrInvalidRouteToken
	}
	parts := strings.Split(strings.TrimPrefix(token, "rt_"), ".")
	if len(parts) != 2 {
		return claims, ErrInvalidRouteToken
	}
	expected := computeHMAC(secret, parts[0])
	if !hmac.Equal([]byte(expected), []byte(parts[1])) {
		return claims, ErrInvalidRouteToken
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return claims, ErrInvalidRouteToken
	}
	if err := json.Unmarshal(raw, &claims); err != nil {
		return claims, ErrInvalidRouteToken
	}
	if now.Unix() > claims.Exp {
		return claims, ErrExpiredRouteToken
	}
	return claims, nil
}

// CheckPoolAccess 强制校验当前节点池归属与工作区等级/专属绑定（防蹭大客户 IP）。
func CheckPoolAccess(nodePoolID, nodePoolType string, claims RouteTokenClaims) error {
	switch nodePoolType {
	case PoolShared:
		return nil
	case PoolEnterpriseShared:
		if claims.Tier != TierEnterprise {
			return ErrPoolForbidden
		}
		return nil
	case PoolDedicated:
		if claims.Tier != TierEnterprise || claims.PoolID != nodePoolID {
			return ErrPoolForbidden
		}
		return nil
	default:
		return ErrPoolForbidden
	}
}

func computeHMAC(secret, data string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(data))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
