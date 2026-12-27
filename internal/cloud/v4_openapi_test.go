package cloud

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func parseRPCRequestParams(r *http.Request) url.Values {
	_ = r.ParseForm()
	if r.Method == http.MethodPost {
		return r.PostForm
	}
	return r.URL.Query()
}

func TestV4DualStackIPv6AndInternetChargeType(t *testing.T) {
	var sawListAttr, sawSingleAttr atomic.Bool

	svc, closeFn := newMockRPCService(t, func(w http.ResponseWriter, r *http.Request) {
		params := parseRPCRequestParams(r)
		w.Header().Set("Content-Type", "application/json")
		if params.Get("Action") != "DescribeInstances" {
			w.WriteHeader(400)
			_ = json.NewEncoder(w).Encode(map[string]any{"Code": "UnsupportedAction"})
			return
		}
		if params.Get("AdditionalAttributes.1") == "NETWORK_PRIMARY_ENI_IP" {
			if params.Get("InstanceIds") != "" {
				sawSingleAttr.Store(true)
			} else {
				sawListAttr.Store(true)
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"TotalCount": 3,
			"Instances": map[string]any{
				"Instance": []any{
					map[string]any{
						"InstanceId":              "i-primary-v6",
						"InstanceName":            "dual-stack-primary",
						"Status":                  "Running",
						"InternetChargeType":      "PayByTraffic",
						"InternetMaxBandwidthOut": 100,
						"PublicIpAddress":         map[string]any{"IpAddress": []any{"47.100.1.1"}},
						"NetworkInterfaces": map[string]any{
							"NetworkInterface": []any{
								map[string]any{
									"Type": "Primary",
									"Ipv6Sets": map[string]any{
										"Ipv6Set": []any{
											map[string]any{"Ipv6Address": "fe80::1", "Primary": true},
											map[string]any{"Ipv6Address": "2408:4001:100::2", "Primary": false},
											map[string]any{"Ipv6Address": "2408:4001:0100:0000:0000:0000:0000:0001", "Primary": true},
										},
									},
								},
							},
						},
					},
					map[string]any{
						"InstanceId":              "i-fallback-v6",
						"InstanceName":            "dual-stack-fallback",
						"Status":                  "Running",
						"InternetChargeType":      "PayByBandwidth",
						"InternetMaxBandwidthOut": 10,
						"NetworkInterfaces": map[string]any{
							"NetworkInterface": []any{
								map[string]any{
									"Type": "Secondary",
									"Ipv6Sets": map[string]any{
										"Ipv6Set": []any{
											map[string]any{"Ipv6Address": "2408:4001:200::99"},
										},
									},
								},
								map[string]any{
									"Type": "Primary",
									"Ipv6Sets": map[string]any{
										"Ipv6Set": []any{
											map[string]any{"Ipv6Address": "::1"},
											map[string]any{"Ipv6Address": "fe80::abcd"},
											map[string]any{"Ipv6Address": "fd00::1234"},
											map[string]any{"Ipv6Address": "::ffff:1.2.3.4"},
											map[string]any{"Ipv6Address": "2408:4001:200::10"},
										},
									},
								},
							},
						},
					},
					map[string]any{
						"InstanceId":         "i-eip-charge",
						"Status":             "Running",
						"InternetChargeType": "",
						"EipAddress": map[string]any{
							"AllocationId":       "eip-123",
							"IpAddress":          "8.210.1.2",
							"InternetChargeType": "PayByTraffic",
						},
					},
				},
			},
		})
	})
	defer closeFn()

	ctx := context.Background()
	list, err := svc.DescribeInstances(ctx, "ap-southeast-1")
	if err != nil {
		t.Fatalf("DescribeInstances failed: %v", err)
	}
	if !sawListAttr.Load() {
		t.Fatal("DescribeInstances did not send AdditionalAttributes.1=NETWORK_PRIMARY_ENI_IP")
	}
	if len(list) != 3 {
		t.Fatalf("expected 3 instances, got %d", len(list))
	}
	if list[0].PublicIPv6 != "2408:4001:100::1" || list[0].InternetChargeType != "PayByTraffic" {
		t.Fatalf("unexpected primary v6 / charge: %+v", list[0])
	}
	if list[1].PublicIPv6 != "2408:4001:200::10" || list[1].InternetChargeType != "PayByBandwidth" {
		t.Fatalf("unexpected fallback v6 / charge: %+v", list[1])
	}
	if list[2].PublicIPv6 != "" || list[2].InternetChargeType != "PayByTraffic" {
		t.Fatalf("unexpected EIP charge fallback: %+v", list[2])
	}

	single, err := svc.DescribeInstance(ctx, "ap-southeast-1", "i-primary-v6")
	if err != nil {
		t.Fatalf("DescribeInstance failed: %v", err)
	}
	if !sawSingleAttr.Load() {
		t.Fatal("DescribeInstance did not send AdditionalAttributes.1=NETWORK_PRIMARY_ENI_IP")
	}
	if single.PublicIPv6 != "2408:4001:100::1" || single.InternetChargeType != "PayByTraffic" {
		t.Fatalf("unexpected single instance v6 / charge: %+v", single)
	}
}

