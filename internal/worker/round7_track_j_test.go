package worker

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/store"
)

type trackJOrphanCloud struct {
	fakeCloud
	mu            sync.Mutex
	eips          []cloud.OrphanEIP
	disks         []cloud.OrphanDisk
	snaps         []cloud.OrphanSnapshot
	releasedEIPs  []string
	deletedDisks  []string
	deletedSnaps  []string
	startedInsts  []string
	stoppedInsts  []string
	lastRunReq    *cloud.RunRequest
	runCalled     int
}

func (c *trackJOrphanCloud) DescribeAvailableEIPs(context.Context, string) ([]cloud.OrphanEIP, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]cloud.OrphanEIP(nil), c.eips...), nil
}
func (c *trackJOrphanCloud) DescribeAvailableDisks(context.Context, string) ([]cloud.OrphanDisk, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]cloud.OrphanDisk(nil), c.disks...), nil
}
func (c *trackJOrphanCloud) DescribeOrphanSnapshots(context.Context, string) ([]cloud.OrphanSnapshot, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]cloud.OrphanSnapshot(nil), c.snaps...), nil
}
func (c *trackJOrphanCloud) ReleaseEIP(_ context.Context, _, id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.releasedEIPs = append(c.releasedEIPs, id)
	return nil
}
func (c *trackJOrphanCloud) DeleteDisk(_ context.Context, _, id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.deletedDisks = append(c.deletedDisks, id)
	return nil
}
func (c *trackJOrphanCloud) DeleteSnapshot(_ context.Context, _, id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.deletedSnaps = append(c.deletedSnaps, id)
	return nil
}
func (c *trackJOrphanCloud) StartInstance(_ context.Context, _, id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.startedInsts = append(c.startedInsts, id)
	return nil
}
func (c *trackJOrphanCloud) StopInstance(_ context.Context, _, id, _ string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stoppedInsts = append(c.stoppedInsts, id)
	return nil
}
func (c *trackJOrphanCloud) RunInstances(_ context.Context, req cloud.RunRequest) (cloud.RunResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cp := req
	c.lastRunReq = &cp
	c.runCalled++
	return cloud.RunResult{InstanceID: "i-rebuilt-spot", PublicIP: "203.0.113.55"}, nil
}
func (c *trackJOrphanCloud) AllocateEIP(context.Context, string) (string, string, error) {
	return "eip-rebuilt-1", "203.0.113.55", nil
}
func (c *trackJOrphanCloud) AssociateEIP(context.Context, string, string, string) error { return nil }
func (c *trackJOrphanCloud) DescribeInstance(_ context.Context, _, id string) (*cloud.Instance, error) {
	return &cloud.Instance{ID: id, Status: "Running", PublicIP: "203.0.113.55"}, nil
}

// trackJBasicClient only satisfies cloud.Client (neither *cloud.Service nor cloud.OrphanResourceClient).
type trackJBasicClient struct {
	fakeCloud
	released []string
}

func (c *trackJBasicClient) ReleaseEIP(_ context.Context, _, id string) error {
	c.released = append(c.released, id)
	return nil
}

