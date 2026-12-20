package store

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
)

func TestSessionAndPasskeyChallengeRejectHashedIDFallback(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	rawCookie := "raw-session-cookie-secret-987654321"
	if err := st.CreateSessionWithMeta(rawCookie, "csrf-value-abc", "198.51.100.1", "TestUA", time.Hour); err != nil {
		t.Fatal(err)
	}

	var storedHashedID string
	if err := st.DB.QueryRow(`SELECT id FROM sessions LIMIT 1`).Scan(&storedHashedID); err != nil {
		t.Fatal(err)
	}
	if storedHashedID == rawCookie || storedHashedID != hashToken(rawCookie) {
		t.Fatalf("unexpected stored sessions.id: got %q want %q", storedHashedID, hashToken(rawCookie))
	}

	// Legitimate raw cookie authenticates cleanly.
	if csrf, ok := st.Session(rawCookie); !ok || csrf != "csrf-value-abc" {
		t.Fatalf("Session(rawCookie) failed: csrf=%q ok=%v", csrf, ok)
	}
	if ts, ok := st.SessionCreatedAt(rawCookie); !ok || ts <= 0 {
		t.Fatalf("SessionCreatedAt(rawCookie) failed: ts=%d ok=%v", ts, ok)
	}

	// Sending the leaked hashed sessions.id from SQLite as a cookie MUST fail!
	if csrf, ok := st.Session(storedHashedID); ok || csrf != "" {
		t.Fatalf("Session(storedHashedID) bypassed authentication! csrf=%q ok=%v", csrf, ok)
	}
	if ts, ok := st.SessionCreatedAt(storedHashedID); ok || ts != 0 {
		t.Fatalf("SessionCreatedAt(storedHashedID) bypassed lookup! ts=%d ok=%v", ts, ok)
	}

	// Passkey challenge bound to session MUST reject stored hashed session_id.
	if err := st.SavePasskeyChallenge("chal-reg-1", "register", rawCookie, `{"challenge":"secret"}`, 5*time.Minute); err != nil {
		t.Fatal(err)
	}
	var storedChalSessID string
	if err := st.DB.QueryRow(`SELECT session_id FROM passkey_challenges WHERE id='chal-reg-1'`).Scan(&storedChalSessID); err != nil {
		t.Fatal(err)
	}
	if storedChalSessID != hashToken(rawCookie) {
		t.Fatalf("unexpected stored challenge session_id: %q", storedChalSessID)
	}
	if data, ok, err := st.ConsumePasskeyChallenge("chal-reg-1", "register", storedChalSessID); err != nil || ok || data != "" {
		t.Fatalf("ConsumePasskeyChallenge accepted hashed session_id: ok=%v data=%q err=%v", ok, data, err)
	}
	// Legitimate raw cookie still consumes the unspent challenge.
	if data, ok, err := st.ConsumePasskeyChallenge("chal-reg-1", "register", rawCookie); err != nil || !ok || data != `{"challenge":"secret"}` {
		t.Fatalf("ConsumePasskeyChallenge(rawCookie) failed: ok=%v data=%q err=%v", ok, data, err)
	}
}

