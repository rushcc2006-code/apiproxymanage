package pricing

const (
	BillingModeOnSuccess = "on_success"
	BillingModeOnRequest = "on_request"
)

// CalculateAmountFen 使用整数分计算折后金额，严禁浮点数金额运算。
func CalculateAmountFen(listPriceFen int64, discountBps int) int64 {
	if listPriceFen <= 0 || discountBps <= 0 {
		return 0
	}
	if discountBps > 10000 {
		discountBps = 10000
	}
	return (listPriceFen * int64(discountBps)) / 10000
}

// ShouldCharge 按已冻结扣费口径判定是否扣费：
// - 平台自身 5xx / 节点切换故障：任何模式下都不扣费
// - on_success（默认）：仅业务成功才扣费
// - on_request（例外接口）：平台已受理即可扣费
func ShouldCharge(billingMode string, platform5xx bool, businessOK bool) bool {
	if platform5xx {
		return false
	}
	if billingMode == BillingModeOnRequest {
		return true
	}
	return businessOK
}
