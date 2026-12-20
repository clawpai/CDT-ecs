package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/notify"
	"github.com/clawpai/CDT-ecs/internal/store"
)

func budgetExhaustedKey(groupID int64) string { return fmt.Sprintf("budget_exhausted_%d", groupID) }
func budgetEvalKey(groupID int64) string      { return fmt.Sprintf("budget_eval_%d", groupID) }
func billObsKey(scopeKey, cycle string) string {
	return "bill_obs_" + store.Fingerprint(scopeKey+"|"+cycle)
}

type budgetExhaustedState struct {
	Cycle     string          `json:"cycle"`
	Exhausted map[string]bool `json:"exhausted"` // keyed by AccountBillingIdentity
}

type billObservation struct {
	Cycle      string  `json:"cycle"`
	LastAmount float64 `json:"lastAmount"`
	ChangedAt  int64   `json:"changedAt"`
	ObservedAt int64   `json:"observedAt"`
}

type budgetSnapshot struct {
	identity             string
	scopeKey             string
	available            bool
	currencyIncompatible bool
	shared               bool
	currency             string
	targetCurr           string
	postedCost           float64 // in targetCurr
	unpostedEst          float64 // in targetCurr
	effective            float64 // postedCost + unpostedEst in targetCurr
	nativeSpent          float64 // in native currency
	roundDown            float64 // in native currency
	outstanding          float64 // in native currency
	dailyBurn            float64 // in native currency (<=0 if unknown)
	fetchedAt            int64
	exhausted            bool
}

func fetchBillOverviewSummary(ctx context.Context, client cloud.Client, siteType, cycle string) (*cloud.BillOverviewSummary, error) {
	if client == nil {
		return nil, fmt.Errorf("云客户端未配置")
	}
	if sc, ok := client.(cloud.BillOverviewSummaryClient); ok {
		summary, err := sc.GetBillOverviewSummary(ctx, siteType, cycle)
		if summary != nil && app.NormalizeSiteType(siteType) != "international" {
			summary.RoundDownDiscount = 0
		}
		return summary, err
	}
	if bc, ok := client.(cloud.BillingClient); ok {
		total, currency, err := bc.GetBillOverview(ctx, siteType, cycle)
		if err != nil {
			return nil, err
		}
		if currency == "" {
			if app.NormalizeSiteType(siteType) == "china" {
				currency = "CNY"
			} else {
				currency = "USD"
			}
		}
		return &cloud.BillOverviewSummary{
			Currency:       currency,
			PretaxAmount:   total,
			AfterTaxAmount: total,
			FetchedAt:      time.Now().Unix(),
		}, nil
	}
	return nil, fmt.Errorf("当前云客户端不支持账单总览查询")
}

func BillingOverviewCachePayload(s *cloud.BillOverviewSummary) map[string]any {
	if s == nil {
		return map[string]any{}
	}
	fetchedAt := s.FetchedAt
	if fetchedAt <= 0 {
		fetchedAt = time.Now().Unix()
	}
	return map[string]any{
		"monthly_cost":        s.PretaxAmount,
		"currency":            s.Currency,
		"cost_currency":       s.Currency,
		"pretax_gross":        s.PretaxGrossAmount,
		"invoice_discount":    s.InvoiceDiscount,
		"deducted_by_coupons": s.DeductedByCoupons,
		"round_down_discount": s.RoundDownDiscount,
		"pretax_amount":       s.PretaxAmount,
		"after_tax_amount":    s.AfterTaxAmount,
		"payment_amount":      s.PaymentAmount,
		"outstanding_amount":  s.OutstandingAmount,
		"by_product":          s.ByProduct,
		"fetched_at":          fetchedAt,
	}
}

func billingOverviewCachePayload(s *cloud.BillOverviewSummary) map[string]any {
	return BillingOverviewCachePayload(s)
}

func ValidBillingOverviewCache(cached map[string]any, siteType string) bool {
	if len(cached) == 0 || cached["monthly_cost"] == nil {
		return false
	}
	if app.NormalizeSiteType(siteType) == "international" && cached["cost_currency"] == nil {
		if strings.EqualFold(strings.TrimSpace(stringValue(cached["currency"])), "CNY") {
			return false
		}
	}
	return true
}