func TestV4CDTStatusOpenAndTrafficBreakdown(t *testing.T) {
	cbDenied := false
	emptyTraffic := false

	svc, closeFn := newMockRPCService(t, func(w http.ResponseWriter, r *http.Request) {
		params := parseRPCRequestParams(r)
		w.Header().Set("Content-Type", "application/json")
		switch params.Get("Action") {
		case "GetCdtServiceStatus":
			_ = json.NewEncoder(w).Encode(map[string]any{"RequestId": "r-cdt-1", "Enabled": true})
		case "GetCdtCbServiceStatus":
			if cbDenied {
				w.WriteHeader(403)
				_ = json.NewEncoder(w).Encode(map[string]any{"Code": "Forbidden.RAM", "Message": "no cb perm"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"RequestId": "r-cb-1", "Enabled": true})
		case "OpenCdtService":
			// Official OpenCdtService returns OrderId as an int64 JSON number.
			_ = json.NewEncoder(w).Encode(map[string]any{"RequestId": "r-open-1", "OrderId": int64(234567890123456)})
		case "ListCdtInternetTraffic":
			if emptyTraffic {
				_ = json.NewEncoder(w).Encode(map[string]any{"RequestId": "r-empty", "TrafficDetails": []any{}})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"RequestId": "r-brk",
				"TrafficDetails": []any{
					map[string]any{
						"BusinessRegionId": "cn-shanghai",
						"Traffic":          5 * bytesPerGiB,
						"ProductTrafficDetails": []any{
							map[string]any{"Product": "ecs", "Traffic": 3 * bytesPerGiB},
							map[string]any{"Product": "eip", "Traffic": 2 * bytesPerGiB},
						},
					},
					map[string]any{
						"BusinessRegionId": "cn-hongkong",
						"Traffic":          10 * bytesPerGiB,
						"ProductTrafficDetails": []any{
							map[string]any{"Product": "ecs", "Traffic": 10 * bytesPerGiB},
						},
					},
					map[string]any{
						"BusinessRegionId": "cn-hongkong",
						"Traffic":          2 * bytesPerGiB,
						"ProductTrafficDetails": []any{
							map[string]any{"Product": "eip", "Traffic": 2 * bytesPerGiB},
						},
					},
					map[string]any{
						"BusinessRegionId": "ap-southeast-1",
						"Traffic":          8 * bytesPerGiB,
					},
				},
			})
		default:
			w.WriteHeader(400)
			_ = json.NewEncoder(w).Encode(map[string]any{"Code": "UnsupportedAction"})
		}
	})
	defer closeFn()

	ctx := context.Background()
	st, err := svc.GetCDTServiceStatus(ctx)
	if err != nil {
		t.Fatalf("GetCDTServiceStatus failed: %v", err)
	}
	if !st.Enabled || !st.CrossBorderEnabled || !st.CrossBorderKnown || st.CheckedAt <= 0 {
		t.Fatalf("unexpected CDT status: %+v", st)
	}

	cbDenied = true
	st2, err := svc.GetCDTServiceStatus(ctx)
	if err != nil {
		t.Fatalf("GetCDTServiceStatus should ignore GetCdtCbServiceStatus error: %v", err)
	}
	if !st2.Enabled || st2.CrossBorderKnown || st2.CrossBorderEnabled {
		t.Fatalf("unexpected CDT status when Cb denied: %+v", st2)
	}

	orderID, err := svc.OpenCDTService(ctx)
	if err != nil || orderID != "234567890123456" {
		t.Fatalf("OpenCDTService = (%q, %v), want (234567890123456, nil)", orderID, err)
	}

	breakdown, err := svc.GetCDTTrafficBreakdown(ctx)
	if err != nil {
		t.Fatalf("GetCDTTrafficBreakdown failed: %v", err)
	}
	if len(breakdown) != 3 {
		t.Fatalf("expected 3 aggregated regions, got %d: %+v", len(breakdown), breakdown)
	}
	if breakdown[0].RegionID != "cn-hongkong" || breakdown[0].TrafficGB != 12 || !breakdown[0].Overseas || len(breakdown[0].Products) != 2 {
		t.Fatalf("unexpected top region breakdown: %+v", breakdown[0])
	}
	if breakdown[0].Products[0].Product != "ecs" || breakdown[0].Products[0].TrafficGB != 10 {
		t.Fatalf("unexpected product sort/values: %+v", breakdown[0].Products)
	}
	if breakdown[1].RegionID != "ap-southeast-1" || breakdown[1].TrafficGB != 8 || !breakdown[1].Overseas {
		t.Fatalf("unexpected 2nd region breakdown: %+v", breakdown[1])
	}
	if breakdown[2].RegionID != "cn-shanghai" || breakdown[2].TrafficGB != 5 || breakdown[2].Overseas {
		t.Fatalf("unexpected 3rd region breakdown: %+v", breakdown[2])
	}

	emptyTraffic = true
	emptyRes, err := svc.GetCDTTrafficBreakdown(ctx)
	if err != nil || emptyRes == nil || len(emptyRes) != 0 {
		t.Fatalf("expected empty non-nil slice for empty TrafficDetails, got (%#v, %v)", emptyRes, err)
	}
}

