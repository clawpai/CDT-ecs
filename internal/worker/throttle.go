package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/notify"
	"github.com/clawpai/CDT-ecs/internal/store"
)

// ThrottleRecord stores the original public bandwidth before pre-cutoff auto-throttling
// so it can be restored automatically on the 1st of next month or manually with 1 click.
type ThrottleRecord struct {
	OrigBandwidth   int     `json:"origBandwidth"`
	ThrottledTo     int     `json:"throttledTo"`
	Month           string  `json:"month"`
	At              int64   `json:"at"`
	Source          string  `json:"source,omitempty"`
	TriggerPct      float64 `json:"triggerPct,omitempty"`
	EIPAllocationID string  `json:"eipAllocationId,omitempty"`
}

func ThrottleKey(accountID int64) string {
	return fmt.Sprintf("throttle_orig_%d", accountID)
}

func ReadThrottleRecord(st *store.Store, accountID int64) *ThrottleRecord {
	if st == nil || accountID <= 0 {
		return nil
	}
	raw := strings.TrimSpace(st.GetSetting(ThrottleKey(accountID), ""))
	if raw == "" {
		return nil
	}
	var rec ThrottleRecord
	if err := json.Unmarshal([]byte(raw), &rec); err != nil || rec.OrigBandwidth <= 0 {
		return nil
	}
	return &rec
}

func ClearThrottleRecord(st *store.Store, accountID int64) error {
	if st == nil || accountID <= 0 {
		return nil
	}
	return st.SetSetting(ThrottleKey(accountID), "")
}

// ApplyAutoThrottle temporarily lowers an instance's public bandwidth peak when
// pool usage crosses the opt-in pre-cutoff warning percentage (auto_throttle_percent)
// while still below the hard cutoff threshold, stretching the remaining traffic buffer
// so high-speed burst tasks cannot overshoot before shutdown confirmation lands.
func (w *Worker) ApplyAutoThrottle(ctx context.Context, client cloud.Client, account *app.Account, now time.Time, usagePercent, threshold float64, source string) (bool, error) {
	if w == nil || w.Store == nil || client == nil || account == nil || account.ID <= 0 {
		return false, nil
	}
	if w.Store.GetSetting("auto_throttle_enabled", "0") != "1" {
		return false, nil
	}
	if w.passive(account.ID, now) || w.Store.Fixed(account.ID) {
		return false, nil
	}
	trigPct := numberValue(w.Store.GetSetting("auto_throttle_percent", "85"))
	if trigPct <= 0 || trigPct >= threshold || usagePercent < trigPct || usagePercent >= threshold {
		return false, nil
	}
	if source == "CDT" && isEarlyMonthRollover(now) && !w.corroboratedDay1Usage(*account, now, trigPct) {
		return false, nil
	}
	targetMbps := int(numberValue(w.Store.GetSetting("auto_throttle_mbps", "50")))
	if targetMbps < 1 || targetMbps > 200 {
		targetMbps = 50
	}
	adv, ok := client.(cloud.AdvancedInstanceClient)
	if !ok {
		return false, nil
	}
	month := app.BillingNow(now).Format("2006-01")

	var curCopy app.Account
	var origBw, effTarget int
	acted, actErr := func() (bool, error) {
		w.Store.ActionMu.Lock()
		defer w.Store.ActionMu.Unlock()

		if w.passive(account.ID, now) || w.Store.Fixed(account.ID) {
			return false, nil
		}
		if w.Store.GetSetting("auto_throttle_enabled", "0") != "1" {
			return false, nil
		}
		cur, err := w.Store.Account(account.ID, false)
		if err != nil || cur == nil {
			return false, nil
		}
		if cur.InstanceStatus != "Running" || cur.SoftBreakerState != "" || cur.CloudPresence == "missing" || w.Store.AccountHasCriticalEIPSwitch(cur.ID) {
			return false, nil
		}
		// Shared Bandwidth Package cannot be modified via per-EIP ModifyEipAddressAttribute.
		obs := w.Store.Observation(cur.ID)
		if strings.HasPrefix(obs.Mode, "共享带宽") {
			return false, nil
		}
		if strings.EqualFold(cur.PublicIPMode, "eip") && strings.TrimSpace(cur.EIPAllocationID) == "" {
			return false, nil
		}
		effTarget = targetMbps
		if err := cloud.ValidateBandwidth(*cur, effTarget, obs.Mode); err != nil {
			return false, err
		}
		if cur.InternetBandwidth <= effTarget {
			return false, nil
		}
		if existing := ReadThrottleRecord(w.Store, cur.ID); existing != nil && existing.Month == month {
			return false, nil
		}

		origBw = cur.InternetBandwidth
		rpcCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
		err = adv.ModifyBandwidth(rpcCtx, cur.RegionID, cur.InstanceID, cur.PublicIPMode, cur.EIPAllocationID, effTarget)
		cancel()
		if err != nil {
			// Throttle errors are non-fatal; rate-limit log noise per month/day.
			if w.Store.AlertOnce(fmt.Sprintf("auto_throttle_err_%d", cur.ID), 3600, now) {
				w.Store.AddLog("warning", fmt.Sprintf("临近阈值自动限速跳过 [%s]: %v", cur.InstanceID, err))
			}
			return false, err
		}

		eipAllocID := ""
		if strings.EqualFold(cur.PublicIPMode, "eip") {
			eipAllocID = strings.TrimSpace(cur.EIPAllocationID)
		}
		rec := ThrottleRecord{
			OrigBandwidth:   origBw,
			ThrottledTo:     effTarget,
			Month:           month,
			At:              now.Unix(),
			Source:          source,
			TriggerPct:      trigPct,
			EIPAllocationID: eipAllocID,
		}
		raw, _ := json.Marshal(rec)
		_ = w.Store.SetSetting(ThrottleKey(cur.ID), string(raw))
		_ = w.Store.UpdateNetwork(cur.ID, map[string]any{"internet_max_bandwidth_out": effTarget})
		account.InternetBandwidth = effTarget
		curCopy = *cur
		w.Store.AddLog("warning", fmt.Sprintf("已触发临近阈值自动限速缓冲: %s (%d Mbps → %d Mbps, 用量 %.1f%%, 来源: %s)", cur.InstanceID, origBw, effTarget, usagePercent, fallbackStr(source, "监控")))
		return true, nil
	}()
	if actErr != nil || !acted {
		return acted, actErr
	}
	w.dispatchEvent(ctx, notify.Event{
		Title:     "临近阈值自动限速缓冲",
		Summary:   fmt.Sprintf("%s 已从 %d Mbps 降至 %d Mbps（当前 %.1f%%）", accountLabel(curCopy), origBw, effTarget, usagePercent),
		AccountID: accountLabel(curCopy),
		Text: fmt.Sprintf("【ECS 控制台】临近阈值自动限速缓冲\n实例: %s (%s)\n区域: %s\n当前流量占比: %.2f%%（触发线 %.0f%% / 熔断线 %.0f%%）\n带宽调整: %d Mbps → %d Mbps\n说明: 已临时降速拉长保护缓冲，次月 1 日账单清零后自动恢复原带宽，也可在实例详情中一键恢复。\n时间: %s",
			accountLabel(curCopy), curCopy.InstanceID, curCopy.RegionID, usagePercent, trigPct, threshold, origBw, effTarget, app.BillingNow(now).Format("2006-01-02 15:04:05")),
	})
	return true, nil
}

