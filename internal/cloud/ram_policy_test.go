package cloud

import (
	"context"
	"encoding/json"
	"flag"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestRAMPolicyValidation(t *testing.T) {
	for _, tt := range []struct {
		mods    []string
		uid     string
		regions []string
	}{
		{[]string{"billing", "typo"}, "", nil}, {[]string{}, "", nil},
		{nil, "1234567", nil}, {nil, "123456789*", nil}, {nil, "123456789012345678901", nil},
		{nil, "", []string{"cn-hongkong", "cn.*"}}, {nil, "", []string{" "}},
	} {
		got, err := BuildRAMPolicyDocument(tt.mods, tt.uid, tt.regions)
		if err == nil || got.PolicyJSON != "" {
			t.Errorf("unsafe fallback %+v: %+v", tt, got)
		}
	}
	var regions []string
	for i := range 300 {
		regions = append(regions, "cn-test-"+strconv.Itoa(i))
	}
	if _, err := BuildRAMPolicyDocument(ramPresets["A"], "", regions); err == nil {
		t.Fatal("oversized policy accepted")
	}
}

func TestRAMPolicyScopeAndPrivileges(t *testing.T) {
	var all []string
	for _, m := range ramModules {
		all = append(all, m.ID)
	}
	got, err := BuildRAMPolicyDocument(all, "1234567890123456", []string{"cn-hongkong", "cn-hongkong"})
	if err != nil {
		t.Fatal(err)
	}
	var doc ramPolicyDocument
	if err := json.Unmarshal([]byte(got.PolicyJSON), &doc); err != nil {
		t.Fatal(err)
	}
	scopes := map[string]string{}
	for _, s := range doc.Statement {
		res, _ := json.Marshal(s.Resource)
		for _, a := range s.Action {
			scopes[a] = string(res)
		}
	}
	for _, a := range []string{"ecs:DescribeRegions", "ecs:DescribePrice", "ecs:DescribeInstanceHistoryEvents", "ecs:RunInstances", "ecs:RunCommand", "ecs:AuthorizeSecurityGroup", "ecs:AuthorizeSecurityGroupEgress", "swas-open:ListInstancesTrafficPackages", "cms:QueryMetricList", "bss:DescribeBillList", "cdt:GetCdtServiceStatus"} {
		if scopes[a] != `"*"` || !slices.Contains(got.UnscopedActions, a) {
			t.Errorf("%s resource=%s", a, scopes[a])
		}
	}
	for a, want := range map[string]string{
		"ecs:DescribeInstances":        `["acs:ecs:cn-hongkong:1234567890123456:*"]`,
		"vpc:ReleaseEipAddress":        `["acs:vpc:cn-hongkong:1234567890123456:*"]`,
		"ecs:CreateSecurityGroup":      `["acs:ecs:cn-hongkong:1234567890123456:*","acs:vpc:cn-hongkong:1234567890123456:*"]`,
		"vpc:UnassociateEipAddress":    `["acs:ecs:cn-hongkong:1234567890123456:*","acs:vpc:cn-hongkong:1234567890123456:*"]`,
		"swas-open:StartInstance":      `["acs:swas-open:cn-hongkong:1234567890123456:*"]`,
		"alidns:SetDomainRecordStatus": `"acs:alidns::1234567890123456:domain/*"`,
		"ram:ListAccessKeys":           `"acs:ram:*:1234567890123456:user/*"`,
	} {
		if scopes[a] != want {
			t.Errorf("%s resource=%s want %s", a, scopes[a], want)
		}
	}
	for preset, mods := range ramPresets {
		p, err := BuildRAMPolicyDocument(mods, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(p.PolicyJSON), &doc); err != nil {
			t.Fatal(err)
		}
		if len(doc.Statement) != 1 || doc.Statement[0].Resource != "*" {
			t.Fatal(preset)
		}
		for _, a := range doc.Statement[0].Action {
			_, op, _ := strings.Cut(a, ":")
			if strings.HasPrefix(a, "swas-open:") || strings.HasPrefix(a, "alidns:") || a == "ram:ListAccessKeys" || a == "cdt:OpenCdtService" || a == "ecs:RunCommand" {
				t.Errorf("%s included opt-in %s", preset, a)
			}
			if preset == "A" || (preset == "B" && slices.Contains([]string{"ecs:StartInstance", "ecs:StopInstance", "ecs:RebootInstance"}, a)) {
				continue
			}
			if !rpcActionRetryable(op) || a == "ecs:DescribeInstanceVncUrl" {
				t.Errorf("%s grants %s", preset, a)
			}
		}
	}
}

// Collect calls from production code, including wrappers which select an action
// dynamically. A new RPC needs an explicit mapping or this test will fail.
func TestRAMPolicyMatchesCloudCalls(t *testing.T) {
	namespace := map[string]string{"ECS": "ecs", "ecs": "ecs", "ecsClient": "ecs", "EIP": "vpc", "eip": "vpc", "VPC": "vpc", "vpcClient": "vpc", "CDT": "cdt", "swas": "swas-open", "ram": "ram", "cms": "cms", "bss": "bssapi", "c": "alidns"}
	alias := map[string]string{
		"cms:DescribeMetricList": "cms:QueryMetricList", "cms:DescribeMetricLast": "cms:QueryMetricLast",
		"bssapi:QueryAccountBalance": "bss:DescribeAcccount", "bssapi:QueryBillOverview": "bss:DescribeBillList",
		"bssapi:QueryCashCoupons": "bss:DescribeCoupons", "bssapi:QueryResourcePackageInstances": "bss:DescribeInstances",
	}
	calls := map[string]bool{}
	files, _ := filepath.Glob("../*/*.go")
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		file := filepath.Base(path)
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) < 2 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			var client string
			switch x := sel.X.(type) {
			case *ast.Ident:
				client = x.Name
			case *ast.SelectorExpr:
				client = x.Sel.Name
			}
			switch sel.Sel.Name {
			case "do":
				if file != "alidns.go" {
					return true
				}
			case "Call":
				if f.Name.Name == "notify" || file == "account_test_service.go" {
					return true
				} // tested probes separately
			case "getPagedBillingDetails":
				client = "bss"
			case "mutateKeyPairBinding":
				client = "ecs"
			default:
				return true
			}
			arg := call.Args[1]
			if sel.Sel.Name == "getPagedBillingDetails" {
				arg = call.Args[2]
			}
			lit, ok := arg.(*ast.BasicLit)
			if !ok {
				if id, ok := arg.(*ast.Ident); !ok || id.Name != "action" || !slices.Contains([]string{"v3_apis.go", "service.go", "v4_ecs_ops.go"}, file) {
					t.Errorf("unmapped dynamic call %s", fset.Position(n.Pos()))
				}
				return true
			}
			op, _ := strconv.Unquote(lit.Value)
			if client == "swas" && op == "ListRegions" {
				return true
			} // unused client helper, no panel or worker call
			ns := namespace[client]
			if client == "rpc" {
				ns = "vpc"
				if op == "GetCallerIdentity" {
					ns = "sts"
				}
			}
			action := ns + ":" + op
			if mapped := alias[action]; mapped != "" {
				action = mapped
			}
			calls[action] = true
			return true
		})
		if file == "v3_apis.go" {
			ast.Inspect(f, func(n ast.Node) bool {
				assign, ok := n.(*ast.AssignStmt)
				if ok && len(assign.Lhs) == 1 && len(assign.Rhs) == 1 {
					if id, ok := assign.Lhs[0].(*ast.Ident); ok && id.Name == "action" {
						if lit, ok := assign.Rhs[0].(*ast.BasicLit); ok {
							calls["ecs:"+strings.Trim(lit.Value, "\"")] = true
						}
					}
				}
				return true
			})
		}
	}
	actual := map[string]bool{}
	for _, m := range ramModules {
		for _, a := range m.Actions {
			actual[a] = true
		}
	}
	if !maps.Equal(calls, actual) {
		for a := range calls {
			if !actual[a] {
				t.Errorf("permission missing for %s", a)
			}
		}
		for a := range actual {
			if !calls[a] {
				t.Errorf("extra grant %s", a)
			}
		}
	}
	// Several RPCs share a single RAM action. Check the actual operation as
	// well as the grant, module membership, and resource group in the matrix.
	raw, err := os.ReadFile("../../docs/ram-actions.md")
	if err != nil {
		t.Fatal(err)
	}
	rows := strings.Split(string(raw), "\n")
	documented := map[string]bool{}
	for _, line := range rows {
		if !strings.HasPrefix(line, "| [") {
			continue
		}
		parts := strings.Split(strings.ReplaceAll(line, "`", ""), " | ")
		if len(parts) != 4 {
			t.Fatalf("malformed permission row: %s", line)
		}
		op, _, _ := strings.Cut(strings.TrimPrefix(parts[0], "| ["), "]")
		action := parts[1]
		_, rpc, _ := strings.Cut(action, ":")
		for api, a := range alias {
			if a == action {
				_, rpc, _ = strings.Cut(api, ":")
			}
		}
		var modules []string
		for _, m := range ramModules {
			if slices.Contains(m.Actions, action) {
				modules = append(modules, m.ID)
			}
		}
		slices.Sort(modules)
		if documented[action] || op != rpc || parts[2] != ramResourceGroup(action, true) || strings.TrimSuffix(parts[3], " |") != strings.Join(modules, ", ") {
			t.Errorf("RAM matrix disagrees with %s (%s, %v): %s", action, rpc, modules, line)
		}
		documented[action] = true
	}
	if !maps.Equal(documented, actual) {
		t.Error("action set in docs/ram-actions.md differs from the generator")
	}
	t.Logf("matched %d distinct RAM actions", len(actual))
}

