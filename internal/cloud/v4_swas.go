package cloud

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"strconv"
	"strings"
)

// SWASRegion describes an available Simple Application Server (SWAS-OPEN) region.
type SWASRegion struct {
	RegionID       string `json:"regionId"`
	LocalName      string `json:"localName,omitempty"`
	RegionEndpoint string `json:"regionEndpoint,omitempty"`
}

// SWASInstance describes a Simple Application Server instance.
type SWASInstance struct {
	InstanceID      string  `json:"instanceId"`
	InstanceName    string  `json:"instanceName"`
	Status          string  `json:"status"`
	RegionID        string  `json:"regionId"`
	PublicIPAddress string  `json:"publicIpAddress"`
	InnerIPAddress  string  `json:"innerIpAddress,omitempty"`
	PlanID          string  `json:"planId,omitempty"`
	ChargeType      string  `json:"chargeType,omitempty"`
	BusinessStatus  string  `json:"businessStatus,omitempty"`
	ImageID         string  `json:"imageId,omitempty"`
	ExpiredTime     string  `json:"expiredTime,omitempty"`
	CreationTime    string  `json:"creationTime,omitempty"`
	CPU             int     `json:"cpu"`
	MemoryGB        float64 `json:"memoryGb"`
	DiskSizeGB      int     `json:"diskSizeGb"`
	BandwidthMbps   int     `json:"bandwidthMbps"`
	FlowGB          float64 `json:"flowGb"`
}

// SWASTrafficPackage describes monthly traffic package usage for a SWAS instance
// converted from official SWAS-OPEN Byte counters into GiB.
type SWASTrafficPackage struct {
	InstanceID         string  `json:"instanceId"`
	TrafficUsedGB      float64 `json:"trafficUsedGb"`
	TrafficTotalGB     float64 `json:"trafficTotalGb"`
	TrafficRemainingGB float64 `json:"trafficRemainingGb"`
	TrafficOverflowGB  float64 `json:"trafficOverflowGb"`
	TrafficUsedBytes   int64   `json:"trafficUsedBytes,omitempty"`
	TrafficTotalBytes  int64   `json:"trafficTotalBytes,omitempty"`
	UsedPercent        float64 `json:"usedPercent"`
}

// SWASFirewallRule describes a firewall rule attached to a SWAS instance.
type SWASFirewallRule struct {
	RuleID       string `json:"ruleId"`
	RuleProtocol string `json:"ruleProtocol"`
	Port         string `json:"port"`
	SourceCidrIP string `json:"sourceCidrIp,omitempty"`
	Policy       string `json:"policy,omitempty"`
	Remark       string `json:"remark,omitempty"`
}

// ListSWASRegions queries available SWAS-OPEN regions using seedRegion's
// regional endpoint (falling back to s.Region or "cn-hongkong" when empty).
func (s *Service) ListSWASRegions(ctx context.Context, seedRegion string) ([]SWASRegion, error) {
	seed := strings.TrimSpace(seedRegion)
	if seed == "" && s != nil {
		seed = strings.TrimSpace(s.Region)
	}
	if seed == "" {
		seed = "cn-hongkong"
	}
	swas, err := s.SWAS(seed)
	if err != nil {
		return nil, err
	}
	data, err := swas.Call(ctx, "ListRegions", nil)
	if err != nil {
		return nil, err
	}
	rows := mapsAt(data, "Regions")
	if len(rows) == 0 {
		rows = mapsAt(data, "Regions.Region")
	}
	out := make([]SWASRegion, 0, len(rows))
	for _, row := range rows {
		id := firstString(row, "RegionId")
		if id == "" {
			continue
		}
		out = append(out, SWASRegion{
			RegionID:       id,
			LocalName:      firstString(row, "LocalName"),
			RegionEndpoint: firstString(row, "RegionEndpoint"),
		})
	}
	return out, nil
}

