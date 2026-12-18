package mapping

import "github.com/apiplat/platform/packages/go-shared/errcode"

// MapUpstreamError 将上游原始错误映射为平台标准错误码，严禁透传上游密钥、代理地址等敏感信息。
func MapUpstreamError(upstreamStatus int) (int, string) {
	switch {
	case upstreamStatus == 404:
		return errcode.NotFound, "resource not found"
	case upstreamStatus == 429:
		return errcode.RateLimited, "upstream rate limited, please retry later"
	case upstreamStatus >= 500:
		return errcode.UpstreamError, "upstream temporarily unavailable"
	default:
		return errcode.UpstreamError, "upstream request failed"
	}
}
