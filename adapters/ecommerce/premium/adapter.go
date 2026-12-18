package premium

import (
	"context"

	"github.com/apiplat/platform/adapters/ecommerce"
)

// Adapter 大客户高质量通道（独立高质量资源池、独立队列、更优重试与自动切备）。
type Adapter struct{}

func New() *Adapter { return &Adapter{} }

func (a *Adapter) ChannelName() string { return "premium" }

func (a *Adapter) Invoke(_ context.Context, req ecommerce.Request) (ecommerce.Result, error) {
	return ecommerce.Result{
		Channel:      a.ChannelName(),
		BusinessOK:   true,
		UpstreamCode: 200,
		Payload: map[string]any{
			"apiId":     req.APIID,
			"channel":   a.ChannelName(),
			"mock":      true,
			"priority":  "high-sla",
			"productId": req.Params["productId"],
		},
	}, nil
}
