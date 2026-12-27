package server

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/notify"
	"github.com/clawpai/CDT-ecs/internal/store"
	"github.com/clawpai/CDT-ecs/internal/worker"
)

func (s *Server) versionInfo(w http.ResponseWriter, r *http.Request) {
	fetchNow := r != nil && (r.URL.Query().Get("remote") == "1" || r.URL.Query().Get("refresh") == "1")
	force := r != nil && r.URL.Query().Get("refresh") == "1"
	ctx := context.Background()
	if r != nil {
		ctx = r.Context()
	}
	dep := detectDeployment(s.DataDir)
	rel := s.getReleaseStatus(ctx, fetchNow, force)
	s.json(w, http.StatusOK, map[string]any{
		"success":    true,
		"version":    fallback(app.Version, "dev"),
		"commit":     fallback(app.Commit, "dev"),
		"build_date": fallback(app.BuildDate, "unknown"),
		"deployment": dep,
		"release":    rel,
	})
}

func (s *Server) rebootInstance(w http.ResponseWriter, data map[string]any) {
	if s.Store.GetSetting("dry_run", "0") == "1" {
		s.error(w, http.StatusConflict, "当前处于模拟演练模式 (Dry-Run)，已禁止重启实例")
		return
	}
	id := int64(number(data["accountId"], 0))
	s.Store.ActionMu.Lock()
	a, err := s.Store.Account(id, false)
	if err != nil {
		s.Store.ActionMu.Unlock()
		s.error(w, http.StatusNotFound, "实例不存在")
		return
	}
	if a.CloudPresence == "missing" {
		s.Store.ActionMu.Unlock()
		s.error(w, http.StatusConflict, "云端实例不存在")
		return
	}
	if s.isOperationLocked(*a) {
		s.Store.ActionMu.Unlock()
		s.error(w, http.StatusConflict, "实例正在释放或更换公网 IP，暂不支持重启")
		return
	}
	client := s.clientForAccount(*a)
	if client == nil {
		s.Store.ActionMu.Unlock()
		s.cloudUnavailable(w)
		return
	}
	adv, ok := client.(cloud.AdvancedInstanceClient)
	if !ok {
		s.Store.ActionMu.Unlock()
		s.error(w, http.StatusServiceUnavailable, "当前云客户端不支持重启")
		return
	}
	if err := adv.RebootInstance(rctx(), a.RegionID, a.InstanceID, truthy(data["forceStop"])); err != nil {
		s.Store.ActionMu.Unlock()
		s.error(w, http.StatusBadRequest, "重启失败: "+err.Error())
		return
	}
	_ = s.Store.SetInstanceStatus(id, "Starting")
	s.Store.AddLog("info", "已提交实例重启: "+a.InstanceID)
	accCopy := *a
	s.Store.ActionMu.Unlock()
	go s.dispatchEvent(rctx(), notify.Event{
		Title:     "实例重启指令已提交",
		Summary:   fmt.Sprintf("%s 已提交重启", accountDisplay(accCopy)),
		AccountID: accountDisplay(accCopy),
		Text:      fmt.Sprintf("【ECS 控制台】实例重启\n实例: %s (%s)\n区域: %s\n时间: %s", accountDisplay(accCopy), accCopy.InstanceID, accCopy.RegionID, app.BillingNow(time.Now()).Format("2006-01-02 15:04:05")),
	})
	s.json(w, http.StatusOK, map[string]any{"success": true, "message": "重启指令已提交"})
}

func (s *Server) modifyBandwidth(w http.ResponseWriter, data map[string]any) {
	if s.Store.GetSetting("dry_run", "0") == "1" {
		s.error(w, http.StatusConflict, "当前处于模拟演练模式 (Dry-Run)，已禁止调整实例带宽")
		return
	}
	id := int64(number(data["accountId"], 0))
	bandwidth, valid := parseStrictInt(data["bandwidth"])
	if !valid || bandwidth < 1 || bandwidth > 500 {
		s.error(w, http.StatusBadRequest, "带宽峰值必须在 1 到 500 Mbps 之间")
		return
	}
	s.Store.ActionMu.Lock()
	a, err := s.Store.Account(id, false)
	if err != nil {
		s.Store.ActionMu.Unlock()
		s.error(w, http.StatusNotFound, "实例不存在")
		return
	}
	if s.isOperationLocked(*a) {
		s.Store.ActionMu.Unlock()
		s.error(w, http.StatusConflict, "实例当前状态暂不支持调整带宽")
		return
	}
	client := s.clientForAccount(*a)
	if client == nil {
		s.Store.ActionMu.Unlock()
		s.cloudUnavailable(w)
		return
	}
	adv, ok := client.(cloud.AdvancedInstanceClient)
	if !ok {
		s.Store.ActionMu.Unlock()
		s.error(w, http.StatusServiceUnavailable, "当前云客户端不支持调整带宽")
		return
	}
	if err := cloud.ValidateBandwidth(*a, bandwidth, s.Store.Observation(id).Mode); err != nil {
		s.Store.ActionMu.Unlock()
		s.error(w, 400, err.Error())
		return
	}
	if err := adv.ModifyBandwidth(rctx(), a.RegionID, a.InstanceID, a.PublicIPMode, a.EIPAllocationID, bandwidth); err != nil {
		s.Store.ActionMu.Unlock()
		s.error(w, http.StatusBadRequest, "调整带宽失败: "+err.Error())
		return
	}
	_ = s.Store.UpdateNetwork(id, map[string]any{"internet_max_bandwidth_out": bandwidth})
	_ = worker.ClearThrottleRecord(s.Store, id)
	s.Store.AddLog("info", fmt.Sprintf("已调整实例公网带宽峰值: %s -> %d Mbps", a.InstanceID, bandwidth))
	s.Store.ActionMu.Unlock()
	s.json(w, http.StatusOK, map[string]any{"success": true, "bandwidth": bandwidth})
}

