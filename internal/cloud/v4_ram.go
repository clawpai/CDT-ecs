package cloud

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
)

// RAMAccessKeyInfo summarizes an Alibaba Cloud RAM AccessKey for age/rotation auditing.
type RAMAccessKeyInfo struct {
	AccessKeyID string `json:"accessKeyId"`
	Status      string `json:"status"`
	CreateDate  string `json:"createDate"`
	AgeDays     int    `json:"ageDays"`
	OldWarning  bool   `json:"oldWarning"`
}

// ListRAMAccessKeys calls RAM 2015-05-01 ListAccessKeys (passing UserName only
// when non-empty) and computes key age in days with OldWarning flagged at >= 180 days.
func (s *Service) ListRAMAccessKeys(ctx context.Context, userName string) ([]RAMAccessKeyInfo, error) {
	ram, err := s.RAMClient()
	if err != nil {
		return nil, err
	}
	params := map[string]string{}
	if u := strings.TrimSpace(userName); u != "" {
		params["UserName"] = u
	}
	res, err := ram.Call(ctx, "ListAccessKeys", params)
	if err != nil {
		return nil, err
	}
	rows := mapsAt(res, "AccessKeys.AccessKey")
	now := time.Now().UTC()
	out := make([]RAMAccessKeyInfo, 0, len(rows))
	for _, row := range rows {
		akID := firstString(row, "AccessKeyId")
		if akID == "" {
			continue
		}
		rawDate := firstString(row, "CreateDate")
		createDate := normalizeAliyunTime(rawDate)
		if createDate == "" {
			createDate = rawDate
		}
		ageDays := 0
		if t, ok := ParseAliyunTime(rawDate); ok {
			days := int(now.Sub(t).Hours() / 24)
			if days > 0 {
				ageDays = days
			}
		}
		out = append(out, RAMAccessKeyInfo{
			AccessKeyID: akID,
			Status:      firstString(row, "Status"),
			CreateDate:  createDate,
			AgeDays:     ageDays,
			OldWarning:  ageDays >= 180,
		})
	}
	return out, nil
}

var ramPolicyModuleActions = map[string][]string{
	"readonly": {
		"ecs:DescribeInstances",
		"ecs:DescribeDisks",
		"ecs:DescribeSnapshots",
		"ecs:DescribeEipAddresses",
		"ecs:DescribeInstanceHistoryEvents",
		"vpc:DescribeEipAddresses",
		"vpc:DescribeCommonBandwidthPackages",
		"cms:DescribeMetricList",
		"cms:DescribeMetricLast",
		"cdt:ListCdtInternetTraffic",
		"cdt:GetCdtServiceStatus",
		"cdt:GetCdtCbServiceStatus",
	},
	"control": {
		"ecs:StartInstance",
		"ecs:StopInstance",
		"ecs:RebootInstance",
		"ecs:ModifyInstanceNetworkSpec",
		"ecs:ModifyInstanceAttribute",
		"vpc:ModifyEipAddressAttribute",
	},
	"billing": {
		"bssapi:QueryAccountBalance",
		"bssapi:QueryBillOverview",
		"bssapi:DescribeInstanceBill",
		"bssapi:DescribeSplitItemBill",
		"bssapi:QueryCashCoupons",
		"bssapi:QueryResourcePackageInstances",
		"bssopenapi:QueryAccountBalance",
		"bssopenapi:QueryBillOverview",
		"bssopenapi:DescribeInstanceBill",
		"bssopenapi:DescribeSplitItemBill",
		"bssopenapi:QueryCashCoupons",
		"bssopenapi:QueryResourcePackageInstances",
	},
	"eip": {
		"vpc:AllocateEipAddress",
		"vpc:AssociateEipAddress",
		"vpc:UnassociateEipAddress",
		"vpc:ReleaseEipAddress",
		"vpc:AddCommonBandwidthPackageIp",
		"vpc:RemoveCommonBandwidthPackageIp",
		"vpc:DescribeVpcs",
		"vpc:DescribeVSwitches",
	},
	"create_ops": {
		"ecs:RunInstances",
		"ecs:DeleteInstance",
		"ecs:DescribeAvailableResource",
		"ecs:DescribePrice",
		"ecs:DescribeSpotPriceHistory",
		"ecs:ModifyInstanceSpec",
		"ecs:ModifyInstanceAutoReleaseTime",
		"ecs:ResizeDisk",
		"ecs:CreateSnapshot",
		"ecs:ResetDisk",
		"ecs:DeleteSnapshot",
		"ecs:ReplaceSystemDisk",
		"ecs:DescribeKeyPairs",
		"ecs:CreateKeyPair",
		"ecs:ImportKeyPair",
		"ecs:AttachKeyPair",
		"ecs:DetachKeyPair",
		"ecs:DescribeImages",
		"ecs:CreateImage",
		"ecs:CopyImage",
		"ecs:DeleteImage",
		"cdt:OpenCdtService",
	},
	"sg": {
		"ecs:DescribeSecurityGroups",
		"ecs:DescribeSecurityGroupAttribute",
		"ecs:AuthorizeSecurityGroup",
		"ecs:AuthorizeSecurityGroupEgress",
		"ecs:RevokeSecurityGroup",
		"ecs:RevokeSecurityGroupEgress",
	},
	"swas": {
		"swas-open:ListRegions",
		"swas-open:ListInstances",
		"swas-open:ListInstancesTrafficPackages",
		"swas-open:StartInstance",
		"swas-open:StopInstance",
		"swas-open:RebootInstance",
		"swas-open:ListFirewallRules",
		"swas-open:CreateFirewallRule",
		"swas-open:CreateFirewallRules",
		"swas-open:DeleteFirewallRule",
	},
	"alidns": {
		"alidns:DescribeDomains",
		"alidns:DescribeDomainRecords",
		"alidns:AddDomainRecord",
		"alidns:UpdateDomainRecord",
		"alidns:DeleteDomainRecord",
	},
	"ram_audit": {
		"ram:ListAccessKeys",
		"ram:GetUser",
	},
}

