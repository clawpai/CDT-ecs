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
	"github.com/clawpai/CDT-ecs/internal/notify"
	"github.com/clawpai/CDT-ecs/internal/store"
)

func dutyStartKey(groupID int64) string {
	return fmt.Sprintf("rot_duty_start_%d", groupID)
}

func parseDutyStart(raw string) (accountID int64, ts int64, ok bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, 0, false
	}
	parts := strings.Split(raw, ":")
	if len(parts) != 2 {
		return 0, 0, false
	}
	aid, err1 := strconv.ParseInt(strings.TrimSpace(parts[0]), 10, 64)
	t, err2 := strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 64)
	if err1 != nil || err2 != nil || aid <= 0 || t <= 0 {
		return 0, 0, false
	}
	return aid, t, true
}

// GetRotationDutyElapsedHours returns continuous duty hours for rg.ActiveAccountID.
func GetRotationDutyElapsedHours(st *store.Store, rg app.RotationGroup, now time.Time) float64 {
	if rg.ActiveAccountID <= 0 {
		return 0
	}
	var startTS int64
	if st != nil {
		if aid, ts, ok := parseDutyStart(st.GetSetting(dutyStartKey(rg.ID), "")); ok && aid == rg.ActiveAccountID {
			startTS = ts
		}
	}
	if startTS <= 0 && rg.LastSwitchAt > 0 {
		startTS = rg.LastSwitchAt
	}
	if startTS <= 0 {
		return 0
	}
	elapsed := now.Sub(time.Unix(startTS, 0)).Hours()
	if elapsed < 0 || math.IsNaN(elapsed) || math.IsInf(elapsed, 0) {
		return 0
	}
	return math.Round(elapsed*100) / 100
}

func (w *Worker) getDutyStart(rg app.RotationGroup, now time.Time) int64 {
	if rg.ActiveAccountID <= 0 {
		return 0
	}
	if w.Store != nil {
		if aid, ts, ok := parseDutyStart(w.Store.GetSetting(dutyStartKey(rg.ID), "")); ok && aid == rg.ActiveAccountID && ts > 0 {
			return ts
		}
	}
	if rg.LastSwitchAt > 0 {
		return rg.LastSwitchAt
	}
	ts := now.Unix()
	w.setDutyStart(rg.ID, rg.ActiveAccountID, ts)
	return ts
}

func (w *Worker) setDutyStart(groupID, accountID, ts int64) {
	if w.Store == nil || groupID <= 0 {
		return
	}
	if accountID <= 0 || ts <= 0 {
		_ = w.Store.SetSetting(dutyStartKey(groupID), "")
		return
	}
	_ = w.Store.SetSetting(dutyStartKey(groupID), fmt.Sprintf("%d:%d", accountID, ts))
}

// EvaluateCompositeRotationNow triggers an immediate composite OR/AND condition evaluation.
func (w *Worker) EvaluateCompositeRotationNow(ctx context.Context, groupID int64) (string, error) {
	return w.runManualRotationAction(ctx, groupID, false, true)
}

type compositeEvalResult struct {
	target       app.Account
	switchReason string
	noChangeNote string
	nextSwitchAt int64
	nextEvalAt   int64
	slotKey      string
	handled      bool
	handledMsg   string
	handledErr   error
}

func compositeMemberLabel(a app.Account) string {
	if s := strings.TrimSpace(a.CustomName); s != "" {
		return s
	}
	if s := strings.TrimSpace(a.InstanceName); s != "" {
		return s
	}
	if s := strings.TrimSpace(a.Remark); s != "" {
		return s
	}
	return accountLabel(a)
}

func formatCompositeDuration(elapsedHours, limitHours float64) string {
	if limitHours >= 24 && math.Mod(limitHours, 24) < 1e-6 {
		return fmt.Sprintf("本轮值班 %.1f/%.1f 天", elapsedHours/24.0, limitHours/24.0)
	}
	return fmt.Sprintf("本轮值班 %.1f/%.1f 小时", elapsedHours, limitHours)
}