func SummaryFromBillingCache(cached map[string]any) *cloud.BillOverviewSummary {
	if len(cached) == 0 {
		return nil
	}
	cur := strings.ToUpper(strings.TrimSpace(stringValue(cached["cost_currency"])))
	if cur == "" {
		cur = strings.ToUpper(strings.TrimSpace(stringValue(cached["currency"])))
	}
	pretax := numberValue(cached["pretax_amount"])
	if cached["pretax_amount"] == nil {
		pretax = numberValue(cached["monthly_cost"])
	}
	afterTax := numberValue(cached["after_tax_amount"])
	if cached["after_tax_amount"] == nil {
		afterTax = pretax
	}
	byProd := map[string]float64{}
	if rawMap, ok := cached["by_product"].(map[string]any); ok {
		for k, v := range rawMap {
			byProd[k] = numberValue(v)
		}
	} else if rawMap, ok := cached["by_product"].(map[string]float64); ok {
		for k, v := range rawMap {
			byProd[k] = v
		}
	}
	return &cloud.BillOverviewSummary{
		Currency:          cur,
		PretaxGrossAmount: numberValue(cached["pretax_gross"]),
		InvoiceDiscount:   numberValue(cached["invoice_discount"]),
		DeductedByCoupons: numberValue(cached["deducted_by_coupons"]),
		RoundDownDiscount: numberValue(cached["round_down_discount"]),
		PretaxAmount:      pretax,
		AfterTaxAmount:    afterTax,
		PaymentAmount:     numberValue(cached["payment_amount"]),
		OutstandingAmount: numberValue(cached["outstanding_amount"]),
		ByProduct:         byProd,
		FetchedAt:         int64(numberValue(cached["fetched_at"])),
	}
}

// SummaryFromBillingCacheForSite keeps international-only billing fields from
// leaking into domestic account views. Alibaba Cloud China billing does not
// expose the international RoundDownDiscount concept.
func SummaryFromBillingCacheForSite(cached map[string]any, siteType string) *cloud.BillOverviewSummary {
	summary := SummaryFromBillingCache(cached)
	if summary != nil && app.NormalizeSiteType(siteType) != "international" {
		summary.RoundDownDiscount = 0
	}
	return summary
}

func summaryFromBillingCache(cached map[string]any) *cloud.BillOverviewSummary {
	return SummaryFromBillingCache(cached)
}

func (w *Worker) recordBillObservation(scopeKey, cycle string, amount float64, now time.Time) {
	if w.Store == nil || scopeKey == "" || cycle == "" {
		return
	}
	key := billObsKey(scopeKey, cycle)
	var obs billObservation
	if raw := w.Store.GetSetting(key, ""); raw != "" {
		_ = json.Unmarshal([]byte(raw), &obs)
	}
	if obs.Cycle != cycle || math.Abs(obs.LastAmount-amount) > 1e-6 || obs.ChangedAt <= 0 {
		obs.Cycle = cycle
		obs.LastAmount = amount
		obs.ChangedAt = now.Unix()
	}
	obs.ObservedAt = now.Unix()
	if encoded, err := json.Marshal(obs); err == nil {
		_ = w.Store.SetSetting(key, string(encoded))
	}
}

type budgetGroupAccountMeta struct {
	Limit    float64
	Currency string
}

func (w *Worker) activeBudgetRotationAccounts() map[int64]budgetGroupAccountMeta {
	return w.activeBudgetRotationAccountsAt(time.Now())
}

