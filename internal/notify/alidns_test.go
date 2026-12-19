package notify

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/libdns/libdns"
)

func verifyAliDNSSignature(t *testing.T, r *http.Request, secret string) {
	t.Helper()
	q := r.URL.Query()
	if q.Get("Version") != "2015-01-09" || q.Get("Format") != "JSON" || q.Get("SignatureMethod") != "HMAC-SHA1" || q.Get("SignatureVersion") != "1.0" {
		t.Errorf("missing or invalid AliDNS RPC common params: %v", q)
	}
	gotSig := q.Get("Signature")
	if gotSig == "" {
		t.Errorf("missing Signature param")
		return
	}
	canonical := alidnsCanonicalQuery(q)
	stringToSign := r.Method + "&" + alidnsPercentEncode(r.URL.Path) + "&" + alidnsPercentEncode(canonical)
	mac := hmac.New(sha1.New, []byte(secret+"&"))
	_, _ = mac.Write([]byte(stringToSign))
	wantSig := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	if gotSig != wantSig {
		t.Errorf("AliDNS signature mismatch: got %q, want %q (stringToSign=%q)", gotSig, wantSig, stringToSign)
	}
}

func TestAliDNSDescribePaginationBeyond20AndExactRRFiltering(t *testing.T) {
	const secret = "ali-test-secret-01"

	// Build 515 records where 510 are sibling subdomains ("app", "api", "a-node")
	// or non-A records ("AAAA", "TXT") and 5 are exact "a" A records spread across
	// page 1 (after index 20) and page 2 (past record 500).
	all := make([]alidnsRecord, 0, 515)
	for i := 1; i <= 505; i++ {
		rr := "app"
		if i%3 == 0 {
			rr = "api"
		} else if i%5 == 0 {
			rr = "a-node"
		}
		all = append(all, alidnsRecord{
			RecordId: fmt.Sprintf("sib-%d", i),
			RR:       rr,
			Type:     "A",
			Value:    fmt.Sprintf("198.51.100.%d", (i%200)+1),
			TTL:      600,
			Line:     "default",
			Status:   "ENABLE",
		})
	}
	// Insert exact "a" non-A records that must never be touched.
	all = append(all,
		alidnsRecord{RecordId: "aaaa-1", RR: "a", Type: "AAAA", Value: "2001:db8::1", TTL: 600, Line: "default", Status: "ENABLE"},
		alidnsRecord{RecordId: "txt-1", RR: "a", Type: "TXT", Value: "v=spf1 ~all", TTL: 600, Line: "default", Status: "ENABLE"},
	)
	// Exact "a" A records sitting on page 2 (indexes > 500, far past legacy 20-record cap).
	all = append(all,
		alidnsRecord{RecordId: "rec-keep", RR: "a", Type: "A", Value: "203.0.113.10", TTL: 600, Line: "default", Status: "ENABLE"},
		alidnsRecord{RecordId: "rec-stale-1", RR: "a", Type: "A", Value: "203.0.113.11", TTL: 600, Line: "default", Status: "ENABLE"},
		alidnsRecord{RecordId: "rec-stale-upper", RR: "A", Type: "A", Value: "203.0.113.12", TTL: 600, Line: "default", Status: "ENABLE"},
	)

	var pagesSeen []int
	var deletedIDs []string
	var addedIPs []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		verifyAliDNSSignature(t, r, secret)
		q := r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		switch q.Get("Action") {
		case "DescribeDomainRecords":
			if q.Get("DomainName") != "example.com" || q.Get("RRKeyWord") != "a" || q.Get("TypeKeyWord") != "A" {
				t.Errorf("unexpected DescribeDomainRecords query: %v", q)
			}
			ps, _ := strconv.Atoi(q.Get("PageSize"))
			pn, _ := strconv.Atoi(q.Get("PageNumber"))
			if ps != 500 {
				t.Errorf("expected PageSize=500, got %d", ps)
			}
			pagesSeen = append(pagesSeen, pn)
			start := (pn - 1) * ps
			if start > len(all) {
				start = len(all)
			}
			end := start + ps
			if end > len(all) {
				end = len(all)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"RequestId":  "req-list",
				"TotalCount": len(all),
				"PageNumber": pn,
				"PageSize":   ps,
				"DomainRecords": map[string]any{
					"Record": all[start:end],
				},
			})
		case "AddDomainRecord":
			if q.Get("DomainName") != "example.com" || q.Get("RR") != "a" || q.Get("Type") != "A" {
				t.Errorf("unexpected AddDomainRecord params: %v", q)
			}
			addedIPs = append(addedIPs, q.Get("Value"))
			_ = json.NewEncoder(w).Encode(map[string]any{"RequestId": "req-add", "RecordId": "rec-new"})
		case "DeleteDomainRecord":
			deletedIDs = append(deletedIDs, q.Get("RecordId"))
			_ = json.NewEncoder(w).Encode(map[string]any{"RequestId": "req-del", "RecordId": q.Get("RecordId")})
		default:
			t.Errorf("unexpected AliDNS action: %s", q.Get("Action"))
			w.WriteHeader(400)
		}
	}))
	defer srv.Close()

	cli := &alidnsClient{accessKeyID: "LTAI-test", accessKeySecret: secret, endpoint: srv.URL, httpCli: srv.Client()}
	if err := syncAliDNS(context.Background(), cli, "example.com", "a", []string{"203.0.113.10", "203.0.113.20"}, 600); err != nil {
		t.Fatalf("syncAliDNS failed: %v", err)
	}
	if !slices.Equal(pagesSeen, []int{1, 2}) {
		t.Fatalf("expected pagination across pages [1 2], got %v", pagesSeen)
	}
	if !slices.Equal(addedIPs, []string{"203.0.113.20"}) {
		t.Fatalf("expected only missing IP 203.0.113.20 added, got %v", addedIPs)
	}
	// Only the two stale "a"/"A" A records must be deleted; sibling "app"/"api"/"a-node", AAAA, TXT, and kept IP untouched.
	if !slices.Equal(deletedIDs, []string{"rec-stale-1", "rec-stale-upper"}) {
		t.Fatalf("expected exact stale IDs deleted, got %v", deletedIDs)
	}
}

