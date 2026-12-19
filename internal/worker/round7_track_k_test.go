package worker

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/store"
)

func TestRound7DDNSRoundRobinHealthFilterDedupAndSkipRedundantDomainSync(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	setupTestDDNS(t, st)

	seedAccounts := []app.Account{
		{ // 0: healthy active
			AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong",
			InstanceID: "i-rr-active", GroupKey: "g1", MaxTraffic: 200,
			InstanceStatus: "Running", PublicIP: "198.51.100.1", CloudPresence: "present",
		},
		{ // 1: healthy peer
			AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong",
			InstanceID: "i-rr-ok", GroupKey: "g1", MaxTraffic: 200,
			InstanceStatus: "Running", PublicIP: "198.51.100.2", CloudPresence: "present",
		},
		{ // 2: duplicate IP of healthy peer (must deduplicate)
			AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong",
			InstanceID: "i-rr-dup", GroupKey: "g1", MaxTraffic: 200,
			InstanceStatus: "Running", PublicIP: "198.51.100.2", CloudPresence: "present",
		},
		{ // 3: soft-breaker eip_unbound
			AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong",
			InstanceID: "i-rr-eip-unbound", GroupKey: "g1", MaxTraffic: 200,
			InstanceStatus: "Running", PublicIP: "198.51.100.3", CloudPresence: "present",
			SoftBreakerState: "eip_unbound",
		},
		{ // 4: soft-breaker sg_blocked
			AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong",
			InstanceID: "i-rr-sg-blocked", GroupKey: "g1", MaxTraffic: 200,
			InstanceStatus: "Running", PublicIP: "198.51.100.4", CloudPresence: "present",
			SoftBreakerState: "sg_blocked",
		},
		{ // 5: schedule blocked by traffic
			AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong",
			InstanceID: "i-rr-traffic-blocked", GroupKey: "g1", MaxTraffic: 200,
			InstanceStatus: "Running", PublicIP: "198.51.100.5", CloudPresence: "present",
			ScheduleBlockedByTraffic: true,
		},
		{ // 6: health error
			AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong",
			InstanceID: "i-rr-health-err", GroupKey: "g1", MaxTraffic: 200,
			InstanceStatus: "Running", PublicIP: "198.51.100.6", CloudPresence: "present",
			HealthStatus: "error",
		},
		{ // 7: critical EIP switch in progress
			AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong",
			InstanceID: "i-rr-eip-switch", GroupKey: "g1", MaxTraffic: 200,
			InstanceStatus: "Running", PublicIPMode: "eip", EIPAllocationID: "eip-peer-7",
			EIPAddress: "198.51.100.7", PublicIP: "198.51.100.7", CloudPresence: "present",
		},
		{ // 8: paused / protection suspended / auto-start blocked
			AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong",
			InstanceID: "i-rr-paused", GroupKey: "g1", MaxTraffic: 200,
			InstanceStatus: "Running", PublicIP: "198.51.100.8", CloudPresence: "present",
		},
		{ // 9: protection suspended
			AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong",
			InstanceID: "i-rr-prot-susp", GroupKey: "g1", MaxTraffic: 200,
			InstanceStatus: "Running", PublicIP: "198.51.100.9", CloudPresence: "present",
			ProtectionSuspended: true,
		},
		{ // 10: auto-start blocked
			AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong",
			InstanceID: "i-rr-autostart-blk", GroupKey: "g1", MaxTraffic: 200,
			InstanceStatus: "Running", PublicIP: "198.51.100.10", CloudPresence: "present",
			AutoStartBlocked: true,
		},
	}
	for _, a := range seedAccounts {
		if err := st.UpsertAccount(a); err != nil {
			t.Fatalf("UpsertAccount(%s): %v", a.InstanceID, err)
		}
	}
	accs, err := st.LoadAccounts(false)
	if err != nil {
		t.Fatal(err)
	}
	byIID := map[string]app.Account{}
	for _, a := range accs {
		byIID[a.InstanceID] = a
	}

	// Mark i-rr-eip-switch with an active critical EIP replacement.
	if _, err := st.CreateEIPReplacement(app.EIPReplacement{
		AccountID:       byIID["i-rr-eip-switch"].ID,
		InstanceID:      "i-rr-eip-switch",
		RegionID:        "cn-hongkong",
		State:           "switching",
		OldAllocationID: "eip-peer-7",
		OldIP:           "198.51.100.7",
	}, nil); err != nil {
		t.Fatalf("CreateEIPReplacement: %v", err)
	}
	// Mark i-rr-paused as paused for 1 hour.
	_ = st.SetSetting(fmt.Sprint("paused_", byIID["i-rr-paused"].ID), fmt.Sprint(time.Now().Add(time.Hour).Unix()))

	members := make([]app.RotationMember, 0, len(seedAccounts))
	for idx, sa := range seedAccounts {
		members = append(members, app.RotationMember{AccountID: byIID[sa.InstanceID].ID, Priority: idx + 1})
	}
	rg, err := st.SaveRotationGroup(app.RotationGroup{
		Name: "rr-health", Enabled: true, Mode: "balance",
		DomainRecord: "rr.example.com", DNSMode: "round_robin",
		Members: members,
	})
	if err != nil {
		t.Fatalf("SaveRotationGroup: %v", err)
	}
	if err := st.UpdateRotationActive(rg.ID, byIID["i-rr-active"].ID, "init", time.Now()); err != nil {
		t.Fatal(err)
	}
	rec, err := st.SaveDNSRecord(app.DNSRecord{
		Record:     "rr.example.com",
		TargetKind: "group",
		TargetID:   rg.ID,
		TTL:        300,
	})
	if err != nil {
		t.Fatalf("SaveDNSRecord: %v", err)
	}

	type dnsCall struct {
		name string
		ips  []string
	}
	var calls []dnsCall
	w := &Worker{
		Store: st,
		SyncDNSFunc: func(_ context.Context, name string, ips []string, _ bool) error {
			calls = append(calls, dnsCall{name: name, ips: append([]string(nil), ips...)})
			return nil
		},
	}

	// 1. SyncDNSRecordByID must include ONLY healthy, deduplicated IPs: [198.51.100.1, 198.51.100.2].
	updatedRec, err := w.SyncDNSRecordByID(context.Background(), rec.ID, true)
	if err != nil {
		t.Fatalf("SyncDNSRecordByID: %v", err)
	}
	want := []string{"198.51.100.1", "198.51.100.2"}
	if len(calls) != 1 || !reflect.DeepEqual(calls[0].ips, want) {
		t.Fatalf("expected 1 DNS call with %v, got %+v", want, calls)
	}
	if updatedRec.LastStatus != "ok" || updatedRec.LastIP != "198.51.100.1,198.51.100.2" {
		t.Fatalf("unexpected DNS record state: %+v", updatedRec)
	}

	// 2. SyncBoundDNSForAccount must skip redundant g.DomainRecord sync (only 1 call via explicit dns_records row, not 2!).
	calls = nil
	if err := w.SyncBoundDNSForAccount(context.Background(), byIID["i-rr-ok"], true, false); err != nil {
		t.Fatalf("SyncBoundDNSForAccount: %v", err)
	}
	if len(calls) != 1 || !reflect.DeepEqual(calls[0].ips, want) {
		t.Fatalf("expected exactly 1 DNS call (skipping redundant DomainRecord sync) with %v, got %+v", want, calls)
	}

	// 3. During switching account's own sync_dns step (allowDuringEIPSwitch=true), the switching account itself is included while unhealthy peers stay excluded!
	calls = nil
	switchingAcc := byIID["i-rr-eip-switch"]
	switchingAcc.EIPAddress = "198.51.100.77"
	switchingAcc.PublicIP = "198.51.100.77"
	if err := w.SyncBoundDNSForAccount(context.Background(), switchingAcc, true, true); err != nil {
		t.Fatalf("SyncBoundDNSForAccount(allowDuringEIPSwitch=true): %v", err)
	}
	wantDuringSwitch := []string{"198.51.100.1", "198.51.100.2", "198.51.100.77"}
	if len(calls) != 1 || !reflect.DeepEqual(calls[0].ips, wantDuringSwitch) {
		t.Fatalf("expected switching peer included during its own sync_dns step: want=%v got=%+v", wantDuringSwitch, calls)
	}

	// 4. When active account itself is mid-EIP-switch and peer triggers SyncBoundDNSForAccount, group sync must be held (no overwrite).
	if _, err := st.CreateEIPReplacement(app.EIPReplacement{
		AccountID:       byIID["i-rr-active"].ID,
		InstanceID:      "i-rr-active",
		RegionID:        "cn-hongkong",
		State:           "switching",
		OldAllocationID: "eip-active",
		OldIP:           "198.51.100.1",
	}, nil); err != nil {
		t.Fatalf("CreateEIPReplacement active: %v", err)
	}
	calls = nil
	if err := w.SyncBoundDNSForAccount(context.Background(), byIID["i-rr-ok"], true, false); err != nil {
		t.Fatalf("SyncBoundDNSForAccount while active switching: %v", err)
	}
	if len(calls) != 0 {
		t.Fatalf("expected no DNS overwrite while active account has critical EIP switch, got %+v", calls)
	}
	heldRec, _ := st.GetDNSRecord(rec.ID)
	if heldRec.LastStatus != "held" {
		t.Fatalf("expected DNS record status=held while active switching, got %+v", heldRec)
	}
}

