package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/libdns/huaweicloud"
)

func TestCloudflareSyncAAAACreateUpdateDeleteIsolationAndCanonicalization(t *testing.T) {
	type cfRec struct {
		ID      string `json:"id"`
		Type    string `json:"type"`
		Name    string `json:"name"`
		Content string `json:"content"`
		Proxied bool   `json:"proxied"`
		TTL     int    `json:"ttl"`
	}

	var mu sync.Mutex
	store := []cfRec{
		// Non-AAAA & sibling records that MUST NEVER be touched even if returned by API.
		{ID: "a-1", Type: "A", Name: "node.example.com", Content: "203.0.113.10", Proxied: false, TTL: 300},
		{ID: "txt-1", Type: "TXT", Name: "node.example.com", Content: "v=spf1 ~all", Proxied: false, TTL: 300},
		{ID: "cname-1", Type: "CNAME", Name: "alias.example.com", Content: "node.example.com", Proxied: false, TTL: 300},
		{ID: "sib-aaaa", Type: "AAAA", Name: "other.example.com", Content: "2408:4000::99", Proxied: false, TTL: 300},
		// Target host AAAA records: expanded kept record (with wrong TTL), duplicate, and stale.
		{ID: "aaaa-keep", Type: "AAAA", Name: "node.example.com", Content: "2001:0DB8:0000:0000:0000:0000:0000:0001", Proxied: false, TTL: 600},
		{ID: "aaaa-dup", Type: "AAAA", Name: "node.example.com", Content: "2001:db8::1", Proxied: false, TTL: 300},
		{ID: "aaaa-stale", Type: "AAAA", Name: "node.example.com", Content: "2408:4000::bad", Proxied: false, TTL: 300},
	}

	var ops []string
	var createdPayloads []map[string]any
	var updatedIDs []string
	var deletedIDs []string
	var pagesQueried []string
	nextID := 1

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/zones/zone-1/dns_records":
			if gotType := r.URL.Query().Get("type"); gotType != "AAAA" {
				t.Errorf("expected Cloudflare GET type=AAAA, got %q", gotType)
			}
			if gotName := r.URL.Query().Get("name"); gotName != "node.example.com" {
				t.Errorf("expected Cloudflare GET name=node.example.com, got %q", gotName)
			}
			page := r.URL.Query().Get("page")
			if page == "" {
				page = "1"
			}
			pageNum, _ := strconv.Atoi(page)
			pagesQueried = append(pagesQueried, page)
			// Split across 2 pages intentionally and include non-AAAA/sibling records to verify client-side isolation.
			mid := len(store) / 2
			var chunk []cfRec
			if pageNum <= 1 {
				chunk = store[:mid]
			} else {
				chunk = store[mid:]
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"result":  chunk,
				"result_info": map[string]any{
					"page":        pageNum,
					"per_page":    100,
					"total_pages": 2,
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/zones/zone-1/dns_records":
			ops = append(ops, "POST")
			var payload map[string]any
			_ = json.NewDecoder(r.Body).Decode(&payload)
			createdPayloads = append(createdPayloads, payload)
			id := fmt.Sprintf("aaaa-new-%d", nextID)
			nextID++
			store = append(store, cfRec{
				ID:      id,
				Type:    fmt.Sprint(payload["type"]),
				Name:    fmt.Sprint(payload["name"]),
				Content: fmt.Sprint(payload["content"]),
				Proxied: payload["proxied"] == true,
				TTL:     int(payload["ttl"].(float64)),
			})
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": map[string]any{"id": id}})
		case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/zones/zone-1/dns_records/"):
			ops = append(ops, "PUT")
			id := strings.TrimPrefix(r.URL.Path, "/zones/zone-1/dns_records/")
			updatedIDs = append(updatedIDs, id)
			var payload map[string]any
			_ = json.NewDecoder(r.Body).Decode(&payload)
			for i := range store {
				if store[i].ID == id {
					store[i].Content = fmt.Sprint(payload["content"])
					store[i].TTL = int(payload["ttl"].(float64))
					store[i].Proxied = payload["proxied"] == true
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": map[string]any{"id": id}})
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/zones/zone-1/dns_records/"):
			ops = append(ops, "DELETE")
			id := strings.TrimPrefix(r.URL.Path, "/zones/zone-1/dns_records/")
			deletedIDs = append(deletedIDs, id)
			for i := range store {
				if store[i].ID == id {
					store = append(store[:i], store[i+1:]...)
					break
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": map[string]any{"id": id}})
		default:
			t.Errorf("unexpected Cloudflare request: %s %s", r.Method, r.URL.String())
			w.WriteHeader(400)
		}
	}))
	defer srv.Close()

	cf := NewCloudflareClient("cf-token", "zone-1", "example.com")
	cf.BaseURL = srv.URL
	cf.HTTPClient = srv.Client()
	cf.TTL = 300

	// 1. Sync with expanded + duplicate IPv6 inputs: creates missing canonical record BEFORE deleting stale/duplicate.
	err := cf.SyncAAAA(context.Background(), "NODE.EXAMPLE.COM.", []string{
		"2001:0db8:0000:0000:0000:0000:0000:0001",
		"2606:4700:4700:0000:0000:0000:0000:1111",
		"2606:4700:4700::1111",
	})
	if err != nil {
		t.Fatalf("Cloudflare SyncAAAA failed: %v", err)
	}

	if !slices.Equal(pagesQueried, []string{"1", "2"}) {
		t.Fatalf("expected pagination across pages [1 2], got %v", pagesQueried)
	}
	wantOps := []string{"POST", "PUT", "DELETE", "DELETE"}
	if !slices.Equal(ops, wantOps) {
		t.Fatalf("expected create-before-update-before-delete order %v, got %v", wantOps, ops)
	}
	if len(createdPayloads) != 1 || createdPayloads[0]["type"] != "AAAA" || createdPayloads[0]["content"] != "2606:4700:4700::1111" {
		t.Fatalf("unexpected created payload: %#v", createdPayloads)
	}
	if !slices.Equal(updatedIDs, []string{"aaaa-keep"}) {
		t.Fatalf("expected only aaaa-keep updated for TTL, got %v", updatedIDs)
	}
	slices.Sort(deletedIDs)
	if !slices.Equal(deletedIDs, []string{"aaaa-dup", "aaaa-stale"}) {
		t.Fatalf("expected only duplicate and stale AAAA deleted, got %v", deletedIDs)
	}

	// 2. Empty ipv6s removes all target AAAA records while preserving A, TXT, CNAME, and sibling AAAA.
	deletedIDs = nil
	if err := cf.SyncAAAA(context.Background(), "node.example.com", nil); err != nil {
		t.Fatalf("Cloudflare SyncAAAA empty failed: %v", err)
	}
	slices.Sort(deletedIDs)
	if !slices.Equal(deletedIDs, []string{"aaaa-keep", "aaaa-new-1"}) {
		t.Fatalf("expected both target AAAA records deleted on empty sync, got %v", deletedIDs)
	}
	var remainingIDs []string
	for _, rec := range store {
		remainingIDs = append(remainingIDs, rec.ID)
	}
	slices.Sort(remainingIDs)
	if !slices.Equal(remainingIDs, []string{"a-1", "cname-1", "sib-aaaa", "txt-1"}) {
		t.Fatalf("non-AAAA or sibling records were unexpectedly modified: remaining=%v", remainingIDs)
	}

	// 3. Create failure must NEVER delete existing AAAA records (zero-downtime).
	var deletedOnFail int
	failSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"result":  []cfRec{{ID: "live-aaaa", Type: "AAAA", Name: "node.example.com", Content: "2408:4000::1", TTL: 300}},
			})
		case http.MethodPost:
			w.WriteHeader(500)
			_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "errors": []map[string]any{{"message": "boom"}}})
		case http.MethodDelete:
			deletedOnFail++
		}
	}))
	defer failSrv.Close()

	cfFail := NewCloudflareClient("cf-token", "zone-1", "example.com")
	cfFail.BaseURL = failSrv.URL
	cfFail.HTTPClient = failSrv.Client()
	if err := cfFail.SyncAAAA(context.Background(), "node.example.com", []string{"2408:4000::2"}); err == nil {
		t.Fatal("expected error when Cloudflare POST fails")
	}
	if deletedOnFail != 0 {
		t.Fatalf("existing AAAA was deleted despite POST failure (deleted=%d)", deletedOnFail)
	}
}

