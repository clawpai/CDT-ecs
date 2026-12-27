package cloud

import (
	"context"
	"fmt"
	"strings"
)

// AuthorizeSecurityGroupEgress can succeed without creating a rule. The
// operation-specific description AND a new ID from a verified read are needed.
type EgressReceipt struct {
	Marker string `json:"marker"`
	IPv4   string `json:"ipv4,omitempty"`
	IPv6   string `json:"ipv6,omitempty"`
	Dual   bool   `json:"dual"`
}

func catchAllDrop(r SecurityGroupRule) string {
	if !strings.EqualFold(r.Policy, "drop") || !strings.EqualFold(r.IPProtocol, "all") || r.PortRange != "-1/-1" || r.Priority != "1" || (r.Direction != "" && r.Direction != "egress") {
		return ""
	}
	if r.DestCidrIP == "0.0.0.0/0" && r.IPv6DestCidrIP == "" {
		return "IPv4"
	}
	if r.IPv6DestCidrIP == "::/0" && r.DestCidrIP == "" {
		return "IPv6"
	}
	return ""
}

func (s *Service) InstallEgressGuard(ctx context.Context, region, group, instance string, ipv6 bool, save func(EgressReceipt) error) error {
	dual, err := s.dedicatedNetwork(ctx, region, group, instance)
	if err != nil {
		return err
	}
	before, err := s.DescribeSecurityGroupRules(ctx, region, group, "egress")
	if err != nil {
		return err
	}
	receipt := EgressReceipt{Marker: softBreakerSGDescription + "-" + nonce(), Dual: dual || ipv6}
	baseline := map[string]bool{}
	for _, r := range before {
		if family := catchAllDrop(r); family == "IPv4" || (family == "IPv6" && receipt.Dual) {
			return fmt.Errorf("已有 %s 拦截规则，未接管或修改，请先核对", family)
		}
		baseline[r.RuleID] = true
	}
	if err = save(receipt); err != nil {
		return err
	}
	targets := []string{"0.0.0.0/0"}
	if receipt.Dual {
		targets = append(targets, "::/0")
	}
	for i, cidr := range targets {
		family := []string{"IPv4", "IPv6"}[i]
		spec := SecurityGroupRuleSpec{IPProtocol: "all", PortRange: "-1/-1", CIDR: cidr, Policy: "drop", Priority: 1, Description: receipt.Marker}
		writeErr := s.AuthorizeSecurityGroupRules(ctx, region, group, "egress", []SecurityGroupRuleSpec{spec})
		rules, readErr := s.DescribeSecurityGroupRules(ctx, region, group, "egress")
		if readErr != nil {
			return fmt.Errorf("%s 拦截未能回读，请复核：%w", family, readErr)
		}
		id := ""
		for _, r := range rules {
			if r.Description == receipt.Marker && catchAllDrop(r) == family && r.RuleID != "" && !baseline[r.RuleID] {
				if id != "" {
					return fmt.Errorf("%s 规则归属不唯一，待人工核对", family)
				}
				id = r.RuleID
			}
		}
		if id == "" {
			if writeErr != nil {
				return fmt.Errorf("%s 拦截失败：%w", family, writeErr)
			}
			return fmt.Errorf("%s 未找到本次新建规则，待复核", family)
		}
		if i == 0 {
			receipt.IPv4 = id
		} else {
			receipt.IPv6 = id
		}
		if err = save(receipt); err != nil {
			return fmt.Errorf("保存 %s 规则凭据失败：%w", family, err)
		}
	}
	return nil
}

// RemoveEgressGuard tolerates rules that were already removed by a previous
// attempt. A missing receipt never authorizes property-based deletion.
func (s *Service) RemoveEgressGuard(ctx context.Context, region, group string, receipt EgressReceipt) error {
	rules, err := s.DescribeSecurityGroupRules(ctx, region, group, "egress")
	if err != nil {
		return err
	}
	var ids []string
	var external bool
	for _, r := range rules {
		family := catchAllDrop(r)
		tracked := r.RuleID != "" && (r.RuleID == receipt.IPv4 || r.RuleID == receipt.IPv6)
		if tracked {
			if !strings.HasPrefix(receipt.Marker, softBreakerSGDescription+"-") || r.Description != receipt.Marker ||
				!(family == "IPv4" && r.RuleID == receipt.IPv4 || family == "IPv6" && r.RuleID == receipt.IPv6) {
				return fmt.Errorf("原规则已变更，已停止自动撤销，请人工核对")
			}
			ids = append(ids, r.RuleID)
		} else if family != "" || (r.Description != "" && r.Description == receipt.Marker) {
			external = true
		}
	}
	if external {
		return fmt.Errorf("发现缺少本次凭据的出站拦截规则，未撤销，请人工核对")
	}
	if len(ids) > 0 {
		if err = s.RevokeSecurityGroupRuleByIDs(ctx, region, group, "egress", ids); err != nil {
			return err
		}
		after, err := s.DescribeSecurityGroupRules(ctx, region, group, "egress")
		if err != nil {
			return fmt.Errorf("撤销后未能复核：%w", err)
		}
		for _, r := range after {
			if r.RuleID != "" && (r.RuleID == receipt.IPv4 || r.RuleID == receipt.IPv6) || catchAllDrop(r) != "" || r.Description == receipt.Marker {
				return fmt.Errorf("仍有出站拦截规则，请核对后重试")
			}
		}
	}
	return nil
}

func checkedGuardInterfaces(reply map[string]any, instance, group string, allAttached bool) (bool, error) {
	sets, _ := reply["NetworkInterfaceSets"].(map[string]any)
	list, ok := sets["NetworkInterfaceSet"].([]any)
	if !ok || stringValue(reply["NextToken"]) != "" {
		return false, fmt.Errorf("网卡列表不完整，无法确认安全组范围")
	}
	primary, v6 := false, false
	for _, row := range list {
		nic, ok := row.(map[string]any)
		if !ok || stringValue(nic["InstanceId"]) != instance {
			return false, fmt.Errorf("无法确认安全组仅供目标实例使用，请先核对网卡归属")
		}
		if !allAttached {
			continue
		}
		primary = primary || stringValue(nic["Type"]) == "Primary"
		groups, _ := nic["SecurityGroupIds"].(map[string]any)
		ids, _ := groups["SecurityGroupId"].([]any)
		covered := false
		for _, id := range ids {
			if stringValue(id) == group {
				covered = true
			}
		}
		if !covered {
			return false, fmt.Errorf("目标安全组未覆盖全部网卡或绑定信息不完整，已取消断网")
		}
		for _, key := range []string{"Ipv6Set", "Ipv6PrefixSet"} {
			if raw, exists := nic[key+"s"]; exists {
				obj, ok := raw.(map[string]any)
				if !ok {
					return false, fmt.Errorf("网卡 IPv6 信息不完整，请先核对")
				}
				if item, exists := obj[key]; exists {
					ips, ok := item.([]any)
					if !ok {
						return false, fmt.Errorf("网卡 IPv6 信息不完整，请先核对")
					}
					v6 = v6 || len(ips) > 0
				}
			}
		}
	}
	if allAttached && !primary {
		return false, fmt.Errorf("缺少主网卡信息，无法确认出站拦截范围")
	}
	return v6, nil
}
