package server

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/notify"
	"github.com/clawpai/CDT-ecs/internal/worker"
)

func (s *Server) refreshBilling(w http.ResponseWriter, r *http.Request, data map[string]any) {
	groupKey := strings.TrimSpace(stringValue(data["groupKey"]))
	if groupKey == "" {
		groupKey = strings.TrimSpace(stringValue(data["group_key"]))
	}
	count, err := s.helperWorker().RefreshGroupBillingNow(r.Context(), groupKey)
	if err != nil {
		s.error(w, http.StatusBadRequest, "刷新账单失败: "+err.Error())
		return
	}
	s.json(w, http.StatusOK, map[string]any{
		"success": true,
		"count":   count,
		"message": fmt.Sprintf("已刷新 %d 个阿里云账号的实时账单与余额", count),
	})
}

func (s *Server) budgetRotationGroup(w http.ResponseWriter, data map[string]any) {
	id := int64(number(data["id"], 0))
	note, err := s.helperWorker().EvaluateBudgetRotationNow(rctx(), id)
	if err != nil {
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "message": note})
}

func (s *Server) probeRotationHealth(w http.ResponseWriter, r *http.Request, data map[string]any) {
	id := int64(number(data["id"], 0))
	if id <= 0 {
		s.error(w, http.StatusBadRequest, "请选择编排组")
		return
	}
	st, err := s.helperWorker().ProbeRotationHealthNow(r.Context(), id)
	if err != nil {
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "data": st})
}

// testDNSConnection validates DNS credentials & root zone access (F3) without mutating records.
func (s *Server) testDNSConnection(w http.ResponseWriter, r *http.Request, data map[string]any) {
	settings := s.Store.Settings()
	provider := strings.ToLower(strings.TrimSpace(stringValue(data["provider"])))
	if provider == "" {
		provider = strings.ToLower(strings.TrimSpace(fallback(settings["ddns_provider"], "cloudflare")))
	}
	switch provider {
	case "cloudflare", "alidns", "dnspod", "huawei":
	default:
		s.error(w, http.StatusBadRequest, "不支持的 DNS 服务商: "+provider)
		return
	}
	domain := strings.TrimSpace(stringValue(data["domain"]))
	if domain == "" {
		domain = strings.TrimSpace(settings["ddns_domain"])
	}
	savedZoneID := strings.TrimSpace(settings["ddns_cf_zone_id"])
	zoneID := strings.TrimSpace(stringValue(data["zone_id"]))
	if zoneID == "" {
		zoneID = savedZoneID
	}
	savedAccessID := strings.TrimSpace(settings["ddns_id_"+provider])
	accessID := strings.TrimSpace(stringValue(data["id"]))
	if accessID == "" {
		accessID = savedAccessID
	}
	rawSecret := strings.TrimSpace(stringValue(data["secret"]))
	rawToken := strings.TrimSpace(stringValue(data["token"]))
	var secret string
	if provider == "cloudflare" {
		if rawToken != "" && rawToken != "********" {
			secret = rawToken
		} else if rawSecret != "" && rawSecret != "********" {
			secret = rawSecret
		} else {
			if rawZone := strings.TrimSpace(stringValue(data["zone_id"])); rawZone != "" && savedZoneID != "" && rawZone != savedZoneID {
				s.error(w, http.StatusBadRequest, "修改 Cloudflare Zone ID 时请重新填写 API Token")
				return
			}
			secret, _ = s.Store.OpenSecret(settings["ddns_cf_token"])
		}
	} else {
		if rawSecret != "" && rawSecret != "********" {
			secret = rawSecret
		} else {
			if rawID := strings.TrimSpace(stringValue(data["id"])); rawID != "" && savedAccessID != "" && rawID != savedAccessID {
				s.error(w, http.StatusBadRequest, "修改 DNS 账号 ID 时请重新填写对应的 Secret/Key")
				return
			}
			secret, _ = s.Store.OpenSecret(settings["ddns_secret_"+provider])
		}
	}
	testCtx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	msg, err := notify.TestDNSConnection(testCtx, provider, accessID, secret, zoneID, domain)
	if err != nil {
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "message": msg})
}

