package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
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

func newV4TestServer(t *testing.T, handler http.HandlerFunc) (*Server, *http.Cookie, func()) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetAdminPassword("TestPassV4!123"); err != nil {
		t.Fatal(err)
	}
	var ts *httptest.Server
	var svc *cloud.Service
	if handler != nil {
		ts = httptest.NewServer(handler)
		svc = cloud.NewRPCService("LTAI5tTestV4Key99", "SecretV4TestKey99", "cn-hongkong")
		for _, cli := range []*cloud.RPCClient{svc.ECS, svc.VPC, svc.EIP, svc.CMS, svc.CDT, svc.BSS, svc.RAM} {
			if cli != nil {
				cli.Endpoint = ts.URL + "/"
				cli.HTTPClient = ts.Client()
			}
		}
		svc.SWASEndpoint = ts.URL + "/"
	}
	srv := New(st, dir, "", "setup-v4", svc)
	if err := st.CreateSession("test-sess-v4", "test-csrf-v4", time.Hour); err != nil {
		t.Fatal(err)
	}
	cookie := &http.Cookie{Name: "ecs_session", Value: "test-sess-v4"}
	cleanup := func() {
		if ts != nil {
			ts.Close()
		}
		_ = st.Close()
	}
	return srv, cookie, cleanup
}

func doV4POST(t *testing.T, srv *Server, cookie *http.Cookie, action string, payload map[string]any) (int, map[string]any, *httptest.ResponseRecorder) {
	t.Helper()
	raw, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/index.php?action="+action, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
		req.Header.Set("X-CSRF-Token", "test-csrf-v4")
	}
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out, rec
}

func doV4GET(t *testing.T, srv *Server, cookie *http.Cookie, path string) (int, map[string]any, *httptest.ResponseRecorder) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out, rec
}

func parseMockRPC(r *http.Request) map[string]string {
	_ = r.ParseForm()
	vals := r.URL.Query()
	if r.Method == http.MethodPost && len(r.PostForm) > 0 {
		vals = r.PostForm
	}
	out := make(map[string]string, len(vals))
	for k, v := range vals {
		if len(v) > 0 {
			out[k] = v[0]
		}
	}
	return out
}

func seedV4GroupAndAccount(t *testing.T, st *store.Store) (app.AccountGroup, app.Account) {
	t.Helper()
	if err := st.SaveGroups([]app.AccountGroup{{
		AccessKeyID:     "LTAI5tTestV4Key99",
		AccessKeySecret: "SecretV4TestKey99",
		RegionID:        "cn-hongkong",
		SiteType:        "international",
		MaxTraffic:      200,
		Remark:          "HK-Main",
	}}); err != nil {
		t.Fatal(err)
	}
	groups, err := st.LoadGroups()
	if err != nil || len(groups) == 0 {
		t.Fatalf("LoadGroups: %v", err)
	}
	g := groups[0]
	if err := st.UpsertAccount(app.Account{
		AccessKeyID:        g.AccessKeyID,
		AccessKeySecret:    g.AccessKeySecret,
		RegionID:           g.RegionID,
		SiteType:           g.SiteType,
		GroupKey:           g.GroupKey,
		InstanceID:         "i-v4-inst-001",
		InstanceName:       "v4-hk-node",
		InstanceStatus:     "Running",
		InstanceType:       "ecs.e-c1m1.large",
		MaxTraffic:         200,
		PublicIP:           "203.0.113.44",
		PublicIPv6:         "2408:4001:100::44",
		InternetChargeType: "PayByTraffic",
		TrafficResetDay:    1,
		CloudPresence:      "present",
		Remark:             g.Remark,
	}); err != nil {
		t.Fatal(err)
	}
	accs, err := st.LoadAccounts(false)
	if err != nil || len(accs) == 0 {
		t.Fatalf("LoadAccounts: %v", err)
	}
	return g, accs[0]
}

func TestV4AuthMethodAndCSRFParity(t *testing.T) {
	srv, cookie, cleanup := newV4TestServer(t, nil)
	defer cleanup()

	readActions := []string{
		"get_cdt_diagnostics",
		"list_swas_instances",
		"list_swas_firewall",
		"list_instance_disks",
		"list_key_pairs",
		"list_self_images",
		"list_stock_watches",
		"generate_ram_policy",
		"export_diagnostics",
	}
	for _, act := range readActions {
		code, _, _ := doV4GET(t, srv, nil, "/index.php?action="+act)
		if code != http.StatusForbidden {
			t.Fatalf("unauthenticated GET %s = %d, want 403", act, code)
		}
		if srv.mutating(act) {
			t.Fatalf("read action %s must not be marked mutating", act)
		}
	}

	mutatingActions := []string{
		"open_cdt_service",
		"sync_swas_instances",
		"control_swas_instance",
		"save_swas_guard",
		"add_swas_firewall",
		"delete_swas_firewall",
		"modify_instance_spec",
		"resize_instance_disk",
		"create_key_pair",
		"import_key_pair",
		"attach_key_pair",
		"detach_key_pair",
		"create_custom_image",
		"copy_custom_image",
		"delete_custom_image",
		"save_account_v4_policy",
		"save_stock_watch",
		"delete_stock_watch",
		"check_stock_watch_now",
		"audit_ram_access_keys",
		"batch_import_accounts",
	}
	for _, act := range mutatingActions {
		if !srv.mutating(act) {
			t.Fatalf("write action %s must be registered in mutating()", act)
		}
		// 1. Unauthenticated POST -> 403
		code, _, _ := doV4POST(t, srv, nil, act, map[string]any{})
		if code != http.StatusForbidden {
			t.Fatalf("unauthenticated POST %s = %d, want 403", act, code)
		}
		// 2. Authenticated GET -> 405
		code, _, _ = doV4GET(t, srv, cookie, "/index.php?action="+act)
		if code != http.StatusMethodNotAllowed {
			t.Fatalf("authenticated GET %s = %d, want 405", act, code)
		}
		// 3. Authenticated POST missing X-CSRF-Token -> 403
		reqNoCSRF := httptest.NewRequest(http.MethodPost, "/index.php?action="+act, strings.NewReader(`{}`))
		reqNoCSRF.AddCookie(cookie)
		recNoCSRF := httptest.NewRecorder()
		srv.Handler().ServeHTTP(recNoCSRF, reqNoCSRF)
		if recNoCSRF.Code != http.StatusForbidden {
			t.Fatalf("POST %s without CSRF = %d, want 403", act, recNoCSRF.Code)
		}
		// 4. Authenticated POST with bad Origin -> 403
		reqOrigin := httptest.NewRequest(http.MethodPost, "http://panel.local/index.php?action="+act, strings.NewReader(`{}`))
		reqOrigin.AddCookie(cookie)
		reqOrigin.Header.Set("X-CSRF-Token", "test-csrf-v4")
		reqOrigin.Header.Set("Origin", "https://evil.attacker")
		recOrigin := httptest.NewRecorder()
		srv.Handler().ServeHTTP(recOrigin, reqOrigin)
		if recOrigin.Code != http.StatusForbidden {
			t.Fatalf("POST %s with evil Origin = %d, want 403", act, recOrigin.Code)
		}
	}
}

