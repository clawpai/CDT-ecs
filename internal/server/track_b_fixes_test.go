package server

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/store"
)

func TestOverviewBeijingDaySlotPartialProbeAndBandwidthSum(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// Invalid traffic_threshold (>100) must clamp to 95.
	_ = st.SetSetting("traffic_threshold", "150")

	now := time.Date(2026, 12, 20, 14, 0, 0, 0, app.BeijingLocation)
	month := now.Format("2006-01")

	groups := []app.AccountGroup{
		{GroupKey: "g-hk", AccessKeyID: "AK-OV", AccessKeySecret: "SK-OV", RegionID: "cn-hongkong", MaxTraffic: 200, Remark: "HK"},
	}
	if err := st.SaveGroups(groups); err != nil {
		t.Fatal(err)
	}
	for _, acc := range []app.Account{
		{
			GroupKey: "g-hk", AccessKeyID: "AK-OV", AccessKeySecret: "SK-OV", RegionID: "cn-hongkong",
			InstanceID: "i-ov-1", InstanceStatus: "Running", CloudPresence: "present",
			MaxTraffic: 200, InternetBandwidth: 200, TrafficUsed: 40, TrafficAPIStatus: "ok", TrafficBillingMonth: month,
		},
		{
			GroupKey: "g-hk", AccessKeyID: "AK-OV", AccessKeySecret: "SK-OV", RegionID: "cn-hongkong",
			InstanceID: "i-ov-2", InstanceStatus: "Running", CloudPresence: "present",
			MaxTraffic: 200, InternetBandwidth: 300, TrafficUsed: 50, TrafficAPIStatus: "ok", TrafficBillingMonth: month,
		},
	} {
		if err := st.UpsertAccount(acc); err != nil {
			t.Fatal(err)
		}
	}
	accs, _ := st.LoadAccounts(false)
	id1, id2 := accs[0].ID, accs[1].ID

	// Partial probe: only i-ov-1 has an online probe reporting 60 GB (CMS=40), i-ov-2 has no probe (CMS=50).
	// Expected effective pool usage = max(40,60) + max(50,0) = 110 GB (NOT max(90, 60) = 90 GB).
	probes := map[int64]app.TrafficProbe{
		id1: {
			AccountID:    id1,
			InstanceID:   "i-ov-1",
			Enabled:      true,
			Online:       true,
			BillingMonth: month,
			EffectiveGB:  60,
			LastReportAt: now.Unix() - 15,
		},
	}

	// Seed traffic_daily across 3 Beijing calendar days with late-evening timestamps
	// that previously broke Go integer truncation toward zero (e.g., yesterday 23:00 BJ).
	day0 := time.Date(2026, 12, 20, 13, 30, 0, 0, app.BeijingLocation).Unix()
	day1 := time.Date(2026, 12, 19, 23, 0, 0, 0, app.BeijingLocation).Unix()
	day2 := time.Date(2026, 12, 18, 23, 0, 0, 0, app.BeijingLocation).Unix()
	for _, row := range []struct {
		id  int64
		val float64
		ts  int64
	}{
		{id1, 10, day2}, {id1, 25, day1}, {id1, 40, day0},
		{id2, 20, day2}, {id2, 30, day1}, {id2, 50, day0},
	} {
		if _, err := st.DB.Exec(`INSERT INTO traffic_daily(account_id,traffic,recorded_at) VALUES(?,?,?)`, row.id, row.val, row.ts); err != nil {
			t.Fatal(err)
		}
	}

	srv := New(st, t.TempDir(), "", "tok", nil)
	pools := srv.pools(groups, accs, probes, now)
	if len(pools) != 1 {
		t.Fatalf("expected 1 pool, got %d", len(pools))
	}
	p := pools[0]
	if p.Used != 110 || p.CMS != 90 || p.Probe != 60 {
		t.Fatalf("partial-probe pool undercounted: used=%v cms=%v probe=%v (want 110, 90, 60)", p.Used, p.CMS, p.Probe)
	}
	if p.ThresholdGB != 190 {
		t.Fatalf("expected traffic_threshold clamped to 95%% (190 GB), got %v", p.ThresholdGB)
	}
	if p.MaxBandwidthMbps != 500 {
		t.Fatalf("expected summed non-shared concurrent bandwidth 500 Mbps, got %d", p.MaxBandwidthMbps)
	}
	if p.Today == nil || *p.Today != 35 {
		t.Fatalf("expected Today=(40-25)+(50-30)=35 GB, got %v", p.Today)
	}
	if p.Yesterday == nil || *p.Yesterday != 25 {
		t.Fatalf("expected Yesterday=(25-10)+(30-20)=25 GB, got %v", p.Yesterday)
	}
	// Delayed grade note must use calm passive wording (no forceful "建议安装 15s 实时探针").
	if p.ProtectionGrade != "delayed" {
		t.Fatalf("expected delayed grade for 1/2 probes with large headroom, got %q (%q)", p.ProtectionGrade, p.ProtectionNote)
	}
	if strings.Contains(p.ProtectionNote, "建议安装") || !strings.Contains(p.ProtectionNote, "当前使用云端账单与监控采样") {
		t.Fatalf("unexpected delayed protection note: %q", p.ProtectionNote)
	}

	// Shared bandwidth package keeps max bandwidth instead of summing.
	st.Observe(accs[0], now, store.Observation{Mode: "共享带宽 · 按小时主流量", LastGood: now.Unix(), Rate: 5})
	poolsShared := srv.pools(groups, accs, probes, now)
	if poolsShared[0].MaxBandwidthMbps != 300 || !poolsShared[0].SharedBandwidth {
		t.Fatalf("expected shared bandwidth pool to keep max 300 Mbps, got %d (shared=%v)", poolsShared[0].MaxBandwidthMbps, poolsShared[0].SharedBandwidth)
	}
}

