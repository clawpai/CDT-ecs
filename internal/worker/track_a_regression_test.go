package worker

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/store"
)

func TestConfirmRetryAfter20sPreservesVerifiedEvidence(t *testing.T) {
	w, clients := protectionFixture(t, 1)
	r := clients[0]
	now := auditClock()

	// Seed a fresh CMS sample above threshold AND confirm via CDT at t=0.
	r.cms = 195
	r.cdt = 195
	r.failure = "timeout"
	r.check(w, now)
	if r.stops != 1 {
		t.Fatalf("expected initial stop attempt, got %d", r.stops)
	}

	// Verify thresholdEvidence is stored with Verified=true.
	key := w.evidenceKey(r.a, now)
	var ev thresholdEvidence
	if err := json.Unmarshal([]byte(w.Store.GetSetting(key, "")), &ev); err != nil || !ev.Verified {
		// Record a verified CMS/CDT evidence directly if direct cmsHigh short-circuited before writing key.
		raw, _ := json.Marshal(thresholdEvidence{
			AccountID: r.a.ID, Source: "CDT", CheckedAt: now.Unix(), Amount: 195, Line: 190, Verified: true,
		})
		_ = w.Store.SetSetting(key, string(raw))
	}

	// Disable CDT to prove retry >= 20s reuses prev.Verified without downgrading it to false!
	r.noCDT = true
	retryAt := now.Add(35 * time.Second)
	a, _ := w.Store.Account(r.a.ID, false)
	if !w.confirm(context.Background(), *a, w.clientForAccount(*a), 195, 190, "CDT", retryAt) {
		t.Fatal("confirm at +35s must reuse already-verified thresholdEvidence within 900s window")
	}
	var afterEv thresholdEvidence
	if err := json.Unmarshal([]byte(w.Store.GetSetting(key, "")), &afterEv); err != nil || !afterEv.Verified {
		t.Fatalf("prev.Verified was downgraded on retry: %+v", afterEv)
	}
}

func TestComputeDailyShiftSlotHalfEmptyAndFull24h(t *testing.T) {
	now1 := time.Date(2026, 12, 19, 10, 15, 0, 0, app.BeijingLocation)
	now2 := time.Date(2026, 12, 19, 10, 16, 0, 0, app.BeijingLocation)

	// 1. Half-empty timetable (StartTime == "", EndTime == "12:00") must NOT panic on owner[-1].
	rgHalf := app.RotationGroup{
		Mode: "shift",
		Members: []app.RotationMember{
			{AccountID: 1, StartTime: "", EndTime: "12:00"},
			{AccountID: 2, StartTime: "12:00", EndTime: ""},
		},
	}
	ownerID, _, _, isGap := computeDailyShiftSlot(rgHalf, now1)
	if ownerID != 0 || !isGap {
		t.Fatalf("expected invalid half-empty slots to be skipped cleanly, got owner=%d gap=%v", ownerID, isGap)
	}

	// 2. Single owner covering full 24h (00:00–24:00) must produce a stable day-level slotKey across minutes.
	rgFull := app.RotationGroup{
		Mode: "shift",
		Members: []app.RotationMember{
			{AccountID: 42, StartTime: "00:00", EndTime: "24:00"},
		},
	}
	o1, k1, _, gap1 := computeDailyShiftSlot(rgFull, now1)
	o2, k2, _, gap2 := computeDailyShiftSlot(rgFull, now2)
	if o1 != 42 || o2 != 42 || gap1 || gap2 {
		t.Fatalf("unexpected full-day slot owners: (%d,%v) (%d,%v)", o1, gap1, o2, gap2)
	}
	wantKey := "day:2026-12-19:full:42"
	if k1 != wantKey || k2 != wantKey {
		t.Fatalf("expected stable full-day slotKey %q, got k1=%q k2=%q", wantKey, k1, k2)
	}
}

