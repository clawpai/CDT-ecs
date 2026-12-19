package worker

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/store"
)

type budgetTestCloud struct {
	fakeCloud
	mu       sync.Mutex
	bills    map[string]*cloud.BillOverviewSummary
	stopped  []string
	started  []string
	billErr  map[string]error
	statuses map[string]string
}

func (c *budgetTestCloud) GetAccountBalance(_ context.Context, _ string) (float64, string, error) {
	return 10, "USD", nil
}

func (c *budgetTestCloud) GetBillOverview(ctx context.Context, site, cycle string) (float64, string, error) {
	s, err := c.GetBillOverviewSummary(ctx, site, cycle)
	if err != nil {
		return 0, "", err
	}
	return s.PretaxAmount, s.Currency, nil
}

func (c *budgetTestCloud) GetBillOverviewSummary(_ context.Context, _ string, _ string) (*cloud.BillOverviewSummary, error) {
	return nil, fmt.Errorf("use keyed client")
}

type keyedBudgetCloud struct {
	fakeCloud
	parent *budgetTestCloud
	ak     string
}

func (k *keyedBudgetCloud) GetAccountBalance(ctx context.Context, site string) (float64, string, error) {
	return k.parent.GetAccountBalance(ctx, site)
}

func (k *keyedBudgetCloud) GetBillOverview(ctx context.Context, site, cycle string) (float64, string, error) {
	s, err := k.GetBillOverviewSummary(ctx, site, cycle)
	if err != nil {
		return 0, "", err
	}
	return s.PretaxAmount, s.Currency, nil
}

func (k *keyedBudgetCloud) GetBillOverviewSummary(_ context.Context, _ string, _ string) (*cloud.BillOverviewSummary, error) {
	k.parent.mu.Lock()
	defer k.parent.mu.Unlock()
	if err := k.parent.billErr[k.ak]; err != nil {
		return nil, err
	}
	if b, ok := k.parent.bills[k.ak]; ok {
		cp := *b
		return &cp, nil
	}
	return &cloud.BillOverviewSummary{Currency: "USD", PretaxAmount: 0}, nil
}

func (k *keyedBudgetCloud) DescribeInstance(_ context.Context, _ string, id string) (*cloud.Instance, error) {
	k.parent.mu.Lock()
	defer k.parent.mu.Unlock()
	st := k.parent.statuses[id]
	if st == "" {
		st = "Running"
	}
	return &cloud.Instance{ID: id, Status: st, PublicIP: "198.51.100.1"}, nil
}

func (k *keyedBudgetCloud) StartInstance(_ context.Context, _ string, id string) error {
	k.parent.mu.Lock()
	defer k.parent.mu.Unlock()
	k.parent.started = append(k.parent.started, id)
	k.parent.statuses[id] = "Running"
	return nil
}

func (k *keyedBudgetCloud) StopInstance(_ context.Context, _ string, id string, _ string) error {
	k.parent.mu.Lock()
	defer k.parent.mu.Unlock()
	k.parent.stopped = append(k.parent.stopped, id)
	k.parent.statuses[id] = "Stopped"
	return nil
}

func (k *keyedBudgetCloud) GetTraffic(ctx context.Context, r string) (float64, error) {
	return 10, nil
}
func (k *keyedBudgetCloud) GetInstanceTraffic(ctx context.Context, r, id, ip string, s, e int64) (float64, int, error) {
	return 10 * 1024 * 1024 * 1024, 1, nil
}
func (k *keyedBudgetCloud) GetBilling(ctx context.Context, site, id, cycle string) (float64, float64, string, error) {
	s, err := k.GetBillOverviewSummary(ctx, site, cycle)
	if err != nil {
		return 0, 0, "", err
	}
	return 10, s.PretaxAmount, s.Currency, nil
}

