package worker

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/store"
)

type throttleStubClient struct {
	advancedStubClient
	bwCalls []int
}

func (c *throttleStubClient) ModifyBandwidth(ctx context.Context, region, instanceID, publicIPMode, eipAllocID string, bandwidth int) error {
	c.bwCalls = append(c.bwCalls, bandwidth)
	return nil
}

func TestAutoThrottleLifecycleAndSafetyGuards(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if err := st.SaveGroups([]app.AccountGroup{{
		GroupKey: "g-hk", AccessKeyID: "AK-T", AccessKeySecret: "SEC-T",
		RegionID: "cn-hongkong", MaxTraffic: 200,
	}}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertAccount(app.Account{
		GroupKey: "g-hk", AccessKeyID: "AK-T", AccessKeySecret: "SEC-T",
		RegionID: "cn-hongkong", InstanceID: "i-throttle-1", InstanceStatus: "Running", CloudPresence: "present",
		MaxTraffic: 200, PublicIPMode: "eip", EIPAllocationID: "eip-123", InternetChargeType: "PayByBandwidth", InternetBandwidth: 500,
	}); err != nil {
		t.Fatal(err)
	}
	accs, err := st.LoadAccounts(false)
	if err != nil || len(accs) != 1 {
		t.Fatalf("load accounts: %v len=%d", err, len(accs))
	}
	acc := accs[0]

	stub := &throttleStubClient{}
	w := &Worker{Store: st, Cloud: stub}
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, app.BeijingLocation)

	// 1. Default OFF must not throttle.
	acted, err := w.ApplyAutoThrottle(context.Background(), stub, &acc, now, 88, 95, "探针")
	if err != nil || acted || len(stub.bwCalls) != 0 {
		t.Fatalf("expected no throttle when disabled, got acted=%v calls=%v err=%v", acted, stub.bwCalls, err)
	}

	// 2. Enable auto_throttle (85% -> 50 Mbps), dry_run=1 must skip.
	_ = st.SetSettings(map[string]string{
		"auto_throttle_enabled": "1",
		"auto_throttle_percent": "85",
		"auto_throttle_mbps":    "50",
		"dry_run":               "1",
	})
	acted, err = w.ApplyAutoThrottle(context.Background(), stub, &acc, now, 88, 95, "探针")
	if err != nil || acted || len(stub.bwCalls) != 0 {
		t.Fatalf("expected dry_run skip, got acted=%v calls=%v err=%v", acted, stub.bwCalls, err)
	}

	// 3. Turn off dry_run -> throttles 500 -> 50 Mbps and persists original bandwidth.
	_ = st.SetSetting("dry_run", "0")
	acted, err = w.ApplyAutoThrottle(context.Background(), stub, &acc, now, 88, 95, "探针")
	if err != nil || !acted || len(stub.bwCalls) != 1 || stub.bwCalls[0] != 50 {
		t.Fatalf("expected throttle to 50 Mbps, got acted=%v calls=%v err=%v", acted, stub.bwCalls, err)
	}
	rec := ReadThrottleRecord(st, acc.ID)
	if rec == nil || rec.OrigBandwidth != 500 || rec.ThrottledTo != 50 || rec.Month != "2026-12" {
		t.Fatalf("unexpected throttle record: %+v", rec)
	}
	updatedAcc, _ := st.Account(acc.ID, false)
	if updatedAcc.InternetBandwidth != 50 {
		t.Fatalf("expected DB bandwidth 50, got %d", updatedAcc.InternetBandwidth)
	}

	// 4. Repeat call in same month is idempotent (no extra ModifyBandwidth call).
	acted, err = w.ApplyAutoThrottle(context.Background(), stub, &acc, now.Add(time.Minute), 90, 95, "探针")
	if err != nil || acted || len(stub.bwCalls) != 1 {
		t.Fatalf("expected idempotent skip, got acted=%v calls=%v err=%v", acted, stub.bwCalls, err)
	}

	// 5. Next billing month auto-recovery restores original 500 Mbps.
	nextMonth := time.Date(2027, 1, 1, 0, 5, 0, 0, app.BeijingLocation)
	w.autoRecoverThrottledBandwidths(context.Background(), nextMonth)
	if len(stub.bwCalls) != 2 || stub.bwCalls[1] != 500 {
		t.Fatalf("expected next-month auto restore to 500 Mbps, calls=%v", stub.bwCalls)
	}
	if ReadThrottleRecord(st, acc.ID) != nil {
		t.Fatalf("expected throttle record cleared after restore")
	}

	// 6. Shared bandwidth package must be skipped safely.
	_ = st.SetSetting(ThrottleKey(acc.ID), "")
	_ = st.UpdateNetwork(acc.ID, map[string]any{"internet_max_bandwidth_out": 500})
	obs := st.Observation(acc.ID)
	obs.Mode = "共享带宽 · 主流量"
	_ = st.Observe(acc, nextMonth, obs)
	acc2, _ := st.Account(acc.ID, false)
	acted, err = w.ApplyAutoThrottle(context.Background(), stub, acc2, nextMonth, 88, 95, "CMS")
	if err != nil || acted || len(stub.bwCalls) != 2 {
		t.Fatalf("shared bandwidth package must be skipped, got acted=%v calls=%v", acted, stub.bwCalls)
	}

	// 7. Manual RestoreThrottledBandwidth restores saved record cleanly.
	raw, _ := json.Marshal(ThrottleRecord{OrigBandwidth: 500, ThrottledTo: 50, Month: "2027-01", At: nextMonth.Unix()})
	_ = st.SetSetting(ThrottleKey(acc.ID), string(raw))
	_ = st.UpdateNetwork(acc.ID, map[string]any{"internet_max_bandwidth_out": 50})
	if _, err := RestoreThrottledBandwidth(context.Background(), st, stub, acc2); err == nil {
		t.Fatal("shared bandwidth restore accepted")
	}
	obs.Mode = "EIP"
	_ = st.Observe(acc, nextMonth, obs)
	restored, err := RestoreThrottledBandwidth(context.Background(), st, stub, acc2)
	if err != nil || restored != 500 || stub.bwCalls[len(stub.bwCalls)-1] != 500 {
		t.Fatalf("expected manual restore 500, got %d err=%v calls=%v", restored, err, stub.bwCalls)
	}
}