func TestOpsV3CrossInstanceDiskRejectionLoopbackPublicURLAndClientIPGuard(t *testing.T) {
	var createdSnap, resetCalled, authSGCalled, runCmdCalled bool
	srv, cookie, cleanup := newV3TestServer(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("Action") == "" {
			_ = r.ParseForm()
			q = r.Form
		}
		switch q.Get("Action") {
		case "DescribeDisks":
			_, _ = w.Write([]byte(`{"Disks":{"Disk":[{"DiskId":"d-own-1","Type":"system","Status":"In_use","Size":40}]}}`))
		case "DescribeSnapshots":
			_, _ = w.Write([]byte(`{"Snapshots":{"Snapshot":[{"SnapshotId":"s-own-1","SourceDiskId":"d-own-1","Status":"accomplished"},{"SnapshotId":"s-other-1","SourceDiskId":"d-foreign-9","Status":"accomplished"}]}}`))
		case "CreateSnapshot":
			createdSnap = true
			_, _ = w.Write([]byte(`{"SnapshotId":"s-new-1"}`))
		case "ResetDisk":
			resetCalled = true
			_, _ = w.Write([]byte(`{"RequestId":"ok"}`))
		case "AuthorizeSecurityGroup":
			authSGCalled = true
			_, _ = w.Write([]byte(`{"RequestId":"ok"}`))
		case "RunCommand":
			runCmdCalled = true
			_, _ = w.Write([]byte(`{"InvokeId":"t-1","CommandId":"c-1"}`))
		default:
			_, _ = w.Write([]byte(`{"RequestId":"ok"}`))
		}
	})
	defer cleanup()

	_ = srv.Store.UpsertAccount(app.Account{
		AccessKeyID: "LTAI5tTestV3Key00", AccessKeySecret: "SecretV3TestKey00",
		RegionID: "cn-hongkong", InstanceID: "i-own-1", InstanceStatus: "Stopped", SecurityGroupID: "sg-1",
	})
	accs, _ := srv.Store.LoadAccounts(false)
	id := accs[0].ID

	// 1. Cross-instance diskId must be rejected by createTempSnapshot.
	code, _ := doAPIJSON(t, srv, cookie, "create_temp_snapshot", map[string]any{
		"accountId": id, "diskId": "d-foreign-9",
	})
	if code != http.StatusBadRequest || createdSnap {
		t.Fatalf("create_temp_snapshot accepted foreign diskId: code=%d created=%v", code, createdSnap)
	}

	// 2. Cross-instance diskId must be rejected by resetDiskSnapshot.
	code, _ = doAPIJSON(t, srv, cookie, "reset_disk_snapshot", map[string]any{
		"accountId": id, "diskId": "d-foreign-9", "snapshotId": "s-other-1",
	})
	if code != http.StatusBadRequest || resetCalled {
		t.Fatalf("reset_disk_snapshot accepted foreign diskId: code=%d reset=%v", code, resetCalled)
	}

	// 3. Snapshot whose SourceDiskID != diskID must be rejected by resetDiskSnapshot.
	code, _ = doAPIJSON(t, srv, cookie, "reset_disk_snapshot", map[string]any{
		"accountId": id, "diskId": "d-own-1", "snapshotId": "s-other-1",
	})
	if code != http.StatusBadRequest || resetCalled {
		t.Fatalf("reset_disk_snapshot accepted mismatched snapshot SourceDiskId: code=%d reset=%v", code, resetCalled)
	}

	// 4. Valid attached disk + matching snapshot succeeds.
	code, _ = doAPIJSON(t, srv, cookie, "reset_disk_snapshot", map[string]any{
		"accountId": id, "diskId": "d-own-1", "snapshotId": "s-own-1",
	})
	if code != http.StatusOK || !resetCalled {
		t.Fatalf("expected valid reset_disk_snapshot 200, got code=%d reset=%v", code, resetCalled)
	}

	// 5. useClientIp from private/loopback remoteIP must be rejected with clear Chinese error.
	raw, _ := json.Marshal(map[string]any{
		"accountId": id, "direction": "ingress", "ipProtocol": "tcp", "portRange": "22", "useClientIp": true,
	})
	sgReq := httptest.NewRequest(http.MethodPost, "/api?action=add_security_group_rule", bytes.NewReader(raw))
	sgReq.RemoteAddr = "127.0.0.1:44444"
	sgReq.Header.Set("Content-Type", "application/json")
	sgReq.Header.Set("X-CSRF-Token", "test-csrf-v3")
	sgReq.AddCookie(cookie)
	sgRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(sgRec, sgReq)
	if sgRec.Code != http.StatusBadRequest || authSGCalled || !strings.Contains(sgRec.Body.String(), "反向代理") {
		t.Fatalf("expected private useClientIp rejected with reverse-proxy guidance, got %d %s", sgRec.Code, sgRec.Body.String())
	}

	// 6. cloudAssistantExec install_probe / uninstall_probe must require explicit non-loopback public_url.
	_ = srv.Store.SetInstanceStatus(id, "Running")
	_ = srv.Store.SetSetting("cloud_assistant_enabled", "1")
	for _, badURL := range []string{"", "http://localhost:43211", "http://127.0.0.1:43211", "http://[::1]:43211"} {
		_ = srv.Store.SetSetting("public_url", badURL)
		for _, tpl := range []string{"install_probe", "uninstall_probe"} {
			code, _ = doAPIJSON(t, srv, cookie, "cloud_assistant_exec", map[string]any{
				"accountId": id, "template": tpl,
			})
			if code != http.StatusBadRequest || runCmdCalled {
				t.Fatalf("expected %s with public_url=%q rejected (400), got %d runCmd=%v", tpl, badURL, code, runCmdCalled)
			}
		}
	}

	// 7. operationLocked instance rejects mutating v3 ops with 409.
	_ = srv.Store.MarkReleasing(id)
	code, _ = doAPIJSON(t, srv, cookie, "modify_instance_attr", map[string]any{
		"accountId": id, "instanceName": "new-name",
	})
	if code != http.StatusConflict {
		t.Fatalf("expected 409 for Releasing instance in modify_instance_attr, got %d", code)
	}
}

