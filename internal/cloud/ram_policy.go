package cloud

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/clawpai/CDT-ecs/internal/app"
)

// Action names are authorization identifiers, not necessarily RPC names.
// See the CMS 2019-01-01 and BssOpenApi 2017-12-14 authorization tables.
// The three consecutive c's in DescribeAcccount are intentional.
const (
	metricListAction   = "cms:QueryMetricList"
	metricLastAction   = "cms:QueryMetricLast"
	balanceAction      = "bss:DescribeAcccount"
	BillOverviewAction = "bss:DescribeBillList"
)

type RAMModule struct {
	ID      string   `json:"id"`
	Label   string   `json:"label"`
	Desc    string   `json:"desc"`
	Actions []string `json:"actions"`
}

// Keep the feature picker, copyable examples, and wizard on one catalog.
// Repeated checks (e.g. EIP ownership before release) belong to each workflow.
var ramModules = []RAMModule{
	{"readonly", "基础监控", "实例、云盘、快照、事件、EIP、共享带宽、CMS、CDT 与账号归属", []string{
		"ecs:DescribeRegions", "ecs:DescribeInstances", "ecs:DescribeDisks", "ecs:DescribeSnapshots", "ecs:DescribeInstanceHistoryEvents",
		"vpc:DescribeEipAddresses", "vpc:DescribeCommonBandwidthPackages", metricListAction, metricLastAction,
		"cdt:ListCdtInternetTraffic", "cdt:GetCdtServiceStatus", "cdt:GetCdtCbServiceStatus", "sts:GetCallerIdentity",
	}},
	{"control", "开关机与保活", "启动、停止、重启 ECS，支持自动停机和换班", []string{
		"ecs:StartInstance", "ecs:StopInstance", "ecs:RebootInstance",
	}},
	{"budget", "月费预算接力", "仅查月度消费概览。换班另选开关机", []string{BillOverviewAction}},
	{"billing", "费用中心", "余额、月度概览、实例与分账明细，已含预算查询", []string{
		balanceAction, BillOverviewAction, "bssapi:DescribeInstanceBill", "bssapi:DescribeSplitItemBill",
	}},
	{"assets", "卡券与资源包", "代金券与资源包余量、到期时间", []string{"bss:DescribeCoupons", "bss:DescribeInstances"}},
	{"pricing", "询价与库存雷达", "规格、可用区、实时询价、库存与抢占价历史", []string{
		"ecs:DescribeZones", "ecs:DescribeInstanceTypes", "ecs:DescribeAvailableResource", "ecs:DescribePrice", "ecs:DescribeSpotPriceHistory",
	}},
	{"bandwidth", "带宽调控", "固定公网与 EIP 调速、分时带宽和自动限速", []string{
		"ecs:DescribeInstances", "vpc:DescribeEipAddresses", "ecs:ModifyInstanceNetworkSpec", "vpc:ModifyEipAddressAttribute",
	}},
	{"vnc", "Web VNC", "获取远程控制台连接地址", []string{"ecs:DescribeInstanceVncUrl"}},
	{"eip", "EIP 与共享带宽", "申请、换绑、释放、出入带宽包及解绑熔断", []string{
		"ecs:DescribeInstances", "vpc:DescribeEipAddresses", "vpc:DescribeCommonBandwidthPackages",
		"vpc:AllocateEipAddress", "vpc:AssociateEipAddress", "vpc:UnassociateEipAddress", "vpc:ReleaseEipAddress",
		"vpc:AddCommonBandwidthPackageIp", "vpc:RemoveCommonBandwidthPackageIp",
	}},
	{"sg", "安全组与 JIT", "组成员核验、临时放行、撤销与出站熔断", []string{
		"ecs:DescribeInstances", "ecs:DescribeSecurityGroupAttribute", "ecs:DescribeNetworkInterfaces",
		"ecs:AuthorizeSecurityGroup", "ecs:AuthorizeSecurityGroupEgress", "ecs:RevokeSecurityGroup", "ecs:RevokeSecurityGroupEgress",
	}},
	{"create_ops", "创建、释放与抢占重建", "含询价、自动建网、建安全组及失败清理。使用弹性 IP 另选 EIP", []string{
		"ecs:DescribeInstances", "ecs:DescribeZones", "ecs:DescribeImages", "ecs:DescribeInstanceTypes", "ecs:DescribeAvailableResource",
		"ecs:DescribePrice", "ecs:DescribeSpotPriceHistory", "ecs:RunInstances", "ecs:DeleteInstance",
		"vpc:DescribeVpcs", "vpc:DescribeVSwitches", "vpc:CreateVpc", "vpc:CreateVSwitch", "vpc:DeleteVSwitch", "vpc:DeleteVpc",
		"ecs:CreateSecurityGroup", "ecs:AuthorizeSecurityGroup", "ecs:DeleteSecurityGroup",
	}},
	{"attributes", "变配与实例属性", "改名、重置密码、调整规格、定时释放", []string{
		"ecs:ModifyInstanceAttribute", "ecs:ModifyInstanceSpec", "ecs:ModifyInstanceAutoReleaseTime",
	}},
	{"storage", "云盘与系统盘", "扩容、创建快照、回滚和重装系统", []string{
		"ecs:DescribeDisks", "ecs:DescribeSnapshots", "ecs:DescribeImages", "ecs:DescribeInstanceTypes",
		"ecs:ResizeDisk", "ecs:CreateSnapshot", "ecs:ResetDisk", "ecs:ReplaceSystemDisk",
	}},
	{"cleanup", "孤立资源清理", "重新核验并释放闲置 EIP、删除云盘和快照", []string{
		"vpc:DescribeEipAddresses", "ecs:DescribeDisks", "ecs:DescribeSnapshots", "vpc:ReleaseEipAddress", "ecs:DeleteDisk", "ecs:DeleteSnapshot",
	}},
	{"keypairs", "SSH 密钥对", "查看、创建、导入、绑定与解绑", []string{
		"ecs:DescribeKeyPairs", "ecs:CreateKeyPair", "ecs:ImportKeyPair", "ecs:AttachKeyPair", "ecs:DetachKeyPair",
	}},
	{"images", "自定义镜像", "查看、创建、跨地域复制与删除", []string{
		"ecs:DescribeImages", "ecs:CreateImage", "ecs:CopyImage", "ecs:DeleteImage",
	}},
	{"swas", "轻量实例监控", "同步 SWAS 实例与流量包，只读", []string{"swas-open:ListInstances", "swas-open:ListInstancesTrafficPackages"}},
	{"swas_control", "轻量实例控制", "启动、停止、重启。流量保护需同时选轻量监控", []string{
		"swas-open:StartInstance", "swas-open:StopInstance", "swas-open:RebootInstance",
	}},
	{"swas_firewall", "轻量防火墙", "查看、添加与删除防火墙规则，支持来源 CIDR", []string{
		"swas-open:ListFirewallRules", "swas-open:CreateFirewallRule", "swas-open:CreateFirewallRules", "swas-open:DeleteFirewallRule",
	}},
	{"alidns", "阿里云 DNS", "查询、新增、修改、启用、删除解析记录。授给 DNS 设置里的密钥", []string{
		"alidns:DescribeDomainRecords", "alidns:AddDomainRecord", "alidns:UpdateDomainRecord", "alidns:SetDomainRecordStatus", "alidns:DeleteDomainRecord",
	}},
	{"ram_audit", "RAM 密钥体检", "列出当前或指定用户的密钥元数据，满 180 天提醒", []string{"ram:ListAccessKeys"}},
	{"cdt_open", "开通 CDT", "含开通前后状态和流量诊断。只监控已开通的服务无需勾选", []string{
		"cdt:GetCdtServiceStatus", "cdt:GetCdtCbServiceStatus", "cdt:ListCdtInternetTraffic", "cdt:OpenCdtService",
	}},
	{"assistant", "云助手 · 高权限", "可在云主机上执行命令。仅在启用云助手时单独授予", []string{
		"ecs:DescribeCloudAssistantStatus", "ecs:RunCommand", "ecs:DescribeInvocationResults",
	}},
}