// RestoreThrottledBandwidth restores an auto-throttled instance's original public bandwidth peak.
func RestoreThrottledBandwidth(ctx context.Context, st *store.Store, client cloud.Client, account *app.Account) (int, error) {
	if st == nil || client == nil || account == nil || account.ID <= 0 {
		return 0, fmt.Errorf("参数无效")
	}
	adv, ok := client.(cloud.AdvancedInstanceClient)
	if !ok {
		return 0, fmt.Errorf("当前云客户端不支持调整带宽")
	}
	st.ActionMu.Lock()
	defer st.ActionMu.Unlock()

	rec := ReadThrottleRecord(st, account.ID)
	if rec == nil || rec.OrigBandwidth <= 0 {
		return 0, fmt.Errorf("该实例当前未处于自动限速状态")
	}
	cur, err := st.Account(account.ID, false)
	if err != nil || cur == nil {
		return 0, fmt.Errorf("实例不存在")
	}
	if cur.CloudPresence == "missing" || cur.InstanceStatus == "Releasing" || st.AccountHasCriticalEIPSwitch(cur.ID) {
		return 0, fmt.Errorf("实例当前状态暂不支持恢复带宽")
	}
	if rec.EIPAllocationID != "" && cur.EIPAllocationID != rec.EIPAllocationID {
		_ = ClearThrottleRecord(st, cur.ID)
		return 0, fmt.Errorf("实例绑定 EIP 已变更（原 %s，现 %s），已清理过期限速记录", rec.EIPAllocationID, cur.EIPAllocationID)
	}
	origBw := rec.OrigBandwidth
	if origBw < 1 || origBw > 1000 {
		return 0, fmt.Errorf("已记录的原带宽值无效 (%d)", origBw)
	}
	if err := cloud.ValidateBandwidth(*cur, origBw, st.Observation(cur.ID).Mode); err != nil {
		return 0, err
	}
	rpcCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	err = adv.ModifyBandwidth(rpcCtx, cur.RegionID, cur.InstanceID, cur.PublicIPMode, cur.EIPAllocationID, origBw)
	cancel()
	if err != nil {
		return 0, fmt.Errorf("恢复原带宽失败: %w", err)
	}
	_ = st.UpdateNetwork(cur.ID, map[string]any{"internet_max_bandwidth_out": origBw})
	_ = ClearThrottleRecord(st, cur.ID)
	account.InternetBandwidth = origBw
	st.AddLog("info", fmt.Sprintf("已恢复自动限速前的原公网带宽: %s → %d Mbps", cur.InstanceID, origBw))
	return origBw, nil
}

