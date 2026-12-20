package worker

import (
	"context"
	"fmt"
	"math"
	"net"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/notify"
)

// runV3Maintenance executes low-frequency auxiliary & proactive safety tasks:
// - SG temporary rule auto-revocation & home DDNS whitelist sync
// - Traffic probe offline alerts
// - Retained old EIP >2h un-released reminder
// - PrePaid ECS / CashCoupon / ResourcePackage expiry alerts
// - ECS scheduled system history events (SystemMaintenance.*)
// - Periodic automatic orphan resource audit (every 3 days + 28th)
func (w *Worker) runV3Maintenance(ctx context.Context, accounts []app.Account, now time.Time) {
	if w.Store == nil || ctx.Err() != nil {
		return
	}
	bjNow := app.BillingNow(now)
	w.reconcileSGTempRules(ctx, accounts, now)
	w.checkProbeOfflineHealth(ctx, accounts, now)
	w.checkRetainedOldEIPs(ctx, accounts, now)
	w.checkPrePaidExpiries(ctx, accounts, bjNow)
	if w.Store.GetSetting("enable_billing", "0") == "1" {
		w.checkCouponAndPackageExpiries(ctx, bjNow)
	}
	w.checkInstanceHistoryEvents(ctx, accounts, bjNow)
	w.runScheduledOrphanAudit(ctx, bjNow)
	w.reconcileBandwidthSchedules(ctx, accounts, now)
	w.runSWASMonitor(ctx, now)
	w.runStockWatches(ctx, now)
}

