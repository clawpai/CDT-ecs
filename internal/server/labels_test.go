package server

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/store"
	_ "modernc.org/sqlite"
)

func newLabelTestServer(t *testing.T, handler http.HandlerFunc) (*Server, *http.Cookie, func()) {
	t.Helper()
	srv, cookie, cleanup := newV3TestServer(t, handler)
	if handler == nil {
		srv.Cloud = nil
	}
	return srv, cookie, cleanup
}

func doAPIGET(t *testing.T, srv *Server, cookie *http.Cookie, action string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api?action="+action, nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestLabelsSaveInstanceAndSurviveSync(t *testing.T) {
	srv, cookie, cleanup := newLabelTestServer(t, nil)
	defer cleanup()

	if err := srv.Store.SaveGroups([]app.AccountGroup{{
		GroupKey:        "grp-hk",
		AccessKeyID:     "LTAI5tLabelKey9876",
		AccessKeySecret: "SecretLabelKey1234",
		RegionID:        "cn-hongkong",
		SiteType:        "international",
		MaxTraffic:      200,
		Remark:          "香港国际号",
		ColorTag:        "violet",
		Note:            "主业务账号",
	}}); err != nil {
		t.Fatal(err)
	}
	if err := srv.Store.UpsertAccount(app.Account{
		AccessKeyID:     "LTAI5tLabelKey9876",
		AccessKeySecret: "SecretLabelKey1234",
		RegionID:        "cn-hongkong",
		SiteType:        "international",
		GroupKey:        "grp-hk",
		Remark:          "香港国际号",
		InstanceID:      "i-lbl001",
		InstanceName:    "aliyun-raw-name",
		InstanceStatus:  "Running",
		MaxTraffic:      200,
		LastSeenAt:      time.Now().Unix(),
	}); err != nil {
		t.Fatal(err)
	}
	accs, err := srv.Store.LoadAccounts(false)
	if err != nil || len(accs) != 1 {
		t.Fatalf("expected 1 account, got %d err=%v", len(accs), err)
	}
	id := accs[0].ID

	// Security hygiene: GET must be rejected (405) and missing CSRF rejected (403).
	if code, _ := doAPIGET(t, srv, cookie, "save_instance_label"); code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for GET save_instance_label, got %d", code)
	}
	noCSRFReq := httptest.NewRequest(http.MethodPost, "/api?action=save_instance_label", bytes.NewReader([]byte(`{"accountId":1}`)))
	noCSRFReq.AddCookie(cookie)
	noCSRFRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(noCSRFRec, noCSRFReq)
	if noCSRFRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without CSRF token, got %d", noCSRFRec.Code)
	}

	// Save custom labels locally (zero cloud permission needed).
	code, out := doAPIJSON(t, srv, cookie, "save_instance_label", map[string]any{
		"accountId":  id,
		"customName": "  香港主力网关  ",
		"customTags": []string{"主力", "HK", "hk", "CDN；回源"},
		"customNote": "绑定了主入口域名，谨慎停机",
		"colorTag":   "EMERALD",
	})
	if code != http.StatusOK || out["success"] != true {
		t.Fatalf("save_instance_label failed: %d %+v", code, out)
	}
	if out["cloudSynced"] != false {
		t.Fatalf("expected cloudSynced=false, got %v", out["cloudSynced"])
	}
	d := out["data"].(map[string]any)
	if d["customName"] != "香港主力网关" || d["displayName"] != "香港主力网关" || d["colorTag"] != "emerald" {
		t.Fatalf("unexpected label response data: %+v", d)
	}
	rawTags := d["customTags"].([]any)
	if len(rawTags) != 4 || rawTags[0] != "主力" || rawTags[1] != "HK" || rawTags[2] != "CDN" || rawTags[3] != "回源" {
		t.Fatalf("unexpected normalized tags: %+v", rawTags)
	}

	// Simulate cloud inventory reconciliation (SaveInventory) with empty AND conflicting label fields.
	if err := srv.Store.SaveInventory(app.Account{
		ID:              id,
		AccessKeyID:     "LTAI5tLabelKey9876",
		AccessKeySecret: "SecretLabelKey1234",
		RegionID:        "cn-hongkong",
		SiteType:        "international",
		GroupKey:        "grp-hk",
		Remark:          "香港国际号",
		InstanceID:      "i-lbl001",
		InstanceName:    "aliyun-cloud-updated",
		InstanceStatus:  "Running",
		MaxTraffic:      200,
		LastSeenAt:      time.Now().Unix() + 10,
		CustomName:      "should-not-overwrite",
		CustomTags:      "bad",
		CustomNote:      "bad",
		ColorTag:        "rose",
	}); err != nil {
		t.Fatal(err)
	}

	// Simulate monitor runtime observation (SaveObservation).
	if err := srv.Store.SaveObservation(app.Account{
		ID:                  id,
		AccessKeyID:         "LTAI5tLabelKey9876",
		RegionID:            "cn-hongkong",
		GroupKey:            "grp-hk",
		InstanceID:          "i-lbl001",
		TrafficUsed:         42.5,
		TrafficBillingMonth: app.BillingNow(time.Now()).Format("2006-01"),
		InstanceStatus:      "Running",
		HealthStatus:        "ok",
		CloudPresence:       "present",
		LastSeenAt:          time.Now().Unix() + 20,
		UpdatedAt:           time.Now().Unix() + 20,
	}); err != nil {
		t.Fatal(err)
	}

	reloaded, err := srv.Store.Account(id, false)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.CustomName != "香港主力网关" || reloaded.CustomTags != "主力,HK,CDN,回源" || reloaded.CustomNote != "绑定了主入口域名，谨慎停机" || reloaded.ColorTag != "emerald" {
		t.Fatalf("custom labels were overwritten by sync: %+v", reloaded)
	}
	if reloaded.InstanceName != "aliyun-cloud-updated" {
		t.Fatalf("expected cloud instanceName updated, got %q", reloaded.InstanceName)
	}
	if disp := accountDisplay(*reloaded); disp != "香港国际号 / 香港主力网关" {
		t.Fatalf("unexpected accountDisplay: %q", disp)
	}

	// Verify get_status exposes all instance & account metadata fields.
	stCode, stOut := doAPIGET(t, srv, cookie, "get_status")
	if stCode != http.StatusOK {
		t.Fatalf("get_status failed: %d", stCode)
	}
	items := stOut["data"].([]any)
	if len(items) != 1 {
		t.Fatalf("expected 1 item in get_status, got %d", len(items))
	}
	item := items[0].(map[string]any)
	if item["customName"] != "香港主力网关" || item["displayName"] != "香港主力网关" || item["colorTag"] != "emerald" || item["customNote"] != "绑定了主入口域名，谨慎停机" {
		t.Fatalf("missing custom fields in get_status: %+v", item)
	}
	if item["siteType"] != "international" || item["accountRemark"] != "香港国际号" || item["accountColor"] != "violet" || item["accountAkTail"] != "9876" {
		t.Fatalf("missing account metadata in get_status: %+v", item)
	}
	if tags, ok := item["customTags"].([]any); !ok || len(tags) != 4 {
		t.Fatalf("expected 4 customTags in get_status, got %+v", item["customTags"])
	}

	// Clearing fields via save_instance_label must work explicitly.
	code, out = doAPIJSON(t, srv, cookie, "save_instance_label", map[string]any{
		"accountId":  id,
		"customName": "",
		"customTags": "",
		"customNote": "",
		"colorTag":   "",
	})
	if code != http.StatusOK || out["success"] != true {
		t.Fatalf("clearing label failed: %d %+v", code, out)
	}
	reloaded, _ = srv.Store.Account(id, false)
	if reloaded.CustomName != "" || reloaded.CustomTags != "" || reloaded.CustomNote != "" || reloaded.ColorTag != "" {
		t.Fatalf("expected cleared labels, got %+v", reloaded)
	}
	if reloaded.DisplayName() != "aliyun-cloud-updated" {
		t.Fatalf("expected DisplayName fallback to InstanceName, got %q", reloaded.DisplayName())
	}
}

