package server

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/notify"
)

func (s *Server) serviceForAccount(a app.Account) *cloud.Service {
	cli := s.clientForAccount(a)
	if svc, ok := cli.(*cloud.Service); ok && svc != nil {
		return svc
	}
	if a.AccessKeyID == "" || a.AccessKeySecret == "" {
		return nil
	}
	return cloud.NewRPCService(a.AccessKeyID, a.AccessKeySecret, a.RegionID).WithSite(a.SiteType)
}

func (s *Server) serviceForGroup(g app.AccountGroup) *cloud.Service {
	if s.CloudFactory != nil {
		if g.AccessKeyID == "" || g.AccessKeySecret == "" {
			return nil
		}
		if svc, ok := s.CloudFactory(app.Account{
			AccessKeyID:     g.AccessKeyID,
			AccessKeySecret: g.AccessKeySecret,
			RegionID:        g.RegionID,
			SiteType:        g.SiteType,
		}).(*cloud.Service); ok && svc != nil {
			return svc.WithSite(g.SiteType)
		}
		return nil
	}
	if s.Cloud != nil {
		if svc, ok := s.Cloud.(*cloud.Service); ok && svc != nil {
			return svc.WithSite(g.SiteType)
		}
	}
	if g.AccessKeyID == "" || g.AccessKeySecret == "" {
		return nil
	}
	return cloud.NewRPCService(g.AccessKeyID, g.AccessKeySecret, g.RegionID).WithSite(g.SiteType)
}

func (s *Server) groupByKey(groupKey string) (*app.AccountGroup, error) {
	groups, err := s.Store.LoadGroups()
	if err != nil {
		return nil, err
	}
	for i := range groups {
		if groups[i].GroupKey == groupKey {
			g := groups[i]
			return &g, nil
		}
	}
	return nil, fmt.Errorf("账号组不存在")
}

// A1: Cash coupons, Resource packages, and PrePaid ECS expiry overview.
func (s *Server) getAccountAssets(w http.ResponseWriter, r *http.Request, data map[string]any) {
	groupKey := strings.TrimSpace(stringValue(data["groupKey"]))
	if groupKey == "" {
		groupKey = strings.TrimSpace(r.URL.Query().Get("groupKey"))
	}
	forceRefresh := truthy(data["refresh"]) || r.URL.Query().Get("refresh") == "1"
	groups, err := s.Store.LoadGroups()
	if err != nil {
		s.error(w, http.StatusInternalServerError, "读取账号组失败")
		return
	}
	accounts, _ := s.Store.LoadAccounts(false)

	type assetGroup struct {
		GroupKey  string                          `json:"groupKey"`
		Remark    string                          `json:"remark"`
		SiteType  string                          `json:"siteType"`
		Coupons   []cloud.CashCoupon              `json:"coupons"`
		Packages  []cloud.ResourcePackageInstance `json:"packages"`
		Warnings  []string                        `json:"warnings,omitempty"`
		FetchedAt int64                           `json:"fetchedAt"`
	}
	type expiringECS struct {
		AccountID          int64  `json:"accountId"`
		InstanceID         string `json:"instanceId"`
		InstanceName       string `json:"instanceName"`
		RegionID           string `json:"regionId"`
		InstanceChargeType string `json:"instanceChargeType"`
		ExpiredTime        string `json:"expiredTime"`
		DaysLeft           int    `json:"daysLeft"`
		AutoReleaseTime    string `json:"autoReleaseTime,omitempty"`
		DeletionProtection bool   `json:"deletionProtection"`
	}

	nowBJ := app.BillingNow(time.Now())
	expiring := make([]expiringECS, 0)
	for _, a := range accounts {
		if groupKey != "" && a.GroupKey != groupKey {
			continue
		}
		if a.ExpiredTime != "" && strings.EqualFold(a.InstanceChargeType, "PrePaid") {
			days := -1
			if exp, ok := cloud.ParseAliyunTime(a.ExpiredTime); ok {
				days = int(math.Ceil(exp.Sub(nowBJ).Hours() / 24))
			}
			expiring = append(expiring, expiringECS{
				AccountID:          a.ID,
				InstanceID:         a.InstanceID,
				InstanceName:       fallback(a.InstanceName, a.InstanceID),
				RegionID:           a.RegionID,
				InstanceChargeType: a.InstanceChargeType,
				ExpiredTime:        a.ExpiredTime,
				DaysLeft:           days,
				AutoReleaseTime:    a.AutoReleaseTime,
				DeletionProtection: a.DeletionProtection,
			})
		}
	}
	sort.Slice(expiring, func(i, j int) bool { return expiring[i].DaysLeft < expiring[j].DaysLeft })

	seen := map[string]bool{}
	outGroups := make([]assetGroup, 0)
	for _, g := range groups {
		if groupKey != "" && g.GroupKey != groupKey {
			continue
		}
		if g.AccessKeyID == "" {
			continue
		}
		identity := app.AccountBillingIdentity(s.Store.Owner(g.AccessKeyID), g.AccessKeyID, g.SiteType)
		if seen[identity] {
			continue
		}
		seen[identity] = true
		scope := app.BillingScopeKey(g.AccessKeyID, g.SiteType)
		ag := assetGroup{
			GroupKey: g.GroupKey,
			Remark:   fallback(g.Remark, maskKey(g.AccessKeyID)),
			SiteType: app.NormalizeSiteType(g.SiteType),
			Coupons:  []cloud.CashCoupon{},
			Packages: []cloud.ResourcePackageInstance{},
		}
		svc := s.serviceForGroup(g)
		couponsCached := false
		packagesCached := false
		if !forceRefresh {
			if cached, ok := s.Store.GetSharedBillingCache(scope, "cash_coupons", "", 30*time.Minute); ok {
				if raw, err := marshalUnmarshal[[]cloud.CashCoupon](cached["coupons"]); err == nil {
					ag.Coupons = raw
					couponsCached = true
					if ts := int64(number(cached["fetched_at"], 0)); ts > ag.FetchedAt {
						ag.FetchedAt = ts
					}
				}
			}
			if cached, ok := s.Store.GetSharedBillingCache(scope, "resource_packages", "", 30*time.Minute); ok {
				if raw, err := marshalUnmarshal[[]cloud.ResourcePackageInstance](cached["packages"]); err == nil {
					ag.Packages = raw
					packagesCached = true
					if ts := int64(number(cached["fetched_at"], 0)); ts > ag.FetchedAt {
						ag.FetchedAt = ts
					}
				}
			}
		}
		if svc != nil && (forceRefresh || !couponsCached) {
			cCtx, cCancel := context.WithTimeout(r.Context(), 10*time.Second)
			coupons, cErr := svc.QueryCashCoupons(cCtx, g.SiteType)
			cCancel()
			if cErr != nil {
				ag.Warnings = append(ag.Warnings, "代金券查询失败: "+cErr.Error())
			} else {
				ag.Coupons = coupons
				ag.FetchedAt = time.Now().Unix()
				_ = s.Store.SetSharedBillingCache(scope, "cash_coupons", "", map[string]any{"coupons": coupons, "fetched_at": ag.FetchedAt})
			}
		}
		if svc != nil && (forceRefresh || !packagesCached) {
			pCtx, pCancel := context.WithTimeout(r.Context(), 10*time.Second)
			pkgs, pErr := svc.QueryResourcePackageInstances(pCtx, g.SiteType)
			pCancel()
			if pErr != nil {
				ag.Warnings = append(ag.Warnings, "资源包查询失败: "+pErr.Error())
			} else {
				ag.Packages = pkgs
				nowTs := time.Now().Unix()
				if nowTs > ag.FetchedAt {
					ag.FetchedAt = nowTs
				}
				_ = s.Store.SetSharedBillingCache(scope, "resource_packages", "", map[string]any{"packages": pkgs, "fetched_at": nowTs})
			}
		}
		outGroups = append(outGroups, ag)
	}
	s.json(w, http.StatusOK, map[string]any{
		"success":    true,
		"groups":     outGroups,
		"prepaidEcs": expiring,
		"queriedAt":  time.Now().Unix(),
	})
}

