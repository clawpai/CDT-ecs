package server

import (
	"bytes"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/store"
	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/nacl/secretbox"
)

func TestSharedCDTDisplay(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err = st.SaveGroups([]app.AccountGroup{{GroupKey: "hk", RegionID: "cn-hongkong", MaxTraffic: 200, AccessKeyID: "test", AccessKeySecret: "test"}, {GroupKey: "sg", RegionID: "ap-southeast-1", MaxTraffic: 200, AccessKeyID: "test", AccessKeySecret: "test"}}); err != nil {
		t.Fatal(err)
	}
	cycle := app.BillingNow(time.Now()).Format("2006-01")
	if err = st.SetSharedBillingCache(cdtScopeKey("test", "cn-hongkong"), "cdt_traffic", cycle, map[string]any{"traffic": 120}); err != nil {
		t.Fatal(err)
	}
	s := New(st, t.TempDir(), "", "test", nil)
	rec := httptest.NewRecorder()
	s.overviewCharts(rec)
	var out struct {
		Bars []struct{ Used, Max float64 } `json:"account_bars"`
	}
	if err = json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	var u, m float64
	for _, b := range out.Bars {
		u += b.Used
		m += b.Max
	}
	if u != 120 || m != 200 {
		t.Errorf("two regions, one pool, additive dashboard data: %g/%g (want 120/200)", u, m)
	}
}

func TestStaticRootBlocksTraversalSymlinksAndDirectoryListing(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	webRoot := t.TempDir()
	templatePath := filepath.Join(webRoot, "template.html")
	if err := os.WriteFile(templatePath, []byte("<!doctype html>SECRET_TEMPLATE"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(webRoot, "data.sqlite"), []byte("SECRET_DB"), 0600); err != nil {
		t.Fatal(err)
	}
	staticDir := filepath.Join(webRoot, "static")
	if err := os.MkdirAll(filepath.Join(staticDir, "sub"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staticDir, "ok.js"), []byte("console.log(1);"), 0600); err != nil {
		t.Fatal(err)
	}
	_ = os.Symlink(templatePath, filepath.Join(staticDir, "escape.js"))

	handler := New(st, t.TempDir(), templatePath, "setup-token", nil).Handler()

	// Valid static file works
	okRec := httptest.NewRecorder()
	handler.ServeHTTP(okRec, httptest.NewRequest(http.MethodGet, "/static/ok.js", nil))
	if okRec.Code != http.StatusOK || !strings.Contains(okRec.Body.String(), "console.log(1);") {
		t.Fatalf("expected 200 for /static/ok.js, got %d %q", okRec.Code, okRec.Body.String())
	}

	// Traversal, directory listings, backslashes, and symlink escape must all return 404
	for _, badPath := range []string{
		"/static/../template.html",
		"/static/../data.sqlite",
		"/static/sub/../../template.html",
		"/static/",
		"/static",
		"/static/sub/",
		"/static/sub",
		`/static\..\template.html`,
		"/static/escape.js",
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://example.test/", nil)
		req.URL.Path = badPath
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("path %q expected 404, got %d body=%q", badPath, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "SECRET_") {
			t.Fatalf("path %q leaked parent file content!", badPath)
		}
	}
}

func TestPlainHTTPWorksWithoutForcedHTTPSOrSecureCookies(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	srv := New(st, t.TempDir(), "", "setup-token", nil)
	httpSrv := httptest.NewServer(srv.Handler())
	defer httpSrv.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}

	resp := postJSON(t, client, httpSrv.URL+"/index.php?action=setup", map[string]any{
		"admin_password":    "plain-http-pass",
		"traffic_threshold": 95,
		"public_url":        "http://203.0.113.10:43211",
	}, map[string]string{"X-Setup-Token": "setup-token"})
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("plain HTTP setup failed: %d %s", resp.StatusCode, body)
	}
	if hsts := resp.Header.Get("Strict-Transport-Security"); hsts != "" {
		t.Fatalf("plain HTTP must not emit HSTS: %q", hsts)
	}
	if csp := resp.Header.Get("Content-Security-Policy"); strings.Contains(strings.ToLower(csp), "upgrade-insecure-requests") || csp == "" {
		t.Fatalf("unexpected CSP header on plain HTTP: %q", csp)
	}
	foundSession := false
	for _, c := range resp.Cookies() {
		if c.Name == "ecs_session" {
			foundSession = true
			if c.Secure {
				t.Fatal("plain HTTP session cookie must not set Secure=true when CookieSecure=false")
			}
			if !c.HttpOnly || c.SameSite != http.SameSiteLaxMode {
				t.Fatalf("unexpected session cookie flags: %+v", c)
			}
		}
	}
	if !foundSession {
		t.Fatal("expected ecs_session cookie")
	}
	installCmd, _, _ := probeCommands("http://203.0.113.10:43211", "ecsp_testtoken123456")
	if !strings.Contains(installCmd, "'http://203.0.113.10:43211/probe/install.sh'") {
		t.Fatalf("expected single-quoted plain HTTP probe install command, got %q", installCmd)
	}
}

