package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/store"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestInsightsControlsAndWidget(t *testing.T) {
	st, e := store.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	s := New(st, t.TempDir(), "", "token", nil)
	if err := st.UpsertAccount(app.Account{AccessKeyID: "ak-secret", RegionID: "cn-hongkong", InstanceID: "i-secret", PublicIP: "192.0.2.2", InstanceStatus: "Running", InternetBandwidth: 200, GroupKey: "group", MaxTraffic: 200}); err != nil {
		t.Fatal(err)
	}
	all, _ := st.LoadAccounts(false)
	a := all[0]
	key, _, err := st.CreateAPIKey("summary", "widget")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []struct {
		path string
		want int
	}{{"widget/summary", 200}, {"summary", 401}, {"instances", 401}} {
		r := httptest.NewRequest("GET", "/api/v1/"+p.path, nil)
		r.Header.Set("Authorization", "Bearer "+key)
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, r)
		if rec.Code != p.want || strings.Contains(rec.Body.String(), "secret") || strings.Contains(rec.Body.String(), "192.0.2.") {
			t.Fatal(p.path, rec.Code, rec.Body.String())
		}
	}
	for _, n := range []int{30, 120, 1440, -1, 0} {
		rec := httptest.NewRecorder()
		s.maintenance(rec, map[string]any{"id": float64(a.ID), "minutes": float64(n)})
		if rec.Code != 200 || st.Paused(a.ID, time.Now()) != (n != 0) {
			t.Fatal(n, rec.Body.String())
		}
	}
	for _, n := range []int{30, 90, 180, 365} {
		rec := httptest.NewRecorder()
		s.insights(rec, httptest.NewRequest("GET", "/?days="+fmt.Sprint(n), nil))
		if rec.Code != 200 {
			t.Fatal(n, rec.Body.String())
		}
	}
	rec := httptest.NewRecorder()
	s.saveInsights(rec, map[string]any{"spot_failover": "1", "dry_run": "1"})
	if rec.Code != 400 || st.GetSetting("dry_run", "0") != "0" {
		t.Fatal("invalid save mutated data")
	}
	rec = httptest.NewRecorder()
	s.saveInsights(rec, map[string]any{"usd_rate": "6.88", "route_traffic": "", "dry_run": "1"})
	if rec.Code != 200 || st.GetSetting("route_traffic", "") != "off" || st.GetSetting("dry_run", "") != "1" {
		t.Fatal("settings")
	}
	rec = httptest.NewRecorder()
	s.ready(rec)
	if rec.Code != 503 {
		t.Fatal("stale health")
	}
	st.SetLastRun()
	st.SetSetting("cycle_bad", "0")
	rec = httptest.NewRecorder()
	s.ready(rec)
	if rec.Code != 200 {
		t.Fatal("fresh health")
	}
}

func TestUnpostedLowerBound(t *testing.T) {
	st, e := store.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	s := New(st, t.TempDir(), "", "token", nil)
	now := app.BillingNow(time.Now())
	g := app.AccountGroup{GroupKey: "group", AccessKeyID: "key", MaxTraffic: 200, RegionID: "cn-hongkong"}
	a := app.Account{ID: 1, GroupKey: "group", TrafficAPIStatus: "ok", TrafficUsed: 173, InstanceID: "demo", InstanceStatus: "Running"}
	st.SetSetting("traffic_threshold", "95")
	st.SetSharedBillingCache(g.PoolID(), "cdt_traffic", now.Format("2006-01"), map[string]any{"traffic": 165})
	st.Observe(a, now, store.Observation{Mode: "共享带宽 · 按小时主流量", LastGood: now.Unix(), Rate: 10})
	p := s.pools([]app.AccountGroup{g}, []app.Account{a}, nil, now)[0]
	if p.Unposted == nil || *p.Unposted != 8 || p.Used != 173 || p.Headroom != 17 || p.ETA == nil || !p.SharedBandwidth {
		t.Fatalf("%+v", p)
	}
}