// ListSWASInstances lists all SWAS instances in a region (paginated, PageSize=100, up to 20 pages).
func (s *Service) ListSWASInstances(ctx context.Context, region string) ([]SWASInstance, error) {
	swas, err := s.SWAS(region)
	if err != nil {
		return nil, err
	}
	trimmedRegion := strings.TrimSpace(region)
	const pageSize = 100
	out := make([]SWASInstance, 0)
	seen := map[string]bool{}
	expected := -1
	for page := 1; page <= 20; page++ {
		data, err := swas.Call(ctx, "ListInstances", map[string]string{
			"RegionId":   trimmedRegion,
			"PageNumber": strconv.Itoa(page),
			"PageSize":   strconv.Itoa(pageSize),
		})
		if err != nil {
			return nil, err
		}
		raw := data["Instances"]
		if obj, ok := raw.(map[string]any); ok {
			raw = obj["Instance"]
		}
		records, ok := raw.([]any)
		total, parseErr := strconv.Atoi(stringValue(data["TotalCount"]))
		if !ok || parseErr != nil || total < 0 || (expected >= 0 && expected != total) || len(records) > pageSize || len(out)+len(records) > total {
			return nil, fmt.Errorf("轻量实例清单结构或总数异常，已保留本地记录")
		}
		expected = total
		for _, raw := range records {
			row, ok := raw.(map[string]any)
			id := strings.TrimSpace(firstString(row, "InstanceId"))
			if !ok || id == "" || seen[id] || (firstString(row, "RegionId") != "" && firstString(row, "RegionId") != trimmedRegion) {
				return nil, fmt.Errorf("轻量实例清单存在缺失、重复或跨地域记录")
			}
			seen[id] = true
			spec, _ := row["ResourceSpec"].(map[string]any)
			reg := firstString(row, "RegionId")
			if reg == "" {
				reg = trimmedRegion
			}
			rawExp := firstString(row, "ExpiredTime")
			exp := normalizeAliyunTime(rawExp)
			if exp == "" {
				exp = rawExp
			}
			rawCreate := firstString(row, "CreationTime")
			created := normalizeAliyunTime(rawCreate)
			if created == "" {
				created = rawCreate
			}
			out = append(out, SWASInstance{
				InstanceID:      id,
				InstanceName:    firstString(row, "InstanceName"),
				Status:          firstString(row, "Status"),
				RegionID:        reg,
				PublicIPAddress: firstString(row, "PublicIpAddress"),
				InnerIPAddress:  firstString(row, "InnerIpAddress"),
				PlanID:          firstString(row, "PlanId"),
				ChargeType:      firstString(row, "ChargeType"),
				BusinessStatus:  firstString(row, "BusinessStatus"),
				ImageID:         firstString(row, "ImageId"),
				ExpiredTime:     exp,
				CreationTime:    created,
				CPU:             intValue(spec["Cpu"]),
				MemoryGB:        floatValue(spec["Memory"]),
				DiskSizeGB:      intValue(spec["DiskSize"]),
				BandwidthMbps:   intValue(spec["Bandwidth"]),
				FlowGB:          floatValue(spec["Flow"]),
			})
		}
		if len(out) == expected {
			return out, nil
		}
		if len(records) < pageSize {
			return nil, fmt.Errorf("轻量实例清单不完整，收到 %d / %d", len(out), expected)
		}
	}
	return nil, fmt.Errorf("轻量实例清单超过分页上限，未执行清理")
}