func TestV4StatusExposureDualStackDNSAndCostGuardInsights(t *testing.T) {
	srv, cookie, cleanup := newV4TestServer(t, nil)
	defer cleanup()
	_, acc := seedV4GroupAndAccount(t, srv.Store)

	if err := srv.Store.UpdateAccountNetworkMeta(acc.ID, "2408:4001:100::44", "PayByTraffic"); err != nil {
		t.Fatal(err)
	}
	if err := srv.Store.UpdateAccountResetDay(acc.ID, 15); err != nil {
		t.Fatal(err)
	}
	if err := srv.Store.UpdateAccountBwSchedule(acc.ID, true, "01:00", "07:30", 10, 100); err != nil {
		t.Fatal(err)
	}
	if err := srv.Store.SetAccountBwScheduleActive(acc.ID, true); err != nil {
		t.Fatal(err)
	}

	// 1. get_status exposes all v4 fields.
	code, statusOut, _ := doV4GET(t, srv, cookie, "/index.php?action=get_status")
	if code != http.StatusOK {
		t.Fatalf("get_status = %d %+v", code, statusOut)
	}
	rows := statusOut["data"].([]any)
	if len(rows) != 1 {
		t.Fatalf("expected 1 status row, got %d", len(rows))
	}
	row := rows[0].(map[string]any)
	if row["publicIpv6"] != "2408:4001:100::44" ||
		row["internetChargeType"] != "PayByTraffic" ||
		row["trafficResetDay"] != float64(15) ||
		row["bwScheduleEnabled"] != true ||
		row["bwScheduleLowStart"] != "01:00" ||
		row["bwScheduleLowEnd"] != "07:30" ||
		row["bwScheduleLowMbps"] != float64(10) ||
		row["bwScheduleNormalMbps"] != float64(100) ||
		row["bwScheduleActive"] != true {
		t.Fatalf("missing or wrong v4 status fields: %+v", row)
	}

	// 2. Dual-stack DNS save & verify ("A", "AAAA", "BOTH").
	code, _, _ = doV4POST(t, srv, cookie, "save_dns_record", map[string]any{
		"record":     "dual.example.com",
		"recordType": "CNAME",
	})
	if code != http.StatusBadRequest {
		t.Fatalf("invalid DNS recordType CNAME = %d, want 400", code)
	}

	code, saveDNS, _ := doV4POST(t, srv, cookie, "save_dns_record", map[string]any{
		"record":     "dual.example.com",
		"recordType": "both",
	})
	if code != http.StatusOK {
		t.Fatalf("save_dns_record BOTH failed: %d %+v", code, saveDNS)
	}
	recMap := saveDNS["data"].(map[string]any)
	recID := int64(recMap["id"].(float64))
	if recMap["recordType"] != "BOTH" {
		t.Fatalf("expected normalized BOTH, got %v", recMap["recordType"])
	}
	if err := srv.Store.UpdateDNSRecordSyncDual(recID, "203.0.113.44", "2408:4001:100::44", "ok", "", time.Now().Unix(), true); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var verifyCalls []string
	srv.verifyDNSFunc = func(ctx context.Context, fqdn, recordType string, expectedIPs []string, proxied bool) (*notify.DoHVerifyResult, error) {
		mu.Lock()
		verifyCalls = append(verifyCalls, fmt.Sprintf("%s:%s:%s", fqdn, recordType, strings.Join(expectedIPs, ",")))
		mu.Unlock()
		return &notify.DoHVerifyResult{
			Record:      fqdn,
			RecordType:  recordType,
			ExpectedIPs: expectedIPs,
			Proxied:     proxied,
			Propagated:  true,
			Summary:     "ok-" + recordType,
			CheckedAt:   time.Now().Unix(),
			Resolvers:   []notify.DoHResolverReport{{Name: "mock", Matched: true, ResolvedIPs: expectedIPs}},
		}, nil
	}

	code, vBoth, _ := doV4POST(t, srv, cookie, "verify_dns_record", map[string]any{"id": recID})
	if code != http.StatusOK {
		t.Fatalf("verify_dns_record BOTH = %d %+v", code, vBoth)
	}
	vData := vBoth["data"].(map[string]any)
	if vData["recordType"] != "BOTH" || vData["propagated"] != true || vData["a"] == nil || vData["aaaa"] == nil {
		t.Fatalf("unexpected BOTH verify response: %+v", vData)
	}
	if len(verifyCalls) != 2 || verifyCalls[0] != "dual.example.com:A:203.0.113.44" || verifyCalls[1] != "dual.example.com:AAAA:2408:4001:100::44" {
		t.Fatalf("unexpected verify calls for BOTH: %v", verifyCalls)
	}

	// Verify explicit AAAA record.
	verifyCalls = nil
	code, vAAAA, _ := doV4POST(t, srv, cookie, "verify_dns_record", map[string]any{
		"id":         recID,
		"recordType": "AAAA",
	})
	if code != http.StatusOK || len(verifyCalls) != 1 || verifyCalls[0] != "dual.example.com:AAAA:2408:4001:100::44" {
		t.Fatalf("verify_dns_record AAAA failed: code=%d calls=%v out=%+v", code, verifyCalls, vAAAA)
	}

	// 3. Insights cost_guard_* defaults & validation.
	code, insOut, _ := doV4GET(t, srv, cookie, "/index.php?action=get_insights")
	if code != http.StatusOK {
		t.Fatalf("get_insights = %d", code)
	}
	opts := insOut["options"].(map[string]any)
	if _, ok := opts["cost_guard_action"]; !ok || opts["cost_guard_daily_usd"] != "0" || opts["cost_guard_daily_cny"] != "0" {
		t.Fatalf("missing cost_guard defaults in get_insights: %+v", opts)
	}

	for _, bad := range []map[string]any{
		{"cost_guard_action": "nuke_everything"},
		{"cost_guard_daily_usd": "-5"},
		{"cost_guard_daily_cny": "NaN"},
		{"cost_guard_daily_usd": "not-a-number"},
	} {
		c, _, _ := doV4POST(t, srv, cookie, "save_insights", bad)
		if c != http.StatusBadRequest {
			t.Fatalf("expected 400 for invalid cost_guard %+v, got %d", bad, c)
		}
	}
	for _, action := range []string{"", "notify_only", "throttle_5m", "stop_charging"} {
		c, out, _ := doV4POST(t, srv, cookie, "save_insights", map[string]any{
			"cost_guard_action":    action,
			"cost_guard_daily_usd": "12.5",
			"cost_guard_daily_cny": "88",
		})
		if c != http.StatusOK || out["success"] != true {
			t.Fatalf("save_insights action=%q failed: %d %+v", action, c, out)
		}
	}
	if srv.Store.GetSetting("cost_guard_action", "") != "stop_charging" ||
		srv.Store.GetSetting("cost_guard_daily_usd", "") != "12.5" ||
		srv.Store.GetSetting("cost_guard_daily_cny", "") != "88" {
		t.Fatalf("cost_guard settings not persisted")
	}
}

func TestV4CDTDiagnosticsCacheRefreshAndOpenService(t *testing.T) {
	var statusCalls, openCalls atomic.Int32
	var inactive atomic.Bool
	srv, cookie, cleanup := newV4TestServer(t, func(w http.ResponseWriter, r *http.Request) {
		p := parseMockRPC(r)
		w.Header().Set("Content-Type", "application/json")
		switch p["Action"] {
		case "GetCdtServiceStatus":
			statusCalls.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{"Enabled": !inactive.Load() || openCalls.Load() > 0})
		case "GetCdtCbServiceStatus":
			_ = json.NewEncoder(w).Encode(map[string]any{"Enabled": false})
		case "ListCdtInternetTraffic":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"TrafficDetails": []any{
					map[string]any{
						"BusinessRegionId": "cn-hongkong",
						"Traffic":          int64(15 * 1024 * 1024 * 1024),
						"ProductTrafficDetails": []any{
							map[string]any{"Product": "ecs", "Traffic": int64(15 * 1024 * 1024 * 1024)},
						},
					},
				},
			})
		case "OpenCdtService":
			openCalls.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{"OrderId": int64(987654321)})
		default:
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{"Code": "UnsupportedAction"})
		}
	})
	defer cleanup()
	g, _ := seedV4GroupAndAccount(t, srv.Store)

	// 1. Seed cache -> non-refresh read returns cache WITHOUT cloud call.
	ownerKey := srv.ownerKeyForGroup(g)
	fresh := time.Now().Unix()
	if err := srv.Store.SaveCDTStatusCache(app.CDTStatusCache{
		OwnerKey:           ownerKey,
		Enabled:            true,
		CrossBorderEnabled: true,
		RegionsJSON:        `[{"regionId":"ap-southeast-1","trafficGb":3.5,"overseas":true}]`,
		CheckedAt:          fresh, StatusKnown: true, RegionsAt: fresh,
	}); err != nil {
		t.Fatal(err)
	}
	code, out, _ := doV4GET(t, srv, cookie, "/index.php?action=get_cdt_diagnostics")
	if code != http.StatusOK || statusCalls.Load() != 0 {
		t.Fatalf("expected cached CDT response without RPC, code=%d calls=%d out=%+v", code, statusCalls.Load(), out)
	}
	items := out["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["checkedAt"] != float64(fresh) {
		t.Fatalf("unexpected cached item: %+v", items)
	}

	// 2. Refresh=1 calls cloud live & updates cache.
	code, out, _ = doV4GET(t, srv, cookie, "/index.php?action=get_cdt_diagnostics&refresh=1&groupKey="+g.GroupKey)
	if code != http.StatusOK || statusCalls.Load() != 1 {
		t.Fatalf("expected live CDT refresh, code=%d calls=%d out=%+v", code, statusCalls.Load(), out)
	}
	item := out["items"].([]any)[0].(map[string]any)
	if item["enabled"] != true || item["crossBorderKnown"] != true || item["crossBorderEnabled"] != false {
		t.Fatalf("unexpected live CDT status: %+v", item)
	}
	regions := item["regions"].([]any)
	if len(regions) != 1 || regions[0].(map[string]any)["regionId"] != "cn-hongkong" || regions[0].(map[string]any)["trafficGb"] != float64(15) {
		t.Fatalf("unexpected regions breakdown: %+v", regions)
	}

	// 3. open_cdt_service blocked under dry_run=1, succeeds when dry_run=0.
	_ = srv.Store.SetSetting("dry_run", "1")
	code, _, _ = doV4POST(t, srv, cookie, "open_cdt_service", map[string]any{"groupKey": g.GroupKey})
	if code != http.StatusConflict || openCalls.Load() != 0 {
		t.Fatalf("expected 409 under dry_run, got %d calls=%d", code, openCalls.Load())
	}
	_ = srv.Store.SetSetting("dry_run", "0")
	if status, _, _ := doV4POST(t, srv, cookie, "open_cdt_service", map[string]any{"groupKey": g.GroupKey}); status != 409 || openCalls.Load() != 0 {
		t.Fatal("repeated activation despite already enabled service")
	}
	inactive.Store(true)
	code, openOut, _ := doV4POST(t, srv, cookie, "open_cdt_service", map[string]any{"groupKey": g.GroupKey})
	if code != http.StatusOK || openOut["pending"] != false || openOut["orderId"] != "987654321" || openCalls.Load() != 1 {
		t.Fatalf("open_cdt_service failed: code=%d out=%+v calls=%d", code, openOut, openCalls.Load())
	}
}