func TestAliDNSSyncAAAAPaginationExactRRIsolationAndCanonicalization(t *testing.T) {
	const secret = "ali-ipv6-secret-01"

	var mu sync.Mutex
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
			Type:     "AAAA",
			Value:    fmt.Sprintf("2408:4000::%x", i),
			TTL:      600,
			Line:     "default",
			Status:   "ENABLE",
		})
	}
	// Non-AAAA & non-default-line records on exact RR "a" that MUST NEVER be touched.
	all = append(all,
		alidnsRecord{RecordId: "a-ipv4", RR: "a", Type: "A", Value: "203.0.113.10", TTL: 600, Line: "default", Status: "ENABLE"},
		alidnsRecord{RecordId: "txt-1", RR: "a", Type: "TXT", Value: "v=spf1 ~all", TTL: 600, Line: "default", Status: "ENABLE"},
		alidnsRecord{RecordId: "isp-aaaa", RR: "a", Type: "AAAA", Value: "2408:4000::88", TTL: 600, Line: "telecom", Status: "ENABLE"},
	)
	// Exact "a" AAAA records on page 2 (>500): expanded disabled kept record, duplicate, and stale records.
	all = append(all,
		alidnsRecord{RecordId: "aaaa-keep", RR: "a", Type: "AAAA", Value: "2408:4000:0000:0000:0000:0000:0000:0001", TTL: 600, Line: "default", Status: "DISABLE"},
		alidnsRecord{RecordId: "aaaa-dup", RR: "a", Type: "AAAA", Value: "2408:4000::1", TTL: 600, Line: "default", Status: "DISABLE"},
		alidnsRecord{RecordId: "aaaa-stale", RR: "A", Type: "AAAA", Value: "2408:4000::dead", TTL: 600, Line: "default", Status: "ENABLE"},
	)

	var ops []string
	var pagesSeen []int
	var addedVals, deletedIDs []string
	var updatedID, updatedType, updatedVal, updatedTTL string
	var enabledID string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		verifyAliDNSSignature(t, r, secret)
		mu.Lock()
		defer mu.Unlock()
		q := r.URL.Query()
		action := q.Get("Action")
		ops = append(ops, action)
		w.Header().Set("Content-Type", "application/json")
		switch action {
		case "DescribeDomainRecords":
			if q.Get("DomainName") != "example.com" || q.Get("TypeKeyWord") != "AAAA" {
				t.Errorf("unexpected AliDNS DescribeDomainRecords query: %v", q)
			}
			ps, _ := strconv.Atoi(q.Get("PageSize"))
			pn, _ := strconv.Atoi(q.Get("PageNumber"))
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
			if q.Get("Type") != "AAAA" || q.Get("Line") != "default" {
				t.Errorf("unexpected AliDNS AddDomainRecord params: %v", q)
			}
			addedVals = append(addedVals, q.Get("RR")+":"+q.Get("Value"))
			all = append(all, alidnsRecord{
				RecordId: "aaaa-new",
				RR:       q.Get("RR"),
				Type:     q.Get("Type"),
				Value:    q.Get("Value"),
				TTL:      1200,
				Line:     "default",
				Status:   "ENABLE",
			})
			_ = json.NewEncoder(w).Encode(map[string]any{"RequestId": "req-add", "RecordId": "aaaa-new"})
		case "UpdateDomainRecord":
			updatedID = q.Get("RecordId")
			updatedType = q.Get("Type")
			updatedVal = q.Get("Value")
			updatedTTL = q.Get("TTL")
			for i := range all {
				if all[i].RecordId == updatedID {
					all[i].Value = updatedVal
					all[i].TTL = 1200
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"RequestId": "req-upd", "RecordId": updatedID})
		case "SetDomainRecordStatus":
			enabledID = q.Get("RecordId")
			for i := range all {
				if all[i].RecordId == enabledID {
					all[i].Status = "ENABLE"
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"RequestId": "req-en", "RecordId": enabledID, "Status": q.Get("Status")})
		case "DeleteDomainRecord":
			id := q.Get("RecordId")
			deletedIDs = append(deletedIDs, id)
			for i := range all {
				if all[i].RecordId == id {
					all = append(all[:i], all[i+1:]...)
					break
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"RequestId": "req-del", "RecordId": id})
		default:
			t.Errorf("unexpected AliDNS action: %s", action)
			w.WriteHeader(400)
		}
	}))
	defer srv.Close()

	ali := NewAliDNS("LTAI-v6", secret, "example.com")
	ali.Endpoint = srv.URL
	ali.HTTPClient = srv.Client()
	ali.TTL = 1200

	// 1. Sync across 2 pages: creates missing canonical IPv6, updates TTL + enables kept record, deletes duplicate & stale only.
	err := ali.SyncAAAA(context.Background(), "a.example.com", []string{
		"2408:4000::1",
		"2606:4700:4700:0000:0000:0000:0000:1111",
		"2606:4700:4700::1111",
	})
	if err != nil {
		t.Fatalf("AliDNS SyncAAAA failed: %v", err)
	}
	if !slices.Equal(pagesSeen, []int{1, 2}) {
		t.Fatalf("expected pagination across [1 2], got %v", pagesSeen)
	}
	wantOps := []string{
		"DescribeDomainRecords",
		"DescribeDomainRecords",
		"AddDomainRecord",
		"UpdateDomainRecord",
		"SetDomainRecordStatus",
		"DeleteDomainRecord",
		"DeleteDomainRecord",
	}
	if !slices.Equal(ops, wantOps) {
		t.Fatalf("expected create-update-enable-delete order %v, got %v", wantOps, ops)
	}
	if !slices.Equal(addedVals, []string{"a:2606:4700:4700::1111"}) {
		t.Fatalf("unexpected added AAAA values: %v", addedVals)
	}
	if updatedID != "aaaa-keep" || updatedType != "AAAA" || updatedVal != "2408:4000::1" || updatedTTL != "1200" {
		t.Fatalf("unexpected UpdateDomainRecord: id=%q type=%q val=%q ttl=%q", updatedID, updatedType, updatedVal, updatedTTL)
	}
	if enabledID != "aaaa-keep" {
		t.Fatalf("expected aaaa-keep enabled, got %q", enabledID)
	}
	slices.Sort(deletedIDs)
	if !slices.Equal(deletedIDs, []string{"aaaa-dup", "aaaa-stale"}) {
		t.Fatalf("expected only duplicate and stale AAAA deleted, got %v", deletedIDs)
	}

	// 2. Empty ipv6s removes target "a" AAAA records while preserving A, TXT, telecom line, and siblings.
	deletedIDs = nil
	if err := ali.SyncAAAA(context.Background(), "a.example.com", []string{}); err != nil {
		t.Fatalf("AliDNS SyncAAAA empty failed: %v", err)
	}
	slices.Sort(deletedIDs)
	if !slices.Equal(deletedIDs, []string{"aaaa-keep", "aaaa-new"}) {
		t.Fatalf("expected remaining target AAAA records deleted, got %v", deletedIDs)
	}
	preserved := map[string]bool{}
	for _, rec := range all {
		preserved[rec.RecordId] = true
	}
	for _, mustKeep := range []string{"a-ipv4", "txt-1", "isp-aaaa", "sib-1", "sib-505"} {
		if !preserved[mustKeep] {
			t.Fatalf("expected record %q to remain untouched", mustKeep)
		}
	}

	// 3. Apex host uses RR="@" with Type="AAAA".
	addedVals = nil
	if err := ali.SyncAAAA(context.Background(), "example.com.", []string{"2001:0db8::2"}); err != nil {
		t.Fatalf("AliDNS SyncAAAA apex failed: %v", err)
	}
	if !slices.Equal(addedVals, []string{"@:2001:db8::2"}) {
		t.Fatalf("expected apex RR @ with canonical IPv6, got %v", addedVals)
	}
}