func TestV4SWASFullContractAndEndpointRouting(t *testing.T) {
	// 1. Verify default regional endpoint host and Version=2020-06-01 + invalid region rejection.
	var seenHost, seenVersion string
	prodSvc := permissionService(func(r *http.Request) (*http.Response, error) {
		seenHost = r.URL.Host
		seenVersion = r.URL.Query().Get("Version")
		return permissionResponse(200, map[string]any{
			"Regions": []any{map[string]any{"RegionId": "ap-southeast-1", "LocalName": "Singapore", "RegionEndpoint": "swas.ap-southeast-1.aliyuncs.com"}},
		})
	})
	regions, err := prodSvc.ListSWASRegions(context.Background(), "ap-southeast-1")
	if err != nil || len(regions) != 1 || regions[0].RegionID != "ap-southeast-1" {
		t.Fatalf("ListSWASRegions failed: %+v err=%v", regions, err)
	}
	if seenHost != "swas.ap-southeast-1.aliyuncs.com" || seenVersion != "2020-06-01" {
		t.Fatalf("unexpected SWAS host/version: host=%q version=%q", seenHost, seenVersion)
	}
	if _, err := prodSvc.SWAS("cn-hk.evil.com"); err == nil {
		t.Fatal("expected ValidateRegion to reject malformed SWAS region")
	}

	// 2. Full SWAS contract test using SWASEndpoint override.
	var trafficBatches []int
	var sawSingleRule, sawMultiRule, sawDeleteRule bool
	var sawStart, sawStop, sawReboot bool

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		params := parseRPCRequestParams(r)
		action := params.Get("Action")
		if params.Get("Version") != "2020-06-01" {
			t.Errorf("unexpected SWAS version %q for %s", params.Get("Version"), action)
		}
		w.Header().Set("Content-Type", "application/json")
		switch action {
		case "ListInstances":
			page := params.Get("PageNumber")
			if page == "1" {
				items := make([]any, 0, 100)
				for i := 0; i < 100; i++ {
					items = append(items, map[string]any{
						"InstanceId":      fmt.Sprintf("swas-%03d", i),
						"InstanceName":    fmt.Sprintf("node-%03d", i),
						"Status":          "Running",
						"RegionId":        "ap-southeast-1",
						"PublicIpAddress": "47.242.1.1",
						"InnerIpAddress":  "172.26.0.10",
						"PlanId":          "swas.s2.c2m2s50b4t08",
						"ChargeType":      "PrePaid",
						"ExpiredTime":     "2027-01-01T16:00:00Z",
						"CreationTime":    "2026-01-01T08:00:00Z",
						"ResourceSpec": map[string]any{
							"Cpu":       2,
							"Memory":    2.5,
							"DiskSize":  50,
							"Bandwidth": 30,
							"Flow":      1024,
						},
					})
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"TotalCount": 101, "Instances": items})
			} else {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"TotalCount": 101,
					"Instances": []any{
						map[string]any{"InstanceId": "swas-100", "InstanceName": "node-100", "Status": "Stopped", "RegionId": "ap-southeast-1"},
					},
				})
			}
		case "ListInstancesTrafficPackages":
			var ids []string
			if err := json.Unmarshal([]byte(params.Get("InstanceIds")), &ids); err != nil {
				t.Errorf("InstanceIds not valid JSON array: %q", params.Get("InstanceIds"))
			}
			trafficBatches = append(trafficBatches, len(ids))
			usages := make([]any, 0, len(ids))
			for _, id := range ids {
				usages = append(usages, map[string]any{
					"InstanceId":              id,
					"TrafficUsed":             256 * bytesPerGiB,
					"TrafficPackageTotal":     1024 * bytesPerGiB,
					"TrafficPackageRemaining": 768 * bytesPerGiB,
					"TrafficOverflow":         2 * bytesPerGiB,
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"InstanceTrafficPackageUsages": usages})
		case "StartInstance":
			sawStart = params.Get("InstanceId") == "swas-000"
			_ = json.NewEncoder(w).Encode(map[string]any{"RequestId": "r-start"})
		case "StopInstance":
			sawStop = params.Get("InstanceId") == "swas-000"
			_ = json.NewEncoder(w).Encode(map[string]any{"RequestId": "r-stop"})
		case "RebootInstance":
			sawReboot = params.Get("InstanceId") == "swas-000"
			_ = json.NewEncoder(w).Encode(map[string]any{"RequestId": "r-reboot"})
		case "ListFirewallRules":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"TotalCount": 1,
				"FirewallRules": []any{
					map[string]any{
						"RuleId":       "fw-rule-1",
						"RuleProtocol": "TCP",
						"Port":         "22/22",
						"SourceCidrIp": "0.0.0.0/0",
						"Policy":       "Accept",
						"Remark":       "SSH",
					},
				},
			})
		case "CreateFirewallRule":
			if params.Get("RuleProtocol") != "TCP" || params.Get("Port") != "443/443" || params.Get("Remark") != "HTTPS" {
				t.Errorf("unexpected CreateFirewallRule params: %v", params)
			}
			sawSingleRule = true
			_ = json.NewEncoder(w).Encode(map[string]any{"FirewallId": "fw-single-443"})
		case "CreateFirewallRules":
			var rules []map[string]string
			if err := json.Unmarshal([]byte(params.Get("FirewallRules")), &rules); err != nil || len(rules) != 1 {
				t.Errorf("unexpected CreateFirewallRules payload: %q", params.Get("FirewallRules"))
			} else if rules[0]["RuleProtocol"] != "ICMP" || rules[0]["Port"] != "-1/-1" || rules[0]["SourceCidrIp"] != "203.0.113.10/32" {
				t.Errorf("unexpected rule object: %+v", rules[0])
			}
			sawMultiRule = true
			_ = json.NewEncoder(w).Encode(map[string]any{"FirewallRuleIds": []any{"fw-cidr-icmp"}})
		case "DeleteFirewallRule":
			sawDeleteRule = params.Get("RuleId") == "fw-rule-1"
			_ = json.NewEncoder(w).Encode(map[string]any{"RequestId": "r-del"})
		default:
			w.WriteHeader(400)
			_ = json.NewEncoder(w).Encode(map[string]any{"Code": "UnsupportedAction", "Message": action})
		}
	}))
	defer ts.Close()

	svc := NewRPCService("LTAI5tSWAS", "SecretSWAS", "ap-southeast-1")
	svc.SWASEndpoint = ts.URL + "/"

	ctx := context.Background()
	insts, err := svc.ListSWASInstances(ctx, "ap-southeast-1")
	if err != nil || len(insts) != 101 {
		t.Fatalf("ListSWASInstances = (len=%d, err=%v), want 101", len(insts), err)
	}
	if insts[0].CPU != 2 || insts[0].MemoryGB != 2.5 || insts[0].DiskSizeGB != 50 || insts[0].BandwidthMbps != 30 || insts[0].FlowGB != 1024 {
		t.Fatalf("ResourceSpec not parsed cleanly: %+v", insts[0])
	}

	ids := make([]string, 0, 105)
	for i := 0; i < 105; i++ {
		ids = append(ids, fmt.Sprintf("swas-%03d", i))
	}
	pkgs, err := svc.ListSWASTrafficPackages(ctx, "ap-southeast-1", ids)
	if err != nil || len(pkgs) != 105 {
		t.Fatalf("ListSWASTrafficPackages = (len=%d, err=%v)", len(pkgs), err)
	}
	if len(trafficBatches) != 2 || trafficBatches[0] != 100 || trafficBatches[1] != 5 {
		t.Fatalf("expected batches [100 5], got %v", trafficBatches)
	}
	p0 := pkgs["swas-000"]
	if p0.TrafficUsedGB != 256 || p0.TrafficTotalGB != 1024 || p0.TrafficRemainingGB != 768 || p0.TrafficOverflowGB != 2 || p0.UsedPercent != 25.0 {
		t.Fatalf("unexpected Byte->GiB traffic conversion: %+v", p0)
	}

	if err := svc.StartSWASInstance(ctx, "ap-southeast-1", "swas-000"); err != nil || !sawStart {
		t.Fatalf("StartSWASInstance failed: %v", err)
	}
	if err := svc.StopSWASInstance(ctx, "ap-southeast-1", "swas-000"); err != nil || !sawStop {
		t.Fatalf("StopSWASInstance failed: %v", err)
	}
	if err := svc.RebootSWASInstance(ctx, "ap-southeast-1", "swas-000"); err != nil || !sawReboot {
		t.Fatalf("RebootSWASInstance failed: %v", err)
	}

	fwRules, err := svc.ListSWASFirewallRules(ctx, "ap-southeast-1", "swas-000")
	if err != nil || len(fwRules) != 1 || fwRules[0].RuleID != "fw-rule-1" {
		t.Fatalf("ListSWASFirewallRules failed: %+v err=%v", fwRules, err)
	}

	// Validation rejections
	if _, err := svc.CreateSWASFirewallRule(ctx, "ap-southeast-1", "swas-000", "GRE", "80", "", ""); err == nil {
		t.Fatal("expected invalid protocol GRE to fail")
	}
	if _, err := svc.CreateSWASFirewallRule(ctx, "ap-southeast-1", "swas-000", "TCP", "443/80", "", ""); err == nil {
		t.Fatal("expected inverted port range to fail")
	}
	if _, err := svc.CreateSWASFirewallRule(ctx, "ap-southeast-1", "swas-000", "TCP", "80", "not-a-cidr", ""); err == nil {
		t.Fatal("expected invalid CIDR to fail")
	}

	rid1, err := svc.CreateSWASFirewallRule(ctx, "ap-southeast-1", "swas-000", "tcp", "443", "", "HTTPS")
	if err != nil || rid1 != "fw-single-443" || !sawSingleRule {
		t.Fatalf("CreateSWASFirewallRule(no CIDR) failed: id=%q err=%v", rid1, err)
	}
	rid2, err := svc.CreateSWASFirewallRule(ctx, "ap-southeast-1", "swas-000", "icmp", "", "203.0.113.10/32", "ping")
	if err != nil || rid2 != "fw-cidr-icmp" || !sawMultiRule {
		t.Fatalf("CreateSWASFirewallRule(with CIDR) failed: id=%q err=%v", rid2, err)
	}
	if err := svc.DeleteSWASFirewallRule(ctx, "ap-southeast-1", "swas-000", "fw-rule-1"); err != nil || !sawDeleteRule {
		t.Fatalf("DeleteSWASFirewallRule failed: %v", err)
	}
}