func TestV4SWASLifecycleGuardAndFirewall(t *testing.T) {
	var sawOp, sawDelRule string
	var sawCreateCIDR bool
	srv, cookie, cleanup := newV4TestServer(t, func(w http.ResponseWriter, r *http.Request) {
		p := parseMockRPC(r)
		w.Header().Set("Content-Type", "application/json")
		switch p["Action"] {
		case "ListInstances":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"TotalCount": 1,
				"Instances": []any{
					map[string]any{
						"InstanceId":      "swas-hk-01",
						"InstanceName":    "hk-light-01",
						"Status":          "Running",
						"RegionId":        "cn-hongkong",
						"PublicIpAddress": "47.242.9.9",
						"InnerIpAddress":  "172.26.0.9",
						"PlanId":          "swas.s2.c2m2",
						"ResourceSpec":    map[string]any{"Cpu": 2, "Memory": 2, "DiskSize": 40, "Bandwidth": 30, "Flow": 1024},
					},
				},
			})
		case "ListInstancesTrafficPackages":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"InstanceTrafficPackageUsages": []any{
					map[string]any{
						"InstanceId":              "swas-hk-01",
						"TrafficUsed":             int64(200 * 1024 * 1024 * 1024),
						"TrafficPackageTotal":     int64(1024 * 1024 * 1024 * 1024),
						"TrafficPackageRemaining": int64(824 * 1024 * 1024 * 1024),
						"TrafficOverflow":         0,
					},
				},
			})
		case "StartInstance", "StopInstance", "RebootInstance":
			sawOp = p["Action"]
			_ = json.NewEncoder(w).Encode(map[string]any{"RequestId": "r-swas-op"})
		case "ListFirewallRules":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"TotalCount": 1,
				"FirewallRules": []any{
					map[string]any{"RuleId": "fwr-1", "RuleProtocol": "TCP", "Port": "443/443", "SourceCidrIp": "0.0.0.0/0", "Policy": "Accept", "Remark": "HTTPS"},
				},
			})
		case "CreateFirewallRules":
			sawCreateCIDR = true
			_ = json.NewEncoder(w).Encode(map[string]any{"FirewallRuleIds": []any{"fwr-new-22"}})
		case "DeleteFirewallRule":
			sawDelRule = p["RuleId"]
			_ = json.NewEncoder(w).Encode(map[string]any{"RequestId": "r-fw-del"})
		default:
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{"Code": "UnsupportedAction"})
		}
	})
	defer cleanup()
	g, _ := seedV4GroupAndAccount(t, srv.Store)

	// Seed a stale SWAS row in same group+region to verify DeleteSWASInstancesNotIn cleans it up.
	_ = srv.Store.UpsertSWASInstance(app.SWASInstance{GroupKey: g.GroupKey, RegionID: "cn-hongkong", InstanceID: "swas-stale-old", Status: "Running"})

	code, syncOut, _ := doV4POST(t, srv, cookie, "sync_swas_instances", map[string]any{"groupKey": g.GroupKey})
	if code != http.StatusOK || syncOut["success"] != true {
		t.Fatalf("sync_swas_instances failed: %d %+v", code, syncOut)
	}
	items := syncOut["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["instanceId"] != "swas-hk-01" || items[0].(map[string]any)["trafficUsedGb"] != float64(200) {
		t.Fatalf("unexpected synced SWAS items: %+v", items)
	}
	swasID := int64(items[0].(map[string]any)["id"].(float64))

	// List SWAS instances.
	code, listOut, _ := doV4GET(t, srv, cookie, "/index.php?action=list_swas_instances")
	if code != http.StatusOK || len(listOut["items"].([]any)) != 1 {
		t.Fatalf("list_swas_instances failed: %d %+v", code, listOut)
	}

	// Guard validation (10..100).
	for _, bad := range []any{5, 105, -1, "NaN"} {
		c, _, _ := doV4POST(t, srv, cookie, "save_swas_guard", map[string]any{"id": swasID, "thresholdPercent": bad, "autoStopEnabled": true})
		if c != http.StatusBadRequest {
			t.Fatalf("save_swas_guard bad threshold %v = %d, want 400", bad, c)
		}
	}
	code, guardOut, _ := doV4POST(t, srv, cookie, "save_swas_guard", map[string]any{"id": swasID, "thresholdPercent": 88.5, "autoStopEnabled": true})
	if code != http.StatusOK || guardOut["data"].(map[string]any)["thresholdPercent"] != 88.5 || guardOut["data"].(map[string]any)["autoStopEnabled"] != true {
		t.Fatalf("save_swas_guard failed: %d %+v", code, guardOut)
	}

	// Control SWAS: dry_run guard + invalid op + valid start/stop/reboot.
	_ = srv.Store.SetSetting("dry_run", "1")
	if c, _, _ := doV4POST(t, srv, cookie, "control_swas_instance", map[string]any{"id": swasID, "op": "stop"}); c != http.StatusConflict {
		t.Fatalf("expected 409 for SWAS control in dry_run, got %d", c)
	}
	_ = srv.Store.SetSetting("dry_run", "0")
	if c, _, _ := doV4POST(t, srv, cookie, "control_swas_instance", map[string]any{"id": swasID, "op": "terminate"}); c != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid SWAS op, got %d", c)
	}
	for _, tc := range []struct{ op, want string }{{"stop", "StopInstance"}, {"start", "StartInstance"}, {"reboot", "RebootInstance"}} {
		c, _, _ := doV4POST(t, srv, cookie, "control_swas_instance", map[string]any{"id": swasID, "op": tc.op})
		if c != http.StatusOK || sawOp != tc.want {
			t.Fatalf("control_swas_instance op=%s: code=%d sawOp=%q", tc.op, c, sawOp)
		}
	}

	// Firewall list / add / delete.
	code, fwList, _ := doV4GET(t, srv, cookie, fmt.Sprintf("/index.php?action=list_swas_firewall&id=%d", swasID))
	if code != http.StatusOK || len(fwList["rules"].([]any)) != 1 {
		t.Fatalf("list_swas_firewall failed: %d %+v", code, fwList)
	}
	code, fwAdd, _ := doV4POST(t, srv, cookie, "add_swas_firewall", map[string]any{
		"id": swasID, "protocol": "TCP", "port": "22", "sourceCidr": "203.0.113.5/32", "remark": "Admin SSH",
	})
	if code != http.StatusOK || fwAdd["ruleId"] != "fwr-new-22" || !sawCreateCIDR {
		t.Fatalf("add_swas_firewall failed: %d %+v", code, fwAdd)
	}
	code, _, _ = doV4POST(t, srv, cookie, "delete_swas_firewall", map[string]any{"id": swasID, "ruleId": "fwr-1"})
	if code != http.StatusOK || sawDelRule != "fwr-1" {
		t.Fatalf("delete_swas_firewall failed: %d sawDelRule=%q", code, sawDelRule)
	}
}

