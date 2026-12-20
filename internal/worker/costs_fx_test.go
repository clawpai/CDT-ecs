package worker

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/store"
)

func TestAutoRateEnabledAndSeamlessUpgrade(t *testing.T) {
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, app.BeijingLocation)

	cases := []struct {
		name     string
		settings map[string]string
		want     bool
	}{
		{
			name:     "fresh_db_defaults_enabled",
			settings: nil,
			want:     true,
		},
		{
			name:     "explicit_auto_on",
			settings: map[string]string{"auto_rate": "1"},
			want:     true,
		},
		{
			name: "legacy_untouched_default_upgrades",
			settings: map[string]string{
				"auto_rate": "0",
				"usd_rate":  "6.7088",
				"fx_date":   "2026-12-11",
				"fx_source": "参考中间价",
			},
			want: true,
		},
		{
			name: "legacy_auto_zero_without_custom_fields_upgrades",
			settings: map[string]string{
				"auto_rate": "0",
			},
			want: true,
		},
		{
			name: "explicit_manual_flag_respected",
			settings: map[string]string{
				"auto_rate": "0",
				"usd_rate":  "6.7088",
				"fx_date":   "2026-12-11",
				"fx_source": "参考中间价",
				"fx_manual": "1",
			},
			want: false,
		},
		{
			name: "legacy_custom_usd_rate_respected",
			settings: map[string]string{
				"auto_rate": "0",
				"usd_rate":  "7.1500",
				"fx_date":   "2026-12-11",
				"fx_source": "参考中间价",
			},
			want: false,
		},
		{
			name: "legacy_manual_source_respected",
			settings: map[string]string{
				"auto_rate": "0",
				"usd_rate":  "6.7088",
				"fx_date":   "2026-12-11",
				"fx_source": "手动",
			},
			want: false,
		},
		{
			name: "legacy_custom_date_respected",
			settings: map[string]string{
				"auto_rate": "0",
				"usd_rate":  "6.7088",
				"fx_date":   "2026-12-15",
				"fx_source": "参考中间价",
			},
			want: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st, err := store.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			if len(tc.settings) > 0 {
				if err := st.SetSettings(tc.settings); err != nil {
					t.Fatal(err)
				}
			}
			w := &Worker{Store: st}
			if got := w.autoRateEnabled(); got != tc.want {
				t.Fatalf("autoRateEnabled() = %v, want %v (settings=%v)", got, tc.want, tc.settings)
			}
		})
	}

	// Verify refreshCosts upgrades an untouched legacy default even when only enable_billing=1
	// (without cost_history or cost_alerts), and respects the 6h cooldown.
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SetSettings(map[string]string{
		"enable_billing": "1",
		"cost_history":   "0",
		"cost_alerts":    "0",
		"auto_rate":      "0",
		"usd_rate":       "6.7088",
		"fx_date":        "2026-12-11",
		"fx_source":      "参考中间价",
	}); err != nil {
		t.Fatal(err)
	}

	origFetcher := fetchLiveUSDToCNY
	defer func() { fetchLiveUSDToCNY = origFetcher }()

	calls := 0
	fetchLiveUSDToCNY = func(ctx context.Context, ts time.Time) (app.FXQuote, error) {
		calls++
		return app.FXQuote{
			Rate:   6.706,
			Date:   "2026-12-18",
			Source: app.FXSourceCFETS,
		}, nil
	}

	w := &Worker{Store: st}
	w.refreshCosts(context.Background(), now)

	if calls != 1 {
		t.Fatalf("expected 1 fetch call, got %d", calls)
	}
	if got := st.GetSetting("usd_rate", ""); got != "6.7060" {
		t.Fatalf("usd_rate = %q, want 6.7060", got)
	}
	if got := st.GetSetting("fx_date", ""); got != "2026-12-18" {
		t.Fatalf("fx_date = %q, want 2026-12-18", got)
	}
	if got := st.GetSetting("fx_source", ""); got != app.FXSourceCFETS {
		t.Fatalf("fx_source = %q, want %q", got, app.FXSourceCFETS)
	}
	if got := st.GetSetting("auto_rate", ""); got != "1" {
		t.Fatalf("auto_rate = %q, want 1 after seamless upgrade", got)
	}

	// Within 6h cooldown: should not refetch.
	w.refreshCosts(context.Background(), now.Add(30*time.Minute))
	if calls != 1 {
		t.Fatalf("expected cooldown to skip refetch, calls=%d", calls)
	}

	// After 6h cooldown: should refetch; on error keep last valid rate.
	fetchLiveUSDToCNY = func(ctx context.Context, ts time.Time) (app.FXQuote, error) {
		calls++
		return app.FXQuote{}, errors.New("all sources unreachable")
	}
	w.refreshCosts(context.Background(), now.Add(6*time.Hour+time.Second))
	if calls != 2 {
		t.Fatalf("expected refetch after 6h cooldown, calls=%d", calls)
	}
	if got := st.GetSetting("usd_rate", ""); got != "6.7060" {
		t.Fatalf("failed refresh overwrote usd_rate: %q", got)
	}
}