func TestV4ECSLifecycleOpsKeyPairsAndImages(t *testing.T) {
	var sawImportPost atomic.Bool
	attachFail := false

	svc, closeFn := newMockRPCService(t, func(w http.ResponseWriter, r *http.Request) {
		params := parseRPCRequestParams(r)
		action := params.Get("Action")
		w.Header().Set("Content-Type", "application/json")
		switch action {
		case "ModifyInstanceSpec":
			if params.Get("InstanceId") != "i-spec-1" || params.Get("InstanceType") != "ecs.c7.large" || params.Get("InternetMaxBandwidthOut") != "" {
				t.Errorf("unexpected ModifyInstanceSpec params: %v", params)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"RequestId": "r-spec"})
		case "ResizeDisk":
			if params.Get("DiskId") != "d-1" || params.Get("NewSize") != "80" || params.Get("Type") != "online" {
				t.Errorf("unexpected ResizeDisk params: %v", params)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"RequestId": "r-rdisk", "OrderId": "ord-disk-88"})
		case "DescribeKeyPairs":
			page := params.Get("PageNumber")
			if params.Get("PageSize") != "50" {
				t.Errorf("expected DescribeKeyPairs PageSize=50, got %q", params.Get("PageSize"))
			}
			if page == "1" {
				items := make([]any, 0, 50)
				for i := 0; i < 50; i++ {
					items = append(items, map[string]any{
						"KeyPairName":        fmt.Sprintf("kp-%02d", i),
						"KeyPairFingerPrint": "aa:bb:cc",
						"ResourceGroupId":    "rg-1",
						"CreationTime":       "2026-01-01T00:00Z",
					})
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"TotalCount": 51, "KeyPairs": map[string]any{"KeyPair": items}})
			} else {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"TotalCount": 51,
					"KeyPairs": map[string]any{
						"KeyPair": []any{map[string]any{"KeyPairName": "kp-50", "KeyPairFingerPrint": "ff:ee"}},
					},
				})
			}
		case "CreateKeyPair":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"KeyPairName":        params.Get("KeyPairName"),
				"KeyPairFingerPrint": "11:22:33",
				"PrivateKeyBody":     "-----BEGIN RSA PRIVATE KEY-----\nTEST\n-----END RSA PRIVATE KEY-----",
			})
		case "ImportKeyPair":
			if r.Method == http.MethodPost && r.URL.Query().Get("PublicKeyBody") == "" {
				sawImportPost.Store(true)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"KeyPairName":        params.Get("KeyPairName"),
				"KeyPairFingerPrint": "44:55:66",
			})
		case "AttachKeyPair", "DetachKeyPair":
			var ids []string
			if err := json.Unmarshal([]byte(params.Get("InstanceIds")), &ids); err != nil || len(ids) != 2 {
				t.Errorf("expected JSON array InstanceIds with 2 IDs, got %q", params.Get("InstanceIds"))
			}
			if attachFail && action == "AttachKeyPair" {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"FailCount": 1,
					"Results": map[string]any{
						"Result": []any{
							map[string]any{"InstanceId": "i-1", "Success": "true", "Code": "200"},
							map[string]any{"InstanceId": "i-2", "Success": "false", "Code": "IncorrectInstanceStatus", "Message": "stopped required"},
						},
					},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"FailCount": 0, "TotalCount": 2})
		case "DescribeImages":
			if params.Get("ImageOwnerAlias") != "self" {
				t.Errorf("expected ImageOwnerAlias=self, got %q", params.Get("ImageOwnerAlias"))
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"TotalCount": 1,
				"Images": map[string]any{
					"Image": []any{
						map[string]any{
							"ImageId":      "m-custom-01",
							"ImageName":    "debian-base",
							"Description":  "golden image",
							"Status":       "Available",
							"Progress":     "100%",
							"Size":         20,
							"OSName":       "Debian 12",
							"Architecture": "x86_64",
							"CreationTime": "2026-06-01T12:00:00Z",
							"IsSelfShared": "true",
						},
					},
				},
			})
		case "CreateImage":
			if params.Get("InstanceId") != "i-img-1" && params.Get("SnapshotId") != "s-snap-1" {
				t.Errorf("unexpected CreateImage params: %v", params)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"ImageId": "m-created-01"})
		case "CopyImage":
			if params.Get("DestinationRegionId") != "cn-hongkong" || params.Get("DestinationImageName") != "hk-copy" {
				t.Errorf("unexpected CopyImage params: %v", params)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"ImageId": "m-copied-hk"})
		case "DeleteImage":
			if params.Get("ImageId") != "m-custom-01" || params.Get("Force") != "true" {
				t.Errorf("unexpected DeleteImage params: %v", params)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"RequestId": "r-del-img"})
		default:
			w.WriteHeader(400)
			_ = json.NewEncoder(w).Encode(map[string]any{"Code": "UnsupportedAction", "Message": action})
		}
	})
	defer closeFn()

	ctx := context.Background()

	// ModifyInstanceSpec
	if err := svc.ModifyInstanceSpec(ctx, "ap-southeast-1", "i-spec-1", "", 0); err == nil {
		t.Fatal("expected ModifyInstanceSpec to reject empty spec and 0 bandwidth")
	}
	if err := svc.ModifyInstanceSpec(ctx, "ap-southeast-1", "i-spec-1", "ecs.c7.large", 50); err == nil {
		t.Fatal("combined configuration accepted")
	}
	if err := svc.ModifyInstanceSpec(ctx, "ap-southeast-1", "i-spec-1", "ecs.c7.large", 0); err != nil {
		t.Fatalf("ModifyInstanceSpec failed: %v", err)
	}

	// ResizeDisk
	if _, err := svc.ResizeDisk(ctx, "ap-southeast-1", "d-1", 0, "online"); err == nil {
		t.Fatal("expected ResizeDisk < 1 GiB to fail")
	}
	if _, err := svc.ResizeDisk(ctx, "ap-southeast-1", "d-1", 65537, "online"); err == nil {
		t.Fatal("expected ResizeDisk > 65536 GiB to fail")
	}
	if _, err := svc.ResizeDisk(ctx, "ap-southeast-1", "d-1", 80, "hot"); err == nil {
		t.Fatal("expected invalid resizeType to fail")
	}
	ordID, err := svc.ResizeDisk(ctx, "ap-southeast-1", "d-1", 80, "online")
	if err != nil || ordID != "ord-disk-88" {
		t.Fatalf("ResizeDisk = (%q, %v), want ord-disk-88", ordID, err)
	}

	// KeyPairs
	kps, err := svc.DescribeKeyPairs(ctx, "ap-southeast-1")
	if err != nil || len(kps) != 51 || kps[50].Name != "kp-50" {
		t.Fatalf("DescribeKeyPairs failed: len=%d err=%v", len(kps), err)
	}
	createdKP, privKey, err := svc.CreateKeyPair(ctx, "ap-southeast-1", "my-key")
	if err != nil || createdKP.Name != "my-key" || createdKP.Fingerprint != "11:22:33" || !strings.Contains(privKey, "PRIVATE KEY") {
		t.Fatalf("CreateKeyPair failed: kp=%+v err=%v", createdKP, err)
	}
	importedKP, err := svc.ImportKeyPair(ctx, "ap-southeast-1", "imported-key", "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAITest user@host")
	if err != nil || importedKP.Fingerprint != "44:55:66" || !sawImportPost.Load() {
		t.Fatalf("ImportKeyPair failed: kp=%+v post=%v err=%v", importedKP, sawImportPost.Load(), err)
	}
	if err := svc.AttachKeyPair(ctx, "ap-southeast-1", "my-key", []string{"i-1", "i-2"}); err != nil {
		t.Fatalf("AttachKeyPair failed: %v", err)
	}
	attachFail = true
	if err := svc.AttachKeyPair(ctx, "ap-southeast-1", "my-key", []string{"i-1", "i-2"}); err == nil {
		t.Fatal("expected AttachKeyPair FailCount>0 to return error")
	}
	if err := svc.DetachKeyPair(ctx, "ap-southeast-1", "my-key", []string{"i-1", "i-2"}); err != nil {
		t.Fatalf("DetachKeyPair failed: %v", err)
	}

	// Images
	imgs, err := svc.DescribeSelfImages(ctx, "ap-southeast-1")
	if err != nil || len(imgs) != 1 || imgs[0].ImageID != "m-custom-01" || !imgs[0].IsSelfShared || imgs[0].SizeGiB != 20 {
		t.Fatalf("DescribeSelfImages failed: %+v err=%v", imgs, err)
	}
	if _, err := svc.CreateImage(ctx, "ap-southeast-1", "", "", "bad", ""); err == nil {
		t.Fatal("expected CreateImage without instanceID or snapshotID to fail")
	}
	imgID, err := svc.CreateImage(ctx, "ap-southeast-1", "i-img-1", "", "golden-v1", "test")
	if err != nil || imgID != "m-created-01" {
		t.Fatalf("CreateImage failed: %q err=%v", imgID, err)
	}
	copiedID, err := svc.CopyImage(ctx, "ap-southeast-1", "m-created-01", "cn-hongkong", "hk-copy")
	if err != nil || copiedID != "m-copied-hk" {
		t.Fatalf("CopyImage failed: %q err=%v", copiedID, err)
	}
	if _, err := svc.CopyImage(ctx, "ap-southeast-1", "m-created-01", "bad.region!", "hk-copy"); err == nil {
		t.Fatal("expected CopyImage invalid destRegion to fail")
	}
	if err := svc.DeleteImage(ctx, "ap-southeast-1", "m-custom-01", true); err != nil {
		t.Fatalf("DeleteImage failed: %v", err)
	}
}