func TestRound7SyncSingleDNSRecordUsesFallbackIPWhenExhausted(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	setupTestDDNS(t, st)

	if err := st.UpsertAccount(app.Account{
		AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong",
		InstanceID: "i-fb-1", GroupKey: "g1", MaxTraffic: 200,
		InstanceStatus: "Stopped", PublicIP: "198.51.100.11", CloudPresence: "present",
	}); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(false)

	rg, err := st.SaveRotationGroup(app.RotationGroup{
		Name: "fb-grp", Enabled: true, Mode: "balance",
		DomainRecord: "fb.example.com", FallbackIP: "203.0.113.250",
		Members: []app.RotationMember{{AccountID: accs[0].ID, Priority: 1}},
	})
	if err != nil {
		t.Fatalf("SaveRotationGroup: %v", err)
	}
	rec, err := st.SaveDNSRecord(app.DNSRecord{
		Record:     "fb.example.com",
		TargetKind: "group",
		TargetID:   rg.ID,
		TTL:        120,
	})
	if err != nil {
		t.Fatalf("SaveDNSRecord: %v", err)
	}

	var calls [][]string
	w := &Worker{
		Store: st,
		SyncDNSFunc: func(_ context.Context, _ string, ips []string, _ bool) error {
			calls = append(calls, append([]string(nil), ips...))
			return nil
		},
	}

	// 1. Phase="all_exhausted" with ActiveAccountID=0 -> must sync FallbackIP!
	_ = st.UpdateRotationActive(rg.ID, 0, "all exhausted", time.Now())
	_ = st.UpdateRotationRuntimeMeta(rg.ID, 0, 0, "all_exhausted")
	gotRec, err := w.SyncDNSRecordByID(context.Background(), rec.ID, true)
	if err != nil {
		t.Fatalf("SyncDNSRecordByID(all_exhausted): %v", err)
	}
	if len(calls) != 1 || !reflect.DeepEqual(calls[0], []string{"203.0.113.250"}) {
		t.Fatalf("expected FallbackIP synced during all_exhausted, got calls=%+v", calls)
	}
	if gotRec.LastStatus != "ok" || gotRec.LastIP != "203.0.113.250" {
		t.Fatalf("expected LastIP=203.0.113.250 status=ok, got %+v", gotRec)
	}

	// 2. Phase="budget_exhausted" with ActiveAccountID=0 -> must sync FallbackIP!
	calls = nil
	_ = st.UpdateRotationRuntimeMeta(rg.ID, 0, 0, "budget_exhausted")
	gotRec, err = w.SyncDNSRecordByID(context.Background(), rec.ID, true)
	if err != nil {
		t.Fatalf("SyncDNSRecordByID(budget_exhausted): %v", err)
	}
	if len(calls) != 1 || !reflect.DeepEqual(calls[0], []string{"203.0.113.250"}) {
		t.Fatalf("expected FallbackIP synced during budget_exhausted, got calls=%+v", calls)
	}
	if gotRec.LastStatus != "ok" || gotRec.LastIP != "203.0.113.250" {
		t.Fatalf("expected LastIP=203.0.113.250 status=ok, got %+v", gotRec)
	}

	// 3. Phase="gap" with ActiveAccountID=0 -> must still mark held and NOT sync FallbackIP!
	calls = nil
	_ = st.UpdateRotationRuntimeMeta(rg.ID, 0, 0, "gap")
	gotRec, err = w.SyncDNSRecordByID(context.Background(), rec.ID, true)
	if err != nil {
		t.Fatalf("SyncDNSRecordByID(gap): %v", err)
	}
	if len(calls) != 0 || gotRec.LastStatus != "held" {
		t.Fatalf("expected gap phase to hold DNS without syncing FallbackIP, calls=%+v rec=%+v", calls, gotRec)
	}
}

