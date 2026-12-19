package store

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
)

func TestRestoreSnapshotReencryptsToLocalKeyAcrossRestart(t *testing.T) {
	srcDir := t.TempDir()
	src, err := Open(srcDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := src.SetAdminPassword("backup-admin-pass"); err != nil {
		t.Fatal(err)
	}
	sealed, err := src.Seal("super-secret-ak")
	if err != nil {
		t.Fatal(err)
	}
	if err := src.SetSetting("ddns_cf_token", sealed); err != nil {
		t.Fatal(err)
	}
	if err := src.SaveGroups([]app.AccountGroup{{
		AccessKeyID:     "LTAI-SRC",
		AccessKeySecret: "src-secret-value",
		RegionID:        "cn-hongkong",
		MaxTraffic:      200,
		Remark:          "HK",
		SiteType:        "china",
	}}); err != nil {
		t.Fatal(err)
	}
	snapPath := filepath.Join(t.TempDir(), "snap.sqlite")
	if err := src.Snapshot(snapPath); err != nil {
		t.Fatal(err)
	}
	srcKey := src.EncryptionKey()
	src.Close()

	// Restore onto a brand-new machine with a DIFFERENT local disk key.
	dstDir := t.TempDir()
	dst, err := Open(dstDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := dst.RestoreSnapshot(snapPath, srcKey); err != nil {
		t.Fatalf("RestoreSnapshot failed: %v", err)
	}
	// Close and REOPEN using only the destination directory's disk key!
	dst.Close()

	reopened, err := Open(dstDir)
	if err != nil {
		t.Fatalf("reopen failed: %v", err)
	}
	defer reopened.Close()

	gotToken, err := reopened.OpenSecret(reopened.GetSetting("ddns_cf_token", ""))
	if err != nil || gotToken != "super-secret-ak" {
		t.Fatalf("expected re-encrypted secret to survive restart, got %q err=%v", gotToken, err)
	}
	groups, err := reopened.LoadGroups()
	if err != nil || len(groups) != 1 || groups[0].AccessKeySecret != "src-secret-value" {
		t.Fatalf("expected restored group secret to survive restart, got %+v err=%v", groups, err)
	}
}

func TestLoadGroupsDoesNotWriteOnRead(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SaveGroups([]app.AccountGroup{{
		AccessKeyID:     "LTAI-NO-WRITE",
		AccessKeySecret: "secret-123",
		RegionID:        "cn-shanghai",
		MaxTraffic:      100,
	}}); err != nil {
		t.Fatal(err)
	}
	var rawBefore string
	if err := st.DB.QueryRow(`SELECT value FROM settings WHERE key='account_groups'`).Scan(&rawBefore); err != nil {
		t.Fatal(err)
	}
	if _, err := st.LoadGroups(); err != nil {
		t.Fatal(err)
	}
	var rawAfter string
	if err := st.DB.QueryRow(`SELECT value FROM settings WHERE key='account_groups'`).Scan(&rawAfter); err != nil {
		t.Fatal(err)
	}
	if rawBefore != rawAfter {
		t.Fatal("LoadGroups rewrote settings.account_groups on read")
	}
}

func TestTrafficProbeSpotRotationAPIKeysAndSessions(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if err := st.UpsertAccount(app.Account{
		AccessKeyID:     "LTAI-1",
		AccessKeySecret: "sec-1",
		RegionID:        "cn-hongkong",
		InstanceID:      "i-probe-1",
		MaxTraffic:      200,
		GroupKey:        "grp-1",
		InstanceStatus:  "Running",
		CloudPresence:   "present",
		PublicIP:        "203.0.113.4",
	}); err != nil {
		t.Fatal(err)
	}
	accounts, _ := st.LoadAccounts(false)
	accID := accounts[0].ID

	// 1. Traffic Probe
	probe, err := st.EnsureProbe(accID, "i-probe-1", false)
	if err != nil || probe.Token == "" {
		t.Fatalf("EnsureProbe failed: %+v err=%v", probe, err)
	}
	found, err := st.GetProbeByToken(probe.Token)
	if err != nil || found == nil || found.AccountID != accID {
		t.Fatalf("GetProbeByToken mismatch: %+v err=%v", found, err)
	}
	now := time.Now()
	month := app.BillingNow(now).Format("2006-01")
	updated, err := st.RecordProbeReport(accID, month, "eth0", "node1", "procfs", 10*(1024*1024*1024), 5*(1024*1024*1024), 1_000_000, now)
	if err != nil {
		t.Fatal(err)
	}
	if updated.EffectiveGB < 9.9 || updated.EffectiveGB > 10.1 || !updated.Online {
		t.Fatalf("unexpected probe report: %+v", updated)
	}
	if err := st.CalibrateProbe(accID, month, 15.0*1024*1024*1024); err != nil {
		t.Fatal(err)
	}
	cal, _ := st.GetProbeByAccount(accID)
	if cal.EffectiveGB < 14.9 || cal.EffectiveGB > 15.1 {
		t.Fatalf("expected calibrated effectiveGB ~15, got %v", cal.EffectiveGB)
	}

	// 2. Spot Template (preserves encrypted password on update)
	tpl, err := st.SaveSpotTemplate(app.SpotTemplate{
		AccountID:     accID,
		GroupKey:      "grp-1",
		InstanceID:    "i-probe-1",
		Enabled:       true,
		RegionID:      "cn-hongkong",
		InstanceType:  "ecs.e-c1m1.large",
		ImageID:       "debian_12",
		SpotStrategy:  "SpotAsPriceGo",
		LoginPassword: "SpotPass123!",
	})
	if err != nil || tpl.ID == 0 || tpl.LoginPassword != "SpotPass123!" {
		t.Fatalf("SaveSpotTemplate failed: %+v err=%v", tpl, err)
	}
	tpl.LoginPassword = ""
	tpl.Bandwidth = 200
	tpl2, err := st.SaveSpotTemplate(*tpl)
	if err != nil || tpl2.LoginPassword != "SpotPass123!" || tpl2.Bandwidth != 200 {
		t.Fatalf("expected SpotTemplate update to preserve password: %+v err=%v", tpl2, err)
	}

	// 3. Rotation Group
	rg, err := st.SaveRotationGroup(app.RotationGroup{
		Name:         "HK Pool",
		Mode:         "shift",
		Enabled:      true,
		ShiftHours:   6,
		DomainRecord: "hk.example.com",
		DNSMode:      "single_active",
		Members:      []app.RotationMember{{AccountID: accID, Priority: 1}},
	})
	if err != nil || rg.ID == 0 || len(rg.Members) != 1 {
		t.Fatalf("SaveRotationGroup failed: %+v err=%v", rg, err)
	}

	// 4. API Keys
	rawRead, recRead, err := st.CreateAPIKey("Widget", "read")
	if err != nil || rawRead == "" || recRead.ID == 0 {
		t.Fatalf("CreateAPIKey failed: %v", err)
	}
	if _, ok := st.VerifyAPIKey(rawRead, "read"); !ok {
		t.Fatal("read key should pass read scope")
	}
	if _, ok := st.VerifyAPIKey(rawRead, "control"); ok {
		t.Fatal("read-only key must not pass control scope")
	}
	if err := st.RevokeAPIKey(recRead.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := st.VerifyAPIKey(rawRead, "read"); ok {
		t.Fatal("revoked key must be rejected")
	}

	// 5. Multi-device Sessions
	_ = st.CreateSessionWithMeta("sess-aaa-11111111", "csrf-1", "198.51.100.1", "Safari", time.Hour)
	_ = st.CreateSessionWithMeta("sess-bbb-22222222", "csrf-2", "198.51.100.2", "Chrome", time.Hour)
	list, err := st.ListSessions("sess-aaa-11111111")
	if err != nil || len(list) != 2 {
		t.Fatalf("expected 2 sessions, got %+v err=%v", list, err)
	}
	if err := st.DeleteOtherSessions("sess-aaa-11111111"); err != nil {
		t.Fatal(err)
	}
	list, _ = st.ListSessions("sess-aaa-11111111")
	if len(list) != 1 || !list[0].Current {
		t.Fatalf("expected only current session left, got %+v", list)
	}

	// 6. Monotonic SetInstanceTraffic within same month
	if _, err := st.SetInstanceTraffic(accID, "i-probe-1", month, 20*(1024*1024*1024), now.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	rec, err := st.SetInstanceTraffic(accID, "i-probe-1", month, 12*(1024*1024*1024), now.UnixMilli()+1000)
	if err != nil {
		t.Fatal(err)
	}
	if rec.TrafficBytes < 20*(1024*1024*1024) {
		t.Fatalf("expected SetInstanceTraffic to keep monotonic max in same month, got %v", rec.TrafficBytes)
	}
}

func TestSessionHashingStepUpAndRevokeAllAuthArtifacts(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	rawCurrent := "raw-cookie-current-secret-token-1111"
	rawOther := "raw-cookie-other-secret-token-2222"
	rawRevoke := "raw-cookie-revoke-by-hash-3333"

	if err := st.CreateSessionWithMeta(rawCurrent, "csrf-secret-current", "198.51.100.10", "Mozilla/5.0", time.Hour); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateSessionWithMeta(rawOther, "csrf-secret-other", "198.51.100.11", "Safari/17.0", time.Hour); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateSessionWithMeta(rawRevoke, "csrf-secret-revoke", "198.51.100.12", "Chrome/120.0", time.Hour); err != nil {
		t.Fatal(err)
	}

	// Verify raw cookie token and plaintext CSRF are NEVER stored in SQLite.
	var rawCount int
	if err := st.DB.QueryRow(`SELECT COUNT(*) FROM sessions WHERE id IN (?,?,?)`, rawCurrent, rawOther, rawRevoke).Scan(&rawCount); err != nil {
		t.Fatal(err)
	}
	if rawCount != 0 {
		t.Fatalf("raw session cookie token leaked in sessions.id: count=%d", rawCount)
	}
	var storedCSRF string
	if err := st.DB.QueryRow(`SELECT csrf_token FROM sessions WHERE id=?`, hashToken(rawCurrent)).Scan(&storedCSRF); err != nil {
		t.Fatalf("expected hashed session row to exist: %v", err)
	}
	if !strings.HasPrefix(storedCSRF, "ENC1") || strings.Contains(storedCSRF, "csrf-secret-current") {
		t.Fatalf("expected sealed csrf_token, got %q", storedCSRF)
	}

	// Session lookup decrypts CSRF and validates empty input.
	if csrf, ok := st.Session("   "); ok || csrf != "" {
		t.Fatalf("empty session ID must fail, got csrf=%q ok=%v", csrf, ok)
	}
	csrf, ok := st.Session(rawCurrent)
	if !ok || csrf != "csrf-secret-current" {
		t.Fatalf("Session(rawCurrent) mismatch: csrf=%q ok=%v", csrf, ok)
	}

	// SessionCreatedAt returns timestamp for valid session and (0, false) for invalid/expired.
	createdAt, ok := st.SessionCreatedAt(rawCurrent)
	if !ok || createdAt <= 0 {
		t.Fatalf("SessionCreatedAt failed: createdAt=%d ok=%v", createdAt, ok)
	}
	if ts, ok := st.SessionCreatedAt("unknown-cookie"); ok || ts != 0 {
		t.Fatalf("unknown session must return (0, false), got (%d, %v)", ts, ok)
	}
	_ = st.CreateSessionWithMeta("raw-expired-session", "csrf-exp", "198.51.100.13", "UA", -5*time.Second)
	if ts, ok := st.SessionCreatedAt("raw-expired-session"); ok || ts != 0 {
		t.Fatalf("expired session must return (0, false), got (%d, %v)", ts, ok)
	}

	// ListSessions exposes only hash prefix and DeleteSession supports both hashed ID and raw cookie.
	sessions, err := st.ListSessions(rawCurrent)
	if err != nil || len(sessions) != 3 {
		t.Fatalf("expected 3 active sessions, got %+v err=%v", sessions, err)
	}
	var revokeHashID string
	for _, item := range sessions {
		if strings.Contains(item.ID, "raw-cookie") || strings.Contains(item.IDPrefix, "raw-cookie") {
			t.Fatalf("raw cookie leaked in ListSessions: %+v", item)
		}
		if item.ID == hashToken(rawRevoke) {
			revokeHashID = item.ID
		}
	}
	if revokeHashID == "" {
		t.Fatal("failed to locate hashed session ID in ListSessions")
	}
	st.DeleteSession(revokeHashID)
	if _, ok := st.Session(rawRevoke); ok {
		t.Fatal("DeleteSession(hashedID) did not revoke session")
	}

	// Seed passkey_challenges and telegram_action_tokens, then revoke all except current.
	if err := st.SavePasskeyChallenge("chal-1", "login", "", `{"challenge":"abc"}`, 5*time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateTelegramActionToken("tg-tok-1", "1001", "2002", "stop", 1, "{}", 5*time.Minute); err != nil {
		t.Fatal(err)
	}
	st.RevokeAllAuthArtifactsExcept(rawCurrent)

	if _, ok := st.Session(rawCurrent); !ok {
		t.Fatal("current session should survive RevokeAllAuthArtifactsExcept(rawCurrent)")
	}
	if _, ok := st.Session(rawOther); ok {
		t.Fatal("other session must be revoked by RevokeAllAuthArtifactsExcept")
	}
	var chalCount, tgCount int
	_ = st.DB.QueryRow(`SELECT COUNT(*) FROM passkey_challenges`).Scan(&chalCount)
	_ = st.DB.QueryRow(`SELECT COUNT(*) FROM telegram_action_tokens`).Scan(&tgCount)
	if chalCount != 0 || tgCount != 0 {
		t.Fatalf("expected challenges and telegram tokens to be cleared, got chal=%d tg=%d", chalCount, tgCount)
	}

	// RevokeAllAuthArtifactsExcept("") revokes ALL sessions.
	st.RevokeAllAuthArtifactsExcept("")
	if _, ok := st.Session(rawCurrent); ok {
		t.Fatal("RevokeAllAuthArtifactsExcept(\"\") must revoke all sessions")
	}
}

func TestLogRedactionProbeNaNGuardFallbackIPPasskeyCapAndBackupLogo(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// 1. AddLog redacts Telegram bot token, probe/API tokens, ENC1 blobs, and query secrets before persisting.
	sealedBlob, _ := st.Seal("my-top-secret")
	rawMsg := fmt.Sprintf("Post https://api.telegram.org/bot123456:SECRET_BOT_TOKEN_ABCDEF/sendMessage?AccessKeySecret=MyAKSecret999 probe=ecsp_1234567890abcdef key=ecsk_1234567890abcdef cipher=%s", sealedBlob)
	st.AddLog("error", rawMsg)

	var persisted string
	if err := st.DB.QueryRow(`SELECT message FROM logs ORDER BY id DESC LIMIT 1`).Scan(&persisted); err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"SECRET_BOT_TOKEN_ABCDEF", "MyAKSecret999", "ecsp_1234567890abcdef", "ecsk_1234567890abcdef", sealedBlob} {
		if strings.Contains(persisted, forbidden) {
			t.Fatalf("secret %q was persisted into SQLite logs: %s", forbidden, persisted)
		}
	}

	// 2. SaveGroups rejects invalid RegionID.
	if err := st.SaveGroups([]app.AccountGroup{{
		AccessKeyID:     "LTAI-BAD",
		AccessKeySecret: "sec",
		RegionID:        "cn-hongkong/evil.example.com?x=1",
	}}); err == nil {
		t.Fatal("expected SaveGroups to reject invalid RegionID")
	}

	// 3. Probe NaN/+Inf rejection, NULL float scan resilience, and string sanitization.
	if err := st.UpsertAccount(app.Account{
		AccessKeyID:     "LTAI-P",
		AccessKeySecret: "sec",
		RegionID:        "cn-hongkong",
		InstanceID:      "i-nan-guard",
		GroupKey:        "grp-nan",
		InstanceStatus:  "Running",
		CloudPresence:   "present",
		PublicIP:        "203.0.113.25",
	}); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(false)
	accID := accs[0].ID
	if _, err := st.EnsureProbe(accID, "i-nan-guard", false); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	month := app.BillingNow(now).Format("2006-01")
	for _, badVal := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		if _, err := st.RecordProbeReport(accID, month, "eth0", "host", "procfs", badVal, 0, 0, now); err == nil {
			t.Fatalf("expected RecordProbeReport to reject %v", badVal)
		}
		if _, err := st.SetProbeCalibrationOffset(accID, badVal); err == nil {
			t.Fatalf("expected SetProbeCalibrationOffset to reject %v", badVal)
		}
	}
	longIface := "eth0<script>alert(1)</script>" + strings.Repeat("x", 60)
	longHost := "node-1\r\n" + strings.Repeat("h", 200)
	sanitizedProbe, err := st.RecordProbeReport(accID, month, longIface, longHost, "evil_source", 1024, 2048, 100, now)
	if err != nil {
		t.Fatalf("RecordProbeReport valid call failed: %v", err)
	}
	if len([]rune(sanitizedProbe.InterfaceName)) > 32 || strings.ContainsAny(sanitizedProbe.InterfaceName, "<>()/") {
		t.Fatalf("iface not sanitized/truncated: %q", sanitizedProbe.InterfaceName)
	}
	if len([]rune(sanitizedProbe.Hostname)) > 128 || strings.ContainsAny(sanitizedProbe.Hostname, "\r\n") {
		t.Fatalf("hostname not sanitized/truncated: %q", sanitizedProbe.Hostname)
	}
	if sanitizedProbe.Source != "procfs" {
		t.Fatalf("expected source to be restricted to procfs/vnstat, got %q", sanitizedProbe.Source)
	}
	// Simulate legacy NULL float columns in traffic_probes and verify scan still works.
	if _, err := st.DB.Exec(`UPDATE traffic_probes SET tx_bytes=NULL,rx_bytes=NULL,monthly_bytes=NULL,calibration_offset_bytes=NULL,last_rate_bps=NULL WHERE account_id=?`, accID); err != nil {
		t.Fatal(err)
	}
	if p, err := st.GetProbeByAccount(accID); err != nil || p == nil {
		t.Fatalf("expected COALESCE to protect scan against NULL float columns: p=%+v err=%v", p, err)
	}

	// 4. Rotation FallbackIP rejects Alibaba Cloud metadata / CGNAT 100.100.100.200.
	if _, err := st.SaveRotationGroup(app.RotationGroup{
		Name:         "Metadata Reject Pool",
		Mode:         "failover",
		Enabled:      true,
		DomainRecord: "pool.example.com",
		FallbackIP:   "100.100.100.200",
		Members:      []app.RotationMember{{AccountID: accID, Priority: 1}},
	}); err == nil {
		t.Fatal("expected 100.100.100.200 to be rejected as FallbackIP")
	}
	if _, err := st.SaveRotationGroup(app.RotationGroup{
		Name:         "Valid Public Pool",
		Mode:         "failover",
		Enabled:      true,
		DomainRecord: "pool.example.com",
		FallbackIP:   "203.0.113.88",
		Members:      []app.RotationMember{{AccountID: accID, Priority: 1}},
	}); err != nil {
		t.Fatalf("expected RFC 5737 public test IP 203.0.113.88 to be accepted: %v", err)
	}

	// 5. passkey_challenges capped at 64 rows under unauthenticated flood.
	for i := 0; i < 90; i++ {
		if err := st.SavePasskeyChallenge(fmt.Sprintf("flood-%03d", i), "login", "", `{"challenge":"x"}`, 5*time.Minute); err != nil {
			t.Fatal(err)
		}
	}
	var totalChallenges int
	if err := st.DB.QueryRow(`SELECT COUNT(*) FROM passkey_challenges`).Scan(&totalChallenges); err != nil {
		t.Fatal(err)
	}
	if totalChallenges != 64 {
		t.Fatalf("expected passkey_challenges to be capped at 64 rows, got %d", totalChallenges)
	}
	// Newest challenge must still be consumable.
	if _, ok, err := st.ConsumePasskeyChallenge("flood-089", "login", ""); err != nil || !ok {
		t.Fatalf("expected newest passkey challenge to remain valid: ok=%v err=%v", ok, err)
	}

	// 6. VerifyAPIKey throttles last_used_at writes within 60s window.
	rawKey, _, err := st.CreateAPIKey("Throttled", "read")
	if err != nil {
		t.Fatal(err)
	}
	rec1, ok := st.VerifyAPIKey(rawKey, "read")
	if !ok || rec1.LastUsedAt == 0 {
		t.Fatalf("first VerifyAPIKey should record last_used_at: %+v ok=%v", rec1, ok)
	}
	recentTS := time.Now().Unix() - 10
	_, _ = st.DB.Exec(`UPDATE api_keys SET last_used_at=? WHERE id=?`, recentTS, rec1.ID)
	rec2, ok := st.VerifyAPIKey(rawKey, "read")
	if !ok || rec2.LastUsedAt != recentTS {
		t.Fatalf("expected last_used_at write to be throttled within 60s: got %d want %d", rec2.LastUsedAt, recentTS)
	}

	// 7. RestoreSnapshot resets unsafe app_logo_url to empty string.
	_ = st.SetAdminPassword("admin-logo-pass")
	_ = st.SetSetting("app_logo_url", "javascript:alert(1)")
	snap := filepath.Join(t.TempDir(), "malicious-logo.sqlite")
	if err := st.Snapshot(snap); err != nil {
		t.Fatal(err)
	}
	dst, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dst.Close()
	if err := dst.RestoreSnapshot(snap, st.EncryptionKey()); err != nil {
		t.Fatal(err)
	}
	if gotLogo := dst.GetSetting("app_logo_url", ""); gotLogo != "" {
		t.Fatalf("expected unsafe restored app_logo_url to be cleared, got %q", gotLogo)
	}
}