func TestV4RAMAccessKeysAndPolicyDocument(t *testing.T) {
	oldDate := time.Now().UTC().Add(-200 * 24 * time.Hour).Format(time.RFC3339)
	newDate := time.Now().UTC().Add(-15 * 24 * time.Hour).Format(time.RFC3339)

	var seenHost, seenVersion string
	var seenUserParams []string
	svc := permissionService(func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		seenHost = r.URL.Host
		seenVersion = q.Get("Version")
		seenUserParams = append(seenUserParams, q.Get("UserName"))
		return permissionResponse(200, map[string]any{
			"AccessKeys": map[string]any{
				"AccessKey": []any{
					map[string]any{"AccessKeyId": "LTAI-OLD", "Status": "Active", "CreateDate": oldDate},
					map[string]any{"AccessKeyId": "LTAI-NEW", "Status": "Active", "CreateDate": newDate},
				},
			},
		})
	})

	keys, err := svc.ListRAMAccessKeys(context.Background(), "")
	if err != nil || len(keys) != 2 {
		t.Fatalf("ListRAMAccessKeys failed: %+v err=%v", keys, err)
	}
	if seenHost != "ram.aliyuncs.com" || seenVersion != "2015-05-01" {
		t.Fatalf("unexpected RAM host/version: host=%q version=%q", seenHost, seenVersion)
	}
	if keys[0].AccessKeyID != "LTAI-OLD" || keys[0].AgeDays < 199 || !keys[0].OldWarning {
		t.Fatalf("expected old key warning: %+v", keys[0])
	}
	if keys[1].AccessKeyID != "LTAI-NEW" || keys[1].AgeDays >= 180 || keys[1].OldWarning {
		t.Fatalf("expected new key without warning: %+v", keys[1])
	}
	if _, err := svc.ListRAMAccessKeys(context.Background(), "ecs-bot"); err != nil {
		t.Fatalf("ListRAMAccessKeys(userName) failed: %v", err)
	}
	if len(seenUserParams) != 2 || seenUserParams[0] != "" || seenUserParams[1] != "ecs-bot" {
		t.Fatalf("unexpected UserName params: %#v", seenUserParams)
	}

	// Policy document: empty defaults to readonly.
	def, err := BuildRAMPolicyDocument(nil, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	rawDefault, modsDefault := def.PolicyJSON, def.Modules
	if len(modsDefault) != 1 || modsDefault[0] != "readonly" {
		t.Fatalf("expected default [readonly], got %v", modsDefault)
	}
	var parsedDefault map[string]any
	if err := json.Unmarshal([]byte(rawDefault), &parsedDefault); err != nil {
		t.Fatalf("invalid default RAM policy JSON: %v", err)
	}
	if parsedDefault["Version"] != "1" {
		t.Fatalf("expected Version=1, got %v", parsedDefault["Version"])
	}

	// Policy document: all modules + dedupe + accountUID/regions scoping.
	allMods := []string{"readonly"}
	for _, m := range ramModules {
		allMods = append(allMods, m.ID)
	}
	scoped, err := BuildRAMPolicyDocument(allMods, "1234567890123456", []string{"cn-hongkong", "ap-southeast-1", "cn-hongkong"})
	if err != nil {
		t.Fatal(err)
	}
	rawScoped := scoped.PolicyJSON
	if len(scoped.Modules) != len(ramModules) {
		t.Fatalf("modules = %v", scoped.Modules)
	}
	if len(rawScoped) > 6144 {
		t.Fatalf("policy JSON exceeds Alibaba Cloud 6144-byte custom policy limit: %d bytes", len(rawScoped))
	}
	var doc struct {
		Version   string `json:"Version"`
		Statement []struct {
			Effect   string   `json:"Effect"`
			Action   []string `json:"Action"`
			Resource any      `json:"Resource"`
		} `json:"Statement"`
	}
	if err := json.Unmarshal([]byte(rawScoped), &doc); err != nil {
		t.Fatalf("invalid scoped RAM policy JSON: %v", err)
	}
	if doc.Version != "1" || len(doc.Statement) != 7 {
		t.Fatalf("expected regional, cross-service, account and global statements, got %d: %s", len(doc.Statement), rawScoped)
	}
	seenActions := map[string]bool{}
	for _, stmt := range doc.Statement {
		if stmt.Effect != "Allow" {
			t.Fatalf("unexpected Effect %q", stmt.Effect)
		}
		for _, act := range stmt.Action {
			if seenActions[act] {
				t.Fatalf("duplicate action %q in RAM policy", act)
			}
			seenActions[act] = true
		}
	}
	for _, mustContain := range []string{
		"ecs:DescribeInstances",
		"cms:QueryMetricLast",
		"cdt:GetCdtServiceStatus",
		"cdt:GetCdtCbServiceStatus",
		"cdt:OpenCdtService",
		"bss:DescribeCoupons",
		"bss:DescribeAcccount",
		"bss:DescribeBillList",
		"vpc:AllocateEipAddress",
		"ecs:ResizeDisk",
		"ecs:CreateKeyPair",
		"ecs:CopyImage",
		"ecs:AuthorizeSecurityGroup",
		"swas-open:ListInstancesTrafficPackages",
		"swas-open:CreateFirewallRules",
		"alidns:UpdateDomainRecord",
		"ram:ListAccessKeys",
	} {
		if !seenActions[mustContain] {
			t.Fatalf("missing required RAM action %q", mustContain)
		}
	}
	for act := range seenActions {
		if strings.HasPrefix(act, "swas:") {
			t.Fatalf("unexpected legacy non-official SWAS action prefix %q (must use swas-open:*):", act)
		}
	}
	if !strings.Contains(rawScoped, "acs:ecs:cn-hongkong:1234567890123456:*") || !strings.Contains(rawScoped, "acs:swas-open:ap-southeast-1:1234567890123456:*") {
		t.Fatalf("expected regional ARN scoping in policy:\n%s", rawScoped)
	}
	if strings.Contains(rawScoped, "acs:swas:") {
		t.Fatalf("unexpected legacy acs:swas: ARN in policy:\n%s", rawScoped)
	}
	if doc.Statement[len(doc.Statement)-1].Resource != "*" {
		t.Fatalf("expected global services statement Resource=\"*\", got %#v", doc.Statement[len(doc.Statement)-1].Resource)
	}
}

