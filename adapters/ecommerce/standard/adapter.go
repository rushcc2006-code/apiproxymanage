package standard

import (
	"context"

	"github.com/apiplat/platform/adapters/ecommerce"
)

// Adapter 一般用户标准通道（成本优先上游源、常规超时/重试、较长缓存 TTL）。
type Adapter struct{}

func New() *Adapter { return &Adapter{} }

func (a *Adapter) ChannelName() string { return "standard" }

func (a *Adapter) Invoke(_ context.Context, req ecommerce.Request) (ecommerce.Result, error) {
	return ecommerce.Result{
		Channel:      a.ChannelName(),
		BusinessOK:   true,
		UpstreamCode: 200,
		Payload: map[string]any{
			"apiId":     req.APIID,
			"channel":   a.ChannelName(),
			"mock":      true,
			"productId": req.Params["productId"],
		},
	}, nil
}
