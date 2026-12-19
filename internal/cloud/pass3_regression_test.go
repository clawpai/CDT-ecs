package cloud

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestCMSUsesRegionalEndpointsAndFallback(t *testing.T) {
	// 1. NewRPCService initializes CMS with regional endpoint when region is valid,
	// and falls back to global metrics.aliyuncs.com only when region is empty or invalid.
	hk := NewRPCService("ak", "sk", "cn-hongkong")
	if hk.Region != "cn-hongkong" || hk.CMS.Endpoint != "https://metrics.cn-hongkong.aliyuncs.com/" {
		t.Fatalf("expected regional CMS endpoint for cn-hongkong, got region=%q endpoint=%q", hk.Region, hk.CMS.Endpoint)
	}
	empty := NewRPCService("ak", "sk", "")
	if empty.CMS.Endpoint != "https://metrics.aliyuncs.com/" {
		t.Fatalf("expected global CMS fallback for empty region, got %q", empty.CMS.Endpoint)
	}
	invalid := NewRPCService("ak", "sk", "evil.example/?x=")
	if invalid.CMS.Endpoint != "https://metrics.aliyuncs.com/" {
		t.Fatalf("expected global CMS fallback for invalid region, got %q", invalid.CMS.Endpoint)
	}

	// 2. Traffic query methods and TestAccount route to metrics.<region>.aliyuncs.com.
	var mu sync.Mutex
	var hosts []string
	recordHost := func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		hosts = append(hosts, r.URL.Host)
		mu.Unlock()
		return jsonResponse(200, map[string]any{
			"Code":       "200",
			"Datapoints": `[{"timestamp":2000,"Average":8}]`,
		}), nil
	}

	svc := NewRPCService("ak", "sk", "ap-southeast-1")
	svc.CMS.HTTPClient = &http.Client{Transport: roundTripFunc(recordHost)}

	if _, _, _, _, err := svc.GetOutboundTrafficDelta(context.Background(), "cn-shanghai", "i-1", "", 1000, 3000); err != nil {
		t.Fatalf("GetOutboundTrafficDelta failed: %v", err)
	}
	if _, _, err := svc.GetInstanceMonthlyTraffic(context.Background(), "cn-beijing", "i-1", "", 1000, 3000); err != nil {
		t.Fatalf("GetInstanceMonthlyTraffic failed: %v", err)
	}
	if _, _, err := svc.GetInstanceDailyTraffic(context.Background(), "us-west-1", "i-1", "", 1000, 3000); err != nil {
		t.Fatalf("GetInstanceDailyTraffic failed: %v", err)
	}
	// CurrentMonthTraffic does not accept a region argument and must route through s.cmsClient(s.Region).
	if _, _, _, err := svc.CurrentMonthTraffic(context.Background(), "i-1", "", 1000, 3000); err != nil {
		t.Fatalf("CurrentMonthTraffic failed: %v", err)
	}

	wantHosts := []string{
		"metrics.cn-shanghai.aliyuncs.com",
		"metrics.cn-beijing.aliyuncs.com",
		"metrics.us-west-1.aliyuncs.com",
		"metrics.ap-southeast-1.aliyuncs.com",
	}
	mu.Lock()
	gotHosts := append([]string(nil), hosts...)
	mu.Unlock()
	if len(gotHosts) != len(wantHosts) {
		t.Fatalf("unexpected CMS call count: got %v, want %v", gotHosts, wantHosts)
	}
	for i := range wantHosts {
		if gotHosts[i] != wantHosts[i] {
			t.Errorf("call %d host=%q, want %q", i, gotHosts[i], wantHosts[i])
		}
	}

	// 3. TestAccount must route DescribeMetricList via s.cmsClient(region) for the tested region.
	var cmsTestHost string
	testSvc := permissionService(func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Get("Action") == "DescribeMetricList" {
			cmsTestHost = r.URL.Host
		}
		if r.URL.Query().Get("Action") == "DescribeRegions" {
			return permissionResponse(200, map[string]any{"Regions": map[string]any{"Region": []any{map[string]any{"RegionId": "ap-southeast-1"}}}})
		}
		return defaultPermissionResponse(t, r, false)
	})
	testSvc.TestAccount(context.Background(), "ap-southeast-1", "international")
	if cmsTestHost != "metrics.ap-southeast-1.aliyuncs.com" {
		t.Fatalf("TestAccount used CMS host %q, want metrics.ap-southeast-1.aliyuncs.com", cmsTestHost)
	}
}