func TestDNSPodSyncAAAACreateUpdateDeleteIsolationAndNoDataOfRecord(t *testing.T) {
	var mu sync.Mutex
	store := []dnspodRecord{
		// Existing non-AAAA records on same host.
		{RecordId: 100, Name: "node", Type: "A", Line: "默认", Value: "203.0.113.10", TTL: 600, Status: "ENABLE"},
		{RecordId: 101, Name: "node", Type: "TXT", Line: "默认", Value: "v=spf1 ~all", TTL: 600, Status: "ENABLE"},
		{RecordId: 102, Name: "other", Type: "AAAA", Line: "默认", Value: "2408:4000::99", TTL: 600, Status: "ENABLE"},
		{RecordId: 103, Name: "node", Type: "AAAA", Line: "联通", Value: "2408:4000::77", TTL: 600, Status: "ENABLE"},
	}
	var nextID uint64 = 200
	var ops []string
	var createdBodies []map[string]any
	var modifiedBodies []map[string]any
	var deletedIDs []uint64
	rejectSub600TTL := false

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		action := r.Header.Get("X-TC-Action")
		ops = append(ops, action)
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		switch action {
		case "DescribeRecordList":
			if body["RecordType"] != "AAAA" || body["RecordLine"] != "默认" {
				t.Errorf("unexpected DNSPod DescribeRecordList params: %#v", body)
			}
			// Return NoDataOfRecord if no AAAA record exists for this subdomain+default line.
			sub := fmt.Sprint(body["Subdomain"])
			hasTargetAAAA := false
			for _, rec := range store {
				if rec.Type == "AAAA" && strings.EqualFold(rec.Name, sub) && rec.Line == "默认" {
					hasTargetAAAA = true
					break
				}
			}
			if !hasTargetAAAA {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"Response": map[string]any{
						"Error": map[string]any{
							"Code":    "ResourceNotFound.NoDataOfRecord",
							"Message": "no records",
						},
					},
				})
				return
			}
			// Return full store (including A/TXT/sibling/non-default line) to verify client-side isolation!
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Response": map[string]any{"RecordList": store},
			})
		case "CreateRecord":
			if body["RecordType"] != "AAAA" || body["RecordLine"] != "默认" {
				t.Errorf("unexpected DNSPod CreateRecord params: %#v", body)
			}
			ttlVal := int64(body["TTL"].(float64))
			if rejectSub600TTL && ttlVal < 600 {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"Response": map[string]any{
						"Error": map[string]any{"Code": "InvalidParameter.RecordTtlInvalid", "Message": "TTL too low"},
					},
				})
				return
			}
			createdBodies = append(createdBodies, body)
			nextID++
			store = append(store, dnspodRecord{
				RecordId: nextID,
				Name:     fmt.Sprint(body["SubDomain"]),
				Type:     fmt.Sprint(body["RecordType"]),
				Line:     fmt.Sprint(body["RecordLine"]),
				Value:    fmt.Sprint(body["Value"]),
				TTL:      ttlVal,
				Status:   "ENABLE",
			})
			_ = json.NewEncoder(w).Encode(map[string]any{"Response": map[string]any{"RecordId": nextID}})
		case "ModifyRecord":
			if body["RecordType"] != "AAAA" || body["RecordLine"] != "默认" {
				t.Errorf("unexpected DNSPod ModifyRecord params: %#v", body)
			}
			modifiedBodies = append(modifiedBodies, body)
			recID := uint64(body["RecordId"].(float64))
			for i := range store {
				if store[i].RecordId == recID {
					store[i].Value = fmt.Sprint(body["Value"])
					store[i].TTL = int64(body["TTL"].(float64))
					store[i].Status = fmt.Sprint(body["Status"])
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"Response": map[string]any{"RecordId": recID}})
		case "DeleteRecord":
			recID := uint64(body["RecordId"].(float64))
			deletedIDs = append(deletedIDs, recID)
			for i := range store {
				if store[i].RecordId == recID {
					store = append(store[:i], store[i+1:]...)
					break
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"Response": map[string]any{"RequestId": "ok"}})
		default:
			t.Errorf("unexpected DNSPod action: %s", action)
			w.WriteHeader(400)
		}
	}))
	defer srv.Close()

	dp := NewDNSPod("tc-sid", "tc-skey", "example.com")
	dp.Endpoint = srv.URL
	dp.HTTPClient = srv.Client()

	// 1. Initial sync when NoDataOfRecord: creates canonical AAAA with 600s TTL floor fallback.
	rejectSub600TTL = true
	dp.TTL = 120
	if err := dp.SyncAAAA(context.Background(), "node.example.com", []string{"2408:4000:0000:0000::1"}); err != nil {
		t.Fatalf("DNSPod initial SyncAAAA failed: %v", err)
	}
	if len(createdBodies) != 1 || createdBodies[0]["Value"] != "2408:4000::1" || int64(createdBodies[0]["TTL"].(float64)) != 600 {
		t.Fatalf("unexpected DNSPod created record: %#v", createdBodies)
	}
	rejectSub600TTL = false

	// 2. Replace stale + re-enable disabled expanded kept record + create missing + delete duplicate & stale.
	store = append(store,
		dnspodRecord{RecordId: 301, Name: "node", Type: "AAAA", Line: "默认", Value: "2001:0DB8:0000::0001", TTL: 600, Status: "DISABLE"},
		dnspodRecord{RecordId: 302, Name: "node", Type: "AAAA", Line: "默认", Value: "2001:db8::1", TTL: 600, Status: "DISABLE"},
	)
	ops, createdBodies, modifiedBodies, deletedIDs = nil, nil, nil, nil
	dp.TTL = 1200
	if err := dp.SyncAAAA(context.Background(), "node.example.com", []string{"2001:db8::1", "2606:4700:4700:0000::1111"}); err != nil {
		t.Fatalf("DNSPod SyncAAAA update failed: %v", err)
	}
	wantOps := []string{"DescribeRecordList", "CreateRecord", "ModifyRecord", "DeleteRecord", "DeleteRecord"}
	if !slices.Equal(ops, wantOps) {
		t.Fatalf("expected DNSPod create-modify-delete order %v, got %v", wantOps, ops)
	}
	if len(createdBodies) != 1 || createdBodies[0]["Value"] != "2606:4700:4700::1111" {
		t.Fatalf("unexpected DNSPod createdBodies: %#v", createdBodies)
	}
	if len(modifiedBodies) != 1 || uint64(modifiedBodies[0]["RecordId"].(float64)) != 301 || modifiedBodies[0]["Value"] != "2001:db8::1" {
		t.Fatalf("unexpected DNSPod modifiedBodies: %#v", modifiedBodies)
	}
	slices.Sort(deletedIDs)
	if !slices.Equal(deletedIDs, []uint64{201, 302}) {
		t.Fatalf("expected stale 201 and duplicate 302 deleted, got %v", deletedIDs)
	}

	// 3. Empty ipv6s removes all target AAAA records while preserving A, TXT, sibling, and non-default line.
	deletedIDs = nil
	if err := dp.SyncAAAA(context.Background(), "node.example.com", []string{}); err != nil {
		t.Fatalf("DNSPod SyncAAAA empty failed: %v", err)
	}
	slices.Sort(deletedIDs)
	if !slices.Equal(deletedIDs, []uint64{202, 301}) {
		t.Fatalf("expected remaining target AAAA IDs deleted, got %v", deletedIDs)
	}
	var remaining []uint64
	for _, rec := range store {
		remaining = append(remaining, rec.RecordId)
	}
	slices.Sort(remaining)
	if !slices.Equal(remaining, []uint64{100, 101, 102, 103}) {
		t.Fatalf("non-AAAA, sibling, or non-default-line records were touched: remaining=%v", remaining)
	}

	// 4. Apex "@" AAAA record sync.
	createdBodies = nil
	if err := dp.SyncAAAA(context.Background(), "example.com", []string{"2408:4000::9"}); err != nil {
		t.Fatalf("DNSPod SyncAAAA apex failed: %v", err)
	}
	if len(createdBodies) != 1 || createdBodies[0]["SubDomain"] != "@" || createdBodies[0]["RecordType"] != "AAAA" {
		t.Fatalf("unexpected DNSPod apex create: %#v", createdBodies)
	}
}