func TestBudgetRotationRelayFailSafeExhaustedAndMonthlyReset(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "budget.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	_ = st.SaveGroups([]app.AccountGroup{
		{GroupKey: "g1", AccessKeyID: "ak1", AccessKeySecret: "sk1", RegionID: "cn-hongkong", SiteType: "international", MaxTraffic: 200, Remark: "号1"},
		{GroupKey: "g2", AccessKeyID: "ak2", AccessKeySecret: "sk2", RegionID: "cn-hongkong", SiteType: "international", MaxTraffic: 200, Remark: "号2"},
	})
	_ = st.UpsertAccount(app.Account{AccessKeyID: "ak1", AccessKeySecret: "sk1", GroupKey: "g1", RegionID: "cn-hongkong", SiteType: "international", InstanceID: "i-1", InstanceName: "hk-1", PublicIP: "198.51.100.11", InstanceStatus: "Running", MaxTraffic: 200, PreferredStopMode: "StopCharging"})
	_ = st.UpsertAccount(app.Account{AccessKeyID: "ak2", AccessKeySecret: "sk2", GroupKey: "g2", RegionID: "cn-hongkong", SiteType: "international", InstanceID: "i-2", InstanceName: "hk-2", PublicIP: "198.51.100.12", InstanceStatus: "Stopped", MaxTraffic: 200, PreferredStopMode: "StopCharging"})
	accs, _ := st.LoadAccounts(false)
	id1, id2 := accs[0].ID, accs[1].ID

	incUnposted := false
	rg, err := st.SaveRotationGroup(app.RotationGroup{
		Name:    "国际站0.5控费池",
		Mode:    "budget",
		Enabled: true,
		Plan: app.RotationPlan{
			BudgetLimit:           0.42,
			BudgetCurrency:        "USD",
			BudgetStrategy:        "relay",
			BudgetIncludeUnposted: &incUnposted,
			BudgetExhaustedAction: "stop_all",
		},
		Members: []app.RotationMember{
			{AccountID: id1, Priority: 1, OffAction: "stop"},
			{AccountID: id2, Priority: 2, OffAction: "stop"},
		},
	})
	if err != nil {
		t.Fatalf("save budget rotation group: %v", err)
	}
	_ = st.UpdateRotationActive(rg.ID, id1, "init", time.Now())

	bc := &budgetTestCloud{
		bills: map[string]*cloud.BillOverviewSummary{
			"ak1": {Currency: "USD", PretaxAmount: 0.43, RoundDownDiscount: -0.002, OutstandingAmount: 0.43},
			"ak2": {Currency: "USD", PretaxAmount: 0.05, RoundDownDiscount: -0.001, OutstandingAmount: 0.05},
		},
		billErr:  map[string]error{},
		statuses: map[string]string{"i-1": "Running", "i-2": "Stopped"},
	}
	w := &Worker{
		Store: st,
		CloudFactory: func(g app.AccountGroup) cloud.Client {
			return &keyedBudgetCloud{parent: bc, ak: g.AccessKeyID}
		},
	}

	nowDec := time.Date(2026, 12, 15, 12, 0, 0, 0, app.BeijingLocation)
	rgFresh, _ := st.GetRotationGroup(rg.ID)
	accs, _ = st.LoadAccounts(false)
	accMap := map[int64]app.Account{accs[0].ID: accs[0], accs[1].ID: accs[1]}

	// 1. Relay switchover: ak1 hit 0.43 >= 0.42 -> starts i-2, stops i-1!
	msg, err := w.reconcileOneRotationWithOptions(context.Background(), *rgFresh, accMap, nowDec, 95, "StopCharging", false, true)
	if err != nil {
		t.Fatalf("reconcile budget relay failed: %v", err)
	}
	if !strings.Contains(msg, "平滑接力") {
		t.Fatalf("expected relay switchover message, got: %s", msg)
	}
	rgAfter, _ := st.GetRotationGroup(rg.ID)
	if rgAfter.ActiveAccountID != id2 {
		t.Fatalf("expected active=%d, got %d", id2, rgAfter.ActiveAccountID)
	}
	if len(bc.started) != 1 || bc.started[0] != "i-2" {
		t.Fatalf("expected i-2 started, got %v", bc.started)
	}
	if len(bc.stopped) != 1 || bc.stopped[0] != "i-1" {
		t.Fatalf("expected i-1 stopped, got %v", bc.stopped)
	}

	// 2. All exhausted -> stop_all stops i-2 and marks phase=budget_exhausted.
	bc.bills["ak2"].PretaxAmount = 0.45
	accs, _ = st.LoadAccounts(false)
	accMap = map[int64]app.Account{accs[0].ID: accs[0], accs[1].ID: accs[1]}
	accMap[id2] = func(a app.Account) app.Account { a.InstanceStatus = "Running"; return a }(accMap[id2])
	msg, err = w.reconcileOneRotationWithOptions(context.Background(), *rgAfter, accMap, nowDec.Add(time.Hour), 95, "StopCharging", false, true)
	if err != nil {
		t.Fatalf("all exhausted reconcile failed: %v", err)
	}
	if !strings.Contains(msg, "全组成员均已触达单号月费红线") {
		t.Fatalf("expected all-exhausted stop message, got: %s", msg)
	}
	rgExh, _ := st.GetRotationGroup(rg.ID)
	if rgExh.Phase != "budget_exhausted" || rgExh.ActiveAccountID != 0 {
		t.Fatalf("expected phase=budget_exhausted active=0, got phase=%s active=%d", rgExh.Phase, rgExh.ActiveAccountID)
	}

	// 3. Monthly auto-reset on Jan 1 Beijing time: instances have converged to Stopped & bills reset to 0.00 -> resumes cleanly!
	_ = st.SetInstanceStatus(id1, "Stopped")
	_ = st.SetInstanceStatus(id2, "Stopped")
	bc.bills["ak1"].PretaxAmount = 0.00
	bc.bills["ak2"].PretaxAmount = 0.00
	nowJan := time.Date(2027, 1, 1, 1, 0, 0, 0, app.BeijingLocation)
	accs, _ = st.LoadAccounts(false)
	accMap = map[int64]app.Account{accs[0].ID: accs[0], accs[1].ID: accs[1]}
	msg, err = w.reconcileOneRotationWithOptions(context.Background(), *rgExh, accMap, nowJan, 95, "StopCharging", false, true)
	if err != nil {
		t.Fatalf("jan 1 reset failed: %v", err)
	}
	rgJan, _ := st.GetRotationGroup(rg.ID)
	if rgJan.Phase != "normal" || rgJan.ActiveAccountID == 0 {
		t.Fatalf("expected auto-recovery on Jan 1, got phase=%s active=%d msg=%s", rgJan.Phase, rgJan.ActiveAccountID, msg)
	}
}

