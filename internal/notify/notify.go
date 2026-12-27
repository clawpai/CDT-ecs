package notify

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"golang.org/x/net/proxy"
)

type TelegramClient struct {
	Token        string
	BaseURL      string
	HTTPClient   *http.Client
	proxySecrets []string
}

type TelegramResponse struct {
	ErrorCode  int `json:"error_code"`
	Parameters struct {
		RetryAfter int `json:"retry_after"`
	} `json:"parameters"`
	OK          bool            `json:"ok"`
	Description string          `json:"description"`
	Result      json.RawMessage `json:"result"`
}

type safeDialer struct{}

func (safeDialer) Dial(network, addr string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return app.SafeDialContext(ctx, network, addr)
}

func (safeDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	return app.SafeDialContext(ctx, network, addr)
}

func sanitizeTransportError(err error, secrets ...string) error {
	if err == nil {
		return nil
	}
	var ue *url.Error
	if errors.As(err, &ue) && ue.Err != nil {
		err = ue.Err
	}
	msg := redactSecrets(app.RedactLogMessage(err.Error()), secrets...)
	return errors.New(msg)
}

func NewTelegramClient(token, proxyType, customURL, proxyHost, proxyPort, proxyUser, proxyPass string) (*TelegramClient, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, fmt.Errorf("Telegram token 不能为空")
	}
	mode := strings.ToLower(strings.TrimSpace(proxyType))
	switch mode {
	case "", "none":
		return &TelegramClient{
			Token:      token,
			BaseURL:    "https://api.telegram.org",
			HTTPClient: app.NewSafeHTTPClient(30*time.Second, false),
		}, nil
	case "url", "custom":
		rawCustom := strings.TrimSpace(customURL)
		if rawCustom == "" {
			return nil, fmt.Errorf("Telegram 反代地址不能为空")
		}
		parsedU, err := app.ValidateOutboundURL(rawCustom, true)
		if err != nil {
			return nil, fmt.Errorf("Telegram 反代地址无效: %w", err)
		}
		if parsedU.User != nil || parsedU.RawQuery != "" || parsedU.Fragment != "" {
			return nil, fmt.Errorf("Telegram 反代地址格式无效")
		}
		base := strings.TrimRight(parsedU.String(), "/")
		return &TelegramClient{
			Token:      token,
			BaseURL:    base,
			HTTPClient: app.NewSafeHTTPClient(30*time.Second, false),
		}, nil
	case "http":
		host := strings.TrimSpace(proxyHost)
		portStr := strings.TrimSpace(proxyPort)
		var proxyU *url.URL
		if host == "" && strings.TrimSpace(customURL) != "" {
			u, err := app.ValidateOutboundURL(customURL, true)
			if err != nil {
				return nil, fmt.Errorf("Telegram HTTP 代理地址无效: %w", err)
			}
			if p := u.Port(); p != "" {
				if n, pErr := strconv.Atoi(p); pErr != nil || n < 1 || n > 65535 {
					return nil, fmt.Errorf("Telegram HTTP 代理端口无效")
				}
			}
			if u.User == nil && (strings.TrimSpace(proxyUser) != "" || proxyPass != "") {
				u.User = url.UserPassword(strings.TrimSpace(proxyUser), proxyPass)
			}
			proxyU = u
		} else {
			if host == "" || portStr == "" {
				return nil, fmt.Errorf("Telegram HTTP 代理主机和端口不能为空")
			}
			if strings.ContainsAny(host, "/?#@ \t\r\n") {
				return nil, fmt.Errorf("Telegram HTTP 代理主机无效")
			}
			portNum, err := strconv.Atoi(portStr)
			if err != nil || portNum < 1 || portNum > 65535 {
				return nil, fmt.Errorf("Telegram HTTP 代理端口无效")
			}
			u, err := app.ValidateOutboundURL("http://"+net.JoinHostPort(host, strconv.Itoa(portNum)), true)
			if err != nil {
				return nil, fmt.Errorf("Telegram HTTP 代理地址无效: %w", err)
			}
			if strings.TrimSpace(proxyUser) != "" || proxyPass != "" {
				u.User = url.UserPassword(strings.TrimSpace(proxyUser), proxyPass)
			}
			proxyU = u
		}
		transport := &http.Transport{
			Proxy:                 http.ProxyURL(proxyU),
			DialContext:           app.SafeDialContext,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 30 * time.Second,
			IdleConnTimeout:       30 * time.Second,
		}
		httpClient := &http.Client{
			Timeout:   30 * time.Second,
			Transport: transport,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
		return &TelegramClient{
			Token:        token,
			BaseURL:      "https://api.telegram.org",
			HTTPClient:   httpClient,
			proxySecrets: []string{proxyPass},
		}, nil
	case "socks5":
		host := strings.TrimSpace(proxyHost)
		portStr := strings.TrimSpace(proxyPort)
		if host == "" || portStr == "" {
			return nil, fmt.Errorf("Telegram SOCKS5 代理主机和端口不能为空")
		}
		if strings.ContainsAny(host, "/?#@ \t\r\n") {
			return nil, fmt.Errorf("Telegram SOCKS5 代理主机无效")
		}
		portNum, err := strconv.Atoi(portStr)
		if err != nil || portNum < 1 || portNum > 65535 {
			return nil, fmt.Errorf("Telegram SOCKS5 代理端口无效")
		}
		if _, err := app.ValidateOutboundURL("http://"+net.JoinHostPort(host, strconv.Itoa(portNum)), true); err != nil {
			return nil, fmt.Errorf("Telegram SOCKS5 代理地址无效: %w", err)
		}
		dialer, err := proxy.SOCKS5("tcp", net.JoinHostPort(host, strconv.Itoa(portNum)), auth(proxyUser, proxyPass), safeDialer{})
		if err != nil {
			return nil, sanitizeTransportError(err, proxyPass)
		}
		transport := &http.Transport{
			DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
				if cd, ok := dialer.(proxy.ContextDialer); ok {
					return cd.DialContext(ctx, network, address)
				}
				return dialer.Dial(network, address)
			},
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 30 * time.Second,
			IdleConnTimeout:       30 * time.Second,
		}
		httpClient := &http.Client{
			Timeout:   30 * time.Second,
			Transport: transport,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
		return &TelegramClient{
			Token:        token,
			BaseURL:      "https://api.telegram.org",
			HTTPClient:   httpClient,
			proxySecrets: []string{proxyPass},
		}, nil
	default:
		return nil, fmt.Errorf("不支持的 Telegram 代理类型: %s", proxyType)
	}
}

