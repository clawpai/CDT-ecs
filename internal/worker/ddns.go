package worker

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/notify"
)

var (
	ddnsSlugPattern         = regexp.MustCompile(`[^a-z0-9]+`)
	workerDocTestIPv6Prefix = netip.MustParsePrefix("2001:db8::/32")
)

func (w *Worker) SyncDDNSForAccount(ctx context.Context, account app.Account) {
	_ = w.syncDDNSAccount(ctx, account)
	_ = w.SyncBoundDNSForAccount(ctx, account, true, false)
}

func (w *Worker) syncDDNSAccount(ctx context.Context, account app.Account) error {
	if w.Store != nil && w.Store.AccountHasCriticalEIPSwitch(account.ID) {
		return nil
	}
	return w.syncDDNSAccountForce(ctx, account)
}

func (w *Worker) syncDDNSAccountForce(ctx context.Context, account app.Account) error {
	if w.passive(account.ID, time.Now()) || !w.ddnsEnabled() || account.InstanceID == "" || account.CloudPresence == "missing" {
		return nil
	}
	address := account.PublicIP
	if account.PublicIPMode == "eip" && account.EIPAddress != "" {
		address = account.EIPAddress
	}
	if address == "" {
		return nil
	}
	accounts, _ := w.Store.LoadAccounts(false)
	name := w.ddnsRecordName(account, accounts)
	err := w.syncDNS(ctx, name, []string{address}, w.Store.GetSetting("ddns_cf_proxied", "0") == "1")
	if err != nil {
		w.Store.AddLog("warning", "DDNS 同步失败: "+err.Error())
		return err
	}
	w.Store.AddLog("info", fmt.Sprintf("DDNS 已同步 [%s] %s -> %s", accountLabel(account), name, address))
	return nil
}

func (w *Worker) deleteDDNSAccount(ctx context.Context, account app.Account, before []app.Account) error {
	if !w.ddnsEnabled() || account.InstanceID == "" {
		return nil
	}
	name := w.ddnsRecordName(account, before)
	if err := w.syncDNS(ctx, name, nil, false); err != nil {
		w.Store.AddLog("warning", "DDNS 清理失败: "+err.Error())
		return err
	}
	w.Store.AddLog("info", "DDNS 已删除: "+name)
	return nil
}

func ddnsPayloadAccount(account app.Account) map[string]any {
	return map[string]any{"GroupKey": account.GroupKey, "AccessKeyID": account.AccessKeyID, "RegionID": account.RegionID, "InstanceID": account.InstanceID, "Remark": account.Remark, "InstanceName": account.InstanceName}
}

func ddnsPayloadAccounts(accounts []app.Account) []map[string]any {
	result := make([]map[string]any, 0, len(accounts))
	for _, account := range accounts {
		result = append(result, ddnsPayloadAccount(account))
	}
	return result
}

func (w *Worker) syncAllDDNS(ctx context.Context) {
	if w.ddnsProviderReady() {
		_, _ = w.SyncAllDNSRecords(ctx, false)
	}
	if !w.ddnsEnabled() {
		return
	}
	accounts, _ := w.Store.LoadAccounts(false)
	for _, account := range accounts {
		_ = w.syncDDNSAccount(ctx, account)
	}
}

func (w *Worker) ddnsEnabled() bool {
	return w.Store.GetSetting("ddns_enabled", "0") == "1" && w.Store.GetSetting("ddns_domain", "") != ""
}

func (w *Worker) ddnsProviderReady() bool {
	if w.Store == nil {
		return false
	}
	cfg := w.Store.Settings()
	if normalizeDDNSDomain(cfg["ddns_domain"]) == "" {
		return false
	}
	provider := cfg["ddns_provider"]
	if provider == "" || provider == "cloudflare" {
		tok, _ := w.Store.OpenSecret(cfg["ddns_cf_token"])
		return strings.TrimSpace(tok) != ""
	}
	sec, _ := w.Store.OpenSecret(cfg["ddns_secret_"+provider])
	return strings.TrimSpace(cfg["ddns_id_"+provider]) != "" && strings.TrimSpace(sec) != ""
}

