package worker

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/notify"
	"github.com/clawpai/CDT-ecs/internal/store"
)

func TestAlertStormCoalescingAndSemanticDedup(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	var mu sync.Mutex
	var received []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		received = append(received, strings.TrimSpace(stringValue(body["title"])+"|"+stringValue(body["text"])))
		mu.Unlock()
		w.WriteHeader(200)
	}))
	defer srv.Close()

	_ = st.SetSettings(map[string]string{
		"notify_wh_enabled":     "1",
		"notify_wh_url":         srv.URL,
		"alert_dedup_seconds":   "120",
		"alert_storm_threshold": "3",
	})
	w := Worker{Store: st, AsyncNotifications: true}

	// Semantic dedup: duplicate identical event within 120s should only enqueue once.
	evDup := notify.Event{Title: "实例状态变化", Summary: "A 已开机", AccountID: "acc-1", Text: "开机"}
	if err := w.Dispatch(t.Context(), evDup); err != nil {
		t.Fatal(err)
	}
	if err := w.Dispatch(t.Context(), evDup); err != nil {
		t.Fatal(err)
	}
	// Enqueue 2 more distinct events (one critical, one normal) -> total 3 due jobs for webhook.
	_ = w.Dispatch(t.Context(), notify.Event{Title: "常规通知", Summary: "日志备份完成", AccountID: "acc-2", Text: "backup ok"})
	_ = w.Dispatch(t.Context(), notify.Event{Title: "预算硬熔断触发", Summary: "acc-3 达到红线", AccountID: "acc-3", Text: "critical breaker"})

	var pending int
	_ = st.DB.QueryRow("SELECT COUNT(*) FROM deliveries WHERE done=0").Scan(&pending)
	if pending != 3 {
		t.Fatalf("expected 3 deduplicated queued deliveries, got %d", pending)
	}

	cfg := notify.ConfigFromSettings(st.Settings(), st.OpenSecret)
	w.flush(t.Context(), "", targets(cfg, ""))

	mu.Lock()
	defer mu.Unlock()
	if len(received) != 1 {
		t.Fatalf("expected 3 queued alerts to coalesce into 1 digest, got %d payloads: %v", len(received), received)
	}
	if !strings.Contains(received[0], "【告警汇总】") {
		t.Fatalf("expected digest title, got %q", received[0])
	}
	// Critical alert must appear before normal alerts in the digest.
	critIdx := strings.Index(received[0], "预算硬熔断触发")
	normIdx := strings.Index(received[0], "常规通知")
	if critIdx < 0 || normIdx < 0 || critIdx > normIdx {
		t.Fatalf("expected critical alert sorted first, got %q", received[0])
	}
}

func TestMultiSlotHealthFailExclusionAndProtoValidation(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	w := Worker{Store: st}
	now := time.Now()

	w.markHealthFailedAccount(10, 101, now)
	w.markHealthFailedAccount(10, 102, now)
	failed := w.healthFailedAccountIDs(10, now)
	if len(failed) != 2 || failed[101] == 0 || failed[102] == 0 {
		t.Fatalf("expected both 101 and 102 excluded, got %+v", failed)
	}
	w.clearHealthFailedAccount(10, 101)
	failed = w.healthFailedAccountIDs(10, now)
	if len(failed) != 1 || failed[102] == 0 {
		t.Fatalf("expected only 102 excluded after clearing 101, got %+v", failed)
	}

	if _, err := probeEndpoint(t.Context(), "1.1.1.1", app.RotationHealthCheck{Protocol: "gopher", Port: 80}); err == nil {
		t.Fatal("expected unsupported protocol to be rejected")
	}
}

func TestSimulateBudgetRotationDryRun(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	w := Worker{Store: st}
	now := time.Date(2026, 6, 15, 10, 0, 0, 0, app.BeijingLocation)
	cycle := now.Format("2006-01")

	m1 := app.Account{ID: 1, AccessKeyID: "AK1", SiteType: "international", InstanceID: "i-1", Remark: "Acc1"}
	m2 := app.Account{ID: 2, AccessKeyID: "AK2", SiteType: "international", InstanceID: "i-2", Remark: "Acc2"}
	_ = st.SetSharedBillingCache(app.BillingScopeKey("AK1", "international"), "bill_overview", cycle, map[string]any{"monthly_cost": 0.30, "currency": "USD"})
	_ = st.SetSharedBillingCache(app.BillingScopeKey("AK2", "international"), "bill_overview", cycle, map[string]any{"monthly_cost": 0.00, "currency": "USD"})

	rg := app.RotationGroup{
		ID:   1,
		Name: "USD Relay",
		Mode: "budget",
		Plan: app.RotationPlan{BudgetLimit: 0.42, BudgetCurrency: "USD"},
	}
	res := w.SimulateBudgetRotation(t.Context(), rg, []app.Account{m1, m2}, now)
	if res == nil || len(res.Steps) != 2 {
		t.Fatalf("expected 2 relay steps, got %+v", res)
	}
	if res.Currency != "USD" || !res.CoversFullMonth {
		t.Fatalf("expected USD budget to cover full month, got %+v", res)
	}
}