func TestPoolNearThresholdPercentSharedSiblings(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now()
	month := app.BillingNow(now).Format("2006-01")
	_ = st.SaveGroups([]app.AccountGroup{
		{GroupKey: "hk", AccessKeyID: "AK-SHARE", AccessKeySecret: "S", RegionID: "cn-hongkong", MaxTraffic: 200},
		{GroupKey: "sg", AccessKeyID: "AK-SHARE", AccessKeySecret: "S", RegionID: "ap-southeast-1", MaxTraffic: 200},
	})
	_ = st.UpsertAccount(app.Account{GroupKey: "hk", AccessKeyID: "AK-SHARE", AccessKeySecret: "S", RegionID: "cn-hongkong", InstanceID: "i-hk", InstanceStatus: "Running", CloudPresence: "present", MaxTraffic: 200})
	_ = st.UpsertAccount(app.Account{GroupKey: "sg", AccessKeyID: "AK-SHARE", AccessKeySecret: "S", RegionID: "ap-southeast-1", InstanceID: "i-sg", InstanceStatus: "Running", CloudPresence: "present", MaxTraffic: 200})
	accs, _ := st.LoadAccounts(false)
	for _, a := range accs {
		_ = st.UpdateAccountStatus(a.ID, 95, "Running", now.Unix(), map[string]any{
			"traffic_api_status":    "ok",
			"traffic_billing_month": month,
		})
	}
	accs, _ = st.LoadAccounts(false)
	w := &Worker{Store: st}
	pct := w.poolNearThresholdPercent(accs[0], now)
	if pct < 94.9 || pct > 95.1 {
		t.Fatalf("expected shared pool percent ~95%% (95+95 / 200), got %.2f%%", pct)
	}
}
