package worker

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/store"
)

type compositeStopRecord struct {
	instanceID string
	mode       string
}

type compositeTestCloud struct {
	mu       sync.Mutex
	traffic  map[string]float64 // keyed by AK
	bills    map[string]*cloud.BillOverviewSummary
	billErr  map[string]error
	statuses map[string]string
	ips      map[string]string
	started  []string
	stopped  []compositeStopRecord
}

type keyedCompositeCloud struct {
	fakeCloud
	parent *compositeTestCloud
	ak     string
}

func (k *keyedCompositeCloud) GetTraffic(_ context.Context, _ string) (float64, error) {
	k.parent.mu.Lock()
	defer k.parent.mu.Unlock()
	if v, ok := k.parent.traffic[k.ak]; ok {
		return v, nil
	}
	return 0, fmt.Errorf("cdt unavailable")
}

func (k *keyedCompositeCloud) GetInstanceTraffic(_ context.Context, _, _, _ string, _, _ int64) (float64, int, error) {
	k.parent.mu.Lock()
	defer k.parent.mu.Unlock()
	if v, ok := k.parent.traffic[k.ak]; ok {
		return v * 1024 * 1024 * 1024, 1, nil
	}
	return 0, 0, fmt.Errorf("cms unavailable")
}

func (k *keyedCompositeCloud) GetAccountBalance(_ context.Context, _ string) (float64, string, error) {
	return 10, "USD", nil
}

func (k *keyedCompositeCloud) GetBillOverview(ctx context.Context, site, cycle string) (float64, string, error) {
	s, err := k.GetBillOverviewSummary(ctx, site, cycle)
	if err != nil {
		return 0, "", err
	}
	return s.PretaxAmount, s.Currency, nil
}

func (k *keyedCompositeCloud) GetBillOverviewSummary(_ context.Context, _ string, _ string) (*cloud.BillOverviewSummary, error) {
	k.parent.mu.Lock()
	defer k.parent.mu.Unlock()
	if err := k.parent.billErr[k.ak]; err != nil {
		return nil, err
	}
	if b, ok := k.parent.bills[k.ak]; ok {
		cp := *b
		return &cp, nil
	}
	return nil, fmt.Errorf("bill unavailable")
}

func (k *keyedCompositeCloud) DescribeInstance(_ context.Context, _ string, id string) (*cloud.Instance, error) {
	k.parent.mu.Lock()
	defer k.parent.mu.Unlock()
	st := k.parent.statuses[id]
	if st == "" {
		st = "Running"
	}
	ip := k.parent.ips[id]
	if ip == "" {
		ip = "198.51.100.1"
	}
	return &cloud.Instance{ID: id, Status: st, PublicIP: ip}, nil
}

func (k *keyedCompositeCloud) StartInstance(_ context.Context, _ string, id string) error {
	k.parent.mu.Lock()
	defer k.parent.mu.Unlock()
	k.parent.started = append(k.parent.started, id)
	k.parent.statuses[id] = "Running"
	return nil
}

func (k *keyedCompositeCloud) StopInstance(_ context.Context, _ string, id string, mode string) error {
	k.parent.mu.Lock()
	defer k.parent.mu.Unlock()
	k.parent.stopped = append(k.parent.stopped, compositeStopRecord{instanceID: id, mode: mode})
	k.parent.statuses[id] = "Stopped"
	return nil
}

func newCompositeFixture(t *testing.T, count int) (*store.Store, []app.Account, *compositeTestCloud, *Worker) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "composite.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	names := []string{"香港主机", "新加坡备机", "日本备机", "美西备机"}
	colors := []string{"emerald", "sky", "amber", "violet"}
	groups := make([]app.AccountGroup, 0, count)
	for i := 0; i < count; i++ {
		idx := i + 1
		groups = append(groups, app.AccountGroup{
			GroupKey:        fmt.Sprintf("g%d", idx),
			AccessKeyID:     fmt.Sprintf("ak%d", idx),
			AccessKeySecret: fmt.Sprintf("sk%d", idx),
			RegionID:        "cn-hongkong",
			SiteType:        "international",
			MaxTraffic:      200,
			Remark:          fmt.Sprintf("账号%d", idx),
			ColorTag:        colors[i%len(colors)],
		})
	}
	if err := st.SaveGroups(groups); err != nil {
		t.Fatal(err)
	}

	tc := &compositeTestCloud{
		traffic:  map[string]float64{},
		bills:    map[string]*cloud.BillOverviewSummary{},
		billErr:  map[string]error{},
		statuses: map[string]string{},
		ips:      map[string]string{},
	}

	for i := 0; i < count; i++ {
		idx := i + 1
		status := "Stopped"
		if i == 0 {
			status = "Running"
		}
		instID := fmt.Sprintf("i-%d", idx)
		ip := fmt.Sprintf("100.64.0.%d", idx)
		tc.statuses[instID] = status
		tc.ips[instID] = ip
		tc.traffic[fmt.Sprintf("ak%d", idx)] = 10
		if err := st.UpsertAccount(app.Account{
			AccessKeyID:     fmt.Sprintf("ak%d", idx),
			AccessKeySecret: fmt.Sprintf("sk%d", idx),
			GroupKey:        fmt.Sprintf("g%d", idx),
			RegionID:        "cn-hongkong",
			SiteType:        "international",
			InstanceID:      instID,
			InstanceName:    fmt.Sprintf("node-%d", idx),
			CustomName:      names[i%len(names)],
			ColorTag:        colors[i%len(colors)],
			CustomTags:      "CDT,主力池",
			PublicIP:        ip,
			InstanceStatus:  status,
			MaxTraffic:      200,
		}); err != nil {
			t.Fatal(err)
		}
	}

	accs, err := st.LoadAccounts(false)
	if err != nil || len(accs) != count {
		t.Fatalf("expected %d accounts, got %d (err=%v)", count, len(accs), err)
	}

	w := &Worker{
		Store: st,
		CloudFactory: func(g app.AccountGroup) cloud.Client {
			return &keyedCompositeCloud{parent: tc, ak: g.AccessKeyID}
		},
	}
	return st, accs, tc, w
}

func loadAccMap(t *testing.T, st *store.Store, tc *compositeTestCloud) map[int64]app.Account {
	t.Helper()
	accs, err := st.LoadAccounts(false)
	if err != nil {
		t.Fatal(err)
	}
	m := make(map[int64]app.Account, len(accs))
	tc.mu.Lock()
	defer tc.mu.Unlock()
	for _, a := range accs {
		if stCloud, ok := tc.statuses[a.InstanceID]; ok {
			a.InstanceStatus = stCloud
			_ = st.SetInstanceStatus(a.ID, stCloud)
		}
		if tr, ok := tc.traffic[a.AccessKeyID]; ok {
			a.TrafficUsed = tr
		}
		m[a.ID] = a
	}
	return m
}

