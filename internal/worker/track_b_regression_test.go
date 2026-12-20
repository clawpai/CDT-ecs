package worker

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/store"
)

// mockTrackBCloud implements cloud.Client + AdvancedInstanceClient + EIPReplacementClient + BillOverviewSummaryClient + measuredMonthByRegion.
type mockTrackBCloud struct {
	mu sync.Mutex

	instances     map[string]cloud.Instance
	cdtTraffic    map[string]float64 // keyed by region (or "*" default)
	billSummaries map[string]*cloud.BillOverviewSummary

	stopErrByInstance map[string]error
	started           []string
	stopped           []string
	modifiedBW        []string
	eipCalls          []string

	eipProfiles    map[string]*app.EIPProfile
	removeCBWPErr  error
	inspectErr     error
	measuredRegion []string
	measuredBytes  float64
	measuredAt     int64
}

func newMockTrackBCloud() *mockTrackBCloud {
	return &mockTrackBCloud{
		instances:         map[string]cloud.Instance{},
		cdtTraffic:        map[string]float64{},
		billSummaries:     map[string]*cloud.BillOverviewSummary{},
		stopErrByInstance: map[string]error{},
		eipProfiles:       map[string]*app.EIPProfile{},
	}
}

func (m *mockTrackBCloud) DescribeRegions(context.Context) ([]map[string]any, error) { return nil, nil }
func (m *mockTrackBCloud) DescribeZones(context.Context, string) ([]map[string]any, error) {
	return nil, nil
}
func (m *mockTrackBCloud) DescribeInstances(_ context.Context, _ string) ([]cloud.Instance, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]cloud.Instance, 0, len(m.instances))
	for _, inst := range m.instances {
		out = append(out, inst)
	}
	return out, nil
}
func (m *mockTrackBCloud) RunInstances(context.Context, cloud.RunRequest) (cloud.RunResult, error) {
	return cloud.RunResult{}, nil
}
func (m *mockTrackBCloud) PrepareNetwork(context.Context, string, string, string, string) (string, string, string, error) {
	return "", "", "", nil
}
func (m *mockTrackBCloud) CleanupNetwork(context.Context, string, string, string, string) error {
	return nil
}

func (m *mockTrackBCloud) DescribeInstance(_ context.Context, _, instanceID string) (*cloud.Instance, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if inst, ok := m.instances[instanceID]; ok {
		cp := inst
		return &cp, nil
	}
	return nil, &cloud.APIError{Code: "InvalidInstanceId.NotFound", Message: "not found"}
}

func (m *mockTrackBCloud) StartInstance(_ context.Context, _, instanceID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.started = append(m.started, instanceID)
	if inst, ok := m.instances[instanceID]; ok {
		inst.Status = "Running"
		m.instances[instanceID] = inst
	}
	return nil
}

func (m *mockTrackBCloud) StopInstance(_ context.Context, _, instanceID, mode string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopped = append(m.stopped, instanceID+":"+mode)
	if err, ok := m.stopErrByInstance[instanceID]; ok && err != nil {
		return err
	}
	if inst, ok := m.instances[instanceID]; ok {
		inst.Status = "Stopped"
		m.instances[instanceID] = inst
	}
	return nil
}

func (m *mockTrackBCloud) StopInstanceWithOptions(ctx context.Context, region, instanceID, mode string, _ bool) error {
	return m.StopInstance(ctx, region, instanceID, mode)
}

func (m *mockTrackBCloud) DeleteInstance(context.Context, string, string) error { return nil }

func (m *mockTrackBCloud) GetTraffic(_ context.Context, region string) (float64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if v, ok := m.cdtTraffic[region]; ok {
		return v, nil
	}
	if v, ok := m.cdtTraffic["*"]; ok {
		return v, nil
	}
	return 0, nil
}

func (m *mockTrackBCloud) GetOutboundTrafficDelta(context.Context, string, string, string, int64, int64) (float64, int64, int, string, error) {
	return 0, 0, 0, "", cloud.ErrMetricNoData
}

func (m *mockTrackBCloud) GetBilling(context.Context, string, string, string) (float64, float64, string, error) {
	return 0, 0, "USD", nil
}

