package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/notify"
	"github.com/clawpai/CDT-ecs/internal/store"
)

const (
	swasMonitorIntervalSec   = 10 * 60
	stockWatchIntervalSec    = 5 * 60
	costGuardThrottleMbps    = 5
	defaultStockCooldownMins = 60
)

// serviceForGroup resolves a *cloud.Service for a configured groupKey and target region.
// If groupKey is empty, the first configured group with credentials is used.
// When w.Cloud is directly wired to a *cloud.Service (e.g. single-service or tests),
// it falls back to that service if no matching group is found.
func (w *Worker) serviceForGroup(groupKey, regionID string) (*cloud.Service, *app.AccountGroup) {
	if w == nil {
		return nil, nil
	}
	targetKey := strings.TrimSpace(groupKey)
	targetRegion := strings.TrimSpace(regionID)
	var matched *app.AccountGroup
	if w.Store != nil {
		if groups, err := w.Store.LoadGroups(); err == nil {
			for i := range groups {
				g := groups[i]
				if targetKey != "" && g.GroupKey == targetKey {
					cp := g
					matched = &cp
					break
				}
				if targetKey == "" && matched == nil && g.AccessKeyID != "" && g.AccessKeySecret != "" {
					cp := g
					matched = &cp
				}
			}
		}
	}
	if matched != nil {
		g := *matched
		if targetRegion != "" {
			g.RegionID = targetRegion
		}
		var client cloud.Client
		if w.CloudFactory != nil {
			client = w.CloudFactory(g)
		} else if w.Cloud != nil {
			client = w.Cloud
		} else if g.AccessKeyID != "" && g.AccessKeySecret != "" {
			client = cloud.NewRPCService(g.AccessKeyID, g.AccessKeySecret, g.RegionID).WithSite(g.SiteType)
		}
		if svc, ok := client.(*cloud.Service); ok && svc != nil {
			return svc, matched
		}
		return nil, matched
	}
	if svc, ok := w.Cloud.(*cloud.Service); ok && svc != nil {
		return svc, nil
	}
	return nil, nil
}

func swasLabel(inst app.SWASInstance) string {
	if name := strings.TrimSpace(inst.InstanceName); name != "" {
		return name
	}
	if remark := strings.TrimSpace(inst.AccountRemark); remark != "" {
		return remark + "/" + inst.InstanceID
	}
	return inst.InstanceID
}

