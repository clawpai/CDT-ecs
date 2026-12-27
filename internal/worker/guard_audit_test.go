package worker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/store"
)

type reviewRoundFunc func(*http.Request) (*http.Response, error)

func (fn reviewRoundFunc) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func TestSWASGuardRequiresFreshPackageAndPresence(t *testing.T) {
	for _, mode := range []string{"denied", "no_package", "empty_list", "list_failed", "fresh_low", "fresh_high", "dry_run"} {
		t.Run(mode, func(t *testing.T) {
			st, e := store.Open(t.TempDir())
			if e != nil {
				t.Fatal(e)
			}
			defer st.Close()
			now := time.Date(2026, 12, 1, 1, 0, 0, 0, app.BeijingLocation)
			if e = st.UpsertSWASInstance(app.SWASInstance{GroupKey: "g", RegionID: "cn-hongkong", InstanceID: "s1", Status: "Running", TrafficUsedGB: 98, TrafficTotalGB: 100, AutoStopEnabled: true, ThresholdPercent: 95, LastSyncAt: now.Add(-48 * time.Hour).Unix()}); e != nil {
				t.Fatal(e)
			}
			if mode == "dry_run" {
				_ = st.SetSetting("dry_run", "1")
			}
			svc := cloud.NewRPCService("mock", "mock", "cn-hongkong")
			stops := 0
			svc.ECS.HTTPClient = &http.Client{Transport: reviewRoundFunc(func(r *http.Request) (*http.Response, error) {
				action := r.URL.Query().Get("Action")
				res := "{}"
				status := 200
				switch action {
				case "ListInstances":
					res = `{"TotalCount":1,"Instances":[{"InstanceId":"s1","Status":"Running"}]}`
					if mode == "empty_list" {
						res = `{"TotalCount":0,"Instances":[]}`
					}
					if mode == "list_failed" {
						res = `{"Code":"Forbidden.RAM"}`
						status = 403
					}
				case "ListInstancesTrafficPackages":
					switch mode {
					case "denied":
						res = `{"Code":"Forbidden.RAM"}`
						status = 403
					case "fresh_low", "fresh_high", "dry_run":
						n := 1
						if mode != "fresh_low" {
							n = 98
						}
						res = fmt.Sprintf(`{"InstanceTrafficPackageUsages":[{"InstanceId":"s1","TrafficUsed":%d,"TrafficPackageTotal":107374182400}]}`, int64(n)<<30)
					default:
						res = `{"InstanceTrafficPackageUsages":[]}`
					}
				case "StopInstance":
					stops++
				default:
					t.Fatalf("unexpected action %v", action)
				}
				return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(res))}, nil
			})}
			w := Worker{Cloud: svc, Store: st}
			w.runSWASMonitor(t.Context(), now)
			want := 0
			if mode == "fresh_high" {
				want = 1
			}
			if stops != want {
				t.Fatalf("%s: %d stops, want %d", mode, stops, want)
			}
			if mode == "empty_list" {
				rows, _ := st.MonitoredSWASInstances()
				if len(rows) != 1 || !rows[0].AutoStopEnabled {
					t.Fatal("missing observation destroyed policy")
				}
			}
		})
	}
}

func TestGuardFailureAndDryRunDoNotConsumeSuccess(t *testing.T) {
	for _, mode := range []string{"simulate_then_enabled", "failure_then_retry", "normal"} {
		st, err := store.Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		_ = st.SetOwner("ak", "owner-ref")
		owner := st.Owner("ak")
		if err = st.UpsertAccount(app.Account{AccessKeyID: "ak", AccessKeySecret: "mock", RegionID: "cn-hongkong", GroupKey: "g", InstanceID: "i-1", InstanceStatus: "Running", InternetBandwidth: 100, CloudPresence: "present", PublicIPMode: "ecs_public_ip"}); err != nil {
			t.Fatal(err)
		}
		_ = st.SetSetting("cost_guard_action", "throttle_5m")
		cli := &costGuardCloud{}
		w := Worker{Store: st, Cloud: cli}
		now := time.Now()
		day := app.BillingNow(now).Format("2006-01-02")
		if mode == "simulate_then_enabled" {
			_ = st.SetSetting("dry_run", "1")
		}
		if mode == "failure_then_retry" {
			cli.modifyErr = errors.New("temporary")
		}
		exec := func() { w.executeCostGuard(t.Context(), owner, day, "USD", "throttle_5m", 20, 10, 4, true, false, now) }
		_ = st.SetSetting("cost_guard_daily_usd", "1")
		if err = w.ArchiveCostDay(t.Context(), day, owner, []cloud.BillingDetail{{Date: day, Currency: "USD", ProductCode: "ecs", Amount: 30}}); err != nil {
			t.Fatal(err)
		}
		if len(cli.bwCalls) > 0 {
			t.Fatal("opening bill report triggered action")
		}
		exec()
		first := len(cli.bwCalls)
		_ = st.SetSetting("dry_run", "0")
		cli.modifyErr = nil
		exec()
		exec()
		if len(cli.bwCalls) != 1 || mode != "normal" && first != 0 {
			t.Fatalf("daily guard %s: first=%d total=%d", mode, first, len(cli.bwCalls))
		}
	}
}

