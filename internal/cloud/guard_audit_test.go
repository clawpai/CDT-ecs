package cloud

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/clawpai/CDT-ecs/internal/app"
)

func TestCloudResponsesAndLimitsFailClosed(t *testing.T) {
	seen := ""
	s := permissionService(func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		op := q.Get("Action")
		v := "{}"
		switch op {
		case "GetCdtServiceStatus", "GetCdtCbServiceStatus":
			v = `{"RequestId":"x"}`
		case "OpenCdtService":
			v = `{"OrderId":9007199254740993}`
		case "ModifyInstanceSpec":
			seen = q.Get("InstanceType") + "/" + q.Get("InternetMaxBandwidthOut")
		case "ListInstances":
			v = `{"Instances":[{"InstanceId":"s1","Status":"Running"}],"TotalCount":3}`
		case "DescribeInstanceBill":
			v = `{"Data":{"NextToken":"same-token","Items":[{"PretaxAmount":5,"Currency":"USD","BillingDate":"2026-12-25"}]}}`
		case "DescribeDisks":
			v = `{"Disks":{"Disk":[]}}`
		case "ModifyEipAddressAttribute":
			seen = "bandwidth=" + q.Get("Bandwidth")
		case "ListAccessKeys":
			v = `{"AccessKeys":{"AccessKey":[{"AccessKeyId":"example","CreateDate":"not-a-date"}]}}`
		default:
			t.Fatal("unexpected " + op)
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(v))}, nil
	})
	s.RAM.HTTPClient = s.ECS.HTTPClient
	info, e := s.GetCDTServiceStatus(t.Context())
	if e == nil || info != nil {
		t.Fatalf("missing CDT fields data=%+v err=%v", info, e)
	}
	id, e := s.OpenCDTService(t.Context())
	if e != nil || id != "9007199254740993" {
		t.Fatalf("numeric order input=9007199254740993 result=%s err=%v", id, e)
	}
	e = s.ModifyInstanceSpec(t.Context(), "cn-hongkong", "i1", "ecs.t.test", 150)
	if e == nil || seen != "" {
		t.Fatalf("combined spec out=%s err=%v", seen, e)
	}
	e = s.ModifyBandwidth(t.Context(), "cn-hongkong", "i1", "eip", "eip1", 999)
	if e == nil || seen != "" {
		t.Fatalf("EIP out=%s err=%v", seen, e)
	}
	rows, e := s.ListSWASInstances(t.Context(), "cn-hongkong")
	if e == nil || rows != nil {
		t.Fatalf("incomplete swas total=3 listed=%d err=%v", len(rows), e)
	}
	bills, e := s.CostItems(t.Context(), "international", "2026-12-25")
	if e == nil || bills != nil {
		t.Fatalf("repeated billing token rows=%d error=%v", len(bills), e)
	}
	keys, e := s.ListRAMAccessKeys(t.Context(), "")
	if e != nil || len(keys) != 1 || keys[0].AgeKnown {
		t.Fatalf("invalid key date rows=%+v err=%v", keys, e)
	}

}

