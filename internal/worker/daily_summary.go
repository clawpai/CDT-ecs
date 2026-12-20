package worker

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/notify"
)

const (
	dailyTrafficEnabledSetting = "notify_daily_enabled"
	dailyTrafficTimeSetting    = "notify_daily_time"
	dailyTrafficLastDate       = "notify_daily_last_date"
)

func (w *Worker) runDailyTrafficSummary(ctx context.Context, now time.Time) {
	if w.Store.GetSetting(dailyTrafficEnabledSetting, "0") != "1" {
		return
	}
	now = app.BillingNow(now)
	reportTime, err := time.ParseInLocation("15:04", w.Store.GetSetting(dailyTrafficTimeSetting, "00:00"), now.Location())
	if err != nil {
		w.Store.AddLog("warning", "每日流量摘要时间配置无效")
		return
	}
	scheduled := time.Date(now.Year(), now.Month(), now.Day(), reportTime.Hour(), reportTime.Minute(), 0, 0, now.Location())
	if now.Before(scheduled) {
		return
	}
	reportDay := now.AddDate(0, 0, -1)
	reportDate := reportDay.Format("2006-01-02")
	if w.Store.GetSetting(dailyTrafficLastDate, "") == reportDate {
		return
	}

	settings := w.Store.Settings()
	cfg := notify.ConfigFromSettings(settings, w.Store.OpenSecret)
	if !hasConfiguredNotificationChannel(cfg) {
		return
	}
	event, err := w.dailyTrafficEventAt(ctx, reportDay, now)
	if err != nil {
		w.Store.AddLog("warning", "每日流量摘要生成失败: "+err.Error())
		return
	}
	if err := w.dispatchEvent(ctx, event); err != nil {
		return
	}
	if err := w.Store.SetSetting(dailyTrafficLastDate, reportDate); err != nil {
		w.Store.AddLog("warning", "每日流量摘要发送状态保存失败: "+err.Error())
	}
}

func hasConfiguredNotificationChannel(cfg notify.EventConfig) bool {
	_, barkKey := notify.NormalizeBarkEndpoint(cfg.BarkServerURL, cfg.BarkDeviceKey)
	return (cfg.EmailEnabled && cfg.Email != "" && cfg.SMTPHost != "") ||
		(cfg.TelegramEnabled && cfg.TelegramToken != "" && cfg.TelegramChatID != "") ||
		(cfg.WebhookEnabled && cfg.WebhookURL != "") ||
		(cfg.BarkEnabled && barkKey != "")
}

func (w *Worker) dailyTrafficEvent(ctx context.Context, reportDay time.Time) (notify.Event, error) {
	return w.dailyTrafficEventAt(ctx, reportDay, time.Now())
}