func (w *Worker) reconcileSGTempRules(ctx context.Context, accounts []app.Account, now time.Time) {
	rules, err := w.Store.ListSGTempRules(0)
	if err != nil || len(rules) == 0 {
		return
	}
	accMap := make(map[int64]app.Account, len(accounts))
	for _, a := range accounts {
		accMap[a.ID] = a
	}
	nowUnix := now.Unix()
	for _, r := range rules {
		if ctx.Err() != nil {
			return
		}
		acc, ok := accMap[r.AccountID]
		if !ok {
			if stored, sErr := w.Store.Account(r.AccountID, true); sErr != nil || stored == nil || stored.IsDeleted != 0 {
				_ = w.Store.DeleteSGTempRule(r.ID)
			}
			continue
		}
		svc, isSvc := w.clientForAccount(acc).(*cloud.Service)
		if !isSvc || svc == nil {
			continue
		}
		// 1. Auto-revoke expired temporary port rule.
		if r.ExpiresAt > 0 && nowUnix >= r.ExpiresAt {
			if w.DryRun() {
				continue
			}
			revCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
			ruleID := r.RuleID
			if ruleID == "" {
				liveRules, lErr := svc.DescribeSecurityGroupRules(revCtx, r.RegionID, r.SecurityGroupID, r.Direction)
				if lErr != nil {
					w.Store.AddLog("warning", fmt.Sprintf("查询待撤销临时安全组规则 %s (%s) 失败，将在下个周期重试: %v", r.PortRange, r.CIDR, lErr))
					cancel()
					continue
				}
				var fallbackID string
				wantDesc := strings.TrimSpace(r.Description)
				for _, lr := range liveRules {
					if !strings.EqualFold(lr.Policy, "accept") {
						continue
					}
					if strings.EqualFold(lr.IPProtocol, r.IPProtocol) && lr.PortRange == r.PortRange && lr.EffectiveCIDR(r.Direction) == r.CIDR {
						gotDesc := strings.TrimSpace(lr.Description)
						if wantDesc != "" {
							if gotDesc == wantDesc {
								ruleID = lr.RuleID
								break
							}
							if gotDesc != "" {
								// Never fall back to revoking another/permanent rule whose explicit description disagrees.
								continue
							}
						}
						if fallbackID == "" {
							fallbackID = lr.RuleID
						}
					}
				}
				if ruleID == "" {
					ruleID = fallbackID
				}
			}
			if ruleID != "" {
				if err := svc.RevokeSecurityGroupRuleByIDs(revCtx, r.RegionID, r.SecurityGroupID, r.Direction, []string{ruleID}); err != nil && !cloud.IsNotFound(err) {
					w.Store.AddLog("warning", fmt.Sprintf("自动撤销临时安全组规则 %s (%s) 失败: %v", r.PortRange, r.CIDR, err))
					cancel()
					continue
				}
			}
			cancel()
			_ = w.Store.DeleteSGTempRule(r.ID)
			w.Store.AddLog("info", fmt.Sprintf("临时安全组端口已到期自动撤销：%s %s %s (%s)", accountLabel(acc), r.IPProtocol, r.PortRange, r.CIDR))
			continue
		}
		// 2. Dynamic home DDNS whitelist sync (every 5 minutes).
		if r.DDNSDomain != "" && nowUnix-r.LastSyncedAt >= 300 {
			resCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
			doh, dErr := notify.VerifyDNSOverDoH(resCtx, r.DDNSDomain, nil, false)
			cancel()
			var resolvedIP string
			if dErr == nil && doh != nil {
				for _, rep := range doh.Resolvers {
					for _, cand := range rep.ResolvedIPs {
						if ip := net.ParseIP(strings.TrimSpace(cand)); ip != nil && ip.To4() != nil && app.IsPublicRoutableIP(ip) {
							resolvedIP = ip.To4().String()
							break
						}
					}
					if resolvedIP != "" {
						break
					}
				}
			}
			if resolvedIP == "" {
				dnsCtx, dnsCancel := context.WithTimeout(ctx, 5*time.Second)
				ips, lErr := net.DefaultResolver.LookupHost(dnsCtx, r.DDNSDomain)
				dnsCancel()
				if lErr == nil {
					for _, cand := range ips {
						if ip := net.ParseIP(cand); ip != nil && ip.To4() != nil && app.IsPublicRoutableIP(ip) {
							resolvedIP = ip.To4().String()
							break
						}
					}
				}
			}
			if resolvedIP == "" {
				continue
			}
			newCIDR := resolvedIP + "/32"
			if newCIDR == r.CIDR {
				_ = w.Store.UpdateSGTempRuleSync(r.ID, r.RuleID, r.CIDR, nowUnix)
				continue
			}
			if w.DryRun() {
				continue
			}
			sgCtx, sgCancel := context.WithTimeout(ctx, 15*time.Second)
			desc := r.Description
			if desc == "" {
				desc = "ddns:" + r.DDNSDomain
			}
			authErr := svc.AuthorizeSecurityGroupRules(sgCtx, r.RegionID, r.SecurityGroupID, r.Direction, []cloud.SecurityGroupRuleSpec{
				{IPProtocol: r.IPProtocol, PortRange: r.PortRange, CIDR: newCIDR, Policy: "accept", Priority: 1, Description: desc},
			})
			if authErr == nil {
				oldRuleID := r.RuleID
				newRuleID := ""
				if liveRules, lErr := svc.DescribeSecurityGroupRules(sgCtx, r.RegionID, r.SecurityGroupID, r.Direction); lErr == nil {
					var fallbackNewID, fallbackOldID string
					wantDesc := strings.TrimSpace(desc)
					for _, lr := range liveRules {
						if !strings.EqualFold(lr.Policy, "accept") || !strings.EqualFold(lr.IPProtocol, r.IPProtocol) || lr.PortRange != r.PortRange {
							continue
						}
						eff := lr.EffectiveCIDR(r.Direction)
						gotDesc := strings.TrimSpace(lr.Description)
						descMatch := gotDesc == wantDesc
						if eff == newCIDR {
							if descMatch && newRuleID == "" {
								newRuleID = lr.RuleID
							} else if fallbackNewID == "" && (wantDesc == "" || gotDesc == "") {
								fallbackNewID = lr.RuleID
							}
						} else if oldRuleID == "" && eff == r.CIDR {
							if descMatch {
								oldRuleID = lr.RuleID
							} else if fallbackOldID == "" && (wantDesc == "" || gotDesc == "") {
								fallbackOldID = lr.RuleID
							}
						}
					}
					if newRuleID == "" {
						newRuleID = fallbackNewID
					}
					if oldRuleID == "" {
						oldRuleID = fallbackOldID
					}
				}
				if oldRuleID != "" && oldRuleID != newRuleID {
					_ = svc.RevokeSecurityGroupRuleByIDs(sgCtx, r.RegionID, r.SecurityGroupID, r.Direction, []string{oldRuleID})
				}
				_ = w.Store.UpdateSGTempRuleSync(r.ID, newRuleID, newCIDR, nowUnix)
				w.Store.AddLog("info", fmt.Sprintf("家庭 DDNS 安全组白名单已同步：%s (%s) %s -> %s", accountLabel(acc), r.DDNSDomain, r.CIDR, newCIDR))
			}
			sgCancel()
		}
	}
}

