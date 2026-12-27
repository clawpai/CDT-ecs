package worker

import (
	"context"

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

// SyncSWASRegion commits a single authoritative inventory. A cached value
// may remain visible, but only the current read can grant an auto-stop.
func SyncSWASRegion(ctx context.Context, st *store.Store, svc *cloud.Service, group, region, remark, siteType string, now time.Time) ([]app.SWASInstance, error) {
	st.SWASMu.Lock()
	defer st.SWASMu.Unlock()
	started := time.Now()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err := st.InvalidateSWASSamples(group, region); err != nil {
		return nil, err
	}
	existing, err := st.ListSWASInstances()
	if err != nil {
		return nil, err
	}
	local := map[string]app.SWASInstance{}
	for _, inst := range existing {
		if inst.GroupKey == group && inst.RegionID == region {
			local[inst.InstanceID] = inst
		}
	}
	listCtx, stop := context.WithTimeout(ctx, 15*time.Second)
	remote, err := svc.ListSWASInstances(listCtx, region)
	stop()
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(remote))
	for _, r := range remote {
		ids = append(ids, r.InstanceID)
	}
	pkgCtx, stop := context.WithTimeout(ctx, 15*time.Second)
	pkgs, pkgErr := svc.ListSWASTrafficPackages(pkgCtx, region, ids)
	stop()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if app.BillingNow(now).Format("2006-01") != app.BillingNow(now.Add(time.Since(started))).Format("2006-01") {
		return nil, fmt.Errorf("流量采样跨月，等待下次采集")
	}
	rows := make([]app.SWASInstance, 0, len(remote))
	missing := 0
	for _, ri := range remote {
		prev, hasPrev := local[ri.InstanceID]

		row := app.SWASInstance{
			GroupKey:           group,
			AccountRemark:      firstNonEmpty(remark, prev.AccountRemark),
			SiteType:           firstNonEmpty(siteType, prev.SiteType),
			RegionID:           region,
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
				row.SampleAt = now.Unix()
				row.SampleCycle = app.BillingNow(now).Format("2006-01")
				row.SampleValid = true
				row.TrafficUsedGB = pkg.TrafficUsedGB
				row.TrafficTotalGB = pkg.TrafficTotalGB
				row.TrafficRemainingGB = pkg.TrafficRemainingGB
				row.TrafficOverflowGB = pkg.TrafficOverflowGB
			}
		}

		if !row.SampleValid {
			missing++
			row.SampleAt = prev.SampleAt
			row.SampleCycle = prev.SampleCycle
			if !hasPrev {
				row.TrafficTotalGB = ri.FlowGB
			}
		}
		rows = append(rows, row)
	}
	if err := st.SaveSWASSnapshot(group, region, rows); err != nil {
		return nil, err
	}
	// Return only identities known before the fetch. Newly discovered
	// instances have no guard consent for this round.
	var candidates []app.SWASInstance
	for _, row := range rows {
		if prev, ok := local[row.InstanceID]; ok && row.SampleValid && row.AutoStopEnabled && row.Status == "Running" {
			row.ID = prev.ID
			candidates = append(candidates, row)
		}
	}
	if pkgErr != nil {
		return nil, fmt.Errorf("流量包读取失败，保护待复核：%w", pkgErr)
	}
	if missing > 0 {
		return candidates, fmt.Errorf("%d 台无有效流量包，本轮不自动停机", missing)
	}
	return candidates, nil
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
	existing, err := w.Store.MonitoredSWASInstances()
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
	started := time.Now()
	for _, inst := range existing {
		pairSet[groupRegionKey{inst.GroupKey, inst.RegionID}] = struct{}{}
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

		var remark, site string
		if grp != nil {
			remark = grp.Remark
			site = grp.SiteType
		}
		sampleTime := now.Add(time.Since(started))
		sampleStart := time.Now()
		candidates, syncErr := SyncSWASRegion(ctx, w.Store, svc, pair.groupKey, pair.regionID, remark, site, sampleTime)
		if syncErr != nil && w.Store.AlertOnce("swas_sync_err_"+store.Fingerprint(pair.groupKey+"|"+pair.regionID), 1800, now) {
			msg := fmt.Sprintf("轻量同步待复核 [%s]：%s", pair.regionID, app.RedactLogMessage(syncErr.Error()))
			w.Store.AddLog("warning", msg)
			w.signal(ctx, "轻量流量保护待复核", msg)
		}
		for _, sample := range candidates {
			if ctx.Err() != nil {
				return
			}
			w.stopSWASOnSample(ctx, svc, sample, sampleTime, sampleStart)
		}
	}
}