func TestQuietHoursDefersRoutineButNeverCriticalAlerts(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "quiet.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SetSettings(map[string]string{
		"quiet_hours_enabled": "1",
		"quiet_hours_start":   "23:00",
		"quiet_hours_end":     "08:00",
	})
	w := &Worker{Store: st}
	midnight := time.Date(2026, 12, 19, 2, 30, 0, 0, app.BeijingLocation)

	if until, deferred := w.quietHoursDeferredUntil("编排组切换通知", midnight); !deferred || until <= midnight.Unix() {
		t.Fatalf("expected routine shift notice deferred during quiet hours, got deferred=%v until=%d", deferred, until)
	}
	for _, crit := range []string{"月费预算全员达额停机", "流量熔断已停机", "业务探活异常告警", "抢占式实例回收预警"} {
		if _, deferred := w.quietHoursDeferredUntil(crit, midnight); deferred {
			t.Fatalf("critical alert %q must bypass quiet hours", crit)
		}
	}
}

type spotFallbackCloud struct {
	fakeCloud
	tried []string
}

func (c *spotFallbackCloud) DescribeZones(context.Context, string) ([]map[string]any, error) {
	return []map[string]any{{"ZoneId": "cn-hongkong-b"}}, nil
}
func (c *spotFallbackCloud) PrepareNetwork(context.Context, string, string, string, string) (string, string, string, error) {
	return "vpc-1", "vsw-1", "sg-1", nil
}
func (c *spotFallbackCloud) RunInstances(_ context.Context, req cloud.RunRequest) (cloud.RunResult, error) {
	c.tried = append(c.tried, req.InstanceType)
	if req.InstanceType == "ecs.primary" {
		return cloud.RunResult{}, fmt.Errorf("OperationDenied.NoStock")
	}
	return cloud.RunResult{InstanceID: "i-rebuilt-fb", PublicIP: "203.0.113.21"}, nil
}

