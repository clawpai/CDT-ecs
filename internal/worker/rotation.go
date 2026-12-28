package worker

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/notify"
)

// reconcileRotations evaluates all enabled multi-instance orchestration groups:
// - shift: supports uniform ShiftHours, 24h pin array, Daily HH:MM timetable (with gap all-stop), and Monthly 1..31 schedule (+ daily running window)
// - balance: switches active instance to the lowest-usage healthy member when lead >= BalanceDiffGB (supports top-of-hour grid & per-member off_action keep/stop)
// - failover: keeps highest-priority healthy member active; fails over if over-quota/stopped/missing
// - runtime: equalizes cumulative runtime hours across members
func (w *Worker) reconcileRotations(ctx context.Context, now time.Time, threshold float64, shutdownMode string) {
	w.Store.RotationMu.Lock()
	defer w.Store.RotationMu.Unlock()
	groups, err := w.Store.ListRotationGroups()
	if err != nil || len(groups) == 0 {
		return
	}
	accounts, err := w.Store.LoadAccounts(false)
	if err != nil {
		return
	}
	accMap := make(map[int64]app.Account, len(accounts))
	for _, a := range accounts {
		accMap[a.ID] = a
	}

	for _, rg := range groups {
		if !rg.Enabled || len(rg.Members) == 0 {
			continue
		}
		if _, err := w.reconcileOneRotation(ctx, rg, accMap, now, threshold, shutdownMode, false); err != nil {
			w.Store.AddLog("warning", "编排组 "+rg.Name+" 切换失败: "+err.Error())
		}
	}
}

// SwitchRotationNow forces an immediate shift to the next healthy member in a rotation group.
func (w *Worker) SwitchRotationNow(ctx context.Context, groupID int64) (string, error) {
	return w.runManualRotationAction(ctx, groupID, true, false)
}

// BalanceRotationNow triggers an immediate traffic balance evaluation (bypassing grid wait).
func (w *Worker) BalanceRotationNow(ctx context.Context, groupID int64) (string, error) {
	return w.runManualRotationAction(ctx, groupID, false, true)
}

func (w *Worker) runManualRotationAction(ctx context.Context, groupID int64, forceNext, forceBalance bool) (string, error) {
	w.Store.RotationMu.Lock()
	defer w.Store.RotationMu.Unlock()
	rg, err := w.Store.GetRotationGroup(groupID)
	if err != nil || rg == nil {
		return "", fmt.Errorf("编排组不存在")
	}
	if len(rg.Members) == 0 {
		return "", fmt.Errorf("编排组没有成员实例")
	}
	if forceBalance {
		_ = w.Store.SetSetting(balEvalKey(rg.ID), "0")
	}
	accounts, err := w.Store.LoadAccounts(false)
	if err != nil {
		return "", err
	}
	accMap := make(map[int64]app.Account, len(accounts))
	for _, a := range accounts {
		accMap[a.ID] = a
	}
	threshold := numberValue(w.Store.GetSetting("traffic_threshold", "95"))
	if threshold <= 0 || threshold > 100 {
		threshold = 95
	}
	shutdownMode := w.Store.GetSetting("shutdown_mode", "KeepCharging")
	return w.reconcileOneRotationWithOptions(ctx, *rg, accMap, time.Now(), threshold, shutdownMode, forceNext, forceBalance)
}

func (w *Worker) reconcileOneRotation(ctx context.Context, rg app.RotationGroup, accMap map[int64]app.Account, now time.Time, threshold float64, shutdownMode string, forceNext bool) (string, error) {
	return w.reconcileOneRotationWithOptions(ctx, rg, accMap, now, threshold, shutdownMode, forceNext, false)
}

func (w *Worker) stopGroupIdleMembers(ctx context.Context, rg app.RotationGroup, members []app.Account, now time.Time, shutdownMode string, reason string) error {
	anyStopped := false
	for _, member := range members {
		if w.passive(member.ID, now) || member.InstanceStatus != "Running" {
			continue
		}
		if client := w.clientForAccount(member); client != nil {
			mCopy := member
			if _, err := w.stopInstancePreferred(ctx, client, &mCopy, shutdownMode, false); err != nil {
				return fmt.Errorf("排班停机失败 (%s): %w", member.InstanceID, err)
			}
			_ = w.Store.SetInstanceStatus(member.ID, "Stopping")
			_ = w.Store.SetSetting(quietWindowKey(member.ID), "stop")
			anyStopped = true
			w.Store.AddLog("info", fmt.Sprintf("编排组 [%s] %s，已停机实例: %s", rg.Name, reason, member.InstanceID))
		}
	}
	if anyStopped {
		w.markRotationAwaiting(rg.ID, now)
	}
	return nil
}

