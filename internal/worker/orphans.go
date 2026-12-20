package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/store"
)

// protectedEIPReason checks whether an EIP allocation is actively referenced by
// local controller state (in-flight/retained EIP replacement, active managed
// account, soft-breaker eip_unbound stash, or enabled Spot rebuild template).
// Fails closed on any store read error so transient DB errors never permit deletion.
func protectedEIPReason(st *store.Store, resID string) (string, error) {
	resID = strings.TrimSpace(resID)
	if st == nil || resID == "" {
		return "", nil
	}
	repls, err := st.ListActiveOrKeptEIPReplacements()
	if err != nil {
		return "", fmt.Errorf("检查换 IP 保留回退状态失败: %w", err)
	}
	for _, r := range repls {
		if strings.TrimSpace(r.OldAllocationID) == resID || strings.TrimSpace(r.NewAllocationID) == resID {
			return "处于换 IP 保留回退流程中，请在换 IP 卡片内操作", nil
		}
	}
	accounts, err := st.LoadAccounts(false)
	if err != nil {
		return "", fmt.Errorf("检查受控实例 EIP 关联失败: %w", err)
	}
	for _, a := range accounts {
		if a.SoftBreakerState == "eip_unbound" && strings.TrimSpace(a.SoftBreakerMeta) != "" {
			var meta softBreakerPayload
			if jErr := json.Unmarshal([]byte(a.SoftBreakerMeta), &meta); jErr == nil && strings.TrimSpace(meta.EIPAllocationID) == resID {
				return fmt.Sprintf("该 EIP 正处于实例 %s 的软熔断暂存状态（解除软熔断后需回绑），禁止直接释放", accountLabel(a)), nil
			}
		}
		if strings.TrimSpace(a.EIPAllocationID) == resID {
			return fmt.Sprintf("该 EIP 仍关联在受控实例 %s 上，禁止直接释放", accountLabel(a)), nil
		}
	}
	templates, err := st.ListSpotTemplates()
	if err != nil {
		return "", fmt.Errorf("检查抢占式重建模板 EIP 引用失败: %w", err)
	}
	for _, tpl := range templates {
		if tpl.Enabled && strings.TrimSpace(tpl.EIPAllocationID) == resID {
			return fmt.Sprintf("该 EIP 正被启用的抢占式重建模板 #%d 引用，禁止直接释放", tpl.ID), nil
		}
	}
	return "", nil
}

type OrphanAuditItem struct {
	Kind              string  `json:"kind"` // idle_eip | unattached_disk | old_snapshot | keep_charging_stopped | non_cdt_traffic | pay_by_bandwidth
	GroupKey          string  `json:"groupKey"`
	GroupRemark       string  `json:"groupRemark"`
	RegionID          string  `json:"regionId"`
	SiteType          string  `json:"siteType"`
	ResourceID        string  `json:"resourceId"`
	AccountID         int64   `json:"accountId,omitempty"`
	Name              string  `json:"name"`
	Detail            string  `json:"detail"`
	EstMonthlyWaste   float64 `json:"estMonthlyWaste"`
	Currency          string  `json:"currency"`
	CanCleanup        bool    `json:"canCleanup"`
	CleanupLabel      string  `json:"cleanupLabel"`
	CleanupBlockedMsg string  `json:"cleanupBlockedMsg,omitempty"`
}

type OrphanScanResult struct {
	Items           []OrphanAuditItem  `json:"items"`
	WasteByCurrency map[string]float64 `json:"wasteByCurrency"`
	Warnings        []string           `json:"warnings"`
	ScannedAt       int64              `json:"scannedAt"`
}

type OrphanCleanupRequest struct {
	Kind       string `json:"kind"`
	GroupKey   string `json:"groupKey"`
	RegionID   string `json:"regionId"`
	ResourceID string `json:"resourceId"`
	AccountID  int64  `json:"accountId"`
}

type cdtStatusClient interface {
	GetCDTServiceStatus(ctx context.Context) (*cloud.CDTServiceStatus, error)
}