type fakeHuaweiDNS struct {
	mu          sync.Mutex
	records     []huaweicloud.RecordSet
	appendCalls []huaweicloud.RecordSet
	updateCalls []huaweicloud.RecordSet
	deleteIDs   []string
	nextID      int
}

func (f *fakeHuaweiDNS) GetRecords(_ context.Context, _ string) ([]huaweicloud.RecordSet, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]huaweicloud.RecordSet, len(f.records))
	for i, r := range f.records {
		r.Records = slices.Clone(r.Records)
		out[i] = r
	}
	return out, nil
}

func (f *fakeHuaweiDNS) AppendRecord(_ context.Context, _ string, rec huaweicloud.RecordSet) (*huaweicloud.RecordSet, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextID++
	rec.Id = fmt.Sprintf("hw-new-%d", f.nextID)
	rec.Records = slices.Clone(rec.Records)
	f.records = append(f.records, rec)
	f.appendCalls = append(f.appendCalls, rec)
	return &rec, nil
}

func (f *fakeHuaweiDNS) UpdateRecord(_ context.Context, _ string, rec huaweicloud.RecordSet) (*huaweicloud.RecordSet, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	rec.Records = slices.Clone(rec.Records)
	for i := range f.records {
		if f.records[i].Id == rec.Id {
			f.records[i] = rec
			f.updateCalls = append(f.updateCalls, rec)
			return &rec, nil
		}
	}
	return nil, fmt.Errorf("record %s not found", rec.Id)
}

