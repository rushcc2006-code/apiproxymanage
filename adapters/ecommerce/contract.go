package ecommerce

import "context"

// Request 描述进入电商上游 Adapter 的统一请求上下文。
type Request struct {
	RequestID string
	APIID     string
	Tier      string
	Params    map[string]string
}

// Result 描述上游通道标准化后的返回结果。
type Result struct {
	Channel      string
	BusinessOK   bool
	UpstreamCode int
	Payload      any
}

// Adapter 统一屏蔽 Standard（成本优先）与 Premium（高 SLA / 独立资源池）通道差异。
type Adapter interface {
	ChannelName() string
	Invoke(ctx context.Context, req Request) (Result, error)
}
