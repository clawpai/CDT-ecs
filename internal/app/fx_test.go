package app

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestFXDefaultConstants(t *testing.T) {
	if DefaultUSDRate != 6.7088 {
		t.Fatalf("DefaultUSDRate = %v, want 6.7088", DefaultUSDRate)
	}
	if DefaultFXDate != "2026-12-11" {
		t.Fatalf("DefaultFXDate = %q, want 2026-12-11", DefaultFXDate)
	}
	if DefaultFXSource != "参考中间价" {
		t.Fatalf("DefaultFXSource = %q, want 参考中间价", DefaultFXSource)
	}
}

func TestFetchLiveUSDToCNYCFETS(t *testing.T) {
	SetAllowLoopbackForTest(true)
	defer SetAllowLoopbackForTest(false)

	var gotUA, gotAccept string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		gotAccept = r.Header.Get("Accept")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"data": {
				"lastDate": "2026-12-18 9:15",
				"lastDateEn": "18/12/2026 9:15"
			},
			"records": [
				{"vrtEName": "EUR/CNY", "foreignCName": "EUR", "price": "7.7376"},
				{"vrtEName": "USD/CNY", "foreignCName": "USD", "price": "6.7060"}
			]
		}`))
	}))
	defer srv.Close()

	now := time.Date(2026, 12, 20, 10, 0, 0, 0, BeijingLocation)
	q, err := FetchLiveUSDToCNYWithClient(context.Background(), now, nil, FXEndpoints{CFETS: srv.URL})
	if err != nil {
		t.Fatalf("CFETS fetch failed: %v", err)
	}
	if gotUA != "Mozilla/5.0 (compatible; ecs-controller)" {
		t.Fatalf("unexpected User-Agent: %q", gotUA)
	}
	if gotAccept != "application/json" {
		t.Fatalf("unexpected Accept: %q", gotAccept)
	}
	if q.Rate != 6.7060 || q.Date != "2026-12-18" || q.Source != FXSourceCFETS {
		t.Fatalf("unexpected CFETS quote: %+v", q)
	}

	// Fallback to lastDateEn and foreignCName == "USD".
	srvFallback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{
			"data": {
				"lastDate": "",
				"lastDateEn": "18/12/2026 9:15"
			},
			"records": [
				{"vrtEName": "", "foreignCName": "USD", "price": 6.7123}
			]
		}`))
	}))
	defer srvFallback.Close()

	q2, err := FetchLiveUSDToCNYWithClient(context.Background(), now, nil, FXEndpoints{CFETS: srvFallback.URL})
	if err != nil {
		t.Fatalf("CFETS fallback parse failed: %v", err)
	}
	if q2.Rate != 6.7123 || q2.Date != "2026-12-18" || q2.Source != FXSourceCFETS {
		t.Fatalf("unexpected CFETS fallback quote: %+v", q2)
	}
}