// ScanOrphanResources scans all configured accounts for idle EIPs, unattached disks,
// orphan snapshots, KeepCharging stopped ECS instances, and high-cost traffic traps
// (non-CDT PayByTraffic and PayByBandwidth >= 5 Mbps), deduplicating by Owner|RegionID.
func ScanOrphanResources(ctx context.Context, st *store.Store, fixedCloud cloud.Client, factory func(app.AccountGroup) cloud.Client) (*OrphanScanResult, error) {
	if st == nil {
		return nil, fmt.Errorf("store is nil")
	}
	groups, err := st.LoadGroups()
	if err != nil {
		return nil, err
	}
	accounts, _ := st.LoadAccounts(false)

	items := make([]OrphanAuditItem, 0)
	warnings := make([]string, 0)
	wasteByCur := map[string]float64{}

	// 1. Check stopped ECS instances still in KeepCharging mode.
	for _, a := range accounts {
		if a.CloudPresence == "missing" || !strings.EqualFold(a.InstanceStatus, "Stopped") {
			continue
		}
		if strings.EqualFold(a.StoppedMode, "KeepCharging") || (a.StoppedMode == "" && !strings.EqualFold(a.PreferredStopMode, "StopCharging")) {
			if strings.EqualFold(a.InstanceChargeType, "PrePaid") {
				continue
			}
			isSpot := strings.HasPrefix(a.SpotStrategy, "Spot")
			cur := "CNY"
			est := 35.0
			if app.NormalizeSiteType(a.SiteType) == "international" {
				cur = "USD"
				est = 5.0
			}
			name := strings.TrimSpace(a.InstanceName)
			if name == "" {
				name = a.InstanceID
			}
			blocked := ""
			if isSpot {
				// Alibaba Cloud VPC Spot instances can support StopCharging, but releasing
				// compute capacity risks NoStock/price-limit failures on restart, so skip auto-converting.
				blocked = "抢占式实例节省停机会释放计算库存，再次开机可能因库存不足或价格波动失败，暂不自动改为 StopCharging"
			}
			items = append(items, OrphanAuditItem{
				Kind:              "keep_charging_stopped",
				GroupKey:          a.GroupKey,
				GroupRemark:       a.Remark,
				RegionID:          a.RegionID,
				SiteType:          a.SiteType,
				ResourceID:        a.InstanceID,
				AccountID:         a.ID,
				Name:              name,
				Detail:            "实例已停机但处于普通停机（KeepCharging），vCPU 与内存仍在持续计费",
				EstMonthlyWaste:   est,
				Currency:          cur,
				CanCleanup:        !isSpot,
				CleanupLabel:      "改为节省停机",
				CleanupBlockedMsg: blocked,
			})
			wasteByCur[cur] += est
		}
	}

	// 2. Scan cloud regions deduplicated by Owner|RegionID (falls back to AK|RegionID).
	seenScan := map[string]bool{}
	cdtCheckedOwner := map[string]bool{}
	cdtByOwner := map[string]*bool{}
	for _, g := range groups {
		if ctx.Err() != nil {
			break
		}
		if g.AccessKeyID == "" || g.RegionID == "" {
			continue
		}
		owner := st.Owner(g.AccessKeyID)
		ownerKey := owner
		if ownerKey == "" {
			ownerKey = g.AccessKeyID
		}
		dedupKey := g.AccessKeyID + "|" + g.RegionID
		if owner != "" {
			dedupKey = "owner:" + owner + "|" + g.RegionID
		}
		if seenScan[dedupKey] {
			continue
		}
		seenScan[dedupKey] = true

		var client cloud.Client
		if factory != nil {
			client = factory(g)
		} else if fixedCloud != nil {
			client = fixedCloud
		} else {
			client = cloud.NewRPCService(g.AccessKeyID, g.AccessKeySecret, g.RegionID).WithSite(g.SiteType)
		}
		// Best-effort CDT activation check once per owner (silently skip if mock
		// client doesn't implement GetCDTServiceStatus or RAM lacks CDT read perm).
		if !cdtCheckedOwner[ownerKey] {
			cdtCheckedOwner[ownerKey] = true
			if cdtCli, ok := client.(cdtStatusClient); ok && cdtCli != nil {
				cdtCtx, cdtCancel := context.WithTimeout(ctx, 8*time.Second)
				stRes, cErr := cdtCli.GetCDTServiceStatus(cdtCtx)
				cdtCancel()
				if cErr == nil && stRes != nil {
					v := stRes.Enabled
					cdtByOwner[ownerKey] = &v
				}
			}
		}
		orphanCli, ok := client.(cloud.OrphanResourceClient)
		if !ok {
			continue
		}

		cur := "CNY"
		eipMonthCost := 14.4
		diskPerGiB := 0.30
		snapPerGiB := 0.12
		if app.NormalizeSiteType(g.SiteType) == "international" {
			cur = "USD"
			eipMonthCost = 2.16
			diskPerGiB = 0.045
			snapPerGiB = 0.018
		}
		gLabel := strings.TrimSpace(g.Remark)
		if gLabel == "" {
			gLabel = g.RegionID
		}

		scanCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		eips, eErr := orphanCli.DescribeAvailableEIPs(scanCtx, g.RegionID)
		cancel()
		if eErr != nil {
			warnings = append(warnings, fmt.Sprintf("%s (%s) 扫描闲置 EIP 失败: %v", gLabel, g.RegionID, eErr))
		} else {
			for _, e := range eips {
				canDel := true
				blockMsg := ""
				protReason, protErr := protectedEIPReason(st, e.AllocationID)
				switch {
				case protErr != nil:
					canDel = false
					blockMsg = fmt.Sprintf("核对本地受保护 EIP 状态失败，暂禁止直接释放: %v", protErr)
				case protReason != "":
					canDel = false
					blockMsg = protReason
				case e.DeletionProtection:
					canDel = false
					blockMsg = "已开启删除保护，请先在阿里云控制台关闭"
				case strings.EqualFold(e.ChargeType, "PrePaid"):
					canDel = false
					blockMsg = "包年包月 EIP，不支持直接释放（需前往费用中心退订）"
				case e.BandwidthPackageID != "":
					canDel = false
					blockMsg = fmt.Sprintf("仍挂载在共享带宽包 %s 中，需先移出带宽包后再释放", e.BandwidthPackageID)
				}
				items = append(items, OrphanAuditItem{
					Kind:              "idle_eip",
					GroupKey:          g.GroupKey,
					GroupRemark:       gLabel,
					RegionID:          g.RegionID,
					SiteType:          g.SiteType,
					ResourceID:        e.AllocationID,
					Name:              e.IPAddress,
					Detail:            fmt.Sprintf("未绑定实例的闲置 EIP (%s, %s Mbps)", e.AllocationID, e.Bandwidth),
					EstMonthlyWaste:   eipMonthCost,
					Currency:          cur,
					CanCleanup:        canDel,
					CleanupLabel:      "安全释放 EIP",
					CleanupBlockedMsg: blockMsg,
				})
				wasteByCur[cur] += eipMonthCost
			}
		}

		scanCtx2, cancel2 := context.WithTimeout(ctx, 10*time.Second)
		disks, dErr := orphanCli.DescribeAvailableDisks(scanCtx2, g.RegionID)
		cancel2()
		if dErr != nil {
			warnings = append(warnings, fmt.Sprintf("%s (%s) 扫描未挂载云盘失败: %v", gLabel, g.RegionID, dErr))
		} else {
			for _, d := range disks {
				est := math.Round(float64(max(d.SizeGiB, 20))*diskPerGiB*100) / 100
				name := strings.TrimSpace(d.DiskName)
				if name == "" {
					name = d.DiskID
				}
				canDel := true
				blockMsg := ""
				switch {
				case strings.EqualFold(d.ChargeType, "PrePaid"):
					canDel = false
					blockMsg = "包年包月云盘不支持 API 直接删除，请前往阿里云费用中心退订"
				case !d.Portable:
					canDel = false
					blockMsg = "非独立可卸载云盘，无法直接删除"
				case strings.EqualFold(d.Type, "system"):
					canDel = false
					blockMsg = "系统盘类型请先核对关联实例后再手动处理"
				}
				items = append(items, OrphanAuditItem{
					Kind:              "unattached_disk",
					GroupKey:          g.GroupKey,
					GroupRemark:       gLabel,
					RegionID:          g.RegionID,
					SiteType:          g.SiteType,
					ResourceID:        d.DiskID,
					Name:              name,
					Detail:            fmt.Sprintf("未挂载云盘 (%d GiB %s, %s)", d.SizeGiB, d.Category, d.Type),
					EstMonthlyWaste:   est,
					Currency:          cur,
					CanCleanup:        canDel,
					CleanupLabel:      "删除闲置云盘",
					CleanupBlockedMsg: blockMsg,
				})
				wasteByCur[cur] += est
			}
		}

		scanCtx3, cancel3 := context.WithTimeout(ctx, 10*time.Second)
		snaps, sErr := orphanCli.DescribeOrphanSnapshots(scanCtx3, g.RegionID)
		cancel3()
		if sErr != nil {
			warnings = append(warnings, fmt.Sprintf("%s (%s) 扫描孤儿快照失败: %v", gLabel, g.RegionID, sErr))
		} else {
			for _, sn := range snaps {
				est := math.Round(float64(max(sn.SourceDiskSize, 20))*snapPerGiB*100) / 100
				name := strings.TrimSpace(sn.SnapshotName)
				if name == "" {
					name = sn.SnapshotID
				}
				canDel := true
				blockMsg := ""
				detail := fmt.Sprintf("非镜像快照 (%d GiB, 创建于 %s)", sn.SourceDiskSize, sn.CreationTime)
				usage := strings.ToLower(strings.TrimSpace(sn.Usage))
				if usage != "" && usage != "none" {
					canDel = false
					blockMsg = fmt.Sprintf("该快照正在被镜像或云盘引用 (%s)，禁止直接删除", sn.Usage)
				} else if sn.Category == "archive" {
					detail += " · 归档快照（未满60天删除可能收提前删除费）"
				}
				if sn.RetentionDays > 0 {
					detail += fmt.Sprintf(" · %d天自动过期", sn.RetentionDays)
				}
				items = append(items, OrphanAuditItem{
					Kind:              "old_snapshot",
					GroupKey:          g.GroupKey,
					GroupRemark:       gLabel,
					RegionID:          g.RegionID,
					SiteType:          g.SiteType,
					ResourceID:        sn.SnapshotID,
					Name:              name,
					Detail:            detail,
					EstMonthlyWaste:   est,
					Currency:          cur,
					CanCleanup:        canDel,
					CleanupLabel:      "删除孤儿快照",
					CleanupBlockedMsg: blockMsg,
				})
				wasteByCur[cur] += est
			}
		}
	}

	// 3. Audit running instances for non-CDT PayByTraffic and high-cost PayByBandwidth traps.
	seenTrapInst := map[string]bool{}
	for _, a := range accounts {
		if a.CloudPresence == "missing" || a.InstanceID == "" || !strings.EqualFold(a.InstanceStatus, "Running") {
			continue
		}
		instKey := a.RegionID + "|" + a.InstanceID
		if seenTrapInst[instKey] {
			continue
		}
		seenTrapInst[instKey] = true

		ownerKey := st.Owner(a.AccessKeyID)
		if ownerKey == "" {
			ownerKey = a.AccessKeyID
		}
		cdtEnabled := cdtByOwner[ownerKey]
		ci := cloud.Instance{
			ID:                 a.InstanceID,
			Name:               a.DisplayName(),
			Status:             a.InstanceStatus,
			PublicIP:           a.PublicIP,
			Allocation:         a.EIPAllocationID,
			InternetChargeType: a.InternetChargeType,
			InternetBandwidth:  a.InternetBandwidth,
		}
		findings := cloud.DetectTrafficCostTraps(a.RegionID, []cloud.Instance{ci}, cdtEnabled)
		if len(findings) == 0 {
			continue
		}
		cur := "CNY"
		if app.NormalizeSiteType(a.SiteType) == "international" {
			cur = "USD"
		}
		for _, f := range findings {
			items = append(items, OrphanAuditItem{
				Kind:              f.Type,
				GroupKey:          a.GroupKey,
				GroupRemark:       a.Remark,
				RegionID:          a.RegionID,
				SiteType:          a.SiteType,
				ResourceID:        f.ResourceID,
				AccountID:         a.ID,
				Name:              f.Name,
				Detail:            f.Detail,
				EstMonthlyWaste:   0,
				Currency:          cur,
				CanCleanup:        f.CanDelete,
				CleanupLabel:      "只读诊断项",
				CleanupBlockedMsg: f.Warning,
			})
		}
	}

	for k, v := range wasteByCur {
		wasteByCur[k] = math.Round(v*100) / 100
	}
	return &OrphanScanResult{
		Items:           items,
		WasteByCurrency: wasteByCur,
		Warnings:        warnings,
		ScannedAt:       time.Now().Unix(),
	}, nil
}