// A3: Real-time pre-creation price quote (DescribePrice).
func (s *Server) estimateECSPrice(w http.ResponseWriter, r *http.Request, data map[string]any) {
	groupKey := strings.TrimSpace(stringValue(data["accountGroupKey"]))
	if groupKey == "" {
		groupKey = strings.TrimSpace(stringValue(data["groupKey"]))
	}
	g, err := s.groupByKey(groupKey)
	if err != nil {
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}
	svc := s.serviceForGroup(*g)
	if svc == nil {
		s.cloudUnavailable(w)
		return
	}
	region := fallback(strings.TrimSpace(stringValue(data["regionId"])), g.RegionID)
	instType := strings.TrimSpace(stringValue(data["instanceType"]))
	if instType == "" {
		s.error(w, http.StatusBadRequest, "请先选择实例规格")
		return
	}
	diskCat := fallback(strings.TrimSpace(stringValue(data["systemDiskCategory"])), "cloud_essd")
	diskSize := number(data["systemDiskSize"], 20)
	if diskSize < 20 {
		diskSize = 20
	}
	bw := number(data["internetMaxBandwidthOut"], 100)
	netCharge := fallback(strings.TrimSpace(stringValue(data["internetChargeType"])), "PayByTraffic")
	spotStrategy := strings.TrimSpace(stringValue(data["spotStrategy"]))
	spotDuration := number(data["spotDuration"], 0)
	zoneID := strings.TrimSpace(stringValue(data["zoneId"]))
	pCtx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	quote, err := svc.DescribePrice(pCtx, cloud.PriceQuoteRequest{
		RegionID:           region,
		ZoneID:             zoneID,
		InstanceType:       instType,
		DiskCategory:       diskCat,
		DiskSize:           diskSize,
		Bandwidth:          bw,
		InternetChargeType: netCharge,
		SpotStrategy:       spotStrategy,
		SpotDuration:       spotDuration,
		PriceUnit:          "Hour",
	})
	if err != nil {
		s.error(w, http.StatusBadRequest, "官方询价失败: "+err.Error())
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "data": quote})
}

// A3: Multi-zone Spot Price Radar (DescribeSpotPriceHistory).
func (s *Server) getSpotPriceRadar(w http.ResponseWriter, r *http.Request, data map[string]any) {
	groupKey := strings.TrimSpace(stringValue(data["accountGroupKey"]))
	if groupKey == "" {
		groupKey = strings.TrimSpace(stringValue(data["groupKey"]))
	}
	g, err := s.groupByKey(groupKey)
	if err != nil {
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}
	svc := s.serviceForGroup(*g)
	if svc == nil {
		s.cloudUnavailable(w)
		return
	}
	region := fallback(strings.TrimSpace(stringValue(data["regionId"])), g.RegionID)
	instType := strings.TrimSpace(stringValue(data["instanceType"]))
	if instType == "" {
		s.error(w, http.StatusBadRequest, "请先选择实例规格")
		return
	}
	osType := "linux"
	if strings.Contains(strings.ToLower(stringValue(data["osKey"])+stringValue(data["osType"])), "win") {
		osType = "windows"
	}
	spotDuration := number(data["spotDuration"], 1)
	pCtx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	points, err := svc.DescribeSpotPriceHistory(pCtx, region, instType, "", osType, spotDuration)
	if err != nil {
		s.error(w, http.StatusBadRequest, "查询多可用区抢占价失败: "+err.Error())
		return
	}
	// Deduplicate to latest point per zone and sort cheapest-first.
	latestByZone := map[string]cloud.SpotPricePoint{}
	for _, pt := range points {
		cur, exists := latestByZone[pt.ZoneID]
		if !exists || pt.Timestamp >= cur.Timestamp {
			latestByZone[pt.ZoneID] = pt
		}
	}
	ranked := make([]cloud.SpotPricePoint, 0, len(latestByZone))
	for _, pt := range latestByZone {
		ranked = append(ranked, pt)
	}
	sort.Slice(ranked, func(i, j int) bool { return ranked[i].SpotPrice < ranked[j].SpotPrice })
	s.json(w, http.StatusOK, map[string]any{"success": true, "data": ranked})
}

// A4: Security Group Quick Rules Drawer + Temporary JIT Port Auto-Revocation + Home DDNS Sync.
func isHighRiskPortRange(portRange string) bool {
	risky := []int{22, 3389, 3306, 6379, 5432, 27017, 2375}
	parts := strings.Split(strings.TrimSpace(portRange), "/")
	if len(parts) != 2 {
		return false
	}
	lo, err1 := strconv.Atoi(parts[0])
	hi, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return false
	}
	if lo == -1 && hi == -1 {
		return true
	}
	for _, p := range risky {
		if p >= lo && p <= hi {
			return true
		}
	}
	return false
}

