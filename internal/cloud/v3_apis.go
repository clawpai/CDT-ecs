package cloud

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
)

// --- 1. BSS Cash Coupons & Resource Packages (BssOpenApi 2017-12-14) ---

type CashCoupon struct {
	CashCouponID        int64   `json:"cashCouponId"`
	CashCouponNo        string  `json:"cashCouponNo"`
	NominalValue        float64 `json:"nominalValue"`
	Balance             float64 `json:"balance"`
	Currency            string  `json:"currency,omitempty"`
	Status              string  `json:"status"`
	GrantedTime         string  `json:"grantedTime,omitempty"`
	EffectiveTime       string  `json:"effectiveTime,omitempty"`
	ExpiryTime          string  `json:"expiryTime,omitempty"`
	ApplicableProducts  string  `json:"applicableProducts,omitempty"`
	ApplicableScenarios string  `json:"applicableScenarios,omitempty"`
	Description         string  `json:"description,omitempty"`
}

type ResourcePackageInstance struct {
	InstanceID          string   `json:"instanceId"`
	CommodityCode       string   `json:"commodityCode,omitempty"`
	PackageType         string   `json:"packageType,omitempty"`
	Region              string   `json:"region,omitempty"`
	Status              string   `json:"status,omitempty"`
	EffectiveTime       string   `json:"effectiveTime,omitempty"`
	ExpiryTime          string   `json:"expiryTime,omitempty"`
	TotalAmount         float64  `json:"totalAmount"`
	TotalAmountUnit     string   `json:"totalAmountUnit,omitempty"`
	RemainingAmount     float64  `json:"remainingAmount"`
	RemainingAmountUnit string   `json:"remainingAmountUnit,omitempty"`
	DeductType          string   `json:"deductType,omitempty"`
	Remark              string   `json:"remark,omitempty"`
	ApplicableProducts  []string `json:"applicableProducts,omitempty"`
}

func (s *Service) QueryCashCoupons(ctx context.Context, siteType string) ([]CashCoupon, error) {
	bss := s.WithSite(siteType).BSS
	result, err := bss.Call(ctx, "QueryCashCoupons", map[string]string{
		"EffectiveOrNot": "true",
	})
	if err != nil {
		return nil, err
	}
	currency := billingCurrency(siteType)
	rows := mapsAt(result, "Data.CashCoupon")
	out := make([]CashCoupon, 0, len(rows))
	for _, row := range rows {
		id := int64Value(row["CashCouponId"])
		no := firstString(row, "CashCouponNo")
		if id == 0 && no == "" {
			continue
		}
		out = append(out, CashCoupon{
			CashCouponID:        id,
			CashCouponNo:        no,
			NominalValue:        floatValue(row["NominalValue"]),
			Balance:             floatValue(row["Balance"]),
			Currency:            currency,
			Status:              firstString(row, "Status"),
			GrantedTime:         normalizeAliyunTime(firstString(row, "GrantedTime")),
			EffectiveTime:       normalizeAliyunTime(firstString(row, "EffectiveTime")),
			ExpiryTime:          normalizeAliyunTime(firstString(row, "ExpiryTime")),
			ApplicableProducts:  firstString(row, "ApplicableProducts"),
			ApplicableScenarios: firstString(row, "ApplicableScenarios"),
			Description:         firstString(row, "Description"),
		})
	}
	return out, nil
}

func (s *Service) QueryResourcePackageInstances(ctx context.Context, siteType string) ([]ResourcePackageInstance, error) {
	bss := s.WithSite(siteType).BSS
	out := make([]ResourcePackageInstance, 0)
	const pageSize = 100
	for page := 1; page <= 10; page++ {
		result, err := bss.Call(ctx, "QueryResourcePackageInstances", map[string]string{
			"PageNum":  strconv.Itoa(page),
			"PageSize": strconv.Itoa(pageSize),
		})
		if err != nil {
			return nil, err
		}
		rows := mapsAt(result, "Data.Instances.Instance")
		for _, row := range rows {
			id := firstString(row, "InstanceId")
			if id == "" {
				continue
			}
			out = append(out, ResourcePackageInstance{
				InstanceID:          id,
				CommodityCode:       firstString(row, "CommodityCode"),
				PackageType:         firstString(row, "PackageType"),
				Region:              firstString(row, "Region"),
				Status:              firstString(row, "Status"),
				EffectiveTime:       normalizeAliyunTime(firstString(row, "EffectiveTime")),
				ExpiryTime:          normalizeAliyunTime(firstString(row, "ExpiryTime")),
				TotalAmount:         floatValue(row["TotalAmount"]),
				TotalAmountUnit:     firstString(row, "TotalAmountUnit"),
				RemainingAmount:     floatValue(row["RemainingAmount"]),
				RemainingAmountUnit: firstString(row, "RemainingAmountUnit"),
				DeductType:          firstString(row, "DeductType"),
				Remark:              firstString(row, "Remark"),
				ApplicableProducts:  parseApplicableProducts(row["ApplicableProducts"]),
			})
		}
		total := firstInt(result, "Total")
		if data, ok := result["Data"].(map[string]any); ok {
			if dt := firstInt(data, "TotalCount"); dt > total {
				total = dt
			}
		}
		if len(rows) < pageSize || (total > 0 && len(out) >= total) {
			break
		}
	}
	return out, nil
}