func (f *fakeHuaweiDNS) DeleteRecord(_ context.Context, _ string, id string) (*huaweicloud.RecordSet, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleteIDs = append(f.deleteIDs, id)
	for i := range f.records {
		if f.records[i].Id == id {
			removed := f.records[i]
			f.records = append(f.records[:i], f.records[i+1:]...)
			return &removed, nil
		}
	}
	return nil, fmt.Errorf("record %s not found", id)
}

func TestHuaweiDNSSyncAAAACreateUpdateDeleteIsolationAndCanonicalization(t *testing.T) {
	fake := &fakeHuaweiDNS{
		records: []huaweicloud.RecordSet{
			{Id: "hw-a", Name: "node.example.com.", Type: "A", Ttl: 300, Records: []string{"203.0.113.10"}},
			{Id: "hw-txt", Name: "node.example.com.", Type: "TXT", Ttl: 300, Records: []string{"\"v=spf1 ~all\""}},
			{Id: "hw-sib-aaaa", Name: "other.example.com.", Type: "AAAA", Ttl: 300, Records: []string{"2408:4000::99"}},
		},
	}
	hw := NewHuaweiDNS("hw-ak", "hw-sk", "example.com")
	hw.client = fake
	hw.TTL = 180

	// 1. Create AAAA RRset with canonicalized + deduplicated IPv6s (preserving A, TXT, sibling AAAA).
	if err := hw.SyncAAAA(context.Background(), "NODE.EXAMPLE.COM.", []string{
		"2001:0db8:0000:0000:0000:0000:0000:0001",
		"2001:db8::1",
		"2606:4700:4700:0000:0000:0000:0000:1111",
	}); err != nil {
		t.Fatalf("HuaweiDNS SyncAAAA create failed: %v", err)
	}
	if len(fake.appendCalls) != 1 {
		t.Fatalf("expected 1 AppendRecord call, got %d", len(fake.appendCalls))
	}
	created := fake.appendCalls[0]
	if created.Type != "AAAA" || created.Name != "node.example.com." || created.Ttl != 180 ||
		!slices.Equal(created.Records, []string{"2001:db8::1", "2606:4700:4700::1111"}) {
		t.Fatalf("unexpected HuaweiDNS created RecordSet: %+v", created)
	}

	// 2. Re-sync with expanded/reordered equivalent IPv6s -> no-op.
	if err := hw.SyncAAAA(context.Background(), "node.example.com", []string{
		"2606:4700:4700::1111",
		"2001:0DB8::0001",
	}); err != nil {
		t.Fatalf("HuaweiDNS SyncAAAA no-op failed: %v", err)
	}
	if len(fake.appendCalls) != 1 || len(fake.updateCalls) != 0 || len(fake.deleteIDs) != 0 {
		t.Fatalf("expected no-op on canonical equivalent AAAA set, got append=%d update=%d del=%d",
			len(fake.appendCalls), len(fake.updateCalls), len(fake.deleteIDs))
	}

	// 3. Replace AAAA set -> calls UpdateRecord with full replacement array.
	if err := hw.SyncAAAA(context.Background(), "node.example.com", []string{"2408:4000:0000::2"}); err != nil {
		t.Fatalf("HuaweiDNS SyncAAAA update failed: %v", err)
	}
	if len(fake.updateCalls) != 1 || fake.updateCalls[0].Id != "hw-new-1" || fake.updateCalls[0].Type != "AAAA" ||
		!slices.Equal(fake.updateCalls[0].Records, []string{"2408:4000::2"}) {
		t.Fatalf("unexpected HuaweiDNS update: %+v", fake.updateCalls)
	}

	// 4. Empty ipv6s -> deletes ONLY the AAAA RRset, preserving A, TXT, and sibling AAAA.
	if err := hw.SyncAAAA(context.Background(), "node.example.com", nil); err != nil {
		t.Fatalf("HuaweiDNS SyncAAAA delete failed: %v", err)
	}
	if !slices.Equal(fake.deleteIDs, []string{"hw-new-1"}) {
		t.Fatalf("expected only hw-new-1 deleted, got %v", fake.deleteIDs)
	}
	var remainingIDs []string
	for _, r := range fake.records {
		remainingIDs = append(remainingIDs, r.Id)
	}
	slices.Sort(remainingIDs)
	if !slices.Equal(remainingIDs, []string{"hw-a", "hw-sib-aaaa", "hw-txt"}) {
		t.Fatalf("non-AAAA or sibling Huawei records were altered: %v", remainingIDs)
	}

	// 5. Empty sync when no AAAA exists -> clean no-op.
	if err := hw.SyncAAAA(context.Background(), "node.example.com", []string{}); err != nil {
		t.Fatalf("HuaweiDNS SyncAAAA empty no-op failed: %v", err)
	}
	if len(fake.deleteIDs) != 1 {
		t.Fatalf("expected no extra DeleteRecord call, got %v", fake.deleteIDs)
	}
}