func (w *Worker) checkProbeOfflineHealth(ctx context.Context, accounts []app.Account, now time.Time) {
	offlineSec, _ := strconv.ParseInt(w.Store.GetSetting("probe_offline_seconds", "600"), 10, 64)
	if offlineSec <= 0 {
		return
	}
	if offlineSec < 300 {
		offlineSec = 300
	}
	probes, err := w.Store.ListProbes()
	if err != nil || len(probes) == 0 {
		return
	}
	accMap := make(map[int64]app.Account, len(accounts))
	for _, a := range accounts {
		accMap[a.ID] = a
	}
	nowUnix := now.Unix()
	for _, p := range probes {
		if !p.Enabled || p.LastReportAt <= 0 {
			continue
		}
		acc, ok := accMap[p.AccountID]
		if !ok || acc.InstanceStatus != "Running" || w.passive(acc.ID, now) {
			continue
		}
		// Give newly started instances 5 minutes before triggering offline alerts.
		if acc.LastKeepAliveAt > 0 && nowUnix-acc.LastKeepAliveAt < 300 {
			continue
		}
		elapsed := nowUnix - p.LastReportAt
		if elapsed >= offlineSec && p.OfflineAlertedAt == 0 {
			_ = w.Store.SetProbeOfflineAlerted(p.AccountID, nowUnix)
			durText := formatElapsedDurationCN(elapsed)
			w.Store.AddLog("warning", fmt.Sprintf("本地流量探针离线预警：%s 已连续 %s 未上报，保护将自动降级为云端 CDT/CMS 口径", accountLabel(acc), durText))
			w.dispatchEvent(ctx, notify.Event{
				Title:     "流量探针离线预警",
				Summary:   fmt.Sprintf("%s 本地探针已离线 %s", accountLabel(acc), durText),
				AccountID: accountLabel(acc),
				Text:      fmt.Sprintf("【ECS 控制台】本地流量探针离线预警\n实例: %s (%s)\n已离线: %s\n说明: 系统已自动回退云端 CDT/CMS 口径继续保护，请检查实例内 ecs-probe 定时任务或网络状态。", accountLabel(acc), acc.InstanceID, durText),
				Fields:    map[string]string{"instance_id": acc.InstanceID, "reason": "probe_offline"},
			})
		}
	}
}

func formatElapsedDurationCN(elapsedSec int64) string {
	mins := elapsedSec / 60
	if mins < 60 {
		return fmt.Sprintf("%d 分钟", mins)
	}
	hours := mins / 60
	remMins := mins % 60
	if hours < 24 {
		if remMins == 0 {
			return fmt.Sprintf("%d 小时", hours)
		}
		return fmt.Sprintf("%d 小时 %d 分钟", hours, remMins)
	}
	days := hours / 24
	remHours := hours % 24
	if remHours == 0 {
		return fmt.Sprintf("%d 天", days)
	}
	return fmt.Sprintf("%d 天 %d 小时", days, remHours)
}