// runSWASMonitor syncs SWAS (Simple Application Server) instances and their monthly
// traffic packages at most once every 10 minutes, ONLY when at least one swas_instances
// row exists in SQLite (zero extra API calls for users without SWAS).
// Instances exceeding their configured ThresholdPercent with AutoStopEnabled are
// automatically stopped (respecting dry_run) and trigger a traffic-routed alert.
func (w *Worker) runSWASMonitor(ctx context.Context, now time.Time) {
	if w == nil || w.Store == nil || ctx.Err() != nil {
		return
	}
	existing, err := w.Store.ListSWASInstances()
	if err != nil || len(existing) == 0 {
		return
	}
	if !w.Store.AlertOnce("swas_last_sync", swasMonitorIntervalSec, now) {
		return
	}

	type groupRegionKey struct {
		groupKey string
		regionID string
	}
	pairSet := make(map[groupRegionKey]struct{})
	localByKey := make(map[string]app.SWASInstance, len(existing))
	for _, inst := range existing {
		if inst.GroupKey == "" || inst.RegionID == "" {
			continue
		}
		pairSet[groupRegionKey{groupKey: inst.GroupKey, regionID: inst.RegionID}] = struct{}{}
		localByKey[inst.GroupKey+"\x00"+inst.RegionID+"\x00"+inst.InstanceID] = inst
	}

	pairs := make([]groupRegionKey, 0, len(pairSet))
	for k := range pairSet {
		pairs = append(pairs, k)
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].groupKey != pairs[j].groupKey {
			return pairs[i].groupKey < pairs[j].groupKey
		}
		return pairs[i].regionID < pairs[j].regionID
	})

	for _, pair := range pairs {
		if ctx.Err() != nil {
			return
		}
		svc, grp := w.serviceForGroup(pair.groupKey, pair.regionID)
		if svc == nil {
			continue
		}
		listCtx, cancelList := context.WithTimeout(ctx, 15*time.Second)
		remoteList, listErr := svc.ListSWASInstances(listCtx, pair.regionID)
		cancelList()
		if listErr != nil {
			if w.Store.AlertOnce("swas_sync_err_"+store.Fingerprint(pair.groupKey+"|"+pair.regionID), 1800, now) {
				w.Store.AddLog("warning", fmt.Sprintf("轻量服务器实例同步失败 [%s/%s]: %v", pair.groupKey, pair.regionID, listErr))
			}
			continue
		}
		ids := make([]string, 0, len(remoteList))
		for _, ri := range remoteList {
			if ri.InstanceID != "" {
				ids = append(ids, ri.InstanceID)
			}
		}
		var pkgs map[string]cloud.SWASTrafficPackage
		var pkgErr error
		if len(ids) > 0 {
			pkgCtx, cancelPkg := context.WithTimeout(ctx, 15*time.Second)
			pkgs, pkgErr = svc.ListSWASTrafficPackages(pkgCtx, pair.regionID, ids)
			cancelPkg()
			if pkgErr != nil && w.Store.AlertOnce("swas_pkg_err_"+store.Fingerprint(pair.groupKey+"|"+pair.regionID), 1800, now) {
				w.Store.AddLog("warning", fmt.Sprintf("轻量服务器流量包查询失败 [%s/%s]: %v", pair.groupKey, pair.regionID, pkgErr))
			}
		}

		for _, ri := range remoteList {
			if ri.InstanceID == "" {
				continue
			}
			prev, hasPrev := localByKey[pair.groupKey+"\x00"+pair.regionID+"\x00"+ri.InstanceID]
			remark := prev.AccountRemark
			siteType := prev.SiteType
			if grp != nil {
				if remark == "" {
					remark = grp.Remark
				}
				if siteType == "" {
					siteType = grp.SiteType
				}
			}
			row := app.SWASInstance{
				GroupKey:           pair.groupKey,
				AccountRemark:      remark,
				SiteType:           siteType,
				RegionID:           pair.regionID,
				InstanceID:         ri.InstanceID,
				InstanceName:       ri.InstanceName,
				Status:             ri.Status,
				PublicIP:           ri.PublicIPAddress,
				InnerIP:            ri.InnerIPAddress,
				PlanID:             ri.PlanID,
				ChargeType:         ri.ChargeType,
				ExpiredTime:        ri.ExpiredTime,
				CPU:                ri.CPU,
				MemoryGB:           ri.MemoryGB,
				DiskGB:             ri.DiskSizeGB,
				BandwidthMbps:      ri.BandwidthMbps,
				TrafficUsedGB:      prev.TrafficUsedGB,
				TrafficTotalGB:     prev.TrafficTotalGB,
				TrafficRemainingGB: prev.TrafficRemainingGB,
				TrafficOverflowGB:  prev.TrafficOverflowGB,
				ThresholdPercent:   prev.ThresholdPercent,
				AutoStopEnabled:    prev.AutoStopEnabled,
				AutoStoppedAt:      prev.AutoStoppedAt,
				LastSyncAt:         now.Unix(),
			}
			if !hasPrev {
				row.ThresholdPercent = 95
			}
			if pkgErr == nil {
				if pkg, ok := pkgs[ri.InstanceID]; ok {
					row.TrafficUsedGB = pkg.TrafficUsedGB
					row.TrafficTotalGB = pkg.TrafficTotalGB
					row.TrafficRemainingGB = pkg.TrafficRemainingGB
					row.TrafficOverflowGB = pkg.TrafficOverflowGB
				}
			}
			if err := w.Store.UpsertSWASInstance(row); err != nil {
				w.Store.AddLog("warning", fmt.Sprintf("保存轻量服务器状态失败 [%s]: %v", ri.InstanceID, err))
			}
		}
	}

	updated, err := w.Store.ListSWASInstances()
	if err != nil {
		return
	}
	bjNow := app.BillingNow(now)
	for _, inst := range updated {
		if ctx.Err() != nil {
			return
		}
		if !inst.AutoStopEnabled || !strings.EqualFold(inst.Status, "Running") || inst.TrafficTotalGB <= 0 || inst.ThresholdPercent <= 0 {
			continue
		}
		usedPct := (inst.TrafficUsedGB / inst.TrafficTotalGB) * 100
		if usedPct < inst.ThresholdPercent {
			continue
		}
		label := swasLabel(inst)
		if w.DryRun() {
			w.Store.AddLog("info", fmt.Sprintf("[模拟演练] 轻量服务器 %s (%s) 月度流量包已达 %.1f%% (%.2f/%.2f GB ≥ 阈值 %.1f%%)，模拟触发自动停机", label, inst.InstanceID, usedPct, inst.TrafficUsedGB, inst.TrafficTotalGB, inst.ThresholdPercent))
			continue
		}
		svc, _ := w.serviceForGroup(inst.GroupKey, inst.RegionID)
		if svc == nil {
			continue
		}
		stopCtx, cancelStop := context.WithTimeout(ctx, 15*time.Second)
		stopErr := svc.StopSWASInstance(stopCtx, inst.RegionID, inst.InstanceID)
		cancelStop()
		if stopErr != nil {
			w.Store.AddLog("error", fmt.Sprintf("轻量服务器超额自动停机失败 [%s/%s]: %v", label, inst.InstanceID, stopErr))
			continue
		}
		_ = w.Store.SetSWASAutoStopped(inst.ID, now.Unix())
		inst.Status = "Stopping"
		inst.LastSyncAt = now.Unix()
		_ = w.Store.UpsertSWASInstance(inst)

		summary := fmt.Sprintf("%s (%s) 月流量包已用 %.1f%%（%.2f/%.2f GB ≥ %.1f%%），已自动停机", label, inst.InstanceID, usedPct, inst.TrafficUsedGB, inst.TrafficTotalGB, inst.ThresholdPercent)
		w.Store.AddLog("warning", "轻量服务器流量保护自动停机："+summary)
		_ = w.dispatchEvent(ctx, notify.Event{
			Title:     "轻量服务器流量保护自动停机",
			Summary:   summary,
			AccountID: label,
			Text: fmt.Sprintf("【ECS 控制台】轻量应用服务器 (SWAS) 流量保护自动停机\n实例: %s (%s)\n区域: %s\n公网 IP: %s\n本月流量包: %.2f / %.2f GB (%.1f%%)\n保护阈值: %.1f%%\n动作: 已调用 StopInstance 自动停机防止超额计费\n时间: %s",
				label, inst.InstanceID, inst.RegionID, firstNonEmpty(inst.PublicIP, "暂无"), inst.TrafficUsedGB, inst.TrafficTotalGB, usedPct, inst.ThresholdPercent, bjNow.Format("2006-01-02 15:04:05")),
			Fields: map[string]string{
				"instance_id": inst.InstanceID,
				"region":      inst.RegionID,
				"reason":      "swas_traffic_guard",
				"action":      "stop_swas",
			},
		})
	}
}