func TestFetchLiveUSDToCNYECB(t *testing.T) {
	SetAllowLoopbackForTest(true)
	defer SetAllowLoopbackForTest(false)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<gesmes:Envelope xmlns:gesmes="http://www.gesmes.org/xml/2002-08-01" xmlns="http://www.ecb.int/vocabulary/2002-08-01/eurofxref">
  <gesmes:subject>Reference rates</gesmes:subject>
  <gesmes:Sender><gesmes:name>European Central Bank</gesmes:name></gesmes:Sender>
  <Cube>
    <Cube time="2026-12-18">
      <Cube currency="USD" rate="1.1542"/>
      <Cube currency="JPY" rate="180.12"/>
      <Cube currency="CNY" rate="7.7376"/>
    </Cube>
  </Cube>
</gesmes:Envelope>`))
	}))
	defer srv.Close()

	now := time.Date(2026, 12, 20, 10, 0, 0, 0, BeijingLocation)
	q, err := FetchLiveUSDToCNYWithClient(context.Background(), now, nil, FXEndpoints{ECB: srv.URL})
	if err != nil {
		t.Fatalf("ECB fetch failed: %v", err)
	}
	wantRate := math.Round((7.7376/1.1542)*1e6) / 1e6
	if q.Rate != wantRate || q.Date != "2026-12-18" || q.Source != FXSourceECB {
		t.Fatalf("unexpected ECB quote: %+v (want rate=%v)", q, wantRate)
	}
}

func TestFetchLiveUSDToCNYFrankfurter(t *testing.T) {
	SetAllowLoopbackForTest(true)
	defer SetAllowLoopbackForTest(false)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"amount":1.0,"base":"USD","date":"2026-12-18","rates":{"CNY":6.7038}}`))
	}))
	defer srv.Close()

	now := time.Date(2026, 12, 20, 10, 0, 0, 0, BeijingLocation)
	q, err := FetchLiveUSDToCNYWithClient(context.Background(), now, nil, FXEndpoints{Frankfurter: srv.URL})
	if err != nil {
		t.Fatalf("Frankfurter fetch failed: %v", err)
	}
	if q.Rate != 6.7038 || q.Date != "2026-12-18" || q.Source != FXSourceFrankfurter {
		t.Fatalf("unexpected Frankfurter quote: %+v", q)
	}
}

func TestFetchLiveUSDToCNYExchangeRateAPI(t *testing.T) {
	SetAllowLoopbackForTest(true)
	defer SetAllowLoopbackForTest(false)

	// 18:30 UTC on Dec 19 is 02:30 Beijing on Dec 20.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"result": "success",
			"base_code": "USD",
			"time_last_update_utc": "Sat, 19 Dec 2026 18:30:00 +0000",
			"rates": {"USD": 1, "CNY": 6.7135}
		}`))
	}))
	defer srv.Close()

	now := time.Date(2026, 12, 20, 10, 0, 0, 0, BeijingLocation)
	q, err := FetchLiveUSDToCNYWithClient(context.Background(), now, nil, FXEndpoints{ExchangeRateAPI: srv.URL})
	if err != nil {
		t.Fatalf("ExchangeRate-API fetch failed: %v", err)
	}
	if q.Rate != 6.7135 || q.Date != "2026-12-20" || q.Source != FXSourceExchangeRateAPI {
		t.Fatalf("unexpected ExchangeRate-API quote: %+v", q)
	}

	// RFC1123 (named zone) variant.
	srvRFC1123 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{
			"result": "success",
			"time_last_update_utc": "Sun, 20 Dec 2026 00:02:31 UTC",
			"rates": {"CNY": 6.7199}
		}`))
	}))
	defer srvRFC1123.Close()

	q2, err := FetchLiveUSDToCNYWithClient(context.Background(), now, nil, FXEndpoints{ExchangeRateAPI: srvRFC1123.URL})
	if err != nil {
		t.Fatalf("ExchangeRate-API RFC1123 fetch failed: %v", err)
	}
	if q2.Rate != 6.7199 || q2.Date != "2026-12-20" || q2.Source != FXSourceExchangeRateAPI {
		t.Fatalf("unexpected ExchangeRate-API RFC1123 quote: %+v", q2)
	}
}