func TestProbeDownwardCalibrationSharedBWToEIPNeverNegative(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if err := st.UpsertAccount(app.Account{
		AccessKeyID:    "ak-probe",
		AccessKeySecret: "sec-probe",
		RegionID:       "cn-hongkong",
		GroupKey:       "g-probe",
		InstanceID:     "i-probe-neg",
		InstanceStatus: "Running",
	}); err != nil {
		t.Fatal(err)
	}
	accounts, err := st.LoadAccounts(false)
	if err != nil || len(accounts) != 1 {
		t.Fatalf("load accounts: %v len=%d", err, len(accounts))
	}
	accID := accounts[0].ID

	if _, err := st.EnsureProbeWithMode(accID, "i-probe-neg", false, "shared_bw"); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	month := app.BillingNow(now).Format("2006-01")
	const gib = float64(1 << 30)

	// shared_bw mode: monthly = max(tx=10 GiB, rx=100 GiB) = 100 GiB.
	p, err := st.RecordProbeReport(accID, month, "eth0", "host-1", "procfs", 10*gib, 100*gib, 0, now)
	if err != nil {
		t.Fatal(err)
	}
	if p.EffectiveGB < 99.9 || p.EffectiveGB > 100.1 {
		t.Fatalf("expected ~100 GB in shared_bw mode, got %v", p.EffectiveGB)
	}

	// Operator calibrates downward to 50 GiB -> calibration_offset_bytes = -50 GiB.
	applied, effGB, err := st.ManualCalibrateProbe(accID, month, 50*gib, true)
	if err != nil || !applied || effGB < 49.9 || effGB > 50.1 {
		t.Fatalf("ManualCalibrateProbe downward failed: applied=%v effGB=%v err=%v", applied, effGB, err)
	}

	// Switch net_mode from shared_bw -> eip (tx=10 GiB, old offset=-50 GiB would have yielded -40 GiB!).
	switched, err := st.SetProbeNetMode(accID, "eip")
	if err != nil {
		t.Fatal(err)
	}
	if switched.EffectiveGB < 0 || switched.PeakBytes < 0 || switched.MonthlyBytes+switched.CalibrationOffsetBytes < 0 {
		t.Fatalf("negative probe state after shared_bw->eip switch: %+v", switched)
	}
	if switched.EffectiveGB != 0 {
		t.Fatalf("expected clamped EffectiveGB=0 after switch, got %v", switched.EffectiveGB)
	}

	// Next report with +5 GiB outbound growth tracks cleanly from 0 -> 5 GiB.
	next, err := st.RecordProbeReport(accID, month, "eth0", "host-1", "procfs", 15*gib, 100*gib, 0, now.Add(15*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if next.EffectiveGB < 4.9 || next.EffectiveGB > 5.1 {
		t.Fatalf("expected ~5 GB after +5 GiB tx growth, got %v", next.EffectiveGB)
	}

	// Even if DB rows contain corrupted negative values, scanProbe clamps EffectiveGB & PeakBytes >= 0.
	if _, err := st.DB.Exec(`UPDATE traffic_probes SET calibration_offset_bytes=?,peak_bytes=? WHERE account_id=?`, -500*gib, -100*gib, accID); err != nil {
		t.Fatal(err)
	}
	corrupted, err := st.GetProbeByAccount(accID)
	if err != nil || corrupted == nil {
		t.Fatalf("GetProbeByAccount failed: %v", err)
	}
	if corrupted.EffectiveGB < 0 || corrupted.PeakBytes < 0 {
		t.Fatalf("scanProbe failed to clamp negative values: %+v", corrupted)
	}
}

func TestProbeConcurrentReportsAndCalibrationsSerialized(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if err := st.UpsertAccount(app.Account{
		AccessKeyID:    "ak-race",
		AccessKeySecret: "sec-race",
		RegionID:       "cn-hongkong",
		GroupKey:       "g-race",
		InstanceID:     "i-probe-race",
		InstanceStatus: "Running",
	}); err != nil {
		t.Fatal(err)
	}
	accounts, err := st.LoadAccounts(false)
	if err != nil || len(accounts) != 1 {
		t.Fatal(err)
	}
	accID := accounts[0].ID

	if _, err := st.EnsureProbeWithMode(accID, "i-probe-race", false, "eip"); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	month := app.BillingNow(now).Format("2006-01")
	const gib = float64(1 << 30)

	if _, err := st.RecordProbeReport(accID, month, "eth0", "host-r", "procfs", 10*gib, 5*gib, 0, now); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	errCh := make(chan error, 64)

	// Writer 1: continuous 15s probe reports with growing tx.
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 1; i <= 30; i++ {
			if _, rErr := st.RecordProbeReport(accID, month, "eth0", "host-r", "procfs", float64(10+i)*gib, 5*gib, 100, now.Add(time.Duration(i)*time.Second)); rErr != nil {
				errCh <- fmt.Errorf("report %d: %w", i, rErr)
				return
			}
		}
	}()

	// Writer 2: concurrent cloud upward calibration to 200 GiB (must NEVER be overwritten by reports!).
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 15; i++ {
			if cErr := st.CalibrateProbe(accID, month, 200*gib); cErr != nil {
				errCh <- fmt.Errorf("calibrate %d: %w", i, cErr)
				return
			}
		}
	}()

	// Writer 3: concurrent net-mode toggles.
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 15; i++ {
			mode := "shared_bw"
			if i%2 == 1 {
				mode = "eip"
			}
			if _, mErr := st.SetProbeNetMode(accID, mode); mErr != nil {
				errCh <- fmt.Errorf("mode %d: %w", i, mErr)
				return
			}
		}
	}()

	wg.Wait()
	close(errCh)
	for e := range errCh {
		t.Fatal(e)
	}

	finalProbe, err := st.GetProbeByAccount(accID)
	if err != nil || finalProbe == nil {
		t.Fatalf("final probe load failed: %v", err)
	}
	if finalProbe.EffectiveGB < 199.9 {
		t.Fatalf("upward calibration to 200 GiB was lost under concurrent reports/mode switches: effectiveGB=%v probe=%+v", finalProbe.EffectiveGB, finalProbe)
	}
}