func TestSpotRebuildFallsBackToSecondaryInstanceType(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "spotfb.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SaveGroups([]app.AccountGroup{{GroupKey: "g1", AccessKeyID: "ak1", AccessKeySecret: "sk1", RegionID: "cn-hongkong", SiteType: "international", MaxTraffic: 200}})
	tpl, err := st.SaveSpotTemplate(app.SpotTemplate{
		GroupKey:              "g1",
		Enabled:               true,
		RegionID:              "cn-hongkong",
		InstanceType:          "ecs.primary",
		FallbackInstanceTypes: []string{"ecs.backup1", "ecs.backup2"},
		ImageID:               "img-debian12",
		PublicIPMode:          "ecs_public_ip",
		Bandwidth:             100,
	})
	if err != nil {
		t.Fatalf("save spot template: %v", err)
	}
	fc := &spotFallbackCloud{}
	w := &Worker{Store: st, Cloud: fc}
	job := &store.Job{JobID: "spot-fb-test", Payload: fmt.Sprintf(`{"templateId":%d,"manual":true}`, tpl.ID)}
	if err := w.rebuildSpot(context.Background(), job); err != nil {
		t.Fatalf("rebuildSpot should succeed via fallback spec: %v", err)
	}
	if len(fc.tried) != 2 || fc.tried[0] != "ecs.primary" || fc.tried[1] != "ecs.backup1" {
		t.Fatalf("expected primary then backup1 tried, got %v", fc.tried)
	}
}