// EvaluateStockWatch checks live ECS stock availability (DescribeAvailableResource)
// and, when rule.MaxHourlyPrice > 0, latest Spot hourly pricing (DescribeSpotPriceHistory).
// When both AlertOnStock and MaxHourlyPrice > 0 are configured, both in-stock AND
// latestPrice <= MaxHourlyPrice must hold for triggered to be true.
func (w *Worker) EvaluateStockWatch(ctx context.Context, rule app.StockWatchRule, now time.Time) (status string, price float64, triggered bool, err error) {
	if w == nil {
		return "Error", 0, false, fmt.Errorf("worker is nil")
	}
	region := strings.TrimSpace(rule.RegionID)
	instanceType := strings.TrimSpace(rule.InstanceType)
	zoneID := strings.TrimSpace(rule.ZoneID)
	if region == "" || instanceType == "" {
		return "Error", 0, false, fmt.Errorf("库存监控规则缺少 regionId 或 instanceType")
	}
	svc, _ := w.serviceForGroup(rule.GroupKey, region)
	if svc == nil || svc.ECS == nil {
		return "Error", 0, false, fmt.Errorf("未找到可用的云服务客户端")
	}

	spotStrategy := strings.TrimSpace(rule.SpotStrategy)
	switch spotStrategy {
	case "SpotAsPriceGo", "SpotWithPriceLimit":
	default:
		spotStrategy = "NoSpot"
	}

	params := map[string]string{
		"RegionId":            region,
		"DestinationResource": "InstanceType",
		"InstanceType":        instanceType,
		"InstanceChargeType":  "PostPaid",
		"SpotStrategy":        spotStrategy,
		"NetworkCategory":     "vpc",
		"IoOptimized":         "optimized",
	}
	if zoneID != "" {
		params["ZoneId"] = zoneID
	}

	availCtx, cancelAvail := context.WithTimeout(ctx, 12*time.Second)
	res, callErr := svc.ECS.Call(availCtx, "DescribeAvailableResource", params)
	cancelAvail()
	if callErr != nil {
		return "Error", 0, false, callErr
	}

	inStock := availableResourceHasStock(res, zoneID, instanceType)
	status = "WithoutStock"
	if inStock {
		status = "WithStock"
	}

	latestPrice := -1.0
	wantSpot := rule.MaxHourlyPrice > 0 || (spotStrategy != "" && spotStrategy != "NoSpot")
	if wantSpot {
		priceCtx, cancelPrice := context.WithTimeout(ctx, 12*time.Second)
		points, pErr := svc.DescribeSpotPriceHistory(priceCtx, region, instanceType, zoneID, "linux", 1)
		cancelPrice()
		if pErr != nil {
			if rule.MaxHourlyPrice > 0 {
				return status, -1, false, pErr
			}
		} else if p := latestLowestSpotPrice(points, zoneID); p > 0 {
			latestPrice = p
		}
	}

	priceOK := rule.MaxHourlyPrice > 0 && latestPrice > 0 && latestPrice <= rule.MaxHourlyPrice
	switch {
	case rule.AlertOnStock && rule.MaxHourlyPrice > 0:
		triggered = inStock && priceOK
	case rule.AlertOnStock:
		triggered = inStock
	case rule.MaxHourlyPrice > 0:
		triggered = priceOK
	default:
		triggered = false
	}

	_ = now
	return status, latestPrice, triggered, nil
}