// ListSWASTrafficPackages queries monthly traffic package usage for up to any
// number of SWAS instances (chunked by 100) and converts official Byte fields
// into GiB.
func (s *Service) ListSWASTrafficPackages(ctx context.Context, region string, instanceIDs []string) (map[string]SWASTrafficPackage, error) {
	swas, err := s.SWAS(region)
	if err != nil {
		return nil, err
	}
	trimmedRegion := strings.TrimSpace(region)
	cleaned := dedupeNonEmptyStrings(instanceIDs)
	out := make(map[string]SWASTrafficPackage, len(cleaned))
	if len(cleaned) == 0 {
		return out, nil
	}
	for start := 0; start < len(cleaned); start += 100 {
		end := start + 100
		if end > len(cleaned) {
			end = len(cleaned)
		}
		idsJSON, _ := json.Marshal(cleaned[start:end])
		data, err := swas.Call(ctx, "ListInstancesTrafficPackages", map[string]string{
			"RegionId":    trimmedRegion,
			"InstanceIds": string(idsJSON),
		})
		if err != nil {
			return nil, err
		}
		raw := data["InstanceTrafficPackageUsages"]
		if wrapper, ok := raw.(map[string]any); ok {
			raw = wrapper["InstanceTrafficPackageUsage"]
		}
		list, ok := raw.([]any)
		if !ok {
			return nil, fmt.Errorf("轻量流量包列表结构异常")
		}
		rows := anyMaps(list)
		if len(rows) != len(list) {
			return nil, fmt.Errorf("轻量流量包条目异常")
		}
		requested := map[string]bool{}
		for _, id := range cleaned[start:end] {
			requested[id] = true
		}
		for _, row := range rows {
			id := firstString(row, "InstanceId")
			if !requested[id] {
				return nil, fmt.Errorf("轻量流量包响应含未请求或重复的实例")
			}
			delete(requested, id)
			if _, duplicate := out[id]; duplicate {
				return nil, fmt.Errorf("轻量流量包响应包含重复实例")
			}
			usedBytes, errUsed := strconv.ParseFloat(stringValue(row["TrafficUsed"]), 64)
			if errUsed != nil || usedBytes < 0 || !validTrafficBytes(usedBytes) {
				continue
			}
			totalBytes, errTotal := strconv.ParseFloat(stringValue(row["TrafficPackageTotal"]), 64)
			if errTotal != nil || !validTrafficBytes(totalBytes) || totalBytes <= 0 || usedBytes > totalBytes {
				continue
			}
			remBytes := totalBytes - usedBytes
			if raw, exists := row["TrafficPackageRemaining"]; exists {
				remain, err := strconv.ParseFloat(stringValue(raw), 64)
				if err != nil || !validTrafficBytes(remain) || math.Abs(remBytes-remain) > 1 {
					continue
				}
			}
			overBytes := floatValue(row["TrafficOverflow"])
			if !validTrafficBytes(overBytes) {
				continue
			}

			usedGB := usedBytes / bytesPerGiB
			totalGB := totalBytes / bytesPerGiB
			remGB := remBytes / bytesPerGiB
			overGB := overBytes / bytesPerGiB

			usedPct := 0.0
			if totalGB > 0 && usedGB >= 0 {
				usedPct = math.Round((usedGB/totalGB)*1000) / 10
			}
			out[id] = SWASTrafficPackage{
				InstanceID:         id,
				TrafficUsedGB:      usedGB,
				TrafficTotalGB:     totalGB,
				TrafficRemainingGB: remGB,
				TrafficOverflowGB:  overGB,
				TrafficUsedBytes:   int64(usedBytes),
				TrafficTotalBytes:  int64(totalBytes),
				UsedPercent:        usedPct,
			}
		}
	}
	return out, nil
}

// StartSWASInstance starts a stopped SWAS instance.
func (s *Service) StartSWASInstance(ctx context.Context, region, instanceID string) error {
	id := strings.TrimSpace(instanceID)
	if id == "" {
		return fmt.Errorf("缺少轻量应用服务器实例 ID")
	}
	swas, err := s.SWAS(region)
	if err != nil {
		return err
	}
	_, err = swas.Call(ctx, "StartInstance", map[string]string{
		"RegionId":   strings.TrimSpace(region),
		"InstanceId": id,
	})
	return err
}

// StopSWASInstance stops a running SWAS instance.
func (s *Service) StopSWASInstance(ctx context.Context, region, instanceID string) error {
	id := strings.TrimSpace(instanceID)
	if id == "" {
		return fmt.Errorf("缺少轻量应用服务器实例 ID")
	}
	swas, err := s.SWAS(region)
	if err != nil {
		return err
	}
	_, err = swas.Call(ctx, "StopInstance", map[string]string{
		"RegionId":   strings.TrimSpace(region),
		"InstanceId": id,
	})
	return err
}

