package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/store"
)

func extractEmbeddedProbeAgent(t *testing.T, script string) string {
	t.Helper()
	startMarker := "cat > \"$AGENT_BIN\" <<'AGENT'\n"
	sIdx := strings.Index(script, startMarker)
	if sIdx < 0 {
		t.Fatal("failed to locate embedded agent start marker")
	}
	rest := script[sIdx+len(startMarker):]
	eIdx := strings.Index(rest, "\nAGENT\n")
	if eIdx < 0 {
		t.Fatal("failed to locate embedded agent end marker")
	}
	return rest[:eIdx]
}

func TestPass3ProbeScriptBulletproofingAndRuntimeChecks(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	srv := New(st, t.TempDir(), "", "tok", nil)

	rec := httptest.NewRecorder()
	srv.handleProbeInstallScript(rec, httptest.NewRequest(http.MethodGet, "/probe/install.sh", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for install.sh, got %d", rec.Code)
	}
	script := rec.Body.String()
	agent := extractEmbeddedProbeAgent(t, script)

	// Forbidden legacy patterns.
	for _, bad := range []string{
		"/tmp/ecs-traffic-probe",
		"/tmp/",
		"ip route show default",
		`[ "$CUR_CPU_TOTAL" -gt`,
		`cat > "$STATE_FILE" <<EOF`,
	} {
		if strings.Contains(script, bad) {
			t.Errorf("probe install script must not contain %q", bad)
		}
	}

	// Required Pass-3 security & portability invariants across installer + embedded agent.
	for _, want := range []string{
		// P0-2: reboot-safe /run/ecs-traffic-probe/lock (0700) + $STATE_DIR/lock fallback + atomic pid/ts + stale recovery
		`RUN_LOCK_ROOT="/run/ecs-traffic-probe"`,
		`chmod 700 "$RUN_LOCK_ROOT"`,
		`LOCK_DIR="${RUN_LOCK_ROOT}/lock"`,
		`LOCK_DIR="${STATE_DIR}/lock"`,
		`mv -f "$LOCK_DIR/.pid.$$" "$LOCK_DIR/pid"`,
		`mv -f "$LOCK_DIR/.ts.$$" "$LOCK_DIR/ts"`,
		`case "$LOCK_TS" in ''|*[!0-9]*) LOCK_TS=0 ;; esac`,
		`kill -0 "$LOCK_PID" 2>/dev/null`,
		`"$LOCK_TS" -gt "$NOW"`,
		`-ge 55`,
		`find "$LOCK_DIR" -maxdepth 0 -mmin +1`,
		`rmdir "$RUN_LOCK_ROOT" 2>/dev/null || true`,
		// P1-7: mawk/BusyBox scientific notation & shell overflow guard
		`awk 'NR==1{printf "%.0f %.0f\n", $2+$3+$4, $2+$3+$4+$5+$6+$7+$8}' /proc/stat`,
		`if(t1+0>0 && t2+0>t1+0)`,
		// P1-8: PATH + BusyBox ip route show + IPv6 fallback
		`PATH="/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"`,
		`ip route show 2>/dev/null`,
		`ip -6 route show 2>/dev/null`,
		// P1-9: non-systemd cron install + crontab presence check + crond -b / cron startup
		`apt-get install -y -qq cron`,
		`busybox-suid`,
		`cronie`,
		`if ! command -v crontab >/dev/null 2>&1; then`,
		`crond -b`,
		// P1-10: atomic state file write + OFFSET_SENT=1 after HTTP success
		`cat > "$STATE_FILE.tmp" <<EOF`,
		`mv -f "$STATE_FILE.tmp" "$STATE_FILE"`,
		`WILL_SEND_OFFSET=1`,
		// P1-11: curl + wget POSIX HTTP helpers + fail fast (GNU -t 1 + BusyBox compatible)
		`wget_once()`,
		`wget -q -O - -T 10 -t 1 "$@"`,
		`wget -q -O - -T 10 "$@"`,
		`http_get()`,
		`http_post()`,
		`release_lock()`,
		`trap 'exit 143' TERM`,
		`Neither curl nor wget is installed`,
		// P2-12: CST-8 fallback without tzdata
		`[ -f /usr/share/zoneinfo/Asia/Shanghai ] && PROBE_TZ="Asia/Shanghai" || PROBE_TZ="CST-8"`,
		// P2-13: scientific-notation-safe api_gb parsing
		`printf "%.4f", $0+0`,
		// P2-14: clean uninstall
		`if command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then`,
		`ecs-traffic-probe.timer ecs-traffic-probe.service`,
		`rmdir /etc/systemd/system/vnstat.service.d 2>/dev/null || true`,
		`/etc/conf.d/vnstatd`,
	} {
		if !strings.Contains(script, want) {
			t.Errorf("probe install script missing required snippet %q", want)
		}
	}

	// Verify agent script sets PATH near top and persists OFFSET_SENT=1 only AFTER http_post.
	if !strings.HasPrefix(agent, "#!/bin/sh\nset -eu\nPATH=\"/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin\"") {
		t.Fatalf("embedded agent script must set PATH right after set -eu")
	}
	postIdx := strings.Index(agent, `RESP=$(http_post "$PROBE_ENDPOINT" "$PROBE_TOKEN" "$PAYLOAD"`)
	offSentIdx := strings.Index(agent, `if [ "$WILL_SEND_OFFSET" -eq 1 ] && printf '%s' "$RESP"`)
	if postIdx < 0 || offSentIdx < 0 || offSentIdx <= postIdx {
		t.Fatalf("OFFSET_SENT=1 persistence must happen after http_post (postIdx=%d offSentIdx=%d)", postIdx, offSentIdx)
	}
	// Verify uninstall removes executables before cleaning STATE_DIR.
	uninstStart := strings.Index(script, `if [ "$UNINSTALL" -eq 1 ]; then`)
	uninstEnd := strings.Index(script[uninstStart:], "echo \"ECS traffic probe uninstalled cleanly.\"")
	uninstBlock := script[uninstStart : uninstStart+uninstEnd]
	rmBinsIdx := strings.Index(uninstBlock, `rm -f "$AGENT_BIN" "$TICK_BIN"`)
	rmStateIdx := strings.Index(uninstBlock, `rm -rf "$RUN_LOCK_DIR"`)
	if rmBinsIdx < 0 || rmStateIdx < 0 || rmBinsIdx >= rmStateIdx {
		t.Fatalf("uninstall must remove AGENT_BIN/TICK_BIN before wiping state/lock dirs (rmBins=%d rmState=%d)", rmBinsIdx, rmStateIdx)
	}
	// Ensure no unguarded systemctl calls exist in uninstall block.
	if strings.Contains(uninstBlock, "command -v systemctl >/dev/null 2>&1;") {
		t.Fatalf("uninstall block still contains unguarded systemctl check without /run/systemd/system")
	}

	// Real POSIX sh -n validation on BOTH outer script and embedded agent script.
	for name, content := range map[string]string{
		"outer install.sh": script,
		"embedded agent":   agent,
	} {
		cmd := exec.Command("sh", "-n")
		cmd.Stdin = strings.NewReader(content)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s failed sh -n: %v\n%s", name, err, out)
		}
		if len(strings.TrimSpace(string(out))) > 0 {
			t.Fatalf("%s produced sh -n warnings: %s", name, out)
		}
	}

	// Runtime shell verification of api_gb scientific-notation normalization.
	for _, tc := range []struct {
		json string
		want string
	}{
		{`{"ok":true,"api_gb":5.3e-07,"month":"2026-12"}`, "0.0000"},
		{`{"ok":true,"api_gb": 1.25E+02,"month":"2026-12"}`, "125.0000"},
		{`{"ok":true,"api_gb":12.3456,"month":"2026-12"}`, "12.3456"},
		{`{"ok":true,"api_gb":0,"month":"2026-12"}`, "0.0000"},
	} {
		shCmd := exec.Command("sh", "-c", `
CFG_JSON="$1"
RAW_API_GB=$(printf '%s' "$CFG_JSON" | sed -n 's/.*"api_gb":[[:space:]]*\([0-9.][0-9.]*[eE]*[+-]*[0-9]*\).*/\1/p')
API_GB=$(printf '%s' "$RAW_API_GB" | awk '/^[0-9]+(\.[0-9]+)?([eE][+-]?[0-9]+)?$/ {printf "%.4f", $0+0}' 2>/dev/null || true)
[ -n "$API_GB" ] || API_GB="0"
printf '%s' "$API_GB"
`, "_", tc.json)
		out, err := shCmd.CombinedOutput()
		if err != nil || string(out) != tc.want {
			t.Fatalf("api_gb parse for %s: got %q (err=%v), want %q", tc.json, string(out), err, tc.want)
		}
	}

	// Runtime shell verification of /proc/stat huge-jiffy awk calculation (no scientific notation, no shell overflow).
	statFile := filepath.Join(t.TempDir(), "proc_stat")
	if err := os.WriteFile(statFile, []byte("cpu  123456789000 1000 23456789000 500000000000 1000 2000 3000 0 0 0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cpuCmd := exec.Command("sh", "-c", `
CPU_LINE=$(awk 'NR==1{printf "%.0f %.0f\n", $2+$3+$4, $2+$3+$4+$5+$6+$7+$8}' "$1")
A2=$(printf '%s' "$CPU_LINE" | awk '{print $1}')
T2=$(printf '%s' "$CPU_LINE" | awk '{print $2}')
PCT=$(awk -v a1="146913577000" -v t1="646913575000" -v a2="$A2" -v t2="$T2" 'BEGIN{if(t1+0>0 && t2+0>t1+0){p=(a2-a1)*100/(t2-t1); if(p<0)p=0; if(p>100)p=100; printf "%.1f", p} else print "0"}')
printf '%s|%s|%s' "$A2" "$T2" "$PCT"
`, "_", statFile)
	out, err := cpuCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("awk /proc/stat test failed: %v %s", err, out)
	}
	parts := strings.Split(string(out), "|")
	if len(parts) != 3 || parts[0] != "146913579000" || parts[1] != "646913585000" || strings.ContainsAny(parts[0]+parts[1], "eE+") || parts[2] != "20.0" {
		t.Fatalf("unexpected /proc/stat awk output: %q (want 146913579000|646913585000|20.0)", string(out))
	}

	// Runtime verification of POSIX TZ=CST-8 fallback without zoneinfo files.
	tzOut, tzErr := exec.Command("sh", "-c", `TZ=CST-8 date +%Y-%m`).CombinedOutput()
	if tzErr != nil || len(strings.TrimSpace(string(tzOut))) != 7 || !strings.Contains(string(tzOut), "-") {
		t.Fatalf("TZ=CST-8 date failed: err=%v out=%q", tzErr, string(tzOut))
	}

	// Runtime shell verification of acquire_lock crash/corrupt-ts/clock-jump/dead-pid recovery.
	lockIdx := strings.Index(agent, "write_lock_meta() {")
	lockEnd := strings.Index(agent, "\nif ! acquire_lock; then")
	if lockIdx < 0 || lockEnd < 0 || lockEnd <= lockIdx {
		t.Fatal("failed to extract lock functions from embedded agent")
	}
	lockFuncs := agent[lockIdx:lockEnd]
	lockRoot := t.TempDir()
	lockDir := filepath.Join(lockRoot, "lock")

	runLockTest := func(setup func()) (bool, string) {
		_ = os.RemoveAll(lockDir)
		setup()
		cmd := exec.Command("sh", "-eu", "-c", "LOCK_DIR=\"$1\"\nNOW=$(date +%s)\n"+lockFuncs+"\nif acquire_lock; then printf 'ACQUIRED'; else printf 'BLOCKED'; fi\n", "_", lockDir)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("acquire_lock shell error: %v\n%s", err, out)
		}
		return string(out) == "ACQUIRED", string(out)
	}

	// Case 1: Dead PID with recent timestamp -> must recover immediately.
	if ok, out := runLockTest(func() {
		_ = os.MkdirAll(lockDir, 0700)
		_ = os.WriteFile(filepath.Join(lockDir, "pid"), []byte("999999\n"), 0600)
		_ = os.WriteFile(filepath.Join(lockDir, "ts"), []byte("1999999999\n"), 0600)
	}); !ok {
		t.Fatalf("expected dead-PID lock to recover, got %q", out)
	}

	// Case 2: Corrupted non-numeric ts & pid -> must recover cleanly without shell arithmetic crash.
	if ok, out := runLockTest(func() {
		_ = os.MkdirAll(lockDir, 0700)
		_ = os.WriteFile(filepath.Join(lockDir, "pid"), []byte("not-a-pid\n"), 0600)
		_ = os.WriteFile(filepath.Join(lockDir, "ts"), []byte("corrupt;rm\n"), 0600)
	}); !ok {
		t.Fatalf("expected corrupt-ts lock to recover, got %q", out)
	}

	// Case 3: Backwards clock jump (LOCK_TS far in the future even with live PID) -> must recover.
	if ok, out := runLockTest(func() {
		_ = os.MkdirAll(lockDir, 0700)
		_ = os.WriteFile(filepath.Join(lockDir, "pid"), []byte("1\n"), 0600)
		_ = os.WriteFile(filepath.Join(lockDir, "ts"), []byte("9999999999\n"), 0600)
	}); !ok {
		t.Fatalf("expected backwards-clock-jump lock to recover, got %q", out)
	}

	// Case 4: Empty lock dir (SIGKILL/ENOSPC before writing pid/ts) -> must recover after grace.
	if ok, out := runLockTest(func() {
		_ = os.MkdirAll(lockDir, 0700)
	}); !ok {
		t.Fatalf("expected empty lock dir to recover, got %q", out)
	}

	// Case 5: Live PID (our own test process PID) + current NOW timestamp -> MUST remain BLOCKED.
	if ok, out := runLockTest(func() {
		_ = os.MkdirAll(lockDir, 0700)
		_ = os.WriteFile(filepath.Join(lockDir, "pid"), []byte(strconv.Itoa(os.Getpid())+"\n"), 0600)
		b, _ := exec.Command("date", "+%s").Output()
		_ = os.WriteFile(filepath.Join(lockDir, "ts"), b, 0600)
	}); ok {
		t.Fatalf("expected live-PID fresh lock to stay BLOCKED, got %q", out)
	}
}

func TestPass3HandleProbeConfigRoundsAPIGBNoScientificNotation(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SaveGroups([]app.AccountGroup{{GroupKey: "g1", AccessKeyID: "AK1", AccessKeySecret: "SK1", RegionID: "cn-hongkong", MaxTraffic: 200}})
	_ = st.UpsertAccount(app.Account{
		GroupKey: "g1", AccessKeyID: "AK1", AccessKeySecret: "SK1", RegionID: "cn-hongkong",
		InstanceID: "i-sci-1", InstanceStatus: "Running", CloudPresence: "present",
		MaxTraffic: 200, TrafficUsed: 5.3e-7,
	})
	accs, _ := st.LoadAccounts(false)
	probe, err := st.EnsureProbe(accs[0].ID, "i-sci-1", false)
	if err != nil {
		t.Fatal(err)
	}
	srv := New(st, t.TempDir(), "", "tok", nil)

	req := httptest.NewRequest(http.MethodGet, "/api/probe/config", nil)
	req.Header.Set("Authorization", "Bearer "+probe.Token)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("handleProbeConfig expected 200, got %d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, "e-") || strings.Contains(body, "E-") {
		t.Fatalf("handleProbeConfig leaked scientific notation in api_gb: %s", body)
	}
	var parsed map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed["api_gb"] != float64(0) {
		t.Fatalf("expected tiny 5.3e-7 traffic rounded to 0, got %v", parsed["api_gb"])
	}

	// Non-trivial value rounds to 4 decimal places.
	_ = st.UpdateAccountStatus(accs[0].ID, 12.345678, "Running", 1700000000, nil)
	req2 := httptest.NewRequest(http.MethodGet, "/api/probe/config", nil)
	req2.Header.Set("Authorization", "Bearer "+probe.Token)
	rec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec2, req2)
	var parsed2 map[string]any
	_ = json.Unmarshal(rec2.Body.Bytes(), &parsed2)
	if parsed2["api_gb"] != 12.3457 {
		t.Fatalf("expected 12.345678 rounded to 12.3457, got %v", parsed2["api_gb"])
	}
}

func TestPass3SGTempRuleRefusesPermanentOrDropRuleIDCapture(t *testing.T) {
	var liveJSON string
	srv, cookie, cleanup := newV3TestServer(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("Action") == "" {
			_ = r.ParseForm()
			q = r.Form
		}
		switch q.Get("Action") {
		case "DescribeSecurityGroupAttribute":
			_, _ = w.Write([]byte(liveJSON))
		default:
			_, _ = w.Write([]byte(`{"RequestId":"ok"}`))
		}
	})
	defer cleanup()

	_ = srv.Store.UpsertAccount(app.Account{
		AccessKeyID: "LTAI5tTestV3Key00", AccessKeySecret: "SecretV3TestKey00",
		RegionID: "cn-hongkong", InstanceID: "i-sg-safe", InstanceStatus: "Running", SecurityGroupID: "sg-safe",
	})
	accs, _ := srv.Store.LoadAccounts(false)
	id := accs[0].ID

	// 1. Existing permanent rule has different non-empty description + another rule has Policy=Drop with matching description:
	// NEITHER may be captured!
	liveJSON = `{"Permissions":{"Permission":[
		{"SecurityGroupRuleId":"sgr-perm-office","Direction":"ingress","IpProtocol":"TCP","PortRange":"22/22","SourceCidrIp":"198.51.100.10/32","Policy":"Accept","Priority":"1","Description":"permanent-office-bastion"},
		{"SecurityGroupRuleId":"sgr-drop-same","Direction":"ingress","IpProtocol":"TCP","PortRange":"22/22","SourceCidrIp":"198.51.100.10/32","Policy":"Drop","Priority":"1","Description":"ecs-jit-30m"}
	]}}`
	code, out := doAPIJSON(t, srv, cookie, "add_security_group_rule", map[string]any{
		"accountId": id, "direction": "ingress", "ipProtocol": "tcp", "portRange": "22",
		"cidr": "198.51.100.10/32", "policy": "accept", "ttlMinutes": 30,
	})
	if code != http.StatusOK {
		t.Fatalf("add_security_group_rule failed: %d %+v", code, out)
	}
	if out["ruleId"] != "" {
		t.Fatalf("must NOT capture permanent or Drop ruleId, got %q", out["ruleId"])
	}
	temps, _ := srv.Store.ListSGTempRules(id)
	if len(temps) != 1 || temps[0].RuleID != "" {
		t.Fatalf("expected stored sg_temp_rule with empty RuleID, got %+v", temps)
	}

	// 2. When permanent rule AND exact-description Accept rule both exist, capture ONLY the exact JIT rule (trimmed match).
	liveJSON = `{"Permissions":{"Permission":[
		{"SecurityGroupRuleId":"sgr-perm-office","Direction":"ingress","IpProtocol":"TCP","PortRange":"22/22","SourceCidrIp":"198.51.100.11/32","Policy":"Accept","Priority":"1","Description":"permanent-office-bastion"},
		{"SecurityGroupRuleId":"sgr-drop-jit","Direction":"ingress","IpProtocol":"TCP","PortRange":"22/22","SourceCidrIp":"198.51.100.11/32","Policy":"Drop","Priority":"1","Description":"ecs-jit-45m"},
		{"SecurityGroupRuleId":"sgr-jit-exact","Direction":"ingress","IpProtocol":"TCP","PortRange":"22/22","SourceCidrIp":"198.51.100.11/32","Policy":"Accept","Priority":"1","Description":" ecs-jit-45m "}
	]}}`
	code, out = doAPIJSON(t, srv, cookie, "add_security_group_rule", map[string]any{
		"accountId": id, "direction": "ingress", "ipProtocol": "tcp", "portRange": "22",
		"cidr": "198.51.100.11/32", "policy": "accept", "ttlMinutes": 45,
	})
	if code != http.StatusOK || out["ruleId"] != "sgr-jit-exact" {
		t.Fatalf("expected exact matching Accept rule sgr-jit-exact, got code=%d out=%+v", code, out)
	}

	// 3. Fallback ONLY matches empty-description Accept rules, skipping differently-described permanent rules and Drop rules.
	liveJSON = `{"Permissions":{"Permission":[
		{"SecurityGroupRuleId":"sgr-perm-labeled","Direction":"ingress","IpProtocol":"TCP","PortRange":"443/443","SourceCidrIp":"198.51.100.12/32","Policy":"Accept","Priority":"1","Description":"permanent-https"},
		{"SecurityGroupRuleId":"sgr-drop-empty","Direction":"ingress","IpProtocol":"TCP","PortRange":"443/443","SourceCidrIp":"198.51.100.12/32","Policy":"Drop","Priority":"1","Description":""},
		{"SecurityGroupRuleId":"sgr-accept-empty","Direction":"ingress","IpProtocol":"TCP","PortRange":"443/443","SourceCidrIp":"198.51.100.12/32","Policy":"Accept","Priority":"1","Description":""}
	]}}`
	code, out = doAPIJSON(t, srv, cookie, "add_security_group_rule", map[string]any{
		"accountId": id, "direction": "ingress", "ipProtocol": "tcp", "portRange": "443",
		"cidr": "198.51.100.12/32", "policy": "accept", "ttlMinutes": 15,
	})
	if code != http.StatusOK || out["ruleId"] != "sgr-accept-empty" {
		t.Fatalf("expected fallback to empty-description Accept rule sgr-accept-empty, got code=%d out=%+v", code, out)
	}
}

func TestPass3PortAwareSMTPSecureNormalization(t *testing.T) {
	// 1. Direct unit checks for normalizeSMTPSecure(raw, port).
	cases := []struct {
		raw  string
		port int
		want string
	}{
		{"", 465, "ssl"},
		{"   ", 465, "ssl"},
		{"<nil>", 465, "ssl"},
		{"", 587, "tls"},
		{"   ", 587, "tls"},
		{"<nil>", 587, "tls"},
		{"", 25, "tls"},
		{"ssl", 587, "ssl"},
		{"SSL", 587, "ssl"},
		{"tls", 465, "tls"},
		{"none", 465, "none"},
		{"STARTTLS", 587, "starttls"},
	}
	for _, tc := range cases {
		if got := normalizeSMTPSecure(tc.raw, tc.port); got != tc.want {
			t.Errorf("normalizeSMTPSecure(%q, %d) = %q, want %q", tc.raw, tc.port, got, tc.want)
		}
	}

	// 2. notificationSettings returns port-aware secure default when notify_secure is empty.
	ns465 := notificationSettings(map[string]string{"notify_port": "465", "notify_secure": ""})
	if ns465["secure"] != "ssl" {
		t.Fatalf("notificationSettings(port=465, secure='') = %v, want ssl", ns465["secure"])
	}
	ns587 := notificationSettings(map[string]string{"notify_port": "587", "notify_secure": ""})
	if ns587["secure"] != "tls" {
		t.Fatalf("notificationSettings(port=587, secure='') = %v, want tls", ns587["secure"])
	}

	// 3. End-to-end saveConfig + validateNotifications + send_test_email with port 587 & empty secure.
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SetAdminPassword("AdminPass123!")
	srv := New(st, t.TempDir(), "", "tok", nil)

	if err := srv.saveConfig(map[string]any{
		"Notification": map[string]any{
			"email_enabled": true,
			"email":         "ops@example.com",
			"host":          "smtp.example.com",
			"port":          587,
			"username":      "mailer@example.com",
			"password":      "smtp-secret",
			"secure":        "",
		},
	}); err != nil {
		t.Fatalf("saveConfig(port=587, secure='') failed: %v", err)
	}
	if got := st.GetSetting("notify_secure", ""); got != "tls" {
		t.Fatalf("saveConfig(port=587, secure='') saved notify_secure=%q, want 'tls'", got)
	}

	// Re-saving unchanged port 587 with masked password and empty secure must pass validateNotifications.
	if err := srv.validateNotifications(map[string]any{
		"Notification": map[string]any{
			"host":     "smtp.example.com",
			"port":     587,
			"username": "mailer@example.com",
			"password": "********",
			"secure":   "",
		},
	}); err != nil {
		t.Fatalf("validateNotifications rejected unchanged port=587 empty secure: %v", err)
	}

	// Downgrading port 587 to secure="none" while keeping stored password must be rejected.
	if err := srv.validateNotifications(map[string]any{
		"Notification": map[string]any{
			"host":     "smtp.example.com",
			"port":     587,
			"username": "mailer@example.com",
			"password": "********",
			"secure":   "none",
		},
	}); err == nil {
		t.Fatal("validateNotifications must reject secure downgrade to 'none' with stored password")
	}

	// send_test_email with legacy stored notify_secure="" on port 587 must treat savedSecure as "tls"
	// and reject downgrade to "none" with stored password (400).
	_ = st.SetSetting("notify_secure", "")
	_ = st.CreateSession("sess-smtp", "csrf-smtp", 3600*1e9)
	req := httptest.NewRequest(http.MethodPost, "/index.php?action=send_test_email", strings.NewReader(`{"host":"smtp.example.com","port":587,"username":"mailer@example.com","secure":"none","password":""}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", "csrf-smtp")
	req.AddCookie(&http.Cookie{Name: "ecs_session", Value: "sess-smtp"})
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if got := normalizeSMTPSecure("", 0); got != "ssl" {
		t.Fatalf("normalizeSMTPSecure('', 0) = %q, want 'ssl'", got)
	}
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("send_test_email expected 400 on port 587 secure downgrade from implicit tls to none, got %d %s", rec.Code, rec.Body.String())
	}
}