func TestCMSMetricPointsEmptyStringReturnsNoDataAndFallsThrough(t *testing.T) {
	// Direct metricPoints check for empty and whitespace strings.
	for _, raw := range []string{"", "   ", "\n\t"} {
		pts, err := metricPoints(raw)
		if err != nil || len(pts) != 0 {
			t.Fatalf("metricPoints(%q) = (%v, %v), want empty slice and nil error", raw, pts, err)
		}
	}

	// trafficWindow with Datapoints: "" must return ErrMetricNoData (not JSON EOF error).
	svc := NewRPCService("ak", "sk", "cn-hongkong")
	svc.CMS.HTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return jsonResponse(200, map[string]any{"Code": "200", "Datapoints": ""}), nil
	})}
	_, _, _, _, err := svc.GetOutboundTrafficDelta(context.Background(), "cn-hongkong", "i-1", "203.0.113.5", 1000, 5000)
	if !IsMetricNoDataError(err) {
		t.Fatalf("expected ErrMetricNoData for empty Datapoints string, got %v", err)
	}

	// CurrentMonthTraffic must fall through from Period=3600 (Datapoints: "") to Period=60.
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.FixedZone("CST", 8*3600)).UnixMilli()
	end := time.Date(2026, 12, 18, 19, 48, 0, 0, time.FixedZone("CST", 8*3600)).UnixMilli()
	hourlyCalls, minuteCalls := 0, 0
	svcFallthrough := NewRPCService("ak", "sk", "cn-hongkong")
	svcFallthrough.CMS.HTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "metrics.cn-hongkong.aliyuncs.com" {
			t.Errorf("expected regional CMS host, got %q", r.URL.Host)
		}
		if r.URL.Query().Get("Period") == "3600" {
			hourlyCalls++
			return jsonResponse(200, map[string]any{"Code": "200", "Datapoints": ""}), nil
		}
		minuteCalls++
		return jsonResponse(200, map[string]any{
			"Code": "200",
			"Datapoints": []map[string]any{
				{"timestamp": end - 60000, "Average": 8000},
				{"timestamp": end, "Average": 8000},
			},
		}), nil
	})}
	total, last, n, err := svcFallthrough.CurrentMonthTraffic(context.Background(), "i-new", "203.0.113.3", start, end)
	if err != nil || hourlyCalls == 0 || minuteCalls == 0 || n != 2 || last != end || total != 120000 {
		t.Fatalf("expected fallthrough on empty Datapoints string: total=%g last=%d n=%d hourly=%d minute=%d err=%v", total, last, n, hourlyCalls, minuteCalls, err)
	}
}