func TestAliDNSZeroDowntimeOrderingTTLUpdateEnableAndDelete(t *testing.T) {
	const secret = "ali-test-secret-02"
	var ops []string
	var updatedRecordID, updatedTTL string
	var enabledRecordID, enabledStatus string
	var deletedIDs []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		verifyAliDNSSignature(t, r, secret)
		q := r.URL.Query()
		action := q.Get("Action")
		ops = append(ops, action)
		w.Header().Set("Content-Type", "application/json")
		switch action {
		case "DescribeDomainRecords":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"RequestId":  "r1",
				"TotalCount": 3,
				"PageNumber": 1,
				"PageSize":   500,
				"DomainRecords": map[string]any{
					"Record": []alidnsRecord{
						// Existing kept IP, disabled and old TTL=600 -> must be updated to 1200 AND re-enabled.
						{RecordId: "rec-keep-disabled", RR: "node", Type: "A", Value: "198.51.100.1", TTL: 600, Line: "default", Status: "DISABLE"},
						// Duplicate of kept IP -> must be deleted.
						{RecordId: "rec-dup", RR: "node", Type: "A", Value: "198.51.100.1", TTL: 600, Line: "default", Status: "DISABLE"},
						// Obsolete IP -> MUST be deleted even though TTL also changed!
						{RecordId: "rec-old", RR: "node", Type: "A", Value: "198.51.100.99", TTL: 600, Line: "default", Status: "ENABLE"},
					},
				},
			})
		case "AddDomainRecord":
			if q.Get("Value") != "198.51.100.2" || q.Get("TTL") != "1200" {
				t.Errorf("unexpected AddDomainRecord params: %v", q)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"RequestId": "r2", "RecordId": "rec-new-2"})
		case "UpdateDomainRecord":
			updatedRecordID = q.Get("RecordId")
			updatedTTL = q.Get("TTL")
			_ = json.NewEncoder(w).Encode(map[string]any{"RequestId": "r3", "RecordId": updatedRecordID})
		case "SetDomainRecordStatus":
			enabledRecordID = q.Get("RecordId")
			enabledStatus = q.Get("Status")
			_ = json.NewEncoder(w).Encode(map[string]any{"RequestId": "r4", "RecordId": enabledRecordID, "Status": enabledStatus})
		case "DeleteDomainRecord":
			deletedIDs = append(deletedIDs, q.Get("RecordId"))
			_ = json.NewEncoder(w).Encode(map[string]any{"RequestId": "r5", "RecordId": q.Get("RecordId")})
		default:
			t.Errorf("unexpected action: %s", action)
			w.WriteHeader(400)
		}
	}))
	defer srv.Close()

	cli := &alidnsClient{accessKeyID: "LTAI-test", accessKeySecret: secret, endpoint: srv.URL, httpCli: srv.Client()}
	if err := syncAliDNS(context.Background(), cli, "example.com.", "node", []string{"198.51.100.1", "198.51.100.2"}, 1200); err != nil {
		t.Fatalf("syncAliDNS failed: %v", err)
	}

	wantOps := []string{
		"DescribeDomainRecords",
		"AddDomainRecord",
		"UpdateDomainRecord",
		"SetDomainRecordStatus",
		"DeleteDomainRecord",
		"DeleteDomainRecord",
	}
	if !slices.Equal(ops, wantOps) {
		t.Fatalf("expected create-before-update-before-delete order %v, got %v", wantOps, ops)
	}
	if updatedRecordID != "rec-keep-disabled" || updatedTTL != "1200" {
		t.Fatalf("unexpected UpdateDomainRecord: id=%q ttl=%q", updatedRecordID, updatedTTL)
	}
	if enabledRecordID != "rec-keep-disabled" || enabledStatus != "Enable" {
		t.Fatalf("unexpected SetDomainRecordStatus: id=%q status=%q", enabledRecordID, enabledStatus)
	}
	slices.Sort(deletedIDs)
	if !slices.Equal(deletedIDs, []string{"rec-dup", "rec-old"}) {
		t.Fatalf("expected duplicate and obsolete records deleted, got %v", deletedIDs)
	}
}