func TestFXDefaultsAndRefreshFXRateEndpoint(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	s := New(st, t.TempDir(), "", "setup-tok", nil)
	h := s.Handler()

	// Setup session to obtain auth cookie + CSRF token.
	setupBody := bytes.NewBufferString(`{"admin_password":"password123","traffic_threshold":95}`)
	setupReq := httptest.NewRequest(http.MethodPost, "http://example.test/index.php?action=setup", setupBody)
	setupReq.Header.Set("Content-Type", "application/json")
	setupReq.Header.Set("X-Setup-Token", "setup-tok")
	setupRec := httptest.NewRecorder()
	h.ServeHTTP(setupRec, setupReq)
	if setupRec.Code != http.StatusOK {
		t.Fatalf("setup failed: %d %s", setupRec.Code, setupRec.Body.String())
	}
	csrf := setupRec.Header().Get("X-CSRF-Token")
	cookies := setupRec.Result().Cookies()
	if csrf == "" || len(cookies) == 0 {
		t.Fatalf("expected session cookie and CSRF token")
	}

	addAuth := func(req *http.Request, withCSRF bool) {
		for _, c := range cookies {
			req.AddCookie(c)
		}
		if withCSRF {
			req.Header.Set("X-CSRF-Token", csrf)
		}
	}

	// Default insights & fx() report auto_rate="1" and rate.auto=true.
	insReq := httptest.NewRequest(http.MethodGet, "http://example.test/index.php?action=get_insights", nil)
	addAuth(insReq, false)
	insRec := httptest.NewRecorder()
	h.ServeHTTP(insRec, insReq)
	if insRec.Code != http.StatusOK {
		t.Fatalf("get_insights failed: %d %s", insRec.Code, insRec.Body.String())
	}
	var insResp struct {
		Options map[string]string `json:"options"`
		Rate    struct {
			USD    float64 `json:"usd"`
			Date   string  `json:"date"`
			Source string  `json:"source"`
			Auto   bool    `json:"auto"`
		} `json:"rate"`
	}
	if err := json.Unmarshal(insRec.Body.Bytes(), &insResp); err != nil {
		t.Fatalf("unmarshal insights: %v", err)
	}
	if insResp.Options["auto_rate"] != "1" || !insResp.Rate.Auto || insResp.Rate.USD != app.DefaultUSDRate || insResp.Rate.Date != app.DefaultFXDate || insResp.Rate.Source != app.DefaultFXSource {
		t.Fatalf("unexpected default FX state: options=%v rate=%+v", insResp.Options["auto_rate"], insResp.Rate)
	}

	// Security checks on refresh_fx_rate (mutating action).
	unauthRec := httptest.NewRecorder()
	h.ServeHTTP(unauthRec, httptest.NewRequest(http.MethodPost, "http://example.test/index.php?action=refresh_fx_rate", nil))
	if unauthRec.Code != http.StatusForbidden {
		t.Fatalf("unauthenticated refresh_fx_rate = %d, want 403", unauthRec.Code)
	}

	getReq := httptest.NewRequest(http.MethodGet, "http://example.test/index.php?action=refresh_fx_rate", nil)
	addAuth(getReq, true)
	getRec := httptest.NewRecorder()
	h.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET refresh_fx_rate = %d, want 405", getRec.Code)
	}

	noCSRFReq := httptest.NewRequest(http.MethodPost, "http://example.test/index.php?action=refresh_fx_rate", nil)
	addAuth(noCSRFReq, false)
	noCSRFRec := httptest.NewRecorder()
	h.ServeHTTP(noCSRFRec, noCSRFReq)
	if noCSRFRec.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF refresh_fx_rate = %d, want 403", noCSRFRec.Code)
	}

	badOriginReq := httptest.NewRequest(http.MethodPost, "http://example.test/index.php?action=refresh_fx_rate", nil)
	addAuth(badOriginReq, true)
	badOriginReq.Header.Set("Origin", "https://evil.example")
	badOriginRec := httptest.NewRecorder()
	h.ServeHTTP(badOriginRec, badOriginReq)
	if badOriginRec.Code != http.StatusForbidden {
		t.Fatalf("bad Origin refresh_fx_rate = %d, want 403", badOriginRec.Code)
	}

	// Successful refresh updates settings and returns formatted message & rate.
	var failNext atomic.Bool
	s.FXFetcher = func(ctx context.Context, now time.Time) (app.FXQuote, error) {
		if failNext.Load() {
			return app.FXQuote{}, errors.New("upstream unreachable")
		}
		return app.FXQuote{
			Rate:   6.706,
			Date:   "2026-12-18",
			Source: app.FXSourceCFETS,
		}, nil
	}

	okReq := httptest.NewRequest(http.MethodPost, "http://example.test/index.php?action=refresh_fx_rate", nil)
	okReq.RemoteAddr = "203.0.113.10:12345"
	addAuth(okReq, true)
	okRec := httptest.NewRecorder()
	h.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK {
		t.Fatalf("refresh_fx_rate failed: %d %s", okRec.Code, okRec.Body.String())
	}
	var refreshResp struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
		Rate    struct {
			USD    float64 `json:"usd"`
			Date   string  `json:"date"`
			Source string  `json:"source"`
			Auto   bool    `json:"auto"`
		} `json:"rate"`
	}
	if err := json.Unmarshal(okRec.Body.Bytes(), &refreshResp); err != nil {
		t.Fatalf("unmarshal refresh_fx_rate: %v", err)
	}
	wantMsg := "已更新为最新官方汇率：1 USD ≈ 6.7060 CNY（中国外汇交易中心 (CFETS) · 2026-12-18）"
	if !refreshResp.Success || refreshResp.Message != wantMsg || refreshResp.Rate.USD != 6.706 || refreshResp.Rate.Date != "2026-12-18" || refreshResp.Rate.Source != app.FXSourceCFETS || !refreshResp.Rate.Auto {
		t.Fatalf("unexpected refresh response: %+v", refreshResp)
	}
	if st.GetSetting("usd_rate", "") != "6.7060" || st.GetSetting("auto_rate", "") != "1" || st.GetSetting("fx_try", "") == "" {
		t.Fatalf("unexpected stored settings: usd=%q auto=%q try=%q", st.GetSetting("usd_rate", ""), st.GetSetting("auto_rate", ""), st.GetSetting("fx_try", ""))
	}

	// Failure returns 502 with Chinese message and preserves last valid rate.
	failNext.Store(true)
	failReq := httptest.NewRequest(http.MethodPost, "http://example.test/index.php?action=refresh_fx_rate", nil)
	failReq.RemoteAddr = "203.0.113.10:12345"
	addAuth(failReq, true)
	failRec := httptest.NewRecorder()
	h.ServeHTTP(failRec, failReq)
	if failRec.Code != http.StatusBadGateway || !strings.Contains(failRec.Body.String(), "暂无法连接官方汇率源，已沿用当前参考汇率") {
		t.Fatalf("expected 502 Chinese error, got %d %s", failRec.Code, failRec.Body.String())
	}
	if st.GetSetting("usd_rate", "") != "6.7060" {
		t.Fatalf("failure mutated stored usd_rate: %q", st.GetSetting("usd_rate", ""))
	}

	// Per-IP rate limit: 6 requests/minute allowed (already used 2 on 203.0.113.10), next 4 succeed, 7th gets 429.
	failNext.Store(false)
	for i := 0; i < 4; i++ {
		req := httptest.NewRequest(http.MethodPost, "http://example.test/index.php?action=refresh_fx_rate", nil)
		req.RemoteAddr = "203.0.113.10:12345"
		addAuth(req, true)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("call %d expected 200, got %d %s", i+3, rec.Code, rec.Body.String())
		}
	}
	limitReq := httptest.NewRequest(http.MethodPost, "http://example.test/index.php?action=refresh_fx_rate", nil)
	limitReq.RemoteAddr = "203.0.113.10:12345"
	addAuth(limitReq, true)
	limitRec := httptest.NewRecorder()
	h.ServeHTTP(limitRec, limitReq)
	if limitRec.Code != http.StatusTooManyRequests {
		t.Fatalf("7th call expected 429, got %d %s", limitRec.Code, limitRec.Body.String())
	}
}