func TestBudgetFailSafeNeverRestartsExhaustedGroupWhenBSSDown(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "failsafe.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SaveGroups([]app.AccountGroup{
		{GroupKey: "g1", AccessKeyID: "ak1", AccessKeySecret: "sk1", RegionID: "cn-hongkong", SiteType: "international", MaxTraffic: 200},
		{GroupKey: "g2", AccessKeyID: "ak2", AccessKeySecret: "sk2", RegionID: "cn-hongkong", SiteType: "international", MaxTraffic: 200},
	})
	_ = st.UpsertAccount(app.Account{AccessKeyID: "ak1", AccessKeySecret: "sk1", GroupKey: "g1", RegionID: "cn-hongkong", SiteType: "international", InstanceID: "i-1", InstanceName: "n1", PublicIP: "198.51.100.11", InstanceStatus: "Stopped", MaxTraffic: 200})
	_ = st.UpsertAccount(app.Account{AccessKeyID: "ak2", AccessKeySecret: "sk2", GroupKey: "g2", RegionID: "cn-hongkong", SiteType: "international", InstanceID: "i-2", InstanceName: "n2", PublicIP: "198.51.100.12", InstanceStatus: "Stopped", MaxTraffic: 200})
	accs, _ := st.LoadAccounts(false)
	inc := false
	rg, err := st.SaveRotationGroup(app.RotationGroup{
		Name: "failsafe", Mode: "budget", Enabled: true,
		Plan:    app.RotationPlan{BudgetLimit: 0.42, BudgetCurrency: "USD", BudgetStrategy: "relay", BudgetIncludeUnposted: &inc, BudgetExhaustedAction: "stop_all"},
		Members: []app.RotationMember{{AccountID: accs[0].ID, Priority: 1, OffAction: "stop"}, {AccountID: accs[1].ID, Priority: 2, OffAction: "stop"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = st.UpdateRotationRuntimeMeta(rg.ID, 0, 0, "budget_exhausted")

	bc := &budgetTestCloud{
		bills:    map[string]*cloud.BillOverviewSummary{},
		billErr:  map[string]error{"ak1": fmt.Errorf("bss down"), "ak2": fmt.Errorf("bss down")},
		statuses: map[string]string{"i-1": "Stopped", "i-2": "Stopped"},
	}
	w := &Worker{
		Store:        st,
		CloudFactory: func(g app.AccountGroup) cloud.Client { return &keyedBudgetCloud{parent: bc, ak: g.AccessKeyID} },
	}
	rgFresh, _ := st.GetRotationGroup(rg.ID)
	accMap := map[int64]app.Account{accs[0].ID: accs[0], accs[1].ID: accs[1]}
	msg, err := w.reconcileOneRotationWithOptions(context.Background(), *rgFresh, accMap, time.Date(2026, 12, 18, 10, 0, 0, 0, app.BeijingLocation), 95, "StopCharging", false, true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(bc.started) != 0 {
		t.Fatalf("Fail-Safe violated! Exhausted group restarted instance when BSS down: started=%v msg=%s", bc.started, msg)
	}
	after, _ := st.GetRotationGroup(rg.ID)
	if after.Phase != "budget_exhausted" || after.ActiveAccountID != 0 {
		t.Fatalf("expected phase=budget_exhausted preserved, got phase=%s active=%d", after.Phase, after.ActiveAccountID)
	}
}

type spotNetCleanupCloud struct {
	fakeCloud
	prepared []string
	cleaned  []string
}

func (c *spotNetCleanupCloud) DescribeZones(context.Context, string) ([]map[string]any, error) {
	return []map[string]any{{"ZoneId": "zone-a"}, {"ZoneId": "zone-b"}}, nil
}
func (c *spotNetCleanupCloud) PrepareNetwork(_ context.Context, _, _, zoneID, _ string) (string, string, string, error) {
	c.prepared = append(c.prepared, zoneID)
	return "vpc-" + zoneID, "vsw-" + zoneID, "sg-" + zoneID, nil
}
func (c *spotNetCleanupCloud) CleanupNetwork(_ context.Context, _, vpcID, _, _ string) error {
	c.cleaned = append(c.cleaned, vpcID)
	return nil
}
func (c *spotNetCleanupCloud) RunInstances(_ context.Context, req cloud.RunRequest) (cloud.RunResult, error) {
	if req.ZoneID == "zone-b" && req.InstanceType == "ecs.backup1" {
		return cloud.RunResult{InstanceID: "i-ok", PublicIP: "203.0.113.22"}, nil
	}
	return cloud.RunResult{}, fmt.Errorf("NoStock")
}

func TestSpotRebuildReusesNetworkPerZoneAndCleansUpUnusedNetworks(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "spotnet.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SaveGroups([]app.AccountGroup{{GroupKey: "g1", AccessKeyID: "ak1", AccessKeySecret: "sk1", RegionID: "cn-hongkong", SiteType: "international", MaxTraffic: 200}})
	tpl, err := st.SaveSpotTemplate(app.SpotTemplate{
		GroupKey: "g1", Enabled: true, RegionID: "cn-hongkong", InstanceType: "ecs.primary",
		FallbackInstanceTypes: []string{"ecs.backup1"}, ImageID: "img-debian12", PublicIPMode: "ecs_public_ip", Bandwidth: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	fc := &spotNetCleanupCloud{}
	w := &Worker{Store: st, Cloud: fc}
	job := &store.Job{JobID: "spot-net-test", Payload: fmt.Sprintf(`{"templateId":%d,"manual":true}`, tpl.ID)}
	if err := w.rebuildSpot(context.Background(), job); err != nil {
		t.Fatalf("rebuildSpot failed: %v", err)
	}
	// zone-a and zone-b should each be prepared only ONCE despite 2 instance types tried per zone!
	if len(fc.prepared) != 2 {
		t.Fatalf("expected 2 prepared networks (1 per zone, reused across specs), got %d: %v", len(fc.prepared), fc.prepared)
	}
	// zone-a network was unused and MUST be cleaned up, while winning zone-b is kept.
	if len(fc.cleaned) != 1 || fc.cleaned[0] != "vpc-zone-a" {
		t.Fatalf("expected unused vpc-zone-a cleaned up, got %v", fc.cleaned)
	}
}

func TestEstimateUnpostedCostFreshObservationUsesFloor(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "obs.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	w := &Worker{Store: st}
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, app.BeijingLocation)
	w.recordBillObservation("ak1|international", "2026-12", 0.25, now)
	// elapsed == 0 -> must clamp to 0.25h floor (dailyBurn=0.24 -> hourly=0.01 -> 0.0025), NOT 1.5h (0.015)!
	est := EstimateUnpostedCost(st, "ak1|international", "2026-12", 0.24, true, now)
	if est > 0.003 || est < 0.002 {
		t.Fatalf("expected fresh observation floor ~0.0025, got %.6f", est)
	}
}

func TestHandoffConflictIgnoresDisabledMembers(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "conflict.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SaveGroups([]app.AccountGroup{
		{GroupKey: "g1", AccessKeyID: "ak1", AccessKeySecret: "sk1", RegionID: "cn-hongkong", SiteType: "international", MaxTraffic: 200},
		{GroupKey: "g2", AccessKeyID: "ak2", AccessKeySecret: "sk2", RegionID: "cn-hongkong", SiteType: "international", MaxTraffic: 200},
	})
	_ = st.UpsertAccount(app.Account{AccessKeyID: "ak1", AccessKeySecret: "sk1", GroupKey: "g1", RegionID: "cn-hongkong", SiteType: "international", InstanceID: "i-1", InstanceStatus: "Running", MaxTraffic: 200})
	_ = st.UpsertAccount(app.Account{AccessKeyID: "ak2", AccessKeySecret: "sk2", GroupKey: "g2", RegionID: "cn-hongkong", SiteType: "international", InstanceID: "i-2", InstanceStatus: "Running", MaxTraffic: 200})
	accs, _ := st.LoadAccounts(false)
	rg1, err := st.SaveRotationGroup(app.RotationGroup{
		Name: "A", Mode: "failover", Enabled: true,
		Members: []app.RotationMember{{AccountID: accs[0].ID, Priority: 1, Disabled: true}, {AccountID: accs[1].ID, Priority: 2}},
	})
	if err != nil {
		t.Fatal(err)
	}
	rg2, err := st.SaveRotationGroup(app.RotationGroup{
		Name: "B", Mode: "failover", Enabled: true,
		Members: []app.RotationMember{{AccountID: accs[0].ID, Priority: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	w := &Worker{Store: st}
	if err := w.conflict(*rg1); err != nil {
		t.Fatalf("disabled member in rg1 must not trigger conflict: %v", err)
	}
	if err := w.conflict(*rg2); err != nil {
		t.Fatalf("active member in rg2 must not conflict with disabled member in rg1: %v", err)
	}
}

func TestBudgetPartialBSSOutageNeverKillsHealthyActiveNode(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "partialbss.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SaveGroups([]app.AccountGroup{
		{GroupKey: "g1", AccessKeyID: "ak1", AccessKeySecret: "sk1", RegionID: "cn-hongkong", SiteType: "international", MaxTraffic: 200},
		{GroupKey: "g2", AccessKeyID: "ak2", AccessKeySecret: "sk2", RegionID: "cn-hongkong", SiteType: "international", MaxTraffic: 200},
	})
	_ = st.UpsertAccount(app.Account{AccessKeyID: "ak1", AccessKeySecret: "sk1", GroupKey: "g1", RegionID: "cn-hongkong", SiteType: "international", InstanceID: "i-active", InstanceName: "active-node", PublicIP: "198.51.100.11", InstanceStatus: "Running", MaxTraffic: 200})
	_ = st.UpsertAccount(app.Account{AccessKeyID: "ak2", AccessKeySecret: "sk2", GroupKey: "g2", RegionID: "cn-hongkong", SiteType: "international", InstanceID: "i-spent", InstanceName: "spent-node", PublicIP: "198.51.100.12", InstanceStatus: "Stopped", MaxTraffic: 200})
	accs, _ := st.LoadAccounts(false)
	inc := false
	rg, err := st.SaveRotationGroup(app.RotationGroup{
		Name: "partial-bss", Mode: "budget", Enabled: true,
		Plan:    app.RotationPlan{BudgetLimit: 0.42, BudgetCurrency: "USD", BudgetStrategy: "relay", BudgetIncludeUnposted: &inc, BudgetExhaustedAction: "stop_all"},
		Members: []app.RotationMember{{AccountID: accs[0].ID, Priority: 1, OffAction: "stop"}, {AccountID: accs[1].ID, Priority: 2, OffAction: "stop"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = st.UpdateRotationActive(rg.ID, accs[0].ID, "serving", time.Now())

	// Node 2 (ak2) is already exhausted ($0.45), while active Node 1 (ak1) has a transient BSS outage.
	bc := &budgetTestCloud{
		bills:    map[string]*cloud.BillOverviewSummary{"ak2": {Currency: "USD", PretaxAmount: 0.45}},
		billErr:  map[string]error{"ak1": fmt.Errorf("bss timeout")},
		statuses: map[string]string{"i-active": "Running", "i-spent": "Stopped"},
	}
	w := &Worker{
		Store:        st,
		CloudFactory: func(g app.AccountGroup) cloud.Client { return &keyedBudgetCloud{parent: bc, ak: g.AccessKeyID} },
	}
	rgFresh, _ := st.GetRotationGroup(rg.ID)
	accMap := map[int64]app.Account{accs[0].ID: accs[0], accs[1].ID: accs[1]}
	msg, err := w.reconcileOneRotationWithOptions(context.Background(), *rgFresh, accMap, time.Date(2026, 12, 18, 12, 0, 0, 0, app.BeijingLocation), 95, "StopCharging", false, true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(bc.stopped) != 0 {
		t.Fatalf("partial BSS outage MUST NOT stop healthy active node! stopped=%v msg=%s", bc.stopped, msg)
	}
	after, _ := st.GetRotationGroup(rg.ID)
	if after.Phase == "budget_exhausted" || after.ActiveAccountID != accs[0].ID {
		t.Fatalf("expected active node preserved without budget_exhausted, got phase=%s active=%d msg=%s", after.Phase, after.ActiveAccountID, msg)
	}
}
