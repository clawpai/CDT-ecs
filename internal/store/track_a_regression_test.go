package store

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
)

func TestLoadGroupsAndDeriveDefaultLimitByRegion(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// 1. deriveGroupsFromAccounts when account_groups setting does not exist yet.
	if err := st.UpsertAccount(app.Account{
		AccessKeyID: "ak-cn", AccessKeySecret: "sk-cn", RegionID: "cn-shanghai",
		InstanceID: "i-cn", GroupKey: "g-cn", MaxTraffic: 0,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertAccount(app.Account{
		AccessKeyID: "ak-hk", AccessKeySecret: "sk-hk", RegionID: "cn-hongkong",
		InstanceID: "i-hk", GroupKey: "g-hk", MaxTraffic: 0,
	}); err != nil {
		t.Fatal(err)
	}
	groups, err := st.LoadGroups()
	if err != nil || len(groups) != 2 {
		t.Fatalf("LoadGroups derived failed: %+v err=%v", groups, err)
	}
	gotByRegion := map[string]float64{}
	for _, g := range groups {
		gotByRegion[g.RegionID] = g.MaxTraffic
	}
	if gotByRegion["cn-shanghai"] != 20 {
		t.Fatalf("expected mainland default 20 GB, got %v", gotByRegion["cn-shanghai"])
	}
	if gotByRegion["cn-hongkong"] != 200 {
		t.Fatalf("expected cn-hongkong default 200 GB, got %v", gotByRegion["cn-hongkong"])
	}

	// 2. LoadGroups when stored JSON has maxTraffic: 0.
	raw, _ := json.Marshal([]app.AccountGroup{
		{GroupKey: "g-bj", AccessKeyID: "ak-bj", RegionID: "cn-beijing", MaxTraffic: 0},
		{GroupKey: "g-sg", AccessKeyID: "ak-sg", RegionID: "ap-southeast-1", MaxTraffic: 0},
	})
	if err := st.SetSetting("account_groups", string(raw)); err != nil {
		t.Fatal(err)
	}
	loaded, err := st.LoadGroups()
	if err != nil || len(loaded) != 2 {
		t.Fatalf("LoadGroups failed: %+v err=%v", loaded, err)
	}
	gotByRegion = map[string]float64{}
	for _, g := range loaded {
		gotByRegion[g.RegionID] = g.MaxTraffic
	}
	if gotByRegion["cn-beijing"] != 20 {
		t.Fatalf("expected cn-beijing default 20 GB, got %v", gotByRegion["cn-beijing"])
	}
	if gotByRegion["ap-southeast-1"] != 200 {
		t.Fatalf("expected ap-southeast-1 default 200 GB, got %v", gotByRegion["ap-southeast-1"])
	}
}

func TestSaveRotationGroupSwapEIPAndMissingIDRollback(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if err := st.UpsertAccount(app.Account{
		AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong",
		InstanceID: "i-rot-1", GroupKey: "g1", MaxTraffic: 200,
	}); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(false)
	accID := accs[0].ID

	// 1. SaveRotationGroup accepts swap_eip_confirm and swap_eip_auto.
	for _, action := range []string{"swap_eip_confirm", "swap_eip_auto"} {
		rg, err := st.SaveRotationGroup(app.RotationGroup{
			Name:    "hc-" + action,
			Mode:    "failover",
			Enabled: false,
			Plan: app.RotationPlan{
				HealthCheck: &app.RotationHealthCheck{
					Enabled:       true,
					Protocol:      "tcp",
					Port:          443,
					IntervalSec:   60,
					TimeoutSec:    5,
					FailThreshold: 3,
					Action:        action,
				},
			},
			Members: []app.RotationMember{{AccountID: accID, Priority: 1}},
		})
		if err != nil {
			t.Fatalf("SaveRotationGroup(%s) failed: %v", action, err)
		}
		if rg.Plan.HealthCheck == nil || rg.Plan.HealthCheck.Action != action {
			t.Fatalf("expected hc.Action=%s, got %+v", action, rg.Plan.HealthCheck)
		}
	}

	// 2. Updating a non-existent rotation group ID must fail and roll back cleanly
	// without inserting orphan rotation_members or disabling keepalives.
	if _, err := st.SaveKeepalive(app.KeepaliveRule{AccountID: accID, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	const missingID int64 = 99999
	if _, err := st.SaveRotationGroup(app.RotationGroup{
		ID:      missingID,
		Name:    "ghost",
		Mode:    "failover",
		Enabled: true,
		Members: []app.RotationMember{{AccountID: accID, Priority: 1}},
	}); err == nil {
		t.Fatal("expected error when updating non-existent rotation group ID")
	}

	var orphanMembers int
	if err := st.DB.QueryRow(`SELECT COUNT(*) FROM rotation_members WHERE rotation_id=?`, missingID).Scan(&orphanMembers); err != nil {
		t.Fatal(err)
	}
	if orphanMembers != 0 {
		t.Fatalf("expected 0 orphan rotation_members after rollback, got %d", orphanMembers)
	}
	ka, err := st.GetKeepalive(accID)
	if err != nil || ka == nil || !ka.Enabled {
		t.Fatalf("expected keepalive to remain enabled after rollback, got %+v err=%v", ka, err)
	}
}

func TestNormalizeScopesWidgetHardening(t *testing.T) {
	validCases := []struct {
		in   string
		want string
	}{
		{"widget", "widget"},
		{"widget ", "widget"},
		{" WIDGET ", "widget"},
		{"read", "read"},
		{" READ ", "read"},
		{"control", "read,control"},
		{"read,control", "read,control"},
		{"control, read", "read,control"},
		{"", "read"},
	}
	for _, tc := range validCases {
		got, err := normalizeScopes(tc.in)
		if err != nil || got != tc.want {
			t.Errorf("normalizeScopes(%q) = (%q, %v), want (%q, nil)", tc.in, got, err, tc.want)
		}
	}

	invalidCases := []string{
		"widget,read",
		"read,widget",
		"widget,control",
		"WIDGET,READ",
		"admin",
		"write",
		"read,admin",
		"widget,",
		",read",
	}
	for _, in := range invalidCases {
		if got, err := normalizeScopes(in); err == nil {
			t.Errorf("normalizeScopes(%q) unexpectedly succeeded with %q, want error", in, got)
		}
	}

	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	rawWidget, recWidget, err := st.CreateAPIKey("Widget Upper", " WIDGET ")
	if err != nil || recWidget.Scopes != "widget" {
		t.Fatalf("expected widget scope without upgrade to read, got rec=%+v err=%v", recWidget, err)
	}
	if _, ok := st.VerifyAPIKey(rawWidget, "read"); ok {
		t.Fatal("widget key must NOT satisfy read scope")
	}
	if _, ok := st.VerifyAPIKey(rawWidget, "widget"); !ok {
		t.Fatal("widget key must satisfy widget scope")
	}
	if _, _, err := st.CreateAPIKey("Mixed Widget", "widget,read"); err == nil {
		t.Fatal("CreateAPIKey must reject mixed widget,read scope")
	}
}

func TestPasskeyChallengeCapPerKind(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if err := st.SavePasskeyChallenge("reg-keep", "register", "sess-1", `{"challenge":"reg"}`, 5*time.Minute); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 80; i++ {
		if err := st.SavePasskeyChallenge(fmt.Sprintf("login-%03d", i), "login", "", `{"challenge":"login"}`, 5*time.Minute); err != nil {
			t.Fatal(err)
		}
	}
	data, ok, err := st.ConsumePasskeyChallenge("reg-keep", "register", "sess-1")
	if err != nil || !ok || data == "" {
		t.Fatalf("login challenge flood evicted register challenge: ok=%v err=%v", ok, err)
	}
}

func TestRestoreSnapshotLockoutGuardDedupAndLegacyGroupsReencrypt(t *testing.T) {
	// 1. Missing admin_password must roll back without touching destination data.
	srcNoPass, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_ = srcNoPass.SetSetting("app_name", "broken-no-pass")
	snapNoPass := filepath.Join(t.TempDir(), "no-pass.sqlite")
	if err := srcNoPass.Snapshot(snapNoPass); err != nil {
		t.Fatal(err)
	}
	noPassKey := srcNoPass.EncryptionKey()
	srcNoPass.Close()

	dst, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dst.Close()
	_ = dst.SetAdminPassword("keep-me")
	_ = dst.SetSetting("app_name", "original-live")

	if err := dst.RestoreSnapshot(snapNoPass, noPassKey); err == nil {
		t.Fatal("RestoreSnapshot must reject backup missing admin_password")
	}
	if got := dst.GetSetting("app_name", ""); got != "original-live" {
		t.Fatalf("destination mutated on rollback: app_name=%q", got)
	}

	// 2. password_login_enabled="0" with 0 passkeys must roll back.
	srcLocked, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_ = srcLocked.SetAdminPassword("locked-pass")
	_ = srcLocked.SetSetting("password_login_enabled", "0")
	snapLocked := filepath.Join(t.TempDir(), "locked.sqlite")
	if err := srcLocked.Snapshot(snapLocked); err != nil {
		t.Fatal(err)
	}
	lockedKey := srcLocked.EncryptionKey()
	srcLocked.Close()

	if err := dst.RestoreSnapshot(snapLocked, lockedKey); err == nil {
		t.Fatal("RestoreSnapshot must reject password_login_enabled=0 with zero passkeys")
	}
	if got := dst.GetSetting("app_name", ""); got != "original-live" {
		t.Fatalf("destination mutated after passkey lockout rollback: app_name=%q", got)
	}

	// 3. Cross-key restore deduplicates legacy duplicate active accounts and re-encrypts
	// legacy ENC1 secrets embedded in settings.account_groups JSON.
	srcLegacy, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_ = srcLegacy.SetAdminPassword("legacy-admin-pass")
	_ = srcLegacy.SetSetting("password_login_enabled", "0")
	_ = srcLegacy.SavePasskeyCredential("pk-1", `{"id":"pk-1"}`)
	sealedLegacySecret, err := srcLegacy.Seal("legacy-embedded-secret")
	if err != nil {
		t.Fatal(err)
	}
	legacyGroupsJSON, _ := json.Marshal([]map[string]any{{
		"groupKey":        "g-leg",
		"AccessKeyId":     "LTAI-LEG",
		"AccessKeySecret": sealedLegacySecret,
		"regionId":        "cn-hongkong",
		"maxTraffic":      200,
	}})
	_ = srcLegacy.SetSetting("account_groups", string(legacyGroupsJSON))
	// Drop unique index on source to simulate a pre-unique-index legacy backup with duplicate active rows.
	if _, err := srcLegacy.DB.Exec(`DROP INDEX IF EXISTS idx_accounts_active_instance`); err != nil {
		t.Fatal(err)
	}
	if _, err := srcLegacy.DB.Exec(`INSERT INTO accounts(access_key_id,access_key_secret,region_id,instance_id,group_key,is_deleted) VALUES('LTAI-LEG',?,'cn-hongkong','i-dup','g-leg',0)`, sealedLegacySecret); err != nil {
		t.Fatal(err)
	}
	if _, err := srcLegacy.DB.Exec(`INSERT INTO accounts(access_key_id,access_key_secret,region_id,instance_id,group_key,is_deleted) VALUES('LTAI-LEG',?,'cn-hongkong','i-dup','g-leg',0)`, sealedLegacySecret); err != nil {
		t.Fatal(err)
	}
	snapLegacy := filepath.Join(t.TempDir(), "legacy.sqlite")
	if err := srcLegacy.Snapshot(snapLegacy); err != nil {
		t.Fatal(err)
	}
	legacyKey := srcLegacy.EncryptionKey()
	srcLegacy.Close()

	if err := dst.RestoreSnapshot(snapLegacy, legacyKey); err != nil {
		t.Fatalf("RestoreSnapshot failed on legacy backup: %v", err)
	}
	accs, err := dst.LoadAccounts(false)
	if err != nil || len(accs) != 1 || accs[0].InstanceID != "i-dup" {
		t.Fatalf("expected deduplicated single account, got %+v err=%v", accs, err)
	}
	groups, err := dst.LoadGroups()
	if err != nil || len(groups) != 1 || groups[0].AccessKeySecret != "legacy-embedded-secret" {
		t.Fatalf("expected re-encrypted legacy embedded group secret, got %+v err=%v", groups, err)
	}
}

func TestDeleteInstanceDataAndPurgeCloudMissingCleanups(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	for _, inst := range []string{"i-del-1", "i-purge-2"} {
		if err := st.UpsertAccount(app.Account{
			AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong",
			InstanceID: inst, GroupKey: "g1", MaxTraffic: 200,
		}); err != nil {
			t.Fatal(err)
		}
	}
	accs, _ := st.LoadAccounts(false)
	id1, id2 := accs[0].ID, accs[1].ID

	rg1, err := st.SaveRotationGroup(app.RotationGroup{Name: "rg1", Mode: "failover", Enabled: true, Members: []app.RotationMember{{AccountID: id1}}})
	if err != nil {
		t.Fatal(err)
	}
	_ = st.UpdateRotationActive(rg1.ID, id1, "active", time.Now())
	for _, k := range []string{
		fmt.Sprint("paused_", id1),
		fmt.Sprint("throttle_orig_", id1),
		fmt.Sprint("dns_verify_pending_", id1),
		fmt.Sprint("quiet_window_", id1),
		fmt.Sprint("preview_", id1),
		fmt.Sprint("probe_notified_", id1),
	} {
		_ = st.SetSetting(k, "1")
	}

	if err := st.DeleteInstanceData(id1); err != nil {
		t.Fatal(err)
	}
	rg1After, _ := st.GetRotationGroup(rg1.ID)
	if rg1After.ActiveAccountID != 0 {
		t.Fatalf("DeleteInstanceData did not clear rotation active_account_id: %d", rg1After.ActiveAccountID)
	}
	for _, k := range []string{
		fmt.Sprint("paused_", id1),
		fmt.Sprint("throttle_orig_", id1),
		fmt.Sprint("dns_verify_pending_", id1),
		fmt.Sprint("quiet_window_", id1),
		fmt.Sprint("preview_", id1),
		fmt.Sprint("probe_notified_", id1),
	} {
		if got := st.GetSetting(k, ""); got != "" {
			t.Fatalf("DeleteInstanceData left stale setting %s=%q", k, got)
		}
	}

	rg2, err := st.SaveRotationGroup(app.RotationGroup{Name: "rg2", Mode: "failover", Enabled: true, Members: []app.RotationMember{{AccountID: id2}}})
	if err != nil {
		t.Fatal(err)
	}
	_ = st.UpdateRotationActive(rg2.ID, id2, "active", time.Now())
	if _, err := st.AddSGTempRule(app.SGTempRule{
		AccountID: id2, RegionID: "cn-hongkong", SecurityGroupID: "sg-1",
		Direction: "ingress", IPProtocol: "tcp", PortRange: "22/22", CIDR: "203.0.113.10/32",
	}); err != nil {
		t.Fatal(err)
	}
	if removed, err := st.PurgeCloudMissing("ak", "cn-hongkong", "i-purge-2"); err != nil || !removed {
		t.Fatalf("PurgeCloudMissing failed: removed=%v err=%v", removed, err)
	}
	rg2After, _ := st.GetRotationGroup(rg2.ID)
	if rg2After.ActiveAccountID != 0 {
		t.Fatalf("PurgeCloudMissing did not clear rotation active_account_id: %d", rg2After.ActiveAccountID)
	}
	sgRules, _ := st.ListSGTempRules(id2)
	if len(sgRules) != 0 {
		t.Fatalf("PurgeCloudMissing did not delete sg_temp_rules: %+v", sgRules)
	}
}

func TestPurgeCloudMissingAllowsReleaseFailedAfterTerminalFailedJob(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if err := st.UpsertAccount(app.Account{
		AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong",
		InstanceID: "i-rel-failed", GroupKey: "g1", InstanceStatus: "ReleaseFailed",
	}); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(false)
	id := accs[0].ID

	// Terminal failed delete_instance job must NOT permanently block purging cloud-missing ReleaseFailed row.
	if err := st.EnqueueJob("del-failed", "delete_instance", fmt.Sprint(id), map[string]any{"accountId": id}); err != nil {
		t.Fatal(err)
	}
	if err := st.FailJob("del-failed", "max retries reached"); err != nil {
		t.Fatal(err)
	}

	removed, err := st.PurgeCloudMissing("ak", "cn-hongkong", "i-rel-failed")
	if err != nil || !removed {
		t.Fatalf("expected cloud-missing ReleaseFailed row with terminal failed job to purge, got removed=%v err=%v", removed, err)
	}
	if remaining, _ := st.LoadAccounts(true); len(remaining) != 0 {
		t.Fatalf("expected purged account removed, got %+v", remaining)
	}

	// Active queued delete_instance job on a ReleaseFailed row MUST still protect it.
	if err := st.UpsertAccount(app.Account{
		AccessKeyID: "ak", AccessKeySecret: "sk", RegionID: "cn-hongkong",
		InstanceID: "i-rel-retry", GroupKey: "g1", InstanceStatus: "ReleaseFailed",
	}); err != nil {
		t.Fatal(err)
	}
	accs2, _ := st.LoadAccounts(false)
	id2 := accs2[0].ID
	if err := st.EnqueueJob("del-queued", "delete_instance", fmt.Sprint(id2), map[string]any{"accountId": id2}); err != nil {
		t.Fatal(err)
	}
	removed2, err := st.PurgeCloudMissing("ak", "cn-hongkong", "i-rel-retry")
	if err != nil || removed2 {
		t.Fatalf("expected active queued delete_instance job to protect ReleaseFailed row, got removed=%v err=%v", removed2, err)
	}
}