// rotationWizardPreflight inspects selected instances for the One-Click Rotation Wizard:
// ownership conflicts (never modifies existing groups), same-account billing overlap,
// Spot instances, mixed currencies, BSS permission readiness, and estimated monthly coverage.
func (s *Server) rotationWizardPreflight(w http.ResponseWriter, r *http.Request, data map[string]any) {
	memberIDs := parseInt64Slice(data["memberIds"])
	checkBSS := truthy(data["checkBss"])
	mode := strings.ToLower(strings.TrimSpace(stringValue(data["mode"])))
	planMap, _ := data["plan"].(map[string]any)
	pickFloat := func(key string) float64 {
		if data[key] != nil {
			return numberFloat(data[key])
		}
		if planMap != nil && planMap[key] != nil {
			return numberFloat(planMap[key])
		}
		return 0
	}
	pickStr := func(key string) string {
		if v := strings.TrimSpace(stringValue(data[key])); v != "" {
			return v
		}
		if planMap != nil {
			return strings.TrimSpace(stringValue(planMap[key]))
		}
		return ""
	}
	triggerLogic := strings.ToLower(pickStr("triggerLogic"))
	triggerTrafficGB := pickFloat("triggerTrafficGb")
	triggerDurationHours := pickFloat("triggerDurationHours")
	triggerBudgetLimit := pickFloat("triggerBudgetLimit")
	compositeExhaustedAction := strings.ToLower(pickStr("compositeExhaustedAction"))
	accounts, err := s.Store.LoadAccounts(false)
	if err != nil {
		s.error(w, http.StatusInternalServerError, "读取实例失败")
		return
	}
	groups, _ := s.Store.LoadGroups()
	rotGroups, _ := s.Store.ListRotationGroups()
	keepalives, _ := s.Store.ListKeepalives()
	owners := app.ComputeInstanceOwners(accounts, rotGroups, keepalives, s.Store.GetSetting("keep_alive", "0") == "1")

	accByID := map[int64]app.Account{}
	for _, a := range accounts {
		accByID[a.ID] = a
	}
	groupByKey := map[string]app.AccountGroup{}
	for _, g := range groups {
		groupByKey[g.GroupKey] = g
	}

	now := time.Now()
	cycle := app.BillingNow(now).Format("2006-01")
	selected := make([]app.Account, 0, len(memberIDs))
	seenSelected := map[int64]bool{}
	for _, id := range memberIDs {
		if seenSelected[id] {
			continue
		}
		if a, ok := accByID[id]; ok && a.InstanceID != "" && a.CloudPresence != "missing" && a.InstanceStatus != "Releasing" {
			seenSelected[id] = true
			selected = append(selected, a)
		}
	}

	warnings := make([]string, 0)
	billingIDCount := map[string]int{}
	currencies := map[string]bool{}
	spotCount := 0
	occupiedCount := 0
	keepaliveCount := 0
	nonStopCharging := 0
	bssChecks := make([]map[string]any, 0)
	checkedScopes := map[string]bool{}

	for _, a := range selected {
		owner := s.Store.Owner(a.AccessKeyID)
		bid := app.AccountBillingIdentity(owner, a.AccessKeyID, a.SiteType)
		billingIDCount[bid]++
		normSite := app.NormalizeSiteType(a.SiteType)
		if normSite == "china" {
			currencies["CNY"] = true
		} else {
			currencies["USD"] = true
		}
		if strings.HasPrefix(a.SpotStrategy, "Spot") {
			spotCount++
		} else if !strings.EqualFold(a.InstanceChargeType, "PrePaid") && a.PreferredStopMode != "StopCharging" && s.Store.GetSetting("shutdown_mode", "KeepCharging") != "StopCharging" {
			nonStopCharging++
		}
		if own, ok := owners[a.ID]; ok {
			if own.GroupID > 0 && own.GroupEnabled {
				occupiedCount++
			} else if own.Kind == "keepalive" {
				keepaliveCount++
			}
		}
		scopeKey := app.BillingScopeKey(a.AccessKeyID, a.SiteType)
		if checkBSS && !checkedScopes[scopeKey] {
			checkedScopes[scopeKey] = true
			g := groupByKey[a.GroupKey]
			label := fallback(g.Remark, fallback(a.Remark, a.AccessKeyID))
			item := map[string]any{"scope": scopeKey, "label": label, "siteType": normSite, "ok": false, "message": ""}
			cli := s.clientForAccount(a)
			if cli == nil {
				item["message"] = "云客户端未配置"
			} else {
				reqCtx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
				if sc, ok := cli.(cloud.BillOverviewSummaryClient); ok {
					sum, bErr := sc.GetBillOverviewSummary(reqCtx, a.SiteType, cycle)
					if bErr == nil && sum != nil {
						item["ok"] = true
						item["currency"] = sum.Currency
						item["monthlyCost"] = sum.PretaxAmount
						if normSite == "international" {
							item["roundDown"] = sum.RoundDownDiscount
						}
						item["outstanding"] = sum.OutstandingAmount
						item["message"] = fmt.Sprintf("月度概览可读 · 本月已出账 %.3f %s", sum.PretaxAmount, sum.Currency)
						payload := worker.BillingOverviewCachePayload(sum)
						_ = s.Store.SetSharedBillingCache(scopeKey, "bill_overview", cycle, payload)
						_ = s.Store.SetBillingCache(a.ID, "bill_overview", cycle, payload)
					} else if bErr != nil {
						item["message"] = "月度概览查询失败，请核对 " + cloud.BillOverviewAction + " 和账号站点。" + app.RedactLogMessage(bErr.Error())
					}
				} else if bc, ok := cli.(cloud.BillingClient); ok {
					total, cur, bErr := bc.GetBillOverview(reqCtx, a.SiteType, cycle)
					if bErr == nil {
						item["ok"] = true
						item["currency"] = cur
						item["monthlyCost"] = total
						item["message"] = fmt.Sprintf("月度概览可读 · 本月已出账 %.3f %s", total, cur)
					} else {
						item["message"] = bErr.Error()
					}
				}
				cancel()
			}
			bssChecks = append(bssChecks, item)
		}
	}

	sharedBillingAccounts := 0
	for _, c := range billingIDCount {
		if c > 1 {
			sharedBillingAccounts++
		}
	}
	if occupiedCount > 0 {
		warnings = append(warnings, fmt.Sprintf("所选实例中有 %d 台已在启用的老编排组中。为避免改动老配置，请取消勾选这些实例或先手动停用对应旧编排组。", occupiedCount))
	}
	if keepaliveCount > 0 {
		warnings = append(warnings, fmt.Sprintf("所选实例中有 %d 台已启用独立「单机保活」：若继续加入启用的新编排组，这些实例的单机保活将自动让位停用；如需保持原单机保活不变，请取消勾选。", keepaliveCount))
	}
	if sharedBillingAccounts > 0 {
		if mode == "composite" {
			warnings = append(warnings, fmt.Sprintf("检测到 %d 组所选实例归属于同一个阿里云主账号，它们共享同一份月账单与同区域 CDT 流量池；若复合条件包含流量或月费红线，建议选择不同阿里云账号的实例。", sharedBillingAccounts))
		} else {
			warnings = append(warnings, fmt.Sprintf("检测到 %d 组所选实例归属于同一个阿里云主账号，它们共享同一份月账单，预算接力无法在同账号内分摊月费，建议选择不同阿里云账号的实例。", sharedBillingAccounts))
		}
	}
	if mode == "composite" && triggerBudgetLimit > 0 && s.Store.GetSetting("enable_billing", "0") != "1" {
		warnings = append(warnings, "复合条件已开启月费红线，建议在创建时勾选“同步开启费用中心账单采集”以确保月费条件可实时评估。")
	}
	if spotCount > 0 {
		warnings = append(warnings, fmt.Sprintf("所选实例含 %d 台抢占式实例：阿里云不支持抢占式开启 StopCharging（节省停机），停机期间仍可能产生费用，请留意预算消耗。", spotCount))
	}
	if len(currencies) > 1 {
		warnings = append(warnings, "所选实例同时包含中国站 (CNY) 与国际站 (USD)，系统将按当前参考汇率统一折算对比，建议同站点分组以获得最精准的控费体验。")
	}
	if nonStopCharging > 0 {
		warnings = append(warnings, fmt.Sprintf("有 %d 台按量实例当前未设置 StopCharging（节省停机），可在下一步勾选“仅为本次选中实例启用省钱停机”。", nonStopCharging))
	}

	s.json(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"selectedCount":            len(selected),
			"uniqueBillingAccounts":    len(billingIDCount),
			"sharedBillingAccounts":    sharedBillingAccounts,
			"spotCount":                spotCount,
			"occupiedCount":            occupiedCount,
			"keepaliveCount":           keepaliveCount,
			"nonStopChargingCount":     nonStopCharging,
			"mixedCurrency":            len(currencies) > 1,
			"billingEnabled":           s.Store.GetSetting("enable_billing", "0") == "1",
			"ddnsReady":                s.ddnsReady(),
			"mode":                     mode,
			"requiresBilling":          mode == "budget" || (mode == "composite" && triggerBudgetLimit > 0),
			"triggerLogic":             triggerLogic,
			"triggerTrafficGb":         triggerTrafficGB,
			"triggerDurationHours":     triggerDurationHours,
			"triggerBudgetLimit":       triggerBudgetLimit,
			"compositeExhaustedAction": compositeExhaustedAction,
			"warnings":                 warnings,
			"bssChecks":                bssChecks,
		},
	})
}

