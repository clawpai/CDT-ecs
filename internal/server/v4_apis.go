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
	"net/url"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/store"
	"github.com/clawpai/CDT-ecs/internal/worker"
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
	return store.Fingerprint(owner + "|" + g.AccessKeyID + "|" + app.NormalizeSiteType(g.SiteType))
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
		Known              bool                     `json:"known"`
		Pending            bool                     `json:"pending"`
		RegionsAt          int64                    `json:"regionsAt"`
		Stale              bool                     `json:"stale"`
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

		cached, err := s.cdtSnapshot(r.Context(), g, refresh)
		if err != nil {
			item.Error = app.RedactLogMessage(err.Error())
		}
		if cached != nil {
			item.Enabled = cached.Enabled
			item.Known = cached.StatusKnown
			item.Pending = cached.Pending
			item.CheckedAt = cached.CheckedAt
			item.CrossBorderKnown = cached.CrossBorderKnown
			item.CrossBorderEnabled = cached.CrossBorderEnabled
			item.RegionsAt = cached.RegionsAt
			item.Stale = cached.RegionsAt == 0 || time.Since(time.Unix(cached.RegionsAt, 0)) > 15*time.Minute || cached.DiagnosticError != ""
			if item.Error == "" {
				item.Error = cached.DiagnosticError
			}
			if sameCDTMonth(cached.RegionsAt, time.Now()) {
				if err := json.Unmarshal([]byte(cached.RegionsJSON), &item.Regions); err != nil {
					item.Error = "流量缓存损坏，请重新检测"
					item.Stale = true
				}
			} else {
				item.RegionsAt = 0
				item.Stale = true
			}
		}
		items = append(items, item)
	}

	s.json(w, http.StatusOK, map[string]any{
		"success":   true,
		"items":     items,
		"data":      items,
		"queriedAt": time.Now().Unix(),
	})
}

func sameCDTMonth(ts int64, now time.Time) bool {
	return ts > 0 && app.BillingNow(time.Unix(ts, 0)).Format("2006-01") == app.BillingNow(now).Format("2006-01")
}

// Cache attempts separately from successful evidence. Scope each snapshot to
// its credential so a sibling AK cannot turn a denial into a cache hit.
func (s *Server) cdtSnapshot(parent context.Context, g app.AccountGroup, refresh bool) (*app.CDTStatusCache, error) {
	key := s.ownerKeyForGroup(g)
	lock := &s.cdtLocks[int(key[0])%len(s.cdtLocks)]
	lock.Lock()
	defer lock.Unlock()
	return s.cdtSnapshotLocked(parent, g, key, refresh, false)
}