func TestAllFourProvidersSyncAAAARejectsIPv4AndNonPublicIPv6BeforeNetworkCalls(t *testing.T) {
	httpCalls := 0
	noTouchSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httpCalls++
		w.WriteHeader(500)
	}))
	defer noTouchSrv.Close()

	cf := NewCloudflareClient("cf-tok", "zone-1", "example.com")
	cf.BaseURL = noTouchSrv.URL
	cf.HTTPClient = noTouchSrv.Client()

	ali := NewAliDNS("ak", "sk", "example.com")
	ali.Endpoint = noTouchSrv.URL
	ali.HTTPClient = noTouchSrv.Client()

	dp := NewDNSPod("sid", "skey", "example.com")
	dp.Endpoint = noTouchSrv.URL
	dp.HTTPClient = noTouchSrv.Client()

	hwFake := &fakeHuaweiDNS{}
	hw := NewHuaweiDNS("ak", "sk", "example.com")
	hw.client = hwFake

	providers := []struct {
		name string
		p    AAAAProvider
	}{
		{"Cloudflare", cf},
		{"AliDNS", ali},
		{"DNSPod", dp},
		{"HuaweiDNS", hw},
	}

	badInputs := []string{
		"203.0.113.10",
		"8.8.8.8",
		"::ffff:203.0.113.10",
		"::ffff:127.0.0.1",
		"::1",
		"::",
		"fe80::1",
		"fe80::1%eth0",
		"fc00::1",
		"fd00::1",
		"fd00:ec2::254",
		"ff02::1",
		"100::1",
		"2606:4700:4700::1111%eth0",
		"not-an-ip",
		"",
	}

	for _, tc := range providers {
		for _, bad := range badInputs {
			if err := tc.p.SyncAAAA(context.Background(), "node.example.com", []string{bad}); err == nil {
				t.Fatalf("%s.SyncAAAA unexpectedly accepted invalid/non-public/IPv4 input %q", tc.name, bad)
			}
		}
	}
	// Also verify package-level SyncAAAA rejects IPv4 and non-public IPv6 before dispatching.
	for _, provName := range []string{"cloudflare", "alidns", "dnspod", "huawei"} {
		for _, bad := range []string{"203.0.113.10", "::ffff:203.0.113.10", "::1", "fe80::1", "fd00:ec2::254"} {
			if err := SyncAAAA(context.Background(), provName, "id", "secret", "zone-1", "example.com", "node.example.com", []string{bad}, false); err == nil {
				t.Fatalf("SyncAAAA(%s) unexpectedly accepted %q", provName, bad)
			}
		}
	}

	if httpCalls != 0 || len(hwFake.appendCalls) != 0 || len(hwFake.updateCalls) != 0 || len(hwFake.deleteIDs) != 0 {
		t.Fatalf("expected 0 API calls on rejected inputs, got httpCalls=%d", httpCalls)
	}
}

type mockDualStackProvider struct {
	aHost    string
	aIPs     []string
	aCalls   int
	aaaaHost string
	aaaaIPs  []string
	aaaaCall int
}

func (m *mockDualStackProvider) SyncA(_ context.Context, host string, ips []string) error {
	m.aCalls++
	m.aHost = host
	m.aIPs = slices.Clone(ips)
	return nil
}

func (m *mockDualStackProvider) SyncAAAA(_ context.Context, host string, ipv6s []string) error {
	m.aaaaCall++
	m.aaaaHost = host
	m.aaaaIPs = slices.Clone(ipv6s)
	return nil
}

type mockAOnlyProvider struct {
	aCalls int
}

func (m *mockAOnlyProvider) SyncA(_ context.Context, _ string, _ []string) error {
	m.aCalls++
	return nil
}