func (m *mockTrackBCloud) AllocateEIP(context.Context, string) (string, string, error) {
	return "eip-new", "198.51.100.99", nil
}
func (m *mockTrackBCloud) AssociateEIP(context.Context, string, string, string) error { return nil }
func (m *mockTrackBCloud) UnassociateEIP(_ context.Context, _, allocID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.eipCalls = append(m.eipCalls, "unassoc:"+allocID)
	return nil
}
func (m *mockTrackBCloud) ReleaseEIP(_ context.Context, _, allocID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.eipCalls = append(m.eipCalls, "release:"+allocID)
	return nil
}
func (m *mockTrackBCloud) InspectEIPProfile(_ context.Context, _, allocID string) (*app.EIPProfile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.eipCalls = append(m.eipCalls, "inspect:"+allocID)
	if m.inspectErr != nil {
		return nil, m.inspectErr
	}
	if p, ok := m.eipProfiles[allocID]; ok {
		cp := *p
		return &cp, nil
	}
	return &app.EIPProfile{AllocationID: allocID}, nil
}
func (m *mockTrackBCloud) AllocateEIPWithProfile(context.Context, cloud.EIPAllocateOptions) (string, string, error) {
	return "eip-new", "198.51.100.99", nil
}
func (m *mockTrackBCloud) AddCommonBandwidthPackageIP(context.Context, string, string, string) error {
	return nil
}
func (m *mockTrackBCloud) RemoveCommonBandwidthPackageIP(_ context.Context, _, pkgID, allocID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.eipCalls = append(m.eipCalls, "remove_cbwp:"+pkgID+":"+allocID)
	return m.removeCBWPErr
}
func (m *mockTrackBCloud) WaitEIPStatus(_ context.Context, _, allocID, status string, _ time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.eipCalls = append(m.eipCalls, "wait_eip:"+allocID+":"+status)
	return nil
}
func (m *mockTrackBCloud) WaitInstanceReady(context.Context, string, string, time.Duration) error {
	return nil
}
func (m *mockTrackBCloud) RebootInstance(context.Context, string, string, bool) error {
	return nil
}
func (m *mockTrackBCloud) ModifyBandwidth(_ context.Context, _, instanceID, _, _ string, mbps int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.modifiedBW = append(m.modifiedBW, fmt.Sprintf("%s:%d", instanceID, mbps))
	return nil
}
func (m *mockTrackBCloud) DescribeInstanceVncURL(context.Context, string, string) (string, error) {
	return "", nil
}
func (m *mockTrackBCloud) BlockSecurityGroupEgress(context.Context, string, string) error {
	return nil
}
func (m *mockTrackBCloud) UnblockSecurityGroupEgress(context.Context, string, string) error {
	return nil
}
func (m *mockTrackBCloud) GetBillOverviewSummary(_ context.Context, siteType, cycle string) (*cloud.BillOverviewSummary, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s, ok := m.billSummaries[siteType+"|"+cycle]; ok {
		cp := *s
		return &cp, nil
	}
	if s, ok := m.billSummaries["*"]; ok {
		cp := *s
		return &cp, nil
	}
	return nil, errors.New("no summary")
}
func (m *mockTrackBCloud) CurrentMonthTrafficForRegion(_ context.Context, region, _, _ string, _, _ int64) (float64, int64, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.measuredRegion = append(m.measuredRegion, region)
	return m.measuredBytes, m.measuredAt, 1, nil
}
func (m *mockTrackBCloud) DescribeAvailableEIPs(context.Context, string) ([]cloud.OrphanEIP, error) {
	return nil, nil
}
func (m *mockTrackBCloud) DescribeAvailableDisks(context.Context, string) ([]cloud.OrphanDisk, error) {
	return nil, nil
}
func (m *mockTrackBCloud) DescribeOrphanSnapshots(context.Context, string) ([]cloud.OrphanSnapshot, error) {
	return nil, nil
}
func (m *mockTrackBCloud) DeleteDisk(context.Context, string, string) error     { return nil }
func (m *mockTrackBCloud) DeleteSnapshot(context.Context, string, string) error { return nil }

var (
	_ cloud.Client                  = (*mockTrackBCloud)(nil)
	_ cloud.AdvancedInstanceClient  = (*mockTrackBCloud)(nil)
	_ cloud.EIPReplacementClient    = (*mockTrackBCloud)(nil)
	_ cloud.BillOverviewSummaryClient = (*mockTrackBCloud)(nil)
	_ cloud.OrphanResourceClient    = (*mockTrackBCloud)(nil)
	_ measuredMonthByRegion         = (*mockTrackBCloud)(nil)
)