// ddnsCanSyncExplicit returns true when DNS provider credentials are configured
// (without requiring the global per-instance auto-DDNS switch), or when a test
// stub SyncDNSFunc is installed with ddns_enabled=1.
func (w *Worker) ddnsCanSyncExplicit() bool {
	if w.ddnsProviderReady() {
		return true
	}
	return (w.SyncDNSFunc != nil || w.SyncDNSAAAAFunc != nil) && w.ddnsEnabled()
}

func normalizeDNSRecordType(rt string) string {
	switch strings.ToUpper(strings.TrimSpace(rt)) {
	case "AAAA":
		return "AAAA"
	case "BOTH":
		return "BOTH"
	default:
		return "A"
	}
}

func validPublicIPv6(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	addr, err := netip.ParseAddr(s)
	if err != nil || !addr.IsValid() || !addr.Is6() || addr.Is4In6() || addr.Zone() != "" {
		return ""
	}
	if app.IsPublicRoutableIP(net.IP(addr.AsSlice())) || workerDocTestIPv6Prefix.Contains(addr) {
		return addr.String()
	}
	return ""
}

func accountIPv6(a app.Account) string {
	return validPublicIPv6(a.PublicIPv6)
}

func effectiveAccountIP(a app.Account) string {
	if a.PublicIPMode == "eip" && strings.TrimSpace(a.EIPAddress) != "" {
		return strings.TrimSpace(a.EIPAddress)
	}
	return strings.TrimSpace(a.PublicIP)
}

func accountFieldsHealthyForDNS(acc app.Account) bool {
	return acc.InstanceStatus == "Running" &&
		acc.CloudPresence != "missing" &&
		acc.SoftBreakerState == "" &&
		!acc.ScheduleBlockedByTraffic &&
		acc.HealthStatus != "error" &&
		!acc.ProtectionSuspended &&
		!acc.AutoStartBlocked
}

func (w *Worker) isPaused(accountID int64, now time.Time) bool {
	return w != nil && w.Store != nil && w.Store.Paused(accountID, now)
}

func (w *Worker) accountHealthyForDNS(acc app.Account, now time.Time, allowSwitchAccountID int64) bool {
	if !accountFieldsHealthyForDNS(acc) {
		return false
	}
	if w.isPaused(acc.ID, now) {
		return false
	}
	if w != nil && w.Store != nil && (allowSwitchAccountID <= 0 || acc.ID != allowSwitchAccountID) && w.Store.AccountHasCriticalEIPSwitch(acc.ID) {
		return false
	}
	return true
}

func canonicalDNSRecordName(name, rootDomain string) string {
	root := normalizeDDNSDomain(rootDomain)
	name = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), ".")
	if name == "" {
		return ""
	}
	if name == "@" && root != "" {
		return root
	}
	if !strings.Contains(name, ".") && root != "" {
		return name + "." + root
	}
	return name
}

func (w *Worker) groupDesiredDNSIPs(rg app.RotationGroup, accMap map[int64]app.Account, now time.Time, allowSwitchAccountID int64) []string {
	if rg.ActiveAccountID <= 0 {
		return nil
	}
	activeAcc, ok := accMap[rg.ActiveAccountID]
	if !ok {
		return nil
	}
	var healthFailed map[int64]int64
	if w != nil {
		healthFailed = w.healthFailedAccountIDs(rg.ID, now)
	}
	ips := make([]string, 0, len(rg.Members))
	seen := map[string]bool{}
	addIP := func(ip string) {
		ip = strings.TrimSpace(ip)
		if ip != "" && !seen[ip] {
			seen[ip] = true
			ips = append(ips, ip)
		}
	}
	if w.accountHealthyForDNS(activeAcc, now, allowSwitchAccountID) {
		if _, failed := healthFailed[activeAcc.ID]; !failed {
			addIP(effectiveAccountIP(activeAcc))
		}
	}
	if rg.DNSMode == "round_robin" {
		for _, m := range rg.Members {
			if m.Disabled || m.AccountID == rg.ActiveAccountID {
				continue
			}
			if _, failed := healthFailed[m.AccountID]; failed {
				continue
			}
			if peer, exists := accMap[m.AccountID]; exists && w.accountHealthyForDNS(peer, now, allowSwitchAccountID) {
				addIP(effectiveAccountIP(peer))
			}
		}
	}
	return ips
}