func TestV4OrphanScanNonCDTAndPayByBandwidthChecks(t *testing.T) {
	cdtMode := "disabled" // disabled | enabled | forbidden
	var deletedActions []string

	svc, closeFn := newMockRPCService(t, func(w http.ResponseWriter, r *http.Request) {
		params := parseRPCRequestParams(r)
		action := params.Get("Action")
		w.Header().Set("Content-Type", "application/json")
		switch action {
		case "GetCdtServiceStatus":
			switch cdtMode {
			case "forbidden":
				w.WriteHeader(403)
				_ = json.NewEncoder(w).Encode(map[string]any{"Code": "Forbidden.RAM", "Message": "no cdt status perm"})
			case "enabled":
				_ = json.NewEncoder(w).Encode(map[string]any{"Enabled": true})
			default:
				_ = json.NewEncoder(w).Encode(map[string]any{"Enabled": false})
			}
		case "GetCdtCbServiceStatus":
			_ = json.NewEncoder(w).Encode(map[string]any{"Enabled": false})
		case "DescribeEipAddresses":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"EipAddresses": map[string]any{
					"EipAddress": []any{
						map[string]any{"AllocationId": "eip-idle-1", "IpAddress": "47.1.2.3", "Status": "Available", "ChargeType": "PostPaid", "Bandwidth": "100"},
					},
				},
			})
		case "DescribeDisks":
			_ = json.NewEncoder(w).Encode(map[string]any{"Disks": map[string]any{"Disk": []any{}}})
		case "DescribeSnapshots":
			_ = json.NewEncoder(w).Encode(map[string]any{"Snapshots": map[string]any{"Snapshot": []any{}}})
		case "DescribeInstances":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"TotalCount": 5,
				"Instances": map[string]any{
					"Instance": []any{
						// 1. Running PayByTraffic + public IP -> non_cdt_traffic when CDT disabled
						map[string]any{
							"InstanceId":              "i-non-cdt",
							"InstanceName":            "web-traffic",
							"Status":                  "Running",
							"InternetChargeType":      "PayByTraffic",
							"InternetMaxBandwidthOut": 100,
							"PublicIpAddress":         map[string]any{"IpAddress": []any{"47.99.0.1"}},
						},
						// 2. Running PayByBandwidth >= 5 Mbps -> pay_by_bandwidth
						map[string]any{
							"InstanceId":              "i-fixed-bw",
							"InstanceName":            "fixed-10m",
							"Status":                  "Running",
							"InternetChargeType":      "PayByBandwidth",
							"InternetMaxBandwidthOut": 10,
							"PublicIpAddress":         map[string]any{"IpAddress": []any{"47.99.0.2"}},
						},
						// 3. Running PayByBandwidth < 5 Mbps -> NOT flagged
						map[string]any{
							"InstanceId":              "i-fixed-small",
							"Status":                  "Running",
							"InternetChargeType":      "PayByBandwidth",
							"InternetMaxBandwidthOut": 1,
							"PublicIpAddress":         map[string]any{"IpAddress": []any{"47.99.0.3"}},
						},
						// 4. Stopped PayByTraffic -> NOT flagged
						map[string]any{
							"InstanceId":              "i-stopped",
							"Status":                  "Stopped",
							"InternetChargeType":      "PayByTraffic",
							"InternetMaxBandwidthOut": 100,
							"PublicIpAddress":         map[string]any{"IpAddress": []any{"47.99.0.4"}},
						},
						// 5. Running PayByTraffic WITHOUT public IP -> NOT flagged
						map[string]any{
							"InstanceId":              "i-private-only",
							"Status":                  "Running",
							"InternetChargeType":      "PayByTraffic",
							"InternetMaxBandwidthOut": 0,
						},
					},
				},
			})
		case "ReleaseEipAddress":
			deletedActions = append(deletedActions, action+":"+params.Get("AllocationId"))
			_ = json.NewEncoder(w).Encode(map[string]any{"RequestId": "r-rel"})
		default:
			w.WriteHeader(400)
			_ = json.NewEncoder(w).Encode(map[string]any{"Code": "UnsupportedAction", "Message": action})
		}
	})
	defer closeFn()

	ctx := context.Background()

	// Case 1: CDT disabled -> idle_eip + non_cdt_traffic + pay_by_bandwidth
	res1, err := svc.ScanOrphanResources(ctx, "ap-southeast-1")
	if err != nil {
		t.Fatalf("ScanOrphanResources(CDT disabled) failed: %v", err)
	}
	byType := map[string]OrphanResource{}
	for _, item := range res1 {
		byType[item.Type] = item
	}
	if len(res1) != 3 {
		t.Fatalf("expected 3 findings (idle_eip, non_cdt_traffic, pay_by_bandwidth), got %d: %+v", len(res1), res1)
	}
	nc := byType["non_cdt_traffic"]
	if nc.ResourceID != "i-non-cdt" || nc.Risk != "high" || nc.CanDelete || !strings.Contains(nc.Warning, "200G/20G") {
		t.Fatalf("unexpected non_cdt_traffic finding: %+v", nc)
	}
	bw := byType["pay_by_bandwidth"]
	if bw.ResourceID != "i-fixed-bw" || bw.Risk != "medium" || bw.CanDelete || !strings.Contains(bw.Warning, "固定带宽计费") {
		t.Fatalf("unexpected pay_by_bandwidth finding: %+v", bw)
	}

	// Case 2: CDT enabled -> no non_cdt_traffic, still idle_eip + pay_by_bandwidth
	cdtMode = "enabled"
	res2, err := svc.ScanOrphanResources(ctx, "ap-southeast-1")
	if err != nil || len(res2) != 2 {
		t.Fatalf("ScanOrphanResources(CDT enabled) = (%+v, %v), want 2 findings", res2, err)
	}
	for _, item := range res2 {
		if item.Type == "non_cdt_traffic" {
			t.Fatalf("unexpected non_cdt_traffic when CDT is enabled: %+v", item)
		}
	}

	// Case 3: CDT status Forbidden.RAM -> scan succeeds without non_cdt_traffic
	cdtMode = "forbidden"
	res3, err := svc.ScanOrphanResources(ctx, "ap-southeast-1")
	if err != nil || len(res3) != 2 {
		t.Fatalf("ScanOrphanResources(CDT forbidden) must degrade gracefully, got (%+v, %v)", res3, err)
	}

	// DeleteOrphanResource refuses read-only diagnostics cleanly without calling delete APIs.
	if err := svc.DeleteOrphanResource(ctx, "ap-southeast-1", "non_cdt_traffic", "i-non-cdt"); err == nil {
		t.Fatal("expected DeleteOrphanResource to refuse non_cdt_traffic")
	}
	if err := svc.DeleteOrphanResource(ctx, "ap-southeast-1", "pay_by_bandwidth", "i-fixed-bw"); err == nil {
		t.Fatal("expected DeleteOrphanResource to refuse pay_by_bandwidth")
	}
	if len(deletedActions) != 0 {
		t.Fatalf("diagnostic deletions should not invoke cloud APIs, got %v", deletedActions)
	}

	// DeleteOrphanResource still deletes verified idle_eip.
	if err := svc.DeleteOrphanResource(ctx, "ap-southeast-1", "idle_eip", "eip-idle-1"); err != nil {
		t.Fatalf("DeleteOrphanResource(idle_eip) failed: %v", err)
	}
	if len(deletedActions) != 1 || deletedActions[0] != "ReleaseEipAddress:eip-idle-1" {
		t.Fatalf("expected ReleaseEipAddress:eip-idle-1, got %v", deletedActions)
	}
}