// [P1-B1] Day-1 monthly rollover race in ApplyAutoThrottle & checkWarnings.
func TestDay1RolloverStaleCDTDoesNotThrottleOrSilenceWarnings(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SetSettings(map[string]string{
		"traffic_warnings":      "70,80,90",
		"auto_throttle_enabled": "1",
		"auto_throttle_percent": "85",
		"auto_throttle_mbps":    "50",
	}); err != nil {
		t.Fatal(err)
	}

	if err := st.UpsertAccount(app.Account{
		AccessKeyID:         "ak-day1",
		AccessKeySecret:     "sk-day1",
		RegionID:            "cn-hongkong",
		InstanceID:          "i-day1",
		InstanceStatus:      "Running",
		PublicIP:            "198.51.100.10",
		PublicIPMode:        "ecs_public_ip",
		InternetBandwidth:   200,
		MaxTraffic:          200,
		GroupKey:            "g-day1",
		TrafficAPIStatus:    "ok",
		TrafficUsed:         0.5,
		TrafficBillingMonth: "2026-12",
	}); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(false)
	acc := accs[0]

	mc := newMockTrackBCloud()
	// Stale November CDT reading (180 GB = 90%) still reported at Dec 1 00:15 Beijing time!
	mc.cdtTraffic["*"] = 180.0
	w := &Worker{Store: st, Cloud: mc}

	dec1_0015 := time.Date(2026, 12, 1, 0, 15, 0, 0, app.BeijingLocation)
	if ok := w.applyTrafficProtection(context.Background(), mc, &acc, dec1_0015, 95, "stop_and_notify", "KeepCharging", 0.5, true, false, false); !ok {
		t.Fatal("applyTrafficProtection returned false")
	}

	// Must NOT throttle on stale Day-1 CDT!
	if len(mc.modifiedBW) != 0 {
		t.Fatalf("stale Dec 1 00:15 CDT triggered auto-throttle: %v", mc.modifiedBW)
	}
	if rec := ReadThrottleRecord(st, acc.ID); rec != nil {
		t.Fatalf("stale Dec 1 00:15 CDT persisted throttle record: %+v", rec)
	}
	// Must NOT write Dec warning watermark (which would silence real Dec warnings)!
	warnKey := "warn_" + shortHash(w.poolID(acc)) + "_2026-12"
	if got := st.GetSetting(warnKey, ""); got != "" {
		t.Fatalf("stale Dec 1 00:15 CDT silenced December warnings by writing %s=%q", warnKey, got)
	}

	// Direct ApplyAutoThrottle call with source="CDT" on Dec 1 00:15 without corroboration must also skip.
	if acted, err := w.ApplyAutoThrottle(context.Background(), mc, &acc, dec1_0015, 90, 95, "CDT"); err != nil || acted {
		t.Fatalf("direct ApplyAutoThrottle on Day-1 CDT = (%v, %v), want (false, nil)", acted, err)
	}

	// When current-month CMS independently corroborates 86% (172 GB) on Dec 1 00:20,
	// BOTH warning (80%, NOT uncorroborated 90%) AND auto-throttle (85%) MUST fire!
	acc.TrafficUsed = 172.0
	acc.TrafficBillingMonth = "2026-12"
	if ok := w.applyTrafficProtection(context.Background(), mc, &acc, dec1_0015.Add(5*time.Minute), 95, "stop_and_notify", "KeepCharging", 172.0, true, false, false); !ok {
		t.Fatal("applyTrafficProtection with corroborated CMS returned false")
	}
	if len(mc.modifiedBW) != 1 || mc.modifiedBW[0] != "i-day1:50" {
		t.Fatalf("corroborated Dec 1 CMS did not trigger auto-throttle: %v", mc.modifiedBW)
	}
	if got := st.GetSetting(warnKey, ""); got != "80" {
		t.Fatalf("corroborated 86%% CMS should write 80%% warning (not 90%%), got %s=%q", warnKey, got)
	}

	// After the 2-hour rollover window (Dec 1 02:05), CDT 90% triggers 90% warning normally.
	dec1_0205 := time.Date(2026, 12, 1, 2, 5, 0, 0, app.BeijingLocation)
	if ok := w.applyTrafficProtection(context.Background(), mc, &acc, dec1_0205, 95, "stop_and_notify", "KeepCharging", 10.0, true, false, false); !ok {
		t.Fatal("applyTrafficProtection at 02:05 returned false")
	}
	if got := st.GetSetting(warnKey, ""); got != "90" {
		t.Fatalf("post-window 02:05 CDT 90%% should write 90%% warning, got %s=%q", warnKey, got)
	}
}