func auth(user, password string) *proxy.Auth {
	if user == "" && password == "" {
		return nil
	}
	return &proxy.Auth{User: user, Password: password}
}

func (c *TelegramClient) Call(ctx context.Context, method string, values url.Values) (TelegramResponse, error) {
	if c == nil || strings.TrimSpace(c.Token) == "" {
		return TelegramResponse{}, fmt.Errorf("Telegram token 不能为空")
	}
	if method != "getUpdates" && c.HTTPClient != nil && c.HTTPClient.Timeout > 30*time.Second {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
	}
	secrets := append([]string{c.Token}, c.proxySecrets...)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.BaseURL, "/")+"/bot"+c.Token+"/"+method, strings.NewReader(values.Encode()))
	if err != nil {
		return TelegramResponse{}, sanitizeTransportError(err, secrets...)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	httpClient := c.HTTPClient
	if httpClient == nil {
		httpClient = app.NewSafeHTTPClient(30*time.Second, false)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return TelegramResponse{}, sanitizeTransportError(err, secrets...)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return TelegramResponse{}, sanitizeTransportError(err, secrets...)
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return TelegramResponse{}, fmt.Errorf("Telegram 返回重定向 HTTP %d，已拒绝跟随", resp.StatusCode)
	}
	var result TelegramResponse
	if method == "getUpdates" {
		if e := json.Unmarshal(raw, &result); e != nil || resp.StatusCode >= 400 || !result.OK {
			code := result.ErrorCode
			if code == 0 || resp.StatusCode >= 400 {
				code = resp.StatusCode
			}
			after, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
			return TelegramResponse{}, pollResponseError(code, max(after, result.Parameters.RetryAfter), e)
		}
		return result, nil
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return TelegramResponse{}, fmt.Errorf("Telegram 返回异常 HTTP %d: %w", resp.StatusCode, err)
	}
	if resp.StatusCode >= 400 || !result.OK {
		if resp.StatusCode == http.StatusNotFound && strings.EqualFold(strings.TrimSpace(result.Description), "Not Found") {
			return result, fmt.Errorf("Telegram Bot Token 无效或机器人不存在（API 返回 404 Not Found）")
		}
		return result, fmt.Errorf("Telegram: %s", redactSecrets(app.RedactLogMessage(result.Description), secrets...))
	}
	return result, nil
}