func parseApplicableProducts(raw any) []string {
	m, ok := raw.(map[string]any)
	if !ok {
		return nil
	}
	arr, ok := m["Product"].([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		s := strings.TrimSpace(stringValue(item))
		if s == "" {
			continue
		}
		if strings.HasPrefix(s, "{") {
			var nested struct {
				Product []string `json:"Product"`
			}
			if json.Unmarshal([]byte(s), &nested) == nil && len(nested.Product) > 0 {
				for _, p := range nested.Product {
					if pt := strings.TrimSpace(p); pt != "" {
						out = append(out, pt)
					}
				}
				continue
			}
		}
		out = append(out, s)
	}
	return out
}

// --- 2. ECS System History Events (DescribeInstanceHistoryEvents) ---

type InstanceHistoryEvent struct {
	EventID          string `json:"eventId"`
	InstanceID       string `json:"instanceId"`
	ResourceType     string `json:"resourceType,omitempty"`
	EventTypeCode    int    `json:"eventTypeCode,omitempty"`
	EventType        string `json:"eventType"`
	CycleStatusCode  int    `json:"cycleStatusCode,omitempty"`
	CycleStatus      string `json:"cycleStatus"`
	EventPublishTime string `json:"eventPublishTime,omitempty"`
	NotBefore        string `json:"notBefore,omitempty"`
	EventFinishTime  string `json:"eventFinishTime,omitempty"`
	ImpactLevel      string `json:"impactLevel,omitempty"`
	Reason           string `json:"reason,omitempty"`
	DiskID           string `json:"diskId,omitempty"`
}

func chunkNonEmptyStrings(items []string, chunkSize int) [][]string {
	cleaned := make([]string, 0, len(items))
	for _, raw := range items {
		if trimmed := strings.TrimSpace(raw); trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}
	if len(cleaned) == 0 {
		return [][]string{nil}
	}
	chunks := make([][]string, 0, (len(cleaned)+chunkSize-1)/chunkSize)
	for start := 0; start < len(cleaned); start += chunkSize {
		end := start + chunkSize
		if end > len(cleaned) {
			end = len(cleaned)
		}
		chunks = append(chunks, cleaned[start:end])
	}
	return chunks
}

func (s *Service) DescribeInstanceHistoryEvents(ctx context.Context, region string, instanceIDs []string) ([]InstanceHistoryEvent, error) {
	ecs, err := s.ecsClient(region)
	if err != nil {
		return nil, err
	}
	out := make([]InstanceHistoryEvent, 0)
	for _, batch := range chunkNonEmptyStrings(instanceIDs, 100) {
		nextToken := ""
		for page := 0; page < 10; page++ {
			params := map[string]string{
				"RegionId":                   region,
				"ResourceType":               "instance",
				"InstanceEventCycleStatus.1": "Scheduled",
				"InstanceEventCycleStatus.2": "Inquiring",
				"InstanceEventCycleStatus.3": "Executing",
				"MaxResults":                 "100",
			}
			for i, id := range batch {
				params[fmt.Sprintf("ResourceId.%d", i+1)] = id
			}
			if nextToken != "" {
				params["NextToken"] = nextToken
			}
			result, err := ecs.Call(ctx, "DescribeInstanceHistoryEvents", params)
			if err != nil {
				return nil, err
			}
			for _, row := range mapsAt(result, "InstanceSystemEventSet.InstanceSystemEventType") {
				evID := firstString(row, "EventId")
				if evID == "" {
					continue
				}
				evType, evCode := "", 0
				if et, ok := row["EventType"].(map[string]any); ok {
					evType = firstString(et, "Name")
					evCode = firstInt(et, "Code")
				}
				cycName, cycCode := "", 0
				if cs, ok := row["EventCycleStatus"].(map[string]any); ok {
					cycName = firstString(cs, "Name")
					cycCode = firstInt(cs, "Code")
				}
				diskID := ""
				if ext, ok := row["ExtendedAttribute"].(map[string]any); ok {
					diskID = firstString(ext, "DiskId")
				}
				out = append(out, InstanceHistoryEvent{
					EventID:          evID,
					InstanceID:       firstString(row, "InstanceId"),
					ResourceType:     firstString(row, "ResourceType"),
					EventTypeCode:    evCode,
					EventType:        evType,
					CycleStatusCode:  cycCode,
					CycleStatus:      cycName,
					EventPublishTime: normalizeAliyunTime(firstString(row, "EventPublishTime")),
					NotBefore:        normalizeAliyunTime(firstString(row, "NotBefore")),
					EventFinishTime:  normalizeAliyunTime(firstString(row, "EventFinishTime")),
					ImpactLevel:      firstString(row, "ImpactLevel"),
					Reason:           firstString(row, "Reason"),
					DiskID:           diskID,
				})
			}
			nt := firstString(result, "NextToken")
			if nt == "" || nt == nextToken {
				break
			}
			nextToken = nt
		}
	}
	return out, nil
}

// --- 3. Spot Price Radar & Real-Time Price Quote ---

type SpotPricePoint struct {
	ZoneID       string  `json:"zoneId"`
	InstanceType string  `json:"instanceType"`
	NetworkType  string  `json:"networkType,omitempty"`
	IoOptimized  string  `json:"ioOptimized,omitempty"`
	Timestamp    string  `json:"timestamp"`
	OriginPrice  float64 `json:"originPrice"`
	SpotPrice    float64 `json:"spotPrice"`
	DiscountPct  float64 `json:"discountPct"`
	Currency     string  `json:"currency"`
}

func (s *Service) DescribeSpotPriceHistory(ctx context.Context, region, instanceType, zoneID, osType string, spotDuration int) ([]SpotPricePoint, error) {
	if strings.TrimSpace(instanceType) == "" {
		return nil, fmt.Errorf("缺少实例规格 InstanceType")
	}
	ecs, err := s.ecsClient(region)
	if err != nil {
		return nil, err
	}
	if osType == "" {
		osType = "linux"
	}
	if spotDuration < 0 || spotDuration > 1 {
		spotDuration = 1
	}
	now := time.Now().UTC()
	startTime := now.Add(-6 * time.Hour).Format("2006-01-02T15:04:05Z")
	endTime := now.Format("2006-01-02T15:04:05Z")
	out := make([]SpotPricePoint, 0)
	offset := 0
	for page := 0; page < 10; page++ {
		params := map[string]string{
			"RegionId":     region,
			"NetworkType":  "vpc",
			"IoOptimized":  "optimized",
			"InstanceType": strings.TrimSpace(instanceType),
			"OSType":       strings.ToLower(strings.TrimSpace(osType)),
			"SpotDuration": strconv.Itoa(spotDuration),
			"StartTime":    startTime,
			"EndTime":      endTime,
			"Offset":       strconv.Itoa(offset),
		}
		if strings.TrimSpace(zoneID) != "" {
			params["ZoneId"] = strings.TrimSpace(zoneID)
		}
		result, err := ecs.Call(ctx, "DescribeSpotPriceHistory", params)
		if err != nil {
			return nil, err
		}
		currency := firstString(result, "Currency")
		rows := mapsAt(result, "SpotPrices.SpotPriceType")
		for _, row := range rows {
			origin := floatValue(row["OriginPrice"])
			spot := floatValue(row["SpotPrice"])
			disc := 0.0
			if origin > 0 && spot >= 0 {
				disc = math.Round((spot/origin)*1000) / 10
			}
			out = append(out, SpotPricePoint{
				ZoneID:       firstString(row, "ZoneId"),
				InstanceType: firstString(row, "InstanceType"),
				NetworkType:  firstString(row, "NetworkType"),
				IoOptimized:  firstString(row, "IoOptimized"),
				Timestamp:    normalizeAliyunTime(firstString(row, "Timestamp")),
				OriginPrice:  origin,
				SpotPrice:    spot,
				DiscountPct:  disc,
				Currency:     currency,
			})
		}
		nextOffset := firstInt(result, "NextOffset")
		if len(rows) == 0 || nextOffset <= offset {
			break
		}
		offset = nextOffset
	}
	return out, nil
}

type PriceQuoteRequest struct {
	RegionID           string `json:"regionId"`
	ZoneID             string `json:"zoneId,omitempty"`
	InstanceType       string `json:"instanceType"`
	ImageID            string `json:"imageId,omitempty"`
	DiskCategory       string `json:"diskCategory,omitempty"`
	DiskSize           int    `json:"diskSize,omitempty"`
	Bandwidth          int    `json:"bandwidth,omitempty"`
	InternetChargeType string `json:"internetChargeType,omitempty"`
	SpotStrategy       string `json:"spotStrategy,omitempty"`
	SpotDuration       int    `json:"spotDuration,omitempty"`
	PriceUnit          string `json:"priceUnit,omitempty"`
	Period             int    `json:"period,omitempty"`
}

type PriceDetailItem struct {
	Resource      string  `json:"resource"`
	OriginalPrice float64 `json:"originalPrice"`
	DiscountPrice float64 `json:"discountPrice"`
	TradePrice    float64 `json:"tradePrice"`
}

type PriceQuote struct {
	Currency      string            `json:"currency"`
	OriginalPrice float64           `json:"originalPrice"`
	DiscountPrice float64           `json:"discountPrice"`
	TradePrice    float64           `json:"tradePrice"`
	PriceUnit     string            `json:"priceUnit"`
	Details       []PriceDetailItem `json:"details,omitempty"`
}

func (s *Service) DescribePrice(ctx context.Context, req PriceQuoteRequest) (*PriceQuote, error) {
	if strings.TrimSpace(req.InstanceType) == "" {
		return nil, fmt.Errorf("缺少实例规格 InstanceType")
	}
	ecs, err := s.ecsClient(req.RegionID)
	if err != nil {
		return nil, err
	}
	unit := strings.TrimSpace(req.PriceUnit)
	if unit == "" {
		unit = "Hour"
	}
	period := req.Period
	if period <= 0 {
		period = 1
	}
	netCharge := strings.TrimSpace(req.InternetChargeType)
	if netCharge == "" {
		netCharge = "PayByTraffic"
	}
	params := map[string]string{
		"RegionId":                req.RegionID,
		"ResourceType":            "instance",
		"InstanceType":            strings.TrimSpace(req.InstanceType),
		"InstanceNetworkType":     "vpc",
		"IoOptimized":             "optimized",
		"PriceUnit":               unit,
		"Period":                  strconv.Itoa(period),
		"Amount":                  "1",
		"InternetChargeType":      netCharge,
		"InternetMaxBandwidthOut": strconv.Itoa(max(0, min(100, req.Bandwidth))),
	}
	if z := strings.TrimSpace(req.ZoneID); z != "" {
		params["ZoneId"] = z
	}
	if img := strings.TrimSpace(req.ImageID); img != "" {
		params["ImageId"] = img
	}
	if cat := strings.TrimSpace(req.DiskCategory); cat != "" {
		params["SystemDisk.Category"] = cat
		if cat == "cloud_essd" {
			params["SystemDisk.PerformanceLevel"] = "PL0"
		}
	}
	if req.DiskSize > 0 {
		params["SystemDisk.Size"] = strconv.Itoa(req.DiskSize)
	}
	spot := normalizedSpotStrategy(req.SpotStrategy)
	if spot != "NoSpot" {
		params["SpotStrategy"] = spot
		if req.SpotDuration >= 0 && req.SpotDuration <= 1 {
			params["SpotDuration"] = strconv.Itoa(req.SpotDuration)
		}
	}
	result, err := ecs.Call(ctx, "DescribePrice", params)
	if err != nil {
		return nil, err
	}
	pi, _ := result["PriceInfo"].(map[string]any)
	priceMap, ok := pi["Price"].(map[string]any)
	if !ok || priceMap == nil {
		return nil, fmt.Errorf("询价接口未返回价格明细")
	}
	quote := &PriceQuote{
		Currency:      firstString(priceMap, "Currency"),
		OriginalPrice: floatValue(priceMap["OriginalPrice"]),
		DiscountPrice: floatValue(priceMap["DiscountPrice"]),
		TradePrice:    floatValue(priceMap["TradePrice"]),
		PriceUnit:     unit,
	}
	for _, item := range mapsAt(priceMap, "DetailInfos.DetailInfo") {
		quote.Details = append(quote.Details, PriceDetailItem{
			Resource:      firstString(item, "Resource"),
			OriginalPrice: floatValue(item["OriginalPrice"]),
			DiscountPrice: floatValue(item["DiscountPrice"]),
			TradePrice:    floatValue(item["TradePrice"]),
		})
	}
	return quote, nil
}

// --- 4. Security Group Rules Management ---

type SecurityGroupRule struct {
	RuleID             string `json:"securityGroupRuleId"`
	Direction          string `json:"direction"`
	IPProtocol         string `json:"ipProtocol"`
	PortRange          string `json:"portRange"`
	Policy             string `json:"policy"`
	Priority           string `json:"priority"`
	NicType            string `json:"nicType,omitempty"`
	SourceCidrIP       string `json:"sourceCidrIp,omitempty"`
	IPv6SourceCidrIP   string `json:"ipv6SourceCidrIp,omitempty"`
	SourceGroupID      string `json:"sourceGroupId,omitempty"`
	SourcePrefixListID string `json:"sourcePrefixListId,omitempty"`
	DestCidrIP         string `json:"destCidrIp,omitempty"`
	IPv6DestCidrIP     string `json:"ipv6DestCidrIp,omitempty"`
	DestGroupID        string `json:"destGroupId,omitempty"`
	DestPrefixListID   string `json:"destPrefixListId,omitempty"`
	Description        string `json:"description,omitempty"`
	CreateTime         string `json:"createTime,omitempty"`
}

func (s *Service) DescribeSecurityGroupRules(ctx context.Context, region, sgID, direction string) ([]SecurityGroupRule, error) {
	if strings.TrimSpace(sgID) == "" {
		return nil, fmt.Errorf("缺少安全组 ID")
	}
	ecs, err := s.ecsClient(region)
	if err != nil {
		return nil, err
	}
	out := make([]SecurityGroupRule, 0)
	nextToken := ""
	seen := map[string]bool{}
	for page := 0; page < 10; page++ {
		params := map[string]string{
			"RegionId":        region,
			"SecurityGroupId": strings.TrimSpace(sgID),
			"MaxResults":      "500",
		}
		if d := strings.ToLower(strings.TrimSpace(direction)); d == "ingress" || d == "egress" {
			params["Direction"] = d
		}
		if nextToken != "" {
			params["NextToken"] = nextToken
		}
		result, err := ecs.Call(ctx, "DescribeSecurityGroupAttribute", params)
		if err != nil {
			return nil, err
		}
		perms, _ := result["Permissions"].(map[string]any)
		if _, ok := perms["Permission"].([]any); !ok {
			return nil, fmt.Errorf("安全组响应缺少完整规则列表")
		}
		for _, row := range mapsAt(result, "Permissions.Permission") {
			out = append(out, SecurityGroupRule{
				RuleID:             firstString(row, "SecurityGroupRuleId"),
				Direction:          strings.ToLower(firstString(row, "Direction")),
				IPProtocol:         strings.ToUpper(firstString(row, "IpProtocol")),
				PortRange:          firstString(row, "PortRange"),
				Policy:             strings.ToLower(firstString(row, "Policy")),
				Priority:           firstString(row, "Priority"),
				NicType:            firstString(row, "NicType"),
				SourceCidrIP:       firstString(row, "SourceCidrIp"),
				IPv6SourceCidrIP:   firstString(row, "Ipv6SourceCidrIp"),
				SourceGroupID:      firstString(row, "SourceGroupId"),
				SourcePrefixListID: firstString(row, "SourcePrefixListId"),
				DestCidrIP:         firstString(row, "DestCidrIp"),
				IPv6DestCidrIP:     firstString(row, "Ipv6DestCidrIp"),
				DestGroupID:        firstString(row, "DestGroupId"),
				DestPrefixListID:   firstString(row, "DestPrefixListId"),
				Description:        firstString(row, "Description"),
				CreateTime:         normalizeAliyunTime(firstString(row, "CreateTime")),
			})
		}
		nt := firstString(result, "NextToken")
		if nt == "" {
			return out, nil
		}
		if seen[nt] {
			return nil, fmt.Errorf("安全组分页令牌重复")
		}
		seen[nt] = true
		nextToken = nt
	}
	return nil, fmt.Errorf("安全组规则分页未完成")
}

type SecurityGroupRuleSpec struct {
	IPProtocol  string `json:"ipProtocol"` // tcp | udp | icmp | icmpv6 | gre | all
	PortRange   string `json:"portRange"`  // e.g. "22/22", "80/443", "-1/-1"
	CIDR        string `json:"cidr"`       // IPv4 or IPv6 CIDR
	Policy      string `json:"policy"`     // accept | drop
	Priority    int    `json:"priority"`   // 1..100
	Description string `json:"description,omitempty"`
}

func validateSecurityGroupRuleSpec(spec SecurityGroupRuleSpec) (string, string, string, bool, error) {
	proto := strings.ToLower(strings.TrimSpace(spec.IPProtocol))
	switch proto {
	case "tcp", "udp", "icmp", "icmpv6", "gre", "all":
	default:
		return "", "", "", false, fmt.Errorf("不支持的协议 %q", spec.IPProtocol)
	}
	pr := strings.TrimSpace(spec.PortRange)
	if proto == "tcp" || proto == "udp" {
		parts := strings.Split(pr, "/")
		if len(parts) == 1 && parts[0] != "" {
			pr = parts[0] + "/" + parts[0]
			parts = []string{parts[0], parts[0]}
		}
		if len(parts) != 2 {
			return "", "", "", false, fmt.Errorf("端口范围格式应为 起始/结束（如 22/22）")
		}
		a, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
		b, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
		if err1 != nil || err2 != nil || a < 1 || b > 65535 || a > b {
			return "", "", "", false, fmt.Errorf("端口范围必须在 1–65535 之间且起始不大于结束")
		}
		pr = fmt.Sprintf("%d/%d", a, b)
	} else {
		pr = "-1/-1"
	}
	rawCIDR := strings.TrimSpace(spec.CIDR)
	if rawCIDR == "" {
		return "", "", "", false, fmt.Errorf("缺少授权网段 CIDR")
	}
	if !strings.Contains(rawCIDR, "/") {
		if ip := net.ParseIP(rawCIDR); ip != nil {
			if ip.To4() != nil {
				rawCIDR += "/32"
			} else {
				rawCIDR += "/128"
			}
		}
	}
	ip, ipNet, err := net.ParseCIDR(rawCIDR)
	if err != nil || ip == nil || ipNet == nil {
		return "", "", "", false, fmt.Errorf("无效的 CIDR 网段 %q", spec.CIDR)
	}
	isV6 := ip.To4() == nil
	return proto, pr, ipNet.String(), isV6, nil
}

func (s *Service) AuthorizeSecurityGroupRules(ctx context.Context, region, sgID, direction string, rules []SecurityGroupRuleSpec) error {
	if strings.TrimSpace(sgID) == "" || len(rules) == 0 {
		return fmt.Errorf("缺少安全组 ID 或规则内容")
	}
	ecs, err := s.ecsClient(region)
	if err != nil {
		return err
	}
	dir := strings.ToLower(strings.TrimSpace(direction))
	action := "AuthorizeSecurityGroup"
	if dir == "egress" {
		action = "AuthorizeSecurityGroupEgress"
	}
	params := map[string]string{
		"RegionId":        region,
		"SecurityGroupId": strings.TrimSpace(sgID),
		"ClientToken":     sanitizeClientToken("sg-" + nonce()),
	}
	for i, r := range rules {
		if i >= 100 {
			break
		}
		proto, pr, cidr, isV6, err := validateSecurityGroupRuleSpec(r)
		if err != nil {
			return err
		}
		policy := strings.ToLower(strings.TrimSpace(r.Policy))
		if policy != "drop" {
			policy = "accept"
		}
		prio := r.Priority
		if prio < 1 || prio > 100 {
			prio = 1
		}
		prefix := fmt.Sprintf("Permissions.%d.", i+1)
		params[prefix+"IpProtocol"] = proto
		params[prefix+"PortRange"] = pr
		params[prefix+"Policy"] = policy
		params[prefix+"Priority"] = strconv.Itoa(prio)
		params[prefix+"NicType"] = "intranet"
		if desc := strings.TrimSpace(r.Description); desc != "" {
			if rs := []rune(desc); len(rs) > 256 {
				desc = string(rs[:256])
			}
			params[prefix+"Description"] = desc
		}
		if dir == "egress" {
			if isV6 {
				params[prefix+"Ipv6DestCidrIp"] = cidr
			} else {
				params[prefix+"DestCidrIp"] = cidr
			}
		} else {
			if isV6 {
				params[prefix+"Ipv6SourceCidrIp"] = cidr
			} else {
				params[prefix+"SourceCidrIp"] = cidr
			}
		}
	}
	_, err = ecs.Call(ctx, action, params)
	return err
}

func (s *Service) RevokeSecurityGroupRuleByIDs(ctx context.Context, region, sgID, direction string, ruleIDs []string) error {
	if strings.TrimSpace(sgID) == "" || len(ruleIDs) == 0 {
		return fmt.Errorf("缺少安全组 ID 或规则 ID")
	}
	ecs, err := s.ecsClient(region)
	if err != nil {
		return err
	}
	action := "RevokeSecurityGroup"
	if strings.EqualFold(strings.TrimSpace(direction), "egress") {
		action = "RevokeSecurityGroupEgress"
	}
	params := map[string]string{
		"RegionId":        region,
		"SecurityGroupId": strings.TrimSpace(sgID),
		"ClientToken":     sanitizeClientToken("sgr-" + nonce()),
	}
	count := 0
	for _, id := range ruleIDs {
		if trimmed := strings.TrimSpace(id); trimmed != "" && count < 100 {
			count++
			params[fmt.Sprintf("SecurityGroupRuleId.%d", count)] = trimmed
		}
	}
	if count == 0 {
		return fmt.Errorf("缺少有效的安全组规则 ID")
	}
	_, err = ecs.Call(ctx, action, params)
	return err
}

// --- 5. Instance Attributes, AutoRelease, Snapshots & Disk Operations ---

type ModifyInstanceAttrRequest struct {
	InstanceName       string `json:"instanceName,omitempty"`
	Password           string `json:"password,omitempty"`
	DeletionProtection *bool  `json:"deletionProtection,omitempty"`
	Description        string `json:"description,omitempty"`
}

func (s *Service) ModifyInstanceAttribute(ctx context.Context, region, instanceID string, req ModifyInstanceAttrRequest) error {
	if strings.TrimSpace(instanceID) == "" {
		return fmt.Errorf("缺少实例 ID")
	}
	ecs, err := s.ecsClient(region)
	if err != nil {
		return err
	}
	params := map[string]string{
		"InstanceId": strings.TrimSpace(instanceID),
	}
	changed := 0
	if name := strings.TrimSpace(req.InstanceName); name != "" {
		if strings.HasPrefix(strings.ToLower(name), "http://") || strings.HasPrefix(strings.ToLower(name), "https://") || len([]rune(name)) < 2 || len([]rune(name)) > 128 {
			return fmt.Errorf("实例名称长度需在 2–128 字符之间且不能以 http(s):// 开头")
		}
		params["InstanceName"] = name
		changed++
	}
	if req.Password != "" {
		if err := validateECSPassword(req.Password); err != nil {
			return err
		}
		params["Password"] = req.Password
		changed++
	}
	if req.DeletionProtection != nil {
		params["DeletionProtection"] = strconv.FormatBool(*req.DeletionProtection)
		changed++
	}
	if desc := strings.TrimSpace(req.Description); desc != "" {
		params["Description"] = desc
		changed++
	}
	if changed == 0 {
		return fmt.Errorf("未提供任何需要修改的实例属性")
	}
	_, err = ecs.Call(ctx, "ModifyInstanceAttribute", params)
	return err
}

func validateECSPassword(pw string) error {
	if len(pw) < 8 || len(pw) > 30 {
		return fmt.Errorf("实例密码长度必须在 8–30 个字符之间")
	}
	var upper, lower, digit, special int
	for _, r := range pw {
		switch {
		case r >= 'A' && r <= 'Z':
			upper = 1
		case r >= 'a' && r <= 'z':
			lower = 1
		case r >= '0' && r <= '9':
			digit = 1
		case r >= 33 && r <= 126:
			special = 1
		default:
			return fmt.Errorf("实例密码包含不支持的字符")
		}
	}
	if upper+lower+digit+special < 3 {
		return fmt.Errorf("实例密码需至少包含大写字母、小写字母、数字和特殊字符中的 3 种")
	}
	return nil
}

func (s *Service) ModifyInstanceAutoReleaseTime(ctx context.Context, region, instanceID, releaseTimeUTC string) error {
	if strings.TrimSpace(instanceID) == "" {
		return fmt.Errorf("缺少实例 ID")
	}
	ecs, err := s.ecsClient(region)
	if err != nil {
		return err
	}
	params := map[string]string{
		"RegionId":   region,
		"InstanceId": strings.TrimSpace(instanceID),
	}
	if trimmed := strings.TrimSpace(releaseTimeUTC); trimmed != "" {
		t, ok := ParseAliyunTime(trimmed)
		if !ok {
			return fmt.Errorf("自动释放时间格式无效（需 ISO 8601 UTC 格式）")
		}
		now := time.Now().UTC()
		t = t.UTC().Truncate(time.Minute)
		if !t.After(now.Add(30 * time.Minute)) {
			return fmt.Errorf("自动释放时间必须至少晚于当前时间 30 分钟")
		}
		if t.After(now.AddDate(3, 0, 0)) {
			return fmt.Errorf("自动释放时间不能超过 3 年")
		}
		params["AutoReleaseTime"] = t.Format("2006-01-02T15:04:05Z")
	}
	_, err = ecs.Call(ctx, "ModifyInstanceAutoReleaseTime", params)
	return err
}

type InstanceDisk struct {
	PerformanceLevel string `json:"performanceLevel,omitempty"`
	MinGiB           int    `json:"minGib"`
	MaxGiB           int    `json:"maxGib"`
	Online           bool   `json:"online"`
	DiskID           string `json:"diskId"`
	DiskName         string `json:"diskName,omitempty"`
	Type             string `json:"type"` // system | data
	Category         string `json:"category,omitempty"`
	SizeGiB          int    `json:"sizeGib"`
	Status           string `json:"status,omitempty"`
	ChargeType       string `json:"chargeType,omitempty"`
}

func (s *Service) DescribeInstanceDisks(ctx context.Context, region, instanceID string) ([]InstanceDisk, error) {
	if strings.TrimSpace(instanceID) == "" {
		return nil, fmt.Errorf("缺少实例 ID")
	}
	ecs, err := s.ecsClient(region)
	if err != nil {
		return nil, err
	}
	data, err := ecs.Call(ctx, "DescribeDisks", map[string]string{
		"RegionId":   region,
		"InstanceId": strings.TrimSpace(instanceID),
		"MaxResults": "100",
	})
	if err != nil {
		return nil, err
	}
	out := make([]InstanceDisk, 0)
	for _, row := range mapsAt(data, "Disks.Disk") {
		id := firstString(row, "DiskId")
		if id == "" {
			continue
		}
		d := InstanceDisk{
			PerformanceLevel: firstString(row, "PerformanceLevel"),
			DiskID:           id,
			DiskName:         firstString(row, "DiskName"),
			Type:             strings.ToLower(firstString(row, "Type")),
			Category:         firstString(row, "Category"),
			SizeGiB:          intValue(row["Size"]),
			Status:           firstString(row, "Status"),
			ChargeType:       firstString(row, "DiskChargeType"),
		}
		d.MinGiB, d.MaxGiB, d.Online = d.ResizeBounds()
		out = append(out, d)
	}
	return out, nil
}

type SnapshotInfo struct {
	SnapshotID     string `json:"snapshotId"`
	SnapshotName   string `json:"snapshotName,omitempty"`
	Description    string `json:"description,omitempty"`
	SourceDiskID   string `json:"sourceDiskId,omitempty"`
	SourceDiskSize int    `json:"sourceDiskSize"`
	SourceDiskType string `json:"sourceDiskType,omitempty"`
	Status         string `json:"status"`
	Progress       string `json:"progress,omitempty"`
	Usage          string `json:"usage,omitempty"`
	Category       string `json:"category,omitempty"`
	RetentionDays  int    `json:"retentionDays,omitempty"`
	Encrypted      bool   `json:"encrypted,omitempty"`
	CreationTime   string `json:"creationTime,omitempty"`
}

func (s *Service) CreateSnapshot(ctx context.Context, region, diskID, name, desc string, retentionDays int) (string, error) {
	if strings.TrimSpace(diskID) == "" {
		return "", fmt.Errorf("缺少云盘 ID")
	}
	if retentionDays < 1 || retentionDays > 65536 {
		return "", fmt.Errorf("为防止遗忘产生孤儿快照费用，保留天数必须在 1–65536 天之间（推荐 1–7 天）")
	}
	cleanName := strings.TrimSpace(name)
	if cleanName != "" {
		low := strings.ToLower(cleanName)
		if strings.HasPrefix(low, "auto") || strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") {
			return "", fmt.Errorf("快照名称不能以 auto、http:// 或 https:// 开头")
		}
		if len([]rune(cleanName)) < 2 || len([]rune(cleanName)) > 128 {
			return "", fmt.Errorf("快照名称长度需在 2–128 字符之间")
		}
	}
	ecs, err := s.ecsClient(region)
	if err != nil {
		return "", err
	}
	params := map[string]string{
		"DiskId":        strings.TrimSpace(diskID),
		"RetentionDays": strconv.Itoa(retentionDays),
		"Category":      "Standard",
		"ClientToken":   sanitizeClientToken("snap-" + nonce()),
	}
	if cleanName != "" {
		params["SnapshotName"] = cleanName
	}
	if d := strings.TrimSpace(desc); d != "" {
		params["Description"] = d
	}
	result, err := ecs.Call(ctx, "CreateSnapshot", params)
	if err != nil {
		return "", err
	}
	snapID := firstString(result, "SnapshotId")
	if snapID == "" {
		return "", fmt.Errorf("创建快照未返回 SnapshotId")
	}
	return snapID, nil
}