func TestProbeLockDirPOSIXOffsetLockAndSharedBWRxSanity(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	srv := New(st, t.TempDir(), "", "tok", nil)

	// 1. Install script prefers /run/ecs-traffic-probe/lock (0700) with $STATE_DIR/lock fallback (never /tmp), creates STATE_DIR 0700 before locking, and passes sh -n.
	rec := httptest.NewRecorder()
	srv.handleProbeInstallScript(rec, httptest.NewRequest(http.MethodGet, "/probe/install.sh", nil))
	script := rec.Body.String()
	if strings.Contains(script, "/tmp/ecs-traffic-probe.lock") || strings.Contains(script, "/tmp/") {
		t.Fatal("probe install script must not reference world-writable /tmp lock paths")
	}
	if !strings.Contains(script, `RUN_LOCK_ROOT="/run/ecs-traffic-probe"`) || !strings.Contains(script, `LOCK_DIR="${RUN_LOCK_ROOT}/lock"`) {
		t.Fatal("probe install script missing preferred tmpfs root-owned /run/ecs-traffic-probe/lock")
	}
	if !strings.Contains(script, `LOCK_DIR="${STATE_DIR}/lock"`) {
		t.Fatal("probe install script missing $STATE_DIR/lock fallback when /run is unavailable")
	}
	if !strings.Contains(script, "mkdir -p \"$STATE_DIR\"\nchmod 700 \"$STATE_DIR\"") {
		t.Fatal("probe script must ensure STATE_DIR exists with mode 700 before locking")
	}
	// Verify both outer installer script and embedded agent script pass POSIX sh -n.
	cmd := exec.Command("sh", "-n")
	cmd.Stdin = strings.NewReader(script)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("outer probe script failed sh -n: %v\n%s", err, out)
	}
	startMarker := "cat > \"$AGENT_BIN\" <<'AGENT'\n"
	sIdx := strings.Index(script, startMarker)
	eIdx := strings.Index(script[sIdx+len(startMarker):], "\nAGENT\n")
	if sIdx < 0 || eIdx < 0 {
		t.Fatal("failed to extract embedded agent script")
	}
	agentScript := script[sIdx+len(startMarker) : sIdx+len(startMarker)+eIdx]
	cmd2 := exec.Command("sh", "-n")
	cmd2.Stdin = strings.NewReader(agentScript)
	if out, err := cmd2.CombinedOutput(); err != nil {
		t.Fatalf("embedded agent script failed sh -n: %v\n%s", err, out)
	}

	// 2. Seed shared_bw instance and test initial offset_gb lock + rx jump sanity.
	_ = st.SaveGroups([]app.AccountGroup{{GroupKey: "g1", AccessKeyID: "AK-P", AccessKeySecret: "SK-P", RegionID: "cn-hongkong", MaxTraffic: 200}})
	_ = st.UpsertAccount(app.Account{
		GroupKey: "g1", AccessKeyID: "AK-P", AccessKeySecret: "SK-P", RegionID: "cn-hongkong",
		InstanceID: "i-p1", InstanceStatus: "Running", CloudPresence: "present",
		MaxTraffic: 200, InternetBandwidth: 10,
	})
	accs, _ := st.LoadAccounts(false)
	accID := accs[0].ID
	probe, err := st.EnsureProbeWithMode(accID, "i-p1", false, "shared_bw")
	if err != nil {
		t.Fatal(err)
	}
	month := app.BillingNow(time.Now()).Format("2006-01")

	sendReport := func(payload map[string]any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/api/probe/report", bytes.NewReader(raw))
		req.Header.Set("Authorization", "Bearer "+probe.Token)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		srv.Handler().ServeHTTP(w, req)
		return w
	}

	// First report accepts initial offset_gb=10 + rx=5 GiB -> effective 15 GiB.
	r1 := sendReport(map[string]any{"month": month, "iface": "eth0", "source": "procfs", "tx_bytes": float64(1 << 30), "rx_bytes": float64(5 * (1 << 30)), "offset_gb": 10.0})
	if r1.Code != http.StatusOK {
		t.Fatalf("initial report failed: %d %s", r1.Code, r1.Body.String())
	}
	p1, _ := st.GetProbeByAccount(accID)
	if p1.CalibrationOffsetBytes != 10*(1<<30) || p1.EffectiveGB < 14.9 {
		t.Fatalf("initial offset not applied: %+v", p1)
	}

	// Subsequent report trying to reset offset_gb=0 must NOT overwrite calibration or reduce effective_gb.
	r2 := sendReport(map[string]any{"month": month, "iface": "eth0", "source": "procfs", "tx_bytes": float64(1 << 30), "rx_bytes": float64(5 * (1 << 30)), "offset_gb": 0.0})
	if r2.Code != http.StatusOK {
		t.Fatalf("second report failed: %d %s", r2.Code, r2.Body.String())
	}
	p2, _ := st.GetProbeByAccount(accID)
	if p2.CalibrationOffsetBytes != 10*(1<<30) || p2.EffectiveGB < 14.9 {
		t.Fatalf("subsequent probe report overwrote calibration offset: %+v", p2)
	}

	// Sudden impossible RX jump in shared_bw mode (10 Mbps link jumping +50 GiB in 1s) must be rejected with 422.
	r3 := sendReport(map[string]any{"month": month, "iface": "eth0", "source": "procfs", "tx_bytes": float64(1 << 30), "rx_bytes": float64(55 * (1 << 30))})
	if r3.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on impossible shared_bw rx jump, got %d %s", r3.Code, r3.Body.String())
	}
}

