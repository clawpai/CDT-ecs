package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/store"
)

func TestHTTPAuthRejectsStoredHashedSessionIDCookie(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SetAdminPassword("admin-pass-123"); err != nil {
		t.Fatal(err)
	}
	rawCookie := "legit-raw-session-token-xyz"
	if err := st.CreateSession(rawCookie, "legit-csrf-xyz", time.Hour); err != nil {
		t.Fatal(err)
	}

	var storedHash string
	if err := st.DB.QueryRow(`SELECT id FROM sessions LIMIT 1`).Scan(&storedHash); err != nil {
		t.Fatal(err)
	}

	srv := New(st, t.TempDir(), "", "setup-tok", nil)
	h := srv.Handler()

	// Sending the leaked DB hash as ecs_session cookie MUST be rejected.
	reqCheck := httptest.NewRequest(http.MethodGet, "/index.php?action=check_login", nil)
	reqCheck.AddCookie(&http.Cookie{Name: "ecs_session", Value: storedHash})
	recCheck := httptest.NewRecorder()
	h.ServeHTTP(recCheck, reqCheck)
	var checkBody map[string]any
	if err := json.Unmarshal(recCheck.Body.Bytes(), &checkBody); err != nil {
		t.Fatal(err)
	}
	if checkBody["logged_in"] != false {
		t.Fatalf("leaked hashed sessions.id authenticated check_login: %+v", checkBody)
	}

	reqStatus := httptest.NewRequest(http.MethodGet, "/index.php?action=get_status", nil)
	reqStatus.AddCookie(&http.Cookie{Name: "ecs_session", Value: storedHash})
	recStatus := httptest.NewRecorder()
	h.ServeHTTP(recStatus, reqStatus)
	if recStatus.Code != http.StatusForbidden {
		t.Fatalf("leaked hashed sessions.id got HTTP %d on get_status, want 403", recStatus.Code)
	}

	// Legitimate raw cookie still authenticates cleanly.
	reqOK := httptest.NewRequest(http.MethodGet, "/index.php?action=check_login", nil)
	reqOK.AddCookie(&http.Cookie{Name: "ecs_session", Value: rawCookie})
	recOK := httptest.NewRecorder()
	h.ServeHTTP(recOK, reqOK)
	var okBody map[string]any
	if err := json.Unmarshal(recOK.Body.Bytes(), &okBody); err != nil {
		t.Fatal(err)
	}
	if okBody["logged_in"] != true {
		t.Fatalf("legit raw cookie failed check_login: %+v", okBody)
	}
}

func TestSetupInvalidAutoThrottleDoesNotBrickInitialization(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	srv := New(st, t.TempDir(), "", "setup-secret-token", nil)
	h := srv.Handler()

	// 1. Setup with valid admin_password + invalid auto_throttle_mbps MUST fail
	// without persisting admin_password (so system stays uninitialized!).
	badPayload, _ := json.Marshal(map[string]any{
		"admin_password":        "first-admin-pass",
		"traffic_threshold":     95,
		"auto_throttle_enabled": true,
		"auto_throttle_percent": 85,
		"auto_throttle_mbps":    999,
	})
	req1 := httptest.NewRequest(http.MethodPost, "/index.php?action=setup", bytes.NewReader(badPayload))
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("X-Setup-Token", "setup-secret-token")
	rec1 := httptest.NewRecorder()
	h.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid auto_throttle_mbps during setup, got %d: %s", rec1.Code, rec1.Body.String())
	}
	if st.IsInitialized() {
		t.Fatal("failed setup persisted admin_password and bricked initialization!")
	}

	// 2. Retrying setup with valid settings now succeeds cleanly!
	goodPayload, _ := json.Marshal(map[string]any{
		"admin_password":        "first-admin-pass",
		"traffic_threshold":     95,
		"auto_throttle_enabled": true,
		"auto_throttle_percent": 85,
		"auto_throttle_mbps":    50,
	})
	req2 := httptest.NewRequest(http.MethodPost, "/index.php?action=setup", bytes.NewReader(goodPayload))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("X-Setup-Token", "setup-secret-token")
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("retry setup failed after rejected invalid setup: %d %s", rec2.Code, rec2.Body.String())
	}
	if !st.IsInitialized() || !st.CheckAdminPassword("first-admin-pass") {
		t.Fatal("valid retry setup did not initialize admin password")
	}
}