func TestTrack5AEIPInternetChargeTypeAndCrossRegionSpotZones(t *testing.T) {
	// Bug #6: VPC ECS with instance-level PayByBandwidth + attached PayByTraffic EIP
	// must report InternetChargeType == "PayByTraffic" and produce ZERO false-positive
	// pay_by_bandwidth warnings, while an attached PayByBandwidth EIP IS caught.
	svc, closeFn := newMockRPCService(t, func(w http.ResponseWriter, r *http.Request) {
		params := parseRPCRequestParams(r)
		w.Header().Set("Content-Type", "application/json")
		if params.Get("Action") != "DescribeInstances" {
			w.WriteHeader(400)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"TotalCount": 2,
			"Instances": map[string]any{
				"Instance": []any{
					map[string]any{
						"InstanceId":              "i-vpc-eip-traffic",
						"InstanceName":            "vpc-paybytraffic-eip",
						"Status":                  "Running",
						"InternetChargeType":      "PayByBandwidth",
						"InternetMaxBandwidthOut": 100,
						"EipAddress": map[string]any{
							"AllocationId":       "eip-pbt-1",
							"IpAddress":          "47.88.1.1",
							"InternetChargeType": "PayByTraffic",
						},
					},
					map[string]any{
						"InstanceId":              "i-vpc-eip-bw",
						"InstanceName":            "vpc-paybybw-eip",
						"Status":                  "Running",
						"InternetChargeType":      "PayByTraffic",
						"InternetMaxBandwidthOut": 10,
						"EipAddress": map[string]any{
							"AllocationId":       "eip-pbb-2",
							"IpAddress":          "47.88.1.2",
							"InternetChargeType": "PayByBandwidth",
						},
					},
				},
			},
		})
	})
	defer closeFn()

	ctx := context.Background()
	insts, err := svc.DescribeInstances(ctx, "ap-southeast-1")
	if err != nil || len(insts) != 2 {
		t.Fatalf("DescribeInstances failed: %+v err=%v", insts, err)
	}
	if insts[0].InternetChargeType != "PayByTraffic" || insts[0].Charge != "PayByTraffic" {
		t.Fatalf("expected attached PayByTraffic EIP to override instance-level PayByBandwidth, got %+v", insts[0])
	}
	if insts[1].InternetChargeType != "PayByBandwidth" || insts[1].Charge != "PayByBandwidth" {
		t.Fatalf("expected attached PayByBandwidth EIP to override instance-level PayByTraffic, got %+v", insts[1])
	}

	cdtOn := true
	findings := DetectTrafficCostTraps("ap-southeast-1", insts, &cdtOn)
	if len(findings) != 1 || findings[0].Type != "pay_by_bandwidth" || findings[0].ResourceID != "i-vpc-eip-bw" {
		t.Fatalf("expected only i-vpc-eip-bw flagged as pay_by_bandwidth (zero false positives on i-vpc-eip-traffic), got %+v", findings)
	}

	// Direct DetectTrafficCostTraps test when Instance has disagreeing Charge vs InternetChargeType.
	disagreeing := []Instance{
		{ID: "i-eip-disagree-ok", Status: "Running", PublicIP: "47.88.2.1", Allocation: "eip-ok", InternetChargeType: "PayByBandwidth", Charge: "PayByTraffic", InternetBandwidth: 100},
		{ID: "i-eip-disagree-bad", Status: "Running", PublicIP: "47.88.2.2", Allocation: "eip-bad", InternetChargeType: "PayByTraffic", Charge: "PayByBandwidth", InternetBandwidth: 10},
	}
	f2 := DetectTrafficCostTraps("ap-southeast-1", disagreeing, &cdtOn)
	if len(f2) != 1 || f2[0].Type != "pay_by_bandwidth" || f2[0].ResourceID != "i-eip-disagree-bad" {
		t.Fatalf("DetectTrafficCostTraps must prefer EIP Charge over instance InternetChargeType, got %+v", f2)
	}

	// Bug #7: Cross-region DescribeAvailableZonesWithSpot must route via s.ecsClient(region).
	var seenHost, seenRegion string
	prodSvc := permissionService(func(r *http.Request) (*http.Response, error) {
		seenHost = r.URL.Host
		seenRegion = r.URL.Query().Get("RegionId")
		return permissionResponse(200, map[string]any{
			"AvailableZones": map[string]any{
				"AvailableZone": []any{
					map[string]any{"ZoneId": "ap-southeast-1a", "Status": "Available", "StatusCategory": "WithStock"},
				},
			},
		})
	})
	// prodSvc was created for cn-hongkong; querying ap-southeast-1 must hit ecs.ap-southeast-1.aliyuncs.com!
	zones, err := prodSvc.DescribeAvailableZonesWithSpot(ctx, "ap-southeast-1", "ecs.t6-c1m1.large", "", "SpotAsPriceGo")
	if err != nil || len(zones) != 1 {
		t.Fatalf("DescribeAvailableZonesWithSpot cross-region failed: %+v err=%v", zones, err)
	}
	if seenHost != "ecs.ap-southeast-1.aliyuncs.com" || seenRegion != "ap-southeast-1" {
		t.Fatalf("expected cross-region endpoint ecs.ap-southeast-1.aliyuncs.com (region=ap-southeast-1), got host=%q region=%q", seenHost, seenRegion)
	}
}