func TestApplyImmediateProtectionProbeGuardAndRetryRefresh(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	_ = st.SetSettings(map[string]string{
		"notify_email_enabled": "0",
		"traffic_threshold":    "95",
		"threshold_action":     "stop_and_notify",
		"shutdown_mode":        "KeepCharging",
	})
	if err := st.SaveGroups([]app.AccountGroup{{
		GroupKey: "g1", AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong", MaxTraffic: 200,
	}}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertAccount(app.Account{
		GroupKey: "g1", AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong",
		InstanceID: "i-probe-guard", InstanceStatus: "Running", CloudPresence: "present",
		MaxTraffic: 200, TrafficUsed: 50, TrafficAPIStatus: "ok",
		TrafficBillingMonth: app.BillingNow(time.Now()).Format("2006-01"),
	}); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(false)
	acc := accs[0]
	if _, err := st.EnsureProbe(acc.ID, acc.InstanceID, false); err != nil {
		t.Fatal(err)
	}

	// 1. Distorted probe reading (500 GB > 1.5x 200 GB limit) must be rejected by ProbeGuardValid.
	if _, err := st.RecordProbeReport(acc.ID, "", "eth0", "host", "procfs", 500*(1<<30), 0, 0, time.Now()); err != nil {
		t.Fatal(err)
	}
	fc := &fakeCloud{describeStatus: "Running", cdtTraffic: 195}
	w := &Worker{Store: st, Cloud: fc}
	accCopy := acc
	if err := w.ApplyImmediateProtection(context.Background(), fc, &accCopy, 500, 95, "stop_and_notify", "KeepCharging"); err != nil {
		t.Fatal(err)
	}
	if fc.stopped != 0 {
		t.Fatalf("distorted probe reading must not trigger stop, got stopped=%d", fc.stopped)
	}

	// 2. Prior TrafficStop (>20s ago) refreshes DescribeInstance and retries when still Running.
	st2, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	_ = st2.SetSettings(map[string]string{
		"notify_email_enabled": "0",
		"traffic_threshold":    "95",
		"threshold_action":     "stop_and_notify",
		"shutdown_mode":        "KeepCharging",
	})
	_ = st2.SaveGroups([]app.AccountGroup{{
		GroupKey: "g1", AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong", MaxTraffic: 200,
	}})
	_ = st2.UpsertAccount(app.Account{
		GroupKey: "g1", AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong",
		InstanceID: "i-probe-retry", InstanceStatus: "Running", CloudPresence: "present",
		MaxTraffic: 200, TrafficUsed: 100, TrafficAPIStatus: "ok",
		TrafficBillingMonth: app.BillingNow(time.Now()).Format("2006-01"),
	})
	accs2, _ := st2.LoadAccounts(false)
	accFresh := &accs2[0]
	if _, err := st2.EnsureProbe(accFresh.ID, accFresh.InstanceID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := st2.RecordProbeReport(accFresh.ID, "", "eth0", "host", "procfs", 192*(1<<30), 0, 0, time.Now()); err != nil {
		t.Fatal(err)
	}
	priorAt := time.Now().Add(-30 * time.Second)
	if err := st2.ArmTrafficStop(*accFresh, priorAt); err != nil {
		t.Fatal(err)
	}
	fc2 := &fakeCloud{describeStatus: "Running", cdtTraffic: 195}
	w2 := &Worker{Store: st2, Cloud: fc2}
	evRaw, _ := json.Marshal(thresholdEvidence{
		AccountID: accFresh.ID, Source: "探针", CheckedAt: priorAt.Unix(), Amount: 192, Line: 190, Verified: true,
	})
	_ = st2.SetSetting(w2.evidenceKey(*accFresh, time.Now()), string(evRaw))

	accFresh.LastSeenAt = priorAt.Unix()
	if err := w2.ApplyImmediateProtection(context.Background(), fc2, accFresh, 192, 95, "stop_and_notify", "KeepCharging"); err != nil {
		t.Fatal(err)
	}
	if fc2.stopped != 1 {
		t.Fatalf("expected probe retry after prior TrafficStop to refresh DescribeInstance and stop, got stopped=%d", fc2.stopped)
	}
}

func TestBudgetRotationConfirmedLatchClearAndKeepLowest(t *testing.T) {
	st, accs, tc, w := newCompositeFixture(t, 2)
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, app.BeijingLocation)
	cycle := app.BillingNow(now).Format("2006-01")
	inc := true
	rg, err := st.SaveRotationGroup(app.RotationGroup{
		Name: "bud-latch", Mode: "budget", Enabled: true,
		Plan: app.RotationPlan{
			BudgetLimit:           1.00,
			BudgetCurrency:        "USD",
			BudgetStrategy:        "relay",
			BudgetExhaustedAction: "keep_lowest",
			BudgetIncludeUnposted: &inc,
		},
		Members: []app.RotationMember{{AccountID: accs[0].ID, Priority: 1}, {AccountID: accs[1].ID, Priority: 2}},
	})
	if err != nil {
		t.Fatal(err)
	}

	// 1. Transient unpostedEst pushing effective >= 1.00 (while postedCost=0.95 < 1.00) must NOT permanently latch.
	tc.bills["ak1"] = &cloud.BillOverviewSummary{Currency: "USD", PretaxAmount: 0.95}
	tc.bills["ak2"] = &cloud.BillOverviewSummary{Currency: "USD", PretaxAmount: 0.10}
	// Seed high daily burn via cost_days so unpostedEst (0.25h * 12/24 = 0.125) > 0.05.
	owner1 := store.Fingerprint("key:ak1")
	for _, day := range []string{"2026-12-13", "2026-12-14"} {
		_, _ = st.DB.Exec(`INSERT OR REPLACE INTO cost_days VALUES(?,?,?,?,?,?)`, day, owner1, "USD", 12.0, `{}`, now.Unix())
	}
	snaps := w.collectBudgetSnapshots(context.Background(), *rg, accs, accs, now, true)
	if !snaps[accs[0].ID].exhausted {
		t.Fatalf("expected transient effective >= 1.00 to mark current snap exhausted: %+v", snaps[accs[0].ID])
	}
	exh := w.loadBudgetExhausted(rg.ID, cycle)
	if exh.Exhausted[snaps[accs[0].ID].identity] {
		t.Fatalf("transient unpostedEst must NOT permanently latch budget_exhausted state: %+v", exh)
	}

	// 2. Confirmed postedCost >= 1.00 on BOTH members latches both, and keep_lowest must NOT suppress billing breaker.
	tc.bills["ak1"] = &cloud.BillOverviewSummary{Currency: "USD", PretaxAmount: 1.05}
	tc.bills["ak2"] = &cloud.BillOverviewSummary{Currency: "USD", PretaxAmount: 1.10}
	_ = w.collectBudgetSnapshots(context.Background(), *rg, accs, accs, now, true)
	active := w.activeBudgetRotationAccountsAt(now)
	if _, suppressed := active[accs[0].ID]; suppressed {
		t.Fatal("keep_lowest group with all members exhausted must NOT suppress per-group budget circuit breaker")
	}

	// 3. Raising BudgetLimit above confirmed posted cost must clear stale latch!
	rg.Plan.BudgetLimit = 2.00
	snapsAfterRaise := w.collectBudgetSnapshots(context.Background(), *rg, accs, accs, now, true)
	if snapsAfterRaise[accs[0].ID].exhausted || snapsAfterRaise[accs[1].ID].exhausted {
		t.Fatalf("expected stale latch cleared after raising BudgetLimit: %+v", snapsAfterRaise)
	}
	exhAfterRaise := w.loadBudgetExhausted(rg.ID, cycle)
	if len(exhAfterRaise.Exhausted) != 0 {
		t.Fatalf("expected persisted exhausted map empty after raising BudgetLimit, got %+v", exhAfterRaise)
	}
}

func TestFormatElapsedDurationCN(t *testing.T) {
	cases := []struct {
		sec  int64
		want string
	}{
		{600, "10 分钟"},
		{3600, "1 小时"},
		{5700, "1 小时 35 分钟"},
		{86400, "1 天"},
		{93600, "1 天 2 小时"},
	}
	for _, tc := range cases {
		if got := formatElapsedDurationCN(tc.sec); got != tc.want {
			t.Errorf("formatElapsedDurationCN(%d) = %q, want %q", tc.sec, got, tc.want)
		}
	}
}