func TestAliDNSAddFailurePreservesOldRecordsAndFallsBackTo600sTTL(t *testing.T) {
	// 1. AddDomainRecord rejects TTL=120 with InvalidTTL -> must retry with 600 and then delete old record.
	var addTTLs []string
	var deleted []string
	srvFallback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		switch q.Get("Action") {
		case "DescribeDomainRecords":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"TotalCount": 1,
				"DomainRecords": map[string]any{
					"Record": []alidnsRecord{
						{RecordId: "old-apex", RR: "@", Type: "A", Value: "203.0.113.1", TTL: 600, Status: "ENABLE"},
					},
				},
			})
		case "AddDomainRecord":
			ttl := q.Get("TTL")
			addTTLs = append(addTTLs, ttl)
			if ttl == "120" {
				w.WriteHeader(400)
				_ = json.NewEncoder(w).Encode(map[string]any{"Code": "InvalidTTL", "Message": "TTL value is less than minimum 600"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"RecordId": "new-apex"})
		case "DeleteDomainRecord":
			deleted = append(deleted, q.Get("RecordId"))
			_ = json.NewEncoder(w).Encode(map[string]any{"RecordId": q.Get("RecordId")})
		}
	}))
	defer srvFallback.Close()

	cli := &alidnsClient{accessKeyID: "LTAI-test", accessKeySecret: "sec", endpoint: srvFallback.URL, httpCli: srvFallback.Client()}
	if err := syncAliDNS(context.Background(), cli, "example.com", "@", []string{"203.0.113.2"}, 120); err != nil {
		t.Fatalf("expected 600s TTL fallback to succeed, got: %v", err)
	}
	if !slices.Equal(addTTLs, []string{"120", "600"}) || !slices.Equal(deleted, []string{"old-apex"}) {
		t.Fatalf("unexpected TTL fallback behavior: addTTLs=%v deleted=%v", addTTLs, deleted)
	}

	// 2. Hard failure on AddDomainRecord must NEVER delete existing live record.
	deletedOnErr := 0
	srvFail := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		switch q.Get("Action") {
		case "DescribeDomainRecords":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"TotalCount": 1,
				"DomainRecords": map[string]any{
					"Record": []alidnsRecord{
						{RecordId: "live-1", RR: "@", Type: "A", Value: "203.0.113.1", TTL: 600, Status: "ENABLE"},
					},
				},
			})
		case "AddDomainRecord":
			w.WriteHeader(403)
			_ = json.NewEncoder(w).Encode(map[string]any{"Code": "Forbidden.RAM", "Message": "denied"})
		case "DeleteDomainRecord":
			deletedOnErr++
		}
	}))
	defer srvFail.Close()

	cliFail := &alidnsClient{accessKeyID: "LTAI-test", accessKeySecret: "sec", endpoint: srvFail.URL, httpCli: srvFail.Client()}
	if err := syncAliDNS(context.Background(), cliFail, "example.com", "@", []string{"203.0.113.9"}, 600); err == nil {
		t.Fatal("expected error when AddDomainRecord is denied")
	}
	if deletedOnErr != 0 {
		t.Fatalf("old record was deleted despite AddDomainRecord failure (deleted=%d)", deletedOnErr)
	}
}