func TestRefreshFXIfDueFailureBackoffAndSuccessCooldown(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// fx_manual=1 must disable auto-rate even when auto_rate is unset/empty.
	_ = st.SetSetting("fx_manual", "1")
	w := &Worker{Store: st}
	if w.autoRateEnabled() {
		t.Fatal("expected autoRateEnabled()=false when fx_manual=1 and auto_rate is empty")
	}
	_ = st.SetSetting("fx_manual", "0")

	origFetcher := fetchLiveUSDToCNY
	defer func() { fetchLiveUSDToCNY = origFetcher }()

	now := time.Date(2026, 12, 20, 10, 0, 0, 0, app.BeijingLocation)
	calls := 0
	var gotBudget time.Duration
	failMode := true
	fetchLiveUSDToCNY = func(ctx context.Context, ts time.Time) (app.FXQuote, error) {
		calls++
		if dl, ok := ctx.Deadline(); ok {
			gotBudget = time.Until(dl)
		}
		if failMode {
			return app.FXQuote{}, errors.New("cfets blackholed")
		}
		return app.FXQuote{Rate: 6.7111, Date: "2026-12-20", Source: app.FXSourceECB}, nil
	}

	// 1. First call fails: must NOT stamp fx_try (6h cooldown), MUST stamp fx_fail (15m backoff).
	w.refreshFXIfDue(context.Background(), now)
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
	if gotBudget < 19*time.Second {
		t.Fatalf("fetchRate timeout budget = %v, want >= 19s (22s configured)", gotBudget)
	}
	if got := st.GetSetting("fx_try", ""); got != "" {
		t.Fatalf("failed fetch must not stamp fx_try, got %q", got)
	}
	if got := st.GetSetting("fx_fail", ""); got == "" || got == "0" {
		t.Fatalf("failed fetch must stamp fx_fail, got %q", got)
	}

	// 2. Retry 10 minutes later: blocked by 15-minute failure backoff.
	w.refreshFXIfDue(context.Background(), now.Add(10*time.Minute))
	if calls != 1 {
		t.Fatalf("expected 15m failure backoff to skip retry, calls=%d", calls)
	}

	// 3. Retry 15m1s later: NOT stalled for 6h! Succeeds, writes rate + fx_try, clears fx_fail.
	failMode = false
	tSuccess := now.Add(15*time.Minute + time.Second)
	w.refreshFXIfDue(context.Background(), tSuccess)
	if calls != 2 {
		t.Fatalf("expected retry after 15m backoff, calls=%d", calls)
	}
	if st.GetSetting("usd_rate", "") != "6.7111" || st.GetSetting("fx_fail", "") != "0" || st.GetSetting("fx_try", "") == "" {
		t.Fatalf("unexpected settings after recovery: usd=%q try=%q fail=%q", st.GetSetting("usd_rate", ""), st.GetSetting("fx_try", ""), st.GetSetting("fx_fail", ""))
	}

	// 4. Within 6h after success: skipped.
	w.refreshFXIfDue(context.Background(), tSuccess.Add(5*time.Hour))
	if calls != 2 {
		t.Fatalf("expected 6h success cooldown to skip retry, calls=%d", calls)
	}
}

func TestSaveCostDayAcceptsISOCurrenciesAndRejectsInvalid(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	w := &Worker{Store: st}

	validCurrencies := []string{"USD", "CNY", "JPY", "HKD", "SGD", "EUR"}
	for _, cur := range validCurrencies {
		if err := w.SaveCostDay(context.Background(), "2026-12-19", "owner-iso", []cloud.BillingDetail{
			{Date: "2026-12-19", ProductCode: "ecs", Amount: 12.5, Currency: cur},
		}); err != nil {
			t.Fatalf("SaveCostDay(%s) failed: %v", cur, err)
		}
		var saved float64
		if err := st.DB.QueryRow("SELECT cost FROM cost_days WHERE day=? AND owner=? AND currency=?", "2026-12-19", "owner-iso", cur).Scan(&saved); err != nil || saved != 12.5 {
			t.Fatalf("cost_days lookup for %s = (%v, %v), want (12.5, nil)", cur, saved, err)
		}
	}

	for _, bad := range []string{"", "US", "usd", "USDT", "JP1", "123"} {
		if err := w.SaveCostDay(context.Background(), "2026-12-19", "owner-iso", []cloud.BillingDetail{
			{Date: "2026-12-19", ProductCode: "ecs", Amount: 1.0, Currency: bad},
		}); err == nil {
			t.Fatalf("SaveCostDay(%q) expected error, got nil", bad)
		}
	}
}