func (s *Server) restoreThrottledBandwidth(w http.ResponseWriter, data map[string]any) {
	if s.Store.GetSetting("dry_run", "0") == "1" {
		s.error(w, http.StatusConflict, "当前处于模拟演练模式 (Dry-Run)，已禁止恢复实例带宽")
		return
	}
	id := int64(number(data["accountId"], 0))
	a, err := s.Store.Account(id, false)
	if err != nil {
		s.error(w, http.StatusNotFound, "实例不存在")
		return
	}
	if s.isOperationLocked(*a) {
		s.error(w, http.StatusConflict, "实例当前处于缺失、释放或换 IP 锁定状态，暂不支持恢复带宽")
		return
	}
	client := s.clientForAccount(*a)
	if client == nil {
		s.cloudUnavailable(w)
		return
	}
	origBw, err := worker.RestoreThrottledBandwidth(rctx(), s.Store, client, a)
	if err != nil {
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "bandwidth": origBw, "message": fmt.Sprintf("已恢复原公网带宽 %d Mbps", origBw)})
}

func (s *Server) getVncURL(w http.ResponseWriter, data map[string]any) {
	id := int64(number(data["accountId"], 0))
	a, err := s.Store.Account(id, false)
	if err != nil {
		s.error(w, http.StatusNotFound, "实例不存在")
		return
	}
	client := s.clientForAccount(*a)
	if client == nil {
		s.cloudUnavailable(w)
		return
	}
	adv, ok := client.(cloud.AdvancedInstanceClient)
	if !ok {
		s.error(w, http.StatusServiceUnavailable, "当前云客户端不支持 Web VNC")
		return
	}
	vncURL, err := adv.DescribeInstanceVncURL(rctx(), a.RegionID, a.InstanceID)
	if err != nil {
		s.error(w, http.StatusBadRequest, "获取 VNC 连接地址失败: "+err.Error())
		return
	}
	if vncURL != "" {
		parsedVNC, parseErr := url.Parse(strings.TrimSpace(vncURL))
		if parseErr != nil || parsedVNC.Scheme != "https" || !strings.EqualFold(parsedVNC.Hostname(), "g.alicdn.com") {
			s.error(w, http.StatusBadGateway, "云端返回的 VNC 地址不受信任")
			return
		}
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "url": vncURL})
}

func (s *Server) recoverSoftBreaker(w http.ResponseWriter, data map[string]any) {
	if s.Store.GetSetting("dry_run", "0") == "1" {
		s.error(w, http.StatusConflict, "当前处于模拟演练模式 (Dry-Run)，已禁止解除软熔断")
		return
	}
	id := int64(number(data["accountId"], 0))
	s.Store.ActionMu.Lock()
	a, err := s.Store.Account(id, false)
	if err != nil {
		s.Store.ActionMu.Unlock()
		s.error(w, http.StatusNotFound, "实例不存在")
		return
	}
	if s.isOperationLocked(*a) {
		s.Store.ActionMu.Unlock()
		s.error(w, http.StatusConflict, "实例当前处于缺失、释放或换 IP 锁定状态，暂不支持解除软熔断")
		return
	}
	if a.SoftBreakerState == "" {
		s.Store.ActionMu.Unlock()
		s.json(w, http.StatusOK, map[string]any{"success": true, "message": "当前实例未处于软熔断状态"})
		return
	}
	client := s.clientForAccount(*a)
	if client == nil {
		s.Store.ActionMu.Unlock()
		s.cloudUnavailable(w)
		return
	}
	if err := worker.RecoverSoftBreaker(rctx(), s.Store, client, a); err != nil {
		s.Store.ActionMu.Unlock()
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}
	s.Store.ActionMu.Unlock()
	s.json(w, http.StatusOK, map[string]any{"success": true, "message": "已解除软熔断并恢复网络"})
}