func (w *Worker) checkRetainedOldEIPs(ctx context.Context, accounts []app.Account, now time.Time) {
	repls, err := w.Store.ListActiveOrKeptEIPReplacements()
	if err != nil || len(repls) == 0 {
		return
	}
	accMap := make(map[int64]app.Account, len(accounts))
	for _, a := range accounts {
		accMap[a.ID] = a
	}
	nowUnix := now.Unix()
	for _, r := range repls {
		if r.State != "old_kept" || r.OldAllocationID == "" {
			continue
		}
		if nowUnix-r.UpdatedAt < 2*3600 {
			continue
		}
		key := fmt.Sprintf("eip_kept_remind_%d", r.ID)
		if !w.Store.AlertOnce(key, 12*3600, now) {
			continue
		}
		label := r.InstanceID
		if acc, ok := accMap[r.AccountID]; ok {
			label = accountLabel(acc)
		}
		hours := (nowUnix - r.UpdatedAt) / 3600
		w.Store.AddLog("warning", fmt.Sprintf("旧 EIP 保留提醒：%s 的旧 EIP %s (%s) 已保留 %d 小时未释放，空置 EIP 会按小时产生占压费", label, r.OldIP, r.OldAllocationID, hours))
		w.dispatchEvent(ctx, notify.Event{
			Title:     "旧 EIP 保留提醒（避免占压费）",
			Summary:   fmt.Sprintf("%s 旧 EIP %s 已保留 %d 小时未释放", label, r.OldIP, hours),
			AccountID: label,
			Text:      fmt.Sprintf("【ECS 控制台】旧 EIP 保留提醒\n实例: %s (%s)\n保留旧 IP: %s (%s)\n当前新 IP: %s\n已保留时长: 约 %d 小时\n提示: 如新 IP 测试正常，请及时在面板或 Telegram /instances 中点击「释放旧 EIP」避免额外占压费。", label, r.InstanceID, r.OldIP, r.OldAllocationID, r.NewIP, hours),
			Fields:    map[string]string{"instance_id": r.InstanceID, "reason": "eip_kept_remind"},
		})
	}
}

func (w *Worker) checkPrePaidExpiries(ctx context.Context, accounts []app.Account, now time.Time) {
	for _, a := range accounts {
		if a.ExpiredTime == "" || !strings.EqualFold(a.InstanceChargeType, "PrePaid") {
			continue
		}
		exp, ok := cloud.ParseAliyunTime(a.ExpiredTime)
		if !ok {
			continue
		}
		daysLeft := int(math.Ceil(exp.Sub(now).Hours() / 24))
		if daysLeft > 14 || daysLeft < 0 {
			continue
		}
		bucket := 14
		switch {
		case daysLeft <= 1:
			bucket = 1
		case daysLeft <= 3:
			bucket = 3
		case daysLeft <= 7:
			bucket = 7
		}
		alertKey := fmt.Sprintf("prepaid_exp_%d_%s_%d", a.ID, exp.Format("20060102"), bucket)
		if !w.Store.AlertOnce(alertKey, 20*3600, now) {
			continue
		}
		w.Store.AddLog("warning", fmt.Sprintf("包年包月到期预警：%s 将在 %d 天后（%s UTC）到期", accountLabel(a), daysLeft, exp.Format("2006-01-02 15:04")))
		w.dispatchEvent(ctx, notify.Event{
			Title:     "包年包月实例到期预警",
			Summary:   fmt.Sprintf("%s 剩余 %d 天到期", accountLabel(a), daysLeft),
			AccountID: accountLabel(a),
			Text:      fmt.Sprintf("【ECS 控制台】包年包月实例到期预警\n实例: %s (%s)\n剩余天数: %d 天\n到期时间: %s (北京时间)\n请及时确认是否需要续费。", accountLabel(a), a.InstanceID, daysLeft, app.BillingNow(exp).Format("2006-01-02 15:04")),
			Fields:    map[string]string{"instance_id": a.InstanceID, "reason": "prepaid_expiry"},
		})
	}
}