func (w *Worker) reconcileOneRotationWithOptions(ctx context.Context, rg app.RotationGroup, accMap map[int64]app.Account, now time.Time, threshold float64, shutdownMode string, forceNext, forceBalance bool) (string, error) {
	if err := w.conflict(rg); err != nil {
		return "", err
	}
	for _, m := range rg.Members {
		if !m.Disabled && w.Store != nil && w.Store.AccountHasCriticalEIPSwitch(m.AccountID) {
			return "组内实例正在更换公网 IP，暂停编排切换", nil
		}
	}
	sim := w.DryRun() || rg.Plan.Simulate
	if !sim && !(hasRunWindow(rg) && !runWindowState(rg, now).Inside) {
		if msg, handled, err := w.resumeCut(ctx, rg, accMap, now, shutdownMode); handled {
			return msg, err
		}
	}

	offActionByAcc := make(map[int64]string, len(rg.Members))
	eligible := make([]app.Account, 0, len(rg.Members))
	allMembers := make([]app.Account, 0, len(rg.Members))
	poolSnapByAcc := make(map[int64]balanceTrafficSnapshot, len(rg.Members))
	hasUnconfirmedStandby := false
	for _, m := range rg.Members {
		if m.Disabled {
			continue
		}
		offAct := m.OffAction
		if offAct == "" {
			if rg.Mode == "composite" || rg.Mode == "budget" {
				offAct = "stop"
			} else {
				offAct = "keep"
			}
		}
		offActionByAcc[m.AccountID] = offAct
		a, ok := accMap[m.AccountID]
		if !ok || a.InstanceID == "" || a.CloudPresence == "missing" {
			continue
		}
		if w.Store.Paused(a.ID, now) {
			if a.ID == rg.ActiveAccountID {
				return "当班实例维护中，暂停轮班", nil
			}
			continue
		}
		if a.AutoStartBlocked {
			continue
		}
		allMembers = append(allMembers, a)
		if w.Store.Observation(a.ID).Reclaim && w.Store.GetSetting("spot_notice", "0") == "1" && w.Store.GetSetting("spot_failover", "0") == "1" {
			continue
		}
		snap := balanceTrafficSnapshot{
			used:      a.TrafficUsed,
			limit:     a.MaxTraffic,
			remaining: max(0, a.MaxTraffic-a.TrafficUsed),
			available: a.MaxTraffic > 0,
		}
		if !w.Store.Fixed(a.ID) {
			limit := w.Store.PoolLimit(a)
			if limit > 0 {
				a.MaxTraffic = limit
			}
			cmsOK := a.TrafficAPIStatus != "error" && a.TrafficAPIStatus != "fallback_cdt" && a.TrafficAPIStatus != "unknown"
			pool, source, ok := w.protectionTrafficAt(ctx, w.clientForAccount(a), a, a.TrafficUsed, cmsOK, now)
			snap = balanceTrafficSnapshot{
				used:      pool,
				limit:     a.MaxTraffic,
				remaining: max(0, a.MaxTraffic-pool),
				available: ok && a.MaxTraffic > 0,
			}
			if ok && pool >= a.MaxTraffic*threshold/100 && a.MaxTraffic > 0 {
				if !sim && !a.ScheduleBlockedByTraffic && a.SoftBreakerState == "" && !w.confirm(ctx, a, w.clientForAccount(a), pool, a.MaxTraffic*threshold/100, source, now) {
					if a.ID == rg.ActiveAccountID {
						return "用量待复核，保持原调度", nil
					}
					hasUnconfirmedStandby = true
					continue
				}
				continue
			}
		}
		poolSnapByAcc[a.ID] = snap
		overQuota := a.ScheduleBlockedByTraffic || a.SoftBreakerState != "" || (!w.Store.Fixed(a.ID) && a.MaxTraffic > 0 && (a.TrafficUsed/a.MaxTraffic*100) >= threshold)
		if !overQuota && !a.ProtectionSuspended && a.HealthStatus != "error" && (a.InstanceStatus == "Running" || a.InstanceStatus == "Stopped" || a.InstanceStatus == "Starting") {
			eligible = append(eligible, a)
		}
	}

	// Evaluate intentional off-duty gap / daily window BEFORE reporting "all exhausted"!
	var nextSwitchAt, nextEvalAt int64
	var slotKey string
	if rg.Mode == "shift" && !forceNext && hasShiftTimetable(rg) {
		cycle := rg.Cycle
		if cycle == "" {
			cycle = rg.Plan.Cycle
		}
		if cycle == "month" {
			schedID, sKey, nSwitch, phase := computeMonthlyShiftSlot(rg, now)
			slotKey, nextSwitchAt = sKey, nSwitch
			if phase == "window_off" || phase == "gap" {
				reason := "进入按月排班空档日，全组停机待命"
				if phase == "window_off" {
					reason = "每日运行窗口外，全组停机待命"
				}
				if sim {
					return w.simulateGroup(rg, reason)
				}
				if err := w.stopGroupIdleMembers(ctx, rg, allMembers, now, shutdownMode, reason); err != nil {
					return "", err
				}
				_ = w.Store.UpdateRotationRuntimeMeta(rg.ID, nextSwitchAt, 0, phase)
				if rg.ActiveAccountID != 0 || rg.LastSwitchNote != reason {
					_ = w.Store.UpdateRotationActive(rg.ID, 0, reason, now)
				}
				return reason, nil
			}
			_ = schedID
		} else {
			_, sKey, nSwitch, isGap := computeDailyShiftSlot(rg, now)
			slotKey, nextSwitchAt = sKey, nSwitch
			if isGap {
				reason := "进入排班空档时段，全组停机待命"
				if sim {
					return w.simulateGroup(rg, reason)
				}
				if err := w.stopGroupIdleMembers(ctx, rg, allMembers, now, shutdownMode, reason); err != nil {
					return "", err
				}
				_ = w.Store.UpdateRotationRuntimeMeta(rg.ID, nextSwitchAt, 0, "gap")
				if rg.ActiveAccountID != 0 || rg.LastSwitchNote != reason {
					_ = w.Store.UpdateRotationRuntimeMeta(rg.ID, nextSwitchAt, 0, "gap")
					_ = w.Store.UpdateRotationActive(rg.ID, 0, reason, now)
				}
				return reason, nil
			}
		}
	}

	// Daily running window (fixed 24h cycle): outside the window every member
	// stops and nothing pulls it back up; duty resumes at the next window
	// start with that date's duty member.
	var rwState app.RunWindowState
	if !forceNext && hasRunWindow(rg) {
		rwState = runWindowState(rg, now)
		if rwState.Enabled && !rwState.Inside {
			reason := fmt.Sprintf("运行窗口外（%s–%s），全组停机待命", rwState.Start, rwState.End)
			nextSwitchAt = rwState.NextBoundary.Unix()
			slotKey = "runwin_off:" + rwState.WindowDate
			if sim {
				return w.simulateGroup(rg, reason)
			}
			if err := w.stopGroupIdleMembers(ctx, rg, allMembers, now, shutdownMode, reason); err != nil {
				return "", err
			}
			_ = w.Store.SetSetting(cutKey(rg.ID), "")
			_ = w.Store.UpdateRotationRuntimeMeta(rg.ID, nextSwitchAt, 0, "window_off")
			if rg.ActiveAccountID != 0 || rg.LastSwitchNote != reason {
				_ = w.Store.UpdateRotationActive(rg.ID, 0, reason, now)
			}
			return reason, nil
		}
	}

	if len(eligible) == 0 {
		if sim {
			return w.simulateGroup(rg, "没有可用实例")
		}
		if len(allMembers) == 0 {
			return "成员均处于维护或手动停机状态", nil
		}
		if hasUnconfirmedStandby {
			return "用量待复核，保持原调度", nil
		}
		for _, a := range allMembers {
			if a.HealthStatus == "error" || a.ProtectionSuspended {
				return "", fmt.Errorf("成员状态未确认，保持原解析")
			}
		}
		note := "组内没有可用实例"
		_ = w.Store.UpdateRotationRuntimeMeta(rg.ID, nextSwitchAt, nextEvalAt, "all_exhausted")
		if rg.DomainRecord != "" {
			var ips []string
			if rg.FallbackIP != "" {
				ips = []string{rg.FallbackIP}
				note += "，已切换到备用 IP"
			} else {
				note += "，已清空共享解析"
			}
			rgFallback := rg
			rgFallback.ActiveAccountID = 0
			rgFallback.Phase = "all_exhausted"
			if err := w.syncRotationDNS(ctx, rgFallback, ips); err != nil {
				return "", err
			}
		}
		if rg.LastSwitchNote != note {
			_ = w.Store.UpdateRotationActive(rg.ID, 0, note, now)
			w.Store.AddLog("warning", fmt.Sprintf("编排组 [%s] %s", rg.Name, note))
			w.dispatchEvent(ctx, notify.Event{
				Title:   "编排组全员熔断",
				Summary: fmt.Sprintf("编排组 %s 无可用成员实例", rg.Name),
				Text:    fmt.Sprintf("【ECS 控制台】编排组全员熔断\n编排组: %s\n状态: %s\n时间: %s", rg.Name, note, app.BillingNow(now).Format("2006-01-02 15:04:05")),
			})
		}
		return note, nil
	}

	preHealthEligible := eligible
	healthFailedMap := w.healthFailedAccountIDs(rg.ID, now)
	if len(healthFailedMap) > 0 && len(eligible) > 1 {
		filtered := make([]app.Account, 0, len(eligible))
		for _, a := range eligible {
			if _, excluded := healthFailedMap[a.ID]; !excluded {
				filtered = append(filtered, a)
			}
		}
		if len(filtered) > 0 {
			eligible = filtered
		}
	}

	// Pick target active member based on mode.
	currentIdx := -1
	for i, a := range eligible {
		if a.ID == rg.ActiveAccountID {
			currentIdx = i
			break
		}
	}
	target := eligible[0]
	switchReason := ""
	noChangeNote := ""

	switch rg.Mode {
	case "shift":
		if !forceNext && hasShiftTimetable(rg) {
			cycle := rg.Cycle
			if cycle == "" {
				cycle = rg.Plan.Cycle
			}
			var schedID int64
			if cycle == "month" {
				schedID, slotKey, nextSwitchAt, _ = computeMonthlyShiftSlot(rg, now)
			} else {
				schedID, slotKey, nextSwitchAt, _ = computeDailyShiftSlot(rg, now)
			}
			stalled := w.loadStallState(rg.ID, slotKey).StalledIDs
			foundScheduled := false
			for _, a := range eligible {
				if a.ID == schedID && !stalled[a.ID] {
					target = a
					foundScheduled = true
					if target.ID != rg.ActiveAccountID {
						switchReason = "按排班表切换至 " + accountLabel(target)
					}
					break
				}
			}
			if !foundScheduled {
				if !shiftFailoverAllowed(rg) {
					note := "当前排班成员不可用，且已关闭自动顺延接替"
					_ = w.Store.UpdateRotationRuntimeMeta(rg.ID, nextSwitchAt, 0, "normal")
					return note, nil
				}
				picked := false
				for _, a := range eligible {
					if !stalled[a.ID] {
						target = a
						picked = true
						break
					}
				}
				if !picked {
					target = eligible[0]
				}
				if target.ID != rg.ActiveAccountID {
					switchReason = "排班成员不可用或卡死超时，自动接替至 " + accountLabel(target)
				}
			}
		} else if !forceNext && hasRunWindow(rg) && rwState.Enabled && rwState.Inside {
			// Inside the running window: duty is fixed by window date + anchor,
			// so the window start opens that day's duty member directly.
			nextSwitchAt = rwState.NextBoundary.Unix()
			slotKey = fmt.Sprintf("runwin:%s:%d", rwState.WindowDate, rwState.DutyAccountID)
			stalled := w.loadStallState(rg.ID, slotKey).StalledIDs
			foundDuty := false
			for _, a := range eligible {
				if a.ID == rwState.DutyAccountID && !stalled[a.ID] {
					target = a
					foundDuty = true
					break
				}
			}
			if foundDuty {
				if target.ID != rg.ActiveAccountID {
					switchReason = fmt.Sprintf("运行窗口 %s–%s 值班切换至 %s", rwState.Start, rwState.End, accountLabel(target))
				}
			} else if !shiftFailoverAllowed(rg) {
				note := "今日值班成员不可用，且已关闭自动顺延接替"
				_ = w.Store.UpdateRotationRuntimeMeta(rg.ID, nextSwitchAt, 0, "normal")
				return note, nil
			} else {
				// Fail over in duty order after today's duty member.
				var order []int64
				dutyPos := 0
				for _, m := range rg.Members {
					if m.Disabled {
						continue
					}
					if m.AccountID == rwState.DutyAccountID {
						dutyPos = len(order)
					}
					order = append(order, m.AccountID)
				}
				picked := false
				for step := 1; step <= len(order) && !picked; step++ {
					candID := order[(dutyPos+step)%len(order)]
					for _, a := range eligible {
						if a.ID == candID && !stalled[a.ID] {
							target = a
							picked = true
							break
						}
					}
				}
				if !picked {
					target = eligible[0]
				}
				if target.ID != rg.ActiveAccountID {
					switchReason = "今日值班成员不可用或卡死超时，自动接替至 " + accountLabel(target)
				}
			}
		} else {
			if rg.ShiftHours > 0 && rg.LastSwitchAt > 0 {
				nextSwitchAt = rg.LastSwitchAt + int64(rg.ShiftHours)*3600
			}
			if currentIdx < 0 {
				target = eligible[0]
				switchReason = "初始化/原值班实例不可用，自动切换至 " + accountLabel(target)
			} else if forceNext {
				target = eligible[(currentIdx+1)%len(eligible)]
				switchReason = "手动换班切换至 " + accountLabel(target)
			} else if rg.ShiftHours > 0 && rg.LastSwitchAt > 0 && now.Unix()-rg.LastSwitchAt >= int64(rg.ShiftHours)*3600 {
				target = eligible[(currentIdx+1)%len(eligible)]
				switchReason = fmt.Sprintf("已达 %d 小时轮班周期，自动换班至 %s", rg.ShiftHours, accountLabel(target))
			} else {
				target = eligible[currentIdx]
			}
		}

	case "runtime":
		if forceNext {
			if currentIdx >= 0 {
				target = eligible[(currentIdx+1)%len(eligible)]
			} else {
				target = eligible[0]
			}
			switchReason = "手动切换运行时长均衡节点至 " + accountLabel(target)
		} else {
			lowest := eligible[0]
			lowestRT := w.Store.Observation(lowest.ID).Runtime
			for _, a := range eligible[1:] {
				if rt := w.Store.Observation(a.ID).Runtime; rt < lowestRT {
					lowest, lowestRT = a, rt
				}
			}
			if currentIdx < 0 {
				target = lowest
				switchReason = "运行时长均衡选定累计运行最少实例 " + accountLabel(target)
			} else {
				cur := eligible[currentIdx]
				curRT := w.Store.Observation(cur.ID).Runtime
				if lowest.ID != cur.ID && lowestRT+int64(rg.ShiftHours)*3600 <= curRT {
					target = lowest
					switchReason = fmt.Sprintf("运行时长差值已达 %d 小时，切换至累计运行最少实例 %s", rg.ShiftHours, accountLabel(target))
				} else {
					target = cur
				}
			}
		}

	case "balance":
		evalHours := rg.EvalIntervalHours
		if evalHours == 0 {
			evalHours = rg.Plan.EvalIntervalHours
		}
		bucketStart, nEval := balanceGridWindow(now, evalHours)
		nextEvalAt = nEval
		slotKey = fmt.Sprintf("bal:%s", app.BillingNow(now).Format("2006-01-02"))
		stalled := w.loadStallState(rg.ID, slotKey).StalledIDs

		ranked := sortEligibleByMostRemaining(eligible, poolSnapByAcc)
		best := ranked[0]
		for _, cand := range ranked {
			if !stalled[cand.ID] {
				best = cand
				break
			}
		}
		bestSnap := poolSnapByAcc[best.ID]

		if currentIdx < 0 {
			target = best
			switchReason = fmt.Sprintf("流量均衡选定账号剩余流量最多实例 %s（剩余 %.2f / %.2f GB）", accountLabel(target), bestSnap.remaining, bestSnap.limit)
			if bucketStart > 0 {
				_ = w.Store.SetSetting(balEvalKey(rg.ID), fmt.Sprint(bucketStart))
			}
		} else if forceNext {
			target = eligible[(currentIdx+1)%len(eligible)]
			switchReason = "手动切换均衡目标至 " + accountLabel(target)
		} else if forceBalance {
			cur := eligible[currentIdx]
			curSnap := poolSnapByAcc[cur.ID]
			diff := bestSnap.remaining - curSnap.remaining
			if best.ID != cur.ID && bestSnap.available && (diff > 1e-6 || !curSnap.available || stalled[cur.ID]) {
				target = best
				switchReason = fmt.Sprintf("立即均衡：切换至账号剩余流量最多实例 %s（剩余 %.2f GB，领先 %.2f GB）", accountLabel(target), bestSnap.remaining, max(0, diff))
			} else {
				target = cur
				if curSnap.available {
					noChangeNote = fmt.Sprintf("当前值班实例已是账号剩余流量最多节点: %s（剩余 %.2f / %.2f GB）", accountLabel(cur), curSnap.remaining, curSnap.limit)
				}
			}
			if bucketStart > 0 {
				_ = w.Store.SetSetting(balEvalKey(rg.ID), fmt.Sprint(bucketStart))
			}
		} else {
			cur := eligible[currentIdx]
			curSnap := poolSnapByAcc[cur.ID]
			shouldEval := true
			if evalHours > 0 && !stalled[cur.ID] {
				lastBucket := int64(numberValue(w.Store.GetSetting(balEvalKey(rg.ID), "0")))
				if lastBucket >= bucketStart {
					shouldEval = false
				}
			}
			if !shouldEval {
				target = cur
			} else {
				if bucketStart > 0 {
					_ = w.Store.SetSetting(balEvalKey(rg.ID), fmt.Sprint(bucketStart))
				}
				diff := bestSnap.remaining - curSnap.remaining
				if best.ID != cur.ID && bestSnap.available && ((curSnap.available && diff >= rg.BalanceDiffGB) || !curSnap.available || stalled[cur.ID]) {
					target = best
					if stalled[cur.ID] && diff < rg.BalanceDiffGB {
						switchReason = fmt.Sprintf("当班实例异常，自动切换至 %s（账号剩余 %.2f / %.2f GB）", accountLabel(target), bestSnap.remaining, bestSnap.limit)
					} else {
						switchReason = fmt.Sprintf("账号剩余流量差值达到 %.2f GB（≥%.2f GB），自动均衡切换至 %s（剩余 %.2f / %.2f GB）", max(0, diff), rg.BalanceDiffGB, accountLabel(target), bestSnap.remaining, bestSnap.limit)
					}
				} else {
					target = cur
				}
			}
		}

	case "budget":
		evalHours := rg.EvalIntervalHours
		if evalHours == 0 {
			evalHours = rg.Plan.EvalIntervalHours
		}
		bucketStart, nEval := balanceGridWindow(now, evalHours)
		nextEvalAt = nEval
		slotKey = fmt.Sprintf("bud:%s", app.BillingNow(now).Format("2006-01-02"))
		stalled := w.loadStallState(rg.ID, slotKey).StalledIDs

		budgetSnaps := w.collectBudgetSnapshots(ctx, rg, preHealthEligible, allMembers, now, forceBalance)
		targetCurr := w.budgetTargetCurrency(rg, allMembers)
		limit := rg.Plan.BudgetLimit

		anyAvailable := false
		anyCurrIncompatible := false
		allConfirmedExhausted := len(preHealthEligible) > 0
		for _, a := range preHealthEligible {
			if budgetSnaps[a.ID].currencyIncompatible {
				anyCurrIncompatible = true
			}
			if !budgetSnaps[a.ID].exhausted {
				allConfirmedExhausted = false
			}
		}
		nonExhausted := make([]app.Account, 0, len(eligible))
		for _, a := range eligible {
			sn := budgetSnaps[a.ID]
			if sn.available {
				anyAvailable = true
				if !sn.exhausted && !stalled[a.ID] {
					nonExhausted = append(nonExhausted, a)
				}
			}
		}

		if !anyAvailable && !forceNext {
			// Fail-Safe: never blindly switch or restart exhausted/idle nodes when billing data is unavailable.
			if anyCurrIncompatible {
				if currentIdx >= 0 {
					return "成员账单币种与预算目标币种不兼容（仅支持同币种或 USD/CNY 换算），跳过误判并保留当前值班节点 " + accountLabel(eligible[currentIdx]), nil
				}
				return "成员账单币种与预算目标币种不兼容（仅支持同币种或 USD/CNY 换算），暂不自动切换或停机", nil
			}
			if allConfirmedExhausted || rg.Phase == "budget_exhausted" {
				return "账单数据暂不可用且当月成员已达额，保持省钱停机保护", nil
			}
			if currentIdx >= 0 {
				return "账单数据待确认（请检查费用中心与 BSS 权限），保留当前值班节点 " + accountLabel(eligible[currentIdx]), nil
			}
			return "账单数据待确认（请检查费用中心与 BSS 权限），暂不自动开机或切换", nil
		} else if len(nonExhausted) == 0 && !forceNext {
			// Only enter all-exhausted shutdown when EVERY eligible member is genuinely confirmed exhausted;
			// partial BSS outage, temporary start stall, or a health-failed node with remaining budget must fail-safe.
			if !allConfirmedExhausted {
				if currentIdx >= 0 && !budgetSnaps[eligible[currentIdx].ID].exhausted {
					return "值班节点账单待确认（部分账号暂未取得账单），保持当前服务不误停: " + accountLabel(eligible[currentIdx]), nil
				}
				return "部分非达额候选节点账单暂不可用、探活异常或启动暂缓，保持现状不误触发全组达额停机", nil
			}
			if msg, handled, err := w.handleAllBudgetExhausted(ctx, rg, allMembers, budgetSnaps, now, shutdownMode, sim); handled {
				return msg, err
			}
			// keep_lowest policy: pick lowest-cost healthy member and alert periodically.
			ranked := sortEligibleByLowestCost(eligible, budgetSnaps)
			target = ranked[0]
			sn := budgetSnaps[target.ID]
			if target.ID != rg.ActiveAccountID {
				switchReason = fmt.Sprintf("全组成员均已达月费红线（%.2f %s），按保业务策略切换至消费最低节点 %s（%.3f %s）", limit, targetCurr, accountLabel(target), sn.effective, targetCurr)
			} else {
				noChangeNote = fmt.Sprintf("全组成员均已达红线，保业务模式继续维持最低消费节点 %s（%.3f %s）", accountLabel(target), sn.effective, targetCurr)
			}
			if !sim && w.Store.AlertOnce(fmt.Sprintf("budget_keep_lowest_%d_%s", rg.ID, app.BillingNow(now).Format("2006-01")), 12*3600, now) {
				w.dispatchEvent(ctx, notify.Event{
					Title:   "月费预算全员超限提醒",
					Summary: fmt.Sprintf("编排组 %s 全员已达 %.2f %s 红线（保业务模式运行中）", rg.Name, limit, targetCurr),
					Text:    fmt.Sprintf("【ECS 控制台】预算接力全员超限\n编排组: %s\n当前维持最低消费节点: %s（约 %.3f %s / 红线 %.2f %s）\n请考虑新增接力账号或调高红线。\n时间: %s", rg.Name, accountLabel(target), sn.effective, targetCurr, limit, targetCurr, app.BillingNow(now).Format("2006-01-02 15:04:05")),
				})
			}
		} else {
			ranked := sortEligibleByLowestCost(nonExhausted, budgetSnaps)
			if len(ranked) == 0 {
				ranked = sortEligibleByLowestCost(eligible, budgetSnaps)
			}
			best := ranked[0]
			bestSnap := budgetSnaps[best.ID]
			strategy := strings.ToLower(strings.TrimSpace(rg.Plan.BudgetStrategy))
			if strategy == "" {
				strategy = "relay"
			}

			if forceNext && currentIdx >= 0 {
				// Pick next non-exhausted member if available, otherwise cycle eligible.
				picked := eligible[(currentIdx+1)%len(eligible)]
				for step := 1; step <= len(eligible); step++ {
					cand := eligible[(currentIdx+step)%len(eligible)]
					if sn := budgetSnaps[cand.ID]; !sn.exhausted {
						picked = cand
						break
					}
				}
				target = picked
				ps := budgetSnaps[target.ID]
				switchReason = fmt.Sprintf("手动切换预算接力节点至 %s（本月 %.3f %s / 红线 %.2f %s）", accountLabel(target), ps.effective, targetCurr, limit, targetCurr)
			} else if currentIdx < 0 {
				target = best
				switchReason = fmt.Sprintf("预算接力选定本月消费最低节点 %s（%.3f / %.2f %s）", accountLabel(target), bestSnap.effective, limit, targetCurr)
				if bucketStart > 0 {
					_ = w.Store.SetSetting(budgetEvalKey(rg.ID), fmt.Sprint(bucketStart))
				}
			} else {
				cur := eligible[currentIdx]
				curSnap := budgetSnaps[cur.ID]
				if curSnap.exhausted || stalled[cur.ID] {
					target = best
					unpostedHint := ""
					if curSnap.unpostedEst > 0.0005 {
						unpostedHint = fmt.Sprintf("，含估算在途 %.3f", curSnap.unpostedEst)
					}
					switchReason = fmt.Sprintf("值班账号 %s 消费已达 %.3f %s（红线 %.2f %s%s），平滑接力至最低消费节点 %s（%.3f %s）",
						accountLabel(cur), curSnap.effective, targetCurr, limit, targetCurr, unpostedHint, accountLabel(best), bestSnap.effective, targetCurr)
				} else if !curSnap.available {
					target = cur
					noChangeNote = fmt.Sprintf("值班节点 %s 账单暂未刷新，保持服务不误切", accountLabel(cur))
				} else if strategy == "equalize" {
					diffMin := rg.Plan.BudgetDiff
					if diffMin <= 0 {
						diffMin = 0.05
					}
					shouldEval := true
					if !forceBalance && evalHours > 0 {
						lastBucket := int64(numberValue(w.Store.GetSetting(budgetEvalKey(rg.ID), "0")))
						if lastBucket >= bucketStart {
							shouldEval = false
						}
					}
					if !shouldEval {
						target = cur
					} else {
						if bucketStart > 0 {
							_ = w.Store.SetSetting(budgetEvalKey(rg.ID), fmt.Sprint(bucketStart))
						}
						gap := curSnap.effective - bestSnap.effective
						if best.ID != cur.ID && bestSnap.available && gap >= diffMin {
							target = best
							switchReason = fmt.Sprintf("预算均摊：账单差值 %.3f %s（≥%.2f），切换至低消费节点 %s（%.3f %s）", gap, targetCurr, diffMin, accountLabel(best), bestSnap.effective, targetCurr)
						} else {
							target = cur
							if forceBalance {
								noChangeNote = fmt.Sprintf("当前值班节点 %s 消费（%.3f %s）与最低节点差值未达 %.2f %s，保持运行", accountLabel(cur), curSnap.effective, targetCurr, diffMin, targetCurr)
							}
						}
					}
				} else {
					// relay strategy: stay on active node until it reaches budget limit.
					target = cur
					if forceBalance {
						noChangeNote = fmt.Sprintf("预算评估通过：值班节点 %s 本月 %.3f / %.2f %s（距红线余 %.3f %s）",
							accountLabel(cur), curSnap.effective, limit, targetCurr, max(0, limit-curSnap.effective), targetCurr)
					}
				}
			}
		}

	case "composite":
		compRes := w.evaluateCompositeGroup(ctx, rg, eligible, preHealthEligible, allMembers, poolSnapByAcc, offActionByAcc, currentIdx, now, shutdownMode, sim, forceNext, forceBalance)
		slotKey = compRes.slotKey
		nextSwitchAt = compRes.nextSwitchAt
		nextEvalAt = compRes.nextEvalAt
		if compRes.handled {
			return compRes.handledMsg, compRes.handledErr
		}
		target = compRes.target
		switchReason = compRes.switchReason
		noChangeNote = compRes.noChangeNote

	case "failover":
		if forceNext && currentIdx >= 0 {
			target = eligible[(currentIdx+1)%len(eligible)]
			switchReason = "手动主备切换至 " + accountLabel(target)
		} else if currentIdx >= 0 && eligible[currentIdx].InstanceStatus == "Running" {
			target = eligible[currentIdx]
		} else {
			target = eligible[0]
			for _, candidate := range eligible {
				if candidate.InstanceStatus == "Running" {
					target = candidate
					break
				}
			}
			if target.ID != rg.ActiveAccountID {
				switchReason = "主实例不可用/超限，故障转移至 " + accountLabel(target)
			}
		}
	}

	if rg.Mode == "shift" && !forceNext && !hasShiftTimetable(rg) && !hasRunWindow(rg) && len(rg.Plan.Hours) == 24 {
		b := app.BillingNow(now)
		nextSwitchAt = b.Truncate(time.Hour).Add(time.Hour).Unix()
		pinned := rg.Plan.Hours[b.Hour()]
		if pinned != 0 {
			for _, a := range eligible {
				if a.ID == pinned {
					target = a
					switchReason = "按小时排班"
					break
				}
			}
		}
	}
	if !forceNext && !forceBalance && currentIdx >= 0 && eligible[currentIdx].InstanceStatus == "Running" && now.Unix()-rg.LastSwitchAt < int64(rg.Plan.Cooldown) && target.ID != rg.ActiveAccountID {
		if sim {
			return w.simulateGroup(rg, "冷却中，保留当前节点")
		}
		return "切换冷却中，保留当前节点", nil
	}
	if sim {
		return w.simulateGroup(rg, "拟由 "+accountLabel(target)+" 当班")
	}
	preservePhase := rg.Phase
	if preservePhase == "" {
		preservePhase = "normal"
	}
	_ = w.Store.UpdateRotationRuntimeMeta(rg.ID, nextSwitchAt, nextEvalAt, preservePhase)
	if target.ID == rg.ActiveAccountID {
		switchReason = ""
	}
	warmID := int64(0)
	if !forceNext && target.ID == rg.ActiveAccountID && rg.Mode == "shift" && !hasShiftTimetable(rg) && !hasRunWindow(rg) && rg.Plan.Warm > 0 && currentIdx >= 0 && len(eligible) > 1 {
		next := eligible[(currentIdx+1)%len(eligible)]
		due := rg.LastSwitchAt + int64(rg.ShiftHours)*3600
		if len(rg.Plan.Hours) == 24 {
			b := app.BillingNow(now)
			due = b.Truncate(time.Hour).Add(time.Hour).Unix()
			pinned := rg.Plan.Hours[(b.Hour()+1)%24]
			if pinned == 0 {
				due = 0
			} else {
				next = target
				for _, v := range eligible {
					if v.ID == pinned {
						next = v
					}
				}
			}
		}
		if next.ID != target.ID && due > now.Unix() && due-now.Unix() <= int64(rg.Plan.Warm) {
			warmID = next.ID
			if next.InstanceStatus == "Stopped" {
				if client := w.clientForAccount(next); client != nil {
					if err := w.start(ctx, client, next); err != nil {
						return "", err
					}
					_ = w.Store.SetInstanceStatus(next.ID, "Starting")
					w.markRotationAwaiting(rg.ID, now)
				}
			}
		}
	}

	// Keep the previous serving instance until the replacement and DNS are ready.
	if target.InstanceStatus != "Running" {
		client := w.clientForAccount(target)
		if client == nil {
			return "", fmt.Errorf("无法连接目标实例")
		}
		if target.InstanceStatus == "Stopped" {
			if err := w.start(ctx, client, target); err != nil {
				if w.recordRotationStartFailure(rg.ID, slotKey, target.ID, now) {
					w.Store.AddLog("warning", fmt.Sprintf("编排组 [%s] 实例 %s 连续启动失败满 3 次且超 180 秒，标记顺延切换", rg.Name, target.InstanceID))
					w.markRotationAwaiting(rg.ID, now)
				}
				return "", fmt.Errorf("启动 %s 失败，保留原实例: %w", target.InstanceID, err)
			}
			if err := w.Store.SetInstanceStatus(target.ID, "Starting"); err != nil {
				return "", err
			}
			w.markRotationAwaiting(rg.ID, now)
		}
		readyCtx, cancel := context.WithTimeout(ctx, 40*time.Second)
		defer cancel()
		if adv, ok := client.(cloud.AdvancedInstanceClient); ok {
			if err := adv.WaitInstanceReady(readyCtx, target.RegionID, target.InstanceID, 35*time.Second); err != nil {
				w.recordRotationStartFailure(rg.ID, slotKey, target.ID, now)
				w.markRotationAwaiting(rg.ID, now)
				return "", fmt.Errorf("目标尚未就绪: %w", err)
			}
		}
		inst, err := client.DescribeInstance(readyCtx, target.RegionID, target.InstanceID)
		if err != nil || inst == nil || inst.Status != "Running" {
			w.recordRotationStartFailure(rg.ID, slotKey, target.ID, now)
			w.markRotationAwaiting(rg.ID, now)
			return "", fmt.Errorf("目标未确认运行，原实例继续服务")
		}
		if inst.PublicIP != "" || target.PublicIPMode != "eip" {
			target.PublicIP = inst.PublicIP
		}
		if inst.PublicIPv6 != "" {
			target.PublicIPv6 = inst.PublicIPv6
			_ = w.Store.UpdateAccountNetworkMeta(target.ID, target.PublicIPv6, firstNonEmpty(inst.InternetChargeType, target.InternetChargeType))
		}
		target.InstanceStatus = "Running"
		if err := w.Store.SetInstanceStatus(target.ID, "Running"); err != nil {
			return "", err
		}
	}
	w.clearRotationStartFailure(rg.ID, slotKey, target.ID)

	if w.Store.StopBlocked(target.ID) || w.passive(target.ID, time.Now()) {
		return "", fmt.Errorf("目标已暂停")
	}
	targetIP := effectiveAccountIP(target)
	if err := probeService(ctx, targetIP, rg.Plan.Port); err != nil {
		return "", err
	}

	rgCut := rg
	rgCut.ActiveAccountID = target.ID
	var targetIPv6s []string
	seenV6 := map[string]bool{}
	addV6 := func(a app.Account) {
		if v6 := accountIPv6(a); v6 != "" && !seenV6[v6] {
			seenV6[v6] = true
			targetIPv6s = append(targetIPv6s, v6)
		}
	}
	addV6(target)
	if rg.DNSMode == "round_robin" {
		for _, a := range eligible {
			ip := effectiveAccountIP(a)
			if a.ID != target.ID && a.InstanceStatus == "Running" && ip != "" && probeService(ctx, ip, rg.Plan.Port) == nil {
				addV6(a)
			}
		}
	}

	if strings.TrimSpace(rg.DomainRecord) != "" {
		if targetIP == "" {
			return "", fmt.Errorf("目标没有公网 IP，保留原解析")
		}
		ips := []string{targetIP}
		if rg.DNSMode == "round_robin" {
			for _, a := range eligible {
				ip := effectiveAccountIP(a)
				if a.ID != target.ID && a.InstanceStatus == "Running" && ip != "" && probeService(ctx, ip, rg.Plan.Port) == nil {
					ips = append(ips, ip)
				}
			}
		}
		if err := w.syncRotationDNSWithIPv6(ctx, rgCut, ips, targetIPv6s); err != nil {
			return "", err
		}
	} else if targetIP != "" && w.ddnsCanSyncExplicit() {
		// Sync any explicit dns_records bound to this group.
		ips := []string{targetIP}
		if rg.DNSMode == "round_robin" {
			for _, a := range eligible {
				ip := effectiveAccountIP(a)
				if a.ID != target.ID && a.InstanceStatus == "Running" && ip != "" && probeService(ctx, ip, rg.Plan.Port) == nil {
					ips = append(ips, ip)
				}
			}
		}
		syncIPs := append(append([]string(nil), ips...), targetIPv6s...)
		if err := w.SyncBoundDNSForGroup(ctx, rgCut, syncIPs, target.ID != rg.ActiveAccountID); err != nil {
			return "", err
		}
	}
	_ = w.Store.UpdateRotationRuntimeMeta(rg.ID, nextSwitchAt, nextEvalAt, "normal")

	if rg.DNSMode != "round_robin" && rg.Plan.Grace > 0 && target.ID != rg.ActiveAccountID {
		if old, ok := accMap[rg.ActiveAccountID]; ok && old.InstanceStatus == "Running" && !old.AutoStartBlocked && !old.ScheduleBlockedByTraffic && old.SoftBreakerState == "" {
			return w.beginCut(rg, old, target, now)
		}
	}

	// Persist active node immediately after DNS cutover succeeds and BEFORE stopping
	// off-duty instances so an off-duty stop failure never desyncs DB ActiveAccountID from live DNS.
	switched := target.ID != rg.ActiveAccountID || switchReason != ""
	activeChanged := target.ID != rg.ActiveAccountID
	if switched {
		if switchReason == "" {
			switchReason = "当前值班实例: " + accountLabel(target)
		}
		if err := w.Store.UpdateRotationActive(rg.ID, target.ID, switchReason, now); err != nil {
			return "", err
		}
		if activeChanged {
			w.setDutyStart(rg.ID, target.ID, now.Unix())
		}
	}

	// Never stop a standby reserved for an imminent shift.
	// In balance/budget/composite modes, honor per-member OffAction ("stop" vs "keep").
	var stopErrs []string
	if (rg.Mode == "shift" || rg.Mode == "runtime" || rg.Mode == "balance" || rg.Mode == "budget" || rg.Mode == "composite") && rg.DNSMode != "round_robin" {
		for _, member := range allMembers {
			if member.ID == warmID || w.passive(member.ID, time.Now()) || member.ID == target.ID || member.InstanceStatus != "Running" {
				continue
			}
			if (rg.Mode == "balance" || rg.Mode == "budget" || rg.Mode == "composite") && offActionByAcc[member.ID] != "stop" {
				continue
			}
			if client := w.clientForAccount(member); client != nil {
				mCopy := member
				effectiveShutdown := shutdownMode
				if rg.Mode == "composite" && mCopy.PreferredStopMode == "" && !strings.HasPrefix(mCopy.SpotStrategy, "Spot") && !strings.EqualFold(mCopy.InstanceChargeType, "PrePaid") {
					effectiveShutdown = "StopCharging"
				}
				if _, err := w.stopInstancePreferred(ctx, client, &mCopy, effectiveShutdown, false); err != nil {
					stopErrs = append(stopErrs, fmt.Sprintf("%s: %v", member.InstanceID, err))
					w.Store.AddLog("warning", fmt.Sprintf("编排组 [%s] 目标已就绪，下班实例 %s 停机失败: %v", rg.Name, member.InstanceID, err))
				} else {
					_ = w.Store.SetInstanceStatus(member.ID, "Stopping")
					_ = w.Store.SetSetting(quietWindowKey(member.ID), "stop")
					w.markRotationAwaiting(rg.ID, now)
					w.Store.AddLog("info", fmt.Sprintf("编排组 [%s] 下班停机实例: %s", rg.Name, member.InstanceID))
				}
			}
		}
	}

	if switched {
		domainLabel := firstNonEmpty(strings.Join(rg.BoundDomains, ", "), rg.DomainRecord, "未绑定")
		w.Store.AddLog("info", fmt.Sprintf("编排组 [%s] %s", rg.Name, switchReason))
		w.dispatchEvent(ctx, notify.Event{
			Title:   "编排组切换通知",
			Summary: fmt.Sprintf("[%s] %s", rg.Name, switchReason),
			Text: fmt.Sprintf("【ECS 控制台】编排组切换通知\n编排组: %s (%s)\n当前值班: %s (%s)\n公网 IP: %s\n绑定域名: %s\n说明: %s",
				rg.Name, rg.Mode, accountLabel(target), target.InstanceID, targetIP, domainLabel, switchReason),
		})
	}
	if len(stopErrs) > 0 {
		return "", fmt.Errorf("目标已就绪，旧实例停机失败: %s", strings.Join(stopErrs, "; "))
	}
	if switched {
		return switchReason, nil
	}
	if noChangeNote != "" {
		return noChangeNote, nil
	}
	return "当前值班实例未变化: " + accountLabel(target), nil
}