func (w *Worker) activeBudgetRotationAccountsAt(now time.Time) map[int64]budgetGroupAccountMeta {
	res := map[int64]budgetGroupAccountMeta{}
	if w.Store == nil {
		return res
	}
	groups, err := w.Store.ListRotationGroups()
	if err != nil {
		return res
	}
	cycle := app.BillingNow(now).Format("2006-01")
	accounts, _ := w.Store.LoadAccounts(false)
	accMap := make(map[int64]app.Account, len(accounts))
	for _, a := range accounts {
		accMap[a.ID] = a
	}
	for _, rg := range groups {
		if !rg.Enabled || rg.Phase == "budget_exhausted" {
			continue
		}
		// Do not suppress per-group budget circuit-breaker when keep_lowest (or any
		// non-stop_all exhausted group) already has every active member exhausted.
		exh := w.loadBudgetExhausted(rg.ID, cycle)
		if len(exh.Exhausted) > 0 {
			hasActiveMember := false
			allExhausted := true
			for _, m := range rg.Members {
				if m.Disabled {
					continue
				}
				acc, ok := accMap[m.AccountID]
				if !ok || acc.CloudPresence == "missing" {
					continue
				}
				hasActiveMember = true
				idKey := app.AccountBillingIdentity(w.Store.Owner(acc.AccessKeyID), acc.AccessKeyID, acc.SiteType)
				if !exh.Exhausted[idKey] {
					allExhausted = false
					break
				}
			}
			if hasActiveMember && allExhausted {
				continue
			}
		}
		var limit float64
		switch rg.Mode {
		case "budget":
			if rg.Plan.BudgetLimit <= 0 {
				continue
			}
			limit = rg.Plan.BudgetLimit
		case "composite":
			if rg.Plan.TriggerBudgetLimit <= 0 {
				continue
			}
			logic := strings.ToLower(strings.TrimSpace(rg.Plan.TriggerLogic))
			budgetAloneTriggers := logic != "and" || (rg.Plan.TriggerTrafficGB <= 0 && rg.Plan.TriggerDurationHours <= 0)
			if !budgetAloneTriggers {
				continue
			}
			limit = rg.Plan.TriggerBudgetLimit
		default:
			continue
		}
		curr := strings.ToUpper(strings.TrimSpace(rg.Plan.BudgetCurrency))
		if curr != "USD" && curr != "CNY" {
			curr = "USD"
			for _, m := range rg.Members {
				if !m.Disabled {
					if app.NormalizeSiteType(m.SiteType) == "china" {
						curr = "CNY"
					} else {
						curr = "USD"
					}
					break
				}
			}
		}
		meta := budgetGroupAccountMeta{Limit: limit, Currency: curr}
		for _, m := range rg.Members {
			if !m.Disabled {
				res[m.AccountID] = meta
			}
		}
	}
	return res
}

// RefreshGroupBillingNow forces a live balance & full bill overview fetch for one or all account groups.
func (w *Worker) RefreshGroupBillingNow(ctx context.Context, groupKey string) (int, error) {
	groups, err := w.Store.LoadGroups()
	if err != nil {
		return 0, err
	}
	accounts, _ := w.Store.LoadAccounts(false)
	accByScope := map[string][]int64{}
	for _, a := range accounts {
		if a.InstanceID == "" || a.CloudPresence == "missing" {
			continue
		}
		sk := app.BillingScopeKey(a.AccessKeyID, a.SiteType)
		accByScope[sk] = append(accByScope[sk], a.ID)
	}
	now := time.Now()
	cycle := app.BillingNow(now).Format("2006-01")
	refreshed := map[string]bool{}
	count := 0
	var lastErr error
	for _, g := range groups {
		if groupKey != "" && g.GroupKey != groupKey {
			continue
		}
		if g.AccessKeyID == "" || g.AccessKeySecret == "" {
			continue
		}
		scopeKey := app.BillingScopeKey(g.AccessKeyID, g.SiteType)
		if refreshed[scopeKey] {
			continue
		}
		refreshed[scopeKey] = true
		client := w.Cloud
		if w.CloudFactory != nil {
			client = w.CloudFactory(g)
		}
		if client == nil {
			continue
		}
		reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		if bc, ok := client.(cloud.BillingClient); ok {
			if balance, cur, bErr := bc.GetAccountBalance(reqCtx, g.SiteType); bErr == nil {
				balPayload := map[string]any{"balance": balance, "currency": cur, "fetched_at": now.Unix()}
				_ = w.Store.SetSharedBillingCache(scopeKey, "balance", "", balPayload)
				for _, aid := range accByScope[scopeKey] {
					_ = w.Store.SetBillingCache(aid, "balance", "", balPayload)
				}
			} else {
				lastErr = bErr
			}
		}
		summary, oErr := fetchBillOverviewSummary(reqCtx, client, g.SiteType, cycle)
		cancel()
		if oErr == nil && summary != nil {
			payload := billingOverviewCachePayload(summary)
			_ = w.Store.SetSharedBillingCache(scopeKey, "bill_overview", cycle, payload)
			for _, aid := range accByScope[scopeKey] {
				_ = w.Store.SetBillingCache(aid, "bill_overview", cycle, payload)
			}
			w.recordBillObservation(scopeKey, cycle, summary.PretaxAmount, now)
			count++
		} else if oErr != nil {
			lastErr = oErr
		}
	}
	if count == 0 && lastErr != nil {
		return 0, lastErr
	}
	return count, nil
}

