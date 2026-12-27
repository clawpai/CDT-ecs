package notify

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// PollError intentionally excludes request URLs, bot identifiers and proxy
// response bodies. Bot API errors may contain the full credential-bearing path.
type PollError struct {
	Code       int
	RetryAfter time.Duration
	Transient  bool
	Reason     string
}

func (e *PollError) Error() string { return e.Reason }

func pollResponseError(code, retryAfter int, decodeErr error) error {
	e := &PollError{Code: code, Transient: true, Reason: fmt.Sprintf("Telegram 服务暂不可用（HTTP %d）", code)}
	switch code {
	case 401, 403, 404:
		e.Transient = false
		e.Reason = fmt.Sprintf("Telegram 认证或访问被拒（%d），请检查 Bot Token 和反代路径", code)
	case 409:
		e.Transient = false
		e.Reason = "Telegram 更新冲突（409），请检查是否有其他轮询进程或已设置 Webhook"
	case 429:
		e.Reason = "Telegram 限流（429），等待服务端允许重试"
		if retryAfter > 0 && int64(retryAfter) <= int64((1<<63-1)/time.Second) {
			e.RetryAfter = time.Duration(retryAfter) * time.Second
		}
	default:
		if code >= 400 && code < 500 && code != 408 {
			e.Transient = false
			e.Reason = fmt.Sprintf("Telegram 拒绝轮询请求（%d），请检查机器人与代理设置", code)
		}
		if code >= 200 && code < 300 {
			e.Transient = decodeErr != nil
			e.Reason = "Telegram 轮询响应异常，请检查反代是否返回完整 JSON"
		}
	}
	return e
}

// Long polling needs additional time for DNS, proxy connection, TLS and
// response transfer. Keep the ordinary send/edit timeouts unchanged.
func NewTelegramPollClient(token, mode, base, host, port, user, password string) (*TelegramClient, error) {
	c, err := NewTelegramClient(token, mode, base, host, port, user, password)
	if err != nil {
		return nil, err
	}
	c.HTTPClient.Timeout = 55 * time.Second
	if tr, ok := c.HTTPClient.Transport.(*http.Transport); ok {
		tr.TLSHandshakeTimeout = 15 * time.Second
		tr.ResponseHeaderTimeout = 30 * time.Second
		tr.IdleConnTimeout = 60 * time.Second
	}
	return c, nil
}

func PollFailure(err error) PollError {
	var known *PollError
	if errors.As(err, &known) {
		return *known
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "tls handshake timeout"):
		return PollError{Transient: true, Reason: "Telegram TLS 握手超时，请检查网络或代理"}
	case strings.Contains(msg, "eof") || strings.Contains(msg, "connection reset") || strings.Contains(msg, "broken pipe"):
		return PollError{Transient: true, Reason: "Telegram 连接提前断开（EOF 或连接重置）"}
	case strings.Contains(msg, "timeout") || strings.Contains(msg, "deadline exceeded"):
		return PollError{Transient: true, Reason: "Telegram 轮询超时，请检查网络和代理等待时间"}
	case strings.Contains(msg, "x509") || strings.Contains(msg, "certificate"):
		return PollError{Reason: "Telegram TLS 证书验证失败，请检查代理证书与系统时间"}
	case strings.Contains(msg, "proxy authentication") || strings.Contains(msg, "407"):
		return PollError{Reason: "Telegram 代理认证失败，请检查代理凭据"}
	}
	return PollError{Transient: true, Reason: "Telegram 轮询连接异常，请检查网络或代理"}
}