func TestReleaseCheckMountLongestPrefixUnescapeAndCustomImage(t *testing.T) {
	app.SetAllowLoopbackForTest(true)
	t.Cleanup(func() { app.SetAllowLoopbackForTest(false) })

	mkProbe := func(env map[string]string, files map[string]string) deployEnvProbe {
		return deployEnvProbe{
			getenv: func(k string) string { return env[k] },
			fileExists: func(p string) bool {
				_, ok := files[p]
				return ok
			},
			readFile: func(p string) ([]byte, error) {
				v, ok := files[p]
				if !ok {
					return nil, os.ErrNotExist
				}
				return []byte(v), nil
			},
			getwd: func() (string, error) { return "/app", nil },
		}
	}

	// 1. Parent mount /var/lib recognized as persistent for /var/lib/ecs-controller, while sibling /var/lib-other is ignored.
	depParent := detectDeploymentWith("/var/lib/ecs-controller", mkProbe(nil, map[string]string{
		"/.dockerenv": "",
		"/proc/self/mountinfo": strings.Join([]string{
			"10 1 0:1 / / rw - overlay overlay rw",
			"20 10 8:1 /host/varlib /var/lib rw - ext4 /dev/sda1 rw",
			"21 10 8:1 /host/other /var/lib-other rw - ext4 /dev/sda1 rw",
		}, "\n"),
	}))
	if !depParent.DataMounted || depParent.DataMountType != "bind_mount" {
		t.Fatalf("expected parent /var/lib mount recognized as bind_mount, got %+v", depParent)
	}

	// 2. Octal-escaped space (\040) in mount point recognized via longest-prefix matching.
	depSpace := detectDeploymentWith("/mnt/my data/ecs", mkProbe(nil, map[string]string{
		"/.dockerenv": "",
		"/proc/self/mountinfo": strings.Join([]string{
			"10 1 0:1 / / rw - overlay overlay rw",
			`25 10 8:1 /srv/my\040data /mnt/my\040data rw - ext4 /dev/sda1 rw`,
		}, "\n"),
	}))
	if !depSpace.DataMounted || depSpace.DataMountType != "bind_mount" {
		t.Fatalf("expected octal-escaped mount path recognized as bind_mount, got %+v", depSpace)
	}

	// 3. tmpfs child mount over /var/lib is ephemeral (longest-prefix wins).
	depTmpfs := detectDeploymentWith("/var/lib/ecs-controller", mkProbe(nil, map[string]string{
		"/.dockerenv": "",
		"/proc/self/mountinfo": strings.Join([]string{
			"10 1 0:1 / / rw - overlay overlay rw",
			"20 10 8:1 /host/varlib /var/lib rw - ext4 /dev/sda1 rw",
			"22 20 0:99 / /var/lib/ecs-controller rw - tmpfs tmpfs rw",
		}, "\n"),
	}))
	if depTmpfs.DataMounted || depTmpfs.DataMountType != "ephemeral" {
		t.Fatalf("expected tmpfs child mount to be ephemeral, got %+v", depTmpfs)
	}

	// 4. Custom GHCR image queries custom repo+tag; non-GHCR registry skips GHCR cleanly.
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	origVer, origCommit := app.Version, app.Commit
	defer func() { app.Version, app.Commit = origVer, origCommit }()
	app.Version = "sha-11112222"
	app.Commit = "1111222233334444555566667777888899990000"

	var sawCustomScope, sawCustomManifest bool
	ghcrHits := 0
	ghcrSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ghcrHits++
		switch {
		case r.URL.Path == "/token":
			if r.URL.Query().Get("scope") == "repository:myorg/my-ecs:pull" {
				sawCustomScope = true
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"token": "tok"})
		case r.Method == http.MethodHead && r.URL.Path == "/v2/myorg/my-ecs/manifests/stable":
			sawCustomManifest = true
			w.Header().Set("Docker-Content-Digest", "sha256:new999")
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodHead && r.URL.Path == "/v2/myorg/my-ecs/manifests/sha-11112222":
			w.Header().Set("Docker-Content-Digest", "sha256:old111")
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ghcrSrv.Close()

	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"workflow_runs": []map[string]any{{"head_sha": "9999888877776666555544443333222211110000", "updated_at": "2026-12-20T01:00:00Z", "head_commit": map[string]any{"message": "release"}}},
		})
	}))
	defer ghSrv.Close()

	srv := New(st, t.TempDir(), "", "tok", nil)
	srv.ReleaseGHCRBaseURL = ghcrSrv.URL
	srv.ReleaseGitHubAPIBaseURL = ghSrv.URL

	t.Setenv("ECS_IMAGE", "ghcr.io/MyOrg/My-ECS:stable")
	relCustom := srv.getReleaseStatus(context.Background(), true, false)
	if !sawCustomScope || !sawCustomManifest || !relCustom.UpdateAvailable || relCustom.ContainerPageURL != "https://github.com/myorg/pkgs/container/my-ecs" {
		t.Fatalf("custom GHCR image check failed: scope=%v manifest=%v rel=%+v", sawCustomScope, sawCustomManifest, relCustom)
	}

	// Non-GHCR custom registry must skip GHCR without hitting ghcrSrv.
	srv.releaseMu.Lock()
	srv.releaseCache = nil
	srv.releaseMu.Unlock()
	hitsBefore := ghcrHits
	t.Setenv("ECS_IMAGE", "registry.cn-hangzhou.aliyuncs.com/myns/ecs:latest")
	relMirror := srv.getReleaseStatus(context.Background(), true, false)
	if ghcrHits != hitsBefore || relMirror.Source != "github" || relMirror.Error != "" {
		t.Fatalf("non-GHCR registry should skip GHCR cleanly: hits=%d->%d rel=%+v", hitsBefore, ghcrHits, relMirror)
	}
}