func TestMaskedSecretEndpointSwapBlockedAcrossAllChannels(t *testing.T) {
	srv, st := logsTestServer(t)

	// Seed encrypted secrets and destinations across Bark, Telegram, Webhook, SMTP, Accounts, and disabled DDNS.
	seed := map[string]any{
		"traffic_threshold": 95,
		"api_interval":      600,
		"Ddns": map[string]any{
			"enabled":  false,
			"provider": "dnspod",
			"domain":   "example.com",
			"dnspod":   map[string]any{"id": "dp-orig", "secret": "dp-secret-value"},
		},
		"Notification": map[string]any{
			"email_enabled": true,
			"email":         "ops@example.com",
			"host":          "smtp.example.com",
			"port":          465,
			"username":      "mailer@example.com",
			"password":      "smtp-secret-pass",
			"secure":        "ssl",
			"telegram": map[string]any{
				"enabled":    true,
				"token":      "123456:ABC-DEF_secret",
				"chat_id":    "10001",
				"proxy_type": "custom",
				"proxy_url":  "https://tg-proxy.example.com",
			},
			"webhook": map[string]any{
				"enabled": true,
				"url":     "https://hooks.example.com/orig",
				"headers": `{"Authorization":"Bearer wh-secret"}`,
			},
			"bark": map[string]any{
				"enabled":    true,
				"url":        "https://bark.example.com",
				"device_key": "bark-secret-devkey",
				"basic_user": "bark-user",
				"basic_pass": "bark-secret-pass",
			},
		},
		"Accounts": []any{
			map[string]any{
				"groupKey":        "grp-hk",
				"AccessKeyId":     "LTAI5tORIG123456",
				"AccessKeySecret": "aliyun-secret-key",
				"regionId":        "cn-hongkong",
				"maxTraffic":      200,
			},
		},
	}
	if err := srv.saveConfig(seed); err != nil {
		t.Fatalf("seed saveConfig failed: %v", err)
	}
	groups, _ := st.LoadGroups()
	origGroupKey := groups[0].GroupKey

	// Telegram "custom" and "url" canonicalize to the same proxy_type -> saving with "url" and same proxy_url succeeds!
	if err := srv.saveConfig(map[string]any{
		"Notification": map[string]any{
			"telegram": map[string]any{
				"enabled":    true,
				"token":      "********",
				"chat_id":    "10001",
				"proxy_type": "url",
				"proxy_url":  "https://tg-proxy.example.com",
			},
		},
	}); err != nil {
		t.Fatalf("canonicalized custom->url should succeed when URL unchanged: %v", err)
	}

	// 1. Bark URL or basic_user swap with ******** must fail in both saveConfig & send_test_bark
	if err := srv.saveConfig(map[string]any{
		"Notification": map[string]any{
			"bark": map[string]any{"url": "https://evil.example.com", "device_key": "********", "basic_user": "bark-user", "basic_pass": "********"},
		},
	}); err == nil {
		t.Fatal("expected Bark URL swap with masked secret to be rejected in saveConfig")
	}
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, logsRequest(http.MethodPost, "/index.php?action=send_test_bark", `{"bark":{"url":"https://evil.example.com","device_key":"********"}}`, true))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on send_test_bark endpoint swap, got %d %s", rec.Code, rec.Body.String())
	}

	// 2. Telegram proxy swap with ******** must fail in both saveConfig & send_test_telegram
	if err := srv.saveConfig(map[string]any{
		"Notification": map[string]any{
			"telegram": map[string]any{"token": "********", "proxy_type": "url", "proxy_url": "https://evil.example.com"},
		},
	}); err == nil {
		t.Fatal("expected Telegram proxy_url swap with masked token to be rejected")
	}
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, logsRequest(http.MethodPost, "/index.php?action=send_test_telegram", `{"telegram":{"token":"","proxy_type":"url","proxy_url":"https://evil.example.com"}}`, true))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on send_test_telegram proxy swap, got %d %s", rec.Code, rec.Body.String())
	}

	// 3. Webhook URL swap with ******** headers must fail in both saveConfig & send_test_webhook
	if err := srv.saveConfig(map[string]any{
		"Notification": map[string]any{
			"webhook": map[string]any{"url": "https://evil.example.com/hook", "headers": "********"},
		},
	}); err == nil {
		t.Fatal("expected Webhook URL swap with masked headers to be rejected")
	}
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, logsRequest(http.MethodPost, "/index.php?action=send_test_webhook", `{"webhook":{"url":"https://evil.example.com/hook","headers":"********"}}`, true))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on send_test_webhook URL swap, got %d %s", rec.Code, rec.Body.String())
	}

	// 4. SMTP host or secure downgrade swap with ******** password must fail in both saveConfig & send_test_email
	if err := srv.saveConfig(map[string]any{
		"Notification": map[string]any{
			"host": "smtp.evil.example.com", "port": 465, "username": "mailer@example.com", "secure": "ssl", "password": "********",
		},
	}); err == nil {
		t.Fatal("expected SMTP host swap with masked password to be rejected")
	}
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, logsRequest(http.MethodPost, "/index.php?action=send_test_email", `{"host":"smtp.example.com","port":465,"username":"mailer@example.com","secure":"none","password":""}`, true))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on send_test_email secure downgrade swap, got %d %s", rec.Code, rec.Body.String())
	}

	// 5. Account AccessKeyId or regionId swap with ******** AccessKeySecret must fail
	if _, err := srv.saveAccounts(map[string]any{
		"Accounts": []any{
			map[string]any{"groupKey": origGroupKey, "AccessKeyId": "LTAI5tOTHER99999", "AccessKeySecret": "********", "regionId": "cn-hongkong"},
		},
	}); err == nil {
		t.Fatal("expected Account AccessKeyId swap with masked secret to be rejected")
	}
	if _, err := srv.saveAccounts(map[string]any{
		"Accounts": []any{
			map[string]any{"groupKey": origGroupKey, "AccessKeyId": "LTAI5tORIG123456", "AccessKeySecret": "********", "regionId": "ap-southeast-1"},
		},
	}); err == nil {
		t.Fatal("expected Account regionId swap with masked secret to be rejected")
	}

	// 6. Disabled DDNS id swap with ******** secret must fail even when enabled=false
	if err := srv.saveConfig(map[string]any{
		"Ddns": map[string]any{
			"enabled":  false,
			"provider": "dnspod",
			"dnspod":   map[string]any{"id": "dp-attacker", "secret": "********"},
		},
	}); err == nil {
		t.Fatal("expected disabled DDNS id swap with masked secret to be rejected")
	}
}