func TestTrackJOrphanEIPProtectionScanCleanupAndFailClosed(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if err := st.SaveGroups([]app.AccountGroup{
		{GroupKey: "g1", AccessKeyID: "ak1", AccessKeySecret: "sk1", RegionID: "cn-hongkong", SiteType: "international", MaxTraffic: 200, Remark: "香港"},
	}); err != nil {
		t.Fatal(err)
	}

	// 1) Active bound account holding eip-bound.
	if err := st.UpsertAccount(app.Account{
		AccessKeyID: "ak1", AccessKeySecret: "sk1", GroupKey: "g1", RegionID: "cn-hongkong",
		InstanceID: "i-bound", InstanceName: "bound-node", InstanceStatus: "Running",
		PublicIPMode: "eip", EIPAllocationID: "eip-bound", CloudPresence: "present",
	}); err != nil {
		t.Fatal(err)
	}
	// 2) Soft-broken account whose EIP was detached (EIPAllocationID cleared post-sync, stored in SoftBreakerMeta).
	sbMeta, _ := json.Marshal(softBreakerPayload{
		Kind:            "eip_unbound",
		EIPAllocationID: "eip-softbreaker",
		EIPAddress:      "203.0.113.20",
	})
	if err := st.UpsertAccount(app.Account{
		AccessKeyID: "ak1", AccessKeySecret: "sk1", GroupKey: "g1", RegionID: "cn-hongkong",
		InstanceID: "i-sb", InstanceName: "sb-node", InstanceStatus: "Running",
		PublicIPMode: "eip", EIPAllocationID: "", CloudPresence: "present",
	}); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(false)
	var sbAccID, boundAccID int64
	for _, a := range accs {
		if a.InstanceID == "i-sb" {
			sbAccID = a.ID
		}
		if a.InstanceID == "i-bound" {
			boundAccID = a.ID
		}
	}
	if err := st.SetSoftBreaker(sbAccID, "eip_unbound", string(sbMeta)); err != nil {
		t.Fatal(err)
	}

	// 3) Enabled Spot template referencing eip-spot-on, and disabled template referencing eip-spot-off.
	if _, err := st.SaveSpotTemplate(app.SpotTemplate{
		GroupKey: "g1", RegionID: "cn-hongkong", InstanceType: "ecs.t6-c1m1.large",
		Enabled: true, EIPAllocationID: "eip-spot-on",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveSpotTemplate(app.SpotTemplate{
		GroupKey: "g1", RegionID: "cn-hongkong", InstanceType: "ecs.t6-c1m1.large",
		Enabled: false, EIPAllocationID: "eip-spot-off",
	}); err != nil {
		t.Fatal(err)
	}

	// 4) Active/kept EIP replacement referencing eip-repl-old and eip-repl-new.
	if _, err := st.CreateEIPReplacement(app.EIPReplacement{
		AccountID:       boundAccID,
		InstanceID:      "i-bound",
		RegionID:        "cn-hongkong",
		State:           "waiting_old_action",
		KeepOld:         true,
		OldAllocationID: "eip-repl-old",
		NewAllocationID: "eip-repl-new",
	}, nil); err != nil {
		t.Fatal(err)
	}

	oc := &trackJOrphanCloud{
		eips: []cloud.OrphanEIP{
			{AllocationID: "eip-bound", IPAddress: "203.0.113.1"},
			{AllocationID: "eip-softbreaker", IPAddress: "203.0.113.2"},
			{AllocationID: "eip-spot-on", IPAddress: "203.0.113.3"},
			{AllocationID: "eip-spot-off", IPAddress: "203.0.113.4"},
			{AllocationID: "eip-repl-old", IPAddress: "203.0.113.5"},
			{AllocationID: "eip-repl-new", IPAddress: "203.0.113.6"},
			{AllocationID: "eip-free", IPAddress: "203.0.113.7"},
		},
	}

	res, err := ScanOrphanResources(context.Background(), st, oc, nil)
	if err != nil {
		t.Fatalf("ScanOrphanResources: %v", err)
	}
	byID := map[string]OrphanAuditItem{}
	for _, it := range res.Items {
		if it.Kind == "idle_eip" {
			byID[it.ResourceID] = it
		}
	}

	protected := []string{"eip-bound", "eip-softbreaker", "eip-spot-on", "eip-repl-old", "eip-repl-new"}
	for _, id := range protected {
		it, ok := byID[id]
		if !ok {
			t.Fatalf("missing scanned EIP %s", id)
		}
		if it.CanCleanup || strings.TrimSpace(it.CleanupBlockedMsg) == "" {
			t.Fatalf("expected protected EIP %s to be blocked in scan, got CanCleanup=%v msg=%q", id, it.CanCleanup, it.CleanupBlockedMsg)
		}
		if _, err := CleanupOrphanResource(context.Background(), st, oc, nil, OrphanCleanupRequest{
			Kind: "idle_eip", GroupKey: "g1", RegionID: "cn-hongkong", ResourceID: id,
		}); err == nil {
			t.Fatalf("expected CleanupOrphanResource to reject protected EIP %s", id)
		}
	}
	if len(oc.releasedEIPs) != 0 {
		t.Fatalf("protected EIPs must never be released, released=%v", oc.releasedEIPs)
	}

	// Disabled template EIP & truly idle EIP must remain cleanable.
	for _, id := range []string{"eip-spot-off", "eip-free"} {
		if !byID[id].CanCleanup {
			t.Fatalf("expected %s to be cleanable, got blocked: %q", id, byID[id].CleanupBlockedMsg)
		}
		if _, err := CleanupOrphanResource(context.Background(), st, oc, nil, OrphanCleanupRequest{
			Kind: "idle_eip", GroupKey: "g1", RegionID: "cn-hongkong", ResourceID: id,
		}); err != nil {
			t.Fatalf("expected %s cleanup to succeed, got err=%v", id, err)
		}
	}

	// Fail closed on DB error.
	_ = st.Close()
	if _, err := protectedEIPReason(st, "eip-free"); err == nil {
		t.Fatal("expected protectedEIPReason to fail closed when DB is closed")
	}
}

func TestTrackJCleanupOrphanGuardsActionMuAndFallbacks(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if err := st.SaveGroups([]app.AccountGroup{
		{GroupKey: "g1", AccessKeyID: "ak1", AccessKeySecret: "sk1", RegionID: "cn-hongkong", SiteType: "international", MaxTraffic: 200},
	}); err != nil {
		t.Fatal(err)
	}

	insertAcc := func(a app.Account) int64 {
		a.AccessKeyID = "ak1"
		a.AccessKeySecret = "sk1"
		a.GroupKey = "g1"
		a.RegionID = "cn-hongkong"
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

	prePaidID := insertAcc(app.Account{InstanceID: "i-prepaid", InstanceStatus: "Stopped", InstanceChargeType: "PrePaid", CloudPresence: "present"})
	releasingID := insertAcc(app.Account{InstanceID: "i-releasing", InstanceStatus: "Releasing", InstanceChargeType: "PostPaid", CloudPresence: "present"})
	missingID := insertAcc(app.Account{InstanceID: "i-missing", InstanceStatus: "Stopped", InstanceChargeType: "PostPaid", CloudPresence: "present"})
	if _, err := st.DB.Exec(`UPDATE accounts SET cloud_presence='missing' WHERE id=?`, missingID); err != nil {
		t.Fatal(err)
	}
	okID := insertAcc(app.Account{InstanceID: "i-ok", InstanceStatus: "Stopped", InstanceChargeType: "PostPaid", CloudPresence: "present"})

	// keep_charging_stopped guards: PrePaid, Releasing, missing, mismatched ResourceID.
	for _, tc := range []struct {
		name string
		req  OrphanCleanupRequest
	}{
		{"prepaid", OrphanCleanupRequest{Kind: "keep_charging_stopped", AccountID: prePaidID, ResourceID: "i-prepaid"}},
		{"releasing", OrphanCleanupRequest{Kind: "keep_charging_stopped", AccountID: releasingID, ResourceID: "i-releasing"}},
		{"missing", OrphanCleanupRequest{Kind: "keep_charging_stopped", AccountID: missingID, ResourceID: "i-missing"}},
		{"mismatched_id", OrphanCleanupRequest{Kind: "keep_charging_stopped", AccountID: okID, ResourceID: "i-other"}},
	} {
		if _, err := CleanupOrphanResource(context.Background(), st, nil, nil, tc.req); err == nil {
			t.Fatalf("keep_charging_stopped %s: expected rejection, got nil", tc.name)
		}
	}

	// ActionMu serialization: hold lock, mutate okID to Releasing while held, verify CleanupOrphanResource waits and rejects.
	st.ActionMu.Lock()
	errCh := make(chan error, 1)
	go func() {
		_, cErr := CleanupOrphanResource(context.Background(), st, nil, nil, OrphanCleanupRequest{
			Kind: "keep_charging_stopped", AccountID: okID, ResourceID: "i-ok",
		})
		errCh <- cErr
	}()
	select {
	case got := <-errCh:
		st.ActionMu.Unlock()
		t.Fatalf("CleanupOrphanResource did not wait for ActionMu (returned %v immediately)", got)
	case <-time.After(30 * time.Millisecond):
	}
	_ = st.SetInstanceStatus(okID, "Releasing")
	st.ActionMu.Unlock()
	if got := <-errCh; got == nil || !strings.Contains(got.Error(), "释放") {
		t.Fatalf("expected Releasing rejection after ActionMu unlock, got %v", got)
	}

	// idle_eip OrphanResourceClient fallback must reject PrePaid and BandwidthPackageID != "".
	oc := &trackJOrphanCloud{
		eips: []cloud.OrphanEIP{
			{AllocationID: "eip-prepaid", ChargeType: "PrePaid"},
			{AllocationID: "eip-cbwp", ChargeType: "PostPaid", BandwidthPackageID: "cbwp-1"},
		},
		snaps: []cloud.OrphanSnapshot{
			{SnapshotID: "s-img", Usage: "image"},
			{SnapshotID: "s-disk", Usage: "disk"},
			{SnapshotID: "s-both", Usage: "image_and_disk"},
			{SnapshotID: "s-none", Usage: "none"},
		},
	}
	for _, id := range []string{"eip-prepaid", "eip-cbwp"} {
		if _, err := CleanupOrphanResource(context.Background(), st, oc, nil, OrphanCleanupRequest{
			Kind: "idle_eip", GroupKey: "g1", RegionID: "cn-hongkong", ResourceID: id,
		}); err == nil {
			t.Fatalf("expected OrphanResourceClient fallback to reject %s", id)
		}
	}
	if len(oc.releasedEIPs) != 0 {
		t.Fatalf("expected no EIPs released, got %v", oc.releasedEIPs)
	}

	// Basic client implementing neither *cloud.Service nor OrphanResourceClient must NOT blindly call ReleaseEIP.
	basic := &trackJBasicClient{}
	if _, err := CleanupOrphanResource(context.Background(), st, basic, nil, OrphanCleanupRequest{
		Kind: "idle_eip", GroupKey: "g1", RegionID: "cn-hongkong", ResourceID: "eip-unverified",
	}); err == nil {
		t.Fatal("expected basic client without pre-delete verification to be refused")
	}
	if len(basic.released) != 0 {
		t.Fatalf("basic client must never call ReleaseEIP blindly, got %v", basic.released)
	}

	// old_snapshot must reject any Usage != "" && Usage != "none" (image, disk, image_and_disk) and allow "none".
	for _, id := range []string{"s-img", "s-disk", "s-both"} {
		if _, err := CleanupOrphanResource(context.Background(), st, oc, nil, OrphanCleanupRequest{
			Kind: "old_snapshot", GroupKey: "g1", RegionID: "cn-hongkong", ResourceID: id,
		}); err == nil {
			t.Fatalf("expected snapshot %s to be rejected", id)
		}
	}
	if _, err := CleanupOrphanResource(context.Background(), st, oc, nil, OrphanCleanupRequest{
		Kind: "old_snapshot", GroupKey: "g1", RegionID: "cn-hongkong", ResourceID: "s-none",
	}); err != nil {
		t.Fatalf("expected snapshot s-none to succeed, got %v", err)
	}
	if len(oc.deletedSnaps) != 1 || oc.deletedSnaps[0] != "s-none" {
		t.Fatalf("expected only s-none deleted, got %v", oc.deletedSnaps)
	}
}

func TestTrackJSpotStrategyCanonicalStoreAndRebuild(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if err := st.SaveGroups([]app.AccountGroup{
		{GroupKey: "g1", AccessKeyID: "ak1", AccessKeySecret: "sk1", RegionID: "cn-hongkong", SiteType: "international", MaxTraffic: 200},
	}); err != nil {
		t.Fatal(err)
	}

	// Rejected strategies and missing price limit in SaveSpotTemplate.
	for _, bad := range []app.SpotTemplate{
		{GroupKey: "g1", RegionID: "cn-hongkong", InstanceType: "ecs.t6-c1m1.large", SpotStrategy: "NoSpot"},
		{GroupKey: "g1", RegionID: "cn-hongkong", InstanceType: "ecs.t6-c1m1.large", SpotStrategy: "nospot"},
		{GroupKey: "g1", RegionID: "cn-hongkong", InstanceType: "ecs.t6-c1m1.large", SpotStrategy: "SpotAuto"},
		{GroupKey: "g1", RegionID: "cn-hongkong", InstanceType: "ecs.t6-c1m1.large", SpotStrategy: "spotwithpricelimit", SpotPriceLimit: 0},
		{GroupKey: "g1", RegionID: "cn-hongkong", InstanceType: "ecs.t6-c1m1.large", SpotStrategy: "SpotWithPriceLimit", SpotPriceLimit: -0.1},
	} {
		if _, err := st.SaveSpotTemplate(bad); err == nil {
			t.Fatalf("SaveSpotTemplate(%+v): expected error, got nil", bad)
		}
	}

	// Case-insensitive canonicalization in SaveSpotTemplate.
	tpl1, err := st.SaveSpotTemplate(app.SpotTemplate{
		GroupKey: "g1", RegionID: "cn-hongkong", ZoneID: "cn-hongkong-b",
		InstanceType: "ecs.t6-c1m1.large", ImageID: "img-1",
		VPCID: "vpc-1", VSwitchID: "vsw-1", SecurityGroupID: "sg-1",
		PublicIPMode: "ecs_public_ip", Enabled: true,
		SpotStrategy: "  spotaspricego ",
	})
	if err != nil || tpl1.SpotStrategy != "SpotAsPriceGo" {
		t.Fatalf("expected canonical SpotAsPriceGo, got %+v err=%v", tpl1, err)
	}
	tpl2, err := st.SaveSpotTemplate(app.SpotTemplate{
		GroupKey: "g1", RegionID: "cn-hongkong", ZoneID: "cn-hongkong-b",
		InstanceType: "ecs.t6-c1m1.large", ImageID: "img-1",
		VPCID: "vpc-1", VSwitchID: "vsw-1", SecurityGroupID: "sg-1",
		PublicIPMode: "ecs_public_ip", Enabled: true,
		SpotStrategy: "spotwithpricelimit", SpotPriceLimit: 0.25,
	})
	if err != nil || tpl2.SpotStrategy != "SpotWithPriceLimit" {
		t.Fatalf("expected canonical SpotWithPriceLimit, got %+v err=%v", tpl2, err)
	}

	// Tamper DB directly to test rebuildSpot defense-in-depth.
	oc := &trackJOrphanCloud{}
	w := &Worker{Store: st, Cloud: oc}
	runRebuild := func(id int64) error {
		payload, _ := json.Marshal(map[string]any{"templateId": id, "manual": true})
		return w.rebuildSpot(context.Background(), &store.Job{JobID: "j-spot", Payload: string(payload)})
	}

	for _, tc := range []struct {
		name  string
		strat string
		price float64
	}{
		{"db_nospot", "NoSpot", 0},
		{"db_unknown", "RandomStrategy", 0},
		{"db_limit_zero_price", "spotwithpricelimit", 0},
	} {
		if _, err := st.DB.Exec(`UPDATE spot_templates SET spot_strategy=?, spot_price_limit=? WHERE id=?`, tc.strat, tc.price, tpl1.ID); err != nil {
			t.Fatal(err)
		}
		if err := runRebuild(tpl1.ID); err == nil {
			t.Fatalf("rebuildSpot %s: expected error, got nil", tc.name)
		}
		if oc.runCalled != 0 {
			t.Fatalf("rebuildSpot %s must never call RunInstances", tc.name)
		}
	}

	// Tamper DB to lowercase "spotaspricego" -> rebuildSpot canonicalizes to exact "SpotAsPriceGo".
	if _, err := st.DB.Exec(`UPDATE spot_templates SET spot_strategy='spotaspricego', spot_price_limit=0 WHERE id=?`, tpl1.ID); err != nil {
		t.Fatal(err)
	}
	if err := runRebuild(tpl1.ID); err != nil {
		t.Fatalf("expected canonicalized rebuildSpot to succeed, got %v", err)
	}
	if oc.lastRunReq == nil || oc.lastRunReq.SpotStrategy != "SpotAsPriceGo" {
		t.Fatalf("expected canonical RunRequest.SpotStrategy=SpotAsPriceGo, got %+v", oc.lastRunReq)
	}
}

func TestTrackJKeepaliveTrafficBlockOrderActionMuAndQuietKey(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if err := st.SaveGroups([]app.AccountGroup{
		{GroupKey: "g1", AccessKeyID: "ak1", AccessKeySecret: "sk1", RegionID: "cn-hongkong", SiteType: "international", MaxTraffic: 100},
	}); err != nil {
		t.Fatal(err)
	}

	// Account 1: has explicit KeepaliveRule (08:00-20:00) AND is traffic-blocked (ScheduleBlockedByTraffic=true).
	if err := st.UpsertAccount(app.Account{
		AccessKeyID: "ak1", AccessKeySecret: "sk1", GroupKey: "g1", RegionID: "cn-hongkong",
		InstanceID: "i-ka-blocked", InstanceStatus: "Running", MaxTraffic: 100,
		ScheduleBlockedByTraffic: true, CloudPresence: "present",
	}); err != nil {
		t.Fatal(err)
	}
	// Account 2: NO KeepaliveRule, only legacy global keepAlive=true, also traffic-blocked & Stopped.
	if err := st.UpsertAccount(app.Account{
		AccessKeyID: "ak1", AccessKeySecret: "sk1", GroupKey: "g1", RegionID: "cn-hongkong",
		InstanceID: "i-legacy-blocked", InstanceStatus: "Stopped", MaxTraffic: 100,
		ScheduleBlockedByTraffic: true, CloudPresence: "present",
	}); err != nil {
		t.Fatal(err)
	}

	accs, _ := st.LoadAccounts(false)
	var kaAcc, legacyAcc app.Account
	for _, a := range accs {
		if a.InstanceID == "i-ka-blocked" {
			kaAcc = a
		}
		if a.InstanceID == "i-legacy-blocked" {
			legacyAcc = a
		}
	}
	if _, err := st.SaveKeepalive(app.KeepaliveRule{
		AccountID: kaAcc.ID, Enabled: true, StartTime: "08:00", EndTime: "20:00",
	}); err != nil {
		t.Fatal(err)
	}

	oc := &trackJOrphanCloud{}
	w := &Worker{Store: st, Cloud: oc}

	// Outside keepalive window (22:00 BJ), traffic is over threshold with notify_only so instance remains Running.
	// runInstanceKeepalive MUST run before !requiresProtection && !ScheduleBlockedByTraffic and stop it!
	outside := time.Date(2026, 6, 10, 22, 0, 0, 0, app.BeijingLocation)
	kaAccCopy := kaAcc
	w.applyTrafficProtection(context.Background(), oc, &kaAccCopy, outside, 95, "notify_only", "KeepCharging", 98, true, true, false)
	if len(oc.stoppedInsts) != 1 || oc.stoppedInsts[0] != "i-ka-blocked" {
		t.Fatalf("expected traffic-blocked keepalive instance to stop out-of-window, stopped=%v", oc.stoppedInsts)
	}

	// Legacy global keepAlive (no explicit KeepaliveRule) MUST stay behind !requiresProtection && !ScheduleBlockedByTraffic!
	legacyCopy := legacyAcc
	w.applyTrafficProtection(context.Background(), oc, &legacyCopy, outside, 95, "notify_only", "KeepCharging", 10, true, true, false)
	if len(oc.startedInsts) != 0 {
		t.Fatalf("expected legacy global keepAlive to remain blocked when ScheduleBlockedByTraffic=true, started=%v", oc.startedInsts)
	}

	// Out-of-window stop MUST serialize under ActionMu and re-check fresh DB state (Releasing / missing / Paused / EIP switch / Stopped).
	_ = st.SetInstanceStatus(kaAcc.ID, "Running")
	kaAccFresh, _ := st.Account(kaAcc.ID, false)
	st.ActionMu.Lock()
	done := make(chan bool, 1)
	go func() {
		a := *kaAccFresh
		done <- w.runInstanceKeepalive(context.Background(), oc, &a, outside, false, "KeepCharging")
	}()
	select {
	case <-done:
		st.ActionMu.Unlock()
		t.Fatal("runInstanceKeepalive out-of-window stop did not wait for ActionMu")
	case <-time.After(30 * time.Millisecond):
	}
	// Mutate DB status to Releasing while lock is held.
	_ = st.SetInstanceStatus(kaAcc.ID, "Releasing")
	st.ActionMu.Unlock()
	<-done
	if len(oc.stoppedInsts) != 1 {
		t.Fatalf("expected Releasing re-check under ActionMu to skip cloud stop, stopped=%v", oc.stoppedInsts)
	}

	// Also verify Paused re-check under ActionMu skips stop.
	_ = st.SetInstanceStatus(kaAcc.ID, "Running")
	_ = st.SetSetting("paused_"+strings.TrimSpace(jsonInt(kaAcc.ID)), jsonInt(outside.Unix()+3600))
	aPaused, _ := st.Account(kaAcc.ID, false)
	w.runInstanceKeepalive(context.Background(), oc, aPaused, outside, false, "KeepCharging")
	if len(oc.stoppedInsts) != 1 {
		t.Fatalf("expected Paused instance to skip stop, stopped=%v", oc.stoppedInsts)
	}
	_ = st.SetSetting("paused_"+jsonInt(kaAcc.ID), "0")

	// quietWindowKey == "start" must NOT suppress unexpected-shutdown alert notification; only "stop" suppresses it.
	var webhookMu sync.Mutex
	var alerts []string
	whSrv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		webhookMu.Lock()
		alerts = append(alerts, stringValue(body["title"]))
		webhookMu.Unlock()
		rw.WriteHeader(http.StatusOK)
	}))
	defer whSrv.Close()
	prevLoopback := app.IsAllowedOutboundAddr(netip.MustParseAddr("127.0.0.1"))
	app.SetAllowLoopbackForTest(true)
	t.Cleanup(func() { app.SetAllowLoopbackForTest(prevLoopback) })
	_ = st.SetSettings(map[string]string{
		"notify_wh_enabled": "1",
		"notify_wh_url":     whSrv.URL,
	})

	_ = st.SetInstanceStatus(kaAcc.ID, "Stopped")
	_, _ = st.DB.Exec(`UPDATE accounts SET schedule_blocked_by_traffic=0 WHERE id=?`, kaAcc.ID)
	inside := time.Date(2026, 6, 10, 12, 0, 0, 0, app.BeijingLocation)

	// Case A: quietWindowKey == "stop" -> quiet start, NO alert dispatched!
	_ = st.SetSetting(quietWindowKey(kaAcc.ID), "stop")
	aInside, _ := st.Account(kaAcc.ID, false)
	w.runInstanceKeepalive(context.Background(), oc, aInside, inside, false, "KeepCharging")
	webhookMu.Lock()
	if len(alerts) != 0 {
		webhookMu.Unlock()
		t.Fatalf("expected no alert when quietWindowKey=='stop', got %v", alerts)
	}
	webhookMu.Unlock()
	if got := st.GetSetting(quietWindowKey(kaAcc.ID), ""); got != "start" {
		t.Fatalf("expected quietWindowKey transitioned to 'start', got %q", got)
	}

	// Case B: instance crashes while quietWindowKey is still "start" -> alert MUST be dispatched!
	aCrash, _ := st.Account(kaAcc.ID, false)
	aCrash.InstanceStatus = "Stopped"
	w.runInstanceKeepalive(context.Background(), oc, aCrash, inside, false, "KeepCharging")
	webhookMu.Lock()
	if len(alerts) != 1 {
		webhookMu.Unlock()
		t.Fatalf("expected unexpected-shutdown alert when quietWindowKey=='start', got alerts=%v", alerts)
	}
	webhookMu.Unlock()
}