func TestSimulateBudgetRotationUsesSingleNodeMedianBurnNotSum(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	w := Worker{Store: st}
	// Mid-month (Dec 19): 3 international accounts each ran concurrently at ~$0.02/day ($0.36 each).
	// Prior buggy code summed $1.08 / 19 = $0.0568/day (3x overcount) and predicted only ~3 days / 1 day per leg.
	// Single-node median burn should be ~$0.0195/day; full-month 3×$0.42=$1.26 covers >60 days!
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, app.BeijingLocation)
	cycle := now.Format("2006-01")

	m1 := app.Account{ID: 1, AccessKeyID: "AK1", SiteType: "international", InstanceID: "i-1", Remark: "Acc1"}
	m2 := app.Account{ID: 2, AccessKeyID: "AK2", SiteType: "international", InstanceID: "i-2", Remark: "Acc2"}
	m3 := app.Account{ID: 3, AccessKeyID: "AK3", SiteType: "international", InstanceID: "i-3", Remark: "Acc3"}
	_ = st.SetSharedBillingCache(app.BillingScopeKey("AK1", "international"), "bill_overview", cycle, map[string]any{"monthly_cost": 0.36, "currency": "USD"})
	_ = st.SetSharedBillingCache(app.BillingScopeKey("AK2", "international"), "bill_overview", cycle, map[string]any{"monthly_cost": 0.36, "currency": "USD"})
	_ = st.SetSharedBillingCache(app.BillingScopeKey("AK3", "international"), "bill_overview", cycle, map[string]any{"monthly_cost": 1.80, "currency": "USD"}) // outlier prior spend

	rg := app.RotationGroup{
		ID:   2,
		Name: "3-Node USD Relay",
		Mode: "budget",
		Plan: app.RotationPlan{BudgetLimit: 0.42, BudgetCurrency: "USD"},
	}
	res := w.SimulateBudgetRotation(t.Context(), rg, []app.Account{m1, m2, m3}, now)
	if res == nil || len(res.Steps) != 3 {
		t.Fatalf("expected 3 relay steps, got %+v", res)
	}
	if res.EstimatedDailyBurn > 0.03 {
		t.Fatalf("expected median single-node daily burn (~0.0195), got inflated %.4f (must not sum 3 accounts or let outlier blow up estimate)", res.EstimatedDailyBurn)
	}
	if res.FullMonthDays < 30 {
		t.Fatalf("expected FullMonthDays >= 30 for next-month full budget, got %.1f (%s)", res.FullMonthDays, res.Summary)
	}
}

func TestReconcileSGTempRulesAutoRevokesExpired(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	var revokedID string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("Action") == "RevokeSecurityGroup" {
			revokedID = q.Get("SecurityGroupRuleId.1")
			_, _ = w.Write([]byte(`{"RequestId":"req-rev"}`))
			return
		}
		_, _ = w.Write([]byte(`{"RequestId":"ok"}`))
	}))
	defer srv.Close()

	acc := app.Account{
		ID:              1,
		AccessKeyID:     "AK",
		AccessKeySecret: "SK",
		RegionID:        "cn-hongkong",
		InstanceID:      "i-sg1",
		SecurityGroupID: "sg-1",
	}
	now := time.Now()
	savedID, err := st.AddSGTempRule(app.SGTempRule{
		AccountID:       1,
		RegionID:        "cn-hongkong",
		SecurityGroupID: "sg-1",
		RuleID:          "sgr-expired-1",
		Direction:       "ingress",
		IPProtocol:      "tcp",
		PortRange:       "22/22",
		CIDR:            "203.0.113.10/32",
		ExpiresAt:       now.Unix() - 10,
	})
	if err != nil || savedID <= 0 {
		t.Fatalf("AddSGTempRule failed: %v", err)
	}

	svc := cloud.NewRPCService("AK", "SK", "cn-hongkong")
	svc.ECS.Endpoint = srv.URL + "/"
	svc.ECS.HTTPClient = srv.Client()
	w := Worker{Store: st, Cloud: svc}
	w.reconcileSGTempRules(t.Context(), []app.Account{acc}, now)

	if revokedID != "sgr-expired-1" {
		t.Fatalf("expected sgr-expired-1 to be revoked, got %q", revokedID)
	}
	remaining, _ := st.ListSGTempRules(1)
	if len(remaining) != 0 {
		t.Fatalf("expected expired SG temp rule deleted from store, got %d", len(remaining))
	}
}

func TestSaveCostDaySpikeAttribution(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var gotText string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotText = stringValue(body["text"])
		w.WriteHeader(200)
	}))
	defer srv.Close()

	_ = st.SetSettings(map[string]string{
		"notify_wh_enabled": "1",
		"notify_wh_url":     srv.URL,
		"cost_alerts":       "1",
		"bill_spike_pct":    "200",
	})
	now := app.BillingNow(time.Now())
	for d := 4; d >= 1; d-- {
		day := now.AddDate(0, 0, -d).Format("2006-01-02")
		_, _ = st.DB.Exec("INSERT INTO cost_days VALUES(?,?,?,?,?,?)", day, "own1", "USD", 0.10, `{"ECS 计算":0.10}`, now.Unix())
	}
	w := Worker{Store: st}
	today := now.Format("2006-01-02")
	err = w.SaveCostDay(context.Background(), today, "own1", []cloud.BillingDetail{
		{Date: today, ProductCode: "ecs", Currency: "USD", Amount: 0.10},
		{Date: today, ProductCode: "eip", Currency: "USD", Amount: 0.40},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(gotText, "主要构成") {
		t.Fatalf("expected spike alert with top product attribution, got %q", gotText)
	}
}