func TestSaveConfigPasswordChangeAtomicityAndRevocation(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SetAdminPassword("original-pass-1"); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateSession("sess-cur", "csrf-cur", time.Hour); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateSession("sess-other", "csrf-other", time.Hour); err != nil {
		t.Fatal(err)
	}
	if err := st.SavePasskeyChallenge("chal-1", "login", "", `{"c":"1"}`, 5*time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateTelegramActionToken("tg-1", "u1", "c1", "stop", 1, "{}", 5*time.Minute); err != nil {
		t.Fatal(err)
	}

	srv := New(st, t.TempDir(), "", "tok", nil)
	h := srv.Handler()

	postSaveConfig := func(payload map[string]any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/index.php?action=save_config", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-CSRF-Token", "csrf-cur")
		req.AddCookie(&http.Cookie{Name: "ecs_session", Value: "sess-cur"})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// 1. Password change combined with invalid auto_throttle_mbps -> MUST NOT change password or revoke sessions.
	rec := postSaveConfig(map[string]any{
		"admin_password":        "should-not-persist-1",
		"traffic_threshold":     95,
		"auto_throttle_enabled": true,
		"auto_throttle_mbps":    500,
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid auto_throttle_mbps, got %d: %s", rec.Code, rec.Body.String())
	}
	if !st.CheckAdminPassword("original-pass-1") || st.CheckAdminPassword("should-not-persist-1") {
		t.Fatal("password mutated despite validation failure")
	}
	if _, ok := st.Session("sess-other"); !ok {
		t.Fatal("other session was unexpectedly revoked on failed save_config")
	}

	// 2. Password change combined with password_login_enabled=false & 0 passkeys -> MUST NOT change password!
	rec = postSaveConfig(map[string]any{
		"admin_password":         "should-not-persist-2",
		"traffic_threshold":      95,
		"password_login_enabled": false,
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on passkey lock violation, got %d: %s", rec.Code, rec.Body.String())
	}
	if !st.CheckAdminPassword("original-pass-1") || st.CheckAdminPassword("should-not-persist-2") {
		t.Fatal("password mutated despite passkey lockout guard failure")
	}
	if _, ok := st.Session("sess-other"); !ok {
		t.Fatal("other session was unexpectedly revoked on failed save_config")
	}

	// 3. Valid password change -> atomically persists new password AND revokes other sessions/challenges/tokens.
	rec = postSaveConfig(map[string]any{
		"admin_password":    "rotated-pass-2",
		"traffic_threshold": 92,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on valid password change, got %d: %s", rec.Code, rec.Body.String())
	}
	if !st.CheckAdminPassword("rotated-pass-2") || st.CheckAdminPassword("original-pass-1") {
		t.Fatal("valid password rotation did not persist")
	}
	if _, ok := st.Session("sess-cur"); !ok {
		t.Fatal("current session must survive password rotation")
	}
	if _, ok := st.Session("sess-other"); ok {
		t.Fatal("other session must be revoked atomically on password rotation")
	}
	var chalCnt, tgCnt int
	_ = st.DB.QueryRow(`SELECT COUNT(*) FROM passkey_challenges`).Scan(&chalCnt)
	_ = st.DB.QueryRow(`SELECT COUNT(*) FROM telegram_action_tokens`).Scan(&tgCnt)
	if chalCnt != 0 || tgCnt != 0 {
		t.Fatalf("expected passkey_challenges and telegram_action_tokens cleared, got chal=%d tg=%d", chalCnt, tgCnt)
	}
}

type legacyReplaceGuardCloud struct {
	cloud.Client
	profile       *app.EIPProfile
	inspectErr    error
	allocateCalls int
}

func (c *legacyReplaceGuardCloud) InspectEIPProfile(_ context.Context, _, _ string) (*app.EIPProfile, error) {
	if c.inspectErr != nil {
		return nil, c.inspectErr
	}
	return c.profile, nil
}

func (c *legacyReplaceGuardCloud) AllocateEIP(_ context.Context, _ string) (string, string, error) {
	c.allocateCalls++
	return "eip-new-999", "203.0.113.99", nil
}

func (c *legacyReplaceGuardCloud) UnassociateEIP(_ context.Context, _, _ string) error {
	return nil
}

func (c *legacyReplaceGuardCloud) AssociateEIP(_ context.Context, _, _, _ string) error {
	return nil
}

func (c *legacyReplaceGuardCloud) ReleaseEIP(_ context.Context, _, _ string) error {
	return nil
}

func (c *legacyReplaceGuardCloud) AllocateEIPWithProfile(_ context.Context, _ cloud.EIPAllocateOptions) (string, string, error) {
	c.allocateCalls++
	return "eip-new-999", "203.0.113.99", nil
}

func (c *legacyReplaceGuardCloud) AddCommonBandwidthPackageIP(_ context.Context, _, _, _ string) error {
	return nil
}

func (c *legacyReplaceGuardCloud) RemoveCommonBandwidthPackageIP(_ context.Context, _, _, _ string) error {
	return nil
}

func TestLegacyReplaceIPRejectsCBWPPrePaidAndDeletionProtection(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SetAdminPassword("admin-pass-123"); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateSession("sess-eip", "csrf-eip", time.Hour); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertAccount(app.Account{
		AccessKeyID:       "ak-eip",
		AccessKeySecret:   "sec-eip",
		RegionID:          "cn-hongkong",
		GroupKey:          "g-eip",
		InstanceID:        "i-eip-1",
		InstanceStatus:    "Running",
		PublicIPMode:      "eip",
		PublicIP:          "198.51.100.10",
		EIPAllocationID:   "eip-old-1",
		EIPAddress:        "198.51.100.10",
		EIPManaged:        true,
		InternetBandwidth: 100,
	}); err != nil {
		t.Fatal(err)
	}
	accounts, err := st.LoadAccounts(false)
	if err != nil || len(accounts) != 1 {
		t.Fatal(err)
	}
	accID := accounts[0].ID

	mc := &legacyReplaceGuardCloud{}
	srv := New(st, t.TempDir(), "", "tok", mc)
	h := srv.Handler()

	callReplace := func() *httptest.ResponseRecorder {
		raw, _ := json.Marshal(map[string]any{"accountId": accID})
		req := httptest.NewRequest(http.MethodPost, "/index.php?action=replace_instance_ip", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-CSRF-Token", "csrf-eip")
		req.AddCookie(&http.Cookie{Name: "ecs_session", Value: "sess-eip"})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	blockedCases := []struct {
		name    string
		profile *app.EIPProfile
		wantSub string
	}{
		{
			name: "cbwp",
			profile: &app.EIPProfile{
				AllocationID:       "eip-old-1",
				ChargeType:         "PostPaid",
				BandwidthPackageID: "cbwp-abc123",
				InstanceID:         "i-eip-1",
			},
			wantSub: "共享带宽包",
		},
		{
			name: "prepaid",
			profile: &app.EIPProfile{
				AllocationID: "eip-old-1",
				ChargeType:   "PrePaid",
				InstanceID:   "i-eip-1",
			},
			wantSub: "PrePaid",
		},
		{
			name: "deletion_protection",
			profile: &app.EIPProfile{
				AllocationID:       "eip-old-1",
				ChargeType:         "PostPaid",
				DeletionProtection: true,
				InstanceID:         "i-eip-1",
			},
			wantSub: "删除保护",
		},
	}

	for _, tc := range blockedCases {
		t.Run(tc.name, func(t *testing.T) {
			mc.allocateCalls = 0
			mc.profile = tc.profile
			rec := callReplace()
			if rec.Code != http.StatusConflict {
				t.Fatalf("%s: expected 409, got %d: %s", tc.name, rec.Code, rec.Body.String())
			}
			body := rec.Body.String()
			if !strings.Contains(body, tc.wantSub) || !strings.Contains(body, "start_eip_replace") {
				t.Fatalf("%s: expected actionable error mentioning %q and start_eip_replace, got %q", tc.name, tc.wantSub, body)
			}
			if mc.allocateCalls != 0 {
				t.Fatalf("%s: AllocateEIP must not be called on rejected EIP, called %d times", tc.name, mc.allocateCalls)
			}
		})
	}

	// Standalone PostPaid EIP without CBWP or DeletionProtection succeeds cleanly.
	mc.allocateCalls = 0
	mc.profile = &app.EIPProfile{
		AllocationID: "eip-old-1",
		ChargeType:   "PostPaid",
		InstanceID:   "i-eip-1",
	}
	rec := callReplace()
	if rec.Code != http.StatusOK || mc.allocateCalls != 1 {
		t.Fatalf("expected standalone EIP replace to succeed (200, 1 allocate), got code=%d calls=%d body=%s", rec.Code, mc.allocateCalls, rec.Body.String())
	}
}

func TestEmptyBodyChunkedOrHTTP2PostSucceeds(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SetAdminPassword("admin-pass-123"); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateSession("sess-h2-cur", "csrf-h2", time.Hour); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateSession("sess-h2-other", "csrf-h2-other", time.Hour); err != nil {
		t.Fatal(err)
	}

	srv := New(st, t.TempDir(), "", "tok", nil)
	h := srv.Handler()

	// Empty body with ContentLength = -1 (HTTP/2 or Transfer-Encoding: chunked) on bodyless mutating action.
	req := httptest.NewRequest(http.MethodPost, "/index.php?action=revoke_other_sessions", io.NopCloser(bytes.NewReader(nil)))
	req.ContentLength = -1
	req.Header.Set("X-CSRF-Token", "csrf-h2")
	req.AddCookie(&http.Cookie{Name: "ecs_session", Value: "sess-h2-cur"})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("empty chunked/HTTP2 POST failed: code=%d body=%s", rec.Code, rec.Body.String())
	}
	if _, ok := st.Session("sess-h2-other"); ok {
		t.Fatal("revoke_other_sessions did not execute on empty ContentLength=-1 POST")
	}

	// Non-empty malformed JSON with ContentLength = -1 MUST still return 400!
	badReq := httptest.NewRequest(http.MethodPost, "/index.php?action=revoke_other_sessions", io.NopCloser(strings.NewReader("{bad-json")))
	badReq.ContentLength = -1
	badReq.Header.Set("X-CSRF-Token", "csrf-h2")
	badReq.AddCookie(&http.Cookie{Name: "ecs_session", Value: "sess-h2-cur"})
	badRec := httptest.NewRecorder()
	h.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("malformed JSON with ContentLength=-1 should return 400, got %d: %s", badRec.Code, badRec.Body.String())
	}
}