func (w *Worker) dailyTrafficEventAt(ctx context.Context, reportDay, now time.Time) (notify.Event, error) {
	reportDay = app.BillingNow(reportDay)
	nowBJ := app.BillingNow(now)
	accounts, err := w.Store.LoadAccounts(false)
	if err != nil {
		return notify.Event{}, err
	}
	groups, err := w.Store.LoadGroups()
	if err != nil {
		return notify.Event{}, err
	}

	complete := true
	cmsLines := make([]string, 0)
	dayStart := time.Date(reportDay.Year(), reportDay.Month(), reportDay.Day(), 0, 0, 0, 0, reportDay.Location())
	dayEnd := dayStart.AddDate(0, 0, 1)
	for _, account := range accounts {
		if account.InstanceID == "" || account.CloudPresence == "missing" || account.TrafficAPIStatus == "fallback_cdt" {
			continue
		}
		if account.TrafficAPIStatus == "error" {
			complete = false
			cmsLines = append(cmsLines, fmt.Sprintf("- %s：数据不可用", accountLabel(account)))
			continue
		}
		client := w.clientForAccount(account)
		if dailyClient, ok := client.(cloud.DailyTrafficClient); ok {
			bytes, points, err := dailyClient.GetInstanceDailyTraffic(
				ctx,
				account.RegionID,
				account.InstanceID,
				account.PublicIP,
				dayStart.UnixMilli(),
				dayEnd.UnixMilli(),
			)
			if err != nil {
				complete = false
				cmsLines = append(cmsLines, fmt.Sprintf("- %s：数据不可用", accountLabel(account)))
				continue
			}
			if points == 0 {
				complete = false
				cmsLines = append(cmsLines, fmt.Sprintf("- %s：数据不足", accountLabel(account)))
				continue
			}
			cmsLines = append(cmsLines, fmt.Sprintf("- %s：%.2f GB", accountLabel(account), bytes/(1024*1024*1024)))
			continue
		}

		traffic, ok, deltaErr := w.Store.DailyTrafficDelta(account.ID, reportDay)
		if deltaErr != nil {
			return notify.Event{}, deltaErr
		}
		if !ok {
			complete = false
			cmsLines = append(cmsLines, fmt.Sprintf("- %s：数据不足", accountLabel(account)))
			continue
		}
		cmsLines = append(cmsLines, fmt.Sprintf("- %s：%.2f GB", accountLabel(account), traffic))
	}
	if len(cmsLines) == 0 {
		cmsLines = append(cmsLines, "- 暂无有效 CMS 实例采样")
	}

	cdtLines := make([]string, 0, len(groups))
	billingLines := make([]string, 0, len(groups))
	expiryLines := make([]string, 0)
	// Use reportDay's billing cycle so the 1st-of-month summary reflects the prior month accurately.
	cycle := reportDay.Format("2006-01")
	enableBilling := w.Store.GetSetting("enable_billing", "0") == "1"

	seen := map[string]bool{}
	billed := map[string]bool{}
	for _, group := range groups {
		// Collect billing summary independently of CDT pool deduplication so a second
		// billing account sharing a pool ID is never skipped.
		if enableBilling {
			scopeKey := app.BillingScopeKey(group.AccessKeyID, group.SiteType)
			identity := app.AccountBillingIdentity(group.Owner, group.AccessKeyID, group.SiteType)
			if !billed[identity] {
				billed[identity] = true
				balStr, costStr, rdStr := "--", "--", ""
				balCur := map[bool]string{true: "USD", false: "CNY"}[app.NormalizeSiteType(group.SiteType) == "international"]
				costCur := balCur
				if cached, ok := w.Store.GetSharedBillingCache(scopeKey, "balance", "", 24*time.Hour); ok {
					balStr = fmt.Sprintf("%.2f", numberValue(cached["balance"]))
					if c := stringValue(cached["currency"]); c != "" {
						balCur = c
					}
				}
				if cached, ok := w.Store.GetSharedBillingCache(scopeKey, "bill_overview", cycle, 24*time.Hour); ok && ValidBillingOverviewCache(cached, group.SiteType) {
					costStr = fmt.Sprintf("%.3f", numberValue(cached["monthly_cost"]))
					if c := firstNonEmpty(stringValue(cached["cost_currency"]), stringValue(cached["currency"])); c != "" {
						costCur = c
					}
					if app.NormalizeSiteType(group.SiteType) == "international" {
						if rd := numberValue(cached["round_down_discount"]); rd != 0 {
							rdStr = fmt.Sprintf("（官方抹零 %.4f）", rd)
						}
					}
				}
				if balStr != "--" || costStr != "--" {
					billingLines = append(billingLines, fmt.Sprintf("- %s：余额 %s %s / %s消费 %s %s%s", groupLabel(group), balStr, balCur, cycle, costStr, costCur, rdStr))
				}
			}
		}

		if id := group.PoolID(); id != "" && seen[id] {
			continue
		} else {
			seen[id] = true
		}
		group.MaxTraffic = w.Store.PoolLimit(app.Account{GroupKey: group.GroupKey, MaxTraffic: group.MaxTraffic})
		isDay1Rollover := nowBJ.Day() == 1 && reportDay.AddDate(0, 0, 1).Format("2006-01-02") == nowBJ.Format("2006-01-02")
		if isDay1Rollover {
			var traffic float64
			var found bool
			if cdtScope := group.PoolID(); cdtScope != "" {
				if cached, ok := w.Store.GetSharedBillingCache(cdtScope, "cdt_traffic", cycle, 48*time.Hour); ok {
					traffic, found = cacheTraffic(cached)
				}
			}
			if !found {
				for _, acc := range accounts {
					if acc.CloudPresence != "missing" && (acc.GroupKey == group.GroupKey || (acc.AccessKeyID == group.AccessKeyID && acc.RegionID == group.RegionID)) {
						if cached, ok := w.Store.GetBillingCache(acc.ID, "cdt_traffic", cycle, 48*time.Hour); ok {
							if n, valid := cacheTraffic(cached); valid {
								traffic, found = n, true
								break
							}
						}
					}
				}
			}
			if !found {
				complete = false
				cdtLines = append(cdtLines, fmt.Sprintf("- %s：数据不可用", groupLabel(group)))
			} else if group.MaxTraffic > 0 {
				cdtLines = append(cdtLines, fmt.Sprintf("- %s：%.2f GB/%g GB", groupLabel(group), traffic, group.MaxTraffic))
			} else {
				complete = false
				cdtLines = append(cdtLines, fmt.Sprintf("- %s：%.2f GB/额度未设置", groupLabel(group), traffic))
			}
			continue
		}
		client := w.Cloud
		if w.CloudFactory != nil {
			client = w.CloudFactory(group)
		}
		if client == nil {
			complete = false
			cdtLines = append(cdtLines, fmt.Sprintf("- %s：数据不可用", groupLabel(group)))
			continue
		}
		traffic, trafficErr := client.GetTraffic(ctx, group.RegionID)
		if trafficErr != nil {
			complete = false
			cdtLines = append(cdtLines, fmt.Sprintf("- %s：数据不可用", groupLabel(group)))
		} else if group.MaxTraffic > 0 {
			cdtLines = append(cdtLines, fmt.Sprintf("- %s：%.2f GB/%g GB", groupLabel(group), traffic, group.MaxTraffic))
		} else {
			complete = false
			cdtLines = append(cdtLines, fmt.Sprintf("- %s：%.2f GB/额度未设置", groupLabel(group), traffic))
		}
	}
	if len(cdtLines) == 0 {
		cdtLines = append(cdtLines, "- 暂无有效 CDT 账号数据")
	}

	// Highlight PrePaid instances expiring within 14 days.
	for _, a := range accounts {
		if a.ExpiredTime != "" && strings.EqualFold(a.InstanceChargeType, "PrePaid") {
			if exp, ok := cloud.ParseAliyunTime(a.ExpiredTime); ok && exp.After(nowBJ) {
				days := int(math.Ceil(exp.Sub(nowBJ).Hours() / 24))
				if days >= 0 && days <= 14 {
					expiryLines = append(expiryLines, fmt.Sprintf("- %s：包年包月剩余约 %d 天到期 (%s)", accountLabel(a), days, app.BillingNow(exp).Format("2006-01-02")))
				}
			}
		}
	}

	status := "完整"
	if !complete {
		status = "不完整"
	}
	sections := []string{
		fmt.Sprintf("昨日流量摘要（%s）", reportDay.Format("2006-01-02")),
		"",
		"CMS 实例昨日消耗流量：",
		strings.Join(cmsLines, "\n"),
		"",
		"CDT 账号流量已使用：",
		strings.Join(cdtLines, "\n"),
	}
	if len(billingLines) > 0 {
		sections = append(sections, "", "账户余额与当期消费：", strings.Join(billingLines, "\n"))
	}
	if len(expiryLines) > 0 {
		sections = append(sections, "", "即将到期提醒（14 天内）：", strings.Join(expiryLines, "\n"))
	}
	sections = append(sections, "", "数据状态："+status)
	text := strings.Join(sections, "\n")
	return notify.Event{
		Title:   "每日流量摘要",
		Summary: fmt.Sprintf("昨日流量摘要（%s）", reportDay.Format("2006-01-02")),
		Text:    text,
		Fields: map[string]string{
			"report_date": reportDay.Format("2006-01-02"),
			"data_status": status,
		},
	}, nil
}

func groupLabel(group app.AccountGroup) string {
	if strings.TrimSpace(group.Remark) != "" {
		return group.Remark
	}
	if strings.TrimSpace(group.AccessKeyID) != "" {
		return group.AccessKeyID
	}
	return group.RegionID
}