func TestAccountCheckIdentifiesDeniedRAMAction(t *testing.T) {
	s := permissionService(func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Get("Action") == "DescribeMetricList" {
			return permissionResponse(403, map[string]any{"Code": "Forbidden.RAM", "AccessDeniedDetail": map[string]any{"AuthAction": "cms:QueryMetricList", "AuthPrincipalDisplayName": "private-id"}})
		}
		return defaultPermissionResponse(t, r, false)
	})
	res := s.TestAccount(context.Background(), "cn-hongkong", "china")
	byID := permissionChecksByID(res)
	for id, want := range map[string]string{"balance": "bss:DescribeAcccount", "bill_overview": "bss:DescribeBillList", "instance_bill": "bssapi:DescribeInstanceBill", "split_bill": "bssapi:DescribeSplitItemBill", "cms": "cms:QueryMetricList"} {
		if byID[id].Policy != want {
			t.Errorf("%s=%s", id, byID[id].Policy)
		}
	}
	body, _ := json.Marshal(res)
	if byID["cms"].Status != "missing" || strings.Contains(string(body), "private-id") {
		t.Fatal(string(body))
	}
}

//go:generate go test -run ^TestRAMPolicyDocs -count=1 -args -update-ram-docs
var updateRAMDocs = flag.Bool("update-ram-docs", false, "regenerate marked RAM policy examples in all READMEs")