func pickCompositeLowestUsage(
	eligible []app.Account,
	poolSnaps map[int64]balanceTrafficSnapshot,
	budgetSnaps map[int64]budgetSnapshot,
	stalled map[int64]bool,
	hasTraffic, hasBudget bool,
	trafficLimit, budgetLimit float64,
) app.Account {
	cp := make([]app.Account, len(eligible))
	copy(cp, eligible)
	sort.SliceStable(cp, func(i, j int) bool {
		ai, aj := cp[i], cp[j]
		si, sj := stalled[ai.ID], stalled[aj.ID]
		if si != sj {
			return !si
		}
		if hasTraffic && !hasBudget {
			ti, tj := poolSnaps[ai.ID], poolSnaps[aj.ID]
			if ti.available != tj.available {
				return ti.available
			}
			if math.Abs(ti.remaining-tj.remaining) > 1e-6 {
				return ti.remaining > tj.remaining
			}
			return ti.used < tj.used
		}
		if hasBudget && !hasTraffic {
			bi, bj := budgetSnaps[ai.ID], budgetSnaps[aj.ID]
			if bi.available != bj.available {
				return bi.available
			}
			if math.Abs(bi.effective-bj.effective) > 1e-6 {
				return bi.effective < bj.effective
			}
			return bi.postedCost < bj.postedCost
		}
		// Both traffic and budget caps enabled: compare normalized utilization ratio ascending.
		ti, tj := poolSnaps[ai.ID], poolSnaps[aj.ID]
		bi, bj := budgetSnaps[ai.ID], budgetSnaps[aj.ID]
		availI := ti.available || bi.available
		availJ := tj.available || bj.available
		if availI != availJ {
			return availI
		}
		score := func(t balanceTrafficSnapshot, b budgetSnapshot) float64 {
			sum := 0.0
			n := 0.0
			if t.available && trafficLimit > 0 {
				sum += t.used / trafficLimit
				n++
			}
			if b.available && budgetLimit > 0 {
				sum += b.effective / budgetLimit
				n++
			}
			if n == 0 {
				return math.MaxFloat64
			}
			return sum / n
		}
		ri, rj := score(ti, bi), score(tj, bj)
		if math.Abs(ri-rj) > 1e-6 {
			return ri < rj
		}
		if math.Abs(ti.remaining-tj.remaining) > 1e-6 {
			return ti.remaining > tj.remaining
		}
		return bi.effective < bj.effective
	})
	return cp[0]
}

