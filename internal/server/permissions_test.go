package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
)

func TestPolicyEndpointRejectsInvalidRestrictions(t *testing.T) {
	s, cookie, done := newV4TestServer(t, nil)
	defer done()
	for _, payload := range []map[string]any{
		{"regions": "cn-hongkong,foo.bar"}, {"regions": []any{nil}}, {"regions": 42}, {"regions": ","}, {"regions": nil},
		{"modules": []any{}}, {"modules": "readonly,invalid"}, {"modules": " "}, {"modules": false}, {"accountUid": 1234567890123456},
		{"accountUid": "*"}, {"accountUID": "1234567890123456"}, {"region": "cn-hongkong"},
	} {
		code, out, _ := doV4POST(t, s, cookie, "generate_ram_policy", payload)
		if code != 400 || out["policyJson"] != nil {
			t.Fatalf("unsafe response for %v: %d %v", payload, code, out)
		}
	}
	for _, suffix := range []string{"&regions=cn-hongkong&regions=cn-hangzhou", "&accountUid=abc", "&modules=unknown", "&regions=cn-hangzhou,%2A", "&regions=%zz"} {
		code, out, _ := doV4GET(t, s, cookie, "/index.php?action=generate_ram_policy"+suffix)
		if code != 400 || out["policyJson"] != nil {
			t.Fatalf("unsafe response for %s: %d", suffix, code)
		}
	}
	code, post, _ := doV4POST(t, s, cookie, "generate_ram_policy", map[string]any{"modules": []string{"readonly", "swas"}, "regions": []string{"cn-hangzhou", "cn-hangzhou"}, "accountUid": "1234567890123456"})
	other, get, _ := doV4GET(t, s, cookie, "/index.php?action=generate_ram_policy&modules=readonly,swas&regions=cn-hangzhou&accountUid=1234567890123456")
	if code != 200 || other != 200 || get["policyJson"] != post["policyJson"] || post["unscopedActions"] == nil {
		t.Fatalf("GET/POST policy mismatch, codes %d %d", code, other)
	}
	for name, raw := range post["presets"].(map[string]any) {
		ids := parseStringSlice(raw)
		want, err := cloud.BuildRAMPolicyDocument(ids, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		code, out, _ := doV4POST(t, s, cookie, "generate_ram_policy", map[string]any{"modules": ids})
		if code != 200 || out["policyJson"] != want.PolicyJSON {
			t.Errorf("preset %s changed", name)
		}
	}
}

func TestPanelKeyPermissionMatrix(t *testing.T) {
	s, _, done := newV4TestServer(t, nil)
	defer done()
	const ak = "LTAIexampleLegacyID"
	g := app.AccountGroup{AccessKeyID: ak, AccessKeySecret: "synthetic", RegionID: "cn-hongkong", GroupKey: ak + "|cn-hongkong", MaxTraffic: 200}
	if err := s.Store.SaveGroups([]app.AccountGroup{g}); err != nil {
		t.Fatal(err)
	}
	if err := s.Store.UpsertAccount(app.Account{AccessKeyID: ak, AccessKeySecret: g.AccessKeySecret, GroupKey: g.GroupKey, RegionID: g.RegionID, InstanceID: "i-matrix", PublicIP: "192.0.2.4"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Store.SetSetting("dry_run", "1"); err != nil {
		t.Fatal(err)
	}
	// The 409 dry-run guard is reached only after a valid control grant.
	paths := []string{"/api/v1/widget/summary", "/api/v1/summary", "/api/v1/instances", "/metrics", "/api/v1/instances/1/action", "/index.php?action=generate_ram_policy"}
	for _, tc := range []struct {
		scope string
		codes []int
	}{
		{"widget", []int{200, 401, 401, 200, 403, 403}},
		{"read", []int{401, 200, 200, 200, 403, 403}},
		{"control", []int{401, 200, 200, 200, 409, 403}},
		{"read,control", []int{401, 200, 200, 200, 409, 403}},
	} {
		key, rec, err := s.Store.CreateAPIKey("matrix", tc.scope)
		if err != nil {
			t.Fatal(err)
		}
		for i, path := range paths {
			method := "GET"
			if i == 4 {
				method = "POST"
			}
			req := httptest.NewRequest(method, path, strings.NewReader(`{"action":"stop"}`))
			if i%2 == 0 {
				req.Header.Set("X-API-Key", key)
			} else {
				req.Header.Set("Authorization", "Bearer "+key)
			}
			w := httptest.NewRecorder()
			s.Handler().ServeHTTP(w, req)
			if w.Code != tc.codes[i] {
				t.Errorf("scope %s %s: got %d, want %d", tc.scope, path, w.Code, tc.codes[i])
			}
			body := w.Body.String()
			if strings.Contains(body, ak) || strings.Contains(body, g.AccessKeySecret) || strings.Contains(body, key) {
				t.Errorf("credential identifier in %s", path)
			}
			if i == 0 || i == 3 {
				if strings.Contains(body, "192.0.2.4") || strings.Contains(body, "i-matrix") {
					t.Errorf("nonanonymous %s", path)
				}
			} else if (i == 1 || i == 2) && w.Code == 200 {
				if !json.Valid(w.Body.Bytes()) || !strings.Contains(body, externalGroupKey(g.GroupKey)) {
					t.Errorf("v1 group join key missing %s", path)
				}
			}
		}
		if err := s.Store.RevokeAPIKey(rec.ID); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
		req.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		if w.Code != 401 {
			t.Errorf("revoked key got %d", w.Code)
		}
	}
}