// --- Spot Templates ---

func (s *Server) getSpotTemplates(w http.ResponseWriter) {
	list, err := s.Store.ListSpotTemplates()
	if err != nil {
		s.error(w, http.StatusInternalServerError, "读取抢占式重建模板失败")
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "data": list})
}

func (s *Server) saveSpotTemplate(w http.ResponseWriter, data map[string]any) {
	payload := make(map[string]any, len(data))
	for k, v := range data {
		payload[k] = v
	}
	var rawFallbackStr string
	if rawFB, ok := payload["fallbackInstanceTypes"].(string); ok {
		rawFallbackStr = strings.TrimSpace(rawFB)
		delete(payload, "fallbackInstanceTypes")
	}
	raw, _ := json.Marshal(payload)
	var tpl app.SpotTemplate
	if err := json.Unmarshal(raw, &tpl); err != nil {
		s.error(w, http.StatusBadRequest, "模板参数无效")
		return
	}
	if rawFallbackStr != "" {
		tpl.FallbackInstanceTypes = []string{rawFallbackStr}
	}
	spotStrategy, err := store.NormalizeSpotStrategy(tpl.SpotStrategy)
	if err != nil {
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}
	tpl.SpotStrategy = spotStrategy
	if tpl.SpotDuration < 0 || tpl.SpotDuration > 1 || (tpl.SpotStrategy == "SpotWithPriceLimit" && !(tpl.SpotPriceLimit > 0 && !math.IsInf(tpl.SpotPriceLimit, 0))) {
		s.error(w, http.StatusBadRequest, "请检查出价和保护期")
		return
	}
	if tpl.AccountID > 0 {
		if acc, err := s.Store.Account(tpl.AccountID, false); err == nil && acc != nil {
			if tpl.GroupKey == "" {
				tpl.GroupKey = acc.GroupKey
			}
			if tpl.RegionID == "" {
				tpl.RegionID = acc.RegionID
			}
			if tpl.InstanceID == "" {
				tpl.InstanceID = acc.InstanceID
			}
			if tpl.InstanceType == "" {
				tpl.InstanceType = acc.InstanceType
			}
			if tpl.InstanceName == "" {
				tpl.InstanceName = acc.InstanceName
			}
			if tpl.VPCID == "" {
				tpl.VPCID = acc.VPCID
			}
			if tpl.VSwitchID == "" {
				tpl.VSwitchID = acc.VSwitchID
			}
			if tpl.SecurityGroupID == "" {
				tpl.SecurityGroupID = acc.SecurityGroupID
			}
			if tpl.ZoneID == "" {
				tpl.ZoneID = acc.ZoneID
			}
			if tpl.EIPAllocationID == "" {
				tpl.EIPAllocationID = acc.EIPAllocationID
			}
			if tpl.PublicIPMode == "" {
				tpl.PublicIPMode = acc.PublicIPMode
			}
			if tpl.Bandwidth <= 0 {
				tpl.Bandwidth = acc.InternetBandwidth
			}
		}
	}
	if tpl.GroupKey == "" || tpl.RegionID == "" || tpl.InstanceType == "" {
		s.error(w, http.StatusBadRequest, "账号组、区域和实例规格不能为空")
		return
	}
	if !app.ValidRegionID(tpl.RegionID) {
		s.error(w, http.StatusBadRequest, "地域 ID 格式无效")
		return
	}
	if pass := stringValue(data["loginPassword"]); pass != "" && pass != "********" {
		tpl.LoginPassword = pass
	}
	saved, err := s.Store.SaveSpotTemplate(tpl)
	if err != nil {
		s.error(w, http.StatusInternalServerError, "保存抢占式模板失败: "+err.Error())
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "data": saved})
}

func (s *Server) deleteSpotTemplate(w http.ResponseWriter, data map[string]any) {
	id := int64(number(data["id"], 0))
	if err := s.Store.DeleteSpotTemplate(id); err != nil {
		s.error(w, http.StatusInternalServerError, "删除抢占式模板失败")
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true})
}

