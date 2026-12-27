package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/notify"
	"github.com/clawpai/CDT-ecs/internal/store"
)

// ============================================================================
// Deliverable 2: Dual-Stack AAAA / BOTH DDNS Sync
// ============================================================================

func TestDualStackDDNSSyncAccountAndGroup(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	setupTestDDNS(t, st)

	// Two healthy running dual-stack nodes + one stopped node + one IPv4-only node.
	mustUpsert := func(a app.Account) int64 {
		t.Helper()
		if err := st.UpsertAccount(a); err != nil {
			t.Fatal(err)
		}
		list, _ := st.LoadAccounts(false)
		for _, item := range list {
			if item.InstanceID == a.InstanceID {
				return item.ID
			}
		}
		t.Fatalf("account %s not found", a.InstanceID)
		return 0
	}

	idDual1 := mustUpsert(app.Account{
		AccessKeyID: "ak1", AccessKeySecret: "sk1", RegionID: "cn-hongkong", GroupKey: "g1",
		InstanceID: "i-dual-1", InstanceName: "dual1", InstanceStatus: "Running",
		PublicIP: "203.0.113.11", PublicIPv6: "2408:4000:100::11", CloudPresence: "present",
	})
	idDual2 := mustUpsert(app.Account{
		AccessKeyID: "ak1", AccessKeySecret: "sk1", RegionID: "cn-hongkong", GroupKey: "g1",
		InstanceID: "i-dual-2", InstanceName: "dual2", InstanceStatus: "Running",
		PublicIP: "203.0.113.12", PublicIPv6: "2408:4000:100::12", CloudPresence: "present",
	})
	idLinkLocal := mustUpsert(app.Account{
		AccessKeyID: "ak1", AccessKeySecret: "sk1", RegionID: "cn-hongkong", GroupKey: "g1",
		InstanceID: "i-v4only", InstanceName: "v4only", InstanceStatus: "Running",
		PublicIP: "203.0.113.13", PublicIPv6: "fe80::1", CloudPresence: "present",
	})
	idStopped := mustUpsert(app.Account{
		AccessKeyID: "ak1", AccessKeySecret: "sk1", RegionID: "cn-hongkong", GroupKey: "g1",
		InstanceID: "i-stopped", InstanceName: "stopped", InstanceStatus: "Stopped",
		PublicIP: "203.0.113.14", PublicIPv6: "2408:4000:100::14", CloudPresence: "present",
	})

	var mu sync.Mutex
	var callsA []string
	var callsAAAA []string
	w := &Worker{
		Store: st,
		SyncDNSFunc: func(_ context.Context, name string, ips []string, _ bool) error {
			mu.Lock()
			callsA = append(callsA, name+"="+strings.Join(ips, ","))
			mu.Unlock()
			return nil
		},
		SyncDNSAAAAFunc: func(_ context.Context, name string, ipv6s []string, _ bool) error {
			mu.Lock()
			callsAAAA = append(callsAAAA, name+"="+strings.Join(ipv6s, ","))
			mu.Unlock()
			return nil
		},
	}

	// 1. RecordType "A" (default): syncs A only.
	recA, err := st.SaveDNSRecord(app.DNSRecord{
		Record: "v4.example.com", TargetKind: "account", TargetID: idDual1, RecordType: "A", TTL: 60,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.syncSingleDNSRecord(t.Context(), *recA, true, 0, nil); err != nil {
		t.Fatalf("sync A: %v", err)
	}
	gotA, _ := st.GetDNSRecord(recA.ID)
	if gotA.LastStatus != "ok" || gotA.LastIP != "203.0.113.11" || gotA.LastIPv6 != "" {
		t.Fatalf("unexpected A record state: %+v", gotA)
	}

	// 2. RecordType "AAAA": syncs AAAA only and stores LastIPv6 via UpdateDNSRecordSyncDual.
	recAAAA, err := st.SaveDNSRecord(app.DNSRecord{
		Record: "v6.example.com", TargetKind: "account", TargetID: idDual1, RecordType: "AAAA", TTL: 60,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.syncSingleDNSRecord(t.Context(), *recAAAA, true, 0, nil); err != nil {
		t.Fatalf("sync AAAA: %v", err)
	}
	gotAAAA, _ := st.GetDNSRecord(recAAAA.ID)
	if gotAAAA.LastStatus != "ok" || gotAAAA.LastIPv6 != "2408:4000:100::11" || gotAAAA.LastIP != "" {
		t.Fatalf("unexpected AAAA record state: %+v", gotAAAA)
	}

	// 3. RecordType "BOTH" on dual-stack account: syncs A + AAAA and stores both LastIP and LastIPv6.
	recBoth, err := st.SaveDNSRecord(app.DNSRecord{
		Record: "dual.example.com", TargetKind: "account", TargetID: idDual1, RecordType: "BOTH", TTL: 60,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.syncSingleDNSRecord(t.Context(), *recBoth, true, 0, nil); err != nil {
		t.Fatalf("sync BOTH dual-stack: %v", err)
	}
	gotBoth, _ := st.GetDNSRecord(recBoth.ID)
	if gotBoth.LastStatus != "ok" || gotBoth.LastIP != "203.0.113.11" || gotBoth.LastIPv6 != "2408:4000:100::11" || gotBoth.LastError != "" {
		t.Fatalf("unexpected BOTH dual-stack state: %+v", gotBoth)
	}

	// 4. RecordType "BOTH" on target lacking public IPv6 (fe80::1 rejected as link-local):
	//    IPv4 succeeds, does NOT fail cutover, marks "ok" with informative note and preserves LastIP!
	recNoV6, err := st.SaveDNSRecord(app.DNSRecord{
		Record: "v4only.example.com", TargetKind: "account", TargetID: idLinkLocal, RecordType: "BOTH", TTL: 60,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.syncSingleDNSRecord(t.Context(), *recNoV6, true, 0, nil); err != nil {
		t.Fatalf("BOTH without public IPv6 must not fail IPv4 cutover, got err: %v", err)
	}
	gotNoV6, _ := st.GetDNSRecord(recNoV6.ID)
	if gotNoV6.LastStatus != "ok" || gotNoV6.LastIP != "203.0.113.13" || gotNoV6.LastError != "IPv4 已同步，目标暂无公网 IPv6" {
		t.Fatalf("unexpected BOTH missing-IPv6 state: %+v", gotNoV6)
	}

	// 5. Group round_robin dual-stack: SyncBoundDNSForGroup + groupDesiredDNSIPv6s
	//    collects public IPv6s from exact same healthy member set (excluding stopped & link-local).
	rg, err := st.SaveRotationGroup(app.RotationGroup{
		Name:    "dual-rr",
		Mode:    "balance",
		Enabled: true,
		DNSMode: "round_robin",
		Members: []app.RotationMember{
			{AccountID: idDual1, Priority: 1},
			{AccountID: idDual2, Priority: 2},
			{AccountID: idLinkLocal, Priority: 3},
			{AccountID: idStopped, Priority: 4},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateRotationActive(rg.ID, idDual1, "test active", time.Now()); err != nil {
		t.Fatal(err)
	}
	rg, _ = st.GetRotationGroup(rg.ID)
	recGroupBoth, err := st.SaveDNSRecord(app.DNSRecord{
		Record: "pool.example.com", TargetKind: "group", TargetID: rg.ID, RecordType: "BOTH", TTL: 60,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.SyncBoundDNSForGroup(t.Context(), *rg, []string{"203.0.113.11", "203.0.113.12", "203.0.113.13"}, true); err != nil {
		t.Fatalf("SyncBoundDNSForGroup dual-stack: %v", err)
	}
	gotGrp, _ := st.GetDNSRecord(recGroupBoth.ID)
	if gotGrp.LastStatus != "ok" ||
		gotGrp.LastIP != "203.0.113.11,203.0.113.12,203.0.113.13" ||
		gotGrp.LastIPv6 != "2408:4000:100::11,2408:4000:100::12" {
		t.Fatalf("unexpected group dual-stack state: %+v", gotGrp)
	}

	// Verify SyncBoundDNSForAccount propagates to bound BOTH records.
	acc1, _ := st.Account(idDual1, false)
	acc1.PublicIPv6 = "2408:4000:100::99"
	_ = st.UpdateAccountNetworkMeta(idDual1, "2408:4000:100::99", "PayByTraffic")
	if err := w.SyncBoundDNSForAccount(t.Context(), *acc1, true, false); err != nil {
		t.Fatalf("SyncBoundDNSForAccount: %v", err)
	}
	gotBothAfter, _ := st.GetDNSRecord(recBoth.ID)
	if gotBothAfter.LastIPv6 != "2408:4000:100::99" {
		t.Fatalf("expected SyncBoundDNSForAccount to update LastIPv6, got %+v", gotBothAfter)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(callsA) < 4 || len(callsAAAA) < 4 {
		t.Fatalf("expected both A and AAAA calls recorded, got A=%v AAAA=%v", callsA, callsAAAA)
	}
}

// ============================================================================
// Deliverable 3: Custom Traffic Cycle Reset Day
// ============================================================================

type resetDayCaptureCloud struct {
	fakeCloud
	mu          sync.Mutex
	capturedMin []int64
	rawBytes    float64
	sampleAtMS  int64
}

func (c *resetDayCaptureCloud) CurrentMonthTrafficForRegion(_ context.Context, _, _, _ string, startMS, _ int64) (float64, int64, int, error) {
	c.mu.Lock()
	c.capturedMin = append(c.capturedMin, startMS)
	c.mu.Unlock()
	return c.rawBytes, c.sampleAtMS, 1, nil
}

func TestCustomTrafficResetDaySamplingAndHighSampleRecheck(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// Account 1: default reset day (1 / 0)
	if err := st.UpsertAccount(app.Account{
		AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong", GroupKey: "g1",
		InstanceID: "i-cal", InstanceStatus: "Running", MaxTraffic: 100, TrafficResetDay: 1, CloudPresence: "present",
	}); err != nil {
		t.Fatal(err)
	}
	// Account 2: custom reset day 15
	if err := st.UpsertAccount(app.Account{
		AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong", GroupKey: "g2",
		InstanceID: "i-custom", InstanceStatus: "Running", MaxTraffic: 100, TrafficResetDay: 15, CloudPresence: "present",
	}); err != nil {
		t.Fatal(err)
	}
	accounts, _ := st.LoadAccounts(false)
	var accDefault, accCustom app.Account
	for _, a := range accounts {
		if a.InstanceID == "i-cal" {
			accDefault = a
		} else {
			accCustom = a
		}
	}

	// Test before resetDay (Aug 10 -> calendar Aug 1, custom Jul 15).
	beforeNow := time.Date(2026, 8, 10, 12, 0, 0, 0, app.BeijingLocation)
	cli := &resetDayCaptureCloud{
		rawBytes:   50 * (1 << 30),
		sampleAtMS: beforeNow.Add(-time.Minute).UnixMilli(),
	}
	w := &Worker{Store: st, Cloud: cli}

	if _, err := w.SampleTraffic(t.Context(), cli, accDefault, beforeNow); err != nil {
		t.Fatalf("SampleTraffic default: %v", err)
	}
	if _, err := w.SampleTraffic(t.Context(), cli, accCustom, beforeNow); err != nil {
		t.Fatalf("SampleTraffic custom before resetDay: %v", err)
	}

	// Test on/after resetDay (Aug 20 -> custom Aug 15).
	afterNow := time.Date(2026, 8, 20, 12, 0, 0, 0, app.BeijingLocation)
	cli.sampleAtMS = afterNow.Add(-time.Minute).UnixMilli()
	if _, err := w.SampleTraffic(t.Context(), cli, accCustom, afterNow); err != nil {
		t.Fatalf("SampleTraffic custom after resetDay: %v", err)
	}

	wantDefaultStart := time.Date(2026, 8, 1, 0, 0, 0, 0, app.BeijingLocation).UnixMilli()
	wantCustomBefore := time.Date(2026, 7, 15, 0, 0, 0, 0, app.BeijingLocation).UnixMilli()
	wantCustomAfter := time.Date(2026, 8, 15, 0, 0, 0, 0, app.BeijingLocation).UnixMilli()

	cli.mu.Lock()
	got := append([]int64(nil), cli.capturedMin...)
	cli.mu.Unlock()
	if len(got) != 3 || got[0] != wantDefaultStart || got[1] != wantCustomBefore || got[2] != wantCustomAfter {
		t.Fatalf("unexpected CMS window starts: got=%v want=[%d %d %d]", got, wantDefaultStart, wantCustomBefore, wantCustomAfter)
	}

	// Verify ledger keys match cycleKey ("2026-08", "2026-07-15", "2026-08-15").
	if u, err := st.InstanceTrafficUsage(accCustom.ID, accCustom.InstanceID, "2026-07-15"); err != nil || u.TrafficBytes <= 0 {
		t.Fatalf("expected custom cycle ledger 2026-07-15, got %+v err=%v", u, err)
	}
	if u, err := st.InstanceTrafficUsage(accCustom.ID, accCustom.InstanceID, "2026-08-15"); err != nil || u.TrafficBytes <= 0 {
		t.Fatalf("expected custom cycle ledger 2026-08-15, got %+v err=%v", u, err)
	}

	// Verify nonCDTProtectionTrafficAt honors custom TrafficBillingMonth cycleKey ("2026-07-15").
	accCustom.TrafficUsed = 60
	accCustom.TrafficBillingMonth = "2026-07-15"
	accCustom.TrafficAPIStatus = "ok"
	gb, src, ok := w.nonCDTProtectionTrafficAt(accCustom, 60, true, beforeNow)
	if !ok || src != "CMS" || gb != 60 {
		t.Fatalf("nonCDTProtectionTrafficAt did not honor custom cycle key: gb=%v src=%q ok=%v", gb, src, ok)
	}

	// Verify high_samples.go recheckHighSample also uses custom cycle start!
	_ = st.SetSetting("traffic_threshold", "95")
	_ = st.SetSetting("threshold_action", "stop_and_notify")
	accCustom.TrafficUsed = 98
	accCustom.TrafficBillingMonth = "2026-07-15"
	accCustom.LastSeenAt = beforeNow.Unix()
	_ = st.SaveObservation(accCustom)
	_ = st.Observe(accCustom, beforeNow, store.Observation{
		Month: "2026-08",
		CMSAt: beforeNow.Add(-2 * time.Minute).Unix(),
		CMSGB: 98,
	})
	ev := thresholdEvidence{
		AccountID: accCustom.ID,
		Source:    "CMS",
		CheckedAt: beforeNow.Add(-15 * time.Second).Unix(),
		SampleAt:  beforeNow.Add(-2 * time.Minute).Unix(),
		Amount:    98,
		Line:      95,
		Verified:  false,
	}
	rawEv, _ := json.Marshal(ev)
	_ = st.SetSetting(w.evidenceKey(accCustom, beforeNow), string(rawEv))

	cli.rawBytes = 99 * (1 << 30)
	cli.sampleAtMS = beforeNow.Add(-10 * time.Second).UnixMilli()
	cli.mu.Lock()
	cli.capturedMin = nil
	cli.mu.Unlock()

	w.recheckHighSample(t.Context(), beforeNow, ev)
	cli.mu.Lock()
	recheckStarts := append([]int64(nil), cli.capturedMin...)
	cli.mu.Unlock()
	if len(recheckStarts) != 1 || recheckStarts[0] != wantCustomBefore {
		t.Fatalf("recheckHighSample did not use custom cycle start: got=%v want=%d", recheckStarts, wantCustomBefore)
	}
}

// ============================================================================
// Deliverable 4: SWAS Monthly Traffic Package Monitor & Auto-Stop Guard
// ============================================================================

func TestSWASMonitorZeroCallsWhenEmptyAndAutoStopGuard(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if err := st.SaveGroups([]app.AccountGroup{{
		GroupKey: "g-swas", AccessKeyID: "AKSWAS", AccessKeySecret: "SKSWAS",
		RegionID: "cn-hongkong", SiteType: "international", Remark: "轻量香港",
	}}); err != nil {
		t.Fatal(err)
	}

	var apiCalls atomic.Int32
	var stopCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		action := r.Form.Get("Action")
		apiCalls.Add(1)
		rw.Header().Set("Content-Type", "application/json")
		switch action {
		case "ListInstances":
			_ = json.NewEncoder(rw).Encode(map[string]any{
				"TotalCount": 1,
				"Instances": []any{map[string]any{
					"InstanceId":      "swas-hk-1",
					"InstanceName":    "hk-light",
					"Status":          "Running",
					"RegionId":        "cn-hongkong",
					"PublicIpAddress": "203.0.113.88",
					"ResourceSpec": map[string]any{
						"Cpu": 2, "Memory": 1.0, "DiskSize": 40, "Bandwidth": 30, "Flow": 1000,
					},
				}},
			})
		case "ListInstancesTrafficPackages":
			_ = json.NewEncoder(rw).Encode(map[string]any{
				"InstanceTrafficPackageUsages": []any{map[string]any{
					"InstanceId":              "swas-hk-1",
					"TrafficUsed":             int64(950) * (1 << 30),
					"TrafficPackageTotal":     int64(1000) * (1 << 30),
					"TrafficPackageRemaining": int64(50) * (1 << 30),
					"TrafficOverflow":         0,
				}},
			})
		case "StopInstance":
			stopCalls.Add(1)
			_ = json.NewEncoder(rw).Encode(map[string]any{"RequestId": "req-swas-stop"})
		default:
			rw.WriteHeader(400)
			_ = json.NewEncoder(rw).Encode(map[string]any{"Code": "UnsupportedAction"})
		}
	}))
	defer srv.Close()

	svc := cloud.NewRPCService("AKSWAS", "SKSWAS", "cn-hongkong")
	svc.SWASEndpoint = srv.URL + "/"
	svc.ECS.HTTPClient = srv.Client()

	// Configure a webhook to assert a traffic-routed alert is queued on real stop.
	var webhookMu sync.Mutex
	var webhookTitles []string
	whSrv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		webhookMu.Lock()
		webhookTitles = append(webhookTitles, stringValue(body["title"]))
		webhookMu.Unlock()
		rw.WriteHeader(200)
	}))
	defer whSrv.Close()
	_ = st.SetSettings(map[string]string{
		"notify_wh_enabled": "1",
		"notify_wh_url":     whSrv.URL,
		"route_traffic":     "web",
		"route_ops":         "",
	})

	w := &Worker{Store: st, Cloud: svc}
	now := time.Date(2026, 8, 10, 12, 0, 0, 0, app.BeijingLocation)

	// 1. Zero SWAS rows -> zero API calls!
	w.runSWASMonitor(t.Context(), now)
	if apiCalls.Load() != 0 {
		t.Fatalf("expected 0 API calls when swas_instances is empty, got %d", apiCalls.Load())
	}

	// 2. Seed one SWAS row with AutoStopEnabled=true, ThresholdPercent=90.
	if err := st.UpsertSWASInstance(app.SWASInstance{
		GroupKey: "g-swas", AccountRemark: "轻量香港", RegionID: "cn-hongkong",
		InstanceID: "swas-hk-1", InstanceName: "hk-light", Status: "Running",
		ThresholdPercent: 90, AutoStopEnabled: true,
	}); err != nil {
		t.Fatal(err)
	}

	// 3. Dry-Run mode: syncs usage, logs simulated stop, does NOT call StopInstance.
	_ = st.SetSetting("dry_run", "1")
	w.runSWASMonitor(t.Context(), now)
	if stopCalls.Load() != 0 {
		t.Fatalf("dry_run must not call StopSWASInstance, got %d stops", stopCalls.Load())
	}
	list, _ := st.ListSWASInstances()
	if len(list) != 1 || list[0].TrafficUsedGB < 949 || list[0].AutoStoppedAt != 0 {
		t.Fatalf("expected traffic synced without auto-stop in dry_run: %+v", list)
	}

	// 4. Within 10-minute throttle window: no extra API calls.
	prevCalls := apiCalls.Load()
	w.runSWASMonitor(t.Context(), now.Add(3*time.Minute))
	if apiCalls.Load() != prevCalls {
		t.Fatalf("expected 10-minute throttle to suppress repeat SWAS sync, calls %d -> %d", prevCalls, apiCalls.Load())
	}

	// 5. After 11 minutes with dry_run=0: stops SWAS instance, records AutoStoppedAt, dispatches traffic route alert!
	_ = st.SetSetting("dry_run", "0")
	later := now.Add(11 * time.Minute)
	w.runSWASMonitor(t.Context(), later)
	if stopCalls.Load() != 1 {
		t.Fatalf("expected 1 StopSWASInstance call, got %d", stopCalls.Load())
	}
	listAfter, _ := st.ListSWASInstances()
	if len(listAfter) != 1 || listAfter[0].AutoStoppedAt != later.Unix() || listAfter[0].Status != "Stopping" {
		t.Fatalf("expected AutoStoppedAt=%d Status=Stopping, got %+v", later.Unix(), listAfter[0])
	}
	webhookMu.Lock()
	defer webhookMu.Unlock()
	if len(webhookTitles) != 1 || eventKind(webhookTitles[0]) != "traffic" {
		t.Fatalf("expected 1 traffic-routed SWAS alert, got %v", webhookTitles)
	}
}

// ============================================================================
// Deliverable 5: Spot & Hot Stock/Price Active Radar Watcher
// ============================================================================

func TestStockWatchEvaluationAndCooldownAlerts(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if err := st.SaveGroups([]app.AccountGroup{{
		GroupKey: "g-stock", AccessKeyID: "AKSTK", AccessKeySecret: "SKSTK",
		RegionID: "cn-hongkong", SiteType: "international", Remark: "香港抢占",
	}}); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	stockCategory := "WithStock"
	spotPrice := 0.032
	var apiCalls int

	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		action := r.Form.Get("Action")
		mu.Lock()
		apiCalls++
		cat := stockCategory
		price := spotPrice
		mu.Unlock()
		rw.Header().Set("Content-Type", "application/json")
		switch action {
		case "DescribeAvailableResource":
			_ = json.NewEncoder(rw).Encode(map[string]any{
				"AvailableZones": map[string]any{
					"AvailableZone": []any{map[string]any{
						"ZoneId":         "cn-hongkong-b",
						"Status":         "Available",
						"StatusCategory": cat,
						"AvailableResources": map[string]any{
							"AvailableResource": []any{map[string]any{
								"Type": "InstanceType",
								"SupportedResources": map[string]any{
									"SupportedResource": []any{map[string]any{
										"Value":          "ecs.e-c1m1.large",
										"Status":         "Available",
										"StatusCategory": cat,
									}},
								},
							}},
						},
					}},
				},
			})
		case "DescribeSpotPriceHistory":
			_ = json.NewEncoder(rw).Encode(map[string]any{
				"Currency": "USD",
				"SpotPrices": map[string]any{
					"SpotPriceType": []any{
						map[string]any{"ZoneId": "cn-hongkong-b", "InstanceType": "ecs.e-c1m1.large", "Timestamp": "2026-08-10T03:00:00Z", "OriginPrice": 0.12, "SpotPrice": 0.09},
						map[string]any{"ZoneId": "cn-hongkong-b", "InstanceType": "ecs.e-c1m1.large", "Timestamp": "2026-08-10T04:00:00Z", "OriginPrice": 0.12, "SpotPrice": price},
					},
				},
			})
		default:
			rw.WriteHeader(400)
			_ = json.NewEncoder(rw).Encode(map[string]any{"Code": "UnsupportedAction"})
		}
	}))
	defer srv.Close()

	svc := cloud.NewRPCService("AKSTK", "SKSTK", "cn-hongkong")
	svc.ECS.Endpoint = srv.URL + "/"
	svc.ECS.HTTPClient = srv.Client()

	var whMu sync.Mutex
	var whTitles []string
	whSrv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		whMu.Lock()
		whTitles = append(whTitles, stringValue(body["title"]))
		whMu.Unlock()
		rw.WriteHeader(200)
	}))
	defer whSrv.Close()
	_ = st.SetSettings(map[string]string{
		"notify_wh_enabled": "1",
		"notify_wh_url":     whSrv.URL,
		"route_spot":        "web",
		"route_ops":         "",
	})

	w := &Worker{Store: st, Cloud: svc}
	now := time.Date(2026, 8, 10, 12, 0, 0, 0, app.BeijingLocation)

	// 1. Zero enabled stock watches -> zero API calls.
	w.runStockWatches(t.Context(), now)
	mu.Lock()
	if apiCalls != 0 {
		mu.Unlock()
		t.Fatalf("expected 0 API calls when no stock watches exist, got %d", apiCalls)
	}
	mu.Unlock()

	// 2. EvaluateStockWatch: both AlertOnStock & MaxHourlyPrice require BOTH inStock AND price <= max!
	ruleBoth := app.StockWatchRule{
		GroupKey: "g-stock", RegionID: "cn-hongkong", ZoneID: "cn-hongkong-b",
		InstanceType: "ecs.e-c1m1.large", SpotStrategy: "SpotAsPriceGo",
		MaxHourlyPrice: 0.05, Currency: "USD", AlertOnStock: true, Enabled: true, CooldownMinutes: 30,
	}
	// Case A: WithStock + price 0.032 <= 0.05 -> triggered!
	status, price, triggered, err := w.EvaluateStockWatch(t.Context(), ruleBoth, now)
	if err != nil || status != "WithStock" || price != 0.032 || !triggered {
		t.Fatalf("expected WithStock & triggered, got status=%q price=%v triggered=%v err=%v", status, price, triggered, err)
	}
	// Case B: WithStock + price 0.08 > 0.05 -> NOT triggered!
	mu.Lock()
	spotPrice = 0.08
	mu.Unlock()
	status, price, triggered, err = w.EvaluateStockWatch(t.Context(), ruleBoth, now)
	if err != nil || status != "WithStock" || price != 0.08 || triggered {
		t.Fatalf("expected NOT triggered when price exceeds max, got status=%q price=%v triggered=%v err=%v", status, price, triggered, err)
	}
	// Case C: WithoutStock + price 0.03 <= 0.05 -> NOT triggered when AlertOnStock=true!
	mu.Lock()
	stockCategory = "WithoutStock"
	spotPrice = 0.03
	mu.Unlock()
	status, price, triggered, err = w.EvaluateStockWatch(t.Context(), ruleBoth, now)
	if err != nil || status != "WithoutStock" || triggered {
		t.Fatalf("expected NOT triggered when WithoutStock & AlertOnStock=true, got status=%q price=%v triggered=%v err=%v", status, price, triggered, err)
	}
	// Case D: Price-only watch (AlertOnStock=false) with price 0.03 <= 0.05 -> triggered!
	rulePriceOnly := ruleBoth
	rulePriceOnly.AlertOnStock = false
	if _, _, trig, err := w.EvaluateStockWatch(t.Context(), rulePriceOnly, now); err != nil || !trig {
		t.Fatalf("expected price-only watch triggered, got trig=%v err=%v", trig, err)
	}

	// 3. runStockWatches end-to-end persistence, spot route alert & cooldown enforcement.
	mu.Lock()
	stockCategory = "WithStock"
	spotPrice = 0.032
	mu.Unlock()
	ruleID, err := st.SaveStockWatch(ruleBoth)
	if err != nil {
		t.Fatal(err)
	}
	w.runStockWatches(t.Context(), now)
	saved, _ := st.GetStockWatch(ruleID)
	if saved == nil || saved.LastStatus != "WithStock" || saved.LastPrice != 0.032 || saved.LastAlertAt != now.Unix() {
		t.Fatalf("unexpected persisted stock watch after first trigger: %+v", saved)
	}

	// Second run 10 min later (>5m patrol interval, <30m cooldown): updates LastCheckedAt, must NOT send 2nd alert.
	t10 := now.Add(10 * time.Minute)
	w.runStockWatches(t.Context(), t10)
	saved2, _ := st.GetStockWatch(ruleID)
	if saved2.LastCheckedAt != t10.Unix() || saved2.LastAlertAt != now.Unix() {
		t.Fatalf("expected cooldown to suppress 2nd alert: %+v", saved2)
	}

	// Third run 35 min later (>30m cooldown): sends 2nd alert!
	t35 := now.Add(35 * time.Minute)
	w.runStockWatches(t.Context(), t35)
	saved3, _ := st.GetStockWatch(ruleID)
	if saved3.LastAlertAt != t35.Unix() {
		t.Fatalf("expected alert after cooldown expired: %+v", saved3)
	}

	whMu.Lock()
	defer whMu.Unlock()
	if len(whTitles) != 2 || eventKind(whTitles[0]) != "spot" {
		t.Fatalf("expected 2 spot-routed alerts, got %v", whTitles)
	}
}

// ============================================================================
// Deliverable 6: Daily Cost Spike / Cap Auto-Protection
// ============================================================================

type costGuardCloud struct {
	fakeCloud
	mu        sync.Mutex
	bwCalls   []int
	stopCalls []string
	stopModes []string
	modifyErr error
	stopErr   error
}

func (c *costGuardCloud) StopInstanceWithOptions(_ context.Context, _, id, mode string, _ bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stopErr != nil {
		return c.stopErr
	}
	c.stopCalls = append(c.stopCalls, id)
	c.stopModes = append(c.stopModes, mode)
	return nil
}
func (c *costGuardCloud) RebootInstance(context.Context, string, string, bool) error { return nil }
func (c *costGuardCloud) ModifyBandwidth(_ context.Context, _, _, _, _ string, bw int) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.modifyErr != nil {
		return c.modifyErr
	}
	c.bwCalls = append(c.bwCalls, bw)
	return nil
}
func (c *costGuardCloud) DescribeInstanceVncURL(context.Context, string, string) (string, error) {
	return "", nil
}
func (c *costGuardCloud) BlockSecurityGroupEgress(context.Context, string, string) error { return nil }
func (c *costGuardCloud) UnblockSecurityGroupEgress(context.Context, string, string) error {
	return nil
}
func (c *costGuardCloud) WaitEIPStatus(context.Context, string, string, string, time.Duration) error {
	return nil
}
func (c *costGuardCloud) WaitInstanceReady(context.Context, string, string, time.Duration) error {
	return nil
}

func TestDailyCostGuardThrottleStopDryRunAndAlertOnce(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	_ = st.SetOwner("AK-COST", "owner-cost")
	ownerCost := st.Owner("AK-COST")
	if err := st.UpsertAccount(app.Account{
		AccessKeyID: "AK-COST", AccessKeySecret: "SK-COST", RegionID: "cn-hongkong", GroupKey: "g-cost",
		InstanceID: "i-cost-1", InstanceName: "cost-node", InstanceStatus: "Running",
		PublicIP: "203.0.113.70", PublicIPMode: "ecs_public_ip", InternetBandwidth: 100, CloudPresence: "present",
	}); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(false)
	accID := accs[0].ID

	var whMu sync.Mutex
	var whTitles []string
	whSrv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		whMu.Lock()
		whTitles = append(whTitles, stringValue(body["title"]))
		whMu.Unlock()
		rw.WriteHeader(200)
	}))
	defer whSrv.Close()

	cli := &costGuardCloud{}
	w := &Worker{Store: st, Cloud: cli}
	today := app.BillingNow(time.Now()).Format("2006-01-02")

	// 1. Safe default (notify_only): exceeding daily USD cap must NOT throttle or stop.
	_ = st.SetSettings(map[string]string{
		"notify_wh_enabled":    "1",
		"notify_wh_url":        whSrv.URL,
		"route_cost":           "web",
		"cost_alerts":          "1",
		"cost_guard_action":    "notify_only",
		"cost_guard_daily_usd": "1.0",
	})
	if err := w.SaveCostDay(t.Context(), today, ownerCost, []cloud.BillingDetail{
		{Date: today, ProductCode: "ecs", Currency: "USD", Amount: 2.5},
	}); err != nil {
		t.Fatal(err)
	}
	if len(cli.bwCalls) != 0 || len(cli.stopCalls) != 0 {
		t.Fatalf("notify_only must not mutate instances: bw=%v stop=%v", cli.bwCalls, cli.stopCalls)
	}

	// 2. throttle_5m in dry_run=1: does NOT call ModifyBandwidth.
	_ = st.SetSettings(map[string]string{
		"dry_run":              "1",
		"cost_guard_action":    "throttle_5m",
		"cost_guard_daily_usd": "1.0",
	})
	yesterday := app.BillingNow(time.Now()).AddDate(0, 0, -1).Format("2006-01-02")
	if err := w.SaveCostDay(t.Context(), yesterday, ownerCost, []cloud.BillingDetail{
		{Date: yesterday, ProductCode: "ecs", Currency: "USD", Amount: 2.5},
	}); err != nil {
		t.Fatal(err)
	}
	if len(cli.bwCalls) != 0 {
		t.Fatalf("dry_run must not call ModifyBandwidth, got %v", cli.bwCalls)
	}

	// 3. throttle_5m in live mode: throttles to 5 Mbps, saves throttle_orig_<id>, AlertOnce prevents duplicate same-day execution!
	_ = st.SetSetting("dry_run", "0")
	if err := w.SaveCostDay(t.Context(), today, ownerCost, []cloud.BillingDetail{
		{Date: today, ProductCode: "ecs", Currency: "USD", Amount: 2.5},
	}); err != nil {
		t.Fatal(err)
	}
	if len(cli.bwCalls) != 1 || cli.bwCalls[0] != 5 {
		t.Fatalf("expected 1 throttle call to 5 Mbps, got %v", cli.bwCalls)
	}
	rec := ReadThrottleRecord(st, accID)
	if rec == nil || rec.OrigBandwidth != 100 || rec.ThrottledTo != 5 {
		t.Fatalf("expected throttle_orig saved with OrigBandwidth=100, got %+v", rec)
	}
	// Repeat call on same owner + same day must be suppressed by AlertOnce.
	if err := w.SaveCostDay(t.Context(), today, ownerCost, []cloud.BillingDetail{
		{Date: today, ProductCode: "ecs", Currency: "USD", Amount: 3.5},
	}); err != nil {
		t.Fatal(err)
	}
	if len(cli.bwCalls) != 1 {
		t.Fatalf("expected AlertOnce to prevent repeat throttle on same day, got %v", cli.bwCalls)
	}

	// 4. stop_charging triggered by anomaly (7-day spike > 200%) on a second owner.
	_ = st.SetOwner("AK-STOP", "owner-stop")
	ownerStop := st.Owner("AK-STOP")
	if err := st.UpsertAccount(app.Account{
		AccessKeyID: "AK-STOP", AccessKeySecret: "SK-STOP", RegionID: "cn-hongkong", GroupKey: "g-stop",
		InstanceID: "i-stop-1", InstanceName: "stop-node", InstanceStatus: "Running",
		PublicIP: "203.0.113.71", PublicIPMode: "ecs_public_ip", InternetBandwidth: 50, CloudPresence: "present",
	}); err != nil {
		t.Fatal(err)
	}
	nowBJ := app.BillingNow(time.Now())
	for d := 4; d >= 1; d-- {
		day := nowBJ.AddDate(0, 0, -d).Format("2006-01-02")
		_, _ = st.DB.Exec("INSERT INTO cost_days VALUES(?,?,?,?,?,?)", day, ownerStop, "CNY", 1.0, `{"ECS 计算":1.0}`, nowBJ.Unix())
	}
	_ = st.SetSettings(map[string]string{
		"cost_guard_action":    "stop_charging",
		"cost_guard_daily_cny": "",
		"bill_spike_pct":       "200",
	})
	if err := w.SaveCostDay(t.Context(), today, ownerStop, []cloud.BillingDetail{
		{Date: today, ProductCode: "ecs", Currency: "CNY", Amount: 5.0},
	}); err != nil {
		t.Fatal(err)
	}
	if len(cli.stopCalls) != 1 || cli.stopCalls[0] != "i-stop-1" || cli.stopModes[0] != "StopCharging" {
		t.Fatalf("expected StopCharging stop on i-stop-1, got stops=%v modes=%v", cli.stopCalls, cli.stopModes)
	}

	whMu.Lock()
	defer whMu.Unlock()
	foundCostGuardAlert := false
	for _, title := range whTitles {
		if strings.Contains(title, "日费用护栏") && eventKind(title) == "cost" {
			foundCostGuardAlert = true
		}
	}
	if !foundCostGuardAlert {
		t.Fatalf("expected cost-routed guard alert, got titles=%v", whTitles)
	}
}