func TestRestoreSnapshotRejectsLegacyFalsePasswordLoginWithoutPasskeys(t *testing.T) {
	dst, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dst.Close()
	if err := dst.SetAdminPassword("live-admin-pass"); err != nil {
		t.Fatal(err)
	}
	if err := dst.SetSetting("app_name", "live-panel"); err != nil {
		t.Fatal(err)
	}

	for _, val := range []string{"0", "false", "FALSE", "off", "no"} {
		src, err := Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		_ = src.SetAdminPassword("backup-pass")
		_ = src.SetSetting("app_name", "locked-"+val)
		_ = src.SetSetting("password_login_enabled", val)
		snap := filepath.Join(t.TempDir(), "snap-"+val+".sqlite")
		if err := src.Snapshot(snap); err != nil {
			src.Close()
			t.Fatal(err)
		}
		key := src.EncryptionKey()
		src.Close()

		if err := dst.RestoreSnapshot(snap, key); err == nil {
			t.Fatalf("RestoreSnapshot must reject password_login_enabled=%q with 0 passkeys", val)
		}
		if got := dst.GetSetting("app_name", ""); got != "live-panel" {
			t.Fatalf("destination mutated on rollback for %q: app_name=%q", val, got)
		}
	}

	// Legacy truthy "true" with 0 passkeys must succeed.
	srcOK, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_ = srcOK.SetAdminPassword("backup-pass-ok")
	_ = srcOK.SetSetting("app_name", "restored-true")
	_ = srcOK.SetSetting("password_login_enabled", "true")
	snapOK := filepath.Join(t.TempDir(), "snap-true.sqlite")
	if err := srcOK.Snapshot(snapOK); err != nil {
		srcOK.Close()
		t.Fatal(err)
	}
	okKey := srcOK.EncryptionKey()
	srcOK.Close()

	if err := dst.RestoreSnapshot(snapOK, okKey); err != nil {
		t.Fatalf("RestoreSnapshot should allow password_login_enabled='true' with 0 passkeys: %v", err)
	}
	if got := dst.GetSetting("app_name", ""); got != "restored-true" {
		t.Fatalf("expected restored app_name='restored-true', got %q", got)
	}
}

