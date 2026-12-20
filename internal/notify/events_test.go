package notify

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/clawpai/CDT-ecs/internal/app"
)

func TestConfigFromSettingsAcceptsLegacyBooleanValues(t *testing.T) {
	config := ConfigFromSettings(map[string]string{
		"notify_email_enabled": "false",
		"notify_tg_enabled":    "true",
		"notify_wh_enabled":    "false",
	}, nil)
	if config.EmailEnabled || !config.TelegramEnabled || config.WebhookEnabled {
		t.Fatalf("legacy notification switches were not interpreted: %#v", config)
	}
}

func TestDispatcherFailsClosedOnUnknownTelegramProxyAndMetadataWebhook(t *testing.T) {
	app.SetAllowLoopbackForTest(false)
	d := Dispatcher{
		Config: EventConfig{
			TelegramEnabled: true,
			TelegramToken:   "123456789:AAH_dispatcher_secret_token",
			TelegramChatID:  "42",
			TelegramProxy:   "unknown_proxy",
			WebhookEnabled:  true,
			WebhookURL:      "http://100.100.100.200/hook/secret-key-abc",
		},
	}
	err := d.Dispatch(context.Background(), Event{Title: "告警", Text: "测试"})
	if err == nil {
		t.Fatal("expected dispatcher to fail on unknown proxy and metadata SSRF")
	}
	if strings.Contains(err.Error(), "AAH_dispatcher_secret_token") || strings.Contains(err.Error(), "secret-key-abc") {
		t.Fatalf("dispatcher leaked secret in error: %s", err.Error())
	}
}

func TestWebhookEventFormEscapesNonJSONTemplate(t *testing.T) {
	app.SetAllowLoopbackForTest(true)
	t.Cleanup(func() { app.SetAllowLoopbackForTest(false) })

	var gotContentType, gotRawBody string
	var gotForm url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotContentType = r.Header.Get("Content-Type")
		b, _ := io.ReadAll(r.Body)
		gotRawBody = string(b)
		var err error
		gotForm, err = url.ParseQuery(gotRawBody)
		if err != nil {
			t.Errorf("ParseQuery failed: %v", err)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	trickyTitle := "告警 & 限速 = 85%+10%"
	trickyText := "第一行\nkey=val&extra=100%+done"
	cfg := EventConfig{
		WebhookEnabled: true,
		WebhookURL:     srv.URL,
		WebhookMethod:  http.MethodPost,
		WebhookType:    "FORM",
		WebhookBody:    "title=#TITLE#&desp=#TEXT#",
	}
	if err := WebhookEvent(context.Background(), cfg, Event{Title: trickyTitle, Text: trickyText}); err != nil {
		t.Fatalf("WebhookEvent(FORM) failed: %v", err)
	}
	if gotContentType != "application/x-www-form-urlencoded" {
		t.Fatalf("Content-Type = %q, want application/x-www-form-urlencoded", gotContentType)
	}
	if gotForm.Get("title") != trickyTitle {
		t.Fatalf("decoded title = %q, want %q (raw=%q)", gotForm.Get("title"), trickyTitle, gotRawBody)
	}
	if gotForm.Get("desp") != trickyText {
		t.Fatalf("decoded desp = %q, want %q (raw=%q)", gotForm.Get("desp"), trickyText, gotRawBody)
	}
	if gotForm.Has("extra") {
		t.Fatalf("unescaped & injected spurious form key 'extra': %v", gotForm)
	}
}