var ramPresets = map[string][]string{
	"readonly": {"readonly"},
	"A":        {"readonly", "control", "billing", "assets", "pricing", "bandwidth", "vnc", "eip", "sg", "create_ops", "attributes", "storage", "cleanup", "keypairs", "images"},
	"B":        {"readonly", "control", "billing"},
}

type ramPolicyStatement struct {
	Effect   string   `json:"Effect"`
	Action   []string `json:"Action"`
	Resource any      `json:"Resource"`
}

type ramPolicyDocument struct {
	Version   string               `json:"Version"`
	Statement []ramPolicyStatement `json:"Statement"`
}

type RAMPolicyResult struct {
	PolicyJSON      string              `json:"policyJson"`
	Modules         []string            `json:"modules"`
	UnscopedActions []string            `json:"unscopedActions"`
	Catalog         []RAMModule         `json:"catalog"`
	Presets         map[string][]string `json:"presets"`
}

// Some APIs require Resource "*", even within regional products. Two operations
// also authorize resources in a second namespace (ECS security group + VPC,
// or EIP + ECS instance). Keep those statements separate from ordinary ones.
func ramResourceGroup(action string, hasUID bool) string {
	switch action {
	case "ecs:DescribeRegions", "ecs:DescribeZones", "ecs:DescribeInstanceTypes", "ecs:DescribeAvailableResource",
		"ecs:DescribeSpotPriceHistory", "ecs:DescribePrice", "ecs:DescribeInstanceHistoryEvents",
		"ecs:RunInstances", "ecs:AuthorizeSecurityGroup", "ecs:AuthorizeSecurityGroupEgress",
		"ecs:RunCommand", "swas-open:ListInstancesTrafficPackages":
		return "*"
	case "ecs:CreateSecurityGroup", "vpc:UnassociateEipAddress":
		return "ecs+vpc"
	}
	ns, _, _ := strings.Cut(action, ":")
	switch ns {
	case "ecs", "vpc", "swas-open":
		return ns
	case "alidns", "ram":
		if hasUID {
			return ns
		}
	}
	return "*"
}