func (s *Server) triggerSpotRebuild(w http.ResponseWriter, data map[string]any) {
	if s.Store.GetSetting("dry_run", "0") == "1" {
		s.error(w, http.StatusConflict, "当前处于模拟演练模式 (Dry-Run)，已禁止触发抢占式实例重建")
		return
	}
	id := int64(number(data["id"], 0))
	tpl, err := s.Store.GetSpotTemplate(id)
	if err != nil || tpl == nil {
		s.error(w, http.StatusNotFound, "抢占式模板不存在")
		return
	}
	if tpl.AccountID > 0 {
		if acc, aErr := s.Store.Account(tpl.AccountID, false); aErr == nil && acc != nil && s.isOperationLocked(*acc) {
			s.error(w, http.StatusConflict, "关联实例处于缺失待确认、释放或换 IP 锁定状态，暂不支持触发重建")
			return
		}
	}
	jobID := fmt.Sprintf("spot-manual-%d-%d", id, time.Now().UnixNano())
	if err := s.Store.EnqueueJob(jobID, "rebuild_spot", strconv.FormatInt(id, 10), map[string]any{"templateId": id, "reason": "手动触发抢占式重建", "manual": true}); err != nil {
		s.error(w, http.StatusConflict, "重建任务已存在或入队失败: "+err.Error())
		return
	}
	s.json(w, http.StatusAccepted, map[string]any{"success": true, "jobId": jobID, "message": "已加入后台重建队列"})
}

// --- Rotation / Orchestration Groups ---

func (s *Server) getRotationGroups(w http.ResponseWriter) {
	list, err := s.Store.ListRotationGroups()
	if err != nil {
		s.error(w, http.StatusInternalServerError, "读取编排组失败")
		return
	}
	s.enrichRotationGroups(list)
	plans := map[int64]string{}
	for _, v := range list {
		plans[v.ID] = s.Store.GetSetting(fmt.Sprint("plan_", v.ID), "")
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "data": list, "plans": plans})
}