func TestSyncDNSRecordTypeAndNewDNSProvider(t *testing.T) {
	// 1. "A" and "" dispatch to SyncA only.
	dual := &mockDualStackProvider{}
	if err := SyncDNSRecordType(context.Background(), dual, "node.example.com", "", []string{"203.0.113.1"}); err != nil {
		t.Fatalf("SyncDNSRecordType('') failed: %v", err)
	}
	if dual.aCalls != 1 || dual.aaaaCall != 0 || !slices.Equal(dual.aIPs, []string{"203.0.113.1"}) {
		t.Fatalf("unexpected A dispatch: %+v", dual)
	}

	// 2. "AAAA" dispatches to SyncAAAA only.
	dual = &mockDualStackProvider{}
	if err := SyncDNSRecordType(context.Background(), dual, "node.example.com", "aaaa", []string{"2001:db8::1"}); err != nil {
		t.Fatalf("SyncDNSRecordType('aaaa') failed: %v", err)
	}
	if dual.aCalls != 0 || dual.aaaaCall != 1 || !slices.Equal(dual.aaaaIPs, []string{"2001:db8::1"}) {
		t.Fatalf("unexpected AAAA dispatch: %+v", dual)
	}

	// 3. "BOTH" partitions mixed public IPv4 + expanded IPv6 into canonical SyncA + SyncAAAA calls.
	dual = &mockDualStackProvider{}
	err := SyncDNSRecordType(context.Background(), dual, "node.example.com", "BOTH", []string{
		"203.0.113.10",
		"2001:0db8:0000:0000:0000:0000:0000:0001",
		"203.0.113.10",
		"2606:4700:4700::1111",
		"2001:db8::1",
	})
	if err != nil {
		t.Fatalf("SyncDNSRecordType('BOTH') failed: %v", err)
	}
	if dual.aCalls != 1 || dual.aaaaCall != 1 {
		t.Fatalf("expected both SyncA and SyncAAAA called once, got %+v", dual)
	}
	if !slices.Equal(dual.aIPs, []string{"203.0.113.10"}) || !slices.Equal(dual.aaaaIPs, []string{"2001:db8::1", "2606:4700:4700::1111"}) {
		t.Fatalf("unexpected BOTH partition: a=%v aaaa=%v", dual.aIPs, dual.aaaaIPs)
	}

	// 4. "BOTH" with invalid IP fails BEFORE mutating SyncA.
	dual = &mockDualStackProvider{}
	if err := SyncDNSRecordType(context.Background(), dual, "node.example.com", "BOTH", []string{"203.0.113.10", "::ffff:203.0.113.10"}); err == nil {
		t.Fatal("expected BOTH to reject IPv4-mapped IPv6")
	}
	if dual.aCalls != 0 || dual.aaaaCall != 0 {
		t.Fatalf("expected no provider mutation on validation failure, got %+v", dual)
	}

	// 5. A-only provider fails cleanly for "AAAA" and "BOTH" without calling SyncA.
	aOnly := &mockAOnlyProvider{}
	if err := SyncDNSRecordType(context.Background(), aOnly, "node.example.com", "AAAA", []string{"2001:db8::1"}); err == nil {
		t.Fatal("expected error for A-only provider on AAAA")
	}
	if err := SyncDNSRecordType(context.Background(), aOnly, "node.example.com", "BOTH", []string{"203.0.113.10", "2001:db8::1"}); err == nil {
		t.Fatal("expected error for A-only provider on BOTH")
	}
	if aOnly.aCalls != 0 {
		t.Fatalf("expected A-only SyncA not called when BOTH unsupported, got %d", aOnly.aCalls)
	}

	// 6. Unknown recordType and nil provider return errors.
	if err := SyncDNSRecordType(context.Background(), dual, "node.example.com", "MX", nil); err == nil {
		t.Fatal("expected error on unsupported recordType MX")
	}
	if err := SyncDNSRecordType(context.Background(), nil, "node.example.com", "A", nil); err == nil {
		t.Fatal("expected error on nil provider")
	}

	// 7. NewDNSProvider supports all 4 providers.
	for _, name := range []string{"", "cloudflare", "alidns", "dnspod", "huawei"} {
		p, err := NewDNSProvider(name, "ak", "sk", "zone-1", "example.com", false, 300)
		if err != nil || p == nil {
			t.Fatalf("NewDNSProvider(%q) failed: p=%v err=%v", name, p, err)
		}
	}
	if _, err := NewDNSProvider("unknown", "ak", "sk", "", "example.com", false, 300); err == nil {
		t.Fatal("expected error for unknown provider")
	}
}