func (w *Worker) checkCouponAndPackageExpiries(ctx context.Context, now time.Time) {
	if !w.Store.AlertOnce("coupon_pkg_patrol", 6*3600, now) {
		return
	}
	groups, err := w.Store.LoadGroups()
	if err != nil || len(groups) == 0 {
		return
	}
	seen := map[string]bool{}
	for _, g := range groups {
		if ctx.Err() != nil {
			return
		}
		if g.AccessKeyID == "" {
			continue
		}
		identity := app.AccountBillingIdentity(w.Store.Owner(g.AccessKeyID), g.AccessKeyID, g.SiteType)
		if seen[identity] {
			continue
		}
		seen[identity] = true
		var client cloud.Client
		if w.CloudFactory != nil {
			client = w.CloudFactory(g)
		} else if w.Cloud != nil {
			client = w.Cloud
		} else {
			client = cloud.NewRPCService(g.AccessKeyID, g.AccessKeySecret, g.RegionID).WithSite(g.SiteType)
		}
		svc, ok := client.(*cloud.Service)
		if !ok || svc == nil {
			continue
		}
		cCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		coupons, cErr := svc.QueryCashCoupons(cCtx, g.SiteType)
		cancel()
		if cErr == nil {
			scope := app.BillingScopeKey(g.AccessKeyID, g.SiteType)
			_ = w.Store.SetSharedBillingCache(scope, "cash_coupons", "", map[string]any{"coupons": coupons, "fetched_at": now.Unix()})
			for _, cp := range coupons {
				if !strings.EqualFold(cp.Status, "Available") || cp.Balance <= 0 {
					continue
				}
				if exp, ok := cloud.ParseAliyunTime(cp.ExpiryTime); ok {
					days := int(math.Ceil(exp.Sub(now).Hours() / 24))
					if days >= 0 && days <= 14 {
						bucket := 14
						switch {
						case days <= 1:
							bucket = 1
						case days <= 3:
							bucket = 3
						case days <= 7:
							bucket = 7
						}
						k := fmt.Sprintf("coupon_exp_%s_%s_%d", cp.CashCouponNo, exp.Format("20060102"), bucket)
						if w.Store.AlertOnce(k, 20*3600, now) {
							w.dispatchEvent(ctx, notify.Event{
								Title:     "代金券/试用金到期预警",
								Summary:   fmt.Sprintf("%s 代金券剩余 %.2f %s，%d 天后到期", groupLabel(g), cp.Balance, cp.Currency, days),
								AccountID: groupLabel(g),
								Text:      fmt.Sprintf("【ECS 控制台】代金券 / 试用金到期预警\n账号组: %s\n券号: %s\n剩余余额: %.2f / %.2f %s\n到期时间: %s (北京时间)\n请提前规划余额或切换接力账号。", groupLabel(g), cp.CashCouponNo, cp.Balance, cp.NominalValue, cp.Currency, app.BillingNow(exp).Format("2006-01-02 15:04")),
								Fields:    map[string]string{"reason": "coupon_expiry"},
							})
						}
					}
				}
				if cp.NominalValue > 0 && cp.Balance/cp.NominalValue <= 0.10 {
					k := fmt.Sprintf("coupon_low_%s", cp.CashCouponNo)
					if w.Store.AlertOnce(k, 72*3600, now) {
						w.dispatchEvent(ctx, notify.Event{
							Title:     "代金券/试用金余量不足预警",
							Summary:   fmt.Sprintf("%s 代金券剩余 %.2f %s（不足 10%%）", groupLabel(g), cp.Balance, cp.Currency),
							AccountID: groupLabel(g),
							Text:      fmt.Sprintf("【ECS 控制台】代金券余量不足预警\n账号组: %s\n券号: %s\n剩余: %.2f / %.2f %s\n余量已不足 10%%，耗尽后将开始扣减现金余额。", groupLabel(g), cp.CashCouponNo, cp.Balance, cp.NominalValue, cp.Currency),
							Fields:    map[string]string{"reason": "coupon_low"},
						})
					}
				}
			}
		}

		pCtx, pCancel := context.WithTimeout(ctx, 10*time.Second)
		pkgs, pErr := svc.QueryResourcePackageInstances(pCtx, g.SiteType)
		pCancel()
		if pErr == nil {
			scope := app.BillingScopeKey(g.AccessKeyID, g.SiteType)
			_ = w.Store.SetSharedBillingCache(scope, "resource_packages", "", map[string]any{"packages": pkgs, "fetched_at": now.Unix()})
			for _, pk := range pkgs {
				if (pk.Status != "" && !strings.EqualFold(pk.Status, "Available")) || (pk.TotalAmount > 0 && pk.RemainingAmount <= 0) {
					continue
				}
				if exp, ok := cloud.ParseAliyunTime(pk.ExpiryTime); ok {
					days := int(math.Ceil(exp.Sub(now).Hours() / 24))
					if days >= 0 && days <= 14 {
						bucket := 14
						switch {
						case days <= 1:
							bucket = 1
						case days <= 3:
							bucket = 3
						case days <= 7:
							bucket = 7
						}
						k := fmt.Sprintf("respkg_exp_%s_%s_%d", pk.InstanceID, exp.Format("20060102"), bucket)
						if w.Store.AlertOnce(k, 20*3600, now) {
							w.dispatchEvent(ctx, notify.Event{
								Title:     "阿里云资源包到期预警",
								Summary:   fmt.Sprintf("%s 资源包 %s 剩余 %d 天到期", groupLabel(g), pk.InstanceID, days),
								AccountID: groupLabel(g),
								Text:      fmt.Sprintf("【ECS 控制台】资源包到期预警\n账号组: %s\n资源包: %s (%s)\n剩余额度: %.2f / %.2f %s\n到期时间: %s (北京时间)", groupLabel(g), pk.InstanceID, pk.PackageType, pk.RemainingAmount, pk.TotalAmount, pk.TotalAmountUnit, app.BillingNow(exp).Format("2006-01-02 15:04")),
								Fields:    map[string]string{"reason": "respkg_expiry"},
							})
						}
					}
				}
			}
		}
	}
}