// RebootSWASInstance reboots a SWAS instance.
func (s *Service) RebootSWASInstance(ctx context.Context, region, instanceID string) error {
	id := strings.TrimSpace(instanceID)
	if id == "" {
		return fmt.Errorf("缺少轻量应用服务器实例 ID")
	}
	swas, err := s.SWAS(region)
	if err != nil {
		return err
	}
	_, err = swas.Call(ctx, "RebootInstance", map[string]string{
		"RegionId":   strings.TrimSpace(region),
		"InstanceId": id,
	})
	return err
}

// ListSWASFirewallRules lists firewall rules configured on a SWAS instance.
func (s *Service) ListSWASFirewallRules(ctx context.Context, region, instanceID string) ([]SWASFirewallRule, error) {
	id := strings.TrimSpace(instanceID)
	if id == "" {
		return nil, fmt.Errorf("缺少轻量应用服务器实例 ID")
	}
	swas, err := s.SWAS(region)
	if err != nil {
		return nil, err
	}
	trimmedRegion := strings.TrimSpace(region)
	const pageSize = 100
	out := make([]SWASFirewallRule, 0)
	for page := 1; page <= 20; page++ {
		data, err := swas.Call(ctx, "ListFirewallRules", map[string]string{
			"RegionId":   trimmedRegion,
			"InstanceId": id,
			"PageNumber": strconv.Itoa(page),
			"PageSize":   strconv.Itoa(pageSize),
		})
		if err != nil {
			return nil, err
		}
		rows := mapsAt(data, "FirewallRules")
		if len(rows) == 0 {
			rows = mapsAt(data, "FirewallRules.FirewallRule")
		}
		for _, row := range rows {
			ruleID := firstString(row, "RuleId")
			if ruleID == "" {
				continue
			}
			out = append(out, SWASFirewallRule{
				RuleID:       ruleID,
				RuleProtocol: firstString(row, "RuleProtocol"),
				Port:         firstString(row, "Port"),
				SourceCidrIP: firstString(row, "SourceCidrIp"),
				Policy:       firstString(row, "Policy"),
				Remark:       firstString(row, "Remark"),
			})
		}
		total := intValue(data["TotalCount"])
		if len(rows) < pageSize || (total > 0 && len(out) >= total) {
			break
		}
	}
	return out, nil
}

// CreateSWASFirewallRule validates and creates a SWAS firewall rule.
// When sourceCidr is non-empty, it validates the CIDR and invokes
// CreateFirewallRules (the SWAS API supporting SourceCidrIp); otherwise it
// invokes CreateFirewallRule.
func (s *Service) CreateSWASFirewallRule(ctx context.Context, region, instanceID, protocol, port, sourceCidr, remark string) (string, error) {
	id := strings.TrimSpace(instanceID)
	if id == "" {
		return "", fmt.Errorf("缺少轻量应用服务器实例 ID")
	}
	swas, err := s.SWAS(region)
	if err != nil {
		return "", err
	}
	proto, normPort, err := validateSWASProtocolAndPort(protocol, port)
	if err != nil {
		return "", err
	}
	trimmedRegion := strings.TrimSpace(region)
	cleanRemark := strings.TrimSpace(remark)
	cleanCIDR := strings.TrimSpace(sourceCidr)

	if cleanCIDR != "" {
		normCIDR, err := normalizeAndValidateCIDR(cleanCIDR)
		if err != nil {
			return "", err
		}
		ruleObj := map[string]string{
			"RuleProtocol": proto,
			"Port":         normPort,
			"SourceCidrIp": normCIDR,
		}
		if cleanRemark != "" {
			ruleObj["Remark"] = cleanRemark
		}
		rulesJSON, _ := json.Marshal([]map[string]string{ruleObj})
		data, err := swas.Call(ctx, "CreateFirewallRules", map[string]string{
			"RegionId":      trimmedRegion,
			"InstanceId":    id,
			"FirewallRules": string(rulesJSON),
			"ClientToken":   sanitizeClientToken("swas-fws-" + nonce()),
		})
		if err != nil {
			return "", err
		}
		if arr, ok := data["FirewallRuleIds"].([]any); ok && len(arr) > 0 {
			if rid := strings.TrimSpace(stringValue(arr[0])); rid != "" {
				return rid, nil
			}
		}
		return firstString(data, "FirewallId", "RuleId"), nil
	}

	params := map[string]string{
		"RegionId":     trimmedRegion,
		"InstanceId":   id,
		"RuleProtocol": proto,
		"Port":         normPort,
		"ClientToken":  sanitizeClientToken("swas-fw-" + nonce()),
	}
	if cleanRemark != "" {
		params["Remark"] = cleanRemark
	}
	data, err := swas.Call(ctx, "CreateFirewallRule", params)
	if err != nil {
		return "", err
	}
	return firstString(data, "FirewallId", "RuleId"), nil
}