// The same lock covers refresh, submission and readback. A slow diagnostic
// response must never replace a newer order's pending state.
func (s *Server) cdtSnapshotLocked(parent context.Context, g app.AccountGroup, key string, refresh, submitted bool) (*app.CDTStatusCache, error) {
	now := time.Now()
	c, err := s.Store.GetCDTStatusCache(key)
	if err != nil {
		return nil, err
	}
	if c == nil {
		c = &app.CDTStatusCache{OwnerKey: key, RegionsJSON: "[]"}
	}
	ttl := 15 * time.Minute
	if c.DiagnosticError != "" || c.Pending {
		ttl = time.Minute
	}
	age := now.Sub(time.Unix(c.AttemptAt, 0))
	if !refresh && age >= 0 && age < ttl && sameCDTMonth(c.AttemptAt, now) {
		return c, nil
	}
	if !sameCDTMonth(c.RegionsAt, now) {
		c.RegionsAt = 0
		c.RegionsJSON = "[]"
	}
	c.AttemptAt = now.Unix()
	c.Pending = c.Pending || submitted
	c.StatusKnown = false
	c.Enabled = false
	c.CrossBorderKnown = false
	c.CrossBorderEnabled = false
	c.DiagnosticError = ""
	svc := s.serviceForGroup(g)
	if svc == nil {
		return c, fmt.Errorf("云客户端未配置")
	}
	ctx, cancel := context.WithTimeout(parent, 12*time.Second)
	defer cancel()
	status, err := svc.GetCDTServiceStatus(ctx)
	if err != nil {
		c.DiagnosticError = "状态待复核：" + app.RedactLogMessage(err.Error())
	} else {
		c.StatusKnown = true
		c.CheckedAt = status.CheckedAt
		c.Enabled = status.Enabled
		c.Pending = submitted && !status.Enabled
		c.CrossBorderKnown = status.CrossBorderKnown
		c.CrossBorderEnabled = status.CrossBorderEnabled
	}
	regions, err := svc.GetCDTTrafficBreakdown(ctx)
	if err != nil {
		c.DiagnosticError = strings.TrimSpace(c.DiagnosticError + " 流量明细读取失败：" + app.RedactLogMessage(err.Error()))
	} else if raw, e := json.Marshal(regions); e == nil {
		c.RegionsAt = now.Unix()
		c.RegionsJSON = string(raw)
	}
	if err = s.Store.SaveCDTStatusCache(*c); err != nil {
		return c, fmt.Errorf("诊断缓存保存失败")
	}
	return c, nil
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

	key := s.ownerKeyForGroup(*g)
	lock := &s.cdtLocks[int(key[0])%len(s.cdtLocks)]
	if !lock.TryLock() {
		s.error(w, 409, "正在核对或提交 CDT 状态，请稍后刷新")
		return
	}
	defer lock.Unlock()
	prev, loadErr := s.Store.GetCDTStatusCache(key)
	if loadErr != nil {
		s.error(w, 500, "无法核对 CDT 状态")
		return
	}
	if prev != nil && prev.Pending {
		s.error(w, 409, "上次开通尚未确认，请先刷新 CDT 状态")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	status, err := svc.GetCDTServiceStatus(ctx)
	if err != nil || status == nil {
		s.error(w, 409, "无法确认 CDT 尚未开通，已取消提交，请刷新并核对查询权限")
		return
	}
	if status.Enabled || s.isDryRun() || ctx.Err() != nil {
		s.error(w, 409, "CDT 已开通或操作条件已变化，未提交新订单，请刷新")
		return
	}
	if prev == nil {
		prev = &app.CDTStatusCache{OwnerKey: key}
	}
	if prev.AttemptAt > time.Now().Unix() {
		s.error(w, 409, "CDT 状态时间异常，请核对系统时间")
		return
	}
	prev.Pending, prev.StatusKnown, prev.Enabled = true, false, false
	prev.AttemptAt = time.Now().Unix()
	prev.DiagnosticError = "开通结果待确认，请刷新 CDT 状态"
	if err = s.Store.SaveCDTStatusCache(*prev); err != nil {
		s.error(w, 500, "无法保存 CDT 请求状态，未提交订单")
		return
	}
	orderID, err := svc.OpenCDTService(ctx)
	if err != nil {
		var apiErr *cloud.APIError
		if errors.As(err, &apiErr) && apiErr.HTTPStatus >= 400 && apiErr.HTTPStatus < 500 && apiErr.HTTPStatus != 408 {
			prev.Pending = false
			prev.DiagnosticError = "开通请求被拒，请检查开通权限后刷新状态"
			if err := s.Store.SaveCDTStatusCache(*prev); err != nil {
				s.error(w, 500, "开通请求被拒，状态保存失败，请先刷新")
				return
			}
		}
		s.error(w, http.StatusBadRequest, "CDT 开通未确认，请先刷新状态："+app.RedactLogMessage(err.Error()))
		return
	}
	cached, readErr := s.cdtSnapshotLocked(ctx, *g, key, true, true)
	pending := readErr != nil || cached == nil || !cached.StatusKnown || !cached.Enabled
	s.Store.AddLog("info", fmt.Sprintf("已为账号组 %s 提交开通 CDT 云数据传输服务（订单号 %s）", fallback(g.Remark, maskKey(g.AccessKeyID)), fallback(orderID, "-")))
	s.json(w, http.StatusOK, map[string]any{
		"success": true,
		"orderId": orderID,
		"message": "CDT 服务开通请求已提交", "pending": pending,
	})
}

// --- 3. SWAS (Simple Application Server) Management ---

func swasSampleCurrent(inst app.SWASInstance, now time.Time) bool {
	age := now.Unix() - inst.SampleAt
	return inst.SampleValid && inst.SampleCycle == app.BillingNow(now).Format("2006-01") && age >= 0 && age <= 1200
}

func (s *Server) listSWASInstances(w http.ResponseWriter) {
	items, err := s.Store.ListSWASInstances()
	for i := range items {
		items[i].SampleValid = swasSampleCurrent(items[i], time.Now())
	}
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
	var scopes []string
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

		scopes = append(scopes, region)
		_, syncErr := worker.SyncSWASRegion(r.Context(), s.Store, svc, g.GroupKey, region, fallback(g.Remark, maskKey(g.AccessKeyID)), app.NormalizeSiteType(g.SiteType), time.Now())
		if syncErr != nil {
			warnings = append(warnings, fmt.Sprintf("%s (%s)：%s", fallback(g.Remark, maskKey(g.AccessKeyID)), region, app.RedactLogMessage(syncErr.Error())))
		}
	}
	items, err := s.Store.ListSWASInstances()
	for i := range items {
		items[i].SampleValid = swasSampleCurrent(items[i], time.Now())
	}
	if err != nil {
		s.error(w, http.StatusInternalServerError, "读取轻量应用服务器列表失败")
		return
	}
	if items == nil {
		items = []app.SWASInstance{}
	}
	s.Store.AddLog("info", fmt.Sprintf("已同步轻量应用服务器：当前共 %d 台，告警 %d 条", len(items), len(warnings)))
	s.json(w, http.StatusOK, map[string]any{
		"regions":  scopes,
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

	s.Store.SWASMu.Lock()
	defer s.Store.SWASMu.Unlock()
	if s.isDryRun() {
		s.error(w, 409, "模拟演练期间禁止提交轻量实例操作")
		return
	}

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
	if e := s.Store.UpsertSWASInstance(*inst); e != nil {
		s.error(w, 500, "已提交云端操作，本地状态未保存，请同步复核")
		return
	}

	s.Store.AddLog("info", fmt.Sprintf("轻量服务器控制：%s (%s) 已提交 %s 指令", fallback(inst.InstanceName, inst.InstanceID), inst.RegionID, op))
	s.json(w, http.StatusOK, map[string]any{
		"success": true,
		"op":      op,
		"status":  nextStatus,
		"message": "轻量服务器操作指令已提交",
	})
}

func (s *Server) saveSWASGuard(w http.ResponseWriter, data map[string]any) {
	s.Store.SWASMu.Lock()
	defer s.Store.SWASMu.Unlock()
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

	if v, ok := data["expectedThreshold"]; ok {
		baseline, valid := parseStrictFloat(v)
		if !valid || baseline != inst.ThresholdPercent || truthy(data["expectedEnabled"]) != inst.AutoStopEnabled {
			s.error(w, http.StatusConflict, "保护配置已在其他页面更新，请重新读取后核对")
			return
		}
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
	var bandwidthOut *int
	if rawBW, hasBW := data["bandwidthOut"]; hasBW && rawBW != nil && strings.TrimSpace(fmt.Sprint(rawBW)) != "" {
		bw, ok := parseStrictInt(rawBW)
		if !ok || bw < 0 || bw > 100 {
			s.error(w, http.StatusBadRequest, "公网出带宽上限必须在 0 到 100 Mbps 之间")
			return
		}
		bandwidthOut = &bw
	}
	if (instanceType == "") == (bandwidthOut == nil) {
		s.error(w, http.StatusBadRequest, "每次只能修改规格或出带宽其中一项")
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
	if acc.InstanceChargeType == "PrePaid" || instanceType != "" && acc.InstanceStatus != "Stopped" || bandwidthOut != nil && (acc.InstanceStatus != "Running" && acc.InstanceStatus != "Stopped" || strings.EqualFold(acc.PublicIPMode, "eip")) {
		s.error(w, http.StatusConflict, "按量实例改规格需先停机。改普通公网带宽需运行中或已停止，EIP 请使用带宽调控")
		return
	}
	if err := svc.ChangeInstanceSpec(ctx, acc.RegionID, acc.InstanceID, instanceType, bandwidthOut); err != nil {
		s.error(w, http.StatusBadRequest, "变更实例规格失败: "+err.Error())
		return
	}
	bwText := "未修改"
	if bandwidthOut != nil {
		bwText = strconv.Itoa(*bandwidthOut)
	}
	s.Store.AddLog("info", fmt.Sprintf("实例变配已提交：%s (instanceType=%s, bandwidthOut=%s)", accountDisplay(*acc), fallback(instanceType, "-"), bwText))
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
	if !ok || newSize < 1 || newSize > 65536 {
		s.error(w, http.StatusBadRequest, "云盘目标容量必须在 1 到 65536 GiB 之间")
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

	if err := matched.ValidateResize(newSize, resizeType); err != nil {
		s.error(w, 400, err.Error())
		return
	}
	if newSize > 2048 && !truthy(data["partitionVerified"]) {
		s.error(w, 400, "超过 2 TiB 前请确认分区支持目标容量，MBR 不可直接扩展到该范围")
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
		"message": "云盘扩容请求已提交，请复查云盘、分区与文件系统容量",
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
		for _, value := range []int{lowMbps, normalMbps} {
			if err := cloud.ValidateBandwidth(*acc, value, s.Store.Observation(id).Mode); err != nil {
				s.error(w, 400, err.Error())
				return
			}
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

	restored := 0
	if !bwEnabled && acc.BwScheduleActive && truthy(data["restoreNormal"]) {
		if s.isDryRun() || s.isOperationLocked(*acc) || acc.InstanceStatus != "Running" || acc.SoftBreakerState != "" || s.Store.GetSetting(worker.ThrottleKey(id), "") != "" {
			s.error(w, 409, "模拟模式、操作锁或应急保护期间不能恢复带宽，计划未修改")
			return
		}
		restored = acc.BwScheduleNormalMbps
		if restored != normalMbps || acc.InternetBandwidth != acc.BwScheduleLowMbps {
			s.error(w, 409, "计划或带宽已变化，请先同步后核对")
			return
		}
		if err := cloud.ValidateBandwidth(*acc, restored, s.Store.Observation(id).Mode); err != nil {
			s.error(w, 400, err.Error())
			return
		}
		adv, ok := s.clientForAccount(*acc).(cloud.AdvancedInstanceClient)
		if !ok {
			s.cloudUnavailable(w)
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := adv.ModifyBandwidth(ctx, acc.RegionID, acc.InstanceID, acc.PublicIPMode, acc.EIPAllocationID, restored); err != nil {
			s.error(w, 409, "带宽恢复未确认，计划未修改，请先同步："+err.Error())
			return
		}
	}
	if err := s.Store.SaveCycleSchedule(acc.ID, resetDay, bwEnabled, lowStart, lowEnd, lowMbps, normalMbps, restored); err != nil {
		msg := "策略未保存，请重试"
		if restored > 0 {
			msg = "已提交恢复带宽，但本地保存失败，请同步复核"
		}
		s.error(w, 500, msg)
		return
	}
	latest, err := s.Store.Account(id, false)
	if err != nil || latest == nil {
		s.error(w, 500, "策略已保存，回读失败，请刷新")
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
			"bwScheduleActive":     latest.BwScheduleActive, "restoredMbps": restored,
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

	result, err := worker.CheckStock(ctx, svc, *watch, time.Now())
	if err != nil {
		s.error(w, 400, "检测库存及报价失败："+app.RedactLogMessage(err.Error()))
		return
	}
	liveStatus, matchedZones, bestZone, bestPrice, priceCurrency, spotWarning := result.Status, result.Zones, result.BestZone, result.Price, result.Currency, result.Warning
	inStock := len(matchedZones) > 0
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
		"priceMatched":   priceMatched, "triggered": result.Triggered, "priceTime": result.Timestamp,
		"warning":   spotWarning,
		"checkedAt": now,
	})
}

// --- 7. RAM Policy Generator, RAM AK Audit, Batch Import & Sanitized Diagnostics ---

// Policy inputs must not be silently truncated, coerced from a JSON number
// (UIDs may exceed JS safe integers), or dropped in favor of a wider policy.
func ramPolicyInputs(r *http.Request, data map[string]any) ([]string, string, []string, error) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return nil, "", nil, fmt.Errorf("RAM 策略查询参数无效")
	}
	valid := func(key string) bool { return key == "modules" || key == "accountUid" || key == "regions" }
	for key := range query {
		if key != "action" && !valid(key) {
			return nil, "", nil, fmt.Errorf("不支持的策略参数 %s", key)
		}
	}
	for key := range data {
		if !valid(key) {
			return nil, "", nil, fmt.Errorf("不支持的策略参数 %s", key)
		}
	}
	get := func(key string) (any, error) {
		raw, supplied := data[key]
		if vs, ok := query[key]; ok {
			if supplied || len(vs) != 1 {
				return nil, fmt.Errorf("重复的策略参数 %s", key)
			}
			return vs[0], nil
		}
		if supplied && raw == nil {
			return nil, fmt.Errorf("策略参数 %s 不能为空值", key)
		}
		return raw, nil
	}
	list := func(key string) ([]string, error) {
		raw, err := get(key)
		if err != nil {
			return nil, err
		}
		invalid := fmt.Errorf("%s 应为字符串列表或逗号分隔的字符串", key)
		switch v := raw.(type) {
		case nil:
			return nil, nil
		case string:
			if key == "regions" && strings.TrimSpace(v) == "" {
				return nil, nil
			}
			return strings.Split(strings.ReplaceAll(v, "，", ","), ","), nil
		case []any:
			items := make([]string, len(v))
			for i, item := range v {
				value, ok := item.(string)
				if !ok {
					return nil, invalid
				}
				items[i] = value
			}
			return items, nil
		case []string:
			return v, nil
		default:
			return nil, invalid
		}
	}
	raw, err := get("accountUid")
	if err != nil {
		return nil, "", nil, err
	}
	uid, ok := raw.(string)
	if raw != nil && !ok {
		return nil, "", nil, fmt.Errorf("主账号 UID 请使用数字字符串")
	}
	modules, err := list("modules")
	if err != nil {
		return nil, "", nil, err
	}
	regions, err := list("regions")
	return modules, uid, regions, err
}

func (s *Server) generateRAMPolicy(w http.ResponseWriter, r *http.Request, data map[string]any) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		s.error(w, http.StatusMethodNotAllowed, "请使用 GET 或 POST")
		return
	}
	modules, uid, regions, err := ramPolicyInputs(r, data)
	if err != nil {
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}
	result, err := cloud.BuildRAMPolicyDocument(modules, uid, regions)
	if err != nil {
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}
	s.json(w, http.StatusOK, struct {
		Success bool `json:"success"`
		cloud.RAMPolicyResult
	}{true, result})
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
			"oldWarning":  k.OldWarning, "ageKnown": k.AgeKnown,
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

	fmt.Fprint(&b, "# HELP ecs_controller_swas_sample_current Whether the latest poll supplied a recent current-month package.\n# TYPE ecs_controller_swas_sample_current gauge\n")
	for i, sw := range swasList {
		flag := 0
		if swasSampleCurrent(sw, time.Now()) {
			flag = 1
		}
		fmt.Fprintf(&b, "ecs_controller_swas_sample_current{index=\"%d\"} %d\n", i+1, flag)
	}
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