func (s *Server) ddnsReady() bool {
	settings := s.Store.Settings()
	domain := strings.TrimSpace(settings["ddns_domain"])
	if domain == "" {
		return false
	}
	provider := strings.ToLower(strings.TrimSpace(fallback(settings["ddns_provider"], "cloudflare")))
	if provider == "cloudflare" {
		tok, _ := s.Store.OpenSecret(settings["ddns_cf_token"])
		return strings.TrimSpace(tok) != ""
	}
	sec, _ := s.Store.OpenSecret(settings["ddns_secret_"+provider])
	return strings.TrimSpace(settings["ddns_id_"+provider]) != "" && strings.TrimSpace(sec) != ""
}

// applyRotationWizard atomically creates a NEW rotation group from the 4-step wizard
// without modifying any existing rotation groups or unrelated instances.
func (s *Server) applyRotationWizard(w http.ResponseWriter, data map[string]any) {
	groupRaw, ok := data["group"].(map[string]any)
	if !ok {
		s.error(w, http.StatusBadRequest, "缺少编排组配置")
		return
	}
	raw, _ := json.Marshal(groupRaw)
	var group app.RotationGroup
	if err := json.Unmarshal(raw, &group); err != nil {
		s.error(w, http.StatusBadRequest, "编排组参数无效")
		return
	}
	// Wizard ALWAYS creates a new group — never overwrites an existing group!
	group.ID = 0
	if strings.EqualFold(strings.TrimSpace(group.Mode), "composite") {
		group.Mode = "composite"
		pickStr := func(cur, key string) string {
			if strings.TrimSpace(cur) != "" {
				return cur
			}
			if v := strings.TrimSpace(stringValue(groupRaw[key])); v != "" {
				return v
			}
			return strings.TrimSpace(stringValue(data[key]))
		}
		pickFloat := func(cur float64, key string) float64 {
			if cur != 0 {
				return cur
			}
			if groupRaw[key] != nil {
				return numberFloat(groupRaw[key])
			}
			if data[key] != nil {
				return numberFloat(data[key])
			}
			return 0
		}
		group.Plan.TriggerLogic = pickStr(group.Plan.TriggerLogic, "triggerLogic")
		group.Plan.TriggerTrafficGB = pickFloat(group.Plan.TriggerTrafficGB, "triggerTrafficGb")
		group.Plan.TriggerDurationHours = pickFloat(group.Plan.TriggerDurationHours, "triggerDurationHours")
		group.Plan.TriggerBudgetLimit = pickFloat(group.Plan.TriggerBudgetLimit, "triggerBudgetLimit")
		group.Plan.CompositeExhaustedAction = pickStr(group.Plan.CompositeExhaustedAction, "compositeExhaustedAction")
		for i := range group.Members {
			if strings.TrimSpace(group.Members[i].OffAction) == "" {
				group.Members[i].OffAction = "stop"
			}
		}
	}

	enableBilling := truthy(data["enableBilling"])
	applyStopCharging := truthy(data["applyStopCharging"])

	saved, err := s.Store.SaveRotationGroup(group)
	if err != nil {
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}

	notes := make([]string, 0)
	if enableBilling && s.Store.GetSetting("enable_billing", "0") != "1" {
		if err := s.Store.SetSetting("enable_billing", "1"); err == nil {
			notes = append(notes, "已同步开启费用中心账单采集")
		}
	}
	if applyStopCharging {
		updatedStop := 0
		for _, m := range saved.Members {
			if m.Disabled {
				continue
			}
			acc, aErr := s.Store.Account(m.AccountID, false)
			if aErr != nil || acc == nil || strings.HasPrefix(acc.SpotStrategy, "Spot") || strings.EqualFold(acc.InstanceChargeType, "PrePaid") {
				continue
			}
			if s.Store.SetPreferredStopMode(acc.ID, "StopCharging") == nil {
				updatedStop++
			}
		}
		if updatedStop > 0 {
			notes = append(notes, fmt.Sprintf("已为本次选中的 %d 台按量实例设置 StopCharging（节省停机）", updatedStop))
		}
	}
	s.Store.AddLog("info", fmt.Sprintf("已通过一键向导创建编排组 [%s]（模式：%s，成员 %d 台，未改动任何既有编排组）", saved.Name, app.OwnerLabel(saved.Mode), len(saved.Members)))
	s.json(w, http.StatusOK, map[string]any{
		"success": true,
		"data":    saved,
		"notes":   notes,
		"message": fmt.Sprintf("编排组「%s」创建成功", saved.Name),
	})
}