func TestV4ECSSpecDiskKeyPairsAndCustomImages(t *testing.T) {
	const testPrivKey = "-----BEGIN RSA PRIVATE KEY-----\nMIIE_SUPER_SECRET_ONE_TIME_KEY\n-----END RSA PRIVATE KEY-----"
	var lastAction string
	srv, cookie, cleanup := newV4TestServer(t, func(w http.ResponseWriter, r *http.Request) {
		p := parseMockRPC(r)
		lastAction = p["Action"]
		w.Header().Set("Content-Type", "application/json")
		switch p["Action"] {
		case "ModifyInstanceSpec":
			_ = json.NewEncoder(w).Encode(map[string]any{"RequestId": "r-spec"})
		case "DescribeDisks":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Disks": map[string]any{"Disk": []any{
					map[string]any{"DiskId": "d-sys-1", "Type": "system", "Category": "cloud_essd", "Size": 40, "Status": "In_use"},
				}},
			})
		case "ResizeDisk":
			_ = json.NewEncoder(w).Encode(map[string]any{"OrderId": "ord-resize-99"})
		case "DescribeKeyPairs":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"TotalCount": 1,
				"KeyPairs":   map[string]any{"KeyPair": []any{map[string]any{"KeyPairName": "ops-key", "KeyPairFingerPrint": "aa:bb"}}},
			})
		case "CreateKeyPair":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"KeyPairName":        p["KeyPairName"],
				"KeyPairFingerPrint": "11:22:33",
				"PrivateKeyBody":     testPrivKey,
			})
		case "ImportKeyPair":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"KeyPairName":        p["KeyPairName"],
				"KeyPairFingerPrint": "44:55:66",
			})
		case "AttachKeyPair", "DetachKeyPair":
			_ = json.NewEncoder(w).Encode(map[string]any{"FailCount": 0, "TotalCount": 1})
		case "DescribeImages":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"TotalCount": 1,
				"Images":     map[string]any{"Image": []any{map[string]any{"ImageId": "m-self-01", "ImageName": "gold-v1", "Status": "Available", "Size": 40}}},
			})
		case "CreateImage":
			_ = json.NewEncoder(w).Encode(map[string]any{"ImageId": "m-created-02"})
		case "CopyImage":
			_ = json.NewEncoder(w).Encode(map[string]any{"ImageId": "m-copied-sg"})
		case "DeleteImage":
			_ = json.NewEncoder(w).Encode(map[string]any{"RequestId": "r-del-img"})
		default:
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{"Code": "UnsupportedAction"})
		}
	})
	defer cleanup()
	g, acc := seedV4GroupAndAccount(t, srv.Store)

	// 1. ModifyInstanceSpec: dry_run guard, validation, success.
	_ = srv.Store.SetSetting("dry_run", "1")
	if c, _, _ := doV4POST(t, srv, cookie, "modify_instance_spec", map[string]any{"accountId": acc.ID, "instanceType": "ecs.c7.large"}); c != http.StatusConflict {
		t.Fatalf("modify_instance_spec dry_run = %d, want 409", c)
	}
	_ = srv.Store.SetSetting("dry_run", "0")
	if c, _, _ := doV4POST(t, srv, cookie, "modify_instance_spec", map[string]any{"accountId": acc.ID}); c != http.StatusBadRequest {
		t.Fatalf("modify_instance_spec empty = %d, want 400", c)
	}
	if code, _, _ := doV4POST(t, srv, cookie, "modify_instance_spec", map[string]any{"accountId": acc.ID, "instanceType": "ecs.c7.large", "bandwidthOut": 50}); code != 400 {
		t.Fatalf("combined spec accepted %d", code)
	}
	if code, _, _ := doV4POST(t, srv, cookie, "modify_instance_spec", map[string]any{"accountId": acc.ID, "instanceType": "ecs.c7.large"}); code != 409 {
		t.Fatalf("running instance spec change accepted %d", code)
	}
	code, _, _ := doV4POST(t, srv, cookie, "modify_instance_spec", map[string]any{"accountId": acc.ID, "bandwidthOut": 50})
	if code != http.StatusOK || lastAction != "ModifyInstanceSpec" {
		t.Fatalf("modify_instance_spec failed: %d last=%s", code, lastAction)
	}

	// 2. Disk list & resize (including ownership + shrink rejection).
	code, disksOut, _ := doV4GET(t, srv, cookie, fmt.Sprintf("/index.php?action=list_instance_disks&accountId=%d", acc.ID))
	if code != http.StatusOK || len(disksOut["disks"].([]any)) != 1 {
		t.Fatalf("list_instance_disks failed: %d %+v", code, disksOut)
	}
	if c, _, _ := doV4POST(t, srv, cookie, "resize_instance_disk", map[string]any{"accountId": acc.ID, "diskId": "d-other-999", "newSize": 80}); c != http.StatusBadRequest {
		t.Fatalf("expected 400 for foreign diskId, got %d", c)
	}
	if c, _, _ := doV4POST(t, srv, cookie, "resize_instance_disk", map[string]any{"accountId": acc.ID, "diskId": "d-sys-1", "newSize": 40}); c != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-increasing disk size, got %d", c)
	}
	code, rOut, _ := doV4POST(t, srv, cookie, "resize_instance_disk", map[string]any{"accountId": acc.ID, "diskId": "d-sys-1", "newSize": 80, "type": "online"})
	if code != http.StatusOK || rOut["orderId"] != "ord-resize-99" {
		t.Fatalf("resize_instance_disk failed: %d %+v", code, rOut)
	}

	// 3. KeyPairs: list, create (privateKeyBody returned ONCE & NEVER stored in logs), import, attach, detach.
	code, kpList, _ := doV4GET(t, srv, cookie, "/index.php?action=list_key_pairs&groupKey="+g.GroupKey)
	if code != http.StatusOK || len(kpList["keyPairs"].([]any)) != 1 {
		t.Fatalf("list_key_pairs failed: %d %+v", code, kpList)
	}
	code, kpCreate, _ := doV4POST(t, srv, cookie, "create_key_pair", map[string]any{"groupKey": g.GroupKey, "name": "new-v4-key"})
	if code != http.StatusOK || kpCreate["privateKeyBody"] != testPrivKey {
		t.Fatalf("create_key_pair failed: %d %+v", code, kpCreate)
	}
	var privHits int
	_ = srv.Store.DB.QueryRow(`SELECT count(*) FROM logs WHERE message LIKE '%SUPER_SECRET_ONE_TIME_KEY%'`).Scan(&privHits)
	if privHits != 0 {
		t.Fatalf("privateKeyBody leaked into logs table!")
	}
	code, _, _ = doV4POST(t, srv, cookie, "import_key_pair", map[string]any{"groupKey": g.GroupKey, "name": "imp-key", "publicKeyBody": "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAITest user@host"})
	if code != http.StatusOK {
		t.Fatalf("import_key_pair failed: %d", code)
	}
	if c, _, _ := doV4POST(t, srv, cookie, "attach_key_pair", map[string]any{"accountId": acc.ID, "name": "new-v4-key"}); c != http.StatusOK {
		t.Fatalf("attach_key_pair failed: %d", c)
	}
	if c, _, _ := doV4POST(t, srv, cookie, "detach_key_pair", map[string]any{"accountId": acc.ID, "name": "new-v4-key"}); c != http.StatusOK {
		t.Fatalf("detach_key_pair failed: %d", c)
	}

	// 4. Custom Images: list, create, copy (rejects same region), delete.
	code, imgList, _ := doV4GET(t, srv, cookie, "/index.php?action=list_self_images&groupKey="+g.GroupKey)
	if code != http.StatusOK || len(imgList["images"].([]any)) != 1 {
		t.Fatalf("list_self_images failed: %d %+v", code, imgList)
	}
	code, imgCreate, _ := doV4POST(t, srv, cookie, "create_custom_image", map[string]any{"accountId": acc.ID, "imageName": "gold-v2", "description": "test"})
	if code != http.StatusOK || imgCreate["imageId"] != "m-created-02" {
		t.Fatalf("create_custom_image failed: %d %+v", code, imgCreate)
	}
	if c, _, _ := doV4POST(t, srv, cookie, "copy_custom_image", map[string]any{"groupKey": g.GroupKey, "regionId": "cn-hongkong", "imageId": "m-self-01", "destRegionId": "cn-hongkong"}); c != http.StatusBadRequest {
		t.Fatalf("copy_custom_image same region = %d, want 400", c)
	}
	code, imgCopy, _ := doV4POST(t, srv, cookie, "copy_custom_image", map[string]any{"groupKey": g.GroupKey, "regionId": "cn-hongkong", "imageId": "m-self-01", "destRegionId": "ap-southeast-1", "destImageName": "sg-copy"})
	if code != http.StatusOK || imgCopy["imageId"] != "m-copied-sg" {
		t.Fatalf("copy_custom_image failed: %d %+v", code, imgCopy)
	}
	if c, _, _ := doV4POST(t, srv, cookie, "delete_custom_image", map[string]any{"groupKey": g.GroupKey, "regionId": "cn-hongkong", "imageId": "m-self-01", "force": true}); c != http.StatusOK {
		t.Fatalf("delete_custom_image failed: %d", c)
	}
}

