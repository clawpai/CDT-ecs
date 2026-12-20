package notify

import (
	"bufio"
	"context"
	"encoding/base64"
	"net"
	"net/http"
	"net/http/httptest"
	"net/smtp"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/clawpai/CDT-ecs/internal/app"
)

func TestTelegramClientPollingAndKeyboard(t *testing.T) {
	app.SetAllowLoopbackForTest(true)
	t.Cleanup(func() { app.SetAllowLoopbackForTest(false) })

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/bottoken/getUpdates" && r.URL.Path != "/bottoken/sendMessage" {
			t.Fatalf("unexpected Telegram path: %s", r.URL.Path)
		}
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "getUpdates") {
			_, _ = w.Write([]byte(`{"ok":true,"result":[{"update_id":7,"message":{"chat":{"id":42},"from":{"id":42},"text":"/start"}}]}`))
			return
		}
		if r.Form.Get("chat_id") != "42" || r.Form.Get("text") != "hello" {
			t.Fatalf("unexpected send form: %v", r.Form)
		}
		if !strings.Contains(r.Form.Get("reply_markup"), "m:home") {
			t.Fatalf("keyboard was not encoded: %s", r.Form.Get("reply_markup"))
		}
		_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":1}}`))
	}))
	defer server.Close()

	client, err := NewTelegramClient("token", "custom", server.URL, "", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	updates, err := client.GetUpdates(context.Background(), 1)
	if err != nil || len(updates) != 1 {
		t.Fatalf("GetUpdates: updates=%v err=%v", updates, err)
	}
	if err := client.SendMessage(context.Background(), "42", "hello", map[string]any{"inline_keyboard": [][]map[string]string{{{"text": "Home", "callback_data": "m:home"}}}}); err != nil {
		t.Fatal(err)
	}
}

func TestTelegramClientRejectsInvalidCustomURL(t *testing.T) {
	if _, err := NewTelegramClient("token", "custom", "not a URL", "", "", "", ""); err == nil {
		t.Fatal("expected invalid custom URL to fail closed")
	}
	direct := &TelegramClient{Token: "secret-bot-token-999", BaseURL: "://invalid-url"}
	_, err := direct.Call(context.Background(), "sendMessage", url.Values{"chat_id": {"1"}})
	if err == nil {
		t.Fatal("expected invalid URL error at request time")
	}
	if strings.Contains(err.Error(), "secret-bot-token-999") {
		t.Fatalf("token leaked in request build error: %v", err)
	}
}