func truncateTelegramText(message string) string {
	const maxRunes = 3950
	runes := []rune(message)
	if len(runes) <= maxRunes {
		return message
	}
	return string(runes[:maxRunes]) + "\n…（内容过长已截断）"
}

func (c *TelegramClient) SendMessage(ctx context.Context, chatID, message string, keyboard any) error {
	values := url.Values{"chat_id": {chatID}, "text": {truncateTelegramText(message)}}
	if keyboard != nil {
		raw, err := json.Marshal(keyboard)
		if err != nil {
			return err
		}
		values.Set("reply_markup", string(raw))
	}
	_, err := c.Call(ctx, "sendMessage", values)
	return err
}

func (c *TelegramClient) EditMessage(ctx context.Context, chatID, messageID, message string, keyboard any) error {
	values := url.Values{"chat_id": {chatID}, "message_id": {messageID}, "text": {truncateTelegramText(message)}}
	if keyboard != nil {
		raw, err := json.Marshal(keyboard)
		if err != nil {
			return err
		}
		values.Set("reply_markup", string(raw))
	}
	_, err := c.Call(ctx, "editMessageText", values)
	return err
}

func (c *TelegramClient) AnswerCallback(ctx context.Context, id, message string) error {
	values := url.Values{"callback_query_id": {id}}
	if message != "" {
		values.Set("text", message)
	}
	_, err := c.Call(ctx, "answerCallbackQuery", values)
	return err
}

func (c *TelegramClient) GetUpdates(ctx context.Context, offset int64) ([]map[string]any, error) {
	values := url.Values{"offset": {strconv.FormatInt(offset, 10)}, "limit": {"20"}, "timeout": {"15"}, "allowed_updates": {`["message","callback_query"]`}}
	response, err := c.Call(ctx, "getUpdates", values)
	if err != nil {
		return nil, err
	}
	var updates []map[string]any
	if len(response.Result) == 0 || string(response.Result) == "null" {
		return nil, fmt.Errorf("Telegram 轮询响应缺少更新列表")
	}
	if err := json.Unmarshal(response.Result, &updates); err != nil {
		return nil, fmt.Errorf("Telegram 轮询响应列表无效")
	}
	for _, update := range updates {
		id, ok := update["update_id"].(float64)
		if !ok || id <= 0 || id >= 1<<53 || float64(int64(id)) != id {
			return nil, fmt.Errorf("Telegram 轮询消息编号无效")
		}
	}
	return updates, nil
}