func (w *Worker) autoRecoverThrottledBandwidths(ctx context.Context, now time.Time) {
	if w == nil || w.Store == nil {
		return
	}
	bjNow := app.BillingNow(now)
	curMonth := bjNow.Format("2006-01")
	accounts, err := w.Store.LoadAccounts(false)
	if err != nil {
		return
	}
	for i := range accounts {
		a := &accounts[i]
		if w.passive(a.ID, now) || a.CloudPresence == "missing" || a.InstanceStatus == "Releasing" {
			continue
		}
		if a.InstanceStatus == "Stopped" && !strings.EqualFold(a.PublicIPMode, "eip") {
			continue
		}
		rec := ReadThrottleRecord(w.Store, a.ID)
		if rec == nil || rec.Month == curMonth {
			continue
		}
		client := w.clientForAccount(*a)
		if client == nil {
			continue
		}
		origBw, rErr := RestoreThrottledBandwidth(ctx, w.Store, client, a)
		if rErr != nil {
			if w.Store.AlertOnce(fmt.Sprintf("throttle_restore_err_%d", a.ID), 3600, now) {
				w.Store.AddLog("warning", fmt.Sprintf("月初自动恢复原带宽失败 [%s]: %v", a.InstanceID, rErr))
			}
			continue
		}
		w.dispatchEvent(ctx, notify.Event{
			Title:     "月初自动恢复原带宽",
			Summary:   fmt.Sprintf("%s 已恢复原公网带宽 %d Mbps", accountLabel(*a), origBw),
			AccountID: accountLabel(*a),
			Text:      fmt.Sprintf("【ECS 控制台】月初自动恢复原带宽\n实例: %s (%s)\n区域: %s\n恢复带宽: %d Mbps\n时间: %s", accountLabel(*a), a.InstanceID, a.RegionID, origBw, bjNow.Format("2006-01-02 15:04:05")),
		})
	}
}

func fallbackStr(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return v
}

// poolNearThresholdPercent returns the highest known billing-pool usage percentage
// across CMS siblings, shared CDT cache, and online local probes so near-threshold
// cloud polling accelerates accurately even when multiple instances share one pool.
func (w *Worker) poolNearThresholdPercent(account app.Account, now time.Time) float64 {
	if w == nil || w.Store == nil || w.Store.Fixed(account.ID) {
		return 0
	}
	limit := w.Store.PoolLimit(account)
	if limit <= 0 {
		return 0
	}
	cycle := app.BillingNow(now).Format("2006-01")
	_, accCycle := accountTrafficCycle(now, account.TrafficResetDay)
	best := 0.0
	if validTraffic(account.TrafficUsed) && account.TrafficAPIStatus != "error" && account.TrafficAPIStatus != "unknown" && (account.TrafficBillingMonth == "" || account.TrafficBillingMonth == accCycle) {
		best = account.TrafficUsed
	}
	if scope := w.Store.PoolKeyForAccount(account); scope != "" {
		if cached, ok := w.Store.GetSharedBillingCache(scope, "cdt_traffic", cycle, 30*time.Minute); ok {
			if n, valid := cacheTraffic(cached); valid && n > best {
				best = n
			}
		}
	}
	if probeTotal, _, err := w.Store.ProbePool(account); err == nil && validTraffic(probeTotal) && probeTotal > best {
		if ProbeGuardValid(probeTotal, best, limit, best > 0) {
			best = probeTotal
		}
	}
	// Also sum non-fixed CMS siblings in the same shared pool.
	if account.GroupKey != "" {
		poolID := w.poolID(account)
		if siblings, err := w.Store.LoadAccounts(false); err == nil {
			sum := 0.0
			seen := map[string]bool{}
			for _, sib := range siblings {
				if sib.CloudPresence == "missing" || sib.InstanceID == "" || w.Store.Fixed(sib.ID) {
					continue
				}
				if w.poolID(sib) != poolID {
					continue
				}
				id := sib.RegionID + "|" + sib.InstanceID
				if seen[id] {
					continue
				}
				seen[id] = true
				_, sibCycle := accountTrafficCycle(now, sib.TrafficResetDay)
				if validTraffic(sib.TrafficUsed) && sib.TrafficAPIStatus != "fallback_cdt" && sib.TrafficAPIStatus != "error" && sib.TrafficAPIStatus != "unknown" && (sib.TrafficBillingMonth == "" || sib.TrafficBillingMonth == sibCycle) {
					sum += sib.TrafficUsed
				}
			}
			if sum > best {
				best = sum
			}
		}
	}
	_ = strconv.IntSize
	return best / limit * 100
}