func (s *Service) DescribeDiskSnapshots(ctx context.Context, region, instanceID, diskID string) ([]SnapshotInfo, error) {
	ecs, err := s.ecsClient(region)
	if err != nil {
		return nil, err
	}
	out := make([]SnapshotInfo, 0)
	nextToken := ""
	for page := 0; page < 10; page++ {
		params := map[string]string{
			"RegionId":   region,
			"MaxResults": "100",
		}
		if strings.TrimSpace(instanceID) != "" {
			params["InstanceId"] = strings.TrimSpace(instanceID)
		}
		if strings.TrimSpace(diskID) != "" {
			params["DiskId"] = strings.TrimSpace(diskID)
		}
		if nextToken != "" {
			params["NextToken"] = nextToken
		}
		result, err := ecs.Call(ctx, "DescribeSnapshots", params)
		if err != nil {
			return nil, err
		}
		for _, row := range mapsAt(result, "Snapshots.Snapshot") {
			snapID := firstString(row, "SnapshotId")
			if snapID == "" {
				continue
			}
			out = append(out, SnapshotInfo{
				SnapshotID:     snapID,
				SnapshotName:   firstString(row, "SnapshotName"),
				Description:    firstString(row, "Description"),
				SourceDiskID:   firstString(row, "SourceDiskId"),
				SourceDiskSize: intValue(row["SourceDiskSize"]),
				SourceDiskType: strings.ToLower(firstString(row, "SourceDiskType")),
				Status:         strings.ToLower(firstString(row, "Status")),
				Progress:       firstString(row, "Progress"),
				Usage:          strings.ToLower(firstString(row, "Usage")),
				Category:       strings.ToLower(firstString(row, "Category")),
				RetentionDays:  intValue(row["RetentionDays"]),
				Encrypted:      boolField(row["Encrypted"]),
				CreationTime:   normalizeAliyunTime(firstString(row, "CreationTime")),
			})
		}
		nt := firstString(result, "NextToken")
		if nt == "" || nt == nextToken {
			break
		}
		nextToken = nt
	}
	return out, nil
}

