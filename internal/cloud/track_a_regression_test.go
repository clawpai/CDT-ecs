package cloud

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func jsonResponse(status int, payload map[string]any) *http.Response {
	b, _ := json.Marshal(payload)
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(string(b))),
	}
}

func TestTrafficWindowRejectsPartialAndTruncatedPagination(t *testing.T) {
	// 1. Page 0 returns points + NextToken, page 1 fails -> must NOT accept partial points.
	svc := NewRPCService("ak", "sk", "cn-hongkong")
	svc.CMS.HTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Get("NextToken") == "" {
			return jsonResponse(200, map[string]any{
				"RequestId":  "r1",
				"NextToken":  "tok-2",
				"Datapoints": []map[string]any{{"timestamp": 2000, "Average": 1000.0}},
			}), nil
		}
		return jsonResponse(500, map[string]any{"Code": "InternalError", "Message": "page 2 failed"}), nil
	})}
	if _, _, _, _, err := svc.trafficWindow(context.Background(), "i-1", "", 1000, 3000, 60, "1440"); err == nil {
		t.Fatal("expected error on partial CMS pagination failure")
	}

	// 2. 10 pages all returning a distinct non-empty NextToken -> must return truncation error.
	var pageNum atomic.Int64
	svc2 := NewRPCService("ak", "sk", "cn-hongkong")
	svc2.CMS.HTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		p := pageNum.Add(1)
		return jsonResponse(200, map[string]any{
			"RequestId":  fmt.Sprintf("r-%d", p),
			"NextToken":  fmt.Sprintf("tok-%d", p),
			"Datapoints": []map[string]any{{"timestamp": 1000 + p, "Average": 1000.0}},
		}), nil
	})}
	if _, _, _, _, err := svc2.trafficWindow(context.Background(), "i-1", "", 1000, 5000, 60, "1440"); err == nil {
		t.Fatal("expected error when CMS pagination exceeds 10 pages with non-empty NextToken")
	}
}

func TestBillOverviewSummaryRoundDownOnlyInternational(t *testing.T) {
	raw := map[string]any{
		"Data": map[string]any{
			"Currency": "CNY",
			"Items": map[string]any{
				"Item": []any{
					map[string]any{
						"PretaxAmount":      "12.34",
						"RoundDownDiscount": "-0.02",
					},
				},
			},
		},
	}
	cn, err := billOverviewSummary(raw, "china")
	if err != nil {
		t.Fatal(err)
	}
	if cn.RoundDownDiscount != 0 {
		t.Fatalf("expected China RoundDownDiscount=0, got %v", cn.RoundDownDiscount)
	}
	intl, err := billOverviewSummary(raw, "international")
	if err != nil {
		t.Fatal(err)
	}
	if intl.RoundDownDiscount != -0.02 {
		t.Fatalf("expected International RoundDownDiscount=-0.02, got %v", intl.RoundDownDiscount)
	}
}

func TestGetAccountBalanceStrictValidation(t *testing.T) {
	badPayloads := []map[string]any{
		{"Data": map[string]any{"Currency": "USD"}},
		{"Data": map[string]any{"Currency": "USD", "AvailableAmount": ""}},
		{"Data": map[string]any{"Currency": "USD", "AvailableAmount": "not-a-number"}},
		{"Data": map[string]any{"Currency": "USD", "AvailableAmount": "NaN"}},
	}
	for i, payload := range badPayloads {
		svc := NewRPCService("ak", "sk", "cn-hongkong")
		svc.BSS.HTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return jsonResponse(200, payload), nil
		})}
		if _, _, err := svc.GetAccountBalance(context.Background(), "international"); err == nil {
			t.Errorf("case %d: expected error for invalid AvailableAmount payload %+v", i, payload)
		}
	}

	svc := NewRPCService("ak", "sk", "cn-hongkong")
	svc.BSS.HTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return jsonResponse(200, map[string]any{
			"Data": map[string]any{"Currency": "USD", "AvailableAmount": "1,234.56"},
		}), nil
	})}
	bal, cur, err := svc.GetAccountBalance(context.Background(), "international")
	if err != nil || bal != 1234.56 || cur != "USD" {
		t.Fatalf("expected (1234.56, USD, nil), got (%v, %q, %v)", bal, cur, err)
	}
}

func TestGetBillingPaginationExceededReturnsError(t *testing.T) {
	var pageNum atomic.Int64
	svc := NewRPCService("ak", "sk", "cn-hongkong")
	svc.BSS.HTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Get("Action") == "QueryAccountBalance" {
			return jsonResponse(200, map[string]any{
				"Data": map[string]any{"Currency": "USD", "AvailableAmount": "10.00"},
			}), nil
		}
		p := pageNum.Add(1)
		return jsonResponse(200, map[string]any{
			"Data": map[string]any{
				"NextToken": fmt.Sprintf("next-%d", p),
				"Items":     []any{map[string]any{"PretaxAmount": 0.1}},
			},
		}), nil
	})}
	if _, _, _, err := svc.GetBilling(context.Background(), "international", "i-1", "2026-12"); err == nil {
		t.Fatal("expected error when DescribeInstanceBill exceeds 50 pages with non-empty NextToken")
	}
}

func TestBatchInstanceIDsDenseInChunksOf100(t *testing.T) {
	ids := make([]string, 0, 108)
	ids = append(ids, "", "  ")
	for i := 1; i <= 105; i++ {
		ids = append(ids, fmt.Sprintf("i-%03d", i))
	}
	ids = append(ids, " ")

	var histBatches []int
	var caBatches []int
	svc := NewRPCService("ak", "sk", "cn-hongkong")
	svc.ECS.HTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		if r.Method == http.MethodPost && r.Body != nil {
			rawBody, _ := io.ReadAll(r.Body)
			if parsed, err := url.ParseQuery(string(rawBody)); err == nil {
				q = parsed
			}
		}
		switch q.Get("Action") {
		case "DescribeInstanceHistoryEvents":
			count := 0
			for k := range q {
				if strings.HasPrefix(k, "ResourceId.") {
					count++
				}
			}
			for i := 1; i <= count; i++ {
				if q.Get(fmt.Sprintf("ResourceId.%d", i)) == "" {
					t.Errorf("sparse ResourceId index %d (total=%d)", i, count)
				}
			}
			histBatches = append(histBatches, count)
			return jsonResponse(200, map[string]any{"RequestId": "h"}), nil
		case "DescribeCloudAssistantStatus":
			count := 0
			for k := range q {
				if strings.HasPrefix(k, "InstanceId.") {
					count++
				}
			}
			for i := 1; i <= count; i++ {
				if q.Get(fmt.Sprintf("InstanceId.%d", i)) == "" {
					t.Errorf("sparse InstanceId index %d (total=%d)", i, count)
				}
			}
			caBatches = append(caBatches, count)
			return jsonResponse(200, map[string]any{"RequestId": "c"}), nil
		}
		return jsonResponse(400, map[string]any{"Code": "Unexpected"}), nil
	})}

	if _, err := svc.DescribeInstanceHistoryEvents(context.Background(), "cn-hongkong", ids); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DescribeCloudAssistantStatus(context.Background(), "cn-hongkong", ids); err != nil {
		t.Fatal(err)
	}
	if len(histBatches) != 2 || histBatches[0] != 100 || histBatches[1] != 5 {
		t.Fatalf("expected history event batches [100 5], got %v", histBatches)
	}
	if len(caBatches) != 2 || caBatches[0] != 100 || caBatches[1] != 5 {
		t.Fatalf("expected cloud assistant batches [100 5], got %v", caBatches)
	}
}