func (w *Worker) stopSWASOnSample(ctx context.Context, svc *cloud.Service, sample app.SWASInstance, now, started time.Time) {
	w.Store.SWASMu.Lock()
	defer w.Store.SWASMu.Unlock()
	instPtr, err := w.Store.GetSWASInstance(sample.ID)
	if err != nil || instPtr == nil || ctx.Err() != nil {
		return
	}
	inst := *instPtr
	bjNow := app.BillingNow(now.Add(time.Since(started)))
	if !inst.SampleValid || inst.InstanceID != sample.InstanceID || inst.RegionID != sample.RegionID || inst.GroupKey != sample.GroupKey ||
		inst.SampleCycle != bjNow.Format("2006-01") || inst.SampleAt != sample.SampleAt || bjNow.Unix()-inst.SampleAt > 120 || inst.TrafficUsedGB != sample.TrafficUsedGB || inst.TrafficTotalGB != sample.TrafficTotalGB ||
		inst.ThresholdPercent != sample.ThresholdPercent || !inst.AutoStopEnabled || inst.Status != "Running" || inst.TrafficTotalGB <= 0 || inst.ThresholdPercent < 10 || inst.ThresholdPercent > 100 {
		return
	}
	if inst.AutoStoppedAt > 0 && now.Unix()-inst.AutoStoppedAt < 600 {
		return
	}
	usedPct := (inst.TrafficUsedGB / inst.TrafficTotalGB) * 100
	if usedPct < inst.ThresholdPercent {
		return
	}
	label := swasLabel(inst)
	if w.DryRun() {
		w.Store.AddLog("info", fmt.Sprintf("[模拟演练] 轻量服务器 %s (%s) 月度流量包已达 %.1f%% (%.2f/%.2f GB ≥ 阈值 %.1f%%)，模拟触发自动停机", label, inst.InstanceID, usedPct, inst.TrafficUsedGB, inst.TrafficTotalGB, inst.ThresholdPercent))
		return
	}
	stopCtx, cancelStop := context.WithTimeout(ctx, 15*time.Second)
	stopErr := svc.StopSWASInstance(stopCtx, inst.RegionID, inst.InstanceID)
	cancelStop()
	if stopErr != nil {
		w.Store.AddLog("error", fmt.Sprintf("轻量服务器超额自动停机失败 [%s/%s]: %v", label, inst.InstanceID, stopErr))
		return
	}
	if err := w.Store.SetSWASAutoStopped(inst.ID, now.Unix()); err != nil {
		w.Store.AddLog("error", "轻量停机时间保存失败")
	}
	inst.Status = "Stopping"
	inst.LastSyncAt = now.Unix()
	if err := w.Store.UpsertSWASInstance(inst); err != nil {
		w.Store.AddLog("error", "轻量停机状态保存失败")
	}

	summary := fmt.Sprintf("%s (%s) 月流量包已用 %.1f%%（%.2f/%.2f GB ≥ %.1f%%），已提交停机", label, inst.InstanceID, usedPct, inst.TrafficUsedGB, inst.TrafficTotalGB, inst.ThresholdPercent)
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

// EvaluateStockWatch checks live ECS stock availability (DescribeAvailableResource)
// and, when rule.MaxHourlyPrice > 0, latest Spot hourly pricing (DescribeSpotPriceHistory).
// When both AlertOnStock and MaxHourlyPrice > 0 are configured, both in-stock AND
// latestPrice <= MaxHourlyPrice must hold for triggered to be true.
func (w *Worker) EvaluateStockWatch(ctx context.Context, rule app.StockWatchRule, now time.Time) (string, float64, bool, error) {
	if w == nil {
		return "Error", -1, false, fmt.Errorf("库存客户端未初始化")
	}
	svc, _ := w.serviceForGroup(rule.GroupKey, rule.RegionID)
	result, err := CheckStock(ctx, svc, rule, now)
	if err != nil {
		return "Error", -1, false, err
	}
	return result.Status, result.Price, result.Triggered, nil
}

type StockResult struct {
	Status                                 string
	Zones                                  []string
	Price                                  float64
	Currency, BestZone, Timestamp, Warning string
	Triggered                              bool
}

func CheckStock(ctx context.Context, svc *cloud.Service, rule app.StockWatchRule, now time.Time) (StockResult, error) {
	result := StockResult{Status: "WithoutStock", Price: -1, Zones: []string{}, Currency: rule.Currency}
	region, instanceType, zoneID := strings.TrimSpace(rule.RegionID), strings.TrimSpace(rule.InstanceType), strings.TrimSpace(rule.ZoneID)
	if svc == nil || svc.ECS == nil || region == "" || instanceType == "" {
		return result, fmt.Errorf("缺少库存客户端、地域或规格")
	}
	if result.Currency == "" {
		result.Currency = "USD"
		if app.NormalizeSiteType(rule.SiteType) == "china" {
			result.Currency = "CNY"
		}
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
		return result, callErr
	}

	zones := extractNestedMaps(res, "AvailableZones", "AvailableZone")
	if len(zones) == 0 {
		zones = extractNestedMaps(res, "Zones", "Zone")
	}
	stock := map[string]bool{}
	checked, incomplete := false, false
	for _, z := range zones {
		id := strings.TrimSpace(stringValue(z["ZoneId"]))
		if id == "" || zoneID != "" && zoneID != id || stock[id] {
			continue
		}
		if rid := stringValue(z["RegionId"]); rid != "" && rid != region {
			continue
		}
		available, known := instanceTypeStock(z, instanceType)
		checked = true
		incomplete = incomplete || !known
		if available {
			stock[id] = true
			result.Zones = append(result.Zones, id)
		}
	}
	sort.Strings(result.Zones)
	inStock := len(stock) > 0
	if inStock {
		result.Status = "WithStock"
	} else if incomplete || !checked {
		result.Status = "Unknown"
	}
	if rule.MaxHourlyPrice > 0 || spotStrategy != "NoSpot" {
		pc, cancel := context.WithTimeout(ctx, 12*time.Second)
		points, e := svc.DescribeSpotPriceHistory(pc, region, instanceType, zoneID, "linux", 1)
		cancel()
		if e != nil {
			if rule.MaxHourlyPrice > 0 {
				return result, e
			}
			result.Warning = app.RedactLogMessage(e.Error())
		} else {
			chooseSpot(&result, points, rule, stock, now)
			if result.Price < 0 {
				result.Warning = "没有同规格、币种和有效期匹配的报价，请复核可用区和库存"
			}
		}
	}
	if result.Status == "Unknown" {
		result.Warning = strings.TrimSpace("未返回足以确认目标规格库存的明细。 " + result.Warning)
	}
	priceOK := rule.MaxHourlyPrice > 0 && result.Price > 0 && result.Price <= rule.MaxHourlyPrice
	result.Triggered = rule.AlertOnStock && inStock && (rule.MaxHourlyPrice <= 0 || priceOK) || !rule.AlertOnStock && priceOK
	return result, nil
}

func chooseSpot(out *StockResult, points []cloud.SpotPricePoint, rule app.StockWatchRule, stock map[string]bool, now time.Time) {
	latest := map[string]cloud.SpotPricePoint{}
	for _, pt := range points {
		if pt.ZoneID == "" || rule.ZoneID != "" && rule.ZoneID != pt.ZoneID || rule.AlertOnStock && !stock[pt.ZoneID] || pt.InstanceType != rule.InstanceType || pt.Currency != out.Currency {
			continue
		}
		t, ok := cloud.ParseAliyunTime(pt.Timestamp)
		if !ok || now.Sub(t) > 6*time.Hour || t.After(now.Add(time.Minute)) {
			continue
		}
		if cur, ok := latest[pt.ZoneID]; !ok || pt.Timestamp > cur.Timestamp {
			latest[pt.ZoneID] = pt
		}
	}
	for zone, pt := range latest {
		if pt.SpotPrice <= 0 || math.IsNaN(pt.SpotPrice) || math.IsInf(pt.SpotPrice, 0) {
			continue
		}
		if out.Price < 0 || pt.SpotPrice < out.Price || pt.SpotPrice == out.Price && zone < out.BestZone {
			out.Price = pt.SpotPrice
			out.BestZone = zone
			out.Timestamp = pt.Timestamp
		}
	}
}

// Alibaba Cloud's zone status covers any saleable resource. Only an
// exact supported InstanceType row can confirm the requested SKU is in stock.
func instanceTypeStock(z map[string]any, wantType string) (bool, bool) {
	status := func(r map[string]any) (bool, bool) {
		cat, state := stringValue(r["StatusCategory"]), stringValue(r["Status"])
		if state == "SoldOut" || cat == "WithoutStock" || cat == "ClosedWithoutStock" {
			return false, true
		}
		if state != "" && state != "Available" {
			return false, false
		}
		switch cat {
		case "WithStock", "ClosedWithStock":
			return true, true
		case "":
			return state == "Available", state == "Available"
		default:
			return false, false
		}
	}
	if ok, known := status(z); known && !ok {
		return false, true
	}
	for _, resource := range extractNestedMaps(z, "AvailableResources", "AvailableResource") {
		if stringValue(resource["Type"]) != "InstanceType" {
			continue
		}
		for _, r := range extractNestedMaps(resource, "SupportedResources", "SupportedResource") {
			if stringValue(r["Value"]) == wantType {
				return status(r)
			}
		}
	}
	return false, false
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
		svc, _ := w.serviceForGroup(rule.GroupKey, rule.RegionID)
		result, evalErr := CheckStock(ctx, svc, rule, now)
		status, price, triggered := result.Status, result.Price, result.Triggered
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
			if zone := firstNonEmpty(result.BestZone, rule.ZoneID); zone != "" {
				zoneNote += " / " + zone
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
// ("throttle_5m" or "stop_charging") per resource, currency and billing day. Never consume a receipt in simulation.
func (w *Worker) executeCostGuard(ctx context.Context, owner, day, currency, action string, total, capLimit, avg float64, capExceeded, anomaly bool, now time.Time) {
	if w == nil || w.Store == nil || (action != "throttle_5m" && action != "stop_charging") {
		return
	}
	if !capExceeded && !anomaly {
		return
	}
	if day != app.BillingNow(now).Format("2006-01-02") {
		return
	}

	reasons := make([]string, 0, 2)
	if capExceeded {
		reasons = append(reasons, fmt.Sprintf("当日已出账 %.3f %s 达到日上限 %.2f %s", total, currency, capLimit, currency))
	}
	if anomaly && avg > 0 {
		reasons = append(reasons, fmt.Sprintf("当日已出账 %.3f %s 达到近 7 日日均 (%.3f %s) 的 %.0f%%", total, currency, avg, currency, total/avg*100))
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
	var affected []string
	for _, a := range accounts {
		if ctx.Err() != nil {
			_ = w.Store.SetSetting("bill_action_retry_"+owner, day)
			break
		}
		if a.InstanceID == "" || (w.accountOwnerKey(a) != owner && a.AccessKeyID != owner) {
			continue
		}
		msg, err := w.applyDailyGuard(ctx, a, owner, day, currency, action, now)
		if err != nil {
			w.Store.AddLog("warning", fmt.Sprintf("日费用护栏未完成 [%s]：%v", a.InstanceID, err))
			_ = w.Store.SetSetting("bill_action_retry_"+owner, day)
			continue
		}
		if msg != "" {
			affected = append(affected, msg)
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
			if cur.BwScheduleActive == nextActive || cur.BwScheduleLowStart != acc.BwScheduleLowStart || cur.BwScheduleLowEnd != acc.BwScheduleLowEnd || cur.BwScheduleLowMbps != acc.BwScheduleLowMbps || cur.BwScheduleNormalMbps != acc.BwScheduleNormalMbps || cur.InstanceID != acc.InstanceID || cur.AccessKeyID != acc.AccessKeyID || cur.RegionID != acc.RegionID || cur.EIPAllocationID != acc.EIPAllocationID || cur.PublicIPMode != acc.PublicIPMode || w.DryRun() {
				return
			}
			effTarget := target
			for _, bw := range []int{cur.BwScheduleLowMbps, cur.BwScheduleNormalMbps} {
				if e := cloud.ValidateBandwidth(*cur, bw, w.Store.Observation(cur.ID).Mode); e != nil {
					if w.Store.AlertOnce(fmt.Sprintf("bw_invalid_%d", cur.ID), 1800, now) {
						w.Store.AddLog("warning", "分时带宽计划已跳过，请修正配置："+e.Error())
					}
					return
				}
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
			if err := w.Store.RecordBandwidthTransition(*cur, nextActive, effTarget); err != nil {
				w.Store.AddLog("warning", fmt.Sprintf("分时带宽已提交，本地记录失败 [%s]，请同步核对：%v", accountLabel(*cur), err))
				return
			}
			w.Store.AddLog("info", fmt.Sprintf("分时带宽已切换 [%s]（%s）：%d Mbps → %d Mbps", accountLabel(*cur), phaseLabel, cur.InternetBandwidth, effTarget))
		}()
	}
}
