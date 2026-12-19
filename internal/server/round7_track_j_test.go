package server

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/store"
)

func TestRound7TrackJOrphanCleanupConflictHTTP409(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "orphan409.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SetSetting("admin_password_hash", "dummy")
	_ = st.SaveGroups([]app.AccountGroup{
		{GroupKey: "g1", AccessKeyID: "ak1", AccessKeySecret: "sk1", RegionID: "cn-hongkong", SiteType: "international", MaxTraffic: 200},
	})
	_ = st.UpsertAccount(app.Account{
		AccessKeyID: "ak1", AccessKeySecret: "sk1", GroupKey: "g1", RegionID: "cn-hongkong",
		InstanceID: "i-bound", InstanceStatus: "Running", PublicIPMode: "eip",
		EIPAllocationID: "eip-bound", CloudPresence: "present",
	})
	_ = st.UpsertAccount(app.Account{
		AccessKeyID: "ak1", AccessKeySecret: "sk1", GroupKey: "g1", RegionID: "cn-hongkong",
		InstanceID: "i-sb", InstanceStatus: "Running", PublicIPMode: "eip",
		CloudPresence: "present",
	})
	_ = st.UpsertAccount(app.Account{
		AccessKeyID: "ak1", AccessKeySecret: "sk1", GroupKey: "g1", RegionID: "cn-hongkong",
		InstanceID: "i-rel", InstanceStatus: "Releasing", InstanceChargeType: "PostPaid",
		CloudPresence: "present",
	})
	accs, _ := st.LoadAccounts(false)
	var sbID, relID int64
	for _, a := range accs {
		if a.InstanceID == "i-sb" {
			sbID = a.ID
		}
		if a.InstanceID == "i-rel" {
			relID = a.ID
		}
	}
	_ = st.SetSoftBreaker(sbID, "eip_unbound", `{"kind":"eip_unbound","eipAllocationId":"eip-sb"}`)
	_, _ = st.SaveSpotTemplate(app.SpotTemplate{
		GroupKey: "g1", RegionID: "cn-hongkong", InstanceType: "ecs.t6-c1m1.large",
		Enabled: true, EIPAllocationID: "eip-spot",
	})

	oc := &orphanTestCloud{
		eips: []cloud.OrphanEIP{
			{AllocationID: "eip-bound"},
			{AllocationID: "eip-sb"},
			{AllocationID: "eip-spot"},
			{AllocationID: "eip-prepaid", ChargeType: "PrePaid"},
			{AllocationID: "eip-cbwp", BandwidthPackageID: "cbwp-1"},
		},
		snaps: []cloud.OrphanSnapshot{
			{SnapshotID: "snap-used", Usage: "image_and_disk"},
		},
	}
	s := &Server{Store: st, Cloud: oc}

	for _, tc := range []struct {
		name string
		body map[string]any
	}{
		{"bound_eip", map[string]any{"kind": "idle_eip", "groupKey": "g1", "regionId": "cn-hongkong", "resourceId": "eip-bound"}},
		{"soft_breaker_eip", map[string]any{"kind": "idle_eip", "groupKey": "g1", "regionId": "cn-hongkong", "resourceId": "eip-sb"}},
		{"spot_template_eip", map[string]any{"kind": "idle_eip", "groupKey": "g1", "regionId": "cn-hongkong", "resourceId": "eip-spot"}},
		{"prepaid_eip", map[string]any{"kind": "idle_eip", "groupKey": "g1", "regionId": "cn-hongkong", "resourceId": "eip-prepaid"}},
		{"cbwp_eip", map[string]any{"kind": "idle_eip", "groupKey": "g1", "regionId": "cn-hongkong", "resourceId": "eip-cbwp"}},
		{"releasing_keep_charging", map[string]any{"kind": "keep_charging_stopped", "accountId": relID, "resourceId": "i-rel"}},
		{"in_use_snapshot", map[string]any{"kind": "old_snapshot", "groupKey": "g1", "regionId": "cn-hongkong", "resourceId": "snap-used"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := authedJSONPost(t, s, "cleanup_orphan_resource", tc.body)
			if rec.Code != http.StatusConflict {
				t.Fatalf("%s: expected 409 Conflict, got %d: %s", tc.name, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestRound7TrackJSaveSpotTemplateCanonicalStrategy(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "spotstrat.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SetSetting("admin_password_hash", "dummy")
	_ = st.SaveGroups([]app.AccountGroup{
		{GroupKey: "g1", AccessKeyID: "ak1", AccessKeySecret: "sk1", RegionID: "cn-hongkong", SiteType: "international", MaxTraffic: 200},
	})
	s := &Server{Store: st}

	// Rejected strategies / zero price limit.
	for _, tc := range []struct {
		name string
		body map[string]any
	}{
		{"nospot", map[string]any{"groupKey": "g1", "regionId": "cn-hongkong", "instanceType": "ecs.t6-c1m1.large", "spotStrategy": "NoSpot"}},
		{"unknown", map[string]any{"groupKey": "g1", "regionId": "cn-hongkong", "instanceType": "ecs.t6-c1m1.large", "spotStrategy": "SpotInvalid"}},
		{"limit_zero_price_lower", map[string]any{"groupKey": "g1", "regionId": "cn-hongkong", "instanceType": "ecs.t6-c1m1.large", "spotStrategy": "spotwithpricelimit", "spotPriceLimit": 0}},
	} {
		rec := authedJSONPost(t, s, "save_spot_template", tc.body)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: expected 400 Bad Request, got %d: %s", tc.name, rec.Code, rec.Body.String())
		}
	}

	// Canonicalized valid strategies.
	rec1 := authedJSONPost(t, s, "save_spot_template", map[string]any{
		"groupKey": "g1", "regionId": "cn-hongkong", "instanceType": "ecs.t6-c1m1.large",
		"spotStrategy": "spotaspricego",
	})
	if rec1.Code != http.StatusOK {
		t.Fatalf("expected 200 for spotaspricego, got %d: %s", rec1.Code, rec1.Body.String())
	}
	var out1 struct {
		Data app.SpotTemplate `json:"data"`
	}
	_ = json.Unmarshal(rec1.Body.Bytes(), &out1)
	if out1.Data.SpotStrategy != "SpotAsPriceGo" {
		t.Fatalf("expected SpotAsPriceGo, got %q", out1.Data.SpotStrategy)
	}

	rec2 := authedJSONPost(t, s, "save_spot_template", map[string]any{
		"groupKey": "g1", "regionId": "cn-hongkong", "instanceType": "ecs.t6-c1m1.large",
		"spotStrategy": "SPOTWITHPRICELIMIT", "spotPriceLimit": 0.3,
	})
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 for spotwithpricelimit with price>0, got %d: %s", rec2.Code, rec2.Body.String())
	}
	var out2 struct {
		Data app.SpotTemplate `json:"data"`
	}
	_ = json.Unmarshal(rec2.Body.Bytes(), &out2)
	if out2.Data.SpotStrategy != "SpotWithPriceLimit" {
		t.Fatalf("expected SpotWithPriceLimit, got %q", out2.Data.SpotStrategy)
	}
}

func TestRound7TrackJSaveKeepaliveValidatesPreferredStopModeAtomically(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "ka_atomic.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SetSetting("admin_password_hash", "dummy")
	_ = st.UpsertAccount(app.Account{
		AccessKeyID: "ak1", AccessKeySecret: "sk1", GroupKey: "g1", RegionID: "cn-hongkong",
		InstanceID: "i-ka-atomic", InstanceStatus: "Running", CloudPresence: "present",
	})
	accs, _ := st.LoadAccounts(false)
	accID := accs[0].ID

	s := &Server{Store: st}

	// Invalid preferredStopMode must fail BEFORE writing keepalive rule!
	badRec := authedJSONPost(t, s, "save_keepalive", map[string]any{
		"accountId":         accID,
		"enabled":           true,
		"startTime":         "08:00",
		"endTime":           "20:00",
		"preferredStopMode": "BogusMode",
	})
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid preferredStopMode, got %d: %s", badRec.Code, badRec.Body.String())
	}
	if ka, err := st.GetKeepalive(accID); err != nil || ka != nil {
		t.Fatalf("expected no keepalive persisted when preferredStopMode is invalid, got %+v err=%v", ka, err)
	}

	// Valid preferredStopMode persists both keepalive and preferred stop mode.
	okRec := authedJSONPost(t, s, "save_keepalive", map[string]any{
		"accountId":         accID,
		"enabled":           true,
		"startTime":         "08:00",
		"endTime":           "20:00",
		"preferredStopMode": "StopCharging",
	})
	if okRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid save_keepalive, got %d: %s", okRec.Code, okRec.Body.String())
	}
	ka, _ := st.GetKeepalive(accID)
	acc, _ := st.Account(accID, false)
	if ka == nil || !ka.Enabled || acc.PreferredStopMode != "StopCharging" {
		t.Fatalf("expected both keepalive and preferredStopMode saved, ka=%+v mode=%q", ka, acc.PreferredStopMode)
	}
}