func (s *Server) getSecurityGroupRules(w http.ResponseWriter, r *http.Request, data map[string]any) {
	id := int64(number(data["accountId"], number(r.URL.Query().Get("accountId"), 0)))
	acc, err := s.Store.Account(id, false)
	if err != nil || acc == nil {
		s.error(w, http.StatusNotFound, "实例不存在")
		return
	}
	if strings.TrimSpace(acc.SecurityGroupID) == "" {
		s.error(w, http.StatusBadRequest, "该实例尚未记录安全组 ID，请先刷新同步实例")
		return
	}
	svc := s.serviceForAccount(*acc)
	if svc == nil {
		s.cloudUnavailable(w)
		return
	}
	direction := fallback(strings.ToLower(strings.TrimSpace(stringValue(data["direction"]))), "ingress")
	if direction != "ingress" && direction != "egress" {
		direction = "ingress"
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	rules, err := svc.DescribeSecurityGroupRules(ctx, acc.RegionID, acc.SecurityGroupID, direction)
	if err != nil {
		s.error(w, http.StatusBadRequest, "查询安全组规则失败: "+err.Error())
		return
	}
	tempRules, _ := s.Store.ListSGTempRules(acc.ID)
	tempByRuleID := map[string]app.SGTempRule{}
	for _, tr := range tempRules {
		if tr.RuleID != "" {
			tempByRuleID[tr.RuleID] = tr
		}
	}
	enriched := make([]map[string]any, 0, len(rules))
	for _, rule := range rules {
		cidr := rule.EffectiveCIDR(direction)
		risky := strings.EqualFold(rule.Policy, "accept") && (cidr == "0.0.0.0/0" || cidr == "::/0") && isHighRiskPortRange(rule.PortRange)
		row := map[string]any{
			"ruleId":      rule.RuleID,
			"direction":   rule.Direction,
			"ipProtocol":  rule.IPProtocol,
			"portRange":   rule.PortRange,
			"cidr":        cidr,
			"policy":      rule.Policy,
			"priority":    rule.Priority,
			"description": rule.Description,
			"createTime":  rule.CreateTime,
			"riskyPublic": risky,
		}
		if tr, ok := tempByRuleID[rule.RuleID]; ok {
			row["tempId"] = tr.ID
			row["expiresAt"] = tr.ExpiresAt
			row["ddnsDomain"] = tr.DDNSDomain
		}
		enriched = append(enriched, row)
	}
	s.json(w, http.StatusOK, map[string]any{
		"success":         true,
		"securityGroupId": acc.SecurityGroupID,
		"direction":       direction,
		"clientIp":        s.remoteIP(r),
		"rules":           enriched,
		"tempRules":       tempRules,
	})
}

func (s *Server) addSecurityGroupRule(w http.ResponseWriter, r *http.Request, data map[string]any) {
	if s.Store.GetSetting("dry_run", "0") == "1" {
		s.error(w, http.StatusConflict, "当前处于模拟演练模式 (Dry-Run)，已禁止修改云端安全组规则")
		return
	}
	id := int64(number(data["accountId"], 0))
	acc, err := s.Store.Account(id, false)
	if err != nil || acc == nil {
		s.error(w, http.StatusNotFound, "实例不存在")
		return
	}
	if s.isOperationLocked(*acc) {
		s.error(w, http.StatusConflict, "实例当前处于缺失、释放或换 IP 锁定状态，暂不支持修改安全组规则")
		return
	}
	if strings.TrimSpace(acc.SecurityGroupID) == "" {
		s.error(w, http.StatusBadRequest, "实例缺少安全组 ID")
		return
	}
	svc := s.serviceForAccount(*acc)
	if svc == nil {
		s.cloudUnavailable(w)
		return
	}
	direction := fallback(strings.ToLower(strings.TrimSpace(stringValue(data["direction"]))), "ingress")
	if direction != "ingress" && direction != "egress" {
		direction = "ingress"
	}
	proto := fallback(strings.ToLower(strings.TrimSpace(stringValue(data["ipProtocol"]))), "tcp")
	portRange := strings.TrimSpace(stringValue(data["portRange"]))
	if proto != "tcp" && proto != "udp" {
		portRange = "-1/-1"
	} else if portRange != "" && !strings.Contains(portRange, "/") {
		portRange = portRange + "/" + portRange
	}
	cidr := strings.TrimSpace(stringValue(data["cidr"]))
	ddnsDomain := strings.TrimSpace(strings.ToLower(stringValue(data["ddnsDomain"])))
	if truthy(data["useClientIp"]) {
		clientIP := strings.TrimSpace(s.remoteIP(r))
		parsed := net.ParseIP(clientIP)
		if parsed == nil {
			s.error(w, http.StatusBadRequest, "无法识别当前客户端公网 IP")
			return
		}
		if !app.IsPublicRoutableIP(parsed) {
			s.error(w, http.StatusBadRequest, fmt.Sprintf("检测到当前客户端 IP (%s) 为内网或本机地址，无法添加公网白名单；如通过反向代理访问，请在配置中设置受信任代理 (ECS_TRUSTED_PROXIES) 并透传 X-Forwarded-For，或手动填写公网 CIDR", clientIP))
			return
		}
		if parsed.To4() != nil {
			cidr = parsed.To4().String() + "/32"
		} else {
			cidr = parsed.String() + "/128"
		}
	} else if ddnsDomain != "" {
		vCtx, vCancel := context.WithTimeout(r.Context(), 6*time.Second)
		doh, dErr := notify.VerifyDNSOverDoH(vCtx, ddnsDomain, nil, false)
		vCancel()
		var resolved string
		if dErr == nil && doh != nil {
			for _, rep := range doh.Resolvers {
				for _, cand := range rep.ResolvedIPs {
					if ip := net.ParseIP(strings.TrimSpace(cand)); ip != nil && ip.To4() != nil && app.IsPublicRoutableIP(ip) {
						resolved = ip.To4().String()
						break
					}
				}
				if resolved != "" {
					break
				}
			}
		}
		if resolved == "" {
			s.error(w, http.StatusBadRequest, fmt.Sprintf("未能通过 DoH 解析家庭 DDNS 域名 %s 的公网可路由 IPv4 地址", ddnsDomain))
			return
		}
		cidr = resolved + "/32"
	}
	if cidr != "" && !strings.Contains(cidr, "/") {
		if ip := net.ParseIP(cidr); ip != nil {
			if ip.To4() != nil {
				cidr += "/32"
			} else {
				cidr += "/128"
			}
		}
	}
	if _, ipNet, pErr := net.ParseCIDR(cidr); pErr == nil && ipNet != nil {
		cidr = ipNet.String()
	}
	desc := strings.TrimSpace(stringValue(data["description"]))
	ttlMins := number(data["ttlMinutes"], 0)
	if desc == "" {
		if ddnsDomain != "" {
			desc = "ddns:" + ddnsDomain
		} else if ttlMins > 0 {
			desc = fmt.Sprintf("ecs-jit-%dm", ttlMins)
		} else {
			desc = "ecs-controller"
		}
	}
	policy := fallback(strings.ToLower(strings.TrimSpace(stringValue(data["policy"]))), "accept")
	priority := number(data["priority"], 1)
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := svc.AuthorizeSecurityGroupRules(ctx, acc.RegionID, acc.SecurityGroupID, direction, []cloud.SecurityGroupRuleSpec{
		{IPProtocol: proto, PortRange: portRange, CIDR: cidr, Policy: policy, Priority: priority, Description: desc},
	}); err != nil {
		s.error(w, http.StatusBadRequest, "添加安全组规则失败: "+err.Error())
		return
	}
	// Resolve created SecurityGroupRuleId so temporary TTL / DDNS sync can revoke cleanly.
	var ruleID string
	if ttlMins > 0 || ddnsDomain != "" {
		if live, lErr := svc.DescribeSecurityGroupRules(ctx, acc.RegionID, acc.SecurityGroupID, direction); lErr == nil {
			fallbackID := ""
			for _, lr := range live {
				c := lr.EffectiveCIDR(direction)
				if strings.EqualFold(lr.IPProtocol, proto) && lr.PortRange == portRange && c == cidr && strings.EqualFold(lr.Policy, policy) {
					gotDesc := strings.TrimSpace(lr.Description)
					if gotDesc == desc {
						ruleID = lr.RuleID
						break
					}
					if gotDesc == "" && fallbackID == "" {
						fallbackID = lr.RuleID
					}
				}
			}
			if ruleID == "" {
				ruleID = fallbackID
			}
		}
		var expiresAt int64
		if ttlMins > 0 {
			if ttlMins > 7*24*60 {
				ttlMins = 7 * 24 * 60
			}
			expiresAt = time.Now().Add(time.Duration(ttlMins) * time.Minute).Unix()
		}
		_, _ = s.Store.AddSGTempRule(app.SGTempRule{
			AccountID:       acc.ID,
			RegionID:        acc.RegionID,
			SecurityGroupID: acc.SecurityGroupID,
			RuleID:          ruleID,
			Direction:       direction,
			IPProtocol:      proto,
			PortRange:       portRange,
			CIDR:            cidr,
			DDNSDomain:      ddnsDomain,
			Description:     desc,
			ExpiresAt:       expiresAt,
			LastSyncedAt:    time.Now().Unix(),
		})
	}
	s.Store.AddLog("info", fmt.Sprintf("安全组放行：%s %s %s %s (%s)", accountDisplay(*acc), direction, proto, portRange, cidr))
	s.json(w, http.StatusOK, map[string]any{"success": true, "cidr": cidr, "ruleId": ruleID, "message": "安全组规则已添加"})
}

func (s *Server) revokeSecurityGroupRule(w http.ResponseWriter, r *http.Request, data map[string]any) {
	if s.Store.GetSetting("dry_run", "0") == "1" {
		s.error(w, http.StatusConflict, "当前处于模拟演练模式 (Dry-Run)，已禁止撤销安全组规则")
		return
	}
	id := int64(number(data["accountId"], 0))
	acc, err := s.Store.Account(id, false)
	if err != nil || acc == nil {
		s.error(w, http.StatusNotFound, "实例不存在")
		return
	}
	if s.isOperationLocked(*acc) {
		s.error(w, http.StatusConflict, "实例当前处于缺失、释放或换 IP 锁定状态，暂不支持撤销安全组规则")
		return
	}
	ruleID := strings.TrimSpace(stringValue(data["ruleId"]))
	if ruleID == "" {
		s.error(w, http.StatusBadRequest, "缺少安全组规则 ID (ruleId)")
		return
	}
	direction := fallback(strings.ToLower(strings.TrimSpace(stringValue(data["direction"]))), "ingress")
	svc := s.serviceForAccount(*acc)
	if svc == nil {
		s.cloudUnavailable(w)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	if err := svc.RevokeSecurityGroupRuleByIDs(ctx, acc.RegionID, acc.SecurityGroupID, direction, []string{ruleID}); err != nil {
		s.error(w, http.StatusBadRequest, "撤销安全组规则失败: "+err.Error())
		return
	}
	_ = s.Store.DeleteSGTempRulesByRuleID(acc.SecurityGroupID, ruleID)
	s.Store.AddLog("info", fmt.Sprintf("已撤销安全组规则 %s (%s)", ruleID, accountDisplay(*acc)))
	s.json(w, http.StatusOK, map[string]any{"success": true, "message": "安全组规则已撤销"})
}

// A5: Instance attribute updates (Rename / Reset Password via POST / DeletionProtection).
func (s *Server) modifyInstanceAttr(w http.ResponseWriter, r *http.Request, data map[string]any) {
	if s.Store.GetSetting("dry_run", "0") == "1" {
		s.error(w, http.StatusConflict, "当前处于模拟演练模式 (Dry-Run)，已禁止修改实例属性")
		return
	}
	id := int64(number(data["accountId"], 0))
	acc, err := s.Store.Account(id, false)
	if err != nil || acc == nil {
		s.error(w, http.StatusNotFound, "实例不存在")
		return
	}
	if s.isOperationLocked(*acc) {
		s.error(w, http.StatusConflict, "实例当前处于缺失、释放或换 IP 锁定状态，暂不支持修改实例属性")
		return
	}
	svc := s.serviceForAccount(*acc)
	if svc == nil {
		s.cloudUnavailable(w)
		return
	}
	opts := cloud.ModifyInstanceAttrRequest{
		InstanceName: strings.TrimSpace(stringValue(data["instanceName"])),
		Password:     stringValue(data["password"]),
	}
	if rawDP, hasDP := data["deletionProtection"]; hasDP && rawDP != nil {
		v := truthy(rawDP)
		opts.DeletionProtection = &v
	}
	if opts.InstanceName == "" && opts.Password == "" && opts.DeletionProtection == nil {
		s.error(w, http.StatusBadRequest, "请至少提供实例名称、新密码或释放保护开关之一")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := svc.ModifyInstanceAttribute(ctx, acc.RegionID, acc.InstanceID, opts); err != nil {
		s.error(w, http.StatusBadRequest, "修改实例属性失败: "+err.Error())
		return
	}
	if opts.InstanceName != "" {
		acc.InstanceName = opts.InstanceName
	}
	if opts.DeletionProtection != nil {
		acc.DeletionProtection = *opts.DeletionProtection
	}
	if opts.InstanceName != "" || opts.DeletionProtection != nil {
		_ = s.Store.UpdateInstanceAttr(acc.ID, opts.InstanceName, opts.DeletionProtection)
	}
	msg := "实例属性已更新"
	if opts.Password != "" {
		msg = "实例密码已重置（阿里云要求在控制台重启一次实例后新密码生效）"
	}
	s.Store.AddLog("info", fmt.Sprintf("实例属性更新：%s — %s", accountDisplay(*acc), msg))
	s.json(w, http.StatusOK, map[string]any{"success": true, "message": msg})
}

// A5: Scheduled AutoReleaseTime (set or clear).
func (s *Server) setAutoReleaseTime(w http.ResponseWriter, r *http.Request, data map[string]any) {
	if s.Store.GetSetting("dry_run", "0") == "1" {
		s.error(w, http.StatusConflict, "当前处于模拟演练模式 (Dry-Run)，已禁止设置定时释放")
		return
	}
	id := int64(number(data["accountId"], 0))
	acc, err := s.Store.Account(id, false)
	if err != nil || acc == nil {
		s.error(w, http.StatusNotFound, "实例不存在")
		return
	}
	if s.isOperationLocked(*acc) {
		s.error(w, http.StatusConflict, "实例当前处于缺失、释放或换 IP 锁定状态，暂不支持设置定时释放")
		return
	}
	if strings.EqualFold(acc.InstanceChargeType, "PrePaid") {
		s.error(w, http.StatusBadRequest, "包年包月实例不支持按量定时自动释放")
		return
	}
	svc := s.serviceForAccount(*acc)
	if svc == nil {
		s.cloudUnavailable(w)
		return
	}
	isoTime := strings.TrimSpace(stringValue(data["autoReleaseTime"]))
	if hours := numberFloat(data["afterHours"]); hours > 0 && isoTime == "" {
		if hours < 0.6 {
			s.error(w, http.StatusBadRequest, "定时释放时间至少需在当前 35 分钟之后")
			return
		}
		isoTime = time.Now().UTC().Add(time.Duration(hours * float64(time.Hour))).Format("2006-01-02T15:04:05Z")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	if err := svc.ModifyInstanceAutoReleaseTime(ctx, acc.RegionID, acc.InstanceID, isoTime); err != nil {
		s.error(w, http.StatusBadRequest, "设置定时释放失败: "+err.Error())
		return
	}
	acc.AutoReleaseTime = isoTime
	_ = s.Store.UpdateAutoReleaseTime(acc.ID, isoTime)
	msg := "已取消定时自动释放"
	if isoTime != "" {
		msg = "已设置按量定时释放时间: " + isoTime
	}
	s.Store.AddLog("warning", fmt.Sprintf("%s：%s", accountDisplay(*acc), msg))
	s.json(w, http.StatusOK, map[string]any{"success": true, "autoReleaseTime": isoTime, "message": msg})
}

// A5: List disks + snapshots, create temporary auto-expiring snapshot, rollback disk, replace OS.
func (s *Server) listInstanceSnapshots(w http.ResponseWriter, r *http.Request, data map[string]any) {
	id := int64(number(data["accountId"], number(r.URL.Query().Get("accountId"), 0)))
	acc, err := s.Store.Account(id, false)
	if err != nil || acc == nil {
		s.error(w, http.StatusNotFound, "实例不存在")
		return
	}
	svc := s.serviceForAccount(*acc)
	if svc == nil {
		s.cloudUnavailable(w)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	disks, dErr := svc.DescribeInstanceDisks(ctx, acc.RegionID, acc.InstanceID)
	if dErr != nil {
		s.error(w, http.StatusBadRequest, "读取实例云盘失败: "+dErr.Error())
		return
	}
	snaps, sErr := svc.DescribeDiskSnapshots(ctx, acc.RegionID, acc.InstanceID, "")
	if sErr != nil {
		s.error(w, http.StatusBadRequest, "读取实例快照失败: "+sErr.Error())
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "disks": disks, "snapshots": snaps})
}

func (s *Server) createTempSnapshot(w http.ResponseWriter, r *http.Request, data map[string]any) {
	if s.Store.GetSetting("dry_run", "0") == "1" {
		s.error(w, http.StatusConflict, "当前处于模拟演练模式 (Dry-Run)，已禁止创建快照")
		return
	}
	id := int64(number(data["accountId"], 0))
	acc, err := s.Store.Account(id, false)
	if err != nil || acc == nil {
		s.error(w, http.StatusNotFound, "实例不存在")
		return
	}
	if s.isOperationLocked(*acc) {
		s.error(w, http.StatusConflict, "实例当前处于缺失、释放或换 IP 锁定状态，暂不支持创建快照")
		return
	}
	svc := s.serviceForAccount(*acc)
	if svc == nil {
		s.cloudUnavailable(w)
		return
	}
	diskID := strings.TrimSpace(stringValue(data["diskId"]))
	retention := number(data["retentionDays"], 3)
	if retention < 1 || retention > 60 {
		retention = 3
	}
	name := strings.TrimSpace(stringValue(data["snapshotName"]))
	if name == "" {
		name = "ecs-tmp-" + app.BillingNow(time.Now()).Format("0102-1504")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	disks, dErr := svc.DescribeInstanceDisks(ctx, acc.RegionID, acc.InstanceID)
	if dErr != nil {
		s.error(w, http.StatusBadRequest, "读取实例云盘失败: "+dErr.Error())
		return
	}
	if len(disks) == 0 {
		s.error(w, http.StatusBadRequest, "未能找到实例云盘")
		return
	}
	if diskID == "" {
		for _, d := range disks {
			if strings.EqualFold(d.Type, "system") {
				diskID = d.DiskID
				break
			}
		}
		if diskID == "" {
			diskID = disks[0].DiskID
		}
	} else {
		attached := false
		for _, d := range disks {
			if d.DiskID == diskID {
				attached = true
				break
			}
		}
		if !attached {
			s.error(w, http.StatusBadRequest, "指定云盘不属于当前实例，已拒绝创建快照")
			return
		}
	}
	snapID, err := svc.CreateSnapshot(ctx, acc.RegionID, diskID, name, "ecs-controller temporary auto-expiring snapshot", retention)
	if err != nil {
		s.error(w, http.StatusBadRequest, "创建临时快照失败: "+err.Error())
		return
	}
	s.Store.AddLog("info", fmt.Sprintf("已为 %s 创建临时防失误快照 %s（%d 天后自动过期销毁）", accountDisplay(*acc), snapID, retention))
	s.json(w, http.StatusOK, map[string]any{"success": true, "snapshotId": snapID, "retentionDays": retention, "message": fmt.Sprintf("快照 %s 创建中，将于 %d 天后自动销毁", snapID, retention)})
}

func (s *Server) resetDiskSnapshot(w http.ResponseWriter, r *http.Request, data map[string]any) {
	if s.Store.GetSetting("dry_run", "0") == "1" {
		s.error(w, http.StatusConflict, "当前处于模拟演练模式 (Dry-Run)，已禁止回滚磁盘")
		return
	}
	id := int64(number(data["accountId"], 0))
	acc, err := s.Store.Account(id, false)
	if err != nil || acc == nil {
		s.error(w, http.StatusNotFound, "实例不存在")
		return
	}
	if s.isOperationLocked(*acc) {
		s.error(w, http.StatusConflict, "实例当前处于缺失、释放或换 IP 锁定状态，暂不支持回滚云盘")
		return
	}
	if !strings.EqualFold(acc.InstanceStatus, "Stopped") {
		s.error(w, http.StatusConflict, "回滚云盘快照前必须先将实例关机（Stopped）")
		return
	}
	diskID := strings.TrimSpace(stringValue(data["diskId"]))
	snapID := strings.TrimSpace(stringValue(data["snapshotId"]))
	if diskID == "" || snapID == "" {
		s.error(w, http.StatusBadRequest, "缺少 diskId 或 snapshotId")
		return
	}
	svc := s.serviceForAccount(*acc)
	if svc == nil {
		s.cloudUnavailable(w)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	disks, dErr := svc.DescribeInstanceDisks(ctx, acc.RegionID, acc.InstanceID)
	if dErr != nil {
		s.error(w, http.StatusBadRequest, "读取实例云盘失败: "+dErr.Error())
		return
	}
	attached := false
	for _, d := range disks {
		if d.DiskID == diskID {
			attached = true
			break
		}
	}
	if !attached {
		s.error(w, http.StatusBadRequest, "指定云盘不属于当前实例，已拒绝回滚云盘")
		return
	}
	snaps, sErr := svc.DescribeDiskSnapshots(ctx, acc.RegionID, acc.InstanceID, diskID)
	if sErr != nil {
		s.error(w, http.StatusBadRequest, "校验快照归属失败: "+sErr.Error())
		return
	}
	snapMatched := false
	for _, sn := range snaps {
		if sn.SnapshotID == snapID && sn.SourceDiskID == diskID {
			snapMatched = true
			break
		}
	}
	if !snapMatched {
		s.error(w, http.StatusBadRequest, "指定快照不存在或不属于该云盘，已拒绝回滚云盘")
		return
	}
	if err := svc.ResetDisk(ctx, acc.RegionID, diskID, snapID); err != nil {
		s.error(w, http.StatusBadRequest, "回滚云盘失败: "+err.Error())
		return
	}
	s.Store.AddLog("warning", fmt.Sprintf("已触发云盘回滚：%s 云盘 %s -> 快照 %s", accountDisplay(*acc), diskID, snapID))
	s.json(w, http.StatusOK, map[string]any{"success": true, "message": "云盘回滚任务已提交，完成后可重新开机"})
}

func (s *Server) replaceSystemDiskAction(w http.ResponseWriter, r *http.Request, data map[string]any) {
	if s.Store.GetSetting("dry_run", "0") == "1" {
		s.error(w, http.StatusConflict, "当前处于模拟演练模式 (Dry-Run)，已禁止重装系统")
		return
	}
	id := int64(number(data["accountId"], 0))
	acc, err := s.Store.Account(id, false)
	if err != nil || acc == nil {
		s.error(w, http.StatusNotFound, "实例不存在")
		return
	}
	if s.isOperationLocked(*acc) {
		s.error(w, http.StatusConflict, "实例当前处于缺失、释放或换 IP 锁定状态，暂不支持重装系统")
		return
	}
	if strings.TrimSpace(stringValue(data["confirmInstanceId"])) != acc.InstanceID {
		s.error(w, http.StatusBadRequest, "请准确输入目标实例 ID 以确认重装系统（系统盘数据将被清空）")
		return
	}
	imageID := strings.TrimSpace(stringValue(data["imageId"]))
	osKey := strings.TrimSpace(stringValue(data["osKey"]))
	password := stringValue(data["password"])
	svc := s.serviceForAccount(*acc)
	if svc == nil {
		s.cloudUnavailable(w)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if imageID == "" && osKey != "" {
		arch := ""
		if acc.InstanceType != "" {
			if info, tErr := svc.DescribeInstanceType(ctx, acc.RegionID, acc.InstanceType); tErr == nil {
				arch = normalizeArchitecture(stringValue(info["CpuArchitecture"]))
			}
			if arch == "" {
				lower := strings.ToLower(strings.TrimSpace(acc.InstanceType))
				for _, armPrefix := range []string{"ecs.g8y.", "ecs.c8y.", "ecs.r8y.", "ecs.g6r.", "ecs.c6r.", "ecs.g8m."} {
					if strings.HasPrefix(lower, armPrefix) {
						arch = "arm64"
						break
					}
				}
				if arch == "" {
					arch = "x86_64"
				}
			}
		}
		if imgs, iErr := svc.DescribeImagesForArchitecture(ctx, acc.RegionID, osKey, arch); iErr == nil && len(imgs) > 0 {
			imageID = stringValue(imgs[0]["ImageId"])
		}
	}
	if imageID == "" {
		s.error(w, http.StatusBadRequest, "请选择有效的系统镜像")
		return
	}
	diskSize := number(data["systemDiskSize"], 0)
	diskID, err := svc.ReplaceSystemDisk(ctx, acc.RegionID, acc.InstanceID, cloud.ReplaceSystemDiskRequest{
		ImageID:  imageID,
		Password: password,
		DiskSize: diskSize,
	})
	if err != nil {
		s.error(w, http.StatusBadRequest, "重装系统失败: "+err.Error())
		return
	}
	s.Store.AddLog("warning", fmt.Sprintf("已提交系统盘重装：%s 更换镜像 %s（新系统盘 %s）", accountDisplay(*acc), imageID, diskID))
	s.json(w, http.StatusOK, map[string]any{"success": true, "diskId": diskID, "imageId": imageID, "message": "重装系统任务已提交，实例将自动重启完成初始化"})
}

// A6: Opt-in Cloud Assistant (STRICT built-in safe whitelist templates ONLY — no arbitrary shell!).
func (s *Server) cloudAssistantStatus(w http.ResponseWriter, r *http.Request, data map[string]any) {
	enabled := s.Store.GetSetting("cloud_assistant_enabled", "0") == "1"
	id := int64(number(data["accountId"], number(r.URL.Query().Get("accountId"), 0)))
	if id <= 0 {
		s.json(w, http.StatusOK, map[string]any{"success": true, "enabled": enabled})
		return
	}
	acc, err := s.Store.Account(id, false)
	if err != nil || acc == nil {
		s.error(w, http.StatusNotFound, "实例不存在")
		return
	}
	if !enabled {
		s.json(w, http.StatusOK, map[string]any{"success": true, "enabled": false, "installed": false, "message": "云助手默认关闭，请在「系统设置」中手动开启后使用"})
		return
	}
	svc := s.serviceForAccount(*acc)
	if svc == nil {
		s.cloudUnavailable(w)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	statuses, err := svc.DescribeCloudAssistantStatus(ctx, acc.RegionID, []string{acc.InstanceID})
	if err != nil {
		s.error(w, http.StatusBadRequest, "查询云助手 Agent 状态失败: "+err.Error())
		return
	}
	var st *cloud.CloudAssistantInstanceStatus
	if len(statuses) > 0 {
		st = &statuses[0]
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "enabled": true, "data": st})
}

func (s *Server) cloudAssistantExec(w http.ResponseWriter, r *http.Request, data map[string]any) {
	if s.Store.GetSetting("cloud_assistant_enabled", "0") != "1" {
		s.error(w, http.StatusForbidden, "云助手功能未启用（出于安全默认关闭，请先在「系统设置」中手动开启）")
		return
	}
	if s.Store.GetSetting("dry_run", "0") == "1" {
		s.error(w, http.StatusConflict, "当前处于模拟演练模式 (Dry-Run)，已禁止远程执行云助手命令")
		return
	}
	id := int64(number(data["accountId"], 0))
	acc, err := s.Store.Account(id, false)
	if err != nil || acc == nil {
		s.error(w, http.StatusNotFound, "实例不存在")
		return
	}
	if s.isOperationLocked(*acc) {
		s.error(w, http.StatusConflict, "实例当前处于缺失、释放或换 IP 锁定状态，暂不支持云助手下发")
		return
	}
	if !strings.EqualFold(acc.InstanceStatus, "Running") {
		s.error(w, http.StatusConflict, "仅运行中（Running）的实例支持云助手下发")
		return
	}
	svc := s.serviceForAccount(*acc)
	if svc == nil {
		s.cloudUnavailable(w)
		return
	}
	// STRICT BUILT-IN SAFE WHITELIST ONLY — never accept arbitrary shell input from client!
	template := strings.TrimSpace(stringValue(data["template"]))
	var script string
	var label string
	switch template {
	case "install_probe":
		baseURL, pubErr := s.configuredRemotePublicURL()
		if pubErr != nil {
			s.error(w, http.StatusBadRequest, pubErr.Error())
			return
		}
		probe, pErr := s.Store.EnsureProbeWithMode(acc.ID, acc.InstanceID, false, "")
		if pErr != nil || probe == nil {
			s.error(w, http.StatusInternalServerError, "生成探针凭据失败")
			return
		}
		_, headerCmd, _ := probeCommands(baseURL, probe.Token)
		if headerCmd == "" {
			s.error(w, http.StatusBadRequest, "无法构造探针安装指令")
			return
		}
		script = headerCmd
		label = "免 SSH 安装 15s 准实时流量探针"
	case "uninstall_probe":
		baseURL, pubErr := s.configuredRemotePublicURL()
		if pubErr != nil {
			s.error(w, http.StatusBadRequest, pubErr.Error())
			return
		}
		_, _, uninstallCmd := probeCommands(baseURL, "")
		script = uninstallCmd
		label = "免 SSH 卸载流量探针"
	case "diag_readonly":
		script = "echo '=== UPTIME ==='; uptime; echo '=== MEMORY ==='; free -m 2>/dev/null || head -n 5 /proc/meminfo; echo '=== DISK ==='; df -h /; echo '=== PORTS ==='; ss -tlnp 2>/dev/null | head -n 20 || netstat -tln 2>/dev/null | head -n 20; echo '=== PROBE ==='; systemctl is-active ecs-traffic-probe.timer 2>/dev/null || crontab -l 2>/dev/null | grep ecs-traffic-probe || echo 'probe-not-installed'"
		label = "只读主机体检 (uptime/free/df/ss/探针)"
	default:
		s.error(w, http.StatusBadRequest, "仅允许执行内置白名单模板：install_probe / uninstall_probe / diag_readonly")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
	defer cancel()
	invokeID, _, err := svc.RunCommand(ctx, acc.RegionID, cloud.RunCommandRequest{
		InstanceID: acc.InstanceID,
		Script:     script,
		Type:       "RunShellScript",
		TimeoutSec: 60,
		Name:       "ecs-ctl-" + template,
	})
	if err != nil {
		s.error(w, http.StatusBadRequest, "云助手下发失败: "+err.Error())
		return
	}
	var finalRes *cloud.CommandInvocationResult
poll:
	for i := 0; i < 12; i++ {
		select {
		case <-ctx.Done():
			break poll
		case <-time.After(1500 * time.Millisecond):
		}
		results, rErr := svc.DescribeInvocationResults(ctx, acc.RegionID, invokeID, acc.InstanceID)
		if rErr == nil && len(results) > 0 {
			res := results[0]
			finalRes = &res
			st := strings.ToLower(res.InvocationStatus)
			if st == "success" || st == "failed" || st == "stopped" || st == "timeout" || st == "error" {
				break poll
			}
		}
	}
	s.Store.AddLog("info", fmt.Sprintf("云助手白名单任务：%s 执行「%s」(%s)", accountDisplay(*acc), label, invokeID))
	s.json(w, http.StatusOK, map[string]any{"success": true, "invokeId": invokeID, "template": template, "label": label, "result": finalRes})
}

// A7: Lightweight instance CPU/Mem/Disk telemetry (CMS DescribeMetricLast + POSIX probe /proc fallback).
func (s *Server) getInstanceMetrics(w http.ResponseWriter, r *http.Request, data map[string]any) {
	id := int64(number(data["accountId"], number(r.URL.Query().Get("accountId"), 0)))
	acc, err := s.Store.Account(id, false)
	if err != nil || acc == nil {
		s.error(w, http.StatusNotFound, "实例不存在")
		return
	}
	out := map[string]any{
		"accountId":  acc.ID,
		"instanceId": acc.InstanceID,
		"source":     "none",
	}
	// Try local 15s probe /proc telemetry first (zero cloud API cost & freshest).
	if p, pErr := s.Store.GetProbeByAccount(acc.ID); pErr == nil && p != nil && p.Online && (p.CPUPct >= 0 || p.MemPct >= 0 || p.DiskPct >= 0) {
		if p.CPUPct >= 0 {
			out["cpuPct"] = math.Round(p.CPUPct*10) / 10
		}
		if p.MemPct >= 0 {
			out["memPct"] = math.Round(p.MemPct*10) / 10
		}
		if p.DiskPct >= 0 {
			out["diskPct"] = math.Round(p.DiskPct*10) / 10
		}
		if p.Load1 >= 0 {
			out["load1"] = p.Load1
		}
		out["uptimeSec"] = p.UptimeSec
		out["fetchedAt"] = p.LastReportAt
		out["source"] = "probe"
	}
	// Supplement missing CPU/Mem from CloudMonitor DescribeMetricLast if needed or requested.
	forceCms := truthy(data["forceCms"])
	if out["cpuPct"] == nil || forceCms {
		if svc := s.serviceForAccount(*acc); svc != nil {
			ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
			cpuMap, cpuErr := svc.DescribeMetricLast(ctx, acc.RegionID, "CPUUtilization", []string{acc.InstanceID})
			memMap, memErr := svc.DescribeMetricLast(ctx, acc.RegionID, "memory_usedutilization", []string{acc.InstanceID})
			cancel()
			if cpuErr == nil {
				if pt, ok := cpuMap[acc.InstanceID]; ok && pt.Average != nil && (out["cpuPct"] == nil || forceCms) {
					out["cpuPct"] = math.Round(*pt.Average*10) / 10
					out["source"] = "cms"
					if pt.Timestamp > 0 && (out["fetchedAt"] == nil || forceCms) {
						out["fetchedAt"] = pt.Timestamp / 1000
					}
				}
			}
			if memErr == nil {
				if pt, ok := memMap[acc.InstanceID]; ok && pt.Average != nil && (out["memPct"] == nil || forceCms) {
					out["memPct"] = math.Round(*pt.Average*10) / 10
					if out["source"] == "none" || forceCms {
						out["source"] = "cms"
					}
				}
			}
		}
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "data": out})
}

// B1: Budget Relay Dry-Run timeline simulation.
func (s *Server) simulateBudgetRotation(w http.ResponseWriter, r *http.Request, data map[string]any) {
	allAccounts, err := s.Store.LoadAccounts(false)
	if err != nil {
		s.error(w, http.StatusInternalServerError, "读取实例失败")
		return
	}
	accMap := make(map[int64]app.Account, len(allAccounts))
	for _, a := range allAccounts {
		accMap[a.ID] = a
	}
	var rg app.RotationGroup
	var members []app.Account
	if gid := int64(number(data["id"], 0)); gid > 0 {
		loaded, gErr := s.Store.GetRotationGroup(gid)
		if gErr != nil || loaded == nil {
			s.error(w, http.StatusNotFound, "编排组不存在")
			return
		}
		rg = *loaded
		for _, m := range rg.Members {
			if !m.Disabled {
				if a, ok := accMap[m.AccountID]; ok {
					members = append(members, a)
				}
			}
		}
	} else {
		rg.Mode = "budget"
		rg.Plan.BudgetLimit = numberFloat(data["budgetLimit"])
		rg.Plan.BudgetCurrency = strings.ToUpper(strings.TrimSpace(stringValue(data["budgetCurrency"])))
		for _, aid := range parseInt64Slice(data["memberIds"]) {
			if a, ok := accMap[aid]; ok {
				members = append(members, a)
			}
		}
	}
	if len(members) == 0 {
		s.error(w, http.StatusBadRequest, "请至少选择一台参与预算接力的实例")
		return
	}
	res := s.helperWorker().SimulateBudgetRotation(r.Context(), rg, members, time.Now())
	s.json(w, http.StatusOK, map[string]any{"success": true, "data": res})
}

// B6: Bulk account permission & connectivity batch audit (concurrency capped at 4).
func (s *Server) batchTestAccounts(w http.ResponseWriter, r *http.Request, goal string) {
	groups, err := s.Store.LoadGroups()
	if err != nil {
		s.error(w, http.StatusInternalServerError, "读取账号组失败")
		return
	}
	type itemRes struct {
		GroupKey string         `json:"groupKey"`
		Remark   string         `json:"remark"`
		RegionID string         `json:"regionId"`
		SiteType string         `json:"siteType"`
		OK       bool           `json:"ok"`
		Message  string         `json:"message"`
		Details  map[string]any `json:"details,omitempty"`
	}
	results := make([]itemRes, len(groups))
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for idx, g := range groups {
		wg.Add(1)
		go func(i int, grp app.AccountGroup) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-r.Context().Done():
				return
			}
			res := itemRes{
				GroupKey: grp.GroupKey,
				Remark:   fallback(grp.Remark, maskKey(grp.AccessKeyID)),
				RegionID: grp.RegionID,
				SiteType: app.NormalizeSiteType(grp.SiteType),
			}
			svc := s.serviceForGroup(grp)
			if svc == nil {
				res.Message = "云客户端未配置"
				results[i] = res
				return
			}
			tCtx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
			report := svc.TestAccountGoal(tCtx, grp.RegionID, grp.SiteType, goal)
			cancel()
			res.OK = report.CoreVerified
			res.Message = report.Message
			res.Details = map[string]any{
				"checks": report.Checks, "unverified": report.Unverified, "connected": report.Connected,
				"instanceCount": report.InstanceCount,
			}
			results[i] = res
		}(idx, g)
	}
	wg.Wait()
	okCount := 0
	for _, r := range results {
		if r.OK {
			okCount++
		}
	}
	s.json(w, http.StatusOK, map[string]any{
		"success": true,
		"total":   len(results),
		"passed":  okCount,
		"results": results,
	})
}

func (s *Server) configuredRemotePublicURL() (string, error) {
	raw := strings.TrimSpace(s.Store.GetSetting("public_url", ""))
	if raw == "" {
		return "", fmt.Errorf("请先在系统设置中显式配置有效的面板对外访问地址 (public_url)")
	}
	cleanPub, err := validatePublicURL(raw)
	if err != nil || cleanPub == "" {
		return "", fmt.Errorf("系统设置中的面板对外访问地址 (public_url) 格式无效")
	}
	u, err := url.Parse(cleanPub)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("系统设置中的面板对外访问地址 (public_url) 格式无效")
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return "", fmt.Errorf("面板对外访问地址 (public_url) 不能为本机地址 (localhost)，请配置远端 ECS 可访问的域名或公网 IP")
	}
	if ip := net.ParseIP(host); ip != nil && (ip.IsLoopback() || ip.IsUnspecified()) {
		return "", fmt.Errorf("面板对外访问地址 (public_url) 不能为回环地址 (%s)，请配置远端 ECS 可访问的域名或公网 IP", host)
	}
	safe := strings.TrimRight(safeShellString(cleanPub), "/")
	if safe == "" {
		return "", fmt.Errorf("面板对外访问地址 (public_url) 包含不安全字符")
	}
	return safe, nil
}

func marshalUnmarshal[T any](raw any) (T, error) {
	var out T
	b, err := json.Marshal(raw)
	if err != nil {
		return out, err
	}
	err = json.Unmarshal(b, &out)
	return out, err
}