func (w *Worker) syncRotationDNS(ctx context.Context, rg app.RotationGroup, ips []string) error {
	return w.syncRotationDNSWithIPv6(ctx, rg, ips, nil)
}

func (w *Worker) syncRotationDNSWithIPv6(ctx context.Context, rg app.RotationGroup, ips, explicitIPv6s []string) error {
	if !w.ddnsCanSyncExplicit() {
		return fmt.Errorf("请先在「系统设置 -> 域名解析」中配置根域名与 DNS 服务商凭据")
	}
	var recs []app.DNSRecord
	if w.Store != nil {
		recs, _ = w.Store.ListDNSRecordsForTarget("group", rg.ID)
	}
	primaryTTL := 0
	for _, r := range recs {
		if strings.EqualFold(r.Record, rg.DomainRecord) {
			primaryTTL = r.TTL
			break
		}
	}
	if err := w.syncDNSWithTTL(ctx, rg.DomainRecord, ips, rg.DNSProxied, primaryTTL); err != nil {
		return err
	}
	if len(ips) > 0 && len(recs) > 0 && w.ddnsCanSyncExplicit() {
		nowTime := time.Now()
		now := nowTime.Unix()
		joined := strings.Join(ips, ",")
		var ipv6s []string
		loadedIPv6 := false
		loadIPv6 := func() []string {
			if loadedIPv6 {
				return ipv6s
			}
			loadedIPv6 = true
			if len(explicitIPv6s) > 0 {
				ipv6s = append([]string(nil), explicitIPv6s...)
				return ipv6s
			}
			if rg.ActiveAccountID > 0 && w.Store != nil {
				accounts, _ := w.Store.LoadAccounts(false)
				accMap := make(map[int64]app.Account, len(accounts))
				for _, item := range accounts {
					accMap[item.ID] = item
				}
				ipv6s = w.groupDesiredDNSIPv6s(rg, accMap, nowTime, 0)
			} else if fb := validPublicIPv6(rg.FallbackIP); fb != "" && (rg.Phase == "all_exhausted" || rg.Phase == "budget_exhausted" || rg.Phase == "composite_exhausted") {
				ipv6s = []string{fb}
			}
			return ipv6s
		}
		for _, r := range recs {
			recType := normalizeDNSRecordType(r.RecordType)
			if strings.EqualFold(r.Record, rg.DomainRecord) && recType == "A" {
				_ = w.Store.UpdateDNSRecordSyncDual(r.ID, joined, "", "ok", "", now, r.LastIP != joined || r.LastAt == 0)
				continue
			}
			if strings.EqualFold(r.Record, rg.DomainRecord) && recType == "BOTH" {
				v6 := loadIPv6()
				if len(v6) == 0 {
					_ = w.Store.UpdateDNSRecordSyncDual(r.ID, joined, "", "ok", dnsBothMissingIPv6Note, now, r.LastIP != joined || r.LastAt == 0)
					continue
				}
				joined6 := strings.Join(v6, ",")
				if err6 := w.syncDNSAAAAWithTTL(ctx, r.Record, v6, r.Proxied, r.TTL); err6 != nil {
					_ = w.Store.UpdateDNSRecordSyncDual(r.ID, joined, "", "error", "IPv4 已同步，AAAA 同步失败: "+err6.Error(), now, true)
				} else {
					_ = w.Store.UpdateDNSRecordSyncDual(r.ID, joined, joined6, "ok", "", now, r.LastIP != joined || r.LastIPv6 != joined6 || r.LastAt == 0)
				}
				continue
			}
			var v6 []string
			if recType != "A" {
				v6 = loadIPv6()
			}
			_ = w.syncDNSRecordWithTargets(
				ctx, r, ips, v6, true, now,
				"目标暂无可用 IP，保留原解析记录",
				"目标暂无可用公网 IPv6，保留原解析记录",
				"目标暂无可用 IP，保留原解析记录",
			)
		}
	}
	return nil
}