func TestV4AccountResetDayAndBandwidthSchedulePolicy(t *testing.T) {
	srv, cookie, cleanup := newV4TestServer(t, nil)
	defer cleanup()
	_, acc := seedV4GroupAndAccount(t, srv.Store)

	// Invalid cases: resetDay out of 1..28, invalid HH:MM, equal start==end, bandwidth out of 1..1000.
	for _, bad := range []map[string]any{
		{"accountId": acc.ID, "trafficResetDay": 0},
		{"accountId": acc.ID, "trafficResetDay": 29},
		{"accountId": acc.ID, "trafficResetDay": 10, "bwScheduleEnabled": true, "bwScheduleLowStart": "24:00", "bwScheduleLowEnd": "06:00", "bwScheduleLowMbps": 10, "bwScheduleNormalMbps": 100},
		{"accountId": acc.ID, "trafficResetDay": 10, "bwScheduleEnabled": true, "bwScheduleLowStart": "02:00", "bwScheduleLowEnd": "02:00", "bwScheduleLowMbps": 10, "bwScheduleNormalMbps": 100},
		{"accountId": acc.ID, "trafficResetDay": 10, "bwScheduleEnabled": true, "bwScheduleLowStart": "02:00", "bwScheduleLowEnd": "06:00", "bwScheduleLowMbps": 0, "bwScheduleNormalMbps": 100},
		{"accountId": acc.ID, "trafficResetDay": 10, "bwScheduleEnabled": true, "bwScheduleLowStart": "02:00", "bwScheduleLowEnd": "06:00", "bwScheduleLowMbps": 10, "bwScheduleNormalMbps": 1500},
	} {
		c, _, _ := doV4POST(t, srv, cookie, "save_account_v4_policy", bad)
		if c != http.StatusBadRequest {
			t.Fatalf("save_account_v4_policy bad=%+v got %d, want 400", bad, c)
		}
	}

	code, out, _ := doV4POST(t, srv, cookie, "save_account_v4_policy", map[string]any{
		"accountId":            acc.ID,
		"trafficResetDay":      22,
		"bwScheduleEnabled":    true,
		"bwScheduleLowStart":   "23:30",
		"bwScheduleLowEnd":     "07:00",
		"bwScheduleLowMbps":    15,
		"bwScheduleNormalMbps": 100,
	})
	if code != http.StatusOK || out["success"] != true {
		t.Fatalf("save_account_v4_policy failed: %d %+v", code, out)
	}
	reloaded, err := srv.Store.Account(acc.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.TrafficResetDay != 22 || !reloaded.BwScheduleEnabled || reloaded.BwScheduleLowStart != "23:30" || reloaded.BwScheduleLowEnd != "07:00" || reloaded.BwScheduleLowMbps != 15 || reloaded.BwScheduleNormalMbps != 100 {
		t.Fatalf("persisted policy mismatch: %+v", reloaded)
	}
}

func TestV4StockWatchesCRUDAndLiveCheck(t *testing.T) {
	srv, cookie, cleanup := newV4TestServer(t, func(w http.ResponseWriter, r *http.Request) {
		p := parseMockRPC(r)
		w.Header().Set("Content-Type", "application/json")
		switch p["Action"] {
		case "DescribeAvailableResource":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"AvailableZones": map[string]any{
					"AvailableZone": []any{
						map[string]any{
							"ZoneId": "cn-hongkong-b", "Status": "Available", "StatusCategory": "WithStock",
							"AvailableResources": map[string]any{"AvailableResource": []any{map[string]any{
								"Type": "InstanceType",
								"SupportedResources": map[string]any{"SupportedResource": []any{map[string]any{
									"Value": "ecs.t6-c1m1.large", "Status": "Available", "StatusCategory": "WithStock",
								}}},
							}}},
						},
						map[string]any{"ZoneId": "cn-hongkong-c", "Status": "Available", "StatusCategory": "WithoutStock"},
					},
				},
			})
		case "DescribeSpotPriceHistory":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Currency": "USD",
				"SpotPrices": map[string]any{
					"SpotPriceType": []any{
						map[string]any{"ZoneId": "cn-hongkong-b", "InstanceType": "ecs.t6-c1m1.large", "SpotPrice": 0.014, "OriginPrice": 0.08, "Timestamp": time.Now().UTC().Format(time.RFC3339)},
					},
				},
			})
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	})
	defer cleanup()
	g, _ := seedV4GroupAndAccount(t, srv.Store)

	// Validation rejections.
	for _, bad := range []map[string]any{
		{"groupKey": "missing-group", "regionId": "cn-hongkong", "instanceType": "ecs.t6-c1m1.large"},
		{"groupKey": g.GroupKey, "regionId": "bad.region!", "instanceType": "ecs.t6-c1m1.large"},
		{"groupKey": g.GroupKey, "regionId": "cn-hongkong", "instanceType": ""},
		{"groupKey": g.GroupKey, "regionId": "cn-hongkong", "instanceType": "ecs.t6-c1m1.large", "maxHourlyPrice": -0.1},
		{"groupKey": g.GroupKey, "regionId": "cn-hongkong", "instanceType": "ecs.t6-c1m1.large", "cooldownMinutes": 2},
		{"groupKey": g.GroupKey, "regionId": "cn-hongkong", "instanceType": "ecs.t6-c1m1.large", "cooldownMinutes": 2000},
	} {
		if c, _, _ := doV4POST(t, srv, cookie, "save_stock_watch", bad); c != http.StatusBadRequest {
			t.Fatalf("save_stock_watch bad=%+v got %d, want 400", bad, c)
		}
	}

	code, saveOut, _ := doV4POST(t, srv, cookie, "save_stock_watch", map[string]any{
		"groupKey":        g.GroupKey,
		"regionId":        "cn-hongkong",
		"instanceType":    "ecs.t6-c1m1.large",
		"spotStrategy":    "SpotAsPriceGo",
		"maxHourlyPrice":  0.02,
		"cooldownMinutes": 30,
	})
	if code != http.StatusOK || saveOut["success"] != true {
		t.Fatalf("save_stock_watch failed: %d %+v", code, saveOut)
	}
	watchID := int64(saveOut["id"].(float64))

	code, listOut, _ := doV4GET(t, srv, cookie, "/index.php?action=list_stock_watches")
	if code != http.StatusOK || len(listOut["items"].([]any)) != 1 {
		t.Fatalf("list_stock_watches failed: %d %+v", code, listOut)
	}

	code, chkOut, _ := doV4POST(t, srv, cookie, "check_stock_watch_now", map[string]any{"id": watchID})
	if code != http.StatusOK || chkOut["inStock"] != true || chkOut["status"] != "WithStock" || chkOut["spotPrice"] != 0.014 || chkOut["priceMatched"] != true {
		t.Fatalf("check_stock_watch_now mismatch: %d %+v", code, chkOut)
	}

	if c, _, _ := doV4POST(t, srv, cookie, "delete_stock_watch", map[string]any{"id": watchID}); c != http.StatusOK {
		t.Fatalf("delete_stock_watch failed: %d", c)
	}
	listAfter, _ := srv.Store.ListStockWatches()
	if len(listAfter) != 0 {
		t.Fatalf("expected 0 stock watches after delete, got %d", len(listAfter))
	}
}