func TestRound7EIPReplacementRejectsReleasingAndSoftBreakerUnderActionMu(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if err := st.UpsertAccount(app.Account{
		AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong",
		InstanceID: "i-eip-guard", GroupKey: "g1", MaxTraffic: 200,
		PublicIPMode: "eip", EIPAllocationID: "eip-old-1", EIPAddress: "198.51.100.10",
		InstanceStatus: "Running", CloudPresence: "present",
	}); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(false)
	accID := accs[0].ID

	// 1. CreateEIPReplacement rejects Releasing.
	_ = st.SetInstanceStatus(accID, "Releasing")
	if _, err := st.CreateEIPReplacement(app.EIPReplacement{
		AccountID: accID, InstanceID: "i-eip-guard", RegionID: "cn-hongkong", State: "preparing",
		OldAllocationID: "eip-old-1", OldIP: "198.51.100.10",
	}, nil); err == nil {
		t.Fatal("expected CreateEIPReplacement to reject Releasing account")
	}

	// 2. CreateEIPReplacement rejects SoftBreakerState != "".
	_ = st.SetInstanceStatus(accID, "Running")
	_ = st.SetSoftBreaker(accID, "eip_unbound", `{}`)
	if _, err := st.CreateEIPReplacement(app.EIPReplacement{
		AccountID: accID, InstanceID: "i-eip-guard", RegionID: "cn-hongkong", State: "preparing",
		OldAllocationID: "eip-old-1", OldIP: "198.51.100.10",
	}, nil); err == nil {
		t.Fatal("expected CreateEIPReplacement to reject soft-broken account")
	}

	// 3. CreateEIPReplacement rejects missing cloud_presence.
	_ = st.SetSoftBreaker(accID, "", "")
	_, _ = st.DB.Exec(`UPDATE accounts SET cloud_presence='missing' WHERE id=?`, accID)
	if _, err := st.CreateEIPReplacement(app.EIPReplacement{
		AccountID: accID, InstanceID: "i-eip-guard", RegionID: "cn-hongkong", State: "preparing",
		OldAllocationID: "eip-old-1", OldIP: "198.51.100.10",
	}, nil); err == nil {
		t.Fatal("expected CreateEIPReplacement to reject missing account")
	}
	_, _ = st.DB.Exec(`UPDATE accounts SET cloud_presence='present' WHERE id=?`, accID)

	// Create a valid old_kept task while account is healthy.
	if _, err := st.CreateEIPReplacement(app.EIPReplacement{
		AccountID: accID, InstanceID: "i-eip-guard", RegionID: "cn-hongkong", State: "old_kept",
		KeepOld: true, OldAllocationID: "eip-old-1", OldIP: "198.51.100.10",
		NewAllocationID: "eip-new-1", NewIP: "198.51.100.88",
	}, nil); err != nil {
		t.Fatalf("CreateEIPReplacement(healthy): %v", err)
	}

	w := &Worker{Store: st, Cloud: newCDTMockCloud()}

	// 4. RollbackEIPReplacement serializes behind ActionMu and observes Releasing once ActionMu unlocks!
	st.ActionMu.Lock()
	done := make(chan error, 1)
	go func() {
		_, rErr := w.RollbackEIPReplacement(context.Background(), accID, false)
		done <- rErr
	}()
	select {
	case err := <-done:
		st.ActionMu.Unlock()
		t.Fatalf("RollbackEIPReplacement did not wait for ActionMu (returned early: %v)", err)
	case <-time.After(40 * time.Millisecond):
	}
	_ = st.SetInstanceStatus(accID, "Releasing")
	st.ActionMu.Unlock()
	if rErr := <-done; rErr == nil {
		t.Fatal("expected RollbackEIPReplacement to reject Releasing after ActionMu unlock")
	}

	// 5. RollbackEIPReplacement and ReleaseRetainedOldEIP reject SoftBreakerState != "".
	_ = st.SetInstanceStatus(accID, "Running")
	_ = st.SetSoftBreaker(accID, "sg_blocked", `{}`)
	if _, err := w.RollbackEIPReplacement(context.Background(), accID, false); err == nil {
		t.Fatal("expected RollbackEIPReplacement to reject soft-broken account")
	}
	if _, err := w.ReleaseRetainedOldEIP(context.Background(), accID, false); err == nil {
		t.Fatal("expected ReleaseRetainedOldEIP to reject soft-broken account")
	}
	// Task state must remain untouched ("old_kept").
	latest, _, _ := st.GetLatestEIPReplacement(accID)
	if latest == nil || latest.State != "old_kept" {
		t.Fatalf("expected task state preserved as old_kept, got %+v", latest)
	}
}

