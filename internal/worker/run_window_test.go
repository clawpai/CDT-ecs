package worker

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/store"
)

// Fixed 24h cycle + daily running window 10:00-02:30 (cross-midnight):
// outside stops every member and starts nothing; the next window start opens
// that date's duty member directly (anchor 2026-12-26 = a1, so 12-27 = a2).
func TestRunWindowOutsideStopsAllInsideOpensDutyOnly(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for i := 1; i <= 2; i++ {
		_ = st.UpsertAccount(app.Account{
			AccessKeyID: fmt.Sprintf("AK-W%d", i), AccessKeySecret: "sec", RegionID: "cn-hongkong",
			InstanceID: fmt.Sprintf("i-win-%d", i), InstanceName: fmt.Sprintf("win-%d", i),
			GroupKey: fmt.Sprintf("gw-%d", i), MaxTraffic: 200, TrafficUsed: 10,
			PublicIP: fmt.Sprintf("203.0.113.%d", 20+i), InstanceStatus: "Running", CloudPresence: "present",
		})
	}
	accs, _ := st.LoadAccounts(false)
	a1, a2 := accs[0], accs[1]
	created, err := st.SaveRotationGroup(app.RotationGroup{
		Name: "Window-Shift", Mode: "shift", Enabled: true, ShiftHours: 24,
		Members: []app.RotationMember{
			{AccountID: a1.ID, Priority: 1},
			{AccountID: a2.ID, Priority: 2},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	rg, _ := st.GetRotationGroup(created.ID)
	rg.Plan.RunWindowEnabled = true
	rg.Plan.RunWindowStart = "10:00"
	rg.Plan.RunWindowEnd = "02:30"
	rg.Plan.RunWindowAnchorDate = "2026-12-26"
	rg.Plan.RunWindowAnchorAccountID = a1.ID
	rg.ActiveAccountID = a1.ID
	_ = st.UpdateRotationActive(rg.ID, a1.ID, "init", time.Date(2026, 12, 26, 10, 0, 0, 0, app.BeijingLocation))

	mock := newCDTMockCloud()
	mock.instStatus[a1.InstanceID] = "Running"
	mock.instStatus[a2.InstanceID] = "Running"
	mock.instPublicIP[a1.InstanceID] = a1.PublicIP
	mock.instPublicIP[a2.InstanceID] = a2.PublicIP
	w := &Worker{Store: st, Cloud: mock}
	accMap := func() map[int64]app.Account {
		list, _ := st.LoadAccounts(false)
		return map[int64]app.Account{list[0].ID: list[0], list[1].ID: list[1]}
	}

	// 2026-12-27 03:00 Beijing: outside the window -> stop all, start none.
	outside := time.Date(2026, 12, 27, 3, 0, 0, 0, app.BeijingLocation)
	if _, err := w.reconcileOneRotation(context.Background(), *rg, accMap(), outside, 95, "StopCharging", false); err != nil {
		t.Fatal(err)
	}
	if len(mock.started) != 0 {
		t.Fatalf("outside window must not start anything, started=%v", mock.started)
	}
	if len(mock.stopped) != 2 {
		t.Fatalf("outside window must stop both members, stopped=%v", mock.stopped)
	}
	saved, _ := st.GetRotationGroup(rg.ID)
	if saved.Phase != "window_off" || saved.ActiveAccountID != 0 {
		t.Fatalf("phase=%s active=%d, want window_off/0", saved.Phase, saved.ActiveAccountID)
	}
	wantNext := time.Date(2026, 12, 27, 10, 0, 0, 0, app.BeijingLocation).Unix()
	if saved.NextSwitchAt != wantNext {
		t.Fatalf("nextSwitchAt=%d want %d (next window start)", saved.NextSwitchAt, wantNext)
	}

	// Settle stopping -> stopped, then 10:00 window start: duty is a2 only.
	_ = st.SetInstanceStatus(a1.ID, "Stopped")
	_ = st.SetInstanceStatus(a2.ID, "Stopped")
	mock.started, mock.stopped = nil, nil
	rg.ActiveAccountID = 0
	inside := time.Date(2026, 12, 27, 10, 0, 0, 0, app.BeijingLocation)
	if _, err := w.reconcileOneRotation(context.Background(), *rg, accMap(), inside, 95, "StopCharging", false); err != nil {
		t.Fatal(err)
	}
	if len(mock.started) != 1 || mock.started[0] != a2.InstanceID {
		t.Fatalf("window start must open duty a2 only, started=%v", mock.started)
	}
	if len(mock.stopped) != 0 {
		t.Fatalf("off-duty a1 already stopped, nothing else to stop: %v", mock.stopped)
	}
	saved, _ = st.GetRotationGroup(rg.ID)
	if saved.ActiveAccountID != a2.ID || saved.Phase != "normal" {
		t.Fatalf("active=%d phase=%s, want a2/normal", saved.ActiveAccountID, saved.Phase)
	}
	wantEnd := time.Date(2026, 12, 28, 2, 30, 0, 0, app.BeijingLocation).Unix()
	if saved.NextSwitchAt != wantEnd {
		t.Fatalf("nextSwitchAt=%d want %d (window end)", saved.NextSwitchAt, wantEnd)
	}

	// Same window later (post-midnight part): duty stays a2, no churn.
	rg.ActiveAccountID = a2.ID
	mock.started, mock.stopped = nil, nil
	afterMidnight := time.Date(2026, 12, 28, 1, 0, 0, 0, app.BeijingLocation)
	if _, err := w.reconcileOneRotation(context.Background(), *rg, accMap(), afterMidnight, 95, "StopCharging", false); err != nil {
		t.Fatal(err)
	}
	if len(mock.started) != 0 || len(mock.stopped) != 0 {
		t.Fatalf("post-midnight same window must not churn: started=%v stopped=%v", mock.started, mock.stopped)
	}
}