func TestFetchLiveUSDToCNYMultiTierFallback(t *testing.T) {
	SetAllowLoopbackForTest(true)
	defer SetAllowLoopbackForTest(false)

	var hits1, hits2, hits3, hits4 atomic.Int32
	tier1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits1.Add(1)
		http.Error(w, "upstream down", http.StatusServiceUnavailable)
	}))
	defer tier1.Close()

	tier2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits2.Add(1)
		_, _ = w.Write([]byte(`<not-valid-xml`))
	}))
	defer tier2.Close()

	tier3 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits3.Add(1)
		// Redirects are disabled by NewSafeHTTPClient(..., false), so 302 fails tier3 cleanly.
		http.Redirect(w, r, "https://example.com/other", http.StatusFound)
	}))
	defer tier3.Close()

	tier4 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits4.Add(1)
		_, _ = w.Write([]byte(`{"result":"success","time_last_update_utc":"Sun, 20 Dec 2026 00:02:31 +0000","rates":{"CNY":6.7135}}`))
	}))
	defer tier4.Close()

	now := time.Date(2026, 12, 20, 10, 0, 0, 0, BeijingLocation)
	q, err := FetchLiveUSDToCNYWithClient(context.Background(), now, nil, FXEndpoints{
		CFETS:           tier1.URL,
		ECB:             tier2.URL,
		Frankfurter:     tier3.URL,
		ExchangeRateAPI: tier4.URL,
	})
	if err != nil {
		t.Fatalf("expected tier 4 fallback success, got error: %v", err)
	}
	if q.Source != FXSourceExchangeRateAPI || q.Rate != 6.7135 || q.Date != "2026-12-20" {
		t.Fatalf("unexpected fallback quote: %+v", q)
	}
	if hits1.Load() != 1 || hits2.Load() != 1 || hits3.Load() != 1 || hits4.Load() != 1 {
		t.Fatalf("expected each tier tried once, got hits=%d,%d,%d,%d", hits1.Load(), hits2.Load(), hits3.Load(), hits4.Load())
	}

	// Verify tier 1 failing and tier 2 succeeding stops before tier 3 & 4.
	var stopped3 atomic.Int32
	tier2Good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<gesmes:Envelope xmlns:gesmes="http://www.gesmes.org/xml/2002-08-01" xmlns="http://www.ecb.int/vocabulary/2002-08-01/eurofxref"><Cube><Cube time="2026-12-18"><Cube currency="USD" rate="1.1500"/><Cube currency="CNY" rate="7.7050"/></Cube></Cube></gesmes:Envelope>`))
	}))
	defer tier2Good.Close()
	tier3Unused := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		stopped3.Add(1)
		_, _ = w.Write([]byte(`{"base":"USD","date":"2026-12-18","rates":{"CNY":6.7000}}`))
	}))
	defer tier3Unused.Close()

	q2, err := FetchLiveUSDToCNYWithClient(context.Background(), now, nil, FXEndpoints{
		CFETS:       tier1.URL,
		ECB:         tier2Good.URL,
		Frankfurter: tier3Unused.URL,
	})
	if err != nil {
		t.Fatalf("expected tier 2 success, got: %v", err)
	}
	if q2.Source != FXSourceECB || q2.Rate != 6.7 || stopped3.Load() != 0 {
		t.Fatalf("unexpected tier2 quote=%+v tier3Hits=%d", q2, stopped3.Load())
	}
}

func TestFetchLiveUSDToCNYValidationRejectionsAndHolidayWindow(t *testing.T) {
	SetAllowLoopbackForTest(true)
	defer SetAllowLoopbackForTest(false)

	now := time.Date(2026, 12, 20, 10, 0, 0, 0, BeijingLocation)

	rejectCases := []struct {
		name string
		body string
	}{
		{name: "rate_too_low", body: `{"base":"USD","date":"2026-12-18","rates":{"CNY":1.0}}`},
		{name: "rate_zero", body: `{"base":"USD","date":"2026-12-18","rates":{"CNY":0}}`},
		{name: "rate_negative", body: `{"base":"USD","date":"2026-12-18","rates":{"CNY":-6.7}}`},
		{name: "rate_too_high", body: `{"base":"USD","date":"2026-12-18","rates":{"CNY":20.0}}`},
		{name: "stale_15_days", body: `{"base":"USD","date":"2026-12-05","rates":{"CNY":6.7038}}`},
		{name: "future_over_24h", body: `{"base":"USD","date":"2026-12-22","rates":{"CNY":6.7038}}`},
		{name: "bad_date_format", body: `{"base":"USD","date":"2026/12/18","rates":{"CNY":6.7038}}`},
		{name: "wrong_base", body: `{"base":"EUR","date":"2026-12-18","rates":{"CNY":7.7376}}`},
		{name: "missing_cny", body: `{"base":"USD","date":"2026-12-18","rates":{"JPY":155.0}}`},
	}

	for _, tc := range rejectCases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			_, err := FetchLiveUSDToCNYWithClient(context.Background(), now, nil, FXEndpoints{Frankfurter: srv.URL})
			if err == nil {
				t.Fatalf("case %s: expected rejection, got nil error", tc.name)
			}
			if !strings.Contains(err.Error(), "全部官方汇率源均不可用") {
				t.Fatalf("case %s: unexpected error message: %v", tc.name, err)
			}
		})
	}

	// 14-day holiday window (e.g. Chinese New Year) is accepted.
	holidaySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"base":"USD","date":"2026-12-06","rates":{"CNY":6.7055}}`))
	}))
	defer holidaySrv.Close()

	q, err := FetchLiveUSDToCNYWithClient(context.Background(), now, nil, FXEndpoints{Frankfurter: holidaySrv.URL})
	if err != nil {
		t.Fatalf("expected 14-day holiday quote to pass, got: %v", err)
	}
	if q.Date != "2026-12-06" || q.Rate != 6.7055 {
		t.Fatalf("unexpected holiday quote: %+v", q)
	}
}