func TestAliDNSTestConnectionWithoutDescribeDomains(t *testing.T) {
	const secret = "ali-test-conn-secret"
	actions := []string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		verifyAliDNSSignature(t, r, secret)
		q := r.URL.Query()
		action := q.Get("Action")
		actions = append(actions, action)
		w.Header().Set("Content-Type", "application/json")
		if action == "DescribeDomains" {
			w.WriteHeader(403)
			_ = json.NewEncoder(w).Encode(map[string]any{"Code": "Forbidden.RAM", "Message": "no DescribeDomains permission"})
			return
		}
		if action != "DescribeDomainRecords" {
			t.Errorf("unexpected action during TestDNS: %s", action)
			w.WriteHeader(400)
			return
		}
		if q.Get("DomainName") != "example.com" || q.Get("PageSize") != "1" || q.Get("PageNumber") != "1" {
			t.Errorf("unexpected TestDNS params: %v", q)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"RequestId":  "req-test",
			"TotalCount": 42,
			"PageNumber": 1,
			"PageSize":   1,
			"DomainRecords": map[string]any{
				"Record": []alidnsRecord{{RecordId: "r-1", RR: "@", Type: "A", Value: "203.0.113.1", TTL: 600}},
			},
		})
	}))
	defer srv.Close()

	cli := &alidnsClient{accessKeyID: "LTAI-limited", accessKeySecret: secret, endpoint: srv.URL, httpCli: srv.Client()}
	msg, err := testAliDNSConnection(context.Background(), cli, "example.com.")
	if err != nil {
		t.Fatalf("testAliDNSConnection failed without DescribeDomains: %v", err)
	}
	if !slices.Equal(actions, []string{"DescribeDomainRecords"}) {
		t.Fatalf("expected only DescribeDomainRecords, got %v", actions)
	}
	if !strings.Contains(msg, "example.com") || !strings.Contains(msg, "42") {
		t.Fatalf("unexpected success message: %q", msg)
	}
}

func TestAliDNSTransportErrorDoesNotLeakSignedURL(t *testing.T) {
	cli := &alidnsClient{
		accessKeyID:     "LTAI5tSecretKeyID",
		accessKeySecret: "TopSecretAliDNSSecret",
		endpoint:        "https://alidns.aliyuncs.com/",
		httpCli: &http.Client{
			Transport: roundTripFuncTest(func(r *http.Request) (*http.Response, error) {
				return nil, &url.Error{Op: "Get", URL: r.URL.String(), Err: errors.New("dial timeout")}
			}),
		},
	}
	_, err := cli.do(context.Background(), "DescribeDomainRecords", map[string]string{"DomainName": "example.com"})
	if err == nil {
		t.Fatal("expected transport error")
	}
	if strings.Contains(err.Error(), "LTAI5tSecretKeyID") || strings.Contains(err.Error(), "Signature=") {
		t.Fatalf("signed URL leaked into error: %v", err)
	}
}

type roundTripFuncTest func(*http.Request) (*http.Response, error)

func (f roundTripFuncTest) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// fakeSetterDNS simulates both legacy RecordSetter (mutates only passed records,
// leaving removed IPs behind) and RFC 9499 compliant RecordSetter (replaces RRset).
type fakeSetterDNS struct {
	mu                sync.Mutex
	records           []libdns.Record
	setDeletesRemoved bool
	deleteCalls       int
	deletedData       []string
}

func (f *fakeSetterDNS) GetRecords(_ context.Context, _ string) ([]libdns.Record, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.records), nil
}

func (f *fakeSetterDNS) AppendRecords(_ context.Context, _ string, recs []libdns.Record) ([]libdns.Record, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.records = append(f.records, recs...)
	return recs, nil
}

