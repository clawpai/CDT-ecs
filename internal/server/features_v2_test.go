package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/store"
)

type orphanTestCloud struct {
	featureStubCloud
	eips         []cloud.OrphanEIP
	disks        []cloud.OrphanDisk
	snaps        []cloud.OrphanSnapshot
	releasedEIPs []string
	deletedDisks []string
}

func (c *orphanTestCloud) DescribeAvailableEIPs(context.Context, string) ([]cloud.OrphanEIP, error) {
	return c.eips, nil
}
func (c *orphanTestCloud) DescribeAvailableDisks(context.Context, string) ([]cloud.OrphanDisk, error) {
	return c.disks, nil
}
func (c *orphanTestCloud) DescribeOrphanSnapshots(context.Context, string) ([]cloud.OrphanSnapshot, error) {
	return c.snaps, nil
}
func (c *orphanTestCloud) ReleaseEIP(_ context.Context, _, id string) error {
	c.releasedEIPs = append(c.releasedEIPs, id)
	return nil
}
func (c *orphanTestCloud) DeleteDisk(_ context.Context, _, id string) error {
	c.deletedDisks = append(c.deletedDisks, id)
	return nil
}
func (c *orphanTestCloud) DeleteSnapshot(context.Context, string, string) error { return nil }

func authedJSONPost(t *testing.T, s *Server, action string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api?action="+action, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	cookie, csrf := loginCookieAndCSRF(t, s)
	req.AddCookie(cookie)
	req.Header.Set("X-CSRF-Token", csrf)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	return rec
}

func authedJSONGet(t *testing.T, s *Server, action string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api?action="+action, nil)
	cookie, _ := loginCookieAndCSRF(t, s)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	return rec
}

func loginCookieAndCSRF(t *testing.T, s *Server) (*http.Cookie, string) {
	t.Helper()
	sessionID := fmt.Sprintf("test-sess-%d", time.Now().UnixNano())
	csrf := fmt.Sprintf("test-csrf-%d", time.Now().UnixNano())
	if err := s.Store.CreateSession(sessionID, csrf, time.Hour); err != nil {
		t.Fatal(err)
	}
	return &http.Cookie{Name: "ecs_session", Value: sessionID}, csrf
}