func (w *Worker) checkInstanceHistoryEvents(ctx context.Context, accounts []app.Account, now time.Time) {
	if !w.Store.AlertOnce("ecs_sys_events_patrol", 30*60, now) {
		return
	}
	byAKRegion := map[string][]app.Account{}
	for _, a := range accounts {
		if a.InstanceID == "" || a.CloudPresence == "missing" {
			continue
		}
		k := a.AccessKeyID + "|" + a.RegionID
		byAKRegion[k] = append(byAKRegion[k], a)
	}
	for _, list := range byAKRegion {
		if ctx.Err() != nil {
			return
		}
		first := list[0]
		svc, ok := w.clientForAccount(first).(*cloud.Service)
		if !ok || svc == nil {
			continue
		}
		ids := make([]string, 0, len(list))
		byID := make(map[string]app.Account, len(list))
		for _, a := range list {
			ids = append(ids, a.InstanceID)
			byID[a.InstanceID] = a
		}
		eCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		events, err := svc.DescribeInstanceHistoryEvents(eCtx, first.RegionID, ids)
		cancel()
		if err != nil || len(events) == 0 {
			continue
		}
		for _, ev := range events {
			acc, found := byID[ev.InstanceID]
			if !found {
				continue
			}
			alertKey := "ecs_sysev_" + ev.EventID + "_" + ev.CycleStatus
			if !w.Store.AlertOnce(alertKey, 12*3600, now) {
				continue
			}
			w.Store.AddLog("warning", fmt.Sprintf("ECS 系统维护事件预警：%s (%s) 收到 %s [%s]，计划时间 %s", accountLabel(acc), ev.InstanceID, ev.EventType, ev.CycleStatus, ev.NotBefore))
			w.dispatchEvent(ctx, notify.Event{
				Title:     "ECS 系统维护/宿主机事件预警",
				Summary:   fmt.Sprintf("%s 收到系统事件 %s (%s)", accountLabel(acc), ev.EventType, ev.CycleStatus),
				AccountID: accountLabel(acc),
				Text:      fmt.Sprintf("【ECS 控制台】阿里云宿主机系统事件预警\n实例: %s (%s)\n事件类型: %s\n当前阶段: %s\n最早执行时间: %s\n原因说明: %s\n建议: 若处于多机编排组中，可提前切至备机避免维护重启导致闪断。", accountLabel(acc), ev.InstanceID, ev.EventType, ev.CycleStatus, ev.NotBefore, ev.Reason),
				Fields:    map[string]string{"instance_id": ev.InstanceID, "event_id": ev.EventID, "reason": "system_event"},
			})
		}
	}
}

func (w *Worker) runScheduledOrphanAudit(ctx context.Context, now time.Time) {
	if w.Store.GetSetting("auto_orphan_audit", "0") != "1" {
		return
	}
	// Run every 3 days, and always on the 28th of the month to catch end-of-month stealth waste.
	intervalSec := int64(3 * 24 * 3600)
	if now.Day() == 28 {
		intervalSec = 20 * 3600
	}
	if !w.Store.AlertOnce("auto_orphan_audit_run", intervalSec, now) {
		return
	}
	res, err := ScanOrphanResources(ctx, w.Store, w.Cloud, w.CloudFactory)
	if err != nil || res == nil || len(res.Items) == 0 {
		return
	}
	parts := make([]string, 0, len(res.WasteByCurrency))
	for cur, amt := range res.WasteByCurrency {
		parts = append(parts, fmt.Sprintf("%.2f %s/月", amt, cur))
	}
	sort.Strings(parts)
	w.Store.AddLog("warning", fmt.Sprintf("定期隐形扣费体检发现 %d 项潜在浪费资源（估算 %s）", len(res.Items), strings.Join(parts, " + ")))
	w.dispatchEvent(ctx, notify.Event{
		Title:   "定期隐形扣费体检告警",
		Summary: fmt.Sprintf("检出 %d 项潜在隐形扣费资源（约 %s）", len(res.Items), strings.Join(parts, " + ")),
		Text:    fmt.Sprintf("【ECS 控制台】定期云端隐形扣费体检报告\n共检出 %d 项闲置或高费资源（估算月损 %s）。\n请打开面板「账号与费用 → 云端隐形扣费体检」或在 Telegram 发送 /orphans 查看并安全清理。", len(res.Items), strings.Join(parts, " + ")),
		Fields:  map[string]string{"reason": "scheduled_orphan_audit"},
	})
}