func TestV4RAMPolicyAuditBatchImportAndDiagnosticsZeroSecret(t *testing.T) {
	var denyRAM atomic.Bool
	oldDate := time.Now().UTC().Add(-210 * 24 * time.Hour).Format(time.RFC3339)
	newDate := time.Now().UTC().Add(-10 * 24 * time.Hour).Format(time.RFC3339)

	srv, cookie, cleanup := newV4TestServer(t, func(w http.ResponseWriter, r *http.Request) {
		p := parseMockRPC(r)
		w.Header().Set("Content-Type", "application/json")
		if p["Action"] == "ListAccessKeys" {
			if denyRAM.Load() {
				w.WriteHeader(http.StatusForbidden)
				_ = json.NewEncoder(w).Encode(map[string]any{"Code": "NoPermission", "Message": "ram:ListAccessKeys denied"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"AccessKeys": map[string]any{
					"AccessKey": []any{
						map[string]any{"AccessKeyId": "LTAI5tOLDSECRET0011", "Status": "Active", "CreateDate": oldDate},
						map[string]any{"AccessKeyId": "LTAI5tNEWSECRET0022", "Status": "Active", "CreateDate": newDate},
					},
				},
			})
			return
		}
		w.WriteHeader(http.StatusBadRequest)
	})
	defer cleanup()
	g, _ := seedV4GroupAndAccount(t, srv.Store)

	// 1. generate_ram_policy (GET + POST).
	code, polOut, _ := doV4GET(t, srv, cookie, "/index.php?action=generate_ram_policy&modules=readonly,swas&accountUid=1234567890123456&regions=cn-hongkong")
	if code != http.StatusOK || polOut["success"] != true || !strings.Contains(polOut["policyJson"].(string), "acs:swas-open:cn-hongkong:1234567890123456:*") {
		t.Fatalf("generate_ram_policy GET failed: %d %+v", code, polOut)
	}

	// 2. audit_ram_access_keys masks AK and handles NoPermission cleanly.
	code, ramOut, _ := doV4POST(t, srv, cookie, "audit_ram_access_keys", map[string]any{"groupKey": g.GroupKey})
	if code != http.StatusOK || ramOut["success"] != true {
		t.Fatalf("audit_ram_access_keys failed: %d %+v", code, ramOut)
	}
	ramKeys := ramOut["keys"].([]any)
	if len(ramKeys) != 2 {
		t.Fatalf("expected 2 RAM keys, got %+v", ramKeys)
	}
	k0 := ramKeys[0].(map[string]any)
	if strings.Contains(k0["accessKeyId"].(string), "OLDSECRET") || k0["oldWarning"] != true || k0["ageDays"].(float64) < 200 {
		t.Fatalf("expected masked old key with warning, got %+v", k0)
	}
	denyRAM.Store(true)
	code, ramDenied, _ := doV4POST(t, srv, cookie, "audit_ram_access_keys", map[string]any{"groupKey": g.GroupKey})
	if code != http.StatusOK || ramDenied["permissionDenied"] != true || !strings.Contains(ramDenied["message"].(string), "ram:ListAccessKeys") {
		t.Fatalf("expected friendly permissionDenied message, got %d %+v", code, ramDenied)
	}

	// 3. batch_import_accounts (CSV + JSON + overwrite + preserves unrelated accounts).
	csvPayload := strings.Join([]string{
		"remark,siteType,regionId,accessKeyId,accessKeySecret,maxTraffic,threshold,balanceAlert,monthlyBudgetLimit",
		"SG-One,international,ap-southeast-1,LTAI5tImportAK001,SuperImpSecret001,200,95,5,20",
		"Bad-Region,international,not.a.region!,LTAI5tBad001,SecretBad,200,95,0,0",
		"Bad-Site,mars,cn-shanghai,LTAI5tBad002,SecretBad2,20,95,0,0",
		"Existing-NoOverwrite,international,cn-hongkong,LTAI5tTestV4Key99,NewSecretIgnored,150,90,1,10",
	}, "\n")
	code, impOut, _ := doV4POST(t, srv, cookie, "batch_import_accounts", map[string]any{"csv": csvPayload, "overwrite": false})
	if code != http.StatusOK || impOut["added"] != float64(1) || impOut["updated"] != float64(0) || impOut["skipped"] != float64(1) || len(impOut["errors"].([]any)) != 2 {
		t.Fatalf("batch_import_accounts CSV unexpected: %d %+v", code, impOut)
	}
	// JSON import with overwrite=true updates existing & adds new without touching SG-One!
	code, impOut2, _ := doV4POST(t, srv, cookie, "batch_import_accounts", map[string]any{
		"overwrite": true,
		"items": []any{
			map[string]any{"remark": "HK-Updated", "siteType": "international", "regionId": "cn-hongkong", "accessKeyId": "LTAI5tTestV4Key99", "accessKeySecret": "UpdatedSecret99", "maxTraffic": 180, "balanceAlert": 3.5, "monthlyBudgetLimit": 15},
			map[string]any{"remark": "SH-China", "siteType": "china", "regionId": "cn-shanghai", "accessKeyId": "LTAI5tImportAK002", "accessKeySecret": "SuperImpSecret002", "maxTraffic": 20},
		},
	})
	if code != http.StatusOK || impOut2["added"] != float64(1) || impOut2["updated"] != float64(1) || impOut2["skipped"] != float64(0) {
		t.Fatalf("batch_import_accounts JSON unexpected: %d %+v", code, impOut2)
	}
	groupsAfter, _ := srv.Store.LoadGroups()
	if len(groupsAfter) != 3 {
		t.Fatalf("expected 3 merged groups (unrelated SG-One preserved), got %d", len(groupsAfter))
	}

	// 4. export_diagnostics ZERO-SECRET guard!
	// Seed rich sensitive data across settings, DNS, API keys, probes, SWAS, and logs.
	_ = srv.Store.SetSettings(map[string]string{
		"notify_email": "ops-secret@private-corp.example",
		"ddns_domain":  "secret-zone.example.org",
		"public_url":   "https://hidden-panel.example.net",
	})
	_, _ = srv.Store.SaveDNSRecord(app.DNSRecord{Record: "node.secret-zone.example.org", RecordType: "BOTH"})
	rawKey, _, _ := srv.Store.CreateAPIKey("diag-key", "read")
	probe, _ := srv.Store.EnsureProbeWithMode(1, "i-v4-inst-001", false, "cdt")
	_ = srv.Store.UpsertSWASInstance(app.SWASInstance{GroupKey: g.GroupKey, RegionID: "cn-hongkong", InstanceID: "swas-secret-88", PublicIP: "198.51.100.77"})
	srv.Store.AddLog("error", "aliyun Forbidden.RAM: failed on i-v4-inst-001 ip 203.0.113.44 ak LTAI5tTestV4Key99 email ops-secret@private-corp.example token "+rawKey)
	srv.Store.AddLog("warning", "probe HTTP 503 for node.secret-zone.example.org")

	code, diagOut, diagRec := doV4GET(t, srv, cookie, "/index.php?action=export_diagnostics")
	if code != http.StatusOK {
		t.Fatalf("export_diagnostics = %d", code)
	}
	cd := diagRec.Header().Get("Content-Disposition")
	if !strings.Contains(cd, `attachment; filename="ecs-controller-diagnostics.json"`) {
		t.Fatalf("unexpected Content-Disposition: %q", cd)
	}
	body := diagRec.Body.String()
	forbidden := []string{
		"LTAI5tTestV4Key99", "LTAI5tImportAK001", "UpdatedSecret99", "SuperImpSecret001",
		"203.0.113.44", "2408:4001:100::44", "198.51.100.77",
		"secret-zone.example.org", "hidden-panel.example.net", "ops-secret@private-corp.example",
		"i-v4-inst-001", "swas-secret-88", "HK-Updated", "SG-One",
		rawKey, probe.Token,
	}
	for _, secret := range forbidden {
		if strings.Contains(body, secret) {
			t.Fatalf("export_diagnostics leaked sensitive value %q!\nbody:\n%s", secret, body)
		}
	}
	logsObj := diagOut["logs"].(map[string]any)
	errCodes := logsObj["sanitizedErrorCodes"].(map[string]any)
	if errCodes["Forbidden.RAM"] != float64(1) || errCodes["HTTP_503"] != float64(1) {
		t.Fatalf("expected sanitized error codes Forbidden.RAM & HTTP_503, got %+v", errCodes)
	}
}

func TestV4PrometheusMetricsAuthFormatAndZeroLeak(t *testing.T) {
	srv, cookie, cleanup := newV4TestServer(t, nil)
	defer cleanup()
	g, _ := seedV4GroupAndAccount(t, srv.Store)

	_ = srv.Store.UpsertSWASInstance(app.SWASInstance{
		GroupKey: g.GroupKey, AccountRemark: "TopSecretRemark", RegionID: "cn-hongkong",
		InstanceID: "swas-priv-01", PublicIP: "198.51.100.99",
		TrafficUsedGB: 42.5, TrafficTotalGB: 1024,
	})
	_, _ = srv.Store.SaveStockWatch(app.StockWatchRule{
		GroupKey: g.GroupKey, RegionID: "cn-hongkong", InstanceType: "ecs.e-c1m1.large", Enabled: true,
	})
	_, _ = srv.Store.SaveStockWatch(app.StockWatchRule{
		GroupKey: g.GroupKey, RegionID: "cn-hongkong", InstanceType: "ecs.c7.large", Enabled: false,
	})

	widgetKey, _, _ := srv.Store.CreateAPIKey("prom-widget", "widget")
	readKey, _, _ := srv.Store.CreateAPIKey("prom-read", "read")
	ctrlKey, _, _ := srv.Store.CreateAPIKey("prom-ctrl", "read,control")
	revokedKey, revRec, _ := srv.Store.CreateAPIKey("prom-revoked", "read")
	_ = srv.Store.RevokeAPIKey(revRec.ID)

	// 1. Unauthenticated -> 401
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated /metrics = %d, want 401", rec.Code)
	}

	// 2. Invalid / revoked / query-string token -> 401
	for _, tc := range []struct {
		url    string
		header string
	}{
		{"/metrics", "Bearer invalid-key"},
		{"/metrics", "Bearer " + revokedKey},
		{"/metrics?api_key=" + readKey, ""},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.url, nil)
		if tc.header != "" {
			req.Header.Set("Authorization", tc.header)
		}
		r := httptest.NewRecorder()
		srv.Handler().ServeHTTP(r, req)
		if r.Code != http.StatusUnauthorized {
			t.Fatalf("/metrics %+v = %d, want 401", tc, r.Code)
		}
	}

	// 3. POST /metrics -> 405
	reqPost := httptest.NewRequest(http.MethodPost, "/metrics", nil)
	reqPost.Header.Set("Authorization", "Bearer "+readKey)
	recPost := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recPost, reqPost)
	if recPost.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /metrics = %d, want 405", recPost.Code)
	}

	// 4. Allowed auth modes: widget, read, read,control, X-API-Key, and admin session cookie.
	authRequests := []func() *http.Request{
		func() *http.Request {
			r := httptest.NewRequest(http.MethodGet, "/metrics", nil)
			r.Header.Set("Authorization", "Bearer "+widgetKey)
			return r
		},
		func() *http.Request {
			r := httptest.NewRequest(http.MethodGet, "/metrics", nil)
			r.Header.Set("Authorization", "Bearer "+readKey)
			return r
		},
		func() *http.Request {
			r := httptest.NewRequest(http.MethodGet, "/metrics", nil)
			r.Header.Set("Authorization", "Bearer "+ctrlKey)
			return r
		},
		func() *http.Request {
			r := httptest.NewRequest(http.MethodGet, "/metrics", nil)
			r.Header.Set("X-API-Key", widgetKey)
			return r
		},
		func() *http.Request {
			r := httptest.NewRequest(http.MethodGet, "/metrics", nil)
			r.AddCookie(cookie)
			return r
		},
	}

	wantLines := []string{
		`ecs_controller_info{version=`,
		`ecs_controller_fx_usd_cny_rate `,
		`ecs_controller_instances_total{status="Running"} 1`,
		`ecs_controller_instances_total{status="Stopped"} 0`,
		`ecs_controller_instances_total{status="Other"} 0`,
		`ecs_controller_pool_traffic_used_gb{pool_index="1",overseas="true"} `,
		`ecs_controller_pool_traffic_quota_gb{pool_index="1",overseas="true"} 200.0000`,
		`ecs_controller_swas_instances_total 1`,
		`ecs_controller_swas_traffic_used_gb{index="1"} 42.5000`,
		`ecs_controller_swas_traffic_total_gb{index="1"} 1024.0000`,
		`ecs_controller_stock_watches_enabled 1`,
	}
	forbidden := []string{
		"LTAI5tTestV4Key99", "SecretV4TestKey99", "203.0.113.44", "2408:4001:100::44",
		"198.51.100.99", "i-v4-inst-001", "swas-priv-01", "HK-Main", "TopSecretRemark", "cn-hongkong",
	}

	for idx, mkReq := range authRequests {
		r := httptest.NewRecorder()
		srv.Handler().ServeHTTP(r, mkReq())
		if r.Code != http.StatusOK {
			t.Fatalf("auth mode %d failed: %d %s", idx, r.Code, r.Body.String())
		}
		if ct := r.Header().Get("Content-Type"); ct != "text/plain; version=0.0.4; charset=utf-8" {
			t.Fatalf("unexpected Content-Type: %q", ct)
		}
		body := r.Body.String()
		for _, line := range wantLines {
			if !strings.Contains(body, line) {
				t.Fatalf("auth mode %d missing metric %q\nbody:\n%s", idx, line, body)
			}
		}
		for _, bad := range forbidden {
			if strings.Contains(body, bad) {
				t.Fatalf("auth mode %d leaked sensitive string %q in /metrics!\nbody:\n%s", idx, bad, body)
			}
		}
	}
}

