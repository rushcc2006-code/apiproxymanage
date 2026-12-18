package envelope

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"time"
)

var shanghaiLoc = time.FixedZone("Asia/Shanghai", 8*3600)

// Response 对齐 PRD 与 OpenAPI 3.1 统一响应信封。
type Response struct {
	Code       int    `json:"code"`
	Message    string `json:"message"`
	Data       any    `json:"data"`
	RequestID  string `json:"requestId"`
	RecordTime string `json:"recordTime"`
}

func NewRequestID() string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return "req_" + hex.EncodeToString(b[:])
}

func NowRecordTime() string {
	return time.Now().In(shanghaiLoc).Format(time.RFC3339)
}

func WriteJSON(w http.ResponseWriter, httpStatus int, code int, message string, requestID string, data any) {
	if requestID == "" {
		requestID = NewRequestID()
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Request-Id", requestID)
	w.WriteHeader(httpStatus)
	_ = json.NewEncoder(w).Encode(Response{
		Code:       code,
		Message:    message,
		Data:       data,
		RequestID:  requestID,
		RecordTime: NowRecordTime(),
	})
}