func TestLabelsSyncCloudNameFailureSuccessAndDryRun(t *testing.T) {
	failCloud := true
	cloudCalls := 0
	var lastCloudName string

	srv, cookie, cleanup := newV3TestServer(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("Action") == "" {
			_ = r.ParseForm()
			q = r.Form
		}
		if q.Get("Action") == "ModifyInstanceAttribute" {
			cloudCalls++
			lastCloudName = q.Get("InstanceName")
			if failCloud {
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"Code":"Forbidden.RAM","Message":"User not authorized to operate on ecs:ModifyInstanceAttribute"}`))
				return
			}
			_, _ = w.Write([]byte(`{"RequestId":"req-rename-ok"}`))
			return
		}
		_, _ = w.Write([]byte(`{"RequestId":"ok"}`))
	})
	defer cleanup()

	if err := srv.Store.UpsertAccount(app.Account{
		AccessKeyID:     "LTAI5tTestV3Key00",
		AccessKeySecret: "SecretV3TestKey00",
		RegionID:        "cn-hongkong",
		InstanceID:      "i-sync1",
		InstanceName:    "orig-cloud-name",
		InstanceStatus:  "Running",
	}); err != nil {
		t.Fatal(err)
	}
	accs, _ := srv.Store.LoadAccounts(false)
	id := accs[0].ID

	// 1. Cloud rename fails -> local alias STILL saved + cloudSynced=false + cloudWarning set.
	code, out := doAPIJSON(t, srv, cookie, "save_instance_label", map[string]any{
		"accountId":     id,
		"customName":    "node-hk-primary",
		"customTags":    "prod,gateway",
		"colorTag":      "sky",
		"syncCloudName": true,
	})
	if code != http.StatusOK || out["success"] != true {
		t.Fatalf("expected 200 even when cloud rename fails, got %d %+v", code, out)
	}
	if out["cloudSynced"] != false {
		t.Fatalf("expected cloudSynced=false, got %v", out["cloudSynced"])
	}
	warn, _ := out["cloudWarning"].(string)
	if !strings.Contains(warn, "面板别名已保存") || !strings.Contains(warn, "ModifyInstanceAttribute") {
		t.Fatalf("expected clear cloudWarning, got %q", warn)
	}
	acc, _ := srv.Store.Account(id, false)
	if acc.CustomName != "node-hk-primary" || acc.InstanceName != "orig-cloud-name" {
		t.Fatalf("expected local alias persisted and cloud instanceName unchanged, got %+v", acc)
	}
	if cloudCalls != 1 || lastCloudName != "node-hk-primary" {
		t.Fatalf("expected 1 cloud ModifyInstanceAttribute call, got %d (%q)", cloudCalls, lastCloudName)
	}

	// 2. Dry-Run mode -> saves local alias, skips cloud API, returns dry-run warning.
	_ = srv.Store.SetSetting("dry_run", "1")
	code, out = doAPIJSON(t, srv, cookie, "save_instance_label", map[string]any{
		"accountId":     id,
		"customName":    "node-hk-dryrun",
		"syncCloudName": true,
	})
	if code != http.StatusOK || out["success"] != true || out["cloudSynced"] != false {
		t.Fatalf("unexpected dry-run response: %d %+v", code, out)
	}
	if warn, _ := out["cloudWarning"].(string); !strings.Contains(warn, "模拟演练模式") {
		t.Fatalf("expected dry-run warning, got %q", warn)
	}
	if cloudCalls != 1 {
		t.Fatalf("expected no cloud call during dry_run, got %d", cloudCalls)
	}

	// 3. Cloud rename succeeds -> cloudSynced=true + local instanceName updated too.
	_ = srv.Store.SetSetting("dry_run", "0")
	failCloud = false
	code, out = doAPIJSON(t, srv, cookie, "save_instance_label", map[string]any{
		"accountId":     id,
		"customName":    "node-hk-synced",
		"syncCloudName": true,
	})
	if code != http.StatusOK || out["success"] != true || out["cloudSynced"] != true || out["cloudWarning"] != "" {
		t.Fatalf("expected cloud sync success, got %d %+v", code, out)
	}
	acc, _ = srv.Store.Account(id, false)
	if acc.CustomName != "node-hk-synced" || acc.InstanceName != "node-hk-synced" {
		t.Fatalf("expected both customName and instanceName updated, got %+v", acc)
	}
}

func TestLabelsBatchLabelInstances(t *testing.T) {
	srv, cookie, cleanup := newLabelTestServer(t, nil)
	defer cleanup()

	for _, iid := range []string{"i-b1", "i-b2", "i-b3"} {
		if err := srv.Store.UpsertAccount(app.Account{
			AccessKeyID: "AK-BATCH", AccessKeySecret: "SK-BATCH",
			RegionID: "cn-hongkong", GroupKey: "grp-batch",
			InstanceID: iid, InstanceName: iid, InstanceStatus: "Running",
		}); err != nil {
			t.Fatal(err)
		}
	}
	accs, _ := srv.Store.LoadAccounts(false)
	id1, id2, id3 := accs[0].ID, accs[1].ID, accs[2].ID

	// 1. set_tags on id1 & id2 (including duplicate ID to test deduplication).
	code, out := doAPIJSON(t, srv, cookie, "batch_label_instances", map[string]any{
		"accountIds": []int64{id1, id2, id1},
		"mode":       "set_tags",
		"tags":       []string{"主力", "hk"},
	})
	if code != http.StatusOK || out["success"] != true || int(out["updated"].(float64)) != 2 {
		t.Fatalf("batch set_tags failed: %d %+v", code, out)
	}
	a1, _ := srv.Store.Account(id1, false)
	a2, _ := srv.Store.Account(id2, false)
	a3, _ := srv.Store.Account(id3, false)
	if a1.CustomTags != "主力,hk" || a2.CustomTags != "主力,hk" || a3.CustomTags != "" {
		t.Fatalf("unexpected tags after set_tags: a1=%q a2=%q a3=%q", a1.CustomTags, a2.CustomTags, a3.CustomTags)
	}

	// 2. add_tags on id1 & id3 (comma-separated string, merges without case dup).
	code, out = doAPIJSON(t, srv, cookie, "batch_label_instances", map[string]any{
		"accountIds": []int64{id1, id3},
		"mode":       "add_tags",
		"tags":       "HK, 备用，测试",
	})
	if code != http.StatusOK || int(out["updated"].(float64)) != 2 {
		t.Fatalf("batch add_tags failed: %d %+v", code, out)
	}
	a1, _ = srv.Store.Account(id1, false)
	a3, _ = srv.Store.Account(id3, false)
	if a1.CustomTags != "主力,hk,备用,测试" || a3.CustomTags != "HK,备用,测试" {
		t.Fatalf("unexpected tags after add_tags: a1=%q a3=%q", a1.CustomTags, a3.CustomTags)
	}

	// 3. set_color on all 3.
	code, out = doAPIJSON(t, srv, cookie, "batch_label_instances", map[string]any{
		"accountIds": []int64{id1, id2, id3},
		"mode":       "set_color",
		"colorTag":   "amber",
	})
	if code != http.StatusOK || int(out["updated"].(float64)) != 3 {
		t.Fatalf("batch set_color failed: %d %+v", code, out)
	}
	for _, id := range []int64{id1, id2, id3} {
		a, _ := srv.Store.Account(id, false)
		if a.ColorTag != "amber" {
			t.Fatalf("expected colorTag=amber on %d, got %q", id, a.ColorTag)
		}
	}

	// 4. clear_tags on id1 & id2.
	code, out = doAPIJSON(t, srv, cookie, "batch_label_instances", map[string]any{
		"accountIds": []int64{id1, id2},
		"mode":       "clear_tags",
	})
	if code != http.StatusOK || int(out["updated"].(float64)) != 2 {
		t.Fatalf("batch clear_tags failed: %d %+v", code, out)
	}
	a1, _ = srv.Store.Account(id1, false)
	a2, _ = srv.Store.Account(id2, false)
	a3, _ = srv.Store.Account(id3, false)
	if a1.CustomTags != "" || a2.CustomTags != "" || a3.CustomTags != "HK,备用,测试" {
		t.Fatalf("unexpected tags after clear_tags: a1=%q a2=%q a3=%q", a1.CustomTags, a2.CustomTags, a3.CustomTags)
	}

	// 5. Validation checks: invalid mode & empty add_tags rejected.
	if code, _ := doAPIJSON(t, srv, cookie, "batch_label_instances", map[string]any{
		"accountIds": []int64{id1},
		"mode":       "drop_table",
	}); code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid mode, got %d", code)
	}
	if code, _ := doAPIJSON(t, srv, cookie, "batch_label_instances", map[string]any{
		"accountIds": []int64{id1},
		"mode":       "add_tags",
		"tags":       "",
	}); code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty add_tags, got %d", code)
	}
}

func TestLabelsSaveAccountGroupLabelAndConfigRoundTrip(t *testing.T) {
	srv, cookie, cleanup := newLabelTestServer(t, nil)
	defer cleanup()

	if err := srv.Store.SaveGroups([]app.AccountGroup{{
		GroupKey:        "grp-sg",
		AccessKeyID:     "LTAI5tSgKey1234",
		AccessKeySecret: "TopSecretValue999",
		RegionID:        "ap-southeast-1",
		SiteType:        "international",
		MaxTraffic:      200,
		Remark:          "旧备注",
	}}); err != nil {
		t.Fatal(err)
	}
	for _, iid := range []string{"i-sg-a", "i-sg-b"} {
		if err := srv.Store.UpsertAccount(app.Account{
			AccessKeyID:     "LTAI5tSgKey1234",
			AccessKeySecret: "TopSecretValue999",
			RegionID:        "ap-southeast-1",
			SiteType:        "international",
			GroupKey:        "grp-sg",
			Remark:          "旧备注",
			InstanceID:      iid,
			InstanceName:    iid,
			InstanceStatus:  "Running",
			MaxTraffic:      200,
		}); err != nil {
			t.Fatal(err)
		}
	}

	// Update group label via save_account_group_label.
	code, out := doAPIJSON(t, srv, cookie, "save_account_group_label", map[string]any{
		"groupKey": "grp-sg",
		"remark":   "新加坡主号A",
		"colorTag": "cyan",
		"note":     "到期自动续费卡尾号 8888",
	})
	if code != http.StatusOK || out["success"] != true {
		t.Fatalf("save_account_group_label failed: %d %+v", code, out)
	}
	gData := out["data"].(map[string]any)
	if gData["remark"] != "新加坡主号A" || gData["colorTag"] != "cyan" || gData["note"] != "到期自动续费卡尾号 8888" {
		t.Fatalf("unexpected group data: %+v", gData)
	}
	// Security check: plaintext AccessKeySecret must NEVER be leaked in response!
	if sec, _ := gData["AccessKeySecret"].(string); sec != "" {
		t.Fatalf("security leak: AccessKeySecret exposed in response: %q", sec)
	}

	// Verify child accounts immediately reflect new remark + get_status reflects accountRemark & accountColor.
	accs, _ := srv.Store.LoadAccounts(false)
	for _, a := range accs {
		if a.Remark != "新加坡主号A" {
			t.Fatalf("child account %s remark not propagated, got %q", a.InstanceID, a.Remark)
		}
	}
	stCode, stOut := doAPIGET(t, srv, cookie, "get_status")
	if stCode != http.StatusOK {
		t.Fatalf("get_status failed: %d", stCode)
	}
	for _, raw := range stOut["data"].([]any) {
		item := raw.(map[string]any)
		if item["accountRemark"] != "新加坡主号A" || item["accountColor"] != "cyan" || item["accountAkTail"] != "1234" {
			t.Fatalf("get_status did not reflect group label: %+v", item)
		}
	}

	// Verify get_config returns colorTag & note.
	cfgCode, cfgOut := doAPIGET(t, srv, cookie, "get_config")
	if cfgCode != http.StatusOK {
		t.Fatalf("get_config failed: %d", cfgCode)
	}
	cfgAccs := cfgOut["Accounts"].([]any)
	if len(cfgAccs) != 1 {
		t.Fatalf("expected 1 account group in get_config, got %d", len(cfgAccs))
	}
	cfgAcc := cfgAccs[0].(map[string]any)
	if cfgAcc["colorTag"] != "cyan" || cfgAcc["note"] != "到期自动续费卡尾号 8888" {
		t.Fatalf("get_config missing colorTag/note: %+v", cfgAcc)
	}

	// Legacy save_config payload omitting colorTag & note MUST NOT silently wipe them!
	code, out = doAPIJSON(t, srv, cookie, "save_config", map[string]any{
		"save_scope": "accounts",
		"Accounts": []map[string]any{{
			"groupKey":        "grp-sg",
			"AccessKeyId":     "LTAI5tSgKey1234",
			"AccessKeySecret": "********",
			"regionId":        "ap-southeast-1",
			"siteType":        "international",
			"maxTraffic":      200,
			"remark":          "新加坡主号A",
		}},
	})
	if code != http.StatusOK || out["success"] != true {
		t.Fatalf("legacy save_config failed: %d %+v", code, out)
	}
	groups, _ := srv.Store.LoadGroups()
	if len(groups) != 1 || groups[0].ColorTag != "cyan" || groups[0].Note != "到期自动续费卡尾号 8888" {
		t.Fatalf("legacy save_config wiped colorTag/note: %+v", groups)
	}
	if groups[0].AccessKeySecret != "TopSecretValue999" {
		t.Fatalf("group secret was lost during label update / save_config round-trip")
	}

	// Explicit empty colorTag/note in save_config clears them cleanly.
	code, out = doAPIJSON(t, srv, cookie, "save_config", map[string]any{
		"save_scope": "accounts",
		"Accounts": []map[string]any{{
			"groupKey":        "grp-sg",
			"AccessKeyId":     "LTAI5tSgKey1234",
			"AccessKeySecret": "********",
			"regionId":        "ap-southeast-1",
			"siteType":        "international",
			"maxTraffic":      200,
			"remark":          "新加坡主号A",
			"colorTag":        "",
			"note":            "",
		}},
	})
	if code != http.StatusOK || out["success"] != true {
		t.Fatalf("explicit clear save_config failed: %d %+v", code, out)
	}
	groups, _ = srv.Store.LoadGroups()
	if groups[0].ColorTag != "" || groups[0].Note != "" {
		t.Fatalf("expected colorTag/note cleared on explicit empty fields, got %+v", groups[0])
	}
}

func TestLabelsDNSRecordNoteAndTargetDisplayName(t *testing.T) {
	srv, cookie, cleanup := newLabelTestServer(t, nil)
	defer cleanup()

	if err := srv.Store.UpsertAccount(app.Account{
		AccessKeyID: "AK-DNS", AccessKeySecret: "SK-DNS",
		RegionID: "cn-hongkong", GroupKey: "grp-dns",
		Remark: "国际号A", InstanceID: "i-dns1", InstanceName: "raw-ecs-dns",
		CustomName: "香港出口机", InstanceStatus: "Running",
	}); err != nil {
		t.Fatal(err)
	}
	accs, _ := srv.Store.LoadAccounts(false)
	accID := accs[0].ID

	// Save DNS record with note bound to the labeled account.
	longNote := strings.Repeat("备", 150)
	code, out := doAPIJSON(t, srv, cookie, "save_dns_record", map[string]any{
		"record":     "hk1.example.com",
		"targetKind": "account",
		"targetId":   accID,
		"ttl":        120,
		"note":       longNote,
	})
	if code != http.StatusOK || out["success"] != true {
		t.Fatalf("save_dns_record failed: %d %+v", code, out)
	}
	recData := out["data"].(map[string]any)
	recID := int64(recData["id"].(float64))
	if gotNote := recData["note"].(string); len([]rune(gotNote)) != 120 {
		t.Fatalf("expected DNS note truncated to 120 runes, got %d", len([]rune(gotNote)))
	}
	if recData["targetName"] != "[国际号A] 香港出口机" {
		t.Fatalf("expected targetName '[国际号A] 香港出口机', got %q", recData["targetName"])
	}

	// Update with concise note and confirm get_dns_records returns it.
	code, out = doAPIJSON(t, srv, cookie, "save_dns_record", map[string]any{
		"id":         recID,
		"record":     "hk1.example.com",
		"targetKind": "account",
		"targetId":   accID,
		"ttl":        120,
		"note":       "主力直连域名",
	})
	if code != http.StatusOK || out["success"] != true {
		t.Fatalf("update dns record failed: %d %+v", code, out)
	}
	listCode, listOut := doAPIGET(t, srv, cookie, "get_dns_records")
	if listCode != http.StatusOK {
		t.Fatalf("get_dns_records failed: %d", listCode)
	}
	list := listOut["data"].([]any)
	if len(list) != 1 {
		t.Fatalf("expected 1 dns record, got %d", len(list))
	}
	item := list[0].(map[string]any)
	if item["note"] != "主力直连域名" || item["targetName"] != "[国际号A] 香港出口机" {
		t.Fatalf("unexpected get_dns_records item: %+v", item)
	}

	// Legacy update omitting "note" key preserves existing note.
	code, out = doAPIJSON(t, srv, cookie, "save_dns_record", map[string]any{
		"id":         recID,
		"record":     "hk1.example.com",
		"targetKind": "account",
		"targetId":   accID,
		"ttl":        300,
	})
	if code != http.StatusOK || out["data"].(map[string]any)["note"] != "主力直连域名" {
		t.Fatalf("expected omitted note preserved on update, got %d %+v", code, out)
	}
}

func TestLabelsBackwardCompatibleMigration(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "data.sqlite")

	// Create an older schema DB lacking custom_name/custom_tags/custom_note/color_tag and dns_records.note.
	rawDB, err := sql.Open("sqlite", "file:"+dbPath)
	if err != nil {
		t.Fatal(err)
	}
	legacyDDL := []string{
		`CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT)`,
		`CREATE TABLE accounts (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			access_key_id TEXT, access_key_secret TEXT,
			region_id TEXT, instance_id TEXT, max_traffic REAL DEFAULT 200,
			traffic_used REAL DEFAULT 0, instance_status TEXT DEFAULT 'Running',
			updated_at INTEGER DEFAULT 0, last_keep_alive_at INTEGER DEFAULT 0,
			remark TEXT DEFAULT '', group_key TEXT DEFAULT '', instance_name TEXT DEFAULT '',
			is_deleted INTEGER DEFAULT 0
		)`,
		`CREATE TABLE dns_records (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			record TEXT UNIQUE NOT NULL, target_kind TEXT DEFAULT '', target_id INTEGER DEFAULT 0,
			proxied INTEGER DEFAULT 0, ttl INTEGER DEFAULT 120,
			last_ip TEXT DEFAULT '', last_status TEXT DEFAULT '', last_error TEXT DEFAULT '',
			last_at INTEGER DEFAULT 0, sort_order INTEGER DEFAULT 0,
			created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL
		)`,
		`INSERT INTO accounts(access_key_id,access_key_secret,region_id,instance_id,remark,group_key,instance_name) VALUES('AK-OLD','SK-OLD','cn-hongkong','i-legacy1','旧账号','grp-old','legacy-box')`,
		`INSERT INTO dns_records(record,target_kind,target_id,proxied,ttl,created_at,updated_at) VALUES('old.example.com','account',1,0,120,1700000000,1700000000)`,
	}
	for _, stmt := range legacyDDL {
		if _, err := rawDB.Exec(stmt); err != nil {
			rawDB.Close()
			t.Fatalf("legacy setup failed on %q: %v", stmt, err)
		}
	}
	_ = rawDB.Close()

	// Open via store.Open -> additive migrations must succeed cleanly without losing legacy rows.
	st, err := store.Open(dir)
	if err != nil {
		t.Fatalf("store.Open on legacy schema failed: %v", err)
	}
	defer st.Close()

	accs, err := st.LoadAccounts(false)
	if err != nil || len(accs) != 1 {
		t.Fatalf("expected 1 migrated account, got %d err=%v", len(accs), err)
	}
	if accs[0].InstanceID != "i-legacy1" || accs[0].CustomName != "" || accs[0].ColorTag != "" {
		t.Fatalf("unexpected migrated account: %+v", accs[0])
	}
	if err := st.UpdateInstanceLabel(accs[0].ID, "迁移后新别名", "legacy,prod", "兼容旧库", "emerald"); err != nil {
		t.Fatalf("UpdateInstanceLabel failed on migrated DB: %v", err)
	}
	updatedAcc, err := st.Account(accs[0].ID, false)
	if err != nil || updatedAcc.CustomName != "迁移后新别名" || updatedAcc.ColorTag != "emerald" {
		t.Fatalf("unexpected updated migrated account: %+v err=%v", updatedAcc, err)
	}

	recs, err := st.ListDNSRecords()
	if err != nil || len(recs) != 1 {
		t.Fatalf("expected 1 migrated DNS record, got %d err=%v", len(recs), err)
	}
	if recs[0].Note != "" || recs[0].TargetName != "[旧账号] 迁移后新别名" {
		t.Fatalf("unexpected migrated DNS record: %+v", recs[0])
	}
	recs[0].Note = "已补充备注"
	savedRec, err := st.SaveDNSRecord(recs[0])
	if err != nil || savedRec.Note != "已补充备注" {
		t.Fatalf("SaveDNSRecord failed on migrated DB: %+v err=%v", savedRec, err)
	}
}

func TestLabelsPartialUpdatePreservesOmittedFields(t *testing.T) {
	srv, cookie, cleanup := newLabelTestServer(t, nil)
	defer cleanup()

	if err := srv.Store.SaveGroups([]app.AccountGroup{{
		GroupKey:        "grp-partial",
		AccessKeyID:     "LTAI5tPartialKey1",
		AccessKeySecret: "SecretPartialKey1",
		RegionID:        "cn-hongkong",
		SiteType:        "international",
		MaxTraffic:      200,
		Remark:          "初始账号名",
		ColorTag:        "emerald",
		Note:            "初始账号备注",
	}}); err != nil {
		t.Fatal(err)
	}
	if err := srv.Store.UpsertAccount(app.Account{
		AccessKeyID:     "LTAI5tPartialKey1",
		AccessKeySecret: "SecretPartialKey1",
		RegionID:        "cn-hongkong",
		SiteType:        "international",
		GroupKey:        "grp-partial",
		Remark:          "初始账号名",
		InstanceID:      "i-part1",
		InstanceName:    "raw-part-1",
		InstanceStatus:  "Running",
		MaxTraffic:      200,
	}); err != nil {
		t.Fatal(err)
	}
	accs, err := srv.Store.LoadAccounts(false)
	if err != nil || len(accs) != 1 {
		t.Fatalf("expected 1 account, got %d err=%v", len(accs), err)
	}
	accID := accs[0].ID

	// 1. Populate all 4 instance label fields.
	code, out := doAPIJSON(t, srv, cookie, "save_instance_label", map[string]any{
		"accountId":  accID,
		"customName": "香港主力机",
		"customTags": []string{"主力", "生产"},
		"customNote": "核心入口，谨慎操作",
		"colorTag":   "sky",
	})
	if code != http.StatusOK || out["success"] != true {
		t.Fatalf("initial save_instance_label failed: %d %+v", code, out)
	}

	// Partial update with ONLY customName -> customTags, customNote, colorTag MUST be preserved!
	code, out = doAPIJSON(t, srv, cookie, "save_instance_label", map[string]any{
		"accountId":  accID,
		"customName": "香港主力机-重命名",
	})
	if code != http.StatusOK || out["success"] != true {
		t.Fatalf("partial customName update failed: %d %+v", code, out)
	}
	acc, _ := srv.Store.Account(accID, false)
	if acc.CustomName != "香港主力机-重命名" || acc.CustomTags != "主力,生产" || acc.CustomNote != "核心入口，谨慎操作" || acc.ColorTag != "sky" {
		t.Fatalf("omitted instance label fields were wiped: %+v", acc)
	}

	// Partial update with ONLY colorTag -> customName, customTags, customNote preserved!
	code, out = doAPIJSON(t, srv, cookie, "save_instance_label", map[string]any{
		"accountId": accID,
		"colorTag":  "amber",
	})
	if code != http.StatusOK || out["success"] != true {
		t.Fatalf("partial colorTag update failed: %d %+v", code, out)
	}
	acc, _ = srv.Store.Account(accID, false)
	if acc.CustomName != "香港主力机-重命名" || acc.CustomTags != "主力,生产" || acc.CustomNote != "核心入口，谨慎操作" || acc.ColorTag != "amber" {
		t.Fatalf("omitted instance label fields were wiped on colorTag update: %+v", acc)
	}

	// Explicit empty values MUST still clear targeted fields while preserving omitted ones.
	code, out = doAPIJSON(t, srv, cookie, "save_instance_label", map[string]any{
		"accountId":  accID,
		"customTags": []string{},
		"customNote": "",
	})
	if code != http.StatusOK || out["success"] != true {
		t.Fatalf("explicit clear update failed: %d %+v", code, out)
	}
	acc, _ = srv.Store.Account(accID, false)
	if acc.CustomName != "香港主力机-重命名" || acc.ColorTag != "amber" || acc.CustomTags != "" || acc.CustomNote != "" {
		t.Fatalf("explicit clear / omission behavior broken: %+v", acc)
	}

	// 2. Partial update for save_account_group_label: ONLY remark -> colorTag & note preserved!
	code, out = doAPIJSON(t, srv, cookie, "save_account_group_label", map[string]any{
		"groupKey": "grp-partial",
		"remark":   "更新后账号名",
	})
	if code != http.StatusOK || out["success"] != true {
		t.Fatalf("partial save_account_group_label remark failed: %d %+v", code, out)
	}
	groups, _ := srv.Store.LoadGroups()
	if len(groups) != 1 || groups[0].Remark != "更新后账号名" || groups[0].ColorTag != "emerald" || groups[0].Note != "初始账号备注" {
		t.Fatalf("omitted group label fields were wiped on remark update: %+v", groups)
	}

	// Partial update with ONLY note -> remark & colorTag preserved!
	code, out = doAPIJSON(t, srv, cookie, "save_account_group_label", map[string]any{
		"groupKey": "grp-partial",
		"note":     "更新后账号备注",
	})
	if code != http.StatusOK || out["success"] != true {
		t.Fatalf("partial save_account_group_label note failed: %d %+v", code, out)
	}
	groups, _ = srv.Store.LoadGroups()
	if groups[0].Remark != "更新后账号名" || groups[0].ColorTag != "emerald" || groups[0].Note != "更新后账号备注" {
		t.Fatalf("omitted group label fields were wiped on note update: %+v", groups[0])
	}

	// Explicit empty colorTag clears colorTag while keeping omitted remark & note!
	code, out = doAPIJSON(t, srv, cookie, "save_account_group_label", map[string]any{
		"groupKey": "grp-partial",
		"colorTag": "",
	})
	if code != http.StatusOK || out["success"] != true {
		t.Fatalf("explicit clear group colorTag failed: %d %+v", code, out)
	}
	groups, _ = srv.Store.LoadGroups()
	if groups[0].Remark != "更新后账号名" || groups[0].ColorTag != "" || groups[0].Note != "更新后账号备注" {
		t.Fatalf("explicit clear / omission behavior broken for group label: %+v", groups[0])
	}
}