func (s *Server) enrichRotationGroups(list []app.RotationGroup) {
	if len(list) == 0 {
		return
	}
	now := time.Now()
	curMonth := app.BillingNow(now).Format("2006-01")
	groups, _ := s.Store.LoadGroups()
	accounts, _ := s.Store.LoadAccounts(false)
	probes, _ := s.Store.ListProbes()

	accMap := make(map[int64]app.Account, len(accounts))
	for _, a := range accounts {
		accMap[a.ID] = a
	}
	groupByKey := make(map[string]app.AccountGroup, len(groups))
	for _, g := range groups {
		groupByKey[g.GroupKey] = g
	}
	probeByAcc := make(map[int64]app.TrafficProbe, len(probes))
	for _, p := range probes {
		probeByAcc[p.AccountID] = p
	}

	// Warm cold CDT caches for account pools referenced by rotation members (bounded timeout, deduplicated by PoolID).
	cdtTTL := max(5*time.Minute, min(30*time.Minute, time.Duration(s.Store.Interval()+60)*time.Second))
	warmed := map[string]bool{}
	for _, rg := range list {
		for _, m := range rg.Members {
			a, ok := accMap[m.AccountID]
			if !ok || s.Store.Fixed(a.ID) {
				continue
			}
			g, hasGroup := groupByKey[a.GroupKey]
			if !hasGroup {
				continue
			}
			scope := g.PoolID()
			if scope == "" || warmed[scope] {
				continue
			}
			warmed[scope] = true
			if _, ok := s.Store.GetSharedBillingCache(scope, "cdt_traffic", curMonth, cdtTTL); ok {
				continue
			}
			cli := s.clientForAccount(app.Account{
				AccessKeyID:     g.AccessKeyID,
				AccessKeySecret: g.AccessKeySecret,
				RegionID:        g.RegionID,
				SiteType:        g.SiteType,
			})
			if cli == nil {
				continue
			}
			cctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			traffic, err := cli.GetTraffic(cctx, g.RegionID)
			cancel()
			if err == nil && traffic >= 0 && !math.IsNaN(traffic) && !math.IsInf(traffic, 0) {
				_ = s.Store.SetSharedBillingCache(scope, "cdt_traffic", curMonth, map[string]any{"traffic": traffic})
				_ = s.Store.SetBillingCache(a.ID, "cdt_traffic", curMonth, map[string]any{"traffic": traffic})
			}
		}
	}

	poolList := s.pools(groups, accounts, probeByAcc, now)
	poolByGroupKey := make(map[string]*quotaPool, len(groups))
	for _, p := range poolList {
		for _, key := range p.Members {
			poolByGroupKey[key] = p
		}
	}
	poolInstCount := map[*quotaPool]int{}
	for _, a := range accounts {
		if a.CloudPresence == "missing" || a.InstanceID == "" || s.Store.Fixed(a.ID) {
			continue
		}
		if p := poolByGroupKey[a.GroupKey]; p != nil {
			poolInstCount[p]++
		}
	}

	for gi := range list {
		for mi := range list[gi].Members {
			m := &list[gi].Members[mi]
			a, ok := accMap[m.AccountID]
			if !ok {
				continue
			}
			m.CustomName = a.CustomName
			m.ColorTag = a.ColorTag
			m.CustomTags = app.SplitTags(a.CustomTags)
			if g, hasG := groupByKey[a.GroupKey]; hasG {
				m.AccountColor = g.ColorTag
				if g.Remark != "" {
					m.Remark = g.Remark
				}
			}
			acctCycle := app.BillingCycleKey(now, a.TrafficResetDay)
			instUsed := a.TrafficUsed
			if p, hasP := probeByAcc[a.ID]; hasP && p.Enabled && p.Online && p.BillingMonth == acctCycle && p.LastReportAt > 0 && now.Unix()-p.LastReportAt <= 300 && app.BillingCycleKey(time.Unix(p.LastReportAt, 0), a.TrafficResetDay) == acctCycle {
				apiAvail := a.TrafficAPIStatus == "ok" && (a.TrafficBillingMonth == acctCycle || a.TrafficBillingMonth == "")
				if worker.ProbeGuardValid(p.EffectiveGB, a.TrafficUsed, s.Store.PoolLimit(a), apiAvail) && p.EffectiveGB > instUsed {
					instUsed = p.EffectiveGB
				}
			}
			m.InstanceTrafficUsed = instUsed

			if qp := poolByGroupKey[a.GroupKey]; qp != nil && !s.Store.Fixed(a.ID) {
				m.PoolTrafficMax = qp.Max
				m.PoolTrafficUsed = qp.Used
				m.PoolRemaining = qp.Remaining
				m.PoolAvailable = qp.Available
				m.PoolShared = len(qp.Members) > 1 || poolInstCount[qp] > 1
				if qp.Available {
					m.TrafficUsed = qp.Used
				}
				if qp.Max > 0 {
					m.MaxTraffic = qp.Max
				}
				continue
			}

			limit := s.Store.PoolLimit(a)
			if limit <= 0 {
				limit = a.MaxTraffic
			}
			used := instUsed
			avail := a.TrafficAPIStatus == "ok" || a.TrafficAPIStatus == "fallback_cdt" || instUsed > 0
			if !s.Store.Fixed(a.ID) {
				if scope := s.Store.PoolKeyForAccount(a); scope != "" {
					if c, ok := s.Store.GetSharedBillingCache(scope, "cdt_traffic", curMonth, cdtTTL); ok {
						cdt := numberFloat(c["traffic"])
						if cdt > used {
							used = cdt
						}
						avail = true
					}
				}
			}
			m.PoolTrafficMax = limit
			m.PoolTrafficUsed = used
			m.PoolRemaining = max(0, limit-used)
			m.PoolAvailable = avail && limit > 0
			m.TrafficUsed = used
			m.MaxTraffic = limit
		}
	}
	s.enrichRotationGroupBudgetsAndPools(list, accMap, groupByKey, poolByGroupKey, now)

	usdRate := numberFloat(s.Store.GetSetting("usd_rate", "6.7088"))
	if usdRate < 1 || usdRate > 20 {
		usdRate = 7.0
	}
	for gi := range list {
		rg := &list[gi]
		if rg.Mode != "composite" {
			continue
		}
		if rg.ActiveAccountID > 0 {
			rg.DutyElapsedHours = worker.GetRotationDutyElapsedHours(s.Store, *rg, now)
		}
		hasTraffic := rg.Plan.TriggerTrafficGB > 0
		hasBudget := rg.Plan.TriggerBudgetLimit > 0
		logic := strings.ToLower(strings.TrimSpace(rg.Plan.TriggerLogic))
		if logic != "and" {
			logic = "or"
		}
		targetCurr := strings.ToUpper(strings.TrimSpace(rg.Plan.BudgetCurrency))
		if targetCurr != "USD" && targetCurr != "CNY" && rg.PoolSummary != nil && rg.PoolSummary.BudgetCurrency != "" {
			targetCurr = rg.PoolSummary.BudgetCurrency
		}
		for mi := range rg.Members {
			m := &rg.Members[mi]
			m.TrafficReached = hasTraffic && m.PoolAvailable && m.PoolTrafficUsed >= rg.Plan.TriggerTrafficGB
			if hasBudget && !m.BudgetReached {
				if m.BudgetExhausted {
					m.BudgetReached = true
				} else if m.CostAvailable {
					eff := worker.ConvertCurrency(m.AccountEffective, m.CostCurrency, targetCurr, usdRate)
					m.BudgetReached = eff >= rg.Plan.TriggerBudgetLimit
				}
			}
			if !hasTraffic && !hasBudget {
				m.CompositeExhausted = false
			} else if logic == "and" {
				m.CompositeExhausted = (!hasTraffic || m.TrafficReached) && (!hasBudget || m.BudgetReached)
			} else {
				m.CompositeExhausted = (hasTraffic && m.TrafficReached) || (hasBudget && m.BudgetReached)
			}
		}
	}
}

func (s *Server) saveRotationGroup(w http.ResponseWriter, data map[string]any) {
	raw, _ := json.Marshal(data)
	var group app.RotationGroup
	if err := json.Unmarshal(raw, &group); err != nil {
		s.error(w, http.StatusBadRequest, "编排组参数无效")
		return
	}
	saved, err := s.Store.SaveRotationGroup(group)
	if err != nil {
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "data": saved})
}