func TestRestoreSnapshotImmediatelySealsPlaintextSecrets(t *testing.T) {
	// Test BOTH same-key and cross-key restores with legacy plaintext secrets!
	for _, sameKey := range []bool{true, false} {
		name := "cross_key"
		if sameKey {
			name = "same_key"
		}
		t.Run(name, func(t *testing.T) {
			src, err := Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer src.Close()
			if err := src.SetAdminPassword("admin-secret-pass"); err != nil {
				t.Fatal(err)
			}
			if _, err := src.DB.Exec(`INSERT INTO accounts(access_key_id,access_key_secret,region_id,instance_id,group_key,is_deleted) VALUES('LTAI-P','plain-ak-secret','cn-hongkong','i-plain','g-plain',0)`); err != nil {
				t.Fatal(err)
			}
			if _, err := src.DB.Exec(`INSERT INTO passkey_credentials(credential_id,credential_data,created_at) VALUES('pk-plain','{"id":"pk-plain"}',1700000000)`); err != nil {
				t.Fatal(err)
			}
			if _, err := src.DB.Exec(`INSERT INTO traffic_probes(account_id,instance_id,token_hash,token_encrypted,enabled,created_at,updated_at) VALUES(1,'i-plain','hash-plain','plain-probe-token',1,1700000000,1700000000)`); err != nil {
				t.Fatal(err)
			}
			if _, err := src.DB.Exec(`INSERT INTO spot_templates(group_key,region_id,instance_type,login_password,created_at,updated_at) VALUES('g-plain','cn-hongkong','ecs.t6','plain-spot-pass',1700000000,1700000000)`); err != nil {
				t.Fatal(err)
			}
			for k, v := range map[string]string{
				"notify_password":       "plain-smtp-pass",
				"notify_tg_token":       "plain-tg-token",
				"ddns_cf_token":         "plain-cf-token",
				"ddns_secret_alidns":    "plain-alidns-secret",
				"backup_secret":         "plain-backup-secret",
				"account_group_secrets": `{"g-plain":"plain-group-secret"}`,
				"account_groups":        `[{"groupKey":"g-plain","AccessKeyId":"LTAI-P","AccessKeySecret":"plain-embedded-secret","regionId":"cn-hongkong"}]`,
			} {
				if err := src.SetSetting(k, v); err != nil {
					t.Fatal(err)
				}
			}

			snap := filepath.Join(t.TempDir(), "plaintext-backup.sqlite")
			if err := src.Snapshot(snap); err != nil {
				t.Fatal(err)
			}

			dst := src
			if !sameKey {
				var openErr error
				dst, openErr = Open(t.TempDir())
				if openErr != nil {
					t.Fatal(openErr)
				}
				defer dst.Close()
			}

			if err := dst.RestoreSnapshot(snap, src.EncryptionKey()); err != nil {
				t.Fatalf("RestoreSnapshot failed: %v", err)
			}

			// Immediately verify raw SQLite rows are ENC1-sealed and decrypt cleanly (no restart!).
			checkSealed := func(label, raw, wantPlain string) {
				t.Helper()
				if !strings.HasPrefix(raw, "ENC1") {
					t.Fatalf("%s left plaintext after restore: %q", label, raw)
				}
				got, decErr := dst.OpenSecret(raw)
				if decErr != nil || got != wantPlain {
					t.Fatalf("%s decrypt mismatch: got=%q want=%q err=%v", label, got, wantPlain, decErr)
				}
			}

			var rawVal string
			_ = dst.DB.QueryRow(`SELECT access_key_secret FROM accounts WHERE instance_id='i-plain'`).Scan(&rawVal)
			checkSealed("accounts.access_key_secret", rawVal, "plain-ak-secret")

			_ = dst.DB.QueryRow(`SELECT credential_data FROM passkey_credentials WHERE credential_id='pk-plain'`).Scan(&rawVal)
			checkSealed("passkey_credentials.credential_data", rawVal, `{"id":"pk-plain"}`)

			_ = dst.DB.QueryRow(`SELECT token_encrypted FROM traffic_probes WHERE instance_id='i-plain'`).Scan(&rawVal)
			checkSealed("traffic_probes.token_encrypted", rawVal, "plain-probe-token")

			_ = dst.DB.QueryRow(`SELECT login_password FROM spot_templates WHERE group_key='g-plain'`).Scan(&rawVal)
			checkSealed("spot_templates.login_password", rawVal, "plain-spot-pass")

			for k, want := range map[string]string{
				"notify_password":    "plain-smtp-pass",
				"notify_tg_token":    "plain-tg-token",
				"ddns_cf_token":      "plain-cf-token",
				"ddns_secret_alidns": "plain-alidns-secret",
				"backup_secret":      "plain-backup-secret",
			} {
				checkSealed("settings."+k, dst.GetSetting(k, ""), want)
			}

			var groupSecrets map[string]string
			if err := json.Unmarshal([]byte(dst.GetSetting("account_group_secrets", "{}")), &groupSecrets); err != nil {
				t.Fatal(err)
			}
			checkSealed("account_group_secrets[g-plain]", groupSecrets["g-plain"], "plain-group-secret")

			var groupItems []map[string]any
			if err := json.Unmarshal([]byte(dst.GetSetting("account_groups", "[]")), &groupItems); err != nil || len(groupItems) != 1 {
				t.Fatalf("account_groups decode failed: %v", err)
			}
			embedded, _ := groupItems[0]["AccessKeySecret"].(string)
			checkSealed("account_groups[0].AccessKeySecret", embedded, "plain-embedded-secret")
		})
	}
}

