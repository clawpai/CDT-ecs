package worker

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/notify"
	"github.com/clawpai/CDT-ecs/internal/store"
)

func TestTelegramFailureBackoffAndRecovery(t *testing.T) {
	var h pollHealth
	now := time.Now()
	for i, wait := range []int{1, 2, 4, 8, 16, 32, 60, 60} {
		e := notify.PollFailure(io.EOF)
		if i == 1 {
			e = notify.PollFailure(fmt.Errorf("net/http: TLS handshake timeout"))
		}
		d, msg := h.failure(e, now.Add(time.Duration(i)*time.Second))
		if !e.Transient || d != time.Duration(wait)*time.Second || (msg != "") != (i == 2) {
			t.Fatalf("attempt %d: delay %v message %s", i, d, msg)
		}
	}
	if _, msg := h.failure(notify.PollFailure(io.ErrUnexpectedEOF), now.Add(6*time.Minute)); msg == "" {
		t.Fatal("sustained outage suppressed indefinitely")
	}
	if h.recovered() == "" || h.recovered() != "" {
		t.Fatal("expected one recovery event")
	}
	if _, msg := h.failure(notify.PollError{Reason: "auth", Code: 401}, now); msg == "" {
		t.Fatal("credential error hidden")
	}
	if d, _ := h.failure(notify.PollError{Transient: true, RetryAfter: 125 * time.Second}, now); d < 125*time.Second {
		t.Fatal("retry_after ignored")
	}
}

func TestTelegramPollingReusesConnectionsAndPreservesCursor(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	var mu sync.Mutex
	var phases []string
	var remotes []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if e := r.ParseForm(); e != nil {
			t.Error(e)
			return
		}
		if !strings.HasSuffix(r.URL.Path, "/getUpdates") || r.Form.Get("timeout") != "15" {
			t.Errorf("unexpected poll")
		}
		mu.Lock()
		defer mu.Unlock()
		phases = append(phases, r.Form.Get("offset"))
		remotes = append(remotes, r.RemoteAddr)
		switch len(phases) {
		case 1:
			c, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			c.Close()
		case 2:
			fmt.Fprint(w, `{"ok":true,"result":[{"update_id":6}]}`)
		case 3:
			fmt.Fprint(w, `{"ok":true,"result":[{"update_id":6},{"update_id":8}]}`)
		default:
			cancel()
		}
	}))
	defer srv.Close()
	tok, _ := st.Seal("testpoll")
	if err = st.SetSettings(map[string]string{"notify_tg_enabled": "1", "notify_tg_chat_id": "123", "notify_tg_token": tok, "notify_tg_proxy_type": "custom", "notify_tg_proxy_url": srv.URL}); err != nil {
		t.Fatal(err)
	}
	worker := &Worker{Store: st}
	worker.TelegramControl(ctx)
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(phases, ",") != "1,1,7,9" || remotes[1] != remotes[2] || remotes[2] != remotes[3] {
		t.Fatalf("offsets or reuse: %v %v", phases, remotes)
	}
	var logs int
	if err := st.DB.QueryRow("SELECT COUNT(*) FROM logs WHERE message LIKE 'Telegram%'").Scan(&logs); err != nil || logs != 0 {
		t.Fatalf("isolated EOF logged: %d %v", logs, err)
	}
	_ = st.SetSetting("notify_tg_control", "0")
	if worker.telegramConfigured() {
		t.Fatal("notification-only mode kept polling enabled")
	}
	if st.GetSetting("notify_tg_enabled", "") != "1" {
		t.Fatal("notifications disabled with poller")
	}
}

func TestTelegramResumeIgnoresQueuedMessagesAndOldKeyboards(t *testing.T) {
	for _, sent := range []int64{0, 99, 100, 101} {
		msg := map[string]any{"date": sent}
		for _, u := range []map[string]any{{"message": msg}, {"callback_query": map[string]any{"message": msg}}} {
			if telegramCurrentUpdate(u, 100) != (sent > 100) || !telegramCurrentUpdate(u, 0) {
				t.Fatalf("bad resume gate for %d", sent)
			}
		}
	}
}