func TestEgressReceiptOwnershipAndPartialFailure(t *testing.T) {
	for _, mode := range []string{"manual", "ipv6-denied", "both", "changed", "preexisting", "ipv4", "primary-v6", "uncovered", "incomplete", "shared"} {
		t.Run(mode, func(t *testing.T) {
			rules := []any{}
			var revoked []string
			add := func(id, mark, field, dest string) {
				rules = append(rules, map[string]any{"SecurityGroupRuleId": id, "Description": mark, "Direction": "egress", "IpProtocol": "all", "PortRange": "-1/-1", "Priority": "1", "Policy": "drop", field: dest})
			}
			if mode == "manual" || mode == "preexisting" {
				add("manual", "handmade", "DestCidrIp", "0.0.0.0/0")
			}
			svc := permissionService(func(r *http.Request) (*http.Response, error) {
				q := r.URL.Query()
				switch q.Get("Action") {
				case "DescribeSecurityGroupAttribute":
					return permissionResponse(200, map[string]any{"SecurityGroupId": "sg-test", "Permissions": map[string]any{"Permission": rules}})
				case "DescribeInstances":
					return permissionResponse(200, map[string]any{"TotalCount": 1, "Instances": map[string]any{"Instance": []any{map[string]any{"InstanceId": "i-test"}}}})
				case "DescribeNetworkInterfaces":
					nics := []any{}
					if mode == "shared" {
						nics = append(nics, map[string]any{"InstanceId": "i-other"})
					}
					if q.Get("InstanceId") == "i-test" {
						nic := map[string]any{"InstanceId": "i-test", "Type": "Primary", "SecurityGroupIds": map[string]any{"SecurityGroupId": []any{"sg-test"}}}
						if mode == "primary-v6" {
							nic["Ipv6PrefixSets"] = map[string]any{"Ipv6PrefixSet": []any{map[string]any{"Ipv6Prefix": "2001:db8::/80"}}}
						}
						if mode != "incomplete" {
							nics = append(nics, nic)
						}
						if mode == "uncovered" {
							nics = append(nics, map[string]any{"Type": "Secondary", "InstanceId": "i-test", "SecurityGroupIds": map[string]any{"SecurityGroupId": []any{"sg-other"}}})
						}
					} else if q.Get("SecurityGroupId") != "sg-test" {
						t.Fatal("missing ENI filter")
					}
					return permissionResponse(200, map[string]any{"TotalCount": 999, "NetworkInterfaceSets": map[string]any{"NetworkInterfaceSet": nics}})
				case "AuthorizeSecurityGroupEgress":
					prefix := "Permissions.1."
					field, id := "DestCidrIp", "v4"
					if q.Get(prefix+"Ipv6DestCidrIp") != "" {
						field, id = "Ipv6DestCidrIp", "v6"
						if mode == "ipv6-denied" {
							return permissionResponse(403, map[string]any{"Code": "Forbidden.RAM"})
						}
					}
					add(id, q.Get(prefix+"Description"), field, q.Get(prefix+field))
				case "RevokeSecurityGroupEgress":
					for _, k := range []string{"SecurityGroupRuleId.1", "SecurityGroupRuleId.2"} {
						if id := q.Get(k); id != "" {
							revoked = append(revoked, id)
						}
					}
					rules = nil
					rules = []any{}
				default:
					t.Fatal("unexpected operation")
				}
				return permissionResponse(200, map[string]any{})
			})
			var receipt EgressReceipt
			if mode != "manual" {
				err := svc.InstallEgressGuard(t.Context(), "cn-hongkong", "sg-test", "i-test", mode != "ipv4" && mode != "primary-v6", func(v EgressReceipt) error { receipt = v; return nil })
				if mode == "incomplete" || mode == "uncovered" || mode == "shared" {
					if err == nil || len(rules) > 0 || receipt.Marker != "" {
						t.Fatalf("unverified ENI wrote a rule: %v", err)
					}
					return
				}
				if mode == "preexisting" || mode == "ipv6-denied" {
					if err == nil {
						t.Fatal("claimed full block")
					}
					if mode == "ipv6-denied" && (receipt.IPv4 != "v4" || receipt.IPv6 != "") {
						t.Fatalf("lost partial result %#v", receipt)
					}
				} else if err != nil {
					t.Fatal(err)
				}
			}
			if mode == "changed" {
				rules[0].(map[string]any)["Description"] = "edited"
			}
			err := svc.RemoveEgressGuard(t.Context(), "cn-hongkong", "sg-test", receipt)
			switch mode {
			case "manual", "changed", "preexisting":
				if err == nil || len(revoked) != 0 {
					t.Fatalf("unowned rule affected %v", revoked)
				}
			case "both", "primary-v6":
				if err != nil || strings.Join(revoked, ",") != "v4,v6" {
					t.Fatalf("expected both, got %v %v", revoked, err)
				}
			default:
				if err != nil || strings.Join(revoked, ",") != "v4" {
					t.Fatalf("expected only IPv4, got %v %v", revoked, err)
				}
			}
		})
	}
}