// batchInstanceAction executes bulk actions across selected instances (F5).
func (s *Server) batchInstanceAction(w http.ResponseWriter, r *http.Request, data map[string]any) {
	rawIDs := parseInt64Slice(data["ids"])
	ids := make([]int64, 0, len(rawIDs))
	seenID := map[int64]bool{}
	for _, id := range rawIDs {
		if id > 0 && !seenID[id] {
			seenID[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		s.error(w, http.StatusBadRequest, "请先勾选至少一台实例")
		return
	}
	if len(ids) > 100 {
		s.error(w, http.StatusBadRequest, "单次批量操作最多支持 100 台实例")
		return
	}
	op := strings.ToLower(strings.TrimSpace(stringValue(data["op"])))
	switch op {
	case "start", "stop", "reboot", "set_stop_mode", "set_maintenance", "modify_bandwidth":
	default:
		s.error(w, http.StatusBadRequest, "不支持的批量操作类型")
		return
	}
	reqBandwidth, validBW := parseStrictInt(data["bandwidth"])
	if op == "modify_bandwidth" && (!validBW || reqBandwidth < 1 || reqBandwidth > 500) {
		s.error(w, http.StatusBadRequest, "批量带宽峰值必须在 1 到 500 Mbps 之间")
		return
	}
	if (op == "start" || op == "stop" || op == "reboot" || op == "modify_bandwidth") && s.Store.GetSetting("dry_run", "0") == "1" {
		s.error(w, http.StatusConflict, "当前处于模拟演练模式 (Dry-Run)，已禁止批量实例启停、重启或调整带宽")
		return
	}

	stopMode := strings.TrimSpace(stringValue(data["preferredStopMode"]))
	reqShutdownMode := strings.TrimSpace(stringValue(data["shutdownMode"]))
	maintMinutes := number(data["minutes"], 0)
	shutdownMode := s.Store.GetSetting("shutdown_mode", "KeepCharging")
	if reqShutdownMode == "StopCharging" || reqShutdownMode == "KeepCharging" {
		shutdownMode = reqShutdownMode
	}
	forceStop := s.Store.GetSetting("force_stop", "0") == "1"

	results := make([]map[string]any, 0, len(ids))
	okCount, failCount := 0, 0
	for _, id := range ids {
		if r.Context().Err() != nil {
			break
		}
		var resultItem map[string]any
		var itemOK bool
		var startAcc *app.Account
		func() {
			s.Store.ActionMu.Lock()
			defer s.Store.ActionMu.Unlock()
			acc, err := s.Store.Account(id, false)
			if err != nil || acc == nil {
				resultItem = map[string]any{"id": id, "ok": false, "message": "实例不存在"}
				return
			}
			label := fallback(acc.InstanceName, acc.InstanceID)
			switch op {
			case "set_stop_mode":
				if err := s.Store.SetPreferredStopMode(acc.ID, stopMode); err != nil {
					resultItem = map[string]any{"id": id, "label": label, "ok": false, "message": err.Error()}
				} else {
					itemOK = true
					resultItem = map[string]any{"id": id, "label": label, "ok": true, "message": "已更新停机偏好"}
				}
			case "set_maintenance":
				var until int64
				switch maintMinutes {
				case -1:
					until = -1
				case 0:
					until = 0
				case 30, 120:
					until = time.Now().Unix() + int64(maintMinutes*60)
				case 1440:
					now := app.BillingNow(time.Now())
					until = time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location()).Unix()
				default:
					resultItem = map[string]any{"id": id, "label": label, "ok": false, "message": "无效接管时长"}
					return
				}
				if err := s.Store.SetSetting(fmt.Sprint("paused_", acc.ID), fmt.Sprint(until)); err != nil {
					resultItem = map[string]any{"id": id, "label": label, "ok": false, "message": err.Error()}
				} else {
					itemOK = true
					resultItem = map[string]any{"id": id, "label": label, "ok": true, "message": "已更新维护状态"}
				}
			default:
				if acc.CloudPresence == "missing" || acc.InstanceStatus == "Releasing" || s.Store.AccountHasCriticalEIPSwitch(acc.ID) {
					resultItem = map[string]any{"id": id, "label": label, "ok": false, "message": "实例处于缺失/释放/换IP状态，已跳过"}
					return
				}
				cli := s.clientForAccount(*acc)
				if cli == nil {
					resultItem = map[string]any{"id": id, "label": label, "ok": false, "message": "云客户端不可用"}
					return
				}
				var actErr error
				reqCtx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
				defer cancel()
				switch op {
				case "start":
					if acc.InstanceStatus != "Stopped" {
						actErr = fmt.Errorf("当前状态为 %s，跳过开机", acc.InstanceStatus)
					} else if actErr = cli.StartInstance(reqCtx, acc.RegionID, acc.InstanceID); actErr == nil {
						_ = s.Store.SetInstanceStatus(acc.ID, "Starting")
						_ = s.Store.SetAutoStartBlocked(acc.ID, false)
						_ = s.Store.SetScheduleStopActive(acc.ID, false)
						_ = s.Store.ClearTrafficStop(*acc)
						_ = s.Store.SetSetting(fmt.Sprintf("dns_verify_pending_%d", acc.ID), "1")
						_ = s.Store.SetSetting(fmt.Sprintf("quiet_window_%d", acc.ID), "")
						accCopy := *acc
						startAcc = &accCopy
					}
				case "stop":
					if acc.InstanceStatus != "Running" {
						actErr = fmt.Errorf("当前状态为 %s，跳过停机", acc.InstanceStatus)
					} else {
						targetAcc := *acc
						if reqShutdownMode == "KeepCharging" {
							targetAcc.PreferredStopMode = "KeepCharging"
						} else if reqShutdownMode == "StopCharging" && !strings.HasPrefix(targetAcc.SpotStrategy, "Spot") {
							targetAcc.PreferredStopMode = "StopCharging"
						}
						actualMode, sErr := worker.StopInstancePreferredPublic(reqCtx, s.Store, cli, &targetAcc, shutdownMode, forceStop)
						actErr = sErr
						if actErr == nil {
							_ = s.Store.SetInstanceStatus(acc.ID, "Stopping")
							_ = s.Store.SetAutoStartBlocked(acc.ID, true)
							_ = s.Store.SetScheduleStopActive(acc.ID, false)
							itemOK = true
							resultItem = map[string]any{"id": id, "label": label, "ok": true, "message": "已提交停机 (" + actualMode + ")"}
							return
						}
					}
				case "reboot":
					adv, ok := cli.(cloud.AdvancedInstanceClient)
					if !ok {
						actErr = fmt.Errorf("当前客户端不支持重启")
					} else if acc.InstanceStatus != "Running" {
						actErr = fmt.Errorf("当前状态为 %s，跳过重启", acc.InstanceStatus)
					} else if actErr = adv.RebootInstance(reqCtx, acc.RegionID, acc.InstanceID, false); actErr == nil {
						_ = s.Store.SetInstanceStatus(acc.ID, "Starting")
					}
				case "modify_bandwidth":
					adv, ok := cli.(cloud.AdvancedInstanceClient)
					if !ok {
						actErr = fmt.Errorf("当前客户端不支持调整带宽")
					} else if actErr = cloud.ValidateBandwidth(*acc, reqBandwidth, s.Store.Observation(acc.ID).Mode); actErr != nil {
						// Report each incompatible member individually.
					} else if actErr = adv.ModifyBandwidth(reqCtx, acc.RegionID, acc.InstanceID, acc.PublicIPMode, acc.EIPAllocationID, reqBandwidth); actErr == nil {
						_ = s.Store.UpdateNetwork(acc.ID, map[string]any{"internet_max_bandwidth_out": reqBandwidth})
						_ = worker.ClearThrottleRecord(s.Store, acc.ID)
						itemOK = true
						resultItem = map[string]any{"id": id, "label": label, "ok": true, "message": fmt.Sprintf("带宽已调整为 %d Mbps", reqBandwidth)}
						return
					}
				}
				if actErr != nil {
					resultItem = map[string]any{"id": id, "label": label, "ok": false, "message": actErr.Error()}
				} else {
					itemOK = true
					resultItem = map[string]any{"id": id, "label": label, "ok": true, "message": "指令已提交"}
				}
			}
		}()
		if startAcc != nil {
			go func(acc app.Account) {
				_ = s.helperWorker().SyncBoundDNSForAccount(rctx(), acc, true, false)
			}(*startAcc)
		}
		if itemOK {
			okCount++
		} else {
			failCount++
		}
		results = append(results, resultItem)
	}
	s.Store.AddLog("info", fmt.Sprintf("批量操作 [%s] 完成：成功 %d 台，跳过/失败 %d 台", op, okCount, failCount))
	s.json(w, http.StatusOK, map[string]any{
		"success": true,
		"ok":      okCount,
		"failed":  failCount,
		"results": results,
		"message": fmt.Sprintf("批量操作完成：成功 %d 台，跳过/失败 %d 台", okCount, failCount),
	})
}

// enrichRotationGroupBudgetsAndPools populates F2 (deduplicated traffic + budget pool summaries
// with month-end runway prediction), per-member billing fields, and F4 live health status.
func (s *Server) enrichRotationGroupBudgetsAndPools(list []app.RotationGroup, accMap map[int64]app.Account, groupByKey map[string]app.AccountGroup, poolByGroupKey map[string]*quotaPool, now time.Time) {
	bj := app.BillingNow(now)
	cycle := bj.Format("2006-01")
	totalMonthDays := app.DaysInBeijingMonth(now)
	remainingDays := max(1, totalMonthDays-bj.Day()+1)
	elapsedDays := max(1.0, float64(bj.Day()-1)+float64(bj.Hour())/24.0)
	usdRate := numberFloat(s.Store.GetSetting("usd_rate", "6.7088"))
	if usdRate < 1 || usdRate > 20 {
		usdRate = 7.0
	}

	// Precompute recent 7-day average daily traffic per account from history_days.
	from7 := bj.AddDate(0, 0, -7).Format("2006-01-02")
	dailyTrafficByAcc := map[int64]float64{}
	if rows, err := s.Store.DB.Query(`SELECT t.account_id, AVG(CASE WHEN substr(t.day,9)='01' THEN t.total WHEN t.total>=p.total THEN t.total-p.total END) FROM history_days t LEFT JOIN history_days p ON p.account_id=t.account_id AND p.day=date(t.day,'-1 day') WHERE t.day>=? GROUP BY t.account_id`, from7); err == nil {
		for rows.Next() {
			var aid int64
			var avg *float64
			if rows.Scan(&aid, &avg) == nil && avg != nil && *avg > 0 {
				dailyTrafficByAcc[aid] = *avg
			}
		}
		rows.Close()
	}

	for gi := range list {
		rg := &list[gi]
		hasBudgetCap := false
		budgetCap := 0.0
		if rg.Mode == "budget" && rg.Plan.BudgetLimit > 0 {
			hasBudgetCap = true
			budgetCap = rg.Plan.BudgetLimit
		} else if rg.Mode == "composite" && rg.Plan.TriggerBudgetLimit > 0 {
			hasBudgetCap = true
			budgetCap = rg.Plan.TriggerBudgetLimit
		}
		if rg.Plan.HealthCheck != nil && rg.Plan.HealthCheck.Enabled {
			if hs := worker.GetRotationHealthStatus(s.Store, rg.ID); hs != nil {
				rg.HealthStatus = hs
			} else {
				rg.HealthStatus = &app.RotationHealthStatus{
					State:         "unknown",
					FailThreshold: max(1, rg.Plan.HealthCheck.FailThreshold),
				}
			}
		}

		// Determine group target budget currency (prioritize active members, matching worker behavior).
		targetCurr := strings.ToUpper(strings.TrimSpace(rg.Plan.BudgetCurrency))
		if targetCurr != "USD" && targetCurr != "CNY" {
			targetCurr = "USD"
			foundActive := false
			for _, m := range rg.Members {
				if m.Disabled {
					continue
				}
				if a, ok := accMap[m.AccountID]; ok {
					if app.NormalizeSiteType(a.SiteType) == "china" {
						targetCurr = "CNY"
					} else {
						targetCurr = "USD"
					}
					foundActive = true
					break
				}
			}
			if !foundActive {
				for _, m := range rg.Members {
					if a, ok := accMap[m.AccountID]; ok {
						if app.NormalizeSiteType(a.SiteType) == "china" {
							targetCurr = "CNY"
						} else {
							targetCurr = "USD"
						}
						break
					}
				}
			}
		}

		// Count active billing identities inside this group.
		idCount := map[string]int{}
		idRunning := map[string]bool{}
		for _, m := range rg.Members {
			if m.Disabled {
				continue
			}
			a, ok := accMap[m.AccountID]
			if !ok {
				continue
			}
			owner := s.Store.Owner(a.AccessKeyID)
			id := app.AccountBillingIdentity(owner, a.AccessKeyID, a.SiteType)
			idCount[id]++
			if a.InstanceStatus == "Running" || a.InstanceStatus == "Starting" {
				idRunning[id] = true
			}
		}

		// Load monthly budget exhausted state for this group if any.
		exhaustedMap := map[string]bool{}
		if raw := s.Store.GetSetting(fmt.Sprintf("budget_exhausted_%d", rg.ID), ""); raw != "" {
			var st struct {
				Cycle     string          `json:"cycle"`
				Exhausted map[string]bool `json:"exhausted"`
			}
			if json.Unmarshal([]byte(raw), &st) == nil && st.Cycle == cycle && st.Exhausted != nil {
				exhaustedMap = st.Exhausted
			}
		}

		seenTrafficPools := map[string]bool{}
		seenBillingIDs := map[string]bool{}
		currencies := map[string]bool{}
		summary := &app.RotationPoolSummary{
			BudgetCurrency:       targetCurr,
			RemainingDaysInMonth: remainingDays,
		}
		totalDailyTraffic := 0.0
		totalDailyCost := 0.0
		totalBudgetRemaining := 0.0
		includeUnposted := rg.Plan.BudgetIncludeUnposted == nil || *rg.Plan.BudgetIncludeUnposted
		basis := strings.ToLower(strings.TrimSpace(rg.Plan.BudgetBasis))
		if basis == "" {
			basis = "pretax"
		}

		for mi := range rg.Members {
			m := &rg.Members[mi]
			a, ok := accMap[m.AccountID]
			if !ok {
				continue
			}
			// Deduplicate traffic pools across active members (F2).
			if !m.Disabled {
				poolKey := ""
				if g, hasG := groupByKey[a.GroupKey]; hasG {
					poolKey = g.PoolID()
				}
				if poolKey == "" {
					poolKey = fmt.Sprintf("acc:%d", a.ID)
				}
				if !seenTrafficPools[poolKey] {
					seenTrafficPools[poolKey] = true
					summary.TrafficPoolCount++
					if m.PoolAvailable && m.PoolTrafficMax > 0 {
						summary.TrafficAvailable = true
						summary.TotalTrafficUsedGB += m.PoolTrafficUsed
						summary.TotalTrafficMaxGB += m.PoolTrafficMax
						summary.TotalTrafficRemainGB += m.PoolRemaining
					}
				}
				if avg, ok := dailyTrafficByAcc[a.ID]; ok && avg > 0 {
					totalDailyTraffic += avg
				}
			}

			// Enrich per-member billing & budget metrics.
			owner := s.Store.Owner(a.AccessKeyID)
			scopeKey := app.BillingScopeKey(a.AccessKeyID, a.SiteType)
			identity := app.AccountBillingIdentity(owner, a.AccessKeyID, a.SiteType)
			m.CostShared = idCount[identity] > 1
			m.BudgetExhausted = exhaustedMap[identity]
			if rg.Mode == "composite" && hasBudgetCap && m.BudgetExhausted {
				m.BudgetReached = true
			}

			var billSum *cloud.BillOverviewSummary
			var fetchedAt int64
			if cached, updatedAt, ok := s.Store.GetSharedBillingCacheWithMeta(scopeKey, "bill_overview", cycle, 24*time.Hour); ok && worker.ValidBillingOverviewCache(cached, a.SiteType) {
				billSum = worker.SummaryFromBillingCacheForSite(cached, a.SiteType)
				fetchedAt = updatedAt
			} else if cached, ok := s.Store.GetBillingCache(a.ID, "bill_overview", cycle, 24*time.Hour); ok && worker.ValidBillingOverviewCache(cached, a.SiteType) {
				billSum = worker.SummaryFromBillingCacheForSite(cached, a.SiteType)
			}
			if billSum != nil {
				nativeCurr := billSum.Currency
				if nativeCurr == "" {
					if app.NormalizeSiteType(a.SiteType) == "china" {
						nativeCurr = "CNY"
					} else {
						nativeCurr = "USD"
					}
				}
				currencies[nativeCurr] = true
				dailyBurn := worker.EstimateAccountDailyBurn(s.Store, owner, a.AccessKeyID, a.SiteType, nativeCurr, billSum.PretaxAmount, now)
				nativeUnposted := 0.0
				if includeUnposted {
					nativeUnposted = worker.EstimateUnpostedCost(s.Store, scopeKey, cycle, dailyBurn, idRunning[identity], now)
				}
				nativeBasis := billSum.PretaxAmount
				if basis == "outstanding" {
					nativeBasis = billSum.OutstandingAmount
				}
				effectiveNative := nativeBasis + nativeUnposted
				effectiveTarget := worker.ConvertCurrency(effectiveNative, nativeCurr, targetCurr, usdRate)

				m.CostAvailable = true
				m.CostCurrency = nativeCurr
				m.AccountSpent = billSum.PretaxAmount
				m.AccountUnpostedEst = nativeUnposted
				m.AccountEffective = effectiveNative
				m.AccountRoundDown = billSum.RoundDownDiscount
				m.AccountOutstanding = billSum.OutstandingAmount
				m.CostFetchedAt = fetchedAt
				if dailyBurn > 0 {
					db := dailyBurn
					m.AccountDailyBurn = &db
					if hasBudgetCap {
						limitInNative := worker.ConvertCurrency(budgetCap, targetCurr, nativeCurr, usdRate)
						rem := max(0, limitInNative-effectiveNative)
						dl := rem / dailyBurn
						if !math.IsNaN(dl) && !math.IsInf(dl, 0) {
							m.AccountDaysLeft = &dl
						}
					}
				}
				if hasBudgetCap && effectiveTarget >= budgetCap {
					m.BudgetExhausted = true
					if rg.Mode == "composite" {
						m.BudgetReached = true
					}
				}

				if !m.Disabled && !seenBillingIDs[identity] {
					seenBillingIDs[identity] = true
					summary.BillingAccountCount++
					summary.BillingAvailable = true
					summary.TotalSpent += worker.ConvertCurrency(billSum.PretaxAmount, nativeCurr, targetCurr, usdRate)
					summary.TotalUnpostedEst += worker.ConvertCurrency(nativeUnposted, nativeCurr, targetCurr, usdRate)
					summary.TotalRoundDown += worker.ConvertCurrency(billSum.RoundDownDiscount, nativeCurr, targetCurr, usdRate)
					summary.TotalOutstanding += worker.ConvertCurrency(billSum.OutstandingAmount, nativeCurr, targetCurr, usdRate)
					if hasBudgetCap {
						totalBudgetRemaining += max(0, budgetCap-effectiveTarget)
					}
					if dailyBurn > 0 {
						totalDailyCost += worker.ConvertCurrency(dailyBurn, nativeCurr, targetCurr, usdRate)
					}
				}
			} else if !m.Disabled && !seenBillingIDs[identity] {
				seenBillingIDs[identity] = true
				summary.BillingAccountCount++
				if hasBudgetCap && !exhaustedMap[identity] {
					totalBudgetRemaining += budgetCap
				}
				if app.NormalizeSiteType(a.SiteType) == "china" {
					currencies["CNY"] = true
				} else {
					currencies["USD"] = true
				}
			}
		}

		summary.MixedCurrency = len(currencies) > 1
		if totalDailyTraffic <= 0 && summary.TrafficAvailable && summary.TotalTrafficUsedGB > 0 && elapsedDays >= 1 {
			totalDailyTraffic = summary.TotalTrafficUsedGB / elapsedDays
		}
		if totalDailyTraffic > 0 && summary.TrafficAvailable {
			dt := totalDailyTraffic
			summary.DailyTrafficBurnGB = &dt
			daysLeft := summary.TotalTrafficRemainGB / dt
			if !math.IsNaN(daysLeft) && !math.IsInf(daysLeft, 0) {
				summary.TrafficDaysLeft = &daysLeft
				covers := daysLeft >= float64(remainingDays)
				summary.CoversMonthEndTraffic = &covers
			}
		}
		if hasBudgetCap && summary.BillingAccountCount > 0 {
			summary.TotalBudgetCap = budgetCap * float64(summary.BillingAccountCount)
			summary.TotalBudgetRemaining = max(0, totalBudgetRemaining)
			basisTotal := summary.TotalSpent
			if basis == "outstanding" {
				basisTotal = summary.TotalOutstanding
			}
			if totalDailyCost <= 0 && summary.BillingAvailable && basisTotal > 0 && elapsedDays >= 1 {
				totalDailyCost = basisTotal / elapsedDays
			}
			if totalDailyCost > 0 && summary.BillingAvailable {
				dc := totalDailyCost
				summary.DailyCostBurn = &dc
				daysLeft := summary.TotalBudgetRemaining / dc
				if !math.IsNaN(daysLeft) && !math.IsInf(daysLeft, 0) {
					summary.CostDaysLeft = &daysLeft
					covers := daysLeft >= float64(remainingDays)
					summary.CoversMonthEndBudget = &covers
				}
			}
		}
		rg.PoolSummary = summary
	}
}