func TestTrackJSaveKeepaliveSerializesUnderRotationMu(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if err := st.UpsertAccount(app.Account{
		AccessKeyID: "ak1", AccessKeySecret: "sk1", GroupKey: "g1", RegionID: "cn-hongkong",
		InstanceID: "i-rot-ka", InstanceStatus: "Running", CloudPresence: "present",
	}); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(false)
	accID := accs[0].ID

	st.RotationMu.Lock()
	errCh := make(chan error, 1)
	go func() {
		_, kErr := st.SaveKeepalive(app.KeepaliveRule{AccountID: accID, Enabled: true, StartTime: "08:00", EndTime: "20:00"})
		errCh <- kErr
	}()
	select {
	case got := <-errCh:
		st.RotationMu.Unlock()
		t.Fatalf("SaveKeepalive did not wait for RotationMu (returned %v immediately)", got)
	case <-time.After(30 * time.Millisecond):
	}
	// Insert enabled rotation group directly while holding RotationMu, then unlock.
	res, err := st.DB.Exec(`INSERT INTO rotation_groups(name,mode,enabled,created_at,updated_at) VALUES('G1','shift',1,1,1)`)
	if err != nil {
		st.RotationMu.Unlock()
		t.Fatal(err)
	}
	rgID, _ := res.LastInsertId()
	if _, err := st.DB.Exec(`INSERT INTO rotation_members(rotation_id,account_id,priority,member_enabled) VALUES(?,?,1,1)`, rgID, accID); err != nil {
		st.RotationMu.Unlock()
		t.Fatal(err)
	}
	st.RotationMu.Unlock()

	if got := <-errCh; got == nil || !strings.Contains(got.Error(), "编排组") {
		t.Fatalf("expected mutual-exclusion error after RotationMu release, got %v", got)
	}
}

func jsonInt(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}