func (s *Service) ResetDisk(ctx context.Context, region, diskID, snapshotID string) error {
	if strings.TrimSpace(diskID) == "" || strings.TrimSpace(snapshotID) == "" {
		return fmt.Errorf("缺少云盘 ID 或快照 ID")
	}
	ecs, err := s.ecsClient(region)
	if err != nil {
		return err
	}
	_, err = ecs.Call(ctx, "ResetDisk", map[string]string{
		"DiskId":     strings.TrimSpace(diskID),
		"SnapshotId": strings.TrimSpace(snapshotID),
	})
	return err
}

type ReplaceSystemDiskRequest struct {
	ImageID         string `json:"imageId"`
	DiskSize        int    `json:"diskSize,omitempty"`
	Password        string `json:"password,omitempty"`
	PasswordInherit bool   `json:"passwordInherit,omitempty"`
	KeyPairName     string `json:"keyPairName,omitempty"`
}

func (s *Service) ReplaceSystemDisk(ctx context.Context, region, instanceID string, req ReplaceSystemDiskRequest) (string, error) {
	if strings.TrimSpace(instanceID) == "" || strings.TrimSpace(req.ImageID) == "" {
		return "", fmt.Errorf("缺少实例 ID 或目标镜像 ID")
	}
	if req.Password != "" {
		if err := validateECSPassword(req.Password); err != nil {
			return "", err
		}
	}
	ecs, err := s.ecsClient(region)
	if err != nil {
		return "", err
	}
	params := map[string]string{
		"InstanceId":  strings.TrimSpace(instanceID),
		"ImageId":     strings.TrimSpace(req.ImageID),
		"ClientToken": sanitizeClientToken("rsd-" + nonce()),
	}
	if req.DiskSize > 0 {
		params["SystemDisk.Size"] = strconv.Itoa(req.DiskSize)
	}
	if req.PasswordInherit {
		params["PasswordInherit"] = "true"
	} else if req.Password != "" {
		params["Password"] = req.Password
	}
	if kp := strings.TrimSpace(req.KeyPairName); kp != "" {
		params["KeyPairName"] = kp
	}
	result, err := ecs.Call(ctx, "ReplaceSystemDisk", params)
	if err != nil {
		return "", err
	}
	return firstString(result, "DiskId"), nil
}