func TestRAMPolicyDocs(t *testing.T) {
	block := regexp.MustCompile("(?s)<!-- ram:([a-zA-Z_,]+) -->\\n```json\\n.*?\\n```")
	want := []string{"A", "B", "readonly", "billing,assets", "budget", "swas,swas_control,swas_firewall", "alidns", "ram_audit", "cdt_open", "assistant"}
	for _, name := range []string{"README.MD", "README.en.md", "README.ja.md"} {
		path := filepath.Join("../..", name)
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var found []string
		updated := block.ReplaceAllStringFunc(string(raw), func(old string) string {
			key := block.FindStringSubmatch(old)[1]
			found = append(found, key)
			mods := ramPresets[key]
			if mods == nil {
				mods = strings.Split(key, ",")
			}
			got, err := BuildRAMPolicyDocument(mods, "", nil)
			if err != nil {
				t.Fatal(err)
			}
			return "<!-- ram:" + key + " -->\n```json\n" + got.PolicyJSON + "\n```"
		})
		if !slices.Equal(found, want) {
			t.Errorf("%s: wrong example set %v", name, found)
		}
		if updated != string(raw) {
			if !*updateRAMDocs {
				t.Errorf("%s policy out of sync, run go generate ./internal/cloud", name)
				continue
			}
			if err := os.WriteFile(path, []byte(updated), 0644); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestCDTActivationPresetIncludesItsReadback(t *testing.T) {
	got, err := BuildRAMPolicyDocument([]string{"cdt_open"}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	var doc ramPolicyDocument
	if err = json.Unmarshal([]byte(got.PolicyJSON), &doc); err != nil {
		t.Fatal(err)
	}
	want := []string{"cdt:GetCdtServiceStatus", "cdt:GetCdtCbServiceStatus", "cdt:ListCdtInternetTraffic", "cdt:OpenCdtService"}
	if len(doc.Statement) != 1 || !slices.Equal(doc.Statement[0].Action, want) || doc.Statement[0].Effect != "Allow" || doc.Statement[0].Resource != "*" {
		t.Fatal("standalone CDT grant must cover exactly activation and the three diagnostic reads")
	}
}