func TestCompositeValidationInSaveRotationGroup(t *testing.T) {
	st, accs, _, _ := newCompositeFixture(t, 2)
	baseMembers := []app.RotationMember{
		{AccountID: accs[0].ID, Priority: 1},
		{AccountID: accs[1].ID, Priority: 2},
	}

	// 1. 0 enabled conditions must be rejected.
	if _, err := st.SaveRotationGroup(app.RotationGroup{
		Name:    "empty-conds",
		Mode:    "composite",
		Enabled: true,
		Plan:    app.RotationPlan{TriggerLogic: "or"},
		Members: baseMembers,
	}); err == nil || !strings.Contains(err.Error(), "至少需开启一项触发条件") {
		t.Fatalf("expected 0-condition validation error, got: %v", err)
	}

	// 2. Invalid logic must be rejected.
	if _, err := st.SaveRotationGroup(app.RotationGroup{
		Name:    "bad-logic",
		Mode:    "composite",
		Enabled: true,
		Plan:    app.RotationPlan{TriggerLogic: "xor", TriggerTrafficGB: 180},
		Members: baseMembers,
	}); err == nil || !strings.Contains(err.Error(), "仅支持 or") {
		t.Fatalf("expected invalid logic error, got: %v", err)
	}

	// 3. Out-of-range duration (> 744h) and NaN traffic rejected.
	if _, err := st.SaveRotationGroup(app.RotationGroup{
		Name:    "bad-duration",
		Mode:    "composite",
		Enabled: true,
		Plan:    app.RotationPlan{TriggerLogic: "or", TriggerDurationHours: 745},
		Members: baseMembers,
	}); err == nil {
		t.Fatalf("expected duration > 744h rejected")
	}
	if _, err := st.SaveRotationGroup(app.RotationGroup{
		Name:    "nan-traffic",
		Mode:    "composite",
		Enabled: true,
		Plan:    app.RotationPlan{TriggerLogic: "or", TriggerTrafficGB: math.NaN(), TriggerDurationHours: 24},
		Members: baseMembers,
	}); err == nil {
		t.Fatalf("expected NaN traffic rejected")
	}

	// 4. Invalid exhausted action rejected.
	if _, err := st.SaveRotationGroup(app.RotationGroup{
		Name:    "bad-action",
		Mode:    "composite",
		Enabled: true,
		Plan:    app.RotationPlan{TriggerTrafficGB: 180, CompositeExhaustedAction: "explode"},
		Members: baseMembers,
	}); err == nil {
		t.Fatalf("expected invalid exhausted action rejected")
	}

	// 5. Valid composite group applies defaults, truncates Note to 200 runes, and populates member display metadata.
	longNote := strings.Repeat("备", 260)
	saved, err := st.SaveRotationGroup(app.RotationGroup{
		Name:    "valid-composite",
		Mode:    "composite",
		Enabled: true,
		Plan: app.RotationPlan{
			Note:               longNote,
			TriggerTrafficGB:   180,
			TriggerBudgetLimit: 0.42,
		},
		Members: baseMembers,
	})
	if err != nil {
		t.Fatalf("expected valid composite group saved, got: %v", err)
	}
	if saved.Mode != "composite" {
		t.Fatalf("expected mode=composite, got %s", saved.Mode)
	}
	if saved.Plan.TriggerLogic != "or" || saved.Plan.CompositeExhaustedAction != "stop_all" {
		t.Fatalf("unexpected composite defaults: logic=%s action=%s", saved.Plan.TriggerLogic, saved.Plan.CompositeExhaustedAction)
	}
	if saved.Plan.BudgetRefreshMinutes != 15 || saved.Plan.BudgetIncludeUnposted == nil || !*saved.Plan.BudgetIncludeUnposted {
		t.Fatalf("unexpected budget defaults on composite group: %+v", saved.Plan)
	}
	if len([]rune(saved.Plan.Note)) != 200 {
		t.Fatalf("expected Note truncated to 200 runes, got %d", len([]rune(saved.Plan.Note)))
	}
	for _, m := range saved.Members {
		if m.OffAction != "stop" {
			t.Fatalf("expected default composite offAction=stop, got %s", m.OffAction)
		}
		if m.CustomName == "" || m.InstanceName == "" || m.ColorTag == "" || len(m.CustomTags) != 2 {
			t.Fatalf("expected member metadata populated in ListRotationGroups, got %+v", m)
		}
	}
}