// EvaluateBudgetRotationNow triggers an immediate budget evaluation with fresh bills.
func (w *Worker) EvaluateBudgetRotationNow(ctx context.Context, groupID int64) (string, error) {
	return w.runManualRotationAction(ctx, groupID, false, true)
}

func (w *Worker) loadBudgetExhausted(groupID int64, cycle string) budgetExhaustedState {
	var st budgetExhaustedState
	if raw := w.Store.GetSetting(budgetExhaustedKey(groupID), ""); raw != "" {
		_ = json.Unmarshal([]byte(raw), &st)
	}
	if st.Cycle != cycle || st.Exhausted == nil {
		return budgetExhaustedState{Cycle: cycle, Exhausted: map[string]bool{}}
	}
	return st
}

func (w *Worker) saveBudgetExhausted(groupID int64, st budgetExhaustedState) {
	if raw, err := json.Marshal(st); err == nil {
		_ = w.Store.SetSetting(budgetExhaustedKey(groupID), string(raw))
	}
}

// ConvertCurrencyStrict converts amount from fromCurr to toCurr using usdRate.
// It returns (converted, true) only when the conversion is explicitly supported
// (identical currencies or USD <-> CNY), and (0, false) for unsupported pairs
// such as JPY -> USD so callers never silently convert foreign currencies 1:1.
func ConvertCurrencyStrict(amount float64, fromCurr, toCurr string, usdRate float64) (float64, bool) {
	fromCurr = strings.ToUpper(strings.TrimSpace(fromCurr))
	toCurr = strings.ToUpper(strings.TrimSpace(toCurr))
	if fromCurr == "" || toCurr == "" {
		return 0, false
	}
	if fromCurr == toCurr {
		return amount, true
	}
	if !app.ValidUSDRate(usdRate) {
		usdRate = app.DefaultUSDRate
	}
	if fromCurr == "USD" && toCurr == "CNY" {
		return amount * usdRate, true
	}
	if fromCurr == "CNY" && toCurr == "USD" {
		return amount / usdRate, true
	}
	return 0, false
}

func ConvertCurrency(amount float64, fromCurr, toCurr string, usdRate float64) float64 {
	fromCurr = strings.ToUpper(strings.TrimSpace(fromCurr))
	toCurr = strings.ToUpper(strings.TrimSpace(toCurr))
	if fromCurr == "" || toCurr == "" || fromCurr == toCurr {
		return amount
	}
	if v, ok := ConvertCurrencyStrict(amount, fromCurr, toCurr, usdRate); ok {
		return v
	}
	return amount
}

// EstimateAccountDailyBurn returns the estimated daily spend (in native currency)
// from cost_days (last 3-7 days) or current-month bill elapsed days fallback.
func EstimateAccountDailyBurn(st *store.Store, owner, ak, siteType, currency string, postedMonthly float64, now time.Time) float64 {
	bj := app.BillingNow(now)
	if st != nil {
		keyOwner := strings.TrimSpace(owner)
		if keyOwner == "" && strings.TrimSpace(ak) != "" {
			keyOwner = store.Fingerprint("key:" + strings.TrimSpace(ak))
		}
		if keyOwner != "" {
			from := bj.AddDate(0, 0, -7).Format("2006-01-02")
			var count int
			var avg float64
			if err := st.DB.QueryRow(`SELECT COUNT(*), COALESCE(AVG(cost),0) FROM cost_days WHERE owner=? AND currency=? AND day>=? AND cost>0`, keyOwner, currency, from).Scan(&count, &avg); err == nil && count >= 2 && avg > 0 {
				return avg
			}
		}
	}
	elapsedDays := float64(bj.Day()-1) + float64(bj.Hour())/24.0 + float64(bj.Minute())/1440.0
	if elapsedDays >= 1 && postedMonthly > 0 {
		return postedMonthly / elapsedDays
	}
	return 0
}