// CleanupOrphanResource safely cleans a single verified orphan item with pre-delete cloud verification.
func CleanupOrphanResource(ctx context.Context, st *store.Store, fixedCloud cloud.Client, factory func(app.AccountGroup) cloud.Client, req OrphanCleanupRequest) (string, error) {
	if st == nil {
		return "", fmt.Errorf("store is nil")
	}
	if st.GetSetting("dry_run", "0") == "1" {
		return "", fmt.Errorf("当前处于演练模式，未执行真实清理操作")
	}
	kind := strings.TrimSpace(req.Kind)
	resID := strings.TrimSpace(req.ResourceID)
	regionID := strings.TrimSpace(req.RegionID)
	if kind == "" || resID == "" {
		return "", fmt.Errorf("缺少清理参数")
	}

	st.ActionMu.Lock()
	defer st.ActionMu.Unlock()

	if kind == "non_cdt_traffic" || kind == "pay_by_bandwidth" {
		return "", fmt.Errorf("诊断告警 %q 为只读风险提示，不可执行自动清理操作", kind)
	}

	if kind == "keep_charging_stopped" {
		if req.AccountID <= 0 {
			return "", fmt.Errorf("缺少实例账号 ID")
		}
		acc, err := st.Account(req.AccountID, false)
		if err != nil || acc == nil {
			return "", fmt.Errorf("实例不存在")
		}
		if resID != "" && acc.InstanceID != "" && resID != acc.InstanceID {
			return "", fmt.Errorf("目标实例 ID (%s) 与账号记录 (%s) 不一致，拒绝修改停机模式", resID, acc.InstanceID)
		}
		if acc.CloudPresence == "missing" {
			return "", fmt.Errorf("云端实例处于缺失状态，禁止修改停机模式")
		}
		if strings.EqualFold(acc.InstanceStatus, "Releasing") {
			return "", fmt.Errorf("实例正在释放中，禁止修改停机模式")
		}
		if strings.EqualFold(acc.InstanceChargeType, "PrePaid") {
			return "", fmt.Errorf("包年包月实例不支持 StopCharging 省钱停机")
		}
		if strings.HasPrefix(acc.SpotStrategy, "Spot") {
			// Alibaba Cloud VPC Spot instances can support StopCharging, but releasing
			// compute capacity risks NoStock/price-limit failures on restart, so refuse auto-conversion here.
			return "", fmt.Errorf("抢占式实例节省停机会释放计算库存，再次开机可能因库存不足或价格波动失败，暂不自动改为 StopCharging")
		}
		if err := st.SetPreferredStopMode(acc.ID, "StopCharging"); err != nil {
			return "", err
		}
		st.AddLog("info", fmt.Sprintf("隐形扣费清理：已将实例 %s 停机偏好设为 StopCharging（下次停机生效；当前已停机实例请先开机再省钱停机）", acc.InstanceID))
		return "已将实例停机偏好设为 StopCharging（节省停机）", nil
	}

	groups, _ := st.LoadGroups()
	var targetGroup *app.AccountGroup
	for i := range groups {
		if groups[i].GroupKey == req.GroupKey {
			g := groups[i]
			targetGroup = &g
			break
		}
	}
	if targetGroup == nil {
		return "", fmt.Errorf("未找到对应的云账号组")
	}
	if regionID == "" {
		regionID = targetGroup.RegionID
	}
	if regionID != targetGroup.RegionID {
		return "", fmt.Errorf("目标地域与账号组不匹配")
	}

	var client cloud.Client
	if factory != nil {
		client = factory(*targetGroup)
	} else if fixedCloud != nil {
		client = fixedCloud
	} else {
		client = cloud.NewRPCService(targetGroup.AccessKeyID, targetGroup.AccessKeySecret, targetGroup.RegionID).WithSite(targetGroup.SiteType)
	}

	cleanCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	switch kind {
	case "idle_eip":
		if protReason, protErr := protectedEIPReason(st, resID); protErr != nil {
			return "", fmt.Errorf("释放前核对本地 EIP 保护状态失败，禁止直接释放: %v", protErr)
		} else if protReason != "" {
			return "", fmt.Errorf("%s", protReason)
		}
		if svc, ok := client.(*cloud.Service); ok {
			e, found, err := svc.DescribeEIPByID(cleanCtx, regionID, resID)
			if err != nil {
				return "", fmt.Errorf("释放前核对 EIP 状态失败: %v", err)
			}
			if !found || e == nil {
				return "", fmt.Errorf("该 EIP 已绑定实例或已被释放，取消操作")
			}
			if e.DeletionProtection {
				return "", fmt.Errorf("该 EIP 已开启删除保护，无法释放")
			}
			if strings.EqualFold(e.ChargeType, "PrePaid") || e.BandwidthPackageID != "" {
				return "", fmt.Errorf("该 EIP 为包年包月或仍在共享带宽包内，不可直接释放")
			}
		} else if oCli, ok := client.(cloud.OrphanResourceClient); ok {
			eips, err := oCli.DescribeAvailableEIPs(cleanCtx, regionID)
			if err != nil {
				return "", fmt.Errorf("释放前核对 EIP 状态失败: %v", err)
			}
			found := false
			for _, e := range eips {
				if e.AllocationID == resID {
					if e.DeletionProtection {
						return "", fmt.Errorf("该 EIP 已开启删除保护，无法释放")
					}
					if strings.EqualFold(e.ChargeType, "PrePaid") || e.BandwidthPackageID != "" {
						return "", fmt.Errorf("该 EIP 为包年包月或仍在共享带宽包内，不可直接释放")
					}
					found = true
					break
				}
			}
			if !found {
				return "", fmt.Errorf("该 EIP 已绑定实例或已被释放，取消操作")
			}
		} else {
			return "", fmt.Errorf("当前云客户端不支持释放前核对 EIP 状态，禁止直接释放")
		}
		if err := client.ReleaseEIP(cleanCtx, regionID, resID); err != nil {
			return "", fmt.Errorf("释放闲置 EIP 失败: %v", err)
		}
		st.AddLog("info", fmt.Sprintf("隐形扣费清理：已安全释放闲置 EIP %s (%s)", resID, regionID))
		return "闲置 EIP 已安全释放", nil

	case "unattached_disk":
		if svc, ok := client.(*cloud.Service); ok {
			d, found, err := svc.DescribeDiskByID(cleanCtx, regionID, resID)
			if err != nil {
				return "", fmt.Errorf("删除前核对云盘状态失败: %v", err)
			}
			if !found || d == nil {
				return "", fmt.Errorf("该云盘已挂载实例或不存在，取消删除")
			}
			if strings.EqualFold(d.ChargeType, "PrePaid") || !d.Portable || strings.EqualFold(d.Type, "system") {
				return "", fmt.Errorf("该云盘为包年包月、系统盘或不可独立删除")
			}
		}
		oCli, ok := client.(cloud.OrphanResourceClient)
		if !ok {
			return "", fmt.Errorf("当前云客户端不支持删除云盘")
		}
		if err := oCli.DeleteDisk(cleanCtx, regionID, resID); err != nil {
			return "", fmt.Errorf("删除闲置云盘失败: %v", err)
		}
		st.AddLog("info", fmt.Sprintf("隐形扣费清理：已删除未挂载独立云盘 %s (%s)", resID, regionID))
		return "闲置云盘已安全删除", nil

	case "old_snapshot":
		oCli, ok := client.(cloud.OrphanResourceClient)
		if !ok {
			return "", fmt.Errorf("当前云客户端不支持删除快照")
		}
		if svc, isSvc := client.(*cloud.Service); isSvc {
			sn, found, err := svc.DescribeSnapshotByID(cleanCtx, regionID, resID)
			if err != nil {
				return "", fmt.Errorf("删除前核对快照状态失败: %v", err)
			}
			if !found || sn == nil {
				return "", fmt.Errorf("该快照已不存在")
			}
			usage := strings.ToLower(strings.TrimSpace(sn.Usage))
			if usage != "" && usage != "none" {
				return "", fmt.Errorf("该快照正在被镜像或云盘引用 (%s)，禁止删除", sn.Usage)
			}
		} else {
			snaps, err := oCli.DescribeOrphanSnapshots(cleanCtx, regionID)
			if err != nil {
				return "", fmt.Errorf("删除前核对快照状态失败: %v", err)
			}
			found := false
			for _, sn := range snaps {
				if sn.SnapshotID == resID {
					usage := strings.ToLower(strings.TrimSpace(sn.Usage))
					if usage != "" && usage != "none" {
						return "", fmt.Errorf("该快照正在被镜像或云盘引用 (%s)，禁止删除", sn.Usage)
					}
					found = true
					break
				}
			}
			if !found {
				return "", fmt.Errorf("该快照已不存在或正在被镜像引用，取消删除")
			}
		}
		if err := oCli.DeleteSnapshot(cleanCtx, regionID, resID); err != nil {
			return "", fmt.Errorf("删除孤儿快照失败: %v", err)
		}
		st.AddLog("info", fmt.Sprintf("隐形扣费清理：已删除孤儿快照 %s (%s)", resID, regionID))
		return "孤儿快照已安全删除", nil
	default:
		return "", fmt.Errorf("不支持的清理类型")
	}
}