// BudgetSimulationStep describes one projected relay leg during Dry-Run simulation.
type BudgetSimulationStep struct {
	AccountID      int64   `json:"accountId"`
	Label          string  `json:"label"`
	CurrentCost    float64 `json:"currentCost"`
	BudgetLimit    float64 `json:"budgetLimit"`
	Remaining      float64 `json:"remaining"`
	ProjectedDays  float64 `json:"projectedDays"`
	StartDayOfMon  int     `json:"startDayOfMonth"`
	EndDayOfMon    int     `json:"endDayOfMonth"`
	ProjectedEnd   float64 `json:"projectedEndCost"`
	WillExhaust    bool    `json:"willExhaust"`
}

type BudgetSimulationResult struct {
	Currency           string                 `json:"currency"`
	DaysLeftInMonth    int                    `json:"daysLeftInMonth"`
	EstimatedDailyBurn float64                `json:"estimatedDailyBurn"`
	TotalRemaining     float64                `json:"totalRemainingBudget"`
	TotalProjectedDays float64                `json:"totalProjectedDays"`
	FullMonthBudget    float64                `json:"fullMonthBudget"`
	FullMonthDays      float64                `json:"fullMonthProjectedDays"`
	CoversFullMonth    bool                   `json:"coversFullMonth"`
	Summary            string                 `json:"summary"`
	Steps              []BudgetSimulationStep `json:"steps"`
}