func TestRotationWizardLeavesExistingGroupsUntouched(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "wizard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SetSetting("admin_password_hash", "dummy")
	_ = st.SaveGroups([]app.AccountGroup{
		{GroupKey: "g1", AccessKeyID: "ak1", AccessKeySecret: "sk1", RegionID: "cn-hongkong", SiteType: "international", MaxTraffic: 200, Remark: "旧池号"},
		{GroupKey: "g2", AccessKeyID: "ak2", AccessKeySecret: "sk2", RegionID: "cn-hongkong", SiteType: "international", MaxTraffic: 200, Remark: "新池1"},
		{GroupKey: "g3", AccessKeyID: "ak3", AccessKeySecret: "sk3", RegionID: "cn-hongkong", SiteType: "international", MaxTraffic: 200, Remark: "新池2"},
	})
	_ = st.UpsertAccount(app.Account{AccessKeyID: "ak1", AccessKeySecret: "sk1", GroupKey: "g1", RegionID: "cn-hongkong", SiteType: "international", InstanceID: "i-old", InstanceName: "old-1", InstanceStatus: "Running", MaxTraffic: 200})
	_ = st.UpsertAccount(app.Account{AccessKeyID: "ak2", AccessKeySecret: "sk2", GroupKey: "g2", RegionID: "cn-hongkong", SiteType: "international", InstanceID: "i-new1", InstanceName: "new-1", InstanceStatus: "Running", MaxTraffic: 200})
	_ = st.UpsertAccount(app.Account{AccessKeyID: "ak3", AccessKeySecret: "sk3", GroupKey: "g3", RegionID: "cn-hongkong", SiteType: "international", InstanceID: "i-new2", InstanceName: "new-2", InstanceStatus: "Stopped", MaxTraffic: 200})
	accs, _ := st.LoadAccounts(false)

	// Existing user-configured rotation group that MUST remain untouched!
	oldGroup, err := st.SaveRotationGroup(app.RotationGroup{
		Name: "老用户原编排组", Mode: "shift", Enabled: true, ShiftHours: 12,
		Members: []app.RotationMember{{AccountID: accs[0].ID, Priority: 1, StartTime: "00:00", EndTime: "24:00"}},
	})
	if err != nil {
		t.Fatal(err)
	}

	s := &Server{Store: st, Cloud: &featureStubCloud{}}

	// Preflight flags occupied old instance cleanly.
	preRec := authedJSONPost(t, s, "rotation_wizard_preflight", map[string]any{"memberIds": []int64{accs[0].ID, accs[1].ID}})
	if preRec.Code != 200 {
		t.Fatalf("preflight failed: %d %s", preRec.Code, preRec.Body.String())
	}
	var preOut struct {
		Data struct {
			OccupiedCount int `json:"occupiedCount"`
		} `json:"data"`
	}
	_ = json.Unmarshal(preRec.Body.Bytes(), &preOut)
	if preOut.Data.OccupiedCount != 1 {
		t.Fatalf("expected occupiedCount=1, got %d", preOut.Data.OccupiedCount)
	}

	// Apply wizard on free instances (new-1, new-2) with StopCharging + enableBilling.
	appRec := authedJSONPost(t, s, "apply_rotation_wizard", map[string]any{
		"enableBilling":     true,
		"applyStopCharging": true,
		"group": map[string]any{
			"id":      oldGroup.ID, // even if an attacker passes oldGroup.ID, wizard forces ID=0!
			"name":    "新建0.5预算池",
			"mode":    "budget",
			"enabled": true,
			"plan":    map[string]any{"budgetLimit": 0.42, "budgetCurrency": "USD", "budgetStrategy": "relay"},
			"members": []map[string]any{
				{"accountId": accs[1].ID, "priority": 1, "offAction": "stop"},
				{"accountId": accs[2].ID, "priority": 2, "offAction": "stop"},
			},
		},
	})
	if appRec.Code != 200 {
		t.Fatalf("apply_rotation_wizard failed: %d %s", appRec.Code, appRec.Body.String())
	}
	groups, _ := st.ListRotationGroups()
	if len(groups) != 2 {
		t.Fatalf("expected 2 groups (old preserved + new created), got %d", len(groups))
	}
	preserved, _ := st.GetRotationGroup(oldGroup.ID)
	if preserved == nil || preserved.Name != "老用户原编排组" || preserved.Mode != "shift" {
		t.Fatalf("old rotation group was altered: %#v", preserved)
	}
	oldAcc, _ := st.Account(accs[0].ID, false)
	newAcc, _ := st.Account(accs[1].ID, false)
	if oldAcc.PreferredStopMode != "" {
		t.Fatalf("wizard must not alter unselected old instance stop mode, got %q", oldAcc.PreferredStopMode)
	}
	if newAcc.PreferredStopMode != "StopCharging" {
		t.Fatalf("expected selected instance StopCharging, got %q", newAcc.PreferredStopMode)
	}
}

func TestPasskeyManagementAndAntiLockoutGuard(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "pk.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SetSetting("admin_password_hash", "dummy")
	_ = st.SetSetting("password_login_enabled", "0")
	_ = st.SavePasskeyCredentialWithName("cred-1", `{"id":"1"}`, "MacBook")
	s := &Server{Store: st}

	listRec := authedJSONGet(t, s, "list_passkeys")
	if listRec.Code != 200 {
		t.Fatalf("list_passkeys failed: %d", listRec.Code)
	}
	var listOut struct {
		Data []app.PasskeyMeta `json:"data"`
	}
	_ = json.Unmarshal(listRec.Body.Bytes(), &listOut)
	if len(listOut.Data) != 1 || listOut.Data[0].Name != "MacBook" {
		t.Fatalf("unexpected passkey list: %#v", listOut.Data)
	}
	pkID := listOut.Data[0].ID

	// Rename works.
	renRec := authedJSONPost(t, s, "rename_passkey", map[string]any{"id": pkID, "name": "Office Mac"})
	if renRec.Code != 200 {
		t.Fatalf("rename failed: %d %s", renRec.Code, renRec.Body.String())
	}

	// Deleting last passkey while password login disabled must be rejected (409).
	delRec := authedJSONPost(t, s, "delete_passkey", map[string]any{"id": pkID})
	if delRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 anti-lockout guard, got %d: %s", delRec.Code, delRec.Body.String())
	}

	// Re-enable password login -> deletion succeeds.
	_ = st.SetSetting("password_login_enabled", "1")
	delRec2 := authedJSONPost(t, s, "delete_passkey", map[string]any{"id": pkID})
	if delRec2.Code != 200 || st.PasskeyCount() != 0 {
		t.Fatalf("expected passkey deleted, code=%d count=%d", delRec2.Code, st.PasskeyCount())
	}
}