// --- 6. Cloud Assistant (DescribeCloudAssistantStatus / RunCommand / DescribeInvocationResults) ---

type CloudAssistantInstanceStatus struct {
	InstanceID            string `json:"instanceId"`
	Installed             bool   `json:"installed"`
	Version               string `json:"version,omitempty"`
	OSType                string `json:"osType,omitempty"`
	SupportSessionManager bool   `json:"supportSessionManager,omitempty"`
}

func (s *Service) DescribeCloudAssistantStatus(ctx context.Context, region string, instanceIDs []string) ([]CloudAssistantInstanceStatus, error) {
	ecs, err := s.ecsClient(region)
	if err != nil {
		return nil, err
	}
	out := make([]CloudAssistantInstanceStatus, 0)
	for _, batch := range chunkNonEmptyStrings(instanceIDs, 100) {
		params := map[string]string{"RegionId": region}
		for i, id := range batch {
			params[fmt.Sprintf("InstanceId.%d", i+1)] = id
		}
		result, err := ecs.Call(ctx, "DescribeCloudAssistantStatus", params)
		if err != nil {
			return nil, err
		}
		rows := mapsAt(result, "InstanceCloudAssistantStatusSet.InstanceCloudAssistantStatus")
		for _, row := range rows {
			out = append(out, CloudAssistantInstanceStatus{
				InstanceID:            firstString(row, "InstanceId"),
				Installed:             boolField(row["CloudAssistantStatus"]),
				Version:               firstString(row, "CloudAssistantVersion"),
				OSType:                firstString(row, "OSType"),
				SupportSessionManager: boolField(row["SupportSessionManager"]),
			})
		}
	}
	return out, nil
}

