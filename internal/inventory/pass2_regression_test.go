package inventory

import (
	"context"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
)

type networkFakeClient struct {
	fakeClient
	networks map[string]cloud.InstancePublicNetwork
}

func (f *networkFakeClient) DescribeInstancePublicNetworks(context.Context, string, []string) (map[string]cloud.InstancePublicNetwork, error) {
	return f.networks, nil
}

func TestSyncGroupPreservesExpiryAutoReleaseAndDeletionProtection(t *testing.T) {
	st, group := newInventoryStore(t)
	defer st.Close()

	inst := cloud.Instance{
		ID:                 "i-prepaid-1",
		Name:               "prepaid-box",
		Status:             "Running",
		InstanceChargeType: "PrePaid",
		ExpiredTime:        "2027-03-01T16:00:00Z",
		AutoReleaseTime:    "2027-02-15T08:30:00Z",
		DeletionProtection: true,
		PublicIP:           "198.51.100.20",
	}
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	if _, err := SyncGroup(context.Background(), st, group, &fakeClient{instances: []cloud.Instance{inst}}, now, nil); err != nil {
		t.Fatalf("SyncGroup failed: %v", err)
	}
	accs, err := st.LoadAccounts(false)
	if err != nil || len(accs) != 1 {
		t.Fatalf("expected 1 synced account, got %+v err=%v", accs, err)
	}
	got := accs[0]
	if got.ExpiredTime != inst.ExpiredTime {
		t.Fatalf("ExpiredTime = %q, want %q", got.ExpiredTime, inst.ExpiredTime)
	}
	if got.AutoReleaseTime != inst.AutoReleaseTime {
		t.Fatalf("AutoReleaseTime = %q, want %q", got.AutoReleaseTime, inst.AutoReleaseTime)
	}
	if !got.DeletionProtection {
		t.Fatalf("DeletionProtection = false, want true")
	}

	// Second sync reflecting operator clearing AutoReleaseTime & disabling DeletionProtection in cloud.
	inst.AutoReleaseTime = ""
	inst.DeletionProtection = false
	if _, err := SyncGroup(context.Background(), st, group, &fakeClient{instances: []cloud.Instance{inst}}, now.Add(time.Minute), nil); err != nil {
		t.Fatalf("second SyncGroup failed: %v", err)
	}
	updated, err := st.Account(got.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if updated.AutoReleaseTime != "" || updated.DeletionProtection || updated.ExpiredTime != inst.ExpiredTime {
		t.Fatalf("unexpected fields after second sync: expired=%q autoRelease=%q delProt=%v", updated.ExpiredTime, updated.AutoReleaseTime, updated.DeletionProtection)
	}
}

func TestSyncGroupPreservesEIPStateDuringCriticalEIPSwitch(t *testing.T) {
	st, group := newInventoryStore(t)
	defer st.Close()

	if err := st.UpsertAccount(app.Account{
		AccessKeyID:       "ak",
		AccessKeySecret:   "sk",
		RegionID:          "cn-test",
		GroupKey:          group.GroupKey,
		InstanceID:        "i-eip-switch",
		InstanceStatus:    "Running",
		PublicIP:          "198.51.100.10",
		PublicIPMode:      "eip",
		EIPAllocationID:   "eip-old",
		EIPAddress:        "198.51.100.10",
		EIPManaged:        true,
		InternetBandwidth: 100,
	}); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(false)
	accID := accs[0].ID

	// Create an active critical EIP replacement in state "switching".
	if _, err := st.CreateEIPReplacement(app.EIPReplacement{
		AccountID:       accID,
		InstanceID:      "i-eip-switch",
		RegionID:        "cn-test",
		State:           "switching",
		OldAllocationID: "eip-old",
		OldIP:           "198.51.100.10",
		NewAllocationID: "eip-new",
		NewIP:           "203.0.113.55",
	}, nil); err != nil {
		t.Fatal(err)
	}

	// Cloud publicNetworks already sees a different EIP (eip-new) while DB row still holds eip-old.
	// SyncGroup must NOT clobber eip_managed=0 or overwrite EIP/IP/bandwidth during critical switch!
	cli := &networkFakeClient{
		fakeClient: fakeClient{
			instances: []cloud.Instance{{
				ID:                "i-eip-switch",
				Status:            "Running",
				PublicIP:          "203.0.113.55",
				InternetBandwidth: 5,
			}},
		},
		networks: map[string]cloud.InstancePublicNetwork{
			"i-eip-switch": {
				AllocationID: "eip-new",
				Address:      "203.0.113.55",
				Bandwidth:    200,
			},
		},
	}
	if _, err := SyncGroup(context.Background(), st, group, cli, time.Now(), nil); err != nil {
		t.Fatalf("SyncGroup failed: %v", err)
	}
	got, err := st.Account(accID, false)
	if err != nil {
		t.Fatal(err)
	}
	if !got.EIPManaged {
		t.Fatalf("SyncGroup clobbered EIPManaged during critical EIP switch: %+v", got)
	}
	if got.PublicIP != "198.51.100.10" || got.PublicIPMode != "eip" || got.EIPAllocationID != "eip-old" || got.EIPAddress != "198.51.100.10" || got.InternetBandwidth != 100 {
		t.Fatalf("SyncGroup mutated EIP state during critical switch: ip=%s mode=%s alloc=%s eipAddr=%s bw=%d",
			got.PublicIP, got.PublicIPMode, got.EIPAllocationID, got.EIPAddress, got.InternetBandwidth)
	}
}