func TestPrepareNetworkForPortIPv6AndWildcardCIDRs(t *testing.T) {
	prevInterval := networkRetryInterval
	networkRetryInterval = time.Millisecond
	defer func() { networkRetryInterval = prevInterval }()

	cases := []struct {
		name         string
		clientCIDR   string
		wantAuthCall bool
		wantV4Param  string
		wantV6Param  string
	}{
		{
			name:         "ipv6 host cidr uses Ipv6SourceCidrIp",
			clientCIDR:   "2001:db8::1/128",
			wantAuthCall: true,
			wantV6Param:  "2001:db8::1/128",
		},
		{
			name:         "ipv4 host cidr uses SourceCidrIp",
			clientCIDR:   "203.0.113.10/32",
			wantAuthCall: true,
			wantV4Param:  "203.0.113.10/32",
		},
		{
			name:         "ipv4 wildcard skips AuthorizeSecurityGroup",
			clientCIDR:   "0.0.0.0/0",
			wantAuthCall: false,
		},
		{
			name:         "ipv6 wildcard skips AuthorizeSecurityGroup",
			clientCIDR:   "::/0",
			wantAuthCall: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			authCalled := false
			var gotV4, gotV6 string

			vpcRT := roundTripFunc(func(r *http.Request) (*http.Response, error) {
				switch r.URL.Query().Get("Action") {
				case "CreateVpc":
					return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"VpcId":"vpc-1"}`))}, nil
				case "DescribeVpcs":
					return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"Vpcs":{"Vpc":[{"VpcId":"vpc-1","Status":"Available"}]}}`))}, nil
				case "CreateVSwitch":
					return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"VSwitchId":"vsw-1"}`))}, nil
				case "DescribeVSwitches":
					return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"VSwitches":{"VSwitch":[{"VSwitchId":"vsw-1","Status":"Available"}]}}`))}, nil
				default:
					t.Fatalf("unexpected VPC action: %s", r.URL.Query().Get("Action"))
					return nil, nil
				}
			})
			ecsRT := roundTripFunc(func(r *http.Request) (*http.Response, error) {
				q := r.URL.Query()
				switch q.Get("Action") {
				case "CreateSecurityGroup":
					return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"SecurityGroupId":"sg-1"}`))}, nil
				case "AuthorizeSecurityGroup":
					authCalled = true
					gotV4 = q.Get("SourceCidrIp")
					gotV6 = q.Get("Ipv6SourceCidrIp")
					return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"RequestId":"ok"}`))}, nil
				default:
					t.Fatalf("unexpected ECS action: %s", q.Get("Action"))
					return nil, nil
				}
			})

			svc := NewRPCService("ak", "sk", "cn-hongkong")
			svc.VPC.HTTPClient = &http.Client{Transport: vpcRT}
			svc.ECS.HTTPClient = &http.Client{Transport: ecsRT}

			_, _, _, err := svc.PrepareNetworkForPort(context.Background(), "cn-hongkong", "192.168.0.0/16", "cn-hongkong-b", tc.clientCIDR, 2222)
			if err != nil {
				t.Fatalf("PrepareNetworkForPort failed: %v", err)
			}
			if authCalled != tc.wantAuthCall {
				t.Fatalf("AuthorizeSecurityGroup called=%v, want %v", authCalled, tc.wantAuthCall)
			}
			if gotV4 != tc.wantV4Param || gotV6 != tc.wantV6Param {
				t.Fatalf("got SourceCidrIp=%q Ipv6SourceCidrIp=%q, want (%q, %q)", gotV4, gotV6, tc.wantV4Param, tc.wantV6Param)
			}
		})
	}
}