func TestHeadRootV1Auth401Vs403PerIPLockoutRateCapAndNotificationPreserve(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SetAdminPassword("AdminPass123!")

	tplDir := t.TempDir()
	tplPath := filepath.Join(tplDir, "template.html")
	if err := os.WriteFile(tplPath, []byte("<!doctype html><html><body>hello</body></html>"), 0600); err != nil {
		t.Fatal(err)
	}
	srv := New(st, t.TempDir(), tplPath, "setup-tok", &featureStubCloud{})

	// 1. Non-gzip HEAD / must return 200 OK with empty body and Content-Length header.
	headReq := httptest.NewRequest(http.MethodHead, "/", nil)
	headRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(headRec, headReq)
	if headRec.Code != http.StatusOK || headRec.Body.Len() != 0 || headRec.Header().Get("Content-Length") == "" {
		t.Fatalf("non-gzip HEAD / failed: code=%d bodyLen=%d cl=%q", headRec.Code, headRec.Body.Len(), headRec.Header().Get("Content-Length"))
	}

	// 2. /api/v1/instances/{id}/action: missing/invalid API key -> 401; valid read-only key -> 403.
	readKey, _, err := st.CreateAPIKey("reader", "read")
	if err != nil {
		t.Fatal(err)
	}
	for _, tok := range []string{"", "ecsk_invalid_key"} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/instances/1/action", strings.NewReader(`{"action":"stop"}`))
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("invalid/missing key (%q) expected 401 on v1 action, got %d", tok, rec.Code)
		}
	}
	reqRead := httptest.NewRequest(http.MethodPost, "/api/v1/instances/1/action", strings.NewReader(`{"action":"stop"}`))
	reqRead.Header.Set("Authorization", "Bearer "+readKey)
	recRead := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recRead, reqRead)
	if recRead.Code != http.StatusForbidden {
		t.Fatalf("read-only key expected 403 on v1 action, got %d", recRead.Code)
	}

	// 3. Per-IP auth failure lockout must NOT block a different legitimate IP.
	for i := 0; i < 12; i++ {
		badLogin := httptest.NewRequest(http.MethodPost, "/index.php?action=login", strings.NewReader(`{"password":"wrong"}`))
		badLogin.RemoteAddr = "198.51.100.77:12345"
		srv.Handler().ServeHTTP(httptest.NewRecorder(), badLogin)
	}
	goodLogin := httptest.NewRequest(http.MethodPost, "/index.php?action=login", strings.NewReader(`{"password":"AdminPass123!"}`))
	goodLogin.RemoteAddr = "203.0.113.88:54321"
	goodRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(goodRec, goodLogin)
	if goodRec.Code != http.StatusOK || !strings.Contains(goodRec.Body.String(), `"success":true`) {
		t.Fatalf("auth failures from another IP blocked legitimate login: %d %s", goodRec.Code, goodRec.Body.String())
	}

	// 4. remoteIP falls back to rawRemoteIP when all XFF entries are trusted.
	xffReq := httptest.NewRequest(http.MethodGet, "/", nil)
	xffReq.RemoteAddr = "127.0.0.1:43211"
	xffReq.Header.Set("X-Forwarded-For", "127.0.0.99, 127.0.0.1")
	if got := srv.remoteIP(xffReq); got != "127.0.0.1" {
		t.Fatalf("all-trusted XFF should fall back to rawRemoteIP 127.0.0.1, got %q", got)
	}

	// 5. rateBuckets cardinality stays bounded <= maxRateBuckets.
	for i := 0; i < maxRateBuckets+500; i++ {
		srv.recordRate("flood:"+string(rune('a'+(i%26)))+":"+time.Duration(i).String(), time.Minute)
	}
	srv.rateMu.Lock()
	bucketCount := len(srv.rateBuckets)
	srv.rateMu.Unlock()
	if bucketCount > maxRateBuckets {
		t.Fatalf("rateBuckets exceeded cap %d: got %d", maxRateBuckets, bucketCount)
	}

	// 6. Tightened validBrandLogoURL rejects private IPs, userinfo, quotes, whitespace.
	for _, badLogo := range []string{
		"https://127.0.0.1/a.png",
		"https://169.254.169.254/a.png",
		"https://10.0.0.1/a.png",
		"https://user:pass@example.com/a.png",
		`https://example.com/a"b.png`,
		"https://example.com/a b.png",
	} {
		if validBrandLogoURL(badLogo) {
			t.Fatalf("validBrandLogoURL must reject %q", badLogo)
		}
	}

	// 7. Partial Notification save preserves omitted webhook.body, bark.sound, bark.group.
	if err := srv.saveConfig(map[string]any{
		"Notification": map[string]any{
			"webhook": map[string]any{"enabled": true, "url": "https://hooks.example.com/a", "body": `{"msg":"{{summary}}"}`},
			"bark":    map[string]any{"enabled": true, "url": "https://api.day.app", "group": "ProdAlerts", "sound": "bell"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := srv.saveConfig(map[string]any{
		"Notification": map[string]any{
			"webhook": map[string]any{"enabled": false},
			"bark":    map[string]any{"enabled": false},
		},
	}); err != nil {
		t.Fatal(err)
	}
	settings := st.Settings()
	if settings["notify_wh_body"] != `{"msg":"{{summary}}"}` || settings["notify_bark_group"] != "ProdAlerts" || settings["notify_bark_sound"] != "bell" {
		t.Fatalf("partial Notification save wiped omitted fields: body=%q group=%q sound=%q", settings["notify_wh_body"], settings["notify_bark_group"], settings["notify_bark_sound"])
	}
}

func TestBackupRestoreStepUpAndFullTransientScrub(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SetAdminPassword("admin-secret-999")
	_ = st.CreateSessionWithMeta("sess-bkp", "csrf-bkp", "203.0.113.5", "UA", time.Hour)

	// Seed transient runtime tables that must never leak into exported snapshots.
	_ = st.CreateTask("t-scrub-1", "p-1", "g1", "cn-hongkong", "ecs.c6.large", map[string]any{"loginPassword": "TransientRootPass!1"})
	_ = st.EnqueueJob("job-scrub-1", "delete_ddns", "1", map[string]any{"x": 1})
	_, _ = st.DB.Exec(`INSERT INTO deliveries(event_key,channel,payload,next_at,created,done) VALUES('ev1','tg','{}',0,0,0)`)
	_, _ = st.DB.Exec(`INSERT INTO eip_replacements(account_id,instance_id,region_id,state,created_at,updated_at) VALUES(1,'i-1','cn-hongkong','running',0,0)`)
	_, _ = st.DB.Exec(`INSERT INTO telegram_bot_state(key,value) VALUES('offset','123')`)
	_, _ = st.DB.Exec(`INSERT INTO handoff_members(account_id,rotation_id,priority,revision) VALUES(1,1,1,1)`)

	srv := New(st, t.TempDir(), "", "tok", nil)

	// Export backup while session is fresh.
	createReq := httptest.NewRequest(http.MethodPost, "/index.php?action=create_backup", strings.NewReader(`{"password":"backup-pass-123"}`))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.Header.Set("X-CSRF-Token", "csrf-bkp")
	createReq.AddCookie(&http.Cookie{Name: "ecs_session", Value: "sess-bkp"})
	createRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusOK {
		t.Fatalf("create_backup failed: %d %s", createRec.Code, createRec.Body.String())
	}
	blob := createRec.Body.Bytes()

	// Verify all 6 transient runtime tables were scrubbed to 0 rows.
	extracted, err := extractBackup(blob, "backup-pass-123", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	snapDB, err := sql.Open("sqlite", extracted.SnapshotPath)
	if err != nil {
		t.Fatal(err)
	}
	defer snapDB.Close()
	for _, tbl := range []string{"ecs_create_tasks", "jobs", "deliveries", "eip_replacements", "telegram_bot_state", "handoff_members"} {
		var n int
		if err := snapDB.QueryRow(`SELECT COUNT(*) FROM ` + tbl).Scan(&n); err != nil {
			t.Fatalf("query %s: %v", tbl, err)
		}
		if n != 0 {
			t.Fatalf("expected 0 rows in scrubbed table %s, got %d", tbl, n)
		}
	}

	// Age session > 15m: restore_backup without current_password MUST return 403.
	res, err := st.DB.Exec(`UPDATE sessions SET created_at=?`, time.Now().Add(-20*time.Minute).Unix())
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		t.Fatalf("expected 1 session aged, updated %d", n)
	}
	doRestore := func(curPass string) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		_ = mw.WriteField("password", "backup-pass-123")
		if curPass != "" {
			_ = mw.WriteField("current_password", curPass)
		}
		fw, _ := mw.CreateFormFile("backup", "b.ecsbkp")
		_, _ = io.Copy(fw, bytes.NewReader(blob))
		_ = mw.Close()
		req := httptest.NewRequest(http.MethodPost, "/index.php?action=restore_backup", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("X-CSRF-Token", "csrf-bkp")
		req.AddCookie(&http.Cookie{Name: "ecs_session", Value: "sess-bkp"})
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		return rec
	}

	if rec := doRestore(""); rec.Code != http.StatusForbidden {
		t.Fatalf("stale restore without current_password expected 403, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := doRestore("wrong-pass"); rec.Code != http.StatusForbidden {
		t.Fatalf("stale restore with wrong current_password expected 403, got %d", rec.Code)
	}
	if rec := doRestore("admin-secret-999"); rec.Code != http.StatusOK {
		t.Fatalf("stale restore with valid current_password expected 200, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestDryRunGuardsPrePaidWizardExclusionsAndHumanPauseLog(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SetSetting("admin_password_hash", "dummy")
	_ = st.SaveGroups([]app.AccountGroup{
		{GroupKey: "g-cn", AccessKeyID: "ak-cn", AccessKeySecret: "sk-cn", RegionID: "cn-hangzhou", SiteType: "china", MaxTraffic: 20},
	})
	_ = st.UpsertAccount(app.Account{
		GroupKey: "g-cn", AccessKeyID: "ak-cn", AccessKeySecret: "sk-cn", RegionID: "cn-hangzhou", SiteType: "china",
		InstanceID: "i-prepaid-1", InstanceChargeType: "PrePaid", InstanceStatus: "Running", CloudPresence: "present",
		PublicIPMode: "eip", EIPAllocationID: "eip-1", EIPManaged: true, SoftBreakerState: "eip_unbound",
	})
	accs, _ := st.LoadAccounts(false)
	id := accs[0].ID
	tpl, _ := st.SaveSpotTemplate(app.SpotTemplate{AccountID: id, GroupKey: "g-cn", RegionID: "cn-hangzhou", InstanceType: "ecs.c6.large", Enabled: true})

	srv := New(st, t.TempDir(), "", "tok", &featureStubCloud{})

	// 1. PrePaid excluded from nonStopCharging count in rotationWizardPreflight & StopCharging assignment in applyRotationWizard.
	preRec := authedJSONPost(t, srv, "rotation_wizard_preflight", map[string]any{"memberIds": []int64{id}})
	var preOut struct {
		Data struct {
			NonStopChargingCount int `json:"nonStopChargingCount"`
		} `json:"data"`
	}
	_ = json.Unmarshal(preRec.Body.Bytes(), &preOut)
	if preRec.Code != http.StatusOK || preOut.Data.NonStopChargingCount != 0 {
		t.Fatalf("PrePaid instance should be excluded from nonStopChargingCount, got code=%d count=%d", preRec.Code, preOut.Data.NonStopChargingCount)
	}
	appRec := authedJSONPost(t, srv, "apply_rotation_wizard", map[string]any{
		"applyStopCharging": true,
		"group": map[string]any{
			"name": "PrePaid组", "mode": "shift", "enabled": true, "shiftHours": 12,
			"members": []map[string]any{{"accountId": id, "priority": 1, "startTime": "00:00", "endTime": "24:00"}},
		},
	})
	if appRec.Code != http.StatusOK {
		t.Fatalf("apply_rotation_wizard failed: %d %s", appRec.Code, appRec.Body.String())
	}
	accAfter, _ := st.Account(id, false)
	if accAfter.PreferredStopMode == "StopCharging" {
		t.Fatalf("PrePaid instance must not be assigned StopCharging by wizard")
	}

	// 2. Human-readable maintenance pause log (no raw "1440 分钟").
	mRec := httptest.NewRecorder()
	srv.maintenance(mRec, map[string]any{"id": float64(id), "minutes": float64(1440)})
	if mRec.Code != http.StatusOK {
		t.Fatalf("maintenance failed: %d", mRec.Code)
	}
	logs := st.Logs("action", 5)
	if len(logs) == 0 || strings.Contains(logs[0]["message"].(string), "1440 分钟") || !strings.Contains(logs[0]["message"].(string), "1 天") {
		t.Fatalf("expected human-readable pause duration log, got %+v", logs)
	}

	// 3. Dry-Run blocks mutating control/features/batch modify_bandwidth/refresh missing purge.
	_ = st.SetSetting("dry_run", "1")
	for _, tc := range []struct {
		action string
		body   map[string]any
	}{
		{"control_instance", map[string]any{"accountId": id, "action": "stop"}},
		{"delete_instance", map[string]any{"accountId": id}},
		{"replace_instance_ip", map[string]any{"accountId": id}},
		{"reboot_instance", map[string]any{"accountId": id}},
		{"modify_bandwidth", map[string]any{"accountId": id, "bandwidth": 50}},
		{"restore_throttled_bandwidth", map[string]any{"accountId": id}},
		{"recover_soft_breaker", map[string]any{"accountId": id}},
		{"trigger_spot_rebuild", map[string]any{"id": tpl.ID}},
		{"batch_instance_action", map[string]any{"ids": []int64{id}, "op": "modify_bandwidth", "bandwidth": 50}},
	} {
		rec := authedJSONPost(t, srv, tc.action, tc.body)
		if rec.Code != http.StatusConflict {
			t.Fatalf("dry_run=1 expected 409 for %s, got %d: %s", tc.action, rec.Code, rec.Body.String())
		}
	}

	// refreshAccount cloud-missing purge is blocked under dry_run=1 and retains account.
	srv.CloudFactory = func(app.Account) cloud.Client { return &fakeMissingInstanceClient{} }
	refRec := httptest.NewRecorder()
	srv.refreshAccount(refRec, map[string]any{"accountId": id})
	if refRec.Code != http.StatusConflict {
		t.Fatalf("dry_run=1 refreshAccount missing expected 409, got %d", refRec.Code)
	}
	if accStill, err := st.Account(id, false); err != nil || accStill == nil {
		t.Fatalf("dry_run=1 refreshAccount must not purge missing account: err=%v", err)
	}
}