func TestOrphanResourceScanAndSafeCleanup(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "orphan.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SetSetting("admin_password_hash", "dummy")
	_ = st.SaveGroups([]app.AccountGroup{{GroupKey: "g1", AccessKeyID: "ak1", AccessKeySecret: "sk1", RegionID: "cn-hongkong", SiteType: "international", MaxTraffic: 200, Remark: "香港"}})
	_ = st.UpsertAccount(app.Account{AccessKeyID: "ak1", AccessKeySecret: "sk1", GroupKey: "g1", RegionID: "cn-hongkong", SiteType: "international", InstanceID: "i-stop", InstanceName: "idle-box", InstanceStatus: "Stopped", StoppedMode: "KeepCharging"})

	oc := &orphanTestCloud{
		eips:  []cloud.OrphanEIP{{AllocationID: "eip-idle-1", IPAddress: "203.0.113.9", Bandwidth: "100"}},
		disks: []cloud.OrphanDisk{{DiskID: "d-idle-1", SizeGiB: 40, Category: "cloud_essd_entry"}},
	}
	s := &Server{Store: st, Cloud: oc}

	scanRec := authedJSONPost(t, s, "scan_orphan_resources", map[string]any{})
	if scanRec.Code != 200 {
		t.Fatalf("scan_orphan_resources failed: %d %s", scanRec.Code, scanRec.Body.String())
	}
	var scanOut struct {
		Count int               `json:"count"`
		Items []OrphanAuditItem `json:"items"`
	}
	_ = json.Unmarshal(scanRec.Body.Bytes(), &scanOut)
	if scanOut.Count != 3 {
		t.Fatalf("expected 3 orphan items (keep_charging_stopped + idle_eip + unattached_disk), got %d: %#v", scanOut.Count, scanOut.Items)
	}

	// Release idle EIP succeeds after live re-verification.
	cleanRec := authedJSONPost(t, s, "cleanup_orphan_resource", map[string]any{
		"kind": "idle_eip", "resourceId": "eip-idle-1", "groupKey": "g1", "regionId": "cn-hongkong",
	})
	if cleanRec.Code != 200 || len(oc.releasedEIPs) != 1 || oc.releasedEIPs[0] != "eip-idle-1" {
		t.Fatalf("expected idle EIP released, code=%d released=%v body=%s", cleanRec.Code, oc.releasedEIPs, cleanRec.Body.String())
	}

	// Cross-region cleanup must be rejected.
	crossRec := authedJSONPost(t, s, "cleanup_orphan_resource", map[string]any{
		"kind": "idle_eip", "resourceId": "eip-idle-1", "groupKey": "g1", "regionId": "ap-southeast-1",
	})
	if crossRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on cross-region cleanup, got %d", crossRec.Code)
	}
}

func TestDDNSReadyReadsRealSettingsKeys(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "ddns.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := &Server{Store: st}
	if s.ddnsReady() {
		t.Fatalf("expected ddnsReady=false when empty")
	}
	sealedCF, _ := st.Seal("cf-secret-token")
	_ = st.SetSettings(map[string]string{
		"ddns_domain":   "example.com",
		"ddns_provider": "cloudflare",
		"ddns_cf_token": sealedCF,
	})
	if !s.ddnsReady() {
		t.Fatalf("expected ddnsReady=true for real ddns_cf_token key")
	}
	sealedAli, _ := st.Seal("ali-secret")
	_ = st.SetSettings(map[string]string{
		"ddns_provider":       "alidns",
		"ddns_id_alidns":      "LTAI-test",
		"ddns_secret_alidns":  sealedAli,
	})
	if !s.ddnsReady() {
		t.Fatalf("expected ddnsReady=true for real ddns_id_alidns + ddns_secret_alidns keys")
	}
}