func (w *Worker) stopCompositeIdleMembers(ctx context.Context, rg app.RotationGroup, members []app.Account, now time.Time, shutdownMode string, reason string) error {
	anyStopped := false
	for _, member := range members {
		if w.passive(member.ID, now) || member.InstanceStatus != "Running" {
			continue
		}
		if client := w.clientForAccount(member); client != nil {
			mCopy := member
			effectiveShutdown := shutdownMode
			if mCopy.PreferredStopMode == "" && !strings.HasPrefix(mCopy.SpotStrategy, "Spot") && !strings.EqualFold(mCopy.InstanceChargeType, "PrePaid") {
				effectiveShutdown = "StopCharging"
			}
			if _, err := w.stopInstancePreferred(ctx, client, &mCopy, effectiveShutdown, false); err != nil {
				return fmt.Errorf("复合红线停机失败 (%s): %w", member.InstanceID, err)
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

func (w *Worker) handleCompositeAllExhausted(
	ctx context.Context,
	rg app.RotationGroup,
	allMembers []app.Account,
	targetCurr string,
	now time.Time,
	shutdownMode string,
	sim bool,
) (string, bool, error) {
	action := strings.ToLower(strings.TrimSpace(rg.Plan.CompositeExhaustedAction))
	if action == "" {
		action = "stop_all"
	}
	if action == "keep_lowest" {
		return "", false, nil
	}
	caps := make([]string, 0, 2)
	if rg.Plan.TriggerTrafficGB > 0 {
		caps = append(caps, fmt.Sprintf("流量 %.1f GB", rg.Plan.TriggerTrafficGB))
	}
	if rg.Plan.TriggerBudgetLimit > 0 {
		caps = append(caps, fmt.Sprintf("月费 %.2f %s", rg.Plan.TriggerBudgetLimit, targetCurr))
	}
	capDesc := strings.Join(caps, " / ")
	reason := fmt.Sprintf("全组成员均已触达复合月度红线（%s），已执行全组省钱停机保护", capDesc)
	if sim {
		msg, err := w.simulateGroup(rg, reason)
		return msg, true, err
	}
	if err := w.stopCompositeIdleMembers(ctx, rg, allMembers, now, shutdownMode, reason); err != nil {
		return "", true, err
	}
	_ = w.Store.UpdateRotationRuntimeMeta(rg.ID, 0, 0, "budget_exhausted")
	if rg.DomainRecord != "" && rg.FallbackIP != "" {
		reason += "，共享域名已切换至备用 IP"
		if err := w.syncRotationDNS(ctx, rg, []string{rg.FallbackIP}); err != nil {
			return "", true, err
		}
	}
	if rg.ActiveAccountID != 0 || rg.LastSwitchNote != reason {
		_ = w.Store.UpdateRotationActive(rg.ID, 0, reason, now)
		w.setDutyStart(rg.ID, 0, 0)
		w.Store.AddLog("warning", fmt.Sprintf("复合编排组 [%s] %s", rg.Name, reason))
		if w.Store.AlertOnce(fmt.Sprintf("composite_all_exhausted_%d_%s", rg.ID, app.BillingNow(now).Format("2006-01")), 31*24*3600, now) {
			w.dispatchEvent(ctx, notify.Event{
				Title:   "复合轮换全员超限停机",
				Summary: fmt.Sprintf("编排组 %s 全员已触达复合红线（%s）", rg.Name, capDesc),
				Text:    fmt.Sprintf("【ECS 控制台】复合条件轮换全员停机保护\n编排组: %s\n说明: %s\n次月北京时间 1 日将自动重置并恢复轮换。\n时间: %s", rg.Name, reason, app.BillingNow(now).Format("2006-01-02 15:04:05")),
			})
		}
	}
	return reason, true, nil
}

func (w *Worker) evaluateCompositeGroup(
	ctx context.Context,
	rg app.RotationGroup,
	eligible []app.Account,
	preHealthEligible []app.Account,
	allMembers []app.Account,
	poolSnapByAcc map[int64]balanceTrafficSnapshot,
	offActionByAcc map[int64]string,
	currentIdx int,
	now time.Time,
	shutdownMode string,
	sim, forceNext, forceBalance bool,
) compositeEvalResult {
	hasTraffic := rg.Plan.TriggerTrafficGB > 0
	hasDuration := rg.Plan.TriggerDurationHours > 0
	hasBudget := rg.Plan.TriggerBudgetLimit > 0
	hasMonthlyCap := hasTraffic || hasBudget
	logic := strings.ToLower(strings.TrimSpace(rg.Plan.TriggerLogic))
	if logic != "and" {
		logic = "or"
	}
	logicCN := "或"
	if logic == "and" {
		logicCN = "并"
	}

	slotKey := fmt.Sprintf("comp:%s", app.BillingNow(now).Format("2006-01-02"))
	if !hasTraffic && !hasDuration && !hasBudget {
		return compositeEvalResult{
			slotKey:    slotKey,
			handled:    true,
			handledMsg: "复合条件编排组未配置触发条件，保持现状",
		}
	}
	stalled := w.loadStallState(rg.ID, slotKey).StalledIDs

	var budgetSnaps map[int64]budgetSnapshot
	targetCurr := "USD"
	if hasBudget {
		rgCopy := rg
		rgCopy.Plan.BudgetLimit = rg.Plan.TriggerBudgetLimit
		budgetSnaps = w.collectBudgetSnapshots(ctx, rgCopy, preHealthEligible, allMembers, now, forceBalance)
		targetCurr = w.budgetTargetCurrency(rgCopy, allMembers)
	}

	trafficHit := func(id int64) bool {
		if !hasTraffic {
			return false
		}
		sn, ok := poolSnapByAcc[id]
		return ok && sn.available && sn.used >= rg.Plan.TriggerTrafficGB
	}
	budgetHit := func(id int64) bool {
		if !hasBudget {
			return false
		}
		sn, ok := budgetSnaps[id]
		if !ok {
			return false
		}
		if sn.available && sn.effective >= rg.Plan.TriggerBudgetLimit {
			return true
		}
		// Keep previously confirmed monthly exhaustion during transient BSS errors in the same month.
		return sn.exhausted
	}
	memberMonthlyExhausted := func(id int64) bool {
		if !hasMonthlyCap {
			return false
		}
		if logic == "and" {
			if hasTraffic && !trafficHit(id) {
				return false
			}
			if hasBudget && !budgetHit(id) {
				return false
			}
			return true
		}
		return (hasTraffic && trafficHit(id)) || (hasBudget && budgetHit(id))
	}

	allConfirmedMonthlyExhausted := hasMonthlyCap && len(preHealthEligible) > 0
	if allConfirmedMonthlyExhausted {
		for _, a := range preHealthEligible {
			if !memberMonthlyExhausted(a.ID) {
				allConfirmedMonthlyExhausted = false
				break
			}
		}
	}

	trafficConfirmedFresh := func(id int64) bool {
		if !hasTraffic {
			return true
		}
		sn, ok := poolSnapByAcc[id]
		return ok && sn.available && sn.used < rg.Plan.TriggerTrafficGB
	}
	budgetConfirmedFresh := func(id int64) bool {
		if !hasBudget {
			return true
		}
		sn, ok := budgetSnaps[id]
		return ok && sn.available && !sn.exhausted && sn.effective < rg.Plan.TriggerBudgetLimit
	}
	confirmedNotMonthlyExhausted := func(id int64) bool {
		if !hasMonthlyCap {
			return true
		}
		if logic == "and" {
			return (hasTraffic && trafficConfirmedFresh(id)) || (hasBudget && budgetConfirmedFresh(id))
		}
		return trafficConfirmedFresh(id) && budgetConfirmedFresh(id)
	}

	safeToWakeFromExhausted := func(id int64) bool {
		if rg.Phase != "budget_exhausted" || !hasMonthlyCap {
			return true
		}
		return confirmedNotMonthlyExhausted(id)
	}

	var dutyStart int64
	elapsedHours := 0.0
	durationHit := false
	if currentIdx >= 0 {
		dutyStart = w.getDutyStart(rg, now)
		if dutyStart > 0 {
			elapsedHours = now.Sub(time.Unix(dutyStart, 0)).Hours()
			if elapsedHours < 0 || math.IsNaN(elapsedHours) || math.IsInf(elapsedHours, 0) {
				elapsedHours = 0
			}
		}
		durationHit = hasDuration && elapsedHours >= rg.Plan.TriggerDurationHours
	}

	durationSec := int64(math.Round(rg.Plan.TriggerDurationHours * 3600))

	formatMetrics := func(id int64, includeDuration bool) string {
		parts := make([]string, 0, 3)
		if hasTraffic {
			if sn, ok := poolSnapByAcc[id]; ok && sn.available {
				parts = append(parts, fmt.Sprintf("流量 %.1f/%.1f GB", sn.used, rg.Plan.TriggerTrafficGB))
			} else {
				parts = append(parts, "流量 待确认")
			}
		}
		if hasDuration && includeDuration {
			parts = append(parts, formatCompositeDuration(elapsedHours, rg.Plan.TriggerDurationHours))
		}
		if hasBudget {
			if sn, ok := budgetSnaps[id]; ok && sn.available {
				parts = append(parts, fmt.Sprintf("月费 %.3f/%.2f %s", sn.effective, rg.Plan.TriggerBudgetLimit, targetCurr))
			} else if sn.currencyIncompatible {
				parts = append(parts, fmt.Sprintf("月费 币种不兼容 (%s/%s)", sn.currency, targetCurr))
			} else if sn.exhausted {
				parts = append(parts, fmt.Sprintf("月费 已达 %.2f %s", rg.Plan.TriggerBudgetLimit, targetCurr))
			} else {
				parts = append(parts, "月费 待确认")
			}
		}
		return strings.Join(parts, " · ")
	}

	formatTriggeredReasons := func(id int64) string {
		parts := make([]string, 0, 3)
		if hasTraffic && trafficHit(id) {
			sn := poolSnapByAcc[id]
			parts = append(parts, fmt.Sprintf("流量 %.1f/%.1f GB", sn.used, rg.Plan.TriggerTrafficGB))
		}
		if hasDuration && durationHit {
			parts = append(parts, formatCompositeDuration(elapsedHours, rg.Plan.TriggerDurationHours))
		}
		if hasBudget && budgetHit(id) {
			sn := budgetSnaps[id]
			if sn.available {
				parts = append(parts, fmt.Sprintf("月费 %.3f/%.2f %s", sn.effective, rg.Plan.TriggerBudgetLimit, targetCurr))
			} else {
				parts = append(parts, fmt.Sprintf("月费 已达 %.2f %s", rg.Plan.TriggerBudgetLimit, targetCurr))
			}
		}
		if stalled[id] {
			parts = append(parts, "实例异常")
		}
		if len(parts) == 0 {
			return formatMetrics(id, true)
		}
		return strings.Join(parts, " · ")
	}

	handleExhausted := func() compositeEvalResult {
		if msg, handled, err := w.handleCompositeAllExhausted(ctx, rg, allMembers, targetCurr, now, shutdownMode, sim); handled {
			return compositeEvalResult{
				slotKey:    slotKey,
				handled:    true,
				handledMsg: msg,
				handledErr: err,
			}
		}
		best := pickCompositeLowestUsage(eligible, poolSnapByAcc, budgetSnaps, stalled, hasTraffic, hasBudget, rg.Plan.TriggerTrafficGB, rg.Plan.TriggerBudgetLimit)
		if currentIdx >= 0 && !stalled[eligible[currentIdx].ID] && best.ID != eligible[currentIdx].ID && !(hasDuration && durationHit) {
			cur := eligible[currentIdx]
			keepCurrent := false
			if hasTraffic && !hasBudget {
				tc, tb := poolSnapByAcc[cur.ID], poolSnapByAcc[best.ID]
				if tc.available && tb.available {
					lead := tb.remaining - tc.remaining
					if math.Abs(lead) <= 1e-6 {
						lead = tc.used - tb.used
					}
					diffCap := rg.Plan.TriggerTrafficGB * 0.02
					if rg.BalanceDiffGB > 0 && rg.BalanceDiffGB < diffCap {
						diffCap = rg.BalanceDiffGB
					}
					if lead < max(1.0, diffCap) {
						keepCurrent = true
					}
				}
			} else if hasBudget && !hasTraffic {
				bc, bb := budgetSnaps[cur.ID], budgetSnaps[best.ID]
				if bc.available && bb.available {
					lead := bc.effective - bb.effective
					if lead < max(0.02, rg.Plan.TriggerBudgetLimit*0.03) {
						keepCurrent = true
					}
				}
			} else if hasTraffic && hasBudget {
				usageRatio := func(id int64) (float64, bool) {
					t, b := poolSnapByAcc[id], budgetSnaps[id]
					sum := 0.0
					n := 0.0
					if t.available && rg.Plan.TriggerTrafficGB > 0 {
						sum += t.used / rg.Plan.TriggerTrafficGB
						n++
					}
					if b.available && rg.Plan.TriggerBudgetLimit > 0 {
						sum += b.effective / rg.Plan.TriggerBudgetLimit
						n++
					}
					if n == 0 {
						return math.MaxFloat64, false
					}
					return sum / n, true
				}
				rc, okC := usageRatio(cur.ID)
				rb, okB := usageRatio(best.ID)
				if okC && okB && rc-rb < 0.03 {
					keepCurrent = true
				}
			}
			if keepCurrent {
				best = cur
			}
		}
		res := compositeEvalResult{
			target:  best,
			slotKey: slotKey,
		}
		if hasDuration {
			if best.ID != rg.ActiveAccountID {
				res.nextSwitchAt = now.Unix() + durationSec
			} else if dutyStart > 0 && !durationHit {
				res.nextSwitchAt = dutyStart + durationSec
			}
		}
		metrics := formatMetrics(best.ID, false)
		if best.ID != rg.ActiveAccountID {
			res.switchReason = fmt.Sprintf("全组成员均已触达复合红线，按保业务策略切换至最低用量节点 %s（%s）", compositeMemberLabel(best), metrics)
		} else {
			res.noChangeNote = fmt.Sprintf("全组成员均已触达复合红线，保业务模式继续维持最低用量节点 %s（%s）", compositeMemberLabel(best), metrics)
		}
		if !sim && w.Store.AlertOnce(fmt.Sprintf("composite_keep_lowest_%d_%s", rg.ID, app.BillingNow(now).Format("2006-01")), 12*3600, now) {
			w.dispatchEvent(ctx, notify.Event{
				Title:   "复合轮换全员超限提醒",
				Summary: fmt.Sprintf("编排组 %s 全员已触达复合红线（保业务模式运行中）", rg.Name),
				Text: fmt.Sprintf("【ECS 控制台】复合条件轮换全员超限\n编排组: %s\n当前维持最低用量节点: %s（%s）\n请考虑新增接力节点或调高红线。\n时间: %s",
					rg.Name, compositeMemberLabel(best), metrics, app.BillingNow(now).Format("2006-01-02 15:04:05")),
			})
		}
		return res
	}

	// 1. Manual force-next switch.
	if forceNext && currentIdx >= 0 {
		picked := eligible[(currentIdx+1)%len(eligible)]
		found := false
		for step := 1; step <= len(eligible); step++ {
			cand := eligible[(currentIdx+step)%len(eligible)]
			if !stalled[cand.ID] && !trafficHit(cand.ID) && !budgetHit(cand.ID) {
				picked = cand
				found = true
				break
			}
		}
		if !found {
			for step := 1; step <= len(eligible); step++ {
				cand := eligible[(currentIdx+step)%len(eligible)]
				if !stalled[cand.ID] && !memberMonthlyExhausted(cand.ID) {
					picked = cand
					break
				}
			}
		}
		res := compositeEvalResult{
			target:       picked,
			slotKey:      slotKey,
			switchReason: fmt.Sprintf("手动切换复合轮换节点至 %s（%s）", compositeMemberLabel(picked), formatMetrics(picked.ID, false)),
		}
		if hasDuration {
			res.nextSwitchAt = now.Unix() + durationSec
		}
		return res
	}

	// 2. Initial assignment or recovery when previous active is missing/unavailable.
	if currentIdx < 0 {
		var picked *app.Account
		for i := range eligible {
			cand := eligible[i]
			if !stalled[cand.ID] && trafficConfirmedFresh(cand.ID) && budgetConfirmedFresh(cand.ID) && safeToWakeFromExhausted(cand.ID) {
				c := cand
				picked = &c
				break
			}
		}
		if picked == nil {
			for i := range eligible {
				cand := eligible[i]
				if !stalled[cand.ID] && confirmedNotMonthlyExhausted(cand.ID) && safeToWakeFromExhausted(cand.ID) {
					c := cand
					picked = &c
					break
				}
			}
		}
		if picked == nil && hasDuration && logic == "or" && rg.Phase != "budget_exhausted" {
			for i := range eligible {
				cand := eligible[i]
				if !stalled[cand.ID] && !trafficHit(cand.ID) && !budgetHit(cand.ID) {
					c := cand
					picked = &c
					break
				}
			}
		}
		if picked != nil {
			res := compositeEvalResult{
				target:       *picked,
				slotKey:      slotKey,
				switchReason: fmt.Sprintf("复合条件(%s)选定值班节点 %s（%s）", logicCN, compositeMemberLabel(*picked), formatMetrics(picked.ID, false)),
			}
			if hasDuration {
				res.nextSwitchAt = now.Unix() + durationSec
			}
			return res
		}
		if allConfirmedMonthlyExhausted {
			return handleExhausted()
		}
		if rg.Phase == "budget_exhausted" {
			return compositeEvalResult{
				slotKey:    slotKey,
				handled:    true,
				handledMsg: "复合轮换指标待确认且当月编排组处于全员停机保护，保持省钱停机",
			}
		}
		return compositeEvalResult{
			slotKey:    slotKey,
			handled:    true,
			handledMsg: "复合轮换候选节点指标暂不可用或启动暂缓，保持现状不误切换",
		}
	}

	// 3. Evaluate active member against OR / AND conditions.
	cur := eligible[currentIdx]
	var condTriggered bool
	if logic == "and" {
		condTriggered = (!hasTraffic || trafficHit(cur.ID)) &&
			(!hasDuration || durationHit) &&
			(!hasBudget || budgetHit(cur.ID))
	} else {
		condTriggered = (hasTraffic && trafficHit(cur.ID)) ||
			(hasDuration && durationHit) ||
			(hasBudget && budgetHit(cur.ID))
	}
	activeTriggered := condTriggered || stalled[cur.ID]

	if !activeTriggered {
		res := compositeEvalResult{
			target:  cur,
			slotKey: slotKey,
		}
		if hasDuration && dutyStart > 0 && !durationHit {
			res.nextSwitchAt = dutyStart + durationSec
		}
		if logic == "and" {
			res.noChangeNote = fmt.Sprintf("复合条件(并)未同时满足：%s（保持当前值班 %s）", formatMetrics(cur.ID, true), compositeMemberLabel(cur))
		} else {
			res.noChangeNote = fmt.Sprintf("复合条件(或)均未触达：%s（保持当前值班 %s）", formatMetrics(cur.ID, true), compositeMemberLabel(cur))
		}
		return res
	}

	// Active member triggered: select next fresh standby in round-robin order (A -> B -> C -> A).
	var standby *app.Account
	for step := 1; step < len(eligible); step++ {
		cand := eligible[(currentIdx+step)%len(eligible)]
		if !stalled[cand.ID] && trafficConfirmedFresh(cand.ID) && budgetConfirmedFresh(cand.ID) && safeToWakeFromExhausted(cand.ID) {
			c := cand
			standby = &c
			break
		}
	}
	if standby == nil {
		for step := 1; step < len(eligible); step++ {
			cand := eligible[(currentIdx+step)%len(eligible)]
			if !stalled[cand.ID] && confirmedNotMonthlyExhausted(cand.ID) && safeToWakeFromExhausted(cand.ID) {
				c := cand
				standby = &c
				break
			}
		}
	}
	if standby == nil && hasDuration && logic == "or" && rg.Phase != "budget_exhausted" && (durationHit || stalled[cur.ID]) {
		for step := 1; step < len(eligible); step++ {
			cand := eligible[(currentIdx+step)%len(eligible)]
			if !stalled[cand.ID] && !trafficHit(cand.ID) && !budgetHit(cand.ID) {
				c := cand
				standby = &c
				break
			}
		}
	}

	if standby != nil {
		actionPrefix := "切换至"
		if offActionByAcc[cur.ID] == "stop" && rg.DNSMode != "round_robin" {
			actionPrefix = "省钱停机并切换至"
		}
		trigVerb := "触发"
		if logic == "and" && !stalled[cur.ID] {
			trigVerb = "全部满足"
		}
		res := compositeEvalResult{
			target:       *standby,
			slotKey:      slotKey,
			switchReason: fmt.Sprintf("复合条件(%s)%s [%s]：%s %s", logicCN, trigVerb, formatTriggeredReasons(cur.ID), actionPrefix, compositeMemberLabel(*standby)),
		}
		if hasDuration {
			res.nextSwitchAt = now.Unix() + durationSec
		}
		return res
	}

	if allConfirmedMonthlyExhausted {
		return handleExhausted()
	}

	return compositeEvalResult{
		target:       cur,
		slotKey:      slotKey,
		noChangeNote: fmt.Sprintf("复合条件(%s)已满足 [%s]，但组内暂无其他可用备机，继续由 %s 值班", logicCN, formatTriggeredReasons(cur.ID), compositeMemberLabel(cur)),
	}
}