func (w *Worker) groupDesiredDNSIPv6s(rg app.RotationGroup, accMap map[int64]app.Account, now time.Time, allowSwitchAccountID int64) []string {
	if rg.ActiveAccountID <= 0 {
		return nil
	}
	activeAcc, ok := accMap[rg.ActiveAccountID]
	if !ok {
		return nil
	}
	var healthFailed map[int64]int64
	if w != nil {
		healthFailed = w.healthFailedAccountIDs(rg.ID, now)
	}
	ips := make([]string, 0, len(rg.Members))
	seen := map[string]bool{}
	addIP := func(ip string) {
		ip = validPublicIPv6(ip)
		if ip != "" && !seen[ip] {
			seen[ip] = true
			ips = append(ips, ip)
		}
	}
	if w.accountHealthyForDNS(activeAcc, now, allowSwitchAccountID) {
		if _, failed := healthFailed[activeAcc.ID]; !failed {
			addIP(accountIPv6(activeAcc))
		}
	}
	if rg.DNSMode == "round_robin" {
		for _, m := range rg.Members {
			if m.Disabled || m.AccountID == rg.ActiveAccountID {
				continue
			}
			if _, failed := healthFailed[m.AccountID]; failed {
				continue
			}
			if peer, exists := accMap[m.AccountID]; exists && w.accountHealthyForDNS(peer, now, allowSwitchAccountID) {
				addIP(accountIPv6(peer))
			}
		}
	}
	return ips
}

