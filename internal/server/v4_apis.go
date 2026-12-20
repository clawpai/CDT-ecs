package server

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/store"
)

var processStartedAt = time.Now()

func (s *Server) isDryRun() bool {
	return s != nil && s.Store != nil && s.Store.GetSetting("dry_run", "0") == "1"
}

func (s *Server) ownerKeyForGroup(g app.AccountGroup) string {
	owner := strings.TrimSpace(s.Store.Owner(g.AccessKeyID))
	if owner == "" {
		owner = strings.TrimSpace(g.Owner)
	}
	if owner == "" {
		owner = store.Fingerprint("key:" + strings.TrimSpace(g.AccessKeyID))
	}
	return owner
}

func (s *Server) resolveGroupAndRegion(r *http.Request, data map[string]any) (*app.AccountGroup, string, *cloud.Service, int, string) {
	groupKey := strings.TrimSpace(stringValue(data["groupKey"]))
	if groupKey == "" && r != nil {
		groupKey = strings.TrimSpace(r.URL.Query().Get("groupKey"))
	}
	if groupKey == "" {
		return nil, "", nil, http.StatusBadRequest, "缺少账号组标识 (groupKey)"
	}
	g, err := s.groupByKey(groupKey)
	if err != nil || g == nil {
		return nil, "", nil, http.StatusNotFound, "账号组不存在"
	}
	regionID := strings.TrimSpace(stringValue(data["regionId"]))
	if regionID == "" && r != nil {
		regionID = strings.TrimSpace(r.URL.Query().Get("regionId"))
	}
	if regionID == "" {
		regionID = strings.TrimSpace(g.RegionID)
	}
	if !app.ValidRegionID(regionID) {
		return nil, "", nil, http.StatusBadRequest, "地域 ID 格式无效"
	}
	svc := s.serviceForGroup(*g)
	if svc == nil {
		return g, regionID, nil, http.StatusServiceUnavailable, "云客户端未配置，请设置阿里云凭据后重试"
	}
	return g, regionID, svc, http.StatusOK, ""
}

func (s *Server) authenticateAPIKey(r *http.Request, allowedScopes ...string) (*app.APIKeyRecord, bool) {
	if s == nil || s.Store == nil || r == nil {
		return nil, false
	}
	token := bearerOrHeaderToken(r)
	if token == "" {
		return nil, false
	}
	rec, ok := s.Store.VerifyAPIKey(token, "")
	if !ok || rec == nil {
		return nil, false
	}
	if len(allowedScopes) == 0 {
		return rec, true
	}
	granted := map[string]bool{}
	for _, part := range strings.Split(strings.ToLower(rec.Scopes), ",") {
		if tok := strings.TrimSpace(part); tok != "" {
			granted[tok] = true
		}
	}
	for _, scope := range allowedScopes {
		if granted[strings.ToLower(strings.TrimSpace(scope))] {
			return rec, true
		}
	}
	return nil, false
}