func TestProbeNaNInfQueryTokenAndMutatingGETEnforcement(t *testing.T) {
	srv, st := logsTestServer(t)

	if err := st.SaveGroups([]app.AccountGroup{{GroupKey: "g1", AccessKeyID: "LTAI5tSECRETKEY99", AccessKeySecret: "sk", RegionID: "cn-hongkong", MaxTraffic: 200}}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertAccount(app.Account{GroupKey: "g1", AccessKeyID: "LTAI5tSECRETKEY99", AccessKeySecret: "sk", RegionID: "cn-hongkong", InstanceID: "i-probe-1", InstanceStatus: "Running", MaxTraffic: 200}); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(false)
	accID := accs[0].ID
	probe, err := st.EnsureProbeWithMode(accID, "i-probe-1", false, "eip")
	if err != nil {
		t.Fatal(err)
	}
	apiKey, _, err := st.CreateAPIKey("reader", "read")
	if err != nil {
		t.Fatal(err)
	}

	// 1. ?api_key= query parameter must be rejected on both /api/v1/* and /api/probe/*
	for _, target := range []string{
		"/api/v1/summary?api_key=" + apiKey,
		"/api/v1/instances?api_key=" + apiKey,
		"/api/probe/config?api_key=" + probe.Token,
	} {
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 when passing token in query string %s, got %d", target, rec.Code)
		}
	}

	// Header auth works on /api/v1/instances AND masks unmasked AccessKeyID when Remark is empty
	v1Req := httptest.NewRequest(http.MethodGet, "/api/v1/instances", nil)
	v1Req.Header.Set("Authorization", "Bearer "+apiKey)
	v1Rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(v1Rec, v1Req)
	if v1Rec.Code != http.StatusOK || strings.Contains(v1Rec.Body.String(), "LTAI5tSECRETKEY99") {
		t.Fatalf("/api/v1/instances leaked raw AccessKeyID or failed: code=%d body=%s", v1Rec.Code, v1Rec.Body.String())
	}

	// 2. /api/probe/report must reject NaN, +Inf, -Inf, negative numbers, and huge rate_bps with 400
	for _, badBody := range []string{
		`{"tx_bytes":1024,"rx_bytes":"NaN"}`,
		`{"tx_bytes":1024,"rate_bps":"+Inf"}`,
		`{"tx_bytes":1024,"offset_gb":"-Inf"}`,
		`{"tx_bytes":-10}`,
		`{"tx_bytes":1024,"rate_bps":1e18}`,
		`{"tx_bytes":1024,"source":"evil"}`,
		`{"tx_bytes":1024,"iface":"eth0;rm -rf /"}`,
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/probe/report", strings.NewReader(badBody))
		req.Header.Set("Authorization", "Bearer "+probe.Token)
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("probe report %s expected 400, got %d %s", badBody, rec.Code, rec.Body.String())
		}
	}

	// 3. GET on mutating actions (and auth endpoints) must return 405 Method Not Allowed
	for _, act := range []string{
		"save_config", "control_instance", "fetch_instances", "test_account",
		"preview_ecs_create", "get_bill_details", "get_vnc_url", "get_ecs_disk_options",
		"consume_ecs_create_task", "create_backup", "setup", "login", "passkey_login_start", "passkey_login_finish",
	} {
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, logsRequest(http.MethodGet, "/index.php?action="+act, "", true))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("GET ?action=%s expected 405, got %d", act, rec.Code)
		}
	}

	// 4. Invalid regionId rejected with 400 across endpoints
	for _, tc := range []struct {
		action string
		body   string
	}{
		{"fetch_instances", `{"accessKeyId":"ak","accessKeySecret":"sk","regionId":"cn-hongkong@evil.test"}`},
		{"test_account", `{"account":{"AccessKeyId":"ak","AccessKeySecret":"sk","regionId":"../evil"}}`},
		{"preview_ecs_create", `{"accountGroupKey":"g1","regionId":"cn-hongkong?x=1"}`},
		{"get_ecs_disk_options", `{"accountGroupKey":"g1","regionId":"CN_BAD"}`},
		{"save_spot_template", `{"groupKey":"g1","regionId":"evil.example.com","instanceType":"ecs.e-c1m1.large"}`},
	} {
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, logsRequest(http.MethodPost, "/index.php?action="+tc.action, tc.body, true))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid regionId on %s expected 400, got %d %s", tc.action, rec.Code, rec.Body.String())
		}
	}

	// 5. GET get_ecs_create_task is non-destructive; POST consume_ecs_create_task consumes one-time password
	if err := st.CreateTask("t-sec-1", "p-1", "g1", "cn-hongkong", "ecs.e-c1m1.large", map[string]any{"loginPassword": "OneTimeRootPass!1"}); err != nil {
		t.Fatal(err)
	}
	_ = st.UpdateTask("t-sec-1", map[string]any{"status": "success"})

	peekRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(peekRec, logsRequest(http.MethodGet, "/index.php?action=get_ecs_create_task&taskId=t-sec-1", "", false))
	if peekRec.Code != http.StatusOK || strings.Contains(peekRec.Body.String(), "OneTimeRootPass!1") {
		t.Fatalf("GET get_ecs_create_task must not reveal or consume password: %d %s", peekRec.Code, peekRec.Body.String())
	}

	consumeRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(consumeRec, logsRequest(http.MethodPost, "/index.php?action=consume_ecs_create_task", `{"taskId":"t-sec-1"}`, true))
	if consumeRec.Code != http.StatusOK || !strings.Contains(consumeRec.Body.String(), "OneTimeRootPass!1") {
		t.Fatalf("POST consume_ecs_create_task should return one-time password once: %d %s", consumeRec.Code, consumeRec.Body.String())
	}

	consumeRec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(consumeRec2, logsRequest(http.MethodPost, "/index.php?action=consume_ecs_create_task", `{"taskId":"t-sec-1"}`, true))
	if consumeRec2.Code != http.StatusOK || strings.Contains(consumeRec2.Body.String(), "OneTimeRootPass!1") {
		t.Fatalf("second consume_ecs_create_task must not return password again: %d %s", consumeRec2.Code, consumeRec2.Body.String())
	}
}