func TestSaveInsightsFXManualAndAsyncRefresh(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	s := New(st, t.TempDir(), "", "token", nil)

	// Explicitly turning auto_rate off must record fx_manual=1 even if usd_rate stays default.
	rec := httptest.NewRecorder()
	s.saveInsights(rec, map[string]any{"auto_rate": "0", "usd_rate": "6.7088"})
	if rec.Code != http.StatusOK {
		t.Fatalf("saveInsights auto_rate=0 failed: %d %s", rec.Code, rec.Body.String())
	}
	if st.GetSetting("auto_rate", "") != "0" || st.GetSetting("fx_manual", "") != "1" {
		t.Fatalf("expected auto_rate=0 fx_manual=1, got auto=%q manual=%q", st.GetSetting("auto_rate", ""), st.GetSetting("fx_manual", ""))
	}
	if s.fx()["auto"] != false {
		t.Fatalf("expected fx().auto=false, got %v", s.fx()["auto"])
	}

	// Saving auto_rate=1 resets fx_manual=0, fx_try=0, and triggers immediate bounded background refresh.
	refreshed := make(chan struct{}, 1)
	s.FXFetcher = func(ctx context.Context, now time.Time) (app.FXQuote, error) {
		if _, hasDeadline := ctx.Deadline(); !hasDeadline {
			t.Errorf("expected bounded timeout context in async FX refresh")
		}
		defer func() {
			select {
			case refreshed <- struct{}{}:
			default:
			}
		}()
		return app.FXQuote{
			Rate:   6.7038,
			Date:   "2026-12-18",
			Source: app.FXSourceFrankfurter,
		}, nil
	}

	rec = httptest.NewRecorder()
	s.saveInsights(rec, map[string]any{"auto_rate": "1", "usd_rate": "7.5000"})
	if rec.Code != http.StatusOK {
		t.Fatalf("saveInsights auto_rate=1 failed: %d %s", rec.Code, rec.Body.String())
	}
	if st.GetSetting("fx_manual", "") != "0" {
		t.Fatalf("expected fx_manual=0, got %q", st.GetSetting("fx_manual", ""))
	}

	select {
	case <-refreshed:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for async FX refresh")
	}

	// Wait briefly for the goroutine's DB write to complete after FXFetcher returns.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if st.GetSetting("usd_rate", "") == "6.7038" && st.GetSetting("fx_source", "") == app.FXSourceFrankfurter {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if st.GetSetting("usd_rate", "") != "6.7038" || st.GetSetting("fx_date", "") != "2026-12-18" || st.GetSetting("fx_source", "") != app.FXSourceFrankfurter {
		t.Fatalf("async FX refresh did not persist quote: usd=%q date=%q source=%q", st.GetSetting("usd_rate", ""), st.GetSetting("fx_date", ""), st.GetSetting("fx_source", ""))
	}
	// Ensure goroutine fully exits before defer st.Close().
	for s.fxRefreshInFlight.Load() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
}