// DeleteSWASFirewallRule deletes a SWAS firewall rule by RuleId.
func (s *Service) DeleteSWASFirewallRule(ctx context.Context, region, instanceID, ruleID string) error {
	id := strings.TrimSpace(instanceID)
	rid := strings.TrimSpace(ruleID)
	if id == "" || rid == "" {
		return fmt.Errorf("缺少轻量应用服务器实例 ID 或防火墙规则 ID")
	}
	swas, err := s.SWAS(region)
	if err != nil {
		return err
	}
	_, err = swas.Call(ctx, "DeleteFirewallRule", map[string]string{
		"RegionId":    strings.TrimSpace(region),
		"InstanceId":  id,
		"RuleId":      rid,
		"ClientToken": sanitizeClientToken("swas-fdel-" + nonce()),
	})
	return err
}

func validateSWASProtocolAndPort(protocol, port string) (string, string, error) {
	proto := strings.ToUpper(strings.TrimSpace(protocol))
	switch proto {
	case "TCP", "UDP", "TCP+UDP", "ICMP":
	default:
		return "", "", fmt.Errorf("不支持的轻量防火墙协议 %q（仅支持 TCP、UDP、TCP+UDP、ICMP）", protocol)
	}
	if proto == "ICMP" {
		return proto, "-1/-1", nil
	}
	pr := strings.TrimSpace(port)
	if pr == "" {
		return "", "", fmt.Errorf("缺少端口范围（如 80 或 80/443）")
	}
	parts := strings.Split(pr, "/")
	if len(parts) == 1 {
		parts = []string{parts[0], parts[0]}
	}
	if len(parts) != 2 {
		return "", "", fmt.Errorf("端口范围格式应为 起始/结束（如 80/80 或 1/65535）")
	}
	a, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	b, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil || a < 1 || b > 65535 || a > b {
		return "", "", fmt.Errorf("端口范围必须在 1–65535 之间且起始不大于结束")
	}
	return proto, fmt.Sprintf("%d/%d", a, b), nil
}

func normalizeAndValidateCIDR(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("缺少来源网段 CIDR")
	}
	if !strings.Contains(s, "/") {
		if ip := net.ParseIP(s); ip != nil {
			if ip.To4() != nil {
				s += "/32"
			} else {
				s += "/128"
			}
		}
	}
	ip, ipNet, err := net.ParseCIDR(s)
	if err != nil || ip == nil || ipNet == nil {
		return "", fmt.Errorf("无效的来源 CIDR 网段 %q", raw)
	}
	return ipNet.String(), nil
}

func dedupeNonEmptyStrings(items []string) []string {
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, raw := range items {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if _, dup := seen[trimmed]; dup {
			continue
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	return out
}

func validTrafficBytes(n float64) bool { return n >= 0 && n < 9e18 && math.Trunc(n) == n }