// [P1-B2] + [P1-B3] Bound DNS failure aborts BEFORE stopping old instance;
// off-duty stop failure after DNS cutover preserves persisted ActiveAccountID & dutyStart.
func TestRotationBoundDNSCutoverFailureAndActiveNodePersistence(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SetSettings(map[string]string{
		"ddns_enabled": "1",
		"ddns_domain":  "example.com",
	})

	for _, a := range []app.Account{
		{AccessKeyID: "ak1", RegionID: "cn-hongkong", InstanceID: "i-rot-a", InstanceStatus: "Running", PublicIP: "198.51.100.1", MaxTraffic: 200, GroupKey: "g1"},
		{AccessKeyID: "ak2", RegionID: "cn-hongkong", InstanceID: "i-rot-b", InstanceStatus: "Running", PublicIP: "198.51.100.2", MaxTraffic: 200, GroupKey: "g2"},
	} {
		if err := st.UpsertAccount(a); err != nil {
			t.Fatal(err)
		}
	}
	accs, _ := st.LoadAccounts(false)
	accA, accB := accs[0], accs[1]
	accMap := map[int64]app.Account{accA.ID: accA, accB.ID: accB}

	// Group uses ONLY explicit bound dns_records (empty rg.DomainRecord) to hit rotation.go:807!
	rg, err := st.SaveRotationGroup(app.RotationGroup{
		Name:       "bound-dns-group",
		Enabled:    true,
		Mode:       "shift",
		ShiftHours: 4,
		Members: []app.RotationMember{
			{AccountID: accA.ID, Priority: 1},
			{AccountID: accB.ID, Priority: 2},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveDNSRecord(app.DNSRecord{
		Record:     "app.example.com",
		TargetKind: "group",
		TargetID:   rg.ID,
		TTL:        120,
	}); err != nil {
		t.Fatal(err)
	}
	t0 := time.Date(2026, 12, 20, 8, 0, 0, 0, app.BeijingLocation)
	if err := st.UpdateRotationActive(rg.ID, accA.ID, "init", t0); err != nil {
		t.Fatal(err)
	}
	rg, _ = st.GetRotationGroup(rg.ID)

	mc := newMockTrackBCloud()
	mc.instances["i-rot-a"] = cloud.Instance{ID: "i-rot-a", Status: "Running", PublicIP: "198.51.100.1"}
	mc.instances["i-rot-b"] = cloud.Instance{ID: "i-rot-b", Status: "Running", PublicIP: "198.51.100.2"}

	// Part 1 [P1-B2]: SyncBoundDNSForGroup fails -> must return error and NOT stop i-rot-a!
	dnsShouldFail := true
	w := &Worker{
		Store: st,
		Cloud: mc,
		SyncDNSFunc: func(_ context.Context, _ string, _ []string, _ bool) error {
			if dnsShouldFail {
				return errors.New("dns provider timeout")
			}
			return nil
		},
	}
	tSwitch := t0.Add(5 * time.Hour)
	if _, err := w.reconcileOneRotation(context.Background(), *rg, accMap, tSwitch, 95, "KeepCharging", false); err == nil {
		t.Fatal("expected error when SyncBoundDNSForGroup fails")
	}
	if len(mc.stopped) != 0 {
		t.Fatalf("old instance was stopped despite SyncBoundDNSForGroup failure: %v", mc.stopped)
	}
	afterFail, _ := st.GetRotationGroup(rg.ID)
	if afterFail.ActiveAccountID != accA.ID {
		t.Fatalf("ActiveAccountID mutated on DNS failure: got %d, want %d", afterFail.ActiveAccountID, accA.ID)
	}

	// Part 2 [P1-B3]: DNS cutover succeeds, but stopping off-duty i-rot-a fails ->
	// DB ActiveAccountID & dutyStart MUST be persisted to accB BEFORE stopping i-rot-a!
	dnsShouldFail = false
	mc.stopErrByInstance["i-rot-a"] = errors.New("TemporaryEcsStopError")
	_, stopErr := w.reconcileOneRotation(context.Background(), *afterFail, accMap, tSwitch, 95, "KeepCharging", false)
	if stopErr == nil || !strings.Contains(stopErr.Error(), "旧实例停机失败") {
		t.Fatalf("expected off-duty stop error to be reported, got %v", stopErr)
	}
	afterCut, _ := st.GetRotationGroup(rg.ID)
	if afterCut.ActiveAccountID != accB.ID {
		t.Fatalf("ActiveAccountID desynced from live DNS after off-duty stop error: got %d, want %d", afterCut.ActiveAccountID, accB.ID)
	}
	dutyAcc, dutyTS, ok := parseDutyStart(st.GetSetting(dutyStartKey(rg.ID), ""))
	if !ok || dutyAcc != accB.ID || dutyTS != tSwitch.Unix() {
		t.Fatalf("dutyStart not persisted for new active node: ok=%v acc=%d ts=%d want=(%d,%d)", ok, dutyAcc, dutyTS, accB.ID, tSwitch.Unix())
	}
}

// [P1-B4] pollAwaitingRotationsAt must use non-nil Worker receiver and filter out paused, EIP-switching, and health-failed nodes.
func TestPollAwaitingRotationsFiltersPausedEIPSwitchAndHealthFailedInRoundRobin(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SetSettings(map[string]string{
		"ddns_enabled": "1",
		"ddns_domain":  "example.com",
	})

	now := time.Now()
	seed := []app.Account{
		{AccessKeyID: "ak1", RegionID: "cn-hongkong", InstanceID: "i-rr-1", InstanceStatus: "Running", PublicIP: "198.51.100.1", MaxTraffic: 200, GroupKey: "g1"},
		{AccessKeyID: "ak2", RegionID: "cn-hongkong", InstanceID: "i-rr-2", InstanceStatus: "Starting", PublicIP: "198.51.100.2", MaxTraffic: 200, GroupKey: "g2"},
		{AccessKeyID: "ak3", RegionID: "cn-hongkong", InstanceID: "i-rr-3", InstanceStatus: "Running", PublicIP: "198.51.100.3", MaxTraffic: 200, GroupKey: "g3"},
		{AccessKeyID: "ak4", RegionID: "cn-hongkong", InstanceID: "i-rr-4", InstanceStatus: "Running", PublicIP: "198.51.100.4", MaxTraffic: 200, GroupKey: "g4"},
		{AccessKeyID: "ak5", RegionID: "cn-hongkong", InstanceID: "i-rr-5", InstanceStatus: "Running", PublicIP: "198.51.100.5", MaxTraffic: 200, GroupKey: "g5"},
	}
	for _, a := range seed {
		if err := st.UpsertAccount(a); err != nil {
			t.Fatal(err)
		}
	}
	all, _ := st.LoadAccounts(false)
	byIID := map[string]app.Account{}
	for _, a := range all {
		byIID[a.InstanceID] = a
	}

	// Pause i-rr-3, mark i-rr-4 as mid-EIP-switch, mark i-rr-5 as health-failed!
	_ = st.SetSetting(fmt.Sprint("paused_", byIID["i-rr-3"].ID), fmt.Sprint(now.Add(time.Hour).Unix()))
	if _, err := st.CreateEIPReplacement(app.EIPReplacement{
		AccountID: byIID["i-rr-4"].ID, InstanceID: "i-rr-4", RegionID: "cn-hongkong",
		State: "switching", OldAllocationID: "eip-old-4", OldIP: "198.51.100.4",
	}, nil); err != nil {
		t.Fatal(err)
	}

	rg, err := st.SaveRotationGroup(app.RotationGroup{
		Name: "rr-await", Enabled: true, Mode: "balance",
		DomainRecord: "rr.example.com", DNSMode: "round_robin",
		Members: []app.RotationMember{
			{AccountID: byIID["i-rr-1"].ID, Priority: 1},
			{AccountID: byIID["i-rr-2"].ID, Priority: 2},
			{AccountID: byIID["i-rr-3"].ID, Priority: 3},
			{AccountID: byIID["i-rr-4"].ID, Priority: 4},
			{AccountID: byIID["i-rr-5"].ID, Priority: 5},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = st.UpdateRotationActive(rg.ID, byIID["i-rr-1"].ID, "init", now)

	mc := newMockTrackBCloud()
	mc.instances["i-rr-2"] = cloud.Instance{ID: "i-rr-2", Status: "Running", PublicIP: "198.51.100.2"}

	var gotDNS [][]string
	w := &Worker{
		Store: st,
		Cloud: mc,
		SyncDNSFunc: func(_ context.Context, _ string, ips []string, _ bool) error {
			gotDNS = append(gotDNS, append([]string(nil), ips...))
			return nil
		},
	}
	w.markHealthFailedAccount(rg.ID, byIID["i-rr-5"].ID, now)
	w.markRotationAwaiting(rg.ID, now)

	w.pollAwaitingRotationsAt(context.Background(), now)

	want := []string{"198.51.100.1", "198.51.100.2"}
	if len(gotDNS) != 1 || !reflect.DeepEqual(gotDNS[0], want) {
		t.Fatalf("pollAwaitingRotationsAt injected unhealthy nodes into round_robin DNS: got %v, want [%v]", gotDNS, want)
	}
}

// [P1-B5] unassociateAndReleaseEIP removes EIP from CommonBandwidthPackage before ReleaseEIP.
func TestUnassociateAndReleaseEIPRemovesFromCBWPBeforeRelease(t *testing.T) {
	mc := newMockTrackBCloud()
	mc.eipProfiles["eip-cbwp-1"] = &app.EIPProfile{
		AllocationID:       "eip-cbwp-1",
		BandwidthPackageID: "cbwp-999",
	}

	if err := unassociateAndReleaseEIP(context.Background(), mc, "cn-hongkong", "eip-cbwp-1"); err != nil {
		t.Fatalf("unassociateAndReleaseEIP failed: %v", err)
	}
	wantOrder := []string{
		"unassoc:eip-cbwp-1",
		"wait_eip:eip-cbwp-1:Available",
		"inspect:eip-cbwp-1",
		"remove_cbwp:cbwp-999:eip-cbwp-1",
		"wait_eip:eip-cbwp-1:Available",
		"release:eip-cbwp-1",
	}
	if !reflect.DeepEqual(mc.eipCalls, wantOrder) {
		t.Fatalf("unexpected EIP teardown sequence:\ngot:  %v\nwant: %v", mc.eipCalls, wantOrder)
	}

	// If RemoveCommonBandwidthPackageIP fails, ReleaseEIP MUST NOT be called.
	mcFail := newMockTrackBCloud()
	mcFail.eipProfiles["eip-cbwp-2"] = &app.EIPProfile{AllocationID: "eip-cbwp-2", BandwidthPackageID: "cbwp-888"}
	mcFail.removeCBWPErr = errors.New("cbwp busy")
	if err := unassociateAndReleaseEIP(context.Background(), mcFail, "cn-hongkong", "eip-cbwp-2"); err == nil {
		t.Fatal("expected error when CBWP removal fails")
	}
	for _, call := range mcFail.eipCalls {
		if strings.HasPrefix(call, "release:") {
			t.Fatalf("ReleaseEIP called despite CBWP removal error: %v", mcFail.eipCalls)
		}
	}
}

// [P2-B3] ConvertCurrencyStrict and budget evaluation with non-USD/CNY BSS currencies (e.g. JPY).
func TestBudgetCurrencyStrictRejectsUnsupportedForeignCurrency(t *testing.T) {
	// 1. Unit checks for ConvertCurrencyStrict & fallback to app.DefaultUSDRate (not 7.0).
	if v, ok := ConvertCurrencyStrict(10, "USD", "CNY", 0); !ok || math.Abs(v-10*app.DefaultUSDRate) > 1e-6 {
		t.Fatalf("ConvertCurrencyStrict(10, USD->CNY, fallback) = (%v, %v), want (%v, true)", v, ok, 10*app.DefaultUSDRate)
	}
	if v, ok := ConvertCurrencyStrict(150, "JPY", "JPY", 6.7088); !ok || v != 150 {
		t.Fatalf("same-currency JPY->JPY = (%v, %v), want (150, true)", v, ok)
	}
	for _, pair := range [][2]string{{"JPY", "USD"}, {"JPY", "CNY"}, {"EUR", "USD"}, {"HKD", "CNY"}, {"", "USD"}} {
		if v, ok := ConvertCurrencyStrict(150, pair[0], pair[1], 6.7088); ok || v != 0 {
			t.Fatalf("ConvertCurrencyStrict(%s->%s) = (%v, %v), want (0, false)", pair[0], pair[1], v, ok)
		}
	}

	// 2. Budget rotation with BudgetLimit=10 USD and a JPY-billed International account (150 JPY ~= $1 USD)
	// must NOT silently convert 150 JPY -> 150 USD and falsely trip budget exhaustion / stop_all!
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.UpsertAccount(app.Account{
		AccessKeyID:    "ak-jpy",
		RegionID:       "ap-northeast-1",
		SiteType:       "international",
		InstanceID:     "i-jpy-1",
		InstanceStatus: "Running",
		PublicIP:       "198.51.100.30",
		MaxTraffic:     200,
		GroupKey:       "g-jpy",
	}); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(false)
	acc := accs[0]
	rg, err := st.SaveRotationGroup(app.RotationGroup{
		Name: "jpy-budget", Enabled: true, Mode: "budget",
		Plan: app.RotationPlan{
			BudgetLimit:           10.0,
			BudgetCurrency:        "USD",
			BudgetExhaustedAction: "stop_all",
		},
		Members: []app.RotationMember{{AccountID: acc.ID, Priority: 1, OffAction: "stop"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, app.BeijingLocation)
	_ = st.UpdateRotationActive(rg.ID, acc.ID, "init", now)
	rg, _ = st.GetRotationGroup(rg.ID)

	mc := newMockTrackBCloud()
	mc.instances["i-jpy-1"] = cloud.Instance{ID: "i-jpy-1", Status: "Running", PublicIP: "198.51.100.30"}
	mc.billSummaries["*"] = &cloud.BillOverviewSummary{
		Currency:       "JPY",
		PretaxAmount:   150.0,
		AfterTaxAmount: 150.0,
		FetchedAt:      now.Unix(),
	}
	w := &Worker{Store: st, Cloud: mc}

	msg, err := w.reconcileOneRotation(context.Background(), *rg, map[int64]app.Account{acc.ID: acc}, now, 95, "StopCharging", false)
	if err != nil {
		t.Fatalf("reconcileOneRotation(JPY) returned error: %v", err)
	}
	if !strings.Contains(msg, "不兼容") {
		t.Fatalf("expected currency-incompatibility message, got %q", msg)
	}
	if len(mc.stopped) != 0 {
		t.Fatalf("JPY account was falsely stopped as USD budget-exhausted: %v", mc.stopped)
	}
}

// [P2-B4] Standby unconfirmed traffic must NOT freeze rotation/failover for healthy members.
func TestStandbyUnconfirmedTrafficDoesNotFreezeRotationFailover(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, app.BeijingLocation)
	cycle := app.BillingNow(now).Format("2006-01")

	seed := []app.Account{
		// Active node A is down (Stopped) -> needs failover!
		{AccessKeyID: "ak-a", RegionID: "cn-hongkong", InstanceID: "i-fo-a", InstanceStatus: "Stopped", PublicIP: "198.51.100.11", MaxTraffic: 200, GroupKey: "ga", TrafficUsed: 5, TrafficAPIStatus: "ok", TrafficBillingMonth: cycle, ScheduleBlockedByTraffic: true},
		// Standby B has a lone unconfirmed high CMS reading (195 GB >= 95% of 200 GB) while CDT still reports 10 GB.
		{AccessKeyID: "ak-b", RegionID: "cn-hongkong", InstanceID: "i-fo-b", InstanceStatus: "Running", PublicIP: "198.51.100.12", MaxTraffic: 200, GroupKey: "gb", TrafficUsed: 195, TrafficAPIStatus: "ok", TrafficBillingMonth: cycle},
		// Standby C is completely healthy (10 GB / 200 GB, Running).
		{AccessKeyID: "ak-c", RegionID: "cn-hongkong", InstanceID: "i-fo-c", InstanceStatus: "Running", PublicIP: "198.51.100.13", MaxTraffic: 200, GroupKey: "gc", TrafficUsed: 10, TrafficAPIStatus: "ok", TrafficBillingMonth: cycle},
	}
	for _, a := range seed {
		if err := st.UpsertAccount(a); err != nil {
			t.Fatal(err)
		}
	}
	accs, _ := st.LoadAccounts(false)
	accA, accB, accC := accs[0], accs[1], accs[2]

	rg, err := st.SaveRotationGroup(app.RotationGroup{
		Name: "failover-standby-unconfirmed", Enabled: true, Mode: "failover",
		Members: []app.RotationMember{
			{AccountID: accA.ID, Priority: 1},
			{AccountID: accB.ID, Priority: 2},
			{AccountID: accC.ID, Priority: 3},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = st.UpdateRotationActive(rg.ID, accA.ID, "init", now.Add(-time.Hour))
	rg, _ = st.GetRotationGroup(rg.ID)

	mc := newMockTrackBCloud()
	mc.cdtTraffic["*"] = 10.0 // Official CDT contradicts B's lone CMS spike so confirm(B) returns false!
	w := &Worker{Store: st, Cloud: mc}

	accMap := map[int64]app.Account{accA.ID: accA, accB.ID: accB, accC.ID: accC}
	msg, err := w.reconcileOneRotation(context.Background(), *rg, accMap, now, 95, "KeepCharging", false)
	if err != nil {
		t.Fatalf("reconcileOneRotation failed: %v", err)
	}
	after, _ := st.GetRotationGroup(rg.ID)
	if after.ActiveAccountID != accC.ID {
		t.Fatalf("expected failover to healthy standby C (%d), got active=%d msg=%q", accC.ID, after.ActiveAccountID, msg)
	}

	// Now verify the opposite: when the UNCONFIRMED member IS ActiveAccountID (C spikes on first sample),
	// the group DOES hold ("用量待复核，保持原调度") instead of flapping away prematurely.
	accC.TrafficUsed = 195
	accMap[accC.ID] = accC
	msg2, err := w.reconcileOneRotation(context.Background(), *after, accMap, now, 95, "KeepCharging", false)
	if err != nil || !strings.Contains(msg2, "用量待复核") {
		t.Fatalf("expected active node unconfirmed traffic to hold, got msg=%q err=%v", msg2, err)
	}
	after2, _ := st.GetRotationGroup(rg.ID)
	if after2.ActiveAccountID != accC.ID {
		t.Fatalf("active node switched away despite unconfirmed traffic: got %d, want %d", after2.ActiveAccountID, accC.ID)
	}
}

// [P2-B5b] SampleTraffic & recheckHighSample pass account.RegionID to CurrentMonthTrafficForRegion.
func TestSampleTrafficAndHighSamplesPassAccountRegion(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, app.BeijingLocation)
	if err := st.UpsertAccount(app.Account{
		AccessKeyID:         "ak-reg",
		RegionID:            "ap-southeast-1",
		InstanceID:          "i-reg-1",
		InstanceStatus:      "Running",
		PublicIP:            "198.51.100.40",
		MaxTraffic:          200,
		GroupKey:            "g-reg",
		TrafficAPIStatus:    "ok",
		TrafficUsed:         195,
		TrafficBillingMonth: "2026-12",
	}); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(false)
	acc := accs[0]

	mc := newMockTrackBCloud()
	mc.measuredBytes = 50 * (1 << 30)
	mc.measuredAt = now.Add(-time.Minute).UnixMilli()
	w := &Worker{Store: st, Cloud: mc}

	reading, err := w.SampleTraffic(context.Background(), mc, acc, now)
	if err != nil || reading.GB != 50 {
		t.Fatalf("SampleTraffic = (%+v, %v), want 50 GB", reading, err)
	}
	if len(mc.measuredRegion) != 1 || mc.measuredRegion[0] != "ap-southeast-1" {
		t.Fatalf("SampleTraffic passed regions %v, want [ap-southeast-1]", mc.measuredRegion)
	}

	// Verify recheckHighSample also passes acc.RegionID.
	mc.measuredRegion = nil
	mc.measuredBytes = 196 * (1 << 30)
	mc.measuredAt = now.Add(-10 * time.Second).UnixMilli()
	mc.instances["i-reg-1"] = cloud.Instance{ID: "i-reg-1", Status: "Running", PublicIP: "198.51.100.40"}
	sampleAt := now.Add(-30 * time.Second).Unix()
	st.Observe(acc, now, store.Observation{Month: "2026-12", CMSAt: sampleAt, CMSGB: 195})
	ev := thresholdEvidence{
		AccountID: acc.ID,
		Source:    "CMS",
		CheckedAt: now.Add(-20 * time.Second).Unix(),
		SampleAt:  sampleAt,
		Amount:    195,
		Line:      190, // 95% of 200
		Verified:  false,
	}
	key := w.evidenceKey(acc, now)
	_ = st.SetSetting(key, fmt.Sprintf(`{"AccountID":%d,"Source":"CMS","CheckedAt":%d,"SampleAt":%d,"Amount":195,"Line":190,"Verified":false}`, ev.AccountID, ev.CheckedAt, ev.SampleAt))
	w.recheckHighSample(context.Background(), now, ev)
	if len(mc.measuredRegion) != 1 || mc.measuredRegion[0] != "ap-southeast-1" {
		t.Fatalf("recheckHighSample passed regions %v, want [ap-southeast-1]", mc.measuredRegion)
	}
}

// [P3-B1..B3] Keepalive PrePaid StoppedMode guard, accurate Spot message in orphans.go, and daily_summary Ceil expiry days.
func TestMinorBackendPolishPrePaidStoppedModeSpotMessageAndDailySummaryCeil(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	mc := newMockTrackBCloud()
	w := &Worker{Store: st, Cloud: mc}

	// 1. PrePaid instance must NOT have StoppedMode optimistically overwritten with "StopCharging".
	prePaid := app.Account{
		ID:                 1,
		RegionID:           "cn-hongkong",
		InstanceID:         "i-prepaid",
		InstanceChargeType: "PrePaid",
		StoppedMode:        "Not-applicable",
	}
	if _, err := StopInstancePreferredPublic(context.Background(), st, mc, &prePaid, "StopCharging", false); err != nil {
		t.Fatalf("StopInstancePreferredPublic(PrePaid) failed: %v", err)
	}
	if prePaid.StoppedMode == "StopCharging" {
		t.Fatalf("PrePaid StoppedMode was optimistically overwritten with StopCharging")
	}
	if _, err := w.stopInstancePreferred(context.Background(), mc, &prePaid, "StopCharging", false); err != nil {
		t.Fatalf("stopInstancePreferred(PrePaid) failed: %v", err)
	}
	if prePaid.StoppedMode == "StopCharging" {
		t.Fatalf("stopInstancePreferred overwrote PrePaid StoppedMode with StopCharging")
	}

	// PostPaid instance DOES record StoppedMode="StopCharging".
	postPaid := app.Account{
		ID:                 2,
		RegionID:           "cn-hongkong",
		InstanceID:         "i-postpaid",
		InstanceChargeType: "PostPaid",
		StoppedMode:        "KeepCharging",
	}
	if _, err := w.stopInstancePreferred(context.Background(), mc, &postPaid, "StopCharging", false); err != nil {
		t.Fatalf("stopInstancePreferred(PostPaid) failed: %v", err)
	}
	if postPaid.StoppedMode != "StopCharging" {
		t.Fatalf("PostPaid StoppedMode = %q, want StopCharging", postPaid.StoppedMode)
	}

	// 2. Spot instance in orphans.go keeps CanCleanup=false with accurate capacity-risk wording.
	if err := st.UpsertAccount(app.Account{
		AccessKeyID:        "ak-spot",
		RegionID:           "cn-hongkong",
		InstanceID:         "i-spot-stopped",
		InstanceStatus:     "Stopped",
		StoppedMode:        "KeepCharging",
		InstanceChargeType: "PostPaid",
		SpotStrategy:       "SpotAsPriceGo",
		GroupKey:           "g-spot",
	}); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(false)
	spotAcc := accs[0]
	scan, err := ScanOrphanResources(context.Background(), st, mc, nil)
	if err != nil {
		t.Fatalf("ScanOrphanResources: %v", err)
	}
	if len(scan.Items) != 1 || scan.Items[0].CanCleanup || strings.Contains(scan.Items[0].CleanupBlockedMsg, "不支持阿里云") {
		t.Fatalf("unexpected Spot orphan item: %+v", scan.Items)
	}
	if _, err := CleanupOrphanResource(context.Background(), st, mc, nil, OrphanCleanupRequest{
		Kind: "keep_charging_stopped", AccountID: spotAcc.ID, ResourceID: "i-spot-stopped",
	}); err == nil || strings.Contains(err.Error(), "不支持 StopCharging") {
		t.Fatalf("unexpected CleanupOrphanResource(Spot) error: %v", err)
	}

	// 3. daily_summary PrePaid remaining days aligns with v3_maintenance.go using math.Ceil.
	nowBJ := time.Date(2026, 12, 10, 9, 0, 0, 0, app.BeijingLocation)
	// Expiring in 36 hours (1.5 days) -> Ceil = 2 days (truncation would have produced 1 day).
	exp36h := nowBJ.Add(36 * time.Hour).UTC().Format("2006-01-02T15:04Z")
	if err := st.UpsertAccount(app.Account{
		AccessKeyID:        "ak-exp",
		RegionID:           "cn-hongkong",
		InstanceID:         "i-exp-36h",
		InstanceStatus:     "Running",
		InstanceChargeType: "PrePaid",
		ExpiredTime:        exp36h,
		GroupKey:           "g-exp",
		Remark:             "ExpNode",
	}); err != nil {
		t.Fatal(err)
	}
	ev, err := w.dailyTrafficEventAt(context.Background(), nowBJ.AddDate(0, 0, -1), nowBJ)
	if err != nil {
		t.Fatalf("dailyTrafficEventAt: %v", err)
	}
	if !strings.Contains(ev.Text, "ExpNode：包年包月剩余约 2 天到期") {
		t.Fatalf("expected Ceil remaining days (2 天) in daily summary, got:\n%s", ev.Text)
	}
}