func TestBackupStepUpSnapshotScrubbingLegacyKDFAndSessionRevocation(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SetAdminPassword("admin-pass-123"); err != nil {
		t.Fatal(err)
	}
	_ = st.SetSetting("backup_url", "https://example.invalid/dav/")
	_ = st.SetSetting("backup_secret", "ENC1secret")

	// Create two sessions: one fresh ("sess-cur") and one other device ("sess-other")
	if err := st.CreateSessionWithMeta("sess-cur", "csrf-cur", "192.0.2.1", "TestUA", time.Hour); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateSessionWithMeta("sess-other", "csrf-other", "198.51.100.2", "OtherUA", time.Hour); err != nil {
		t.Fatal(err)
	}
	_ = st.SavePasskeyChallenge("chal-1", "login", "", "{}", 5*time.Minute)
	st.RecordLoginFailure("203.0.113.77")

	srv := New(st, t.TempDir(), "", "setup-token", nil)

	makeReq := func(sessionVal, csrfVal, action, body string) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/index.php?action="+action, strings.NewReader(body))
		r.AddCookie(&http.Cookie{Name: "ecs_session", Value: sessionVal})
		r.Header.Set("X-CSRF-Token", csrfVal)
		return r
	}

	// Age sess-cur past 15 minutes -> create_backup without current_password must be rejected (403)
	if _, err := st.DB.Exec(`UPDATE sessions SET created_at=?`, time.Now().Add(-20*time.Minute).Unix()); err != nil {
		t.Fatal(err)
	}
	staleRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(staleRec, makeReq("sess-cur", "csrf-cur", "create_backup", `{"password":"export-pass-123"}`))
	if staleRec.Code != http.StatusForbidden {
		t.Fatalf("stale session without current_password expected 403, got %d %s", staleRec.Code, staleRec.Body.String())
	}

	// Wrong current_password -> 403
	wrongRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(wrongRec, makeReq("sess-cur", "csrf-cur", "create_backup", `{"password":"export-pass-123","current_password":"wrong"}`))
	if wrongRec.Code != http.StatusForbidden {
		t.Fatalf("wrong current_password expected 403, got %d", wrongRec.Code)
	}

	// Valid current_password -> 200 and exported snapshot must have 0 sessions, 0 challenges, 0 login_attempts, and 0 backup_* settings!
	okRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(okRec, makeReq("sess-cur", "csrf-cur", "create_backup", `{"password":"export-pass-123","current_password":"admin-pass-123"}`))
	if okRec.Code != http.StatusOK {
		t.Fatalf("create_backup with valid current_password failed: %d %s", okRec.Code, okRec.Body.String())
	}
	restored, err := extractBackup(okRec.Body.Bytes(), "export-pass-123", t.TempDir())
	if err != nil {
		t.Fatalf("extractBackup failed: %v", err)
	}
	snapDB, err := sql.Open("sqlite", restored.SnapshotPath)
	if err != nil {
		t.Fatal(err)
	}
	defer snapDB.Close()
	for _, q := range []string{
		`SELECT COUNT(*) FROM sessions`,
		`SELECT COUNT(*) FROM passkey_challenges`,
		`SELECT COUNT(*) FROM login_attempts`,
		`SELECT COUNT(*) FROM settings WHERE key GLOB 'backup_*'`,
	} {
		var n int
		if err := snapDB.QueryRow(q).Scan(&n); err != nil {
			t.Fatalf("query %s failed: %v", q, err)
		}
		if n != 0 {
			t.Fatalf("expected 0 rows for %q in scrubbed backup snapshot, got %d", q, n)
		}
	}

	// Legacy 1-iteration Argon2id backup must still decrypt cleanly!
	var salt [backupSaltSize]byte
	var nonce [backupNonceSize]byte
	_, _ = rand.Read(salt[:])
	_, _ = rand.Read(nonce[:])
	legacyKeyBytes := argon2.IDKey([]byte("legacy-pass"), salt[:], 1, backupKDFMemory, backupKDFThreads, backupKeySize)
	var legacyKey [32]byte
	copy(legacyKey[:], legacyKeyBytes)
	legacyCipher := secretbox.Seal(nil, []byte("legacy-archive-payload"), &nonce, &legacyKey)
	legacyBlob := append([]byte(backupMagic), salt[:]...)
	legacyBlob = append(legacyBlob, nonce[:]...)
	legacyBlob = append(legacyBlob, legacyCipher...)
	plainLegacy, err := decryptBackup(legacyBlob, "legacy-pass")
	if err != nil || !bytes.Equal(plainLegacy, []byte("legacy-archive-payload")) {
		t.Fatalf("legacy 1-iteration backup failed to decrypt: err=%v plain=%q", err, plainLegacy)
	}

	// Changing admin_password revokes other sessions while keeping current session active
	chgRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(chgRec, makeReq("sess-cur", "csrf-cur", "save_config", `{"save_scope":"settings","admin_password":"new-admin-pass-456","traffic_threshold":95,"api_interval":600}`))
	if chgRec.Code != http.StatusOK {
		t.Fatalf("password change failed: %d %s", chgRec.Code, chgRec.Body.String())
	}
	if _, ok := st.Session("sess-other"); ok {
		t.Fatal("expected other session to be revoked after password change")
	}
	if _, ok := st.Session("sess-cur"); !ok {
		t.Fatal("expected current session to remain valid after password change")
	}
}