func TestReviewGoalDoesNotProbeUnselectedWrites(t *testing.T) {
	for _, goal := range []string{"readonly", "protect", "B", "A"} {
		t.Run(goal, func(t *testing.T) {
			svc := permissionService(func(r *http.Request) (*http.Response, error) {
				op := r.URL.Query().Get("Action")
				if goal == "readonly" && !rpcActionRetryable(op) {
					t.Errorf("write for read-only goal: %s", op)
				}
				if goal != "A" && (op == "DeleteInstance" || op == "CreateVpc") {
					t.Errorf("unselected %s", op)
				}
				return defaultPermissionResponse(t, r, true)
			})
			result := svc.TestAccountGoal(t.Context(), "cn-hongkong", "china", goal)
			if !result.Connected || !result.CoreVerified || result.Status != "ok" || result.Passed != map[string]int{"readonly": 4, "protect": 6, "B": 10, "A": 12}[goal] || len(result.Unverified) == 0 {
				t.Fatalf("goal=%s: %+v", goal, result)
			}
		})
	}
}

func TestDiskAndNetworkBounds(t *testing.T) {
	for _, tc := range []struct {
		disk   InstanceDisk
		max    int
		online bool
	}{
		{InstanceDisk{Type: "system", Category: "cloud"}, 500, false},
		{InstanceDisk{Type: "system", Category: "cloud_essd", PerformanceLevel: "PL1"}, 2048, true},
		{InstanceDisk{Type: "data", Category: "cloud_ssd"}, 32768, true},
		{InstanceDisk{Type: "data", Category: "cloud_essd", PerformanceLevel: "PL2"}, 65536, true},
		{InstanceDisk{Type: "data", Category: "cloud_auto"}, 65536, true},
	} {
		d := tc.disk
		d.SizeGiB = 40
		if d.ValidateResize(tc.max, "offline") != nil || d.ValidateResize(tc.max+1, "offline") == nil || d.ValidateResize(40, "online") == nil || (d.ValidateResize(tc.max, "online") == nil) != tc.online {
			t.Fatalf("unexpected resize bounds for %+v", tc)
		}
	}
	for _, tc := range []struct {
		a     app.Account
		limit int
	}{
		{app.Account{}, 100},
		{app.Account{PublicIPMode: "eip", EIPAllocationID: "e", InternetChargeType: "PayByTraffic"}, 200},
		{app.Account{PublicIPMode: "eip", EIPAllocationID: "e", InternetChargeType: "PayByBandwidth"}, 500},
		{app.Account{InstanceChargeType: "PrePaid", InternetChargeType: "PayByBandwidth"}, 200},
	} {
		if ValidateBandwidth(tc.a, tc.limit, "") != nil || ValidateBandwidth(tc.a, tc.limit+1, "") == nil || ValidateBandwidth(tc.a, 50, "共享带宽") == nil {
			t.Fatal(tc)
		}
	}
}

func TestBillingPaginationCannotCommitCyclicPage(t *testing.T) {
	for _, cycle := range []bool{false, true} {
		svc := permissionService(func(r *http.Request) (*http.Response, error) {
			q := r.URL.Query()
			if q.Get("Action") == "QueryAccountBalance" {
				return permissionResponse(200, map[string]any{"Data": map[string]any{"AvailableAmount": "42", "Currency": "USD"}})
			}
			tok := map[string]string{"": "p1", "p1": "p2", "p2": ""}[q.Get("NextToken")]
			if cycle && q.Get("NextToken") == "p2" {
				tok = "p1"
			}
			return permissionResponse(200, map[string]any{"Data": map[string]any{"NextToken": tok, "Items": []any{map[string]any{"Currency": "USD", "PretaxAmount": 5}}}})
		})
		_, v, _, err := svc.GetBilling(t.Context(), "international", "i-first", "2026-12")
		if cycle && (err == nil || v != 0) || !cycle && (err != nil || v != 15) {
			t.Fatalf("monthly cycle %t value=%v err=%v", cycle, v, err)
		}
		items, err := svc.CostItems(t.Context(), "international", "2026-12-20")
		if cycle && (err == nil || items != nil) || !cycle && (err != nil || len(items) != 3) {
			t.Fatalf("day cycle %t items=%v err=%v", cycle, items, err)
		}
	}
}