func (s *Server) deleteRotationGroup(w http.ResponseWriter, data map[string]any) {
	id := int64(number(data["id"], 0))
	if err := s.Store.DeleteRotationGroup(id); err != nil {
		s.error(w, http.StatusInternalServerError, "删除编排组失败")
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true})
}

func (s *Server) switchRotationGroup(w http.ResponseWriter, data map[string]any) {
	id := int64(number(data["id"], 0))
	note, err := s.helperWorker().SwitchRotationNow(rctx(), id)
	if err != nil {
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "message": note})
}

// --- API Keys ---

func (s *Server) getAPIKeys(w http.ResponseWriter) {
	keys, err := s.Store.ListAPIKeys()
	if err != nil {
		s.error(w, http.StatusInternalServerError, "读取 API 密钥失败")
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "data": keys})
}

func (s *Server) createAPIKey(w http.ResponseWriter, data map[string]any) {
	rawKey, rec, err := s.Store.CreateAPIKey(stringValue(data["name"]), stringValue(data["scopes"]))
	if err != nil {
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "key": rawKey, "data": rec})
}

func (s *Server) revokeAPIKey(w http.ResponseWriter, data map[string]any) {
	id := int64(number(data["id"], 0))
	if err := s.Store.RevokeAPIKey(id); err != nil {
		s.error(w, http.StatusInternalServerError, "吊销 API 密钥失败")
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true})
}

// --- Multi-device Sessions ---

func (s *Server) getSessions(w http.ResponseWriter, r *http.Request) {
	currentID := cookieID(r)
	list, err := s.Store.ListSessions(currentID)
	if err != nil {
		s.error(w, http.StatusInternalServerError, "读取登录会话失败")
		return
	}
	// Never expose raw session tokens in the response.
	out := make([]map[string]any, 0, len(list))
	for _, item := range list {
		out = append(out, map[string]any{
			"idPrefix":  item.IDPrefix,
			"ip":        item.IP,
			"userAgent": item.UserAgent,
			"createdAt": item.CreatedAt,
			"expiresAt": item.ExpiresAt,
			"current":   item.Current,
		})
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "data": out})
}

func (s *Server) revokeSession(w http.ResponseWriter, r *http.Request, data map[string]any) {
	prefix := stringValue(data["idPrefix"])
	currentID := cookieID(r)
	list, err := s.Store.ListSessions(currentID)
	if err != nil {
		s.error(w, http.StatusInternalServerError, "读取登录会话失败")
		return
	}
	for _, item := range list {
		if item.IDPrefix == prefix {
			if item.Current {
				s.error(w, http.StatusBadRequest, "不能在此处注销当前会话，请使用退出登录")
				return
			}
			s.Store.DeleteSession(item.ID)
			s.json(w, http.StatusOK, map[string]any{"success": true})
			return
		}
	}
	s.error(w, http.StatusNotFound, "会话不存在")
}

func (s *Server) revokeOtherSessions(w http.ResponseWriter, r *http.Request) {
	currentID := cookieID(r)
	if err := s.Store.DeleteOtherSessions(currentID); err != nil {
		s.error(w, http.StatusInternalServerError, "注销其他设备失败")
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true})
}

// --- Overview Charts ---

type overviewEvent struct {
	Kind string `json:"kind"`
	At   int64  `json:"at"`
	Time string `json:"time"`
}

func appendOverviewEvent(events []overviewEvent, kind string, ts int64, now time.Time) []overviewEvent {
	if ts <= 0 || ts > now.Unix() || now.Unix()-ts > 30*86400 {
		return events
	}
	return append(events, overviewEvent{kind, ts, app.BillingNow(time.Unix(ts, 0)).Format("2006-01-02 15:04")})
}