func Webhook(ctx context.Context, endpoint, method, contentType string, headers map[string]string, body any) error {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return fmt.Errorf("webhook URL 不能为空")
	}
	if _, err := app.ValidateOutboundURL(endpoint, true); err != nil {
		return err
	}
	var data []byte
	var err error
	if strings.EqualFold(contentType, "form") {
		values := url.Values{}
		if fields, ok := body.(map[string]string); ok {
			for k, v := range fields {
				values.Set(k, v)
			}
		}
		data = []byte(values.Encode())
	} else {
		data, err = json.Marshal(body)
		if err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, methodOrDefault(method), endpoint, bytes.NewReader(data))
	if err != nil {
		return sanitizeTransportError(err)
	}
	if contentType == "" || strings.EqualFold(contentType, "json") {
		req.Header.Set("Content-Type", "application/json")
	} else {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := app.NewSafeHTTPClient(10*time.Second, false).Do(req)
	if err != nil {
		return sanitizeTransportError(err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return fmt.Errorf("webhook 返回重定向 HTTP %d，已拒绝跟随", resp.StatusCode)
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("webhook 返回 HTTP %d", resp.StatusCode)
	}
	return nil
}

func Telegram(ctx context.Context, token, chatID, message string) error {
	if chatID == "" {
		return fmt.Errorf("Telegram token/chat_id 不能为空")
	}
	client, err := NewTelegramClient(token, "", "", "", "", "", "")
	if err != nil {
		return err
	}
	return client.SendMessage(ctx, chatID, message, nil)
}

type unencryptedPlainAuth struct {
	username, password, host string
}

func (a *unencryptedPlainAuth) Start(server *smtp.ServerInfo) (string, []byte, error) {
	if server.Name != a.host {
		return "", nil, errors.New("wrong host name")
	}
	return "PLAIN", []byte("\x00" + a.username + "\x00" + a.password), nil
}

func (a *unencryptedPlainAuth) Next(_ []byte, more bool) ([]byte, error) {
	if more {
		return nil, errors.New("unexpected server challenge")
	}
	return nil, nil
}

type smtpLoginAuth struct {
	username, password, host string
	allowUnencrypted         bool
	step                     int
}

func (a *smtpLoginAuth) Start(server *smtp.ServerInfo) (string, []byte, error) {
	if server.Name != a.host {
		return "", nil, errors.New("wrong host name")
	}
	if !server.TLS && !a.allowUnencrypted {
		return "", nil, errors.New("unencrypted connection")
	}
	a.step = 0
	return "LOGIN", nil, nil
}

func (a *smtpLoginAuth) Next(fromServer []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	prompt := strings.ToLower(strings.TrimSpace(string(fromServer)))
	switch {
	case strings.Contains(prompt, "user"):
		a.step = 1
		return []byte(a.username), nil
	case strings.Contains(prompt, "pass"):
		a.step = 2
		return []byte(a.password), nil
	case a.step == 0:
		a.step = 1
		return []byte(a.username), nil
	case a.step == 1:
		a.step = 2
		return []byte(a.password), nil
	default:
		return nil, errors.New("unexpected server challenge")
	}
}

func sanitizeMailHeader(v string) string {
	return strings.NewReplacer("\r", "", "\n", "").Replace(strings.TrimSpace(v))
}

func normalizeSMTPSecure(secure string, port int) string {
	mode := strings.ToLower(strings.TrimSpace(secure))
	if mode == "" {
		if port == 465 {
			return "ssl"
		}
		return "starttls"
	}
	return mode
}

// Email sends a UTF-8 email while strictly honoring ctx timeouts/cancellation
// to prevent hung SMTP connections from leaking worker goroutines.
func Email(ctx context.Context, host string, port int, username, password, from, to, subject, body, secure string) error {
	host = strings.TrimSpace(host)
	to = sanitizeMailHeader(to)
	if host == "" || to == "" {
		return fmt.Errorf("SMTP host/收件人不能为空")
	}
	if port < 0 || port > 65535 {
		return fmt.Errorf("SMTP 端口无效")
	}
	if port == 0 {
		port = 465
	}
	if from == "" {
		from = username
	}
	from = sanitizeMailHeader(from)
	encodedSubject := mime.QEncoding.Encode("utf-8", sanitizeMailHeader(subject))
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	msg := []byte(
		"From: " + from + "\r\n" +
			"To: " + to + "\r\n" +
			"Subject: " + encodedSubject + "\r\n" +
			"MIME-Version: 1.0\r\n" +
			"Content-Type: text/plain; charset=UTF-8\r\n\r\n" +
			body + "\r\n",
	)

	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
	}

	rawConn, err := app.SafeDialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = rawConn.SetDeadline(deadline)
	} else {
		_ = rawConn.SetDeadline(time.Now().Add(20 * time.Second))
	}

	tlsConfig := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	secureMode := normalizeSMTPSecure(secure, port)
	var conn net.Conn = rawConn
	if secureMode == "ssl" {
		tlsConn := tls.Client(rawConn, tlsConfig)
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			_ = rawConn.Close()
			return err
		}
		conn = tlsConn
	}

	client, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return err
	}
	defer client.Close()

	if secureMode != "ssl" && secureMode != "none" {
		ok, _ := client.Extension("STARTTLS")
		if !ok {
			_ = client.Close()
			return fmt.Errorf("SMTP 服务器不支持 STARTTLS 加密，已拒绝明文发送凭据")
		}
		if err := client.StartTLS(tlsConfig); err != nil {
			_ = client.Close()
			return err
		}
	}
	if username != "" || password != "" {
		if ok, authParam := client.Extension("AUTH"); ok {
			hasPlain, hasLogin := false, false
			for _, mech := range strings.Fields(strings.ToUpper(authParam)) {
				switch mech {
				case "PLAIN":
					hasPlain = true
				case "LOGIN":
					hasLogin = true
				}
			}
			var authMech smtp.Auth
			if !hasPlain && hasLogin {
				authMech = &smtpLoginAuth{
					username:         username,
					password:         password,
					host:             host,
					allowUnencrypted: secureMode == "none",
				}
			} else if secureMode == "none" {
				// Operator explicitly chose unencrypted SMTP ("none"): Go's smtp.PlainAuth
				// refuses non-TLS connections, so use an explicit opt-in PLAIN authenticator.
				authMech = &unencryptedPlainAuth{username: username, password: password, host: host}
			} else {
				authMech = smtp.PlainAuth("", username, password, host)
			}
			if err := client.Auth(authMech); err != nil {
				return fmt.Errorf("SMTP 认证失败: %s", redactSecrets(app.RedactLogMessage(err.Error()), password))
			}
		}
	}
	if err := client.Mail(from); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return client.Quit()
}

