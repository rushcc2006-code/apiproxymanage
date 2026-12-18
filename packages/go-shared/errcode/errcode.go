package errcode

const (
	OK                  = 0
	InvalidArgument     = 40001
	Unauthorized        = 40101
	InsufficientBalance = 40201
	ForbiddenPool       = 40301
	NotFound            = 40401
	RateLimited         = 42901
	InternalError       = 50001
	UpstreamError       = 50201
	Maintenance         = 50301
	NodeUnavailable     = 50302
)