func TestStockAndPriceMustMatchInOneZone(t *testing.T) {
	st, e := store.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	svc := cloud.NewRPCService("mock", "mock", "cn-hongkong")
	svc.ECS.HTTPClient = &http.Client{Transport: reviewRoundFunc(func(r *http.Request) (*http.Response, error) {
		res := ""
		switch r.URL.Query().Get("Action") {
		case "DescribeAvailableResource":
			res = `{"AvailableZones":{"AvailableZone":[{"ZoneId":"cn-hongkong-a","StatusCategory":"WithStock","AvailableResources":{"AvailableResource":[{"Type":"InstanceType","SupportedResources":{"SupportedResource":[{"Value":"ecs.t.test","Status":"Available","StatusCategory":"WithStock"}]}}]}},{"ZoneId":"cn-hongkong-b","StatusCategory":"WithoutStock"}]}}`
		case "DescribeSpotPriceHistory":
			res = `{"Currency":"USD","SpotPrices":{"SpotPriceType":[{"ZoneId":"cn-hongkong-a","InstanceType":"ecs.t.test","SpotPrice":0.75,"Timestamp":"2026-12-27T00:00:00Z"},{"ZoneId":"cn-hongkong-b","InstanceType":"ecs.t.test","SpotPrice":0.05,"Timestamp":"2026-12-27T00:00:00Z"}]}}`
		default:
			t.Fatal("unexpected action")
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(res))}, nil
	})}
	w := Worker{Store: st, Cloud: svc}
	status, price, trig, err := w.EvaluateStockWatch(t.Context(), app.StockWatchRule{RegionID: "cn-hongkong", InstanceType: "ecs.t.test", AlertOnStock: true, MaxHourlyPrice: .1, SpotStrategy: "SpotAsPriceGo"}, time.Date(2026, 12, 27, 1, 0, 0, 0, time.UTC))
	if err != nil || status != "WithStock" || price != .75 || trig {
		t.Fatalf("matched unavailable zone: %s %v %v %v", status, price, trig, err)
	}
}

type badBillClient struct {
	fakeCloud
	calls int
}

func (c *badBillClient) CostItems(_ context.Context, site, day string) ([]cloud.BillingDetail, error) {
	c.calls++
	return []cloud.BillingDetail{{Date: day, Amount: 4, Currency: "not-a-code"}}, nil
}

func TestFailedCostPersistenceDoesNotStartSuccessCooldown(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.UpsertAccount(app.Account{AccessKeyID: "test-key", RegionID: "cn-hongkong", InstanceID: "i-1", GroupKey: "g", InstanceStatus: "Running"}); err != nil {
		t.Fatal(err)
	}
	_ = st.SetSettings(map[string]string{"auto_rate": "0", "fx_source": "自定义", "usd_rate": "7.11", "enable_billing": "1", "cost_history": "1"})
	cli := &badBillClient{}
	w := Worker{Cloud: cli, Store: st}
	now := time.Date(2026, 12, 27, 10, 00, 0, 0, app.BeijingLocation)
	_ = st.SetSetting("fx_try", fmt.Sprint(now.Unix()))
	w.refreshCosts(t.Context(), now)
	if st.GetSetting("bill_sync_ok_"+store.Fingerprint("key:test-key"), "") != "" || cli.calls != 4 {
		t.Fatalf("invalid currency triggered cooldown, calls=%d", cli.calls)
	}
	w.refreshCosts(t.Context(), now.Add(time.Minute))
	if cli.calls != 4 {
		t.Fatal("ignored failure backoff")
	}
	w.refreshCosts(t.Context(), now.Add(31*time.Minute))
	if cli.calls != 8 {
		t.Fatal("failure not retried")
	}
}

func TestWatchRejectsInvalidCurrencyAndStaleQuotes(t *testing.T) {
	now := time.Now()
	for _, pt := range []cloud.SpotPricePoint{
		{ZoneID: "z", InstanceType: "t", SpotPrice: .01, Timestamp: now.Format(time.RFC3339), Currency: "CNY"},
		{ZoneID: "z", InstanceType: "t", SpotPrice: .01, Timestamp: now.Add(-7 * time.Hour).Format(time.RFC3339), Currency: "USD"},
		{ZoneID: "z", InstanceType: "other", SpotPrice: .01, Timestamp: now.Format(time.RFC3339), Currency: "USD"},
	} {
		out := StockResult{Currency: "USD", Price: -1}
		chooseSpot(&out, []cloud.SpotPricePoint{pt}, app.StockWatchRule{InstanceType: "t", AlertOnStock: true}, map[string]bool{"z": true}, now)
		if out.Price >= 0 {
			t.Fatalf("accepted bad quote: %+v", pt)
		}
	}
}

