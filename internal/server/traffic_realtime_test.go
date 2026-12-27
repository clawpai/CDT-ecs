package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/store"
	"github.com/clawpai/CDT-ecs/internal/worker"
)

func TestProbeInstallScript15sFastConfirmAndPOSIXSyntax(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	srv := New(st, t.TempDir(), "", "tok", nil)
	rec := httptest.NewRecorder()
	srv.handleProbeInstallScript(rec, httptest.NewRequest(http.MethodGet, "/probe/install.sh", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"OnUnitActiveSec=15s",
		"ecs-traffic-probe-tick",
		"LOCK_DIR=",
		"PREV_CPU_TOTAL=",
		`"fast_confirm":true`,
		`exec "$0" --fast`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("install.sh missing expected 15s/fast-confirm snippet %q", want)
		}
	}
	// Verify POSIX sh syntax check passes cleanly.
	cmd := exec.Command("sh", "-n")
	cmd.Stdin = strings.NewReader(body)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("install.sh failed sh -n syntax check: %v\n%s", err, string(out))
	}
}

func TestProbeReportFastConfirmAndOverviewPoolCertainty(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	_ = st.SaveGroups([]app.AccountGroup{{
		GroupKey: "hk", AccessKeyID: "AK-RT", AccessKeySecret: "SEC-RT",
		RegionID: "cn-hongkong", MaxTraffic: 200,
	}})
	_ = st.UpsertAccount(app.Account{
		GroupKey: "hk", AccessKeyID: "AK-RT", AccessKeySecret: "SEC-RT",
		RegionID: "cn-hongkong", InstanceID: "i-rt-1", InstanceStatus: "Running", CloudPresence: "present",
		MaxTraffic: 200, PublicIPMode: "eip", EIPAllocationID: "eip-rt1", InternetBandwidth: 1000,
	})
	accs, _ := st.LoadAccounts(false)
	acc := accs[0]

	stub := &featureStubCloud{}
	srv := New(st, t.TempDir(), "", "tok", stub)
	httpSrv := httptest.NewServer(srv.Handler())
	defer httpSrv.Close()

	// 1. Before probe is installed on a 1000 Mbps running instance: overview must flag "risk" (10 GB headroom @ 1000M < 15 min).
	_ = st.UpdateAccountStatus(acc.ID, 180, "Running", time.Now().Unix(), map[string]any{
		"traffic_api_status":    "ok",
		"traffic_billing_month": app.BillingNow(time.Now()).Format("2006-01"),
	})
	rec := httptest.NewRecorder()
	srv.overviewCharts(rec)
	var ov struct {
		Bars []struct {
			DominantSource   string   `json:"dominantSource"`
			ProbeOnlineCount int      `json:"probeOnlineCount"`
			RunningCount     int      `json:"runningCount"`
			MaxBandwidthMbps int      `json:"maxBandwidthMbps"`
			BurstBurnMin     *float64 `json:"burstBurnMin"`
			ProtectionGrade  string   `json:"protectionGrade"`
			ProtectionNote   string   `json:"protectionNote"`
		} `json:"account_bars"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &ov); err != nil || len(ov.Bars) != 1 {
		t.Fatalf("overview decode failed: %v body=%s", err, rec.Body.String())
	}
	if ov.Bars[0].ProtectionGrade != "risk" || ov.Bars[0].MaxBandwidthMbps != 1000 || ov.Bars[0].BurstBurnMin == nil {
		t.Fatalf("expected risk grade for 1000M without probe, got %+v", ov.Bars[0])
	}

	// 2. Register probe & report 192 GB (over 95% of 200 GB = 190 GB) -> fast_confirm=true!
	probe, err := st.EnsureProbe(acc.ID, acc.InstanceID, false)
	if err != nil {
		t.Fatal(err)
	}
	month := app.BillingNow(time.Now()).Format("2006-01")
	payload := map[string]any{
		"month":    month,
		"iface":    "eth0",
		"hostname": "hk-edge",
		"source":   "vnstat",
		"tx_bytes": float64(192) * float64(1<<30),
		"rx_bytes": float64(10) * float64(1<<30),
		"rate_bps": 600e6,
	}
	rawBody, _ := json.Marshal(payload)
	req, _ := http.NewRequest(http.MethodPost, httpSrv.URL+"/api/probe/report", strings.NewReader(string(rawBody)))
	req.Header.Set("Authorization", "Bearer "+probe.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	respBytes, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("probe report failed: %d %s", resp.StatusCode, string(respBytes))
	}
	var pOut struct {
		OK                     bool    `json:"ok"`
		OverThreshold          bool    `json:"over_threshold"`
		NearThreshold          bool    `json:"near_threshold"`
		FastConfirm            bool    `json:"fast_confirm"`
		ThresholdPct           float64 `json:"threshold_pct"`
		RecommendedIntervalSec int     `json:"recommended_interval_sec"`
	}
	if err := json.Unmarshal(respBytes, &pOut); err != nil {
		t.Fatal(err)
	}
	if !pOut.OK || !pOut.OverThreshold || !pOut.NearThreshold || !pOut.FastConfirm || pOut.ThresholdPct != 95 || pOut.RecommendedIntervalSec != 10 {
		t.Fatalf("unexpected probe report response: %+v", pOut)
	}

	// 3. When dry_run=1, fast_confirm must be false.
	_ = st.SetSetting("dry_run", "1")
	req2, _ := http.NewRequest(http.MethodPost, httpSrv.URL+"/api/probe/report", strings.NewReader(string(rawBody)))
	req2.Header.Set("Authorization", "Bearer "+probe.Token)
	req2.Header.Set("Content-Type", "application/json")
	resp2, _ := http.DefaultClient.Do(req2)
	b2, _ := io.ReadAll(resp2.Body)
	resp2.Body.Close()
	_ = json.Unmarshal(b2, &pOut)
	if pOut.FastConfirm {
		t.Fatalf("expected fast_confirm=false during dry_run, got true")
	}

	// 4. With online probe + force_stop=1 + healthy headroom (100 GB @ 100 Mbps): overview reports realtime!
	_ = st.SetSettings(map[string]string{"dry_run": "0", "force_stop": "1"})
	_ = st.UpdateNetwork(acc.ID, map[string]any{"internet_max_bandwidth_out": 100})
	_ = st.UpdateAccountStatus(acc.ID, 100, "Running", time.Now().Unix(), map[string]any{
		"traffic_api_status":    "ok",
		"traffic_billing_month": month,
	})
	_, _ = st.RecordProbeReport(acc.ID, month, "eth0", "hk-edge", "vnstat", 105*float64(1<<30), 5*float64(1<<30), 10e6, time.Now())
	rec2 := httptest.NewRecorder()
	srv.overviewCharts(rec2)
	_ = json.Unmarshal(rec2.Body.Bytes(), &ov)
	if ov.Bars[0].ProtectionGrade != "realtime" || ov.Bars[0].DominantSource != "probe" || ov.Bars[0].ProbeOnlineCount != 1 {
		t.Fatalf("expected realtime grade with online probe + force_stop, got %+v", ov.Bars[0])
	}
}

func TestAutoThrottleConfigRestoreAndBatchBandwidthAPI(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SetAdminPassword("StrongPass123!")

	_ = st.SaveGroups([]app.AccountGroup{{
		GroupKey: "hk", AccessKeyID: "AK-B", AccessKeySecret: "SEC-B",
		RegionID: "cn-hongkong", MaxTraffic: 200,
	}})
	_ = st.UpsertAccount(app.Account{
		GroupKey: "hk", AccessKeyID: "AK-B", AccessKeySecret: "SEC-B",
		RegionID: "cn-hongkong", InstanceID: "i-bw-1", InstanceStatus: "Running", CloudPresence: "present",
		MaxTraffic: 200, PublicIPMode: "eip", EIPAllocationID: "eip-bw1", InternetChargeType: "PayByBandwidth", InternetBandwidth: 50,
	})
	accs, _ := st.LoadAccounts(false)
	accID := accs[0].ID

	stub := &featureStubCloud{}
	srv := New(st, t.TempDir(), "", "tok", stub)
	httpSrv := httptest.NewServer(srv.Handler())
	defer httpSrv.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	loginResp := postJSON(t, client, httpSrv.URL+"/index.php?action=login", map[string]any{"password": "StrongPass123!"}, nil)
	csrf := loginResp.Header.Get("X-CSRF-Token")
	loginResp.Body.Close()
	if loginResp.StatusCode != http.StatusOK || csrf == "" {
		t.Fatalf("login failed: status=%d csrf=%q", loginResp.StatusCode, csrf)
	}

	// 1. Invalid auto_throttle_percent >= traffic_threshold rejected with 400.
	badResp := postJSON(t, client, httpSrv.URL+"/index.php?action=save_config", map[string]any{
		"traffic_threshold":     90,
		"auto_throttle_enabled": true,
		"auto_throttle_percent": 92,
		"auto_throttle_mbps":    50,
	}, map[string]string{"X-CSRF-Token": csrf})
	badResp.Body.Close()
	if badResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected invalid auto_throttle_percent >= threshold to return 400, got %d", badResp.StatusCode)
	}

	// 2. Valid auto_throttle settings persisted.
	okResp := postJSON(t, client, httpSrv.URL+"/index.php?action=save_config", map[string]any{
		"traffic_threshold":     95,
		"auto_throttle_enabled": true,
		"auto_throttle_percent": 85,
		"auto_throttle_mbps":    40,
	}, map[string]string{"X-CSRF-Token": csrf})
	okResp.Body.Close()
	if okResp.StatusCode != http.StatusOK {
		t.Fatalf("expected valid save_config 200, got %d", okResp.StatusCode)
	}
	if st.GetSetting("auto_throttle_enabled", "") != "1" || st.GetSetting("auto_throttle_percent", "") != "85" || st.GetSetting("auto_throttle_mbps", "") != "40" {
		t.Fatalf("auto_throttle settings not persisted")
	}

	// 3. Seed throttle record & test restore_throttled_bandwidth endpoint.
	rawRec, _ := json.Marshal(worker.ThrottleRecord{OrigBandwidth: 500, ThrottledTo: 50, Month: "2026-12", At: time.Now().Unix()})
	_ = st.SetSetting(worker.ThrottleKey(accID), string(rawRec))
	resRestore := postJSON(t, client, httpSrv.URL+"/index.php?action=restore_throttled_bandwidth", map[string]any{"accountId": accID}, map[string]string{"X-CSRF-Token": csrf})
	resRestore.Body.Close()
	if resRestore.StatusCode != http.StatusOK || stub.bandwidth != 500 {
		t.Fatalf("restore_throttled_bandwidth failed: status=%d bw=%d", resRestore.StatusCode, stub.bandwidth)
	}
	if worker.ReadThrottleRecord(st, accID) != nil {
		t.Fatalf("expected throttle record cleared after manual restore")
	}

	// 4. Test batch_instance_action with op=modify_bandwidth.
	resBatch := postJSON(t, client, httpSrv.URL+"/index.php?action=batch_instance_action", map[string]any{
		"ids":       []int64{accID},
		"op":        "modify_bandwidth",
		"bandwidth": 120,
	}, map[string]string{"X-CSRF-Token": csrf})
	resBatch.Body.Close()
	if resBatch.StatusCode != http.StatusOK || stub.bandwidth != 120 {
		t.Fatalf("batch modify_bandwidth failed: status=%d bw=%d", resBatch.StatusCode, stub.bandwidth)
	}
}