func methodOrDefault(method string) string {
	if method == "" {
		return http.MethodPost
	}
	return strings.ToUpper(method)
}

// NormalizeBarkEndpoint extracts a clean server base URL and device key,
// handling cases where a user pastes "https://api.day.app/<key>" or ".../push".
func NormalizeBarkEndpoint(rawURL, rawKey string) (string, string) {
	server := strings.TrimSpace(rawURL)
	key := strings.TrimSpace(rawKey)
	if server == "" {
		server = "https://api.day.app"
	}
	if !strings.HasPrefix(strings.ToLower(server), "http://") && !strings.HasPrefix(strings.ToLower(server), "https://") {
		server = "https://" + server
	}
	server = strings.TrimRight(server, "/")
	if strings.HasSuffix(strings.ToLower(server), "/push") {
		server = strings.TrimRight(server[:len(server)-5], "/")
	}
	if key == "" {
		if parsed, err := url.Parse(server); err == nil {
			path := strings.Trim(parsed.Path, "/")
			if path != "" && !strings.Contains(path, "/") && !strings.EqualFold(path, "push") {
				key = path
				parsed.Path = ""
				server = strings.TrimRight(parsed.String(), "/")
			}
		}
	}
	return server, key
}

func redactSecrets(msg string, secrets ...string) string {
	for _, s := range secrets {
		s = strings.TrimSpace(s)
		if len(s) >= 3 {
			msg = strings.ReplaceAll(msg, s, "***")
		}
	}
	return msg
}

func Bark(ctx context.Context, serverURL, deviceKey, group, sound, basicUser, basicPass, title, body string) error {
	baseURL, key := NormalizeBarkEndpoint(serverURL, deviceKey)
	if parsedURL, uErr := url.Parse(baseURL); uErr == nil && parsedURL.User != nil {
		if strings.TrimSpace(basicUser) == "" {
			basicUser = parsedURL.User.Username()
		}
		if basicPass == "" {
			if pw, ok := parsedURL.User.Password(); ok {
				basicPass = pw
			}
		}
		parsedURL.User = nil
		baseURL = strings.TrimRight(parsedURL.String(), "/")
	}
	if key == "" {
		return fmt.Errorf("Bark Device Key 不能为空")
	}
	if _, err := app.ValidateOutboundURL(baseURL, true); err != nil {
		return err
	}
	if strings.TrimSpace(group) == "" {
		group = "ECS控制台"
	}
	payload := map[string]any{
		"device_key": key,
		"title":      title,
		"body":       body,
		"group":      strings.TrimSpace(group),
	}
	if strings.TrimSpace(sound) != "" {
		payload["sound"] = strings.TrimSpace(sound)
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/push", bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("构建 Bark 请求失败: %s", sanitizeTransportError(err, key, basicPass))
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	if strings.TrimSpace(basicUser) != "" || basicPass != "" {
		req.SetBasicAuth(strings.TrimSpace(basicUser), basicPass)
	}
	resp, err := app.NewSafeHTTPClient(12*time.Second, false).Do(req)
	if err != nil {
		return fmt.Errorf("请求 Bark 服务失败: %s", sanitizeTransportError(err, key, basicPass))
	}
	defer resp.Body.Close()
	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return fmt.Errorf("Bark 服务返回重定向 HTTP %d，已拒绝跟随", resp.StatusCode)
	}
	var parsed struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	hasJSON := json.Unmarshal(respBytes, &parsed) == nil
	if resp.StatusCode >= 400 {
		detail := strings.TrimSpace(parsed.Message)
		if detail == "" {
			detail = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return fmt.Errorf("Bark 返回错误: %s", redactSecrets(app.RedactLogMessage(detail), key, basicPass))
	}
	if hasJSON && parsed.Code != 0 && parsed.Code != 200 {
		detail := strings.TrimSpace(parsed.Message)
		if detail == "" {
			detail = fmt.Sprintf("code=%d", parsed.Code)
		}
		return fmt.Errorf("Bark 推送被拒绝: %s", redactSecrets(app.RedactLogMessage(detail), key, basicPass))
	}
	return nil
}