// EstimateUnpostedCost conservatively estimates pending hourly charges since the
// last observed bill change (capped at 3h so stopped or idle accounts never blow up).
func EstimateUnpostedCost(st *store.Store, scopeKey, cycle string, dailyBurn float64, anyRunning bool, now time.Time) float64 {
	if !anyRunning || dailyBurn <= 0 || st == nil {
		return 0
	}
	hourly := dailyBurn / 24.0
	hours := 1.5
	if raw := st.GetSetting(billObsKey(scopeKey, cycle), ""); raw != "" {
		var obs billObservation
		if json.Unmarshal([]byte(raw), &obs) == nil && obs.Cycle == cycle && obs.ChangedAt > 0 {
			elapsed := float64(now.Unix()-obs.ChangedAt) / 3600.0
			if elapsed >= 0 {
				hours = elapsed
			}
		}
	}
	if hours > 3.0 {
		hours = 3.0
	}
	if hours < 0.25 {
		hours = 0.25
	}
	return hourly * hours
}

func (w *Worker) budgetTargetCurrency(rg app.RotationGroup, members []app.Account) string {
	if c := strings.ToUpper(strings.TrimSpace(rg.Plan.BudgetCurrency)); c == "USD" || c == "CNY" {
		return c
	}
	for _, a := range members {
		if app.NormalizeSiteType(a.SiteType) == "china" {
			return "CNY"
		}
		return "USD"
	}
	return "USD"
}