// ============================================================================
// Deliverable 7: Time-of-Day Scheduled Bandwidth Tiers
// ============================================================================

func TestInTimeWindowHHMMAndReconcileBandwidthSchedules(t *testing.T) {
	// 1. Verify normal and midnight-crossing window helpers.
	mkBJ := func(h, m int) time.Time {
		return time.Date(2026, 8, 10, h, m, 0, 0, app.BeijingLocation)
	}
	cases := []struct {
		t          time.Time
		start, end string
		wantIn     bool
		wantValid  bool
	}{
		{mkBJ(0, 59), "01:00", "07:00", false, true},
		{mkBJ(1, 0), "01:00", "07:00", true, true},
		{mkBJ(6, 59), "01:00", "07:00", true, true},
		{mkBJ(7, 0), "01:00", "07:00", false, true},
		{mkBJ(22, 59), "23:00", "07:00", false, true},
		{mkBJ(23, 0), "23:00", "07:00", true, true},
		{mkBJ(0, 30), "23:00", "07:00", true, true},
		{mkBJ(6, 59), "23:00", "07:00", true, true},
		{mkBJ(7, 0), "23:00", "07:00", false, true},
		{mkBJ(23, 30), "22:00", "24:00", true, true},
		{mkBJ(12, 0), "01:00", "01:00", false, false},
		{mkBJ(12, 0), "bad", "07:00", false, false},
	}
	for _, tc := range cases {
		in, valid := inTimeWindowHHMM(tc.t, tc.start, tc.end)
		if in != tc.wantIn || valid != tc.wantValid {
			t.Fatalf("inTimeWindowHHMM(%s, %q, %q) = (%v, %v), want (%v, %v)", tc.t.Format("15:04"), tc.start, tc.end, in, valid, tc.wantIn, tc.wantValid)
		}
	}

	// 2. Reconcile bandwidth schedule transitions + emergency throttle precedence + dry_run.
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.UpsertAccount(app.Account{
		AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong", GroupKey: "g1",
		InstanceID: "i-bw-1", InstanceName: "bw-node", InstanceStatus: "Running",
		PublicIPMode: "eip", EIPAllocationID: "eip-bw-1", InternetBandwidth: 200, CloudPresence: "present",
	}); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(false)
	accID := accs[0].ID
	if err := st.UpdateAccountBwSchedule(accID, true, "23:00", "07:00", 5, 200); err != nil {
		t.Fatal(err)
	}

	cli := &costGuardCloud{}
	w := &Worker{Store: st, Cloud: cli}

	// Dry-run inside low window: must NOT call ModifyBandwidth or set active.
	_ = st.SetSetting("dry_run", "1")
	fresh, _ := st.LoadAccounts(false)
	w.reconcileBandwidthSchedules(t.Context(), fresh, mkBJ(2, 0))
	if len(cli.bwCalls) != 0 {
		t.Fatalf("dry_run must not modify bandwidth, got %v", cli.bwCalls)
	}
	aCheck, _ := st.Account(accID, false)
	if aCheck.BwScheduleActive {
		t.Fatalf("dry_run must not mark BwScheduleActive=true")
	}

	// Live mode inside low window (02:00 BJ): lowers to 5 Mbps & marks BwScheduleActive=true.
	_ = st.SetSetting("dry_run", "0")
	w.reconcileBandwidthSchedules(t.Context(), fresh, mkBJ(2, 0))
	if len(cli.bwCalls) != 1 || cli.bwCalls[0] != 5 {
		t.Fatalf("expected low-window throttle to 5 Mbps, got %v", cli.bwCalls)
	}
	aLow, _ := st.Account(accID, false)
	if !aLow.BwScheduleActive || aLow.InternetBandwidth != 5 {
		t.Fatalf("expected BwScheduleActive=true & bw=5, got %+v", aLow)
	}

	// Emergency traffic throttle present: outside low window (10:00 BJ) MUST NOT raise bandwidth!
	rawThrottle, _ := json.Marshal(ThrottleRecord{OrigBandwidth: 200, ThrottledTo: 10, Month: "2026-08", At: mkBJ(9, 0).Unix()})
	_ = st.SetSetting(ThrottleKey(accID), string(rawThrottle))
	fresh, _ = st.LoadAccounts(false)
	w.reconcileBandwidthSchedules(t.Context(), fresh, mkBJ(10, 0))
	if len(cli.bwCalls) != 1 {
		t.Fatalf("bandwidth tiering must NEVER raise bandwidth while emergency throttle is active, got calls=%v", cli.bwCalls)
	}

	// Clear emergency throttle -> outside low window (10:00 BJ) restores to 200 Mbps & marks BwScheduleActive=false!
	_ = ClearThrottleRecord(st, accID)
	fresh, _ = st.LoadAccounts(false)
	w.reconcileBandwidthSchedules(t.Context(), fresh, mkBJ(10, 0))
	if len(cli.bwCalls) != 2 || cli.bwCalls[1] != 200 {
		t.Fatalf("expected restore to 200 Mbps outside low window, got %v", cli.bwCalls)
	}
	aNorm, _ := st.Account(accID, false)
	if aNorm.BwScheduleActive || aNorm.InternetBandwidth != 200 {
		t.Fatalf("expected BwScheduleActive=false & bw=200, got %+v", aNorm)
	}
}