func availableResourceHasStock(res map[string]any, wantZone, wantType string) bool {
	zones := extractNestedMaps(res, "AvailableZones", "AvailableZone")
	if len(zones) == 0 {
		zones = extractNestedMaps(res, "Zones", "Zone")
	}
	for _, z := range zones {
		zID := strings.TrimSpace(stringValue(z["ZoneId"]))
		if wantZone != "" && zID != "" && !strings.EqualFold(zID, wantZone) {
			continue
		}
		availResList := extractNestedMaps(z, "AvailableResources", "AvailableResource")
		hasNested := false
		for _, ar := range availResList {
			supported := extractNestedMaps(ar, "SupportedResources", "SupportedResource")
			if len(supported) > 0 {
				hasNested = true
			}
			for _, sr := range supported {
				val := strings.TrimSpace(stringValue(sr["Value"]))
				if wantType != "" && val != "" && !strings.EqualFold(val, wantType) {
					continue
				}
				cat := strings.TrimSpace(stringValue(sr["StatusCategory"]))
				st := strings.TrimSpace(stringValue(sr["Status"]))
				if strings.EqualFold(cat, "WithStock") {
					return true
				}
				if cat == "" && strings.EqualFold(st, "Available") {
					return true
				}
			}
		}
		if !hasNested {
			zCat := strings.TrimSpace(stringValue(z["StatusCategory"]))
			zStatus := strings.TrimSpace(stringValue(z["Status"]))
			if strings.EqualFold(zCat, "WithStock") {
				return true
			}
			if zCat == "" && strings.EqualFold(zStatus, "Available") {
				return true
			}
		}
	}
	return false
}