type oneDayFailure struct {
	fakeCloud
	failDay string
	calls   map[string]int
}

func (c *oneDayFailure) CostItems(_ context.Context, site, day string) ([]cloud.BillingDetail, error) {
	c.calls[day]++
	if day == c.failDay && c.calls[day] == 1 {
		return nil, errors.New("mock billing unavailable")
	}
	return []cloud.BillingDetail{{Date: day, Amount: 1, Currency: "USD"}}, nil
}

func TestDailyRetryUsesBillingCalendarAndRealCompletionTime(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err = st.UpsertAccount(app.Account{AccessKeyID: "test-cost", RegionID: "cn-hongkong", InstanceID: "i-cost", GroupKey: "g", InstanceStatus: "Running"}); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 27, 7, 50, 0, 0, app.BeijingLocation)
	if err = st.SetSettings(map[string]string{"auto_rate": "0", "fx_source": "自定义", "usd_rate": "7.11", "fx_try": fmt.Sprint(now.Unix()), "enable_billing": "1", "cost_history": "1"}); err != nil {
		t.Fatal(err)
	}
	cli := &oneDayFailure{calls: map[string]int{}, failDay: "2026-12-26"}
	w := Worker{Cloud: cli, Store: st}
	key := "bill_sync_ok_" + store.Fingerprint("key:test-cost")
	w.refreshCosts(t.Context(), now)
	w.refreshCosts(t.Context(), now.Add(15*time.Minute))
	if len(cli.calls) != 4 || st.GetSetting(key, "") != "" {
		t.Fatal("failure or cooldown incorrectly marked complete")
	}
	w.refreshCosts(t.Context(), now.Add(31*time.Minute))
	w.refreshCosts(t.Context(), now.Add(50*time.Minute))
	for day, n := range cli.calls {
		if day == cli.failDay && n != 2 || day != cli.failDay && n != 1 {
			t.Fatalf("retried wrong days: %v", cli.calls)
		}
	}
	if got := st.GetSetting(key, ""); got != fmt.Sprint(now.Add(31*time.Minute).Unix()) {
		t.Fatalf("incorrect success time %s", got)
	}
}

func TestEgressSummaryOnlyExposesVerifiedFamilies(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{"{}", "缺少规则回执，请在云端核对"},
		{`{"egress":{"marker":"secret","ipv4":"sgr-1","dual":true}}`, "IPv4 已核验 · IPv6 待复核"},
		{`{"egress":{"marker":"secret","ipv4":"sgr-1","ipv6":"sgr-2","dual":true}}`, "IPv4 已核验 · IPv6 已核验"},
		{`{"egress":{"marker":"secret","ipv4":"sgr-1"}}`, "IPv4 已核验 · 未检测到 IPv6"},
	} {
		a := app.Account{SoftBreakerState: "sg_pending", SoftBreakerMeta: tc.raw}
		if got := EgressSummary(a); got != tc.want {
			t.Fatalf("got %s, expected %s", got, tc.want)
		}
	}
}

func TestStockRequiresExactResourceDetail(t *testing.T) {
	zone := map[string]any{"Status": "Available", "StatusCategory": "WithStock"}
	assert := func(stock, known bool) {
		t.Helper()
		if got, ok := instanceTypeStock(zone, "ecs.test"); got != stock || ok != known {
			t.Fatalf("stock=%v known=%v, expected %v %v", got, ok, stock, known)
		}
	}
	assert(false, false)
	item := map[string]any{"Value": "ecs.other", "Status": "Available", "StatusCategory": "WithStock"}
	resource := map[string]any{"Type": "InstanceType", "SupportedResources": map[string]any{"SupportedResource": []any{item}}}
	zone["AvailableResources"] = map[string]any{"AvailableResource": []any{resource}}
	assert(false, false)
	item["Value"] = "ecs.test"
	item["StatusCategory"] = "ClosedWithStock"
	assert(true, true)
	item["Status"] = "SoldOut"
	assert(false, true)
	item["Status"] = "Available"
	item["StatusCategory"] = "WithoutStock"
	assert(false, true)
	item["StatusCategory"] = "WithStock"
	resource["Type"] = "SystemDisk"
	assert(false, false)
	zone["Status"] = "SoldOut"
	assert(false, true)
}