func (w *Worker) collectBudgetSnapshots(ctx context.Context, rg app.RotationGroup, members []app.Account, allMembers []app.Account, now time.Time, forceRefresh bool) map[int64]budgetSnapshot {
	bj := app.BillingNow(now)
	cycle := bj.Format("2006-01")
	usdRate := numberValue(w.Store.GetSetting("usd_rate", fmt.Sprintf("%.4f", app.DefaultUSDRate)))
	if !app.ValidUSDRate(usdRate) {
		usdRate = app.DefaultUSDRate
	}
	currSource := allMembers
	if len(currSource) == 0 {
		currSource = members
	}
	targetCurr := w.budgetTargetCurrency(rg, currSource)
	includeUnposted := rg.Plan.BudgetIncludeUnposted == nil || *rg.Plan.BudgetIncludeUnposted
	basis := strings.ToLower(strings.TrimSpace(rg.Plan.BudgetBasis))
	if basis == "" {
		basis = "pretax"
	}
	refreshMin := rg.Plan.BudgetRefreshMinutes
	if refreshMin < 5 {
		refreshMin = 15
	}
	baseTTL := time.Duration(refreshMin) * time.Minute

	// Count instances per billing identity & whether any instance in that identity is Running or Active.
	idCount := map[string]int{}
	idRunning := map[string]bool{}
	idActive := map[string]bool{}
	ownerByAcc := map[int64]string{}
	for _, a := range members {
		owner := w.Store.Owner(a.AccessKeyID)
		ownerByAcc[a.ID] = owner
		id := app.AccountBillingIdentity(owner, a.AccessKeyID, a.SiteType)
		idCount[id]++
		if a.InstanceStatus == "Running" || a.InstanceStatus == "Starting" {
			idRunning[id] = true
		}
		if a.ID == rg.ActiveAccountID {
			idActive[id] = true
		}
	}

	exhaustedSt := w.loadBudgetExhausted(rg.ID, cycle)
	byIdentity := map[string]budgetSnapshot{}
	out := make(map[int64]budgetSnapshot, len(members))

	for _, a := range members {
		owner := ownerByAcc[a.ID]
		scopeKey := app.BillingScopeKey(a.AccessKeyID, a.SiteType)
		identity := app.AccountBillingIdentity(owner, a.AccessKeyID, a.SiteType)
		if existing, ok := byIdentity[identity]; ok {
			out[a.ID] = existing
			continue
		}

		// Accelerate refresh to 5 minutes when the active member's billing identity is already >= 85% of budget limit.
		ttl := baseTTL
		if idActive[identity] && rg.Plan.BudgetLimit > 0 {
			if prev, _, ok := w.Store.GetSharedBillingCacheWithMeta(scopeKey, "bill_overview", cycle, 6*time.Hour); ok && ValidBillingOverviewCache(prev, a.SiteType) {
				prevSum := SummaryFromBillingCacheForSite(prev, a.SiteType)
				if prevSum != nil {
					prevVal := prevSum.PretaxAmount
					if basis == "outstanding" && prev["outstanding_amount"] != nil {
						prevVal = prevSum.OutstandingAmount
					}
					if conv, ok := ConvertCurrencyStrict(prevVal, prevSum.Currency, targetCurr, usdRate); ok && conv >= rg.Plan.BudgetLimit*0.85 {
						ttl = 5 * time.Minute
					}
				}
			}
		}

		var summary *cloud.BillOverviewSummary
		var fetchedAt int64
		if !forceRefresh {
			if cached, updatedAt, ok := w.Store.GetSharedBillingCacheWithMeta(scopeKey, "bill_overview", cycle, ttl); ok && ValidBillingOverviewCache(cached, a.SiteType) {
				summary = SummaryFromBillingCacheForSite(cached, a.SiteType)
				fetchedAt = updatedAt
			}
		}
		if summary == nil {
			if cli := w.clientForAccount(a); cli != nil {
				reqCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
				s, err := fetchBillOverviewSummary(reqCtx, cli, a.SiteType, cycle)
				cancel()
				if err == nil && s != nil {
					summary = s
					fetchedAt = s.FetchedAt
					if fetchedAt <= 0 {
						fetchedAt = now.Unix()
					}
					payload := billingOverviewCachePayload(s)
					_ = w.Store.SetSharedBillingCache(scopeKey, "bill_overview", cycle, payload)
					_ = w.Store.SetBillingCache(a.ID, "bill_overview", cycle, payload)
					w.recordBillObservation(scopeKey, cycle, s.PretaxAmount, now)
				}
			}
		}
		// Fallback to slightly older cache (up to 6h) before declaring unavailable,
		// so a brief BSS hiccup doesn't lose visibility.
		if summary == nil {
			if cached, updatedAt, ok := w.Store.GetSharedBillingCacheWithMeta(scopeKey, "bill_overview", cycle, 6*time.Hour); ok && ValidBillingOverviewCache(cached, a.SiteType) {
				summary = SummaryFromBillingCacheForSite(cached, a.SiteType)
				fetchedAt = updatedAt
			}
		}

		snap := budgetSnapshot{
			identity:   identity,
			scopeKey:   scopeKey,
			shared:     idCount[identity] > 1,
			targetCurr: targetCurr,
			exhausted:  exhaustedSt.Exhausted[identity],
		}
		if summary != nil {
			nativeCurr := summary.Currency
			if nativeCurr == "" {
				if app.NormalizeSiteType(a.SiteType) == "china" {
					nativeCurr = "CNY"
				} else {
					nativeCurr = "USD"
				}
			}
			nativeCost := summary.PretaxAmount
			if basis == "outstanding" {
				nativeCost = summary.OutstandingAmount
			}
			dailyBurn := EstimateAccountDailyBurn(w.Store, owner, a.AccessKeyID, a.SiteType, nativeCurr, summary.PretaxAmount, now)
			nativeUnposted := 0.0
			if includeUnposted {
				nativeUnposted = EstimateUnpostedCost(w.Store, scopeKey, cycle, dailyBurn, idRunning[identity], now)
			}
			postedInTarget, okPosted := ConvertCurrencyStrict(nativeCost, nativeCurr, targetCurr, usdRate)
			unpostedInTarget, okUnposted := ConvertCurrencyStrict(nativeUnposted, nativeCurr, targetCurr, usdRate)
			if !okPosted || !okUnposted {
				snap.available = false
				snap.currencyIncompatible = true
				snap.exhausted = false
				snap.currency = nativeCurr
				snap.nativeSpent = summary.PretaxAmount
				snap.roundDown = summary.RoundDownDiscount
				snap.outstanding = summary.OutstandingAmount
				snap.dailyBurn = dailyBurn
				snap.fetchedAt = fetchedAt
				if w.Store.AlertOnce(fmt.Sprintf("budget_curr_mismatch_%d_%s_%s", rg.ID, identity, nativeCurr), 12*3600, now) {
					w.Store.AddLog("warning", fmt.Sprintf("编排组 [%s] 成员 %s 账单币种 (%s) 与预算目标币种 (%s) 不兼容（仅支持同币种或 USD/CNY 换算），跳过预算评估以避免误触发", rg.Name, accountLabel(a), nativeCurr, targetCurr))
				}
				byIdentity[identity] = snap
				out[a.ID] = snap
				continue
			}
			effective := postedInTarget + unpostedInTarget

			snap.available = true
			snap.currency = nativeCurr
			snap.postedCost = postedInTarget
			snap.unpostedEst = unpostedInTarget
			snap.effective = effective
			snap.nativeSpent = summary.PretaxAmount
			snap.roundDown = summary.RoundDownDiscount
			snap.outstanding = summary.OutstandingAmount
			snap.dailyBurn = dailyBurn
			snap.fetchedAt = fetchedAt
			if rg.Plan.BudgetLimit > 0 {
				if postedInTarget >= rg.Plan.BudgetLimit {
					snap.exhausted = true
				} else {
					snap.exhausted = effective >= rg.Plan.BudgetLimit
				}
			}
			byIdentity[identity] = snap
		}
		out[a.ID] = snap
	}

	// Only permanently latch exhaustion on confirmed posted cost (not transient unpostedEst),
	// and clear stale latches when BudgetLimit has been raised above confirmed posted cost.
	changed := false
	for _, snap := range byIdentity {
		if !snap.available || rg.Plan.BudgetLimit <= 0 {
			continue
		}
		if snap.postedCost >= rg.Plan.BudgetLimit {
			if !exhaustedSt.Exhausted[snap.identity] {
				exhaustedSt.Exhausted[snap.identity] = true
				changed = true
			}
		} else if exhaustedSt.Exhausted[snap.identity] {
			delete(exhaustedSt.Exhausted, snap.identity)
			changed = true
		}
	}
	if changed {
		w.saveBudgetExhausted(rg.ID, exhaustedSt)
	}
	return out
}