func TestCompositeORTrafficRedlineTriggersSwitchWithStopCharging(t *testing.T) {
	st, accs, tc, w := newCompositeFixture(t, 2)
	t0 := time.Date(2026, 12, 10, 8, 0, 0, 0, app.BeijingLocation)

	rg, err := st.SaveRotationGroup(app.RotationGroup{
		Name:    "CDT复合轮换-流量优先",
		Mode:    "composite",
		Enabled: true,
		Plan: app.RotationPlan{
			TriggerLogic:         "or",
			TriggerTrafficGB:     180,
			TriggerDurationHours: 72,
		},
		Members: []app.RotationMember{
			{AccountID: accs[0].ID, Priority: 1},
			{AccountID: accs[1].ID, Priority: 2},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = st.UpdateRotationActive(rg.ID, accs[0].ID, "init", t0)
	w.setDutyStart(rg.ID, accs[0].ID, t0.Unix())

	// Only 5 hours elapsed (< 72h), but node 1 hit 181.2 GB >= 180 GB!
	tc.traffic["ak1"] = 181.2
	tc.traffic["ak2"] = 20.0
	now := t0.Add(5 * time.Hour)
	rgFresh, _ := st.GetRotationGroup(rg.ID)
	accMap := loadAccMap(t, st, tc)

	// Pass global shutdownMode="KeepCharging" to confirm composite defaults to StopCharging for non-Spot instances!
	msg, err := w.reconcileOneRotationWithOptions(context.Background(), *rgFresh, accMap, now, 95, "KeepCharging", false, false)
	if err != nil {
		t.Fatalf("reconcile failed: %v", err)
	}
	if !strings.Contains(msg, "复合条件(或)触发") || !strings.Contains(msg, "181.2/180.0 GB") || !strings.Contains(msg, "新加坡备机") {
		t.Fatalf("unexpected switch message: %s", msg)
	}
	after, _ := st.GetRotationGroup(rg.ID)
	if after.ActiveAccountID != accs[1].ID {
		t.Fatalf("expected active switched to %d, got %d", accs[1].ID, after.ActiveAccountID)
	}
	if len(tc.started) != 1 || tc.started[0] != "i-2" {
		t.Fatalf("expected i-2 started, got %v", tc.started)
	}
	if len(tc.stopped) != 1 || tc.stopped[0].instanceID != "i-1" || tc.stopped[0].mode != "StopCharging" {
		t.Fatalf("expected i-1 stopped with StopCharging, got %+v", tc.stopped)
	}
	if after.NextSwitchAt != now.Unix()+72*3600 {
		t.Fatalf("expected NextSwitchAt=%d, got %d", now.Unix()+72*3600, after.NextSwitchAt)
	}
	if gotDuty := w.getDutyStart(*after, now); gotDuty != now.Unix() {
		t.Fatalf("expected duty start persisted at %d, got %d", now.Unix(), gotDuty)
	}
}

func TestCompositeORDurationRoundRobinNoPingPong(t *testing.T) {
	st, accs, tc, w := newCompositeFixture(t, 3)
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, app.BeijingLocation)
	tc.traffic["ak1"] = 30
	tc.traffic["ak2"] = 25
	tc.traffic["ak3"] = 20

	rg, err := st.SaveRotationGroup(app.RotationGroup{
		Name:    "三机三天轮班",
		Mode:    "composite",
		Enabled: true,
		Plan: app.RotationPlan{
			TriggerLogic:         "or",
			TriggerTrafficGB:     180,
			TriggerDurationHours: 72, // 3 days
		},
		Members: []app.RotationMember{
			{AccountID: accs[0].ID, Priority: 1},
			{AccountID: accs[1].ID, Priority: 2},
			{AccountID: accs[2].ID, Priority: 3},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = st.UpdateRotationActive(rg.ID, accs[0].ID, "init", t0)
	w.setDutyStart(rg.ID, accs[0].ID, t0.Unix())

	// Step 1: 48h elapsed -> must stay on A with live countdown.
	t48 := t0.Add(48 * time.Hour)
	rgCur, _ := st.GetRotationGroup(rg.ID)
	msg, err := w.reconcileOneRotationWithOptions(context.Background(), *rgCur, loadAccMap(t, st, tc), t48, 95, "StopCharging", false, false)
	if err != nil {
		t.Fatal(err)
	}
	rgCur, _ = st.GetRotationGroup(rg.ID)
	if rgCur.ActiveAccountID != accs[0].ID {
		t.Fatalf("expected still on A at 48h, got %d (%s)", rgCur.ActiveAccountID, msg)
	}
	if rgCur.NextSwitchAt != t0.Add(72*time.Hour).Unix() {
		t.Fatalf("expected countdown NextSwitchAt=%d, got %d", t0.Add(72*time.Hour).Unix(), rgCur.NextSwitchAt)
	}
	if elapsed := GetRotationDutyElapsedHours(st, *rgCur, t48); elapsed != 48 {
		t.Fatalf("expected duty elapsed=48h, got %.2f", elapsed)
	}

	// Step 2: 72h elapsed -> A -> B.
	t72 := t0.Add(72 * time.Hour)
	msg, err = w.reconcileOneRotationWithOptions(context.Background(), *rgCur, loadAccMap(t, st, tc), t72, 95, "StopCharging", false, false)
	if err != nil {
		t.Fatal(err)
	}
	rgCur, _ = st.GetRotationGroup(rg.ID)
	if rgCur.ActiveAccountID != accs[1].ID {
		t.Fatalf("expected A->B at 72h, got %d (%s)", rgCur.ActiveAccountID, msg)
	}

	// Step 3: +72h (144h total) -> B -> C (NO ping-pong back to A!).
	t144 := t72.Add(72 * time.Hour)
	msg, err = w.reconcileOneRotationWithOptions(context.Background(), *rgCur, loadAccMap(t, st, tc), t144, 95, "StopCharging", false, false)
	if err != nil {
		t.Fatal(err)
	}
	rgCur, _ = st.GetRotationGroup(rg.ID)
	if rgCur.ActiveAccountID != accs[2].ID {
		t.Fatalf("expected B->C at 144h (no ping-pong), got %d (%s)", rgCur.ActiveAccountID, msg)
	}

	// Step 4: +72h (216h total) -> C -> A.
	t216 := t144.Add(72 * time.Hour)
	msg, err = w.reconcileOneRotationWithOptions(context.Background(), *rgCur, loadAccMap(t, st, tc), t216, 95, "StopCharging", false, false)
	if err != nil {
		t.Fatal(err)
	}
	rgCur, _ = st.GetRotationGroup(rg.ID)
	if rgCur.ActiveAccountID != accs[0].ID {
		t.Fatalf("expected C->A at 216h, got %d (%s)", rgCur.ActiveAccountID, msg)
	}
}

func TestCompositeORBudgetRedlineTriggersSwitch(t *testing.T) {
	st, accs, tc, w := newCompositeFixture(t, 2)
	t0 := time.Date(2026, 12, 12, 10, 0, 0, 0, app.BeijingLocation)
	tc.traffic["ak1"] = 30
	tc.traffic["ak2"] = 10
	tc.bills["ak1"] = &cloud.BillOverviewSummary{Currency: "USD", PretaxAmount: 0.45, OutstandingAmount: 0.45}
	tc.bills["ak2"] = &cloud.BillOverviewSummary{Currency: "USD", PretaxAmount: 0.05, OutstandingAmount: 0.05}

	inc := false
	rg, err := st.SaveRotationGroup(app.RotationGroup{
		Name:    "复合-月费触发",
		Mode:    "composite",
		Enabled: true,
		Plan: app.RotationPlan{
			TriggerLogic:          "or",
			TriggerTrafficGB:      180,
			TriggerBudgetLimit:    0.42,
			BudgetCurrency:        "USD",
			BudgetIncludeUnposted: &inc,
		},
		Members: []app.RotationMember{
			{AccountID: accs[0].ID, Priority: 1},
			{AccountID: accs[1].ID, Priority: 2},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = st.UpdateRotationActive(rg.ID, accs[0].ID, "init", t0)
	w.setDutyStart(rg.ID, accs[0].ID, t0.Unix())

	rgCur, _ := st.GetRotationGroup(rg.ID)
	msg, err := w.reconcileOneRotationWithOptions(context.Background(), *rgCur, loadAccMap(t, st, tc), t0.Add(time.Hour), 95, "StopCharging", false, true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, "月费 0.450/0.42 USD") {
		t.Fatalf("expected budget trigger detail in message, got: %s", msg)
	}
	after, _ := st.GetRotationGroup(rg.ID)
	if after.ActiveAccountID != accs[1].ID {
		t.Fatalf("expected switch to node 2 on budget redline, got %d", after.ActiveAccountID)
	}
	if len(tc.stopped) != 1 || tc.stopped[0].instanceID != "i-1" || tc.stopped[0].mode != "StopCharging" {
		t.Fatalf("expected i-1 stopped with StopCharging, got %+v", tc.stopped)
	}
}

func TestCompositeANDRequiresAllConditionsMet(t *testing.T) {
	st, accs, tc, w := newCompositeFixture(t, 2)
	t0 := time.Date(2026, 12, 10, 0, 0, 0, 0, app.BeijingLocation)
	tc.traffic["ak1"] = 185.0
	tc.traffic["ak2"] = 15.0

	rg, err := st.SaveRotationGroup(app.RotationGroup{
		Name:    "复合AND-流量且时长",
		Mode:    "composite",
		Enabled: true,
		Plan: app.RotationPlan{
			TriggerLogic:         "and",
			TriggerTrafficGB:     180,
			TriggerDurationHours: 72,
		},
		Members: []app.RotationMember{
			{AccountID: accs[0].ID, Priority: 1},
			{AccountID: accs[1].ID, Priority: 2},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = st.UpdateRotationActive(rg.ID, accs[0].ID, "init", t0)
	w.setDutyStart(rg.ID, accs[0].ID, t0.Unix())

	// 1. Traffic hit (185 >= 180) but duration NOT met (24h < 72h) -> MUST NOT switch!
	rgCur, _ := st.GetRotationGroup(rg.ID)
	msg, err := w.reconcileOneRotationWithOptions(context.Background(), *rgCur, loadAccMap(t, st, tc), t0.Add(24*time.Hour), 95, "StopCharging", false, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, "复合条件(并)未同时满足") {
		t.Fatalf("expected AND not-yet-met message, got: %s", msg)
	}
	after1, _ := st.GetRotationGroup(rg.ID)
	if after1.ActiveAccountID != accs[0].ID || len(tc.stopped) != 0 || len(tc.started) != 0 {
		t.Fatalf("AND must NOT switch when only traffic hit: active=%d started=%v stopped=%v", after1.ActiveAccountID, tc.started, tc.stopped)
	}

	// 2. Now duration ALSO met (73h >= 72h) -> MUST switch!
	msg, err = w.reconcileOneRotationWithOptions(context.Background(), *after1, loadAccMap(t, st, tc), t0.Add(73*time.Hour), 95, "StopCharging", false, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, "复合条件(并)全部满足") {
		t.Fatalf("expected AND satisfied message, got: %s", msg)
	}
	after2, _ := st.GetRotationGroup(rg.ID)
	if after2.ActiveAccountID != accs[1].ID {
		t.Fatalf("expected switch to node 2 when BOTH conditions met, got %d", after2.ActiveAccountID)
	}
	if len(tc.started) != 1 || tc.started[0] != "i-2" || len(tc.stopped) != 1 || tc.stopped[0].instanceID != "i-1" {
		t.Fatalf("expected i-2 started and i-1 stopped, got started=%v stopped=%+v", tc.started, tc.stopped)
	}
}

func TestCompositeFailSafeMissingBillingData(t *testing.T) {
	t0 := time.Date(2026, 12, 10, 0, 0, 0, 0, app.BeijingLocation)
	inc := false

	t.Run("AND does not false-trigger when billing missing", func(t *testing.T) {
		st, accs, tc, w := newCompositeFixture(t, 2)
		tc.billErr["ak1"] = fmt.Errorf("bss timeout")
		tc.billErr["ak2"] = fmt.Errorf("bss timeout")

		rg, err := st.SaveRotationGroup(app.RotationGroup{
			Name:    "and-failsafe",
			Mode:    "composite",
			Enabled: true,
			Plan: app.RotationPlan{
				TriggerLogic:          "and",
				TriggerDurationHours:  24,
				TriggerBudgetLimit:    0.42,
				BudgetCurrency:        "USD",
				BudgetIncludeUnposted: &inc,
			},
			Members: []app.RotationMember{
				{AccountID: accs[0].ID, Priority: 1},
				{AccountID: accs[1].ID, Priority: 2},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		_ = st.UpdateRotationActive(rg.ID, accs[0].ID, "init", t0)
		w.setDutyStart(rg.ID, accs[0].ID, t0.Unix())

		rgCur, _ := st.GetRotationGroup(rg.ID)
		msg, err := w.reconcileOneRotationWithOptions(context.Background(), *rgCur, loadAccMap(t, st, tc), t0.Add(30*time.Hour), 95, "StopCharging", false, true)
		if err != nil {
			t.Fatal(err)
		}
		after, _ := st.GetRotationGroup(rg.ID)
		if after.ActiveAccountID != accs[0].ID || len(tc.stopped) != 0 || len(tc.started) != 0 {
			t.Fatalf("AND must NOT false-trigger when billing unavailable: active=%d msg=%s", after.ActiveAccountID, msg)
		}
		if !strings.Contains(msg, "月费 待确认") {
			t.Fatalf("expected transparent pending billing note, got: %s", msg)
		}
	})

	t.Run("OR still triggers on confirmed duration when billing missing", func(t *testing.T) {
		st, accs, tc, w := newCompositeFixture(t, 2)
		tc.billErr["ak1"] = fmt.Errorf("bss timeout")
		tc.billErr["ak2"] = fmt.Errorf("bss timeout")

		rg, err := st.SaveRotationGroup(app.RotationGroup{
			Name:    "or-failsafe",
			Mode:    "composite",
			Enabled: true,
			Plan: app.RotationPlan{
				TriggerLogic:          "or",
				TriggerDurationHours:  24,
				TriggerBudgetLimit:    0.42,
				BudgetCurrency:        "USD",
				BudgetIncludeUnposted: &inc,
			},
			Members: []app.RotationMember{
				{AccountID: accs[0].ID, Priority: 1},
				{AccountID: accs[1].ID, Priority: 2},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		_ = st.UpdateRotationActive(rg.ID, accs[0].ID, "init", t0)
		w.setDutyStart(rg.ID, accs[0].ID, t0.Unix())

		rgCur, _ := st.GetRotationGroup(rg.ID)
		msg, err := w.reconcileOneRotationWithOptions(context.Background(), *rgCur, loadAccMap(t, st, tc), t0.Add(30*time.Hour), 95, "StopCharging", false, true)
		if err != nil {
			t.Fatal(err)
		}
		after, _ := st.GetRotationGroup(rg.ID)
		if after.ActiveAccountID != accs[1].ID {
			t.Fatalf("OR must STILL trigger on confirmed duration when billing missing: active=%d msg=%s", after.ActiveAccountID, msg)
		}
		if len(tc.started) != 1 || tc.started[0] != "i-2" || len(tc.stopped) != 1 || tc.stopped[0].instanceID != "i-1" {
			t.Fatalf("expected clean switch to i-2, got started=%v stopped=%+v", tc.started, tc.stopped)
		}
	})
}

func TestCompositeAllExhaustedStopAllAndKeepLowest(t *testing.T) {
	t0 := time.Date(2026, 12, 18, 10, 0, 0, 0, app.BeijingLocation)

	t.Run("stop_all stops all with StopCharging and auto-recovers next month", func(t *testing.T) {
		st, accs, tc, w := newCompositeFixture(t, 2)
		tc.traffic["ak1"] = 185.0
		tc.traffic["ak2"] = 188.0

		rg, err := st.SaveRotationGroup(app.RotationGroup{
			Name:    "exhaust-stop-all",
			Mode:    "composite",
			Enabled: true,
			Plan: app.RotationPlan{
				TriggerLogic:             "or",
				TriggerTrafficGB:         180,
				CompositeExhaustedAction: "stop_all",
			},
			Members: []app.RotationMember{
				{AccountID: accs[0].ID, Priority: 1},
				{AccountID: accs[1].ID, Priority: 2},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		_ = st.UpdateRotationActive(rg.ID, accs[0].ID, "init", t0)
		w.setDutyStart(rg.ID, accs[0].ID, t0.Unix())

		rgCur, _ := st.GetRotationGroup(rg.ID)
		msg, err := w.reconcileOneRotationWithOptions(context.Background(), *rgCur, loadAccMap(t, st, tc), t0.Add(time.Hour), 95, "KeepCharging", false, false)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(msg, "全组省钱停机保护") {
			t.Fatalf("expected stop_all message, got: %s", msg)
		}
		after, _ := st.GetRotationGroup(rg.ID)
		if after.Phase != "budget_exhausted" || after.ActiveAccountID != 0 {
			t.Fatalf("expected phase=budget_exhausted active=0, got phase=%s active=%d", after.Phase, after.ActiveAccountID)
		}
		if len(tc.stopped) != 1 || tc.stopped[0].instanceID != "i-1" || tc.stopped[0].mode != "StopCharging" {
			t.Fatalf("expected i-1 stopped with StopCharging, got %+v", tc.stopped)
		}
		if len(tc.started) != 0 {
			t.Fatalf("expected no node started on stop_all, got %v", tc.started)
		}

		// Next tick in same month with traffic still exhausted -> stays stopped.
		msg2, err := w.reconcileOneRotationWithOptions(context.Background(), *after, loadAccMap(t, st, tc), t0.Add(2*time.Hour), 95, "KeepCharging", false, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(tc.started) != 0 {
			t.Fatalf("must stay stopped while still exhausted: started=%v msg=%s", tc.started, msg2)
		}

		// Next month Jan 1 Beijing time: CDT traffic resets to 0 -> auto-recovers!
		tc.traffic["ak1"] = 2.0
		tc.traffic["ak2"] = 1.0
		nowJan := time.Date(2027, 1, 1, 1, 0, 0, 0, app.BeijingLocation)
		after, _ = st.GetRotationGroup(rg.ID)
		msg3, err := w.reconcileOneRotationWithOptions(context.Background(), *after, loadAccMap(t, st, tc), nowJan, 95, "KeepCharging", false, false)
		if err != nil {
			t.Fatal(err)
		}
		recovered, _ := st.GetRotationGroup(rg.ID)
		if recovered.Phase != "normal" || recovered.ActiveAccountID == 0 {
			t.Fatalf("expected auto-recovery on Jan 1, got phase=%s active=%d msg=%s", recovered.Phase, recovered.ActiveAccountID, msg3)
		}
	})

	t.Run("keep_lowest picks member with highest remaining traffic", func(t *testing.T) {
		st, accs, tc, w := newCompositeFixture(t, 2)
		tc.traffic["ak1"] = 188.0 // 12 GB remaining
		tc.traffic["ak2"] = 181.0 // 19 GB remaining (lowest usage!)

		rg, err := st.SaveRotationGroup(app.RotationGroup{
			Name:    "exhaust-keep-lowest",
			Mode:    "composite",
			Enabled: true,
			Plan: app.RotationPlan{
				TriggerLogic:             "or",
				TriggerTrafficGB:         180,
				CompositeExhaustedAction: "keep_lowest",
			},
			Members: []app.RotationMember{
				{AccountID: accs[0].ID, Priority: 1},
				{AccountID: accs[1].ID, Priority: 2},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		_ = st.UpdateRotationActive(rg.ID, accs[0].ID, "init", t0)
		w.setDutyStart(rg.ID, accs[0].ID, t0.Unix())

		rgCur, _ := st.GetRotationGroup(rg.ID)
		msg, err := w.reconcileOneRotationWithOptions(context.Background(), *rgCur, loadAccMap(t, st, tc), t0.Add(time.Hour), 95, "StopCharging", false, false)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(msg, "保业务策略切换至最低用量节点") {
			t.Fatalf("expected keep_lowest switchover message, got: %s", msg)
		}
		after, _ := st.GetRotationGroup(rg.ID)
		if after.Phase != "normal" || after.ActiveAccountID != accs[1].ID {
			t.Fatalf("expected phase=normal active=node2 (%d), got phase=%s active=%d", accs[1].ID, after.Phase, after.ActiveAccountID)
		}

		// Subsequent tick keeps node 2 running with clear note.
		msg2, err := w.reconcileOneRotationWithOptions(context.Background(), *after, loadAccMap(t, st, tc), t0.Add(2*time.Hour), 95, "StopCharging", false, false)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(msg2, "保业务模式继续维持最低用量节点") {
			t.Fatalf("expected keep_lowest steady-state message, got: %s", msg2)
		}
	})
}

func TestCompositeEvaluateNowManualHelpers(t *testing.T) {
	st, accs, tc, w := newCompositeFixture(t, 2)
	tc.traffic["ak1"] = 50
	tc.traffic["ak2"] = 10

	rg, err := st.SaveRotationGroup(app.RotationGroup{
		Name:    "manual-eval-composite",
		Mode:    "composite",
		Enabled: true,
		Plan: app.RotationPlan{
			TriggerLogic:         "or",
			TriggerTrafficGB:     180,
			TriggerDurationHours: 24,
		},
		Members: []app.RotationMember{
			{AccountID: accs[0].ID, Priority: 1},
			{AccountID: accs[1].ID, Priority: 2},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = st.UpdateRotationActive(rg.ID, accs[0].ID, "init", time.Now())

	note, err := w.EvaluateCompositeRotationNow(context.Background(), rg.ID)
	if err != nil || !strings.Contains(note, "复合条件(或)均未触达") {
		t.Fatalf("EvaluateCompositeRotationNow failed: note=%q err=%v", note, err)
	}
	note2, err := w.EvaluateBudgetRotationNow(context.Background(), rg.ID)
	if err != nil || !strings.Contains(note2, "复合条件(或)均未触达") {
		t.Fatalf("EvaluateBudgetRotationNow on composite group failed: note=%q err=%v", note2, err)
	}
	note3, err := w.BalanceRotationNow(context.Background(), rg.ID)
	if err != nil || !strings.Contains(note3, "复合条件(或)均未触达") {
		t.Fatalf("BalanceRotationNow on composite group failed: note=%q err=%v", note3, err)
	}
}

func TestCompositeGraceHandoffStopsWithStopChargingAndResetsDutyStart(t *testing.T) {
	st, accs, tc, w := newCompositeFixture(t, 3)
	t0 := time.Date(2026, 12, 10, 8, 0, 0, 0, app.BeijingLocation)
	tc.traffic["ak1"] = 20
	tc.traffic["ak2"] = 15
	tc.traffic["ak3"] = 10

	rg, err := st.SaveRotationGroup(app.RotationGroup{
		Name:    "复合Grace交接",
		Mode:    "composite",
		Enabled: true,
		Plan: app.RotationPlan{
			Grace:                60,
			TriggerLogic:         "or",
			TriggerTrafficGB:     180,
			TriggerDurationHours: 24,
		},
		Members: []app.RotationMember{
			{AccountID: accs[0].ID, Priority: 1},
			{AccountID: accs[1].ID, Priority: 2},
			{AccountID: accs[2].ID, Priority: 3},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = st.UpdateRotationActive(rg.ID, accs[0].ID, "init", t0)
	w.setDutyStart(rg.ID, accs[0].ID, t0.Unix())

	// Step 1: 24h elapsed -> beginCut starts i-2, does not stop i-1 yet.
	t1 := t0.Add(24 * time.Hour)
	rgCur, _ := st.GetRotationGroup(rg.ID)
	msg, err := w.reconcileOneRotationWithOptions(context.Background(), *rgCur, loadAccMap(t, st, tc), t1, 95, "KeepCharging", false, false)
	if err != nil {
		t.Fatalf("beginCut reconcile failed: %v", err)
	}
	if !strings.Contains(msg, "已切换，等待缓冲后复核") {
		t.Fatalf("expected beginCut message, got: %s", msg)
	}
	if len(tc.started) != 1 || tc.started[0] != "i-2" {
		t.Fatalf("expected i-2 started during beginCut, got %v", tc.started)
	}
	if len(tc.stopped) != 0 {
		t.Fatalf("old node must stay running during grace window, got stopped=%+v", tc.stopped)
	}

	// Step 2: Grace period elapsed -> resumeCut stops i-1 with StopCharging (even with global KeepCharging and empty OffAction) and resets rot_duty_start_<id>.
	t2 := t1.Add(61 * time.Second)
	rgCur, _ = st.GetRotationGroup(rg.ID)
	rgCur.Members[0].OffAction = "" // verify empty OffAction defaults to stop for composite in resumeCut
	msg2, err := w.reconcileOneRotationWithOptions(context.Background(), *rgCur, loadAccMap(t, st, tc), t2, 95, "KeepCharging", false, false)
	if err != nil {
		t.Fatalf("resumeCut reconcile failed: %v", err)
	}
	if msg2 != "交接完成" {
		t.Fatalf("expected resumeCut completion message, got: %s", msg2)
	}
	after, _ := st.GetRotationGroup(rg.ID)
	if after.ActiveAccountID != accs[1].ID {
		t.Fatalf("expected active=%d after resumeCut, got %d", accs[1].ID, after.ActiveAccountID)
	}
	if len(tc.stopped) != 1 || tc.stopped[0].instanceID != "i-1" || tc.stopped[0].mode != "StopCharging" {
		t.Fatalf("expected i-1 stopped with StopCharging after grace handoff, got %+v", tc.stopped)
	}
	if rawDuty := st.GetSetting(dutyStartKey(rg.ID), ""); rawDuty != fmt.Sprintf("%d:%d", accs[1].ID, t2.Unix()) {
		t.Fatalf("expected rot_duty_start reset to %d:%d, got %q", accs[1].ID, t2.Unix(), rawDuty)
	}

	// Step 3: 1h after handoff -> must NOT ping-pong back to A!
	t3 := t2.Add(1 * time.Hour)
	msg3, err := w.reconcileOneRotationWithOptions(context.Background(), *after, loadAccMap(t, st, tc), t3, 95, "KeepCharging", false, false)
	if err != nil {
		t.Fatalf("post-handoff reconcile failed: %v", err)
	}
	after3, _ := st.GetRotationGroup(rg.ID)
	if after3.ActiveAccountID != accs[1].ID || len(tc.started) != 1 || len(tc.stopped) != 1 {
		t.Fatalf("unexpected ping-pong after grace handoff: active=%d started=%v stopped=%+v msg=%s", after3.ActiveAccountID, tc.started, tc.stopped, msg3)
	}

	// Step 4: Rollback during grace period must NOT reset rot_duty_start_<id>.
	t4 := t2.Add(24 * time.Hour)
	msg4, err := w.reconcileOneRotationWithOptions(context.Background(), *after3, loadAccMap(t, st, tc), t4, 95, "KeepCharging", false, false)
	if err != nil || !strings.Contains(msg4, "已切换，等待缓冲后复核") {
		t.Fatalf("expected second beginCut B->C, got msg=%q err=%v", msg4, err)
	}
	tc.statuses["i-3"] = "Stopped" // simulate target failure before grace finishes
	t5 := t4.Add(61 * time.Second)
	rgBeforeRollback, _ := st.GetRotationGroup(rg.ID)
	msg5, err := w.reconcileOneRotationWithOptions(context.Background(), *rgBeforeRollback, loadAccMap(t, st, tc), t5, 95, "KeepCharging", false, false)
	if err != nil || msg5 != "已回滚" {
		t.Fatalf("expected rollback on failed target, got msg=%q err=%v", msg5, err)
	}
	if rawDuty := st.GetSetting(dutyStartKey(rg.ID), ""); rawDuty != fmt.Sprintf("%d:%d", accs[1].ID, t2.Unix()) {
		t.Fatalf("rollback must NOT reset rot_duty_start, expected %d:%d got %q", accs[1].ID, t2.Unix(), rawDuty)
	}
}

func TestCompositeMissingMetricsFailSafeAndHysteresis(t *testing.T) {
	t0 := time.Date(2026, 12, 14, 10, 0, 0, 0, app.BeijingLocation)
	inc := false

	t.Run("skips unverified missing-BSS standby and picks verified fresh standby", func(t *testing.T) {
		st, accs, tc, w := newCompositeFixture(t, 3)
		tc.traffic["ak1"] = 185.0
		tc.traffic["ak2"] = 10.0
		tc.traffic["ak3"] = 15.0
		tc.bills["ak1"] = &cloud.BillOverviewSummary{Currency: "USD", PretaxAmount: 0.10, OutstandingAmount: 0.10}
		tc.billErr["ak2"] = fmt.Errorf("bss timeout") // unverified candidate!
		tc.bills["ak3"] = &cloud.BillOverviewSummary{Currency: "USD", PretaxAmount: 0.05, OutstandingAmount: 0.05}

		rg, err := st.SaveRotationGroup(app.RotationGroup{
			Name:    "failsafe-skip-unverified",
			Mode:    "composite",
			Enabled: true,
			Plan: app.RotationPlan{
				TriggerLogic:          "or",
				TriggerTrafficGB:      180,
				TriggerBudgetLimit:    0.42,
				BudgetCurrency:        "USD",
				BudgetIncludeUnposted: &inc,
			},
			Members: []app.RotationMember{
				{AccountID: accs[0].ID, Priority: 1},
				{AccountID: accs[1].ID, Priority: 2},
				{AccountID: accs[2].ID, Priority: 3},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		_ = st.UpdateRotationActive(rg.ID, accs[0].ID, "init", t0)
		w.setDutyStart(rg.ID, accs[0].ID, t0.Unix())

		rgCur, _ := st.GetRotationGroup(rg.ID)
		msg, err := w.reconcileOneRotationWithOptions(context.Background(), *rgCur, loadAccMap(t, st, tc), t0.Add(time.Hour), 95, "StopCharging", false, true)
		if err != nil {
			t.Fatal(err)
		}
		after, _ := st.GetRotationGroup(rg.ID)
		if after.ActiveAccountID != accs[2].ID {
			t.Fatalf("must skip unverified ak2 and select verified fresh ak3 (%d), got active=%d msg=%s", accs[2].ID, after.ActiveAccountID, msg)
		}
		if len(tc.started) != 1 || tc.started[0] != "i-3" {
			t.Fatalf("must never boot unverified i-2; expected only i-3 started, got %v", tc.started)
		}
	})

	t.Run("non-duration OR group fails safe without booting unverified standby", func(t *testing.T) {
		st, accs, tc, w := newCompositeFixture(t, 2)
		tc.traffic["ak1"] = 185.0
		tc.traffic["ak2"] = 10.0
		tc.bills["ak1"] = &cloud.BillOverviewSummary{Currency: "USD", PretaxAmount: 0.10, OutstandingAmount: 0.10}
		tc.billErr["ak2"] = fmt.Errorf("bss timeout")

		rg, err := st.SaveRotationGroup(app.RotationGroup{
			Name:    "failsafe-no-duration",
			Mode:    "composite",
			Enabled: true,
			Plan: app.RotationPlan{
				TriggerLogic:          "or",
				TriggerTrafficGB:      180,
				TriggerBudgetLimit:    0.42,
				BudgetCurrency:        "USD",
				BudgetIncludeUnposted: &inc,
			},
			Members: []app.RotationMember{
				{AccountID: accs[0].ID, Priority: 1},
				{AccountID: accs[1].ID, Priority: 2},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		_ = st.UpdateRotationActive(rg.ID, accs[0].ID, "init", t0)
		w.setDutyStart(rg.ID, accs[0].ID, t0.Unix())

		rgCur, _ := st.GetRotationGroup(rg.ID)
		msg, err := w.reconcileOneRotationWithOptions(context.Background(), *rgCur, loadAccMap(t, st, tc), t0.Add(time.Hour), 95, "StopCharging", false, true)
		if err != nil {
			t.Fatal(err)
		}
		after, _ := st.GetRotationGroup(rg.ID)
		if after.ActiveAccountID != accs[0].ID || len(tc.started) != 0 || len(tc.stopped) != 0 {
			t.Fatalf("must fail safe without booting unverified i-2: active=%d started=%v stopped=%+v msg=%s", after.ActiveAccountID, tc.started, tc.stopped, msg)
		}
	})

	t.Run("initial assignment prefers verified fresh node over unverified node", func(t *testing.T) {
		st, accs, tc, w := newCompositeFixture(t, 2)
		tc.statuses["i-1"] = "Stopped"
		tc.statuses["i-2"] = "Stopped"
		tc.traffic["ak1"] = 10.0
		tc.traffic["ak2"] = 10.0
		tc.billErr["ak1"] = fmt.Errorf("bss timeout")
		tc.bills["ak2"] = &cloud.BillOverviewSummary{Currency: "USD", PretaxAmount: 0.05, OutstandingAmount: 0.05}

		rg, err := st.SaveRotationGroup(app.RotationGroup{
			Name:    "failsafe-init",
			Mode:    "composite",
			Enabled: true,
			Plan: app.RotationPlan{
				TriggerLogic:          "or",
				TriggerTrafficGB:      180,
				TriggerBudgetLimit:    0.42,
				BudgetCurrency:        "USD",
				BudgetIncludeUnposted: &inc,
			},
			Members: []app.RotationMember{
				{AccountID: accs[0].ID, Priority: 1},
				{AccountID: accs[1].ID, Priority: 2},
			},
		})
		if err != nil {
			t.Fatal(err)
		}

		rgCur, _ := st.GetRotationGroup(rg.ID)
		msg, err := w.reconcileOneRotationWithOptions(context.Background(), *rgCur, loadAccMap(t, st, tc), t0, 95, "StopCharging", false, true)
		if err != nil {
			t.Fatal(err)
		}
		after, _ := st.GetRotationGroup(rg.ID)
		if after.ActiveAccountID != accs[1].ID || len(tc.started) != 1 || tc.started[0] != "i-2" {
			t.Fatalf("expected verified fresh i-2 booted on initial assignment, got active=%d started=%v msg=%s", after.ActiveAccountID, tc.started, msg)
		}
	})

	t.Run("keep_lowest applies hysteresis to avoid thrashing on tiny traffic lead", func(t *testing.T) {
		st, accs, tc, w := newCompositeFixture(t, 2)
		tc.traffic["ak1"] = 182.0 // 18 GB remaining
		tc.traffic["ak2"] = 181.0 // 19 GB remaining (lead = 1.0 GB < 3.6 GB margin)

		rg, err := st.SaveRotationGroup(app.RotationGroup{
			Name:    "hysteresis-keep-lowest",
			Mode:    "composite",
			Enabled: true,
			Plan: app.RotationPlan{
				TriggerLogic:             "or",
				TriggerTrafficGB:         180,
				CompositeExhaustedAction: "keep_lowest",
			},
			Members: []app.RotationMember{
				{AccountID: accs[0].ID, Priority: 1},
				{AccountID: accs[1].ID, Priority: 2},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		_ = st.UpdateRotationActive(rg.ID, accs[0].ID, "init", t0)
		w.setDutyStart(rg.ID, accs[0].ID, t0.Unix())

		rgCur, _ := st.GetRotationGroup(rg.ID)
		msg, err := w.reconcileOneRotationWithOptions(context.Background(), *rgCur, loadAccMap(t, st, tc), t0.Add(time.Hour), 95, "StopCharging", false, false)
		if err != nil {
			t.Fatal(err)
		}
		after, _ := st.GetRotationGroup(rg.ID)
		if after.ActiveAccountID != accs[0].ID || len(tc.started) != 0 || len(tc.stopped) != 0 {
			t.Fatalf("expected hysteresis to keep active node 1, got active=%d started=%v stopped=%+v msg=%s", after.ActiveAccountID, tc.started, tc.stopped, msg)
		}
	})
}

func TestActiveBudgetRotationAccountsIncludesComposite(t *testing.T) {
	st, accs, _, w := newCompositeFixture(t, 4)

	// 1. Composite OR with TriggerBudgetLimit + TriggerTrafficGB -> budget alone triggers handoff -> INCLUDED.
	_, err := st.SaveRotationGroup(app.RotationGroup{
		Name:    "comp-or-budget",
		Mode:    "composite",
		Enabled: true,
		Plan: app.RotationPlan{
			TriggerLogic:       "or",
			TriggerTrafficGB:   180,
			TriggerBudgetLimit: 0.42,
			BudgetCurrency:     "USD",
		},
		Members: []app.RotationMember{{AccountID: accs[0].ID, Priority: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}

	// 2. Composite AND with TriggerBudgetLimit + TriggerTrafficGB -> budget alone does NOT trigger -> EXCLUDED.
	_, err = st.SaveRotationGroup(app.RotationGroup{
		Name:    "comp-and-multi",
		Mode:    "composite",
		Enabled: true,
		Plan: app.RotationPlan{
			TriggerLogic:       "and",
			TriggerTrafficGB:   180,
			TriggerBudgetLimit: 0.45,
			BudgetCurrency:     "USD",
		},
		Members: []app.RotationMember{{AccountID: accs[1].ID, Priority: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}

	// 3. Composite AND with ONLY TriggerBudgetLimit -> budget alone triggers handoff -> INCLUDED.
	_, err = st.SaveRotationGroup(app.RotationGroup{
		Name:    "comp-and-budget-only",
		Mode:    "composite",
		Enabled: true,
		Plan: app.RotationPlan{
			TriggerLogic:       "and",
			TriggerBudgetLimit: 0.55,
			BudgetCurrency:     "CNY",
		},
		Members: []app.RotationMember{{AccountID: accs[2].ID, Priority: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}

	// 4. Composite OR in budget_exhausted phase -> EXCLUDED.
	g4, err := st.SaveRotationGroup(app.RotationGroup{
		Name:    "comp-exhausted",
		Mode:    "composite",
		Enabled: true,
		Plan: app.RotationPlan{
			TriggerLogic:       "or",
			TriggerBudgetLimit: 0.42,
			BudgetCurrency:     "USD",
		},
		Members: []app.RotationMember{{AccountID: accs[3].ID, Priority: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateRotationRuntimeMeta(g4.ID, 0, 0, "budget_exhausted"); err != nil {
		t.Fatal(err)
	}

	active := w.activeBudgetRotationAccounts()
	if meta, ok := active[accs[0].ID]; !ok || math.Abs(meta.Limit-0.42) > 1e-6 || meta.Currency != "USD" {
		t.Fatalf("expected composite OR account included with limit 0.42 USD, got ok=%v meta=%+v", ok, meta)
	}
	if _, ok := active[accs[1].ID]; ok {
		t.Fatalf("composite AND group with traffic+budget must NOT suppress account-level budget protection")
	}
	if meta, ok := active[accs[2].ID]; !ok || math.Abs(meta.Limit-0.55) > 1e-6 || meta.Currency != "CNY" {
		t.Fatalf("expected composite AND budget-only account included with limit 0.55 CNY, got ok=%v meta=%+v", ok, meta)
	}
	if _, ok := active[accs[3].ID]; ok {
		t.Fatalf("exhausted composite group must NOT be in activeBudgetRotationAccounts")
	}
}

func TestCompositeNormalizationValidationTelegramAndSimulation(t *testing.T) {
	st, accs, tc, w := newCompositeFixture(t, 2)
	tc.bills["ak1"] = &cloud.BillOverviewSummary{Currency: "USD", PretaxAmount: 0.10, OutstandingAmount: 0.10}
	tc.bills["ak2"] = &cloud.BillOverviewSummary{Currency: "USD", PretaxAmount: 0.05, OutstandingAmount: 0.05}

	// Sub-1-minute duration must be rejected.
	if _, err := st.SaveRotationGroup(app.RotationGroup{
		Name:    "too-short-duration",
		Mode:    "composite",
		Enabled: true,
		Plan:    app.RotationPlan{TriggerDurationHours: 0.005},
		Members: []app.RotationMember{{AccountID: accs[0].ID, Priority: 1}},
	}); err == nil || !strings.Contains(err.Error(), "值班时长红线至少需 1 分钟") {
		t.Fatalf("expected sub-minute duration rejected, got: %v", err)
	}

	// Mixed-case mode normalized and non-shift Hours cleared.
	hours24 := make([]int64, 24)
	for i := range hours24 {
		hours24[i] = accs[0].ID
	}
	saved, err := st.SaveRotationGroup(app.RotationGroup{
		Name:    "mixed-case-comp",
		Mode:    "  COMPOSITE ",
		Enabled: true,
		Plan: app.RotationPlan{
			Hours:                hours24,
			TriggerLogic:         "or",
			TriggerTrafficGB:     180,
			TriggerDurationHours: 72,
			TriggerBudgetLimit:   0.85,
			BudgetCurrency:       "USD",
		},
		Members: []app.RotationMember{
			{AccountID: accs[0].ID, Priority: 1},
			{AccountID: accs[1].ID, Priority: 2},
		},
	})
	if err != nil {
		t.Fatalf("SaveRotationGroup failed: %v", err)
	}
	if saved.Mode != "composite" || len(saved.Plan.Hours) != 0 {
		t.Fatalf("expected normalized composite mode and cleared Hours, got mode=%q hours=%v", saved.Mode, saved.Plan.Hours)
	}

	// SimulateBudgetRotation must use TriggerBudgetLimit when BudgetLimit == 0 on composite group.
	sim := w.SimulateBudgetRotation(context.Background(), *saved, accs, time.Date(2026, 12, 15, 12, 0, 0, 0, app.BeijingLocation))
	if len(sim.Steps) != 2 || math.Abs(sim.Steps[0].BudgetLimit-0.85) > 1e-6 {
		t.Fatalf("expected SimulateBudgetRotation to use TriggerBudgetLimit 0.85, got %+v", sim.Steps)
	}

	// Telegram rendering & keyboard for composite mode (normal and exhausted).
	_ = st.UpdateRotationRuntimeMeta(saved.ID, 0, 0, "budget_exhausted")
	tgBody := w.telegramRotations()
	if !strings.Contains(tgBody, "🛑 全员达月度红线") || !strings.Contains(tgBody, "流量≥180GB") || !strings.Contains(tgBody, "值班≥3天") || !strings.Contains(tgBody, "月费≥0.85 USD") {
		t.Fatalf("unexpected telegramRotations output for composite group:\n%s", tgBody)
	}
	kb := w.rotationsKeyboard()
	rows := kb["inline_keyboard"].([][]map[string]string)
	foundCompBtn := false
	for _, row := range rows {
		for _, btn := range row {
			if strings.Contains(btn["text"], "🔄 复合评估") && btn["callback_data"] == fmt.Sprintf("m:rotact:%d:budget", saved.ID) {
				foundCompBtn = true
			}
		}
	}
	if !foundCompBtn {
		t.Fatalf("expected composite button '🔄 复合评估' mapped to budget callback, got %+v", rows)
	}
}