type eipOwnershipMismatchCloud struct {
	fakeCloud
	mu            sync.Mutex
	profilesByID  map[string]app.EIPProfile
	released      []string
	cbwpRemoved   []string
	associatedErr map[string]error
}

func (c *eipOwnershipMismatchCloud) WaitEIPStatus(context.Context, string, string, string, time.Duration) error {
	return nil
}
func (c *eipOwnershipMismatchCloud) WaitInstanceReady(context.Context, string, string, time.Duration) error {
	return nil
}
func (c *eipOwnershipMismatchCloud) StopInstanceWithOptions(context.Context, string, string, string, bool) error {
	return nil
}
func (c *eipOwnershipMismatchCloud) RebootInstance(context.Context, string, string, bool) error {
	return nil
}
func (c *eipOwnershipMismatchCloud) ModifyBandwidth(context.Context, string, string, string, string, int) error {
	return nil
}
func (c *eipOwnershipMismatchCloud) DescribeInstanceVncURL(context.Context, string, string) (string, error) {
	return "", nil
}
func (c *eipOwnershipMismatchCloud) BlockSecurityGroupEgress(context.Context, string, string) error {
	return nil
}
func (c *eipOwnershipMismatchCloud) UnblockSecurityGroupEgress(context.Context, string, string) error {
	return nil
}
func (c *eipOwnershipMismatchCloud) InspectEIPProfile(_ context.Context, region, allocationID string) (*app.EIPProfile, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if p, ok := c.profilesByID[allocationID]; ok {
		cp := p
		if cp.AllocationID == "" {
			cp.AllocationID = allocationID
		}
		if cp.RegionID == "" {
			cp.RegionID = region
		}
		return &cp, nil
	}
	return &app.EIPProfile{AllocationID: allocationID, RegionID: region, Status: "Available"}, nil
}
func (c *eipOwnershipMismatchCloud) AllocateEIPWithProfile(context.Context, cloud.EIPAllocateOptions) (string, string, error) {
	return "eip-new-1", "203.0.113.88", nil
}
func (c *eipOwnershipMismatchCloud) AddCommonBandwidthPackageIP(context.Context, string, string, string) error {
	return nil
}
func (c *eipOwnershipMismatchCloud) RemoveCommonBandwidthPackageIP(_ context.Context, _, pkgID, allocID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cbwpRemoved = append(c.cbwpRemoved, pkgID+":"+allocID)
	return nil
}
func (c *eipOwnershipMismatchCloud) AssociateEIP(_ context.Context, _, allocID, _ string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err, ok := c.associatedErr[allocID]; ok {
		return err
	}
	return nil
}
func (c *eipOwnershipMismatchCloud) ReleaseEIP(_ context.Context, _, allocID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.released = append(c.released, allocID)
	return nil
}