func (s *Server) overviewCharts(w http.ResponseWriter, filter ...string) {
	accounts, _ := s.Store.LoadAccounts(false)
	groups, _ := s.Store.LoadGroups()
	probes, _ := s.Store.ListProbes()
	probeByAcc := map[int64]app.TrafficProbe{}
	for _, p := range probes {
		probeByAcc[p.AccountID] = p
	}

	var selected string
	if len(filter) > 0 && filter[0] != "" {
		for _, g := range groups {
			if g.GroupKey == filter[0] {
				selected = g.PoolID()
				break
			}
		}
	}
	scopes := map[string]string{}
	for _, g := range groups {
		scopes[g.GroupKey] = g.PoolID()
	}
	hourlyAgg := map[string]float64{}
	dailyAgg := map[string]float64{}
	for _, a := range accounts {
		if (selected != "" && scopes[a.GroupKey] != selected) || a.TrafficAPIStatus == "fallback_cdt" {
			continue
		}
		hist, err := s.Store.AccountHistory(a.ID)
		if err != nil {
			continue
		}
		if h, ok := hist["history_24h"].([]map[string]any); ok {
			for _, pt := range h {
				key := stringValue(pt["full_time"])
				if key != "" {
					hourlyAgg[key] += numberFloat(pt["value"])
				}
			}
		}
		if d, ok := hist["history_30d"].([]map[string]any); ok {
			for _, pt := range d {
				key := stringValue(pt["date"])
				if key != "" {
					dailyAgg[key] += numberFloat(pt["value"])
				}
			}
		}
	}
	hourlyKeys := make([]string, 0, len(hourlyAgg))
	for k := range hourlyAgg {
		hourlyKeys = append(hourlyKeys, k)
	}
	sort.Strings(hourlyKeys)
	hourlySeries := make([]map[string]any, 0, len(hourlyKeys))
	for _, k := range hourlyKeys {
		label := k
		if len(label) >= 16 {
			label = label[11:16]
		}
		hourlySeries = append(hourlySeries, map[string]any{"time": label, "full_time": k, "value": hourlyAgg[k]})
	}

	dailyKeys := make([]string, 0, len(dailyAgg))
	for k := range dailyAgg {
		dailyKeys = append(dailyKeys, k)
	}
	sort.Strings(dailyKeys)
	dailySeries := make([]map[string]any, 0, len(dailyKeys))
	for _, k := range dailyKeys {
		dailySeries = append(dailySeries, map[string]any{"date": k, "value": dailyAgg[k]})
	}

	now := time.Now()
	accountBars := s.pools(groups, accounts, probeByAcc, now)
	// Only emit categories and timestamps. Raw log text can include names,
	// addresses and account identifiers and must never reach the wallboard.
	events := []overviewEvent{}
	ids := map[int64]bool{}
	for _, a := range accounts {
		if a.InstanceID == "" || a.CloudPresence == "missing" || selected != "" && scopes[a.GroupKey] != selected {
			continue
		}
		ids[a.ID] = true
		if rec := worker.ReadThrottleRecord(s.Store, a.ID); rec != nil {
			events = appendOverviewEvent(events, "限速", rec.At, now)
		}
		if stop, err := s.Store.TrafficStop(a, now); err == nil {
			events = appendOverviewEvent(events, "流量停机请求", stop.RequestedAt, now)
		}
	}
	rotations, _ := s.Store.ListRotationGroups()
	for _, group := range rotations {
		if ids[group.ActiveAccountID] {
			events = appendOverviewEvent(events, "换班", group.LastSwitchAt, now)
		}
	}
	sort.SliceStable(events, func(i, j int) bool { return events[i].At > events[j].At })
	if len(events) > 24 {
		events = events[:24]
	}
	s.json(w, http.StatusOK, map[string]any{
		"success":      true,
		"history_24h":  hourlySeries,
		"history_30d":  dailySeries,
		"account_bars": accountBars, "events": events,
	})
}

// --- Scoped v1 REST API (for Scriptable / Android / iOS widgets & automation) ---

func (s *Server) handleV1API(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/v1")
	ip := s.remoteIP(r)
	if s.countRate("token_fail:"+ip, time.Minute) >= 20 {
		s.error(w, http.StatusTooManyRequests, "API 密钥验证失败次数过多，请稍后再试")
		return
	}
	token := bearerOrHeaderToken(r)
	switch {
	case path == "/widget/summary" && r.Method == http.MethodGet:
		if _, ok := s.Store.VerifyAPIKey(token, "widget"); !ok {
			if s.recordRate("token_fail:"+ip, time.Minute) > 20 {
				s.error(w, http.StatusTooManyRequests, "API 密钥验证失败次数过多，请稍后再试")
				return
			}
			s.error(w, 401, "需要脱敏只读密钥")
			return
		}
		s.widget(w)
	case path == "/summary" && r.Method == http.MethodGet:
		if _, ok := s.Store.VerifyAPIKey(token, "read"); !ok {
			if s.recordRate("token_fail:"+ip, time.Minute) > 20 {
				s.error(w, http.StatusTooManyRequests, "API 密钥验证失败次数过多，请稍后再试")
				return
			}
			s.error(w, http.StatusUnauthorized, "API Key 无效或权限不足")
			return
		}
		s.handleV1Summary(w)
	case path == "/instances" && r.Method == http.MethodGet:
		if _, ok := s.Store.VerifyAPIKey(token, "read"); !ok {
			if s.recordRate("token_fail:"+ip, time.Minute) > 20 {
				s.error(w, http.StatusTooManyRequests, "API 密钥验证失败次数过多，请稍后再试")
				return
			}
			s.error(w, http.StatusUnauthorized, "API Key 无效或权限不足")
			return
		}
		s.writeStatus(w, true)
	case strings.HasPrefix(path, "/instances/") && strings.HasSuffix(path, "/action") && r.Method == http.MethodPost:
		rec, validKey := s.Store.VerifyAPIKey(token, "")
		if !validKey {
			if s.recordRate("token_fail:"+ip, time.Minute) > 20 {
				s.error(w, http.StatusTooManyRequests, "API 密钥验证失败次数过多，请稍后再试")
				return
			}
			s.error(w, http.StatusUnauthorized, "API Key 无效或缺失")
			return
		}
		hasControl := false
		for _, part := range strings.Split(strings.ToLower(rec.Scopes), ",") {
			if strings.TrimSpace(part) == "control" {
				hasControl = true
				break
			}
		}
		if !hasControl {
			s.error(w, http.StatusForbidden, "需要 control 权限的 API Key")
			return
		}
		rawID := strings.TrimSuffix(strings.TrimPrefix(path, "/instances/"), "/action")
		id, err := strconv.ParseInt(rawID, 10, 64)
		if err != nil || id <= 0 {
			s.error(w, http.StatusBadRequest, "实例 ID 无效")
			return
		}
		data, err := readJSON(r)
		if err != nil {
			s.error(w, http.StatusBadRequest, err.Error())
			return
		}
		data["accountId"] = id
		if stringValue(data["action"]) == "reboot" {
			s.rebootInstance(w, data)
			return
		}
		s.control(w, data)
	default:
		http.NotFound(w, r)
	}
}

