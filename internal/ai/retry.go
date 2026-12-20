package ai

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// apiStatusError 仅保存状态码与等待时间，不保存响应正文或认证信息。
type apiStatusError struct {
	status int
	after  time.Duration
}

func (e *apiStatusError) Error() string { return fmt.Sprintf("AI API 返回 HTTP %d", e.status) }
func (e *apiStatusError) Retryable() bool {
	switch e.status {
	case 408, 429, 500, 502, 503, 504:
		return true
	}
	return false
}
func (e *apiStatusError) RetryDelay(attempt int) time.Duration {
	if e.after > 0 {
		return e.after
	}
	return time.Second * time.Duration(1<<min(max(attempt, 1), 4))
}

func parseRetryAfter(raw string) time.Duration {
	raw = strings.TrimSpace(raw)
	if seconds, err := strconv.ParseInt(raw, 10, 64); err == nil {
		if seconds <= 0 {
			return 0
		}
		return time.Duration(min(seconds, 30)) * time.Second
	}
	if when, err := http.ParseTime(raw); err == nil {
		delay := time.Until(when)
		if delay > 0 {
			return min(delay, 30*time.Second)
		}
	}
	return 0
}
