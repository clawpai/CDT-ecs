package notify

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
)

func TestExpandWebhookTemplateSinglePass(t *testing.T) {
	vars := map[string]string{
		"#TITLE#":   `Alert #TEXT# and "#ACCOUNT#"`,
		"#TEXT#":    "SECRET-BODY",
		"#ACCOUNT#": "SECRET-ACCOUNT",
	}
	// Run many iterations to ensure no Go map iteration order can cause second-pass expansion.
	for i := 0; i < 50; i++ {
		outJSON := expandWebhookTemplate(`{"title":"#TITLE#","body":"#TEXT#"}`, vars, true, false)
		var decoded map[string]string
		if err := json.Unmarshal([]byte(outJSON), &decoded); err != nil {
			t.Fatalf("expanded JSON invalid: %v (%s)", err, outJSON)
		}
		if decoded["title"] != `Alert #TEXT# and "#ACCOUNT#"` {
			t.Fatalf("single-pass violated in JSON expansion: got %q", decoded["title"])
		}
		if decoded["body"] != "SECRET-BODY" {
			t.Fatalf("unexpected body: %q", decoded["body"])
		}

		outURL := expandWebhookTemplate("https://example.com/hook?t=#TITLE#&a=#ACCOUNT#", vars, false, true)
		if strings.Contains(outURL, "SECRET-BODY") {
			t.Fatalf("single-pass violated in URL expansion: %q", outURL)
		}
	}
}

func TestSMTPDefaultSecureModeNormalization(t *testing.T) {
	if got := normalizeSMTPSecure("", 465); got != "ssl" {
		t.Fatalf("normalizeSMTPSecure('', 465) = %q, want 'ssl'", got)
	}
	if got := normalizeSMTPSecure("  ", 587); got != "starttls" {
		t.Fatalf("normalizeSMTPSecure('  ', 587) = %q, want 'starttls'", got)
	}
	if got := normalizeSMTPSecure("none", 465); got != "none" {
		t.Fatalf("normalizeSMTPSecure('none', 465) = %q, want 'none'", got)
	}

	cfg465 := ConfigFromSettings(map[string]string{
		"notify_port":   "465",
		"notify_secure": "",
	}, nil)
	if cfg465.SMTPSecure != "ssl" {
		t.Fatalf("ConfigFromSettings(port=465, secure='') = %q, want 'ssl'", cfg465.SMTPSecure)
	}
	cfgDefaultPort := ConfigFromSettings(map[string]string{}, nil)
	if cfgDefaultPort.SMTPPort != 465 || cfgDefaultPort.SMTPSecure != "ssl" {
		t.Fatalf("ConfigFromSettings(empty) = port %d secure %q, want 465/'ssl'", cfgDefaultPort.SMTPPort, cfgDefaultPort.SMTPSecure)
	}
	cfg587 := ConfigFromSettings(map[string]string{
		"notify_port":   "587",
		"notify_secure": "",
	}, nil)
	if cfg587.SMTPSecure != "starttls" {
		t.Fatalf("ConfigFromSettings(port=587, secure='') = %q, want 'starttls'", cfg587.SMTPSecure)
	}

	// Verify Email() with empty secure on non-465 port enforces STARTTLS and refuses plaintext SMTP.
	prevLoopback := app.IsAllowedOutboundAddr(netip.MustParseAddr("127.0.0.1"))
	app.SetAllowLoopbackForTest(true)
	t.Cleanup(func() { app.SetAllowLoopbackForTest(prevLoopback) })

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		conn, acceptErr := ln.Accept()
		if acceptErr != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
		_, _ = conn.Write([]byte("220 fake.smtp ESMTP\r\n"))
		sc := bufio.NewScanner(conn)
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(strings.ToUpper(line), "EHLO") {
				_, _ = conn.Write([]byte("250-fake.smtp\r\n250 AUTH PLAIN\r\n"))
			} else if strings.HasPrefix(strings.ToUpper(line), "QUIT") {
				_, _ = conn.Write([]byte("221 bye\r\n"))
				return
			} else {
				_, _ = conn.Write([]byte("250 ok\r\n"))
			}
		}
	}()

	tcpAddr := ln.Addr().(*net.TCPAddr)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	err = Email(ctx, "127.0.0.1", tcpAddr.Port, "u@example.com", "pw", "u@example.com", "to@example.com", "sub", "body", "")
	if err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Fatalf("expected Email(non-465, secure='') to require STARTTLS, got: %v", err)
	}
}