func TestTelegramClientExplainsInvalidToken(t *testing.T) {
	app.SetAllowLoopbackForTest(true)
	t.Cleanup(func() { app.SetAllowLoopbackForTest(false) })

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"ok":false,"description":"Not Found"}`))
	}))
	defer server.Close()

	client, err := NewTelegramClient("  token  ", "custom", server.URL, "", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if client.Token != "token" {
		t.Fatalf("token was not trimmed: %q", client.Token)
	}
	_, err = client.Call(context.Background(), "getMe", nil)
	if err == nil || !strings.Contains(err.Error(), "Bot Token 无效") {
		t.Fatalf("unexpected invalid-token error: %v", err)
	}
}

func TestSSRFProtectionBlocksMetadataAndLoopback(t *testing.T) {
	app.SetAllowLoopbackForTest(false)

	ssrfTargets := []string{
		"http://100.100.100.200/latest/meta-data/",
		"http://169.254.169.254/latest/meta-data/",
		"http://127.0.0.1:8080/hook",
		"http://localhost:8080/hook",
		"http://10.0.0.1/hook",
		"http://172.16.0.1/hook",
		"http://192.168.1.1/hook",
	}

	for _, target := range ssrfTargets {
		if err := Webhook(context.Background(), target, http.MethodPost, "json", nil, map[string]string{"msg": "hi"}); err == nil {
			t.Fatalf("Webhook failed to block SSRF target %s", target)
		}
		evCfg := EventConfig{WebhookEnabled: true, WebhookURL: target, WebhookMethod: "POST", WebhookType: "JSON"}
		if err := WebhookEvent(context.Background(), evCfg, Event{Title: "t", Text: "x"}); err == nil {
			t.Fatalf("WebhookEvent failed to block SSRF target %s", target)
		}
		if err := Bark(context.Background(), target, "devkey123", "", "", "", "", "t", "b"); err == nil {
			t.Fatalf("Bark failed to block SSRF target %s", target)
		}
		if _, err := NewTelegramClient("123456:AAH_valid_token_abc", "url", target, "", "", "", ""); err == nil {
			t.Fatalf("NewTelegramClient(url) failed to block SSRF target %s", target)
		}
	}

	for _, host := range []string{"100.100.100.200", "169.254.169.254", "127.0.0.1", "10.0.0.1"} {
		if _, err := NewTelegramClient("123456:AAH_valid_token_abc", "http", "", host, "8080", "", ""); err == nil {
			t.Fatalf("NewTelegramClient(http) failed to block SSRF proxy host %s", host)
		}
		if _, err := NewTelegramClient("123456:AAH_valid_token_abc", "socks5", "", host, "1080", "", ""); err == nil {
			t.Fatalf("NewTelegramClient(socks5) failed to block SSRF proxy host %s", host)
		}
		if err := Email(context.Background(), host, 25, "u@example.com", "pw", "u@example.com", "to@example.com", "s", "b", "none"); err == nil {
			t.Fatalf("Email failed to block SSRF SMTP host %s", host)
		}
	}

	// DNS A-record validation must also block 100.64.0.0/10 (100.100.100.200) and metadata/private IPs.
	cf := NewCloudflareClient("cf-tok", "zone-1", "example.com")
	for _, badIP := range []string{"100.100.100.200", "100.64.0.1", "169.254.169.254", "127.0.0.1", "10.0.0.1"} {
		if err := cf.Update(context.Background(), "node.example.com", badIP, false); err == nil {
			t.Fatalf("CloudflareClient.Update accepted non-public IP %s", badIP)
		}
		if err := SyncA(context.Background(), "alidns", "ak", "sk", "", "example.com", "node.example.com", []string{badIP}, false); err == nil {
			t.Fatalf("SyncA accepted non-public IP %s", badIP)
		}
	}

	// Redirect SSRF protection: 302 -> 100.100.100.200 must never be followed and must return error.
	app.SetAllowLoopbackForTest(true)
	t.Cleanup(func() { app.SetAllowLoopbackForTest(false) })

	var followed atomic.Bool
	metaTarget := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		followed.Store(true)
		w.WriteHeader(http.StatusOK)
	}))
	defer metaTarget.Close()

	redirectSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://100.100.100.200/latest/meta-data/", http.StatusFound)
	}))
	defer redirectSrv.Close()

	redirectLocal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, metaTarget.URL, http.StatusFound)
	}))
	defer redirectLocal.Close()

	for _, u := range []string{redirectSrv.URL, redirectLocal.URL} {
		if err := Webhook(context.Background(), u, http.MethodPost, "json", nil, map[string]string{"a": "b"}); err == nil {
			t.Fatalf("Webhook accepted 302 redirect from %s", u)
		}
		if err := WebhookEvent(context.Background(), EventConfig{WebhookEnabled: true, WebhookURL: u}, Event{Title: "t"}); err == nil {
			t.Fatalf("WebhookEvent accepted 302 redirect from %s", u)
		}
		if err := Bark(context.Background(), u, "devkey123", "", "", "", "", "t", "b"); err == nil {
			t.Fatalf("Bark accepted 302 redirect from %s", u)
		}
	}
	if followed.Load() {
		t.Fatal("notification client followed 302 redirect")
	}
}

func TestTelegramProxyAlignmentAndFailClosed(t *testing.T) {
	app.SetAllowLoopbackForTest(false)

	// Both http:// and https:// public custom URLs are permitted for "url" and "custom".
	for _, pType := range []string{"url", "custom"} {
		for _, customU := range []string{"https://tg.example.com", "http://tg.example.com"} {
			c, err := NewTelegramClient("123456:AAH_token_example", pType, customU, "", "", "", "")
			if err != nil || c.BaseURL != customU {
				t.Fatalf("expected %s with %s to succeed, got base=%v err=%v", pType, customU, c, err)
			}
		}
		if _, err := NewTelegramClient("123456:AAH_token_example", pType, "", "", "", "", ""); err == nil {
			t.Fatalf("expected empty customURL for proxyType=%q to fail closed", pType)
		}
	}

	// "http" proxy mode: fail closed when host/port missing or invalid; succeed on valid host/port.
	if _, err := NewTelegramClient("123456:AAH_token_example", "http", "", "", "", "", ""); err == nil {
		t.Fatal("expected empty http proxy host/port to fail closed")
	}
	if _, err := NewTelegramClient("123456:AAH_token_example", "http", "", "proxy.example.com", "badport", "", ""); err == nil {
		t.Fatal("expected invalid http proxy port to fail closed")
	}
	if _, err := NewTelegramClient("123456:AAH_token_example", "http", "", "proxy.example.com", "8080", "u", "p"); err != nil {
		t.Fatalf("expected valid http proxy config to succeed: %v", err)
	}

	// "socks5" proxy mode: fail closed when host/port missing or invalid.
	if _, err := NewTelegramClient("123456:AAH_token_example", "socks5", "", "", "1080", "", ""); err == nil {
		t.Fatal("expected empty socks5 host to fail closed")
	}
	if _, err := NewTelegramClient("123456:AAH_token_example", "socks5", "", "proxy.example.com", "", "", ""); err == nil {
		t.Fatal("expected empty socks5 port to fail closed")
	}

	// Unknown proxyType must never silently fall open to direct connection.
	for _, unknown := range []string{"socks4", "auto", "pac", "invalid"} {
		_, err := NewTelegramClient("123456:AAH_token_example", unknown, "", "", "", "", "")
		if err == nil || !strings.Contains(err.Error(), "不支持的 Telegram 代理类型") {
			t.Fatalf("expected unknown proxyType=%q to fail closed, got %v", unknown, err)
		}
	}
}

func TestTransportErrorsRedactSecretsAndTokens(t *testing.T) {
	app.SetAllowLoopbackForTest(true)
	t.Cleanup(func() { app.SetAllowLoopbackForTest(false) })

	// Create and immediately close an httptest server to force a dial *url.Error.
	closedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	closedURL := closedSrv.URL
	closedSrv.Close()

	tgSecret := "123456789:AAH_super_secret_bot_token_for_test"
	tgClient, err := NewTelegramClient(tgSecret, "url", closedURL, "", "", "", "")
	if err != nil {
		t.Fatalf("NewTelegramClient: %v", err)
	}
	_, err = tgClient.Call(context.Background(), "getUpdates", nil)
	if err == nil {
		t.Fatal("expected dial error on closed server")
	}
	if strings.Contains(err.Error(), tgSecret) || strings.Contains(err.Error(), "AAH_super_secret") || strings.Contains(err.Error(), "/bot") {
		t.Fatalf("Telegram *url.Error leaked bot token: %s", err.Error())
	}

	hookSecret := "feishu-hook-secret-token-987654"
	whURL := closedURL + "/open-apis/bot/v2/hook/" + hookSecret
	err = Webhook(context.Background(), whURL, http.MethodPost, "json", nil, map[string]string{"text": "hi"})
	if err == nil || strings.Contains(err.Error(), hookSecret) {
		t.Fatalf("Webhook error leaked URL path secret: %v", err)
	}

	scSecret := "SCT999888777secretkey"
	evErr := WebhookEvent(context.Background(), EventConfig{
		WebhookEnabled: true,
		WebhookPreset:  "serverchan",
		WebhookURL:     closedURL + "/" + scSecret + ".send",
	}, Event{Title: "Alert", Text: "Test"})
	if evErr == nil || strings.Contains(evErr.Error(), scSecret) {
		t.Fatalf("WebhookEvent error leaked ServerChan key: %v", evErr)
	}
}

func TestSMTPStartTLSDowngradeRejection(t *testing.T) {
	app.SetAllowLoopbackForTest(true)
	t.Cleanup(func() { app.SetAllowLoopbackForTest(false) })

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	var mu sync.Mutex
	var receivedLines []string
	go func() {
		for {
			conn, acceptErr := ln.Accept()
			if acceptErr != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_, _ = c.Write([]byte("220 smtp.example.test ESMTP ready\r\n"))
				scanner := bufio.NewScanner(c)
				for scanner.Scan() {
					line := scanner.Text()
					mu.Lock()
					receivedLines = append(receivedLines, line)
					mu.Unlock()
					upper := strings.ToUpper(line)
					switch {
					case strings.HasPrefix(upper, "EHLO") || strings.HasPrefix(upper, "HELO"):
						// Intentionally omit 250-STARTTLS to simulate a MITM STARTTLS strip attack!
						_, _ = c.Write([]byte("250-smtp.example.test\r\n250 AUTH PLAIN LOGIN\r\n"))
					case strings.HasPrefix(upper, "QUIT"):
						_, _ = c.Write([]byte("221 Bye\r\n"))
						return
					default:
						_, _ = c.Write([]byte("250 OK\r\n"))
					}
				}
			}(conn)
		}
	}()

	port := ln.Addr().(*net.TCPAddr).Port
	for _, secureMode := range []string{"starttls", "tls", ""} {
		err = Email(context.Background(), "127.0.0.1", port, "sender@example.com", "smtp-super-secret-pw", "sender@example.com", "rcpt@example.com", "Test", "Body", secureMode)
		if err == nil || !strings.Contains(err.Error(), "不支持 STARTTLS") {
			t.Fatalf("secure=%q expected STARTTLS downgrade error, got %v", secureMode, err)
		}
	}

	mu.Lock()
	joined := strings.Join(receivedLines, "\n")
	mu.Unlock()
	if strings.Contains(strings.ToUpper(joined), "AUTH") || strings.Contains(joined, "smtp-super-secret-pw") {
		t.Fatalf("SMTP client sent credentials over plaintext after STARTTLS strip: %s", joined)
	}
}

func TestSMTPAuthLoginFallbackWhenPlainNotAdvertised(t *testing.T) {
	app.SetAllowLoopbackForTest(true)
	t.Cleanup(func() { app.SetAllowLoopbackForTest(false) })

	// Direct unit tests for smtpLoginAuth guards.
	a := &smtpLoginAuth{username: "u@example.com", password: "pw", host: "smtp.example.com", allowUnencrypted: false}
	if _, _, err := a.Start(&smtp.ServerInfo{Name: "other.example.com", TLS: true}); err == nil {
		t.Fatal("expected smtpLoginAuth to reject wrong host")
	}
	if _, _, err := a.Start(&smtp.ServerInfo{Name: "smtp.example.com", TLS: false}); err == nil {
		t.Fatal("expected smtpLoginAuth to reject unencrypted connection when allowUnencrypted=false")
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	var mu sync.Mutex
	var gotAuthCmd, gotUser, gotPass string
	var gotData bool

	go func() {
		conn, acceptErr := ln.Accept()
		if acceptErr != nil {
			return
		}
		defer conn.Close()
		_, _ = conn.Write([]byte("220 smtp.login.test ESMTP ready\r\n"))
		scanner := bufio.NewScanner(conn)
		authStage := 0
		inData := false
		for scanner.Scan() {
			line := scanner.Text()
			if inData {
				if line == "." {
					inData = false
					mu.Lock()
					gotData = true
					mu.Unlock()
					_, _ = conn.Write([]byte("250 Queued\r\n"))
				}
				continue
			}
			if authStage == 1 {
				b, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(line))
				mu.Lock()
				gotUser = string(b)
				mu.Unlock()
				authStage = 2
				_, _ = conn.Write([]byte("334 " + base64.StdEncoding.EncodeToString([]byte("Password:")) + "\r\n"))
				continue
			}
			if authStage == 2 {
				b, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(line))
				mu.Lock()
				gotPass = string(b)
				mu.Unlock()
				authStage = 0
				_, _ = conn.Write([]byte("235 Authentication successful\r\n"))
				continue
			}
			upper := strings.ToUpper(line)
			switch {
			case strings.HasPrefix(upper, "EHLO"):
				// Advertise ONLY LOGIN (without PLAIN) to exercise AUTH LOGIN fallback.
				_, _ = conn.Write([]byte("250-smtp.login.test\r\n250 AUTH LOGIN\r\n"))
			case strings.HasPrefix(upper, "AUTH "):
				mu.Lock()
				gotAuthCmd = line
				mu.Unlock()
				authStage = 1
				_, _ = conn.Write([]byte("334 " + base64.StdEncoding.EncodeToString([]byte("Username:")) + "\r\n"))
			case strings.HasPrefix(upper, "MAIL FROM:") || strings.HasPrefix(upper, "RCPT TO:"):
				_, _ = conn.Write([]byte("250 OK\r\n"))
			case upper == "DATA":
				inData = true
				_, _ = conn.Write([]byte("354 End data with <CR><LF>.<CR><LF>\r\n"))
			case strings.HasPrefix(upper, "QUIT"):
				_, _ = conn.Write([]byte("221 Bye\r\n"))
				return
			default:
				_, _ = conn.Write([]byte("250 OK\r\n"))
			}
		}
	}()

	port := ln.Addr().(*net.TCPAddr).Port
	if err := Email(context.Background(), "127.0.0.1", port, "login-user@example.com", "login-pass-99", "login-user@example.com", "dest@example.com", "Hello", "Test body", "none"); err != nil {
		t.Fatalf("Email with AUTH LOGIN server failed: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if !strings.EqualFold(strings.TrimSpace(gotAuthCmd), "AUTH LOGIN") {
		t.Fatalf("expected AUTH LOGIN command, got %q", gotAuthCmd)
	}
	if gotUser != "login-user@example.com" || gotPass != "login-pass-99" || !gotData {
		t.Fatalf("AUTH LOGIN exchange mismatch: user=%q pass=%q data=%v", gotUser, gotPass, gotData)
	}
}