func TestPasskeyAntiLockoutBlocksLegacyFalseSetting(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "pklegacy.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SetSetting("admin_password_hash", "dummy")
	_ = st.SetSetting("password_login_enabled", "false")
	_ = st.SavePasskeyCredentialWithName("cred-legacy", `{"id":"1"}`, "LegacyKey")
	list, _ := st.ListPasskeyMeta()
	s := &Server{Store: st}
	rec := authedJSONPost(t, s, "delete_passkey", map[string]any{"id": list[0].ID})
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 anti-lockout for legacy password_login_enabled='false', got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestSaveSpotTemplateAcceptsStringFallbackSpecs(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "spotstr.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SetSetting("admin_password_hash", "dummy")
	_ = st.SaveGroups([]app.AccountGroup{{GroupKey: "g1", AccessKeyID: "ak1", AccessKeySecret: "sk1", RegionID: "cn-hongkong", SiteType: "international", MaxTraffic: 200}})
	s := &Server{Store: st}
	rec := authedJSONPost(t, s, "save_spot_template", map[string]any{
		"groupKey":              "g1",
		"regionId":              "cn-hongkong",
		"instanceType":          "ecs.t6-c1m1.large",
		"fallbackInstanceTypes": "ecs.c6.large, ecs.g6.large",
		"imageId":               "img-debian12",
		"bandwidth":             100,
	})
	if rec.Code != 200 {
		t.Fatalf("expected string fallbackInstanceTypes accepted, got %d: %s", rec.Code, rec.Body.String())
	}
	tpls, _ := st.ListSpotTemplates()
	if len(tpls) != 1 || len(tpls[0].FallbackInstanceTypes) != 2 {
		t.Fatalf("expected 2 fallback specs parsed, got %#v", tpls)
	}
}

func TestInstanceMutatorsSerializeUnderActionMu(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "mutators.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SetSetting("admin_password_hash", "dummy")
	_ = st.UpsertAccount(app.Account{
		AccessKeyID: "ak", AccessKeySecret: "sk", GroupKey: "g1", RegionID: "cn-hongkong",
		InstanceID: "i-mut", InstanceStatus: "Running", PublicIPMode: "eip",
		EIPAllocationID: "eip-m1", EIPAddress: "198.51.100.40",
		SoftBreakerState: "sg_blocked", SoftBreakerMeta: `{"kind":"sg_blocked","securityGroupId":"sg-1"}`,
		SecurityGroupID: "sg-1",
	})
	accs, _ := st.LoadAccounts(false)
	accID := accs[0].ID

	stub := &featureStubCloud{}
	s := &Server{Store: st, Cloud: stub}

	// Verify each mutator blocks while ActionMu is held by another goroutine, and observes updated lock state once released.
	for _, tc := range []struct {
		action string
		body   map[string]any
	}{
		{"reboot_instance", map[string]any{"accountId": accID}},
		{"modify_bandwidth", map[string]any{"accountId": accID, "bandwidth": 50}},
		{"recover_soft_breaker", map[string]any{"accountId": accID}},
	} {
		t.Run(tc.action, func(t *testing.T) {
			_ = st.SetInstanceStatus(accID, "Running")
			st.ActionMu.Lock()
			done := make(chan *httptest.ResponseRecorder, 1)
			go func() {
				done <- authedJSONPost(t, s, tc.action, tc.body)
			}()
			select {
			case rec := <-done:
				st.ActionMu.Unlock()
				t.Fatalf("%s did not wait for ActionMu (returned %d immediately)", tc.action, rec.Code)
			case <-time.After(35 * time.Millisecond):
			}
			// Mutate state to Releasing while holding ActionMu, then release; mutator must see Releasing and reject with 409!
			_ = st.SetInstanceStatus(accID, "Releasing")
			st.ActionMu.Unlock()

			rec := <-done
			if rec.Code != http.StatusConflict {
				t.Fatalf("%s expected 409 after Releasing lock, got %d: %s", tc.action, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestInsightsCostPartsNeverSerializeAsNull(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "insights_parts.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SetSetting("admin_password_hash", "dummy")
	today := app.BillingNow(time.Now()).Format("2006-01-02")
	for i, rawDetails := range []string{"", "null", "not-json", "{}"} {
		_, err := st.DB.Exec(`INSERT INTO cost_days VALUES(?,?,?,?,?,?)`,
			today, fmt.Sprintf("owner-%d", i), "USD", 0.12, rawDetails, time.Now().Unix())
		if err != nil {
			t.Fatal(err)
		}
	}
	s := &Server{Store: st}
	rec := authedJSONGet(t, s, "get_insights")
	if rec.Code != http.StatusOK {
		t.Fatalf("insights failed: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), `"parts":null`) {
		t.Fatalf("insights serialized parts as null: %s", rec.Body.String())
	}
	var payload struct {
		Costs []struct {
			Owner string             `json:"owner"`
			Parts map[string]float64 `json:"parts"`
		} `json:"costs"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal insights: %v", err)
	}
	if len(payload.Costs) != 4 {
		t.Fatalf("expected 4 cost rows, got %d", len(payload.Costs))
	}
	for _, row := range payload.Costs {
		if row.Parts == nil {
			t.Fatalf("cost row %s had nil parts map", row.Owner)
		}
	}
}
