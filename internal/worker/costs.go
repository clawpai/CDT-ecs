package worker

import (
	"context"
	"encoding/json"
	"fmt"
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
	if w.Store == nil {
		return false
	}
	v := strings.TrimSpace(w.Store.GetSetting("auto_rate", ""))
	if v == "" || v == "1" {
		return true
	}
	if v != "0" {
		return false
	}
	if w.Store.GetSetting("fx_manual", "0") == "1" {
		return false
	}
	src := strings.TrimSpace(w.Store.GetSetting("fx_source", ""))
	if src != "" && src != app.DefaultFXSource {
		return false
	}
	date := strings.TrimSpace(w.Store.GetSetting("fx_date", ""))
	if date != "" && date != app.DefaultFXDate {
		return false
	}
	rate := strings.TrimSpace(w.Store.GetSetting("usd_rate", ""))
	if rate != "" && rate != fmt.Sprintf("%.4f", app.DefaultUSDRate) {
		return false
	}
	return true
}

func (w *Worker) refreshFXIfDue(ctx context.Context, now time.Time) {
	if w.Store == nil {
		return
	}
	now = app.BillingNow(now)
	if w.autoRateEnabled() && w.Store.AlertOnce("fx_try", 21600, now) {
		if err := w.fetchRate(ctx, now); err != nil {
			w.Store.AddLog("warning", "参考汇率未更新，沿用上一次有效值")
		}
	}
}

func (w *Worker) refreshCosts(ctx context.Context, now time.Time) {
	now = app.BillingNow(now)
	w.refreshFXIfDue(ctx, now)
	if w.Store.GetSetting("enable_billing", "0") != "1" || w.Store.GetSetting("cost_history", "0") != "1" && w.Store.GetSetting("cost_alerts", "0") != "1" {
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
		syncKey := "bill_sync_ok_" + owner
		lastOK, _ := strconv.ParseInt(w.Store.GetSetting(syncKey, "0"), 10, 64)
		if lastOK > 0 && now.Unix()-lastOK < 21600 {
			continue
		}
		failKey := "bill_sync_fail_" + owner
		lastFail, _ := strconv.ParseInt(w.Store.GetSetting(failKey, "0"), 10, 64)
		if lastFail > 0 && now.Unix()-lastFail < 1800 {
			continue
		}
		api, ok := w.clientForAccount(a).(interface {
			CostItems(context.Context, string, string) ([]cloud.BillingDetail, error)
		})
		if !ok {
			continue
		}
		allOK := true
		for d := 0; d <= 3; d++ {
			day := now.AddDate(0, 0, -d).Format("2006-01-02")
			inner, cancel := context.WithTimeout(ctx, 12*time.Second)
			rows, err := api.CostItems(inner, a.SiteType, day)
			cancel()
			if err != nil {
				allOK = false
				if w.Store.AlertOnce(failKey, 1800, now) {
					w.Store.AddLog("warning", "每日费用未更新，请检查实例账单读取权限")
				}
				break
			}
			if len(rows) > 0 {
				if err := w.SaveCostDay(ctx, day, owner, rows); err != nil {
					w.Store.AddLog("warning", "日账单保存失败")
				}
			}
		}
		// Only record the 6h cooldown AFTER CostItems actually succeeds so transient
		// errors retry after the 30-minute backoff instead of stalling for 6 hours.
		if allOK {
			_ = w.Store.SetSetting(syncKey, strconv.FormatInt(now.Unix(), 10))
			_ = w.Store.SetSetting(failKey, "0")
		}
	}
}
func (w *Worker) fetchRate(ctx context.Context, now time.Time) error {
	if w.Store == nil {
		return nil
	}
	fetchCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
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
	}
	if strings.TrimSpace(w.Store.GetSetting("auto_rate", "")) != "1" {
		updates["auto_rate"] = "1"
	}
	return w.Store.SetSettings(updates)
}
func (w *Worker) SaveCostDay(ctx context.Context, day, owner string, items []cloud.BillingDetail) error {
	sums := map[string]map[string]float64{}
	for _, b := range items {
		if b.Date != "" && b.Date != day {
			continue
		}
		if b.Currency != "USD" && b.Currency != "CNY" {
			return fmt.Errorf("币种未知")
		}
		if sums[b.Currency] == nil {
			sums[b.Currency] = map[string]float64{}
		}
		sums[b.Currency][b.Category()] += b.Amount
	}
	for code, parts := range sums {
		total := 0.0
		for _, v := range parts {
			total += v
		}
		raw, _ := json.Marshal(parts)
		_, err := w.Store.DB.Exec("INSERT OR REPLACE INTO cost_days VALUES(?,?,?,?,?,?)", day, owner, code, total, string(raw), time.Now().Unix())
		if err != nil {
			return err
		}
		if w.Store.GetSetting("cost_alerts", "0") != "1" || day < app.BillingNow(time.Now()).AddDate(0, 0, -3).Format("2006-01-02") {
			continue
		}
		if amount := parts["CDT 公网付费"]; amount > 0 && w.Store.AlertOnce("paid_"+owner+day+code, 7*86400, time.Now()) {
			w.signal(ctx, "CDT 费用提醒", fmt.Sprintf("%s 公网已出账 %.4f %s", day, amount, code))
		}
		var count int
		var avg float64
		spikePct, _ := strconv.ParseFloat(strings.TrimSpace(w.Store.GetSetting("bill_spike_pct", "200")), 64)
		if spikePct < 120 {
			spikePct = 200
		}
		mult := spikePct / 100.0
		if w.Store.DB.QueryRow("SELECT COUNT(*),coalesce(avg(cost),0) FROM cost_days WHERE owner=? AND currency=? AND day>=date(?,'-7 days') AND day<?", owner, code, day, day).Scan(&count, &avg) == nil && count >= 3 && avg > 0 && total > avg*mult && w.Store.AlertOnce("anomaly_"+owner+day+code, 7*86400, time.Now()) {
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
	}
	return nil
}