func TestTrack5ACustomResetDayEndToEndProbeOverviewStatusRefresh(t *testing.T) {
	srv, cookie, cleanup := newV4TestServer(t, func(w http.ResponseWriter, r *http.Request) {
		p := parseMockRPC(r)
		w.Header().Set("Content-Type", "application/json")
		switch p["Action"] {
		case "DescribeInstances":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"TotalCount": 1,
				"Instances": map[string]any{
					"Instance": []any{map[string]any{
						"InstanceId":              "i-v4-inst-001",
						"InstanceName":            "v4-hk-node",
						"Status":                  "Running",
						"InstanceType":            "ecs.e-c1m1.large",
						"InternetChargeType":      "PayByTraffic",
						"InternetMaxBandwidthOut": 100,
						"PublicIpAddress":         map[string]any{"IpAddress": []any{"203.0.113.44"}},
					}},
				},
			})
		case "DescribeMetricList":
			dp, _ := json.Marshal([]map[string]any{
				{"timestamp": time.Now().Add(-2 * time.Minute).UnixMilli(), "Average": float64(2e8)},
			})
			_ = json.NewEncoder(w).Encode(map[string]any{"Success": true, "Datapoints": string(dp)})
		case "ListCdtInternetTraffic":
			_ = json.NewEncoder(w).Encode(map[string]any{"TrafficDetails": []any{}})
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	})
	defer cleanup()

	_, acc := seedV4GroupAndAccount(t, srv.Store)
	if err := srv.Store.UpdateAccountResetDay(acc.ID, 15); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	calMonth := app.BillingNow(now).Format("2006-01")
	cycle15 := app.BillingCycleKey(now, 15)

	// 1. Create probe -> Verify probe config reports custom cycle key.
	probe, err := srv.Store.EnsureProbeWithMode(acc.ID, acc.InstanceID, false, "eip")
	if err != nil {
		t.Fatal(err)
	}
	if probe.BillingMonth != cycle15 {
		t.Fatalf("EnsureProbeWithMode billing_month=%q, want %q", probe.BillingMonth, cycle15)
	}

	// 2. Shell probe sends calendar month YYYY-MM to /api/probe/report -> server accepts and canonicalizes to cycle15!
	reportBody, _ := json.Marshal(map[string]any{
		"month":    calMonth,
		"iface":    "eth0",
		"hostname": "hk-reset15",
		"source":   "procfs",
		"tx_bytes": float64(32 * (1 << 30)),
		"rx_bytes": float64(5 * (1 << 30)),
		"rate_bps": float64(1e6),
	})
	req := httptest.NewRequest(http.MethodPost, "/api/probe/report", bytes.NewReader(reportBody))
	req.Header.Set("Authorization", "Bearer "+probe.Token)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("/api/probe/report failed: %d %s", rec.Code, rec.Body.String())
	}

	// 3. ResetMonthlyTraffic() must NOT wipe the custom resetDay=15 probe!
	if err := srv.Store.ResetMonthlyTraffic(); err != nil {
		t.Fatal(err)
	}
	afterReset, _ := srv.Store.GetProbeByAccount(acc.ID)
	if afterReset == nil || afterReset.BillingMonth != cycle15 || afterReset.EffectiveGB != 32 {
		t.Fatalf("ResetMonthlyTraffic wiped probe: %+v", afterReset)
	}

	// 4. CalibrateProbe + calibrate_probe API work on cycle15!
	if err := srv.Store.CalibrateProbe(acc.ID, cycle15, 45*(1<<30)); err != nil {
		t.Fatalf("CalibrateProbe failed: %v", err)
	}
	code, calOut, _ := doV4POST(t, srv, cookie, "calibrate_probe", map[string]any{"accountId": acc.ID, "targetGb": 50})
	if code != http.StatusOK || calOut["success"] != true || calOut["applied"] != true {
		t.Fatalf("calibrate_probe API failed on custom resetDay: %d %+v", code, calOut)
	}

	// 5. overview.go pools() accurately shows 50 GB probe traffic and ProbeOnlineCount == 1!
	groups, _ := srv.Store.LoadGroups()
	accs, _ := srv.Store.LoadAccounts(false)
	probesList, _ := srv.Store.ListProbes()
	probeByAcc := map[int64]app.TrafficProbe{}
	for _, pr := range probesList {
		probeByAcc[pr.AccountID] = pr
	}
	pools := srv.pools(groups, accs, probeByAcc, time.Now())
	if len(pools) != 1 || pools[0].ProbeOnlineCount != 1 || pools[0].Probe != 50 || pools[0].Used != 50 {
		t.Fatalf("overview pools() missed custom resetDay probe traffic: %+v", pools)
	}

	// 6. get_status endpoint accurately displays probe.online==true, effectiveTrafficSource=="probe", effectiveTrafficUsed==50!
	code, stOut, _ := doV4GET(t, srv, cookie, "/index.php?action=get_status")
	if code != http.StatusOK {
		t.Fatalf("status failed: %d %+v", code, stOut)
	}
	rows := stOut["data"].([]any)
	row0 := rows[0].(map[string]any)
	pInfo := row0["probe"].(map[string]any)
	if pInfo["online"] != true || row0["effectiveTrafficUsed"] != float64(50) || row0["effectiveTrafficSource"] != "probe" {
		t.Fatalf("status missed custom resetDay probe: row=%+v probe=%+v", row0, pInfo)
	}

	// 7. refreshAccount preserves custom TrafficBillingMonth == cycle15 (never resets to YYYY-MM)!
	refRec := httptest.NewRecorder()
	srv.refreshAccount(refRec, map[string]any{"id": float64(acc.ID)})
	if refRec.Code != http.StatusOK {
		t.Fatalf("refreshAccount failed: %d %s", refRec.Code, refRec.Body.String())
	}
	refreshedAcc, _ := srv.Store.Account(acc.ID, false)
	if refreshedAcc.TrafficBillingMonth != cycle15 || refreshedAcc.TrafficUsed <= 0 {
		t.Fatalf("refreshAccount broke custom resetDay cycle: month=%q (want %q) used=%v", refreshedAcc.TrafficBillingMonth, cycle15, refreshedAcc.TrafficUsed)
	}
}

