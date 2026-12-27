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
	"github.com/clawpai/CDT-ecs/internal/store"
)

var fetchLiveUSDToCNY = app.FetchLiveUSDToCNY

func (w *Worker) autoRateEnabled() bool {
	if w == nil || w.Store == nil {
		return false
	}
	return app.AutoRateEffective(w.Store.GetSetting)
}

func (w *Worker) refreshFXIfDue(ctx context.Context, now time.Time) {
	if w == nil || w.Store == nil {
		return
	}
	now = app.BillingNow(now)
	if !w.autoRateEnabled() {
		return
	}
	nowUnix := now.Unix()
	lastOK, _ := strconv.ParseInt(strings.TrimSpace(w.Store.GetSetting("fx_try", "0")), 10, 64)
	if lastOK > 0 && nowUnix >= lastOK && nowUnix-lastOK < 21600 {
		return
	}
	lastFail, _ := strconv.ParseInt(strings.TrimSpace(w.Store.GetSetting("fx_fail", "0")), 10, 64)
	if lastFail > 0 && nowUnix >= lastFail && nowUnix-lastFail < 900 {
		return
	}
	if err := w.fetchRate(ctx, now); err != nil {
		_ = w.Store.SetSetting("fx_fail", strconv.FormatInt(nowUnix, 10))
		w.Store.AddLog("warning", "参考汇率未更新，沿用上一次有效值")
	}
}

type billingWindow struct {
	Day, Policy, Key string
	Next             int64
	OK               bool
}

func (w *Worker) refreshCosts(ctx context.Context, now time.Time) {
	now = app.BillingNow(now)
	w.refreshFXIfDue(ctx, now)
	if w.Store.GetSetting("enable_billing", "0") != "1" || (w.Store.GetSetting("cost_history", "0") != "1" && w.Store.GetSetting("cost_alerts", "0") != "1" && w.costGuardAction() == "notify_only") {
		return
	}
	all, err := w.Store.LoadAccounts(false)
	if err != nil {
		return
	}
	seenOwners := map[string]bool{}
	for _, a := range all {
		if ctx.Err() != nil {
			return
		}
		owner := w.Store.Owner(a.AccessKeyID)
		if owner == "" {
			owner = store.Fingerprint("key:" + a.AccessKeyID)
		}
		if seenOwners[owner] {
			continue
		}
		seenOwners[owner] = true
		api, ok := w.clientForAccount(a).(interface {
			CostItems(context.Context, string, string) ([]cloud.BillingDetail, error)
		})
		if !ok {
			continue
		}
		// Four rotating slots bound state even on long-lived installations.
		// A failed backfill must not suppress today's guard or invalidate the
		// other successful dates. Do not silently try another credential.
		allOK, attempted := true, false
		for d := 0; d <= 3; d++ {
			if ctx.Err() != nil {
				return
			}
			date := now.AddDate(0, 0, -d)
			day := date.Format("2006-01-02")
			// Use the billing calendar day, including before 08:00 Beijing.
			dayNumber := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC).Unix() / 86400
			slot := "bill_window_" + store.Fingerprint(owner) + "_" + strconv.FormatInt(dayNumber%4, 10)
			var state billingWindow
			_ = json.Unmarshal([]byte(w.Store.GetSetting(slot, "")), &state)
			policy := "history"
			if d == 0 {
				policy = fmt.Sprintf("%s/%t/%s/%s/%s", w.costGuardAction(), w.DryRun(), w.Store.GetSetting("cost_guard_daily_usd", ""), w.Store.GetSetting("cost_guard_daily_cny", ""), w.Store.GetSetting("bill_spike_pct", ""))
			}
			if state.Day == day && state.Policy == policy && state.Key == store.Fingerprint(a.AccessKeyID) && state.Next > now.Unix() {
				if !state.OK {
					allOK = false
				}
				continue
			}
			attempted = true
			retryKey := "bill_action_retry_" + owner
			if d == 0 {
				_ = w.Store.SetSetting(retryKey, "")
			}
			inner, cancel := context.WithTimeout(ctx, 12*time.Second)
			rows, err := api.CostItems(inner, a.SiteType, day)
			cancel()
			if err == nil && len(rows) > 0 {
				err = w.SaveCostDay(ctx, day, owner, rows)
			}
			retryAction := d == 0 && w.Store.GetSetting(retryKey, "") == day
			ok := err == nil && !retryAction
			next := now.Add(6 * time.Hour)
			if !ok || (d == 0 && len(rows) == 0 && w.costGuardAction() != "notify_only") {
				next = now.Add(30 * time.Minute)
			}
			if !ok {
				allOK = false
				if err != nil && w.Store.AlertOnce("warn_cost_"+store.Fingerprint(owner+day), 1800, now) {
					w.Store.AddLog("warning", fmt.Sprintf("日账单 %s 未更新 [%s]，30 分钟后重试：%s", day, store.Fingerprint(a.AccessKeyID)[:8], app.RedactLogMessage(err.Error())))
				}
			}
			state = billingWindow{Day: day, Policy: policy, Key: store.Fingerprint(a.AccessKeyID), Next: next.Unix(), OK: ok}
			raw, _ := json.Marshal(state)
			if err := w.Store.SetSetting(slot, string(raw)); err != nil {
				allOK = false
				w.Store.AddLog("warning", "费用同步进度保存失败")
			}
		}
		if allOK && attempted {
			if err := w.Store.SetSettings(map[string]string{"bill_sync_ok_" + owner: strconv.FormatInt(now.Unix(), 10), "bill_sync_fail_" + owner: "0"}); err != nil {
				w.Store.AddLog("warning", "费用同步成功时间保存失败")
			}
		}
	}
}