func TestAutoRateEffectiveValidUSDRateAndTimeoutBudget(t *testing.T) {
	if fxHTTPTimeout != 5*time.Second {
		t.Fatalf("fxHTTPTimeout = %v, want 5s so 4 sequential tiers fit inside 22s parent timeout", fxHTTPTimeout)
	}

	// ValidUSDRate must match validateFXQuote strictly: (1, 20).
	for _, bad := range []float64{-1, 0, 1.0, 20.0, 25.5, math.NaN(), math.Inf(1), math.Inf(-1)} {
		if ValidUSDRate(bad) {
			t.Fatalf("ValidUSDRate(%v) = true, want false", bad)
		}
	}
	for _, good := range []float64{1.0001, DefaultUSDRate, 7.25, 19.9999} {
		if !ValidUSDRate(good) {
			t.Fatalf("ValidUSDRate(%v) = false, want true", good)
		}
	}

	if AutoRateEffective(nil) {
		t.Fatal("AutoRateEffective(nil) = true, want false")
	}

	makeGet := func(m map[string]string) func(string, string) string {
		return func(k, fallback string) string {
			if v, ok := m[k]; ok {
				return v
			}
			return fallback
		}
	}

	cases := []struct {
		name string
		vals map[string]string
		want bool
	}{
		{name: "empty_db_enabled", vals: map[string]string{}, want: true},
		{name: "auto_1_enabled", vals: map[string]string{"auto_rate": "1"}, want: true},
		{name: "manual_lock_wins_when_auto_unset", vals: map[string]string{"fx_manual": "1"}, want: false},
		{name: "manual_lock_wins_even_if_auto_1", vals: map[string]string{"fx_manual": "1", "auto_rate": "1"}, want: false},
		{
			name: "untouched_legacy_db_upgrades",
			vals: map[string]string{
				"auto_rate": "0",
				"usd_rate":  "6.7088",
				"fx_date":   DefaultFXDate,
				"fx_source": DefaultFXSource,
			},
			want: true,
		},
		{
			name: "legacy_db_with_custom_rate_stays_manual",
			vals: map[string]string{
				"auto_rate": "0",
				"usd_rate":  "7.1000",
				"fx_date":   DefaultFXDate,
				"fx_source": DefaultFXSource,
			},
			want: false,
		},
		{
			name: "legacy_db_with_manual_source_stays_manual",
			vals: map[string]string{
				"auto_rate": "0",
				"fx_source": "手动",
			},
			want: false,
		},
		{name: "unknown_auto_rate_value", vals: map[string]string{"auto_rate": "invalid"}, want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := AutoRateEffective(makeGet(tc.vals)); got != tc.want {
				t.Fatalf("AutoRateEffective(%v) = %v, want %v", tc.vals, got, tc.want)
			}
		})
	}
}