func (f *fakeSetterDNS) SetRecords(_ context.Context, _ string, recs []libdns.Record) ([]libdns.Record, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.setDeletesRemoved {
		var kept []libdns.Record
		for _, cur := range f.records {
			rr := cur.RR()
			replaced := false
			for _, in := range recs {
				if strings.EqualFold(rr.Name, in.RR().Name) && rr.Type == in.RR().Type {
					replaced = true
					break
				}
			}
			if !replaced {
				kept = append(kept, cur)
			}
		}
		f.records = append(kept, recs...)
		return recs, nil
	}
	// Legacy non-deleting SetRecords: updates matching data or appends new data, leaves removed IPs behind.
	for _, in := range recs {
		inRR := in.RR()
		found := false
		for i, cur := range f.records {
			curRR := cur.RR()
			if strings.EqualFold(curRR.Name, inRR.Name) && curRR.Type == inRR.Type && curRR.Data == inRR.Data {
				f.records[i] = in
				found = true
				break
			}
		}
		if !found {
			f.records = append(f.records, in)
		}
	}
	return recs, nil
}

func (f *fakeSetterDNS) DeleteRecords(_ context.Context, _ string, recs []libdns.Record) ([]libdns.Record, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleteCalls++
	var deleted []libdns.Record
	for _, del := range recs {
		delRR := del.RR()
		for i := 0; i < len(f.records); i++ {
			curRR := f.records[i].RR()
			if strings.EqualFold(curRR.Name, delRR.Name) && curRR.Type == delRR.Type && curRR.Data == delRR.Data {
				f.deletedData = append(f.deletedData, delRR.Data)
				deleted = append(deleted, del)
				f.records = append(f.records[:i], f.records[i+1:]...)
				break
			}
		}
	}
	return deleted, nil
}

func TestSyncRecordsWithTTLDeletesRemovedIPsEvenWhenSetRecordsRuns(t *testing.T) {
	// Case 1: SetRecords only mutates passed records -> removed IP MUST still be deleted via DeleteRecords.
	legacy := &fakeSetterDNS{
		setDeletesRemoved: false,
		records: []libdns.Record{
			libdns.RR{Name: "node", Type: "A", Data: "203.0.113.1", TTL: 600 * time.Second},
			libdns.RR{Name: "node", Type: "A", Data: "203.0.113.2", TTL: 600 * time.Second},
			libdns.RR{Name: "node", Type: "TXT", Data: "keep-me", TTL: 600 * time.Second},
		},
	}
	if err := syncRecordsWithTTL(context.Background(), legacy, "example.com.", "node", []string{"203.0.113.1", "203.0.113.3"}, 1200); err != nil {
		t.Fatalf("legacy RecordSetter sync failed: %v", err)
	}
	if legacy.deleteCalls != 1 || !slices.Equal(legacy.deletedData, []string{"203.0.113.2"}) {
		t.Fatalf("expected stale IP 203.0.113.2 deleted after non-deleting SetRecords: calls=%d deleted=%v", legacy.deleteCalls, legacy.deletedData)
	}
	var finalA []string
	for _, rec := range legacy.records {
		if rec.RR().Type == "A" {
			finalA = append(finalA, rec.RR().Data)
		}
	}
	slices.Sort(finalA)
	if !slices.Equal(finalA, []string{"203.0.113.1", "203.0.113.3"}) {
		t.Fatalf("unexpected final A records: %v", finalA)
	}

	// Case 2: RFC 9499 compliant SetRecords already deleted removed IP -> DeleteRecords must NOT be called redundantly.
	compliant := &fakeSetterDNS{
		setDeletesRemoved: true,
		records: []libdns.Record{
			libdns.RR{Name: "node", Type: "A", Data: "203.0.113.1", TTL: 600 * time.Second},
			libdns.RR{Name: "node", Type: "A", Data: "203.0.113.2", TTL: 600 * time.Second},
		},
	}
	if err := syncRecordsWithTTL(context.Background(), compliant, "example.com.", "node", []string{"203.0.113.1", "203.0.113.3"}, 1200); err != nil {
		t.Fatalf("compliant RecordSetter sync failed: %v", err)
	}
	if compliant.deleteCalls != 0 {
		t.Fatalf("expected no redundant DeleteRecords call when SetRecords already removed stale IP, got %d", compliant.deleteCalls)
	}
}
