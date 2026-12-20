package inventory

import (
	"context"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
)

func TestSyncGroupPopulatesIPv6AndInternetChargeTypeAndPreservesResetDayAndBwSchedule(t *testing.T) {
	st, group := newInventoryStore(t)
	defer st.Close()

	now := time.Date(2026, 8, 10, 12, 0, 0, 0, app.BeijingLocation)
	// 1. Initial discovery populates PublicIPv6 and InternetChargeType.
	res, err := SyncGroup(context.Background(), st, group, &fakeClient{
		instances: []cloud.Instance{{
			ID:                 "i-v6-1",
			Name:               "dual-stack-node",
			Status:             "Running",
			PublicIP:           "203.0.113.10",
			PublicIPv6:         "2408:4000:100::10",
			InternetChargeType: "PayByTraffic",
			InternetBandwidth:  100,
		}},
	}, now, nil)
	if err != nil || res.RemoteCount != 1 {
		t.Fatalf("initial SyncGroup failed: res=%+v err=%v", res, err)
	}

	accounts, err := st.LoadAccounts(false)
	if err != nil || len(accounts) != 1 {
		t.Fatalf("LoadAccounts: %+v err=%v", accounts, err)
	}
	acc := accounts[0]
	if acc.PublicIPv6 != "2408:4000:100::10" || acc.InternetChargeType != "PayByTraffic" {
		t.Fatalf("expected IPv6 and InternetChargeType persisted, got ipv6=%q charge=%q", acc.PublicIPv6, acc.InternetChargeType)
	}

	// 2. Configure local v4 fields (TrafficResetDay and BwSchedule*).
	if err := st.UpdateAccountResetDay(acc.ID, 18); err != nil {
		t.Fatalf("UpdateAccountResetDay: %v", err)
	}
	if err := st.UpdateAccountBwSchedule(acc.ID, true, "23:00", "07:00", 5, 100); err != nil {
		t.Fatalf("UpdateAccountBwSchedule: %v", err)
	}
	if err := st.SetAccountBwScheduleActive(acc.ID, true); err != nil {
		t.Fatalf("SetAccountBwScheduleActive: %v", err)
	}

	// 3. Subsequent sync updates PublicIPv6 & InternetChargeType without blanking TrafficResetDay or BwSchedule*.
	if _, err := SyncGroup(context.Background(), st, group, &fakeClient{
		instances: []cloud.Instance{{
			ID:                 "i-v6-1",
			Name:               "dual-stack-node",
			Status:             "Running",
			PublicIP:           "203.0.113.10",
			PublicIPv6:         "2408:4000:100::20",
			InternetChargeType: "PayByBandwidth",
			InternetBandwidth:  10,
		}},
	}, now.Add(time.Minute), nil); err != nil {
		t.Fatalf("second SyncGroup: %v", err)
	}

	updated, err := st.Account(acc.ID, false)
	if err != nil {
		t.Fatalf("Account: %v", err)
	}
	if updated.PublicIPv6 != "2408:4000:100::20" || updated.InternetChargeType != "PayByBandwidth" {
		t.Fatalf("expected updated IPv6 and InternetChargeType, got ipv6=%q charge=%q", updated.PublicIPv6, updated.InternetChargeType)
	}
	if updated.TrafficResetDay != 18 ||
		!updated.BwScheduleEnabled ||
		updated.BwScheduleLowStart != "23:00" ||
		updated.BwScheduleLowEnd != "07:00" ||
		updated.BwScheduleLowMbps != 5 ||
		updated.BwScheduleNormalMbps != 100 ||
		!updated.BwScheduleActive {
		t.Fatalf("SyncGroup clobbered local v4 fields: %+v", updated)
	}

	// 4. Fallback Charge field and empty IPv6 preserve existing values.
	if _, err := SyncGroup(context.Background(), st, group, &fakeClient{
		instances: []cloud.Instance{{
			ID:                "i-v6-1",
			Name:              "dual-stack-node",
			Status:            "Running",
			PublicIP:          "203.0.113.10",
			InternetBandwidth: 10,
		}},
	}, now.Add(2*time.Minute), nil); err != nil {
		t.Fatalf("third SyncGroup: %v", err)
	}
	afterEmpty, err := st.Account(acc.ID, false)
	if err != nil {
		t.Fatalf("Account after empty sync: %v", err)
	}
	if afterEmpty.PublicIPv6 != "2408:4000:100::20" || afterEmpty.InternetChargeType != "PayByBandwidth" || afterEmpty.TrafficResetDay != 18 || !afterEmpty.BwScheduleEnabled || !afterEmpty.BwScheduleActive {
		t.Fatalf("empty cloud fields clobbered existing metadata: %+v", afterEmpty)
	}
}