// SyncBoundDNSForAccount synchronizes all explicit dns_records bound directly to account,
// plus any enabled group records where account is ActiveAccountID or a running round_robin member.
func (w *Worker) SyncBoundDNSForAccount(ctx context.Context, account app.Account, verify, allowDuringEIPSwitch bool) error {
	if w.Store == nil || !w.ddnsCanSyncExplicit() || w.DryRun() {
		return nil
	}
	if !allowDuringEIPSwitch && w.Store.AccountHasCriticalEIPSwitch(account.ID) {
		return nil
	}
	now := time.Now()
	var allowSwitchAccountID int64
	if allowDuringEIPSwitch {
		allowSwitchAccountID = account.ID
	}
	groups, _ := w.Store.ListRotationGroups()
	accounts, _ := w.Store.LoadAccounts(false)
	accMap := make(map[int64]app.Account, len(accounts)+1)
	for _, item := range accounts {
		accMap[item.ID] = item
	}
	accMap[account.ID] = account

	records, recErr := w.Store.ListDNSRecords()
	root := normalizeDDNSDomain(w.Store.GetSetting("ddns_domain", ""))
	explicitGroupRecords := map[int64]map[string]bool{}
	for _, rec := range records {
		if rec.TargetKind == "group" && rec.TargetID > 0 {
			canon := canonicalDNSRecordName(rec.Record, root)
			if canon != "" {
				if explicitGroupRecords[rec.TargetID] == nil {
					explicitGroupRecords[rec.TargetID] = map[string]bool{}
				}
				explicitGroupRecords[rec.TargetID][canon] = true
			}
		}
	}

	matchedGroupIDs := map[int64]app.RotationGroup{}
	var firstErr error
	for _, g := range groups {
		if !g.Enabled {
			continue
		}
		if w.Store.GetSetting(cutKey(g.ID), "") != "" {
			continue
		}
		belongs := g.ActiveAccountID == account.ID
		if !belongs && g.DNSMode == "round_robin" {
			for _, m := range g.Members {
				if !m.Disabled && m.AccountID == account.ID {
					belongs = true
					break
				}
			}
		}
		if !belongs {
			continue
		}
		matchedGroupIDs[g.ID] = g
		if strings.TrimSpace(g.DomainRecord) != "" {
			if (allowSwitchAccountID <= 0 || g.ActiveAccountID != allowSwitchAccountID) && w.Store.AccountHasCriticalEIPSwitch(g.ActiveAccountID) {
				continue
			}
			if explicitGroupRecords[g.ID][canonicalDNSRecordName(g.DomainRecord, root)] {
				continue
			}
			ips := w.groupDesiredDNSIPs(g, accMap, now, allowSwitchAccountID)
			if len(ips) > 0 {
				if err := w.syncDNS(ctx, g.DomainRecord, ips, g.DNSProxied); err != nil && firstErr == nil {
					firstErr = err
				}
			}
		}
	}
	if recErr != nil {
		if firstErr == nil {
			return recErr
		}
		return firstErr
	}
	for _, rec := range records {
		match := rec.TargetKind == "account" && rec.TargetID == account.ID
		if !match && rec.TargetKind == "group" {
			if _, ok := matchedGroupIDs[rec.TargetID]; ok {
				match = true
			}
		}
		if !match {
			continue
		}
		if err := w.syncSingleDNSRecord(ctx, rec, verify, allowSwitchAccountID, &account); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// SyncBoundDNSForGroup synchronizes both rg.DomainRecord (if set) and all explicit dns_records bound to rg.ID.
func (w *Worker) SyncBoundDNSForGroup(ctx context.Context, rg app.RotationGroup, ips []string, verify bool) error {
	nowTime := time.Now()
	now := nowTime.Unix()
	if w.DryRun() {
		if w.Store != nil {
			if recs, err := w.Store.ListDNSRecordsForTarget("group", rg.ID); err == nil {
				for _, r := range recs {
					_ = w.Store.UpdateDNSRecordSyncDual(r.ID, "", "", "held", "模拟演练模式，未写入服务商", now, false)
				}
			}
		}
		return nil
	}
	var ipv4s, ipv6s []string
	for _, raw := range ips {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if v6 := validPublicIPv6(raw); v6 != "" {
			ipv6s = append(ipv6s, v6)
		} else {
			ipv4s = append(ipv4s, raw)
		}
	}
	var firstErr error
	if strings.TrimSpace(rg.DomainRecord) != "" && w.ddnsCanSyncExplicit() {
		if err := w.syncDNS(ctx, rg.DomainRecord, ipv4s, rg.DNSProxied); err != nil {
			firstErr = err
		}
	}
	if w.Store == nil || !w.ddnsCanSyncExplicit() {
		return firstErr
	}
	recs, err := w.Store.ListDNSRecordsForTarget("group", rg.ID)
	if err != nil || len(recs) == 0 {
		return firstErr
	}
	needsIPv6 := false
	for _, r := range recs {
		if normalizeDNSRecordType(r.RecordType) != "A" {
			needsIPv6 = true
			break
		}
	}
	if needsIPv6 && len(ipv6s) == 0 {
		if rg.ActiveAccountID > 0 {
			accounts, _ := w.Store.LoadAccounts(false)
			accMap := make(map[int64]app.Account, len(accounts))
			for _, item := range accounts {
				accMap[item.ID] = item
			}
			ipv6s = w.groupDesiredDNSIPv6s(rg, accMap, nowTime, 0)
		} else if fb := validPublicIPv6(rg.FallbackIP); fb != "" && (rg.Phase == "all_exhausted" || rg.Phase == "budget_exhausted" || rg.Phase == "composite_exhausted") {
			ipv6s = []string{fb}
		}
	}
	// Never wipe explicit bound records to empty unless target has usable IPs!
	if len(ipv4s) == 0 && len(ipv6s) == 0 {
		for _, r := range recs {
			_ = w.Store.UpdateDNSRecordSyncDual(r.ID, "", "", "held", "目标暂无可用 IP，保留原解析记录", now, false)
		}
		return firstErr
	}
	for _, r := range recs {
		if err := w.syncDNSRecordWithTargets(
			ctx, r, ipv4s, ipv6s, verify, now,
			"目标暂无可用 IP，保留原解析记录",
			"目标暂无可用公网 IPv6，保留原解析记录",
			"目标暂无可用 IP，保留原解析记录",
		); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (w *Worker) SyncDNSRecordByID(ctx context.Context, id int64, verify bool) (*app.DNSRecord, error) {
	if w.Store == nil {
		return nil, fmt.Errorf("存储未初始化")
	}
	if !w.ddnsProviderReady() {
		return nil, fmt.Errorf("请先在「系统设置 -> 域名解析」中配置根域名与 DNS 服务商凭据")
	}
	rec, err := w.Store.GetDNSRecord(id)
	if err != nil || rec == nil {
		return nil, fmt.Errorf("域名记录不存在")
	}
	if err := w.syncSingleDNSRecord(ctx, *rec, verify, 0, nil); err != nil {
		updated, _ := w.Store.GetDNSRecord(id)
		return updated, err
	}
	return w.Store.GetDNSRecord(id)
}

func (w *Worker) SyncAllDNSRecords(ctx context.Context, verify bool) (int, error) {
	if w.Store == nil {
		return 0, fmt.Errorf("存储未初始化")
	}
	if !w.ddnsProviderReady() {
		return 0, fmt.Errorf("请先在「系统设置 -> 域名解析」中配置根域名与 DNS 服务商凭据")
	}
	records, err := w.Store.ListDNSRecords()
	if err != nil {
		return 0, err
	}
	synced := 0
	var firstErr error
	for _, r := range records {
		if r.TargetKind == "" || r.TargetID <= 0 {
			continue
		}
		if err := w.syncSingleDNSRecord(ctx, r, verify, 0, nil); err != nil {
			if firstErr == nil {
				firstErr = err
			}
		} else {
			synced++
		}
	}
	return synced, firstErr
}

func (w *Worker) syncSingleDNSRecord(ctx context.Context, rec app.DNSRecord, verify bool, allowSwitchAccountID int64, override *app.Account) error {
	nowTime := time.Now()
	now := nowTime.Unix()
	if rec.TargetKind == "" || rec.TargetID <= 0 {
		_ = w.Store.UpdateDNSRecordSyncDual(rec.ID, "", "", "unbound", "", now, false)
		return nil
	}
	if w.DryRun() {
		_ = w.Store.UpdateDNSRecordSyncDual(rec.ID, "", "", "held", "模拟演练模式，未写入服务商", now, false)
		return nil
	}

	var ips, ipv6s []string
	emptyMsgA := "目标暂无可用公网 IP，保留原解析"
	emptyMsgAAAA := "目标暂无可用公网 IPv6，保留原解析"
	emptyMsgBoth := "目标暂无可用公网 IP，保留原解析"
	switch rec.TargetKind {
	case "account":
		if (allowSwitchAccountID <= 0 || rec.TargetID != allowSwitchAccountID) && w.Store.AccountHasCriticalEIPSwitch(rec.TargetID) {
			_ = w.Store.UpdateDNSRecordSyncDual(rec.ID, "", "", "held", "目标实例正在更换 EIP，暂缓解析巡检", now, false)
			return nil
		}
		var acc *app.Account
		if override != nil && override.ID == rec.TargetID {
			cp := *override
			acc = &cp
		} else {
			loaded, err := w.Store.Account(rec.TargetID, false)
			if err != nil || loaded == nil {
				_ = w.Store.UpdateDNSRecordSyncDual(rec.ID, "", "", "held", "绑定的实例不存在", now, false)
				return nil
			}
			acc = loaded
		}
		if ip := effectiveAccountIP(*acc); ip != "" {
			ips = []string{ip}
		}
		if v6 := accountIPv6(*acc); v6 != "" {
			ipv6s = []string{v6}
		}
		emptyMsgA = "实例暂无公网 IP（可能已停机），保留原解析"
		emptyMsgAAAA = "实例暂无公网 IPv6（可能未分配或已停机），保留原解析"
		emptyMsgBoth = "实例暂无公网 IP（可能已停机），保留原解析"

	case "group":
		rg, err := w.Store.GetRotationGroup(rec.TargetID)
		if err != nil || rg == nil {
			_ = w.Store.UpdateDNSRecordSyncDual(rec.ID, "", "", "held", "绑定的编排组不存在", now, false)
			return nil
		}
		if w.Store.GetSetting(cutKey(rg.ID), "") != "" {
			_ = w.Store.UpdateDNSRecordSyncDual(rec.ID, "", "", "held", "编排组正在缓冲交接中，暂缓覆盖", now, false)
			return nil
		}
		if rg.ActiveAccountID <= 0 {
			fallbackIP := strings.TrimSpace(rg.FallbackIP)
			if (rg.Phase == "all_exhausted" || rg.Phase == "budget_exhausted" || rg.Phase == "composite_exhausted") && fallbackIP != "" {
				if v6 := validPublicIPv6(fallbackIP); v6 != "" {
					ipv6s = []string{v6}
				} else {
					ips = []string{fallbackIP}
				}
			} else {
				_ = w.Store.UpdateDNSRecordSyncDual(rec.ID, "", "", "held", "编排组当前处于空档或无当班节点，保留原解析", now, false)
				return nil
			}
		} else {
			if (allowSwitchAccountID <= 0 || rg.ActiveAccountID != allowSwitchAccountID) && w.Store.AccountHasCriticalEIPSwitch(rg.ActiveAccountID) {
				_ = w.Store.UpdateDNSRecordSyncDual(rec.ID, "", "", "held", "当班实例正在更换 EIP，暂缓覆盖", now, false)
				return nil
			}
			accounts, _ := w.Store.LoadAccounts(false)
			accMap := make(map[int64]app.Account, len(accounts)+1)
			for _, item := range accounts {
				accMap[item.ID] = item
			}
			if override != nil {
				accMap[override.ID] = *override
			}
			if _, ok := accMap[rg.ActiveAccountID]; !ok {
				_ = w.Store.UpdateDNSRecordSyncDual(rec.ID, "", "", "held", "当班实例未就绪", now, false)
				return nil
			}
			ips = w.groupDesiredDNSIPs(*rg, accMap, nowTime, allowSwitchAccountID)
			ipv6s = w.groupDesiredDNSIPv6s(*rg, accMap, nowTime, allowSwitchAccountID)
		}
		emptyMsgA = "当班实例暂无可用公网 IP 或未就绪，保留原解析"
		emptyMsgAAAA = "当班实例暂无可用公网 IPv6 或未就绪，保留原解析"
		emptyMsgBoth = "当班实例暂无可用公网 IP 或未就绪，保留原解析"
	default:
		return fmt.Errorf("未知的绑定类型: %s", rec.TargetKind)
	}

	return w.syncDNSRecordWithTargets(ctx, rec, ips, ipv6s, verify, now, emptyMsgA, emptyMsgAAAA, emptyMsgBoth)
}

const (
	dnsBothMissingIPv6Note = "IPv4 已同步，目标暂无公网 IPv6"
	dnsBothMissingIPv4Note = "IPv6 已同步，目标暂无公网 IPv4"
)

func (w *Worker) syncDNSRecordWithTargets(ctx context.Context, rec app.DNSRecord, ipv4s, ipv6s []string, verify bool, now int64, emptyMsgA, emptyMsgAAAA, emptyMsgBoth string) error {
	recType := normalizeDNSRecordType(rec.RecordType)
	switch recType {
	case "AAAA":
		if len(ipv6s) == 0 {
			_ = w.Store.UpdateDNSRecordSyncDual(rec.ID, "", "", "held", emptyMsgAAAA, now, false)
			return nil
		}
		joined6 := strings.Join(ipv6s, ",")
		if !verify && rec.LastStatus == "ok" && rec.LastIPv6 == joined6 && rec.LastError == "" {
			return nil
		}
		changed := rec.LastIPv6 != joined6
		if err := w.syncDNSAAAAWithTTL(ctx, rec.Record, ipv6s, rec.Proxied, rec.TTL); err != nil {
			_ = w.Store.UpdateDNSRecordSyncDual(rec.ID, "", "", "error", err.Error(), now, true)
			return err
		}
		_ = w.Store.UpdateDNSRecordSyncDual(rec.ID, "", joined6, "ok", "", now, changed || rec.LastAt == 0)
		if changed {
			w.Store.AddLog("info", fmt.Sprintf("DNS AAAA 记录已同步：%s -> %s", rec.Record, joined6))
		}
		return nil

	case "BOTH":
		if len(ipv4s) == 0 && len(ipv6s) == 0 {
			_ = w.Store.UpdateDNSRecordSyncDual(rec.ID, "", "", "held", emptyMsgBoth, now, false)
			return nil
		}
		if len(ipv4s) > 0 && len(ipv6s) == 0 {
			joined4 := strings.Join(ipv4s, ",")
			if !verify && rec.LastStatus == "ok" && rec.LastIP == joined4 && rec.LastError == dnsBothMissingIPv6Note {
				return nil
			}
			changed4 := rec.LastIP != joined4
			if err := w.syncDNSWithTTL(ctx, rec.Record, ipv4s, rec.Proxied, rec.TTL); err != nil {
				_ = w.Store.UpdateDNSRecordSyncDual(rec.ID, "", "", "error", err.Error(), now, true)
				return err
			}
			_ = w.Store.UpdateDNSRecordSyncDual(rec.ID, joined4, "", "ok", dnsBothMissingIPv6Note, now, changed4 || rec.LastAt == 0)
			if changed4 {
				w.Store.AddLog("info", fmt.Sprintf("DNS 记录已同步：%s -> %s（%s）", rec.Record, joined4, dnsBothMissingIPv6Note))
			}
			return nil
		}
		if len(ipv4s) == 0 && len(ipv6s) > 0 {
			joined6 := strings.Join(ipv6s, ",")
			if !verify && rec.LastStatus == "ok" && rec.LastIPv6 == joined6 && rec.LastError == dnsBothMissingIPv4Note {
				return nil
			}
			changed6 := rec.LastIPv6 != joined6
			if err := w.syncDNSAAAAWithTTL(ctx, rec.Record, ipv6s, rec.Proxied, rec.TTL); err != nil {
				_ = w.Store.UpdateDNSRecordSyncDual(rec.ID, "", "", "error", err.Error(), now, true)
				return err
			}
			_ = w.Store.UpdateDNSRecordSyncDual(rec.ID, "", joined6, "ok", dnsBothMissingIPv4Note, now, changed6 || rec.LastAt == 0)
			if changed6 {
				w.Store.AddLog("info", fmt.Sprintf("DNS AAAA 记录已同步：%s -> %s（%s）", rec.Record, joined6, dnsBothMissingIPv4Note))
			}
			return nil
		}
		joined4 := strings.Join(ipv4s, ",")
		joined6 := strings.Join(ipv6s, ",")
		if !verify && rec.LastStatus == "ok" && rec.LastIP == joined4 && rec.LastIPv6 == joined6 && rec.LastError == "" {
			return nil
		}
		changed4 := rec.LastIP != joined4
		changed6 := rec.LastIPv6 != joined6
		if err := w.syncDNSWithTTL(ctx, rec.Record, ipv4s, rec.Proxied, rec.TTL); err != nil {
			_ = w.Store.UpdateDNSRecordSyncDual(rec.ID, "", "", "error", err.Error(), now, true)
			return err
		}
		if err6 := w.syncDNSAAAAWithTTL(ctx, rec.Record, ipv6s, rec.Proxied, rec.TTL); err6 != nil {
			_ = w.Store.UpdateDNSRecordSyncDual(rec.ID, joined4, "", "error", "IPv4 已同步，AAAA 同步失败: "+err6.Error(), now, true)
			return err6
		}
		_ = w.Store.UpdateDNSRecordSyncDual(rec.ID, joined4, joined6, "ok", "", now, changed4 || changed6 || rec.LastAt == 0)
		if changed4 || changed6 {
			w.Store.AddLog("info", fmt.Sprintf("DNS 双栈记录已同步：%s -> A=%s, AAAA=%s", rec.Record, joined4, joined6))
		}
		return nil

	default: // "A"
		if len(ipv4s) == 0 {
			_ = w.Store.UpdateDNSRecordSyncDual(rec.ID, "", "", "held", emptyMsgA, now, false)
			return nil
		}
		joined := strings.Join(ipv4s, ",")
		if !verify && rec.LastStatus == "ok" && rec.LastIP == joined && rec.LastError == "" {
			return nil
		}
		changed := rec.LastIP != joined
		if err := w.syncDNSWithTTL(ctx, rec.Record, ipv4s, rec.Proxied, rec.TTL); err != nil {
			_ = w.Store.UpdateDNSRecordSyncDual(rec.ID, "", "", "error", err.Error(), now, true)
			return err
		}
		_ = w.Store.UpdateDNSRecordSyncDual(rec.ID, joined, "", "ok", "", now, changed || rec.LastAt == 0)
		if changed {
			w.Store.AddLog("info", fmt.Sprintf("DNS 记录已同步：%s -> %s", rec.Record, joined))
		}
		return nil
	}
}

func (w *Worker) ddnsRecordName(account app.Account, accounts []app.Account) string {
	domain := normalizeDDNSDomain(w.Store.GetSetting("ddns_domain", ""))
	groupKey := account.GroupKey
	if groupKey == "" {
		groupKey = account.AccessKeyID + "|" + account.RegionID
	}
	count := 0
	for _, item := range accounts {
		key := item.GroupKey
		if key == "" {
			key = item.AccessKeyID + "|" + item.RegionID
		}
		if key == groupKey && item.InstanceID != "" && item.CloudPresence != "missing" {
			count++
		}
	}
	base := ""
	if groups, err := w.Store.LoadGroups(); err == nil {
		for _, group := range groups {
			if group.GroupKey == groupKey {
				base = group.Remark
				break
			}
		}
	}
	if base == "" {
		base = account.Remark
	}
	if base == "" {
		base = account.InstanceName
	}
	if base == "" {
		base = strings.TrimPrefix(account.InstanceID, "i-")
	}
	base = slugDDNS(base)
	if base == "" {
		base = shortHash(account.InstanceID)
	}
	if count > 1 {
		suffix := slugDDNS(account.InstanceName)
		if suffix == "" {
			suffix = slugDDNS(strings.TrimPrefix(account.InstanceID, "i-"))
		}
		if suffix != "" && suffix != base {
			base += "-" + suffix
		}
	}
	if domain == "" {
		return base
	}
	return base + "." + domain
}

func normalizeDDNSDomain(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.TrimPrefix(strings.TrimPrefix(value, "https://"), "http://")
	if index := strings.IndexByte(value, '/'); index >= 0 {
		value = value[:index]
	}
	return strings.Trim(value, ".")
}

func slugDDNS(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = ddnsSlugPattern.ReplaceAllString(value, "-")
	return strings.Trim(strings.TrimSpace(value), "-")
}

func shortHash(value string) string {
	hash := sha1.Sum([]byte(value))
	return hex.EncodeToString(hash[:])[:8]
}

func (w *Worker) syncDNS(ctx context.Context, name string, ips []string, proxy bool) error {
	return w.syncDNSWithTTL(ctx, name, ips, proxy, 0)
}

func (w *Worker) syncDNSWithTTL(ctx context.Context, name string, ips []string, proxy bool, ttl int) error {
	if w.DryRun() {
		return nil
	}
	cfg := w.Store.Settings()
	root := normalizeDDNSDomain(cfg["ddns_domain"])
	name = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), ".")
	if name == "@" && root != "" {
		name = root
	} else if !strings.Contains(name, ".") {
		name += "." + root
	}
	if root == "" || (name != root && !strings.HasSuffix(name, "."+root)) {
		return fmt.Errorf("仅支持根域名 (%s) 下的记录", root)
	}
	if w.SyncDNSFunc != nil {
		return w.SyncDNSFunc(ctx, name, ips, proxy)
	}
	provider := cfg["ddns_provider"]
	key := "ddns_secret_" + provider
	if provider == "" || provider == "cloudflare" {
		key = "ddns_cf_token"
	}
	secret, err := w.Store.OpenSecret(cfg[key])
	if err != nil {
		return err
	}
	c, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	return notify.SyncAWithTTL(c, provider, cfg["ddns_id_"+provider], secret, cfg["ddns_cf_zone_id"], root, name, ips, proxy, ttl)
}

func (w *Worker) syncDNSAAAAWithTTL(ctx context.Context, name string, ipv6s []string, proxy bool, ttl int) error {
	if w.DryRun() {
		return nil
	}
	cfg := w.Store.Settings()
	root := normalizeDDNSDomain(cfg["ddns_domain"])
	name = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(name)), ".")
	if name == "@" && root != "" {
		name = root
	} else if !strings.Contains(name, ".") {
		name += "." + root
	}
	if root == "" || (name != root && !strings.HasSuffix(name, "."+root)) {
		return fmt.Errorf("仅支持根域名 (%s) 下的记录", root)
	}
	if w.SyncDNSAAAAFunc != nil {
		return w.SyncDNSAAAAFunc(ctx, name, ipv6s, proxy)
	}
	provider := cfg["ddns_provider"]
	key := "ddns_secret_" + provider
	if provider == "" || provider == "cloudflare" {
		key = "ddns_cf_token"
	}
	secret, err := w.Store.OpenSecret(cfg[key])
	if err != nil {
		return err
	}
	c, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	return notify.SyncAAAAWithTTL(c, provider, cfg["ddns_id_"+provider], secret, cfg["ddns_cf_zone_id"], root, name, ipv6s, proxy, ttl)
}