func TestPurgeCloudMissingDeletesPerAccountSettings(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if err := st.UpsertAccount(app.Account{
		AccessKeyID:    "ak-purge",
		AccessKeySecret: "sec-purge",
		RegionID:       "cn-hongkong",
		GroupKey:       "g-purge",
		InstanceID:     "i-purge-settings",
		InstanceStatus: "Running",
	}); err != nil {
		t.Fatal(err)
	}
	accounts, err := st.LoadAccounts(false)
	if err != nil || len(accounts) != 1 {
		t.Fatal(err)
	}
	id := accounts[0].ID

	perAccountKeys := []string{
		fmt.Sprint("paused_", id),
		fmt.Sprint("throttle_orig_", id),
		fmt.Sprint("dns_verify_pending_", id),
		fmt.Sprint("quiet_window_", id),
		fmt.Sprint("preview_", id),
		fmt.Sprint("probe_notified_", id),
	}
	for _, k := range perAccountKeys {
		if err := st.SetSetting(k, "12345"); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.SetSetting("app_name", "keep-global-setting"); err != nil {
		t.Fatal(err)
	}

	purged, err := st.PurgeCloudMissing("ak-purge", "cn-hongkong", "i-purge-settings")
	if err != nil || !purged {
		t.Fatalf("PurgeCloudMissing failed: purged=%v err=%v", purged, err)
	}
	for _, k := range perAccountKeys {
		if got := st.GetSetting(k, ""); got != "" {
			t.Fatalf("per-account setting %q leaked after PurgeCloudMissing: %q", k, got)
		}
	}
	if got := st.GetSetting("app_name", ""); got != "keep-global-setting" {
		t.Fatalf("global setting app_name altered: %q", got)
	}
}

func TestPruneMaintenancePrunesExpiredEphemeralSettingsSafely(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	expiredTS := fmt.Sprint(now.Add(-65 * 24 * time.Hour).Unix())
	recentTS := fmt.Sprint(now.Add(-10 * 24 * time.Hour).Unix())

	mustDelete := map[string]string{
		"dedup_old_sig":                   expiredTS,
		"anomaly_owner20260101USD":        expiredTS,
		"confirm_abcd_2026-01_pending":    expiredTS,
		"confirm_abcd_2026-01":            `{"verified":true,"checkedAt":1700000000}`,
		"warn_abcd_2026-01":               "80",
		"warn_legacy_ts":                  expiredTS,
		"paid_owner20260101USD":           expiredTS,
		"budget_all_exhausted_1_2026-01":  expiredTS,
	}
	mustKeep := map[string]string{
		"dedup_recent_sig":                recentTS,
		"anomaly_owner20261215USD":        recentTS,
		"confirm_abcd_2026-12_pending":    recentTS,
		"confirm_abcd_2026-12":            `{"verified":false,"checkedAt":1797000000}`,
		"warn_abcd_2026-12":               "80",
		"paid_owner20261215USD":           recentTS,
		"budget_all_exhausted_1_2026-12":  recentTS,
		"dedup_nonnumeric":                "keep-me-not-a-timestamp",
		"warn_nonnumeric":                 "custom-text",
		"alert_dedup_seconds":             "120",
		"notify_tg_confirm_ttl":           "60",
		"app_name":                        "ECS Console",
	}

	for k, v := range mustDelete {
		if err := st.SetSetting(k, v); err != nil {
			t.Fatal(err)
		}
	}
	for k, v := range mustKeep {
		if err := st.SetSetting(k, v); err != nil {
			t.Fatal(err)
		}
	}

	if err := st.PruneMaintenance(now); err != nil {
		t.Fatalf("PruneMaintenance failed: %v", err)
	}

	for k := range mustDelete {
		if got := st.GetSetting(k, ""); got != "" {
			t.Fatalf("expected expired ephemeral setting %q to be pruned, still %q", k, got)
		}
	}
	for k, want := range mustKeep {
		if got := st.GetSetting(k, ""); got != want {
			t.Fatalf("setting %q should have been preserved as %q, got %q", k, want, got)
		}
	}
}