func extractNestedMaps(root map[string]any, outer, inner string) []map[string]any {
	if root == nil {
		return nil
	}
	rawOuter, ok := root[outer]
	if !ok || rawOuter == nil {
		return nil
	}
	var slice []any
	switch v := rawOuter.(type) {
	case []any:
		slice = v
	case map[string]any:
		if rawInner, ok2 := v[inner]; ok2 {
			if s, ok3 := rawInner.([]any); ok3 {
				slice = s
			}
		}
	}
	if len(slice) == 0 {
		return nil
	}
	out := make([]map[string]any, 0, len(slice))
	for _, item := range slice {
		if m, ok := item.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func latestLowestSpotPrice(points []cloud.SpotPricePoint, wantZone string) float64 {
	type latestPoint struct {
		ts    string
		price float64
	}
	byZone := make(map[string]latestPoint)
	for _, p := range points {
		if p.SpotPrice <= 0 || math.IsNaN(p.SpotPrice) || math.IsInf(p.SpotPrice, 0) {
			continue
		}
		if wantZone != "" && p.ZoneID != "" && !strings.EqualFold(p.ZoneID, wantZone) {
			continue
		}
		zKey := strings.ToLower(strings.TrimSpace(p.ZoneID))
		cur, exists := byZone[zKey]
		if !exists || p.Timestamp > cur.ts || (p.Timestamp == cur.ts && p.SpotPrice < cur.price) {
			byZone[zKey] = latestPoint{ts: p.Timestamp, price: p.SpotPrice}
		}
	}
	best := 0.0
	for _, lp := range byZone {
		if lp.price > 0 && (best == 0 || lp.price < best) {
			best = lp.price
		}
	}
	return best
}

// runStockWatches evaluates enabled stock/price radar rules at most once every 5 minutes.
func (w *Worker) runStockWatches(ctx context.Context, now time.Time) {
	if w == nil || w.Store == nil || ctx.Err() != nil {
		return
	}
	rules, err := w.Store.ListStockWatches()
	if err != nil || len(rules) == 0 {
		return
	}
	enabled := make([]app.StockWatchRule, 0, len(rules))
	for _, r := range rules {
		if r.Enabled {
			enabled = append(enabled, r)
		}
	}
	if len(enabled) == 0 {
		return
	}
	if !w.Store.AlertOnce("stock_watches_last_run", stockWatchIntervalSec, now) {
		return
	}

	bjNow := app.BillingNow(now)
	for _, rule := range enabled {
		if ctx.Err() != nil {
			return
		}
		status, price, triggered, evalErr := w.EvaluateStockWatch(ctx, rule, now)
		if evalErr != nil {
			_ = w.Store.UpdateStockWatchResult(rule.ID, "Error", -1, now.Unix(), 0)
			if w.Store.AlertOnce(fmt.Sprintf("stock_watch_err_%d", rule.ID), 1800, now) {
				w.Store.AddLog("warning", fmt.Sprintf("库存/价格雷达巡检失败 [%s/%s]: %v", rule.RegionID, rule.InstanceType, evalErr))
			}
			continue
		}

		cooldownMin := rule.CooldownMinutes
		if cooldownMin <= 0 {
			cooldownMin = defaultStockCooldownMins
		}
		alertedAt := int64(0)
		if triggered && (rule.LastAlertAt == 0 || now.Unix()-rule.LastAlertAt >= int64(cooldownMin)*60) {
			alertedAt = now.Unix()
		}
		_ = w.Store.UpdateStockWatchResult(rule.ID, status, price, now.Unix(), alertedAt)

		if alertedAt > 0 {
			cur := strings.ToUpper(strings.TrimSpace(rule.Currency))
			if cur == "" {
				if app.NormalizeSiteType(rule.SiteType) == "china" {
					cur = "CNY"
				} else {
					cur = "USD"
				}
			}
			zoneNote := rule.RegionID
			if strings.TrimSpace(rule.ZoneID) != "" {
				zoneNote += " / " + rule.ZoneID
			}
			priceLine := ""
			displayPrice := price
			if displayPrice < 0 {
				displayPrice = 0
			}
			if displayPrice > 0 {
				priceLine = fmt.Sprintf(" · 抢占价 %.4f %s/h", displayPrice, cur)
			}
			summary := fmt.Sprintf("%s %s 状态 %s%s", zoneNote, rule.InstanceType, status, priceLine)
			w.Store.AddLog("info", "库存/价格雷达命中告警："+summary)
			_ = w.dispatchEvent(ctx, notify.Event{
				Title:     "实例库存/抢占式价格雷达告警",
				Summary:   summary,
				AccountID: zoneNote,
				Text: fmt.Sprintf("【ECS 控制台】热门规格库存 / 抢占式低价雷达命中\n地域/可用区: %s\n实例规格: %s\n竞价策略: %s\n当前库存状态: %s\n最新小时价: %.4f %s/h（目标上限: %.4f %s/h）\n冷却周期: %d 分钟\n时间: %s",
					zoneNote, rule.InstanceType, firstNonEmpty(rule.SpotStrategy, "NoSpot"), status, displayPrice, cur, rule.MaxHourlyPrice, cur, cooldownMin, bjNow.Format("2006-01-02 15:04:05")),
				Fields: map[string]string{
					"region":        rule.RegionID,
					"instance_type": rule.InstanceType,
					"reason":        "stock_watch_triggered",
				},
			})
		}
	}
}

func (w *Worker) costGuardAction() string {
	if w == nil || w.Store == nil {
		return "notify_only"
	}
	switch strings.ToLower(strings.TrimSpace(w.Store.GetSetting("cost_guard_action", ""))) {
	case "throttle_5m":
		return "throttle_5m"
	case "stop_charging":
		return "stop_charging"
	default:
		return "notify_only"
	}
}

func (w *Worker) costGuardDailyCap(currency string) float64 {
	if w == nil || w.Store == nil {
		return 0
	}
	var raw string
	switch strings.ToUpper(strings.TrimSpace(currency)) {
	case "USD":
		raw = w.Store.GetSetting("cost_guard_daily_usd", "")
	case "CNY":
		raw = w.Store.GetSetting("cost_guard_daily_cny", "")
	default:
		return 0
	}
	val, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || math.IsNaN(val) || math.IsInf(val, 0) || val <= 0 {
		return 0
	}
	return val
}

func (w *Worker) accountOwnerKey(a app.Account) string {
	if w != nil && w.Store != nil {
		if o := w.Store.Owner(a.AccessKeyID); o != "" {
			return o
		}
	}
	return store.Fingerprint("key:" + a.AccessKeyID)
}

// executeCostGuard enforces opt-in daily cost spike / cap auto-protection
// ("throttle_5m" or "stop_charging") at most once per owner per day.
func (w *Worker) executeCostGuard(ctx context.Context, owner, day, currency, action string, total, capLimit, avg float64, capExceeded, anomaly bool, now time.Time) {
	if w == nil || w.Store == nil || (action != "throttle_5m" && action != "stop_charging") {
		return
	}
	if !capExceeded && !anomaly {
		return
	}
	if !w.Store.AlertOnce("cost_guard_"+owner+"_"+day, 7*86400, now) {
		return
	}

	reasons := make([]string, 0, 2)
	if capExceeded {
		reasons = append(reasons, fmt.Sprintf("当日消费 %.3f %s 超过日上限 %.2f %s", total, currency, capLimit, currency))
	}
	if anomaly && avg > 0 {
		reasons = append(reasons, fmt.Sprintf("当日消费 %.3f %s 达到近 7 日日均 (%.3f %s) 的 %.0f%%", total, currency, avg, currency, total/avg*100))
	}
	reasonText := strings.Join(reasons, "；")

	if w.DryRun() {
		w.Store.AddLog("info", fmt.Sprintf("[模拟演练] 日费用护栏触发 (%s) [owner=%s, day=%s]：%s，演练模式未执行真实云端变更", action, owner, day, reasonText))
		return
	}

	accounts, err := w.Store.LoadAccounts(false)
	if err != nil {
		return
	}
	bjNow := app.BillingNow(now)
	curMonth := bjNow.Format("2006-01")
	forceStop := w.Store.GetSetting("force_stop", "0") == "1"

	var affected []string
	for _, acc := range accounts {
		if ctx.Err() != nil {
			break
		}
		if acc.CloudPresence == "missing" || acc.InstanceID == "" || acc.InstanceStatus != "Running" || acc.SoftBreakerState != "" {
			continue
		}
		if w.Store.Paused(acc.ID, now) || w.Store.AccountHasCriticalEIPSwitch(acc.ID) {
			continue
		}
		if w.accountOwnerKey(acc) != owner && acc.AccessKeyID != owner {
			continue
		}
		client := w.clientForAccount(acc)
		if client == nil {
			continue
		}

		switch action {
		case "throttle_5m":
			adv, ok := client.(cloud.AdvancedInstanceClient)
			if !ok {
				continue
			}
			acted, origBw := func() (bool, int) {
				w.Store.ActionMu.Lock()
				defer w.Store.ActionMu.Unlock()

				cur, lErr := w.Store.Account(acc.ID, false)
				if lErr != nil || cur == nil || cur.InstanceStatus != "Running" || cur.CloudPresence == "missing" || cur.SoftBreakerState != "" || w.Store.Paused(cur.ID, now) || w.Store.AccountHasCriticalEIPSwitch(cur.ID) {
					return false, 0
				}
				if strings.HasPrefix(w.Store.Observation(cur.ID).Mode, "共享带宽") {
					return false, 0
				}
				if strings.EqualFold(cur.PublicIPMode, "eip") && strings.TrimSpace(cur.EIPAllocationID) == "" {
					return false, 0
				}
				if cur.InternetBandwidth > 0 && cur.InternetBandwidth <= costGuardThrottleMbps {
					return false, 0
				}
				orig := cur.InternetBandwidth
				if orig <= 0 {
					orig = 100
				}
				rpcCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
				mErr := adv.ModifyBandwidth(rpcCtx, cur.RegionID, cur.InstanceID, cur.PublicIPMode, cur.EIPAllocationID, costGuardThrottleMbps)
				cancel()
				if mErr != nil {
					w.Store.AddLog("warning", fmt.Sprintf("日费用护栏限速失败 [%s]: %v", cur.InstanceID, mErr))
					return false, 0
				}
				if ReadThrottleRecord(w.Store, cur.ID) == nil {
					eipAllocID := ""
					if strings.EqualFold(cur.PublicIPMode, "eip") {
						eipAllocID = strings.TrimSpace(cur.EIPAllocationID)
					}
					rec := ThrottleRecord{
						OrigBandwidth:   orig,
						ThrottledTo:     costGuardThrottleMbps,
						Month:           curMonth,
						At:              now.Unix(),
						Source:          "cost_guard",
						EIPAllocationID: eipAllocID,
					}
					raw, _ := json.Marshal(rec)
					_ = w.Store.SetSetting(ThrottleKey(cur.ID), string(raw))
				}
				_ = w.Store.UpdateNetwork(cur.ID, map[string]any{"internet_max_bandwidth_out": costGuardThrottleMbps})
				return true, orig
			}()
			if acted {
				affected = append(affected, fmt.Sprintf("%s (%d→%d Mbps)", accountLabel(acc), origBw, costGuardThrottleMbps))
			}

		case "stop_charging":
			acted, stopMode := func() (bool, string) {
				w.Store.ActionMu.Lock()
				defer w.Store.ActionMu.Unlock()

				cur, lErr := w.Store.Account(acc.ID, false)
				if lErr != nil || cur == nil || cur.InstanceStatus != "Running" || cur.CloudPresence == "missing" || cur.SoftBreakerState != "" || w.Store.Paused(cur.ID, now) || w.Store.AccountHasCriticalEIPSwitch(cur.ID) {
					return false, ""
				}
				stopCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
				mode, sErr := w.stopInstancePreferred(stopCtx, client, cur, "StopCharging", forceStop)
				cancel()
				if sErr != nil {
					w.Store.AddLog("error", fmt.Sprintf("日费用护栏停机失败 [%s]: %v", cur.InstanceID, sErr))
					return false, ""
				}
				_ = w.Store.SetInstanceStatus(cur.ID, "Stopping")
				_ = w.Store.SetAutoStartBlocked(cur.ID, true)
				return true, mode
			}()
			if acted {
				affected = append(affected, fmt.Sprintf("%s (%s)", accountLabel(acc), stopMode))
			}
		}
	}

	if len(affected) == 0 {
		return
	}
	title := "日费用护栏自动限速已触发"
	actionDesc := "已自动将运行中实例公网带宽降至 5 Mbps（保留原带宽记录，可一键或次月恢复）"
	if action == "stop_charging" {
		title = "日费用护栏自动停机已触发"
		actionDesc = "已优先按 StopCharging 省钱停机并暂停自动保活"
	}
	summary := fmt.Sprintf("%s；影响 %d 台实例：%s", reasonText, len(affected), strings.Join(affected, "、"))
	w.Store.AddLog("warning", title+"："+summary)
	_ = w.dispatchEvent(ctx, notify.Event{
		Title:     title,
		Summary:   summary,
		AccountID: owner,
		Text: fmt.Sprintf("【ECS 控制台】%s\n日期: %s\n触发原因: %s\n执行动作: %s\n涉及实例: %s\n时间: %s",
			title, day, reasonText, actionDesc, strings.Join(affected, "、"), bjNow.Format("2006-01-02 15:04:05")),
		Fields: map[string]string{
			"reason": "cost_guard_" + action,
			"action": action,
		},
	})
}

// inTimeWindowHHMM evaluates whether bjNow falls inside [startHHMM, endHHMM) in Beijing time.
// Supports both normal (e.g. "01:00"-"07:00") and midnight-crossing (e.g. "23:00"-"07:00")
// windows, as well as "24:00" as end-of-day. Returns (false, false) on invalid or empty bounds.
func inTimeWindowHHMM(bjNow time.Time, startHHMM, endHHMM string) (bool, bool) {
	startHHMM = strings.TrimSpace(startHHMM)
	endHHMM = strings.TrimSpace(endHHMM)
	if startHHMM == "" || endHHMM == "" {
		return false, false
	}
	sm, err1 := app.ParseClockMinutes(startHHMM, false)
	em, err2 := app.ParseClockMinutes(endHHMM, true)
	if err1 != nil || err2 != nil || sm < 0 || em < 0 || sm == em {
		return false, false
	}
	bj := app.BillingNow(bjNow)
	cur := bj.Hour()*60 + bj.Minute()
	if sm < em {
		return cur >= sm && cur < em, true
	}
	return cur >= sm || cur < em, true
}

// reconcileBandwidthSchedules applies time-of-day peak/off-peak bandwidth tiers
// on running instances with BwScheduleEnabled while never overriding an active
// emergency auto-throttle (throttle_orig_<id>).
func (w *Worker) reconcileBandwidthSchedules(ctx context.Context, accounts []app.Account, now time.Time) {
	if w == nil || w.Store == nil || ctx.Err() != nil {
		return
	}
	bjNow := app.BillingNow(now)
	for _, acc := range accounts {
		if ctx.Err() != nil {
			return
		}
		if !acc.BwScheduleEnabled || acc.BwScheduleLowMbps < 1 || acc.BwScheduleNormalMbps < 1 {
			continue
		}
		if acc.InstanceID == "" || acc.CloudPresence == "missing" || acc.InstanceStatus != "Running" || acc.SoftBreakerState != "" {
			continue
		}
		if w.Store.Paused(acc.ID, now) || w.Store.AccountHasCriticalEIPSwitch(acc.ID) {
			continue
		}
		// Emergency traffic/cost throttle takes precedence: never raise bandwidth above it.
		if strings.TrimSpace(w.Store.GetSetting(ThrottleKey(acc.ID), "")) != "" || ReadThrottleRecord(w.Store, acc.ID) != nil {
			continue
		}
		if strings.HasPrefix(w.Store.Observation(acc.ID).Mode, "共享带宽") {
			continue
		}
		if strings.EqualFold(acc.PublicIPMode, "eip") && strings.TrimSpace(acc.EIPAllocationID) == "" {
			continue
		}
		inLow, valid := inTimeWindowHHMM(bjNow, acc.BwScheduleLowStart, acc.BwScheduleLowEnd)
		if !valid {
			continue
		}
		var target int
		var nextActive bool
		var phaseLabel string
		switch {
		case inLow && !acc.BwScheduleActive:
			target = acc.BwScheduleLowMbps
			nextActive = true
			phaseLabel = "低谷限速"
		case !inLow && acc.BwScheduleActive:
			target = acc.BwScheduleNormalMbps
			nextActive = false
			phaseLabel = "常规恢复"
		default:
			continue
		}
		if !strings.EqualFold(acc.PublicIPMode, "eip") && target > 100 {
			target = 100
		}
		if target > 1000 {
			target = 1000
		}
		if w.DryRun() {
			if w.Store.AlertOnce(fmt.Sprintf("bw_sched_dry_%d_%v", acc.ID, nextActive), 1800, now) {
				w.Store.AddLog("info", fmt.Sprintf("[模拟演练] 分时带宽计划 [%s]（%s）：模拟调整至 %d Mbps", accountLabel(acc), phaseLabel, target))
			}
			continue
		}

		client := w.clientForAccount(acc)
		adv, ok := client.(cloud.AdvancedInstanceClient)
		if !ok || client == nil {
			continue
		}

		func() {
			w.Store.ActionMu.Lock()
			defer w.Store.ActionMu.Unlock()

			cur, lErr := w.Store.Account(acc.ID, false)
			if lErr != nil || cur == nil || !cur.BwScheduleEnabled || cur.InstanceStatus != "Running" || cur.CloudPresence == "missing" || cur.SoftBreakerState != "" {
				return
			}
			if w.Store.Paused(cur.ID, now) || w.Store.AccountHasCriticalEIPSwitch(cur.ID) {
				return
			}
			if strings.TrimSpace(w.Store.GetSetting(ThrottleKey(cur.ID), "")) != "" || ReadThrottleRecord(w.Store, cur.ID) != nil {
				return
			}
			if cur.BwScheduleActive == nextActive {
				return
			}
			effTarget := target
			if !strings.EqualFold(cur.PublicIPMode, "eip") && effTarget > 100 {
				effTarget = 100
			}
			rpcCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
			mErr := adv.ModifyBandwidth(rpcCtx, cur.RegionID, cur.InstanceID, cur.PublicIPMode, cur.EIPAllocationID, effTarget)
			cancel()
			if mErr != nil {
				if w.Store.AlertOnce(fmt.Sprintf("bw_sched_err_%d", cur.ID), 1800, now) {
					w.Store.AddLog("warning", fmt.Sprintf("分时带宽切换失败 [%s]（%s → %d Mbps）: %v", accountLabel(*cur), phaseLabel, effTarget, mErr))
				}
				return
			}
			_ = w.Store.SetAccountBwScheduleActive(cur.ID, nextActive)
			_ = w.Store.UpdateNetwork(cur.ID, map[string]any{"internet_max_bandwidth_out": effTarget})
			w.Store.AddLog("info", fmt.Sprintf("分时带宽已切换 [%s]（%s）：%d Mbps → %d Mbps", accountLabel(*cur), phaseLabel, cur.InternetBandwidth, effTarget))
		}()
	}
}
