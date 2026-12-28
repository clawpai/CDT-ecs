package store

import (
	"fmt"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
)

func TestRunWindowSaveValidationAndAnchor(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for i := 1; i <= 2; i++ {
		_ = st.UpsertAccount(app.Account{
			AccessKeyID: fmt.Sprintf("AK-SW%d", i), AccessKeySecret: "sec", RegionID: "cn-hongkong",
			InstanceID: fmt.Sprintf("i-sw-%d", i), GroupKey: fmt.Sprintf("gsw-%d", i),
			MaxTraffic: 200, InstanceStatus: "Running", CloudPresence: "present",
		})
	}
	accs, _ := st.LoadAccounts(false)
	a1, a2 := accs[0], accs[1]
	members := []app.RotationMember{{AccountID: a1.ID, Priority: 1}, {AccountID: a2.ID, Priority: 2}}
	base := app.RotationGroup{Name: "Win", Mode: "shift", Enabled: true, ShiftHours: 24, Members: members}

	// start == end rejected; wrong cycle length rejected; timetable conflict rejected.
	bad := base
	bad.Plan = app.RotationPlan{RunWindowEnabled: true, RunWindowStart: "10:00", RunWindowEnd: "10:00"}
	if _, err := st.SaveRotationGroup(bad); err == nil {
		t.Fatal("start==end must be rejected")
	}
	bad = base
	bad.ShiftHours = 12
	bad.Plan = app.RotationPlan{RunWindowEnabled: true, RunWindowStart: "10:00", RunWindowEnd: "02:30"}
	if _, err := st.SaveRotationGroup(bad); err == nil {
		t.Fatal("window with ShiftHours != 24 must be rejected")
	}
	bad = base
	bad.Members = []app.RotationMember{
		{AccountID: a1.ID, Priority: 1, StartTime: "00:00", EndTime: "12:00"},
		{AccountID: a2.ID, Priority: 2, StartTime: "12:00", EndTime: "24:00"},
	}
	bad.Plan = app.RotationPlan{RunWindowEnabled: true, RunWindowStart: "10:00", RunWindowEnd: "02:30"}
	if _, err := st.SaveRotationGroup(bad); err == nil {
		t.Fatal("window + timetable must be rejected")
	}

	// Enable: anchor is set to the current/next window, first member on duty.
	good := base
	good.Plan = app.RotationPlan{RunWindowEnabled: true, RunWindowStart: "10:00", RunWindowEnd: "02:30"}
	created, err := st.SaveRotationGroup(good)
	if err != nil {
		t.Fatal(err)
	}
	if created.Plan.RunWindowAnchorAccountID != a1.ID || created.Plan.RunWindowAnchorDate == "" {
		t.Fatalf("anchor not set: %+v", created.Plan)
	}
	if !created.RunWindowEnabled || created.RunWindowStart != "10:00" || created.RunWindowNextAt == 0 {
		t.Fatalf("list mirror missing: %+v", created)
	}
	anchorDate := created.Plan.RunWindowAnchorDate

	// Re-save while enabled (payload omits anchor): anchor preserved.
	again := *created
	again.Plan.RunWindowAnchorDate = ""
	again.Plan.RunWindowAnchorAccountID = 0
	saved, err := st.SaveRotationGroup(again)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Plan.RunWindowAnchorDate != anchorDate || saved.Plan.RunWindowAnchorAccountID != a1.ID {
		t.Fatalf("anchor not preserved: %+v", saved.Plan)
	}

	// Disable: values preserved. Re-enable with a2 active: re-anchors to a2
	// so enabling never causes a surprise swap.
	off := *saved
	off.Plan.RunWindowEnabled = false
	saved, err = st.SaveRotationGroup(off)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Plan.RunWindowEnabled || saved.Plan.RunWindowStart != "10:00" || saved.Plan.RunWindowEnd != "02:30" {
		t.Fatalf("disabled window values not preserved: %+v", saved.Plan)
	}
	_ = st.UpdateRotationActive(saved.ID, a2.ID, "manual", time.Now())
	on := *saved
	on.Plan.RunWindowEnabled = true
	saved, err = st.SaveRotationGroup(on)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Plan.RunWindowAnchorAccountID != a2.ID {
		t.Fatalf("re-enable must anchor to active member a2, got %+v", saved.Plan)
	}

	// Old plan JSON without window fields loads as disabled (backward compat).
	if _, err := st.DB.Exec(`UPDATE rotation_groups SET plan='{"port":0,"grace":0,"warm":0,"cooldown":0,"hours":[],"simulate":false}' WHERE id=?`, saved.ID); err != nil {
		t.Fatal(err)
	}
	loaded, err := st.GetRotationGroup(saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.RunWindowEnabled || loaded.Plan.RunWindowEnabled {
		t.Fatal("old plan must load with window disabled")
	}
}