func ramResources(group, uid string, regions []string) any {
	switch group {
	case "*":
		return "*"
	case "alidns":
		return "acs:alidns::" + uid + ":domain/*"
	case "ram":
		return "acs:ram:*:" + uid + ":user/*"
	}
	if uid == "" {
		uid = "*"
	}
	if len(regions) == 0 {
		regions = []string{"*"}
	}
	var resources []string
	for _, ns := range strings.Split(group, "+") {
		for _, region := range regions {
			resources = append(resources, fmt.Sprintf("acs:%s:%s:%s:*", ns, region, uid))
		}
	}
	return resources
}

// BuildRAMPolicyDocument rejects bad restrictions instead of broadening access.
func BuildRAMPolicyDocument(modules []string, accountUID string, regions []string) (RAMPolicyResult, error) {
	var out RAMPolicyResult
	if len(modules) > 256 || len(regions) > 256 {
		return out, fmt.Errorf("模块或地域过多，请分开生成")
	}
	uid := strings.TrimSpace(accountUID)
	if uid != "" && (len(uid) < 8 || len(uid) > 20 || strings.Trim(uid, "0123456789") != "") {
		return out, fmt.Errorf("主账号 UID 应为 8 至 20 位数字，请核对或留空")
	}
	var cleanRegions []string
	for _, raw := range regions {
		r := strings.TrimSpace(raw)
		if !app.ValidRegionID(r) || !strings.Contains(r, "-") {
			return out, fmt.Errorf("地域 ID %q 格式无效，请使用 cn-hongkong 等地域 ID", r)
		}
		if !slices.Contains(cleanRegions, r) {
			cleanRegions = append(cleanRegions, r)
		}
	}
	if modules == nil {
		modules = ramPresets["readonly"]
	}
	if len(modules) == 0 {
		return out, fmt.Errorf("请至少选择一个权限模块")
	}
	scoped := uid != "" || len(cleanRegions) > 0
	seen := make(map[string]bool)
	groups := make(map[string][]string)
	for _, raw := range modules {
		id := strings.ToLower(strings.TrimSpace(raw))
		idx := slices.IndexFunc(ramModules, func(m RAMModule) bool { return m.ID == id })
		if idx < 0 {
			return RAMPolicyResult{}, fmt.Errorf("未知权限模块 %q", id)
		}
		if slices.Contains(out.Modules, id) {
			continue
		}
		out.Modules = append(out.Modules, id)
		for _, action := range ramModules[idx].Actions {
			if seen[action] {
				continue
			}
			seen[action] = true
			group := "*"
			if scoped {
				group = ramResourceGroup(action, uid != "")
			}
			groups[group] = append(groups[group], action)
		}
	}
	doc := ramPolicyDocument{Version: "1"}
	for _, group := range []string{"ecs", "vpc", "ecs+vpc", "swas-open", "alidns", "ram", "*"} {
		if actions := groups[group]; len(actions) > 0 {
			doc.Statement = append(doc.Statement, ramPolicyStatement{Effect: "Allow", Action: actions, Resource: ramResources(group, uid, cleanRegions)})
		}
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return RAMPolicyResult{}, err
	}
	// RAM accepts up to 6144 characters. All values above are ASCII.
	if len(raw) > 6144 {
		raw, err = json.Marshal(doc)
		if err != nil {
			return RAMPolicyResult{}, err
		}
		if len(raw) > 6144 {
			return RAMPolicyResult{}, fmt.Errorf("策略超过 RAM 的 6144 字符上限，请按地域或模块分开生成")
		}
	}
	out.PolicyJSON = string(raw)
	out.Catalog = ramModules
	out.Presets = ramPresets
	if scoped {
		out.UnscopedActions = groups["*"]
	}
	return out, nil
}