type RunCommandRequest struct {
	InstanceID string
	Script     string
	Type       string // RunShellScript | RunPowerShellScript | RunBatScript
	TimeoutSec int
	Name       string
}

func (s *Service) RunCommand(ctx context.Context, region string, req RunCommandRequest) (string, string, error) {
	if strings.TrimSpace(req.InstanceID) == "" || strings.TrimSpace(req.Script) == "" {
		return "", "", fmt.Errorf("缺少实例 ID 或脚本内容")
	}
	encoded := base64.StdEncoding.EncodeToString([]byte(req.Script))
	if len(encoded) > 24576 {
		return "", "", fmt.Errorf("云助手脚本 Base64 长度超过 24 KB 限制")
	}
	cmdType := strings.TrimSpace(req.Type)
	if cmdType == "" {
		cmdType = "RunShellScript"
	}
	timeoutSec := req.TimeoutSec
	if timeoutSec <= 0 {
		timeoutSec = 60
	}
	if timeoutSec > 300 {
		timeoutSec = 300
	}
	ecs, err := s.ecsClient(region)
	if err != nil {
		return "", "", err
	}
	params := map[string]string{
		"RegionId":        region,
		"Type":            cmdType,
		"CommandContent":  encoded,
		"ContentEncoding": "Base64",
		"InstanceId.1":    strings.TrimSpace(req.InstanceID),
		"Timeout":         strconv.Itoa(timeoutSec),
		"RepeatMode":      "Once",
		"KeepCommand":     "false",
		"ClientToken":     sanitizeClientToken("cmd-" + nonce()),
	}
	if name := strings.TrimSpace(req.Name); name != "" {
		params["Name"] = name
	}
	result, err := ecs.Call(ctx, "RunCommand", params)
	if err != nil {
		return "", "", err
	}
	return firstString(result, "InvokeId"), firstString(result, "CommandId"), nil
}

type CommandInvocationResult struct {
	InvokeID         string `json:"invokeId"`
	CommandID        string `json:"commandId,omitempty"`
	InstanceID       string `json:"instanceId"`
	InvocationStatus string `json:"invocationStatus"`
	ExitCode         *int   `json:"exitCode,omitempty"`
	Output           string `json:"output"`
	Dropped          int    `json:"dropped,omitempty"`
	ErrorCode        string `json:"errorCode,omitempty"`
	ErrorInfo        string `json:"errorInfo,omitempty"`
	StartTime        string `json:"startTime,omitempty"`
	FinishTime       string `json:"finishTime,omitempty"`
}