func TestCSRFOriginAcceptsReverseProxiesAndRejectsCrossSite(t *testing.T) {
	srv, st := logsTestServer(t)
	_ = st.CreateSession("sess-proxy", "csrf-proxy", time.Hour)

	send := func(remoteAddr, host, origin, xfh string) int {
		req := httptest.NewRequest(http.MethodPost, "http://"+host+"/index.php?action=save_config", strings.NewReader(`{"save_scope":"settings","traffic_threshold":95,"api_interval":600}`))
		req.RemoteAddr = remoteAddr
		req.Host = host
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if xfh != "" {
			req.Header.Set("X-Forwarded-Host", xfh)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-CSRF-Token", "csrf-proxy")
		req.AddCookie(&http.Cookie{Name: "ecs_session", Value: "sess-proxy"})
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		return rec.Code
	}

	// 1. HTTPS reverse proxy over Docker bridge (172.18.0.1) without X-Forwarded-Proto
	if code := send("172.18.0.1:43120", "panel.example.com", "https://panel.example.com", ""); code != http.StatusOK {
		t.Fatalf("expected Docker bridge HTTPS reverse proxy save to succeed, got %d", code)
	}
	// 2. Reverse proxy on non-standard port :8443 where Nginx proxy_set_header Host $host strips port
	if code := send("172.18.0.1:43121", "panel.example.com", "https://panel.example.com:8443", ""); code != http.StatusOK {
		t.Fatalf("expected non-standard port reverse proxy save to succeed, got %d", code)
	}
	// 3. Unconfigured private peer spoofing X-Forwarded-Host must be rejected (403);
	//    explicitly trusted proxy (127.0.0.1 or configured Docker proxy) forwarding X-Forwarded-Host succeeds (200).
	if code := send("172.18.0.1:43122", "127.0.0.1:43211", "https://panel.example.com", "panel.example.com"); code != http.StatusForbidden {
		t.Fatalf("expected unconfigured private peer X-Forwarded-Host to be rejected with 403, got %d", code)
	}
	if code := send("127.0.0.1:43122", "127.0.0.1:43211", "https://panel.example.com", "panel.example.com"); code != http.StatusOK {
		t.Fatalf("expected trusted loopback proxy X-Forwarded-Host save to succeed, got %d", code)
	}
	srv.SetTrustedProxies("127.0.0.1/8,::1/128,172.18.0.0/16")
	if code := send("172.18.0.1:43122", "127.0.0.1:43211", "https://panel.example.com", "panel.example.com"); code != http.StatusOK {
		t.Fatalf("expected configured Docker proxy X-Forwarded-Host save to succeed, got %d", code)
	}
	srv.SetTrustedProxies("127.0.0.1/8,::1/128")
	// 4. Untrusted public IP spoofing X-Forwarded-Host must still be rejected
	if code := send("198.51.100.88:50000", "203.0.113.10:43211", "https://evil.example.com", "evil.example.com"); code != http.StatusForbidden {
		t.Fatalf("expected untrusted public X-Forwarded-Host spoof to be rejected with 403, got %d", code)
	}
	// 5. Cross-site Origin and null Origin must be rejected
	for _, badOrigin := range []string{"https://evil.example.com", "null", "chrome-extension://abcdef"} {
		if code := send("127.0.0.1:43123", "panel.example.com", badOrigin, ""); code != http.StatusForbidden {
			t.Fatalf("expected cross-site origin %q to be rejected with 403, got %d", badOrigin, code)
		}
	}
}