func TestAccountUncheckedStartStopDoesNotFailSuccessButDenialsDo(t *testing.T) {
	// 1. All instances Running: StartInstance DryRun returns IncorrectInstanceStatus (unchecked) -> Success MUST be true.
	t.Run("all running instances", func(t *testing.T) {
		s := permissionService(func(r *http.Request) (*http.Response, error) {
			if r.URL.Query().Get("Action") == "StartInstance" {
				return permissionResponse(403, map[string]any{"Code": "IncorrectInstanceStatus", "Message": "already running"})
			}
			return defaultPermissionResponse(t, r, true)
		})
		res := s.TestAccount(context.Background(), "cn-hongkong", "china")
		checks := permissionChecksByID(res)
		if checks["ecs_start"].Status != "unchecked" || checks["ecs_stop"].Status != "ok" {
			t.Fatalf("unexpected start/stop statuses: start=%+v stop=%+v", checks["ecs_start"], checks["ecs_stop"])
		}
		if !res.Success {
			t.Fatalf("expected Success=true when ecs_start is unchecked due to all Running instances: %+v", res)
		}
	})

	// 2. All instances Stopped: StopInstance DryRun returns IncorrectInstanceStatus (unchecked) -> Success MUST be true.
	t.Run("all stopped instances", func(t *testing.T) {
		s := permissionService(func(r *http.Request) (*http.Response, error) {
			switch r.URL.Query().Get("Action") {
			case "DescribeInstances":
				return permissionResponse(200, map[string]any{
					"TotalCount": 1,
					"Instances":  map[string]any{"Instance": []any{map[string]any{"InstanceId": "i-stopped", "Status": "Stopped"}}},
				})
			case "StopInstance":
				return permissionResponse(403, map[string]any{"Code": "IncorrectInstanceStatus", "Message": "already stopped"})
			}
			return defaultPermissionResponse(t, r, true)
		})
		res := s.TestAccount(context.Background(), "cn-hongkong", "china")
		checks := permissionChecksByID(res)
		if checks["ecs_stop"].Status != "unchecked" || checks["ecs_start"].Status != "ok" {
			t.Fatalf("unexpected start/stop statuses: start=%+v stop=%+v", checks["ecs_start"], checks["ecs_stop"])
		}
		if !res.Success {
			t.Fatalf("expected Success=true when ecs_stop is unchecked due to all Stopped instances: %+v", res)
		}
	})

	// 3. Zero instances in region: ecs_start and ecs_stop both unchecked, all read checks ok -> Success MUST be true.
	t.Run("zero instances in region", func(t *testing.T) {
		s := permissionService(func(r *http.Request) (*http.Response, error) {
			return defaultPermissionResponse(t, r, false)
		})
		res := s.TestAccount(context.Background(), "cn-hongkong", "china")
		checks := permissionChecksByID(res)
		if checks["ecs_start"].Status != "unchecked" || checks["ecs_stop"].Status != "unchecked" {
			t.Fatalf("expected unchecked start/stop on 0 instances: start=%+v stop=%+v", checks["ecs_start"], checks["ecs_stop"])
		}
		if !res.Success {
			t.Fatalf("expected Success=true for 0-instance account with all read permissions ok: %+v", res)
		}
	})

	// 4. RAM denial on StartInstance or StopInstance MUST still return Success=false.
	for _, action := range []string{"StartInstance", "StopInstance"} {
		t.Run("ram denial on "+action, func(t *testing.T) {
			s := permissionService(func(r *http.Request) (*http.Response, error) {
				if r.URL.Query().Get("Action") == action {
					return permissionResponse(403, map[string]any{"Code": "Forbidden.RAM", "Message": "not authorized"})
				}
				return defaultPermissionResponse(t, r, true)
			})
			res := s.TestAccount(context.Background(), "cn-hongkong", "china")
			if res.Success || res.Status != "missing" {
				t.Fatalf("expected Success=false and Status=missing on %s Forbidden.RAM, got %+v", action, res)
			}
		})
	}

	// 5. Real unavailability error on StartInstance/StopInstance MUST still return Success=false.
	t.Run("unavailable error on StopInstance", func(t *testing.T) {
		s := permissionService(func(r *http.Request) (*http.Response, error) {
			if r.URL.Query().Get("Action") == "StopInstance" {
				return permissionResponse(500, map[string]any{"Code": "InternalError", "Message": "backend failed"})
			}
			return defaultPermissionResponse(t, r, true)
		})
		res := s.TestAccount(context.Background(), "cn-hongkong", "china")
		if res.Success {
			t.Fatalf("expected Success=false when StopInstance is unavailable: %+v", res)
		}
	})

	// 6. Required read check returning non-ok (even unchecked) MUST still fail Success.
	t.Run("required read check non-ok still fails", func(t *testing.T) {
		s := permissionService(func(r *http.Request) (*http.Response, error) {
			if r.URL.Query().Get("Action") == "DescribeMetricList" {
				return permissionResponse(400, map[string]any{"Code": "InvalidParameter", "Message": "bad metric"})
			}
			return defaultPermissionResponse(t, r, true)
		})
		res := s.TestAccount(context.Background(), "cn-hongkong", "china")
		if permissionChecksByID(res)["cms"].Status != "unchecked" {
			t.Fatalf("expected cms status=unchecked, got %+v", permissionChecksByID(res)["cms"])
		}
		if res.Success {
			t.Fatalf("expected Success=false when required read check cms is not ok: %+v", res)
		}
	})
}