func (s *Service) DescribeInvocationResults(ctx context.Context, region, invokeID, instanceID string) ([]CommandInvocationResult, error) {
	ecs, err := s.ecsClient(region)
	if err != nil {
		return nil, err
	}
	params := map[string]string{
		"RegionId":        region,
		"ContentEncoding": "Base64",
		"IncludeOutput":   "true",
		"MaxResults":      "20",
	}
	if strings.TrimSpace(invokeID) != "" {
		params["InvokeId"] = strings.TrimSpace(invokeID)
	}
	if strings.TrimSpace(instanceID) != "" {
		params["InstanceId"] = strings.TrimSpace(instanceID)
	}
	result, err := ecs.Call(ctx, "DescribeInvocationResults", params)
	if err != nil {
		return nil, err
	}
	rows := mapsAt(result, "Invocation.InvocationResults.InvocationResult")
	out := make([]CommandInvocationResult, 0, len(rows))
	for _, row := range rows {
		rawOut := firstString(row, "Output")
		decoded := rawOut
		if rawOut != "" {
			if b, decErr := base64.StdEncoding.DecodeString(rawOut); decErr == nil {
				decoded = string(b)
			}
		}
		var exitPtr *int
		if rawCode, ok := row["ExitCode"]; ok && rawCode != nil {
			ec := intValue(rawCode)
			exitPtr = &ec
		}
		out = append(out, CommandInvocationResult{
			InvokeID:         firstString(row, "InvokeId"),
			CommandID:        firstString(row, "CommandId"),
			InstanceID:       firstString(row, "InstanceId"),
			InvocationStatus: firstString(row, "InvocationStatus"),
			ExitCode:         exitPtr,
			Output:           decoded,
			Dropped:          intValue(row["Dropped"]),
			ErrorCode:        firstString(row, "ErrorCode"),
			ErrorInfo:        firstString(row, "ErrorInfo"),
			StartTime:        normalizeAliyunTime(firstString(row, "StartTime")),
			FinishTime:       normalizeAliyunTime(firstString(row, "FinishTime")),
		})
	}
	return out, nil
}

// --- 7. Real-Time CMS Metrics (DescribeMetricLast, acs_ecs_dashboard) ---

type MetricLastPoint struct {
	InstanceID string   `json:"instanceId"`
	Timestamp  int64    `json:"timestamp"`
	Average    *float64 `json:"average,omitempty"`
	Maximum    *float64 `json:"maximum,omitempty"`
	Minimum    *float64 `json:"minimum,omitempty"`
}

func (s *Service) cmsClient(region string) (*RPCClient, error) {
	if s == nil || s.CMS == nil {
		return nil, fmt.Errorf("CMS client is not configured")
	}
	trimmed := strings.TrimSpace(region)
	if s.CMS.hasCustomEndpoint() || trimmed == "" {
		return s.CMS, nil
	}
	if !app.ValidRegionID(trimmed) {
		return nil, fmt.Errorf("无效的阿里云地域标识: %q", region)
	}
	clone := *s.CMS
	ep := "https://metrics." + trimmed + ".aliyuncs.com/"
	clone.Endpoint = ep
	clone.defaultEndpoint = ep
	return &clone, nil
}

func (s *Service) DescribeMetricLast(ctx context.Context, region, metricName string, instanceIDs []string) (map[string]MetricLastPoint, error) {
	if strings.TrimSpace(metricName) == "" {
		return nil, fmt.Errorf("缺少监控指标名称")
	}
	cms, err := s.cmsClient(region)
	if err != nil {
		return nil, err
	}
	out := make(map[string]MetricLastPoint)
	endMS := time.Now().UnixMilli()
	startMS := endMS - int64((10*time.Minute)/time.Millisecond)
	for offset := 0; offset < len(instanceIDs); offset += 50 {
		end := offset + 50
		if end > len(instanceIDs) {
			end = len(instanceIDs)
		}
		dims := make([]map[string]string, 0, end-offset)
		for _, id := range instanceIDs[offset:end] {
			if trimmed := strings.TrimSpace(id); trimmed != "" {
				dims = append(dims, map[string]string{"instanceId": trimmed})
			}
		}
		if len(dims) == 0 {
			continue
		}
		dimJSON, _ := json.Marshal(dims)
		nextToken := ""
		for page := 0; page < 5; page++ {
			params := map[string]string{
				"Namespace":  "acs_ecs_dashboard",
				"MetricName": strings.TrimSpace(metricName),
				"Dimensions": string(dimJSON),
				"Period":     "60",
				"StartTime":  strconv.FormatInt(startMS, 10),
				"EndTime":    strconv.FormatInt(endMS, 10),
				"Length":     "1000",
			}
			if nextToken != "" {
				params["NextToken"] = nextToken
			}
			result, err := cms.Call(ctx, "DescribeMetricLast", params)
			if err != nil {
				return nil, err
			}
			points, err := metricPoints(result["Datapoints"])
			if err != nil {
				break
			}
			for _, pt := range points {
				instID := firstString(pt, "instanceId")
				if instID == "" {
					continue
				}
				ts := int64Value(pt["timestamp"])
				valPtr := func(key string) *float64 {
					raw, ok := pt[key]
					if !ok || raw == nil {
						return nil
					}
					v := floatValue(raw)
					if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 100 {
						return nil
					}
					v = math.Round(v*10) / 10
					return &v
				}
				avg := valPtr("Average")
				if avg == nil {
					avg = valPtr("Value")
				}
				if existing, ok := out[instID]; ok && existing.Timestamp >= ts {
					continue
				}
				out[instID] = MetricLastPoint{
					InstanceID: instID,
					Timestamp:  ts,
					Average:    avg,
					Maximum:    valPtr("Maximum"),
					Minimum:    valPtr("Minimum"),
				}
			}
			nt := firstString(result, "NextToken")
			if nt == "" || nt == nextToken {
				break
			}
			nextToken = nt
		}
	}
	return out, nil
}

// --- Targeted Single-Resource Pre-Delete Verification Helpers ---

func (s *Service) DescribeEIPByID(ctx context.Context, region, allocID string) (*OrphanEIP, bool, error) {
	eip, err := s.eipClient(region)
	if err != nil {
		return nil, false, err
	}
	data, err := eip.Call(ctx, "DescribeEipAddresses", map[string]string{
		"RegionId":     region,
		"AllocationId": strings.TrimSpace(allocID),
	})
	if err != nil {
		return nil, false, err
	}
	for _, row := range mapsAt(data, "EipAddresses.EipAddress") {
		if firstString(row, "AllocationId") != strings.TrimSpace(allocID) {
			continue
		}
		if !strings.EqualFold(firstString(row, "Status"), "Available") || firstString(row, "InstanceId", "AssociatedInstanceId") != "" {
			return nil, false, nil
		}
		return &OrphanEIP{
			AllocationID:       strings.TrimSpace(allocID),
			IPAddress:          firstString(row, "IpAddress"),
			Name:               firstString(row, "Name"),
			ChargeType:         firstString(row, "ChargeType"),
			InternetChargeType: firstString(row, "InternetChargeType"),
			Bandwidth:          firstString(row, "Bandwidth"),
			BandwidthPackageID: firstString(row, "BandwidthPackageId"),
			AllocationTime:     firstString(row, "AllocationTime"),
			DeletionProtection: strings.EqualFold(firstString(row, "DeletionProtection"), "true"),
		}, true, nil
	}
	return nil, false, nil
}

func (s *Service) DescribeDiskByID(ctx context.Context, region, diskID string) (*OrphanDisk, bool, error) {
	ecs, err := s.ecsClient(region)
	if err != nil {
		return nil, false, err
	}
	idsJSON, _ := json.Marshal([]string{strings.TrimSpace(diskID)})
	data, err := ecs.Call(ctx, "DescribeDisks", map[string]string{
		"RegionId": region,
		"DiskIds":  string(idsJSON),
	})
	if err != nil {
		return nil, false, err
	}
	for _, row := range mapsAt(data, "Disks.Disk") {
		if firstString(row, "DiskId") != strings.TrimSpace(diskID) {
			continue
		}
		if !strings.EqualFold(firstString(row, "Status"), "Available") || firstString(row, "InstanceId") != "" {
			return nil, false, nil
		}
		portable := true
		if rawP, exists := row["Portable"]; exists && rawP != nil {
			portable = boolField(rawP)
		}
		return &OrphanDisk{
			DiskID:       strings.TrimSpace(diskID),
			DiskName:     firstString(row, "DiskName"),
			Category:     firstString(row, "Category"),
			SizeGiB:      intValue(row["Size"]),
			Type:         firstString(row, "Type"),
			ChargeType:   firstString(row, "DiskChargeType"),
			Portable:     portable,
			CreationTime: firstString(row, "CreationTime"),
			DetachedTime: firstString(row, "DetachedTime"),
		}, true, nil
	}
	return nil, false, nil
}