// Older volumes can use AccessKeyId|region as the group key. Keep the
// same join key on both v1 endpoints without publishing that identifier.
func externalGroupKey(key string) string {
	if strings.Contains(key, "|") {
		return store.Fingerprint(key)
	}
	return key
}

func (s *Server) handleV1Summary(w http.ResponseWriter) {
	accounts, _ := s.Store.LoadAccounts(false)
	groups, _ := s.Store.LoadGroups()
	probes, _ := s.Store.ListProbes()
	probeByAcc := map[int64]app.TrafficProbe{}
	onlineProbes := 0
	for _, p := range probes {
		probeByAcc[p.AccountID] = p
		if p.Online {
			onlineProbes++
		}
	}
	running, stopped := 0, 0
	for _, a := range accounts {
		switch a.InstanceStatus {
		case "Running":
			running++
		case "Stopped":
			stopped++
		}
	}
	cycle := app.BillingNow(time.Now()).Format("2006-01")
	accountSummaries := make([]map[string]any, 0, len(groups))
	for _, p := range s.pools(groups, accounts, probeByAcc, time.Now()) {
		var g app.AccountGroup
		for _, group := range groups {
			if group.GroupKey == p.GroupKey {
				g = group
				break
			}
		}
		used, cdt, cms, probeGB := p.Used, p.CDT, p.CMS, p.Probe
		var balance, monthlyCost any
		currency := map[bool]string{true: "USD", false: "CNY"}[app.NormalizeSiteType(g.SiteType) == "international"]
		bssScope := app.BillingScopeKey(g.AccessKeyID, g.SiteType)
		if cached, ok := s.Store.GetSharedBillingCache(bssScope, "balance", "", 24*time.Hour); ok {
			balance = cached["balance"]
			if c := stringValue(cached["currency"]); c != "" {
				currency = c
			}
		}
		if cached, ok := s.Store.GetSharedBillingCache(bssScope, "bill_overview", cycle, 24*time.Hour); ok {
			monthlyCost = cached["monthly_cost"]
		}
		for idx, key := range p.Members {
			p.Members[idx] = externalGroupKey(key)
		}
		accountSummaries = append(accountSummaries, map[string]any{
			"name":   p.Name,
			"region": p.Region, "members": p.Members, "available": p.Available, "today": p.Today, "yesterday": p.Yesterday, "daily_budget": p.DailyBudget,
			"used_gb":      used,
			"cdt_gb":       cdt,
			"cms_gb":       cms,
			"probe_gb":     probeGB,
			"quota_gb":     p.Max,
			"percent":      p.Percent,
			"balance":      balance,
			"monthly_cost": monthlyCost,
			"currency":     currency,
		})
	}
	s.json(w, http.StatusOK, map[string]any{
		"ok":             true,
		"app_name":       s.Store.GetSetting("app_name", "ECS 控制台"),
		"billing_month":  cycle,
		"instance_total": len(accounts),
		"running":        running,
		"stopped":        stopped,
		"online_probes":  onlineProbes,
		"last_run":       s.Store.LastRun(),
		"accounts":       accountSummaries,
	})
}

func cdtScopeKey(accessKeyID, region string) string {
	return app.PoolKey(accessKeyID, region)
}

func (s *Server) clientForAccount(a app.Account) cloud.Client {
	if s.CloudFactory != nil {
		return s.CloudFactory(a)
	}
	return s.Cloud
}