// SimulateBudgetRotation projects switch timeline & end-of-month coverage for a budget rotation group.
func (w *Worker) SimulateBudgetRotation(ctx context.Context, rg app.RotationGroup, members []app.Account, now time.Time) *BudgetSimulationResult {
	bjNow := app.BillingNow(now)
	daysInMonth := time.Date(bjNow.Year(), bjNow.Month()+1, 0, 0, 0, 0, 0, app.BeijingLocation).Day()
	daysElapsed := max(1, bjNow.Day())
	daysLeft := max(1, daysInMonth-bjNow.Day()+1)

	currency := w.budgetTargetCurrency(rg, members)
	if rg.Mode == "composite" && rg.Plan.BudgetLimit <= 0 && rg.Plan.TriggerBudgetLimit > 0 {
		rg.Plan.BudgetLimit = rg.Plan.TriggerBudgetLimit
	}
	limit := rg.Plan.BudgetLimit
	if limit <= 0 {
		if currency == "CNY" {
			limit = 10
		} else {
			limit = 0.42
		}
	}
	snaps := w.collectBudgetSnapshots(ctx, rg, members, members, now, false)

	// Deduplicate by parent account identity so shared accounts aren't double counted.
	var totalRem float64
	seenOwner := map[string]bool{}
	usdRate := numberValue(w.Store.GetSetting("usd_rate", fmt.Sprintf("%.4f", app.DefaultUSDRate)))
	if !app.ValidUSDRate(usdRate) {
		usdRate = app.DefaultUSDRate
	}
	type leg struct {
		acc       app.Account
		cur       float64
		rem       float64
		dailyBurn float64
	}
	legs := make([]leg, 0, len(members))
	burnSamples := make([]float64, 0, len(members))
	for _, m := range members {
		sn := snaps[m.ID]
		idKey := app.AccountBillingIdentity(w.Store.Owner(m.AccessKeyID), m.AccessKeyID, m.SiteType)
		curCost := sn.effective
		if curCost < 0 {
			curCost = 0
		}
		rem := max(0, limit-curCost)
		if !seenOwner[idKey] {
			seenOwner[idKey] = true
			totalRem += rem
			acctBurn := 0.0
			if sn.dailyBurn > 0 {
				if conv, ok := ConvertCurrencyStrict(sn.dailyBurn, sn.currency, currency, usdRate); ok {
					acctBurn = conv
				}
			} else if curCost > 0 {
				acctBurn = curCost / float64(daysElapsed)
			}
			if acctBurn > 0.001 {
				burnSamples = append(burnSamples, acctBurn)
			}
			legs = append(legs, leg{acc: m, cur: curCost, rem: rem, dailyBurn: acctBurn})
		}
	}
	// Rotation keeps only ONE node active at a time: estimate single-node burn using the median
	// across participating accounts instead of summing all accounts' pre-rotation concurrent spend.
	dailyBurn := 0.0
	if len(burnSamples) > 0 {
		sort.Float64s(burnSamples)
		mid := len(burnSamples) / 2
		if len(burnSamples)%2 == 1 {
			dailyBurn = burnSamples[mid]
		} else {
			dailyBurn = (burnSamples[mid-1] + burnSamples[mid]) / 2
		}
	}
	if dailyBurn <= 0.001 {
		// Sensible baseline daily burn when account is brand new on day 1.
		if currency == "CNY" {
			dailyBurn = 0.50
		} else {
			dailyBurn = 0.045
		}
	}
	totalDays := totalRem / dailyBurn
	fullMonthCap := float64(len(legs)) * limit
	fullMonthDays := fullMonthCap / dailyBurn
	covers := totalDays >= float64(daysLeft)

	steps := make([]BudgetSimulationStep, 0, len(legs))
	cursorDay := bjNow.Day()
	for _, l := range legs {
		d := l.rem / dailyBurn
		span := int(math.Floor(d))
		endDay := min(daysInMonth, cursorDay+max(0, span))
		exhaust := cursorDay+span < daysInMonth && l.rem < float64(daysInMonth-cursorDay+1)*dailyBurn
		projEnd := l.cur + min(l.rem, float64(max(0, endDay-cursorDay+1))*dailyBurn)
		steps = append(steps, BudgetSimulationStep{
			AccountID:     l.acc.ID,
			Label:         accountLabel(l.acc),
			CurrentCost:   math.Round(l.cur*10000) / 10000,
			BudgetLimit:   limit,
			Remaining:     math.Round(l.rem*10000) / 10000,
			ProjectedDays: math.Round(d*10) / 10,
			StartDayOfMon: cursorDay,
			EndDayOfMon:   endDay,
			ProjectedEnd:  math.Round(projEnd*10000) / 10000,
			WillExhaust:   exhaust,
		})
		if endDay < daysInMonth {
			cursorDay = endDay + 1
		} else {
			cursorDay = daysInMonth
		}
	}
	summary := fmt.Sprintf("按单机估算日耗约 %.4f %s/天推演，本月总剩余预算 %.4f %s 预计可覆盖 %.1f 天（距月底还剩 %d 天）", dailyBurn, currency, totalRem, currency, totalDays, daysLeft)
	if covers {
		summary += "，预算充足可平稳撑至月底。"
	} else if fullMonthDays >= float64(daysInMonth) {
		summary += fmt.Sprintf("，本月前期已有消费导致当前余量不足；次月 1 日账单清零后，%d 个独立账号满额 %.2f %s 理论可覆盖 %.1f 天（可撑满整月）。", len(legs), fullMonthCap, currency, fullMonthDays)
	} else {
		summary += fmt.Sprintf("，且即使次月 1 日满额（%.2f %s）理论也仅约 %.1f 天：请核查是否开启 StopCharging 节省停机、云盘规格/闲置 EIP 扣费，或增加接力账号与定时停机窗口。", fullMonthCap, currency, fullMonthDays)
	}
	return &BudgetSimulationResult{
		Currency:           currency,
		DaysLeftInMonth:    daysLeft,
		EstimatedDailyBurn: math.Round(dailyBurn*10000) / 10000,
		TotalRemaining:     math.Round(totalRem*10000) / 10000,
		TotalProjectedDays: math.Round(totalDays*10) / 10,
		FullMonthBudget:    math.Round(fullMonthCap*10000) / 10000,
		FullMonthDays:      math.Round(fullMonthDays*10) / 10,
		CoversFullMonth:    covers,
		Summary:            summary,
		Steps:              steps,
	}
}