func sortEligibleByLowestCost(eligible []app.Account, snaps map[int64]budgetSnapshot) []app.Account {
	cp := make([]app.Account, len(eligible))
	copy(cp, eligible)
	sort.SliceStable(cp, func(i, j int) bool {
		si, sj := snaps[cp[i].ID], snaps[cp[j].ID]
		if si.available != sj.available {
			return si.available
		}
		if si.exhausted != sj.exhausted {
			return !si.exhausted
		}
		if math.Abs(si.effective-sj.effective) > 1e-6 {
			return si.effective < sj.effective
		}
		return si.postedCost < sj.postedCost
	})
	return cp
}

func (w *Worker) handleAllBudgetExhausted(ctx context.Context, rg app.RotationGroup, allMembers []app.Account, snaps map[int64]budgetSnapshot, now time.Time, shutdownMode string, sim bool) (string, bool, error) {
	action := strings.ToLower(strings.TrimSpace(rg.Plan.BudgetExhaustedAction))
	if action == "" {
		action = "stop_all"
	}
	if action == "keep_lowest" {
		return "", false, nil
	}
	reason := fmt.Sprintf("全组成员均已触达单号月费红线（%.2f %s），已执行全组省钱停机保护", rg.Plan.BudgetLimit, w.budgetTargetCurrency(rg, allMembers))
	if sim {
		msg, err := w.simulateGroup(rg, reason)
		return msg, true, err
	}
	if err := w.stopGroupIdleMembers(ctx, rg, allMembers, now, shutdownMode, reason); err != nil {
		return "", true, err
	}
	_ = w.Store.UpdateRotationRuntimeMeta(rg.ID, 0, 0, "budget_exhausted")
	if rg.DomainRecord != "" {
		var ips []string
		if rg.FallbackIP != "" {
			ips = []string{rg.FallbackIP}
			reason += "，共享域名已切换至备用 IP"
		}
		if len(ips) > 0 {
			if err := w.syncRotationDNS(ctx, rg, ips); err != nil {
				return "", true, err
			}
		}
	}
	if rg.ActiveAccountID != 0 || rg.LastSwitchNote != reason {
		_ = w.Store.UpdateRotationActive(rg.ID, 0, reason, now)
		w.Store.AddLog("warning", fmt.Sprintf("预算编排组 [%s] %s", rg.Name, reason))
		if w.Store.AlertOnce(fmt.Sprintf("budget_all_exhausted_%d_%s", rg.ID, app.BillingNow(now).Format("2006-01")), 12*3600, now) {
			w.dispatchEvent(ctx, notify.Event{
				Title:   "月费预算全员达额停机",
				Summary: fmt.Sprintf("编排组 %s 全员已达单号月预算红线 %.2f", rg.Name, rg.Plan.BudgetLimit),
				Text:    fmt.Sprintf("【ECS 控制台】预算接力全员达额保护\n编排组: %s\n说明: %s\n次月北京时间 1 日将自动重置并恢复接力。\n时间: %s", rg.Name, reason, app.BillingNow(now).Format("2006-01-02 15:04:05")),
			})
		}
	}
	return reason, true, nil
}