func TestRound7EIPRollbackAndSwitchVerifyCloudInstanceIDOwnership(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	setupTestDDNS(t, st)

	if err := st.UpsertAccount(app.Account{
		AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong",
		InstanceID: "i-target", GroupKey: "g1", MaxTraffic: 200,
		PublicIPMode: "eip", PublicIP: "203.0.113.88", EIPAllocationID: "eip-new-1", EIPAddress: "203.0.113.88",
		EIPManaged: true, InstanceStatus: "Running", CloudPresence: "present",
	}); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(false)
	accID := accs[0].ID

	dnsSynced := 0
	cli := &eipOwnershipMismatchCloud{
		profilesByID: map[string]app.EIPProfile{
			// OldAllocationID was externally attached to a DIFFERENT instance (i-other)!
			"eip-old-1": {
				AllocationID: "eip-old-1",
				IPAddress:    "203.0.113.10",
				RegionID:     "cn-hongkong",
				Status:       "InUse",
				InstanceID:   "i-other",
			},
			// NewAllocationID also returns wrong InstanceID for the switching sub-test.
			"eip-new-hijacked": {
				AllocationID: "eip-new-hijacked",
				IPAddress:    "203.0.113.99",
				RegionID:     "cn-hongkong",
				Status:       "InUse",
				InstanceID:   "i-other",
			},
		},
		associatedErr: map[string]error{
			// Simulate Aliyun returning IncorrectEipStatus because the EIP is InUse (on i-other!).
			"eip-old-1":        &cloud.APIError{Code: "IncorrectEipStatus", Message: "Current status of EIP is InUse"},
			"eip-new-hijacked": &cloud.APIError{Code: "IncorrectEipStatus", Message: "Current status of EIP is InUse"},
		},
	}
	w := &Worker{
		Store: st,
		Cloud: cli,
		SyncDNSFunc: func(context.Context, string, []string, bool) error {
			dnsSynced++
			return nil
		},
	}

	// 1. rolling_back: OldAllocationID is InUse on i-other -> MUST error and MUST NOT release NewAllocationID, overwrite DB, or sync DNS!
	rbTask, err := st.CreateEIPReplacement(app.EIPReplacement{
		AccountID:          accID,
		InstanceID:         "i-target",
		RegionID:           "cn-hongkong",
		State:              "old_kept",
		KeepOld:            true,
		OldAllocationID:    "eip-old-1",
		OldIP:              "203.0.113.10",
		NewAllocationID:    "eip-new-1",
		NewIP:              "203.0.113.88",
		BandwidthPackageID: "cbwp-1",
		NewJoinedPackage:   true,
	}, nil)
	if err != nil {
		t.Fatalf("CreateEIPReplacement: %v", err)
	}
	updated, err := w.RollbackEIPReplacement(context.Background(), accID, true)
	if err != nil {
		t.Fatalf("RollbackEIPReplacement setup failed: %v", err)
	}
	if updated.State == "rolled_back" || updated.LastError == "" || !strings.Contains(updated.LastError, "i-other") {
		t.Fatalf("expected rolling_back to reject mismatched InstanceID i-other, got state=%s err=%q", updated.State, updated.LastError)
	}
	if len(cli.released) != 0 {
		t.Fatalf("rolling_back must NOT release NewAllocationID when OldAllocationID belongs to another instance; released=%v", cli.released)
	}
	if len(cli.cbwpRemoved) != 0 {
		t.Fatalf("rolling_back must NOT remove NewAllocationID from CBWP on ownership mismatch; cbwpRemoved=%v", cli.cbwpRemoved)
	}
	if dnsSynced != 0 {
		t.Fatalf("rolling_back must NOT sync DNS on ownership mismatch; dnsSynced=%d", dnsSynced)
	}
	accAfterRB, _ := st.Account(accID, false)
	if accAfterRB.EIPAllocationID != "eip-new-1" || accAfterRB.PublicIP != "203.0.113.88" {
		t.Fatalf("rolling_back must NOT overwrite local DB on ownership mismatch; got %+v", accAfterRB)
	}

	// Mark the rollback task failed so we can test switching ownership verification cleanly.
	rbTask.State = "failed"
	_ = st.SaveEIPReplacement(*rbTask, nil)

	// 2. switching: NewAllocationID is InUse on i-other -> MUST error before mutating local DB!
	swTask, err := st.CreateEIPReplacement(app.EIPReplacement{
		AccountID:       accID,
		InstanceID:      "i-target",
		RegionID:        "cn-hongkong",
		State:           "switching",
		OldAllocationID: "eip-new-1",
		OldIP:           "203.0.113.88",
		NewAllocationID: "eip-new-hijacked",
		NewIP:           "203.0.113.99",
	}, nil)
	if err != nil {
		t.Fatalf("CreateEIPReplacement(switching): %v", err)
	}
	w.DriveEIPReplacement(context.Background(), swTask.ID)
	afterSW, _, _ := st.GetEIPReplacementByID(swTask.ID)
	if afterSW == nil || afterSW.State != "switching" || !strings.Contains(afterSW.LastError, "i-other") {
		t.Fatalf("expected switching to fail on mismatched InstanceID i-other, got %+v", afterSW)
	}
	accAfterSW, _ := st.Account(accID, false)
	if accAfterSW.EIPAllocationID != "eip-new-1" || accAfterSW.PublicIP != "203.0.113.88" {
		t.Fatalf("switching must NOT overwrite local DB when new EIP belongs to another instance; got %+v", accAfterSW)
	}
}
