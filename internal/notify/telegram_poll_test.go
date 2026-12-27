package notify

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
)

func TestPollErrorClassificationWithoutSecrets(t *testing.T) {
	app.SetAllowLoopbackForTest(true)
	t.Cleanup(func() { app.SetAllowLoopbackForTest(false) })
	for _, code := range []int{401, 409, 429, 502} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(code)
				if code == 502 {
					fmt.Fprint(w, "unexpected sensitive proxy page")
					return
				}
				fmt.Fprint(w, `{"ok":false,"description":"sensitive","parameters":{"retry_after":87}}`)
			}))
			defer server.Close()
			cli, err := NewTelegramPollClient("sensitive", "custom", server.URL, "", "", "", "")
			if err != nil {
				t.Fatal(err)
			}
			if cli.HTTPClient.Timeout < 45*time.Second {
				t.Fatal("missing connection budget")
			}
			_, err = cli.GetUpdates(context.Background(), 22)
			if err == nil || strings.Contains(err.Error(), "sensitive") {
				t.Fatal("unredacted poll error")
			}
			p := PollFailure(err)
			if p.Code != code || p.Transient != (code >= 500 || code == 429) || code == 429 && p.RetryAfter != 87*time.Second {
				t.Fatalf("unexpected classification: %+v", p)
			}
		})
	}
}

func TestTelegramStalledTLSHandshake(t *testing.T) {
	c, err := NewTelegramPollClient("test-token", "none", "", "", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	tr := c.HTTPClient.Transport.(*http.Transport)
	if tr.TLSHandshakeTimeout < 15*time.Second || tr.ResponseHeaderTimeout <= 15*time.Second {
		t.Fatal("poll timeouts too short")
	}
	tr.TLSHandshakeTimeout = 60 * time.Millisecond
	a, b := net.Pipe()
	defer b.Close()
	defer a.Close()
	tr.DialContext = func(context.Context, string, string) (net.Conn, error) { return a, nil }
	go func() { buf := make([]byte, 8192); _, _ = b.Read(buf) }()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	_, err = c.GetUpdates(ctx, 1)
	if err == nil {
		t.Fatal("stalled handshake did not fail")
	}
	failure := PollFailure(err)
	if !failure.Transient || !strings.Contains(failure.Reason, "TLS") || strings.Contains(err.Error(), c.Token) {
		t.Fatalf("unexpected TLS classification: %+v", failure)
	}
}