func (w *Worker) fetchRate(ctx context.Context, now time.Time) error {
	if w.Store == nil {
		return nil
	}
	fetchCtx, cancel := context.WithTimeout(ctx, 22*time.Second)
	defer cancel()
	q, err := fetchLiveUSDToCNY(fetchCtx, now)
	if err != nil {
		return err
	}
	w.Store.ActionMu.Lock()
	defer w.Store.ActionMu.Unlock()
	if !w.autoRateEnabled() {
		return nil
	}
	updates := map[string]string{
		"usd_rate":  fmt.Sprintf("%.4f", q.Rate),
		"fx_date":   q.Date,
		"fx_source": q.Source,
		"fx_try":    strconv.FormatInt(now.Unix(), 10),
		"fx_fail":   "0",
	}
	if strings.TrimSpace(w.Store.GetSetting("auto_rate", "")) != "1" {
		updates["auto_rate"] = "1"
	}
	return w.Store.SetSettings(updates)
}

func isValidISOCurrency(code string) bool {
	if len(code) != 3 {
		return false
	}
	for i := 0; i < 3; i++ {
		if code[i] < 'A' || code[i] > 'Z' {
			return false
		}
	}
	return true
}

// ArchiveCostDay is for cached bill detail views. Reading a report never
// authorizes a control action, even with a daily guard enabled.
func (w *Worker) ArchiveCostDay(ctx context.Context, day, owner string, items []cloud.BillingDetail) error {
	return w.saveCostDay(ctx, day, owner, items, false)
}
func (w *Worker) SaveCostDay(ctx context.Context, day, owner string, items []cloud.BillingDetail) error {
	return w.saveCostDay(ctx, day, owner, items, true)
}
func (w *Worker) saveCostDay(ctx context.Context, day, owner string, items []cloud.BillingDetail, live bool) error {
	if _, err := time.Parse("2006-01-02", day); err != nil {
		return fmt.Errorf("账单日期无效")
	}
	sums := map[string]map[string]float64{}
	for _, b := range items {
		if math.IsInf(b.Amount, 0) || math.IsNaN(b.Amount) {
			return fmt.Errorf("金额无效")
		}
		if b.Date != "" && b.Date != day {
			return fmt.Errorf("账单日期与请求不符")
		}
		code := strings.TrimSpace(b.Currency)
		if !isValidISOCurrency(code) {
			return fmt.Errorf("币种未知")
		}
		if sums[code] == nil {
			sums[code] = map[string]float64{}
		}
		sums[code][b.Category()] += b.Amount
	}
	if len(sums) == 0 {
		return fmt.Errorf("未获取到目标日期的有效账单")
	}
	tx, err := w.Store.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now()
	totals := map[string]float64{}
	for code, parts := range sums {
		for _, value := range parts {
			totals[code] += value
		}
		raw, err := json.Marshal(parts)
		if err != nil {
			return err
		}
		statement := "INSERT OR IGNORE INTO cost_days VALUES(?,?,?,?,?,?)"
		if live {
			statement = "INSERT OR REPLACE INTO cost_days VALUES(?,?,?,?,?,?)"
		}
		if math.IsNaN(totals[code]) || math.IsInf(totals[code], 0) {
			return fmt.Errorf("日费用合计异常")
		}
		if _, err = tx.ExecContext(ctx, statement, day, owner, code, totals[code], string(raw), now.Unix()); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if !live {
		return nil
	}
	for code, parts := range sums {
		w.checkCostAlerts(ctx, day, owner, code, totals[code], parts, now)
	}
	return nil
}

func (w *Worker) checkCostAlerts(ctx context.Context, day, owner, code string, total float64, parts map[string]float64, now time.Time) {
	if w == nil || w.Store == nil {
		return
	}
	bjNow := app.BillingNow(now)
	if day < bjNow.AddDate(0, 0, -3).Format("2006-01-02") {
		return
	}
	alertsEnabled := w.Store.GetSetting("cost_alerts", "0") == "1"
	guardAction := w.costGuardAction()
	if !alertsEnabled && guardAction == "notify_only" {
		return
	}
	if alertsEnabled {
		if amount := parts["CDT 公网付费"]; amount > 0 && w.Store.AlertOnce("paid_"+owner+day+code, 7*86400, now) {
			w.signal(ctx, "CDT 费用提醒", fmt.Sprintf("%s 公网已出账 %.4f %s", day, amount, code))
		}
	}
	var count int
	var avg float64
	spikePct, _ := strconv.ParseFloat(strings.TrimSpace(w.Store.GetSetting("bill_spike_pct", "200")), 64)
	if spikePct < 120 {
		spikePct = 200
	}
	mult := spikePct / 100.0
	anomaly := w.Store.DB.QueryRow("SELECT COUNT(*),coalesce(avg(cost),0) FROM cost_days WHERE owner=? AND currency=? AND day>=date(?,'-7 days') AND day<?", owner, code, day, day).Scan(&count, &avg) == nil && count >= 3 && avg > 0 && total > avg*mult
	if anomaly && alertsEnabled && w.Store.AlertOnce("anomaly_"+owner+day+code, 7*86400, now) {
		type catPair struct {
			name string
			val  float64
		}
		ranked := make([]catPair, 0, len(parts))
		for k, v := range parts {
			if v > 0 {
				ranked = append(ranked, catPair{name: k, val: v})
			}
		}
		sort.Slice(ranked, func(i, j int) bool { return ranked[i].val > ranked[j].val })
		topStr := ""
		if len(ranked) > 0 {
			lim := min(3, len(ranked))
			var topParts []string
			for i := 0; i < lim; i++ {
				topParts = append(topParts, fmt.Sprintf("%s %.3f %s", ranked[i].name, ranked[i].val, code))
			}
			topStr = "；主要构成：" + strings.Join(topParts, "、")
		}
		w.signal(ctx, "日费用异常突增", fmt.Sprintf("%s 消费 %.3f %s，达到近 7 日日均 (%.3f %s) 的 %.0f%%%s", day, total, code, avg, code, total/avg*100, topStr))
	}
	capLimit := w.costGuardDailyCap(code)
	capExceeded := capLimit > 0 && total >= capLimit
	if capExceeded && alertsEnabled && w.Store.AlertOnce("cost_cap_"+owner+day+code, 7*86400, now) {
		w.signal(ctx, "日费用超限预警", fmt.Sprintf("%s 消费 %.3f %s，已达到每日上限 %.2f %s", day, total, code, capLimit, code))
	}
	if day == bjNow.Format("2006-01-02") && (guardAction == "throttle_5m" || guardAction == "stop_charging") && (capExceeded || anomaly) {
		w.executeCostGuard(ctx, owner, day, code, guardAction, total, capLimit, avg, capExceeded, anomaly, now)
	}
}