func TestTrack5ASyncSWASPreservesTrafficAndDefaultThreshold(t *testing.T) {
	var pkgMode atomic.Int32 // 0 = ok, 1 = 500 error, 2 = empty list
	srv, cookie, cleanup := newV4TestServer(t, func(w http.ResponseWriter, r *http.Request) {
		p := parseMockRPC(r)
		w.Header().Set("Content-Type", "application/json")
		switch p["Action"] {
		case "ListInstances":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"TotalCount": 1,
				"Instances": []any{map[string]any{
					"InstanceId": "swas-keep-01", "InstanceName": "keep-light", "Status": "Running",
					"RegionId": "cn-hongkong", "PublicIpAddress": "47.242.10.10",
					"ResourceSpec": map[string]any{"Cpu": 2, "Memory": 2, "DiskSize": 40, "Bandwidth": 30, "Flow": 1024},
				}},
			})
		case "ListInstancesTrafficPackages":
			switch pkgMode.Load() {
			case 1:
				w.WriteHeader(http.StatusInternalServerError)
				_ = json.NewEncoder(w).Encode(map[string]any{"Code": "InternalError", "Message": "swas pkg down"})
			case 2:
				_ = json.NewEncoder(w).Encode(map[string]any{"InstanceTrafficPackageUsages": []any{}})
			default:
				_ = json.NewEncoder(w).Encode(map[string]any{
					"InstanceTrafficPackageUsages": []any{map[string]any{
						"InstanceId":              "swas-keep-01",
						"TrafficUsed":             int64(310 * 1024 * 1024 * 1024),
						"TrafficPackageTotal":     int64(1024 * 1024 * 1024 * 1024),
						"TrafficPackageRemaining": int64(714 * 1024 * 1024 * 1024),
						"TrafficOverflow":         int64(4 * 1024 * 1024 * 1024),
					}},
				})
			}
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	})
	defer cleanup()
	g, _ := seedV4GroupAndAccount(t, srv.Store)

	// 1. Fresh sync -> default ThresholdPercent=95 and live traffic persisted.
	code, out1, _ := doV4POST(t, srv, cookie, "sync_swas_instances", map[string]any{"groupKey": g.GroupKey})
	if code != http.StatusOK || out1["success"] != true {
		t.Fatalf("sync 1 failed: %d %+v", code, out1)
	}
	it1 := out1["items"].([]any)[0].(map[string]any)
	if it1["thresholdPercent"] != float64(95) || it1["trafficUsedGb"] != float64(310) || it1["trafficRemainingGb"] != float64(714) || it1["trafficOverflowGb"] != float64(4) {
		t.Fatalf("unexpected fresh SWAS sync: %+v", it1)
	}

	// 2. Traffic package API failure -> preserves existing traffic values instead of zeroing.
	pkgMode.Store(1)
	code, out2, _ := doV4POST(t, srv, cookie, "sync_swas_instances", map[string]any{"groupKey": g.GroupKey})
	if code != http.StatusOK || out2["success"] != true {
		t.Fatalf("sync 2 failed: %d %+v", code, out2)
	}
	it2 := out2["items"].([]any)[0].(map[string]any)
	if it2["trafficUsedGb"] != float64(310) || it2["trafficTotalGb"] != float64(1024) || it2["trafficRemainingGb"] != float64(714) || it2["trafficOverflowGb"] != float64(4) {
		t.Fatalf("sync_swas_instances wiped traffic on ListInstancesTrafficPackages error: %+v", it2)
	}

	// 3. Traffic package response omits instance -> still preserves existing traffic values.
	pkgMode.Store(2)
	code, out3, _ := doV4POST(t, srv, cookie, "sync_swas_instances", map[string]any{"groupKey": g.GroupKey})
	if code != http.StatusOK || out3["success"] != true {
		t.Fatalf("sync 3 failed: %d %+v", code, out3)
	}
	it3 := out3["items"].([]any)[0].(map[string]any)
	if it3["trafficUsedGb"] != float64(310) || it3["trafficTotalGb"] != float64(1024) || it3["trafficRemainingGb"] != float64(714) || it3["trafficOverflowGb"] != float64(4) {
		t.Fatalf("sync_swas_instances wiped traffic when instance omitted from response: %+v", it3)
	}
}

func TestTrack5ABatchImportOverwriteSafetyAndClean8ColCSV(t *testing.T) {
	srv, cookie, cleanup := newV4TestServer(t, nil)
	defer cleanup()

	// Seed existing china account with custom limits & alert thresholds.
	if err := srv.Store.SaveGroups([]app.AccountGroup{{
		AccessKeyID:           "LTAI5tOverwriteAK1",
		AccessKeySecret:       "OldSecret1",
		RegionID:              "cn-shanghai",
		SiteType:              "china",
		MaxTraffic:            500,
		Remark:                "SH-Orig",
		BalanceAlertThreshold: 12.5,
		MonthlyBudgetLimit:    88.0,
	}}); err != nil {
		t.Fatal(err)
	}

	// 1. overwrite=true with omitted maxTraffic, balanceAlert, monthlyBudgetLimit, siteType MUST preserve all of them!
	code, out1, _ := doV4POST(t, srv, cookie, "batch_import_accounts", map[string]any{
		"overwrite": true,
		"items": []any{
			map[string]any{
				"remark":          "SH-Renamed",
				"regionId":        "cn-shanghai",
				"accessKeyId":     "LTAI5tOverwriteAK1",
				"accessKeySecret": "NewSecret1",
			},
		},
	})
	if code != http.StatusOK || out1["updated"] != float64(1) {
		t.Fatalf("overwrite JSON failed: %d %+v", code, out1)
	}
	groups, _ := srv.Store.LoadGroups()
	if len(groups) != 1 {
		t.Fatalf("expected 1 group, got %d", len(groups))
	}
	g := groups[0]
	if g.Remark != "SH-Renamed" || g.SiteType != "china" || g.MaxTraffic != 500 || g.BalanceAlertThreshold != 12.5 || g.MonthlyBudgetLimit != 88.0 {
		t.Fatalf("overwrite silently clobbered omitted fields: %+v", g)
	}

	// 2. Clean 8-column headerless CSV AND legacy 9-column headerless CSV both parse balanceAlert & monthlyBudgetLimit accurately!
	csvBoth := strings.Join([]string{
		"HK-8Col,international,cn-hongkong,LTAI5t8ColAK,Secret8Col,300,7.5,45",
		"SG-9ColLegacy,international,ap-southeast-1,LTAI5t9ColAK,Secret9Col,400,95,9.5,60",
	}, "\n")
	code, out2, _ := doV4POST(t, srv, cookie, "batch_import_accounts", map[string]any{
		"csv":       csvBoth,
		"overwrite": false,
	})
	if code != http.StatusOK || out2["added"] != float64(2) || len(out2["errors"].([]any)) != 0 {
		t.Fatalf("8-col / 9-col CSV import failed: %d %+v", code, out2)
	}
	groups2, _ := srv.Store.LoadGroups()
	byAK := map[string]app.AccountGroup{}
	for _, item := range groups2 {
		byAK[item.AccessKeyID] = item
	}
	if g8 := byAK["LTAI5t8ColAK"]; g8.MaxTraffic != 300 || g8.BalanceAlertThreshold != 7.5 || g8.MonthlyBudgetLimit != 45 {
		t.Fatalf("8-col headerless CSV parsed wrong values: %+v", g8)
	}
	if g9 := byAK["LTAI5t9ColAK"]; g9.MaxTraffic != 400 || g9.BalanceAlertThreshold != 9.5 || g9.MonthlyBudgetLimit != 60 {
		t.Fatalf("9-col legacy headerless CSV parsed wrong values: %+v", g9)
	}

	// 3. Explicit 0 on overwrite=true DOES update the explicitly provided fields.
	code, out3, _ := doV4POST(t, srv, cookie, "batch_import_accounts", map[string]any{
		"overwrite": true,
		"items": []any{
			map[string]any{
				"regionId":           "cn-shanghai",
				"accessKeyId":        "LTAI5tOverwriteAK1",
				"accessKeySecret":    "NewSecret2",
				"maxTraffic":         350,
				"balanceAlert":       0,
				"monthlyBudgetLimit": 40,
			},
		},
	})
	if code != http.StatusOK || out3["updated"] != float64(1) {
		t.Fatalf("explicit overwrite failed: %d %+v", code, out3)
	}
	groups3, _ := srv.Store.LoadGroups()
	for _, item := range groups3 {
		if item.AccessKeyID == "LTAI5tOverwriteAK1" {
			if item.MaxTraffic != 350 || item.BalanceAlertThreshold != 0 || item.MonthlyBudgetLimit != 40 {
				t.Fatalf("explicit overwrite did not update provided fields: %+v", item)
			}
		}
	}
}

func TestTrack5ACDTDiagnosticsPreservesCrossBorderKnownInCache(t *testing.T) {
	var statusCalls atomic.Int32
	srv, cookie, cleanup := newV4TestServer(t, func(w http.ResponseWriter, r *http.Request) {
		p := parseMockRPC(r)
		w.Header().Set("Content-Type", "application/json")
		switch p["Action"] {
		case "GetCdtServiceStatus":
			statusCalls.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{"Enabled": true})
		case "GetCdtCbServiceStatus":
			_ = json.NewEncoder(w).Encode(map[string]any{"Enabled": false})
		case "ListCdtInternetTraffic":
			_ = json.NewEncoder(w).Encode(map[string]any{"TrafficDetails": []any{}})
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	})
	defer cleanup()
	g, _ := seedV4GroupAndAccount(t, srv.Store)

	// 1. Live refresh records Enabled=true, CrossBorderEnabled=false, CrossBorderKnown=true in cache.
	code, liveOut, _ := doV4GET(t, srv, cookie, "/index.php?action=get_cdt_diagnostics&refresh=1&groupKey="+g.GroupKey)
	if code != http.StatusOK || statusCalls.Load() != 1 {
		t.Fatalf("live CDT refresh failed: %d calls=%d out=%+v", code, statusCalls.Load(), liveOut)
	}
	liveItem := liveOut["items"].([]any)[0].(map[string]any)
	if liveItem["enabled"] != true || liveItem["crossBorderEnabled"] != false || liveItem["crossBorderKnown"] != true {
		t.Fatalf("unexpected live CDT item: %+v", liveItem)
	}

	// 2. Subsequent cached reload (refresh=0, NO cloud call) MUST still report crossBorderKnown=true & crossBorderEnabled=false!
	code, cachedOut, _ := doV4GET(t, srv, cookie, "/index.php?action=get_cdt_diagnostics&groupKey="+g.GroupKey)
	if code != http.StatusOK || statusCalls.Load() != 1 {
		t.Fatalf("cached CDT read should not hit cloud: %d calls=%d out=%+v", code, statusCalls.Load(), cachedOut)
	}
	cachedItem := cachedOut["items"].([]any)[0].(map[string]any)
	if cachedItem["enabled"] != true || cachedItem["crossBorderEnabled"] != false || cachedItem["crossBorderKnown"] != true {
		t.Fatalf("cached get_cdt_diagnostics dropped CrossBorderKnown=true: %+v", cachedItem)
	}
}