func (s *Service) DescribeSnapshotByID(ctx context.Context, region, snapshotID string) (*OrphanSnapshot, bool, error) {
	ecs, err := s.ecsClient(region)
	if err != nil {
		return nil, false, err
	}
	idsJSON, _ := json.Marshal([]string{strings.TrimSpace(snapshotID)})
	data, err := ecs.Call(ctx, "DescribeSnapshots", map[string]string{
		"RegionId":    region,
		"SnapshotIds": string(idsJSON),
	})
	if err != nil {
		return nil, false, err
	}
	for _, row := range mapsAt(data, "Snapshots.Snapshot") {
		if firstString(row, "SnapshotId") != strings.TrimSpace(snapshotID) {
			continue
		}
		return &OrphanSnapshot{
			SnapshotID:     strings.TrimSpace(snapshotID),
			SnapshotName:   firstString(row, "SnapshotName"),
			SourceDiskID:   firstString(row, "SourceDiskId"),
			SourceDiskSize: intValue(row["SourceDiskSize"]),
			Usage:          strings.ToLower(firstString(row, "Usage")),
			Category:       strings.ToLower(firstString(row, "Category")),
			SnapshotType:   strings.ToLower(firstString(row, "SnapshotType")),
			RetentionDays:  intValue(row["RetentionDays"]),
			CreationTime:   firstString(row, "CreationTime"),
		}, true, nil
	}
	return nil, false, nil
}

func int64Value(value any) int64 {
	switch v := value.(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case float64:
		return int64(v)
	case json.Number:
		n, _ := v.Int64()
		return n
	case string:
		n, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		return n
	}
	return 0
}

// EnsureVSwitchInVPC reuses an existing Available VSwitch in the given VPC+Zone,
// or allocates a non-overlapping /24 VSwitch within the VPC's CIDR block.
func (s *Service) EnsureVSwitchInVPC(ctx context.Context, region, vpcID, zone string) (string, error) {
	vpcClient, err := s.vpcClient(region)
	if err != nil {
		return "", err
	}
	res, err := vpcClient.Call(ctx, "DescribeVSwitches", map[string]string{
		"RegionId": region,
		"VpcId":    vpcID,
		"PageSize": "50",
	})
	if err != nil {
		return "", err
	}
	usedSubnets := map[string]bool{}
	for _, item := range mapsAt(res, "VSwitches.VSwitch") {
		if cidr := firstString(item, "CidrBlock"); cidr != "" {
			usedSubnets[cidr] = true
		}
		if firstString(item, "ZoneId") == zone && strings.EqualFold(firstString(item, "Status"), "Available") {
			if id := firstString(item, "VSwitchId"); id != "" {
				return id, nil
			}
		}
	}
	vpcCIDR := "192.168.0.0/16"
	if vRes, vErr := vpcClient.Call(ctx, "DescribeVpcs", map[string]string{"RegionId": region, "VpcId": vpcID}); vErr == nil {
		for _, item := range mapsAt(vRes, "Vpcs.Vpc") {
			if c := firstString(item, "CidrBlock"); c != "" {
				vpcCIDR = c
				break
			}
		}
	}
	candidates := candidateSubnetsForVPC(vpcCIDR, usedSubnets)
	for _, cand := range candidates {
		clientTok := sanitizeClientToken("vs-" + nonce())
		vs, cErr := callWithNetworkRetry(ctx, 4, func() (map[string]any, error) {
			return vpcClient.Call(ctx, "CreateVSwitch", map[string]string{
				"RegionId":    region,
				"VpcId":       vpcID,
				"ZoneId":      zone,
				"CidrBlock":   cand,
				"VSwitchName": "ecs-controller-fb",
				"ClientToken": clientTok,
			})
		})
		if cErr != nil {
			lower := strings.ToLower(cErr.Error())
			if strings.Contains(lower, "cidr") || strings.Contains(lower, "overlap") {
				continue
			}
			return "", cErr
		}
		if vsID := stringValue(vs["VSwitchId"]); vsID != "" {
			if wErr := s.waitVSwitchAvailable(ctx, vpcClient, region, vsID); wErr != nil {
				return "", wErr
			}
			return vsID, nil
		}
	}
	return "", fmt.Errorf("未能在 VPC %s (%s) 内分配可用交换机网段", vpcID, zone)
}

func candidateSubnetsForVPC(vpcCIDR string, usedSubnets map[string]bool) []string {
	var usedNets []*net.IPNet
	for cidr := range usedSubnets {
		if _, n, err := net.ParseCIDR(cidr); err == nil && n != nil {
			usedNets = append(usedNets, n)
		}
	}
	_, vpcNet, err := net.ParseCIDR(strings.TrimSpace(vpcCIDR))
	if err != nil || vpcNet == nil || vpcNet.IP.To4() == nil {
		_, vpcNet, _ = net.ParseCIDR("192.168.0.0/16")
	}
	ones, bits := vpcNet.Mask.Size()
	subMaskBits := 24
	if ones >= 24 {
		subMaskBits = ones + 2
		if subMaskBits > 28 {
			subMaskBits = 28
		}
	}
	if subMaskBits <= ones || bits != 32 {
		return nil
	}
	baseIP := vpcNet.IP.To4()
	baseU32 := uint32(baseIP[0])<<24 | uint32(baseIP[1])<<16 | uint32(baseIP[2])<<8 | uint32(baseIP[3])
	step := uint32(1) << uint(32-subMaskBits)
	count := uint32(1) << uint(subMaskBits-ones)
	if count > 256 {
		count = 256
	}
	out := make([]string, 0, 32)
	for i := uint32(0); i < count; i++ {
		addr := baseU32 + i*step
		ip := net.IPv4(byte(addr>>24), byte(addr>>16), byte(addr>>8), byte(addr))
		cand := fmt.Sprintf("%s/%d", ip.String(), subMaskBits)
		if usedSubnets[cand] {
			continue
		}
		_, candNet, cErr := net.ParseCIDR(cand)
		if cErr != nil || candNet == nil || !vpcNet.Contains(candNet.IP) {
			continue
		}
		overlap := false
		for _, u := range usedNets {
			if u.Contains(candNet.IP) || candNet.Contains(u.IP) {
				overlap = true
				break
			}
		}
		if !overlap {
			out = append(out, cand)
			if len(out) >= 32 {
				break
			}
		}
	}
	return out
}

// EffectiveCIDR returns the IPv4 or IPv6 CIDR matching the rule's direction.
func (r SecurityGroupRule) EffectiveCIDR(direction string) string {
	if strings.EqualFold(strings.TrimSpace(direction), "egress") {
		if strings.TrimSpace(r.DestCidrIP) != "" {
			return strings.TrimSpace(r.DestCidrIP)
		}
		return strings.TrimSpace(r.IPv6DestCidrIP)
	}
	if strings.TrimSpace(r.SourceCidrIP) != "" {
		return strings.TrimSpace(r.SourceCidrIP)
	}
	return strings.TrimSpace(r.IPv6SourceCidrIP)
}