func TestFXRegressionValidationLegacyUpgradeAndNoSpuriousRefresh(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := New(st, t.TempDir(), "", "token", nil)

	// 1. Strict usd_rate validation matching validateFXQuote: > 1 && < 20.
	for _, bad := range []string{"1", "1.0", "20", "20.0", "0", "-5"} {
		rec := httptest.NewRecorder()
		s.saveInsights(rec, map[string]any{"usd_rate": bad})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("usd_rate=%q expected 400, got %d %s", bad, rec.Code, rec.Body.String())
		}
	}

	// 2. Saving custom usd_rate without auto_rate="1" must lock BOTH fx_manual="1" and auto_rate="0".
	rec := httptest.NewRecorder()
	s.saveInsights(rec, map[string]any{"usd_rate": "7.1234"})
	if rec.Code != http.StatusOK {
		t.Fatalf("saveInsights custom usd_rate failed: %d %s", rec.Code, rec.Body.String())
	}
	if st.GetSetting("fx_manual", "") != "1" || st.GetSetting("auto_rate", "") != "0" {
		t.Fatalf("expected fx_manual=1 & auto_rate=0, got fx_manual=%q auto_rate=%q", st.GetSetting("fx_manual", ""), st.GetSetting("auto_rate", ""))
	}
	if s.fx()["auto"] != false {
		t.Fatalf("expected fx().auto=false after custom usd_rate, got %v", s.fx()["auto"])
	}

	// 3. Untouched legacy DB (auto_rate="0" + default metadata, no fx_manual) reports auto=true
	// in both fx() and insights(), and refreshFXRate promotes auto_rate to "1".
	if err := st.SetSettings(map[string]string{
		"auto_rate": "0",
		"fx_manual": "0",
		"usd_rate":  defaultUSDRateStr,
		"fx_date":   app.DefaultFXDate,
		"fx_source": app.DefaultFXSource,
	}); err != nil {
		t.Fatal(err)
	}
	if s.fx()["auto"] != true {
		t.Fatalf("legacy untouched DB fx().auto = %v, want true", s.fx()["auto"])
	}
	insRec := httptest.NewRecorder()
	s.insights(insRec, httptest.NewRequest(http.MethodGet, "/?days=30", nil))
	if insRec.Code != http.StatusOK {
		t.Fatalf("insights failed: %d", insRec.Code)
	}
	var insBody struct {
		Options map[string]string `json:"options"`
		Rate    map[string]any    `json:"rate"`
	}
	if err := json.Unmarshal(insRec.Body.Bytes(), &insBody); err != nil {
		t.Fatal(err)
	}
	if insBody.Options["auto_rate"] != "1" || insBody.Rate["auto"] != true {
		t.Fatalf("expected legacy untouched DB insights auto_rate=1 & rate.auto=true, got opt=%q rate=%v", insBody.Options["auto_rate"], insBody.Rate["auto"])
	}

	var fetchCalls atomic.Int32
	var gotBudget time.Duration
	s.FXFetcher = func(ctx context.Context, now time.Time) (app.FXQuote, error) {
		fetchCalls.Add(1)
		if dl, ok := ctx.Deadline(); ok {
			gotBudget = time.Until(dl)
		}
		return app.FXQuote{Rate: 6.7055, Date: "2026-12-19", Source: app.FXSourceCFETS}, nil
	}
	refReq := httptest.NewRequest(http.MethodPost, "/index.php?action=refresh_fx_rate", nil)
	refReq.RemoteAddr = "203.0.113.88:1234"
	refRec := httptest.NewRecorder()
	s.refreshFXRate(refRec, refReq)
	if refRec.Code != http.StatusOK {
		t.Fatalf("refreshFXRate failed: %d %s", refRec.Code, refRec.Body.String())
	}
	if st.GetSetting("auto_rate", "") != "1" {
		t.Fatalf("refreshFXRate did not promote legacy auto_rate to 1, got %q", st.GetSetting("auto_rate", ""))
	}
	if gotBudget < 19*time.Second {
		t.Fatalf("refreshFXRate timeout budget = %v, want >= 19s (22s configured)", gotBudget)
	}

	// 4. Unrelated Insights save when auto_rate is already "1" with a fresh live rate must NOT
	// reset fx_try or fire an external FX fetch!
	savedTry := st.GetSetting("fx_try", "")
	fetchCalls.Store(0)
	rec = httptest.NewRecorder()
	s.saveInsights(rec, map[string]any{"auto_rate": "1", "dry_run": "1"})
	if rec.Code != http.StatusOK {
		t.Fatalf("unrelated saveInsights failed: %d %s", rec.Code, rec.Body.String())
	}
	time.Sleep(50 * time.Millisecond)
	if fetchCalls.Load() != 0 {
		t.Fatalf("unrelated saveInsights with fresh live FX triggered %d external fetches, want 0", fetchCalls.Load())
	}
	if st.GetSetting("fx_try", "") != savedTry {
		t.Fatalf("unrelated saveInsights reset fx_try from %q to %q", savedTry, st.GetSetting("fx_try", ""))
	}

	// 5. Transitioning auto_rate from disabled -> enabled MUST trigger async FX refresh with >=20s timeout.
	rec = httptest.NewRecorder()
	s.saveInsights(rec, map[string]any{"auto_rate": "0"})
	if rec.Code != http.StatusOK {
		t.Fatalf("disable auto_rate failed: %d", rec.Code)
	}
	done := make(chan time.Duration, 1)
	s.FXFetcher = func(ctx context.Context, now time.Time) (app.FXQuote, error) {
		dl, _ := ctx.Deadline()
		done <- time.Until(dl)
		return app.FXQuote{Rate: 6.7099, Date: "2026-12-19", Source: app.FXSourceECB}, nil
	}
	rec = httptest.NewRecorder()
	s.saveInsights(rec, map[string]any{"auto_rate": "1"})
	if rec.Code != http.StatusOK {
		t.Fatalf("re-enable auto_rate failed: %d", rec.Code)
	}
	select {
	case asyncBudget := <-done:
		if asyncBudget < 19*time.Second {
			t.Fatalf("triggerAsyncFXRefresh timeout = %v, want >= 19s (22s configured)", asyncBudget)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for async FX refresh on disabled->enabled transition")
	}
	waitUntil := time.Now().Add(2 * time.Second)
	for s.fxRefreshInFlight.Load() && time.Now().Before(waitUntil) {
		time.Sleep(5 * time.Millisecond)
	}
}