// ramRegionalServices lists Alibaba Cloud RAM namespaces whose actions support
// acs:<service>:<region>:<account-uid>:* resource scoping. Global services
// (cdt, bssapi, bssopenapi, cms, alidns, ram) remain scoped to "*".
var ramRegionalServices = map[string]bool{
	"ecs":       true,
	"vpc":       true,
	"swas-open": true,
}

var ramRegionalServiceOrder = []string{"ecs", "vpc", "swas-open"}

type ramPolicyStatement struct {
	Effect   string   `json:"Effect"`
	Action   []string `json:"Action"`
	Resource any      `json:"Resource"`
}

type ramPolicyDocument struct {
	Version   string               `json:"Version"`
	Statement []ramPolicyStatement `json:"Statement"`
}

// BuildRAMPolicyDocument builds a formatted Alibaba Cloud minimum-privilege RAM
// policy JSON document ("Version": "1") for the requested feature modules, with
// optional Account UID and Region scoping for regional namespaces.
func BuildRAMPolicyDocument(modules []string, accountUID string, regions []string) (string, []string) {
	resolved := make([]string, 0, len(modules))
	seenMod := make(map[string]struct{}, len(modules))
	for _, raw := range modules {
		mod := strings.ToLower(strings.TrimSpace(raw))
		if _, ok := ramPolicyModuleActions[mod]; !ok {
			continue
		}
		if _, dup := seenMod[mod]; dup {
			continue
		}
		seenMod[mod] = struct{}{}
		resolved = append(resolved, mod)
	}
	if len(resolved) == 0 {
		resolved = []string{"readonly"}
	}

	actions := make([]string, 0, 32)
	seenAction := make(map[string]struct{}, 32)
	for _, mod := range resolved {
		for _, act := range ramPolicyModuleActions[mod] {
			if _, dup := seenAction[act]; dup {
				continue
			}
			seenAction[act] = struct{}{}
			actions = append(actions, act)
		}
	}

	uid := strings.TrimSpace(accountUID)
	if len(uid) < 8 || strings.Trim(uid, "0123456789") != "" {
		uid = ""
	}
	cleanRegions := make([]string, 0, len(regions))
	seenRegion := make(map[string]struct{}, len(regions))
	for _, raw := range regions {
		r := strings.TrimSpace(raw)
		if !app.ValidRegionID(r) {
			continue
		}
		if _, dup := seenRegion[r]; dup {
			continue
		}
		seenRegion[r] = struct{}{}
		cleanRegions = append(cleanRegions, r)
	}

	doc := ramPolicyDocument{Version: "1"}
	if uid == "" && len(cleanRegions) == 0 {
		doc.Statement = []ramPolicyStatement{
			{
				Effect:   "Allow",
				Action:   actions,
				Resource: "*",
			},
		}
	} else {
		regionalActions := make(map[string][]string)
		globalActions := make([]string, 0)
		for _, act := range actions {
			ns, _, ok := strings.Cut(act, ":")
			if ok && ramRegionalServices[ns] {
				regionalActions[ns] = append(regionalActions[ns], act)
			} else {
				globalActions = append(globalActions, act)
			}
		}
		scopeUID := uid
		if scopeUID == "" {
			scopeUID = "*"
		}
		for _, ns := range ramRegionalServiceOrder {
			acts := regionalActions[ns]
			if len(acts) == 0 {
				continue
			}
			var resources []string
			if len(cleanRegions) > 0 {
				resources = make([]string, 0, len(cleanRegions))
				for _, r := range cleanRegions {
					resources = append(resources, fmt.Sprintf("acs:%s:%s:%s:*", ns, r, scopeUID))
				}
			} else {
				resources = []string{fmt.Sprintf("acs:%s:*:%s:*", ns, scopeUID)}
			}
			doc.Statement = append(doc.Statement, ramPolicyStatement{
				Effect:   "Allow",
				Action:   acts,
				Resource: resources,
			})
		}
		if len(globalActions) > 0 {
			doc.Statement = append(doc.Statement, ramPolicyStatement{
				Effect:   "Allow",
				Action:   globalActions,
				Resource: "*",
			})
		}
	}

	rawJSON, _ := json.MarshalIndent(doc, "", "  ")
	return string(rawJSON), resolved
}