func TestVerifyDNSPropagationWithTypeAAAAAndCanonicalMatching(t *testing.T) {
	// Confirm defaultDoHEndpoints includes both Cloudflare DoH and Google DoH.
	_, defaultEps := getDefaultDoHConfig()
	hasCF, hasGoogle := false, false
	for _, ep := range defaultEps {
		if strings.Contains(ep.URL, "cloudflare-dns.com") {
			hasCF = true
		}
		if strings.Contains(ep.URL, "dns.google") {
			hasGoogle = true
		}
	}
	if !hasCF || !hasGoogle {
		t.Fatalf("expected defaultDoHEndpoints to include Cloudflare + Google DoH, got %+v", defaultEps)
	}

	var mu sync.Mutex
	var queriesCF, queriesGoogle []string

	cfMode := "match"
	googleMode := "match"

	cfSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		mode := cfMode
		queriesCF = append(queriesCF, r.URL.Query().Get("name")+"|"+r.URL.Query().Get("type"))
		mu.Unlock()
		if r.Header.Get("Accept") != "application/dns-json" {
			t.Errorf("expected Accept: application/dns-json, got %q", r.Header.Get("Accept"))
		}
		qType := r.URL.Query().Get("type")
		switch {
		case qType == "A":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Status": 0,
				"Answer": []map[string]any{
					{"type": 1, "TTL": 120, "data": "203.0.113.10"},
					{"type": 28, "TTL": 120, "data": "2001:db8::1"}, // must be ignored for A query
				},
			})
		case mode == "nxdomain":
			_ = json.NewEncoder(w).Encode(map[string]any{"Status": 3, "Answer": []map[string]any{}})
		case mode == "mismatch":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Status": 0,
				"Answer": []map[string]any{
					{"type": 28, "TTL": 60, "data": "2001:db8::99"},
				},
			})
		default:
			// Return compressed IPv6 + an A and CNAME answer that must be ignored for AAAA query.
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Status": 0,
				"Answer": []map[string]any{
					{"type": 5, "TTL": 300, "data": "edge.example.com."},
					{"type": 1, "TTL": 60, "data": "203.0.113.10"},
					{"type": 28, "TTL": 90, "data": "2001:db8::1"},
					{"type": 28, "TTL": 45, "data": "2606:4700:4700::1111"},
				},
			})
		}
	}))
	defer cfSrv.Close()

	googleSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		mode := googleMode
		queriesGoogle = append(queriesGoogle, r.URL.Query().Get("name")+"|"+r.URL.Query().Get("type"))
		mu.Unlock()
		qType := r.URL.Query().Get("type")
		switch {
		case qType == "A":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Status": 0,
				"Answer": []map[string]any{
					{"type": 1, "TTL": 60, "data": "203.0.113.10"},
				},
			})
		case mode == "mismatch":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Status": 0,
				"Answer": []map[string]any{
					{"type": 28, "TTL": 60, "data": "2001:db8::2"},
				},
			})
		default:
			// Return expanded uppercase IPv6 in opposite order to verify canonical matching!
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Status": 0,
				"Answer": []map[string]any{
					{"type": 28, "TTL": 120, "data": "2606:4700:4700:0000:0000:0000:0000:1111"},
					{"type": 28, "TTL": 60, "data": "2001:0DB8:0000:0000:0000:0000:0000:0001"},
				},
			})
		}
	}))
	defer googleSrv.Close()

	dohConfigMu.Lock()
	origEps := defaultDoHEndpoints
	origCli := defaultDoHHTTPClient
	defaultDoHEndpoints = []dohEndpoint{
		{Name: "Cloudflare (1.1.1.1)", URL: cfSrv.URL},
		{Name: "Google (8.8.8.8)", URL: googleSrv.URL},
	}
	defaultDoHHTTPClient = cfSrv.Client()
	dohConfigMu.Unlock()
	t.Cleanup(func() {
		dohConfigMu.Lock()
		defaultDoHEndpoints = origEps
		defaultDoHHTTPClient = origCli
		dohConfigMu.Unlock()
	})

	// 1. Expanded expected IPv6 matches compressed Cloudflare answer & expanded uppercase Google answer!
	res := VerifyDNSPropagationWithType(context.Background(), "v6.example.com.", "AAAA", []string{
		"2001:0db8:0000:0000:0000:0000:0000:0001",
		"2606:4700:4700::1111",
	})
	if res == nil || !res.Propagated || res.RecordType != "AAAA" || len(res.Resolvers) != 2 {
		t.Fatalf("expected full AAAA propagation match, got %+v", res)
	}
	if !slices.Equal(res.ExpectedIPs, []string{"2001:db8::1", "2606:4700:4700::1111"}) {
		t.Fatalf("expected canonical sorted ExpectedIPs, got %v", res.ExpectedIPs)
	}
	for _, rep := range res.Resolvers {
		if !rep.Matched || !slices.Equal(rep.ResolvedIPs, []string{"2001:db8::1", "2606:4700:4700::1111"}) {
			t.Fatalf("expected resolver %s canonical AAAA match, got %+v", rep.Name, rep)
		}
	}
	if res.Resolvers[0].MinTTL != 45 || res.Resolvers[1].MinTTL != 60 {
		t.Fatalf("unexpected MinTTL values: cf=%d google=%d", res.Resolvers[0].MinTTL, res.Resolvers[1].MinTTL)
	}

	// 2. Mismatch detection: different expected IPv6.
	resMismatch := VerifyDNSPropagationWithType(context.Background(), "v6.example.com", "AAAA", []string{"2001:db8::dead"})
	if resMismatch == nil || resMismatch.Propagated || resMismatch.Resolvers[0].Matched || resMismatch.Resolvers[1].Matched {
		t.Fatalf("expected AAAA mismatch, got %+v", resMismatch)
	}

	// 3. Mismatch detection: passing IPv4 expected IP to AAAA check MUST NOT false-positive.
	resWrongFamily := VerifyDNSPropagationWithType(context.Background(), "v6.example.com", "AAAA", []string{"203.0.113.10"})
	if resWrongFamily == nil || resWrongFamily.Propagated || resWrongFamily.Resolvers[0].Matched || resWrongFamily.Resolvers[1].Matched {
		t.Fatalf("expected IPv4 expectedIP on AAAA check to fail match, got %+v", resWrongFamily)
	}

	// 4. Partial propagation (Cloudflare matches, Google returns stale IPv6) -> Propagated=false.
	mu.Lock()
	googleMode = "mismatch"
	mu.Unlock()
	resPartial := VerifyDNSPropagationWithType(context.Background(), "v6.example.com", "AAAA", []string{"2001:db8::1", "2606:4700:4700::1111"})
	if resPartial == nil || resPartial.Propagated || !resPartial.Resolvers[0].Matched || resPartial.Resolvers[1].Matched {
		t.Fatalf("expected partial propagation (cf=true, google=false, propagated=false), got %+v", resPartial)
	}

	// 5. NXDOMAIN status != 0 fails match even when expectedIPs is nil.
	mu.Lock()
	cfMode = "nxdomain"
	googleMode = "match"
	mu.Unlock()
	resNX := VerifyDNSPropagationWithType(context.Background(), "v6.example.com", "AAAA", nil)
	if resNX == nil || resNX.Propagated || resNX.Resolvers[0].Matched || !resNX.Resolvers[1].Matched {
		t.Fatalf("expected NXDOMAIN resolver to fail match, got %+v", resNX)
	}

	// 6. VerifyDNSPropagation (without type) delegates with "A" and ignores AAAA records.
	mu.Lock()
	cfMode = "match"
	googleMode = "match"
	mu.Unlock()
	resA := VerifyDNSPropagation(context.Background(), "v6.example.com", []string{"203.0.113.10"})
	if resA == nil || !resA.Propagated || resA.RecordType != "A" {
		t.Fatalf("expected VerifyDNSPropagation to default to A and match, got %+v", resA)
	}
	for _, rep := range resA.Resolvers {
		if !slices.Equal(rep.ResolvedIPs, []string{"203.0.113.10"}) {
			t.Fatalf("expected A query to return only IPv4, got %+v", rep)
		}
	}

	// 7. Invalid FQDN and unsupported recordType return non-nil Propagated=false result.
	resBadHost := VerifyDNSPropagationWithType(context.Background(), "bad host!", "AAAA", []string{"2001:db8::1"})
	if resBadHost == nil || resBadHost.Propagated {
		t.Fatalf("expected non-nil failed result for invalid FQDN, got %+v", resBadHost)
	}
	resBadType := VerifyDNSPropagationWithType(context.Background(), "v6.example.com", "TXT", nil)
	if resBadType == nil || resBadType.Propagated {
		t.Fatalf("expected non-nil failed result for unsupported recordType, got %+v", resBadType)
	}

	// Confirm both AAAA and A query params were sent to both Cloudflare and Google DoH.
	mu.Lock()
	defer mu.Unlock()
	if !slices.Contains(queriesCF, "v6.example.com|AAAA") || !slices.Contains(queriesCF, "v6.example.com|A") {
		t.Fatalf("unexpected Cloudflare DoH queries: %v", queriesCF)
	}
	if !slices.Contains(queriesGoogle, "v6.example.com|AAAA") || !slices.Contains(queriesGoogle, "v6.example.com|A") {
		t.Fatalf("unexpected Google DoH queries: %v", queriesGoogle)
	}
}