// ============================================================================
// Deliverable 8: Non-CDT High-Cost Traffic Trap Audit
// ============================================================================

type cdtOrphanMockClient struct {
	fakeCloud
	mu       sync.Mutex
	cdtCalls int
	enabled  bool
	cdtErr   error
}

func (c *cdtOrphanMockClient) GetCDTServiceStatus(context.Context) (*cloud.CDTServiceStatus, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cdtCalls++
	if c.cdtErr != nil {
		return nil, c.cdtErr
	}
	return &cloud.CDTServiceStatus{Enabled: c.enabled}, nil
}

func TestOrphanScanNonCDTAndPayByBandwidthTraps(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// Two regions under the SAME owner -> GetCDTServiceStatus must be called only ONCE!
	_ = st.SetOwner("AK-TRAP", "owner-trap")
	if err := st.SaveGroups([]app.AccountGroup{
		{GroupKey: "g-hk", AccessKeyID: "AK-TRAP", AccessKeySecret: "SK", RegionID: "cn-hongkong", SiteType: "international", Remark: "香港"},
		{GroupKey: "g-sg", AccessKeyID: "AK-TRAP", AccessKeySecret: "SK", RegionID: "ap-southeast-1", SiteType: "international", Remark: "新加坡"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertAccount(app.Account{
		AccessKeyID: "AK-TRAP", AccessKeySecret: "SK", GroupKey: "g-hk", RegionID: "cn-hongkong", SiteType: "international",
		InstanceID: "i-non-cdt", InstanceName: "no-cdt-node", InstanceStatus: "Running",
		PublicIP: "203.0.113.41", InternetChargeType: "PayByTraffic", InternetBandwidth: 100, CloudPresence: "present",
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertAccount(app.Account{
		AccessKeyID: "AK-TRAP", AccessKeySecret: "SK", GroupKey: "g-sg", RegionID: "ap-southeast-1", SiteType: "international",
		InstanceID: "i-fixed-bw", InstanceName: "fixed-bw-node", InstanceStatus: "Running",
		PublicIP: "203.0.113.42", InternetChargeType: "PayByBandwidth", InternetBandwidth: 10, CloudPresence: "present",
	}); err != nil {
		t.Fatal(err)
	}

	mock := &cdtOrphanMockClient{enabled: false}
	res, err := ScanOrphanResources(t.Context(), st, mock, nil)
	if err != nil {
		t.Fatalf("ScanOrphanResources: %v", err)
	}
	if mock.cdtCalls != 1 {
		t.Fatalf("expected GetCDTServiceStatus called once per owner across 2 regions, got %d", mock.cdtCalls)
	}
	byKind := map[string]OrphanAuditItem{}
	for _, it := range res.Items {
		byKind[it.Kind] = it
	}
	nc, hasNC := byKind["non_cdt_traffic"]
	if !hasNC || nc.ResourceID != "i-non-cdt" || nc.CanCleanup {
		t.Fatalf("expected non_cdt_traffic read-only diagnostic item, got %+v (all=%+v)", nc, res.Items)
	}
	pbw, hasPBW := byKind["pay_by_bandwidth"]
	if !hasPBW || pbw.ResourceID != "i-fixed-bw" || pbw.CanCleanup {
		t.Fatalf("expected pay_by_bandwidth read-only diagnostic item, got %+v (all=%+v)", pbw, res.Items)
	}

	// Read-only diagnostic items must be refused by CleanupOrphanResource.
	if _, err := CleanupOrphanResource(t.Context(), st, mock, nil, OrphanCleanupRequest{Kind: "non_cdt_traffic", ResourceID: "i-non-cdt", RegionID: "cn-hongkong"}); err == nil {
		t.Fatal("expected CleanupOrphanResource to refuse non_cdt_traffic")
	}
	if _, err := CleanupOrphanResource(t.Context(), st, mock, nil, OrphanCleanupRequest{Kind: "pay_by_bandwidth", ResourceID: "i-fixed-bw", RegionID: "ap-southeast-1"}); err == nil {
		t.Fatal("expected CleanupOrphanResource to refuse pay_by_bandwidth")
	}

	// RAM permission failure on GetCDTServiceStatus is silently skipped without failing scan,
	// while pay_by_bandwidth trap is still detected.
	permDeniedMock := &cdtOrphanMockClient{cdtErr: errors.New("Forbidden.RAM")}
	res2, err := ScanOrphanResources(t.Context(), st, permDeniedMock, nil)
	if err != nil {
		t.Fatalf("ScanOrphanResources should silently skip CDT perm error, got: %v", err)
	}
	foundPBW, foundNC := false, false
	for _, it := range res2.Items {
		if it.Kind == "pay_by_bandwidth" {
			foundPBW = true
		}
		if it.Kind == "non_cdt_traffic" {
			foundNC = true
		}
	}
	if !foundPBW || foundNC {
		t.Fatalf("expected only pay_by_bandwidth when CDT status unknown, got foundPBW=%v foundNC=%v", foundPBW, foundNC)
	}
}

// ============================================================================
// Deliverable 9: Telegram Inline Keyboard Interactive Controls
// ============================================================================

type tgEIPCloud struct {
	costGuardCloud
}

func (c *tgEIPCloud) InspectEIPProfile(_ context.Context, region, allocID string) (*app.EIPProfile, error) {
	return &app.EIPProfile{
		AllocationID:       allocID,
		IPAddress:          "203.0.113.90",
		RegionID:           region,
		ISP:                "BGP",
		InternetChargeType: "PayByTraffic",
		ChargeType:         "PostPaid",
		Bandwidth:          "100",
		Status:             "InUse",
		InstanceID:         "i-tg-1",
		InstanceType:       "EcsInstance",
	}, nil
}
func (c *tgEIPCloud) AllocateEIPWithOptions(context.Context, string, cloud.EIPAllocateOptions) (string, string, error) {
	return "eip-new-99", "203.0.113.99", nil
}
func (c *tgEIPCloud) AddCommonBandwidthPackageIP(context.Context, string, string, string) error {
	return nil
}
func (c *tgEIPCloud) RemoveCommonBandwidthPackageIP(context.Context, string, string, string) error {
	return nil
}
func (c *tgEIPCloud) DescribeInstance(_ context.Context, _, id string) (*cloud.Instance, error) {
	return &cloud.Instance{
		ID: id, Name: "tg-node", Status: "Running", PublicIP: "203.0.113.90",
		InternetBandwidth: 100, Allocation: "eip-old-1",
	}, nil
}

func TestTelegramInlineControlsSecurityConfirmFlowAndFX(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	_ = st.SetSettings(map[string]string{
		"notify_tg_enabled":          "1",
		"notify_tg_chat_id":          "-100999",
		"notify_tg_allowed_user_ids": "42",
		"notify_tg_confirm_ttl":      "60",
	})
	if err := st.UpsertAccount(app.Account{
		AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong", GroupKey: "g1",
		InstanceID: "i-tg-1", InstanceName: "tg-node", InstanceStatus: "Running",
		PublicIP: "203.0.113.90", PublicIPv6: "2408:4000::90",
		PublicIPMode: "eip", EIPAllocationID: "eip-old-1", EIPAddress: "203.0.113.90",
		InternetBandwidth: 100, CloudPresence: "present",
	}); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(false)
	accID := accs[0].ID

	// Stub live FX fetcher cleanly and restore on cleanup.
	origFX := fetchLiveUSDToCNY
	fetchLiveUSDToCNY = func(context.Context, time.Time) (app.FXQuote, error) {
		return app.FXQuote{Rate: 7.2134, Date: "2026-12-20", Source: app.FXSourceCFETS}, nil
	}
	defer func() { fetchLiveUSDToCNY = origFX }()

	type tgCall struct {
		method string
		form   url.Values
	}
	var tgMu sync.Mutex
	var tgCalls []tgCall
	tgSrv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/"), "/")
		method := parts[len(parts)-1]
		copied := url.Values{}
		for k, v := range r.PostForm {
			copied[k] = append([]string(nil), v...)
		}
		tgMu.Lock()
		tgCalls = append(tgCalls, tgCall{method: method, form: copied})
		tgMu.Unlock()
		rw.Header().Set("Content-Type", "application/json")
		_, _ = rw.Write([]byte(`{"ok":true,"result":true}`))
	}))
	defer tgSrv.Close()

	tgClient := &notify.TelegramClient{
		Token:      "123456:TESTTOKEN",
		BaseURL:    tgSrv.URL,
		HTTPClient: tgSrv.Client(),
	}
	cli := &tgEIPCloud{}
	w := &Worker{Store: st, Cloud: cli}

	lastCall := func(method string) tgCall {
		t.Helper()
		tgMu.Lock()
		defer tgMu.Unlock()
		for i := len(tgCalls) - 1; i >= 0; i-- {
			if tgCalls[i].method == method {
				return tgCalls[i]
			}
		}
		t.Fatalf("no %s call recorded", method)
		return tgCall{}
	}

	// 1. /status command sends inline_keyboard with status:refresh, fx:now, act:ask:stop:<id>, act:ask:eip:<id>.
	if err := w.handleTelegramUpdate(t.Context(), tgClient, map[string]any{
		"message": map[string]any{
			"chat": map[string]any{"id": float64(-100999)},
			"from": map[string]any{"id": float64(42)},
			"text": "/status",
		},
	}); err != nil {
		t.Fatalf("/status failed: %v", err)
	}
	statusMsg := lastCall("sendMessage")
	markup := statusMsg.form.Get("reply_markup")
	for _, want := range []string{"status:refresh", "fx:now", fmt.Sprintf("act:ask:stop:%d", accID), fmt.Sprintf("act:ask:eip:%d", accID)} {
		if !strings.Contains(markup, want) {
			t.Fatalf("/status inline_keyboard missing %q: %s", want, markup)
		}
	}

	// 2. /fx command & fx:now callback reply with live USD/CNY rate + official source + date.
	if err := w.handleTelegramUpdate(t.Context(), tgClient, map[string]any{
		"message": map[string]any{
			"chat": map[string]any{"id": float64(-100999)},
			"from": map[string]any{"id": float64(42)},
			"text": "/fx",
		},
	}); err != nil {
		t.Fatalf("/fx failed: %v", err)
	}
	fxMsg := lastCall("sendMessage").form.Get("text")
	for _, want := range []string{"7.2134", app.FXSourceCFETS, "2026-12-20"} {
		if !strings.Contains(fxMsg, want) {
			t.Fatalf("/fx message missing %q: %s", want, fxMsg)
		}
	}
	if err := w.handleTelegramUpdate(t.Context(), tgClient, map[string]any{
		"callback_query": map[string]any{
			"id":   "cb-fx",
			"from": map[string]any{"id": float64(42)},
			"data": "fx:now",
			"message": map[string]any{
				"message_id": float64(101),
				"chat":       map[string]any{"id": float64(-100999)},
			},
		},
	}); err != nil {
		t.Fatalf("fx:now callback failed: %v", err)
	}
	if txt := lastCall("editMessageText").form.Get("text"); !strings.Contains(txt, "7.2134") || !strings.Contains(txt, app.FXSourceCFETS) {
		t.Fatalf("fx:now edit text unexpected: %s", txt)
	}

	// 3. Whitelist check on CallbackQuery: unauthorized user ID AND wrong chat ID must be denied!
	if err := w.handleTelegramUpdate(t.Context(), tgClient, map[string]any{
		"callback_query": map[string]any{
			"id":   "cb-unauth-user",
			"from": map[string]any{"id": float64(999)},
			"data": fmt.Sprintf("act:ask:stop:%d", accID),
			"message": map[string]any{
				"message_id": float64(102),
				"chat":       map[string]any{"id": float64(-100999)},
			},
		},
	}); err != nil {
		t.Fatalf("unauth user callback returned err: %v", err)
	}
	if ans := lastCall("answerCallbackQuery").form.Get("text"); !strings.Contains(ans, "没有权限") {
		t.Fatalf("expected permission denial answer, got %q", ans)
	}
	if err := w.handleTelegramUpdate(t.Context(), tgClient, map[string]any{
		"callback_query": map[string]any{
			"id":   "cb-wrong-chat",
			"from": map[string]any{"id": float64(42)},
			"data": fmt.Sprintf("act:ask:stop:%d", accID),
			"message": map[string]any{
				"message_id": float64(103),
				"chat":       map[string]any{"id": float64(-100888)},
			},
		},
	}); err != nil {
		t.Fatalf("wrong chat callback returned err: %v", err)
	}
	if ans := lastCall("answerCallbackQuery").form.Get("text"); !strings.Contains(ans, "没有权限") {
		t.Fatalf("expected permission denial for wrong chat, got %q", ans)
	}

	extractConfirmToken := func(markupJSON string) string {
		t.Helper()
		var kb struct {
			InlineKeyboard [][]struct {
				CallbackData string `json:"callback_data"`
			} `json:"inline_keyboard"`
		}
		if err := json.Unmarshal([]byte(markupJSON), &kb); err != nil {
			t.Fatalf("unmarshal markup: %v", err)
		}
		for _, row := range kb.InlineKeyboard {
			for _, btn := range row {
				if strings.HasPrefix(btn.CallbackData, "act:confirm:") {
					return strings.TrimPrefix(btn.CallbackData, "act:confirm:")
				}
			}
		}
		t.Fatalf("no act:confirm:<token> button found in %s", markupJSON)
		return ""
	}

	// 4. act:ask:stop:<id> -> creates token -> act:cancel:<token> consumes token!
	if err := w.handleTelegramUpdate(t.Context(), tgClient, map[string]any{
		"callback_query": map[string]any{
			"id":   "cb-ask-cancel",
			"from": map[string]any{"id": float64(42)},
			"data": fmt.Sprintf("act:ask:stop:%d", accID),
			"message": map[string]any{
				"message_id": float64(104),
				"chat":       map[string]any{"id": float64(-100999)},
			},
		},
	}); err != nil {
		t.Fatalf("act:ask:stop failed: %v", err)
	}
	cancelTok := extractConfirmToken(lastCall("sendMessage").form.Get("reply_markup"))
	if err := w.handleTelegramUpdate(t.Context(), tgClient, map[string]any{
		"callback_query": map[string]any{
			"id":   "cb-do-cancel",
			"from": map[string]any{"id": float64(42)},
			"data": "act:cancel:" + cancelTok,
			"message": map[string]any{
				"message_id": float64(105),
				"chat":       map[string]any{"id": float64(-100999)},
			},
		},
	}); err != nil {
		t.Fatalf("act:cancel failed: %v", err)
	}
	// Replaying cancelled token must NOT stop!
	_ = w.handleTelegramUpdate(t.Context(), tgClient, map[string]any{
		"callback_query": map[string]any{
			"id":   "cb-replay-cancelled",
			"from": map[string]any{"id": float64(42)},
			"data": "act:confirm:" + cancelTok,
			"message": map[string]any{
				"message_id": float64(106),
				"chat":       map[string]any{"id": float64(-100999)},
			},
		},
	})
	if len(cli.stopCalls) != 0 {
		t.Fatalf("cancelled token must not execute stop, got %v", cli.stopCalls)
	}

	// 5. act:ask:stop:<id> + act:confirm:<token> in dry_run=1 -> intercepted without calling StopInstance!
	_ = st.SetSetting("dry_run", "1")
	_ = w.handleTelegramUpdate(t.Context(), tgClient, map[string]any{
		"callback_query": map[string]any{
			"id":   "cb-ask-dry",
			"from": map[string]any{"id": float64(42)},
			"data": fmt.Sprintf("act:ask:stop:%d", accID),
			"message": map[string]any{
				"message_id": float64(107),
				"chat":       map[string]any{"id": float64(-100999)},
			},
		},
	})
	dryTok := extractConfirmToken(lastCall("sendMessage").form.Get("reply_markup"))
	_ = w.handleTelegramUpdate(t.Context(), tgClient, map[string]any{
		"callback_query": map[string]any{
			"id":   "cb-confirm-dry",
			"from": map[string]any{"id": float64(42)},
			"data": "act:confirm:" + dryTok,
			"message": map[string]any{
				"message_id": float64(108),
				"chat":       map[string]any{"id": float64(-100999)},
			},
		},
	})
	if len(cli.stopCalls) != 0 {
		t.Fatalf("dry_run must intercept Telegram confirm stop, got %v", cli.stopCalls)
	}

	// 6. act:ask:eip:<id> + act:confirm:<token> in live mode -> starts EIP replacement cleanly!
	_ = st.SetSetting("dry_run", "0")
	_ = w.handleTelegramUpdate(t.Context(), tgClient, map[string]any{
		"callback_query": map[string]any{
			"id":   "cb-ask-eip",
			"from": map[string]any{"id": float64(42)},
			"data": fmt.Sprintf("act:ask:eip:%d", accID),
			"message": map[string]any{
				"message_id": float64(109),
				"chat":       map[string]any{"id": float64(-100999)},
			},
		},
	})
	eipTok := extractConfirmToken(lastCall("sendMessage").form.Get("reply_markup"))
	if err := w.handleTelegramUpdate(t.Context(), tgClient, map[string]any{
		"callback_query": map[string]any{
			"id":   "cb-confirm-eip",
			"from": map[string]any{"id": float64(42)},
			"data": "act:confirm:" + eipTok,
			"message": map[string]any{
				"message_id": float64(110),
				"chat":       map[string]any{"id": float64(-100999)},
			},
		},
	}); err != nil {
		t.Fatalf("act:confirm eip failed: %v", err)
	}
	if txt := lastCall("editMessageText").form.Get("text"); !strings.Contains(txt, "已发起无损更换新 EIP") {
		t.Fatalf("expected EIP replacement started confirmation, got: %s", txt)
	}

	// Clear in-flight EIP replacement record so StopCharging test can run on accID.
	_, _ = st.DB.Exec("DELETE FROM eip_replacements")

	// 7. act:ask:stop:<id> + act:confirm:<token> in live mode -> executes StopCharging!
	_ = w.handleTelegramUpdate(t.Context(), tgClient, map[string]any{
		"callback_query": map[string]any{
			"id":   "cb-ask-live-stop",
			"from": map[string]any{"id": float64(42)},
			"data": fmt.Sprintf("act:ask:stop:%d", accID),
			"message": map[string]any{
				"message_id": float64(111),
				"chat":       map[string]any{"id": float64(-100999)},
			},
		},
	})
	liveStopTok := extractConfirmToken(lastCall("sendMessage").form.Get("reply_markup"))
	if err := w.handleTelegramUpdate(t.Context(), tgClient, map[string]any{
		"callback_query": map[string]any{
			"id":   "cb-confirm-live-stop",
			"from": map[string]any{"id": float64(42)},
			"data": "act:confirm:" + liveStopTok,
			"message": map[string]any{
				"message_id": float64(112),
				"chat":       map[string]any{"id": float64(-100999)},
			},
		},
	}); err != nil {
		t.Fatalf("act:confirm stop failed: %v", err)
	}
	if len(cli.stopCalls) != 1 || cli.stopCalls[0] != "i-tg-1" || cli.stopModes[0] != "StopCharging" {
		t.Fatalf("expected StopCharging stop executed, got stops=%v modes=%v", cli.stopCalls, cli.stopModes)
	}
	// Replaying consumed token must be rejected!
	_ = w.handleTelegramUpdate(t.Context(), tgClient, map[string]any{
		"callback_query": map[string]any{
			"id":   "cb-replay-used",
			"from": map[string]any{"id": float64(42)},
			"data": "act:confirm:" + liveStopTok,
			"message": map[string]any{
				"message_id": float64(113),
				"chat":       map[string]any{"id": float64(-100999)},
			},
		},
	})
	if len(cli.stopCalls) != 1 {
		t.Fatalf("replayed token must not stop twice, got %v", cli.stopCalls)
	}

	// 8. status:refresh callback executes cleanly.
	if err := w.handleTelegramUpdate(t.Context(), tgClient, map[string]any{
		"callback_query": map[string]any{
			"id":   "cb-status-refresh",
			"from": map[string]any{"id": float64(42)},
			"data": "status:refresh",
			"message": map[string]any{
				"message_id": float64(114),
				"chat":       map[string]any{"id": float64(-100999)},
			},
		},
	}); err != nil {
		t.Fatalf("status:refresh failed: %v", err)
	}
	if txt := lastCall("editMessageText").form.Get("text"); !strings.Contains(txt, "ECS 实例状态总览") {
		t.Fatalf("unexpected status:refresh reply: %s", txt)
	}
}

func TestTrack5ADailyCostGuardIgnoresHistoricalDaysAnd7DayTTL(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	_ = st.SetOwner("AK-HIST", "owner-hist")
	owner := st.Owner("AK-HIST")
	if err := st.UpsertAccount(app.Account{
		AccessKeyID: "AK-HIST", AccessKeySecret: "SK-HIST", RegionID: "cn-hongkong", GroupKey: "g-hist",
		InstanceID: "i-hist-1", InstanceName: "hist-node", InstanceStatus: "Running",
		PublicIP: "203.0.113.88", PublicIPMode: "ecs_public_ip", InternetBandwidth: 100, CloudPresence: "present",
	}); err != nil {
		t.Fatal(err)
	}
	nowBJ := app.BillingNow(time.Now())
	for d := 7; d >= 4; d-- {
		day := nowBJ.AddDate(0, 0, -d).Format("2006-01-02")
		_, _ = st.DB.Exec("INSERT INTO cost_days VALUES(?,?,?,?,?,?)", day, owner, "USD", 0.5, `{"ECS 计算":0.5}`, nowBJ.Unix())
	}

	cli := &costGuardCloud{}
	w := &Worker{Store: st, Cloud: cli}
	_ = st.SetSettings(map[string]string{
		"dry_run":              "0",
		"cost_alerts":          "1",
		"cost_guard_action":    "throttle_5m",
		"cost_guard_daily_usd": "1.0",
		"bill_spike_pct":       "200",
	})

	// Historical backfill days d=1..3 must NEVER trigger executeCostGuard under throttle_5m or stop_charging.
	for _, action := range []string{"throttle_5m", "stop_charging"} {
		_ = st.SetSetting("cost_guard_action", action)
		for d := 1; d <= 3; d++ {
			histDay := nowBJ.AddDate(0, 0, -d).Format("2006-01-02")
			if err := w.SaveCostDay(t.Context(), histDay, owner, []cloud.BillingDetail{
				{Date: histDay, ProductCode: "ecs", Currency: "USD", Amount: 25.0},
			}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(cli.bwCalls) != 0 || len(cli.stopCalls) != 0 {
		t.Fatalf("historical days d=1..3 must NEVER invoke executeCostGuard: bw=%v stop=%v", cli.bwCalls, cli.stopCalls)
	}

	// Today's spike triggers ONCE, and repeat calls / clock drift within 7 days never re-trigger.
	_ = st.SetSetting("cost_guard_action", "throttle_5m")
	today := nowBJ.Format("2006-01-02")
	if err := w.SaveCostDay(t.Context(), today, owner, []cloud.BillingDetail{
		{Date: today, ProductCode: "ecs", Currency: "USD", Amount: 25.0},
	}); err != nil {
		t.Fatal(err)
	}
	if len(cli.bwCalls) != 1 || cli.bwCalls[0] != 5 {
		t.Fatalf("expected today's spike to trigger throttle once, got %v", cli.bwCalls)
	}
	// Repeat on same day.
	if err := w.SaveCostDay(t.Context(), today, owner, []cloud.BillingDetail{
		{Date: today, ProductCode: "ecs", Currency: "USD", Amount: 30.0},
	}); err != nil {
		t.Fatal(err)
	}
	// Simulated replay / clock drift 3 days later for the same day key (must stay suppressed by 7-day TTL!).
	w.executeCostGuard(t.Context(), owner, today, "USD", "throttle_5m", 30.0, 1.0, 0.5, true, true, nowBJ.Add(3*24*time.Hour))
	if len(cli.bwCalls) != 1 {
		t.Fatalf("expected 7-day AlertOnce TTL to block replay, got %v", cli.bwCalls)
	}
}

type timelineCutoverCloud struct {
	fakeCloud
	mu     sync.Mutex
	events *[]string
}

func (c *timelineCutoverCloud) StopInstance(_ context.Context, _, instanceID, _ string) error {
	c.mu.Lock()
	*c.events = append(*c.events, "STOP:"+instanceID)
	c.mu.Unlock()
	return nil
}

func TestTrack5ADualStackRotationCutoverWritesTargetIPv6BeforeStop(t *testing.T) {
	for _, tc := range []struct {
		name         string
		domainRecord string
		targetHasV6  bool
	}{
		{name: "with_domain_record_dual_stack", domainRecord: "app.example.com", targetHasV6: true},
		{name: "explicit_bound_records_only_dual_stack", domainRecord: "", targetHasV6: true},
		{name: "target_without_ipv6_never_writes_old_ipv6", domainRecord: "", targetHasV6: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st, err := store.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			setupTestDDNS(t, st)

			bIPv6 := ""
			if tc.targetHasV6 {
				bIPv6 = "2408:4001:200::b"
			}
			if err := st.UpsertAccount(app.Account{
				AccessKeyID: "akA", AccessKeySecret: "skA", RegionID: "cn-hongkong", GroupKey: "gA",
				InstanceID: "i-ds-a", InstanceName: "node-a", InstanceStatus: "Running",
				PublicIP: "198.51.100.10", PublicIPv6: "2408:4001:100::a", CloudPresence: "present",
			}); err != nil {
				t.Fatal(err)
			}
			if err := st.UpsertAccount(app.Account{
				AccessKeyID: "akB", AccessKeySecret: "skB", RegionID: "cn-hongkong", GroupKey: "gB",
				InstanceID: "i-ds-b", InstanceName: "node-b", InstanceStatus: "Running",
				PublicIP: "198.51.100.20", PublicIPv6: bIPv6, CloudPresence: "present",
			}); err != nil {
				t.Fatal(err)
			}
			accs, _ := st.LoadAccounts(false)
			accMap := map[int64]app.Account{}
			var accA, accB app.Account
			for _, a := range accs {
				accMap[a.ID] = a
				if a.InstanceID == "i-ds-a" {
					accA = a
				} else {
					accB = a
				}
			}

			rg, err := st.SaveRotationGroup(app.RotationGroup{
				Name:         "ds-cut-" + tc.name,
				Enabled:      true,
				Mode:         "shift",
				ShiftHours:   4,
				DomainRecord: tc.domainRecord,
				Members: []app.RotationMember{
					{AccountID: accA.ID, Priority: 1},
					{AccountID: accB.ID, Priority: 2},
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			recBoth, err := st.SaveDNSRecord(app.DNSRecord{
				Record: "app.example.com", TargetKind: "group", TargetID: rg.ID, RecordType: "BOTH", TTL: 60,
			})
			if err != nil {
				t.Fatal(err)
			}
			recV6, err := st.SaveDNSRecord(app.DNSRecord{
				Record: "v6.example.com", TargetKind: "group", TargetID: rg.ID, RecordType: "AAAA", TTL: 60,
			})
			if err != nil {
				t.Fatal(err)
			}

			t0 := time.Date(2026, 12, 20, 8, 0, 0, 0, app.BeijingLocation)
			if err := st.UpdateRotationActive(rg.ID, accA.ID, "init", t0); err != nil {
				t.Fatal(err)
			}
			rg, _ = st.GetRotationGroup(rg.ID)

			var mu sync.Mutex
			var events []string
			cli := &timelineCutoverCloud{events: &events}
			w := &Worker{
				Store: st,
				Cloud: cli,
				SyncDNSFunc: func(_ context.Context, name string, ips []string, _ bool) error {
					mu.Lock()
					events = append(events, "A:"+name+"="+strings.Join(ips, ","))
					mu.Unlock()
					return nil
				},
				SyncDNSAAAAFunc: func(_ context.Context, name string, ipv6s []string, _ bool) error {
					mu.Lock()
					events = append(events, "AAAA:"+name+"="+strings.Join(ipv6s, ","))
					mu.Unlock()
					return nil
				},
			}

			tSwitch := t0.Add(5 * time.Hour)
			if _, err := w.reconcileOneRotation(t.Context(), *rg, accMap, tSwitch, 95, "KeepCharging", false); err != nil {
				t.Fatalf("reconcileOneRotation failed: %v", err)
			}

			stopIdx := -1
			bothV6Idx := -1
			aaaaV6Idx := -1
			for i, ev := range events {
				if strings.Contains(ev, "2408:4001:100::a") {
					t.Fatalf("stale old node A IPv6 written during A->B cutover! timeline=%v", events)
				}
				if ev == "STOP:i-ds-a" {
					stopIdx = i
				}
				if ev == "AAAA:app.example.com=2408:4001:200::b" {
					bothV6Idx = i
				}
				if ev == "AAAA:v6.example.com=2408:4001:200::b" {
					aaaaV6Idx = i
				}
			}
			if stopIdx < 0 {
				t.Fatalf("expected old node A to be stopped, timeline=%v", events)
			}
			if tc.targetHasV6 {
				if bothV6Idx < 0 || aaaaV6Idx < 0 {
					t.Fatalf("expected BOTH and AAAA records updated to target B IPv6, timeline=%v", events)
				}
				if bothV6Idx >= stopIdx || aaaaV6Idx >= stopIdx {
					t.Fatalf("AAAA cutover MUST happen BEFORE stopping old node A: bothIdx=%d aaaaIdx=%d stopIdx=%d timeline=%v", bothV6Idx, aaaaV6Idx, stopIdx, events)
				}
				gotBoth, _ := st.GetDNSRecord(recBoth.ID)
				gotV6, _ := st.GetDNSRecord(recV6.ID)
				if gotBoth.LastIP != "198.51.100.20" || gotBoth.LastIPv6 != "2408:4001:200::b" || gotV6.LastIPv6 != "2408:4001:200::b" {
					t.Fatalf("unexpected persisted DNS records: both=%+v v6=%+v", gotBoth, gotV6)
				}
			}
		})
	}
}

func TestTrack5AStockWatchSpotPriceFetchAndPreservation(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SaveGroups([]app.AccountGroup{{
		GroupKey: "g-stk5a", AccessKeyID: "AK5A", AccessKeySecret: "SK5A",
		RegionID: "cn-hongkong", SiteType: "international",
	}}); err != nil {
		t.Fatal(err)
	}

	var spotMode atomic.Int32 // 0 = return 0.025, 1 = return error, 2 = return empty
	var spotCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		rw.Header().Set("Content-Type", "application/json")
		switch r.Form.Get("Action") {
		case "DescribeAvailableResource":
			_ = json.NewEncoder(rw).Encode(map[string]any{
				"AvailableZones": map[string]any{
					"AvailableZone": []any{map[string]any{
						"ZoneId": "cn-hongkong-b", "Status": "Available", "StatusCategory": "WithStock",
						"AvailableResources": map[string]any{"AvailableResource": []any{map[string]any{
							"Type": "InstanceType",
							"SupportedResources": map[string]any{"SupportedResource": []any{map[string]any{
								"Value": "ecs.t6-c1m1.large", "Status": "Available", "StatusCategory": "WithStock",
							}}},
						}}},
					}},
				},
			})
		case "DescribeSpotPriceHistory":
			spotCalls.Add(1)
			switch spotMode.Load() {
			case 1:
				rw.WriteHeader(500)
				_ = json.NewEncoder(rw).Encode(map[string]any{"Code": "InternalError"})
			case 2:
				_ = json.NewEncoder(rw).Encode(map[string]any{"Currency": "USD", "SpotPrices": map[string]any{"SpotPriceType": []any{}}})
			default:
				_ = json.NewEncoder(rw).Encode(map[string]any{
					"Currency": "USD",
					"SpotPrices": map[string]any{
						"SpotPriceType": []any{
							map[string]any{"ZoneId": "cn-hongkong-b", "InstanceType": "ecs.t6-c1m1.large", "Timestamp": "2026-12-20T04:00:00Z", "SpotPrice": 0.025},
						},
					},
				})
			}
		}
	}))
	defer srv.Close()

	svc := cloud.NewRPCService("AK5A", "SK5A", "cn-hongkong")
	svc.ECS.Endpoint = srv.URL + "/"
	svc.ECS.HTTPClient = srv.Client()
	w := &Worker{Store: st, Cloud: svc}
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, app.BeijingLocation)

	// Case 1: SpotAsPriceGo with MaxHourlyPrice==0 STILL fetches live spot price on background tick.
	spotID, err := st.SaveStockWatch(app.StockWatchRule{
		GroupKey: "g-stk5a", RegionID: "cn-hongkong", ZoneID: "cn-hongkong-b",
		InstanceType: "ecs.t6-c1m1.large", SpotStrategy: "SpotAsPriceGo",
		MaxHourlyPrice: 0, AlertOnStock: true, Enabled: true, CooldownMinutes: 60,
	})
	if err != nil {
		t.Fatal(err)
	}
	// Case 2: NoSpot with MaxHourlyPrice==0 and pre-existing LastPrice=0.042 preserves 0.042.
	noSpotID, err := st.SaveStockWatch(app.StockWatchRule{
		GroupKey: "g-stk5a", RegionID: "cn-hongkong", ZoneID: "cn-hongkong-b",
		InstanceType: "ecs.t6-c1m1.large", SpotStrategy: "NoSpot",
		MaxHourlyPrice: 0, AlertOnStock: true, Enabled: true, CooldownMinutes: 60, LastPrice: 0.042,
	})
	if err != nil {
		t.Fatal(err)
	}

	w.runStockWatches(t.Context(), now)
	gotSpot, _ := st.GetStockWatch(spotID)
	gotNoSpot, _ := st.GetStockWatch(noSpotID)
	if gotSpot.LastPrice != 0.025 || gotSpot.LastStatus != "WithStock" {
		t.Fatalf("expected SpotAsPriceGo (MaxHourlyPrice=0) to fetch & persist 0.025, got %+v", gotSpot)
	}
	if gotNoSpot.LastPrice != 0.042 || gotNoSpot.LastStatus != "WithStock" {
		t.Fatalf("expected NoSpot rule to preserve existing LastPrice=0.042 (not overwrite with 0), got %+v", gotNoSpot)
	}
	if spotCalls.Load() != 1 {
		t.Fatalf("expected 1 spot price lookup (SpotAsPriceGo only), got %d", spotCalls.Load())
	}

	// Case 3: Subsequent tick where DescribeSpotPriceHistory errors -> SpotAsPriceGo (MaxHourlyPrice=0) preserves 0.025!
	spotMode.Store(1)
	w.runStockWatches(t.Context(), now.Add(10*time.Minute))
	gotSpot2, _ := st.GetStockWatch(spotID)
	if gotSpot2.LastStatus != "WithStock" || gotSpot2.LastPrice != 0.025 {
		t.Fatalf("expected background tick to preserve LastPrice=0.025 on spot API error, got %+v", gotSpot2)
	}

	// Case 4: Empty spot points -> still preserves 0.025!
	spotMode.Store(2)
	w.runStockWatches(t.Context(), now.Add(20*time.Minute))
	gotSpot3, _ := st.GetStockWatch(spotID)
	if gotSpot3.LastStatus != "WithStock" || gotSpot3.LastPrice != 0.025 {
		t.Fatalf("expected background tick to preserve LastPrice=0.025 on empty spot points, got %+v", gotSpot3)
	}
}

func TestTrack5ACustomResetDayHandleTrafficErrorPreservesCycle(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now()
	cycle15 := app.BillingCycleKey(now, 15)
	acc := app.Account{
		ID:                  1,
		AccessKeyID:         "AK-ERR15",
		RegionID:            "cn-hongkong",
		InstanceID:          "i-err15",
		MaxTraffic:          200,
		TrafficUsed:         48.5,
		TrafficBillingMonth: cycle15,
		TrafficResetDay:     15,
		InstanceStatus:      "Running",
	}
	w := &Worker{Store: st, Cloud: &fakeCloud{}}
	w.handleTrafficError(t.Context(), &fakeCloud{}, &acc, now, 95, "notify_only", "KeepCharging", "cms timeout", errors.New("timeout"), false, false)
	if acc.TrafficBillingMonth != cycle15 {
		t.Fatalf("handleTrafficError overwrote custom cycle %q with %q", cycle15, acc.TrafficBillingMonth)
	}
	if acc.TrafficUsed != 48.5 {
		t.Fatalf("handleTrafficError wiped TrafficUsed on custom resetDay account: got %v, want 48.5", acc.TrafficUsed)
	}
}