func parseStringSlice(raw any) []string {
	switch v := raw.(type) {
	case nil:
		return nil
	case []string:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s := strings.TrimSpace(item); s != "" {
				out = append(out, s)
			}
		}
		return out
	case []any:
		limit := len(v)
		if limit > 256 {
			limit = 256
		}
		out := make([]string, 0, limit)
		for i := 0; i < limit; i++ {
			if s := strings.TrimSpace(stringValue(v[i])); s != "" {
				out = append(out, s)
			}
		}
		return out
	case string:
		rawStr := strings.ReplaceAll(v, "，", ",")
		parts := strings.Split(rawStr, ",")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			if s := strings.TrimSpace(p); s != "" {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

func validateHHMM2359(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	parts := strings.Split(v, ":")
	if len(parts) != 2 || len(parts[0]) < 1 || len(parts[0]) > 2 || len(parts[1]) != 2 {
		return "", fmt.Errorf("时间格式错误，应为 HH:MM（00:00–23:59）")
	}
	for _, p := range parts {
		for i := 0; i < len(p); i++ {
			if p[i] < '0' || p[i] > '9' {
				return "", fmt.Errorf("时间格式错误，应为 HH:MM（00:00–23:59）")
			}
		}
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return "", fmt.Errorf("时间范围错误，应为 00:00–23:59")
	}
	return fmt.Sprintf("%02d:%02d", h, m), nil
}

func parseStrictFloat(raw any) (float64, bool) {
	var out float64
	switch v := raw.(type) {
	case float64:
		out = v
	case float32:
		out = float64(v)
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case json.Number:
		f, err := v.Float64()
		if err != nil {
			return 0, false
		}
		out = f
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return 0, false
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return 0, false
		}
		out = f
	default:
		return 0, false
	}
	if math.IsNaN(out) || math.IsInf(out, 0) {
		return 0, false
	}
	return out, true
}

func parseStrictInt(raw any) (int, bool) {
	f, ok := parseStrictFloat(raw)
	if !ok || f != math.Trunc(f) || f < math.MinInt32 || f > math.MaxInt32 {
		return 0, false
	}
	return int(f), true
}

// --- 2. CDT Service Status & Per-Region Breakdown ---

func (s *Server) getCDTDiagnostics(w http.ResponseWriter, r *http.Request, data map[string]any) {
	groupKey := strings.TrimSpace(stringValue(data["groupKey"]))
	if groupKey == "" && r != nil {
		groupKey = strings.TrimSpace(r.URL.Query().Get("groupKey"))
	}
	refresh := truthy(data["refresh"])
	if !refresh && r != nil {
		refresh = truthy(r.URL.Query().Get("refresh"))
	}
	groups, err := s.Store.LoadGroups()
	if err != nil {
		s.error(w, http.StatusInternalServerError, "读取账号组失败")
		return
	}
	selected := make([]app.AccountGroup, 0, len(groups))
	for _, g := range groups {
		if groupKey != "" && g.GroupKey != groupKey {
			continue
		}
		selected = append(selected, g)
	}
	if groupKey != "" && len(selected) == 0 {
		s.error(w, http.StatusNotFound, "账号组不存在")
		return
	}

	type cdtDiagItem struct {
		OwnerKey           string                   `json:"ownerKey"`
		GroupKey           string                   `json:"groupKey"`
		Remark             string                   `json:"remark"`
		SiteType           string                   `json:"siteType"`
		Enabled            bool                     `json:"enabled"`
		CrossBorderEnabled bool                     `json:"crossBorderEnabled"`
		CrossBorderKnown   bool                     `json:"crossBorderKnown"`
		Regions            []cloud.CDTRegionTraffic `json:"regions"`
		CheckedAt          int64                    `json:"checkedAt"`
		Error              string                   `json:"error,omitempty"`
	}

	seen := map[string]bool{}
	items := make([]cdtDiagItem, 0, len(selected))
	for _, g := range selected {
		ownerKey := s.ownerKeyForGroup(g)
		if seen[ownerKey] {
			continue
		}
		seen[ownerKey] = true

		item := cdtDiagItem{
			OwnerKey: ownerKey,
			GroupKey: g.GroupKey,
			Remark:   fallback(g.Remark, maskKey(g.AccessKeyID)),
			SiteType: app.NormalizeSiteType(g.SiteType),
			Regions:  []cloud.CDTRegionTraffic{},
		}

		if !refresh {
			if cached, cErr := s.Store.GetCDTStatusCache(ownerKey); cErr == nil && cached != nil && cached.CheckedAt > 0 {
				item.Enabled = cached.Enabled
				item.CrossBorderEnabled = cached.CrossBorderEnabled
				item.CrossBorderKnown = cached.CrossBorderKnown
				item.CheckedAt = cached.CheckedAt
				var regions []cloud.CDTRegionTraffic
				if strings.TrimSpace(cached.RegionsJSON) != "" && json.Unmarshal([]byte(cached.RegionsJSON), &regions) == nil && regions != nil {
					item.Regions = regions
				}
				items = append(items, item)
				continue
			}
		}

		svc := s.serviceForGroup(g)
		if svc == nil {
			item.Error = "云客户端未配置"
			items = append(items, item)
			continue
		}

		ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
		st, stErr := svc.GetCDTServiceStatus(ctx)
		if stErr != nil {
			cancel()
			item.Error = app.RedactLogMessage(stErr.Error())
			items = append(items, item)
			continue
		}
		item.Enabled = st.Enabled
		item.CrossBorderEnabled = st.CrossBorderEnabled
		item.CrossBorderKnown = st.CrossBorderKnown
		item.CheckedAt = st.CheckedAt
		if item.CheckedAt == 0 {
			item.CheckedAt = time.Now().Unix()
		}

		regions, brkErr := svc.GetCDTTrafficBreakdown(ctx)
		cancel()
		if brkErr != nil {
			if st.Enabled {
				item.Error = app.RedactLogMessage(brkErr.Error())
			}
		} else if regions != nil {
			item.Regions = regions
		}

		rawRegions, _ := json.Marshal(item.Regions)
		_ = s.Store.SaveCDTStatusCache(app.CDTStatusCache{
			OwnerKey:           ownerKey,
			Enabled:            item.Enabled,
			CrossBorderEnabled: item.CrossBorderEnabled,
			CrossBorderKnown:   item.CrossBorderKnown,
			RegionsJSON:        string(rawRegions),
			CheckedAt:          item.CheckedAt,
		})
		items = append(items, item)
	}

	s.json(w, http.StatusOK, map[string]any{
		"success":   true,
		"items":     items,
		"data":      items,
		"queriedAt": time.Now().Unix(),
	})
}

func (s *Server) openCDTService(w http.ResponseWriter, r *http.Request, data map[string]any) {
	if s.isDryRun() {
		s.error(w, http.StatusConflict, "当前处于模拟演练模式 (Dry-Run)，已禁止开通云端 CDT 服务")
		return
	}
	groupKey := strings.TrimSpace(stringValue(data["groupKey"]))
	if groupKey == "" {
		s.error(w, http.StatusBadRequest, "缺少账号组标识 (groupKey)")
		return
	}
	g, err := s.groupByKey(groupKey)
	if err != nil || g == nil {
		s.error(w, http.StatusNotFound, "账号组不存在")
		return
	}
	svc := s.serviceForGroup(*g)
	if svc == nil {
		s.cloudUnavailable(w)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	orderID, err := svc.OpenCDTService(ctx)
	if err != nil {
		s.error(w, http.StatusBadRequest, "开通 CDT 服务失败: "+err.Error())
		return
	}

	ownerKey := s.ownerKeyForGroup(*g)
	now := time.Now().Unix()
	cache := app.CDTStatusCache{
		OwnerKey:    ownerKey,
		Enabled:     true,
		RegionsJSON: "[]",
		CheckedAt:   now,
	}
	if st, stErr := svc.GetCDTServiceStatus(ctx); stErr == nil && st != nil {
		cache.Enabled = st.Enabled
		cache.CrossBorderEnabled = st.CrossBorderEnabled
		cache.CrossBorderKnown = st.CrossBorderKnown
		if st.CheckedAt > 0 {
			cache.CheckedAt = st.CheckedAt
		}
	}
	if regions, brkErr := svc.GetCDTTrafficBreakdown(ctx); brkErr == nil && regions != nil {
		if rawRegions, mErr := json.Marshal(regions); mErr == nil {
			cache.RegionsJSON = string(rawRegions)
		}
	}
	_ = s.Store.SaveCDTStatusCache(cache)

	s.Store.AddLog("info", fmt.Sprintf("已为账号组 %s 提交开通 CDT 云数据传输服务（订单号 %s）", fallback(g.Remark, maskKey(g.AccessKeyID)), fallback(orderID, "-")))
	s.json(w, http.StatusOK, map[string]any{
		"success": true,
		"orderId": orderID,
		"message": "CDT 服务开通请求已提交",
	})
}

// --- 3. SWAS (Simple Application Server) Management ---

func (s *Server) listSWASInstances(w http.ResponseWriter) {
	items, err := s.Store.ListSWASInstances()
	if err != nil {
		s.error(w, http.StatusInternalServerError, "读取轻量应用服务器列表失败")
		return
	}
	if items == nil {
		items = []app.SWASInstance{}
	}
	s.json(w, http.StatusOK, map[string]any{
		"success": true,
		"items":   items,
		"data":    items,
	})
}

func (s *Server) syncSWASInstances(w http.ResponseWriter, r *http.Request, data map[string]any) {
	groupKey := strings.TrimSpace(stringValue(data["groupKey"]))
	regionOverride := strings.TrimSpace(stringValue(data["regionId"]))
	if regionOverride != "" && !app.ValidRegionID(regionOverride) {
		s.error(w, http.StatusBadRequest, "地域 ID 格式无效")
		return
	}
	groups, err := s.Store.LoadGroups()
	if err != nil {
		s.error(w, http.StatusInternalServerError, "读取账号组失败")
		return
	}
	targets := make([]app.AccountGroup, 0, len(groups))
	for _, g := range groups {
		if groupKey != "" && g.GroupKey != groupKey {
			continue
		}
		targets = append(targets, g)
	}
	if groupKey != "" && len(targets) == 0 {
		s.error(w, http.StatusNotFound, "账号组不存在")
		return
	}

	warnings := make([]string, 0)
	seenTarget := map[string]bool{}
	now := time.Now().Unix()

	existingSWAS, _ := s.Store.ListSWASInstances()
	localByKey := make(map[string]app.SWASInstance, len(existingSWAS))
	for _, prev := range existingSWAS {
		localByKey[prev.GroupKey+"\x00"+prev.RegionID+"\x00"+prev.InstanceID] = prev
	}

	for _, g := range targets {
		region := regionOverride
		if region == "" {
			region = strings.TrimSpace(g.RegionID)
		}
		if !app.ValidRegionID(region) {
			warnings = append(warnings, fmt.Sprintf("%s: 地域 ID 无效 (%s)", fallback(g.Remark, maskKey(g.AccessKeyID)), region))
			continue
		}
		dedupeKey := g.AccessKeyID + "|" + strings.ToLower(region)
		if seenTarget[dedupeKey] {
			continue
		}
		seenTarget[dedupeKey] = true

		svc := s.serviceForGroup(g)
		if svc == nil {
			warnings = append(warnings, fmt.Sprintf("%s (%s): 云客户端未配置", fallback(g.Remark, maskKey(g.AccessKeyID)), region))
			continue
		}

		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		remoteList, listErr := svc.ListSWASInstances(ctx, region)
		if listErr != nil {
			cancel()
			warnings = append(warnings, fmt.Sprintf("%s (%s): %s", fallback(g.Remark, maskKey(g.AccessKeyID)), region, app.RedactLogMessage(listErr.Error())))
			continue
		}

		ids := make([]string, 0, len(remoteList))
		for _, inst := range remoteList {
			if strings.TrimSpace(inst.InstanceID) != "" {
				ids = append(ids, inst.InstanceID)
			}
		}

		var pkgs map[string]cloud.SWASTrafficPackage
		var pkgErr error
		if len(ids) > 0 {
			pkgs, pkgErr = svc.ListSWASTrafficPackages(ctx, region, ids)
			if pkgErr != nil {
				warnings = append(warnings, fmt.Sprintf("%s (%s) 流量包查询失败: %s", fallback(g.Remark, maskKey(g.AccessKeyID)), region, app.RedactLogMessage(pkgErr.Error())))
			}
		}
		cancel()

		remark := fallback(g.Remark, maskKey(g.AccessKeyID))
		siteType := app.NormalizeSiteType(g.SiteType)
		for _, ci := range remoteList {
			prev, hasPrev := localByKey[g.GroupKey+"\x00"+region+"\x00"+ci.InstanceID]
			row := app.SWASInstance{
				GroupKey:           g.GroupKey,
				AccountRemark:      remark,
				SiteType:           siteType,
				RegionID:           region,
				InstanceID:         ci.InstanceID,
				InstanceName:       ci.InstanceName,
				Status:             ci.Status,
				PublicIP:           ci.PublicIPAddress,
				InnerIP:            ci.InnerIPAddress,
				PlanID:             ci.PlanID,
				ChargeType:         ci.ChargeType,
				ExpiredTime:        ci.ExpiredTime,
				CPU:                ci.CPU,
				MemoryGB:           ci.MemoryGB,
				DiskGB:             ci.DiskSizeGB,
				BandwidthMbps:      ci.BandwidthMbps,
				TrafficUsedGB:      prev.TrafficUsedGB,
				TrafficTotalGB:     prev.TrafficTotalGB,
				TrafficRemainingGB: prev.TrafficRemainingGB,
				TrafficOverflowGB:  prev.TrafficOverflowGB,
				ThresholdPercent:   prev.ThresholdPercent,
				AutoStopEnabled:    prev.AutoStopEnabled,
				AutoStoppedAt:      prev.AutoStoppedAt,
				LastSyncAt:         now,
			}
			if !hasPrev {
				row.ThresholdPercent = 95
				row.TrafficTotalGB = ci.FlowGB
			} else if row.TrafficTotalGB <= 0 && ci.FlowGB > 0 {
				row.TrafficTotalGB = ci.FlowGB
			}
			if pkgErr == nil {
				if pkg, ok := pkgs[ci.InstanceID]; ok {
					row.TrafficUsedGB = pkg.TrafficUsedGB
					if pkg.TrafficTotalGB > 0 {
						row.TrafficTotalGB = pkg.TrafficTotalGB
					}
					row.TrafficRemainingGB = pkg.TrafficRemainingGB
					row.TrafficOverflowGB = pkg.TrafficOverflowGB
				}
			}
			if upErr := s.Store.UpsertSWASInstance(row); upErr != nil {
				warnings = append(warnings, fmt.Sprintf("保存轻量实例 %s 失败: %s", ci.InstanceID, app.RedactLogMessage(upErr.Error())))
			}
		}
		if delErr := s.Store.DeleteSWASInstancesNotIn(g.GroupKey, region, ids); delErr != nil {
			warnings = append(warnings, fmt.Sprintf("清理已移除轻量实例失败 (%s/%s): %s", remark, region, app.RedactLogMessage(delErr.Error())))
		}
	}

	items, err := s.Store.ListSWASInstances()
	if err != nil {
		s.error(w, http.StatusInternalServerError, "读取轻量应用服务器列表失败")
		return
	}
	if items == nil {
		items = []app.SWASInstance{}
	}
	s.Store.AddLog("info", fmt.Sprintf("已同步轻量应用服务器：当前共 %d 台，告警 %d 条", len(items), len(warnings)))
	s.json(w, http.StatusOK, map[string]any{
		"success":  true,
		"items":    items,
		"data":     items,
		"warnings": warnings,
	})
}

func (s *Server) resolveSWASAndService(id int64) (*app.SWASInstance, *app.AccountGroup, *cloud.Service, int, string) {
	if id <= 0 {
		return nil, nil, nil, http.StatusBadRequest, "缺少轻量服务器 ID"
	}
	inst, err := s.Store.GetSWASInstance(id)
	if err != nil {
		return nil, nil, nil, http.StatusInternalServerError, "读取轻量服务器信息失败"
	}
	if inst == nil {
		return nil, nil, nil, http.StatusNotFound, "轻量应用服务器不存在"
	}
	g, gErr := s.groupByKey(inst.GroupKey)
	if gErr != nil || g == nil {
		return inst, nil, nil, http.StatusNotFound, "关联账号组不存在"
	}
	svc := s.serviceForGroup(*g)
	if svc == nil {
		return inst, g, nil, http.StatusServiceUnavailable, "云客户端未配置，请设置阿里云凭据后重试"
	}
	return inst, g, svc, http.StatusOK, ""
}

func (s *Server) controlSWASInstance(w http.ResponseWriter, r *http.Request, data map[string]any) {
	if s.isDryRun() {
		s.error(w, http.StatusConflict, "当前处于模拟演练模式 (Dry-Run)，已禁止操作轻量应用服务器")
		return
	}
	id := int64(number(data["id"], 0))
	op := strings.ToLower(strings.TrimSpace(stringValue(data["op"])))
	if op == "" {
		op = strings.ToLower(strings.TrimSpace(stringValue(data["operation"])))
	}
	if op != "start" && op != "stop" && op != "reboot" {
		s.error(w, http.StatusBadRequest, "无效的操作类型，仅支持 start / stop / reboot")
		return
	}

	s.Store.ActionMu.Lock()
	defer s.Store.ActionMu.Unlock()

	inst, _, svc, status, errMsg := s.resolveSWASAndService(id)
	if errMsg != "" {
		s.error(w, status, errMsg)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	var err error
	var nextStatus string
	switch op {
	case "start":
		err = svc.StartSWASInstance(ctx, inst.RegionID, inst.InstanceID)
		nextStatus = "Starting"
	case "stop":
		err = svc.StopSWASInstance(ctx, inst.RegionID, inst.InstanceID)
		nextStatus = "Stopping"
	case "reboot":
		err = svc.RebootSWASInstance(ctx, inst.RegionID, inst.InstanceID)
		nextStatus = "Resetting"
	}
	if err != nil {
		s.error(w, http.StatusBadRequest, "轻量服务器操作失败: "+err.Error())
		return
	}
	inst.Status = nextStatus
	inst.LastSyncAt = time.Now().Unix()
	_ = s.Store.UpsertSWASInstance(*inst)

	s.Store.AddLog("info", fmt.Sprintf("轻量服务器控制：%s (%s) 已提交 %s 指令", fallback(inst.InstanceName, inst.InstanceID), inst.RegionID, op))
	s.json(w, http.StatusOK, map[string]any{
		"success": true,
		"op":      op,
		"status":  nextStatus,
		"message": "轻量服务器操作指令已提交",
	})
}

func (s *Server) saveSWASGuard(w http.ResponseWriter, data map[string]any) {
	id := int64(number(data["id"], 0))
	if id <= 0 {
		s.error(w, http.StatusBadRequest, "缺少轻量服务器 ID")
		return
	}
	inst, err := s.Store.GetSWASInstance(id)
	if err != nil {
		s.error(w, http.StatusInternalServerError, "读取轻量服务器信息失败")
		return
	}
	if inst == nil {
		s.error(w, http.StatusNotFound, "轻量应用服务器不存在")
		return
	}

	threshold := inst.ThresholdPercent
	if rawTh, hasTh := data["thresholdPercent"]; hasTh {
		parsed, ok := parseStrictFloat(rawTh)
		if !ok || parsed < 10 || parsed > 100 {
			s.error(w, http.StatusBadRequest, "流量保护阈值必须在 10 到 100 之间")
			return
		}
		threshold = parsed
	} else if threshold < 10 || threshold > 100 {
		threshold = 95
	}
	autoStop := inst.AutoStopEnabled
	if rawAuto, hasAuto := data["autoStopEnabled"]; hasAuto {
		autoStop = truthy(rawAuto)
	}

	if err := s.Store.UpdateSWASGuard(id, threshold, autoStop); err != nil {
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}
	updated, _ := s.Store.GetSWASInstance(id)
	s.Store.AddLog("info", fmt.Sprintf("更新轻量服务器流量保护：%s 阈值=%.1f%% 自动停机=%v", fallback(inst.InstanceName, inst.InstanceID), threshold, autoStop))
	s.json(w, http.StatusOK, map[string]any{
		"success": true,
		"data":    updated,
		"message": "轻量流量保护配置已保存",
	})
}

func (s *Server) listSWASFirewall(w http.ResponseWriter, r *http.Request, data map[string]any) {
	id := int64(number(data["id"], number(r.URL.Query().Get("id"), 0)))
	inst, _, svc, status, errMsg := s.resolveSWASAndService(id)
	if errMsg != "" {
		s.error(w, status, errMsg)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	rules, err := svc.ListSWASFirewallRules(ctx, inst.RegionID, inst.InstanceID)
	if err != nil {
		s.error(w, http.StatusBadRequest, "查询轻量防火墙规则失败: "+err.Error())
		return
	}
	if rules == nil {
		rules = []cloud.SWASFirewallRule{}
	}
	s.json(w, http.StatusOK, map[string]any{
		"success": true,
		"rules":   rules,
		"data":    rules,
	})
}

func (s *Server) addSWASFirewall(w http.ResponseWriter, r *http.Request, data map[string]any) {
	if s.isDryRun() {
		s.error(w, http.StatusConflict, "当前处于模拟演练模式 (Dry-Run)，已禁止修改轻量防火墙规则")
		return
	}
	id := int64(number(data["id"], 0))
	inst, _, svc, status, errMsg := s.resolveSWASAndService(id)
	if errMsg != "" {
		s.error(w, status, errMsg)
		return
	}
	protocol := strings.TrimSpace(stringValue(data["protocol"]))
	port := strings.TrimSpace(stringValue(data["port"]))
	sourceCidr := strings.TrimSpace(stringValue(data["sourceCidr"]))
	if sourceCidr == "" {
		sourceCidr = strings.TrimSpace(stringValue(data["sourceCidrIp"]))
	}
	remark := app.TruncateRunes(stringValue(data["remark"]), 100)

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	ruleID, err := svc.CreateSWASFirewallRule(ctx, inst.RegionID, inst.InstanceID, protocol, port, sourceCidr, remark)
	if err != nil {
		s.error(w, http.StatusBadRequest, "添加轻量防火墙规则失败: "+err.Error())
		return
	}
	s.Store.AddLog("info", fmt.Sprintf("轻量防火墙放行：%s %s %s (%s)", fallback(inst.InstanceName, inst.InstanceID), strings.ToUpper(protocol), fallback(port, "-1/-1"), fallback(sourceCidr, "0.0.0.0/0")))
	s.json(w, http.StatusOK, map[string]any{
		"success": true,
		"ruleId":  ruleID,
		"message": "轻量防火墙规则已添加",
	})
}

func (s *Server) deleteSWASFirewall(w http.ResponseWriter, r *http.Request, data map[string]any) {
	if s.isDryRun() {
		s.error(w, http.StatusConflict, "当前处于模拟演练模式 (Dry-Run)，已禁止删除轻量防火墙规则")
		return
	}
	id := int64(number(data["id"], 0))
	ruleID := strings.TrimSpace(stringValue(data["ruleId"]))
	if ruleID == "" {
		s.error(w, http.StatusBadRequest, "缺少防火墙规则 ID (ruleId)")
		return
	}
	inst, _, svc, status, errMsg := s.resolveSWASAndService(id)
	if errMsg != "" {
		s.error(w, status, errMsg)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	if err := svc.DeleteSWASFirewallRule(ctx, inst.RegionID, inst.InstanceID, ruleID); err != nil {
		s.error(w, http.StatusBadRequest, "删除轻量防火墙规则失败: "+err.Error())
		return
	}
	s.Store.AddLog("info", fmt.Sprintf("已删除轻量防火墙规则 %s (%s)", ruleID, fallback(inst.InstanceName, inst.InstanceID)))
	s.json(w, http.StatusOK, map[string]any{
		"success": true,
		"message": "轻量防火墙规则已删除",
	})
}

// --- 4. ECS v4 Lifecycle Ops — Spec Resize, Disk Resize, KeyPairs & Custom Images ---

func (s *Server) modifyInstanceSpec(w http.ResponseWriter, r *http.Request, data map[string]any) {
	if s.isDryRun() {
		s.error(w, http.StatusConflict, "当前处于模拟演练模式 (Dry-Run)，已禁止变更实例规格")
		return
	}
	id := int64(number(data["accountId"], 0))
	instanceType := strings.TrimSpace(stringValue(data["instanceType"]))
	bandwidthOut := 0
	if rawBW, hasBW := data["bandwidthOut"]; hasBW && rawBW != nil && strings.TrimSpace(fmt.Sprint(rawBW)) != "" {
		bw, ok := parseStrictInt(rawBW)
		if !ok || bw < 0 || bw > 200 {
			s.error(w, http.StatusBadRequest, "公网出带宽上限必须在 0 到 200 Mbps 之间")
			return
		}
		bandwidthOut = bw
	}
	if instanceType == "" && bandwidthOut <= 0 {
		s.error(w, http.StatusBadRequest, "请至少指定目标实例规格或公网出带宽上限")
		return
	}

	s.Store.ActionMu.Lock()
	defer s.Store.ActionMu.Unlock()

	acc, err := s.Store.Account(id, false)
	if err != nil || acc == nil {
		s.error(w, http.StatusNotFound, "实例不存在")
		return
	}
	if acc.CloudPresence == "missing" || s.isOperationLocked(*acc) {
		s.error(w, http.StatusConflict, "实例当前处于缺失、释放或换 IP 锁定状态，暂不支持变更规格")
		return
	}
	svc := s.serviceForAccount(*acc)
	if svc == nil {
		s.cloudUnavailable(w)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := svc.ModifyInstanceSpec(ctx, acc.RegionID, acc.InstanceID, instanceType, bandwidthOut); err != nil {
		s.error(w, http.StatusBadRequest, "变更实例规格失败: "+err.Error())
		return
	}
	s.Store.AddLog("info", fmt.Sprintf("实例变配已提交：%s (instanceType=%s, bandwidthOut=%d)", accountDisplay(*acc), fallback(instanceType, "-"), bandwidthOut))
	s.json(w, http.StatusOK, map[string]any{
		"success":      true,
		"instanceType": instanceType,
		"bandwidthOut": bandwidthOut,
		"message":      "实例变配请求已提交",
	})
}

func (s *Server) listInstanceDisks(w http.ResponseWriter, r *http.Request, data map[string]any) {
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
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	disks, err := svc.DescribeInstanceDisks(ctx, acc.RegionID, acc.InstanceID)
	if err != nil {
		s.error(w, http.StatusBadRequest, "读取实例云盘失败: "+err.Error())
		return
	}
	if disks == nil {
		disks = []cloud.InstanceDisk{}
	}
	s.json(w, http.StatusOK, map[string]any{
		"success": true,
		"disks":   disks,
		"data":    disks,
	})
}

func (s *Server) resizeInstanceDisk(w http.ResponseWriter, r *http.Request, data map[string]any) {
	if s.isDryRun() {
		s.error(w, http.StatusConflict, "当前处于模拟演练模式 (Dry-Run)，已禁止扩容云盘")
		return
	}
	id := int64(number(data["accountId"], 0))
	diskID := strings.TrimSpace(stringValue(data["diskId"]))
	if diskID == "" {
		s.error(w, http.StatusBadRequest, "缺少云盘 ID (diskId)")
		return
	}
	newSize, ok := parseStrictInt(data["newSize"])
	if !ok || newSize < 20 || newSize > 32768 {
		s.error(w, http.StatusBadRequest, "云盘目标容量必须在 20 到 32768 GiB 之间")
		return
	}
	resizeType := strings.ToLower(strings.TrimSpace(stringValue(data["type"])))
	if resizeType == "" {
		resizeType = "online"
	}
	if resizeType != "online" && resizeType != "offline" {
		s.error(w, http.StatusBadRequest, "扩容方式仅支持 online 或 offline")
		return
	}

	s.Store.ActionMu.Lock()
	defer s.Store.ActionMu.Unlock()

	acc, err := s.Store.Account(id, false)
	if err != nil || acc == nil {
		s.error(w, http.StatusNotFound, "实例不存在")
		return
	}
	if acc.CloudPresence == "missing" || s.isOperationLocked(*acc) {
		s.error(w, http.StatusConflict, "实例当前处于缺失、释放或换 IP 锁定状态，暂不支持扩容云盘")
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
		s.error(w, http.StatusBadRequest, "校验云盘归属失败: "+dErr.Error())
		return
	}
	var matched *cloud.InstanceDisk
	for i := range disks {
		if disks[i].DiskID == diskID {
			matched = &disks[i]
			break
		}
	}
	if matched == nil {
		s.error(w, http.StatusBadRequest, "指定云盘不属于当前实例，已拒绝扩容")
		return
	}
	if matched.SizeGiB > 0 && newSize <= matched.SizeGiB {
		s.error(w, http.StatusBadRequest, fmt.Sprintf("目标容量 (%d GiB) 必须大于当前云盘容量 (%d GiB)", newSize, matched.SizeGiB))
		return
	}

	orderID, err := svc.ResizeDisk(ctx, acc.RegionID, diskID, newSize, resizeType)
	if err != nil {
		s.error(w, http.StatusBadRequest, "云盘扩容失败: "+err.Error())
		return
	}
	s.Store.AddLog("info", fmt.Sprintf("云盘扩容已提交：%s 云盘 %s -> %d GiB (%s)", accountDisplay(*acc), diskID, newSize, resizeType))
	s.json(w, http.StatusOK, map[string]any{
		"success": true,
		"orderId": orderID,
		"diskId":  diskID,
		"newSize": newSize,
		"type":    resizeType,
		"message": "云盘扩容请求已提交",
	})
}

func (s *Server) listKeyPairs(w http.ResponseWriter, r *http.Request, data map[string]any) {
	_, regionID, svc, status, errMsg := s.resolveGroupAndRegion(r, data)
	if errMsg != "" {
		s.error(w, status, errMsg)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	kps, err := svc.DescribeKeyPairs(ctx, regionID)
	if err != nil {
		s.error(w, http.StatusBadRequest, "查询 SSH 密钥对失败: "+err.Error())
		return
	}
	if kps == nil {
		kps = []cloud.ECSKeyPair{}
	}
	s.json(w, http.StatusOK, map[string]any{
		"success":  true,
		"regionId": regionID,
		"keyPairs": kps,
		"data":     kps,
	})
}

func (s *Server) createKeyPair(w http.ResponseWriter, r *http.Request, data map[string]any) {
	if s.isDryRun() {
		s.error(w, http.StatusConflict, "当前处于模拟演练模式 (Dry-Run)，已禁止创建 SSH 密钥对")
		return
	}
	_, regionID, svc, status, errMsg := s.resolveGroupAndRegion(r, data)
	if errMsg != "" {
		s.error(w, status, errMsg)
		return
	}
	name := strings.TrimSpace(stringValue(data["name"]))
	if name == "" {
		name = strings.TrimSpace(stringValue(data["keyPairName"]))
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	kp, privateKeyBody, err := svc.CreateKeyPair(ctx, regionID, name)
	if err != nil {
		s.error(w, http.StatusBadRequest, "创建 SSH 密钥对失败: "+err.Error())
		return
	}
	// Never log or persist privateKeyBody.
	s.Store.AddLog("info", fmt.Sprintf("已创建 SSH 密钥对：%s (%s)", kp.Name, regionID))
	s.json(w, http.StatusOK, map[string]any{
		"success":        true,
		"regionId":       regionID,
		"keyPair":        kp,
		"data":           kp,
		"privateKeyBody": privateKeyBody,
		"message":        "SSH 密钥对已创建，请立即保存私钥（系统不落盘，仅展示一次）",
	})
}

func (s *Server) importKeyPair(w http.ResponseWriter, r *http.Request, data map[string]any) {
	if s.isDryRun() {
		s.error(w, http.StatusConflict, "当前处于模拟演练模式 (Dry-Run)，已禁止导入 SSH 密钥对")
		return
	}
	_, regionID, svc, status, errMsg := s.resolveGroupAndRegion(r, data)
	if errMsg != "" {
		s.error(w, status, errMsg)
		return
	}
	name := strings.TrimSpace(stringValue(data["name"]))
	if name == "" {
		name = strings.TrimSpace(stringValue(data["keyPairName"]))
	}
	publicKeyBody := strings.TrimSpace(stringValue(data["publicKeyBody"]))
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	kp, err := svc.ImportKeyPair(ctx, regionID, name, publicKeyBody)
	if err != nil {
		s.error(w, http.StatusBadRequest, "导入 SSH 公钥失败: "+err.Error())
		return
	}
	s.Store.AddLog("info", fmt.Sprintf("已导入 SSH 密钥对：%s (%s)", kp.Name, regionID))
	s.json(w, http.StatusOK, map[string]any{
		"success":  true,
		"regionId": regionID,
		"keyPair":  kp,
		"data":     kp,
		"message":  "SSH 公钥已导入",
	})
}

func (s *Server) attachKeyPair(w http.ResponseWriter, r *http.Request, data map[string]any) {
	s.mutateKeyPairAttachment(w, r, data, true)
}

func (s *Server) detachKeyPair(w http.ResponseWriter, r *http.Request, data map[string]any) {
	s.mutateKeyPairAttachment(w, r, data, false)
}

func (s *Server) mutateKeyPairAttachment(w http.ResponseWriter, r *http.Request, data map[string]any, attach bool) {
	verb := "解绑"
	if attach {
		verb = "绑定"
	}
	if s.isDryRun() {
		s.error(w, http.StatusConflict, "当前处于模拟演练模式 (Dry-Run)，已禁止"+verb+" SSH 密钥对")
		return
	}
	id := int64(number(data["accountId"], 0))
	name := strings.TrimSpace(stringValue(data["name"]))
	if name == "" {
		name = strings.TrimSpace(stringValue(data["keyPairName"]))
	}
	if name == "" {
		s.error(w, http.StatusBadRequest, "缺少密钥对名称 (name)")
		return
	}

	s.Store.ActionMu.Lock()
	defer s.Store.ActionMu.Unlock()

	acc, err := s.Store.Account(id, false)
	if err != nil || acc == nil {
		s.error(w, http.StatusNotFound, "实例不存在")
		return
	}
	if acc.CloudPresence == "missing" || s.isOperationLocked(*acc) {
		s.error(w, http.StatusConflict, "实例当前处于缺失、释放或换 IP 锁定状态，暂不支持"+verb+"密钥对")
		return
	}
	svc := s.serviceForAccount(*acc)
	if svc == nil {
		s.cloudUnavailable(w)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if attach {
		err = svc.AttachKeyPair(ctx, acc.RegionID, name, []string{acc.InstanceID})
	} else {
		err = svc.DetachKeyPair(ctx, acc.RegionID, name, []string{acc.InstanceID})
	}
	if err != nil {
		s.error(w, http.StatusBadRequest, verb+" SSH 密钥对失败: "+err.Error())
		return
	}
	s.Store.AddLog("info", fmt.Sprintf("已%s SSH 密钥对：%s <-> %s", verb, name, accountDisplay(*acc)))
	s.json(w, http.StatusOK, map[string]any{
		"success": true,
		"message": "SSH 密钥对已" + verb + "（重启实例后生效）",
	})
}

func (s *Server) listSelfImages(w http.ResponseWriter, r *http.Request, data map[string]any) {
	_, regionID, svc, status, errMsg := s.resolveGroupAndRegion(r, data)
	if errMsg != "" {
		s.error(w, status, errMsg)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	imgs, err := svc.DescribeSelfImages(ctx, regionID)
	if err != nil {
		s.error(w, http.StatusBadRequest, "查询自定义镜像失败: "+err.Error())
		return
	}
	if imgs == nil {
		imgs = []cloud.ECSImage{}
	}
	s.json(w, http.StatusOK, map[string]any{
		"success":  true,
		"regionId": regionID,
		"images":   imgs,
		"data":     imgs,
	})
}

func (s *Server) createCustomImage(w http.ResponseWriter, r *http.Request, data map[string]any) {
	if s.isDryRun() {
		s.error(w, http.StatusConflict, "当前处于模拟演练模式 (Dry-Run)，已禁止创建自定义镜像")
		return
	}
	id := int64(number(data["accountId"], 0))
	snapshotID := strings.TrimSpace(stringValue(data["snapshotId"]))
	imageName := strings.TrimSpace(stringValue(data["imageName"]))
	description := app.TruncateRunes(stringValue(data["description"]), 256)

	s.Store.ActionMu.Lock()
	defer s.Store.ActionMu.Unlock()

	acc, err := s.Store.Account(id, false)
	if err != nil || acc == nil {
		s.error(w, http.StatusNotFound, "实例不存在")
		return
	}
	if acc.CloudPresence == "missing" || s.isOperationLocked(*acc) {
		s.error(w, http.StatusConflict, "实例当前处于缺失、释放或换 IP 锁定状态，暂不支持创建镜像")
		return
	}
	svc := s.serviceForAccount(*acc)
	if svc == nil {
		s.cloudUnavailable(w)
		return
	}

	// Alibaba Cloud CreateImage accepts either InstanceId or SnapshotId (mutually exclusive).
	instID := acc.InstanceID
	if snapshotID != "" {
		instID = ""
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	imgID, err := svc.CreateImage(ctx, acc.RegionID, instID, snapshotID, imageName, description)
	if err != nil {
		s.error(w, http.StatusBadRequest, "创建自定义镜像失败: "+err.Error())
		return
	}
	s.Store.AddLog("info", fmt.Sprintf("已提交创建自定义镜像：%s (%s, region=%s)", imgID, accountDisplay(*acc), acc.RegionID))
	s.json(w, http.StatusOK, map[string]any{
		"success": true,
		"imageId": imgID,
		"message": "自定义镜像创建任务已提交",
	})
}

func (s *Server) copyCustomImage(w http.ResponseWriter, r *http.Request, data map[string]any) {
	if s.isDryRun() {
		s.error(w, http.StatusConflict, "当前处于模拟演练模式 (Dry-Run)，已禁止跨区复制镜像")
		return
	}
	_, regionID, svc, status, errMsg := s.resolveGroupAndRegion(r, data)
	if errMsg != "" {
		s.error(w, status, errMsg)
		return
	}
	imageID := strings.TrimSpace(stringValue(data["imageId"]))
	destRegion := strings.TrimSpace(stringValue(data["destRegionId"]))
	destImageName := strings.TrimSpace(stringValue(data["destImageName"]))
	if imageID == "" {
		s.error(w, http.StatusBadRequest, "缺少源镜像 ID (imageId)")
		return
	}
	if !app.ValidRegionID(destRegion) {
		s.error(w, http.StatusBadRequest, "目标地域 ID 格式无效")
		return
	}
	if strings.EqualFold(regionID, destRegion) {
		s.error(w, http.StatusBadRequest, "目标地域不能与源地域相同")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	newID, err := svc.CopyImage(ctx, regionID, imageID, destRegion, destImageName)
	if err != nil {
		s.error(w, http.StatusBadRequest, "跨区复制镜像失败: "+err.Error())
		return
	}
	s.Store.AddLog("info", fmt.Sprintf("已发起跨区镜像复制：%s (%s -> %s, 目标镜像 %s)", imageID, regionID, destRegion, newID))
	s.json(w, http.StatusOK, map[string]any{
		"success":      true,
		"imageId":      newID,
		"destRegionId": destRegion,
		"message":      "跨区镜像复制任务已提交",
	})
}

func (s *Server) deleteCustomImage(w http.ResponseWriter, r *http.Request, data map[string]any) {
	if s.isDryRun() {
		s.error(w, http.StatusConflict, "当前处于模拟演练模式 (Dry-Run)，已禁止删除自定义镜像")
		return
	}
	_, regionID, svc, status, errMsg := s.resolveGroupAndRegion(r, data)
	if errMsg != "" {
		s.error(w, status, errMsg)
		return
	}
	imageID := strings.TrimSpace(stringValue(data["imageId"]))
	if imageID == "" {
		s.error(w, http.StatusBadRequest, "缺少镜像 ID (imageId)")
		return
	}
	force := truthy(data["force"])
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := svc.DeleteImage(ctx, regionID, imageID, force); err != nil {
		s.error(w, http.StatusBadRequest, "删除自定义镜像失败: "+err.Error())
		return
	}
	s.Store.AddLog("warning", fmt.Sprintf("已删除自定义镜像：%s (%s, force=%v)", imageID, regionID, force))
	s.json(w, http.StatusOK, map[string]any{
		"success": true,
		"message": "自定义镜像已删除",
	})
}

// --- 5. Account Custom Reset Day & Bandwidth Schedule ---

func (s *Server) saveAccountV4Policy(w http.ResponseWriter, data map[string]any) {
	id := int64(number(data["accountId"], number(data["id"], 0)))
	if id <= 0 {
		s.error(w, http.StatusBadRequest, "请选择有效实例")
		return
	}

	s.Store.ActionMu.Lock()
	defer s.Store.ActionMu.Unlock()

	acc, err := s.Store.Account(id, false)
	if err != nil || acc == nil {
		s.error(w, http.StatusNotFound, "实例不存在")
		return
	}

	resetDay := acc.TrafficResetDay
	if resetDay < 1 || resetDay > 28 {
		resetDay = 1
	}
	if rawDay, hasDay := data["trafficResetDay"]; hasDay {
		d, ok := parseStrictInt(rawDay)
		if !ok || d < 1 || d > 28 {
			s.error(w, http.StatusBadRequest, "流量重置日必须在 1 到 28 之间")
			return
		}
		resetDay = d
	}

	bwEnabled := acc.BwScheduleEnabled
	if rawEn, hasEn := data["bwScheduleEnabled"]; hasEn {
		bwEnabled = truthy(rawEn)
	}
	lowStart := acc.BwScheduleLowStart
	if rawStart, hasStart := data["bwScheduleLowStart"]; hasStart {
		lowStart = strings.TrimSpace(stringValue(rawStart))
	}
	lowEnd := acc.BwScheduleLowEnd
	if rawEnd, hasEnd := data["bwScheduleLowEnd"]; hasEnd {
		lowEnd = strings.TrimSpace(stringValue(rawEnd))
	}
	lowMbps := acc.BwScheduleLowMbps
	if rawLow, hasLow := data["bwScheduleLowMbps"]; hasLow {
		v, ok := parseStrictInt(rawLow)
		if !ok {
			s.error(w, http.StatusBadRequest, "低谷带宽值无效")
			return
		}
		lowMbps = v
	}
	normalMbps := acc.BwScheduleNormalMbps
	if rawNorm, hasNorm := data["bwScheduleNormalMbps"]; hasNorm {
		v, ok := parseStrictInt(rawNorm)
		if !ok {
			s.error(w, http.StatusBadRequest, "常规带宽值无效")
			return
		}
		normalMbps = v
	}

	if bwEnabled {
		var errS, errE error
		lowStart, errS = validateHHMM2359(lowStart)
		lowEnd, errE = validateHHMM2359(lowEnd)
		if errS != nil || errE != nil {
			s.error(w, http.StatusBadRequest, "分时带宽起止时间必须为 HH:MM（00:00–23:59）")
			return
		}
		if lowStart == lowEnd {
			s.error(w, http.StatusBadRequest, "分时带宽低谷开始与结束时间不能相同")
			return
		}
		if lowMbps < 1 || lowMbps > 1000 || normalMbps < 1 || normalMbps > 1000 {
			s.error(w, http.StatusBadRequest, "开启分时带宽时，低谷与常规带宽必须在 1 到 1000 Mbps 之间")
			return
		}
	} else {
		if lowStart != "" {
			norm, errS := validateHHMM2359(lowStart)
			if errS != nil {
				s.error(w, http.StatusBadRequest, "分时带宽低谷开始时间必须为 HH:MM（00:00–23:59）")
				return
			}
			lowStart = norm
		}
		if lowEnd != "" {
			norm, errE := validateHHMM2359(lowEnd)
			if errE != nil {
				s.error(w, http.StatusBadRequest, "分时带宽低谷结束时间必须为 HH:MM（00:00–23:59）")
				return
			}
			lowEnd = norm
		}
		if lowMbps < 0 || lowMbps > 1000 || normalMbps < 0 || normalMbps > 1000 {
			s.error(w, http.StatusBadRequest, "带宽值必须在 0 到 1000 Mbps 之间")
			return
		}
	}

	if err := s.Store.UpdateAccountResetDay(acc.ID, resetDay); err != nil {
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.Store.UpdateAccountBwSchedule(acc.ID, bwEnabled, lowStart, lowEnd, lowMbps, normalMbps); err != nil {
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}
	s.Store.AddLog("info", fmt.Sprintf("更新实例周期与分时策略：%s 重置日=%d 分时带宽=%v (%s-%s, %d/%d Mbps)", accountDisplay(*acc), resetDay, bwEnabled, fallback(lowStart, "-"), fallback(lowEnd, "-"), lowMbps, normalMbps))
	s.json(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"accountId":            acc.ID,
			"trafficResetDay":      resetDay,
			"bwScheduleEnabled":    bwEnabled,
			"bwScheduleLowStart":   lowStart,
			"bwScheduleLowEnd":     lowEnd,
			"bwScheduleLowMbps":    lowMbps,
			"bwScheduleNormalMbps": normalMbps,
			"bwScheduleActive":     acc.BwScheduleActive,
		},
		"message": "实例流量周期与分时带宽策略已保存",
	})
}

// --- 6. Spot & Stock Active Radar Watches ---

func (s *Server) listStockWatches(w http.ResponseWriter) {
	items, err := s.Store.ListStockWatches()
	if err != nil {
		s.error(w, http.StatusInternalServerError, "读取库存/抢占价雷达规则失败")
		return
	}
	if items == nil {
		items = []app.StockWatchRule{}
	}
	s.json(w, http.StatusOK, map[string]any{
		"success": true,
		"items":   items,
		"data":    items,
	})
}

func (s *Server) saveStockWatch(w http.ResponseWriter, data map[string]any) {
	id := int64(number(data["id"], 0))
	groupKey := strings.TrimSpace(stringValue(data["groupKey"]))
	if groupKey == "" {
		s.error(w, http.StatusBadRequest, "缺少账号组标识 (groupKey)")
		return
	}
	g, err := s.groupByKey(groupKey)
	if err != nil || g == nil {
		s.error(w, http.StatusBadRequest, "账号组不存在")
		return
	}
	regionID := strings.TrimSpace(stringValue(data["regionId"]))
	if regionID == "" {
		regionID = strings.TrimSpace(g.RegionID)
	}
	if !app.ValidRegionID(regionID) {
		s.error(w, http.StatusBadRequest, "地域 ID 格式无效")
		return
	}
	instanceType := strings.TrimSpace(stringValue(data["instanceType"]))
	if instanceType == "" || len(instanceType) > 64 {
		s.error(w, http.StatusBadRequest, "请填写有效的实例规格 (instanceType)")
		return
	}
	zoneID := strings.TrimSpace(stringValue(data["zoneId"]))
	spotStrategy := strings.TrimSpace(stringValue(data["spotStrategy"]))
	switch spotStrategy {
	case "", "NoSpot", "SpotAsPriceGo", "SpotWithPriceLimit":
	default:
		s.error(w, http.StatusBadRequest, "抢占策略无效")
		return
	}

	maxHourlyPrice := 0.0
	if rawPrice, hasPrice := data["maxHourlyPrice"]; hasPrice && rawPrice != nil && strings.TrimSpace(fmt.Sprint(rawPrice)) != "" {
		p, ok := parseStrictFloat(rawPrice)
		if !ok || p < 0 || p > 100000 {
			s.error(w, http.StatusBadRequest, "最高小时价格必须为大于等于 0 的有效数字")
			return
		}
		maxHourlyPrice = p
	}

	cooldown := 60
	if rawCD, hasCD := data["cooldownMinutes"]; hasCD && rawCD != nil && strings.TrimSpace(fmt.Sprint(rawCD)) != "" {
		cd, ok := parseStrictInt(rawCD)
		if !ok || cd < 5 || cd > 1440 {
			s.error(w, http.StatusBadRequest, "告警冷却时间必须在 5 到 1440 分钟之间")
			return
		}
		cooldown = cd
	}

	siteType := app.NormalizeSiteType(fallback(strings.TrimSpace(stringValue(data["siteType"])), g.SiteType))
	currency := strings.ToUpper(strings.TrimSpace(stringValue(data["currency"])))
	if currency == "" {
		if siteType == "china" {
			currency = "CNY"
		} else {
			currency = "USD"
		}
	}

	alertOnStock := true
	if rawA, hasA := data["alertOnStock"]; hasA {
		alertOnStock = truthy(rawA)
	}
	enabled := true
	if rawE, hasE := data["enabled"]; hasE {
		enabled = truthy(rawE)
	}

	rule := app.StockWatchRule{
		ID:              id,
		GroupKey:        groupKey,
		SiteType:        siteType,
		RegionID:        regionID,
		ZoneID:          zoneID,
		InstanceType:    instanceType,
		SpotStrategy:    spotStrategy,
		MaxHourlyPrice:  maxHourlyPrice,
		Currency:        currency,
		AlertOnStock:    alertOnStock,
		Enabled:         enabled,
		CooldownMinutes: cooldown,
	}
	savedID, err := s.Store.SaveStockWatch(rule)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			s.error(w, http.StatusNotFound, "库存监控规则不存在")
			return
		}
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}
	saved, _ := s.Store.GetStockWatch(savedID)
	s.Store.AddLog("info", fmt.Sprintf("保存库存雷达规则 #%d：%s / %s (maxPrice=%.4f, cooldown=%dm)", savedID, regionID, instanceType, maxHourlyPrice, cooldown))
	s.json(w, http.StatusOK, map[string]any{
		"success": true,
		"id":      savedID,
		"data":    saved,
	})
}

func (s *Server) deleteStockWatch(w http.ResponseWriter, data map[string]any) {
	id := int64(number(data["id"], 0))
	if id <= 0 {
		s.error(w, http.StatusBadRequest, "缺少规则 ID")
		return
	}
	if err := s.Store.DeleteStockWatch(id); err != nil {
		s.error(w, http.StatusInternalServerError, "删除库存监控规则失败")
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true})
}

func (s *Server) checkStockWatchNow(w http.ResponseWriter, r *http.Request, data map[string]any) {
	id := int64(number(data["id"], 0))
	if id <= 0 {
		s.error(w, http.StatusBadRequest, "缺少规则 ID")
		return
	}
	watch, err := s.Store.GetStockWatch(id)
	if err != nil {
		s.error(w, http.StatusInternalServerError, "读取库存监控规则失败")
		return
	}
	if watch == nil {
		s.error(w, http.StatusNotFound, "库存监控规则不存在")
		return
	}
	g, gErr := s.groupByKey(watch.GroupKey)
	if gErr != nil || g == nil {
		s.error(w, http.StatusNotFound, "关联账号组不存在")
		return
	}
	svc := s.serviceForGroup(*g)
	if svc == nil {
		s.cloudUnavailable(w)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	zones, zErr := svc.DescribeAvailableZonesWithSpot(ctx, watch.RegionID, watch.InstanceType, "", watch.SpotStrategy)
	if zErr != nil {
		s.error(w, http.StatusBadRequest, "查询库存状态失败: "+zErr.Error())
		return
	}
	matchedZones := make([]string, 0, len(zones))
	zoneSet := map[string]bool{}
	for _, z := range zones {
		zid := strings.TrimSpace(firstMapString([]map[string]any{z}, "ZoneId", "zoneId"))
		if zid == "" {
			continue
		}
		if watch.ZoneID != "" && !strings.EqualFold(zid, watch.ZoneID) {
			continue
		}
		if !zoneSet[zid] {
			zoneSet[zid] = true
			matchedZones = append(matchedZones, zid)
		}
	}
	sort.Strings(matchedZones)
	inStock := len(matchedZones) > 0
	liveStatus := "WithoutStock"
	if inStock {
		liveStatus = "WithStock"
	}

	bestPrice := -1.0
	bestZone := ""
	priceCurrency := watch.Currency
	spotWarning := ""
	wantSpot := watch.SpotStrategy == "SpotAsPriceGo" || watch.SpotStrategy == "SpotWithPriceLimit" || watch.MaxHourlyPrice > 0
	if wantSpot {
		points, pErr := svc.DescribeSpotPriceHistory(ctx, watch.RegionID, watch.InstanceType, watch.ZoneID, "linux", 1)
		if pErr != nil {
			spotWarning = app.RedactLogMessage(pErr.Error())
		} else if len(points) > 0 {
			latestByZone := map[string]cloud.SpotPricePoint{}
			for _, pt := range points {
				if watch.ZoneID != "" && !strings.EqualFold(pt.ZoneID, watch.ZoneID) {
					continue
				}
				cur, exists := latestByZone[pt.ZoneID]
				if !exists || pt.Timestamp >= cur.Timestamp {
					latestByZone[pt.ZoneID] = pt
				}
			}
			// Prefer cheapest available zone when in stock; fallback to cheapest zone overall.
			pickCheapest := func(onlyInStock bool) (cloud.SpotPricePoint, bool) {
				var chosen cloud.SpotPricePoint
				found := false
				for zid, pt := range latestByZone {
					if onlyInStock && !zoneSet[zid] {
						continue
					}
					if !found || pt.SpotPrice < chosen.SpotPrice {
						chosen = pt
						found = true
					}
				}
				return chosen, found
			}
			pt, found := pickCheapest(true)
			if !found {
				pt, found = pickCheapest(false)
			}
			if found {
				bestPrice = pt.SpotPrice
				bestZone = pt.ZoneID
				if pt.Currency != "" {
					priceCurrency = pt.Currency
				}
			}
		}
	}

	now := time.Now().Unix()
	if err := s.Store.UpdateStockWatchResult(watch.ID, liveStatus, bestPrice, now, 0); err != nil {
		s.error(w, http.StatusInternalServerError, "保存检测结果失败")
		return
	}
	updated, _ := s.Store.GetStockWatch(watch.ID)
	priceMatched := watch.MaxHourlyPrice <= 0 || (bestPrice >= 0 && bestPrice <= watch.MaxHourlyPrice)
	outPrice := 0.0
	if bestPrice >= 0 {
		outPrice = bestPrice
	}
	s.json(w, http.StatusOK, map[string]any{
		"success":        true,
		"data":           updated,
		"status":         liveStatus,
		"inStock":        inStock,
		"availableZones": matchedZones,
		"spotPrice":      outPrice,
		"hasSpotPrice":   bestPrice >= 0,
		"bestZone":       bestZone,
		"currency":       priceCurrency,
		"priceMatched":   priceMatched,
		"warning":        spotWarning,
		"checkedAt":      now,
	})
}

// --- 7. RAM Policy Generator, RAM AK Audit, Batch Import & Sanitized Diagnostics ---

func (s *Server) generateRAMPolicy(w http.ResponseWriter, r *http.Request, data map[string]any) {
	modules := parseStringSlice(data["modules"])
	if len(modules) == 0 && r != nil {
		modules = parseStringSlice(r.URL.Query().Get("modules"))
	}
	accountUID := strings.TrimSpace(stringValue(data["accountUid"]))
	if accountUID == "" && r != nil {
		accountUID = strings.TrimSpace(r.URL.Query().Get("accountUid"))
	}
	regions := parseStringSlice(data["regions"])
	if len(regions) == 0 && r != nil {
		regions = parseStringSlice(r.URL.Query().Get("regions"))
	}
	policyJSON, resolved := cloud.BuildRAMPolicyDocument(modules, accountUID, regions)
	s.json(w, http.StatusOK, map[string]any{
		"success":    true,
		"policyJson": policyJSON,
		"modules":    resolved,
	})
}

func (s *Server) auditRAMAccessKeys(w http.ResponseWriter, r *http.Request, data map[string]any) {
	groupKey := strings.TrimSpace(stringValue(data["groupKey"]))
	if groupKey == "" {
		s.error(w, http.StatusBadRequest, "缺少账号组标识 (groupKey)")
		return
	}
	g, err := s.groupByKey(groupKey)
	if err != nil || g == nil {
		s.error(w, http.StatusNotFound, "账号组不存在")
		return
	}
	svc := s.serviceForGroup(*g)
	if svc == nil {
		s.cloudUnavailable(w)
		return
	}
	userName := strings.TrimSpace(stringValue(data["userName"]))
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	keys, err := svc.ListRAMAccessKeys(ctx, userName)
	if err != nil {
		if cloud.IsPermissionError(err) {
			s.json(w, http.StatusOK, map[string]any{
				"success":          false,
				"permissionDenied": true,
				"groupKey":         g.GroupKey,
				"keys":             []any{},
				"message":          "当前凭据缺少 ram:ListAccessKeys 权限，无法审计 RAM AccessKey 年龄；请在 RAM 最小权限策略生成器中勾选 ram_audit 模块授权后重试",
			})
			return
		}
		s.error(w, http.StatusBadRequest, "查询 RAM AccessKey 失败: "+err.Error())
		return
	}
	items := make([]map[string]any, 0, len(keys))
	for _, k := range keys {
		items = append(items, map[string]any{
			"accessKeyId": maskKey(k.AccessKeyID),
			"status":      k.Status,
			"createDate":  k.CreateDate,
			"ageDays":     k.AgeDays,
			"oldWarning":  k.OldWarning,
		})
	}
	s.json(w, http.StatusOK, map[string]any{
		"success":          true,
		"permissionDenied": false,
		"groupKey":         g.GroupKey,
		"remark":           fallback(g.Remark, maskKey(g.AccessKeyID)),
		"keys":             items,
		"data":             items,
	})
}

type batchAccountRow struct {
	RowNum           int
	Remark           string
	SiteType         string
	RegionID         string
	AccessKeyID      string
	AccessKeySecret  string
	MaxTrafficRaw    string
	BalanceAlertRaw  string
	MonthlyBudgetRaw string
	PoolAlias        string
	ColorTag         string
	Note             string
	HasSiteType      bool
	HasMaxTraffic    bool
	HasBalanceAlert  bool
	HasMonthlyBudget bool
	MaxTrafficVal    any
	BalanceAlertVal  any
	MonthlyBudgetVal any
}

func parseBatchCSVRows(rawCSV string) ([]batchAccountRow, error) {
	cleaned := strings.TrimPrefix(rawCSV, "\ufeff")
	cr := csv.NewReader(strings.NewReader(cleaned))
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true

	var records [][]string
	for {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("CSV 解析失败: %w", err)
		}
		nonEmpty := false
		for _, cell := range rec {
			if strings.TrimSpace(cell) != "" {
				nonEmpty = true
				break
			}
		}
		if !nonEmpty {
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(rec[0]), "#") {
			continue
		}
		records = append(records, rec)
		if len(records) > 505 {
			return nil, fmt.Errorf("单次批量导入最多支持 500 行")
		}
	}
	if len(records) == 0 {
		return nil, fmt.Errorf("CSV 内容为空")
	}

	colIdx := map[string]int{
		"remark":             0,
		"sitetype":           1,
		"regionid":           2,
		"accesskeyid":        3,
		"accesskeysecret":    4,
		"maxtraffic":         5,
		"balancealert":       6,
		"monthlybudgetlimit": 7,
	}
	hasHeader := false
	startIdx := 0
	// Detect header row by canonical column keywords.
	first := records[0]
	headerHits := 0
	for _, cell := range first {
		key := strings.ToLower(strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(cell, "_", ""), "-", "")))
		switch key {
		case "remark", "sitetype", "regionid", "accesskeyid", "accesskeysecret", "maxtraffic", "threshold", "balancealert", "balancealertthreshold", "monthlybudgetlimit":
			headerHits++
		}
	}
	if headerHits >= 2 {
		hasHeader = true
		startIdx = 1
		colIdx = map[string]int{}
		for i, cell := range first {
			key := strings.ToLower(strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(cell, "_", ""), "-", "")))
			if key == "balancealertthreshold" {
				key = "balancealert"
			}
			if key == "region" {
				key = "regionid"
			}
			if key != "" {
				colIdx[key] = i
			}
		}
	}

	cellAt := func(rec []string, cols map[string]int, name string) (string, bool) {
		idx, ok := cols[name]
		if !ok || idx < 0 || idx >= len(rec) {
			return "", false
		}
		v := strings.TrimSpace(rec[idx])
		return v, v != ""
	}

	out := make([]batchAccountRow, 0, len(records)-startIdx)
	for i := startIdx; i < len(records); i++ {
		rec := records[i]
		rowNum := i + 1
		rowCols := colIdx
		// Support legacy 9-column headerless CSV (where col 6 was unused threshold).
		if !hasHeader && len(rec) >= 9 {
			rowCols = map[string]int{
				"remark":             0,
				"sitetype":           1,
				"regionid":           2,
				"accesskeyid":        3,
				"accesskeysecret":    4,
				"maxtraffic":         5,
				"balancealert":       7,
				"monthlybudgetlimit": 8,
			}
		}
		remark, _ := cellAt(rec, rowCols, "remark")
		siteType, hasSiteType := cellAt(rec, rowCols, "sitetype")
		regionID, _ := cellAt(rec, rowCols, "regionid")
		ak, _ := cellAt(rec, rowCols, "accesskeyid")
		sk, _ := cellAt(rec, rowCols, "accesskeysecret")
		maxT, hasMaxT := cellAt(rec, rowCols, "maxtraffic")
		bal, hasBal := cellAt(rec, rowCols, "balancealert")
		bud, hasBud := cellAt(rec, rowCols, "monthlybudgetlimit")
		out = append(out, batchAccountRow{
			RowNum:           rowNum,
			Remark:           remark,
			SiteType:         siteType,
			HasSiteType:      hasSiteType,
			RegionID:         regionID,
			AccessKeyID:      ak,
			AccessKeySecret:  sk,
			MaxTrafficRaw:    maxT,
			HasMaxTraffic:    hasMaxT,
			MaxTrafficVal:    maxT,
			BalanceAlertRaw:  bal,
			HasBalanceAlert:  hasBal,
			BalanceAlertVal:  bal,
			MonthlyBudgetRaw: bud,
			HasMonthlyBudget: hasBud,
			MonthlyBudgetVal: bud,
		})
	}
	return out, nil
}

func parseBatchJSONItems(rawItems []any) ([]batchAccountRow, error) {
	if len(rawItems) == 0 {
		return nil, fmt.Errorf("导入列表不能为空")
	}
	if len(rawItems) > 500 {
		return nil, fmt.Errorf("单次批量导入最多支持 500 条")
	}
	out := make([]batchAccountRow, 0, len(rawItems))
	for i, raw := range rawItems {
		m, ok := raw.(map[string]any)
		if !ok || m == nil {
			out = append(out, batchAccountRow{RowNum: i + 1})
			continue
		}
		ak := fallback(strings.TrimSpace(stringValue(m["accessKeyId"])), strings.TrimSpace(stringValue(m["AccessKeyId"])))
		sk := fallback(strings.TrimSpace(stringValue(m["accessKeySecret"])), strings.TrimSpace(stringValue(m["AccessKeySecret"])))
		region := fallback(strings.TrimSpace(stringValue(m["regionId"])), strings.TrimSpace(stringValue(m["region"])))
		siteType := strings.TrimSpace(stringValue(m["siteType"]))
		row := batchAccountRow{
			RowNum:          i + 1,
			Remark:          strings.TrimSpace(stringValue(m["remark"])),
			SiteType:        siteType,
			HasSiteType:     siteType != "",
			RegionID:        region,
			AccessKeyID:     ak,
			AccessKeySecret: sk,
			PoolAlias:       strings.TrimSpace(stringValue(m["poolAlias"])),
			ColorTag:        strings.TrimSpace(stringValue(m["colorTag"])),
			Note:            strings.TrimSpace(stringValue(m["note"])),
		}
		if v, exists := m["maxTraffic"]; exists && v != nil && strings.TrimSpace(fmt.Sprint(v)) != "" {
			row.HasMaxTraffic = true
			row.MaxTrafficVal = v
		}
		if v, exists := m["balanceAlert"]; exists && v != nil && strings.TrimSpace(fmt.Sprint(v)) != "" {
			row.HasBalanceAlert = true
			row.BalanceAlertVal = v
		} else if v, exists := m["balanceAlertThreshold"]; exists && v != nil && strings.TrimSpace(fmt.Sprint(v)) != "" {
			row.HasBalanceAlert = true
			row.BalanceAlertVal = v
		}
		if v, exists := m["monthlyBudgetLimit"]; exists && v != nil && strings.TrimSpace(fmt.Sprint(v)) != "" {
			row.HasMonthlyBudget = true
			row.MonthlyBudgetVal = v
		}
		out = append(out, row)
	}
	return out, nil
}

func (s *Server) batchImportAccounts(w http.ResponseWriter, data map[string]any) {
	overwrite := truthy(data["overwrite"])
	var rows []batchAccountRow
	var parseErr error

	if rawItems, hasItems := data["items"]; hasItems && rawItems != nil {
		arr, ok := rawItems.([]any)
		if !ok {
			s.error(w, http.StatusBadRequest, "items 必须为 JSON 数组")
			return
		}
		rows, parseErr = parseBatchJSONItems(arr)
	} else if rawCSV, hasCSV := data["csv"]; hasCSV && strings.TrimSpace(stringValue(rawCSV)) != "" {
		rows, parseErr = parseBatchCSVRows(stringValue(rawCSV))
	} else {
		s.error(w, http.StatusBadRequest, "请提供 items 数组或 csv 文本")
		return
	}
	if parseErr != nil {
		s.error(w, http.StatusBadRequest, parseErr.Error())
		return
	}

	type rowError struct {
		Row     int    `json:"row"`
		Message string `json:"message"`
	}
	type validatedBatchGroup struct {
		group            app.AccountGroup
		hasSiteType      bool
		hasMaxTraffic    bool
		hasBalanceAlert  bool
		hasMonthlyBudget bool
	}
	rowErrors := make([]rowError, 0)
	validGroups := make([]validatedBatchGroup, 0, len(rows))
	seenInBatch := map[string]bool{}

	for _, row := range rows {
		ak := strings.TrimSpace(row.AccessKeyID)
		sk := strings.TrimSpace(row.AccessKeySecret)
		region := strings.ToLower(strings.TrimSpace(row.RegionID))
		if ak == "" || sk == "" || sk == "********" {
			rowErrors = append(rowErrors, rowError{Row: row.RowNum, Message: "AccessKeyId 和 AccessKeySecret 不能为空"})
			continue
		}
		if len(ak) > 128 || len(sk) > 256 || strings.ContainsAny(ak, " \t\r\n") || strings.ContainsAny(sk, " \t\r\n") {
			rowErrors = append(rowErrors, rowError{Row: row.RowNum, Message: "AccessKeyId 或 AccessKeySecret 格式无效"})
			continue
		}
		if region == "" || !app.ValidRegionID(region) {
			rowErrors = append(rowErrors, rowError{Row: row.RowNum, Message: "地域 ID 格式无效"})
			continue
		}

		siteRaw := strings.ToLower(strings.TrimSpace(row.SiteType))
		siteType := "international"
		switch siteRaw {
		case "", "international":
			siteType = "international"
		case "china", "domestic":
			siteType = "china"
		default:
			rowErrors = append(rowErrors, rowError{Row: row.RowNum, Message: "站点类型无效（仅支持 international 或 china）"})
			continue
		}

		maxTraffic := app.DefaultLimit(region)
		hasMaxTraffic := false
		if row.HasMaxTraffic {
			mt, ok := parseStrictFloat(row.MaxTrafficVal)
			if !ok || mt < 0 || mt > 1000000 {
				rowErrors = append(rowErrors, rowError{Row: row.RowNum, Message: "月流量上限必须在 0 到 1000000 GB 之间"})
				continue
			}
			if mt > 0 {
				maxTraffic = mt
				hasMaxTraffic = true
			}
		}

		balanceAlert := 0.0
		if row.HasBalanceAlert {
			ba, ok := parseStrictFloat(row.BalanceAlertVal)
			if !ok || ba < 0 || ba > 10000000 {
				rowErrors = append(rowErrors, rowError{Row: row.RowNum, Message: "余额预警阈值必须为非负有效数字"})
				continue
			}
			balanceAlert = ba
		}

		monthlyBudget := 0.0
		if row.HasMonthlyBudget {
			mb, ok := parseStrictFloat(row.MonthlyBudgetVal)
			if !ok || mb < 0 || mb > 10000000 {
				rowErrors = append(rowErrors, rowError{Row: row.RowNum, Message: "月度预算上限必须为非负有效数字"})
				continue
			}
			monthlyBudget = mb
		}

		pairKey := ak + "|" + region
		if seenInBatch[pairKey] {
			rowErrors = append(rowErrors, rowError{Row: row.RowNum, Message: "导入批次内存在重复的 AK 与地域组合"})
			continue
		}
		seenInBatch[pairKey] = true

		validGroups = append(validGroups, validatedBatchGroup{
			group: app.AccountGroup{
				AccessKeyID:           ak,
				AccessKeySecret:       sk,
				RegionID:              region,
				SiteType:              siteType,
				MaxTraffic:            maxTraffic,
				Remark:                app.TruncateRunes(row.Remark, 40),
				ColorTag:              app.NormalizeColorTag(row.ColorTag),
				Note:                  app.TruncateRunes(row.Note, 200),
				PoolAlias:             app.TruncateRunes(row.PoolAlias, 40),
				BalanceAlertThreshold: balanceAlert,
				MonthlyBudgetLimit:    monthlyBudget,
			},
			hasSiteType:      row.HasSiteType,
			hasMaxTraffic:    hasMaxTraffic,
			hasBalanceAlert:  row.HasBalanceAlert,
			hasMonthlyBudget: row.HasMonthlyBudget,
		})
	}

	added, updated, skipped := 0, 0, 0
	if len(validGroups) > 0 {
		s.Store.ActionMu.Lock()
		existing, loadErr := s.Store.LoadGroups()
		if loadErr != nil {
			s.Store.ActionMu.Unlock()
			s.error(w, http.StatusInternalServerError, "读取现有账号组失败")
			return
		}
		indexByPair := make(map[string]int, len(existing))
		for i, g := range existing {
			indexByPair[strings.TrimSpace(g.AccessKeyID)+"|"+strings.ToLower(strings.TrimSpace(g.RegionID))] = i
		}
		touchedPairs := map[string]bool{}
		for _, item := range validGroups {
			cand := item.group
			pairKey := cand.AccessKeyID + "|" + cand.RegionID
			if idx, exists := indexByPair[pairKey]; exists {
				if !overwrite {
					skipped++
					continue
				}
				existing[idx].AccessKeySecret = cand.AccessKeySecret
				if item.hasSiteType {
					existing[idx].SiteType = cand.SiteType
				}
				if item.hasMaxTraffic {
					existing[idx].MaxTraffic = cand.MaxTraffic
				}
				if cand.Remark != "" {
					existing[idx].Remark = cand.Remark
				}
				if cand.ColorTag != "" {
					existing[idx].ColorTag = cand.ColorTag
				}
				if cand.Note != "" {
					existing[idx].Note = cand.Note
				}
				if cand.PoolAlias != "" {
					existing[idx].PoolAlias = cand.PoolAlias
				}
				if item.hasBalanceAlert {
					existing[idx].BalanceAlertThreshold = cand.BalanceAlertThreshold
				}
				if item.hasMonthlyBudget {
					existing[idx].MonthlyBudgetLimit = cand.MonthlyBudgetLimit
				}
				updated++
				touchedPairs[pairKey] = true
			} else {
				existing = append(existing, cand)
				indexByPair[pairKey] = len(existing) - 1
				added++
				touchedPairs[pairKey] = true
			}
		}
		if added > 0 || updated > 0 {
			if saveErr := s.Store.SaveGroups(existing); saveErr != nil {
				s.Store.ActionMu.Unlock()
				s.error(w, http.StatusBadRequest, "保存账号组失败: "+saveErr.Error())
				return
			}
			if reloaded, reloadErr := s.Store.LoadGroups(); reloadErr == nil {
				for _, g := range reloaded {
					pk := strings.TrimSpace(g.AccessKeyID) + "|" + strings.ToLower(strings.TrimSpace(g.RegionID))
					if touchedPairs[pk] {
						_ = s.Store.ApplyGroupSettings(g)
					}
				}
			}
			s.Store.AddLog("info", fmt.Sprintf("批量导入账号完成：新增 %d，更新 %d，跳过 %d，校验失败 %d", added, updated, skipped, len(rowErrors)))
		}
		s.Store.ActionMu.Unlock()
	}

	s.json(w, http.StatusOK, map[string]any{
		"success": true,
		"added":   added,
		"updated": updated,
		"skipped": skipped,
		"errors":  rowErrors,
	})
}

var (
	diagAliyunCodeRe = regexp.MustCompile(`(?i)\baliyun\s+([A-Za-z][A-Za-z0-9_.]{2,47})\s*:`)
	diagHTTPCodeRe   = regexp.MustCompile(`\bHTTP\s+([45][0-9]{2})\b`)
	diagSafeCodeRe   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.]{1,47}$`)
	diagDomainLikeRe = regexp.MustCompile(`(?i)\.(com|cn|net|org|io|dev|app|xyz|top|me|co|edu|gov|local|internal|test)$`)
	diagResourceRe   = regexp.MustCompile(`(?i)^(ltai|ecsk_|ecsp_|i-|eip-|d-|sg-|m-|swas-|vpc-|vsw-|s-|bp-)`)
)

func classifyDiagLogCategory(msg string) string {
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(lower, "swas") || strings.Contains(msg, "轻量"):
		return "swas"
	case strings.Contains(lower, "cdt") || strings.Contains(msg, "云数据传输"):
		return "cdt"
	case strings.Contains(lower, "ddns") || strings.Contains(lower, "dns") || strings.Contains(msg, "域名"):
		return "dns"
	case strings.Contains(lower, "eip") || strings.Contains(msg, "公网 ip") || strings.Contains(msg, "换 ip"):
		return "eip"
	case strings.Contains(lower, "spot") || strings.Contains(msg, "抢占") || strings.Contains(msg, "库存"):
		return "spot"
	case strings.Contains(msg, "编排") || strings.Contains(msg, "轮换") || strings.Contains(lower, "rotation"):
		return "rotation"
	case strings.Contains(msg, "探针") || strings.Contains(lower, "probe"):
		return "probe"
	case strings.Contains(msg, "安全组") || strings.Contains(lower, "securitygroup"):
		return "security_group"
	case strings.Contains(msg, "账单") || strings.Contains(msg, "费用") || strings.Contains(msg, "预算") || strings.Contains(msg, "余额") || strings.Contains(lower, "bss"):
		return "billing"
	case strings.Contains(msg, "流量") || strings.Contains(msg, "限速") || strings.Contains(msg, "熔断") || strings.Contains(lower, "traffic"):
		return "traffic"
	case strings.Contains(msg, "开机") || strings.Contains(msg, "停机") || strings.Contains(msg, "重启") || strings.Contains(msg, "快照") || strings.Contains(msg, "镜像") || strings.Contains(msg, "变配") || strings.Contains(msg, "云盘"):
		return "lifecycle"
	default:
		return "system"
	}
}

func extractSafeDiagErrorCode(msg string) string {
	if m := diagAliyunCodeRe.FindStringSubmatch(msg); len(m) == 2 {
		code := strings.TrimSpace(m[1])
		if diagSafeCodeRe.MatchString(code) && !diagDomainLikeRe.MatchString(code) && !diagResourceRe.MatchString(code) {
			return code
		}
	}
	if m := diagHTTPCodeRe.FindStringSubmatch(msg); len(m) == 2 {
		return "HTTP_" + m[1]
	}
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(lower, "deadline exceeded") || strings.Contains(lower, "timeout") || strings.Contains(msg, "超时"):
		return "Timeout"
	case strings.Contains(lower, "forbidden.ram") || strings.Contains(lower, "nopermission") || strings.Contains(lower, "unauthorized") || strings.Contains(msg, "权限不足"):
		return "PermissionDenied"
	case strings.Contains(lower, "throttling") || strings.Contains(msg, "限流"):
		return "Throttling"
	case strings.Contains(lower, "connection refused") || strings.Contains(lower, "no such host") || strings.Contains(lower, "eof"):
		return "NetworkError"
	default:
		return ""
	}
}

func (s *Server) exportDiagnostics(w http.ResponseWriter) {
	now := time.Now()
	start := s.startedAt
	if start.IsZero() {
		start = processStartedAt
	}
	uptimeSec := int64(now.Sub(start).Seconds())
	if uptimeSec < 0 {
		uptimeSec = 0
	}

	groups, _ := s.Store.LoadGroups()
	accounts, _ := s.Store.LoadAccounts(false)
	probes, _ := s.Store.ListProbes()
	swasList, _ := s.Store.ListSWASInstances()
	watches, _ := s.Store.ListStockWatches()
	rotGroups, _ := s.Store.ListRotationGroups()
	dnsRecords, _ := s.Store.ListDNSRecords()
	apiKeys, _ := s.Store.ListAPIKeys()

	probeByAcc := make(map[int64]app.TrafficProbe, len(probes))
	onlineProbes := 0
	for _, p := range probes {
		probeByAcc[p.AccountID] = p
		if p.Online {
			onlineProbes++
		}
	}

	instTotal, instRunning, instStopped, instOther, instMissing := 0, 0, 0, 0, 0
	for _, a := range accounts {
		if a.InstanceID == "" {
			continue
		}
		instTotal++
		if a.CloudPresence == "missing" {
			instMissing++
			continue
		}
		switch a.InstanceStatus {
		case "Running":
			instRunning++
		case "Stopped":
			instStopped++
		default:
			instOther++
		}
	}

	enabledWatches := 0
	for _, watch := range watches {
		if watch.Enabled {
			enabledWatches++
		}
	}
	activeAPIKeys := 0
	for _, k := range apiKeys {
		if k.RevokedAt == 0 {
			activeAPIKeys++
		}
	}

	poolList := s.pools(groups, accounts, probeByAcc, now)
	availablePools, overseasPools, mainlandPools := 0, 0, 0
	totalUsedGB, totalQuotaGB := 0.0, 0.0
	sourceHist := map[string]int{}
	for _, p := range poolList {
		if p.Available {
			availablePools++
		}
		totalUsedGB += p.Used
		totalQuotaGB += p.Max
		firstRegion := strings.TrimSpace(strings.Split(p.Region, "/")[0])
		if app.Mainland(firstRegion) {
			mainlandPools++
		} else {
			overseasPools++
		}
		src := fallback(p.DominantSource, "none")
		sourceHist[src]++
	}
	utilPct := 0.0
	if totalQuotaGB > 0 {
		utilPct = math.Round((totalUsedGB/totalQuotaGB)*10000) / 100
	}

	levelHist := map[string]int{}
	catHist := map[string]int{}
	errCodes := map[string]int{}
	if rows, qErr := s.Store.DB.Query(`SELECT type, message FROM logs ORDER BY id DESC LIMIT 500`); qErr == nil {
		for rows.Next() {
			var typ, msg string
			if rows.Scan(&typ, &msg) != nil {
				continue
			}
			safeTyp := strings.ToLower(strings.TrimSpace(typ))
			switch safeTyp {
			case "info", "warning", "error", "heartbeat":
			default:
				safeTyp = "other"
			}
			levelHist[safeTyp]++
			if safeTyp != "heartbeat" {
				catHist[classifyDiagLogCategory(msg)]++
			}
			if safeTyp == "error" || safeTyp == "warning" {
				if code := extractSafeDiagErrorCode(msg); code != "" {
					errCodes[code]++
				}
			}
		}
		rows.Close()
	}

	var pendingDeliveries, failedDeliveries int
	_ = s.Store.DB.QueryRow(`SELECT count(*) FROM deliveries WHERE done=0`).Scan(&pendingDeliveries)
	_ = s.Store.DB.QueryRow(`SELECT count(*) FROM deliveries WHERE done=-1`).Scan(&failedDeliveries)

	dep := detectDeployment(s.DataDir)
	fxInfo := s.fx()

	// Strictly allowlisted metadata ONLY: zero AccessKeys, Secrets, IPs, Domains, Instance IDs, Emails, or Tokens.
	payload := map[string]any{
		"schema":      "ecs-controller-diagnostics/v1",
		"sanitized":   true,
		"generatedAt": now.UTC().Format(time.RFC3339),
		"app": map[string]any{
			"version":    fallback(app.Version, "dev"),
			"commit":     fallback(app.Commit, "dev"),
			"buildDate":  fallback(app.BuildDate, "unknown"),
			"deployMode": fallback(dep.Mode, "unknown"),
		},
		"runtime": map[string]any{
			"goVersion":     runtime.Version(),
			"goos":          runtime.GOOS,
			"goarch":        runtime.GOARCH,
			"numCpu":        runtime.NumCPU(),
			"goroutines":    runtime.NumGoroutine(),
			"uptimeSeconds": uptimeSec,
		},
		"counts": map[string]any{
			"accountGroups":       len(groups),
			"instancesTotal":      instTotal,
			"instancesRunning":    instRunning,
			"instancesStopped":    instStopped,
			"instancesOther":      instOther,
			"instancesMissing":    instMissing,
			"probesTotal":         len(probes),
			"probesOnline":        onlineProbes,
			"swasInstances":       len(swasList),
			"stockWatchesTotal":   len(watches),
			"stockWatchesEnabled": enabledWatches,
			"rotationGroups":      len(rotGroups),
			"dnsRecords":          len(dnsRecords),
			"apiKeysActive":       activeAPIKeys,
		},
		"pools": map[string]any{
			"poolCount":          len(poolList),
			"availablePools":     availablePools,
			"overseasPools":      overseasPools,
			"mainlandPools":      mainlandPools,
			"totalUsedGb":        math.Round(totalUsedGB*100) / 100,
			"totalQuotaGb":       math.Round(totalQuotaGB*100) / 100,
			"utilizationPercent": utilPct,
			"byDominantSource":   sourceHist,
		},
		"fx": map[string]any{
			"usdCnyRate": fxInfo["usd"],
			"date":       fxInfo["date"],
			"source":     fxInfo["source"],
			"auto":       fxInfo["auto"],
		},
		"engine": map[string]any{
			"dryRun":             s.isDryRun(),
			"enableBilling":      s.Store.GetSetting("enable_billing", "0") == "1",
			"thresholdAction":    fallback(s.Store.GetSetting("threshold_action", "stop_and_notify"), "stop_and_notify"),
			"trafficThreshold":   numberString(s.Store.GetSetting("traffic_threshold", ""), 95),
			"apiIntervalSeconds": numberString(s.Store.GetSetting("api_interval", ""), 600),
			"lastRunAt":          s.Store.LastRun(),
			"cycleGood":          numberString(s.Store.GetSetting("cycle_good", "0"), 0),
			"cycleBad":           numberString(s.Store.GetSetting("cycle_bad", "-1"), -1),
			"pendingDeliveries":  pendingDeliveries,
			"failedDeliveries":   failedDeliveries,
		},
		"logs": map[string]any{
			"levelHistogram":      levelHist,
			"categoryHistogram":   catHist,
			"sanitizedErrorCodes": errCodes,
		},
	}

	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		s.error(w, http.StatusInternalServerError, "生成诊断报告失败")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="ecs-controller-diagnostics.json"`)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
	_, _ = w.Write([]byte("\n"))
}

// --- 8. Prometheus /metrics Endpoint ---

func promEscapeLabel(v string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)
	return r.Replace(v)
}

func finiteMetric(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		s.error(w, http.StatusMethodNotAllowed, "仅支持 GET 请求")
		return
	}

	authorized := s.authenticated(r)
	if !authorized {
		ip := s.remoteIP(r)
		if s.countRate("token_fail:"+ip, time.Minute) >= 20 {
			s.error(w, http.StatusTooManyRequests, "API 密钥验证失败次数过多，请稍后再试")
			return
		}
		if _, ok := s.authenticateAPIKey(r, "read", "control", "widget"); ok {
			authorized = true
		} else {
			if bearerOrHeaderToken(r) != "" {
				if s.recordRate("token_fail:"+ip, time.Minute) > 20 {
					s.error(w, http.StatusTooManyRequests, "API 密钥验证失败次数过多，请稍后再试")
					return
				}
			}
			w.Header().Set("WWW-Authenticate", `Bearer realm="ecs-controller-metrics"`)
			s.error(w, http.StatusUnauthorized, "未授权访问监控指标")
			return
		}
	}

	groups, _ := s.Store.LoadGroups()
	accounts, _ := s.Store.LoadAccounts(false)
	probes, _ := s.Store.ListProbes()
	swasList, _ := s.Store.ListSWASInstances()
	watches, _ := s.Store.ListStockWatches()

	probeByAcc := make(map[int64]app.TrafficProbe, len(probes))
	for _, p := range probes {
		probeByAcc[p.AccountID] = p
	}
	poolList := s.pools(groups, accounts, probeByAcc, time.Now())

	running, stopped, other := 0, 0, 0
	for _, a := range accounts {
		if a.InstanceID == "" || a.CloudPresence == "missing" {
			continue
		}
		switch a.InstanceStatus {
		case "Running":
			running++
		case "Stopped":
			stopped++
		default:
			other++
		}
	}

	watchesEnabled := 0
	for _, watch := range watches {
		if watch.Enabled {
			watchesEnabled++
		}
	}

	usdRate := numberFloat(s.Store.GetSetting("usd_rate", defaultUSDRateStr))
	if usdRate <= 0 {
		usdRate = app.DefaultUSDRate
	}

	var b strings.Builder
	b.Grow(1024)

	fmt.Fprintf(&b, "# HELP ecs_controller_info Build and version metadata for ecs-controller.\n")
	fmt.Fprintf(&b, "# TYPE ecs_controller_info gauge\n")
	fmt.Fprintf(&b, "ecs_controller_info{version=\"%s\"} 1\n", promEscapeLabel(fallback(app.Version, "dev")))

	fmt.Fprintf(&b, "# HELP ecs_controller_fx_usd_cny_rate Effective USD to CNY exchange rate.\n")
	fmt.Fprintf(&b, "# TYPE ecs_controller_fx_usd_cny_rate gauge\n")
	fmt.Fprintf(&b, "ecs_controller_fx_usd_cny_rate %.4f\n", finiteMetric(usdRate))

	fmt.Fprintf(&b, "# HELP ecs_controller_instances_total Number of managed ECS instances grouped by status.\n")
	fmt.Fprintf(&b, "# TYPE ecs_controller_instances_total gauge\n")
	fmt.Fprintf(&b, "ecs_controller_instances_total{status=\"Running\"} %d\n", running)
	fmt.Fprintf(&b, "ecs_controller_instances_total{status=\"Stopped\"} %d\n", stopped)
	fmt.Fprintf(&b, "ecs_controller_instances_total{status=\"Other\"} %d\n", other)

	fmt.Fprintf(&b, "# HELP ecs_controller_pool_traffic_used_gb Monthly outbound traffic used per anonymized quota pool in GiB.\n")
	fmt.Fprintf(&b, "# TYPE ecs_controller_pool_traffic_used_gb gauge\n")
	for i, p := range poolList {
		firstRegion := strings.TrimSpace(strings.Split(p.Region, "/")[0])
		overseas := !app.Mainland(firstRegion)
		fmt.Fprintf(&b, "ecs_controller_pool_traffic_used_gb{pool_index=\"%d\",overseas=\"%t\"} %.4f\n", i+1, overseas, finiteMetric(p.Used))
	}

	fmt.Fprintf(&b, "# HELP ecs_controller_pool_traffic_quota_gb Monthly outbound traffic quota per anonymized quota pool in GiB.\n")
	fmt.Fprintf(&b, "# TYPE ecs_controller_pool_traffic_quota_gb gauge\n")
	for i, p := range poolList {
		firstRegion := strings.TrimSpace(strings.Split(p.Region, "/")[0])
		overseas := !app.Mainland(firstRegion)
		fmt.Fprintf(&b, "ecs_controller_pool_traffic_quota_gb{pool_index=\"%d\",overseas=\"%t\"} %.4f\n", i+1, overseas, finiteMetric(p.Max))
	}

	fmt.Fprintf(&b, "# HELP ecs_controller_swas_instances_total Total number of synced SWAS instances.\n")
	fmt.Fprintf(&b, "# TYPE ecs_controller_swas_instances_total gauge\n")
	fmt.Fprintf(&b, "ecs_controller_swas_instances_total %d\n", len(swasList))

	fmt.Fprintf(&b, "# HELP ecs_controller_swas_traffic_used_gb Monthly traffic package used per anonymized SWAS instance in GiB.\n")
	fmt.Fprintf(&b, "# TYPE ecs_controller_swas_traffic_used_gb gauge\n")
	for i, sw := range swasList {
		fmt.Fprintf(&b, "ecs_controller_swas_traffic_used_gb{index=\"%d\"} %.4f\n", i+1, finiteMetric(sw.TrafficUsedGB))
	}

	fmt.Fprintf(&b, "# HELP ecs_controller_swas_traffic_total_gb Monthly traffic package quota per anonymized SWAS instance in GiB.\n")
	fmt.Fprintf(&b, "# TYPE ecs_controller_swas_traffic_total_gb gauge\n")
	for i, sw := range swasList {
		fmt.Fprintf(&b, "ecs_controller_swas_traffic_total_gb{index=\"%d\"} %.4f\n", i+1, finiteMetric(sw.TrafficTotalGB))
	}

	fmt.Fprintf(&b, "# HELP ecs_controller_stock_watches_enabled Number of enabled stock and spot price radar watches.\n")
	fmt.Fprintf(&b, "# TYPE ecs_controller_stock_watches_enabled gauge\n")
	fmt.Fprintf(&b, "ecs_controller_stock_watches_enabled %d\n", watchesEnabled)

	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(b.String()))
}
