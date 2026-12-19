package worker

import (
	"context"
	"crypto/rand"
	"encoding/base64"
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

var errSpotCooldown = fmt.Errorf("抢占式重建冷却中，稍后重试")

func (w *Worker) rebuildSpot(ctx context.Context, job *store.Job) error {
	var payload struct {
		OldAccountID  int64  `json:"oldAccountId"`
		OldEIPManaged *bool  `json:"oldEIPManaged,omitempty"`
		TemplateID    int64  `json:"templateId"`
		Reason        string `json:"reason"`
		Manual        bool   `json:"manual"`
	}
	if err := json.Unmarshal([]byte(job.Payload), &payload); err != nil {
		return err
	}
	if w.DryRun() {
		return nil
	}
	tpl, err := w.Store.GetSpotTemplate(payload.TemplateID)
	if err != nil {
		return err
	}
	if tpl == nil {
		return fmt.Errorf("抢占式重建模板 #%d 不存在", payload.TemplateID)
	}
	if payload.OldAccountID == 0 {
		payload.OldAccountID = tpl.AccountID
	}
	if !payload.Manual && w.Store.Paused(payload.OldAccountID, time.Now()) {
		return nil
	}
	if !payload.Manual && (!tpl.Enabled || w.Store.Paused(tpl.AccountID, time.Now())) {
		return nil
	}

	now := time.Now()
	today := app.BillingNow(now).Format("2006-01-02")
	if !payload.Manual {
		if tpl.LastRebuildDate == today && tpl.RebuildsToday >= tpl.MaxRebuildsPerDay {
			w.Store.AddLog("warning", fmt.Sprintf("抢占式模板 #%d 已达今日最大重建次数 (%d)，跳过自动重建", tpl.ID, tpl.MaxRebuildsPerDay))
			return nil
		}
		if tpl.LastRebuildAt > 0 && now.Unix()-tpl.LastRebuildAt < int64(tpl.CooldownSeconds) {
			return errSpotCooldown
		}
	}

	groups, err := w.Store.LoadGroups()
	if err != nil {
		return err
	}
	var group *app.AccountGroup
	for i := range groups {
		if groups[i].GroupKey == tpl.GroupKey {
			group = &groups[i]
			break
		}
	}
	if group == nil {
		return fmt.Errorf("抢占式重建模板关联的账号组 %s 不存在", tpl.GroupKey)
	}
	if group.ScheduleBlockedByTraffic && !payload.Manual {
		w.Store.AddLog("warning", fmt.Sprintf("账号组 %s 处于流量保护封锁中，已取消抢占式自动重建", group.Remark))
		return nil
	}

	region := tpl.RegionID
	if region == "" {
		region = group.RegionID
	}

	client := w.Cloud
	if w.CloudFactory != nil {
		targetGroup := *group
		if region != "" {
			targetGroup.RegionID = region
		}
		client = w.CloudFactory(targetGroup)
	}
	if client == nil {
		return fmt.Errorf("云客户端未配置")
	}

	if tpl.PublicIPMode != "eip" && tpl.Bandwidth > 100 {
		return fmt.Errorf("普通公网新建带宽超过文档上限，未修改原配置，请核对模板")
	}
	// Guard against accidentally launching a non-Spot PayAsYouGo instance from a Spot template.
	spotStrategy, sErr := store.NormalizeSpotStrategy(tpl.SpotStrategy)
	if sErr != nil {
		return sErr
	}
	tpl.SpotStrategy = spotStrategy
	if tpl.SpotStrategy == "SpotWithPriceLimit" && !(tpl.SpotPriceLimit > 0 && !math.IsInf(tpl.SpotPriceLimit, 0)) {
		return fmt.Errorf("抢占式重建模板为限价策略 (SpotWithPriceLimit)，必须设置大于 0 的最高出价")
	}

	// Build candidate instance types queue: primary type first, then configured fallbacks (F8).
	candidateTypes := []string{strings.TrimSpace(tpl.InstanceType)}
	for _, fb := range tpl.FallbackInstanceTypes {
		if v := strings.TrimSpace(fb); v != "" && v != candidateTypes[0] {
			candidateTypes = append(candidateTypes, v)
		}
	}

	loginPort := tpl.LoginPort
	if loginPort <= 0 {
		loginPort = loginPortForOS(tpl.OSKey)
	}
	primaryArch := inferArchFromInstanceType(candidateTypes[0])
	archImages := map[string]string{}
	if img := strings.TrimSpace(tpl.ImageID); img != "" {
		archImages[primaryArch] = img
	}
	resolveImageForArch := func(arch string) string {
		if img, ok := archImages[arch]; ok {
			return img
		}
		resolved := ""
		if preflight, ok := client.(cloud.PreflightClient); ok {
			if imgs, iErr := preflight.DescribeImagesForArchitecture(ctx, region, tpl.OSKey, arch); iErr == nil && len(imgs) > 0 {
				resolved = stringOr(imgs[0], "ImageId", stringOr(imgs[0], "imageId", ""))
			}
		}
		archImages[arch] = resolved
		return resolved
	}

	password := tpl.LoginPassword
	if password == "" {
		password = generateSpotPassword()
	}
	instName := tpl.InstanceName
	if instName == "" {
		instName = "spot-" + app.BillingNow(now).Format("0102-1504")
	}

	type attemptChoice struct {
		instType string
		zoneID   string
		imageID  string
	}
	attempts := make([]attemptChoice, 0, len(candidateTypes)*2)
	anyImageResolved := false
	for _, candType := range candidateTypes {
		candImg := resolveImageForArch(inferArchFromInstanceType(candType))
		if candImg == "" {
			continue
		}
		anyImageResolved = true
		var zones []string
		if tpl.ZoneID != "" && candType == candidateTypes[0] {
			zones = append(zones, tpl.ZoneID)
		}
		if spotPreflight, ok := client.(cloud.SpotPreflightClient); ok {
			if zList, zErr := spotPreflight.DescribeAvailableZonesWithSpot(ctx, region, candType, tpl.DiskCategory, tpl.SpotStrategy); zErr == nil {
				for _, z := range zList {
					if zid := stringOr(z, "ZoneId", stringOr(z, "zoneId", "")); zid != "" {
						dup := false
						for _, cur := range zones {
							if cur == zid {
								dup = true
								break
							}
						}
						if !dup {
							zones = append(zones, zid)
						}
					}
				}
			}
		}
		if len(zones) == 0 {
			if tpl.ZoneID != "" {
				zones = append(zones, tpl.ZoneID)
			} else if zList, zErr := client.DescribeZones(ctx, region); zErr == nil {
				for _, z := range zList {
					if zid := stringOr(z, "ZoneId", stringOr(z, "zoneId", "")); zid != "" {
						zones = append(zones, zid)
						if len(zones) >= 2 {
							break
						}
					}
				}
			}
		}
		// Prefer cheapest in-stock zone via real-time Spot Price Radar when available.
		if svc, ok := client.(*cloud.Service); ok && len(zones) > 1 {
			pCtx, pCancel := context.WithTimeout(ctx, 8*time.Second)
			osType := "linux"
			if strings.Contains(strings.ToLower(tpl.OSKey), "win") {
				osType = "windows"
			}
			if quotes, qErr := svc.DescribeSpotPriceHistory(pCtx, region, candType, "", osType, tpl.SpotDuration); qErr == nil && len(quotes) > 0 {
				type spotSample struct {
					price float64
					ts    string
				}
				latestByZone := map[string]spotSample{}
				for _, q := range quotes {
					if q.SpotPrice <= 0 || q.ZoneID == "" {
						continue
					}
					if cur, exists := latestByZone[q.ZoneID]; !exists || q.Timestamp >= cur.ts {
						latestByZone[q.ZoneID] = spotSample{price: q.SpotPrice, ts: q.Timestamp}
					}
				}
				sort.SliceStable(zones, func(i, j int) bool {
					pi, oki := latestByZone[zones[i]]
					pj, okj := latestByZone[zones[j]]
					if oki && okj {
						return pi.price < pj.price
					}
					return oki && !okj
				})
			}
			pCancel()
		}
		for i, zid := range zones {
			if i >= 2 && candType != candidateTypes[0] {
				break
			}
			attempts = append(attempts, attemptChoice{instType: candType, zoneID: zid, imageID: candImg})
		}
	}
	if !anyImageResolved {
		_ = w.Store.RecordSpotRebuildAttempt(tpl.ID, 0, "", "", "未配置可用镜像 ID", now)
		return fmt.Errorf("抢占式重建缺少有效镜像 ID")
	}
	if len(attempts) == 0 {
		_ = w.Store.RecordSpotRebuildAttempt(tpl.ID, 0, "", "", "无可用区库存", now)
		return fmt.Errorf("抢占式重建未找到可用区或可用规格库存")
	}

	type createdNet struct {
		vpcID     string
		vswitchID string
		sgID      string
		ready     bool
	}
	createdByZone := map[string]*createdNet{}
	var orphanNets []createdNet
	var run cloud.RunResult
	var zoneID, chosenType, vpcID, vswitchID, sgID string
	var runErr error
	for idx, att := range attempts {
		zoneID = att.zoneID
		chosenType = att.instType
		vpcID, vswitchID, sgID = tpl.VPCID, tpl.VSwitchID, tpl.SecurityGroupID
		// Only reuse template's VSwitch if attempting the template's original zone.
		if tpl.ZoneID != "" && zoneID != tpl.ZoneID {
			vswitchID = ""
		}
		// If template already has a VPC + SG, reuse them on fallback zones by finding or
		// creating a VSwitch inside the same VPC instead of burning extra VPC quota!
		if vpcID != "" && sgID != "" && vswitchID == "" {
			if svc, ok := client.(*cloud.Service); ok {
				if fbVS, vsErr := svc.EnsureVSwitchInVPC(ctx, region, vpcID, zoneID); vsErr == nil && fbVS != "" {
					vswitchID = fbVS
				}
			}
		}
		if vpcID == "" || vswitchID == "" || sgID == "" {
			if cachedNet, ok := createdByZone[zoneID]; ok && cachedNet.ready {
				vpcID, vswitchID, sgID = cachedNet.vpcID, cachedNet.vswitchID, cachedNet.sgID
			} else {
				var cVPC, cVS, cSG string
				if networkClient, ok := client.(cloud.NetworkClient); ok {
					cVPC, cVS, cSG, runErr = networkClient.PrepareNetworkForPort(ctx, region, "192.168.0.0/16", zoneID, tpl.ClientCIDR, loginPort)
				} else {
					cVPC, cVS, cSG, runErr = client.PrepareNetwork(ctx, region, "192.168.0.0/16", zoneID, tpl.ClientCIDR)
				}
				if runErr != nil {
					if cVPC != "" || cVS != "" || cSG != "" {
						orphanNets = append(orphanNets, createdNet{vpcID: cVPC, vswitchID: cVS, sgID: cSG})
					}
					continue
				}
				vpcID, vswitchID, sgID = cVPC, cVS, cSG
				createdByZone[zoneID] = &createdNet{vpcID: cVPC, vswitchID: cVS, sgID: cSG, ready: true}
			}
		}
		clientToken := job.JobID
		if idx > 0 {
			clientToken = fmt.Sprintf("%s-fb%d", job.JobID, idx)
		}
		run, runErr = client.RunInstances(ctx, cloud.RunRequest{
			RegionID:        region,
			ZoneID:          zoneID,
			InstanceType:    chosenType,
			ImageID:         att.imageID,
			InstanceName:    instName,
			VPCID:           vpcID,
			VSwitchID:       vswitchID,
			SecurityGroupID: sgID,
			Bandwidth:       tpl.Bandwidth,
			DiskSize:        tpl.DiskSize,
			DiskCategory:    tpl.DiskCategory,
			PublicIPMode:    tpl.PublicIPMode,
			Password:        password,
			LoginPort:       loginPort,
			ClientToken:     clientToken,
			SpotStrategy:    tpl.SpotStrategy,
			SpotPriceLimit:  tpl.SpotPriceLimit,
			SpotDuration:    tpl.SpotDuration,
		})
		if runErr == nil {
			if chosenType != tpl.InstanceType || (tpl.ZoneID != "" && zoneID != tpl.ZoneID) {
				w.Store.AddLog("info", fmt.Sprintf("抢占式重建自动兜底成功：模板 #%d 由备选规格 %s（%s）创建 %s", tpl.ID, chosenType, zoneID, run.InstanceID))
			}
			break
		}
		w.Store.AddLog("warning", fmt.Sprintf("抢占式重建尝试规格 %s（%s）失败，继续尝试下一个兜底项: %v", chosenType, zoneID, runErr))
	}
	// Clean up every newly created network not bound to the winning instance so we never leak VPC quota.
	for z, cn := range createdByZone {
		if runErr == nil && z == zoneID && cn.vpcID == vpcID && cn.vswitchID == vswitchID && cn.sgID == sgID {
			continue
		}
		orphanNets = append(orphanNets, *cn)
	}
	for _, on := range orphanNets {
		if on.vpcID == "" && on.vswitchID == "" && on.sgID == "" {
			continue
		}
		cleanCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		if cErr := client.CleanupNetwork(cleanCtx, region, on.vpcID, on.vswitchID, on.sgID); cErr != nil {
			w.Store.AddLog("warning", fmt.Sprintf("清理抢占式重建未用网络资源 (%s/%s/%s) 失败: %v", on.vpcID, on.vswitchID, on.sgID, cErr))
		}
		cancel()
	}
	if runErr != nil {
		_ = w.Store.RecordSpotRebuildAttempt(tpl.ID, 0, "", "", runErr.Error(), now)
		return fmt.Errorf("抢占式实例重建失败（已尝试 %d 个规格/可用区组合）: %w", len(attempts), runErr)
	}
	tpl.InstanceType = chosenType

	if adv, ok := client.(cloud.AdvancedInstanceClient); ok {
		if waitErr := adv.WaitInstanceReady(ctx, region, run.InstanceID, 45*time.Second); waitErr != nil {
			_ = w.Store.RecordSpotRebuildAttempt(tpl.ID, 0, run.InstanceID, "", waitErr.Error(), now)
			return fmt.Errorf("已创建 %s，但未确认就绪，请核对云端: %w", run.InstanceID, waitErr)
		}
	}

	publicIP := run.PublicIP
	allocID := ""
	eipManaged := false
	oldEIPManaged := false
	if payload.OldEIPManaged != nil {
		oldEIPManaged = *payload.OldEIPManaged
	} else if tpl.EIPAllocationID != "" {
		if payload.OldAccountID > 0 {
			if oldAcc, aErr := w.Store.Account(payload.OldAccountID, true); aErr == nil && oldAcc != nil && oldAcc.EIPAllocationID == tpl.EIPAllocationID {
				oldEIPManaged = oldAcc.EIPManaged
			}
		}
		if !oldEIPManaged && w.Store.GetSetting("spot_eip_managed_"+tpl.EIPAllocationID, "") == "1" {
			oldEIPManaged = true
		}
	}
	if tpl.PublicIPMode == "eip" {
		// Try to re-associate the template's previous EIP if it became Available first.
		rebound := false
		if tpl.EIPAllocationID != "" {
			if adv, ok := client.(cloud.AdvancedInstanceClient); ok {
				if waitErr := adv.WaitEIPStatus(ctx, region, tpl.EIPAllocationID, "Available", 20*time.Second); waitErr != nil {
					w.Store.AddLog("warning", "原 EIP 不可用，跳过复用: "+waitErr.Error())
					tpl.EIPAllocationID = ""
				}
			}
			if tpl.EIPAllocationID != "" && client.AssociateEIP(ctx, region, tpl.EIPAllocationID, run.InstanceID) == nil {
				allocID = tpl.EIPAllocationID
				rebound = true
				eipManaged = oldEIPManaged
				if netClient, ok := client.(cloud.InstancePublicNetworkClient); ok {
					if nets, nErr := netClient.DescribeInstancePublicNetworks(ctx, region, []string{run.InstanceID}); nErr == nil {
						if netInfo, exists := nets[run.InstanceID]; exists && netInfo.Address != "" {
							publicIP = netInfo.Address
						}
					}
				}
			}
		}
		if !rebound {
			newAlloc, newIP, allocErr := allocateEIP(ctx, client, region, tpl.Bandwidth)
			if allocErr != nil {
				w.Store.AddLog("warning", "抢占式重建实例成功但分配 EIP 失败: "+allocErr.Error())
			} else if assocErr := client.AssociateEIP(ctx, region, newAlloc, run.InstanceID); assocErr != nil {
				_ = client.ReleaseEIP(ctx, region, newAlloc)
				w.Store.AddLog("warning", "抢占式重建实例成功但绑定 EIP 失败: "+assocErr.Error())
			} else {
				allocID, publicIP, eipManaged = newAlloc, newIP, true
				_ = w.Store.SetSetting("spot_eip_managed_"+newAlloc, "1")
			}
		}
	}

	if publicIP == "" {
		if inst, dErr := client.DescribeInstance(ctx, region, run.InstanceID); dErr == nil && inst != nil && inst.PublicIP != "" {
			publicIP = inst.PublicIP
		}
	}

	account := app.Account{
		AccessKeyID: group.AccessKeyID, AccessKeySecret: group.AccessKeySecret,
		RegionID: region, InstanceID: run.InstanceID, MaxTraffic: group.MaxTraffic,
		ScheduleEnabled: group.ScheduleEnabled, ScheduleMode: group.ScheduleMode,
		ScheduleStartEnabled: group.ScheduleStartEnabled, ScheduleStopEnabled: group.ScheduleStopEnabled,
		StartTime: group.StartTime, StopTime: group.StopTime,
		ScheduleWeekdays: group.ScheduleWeekdays, StartCron: group.StartCron, StopCron: group.StopCron,
		Remark: group.Remark, SiteType: group.SiteType, GroupKey: group.GroupKey,
		InstanceName: instName, InstanceType: tpl.InstanceType,
		InstanceChargeType: "PostPaid", SpotStrategy: tpl.SpotStrategy, SpotPriceLimit: tpl.SpotPriceLimit,
		InternetBandwidth: tpl.Bandwidth, PublicIP: publicIP, PublicIPMode: tpl.PublicIPMode,
		EIPAllocationID: allocID, EIPAddress: map[bool]string{true: publicIP}[tpl.PublicIPMode == "eip"], EIPManaged: eipManaged,
		VPCID: vpcID, VSwitchID: vswitchID, SecurityGroupID: sgID, ZoneID: zoneID,
		InstanceStatus: "Running", HealthStatus: "ok", CloudPresence: "present",
		UpdatedAt: now.Unix(), LastSeenAt: now.Unix(),
	}
	if tpl.PublicIPMode == "eip" && allocID != "" {
		if adv, ok := client.(cloud.AdvancedInstanceClient); ok {
			if err := adv.WaitEIPStatus(ctx, region, allocID, "InUse", 25*time.Second); err != nil {
				publicIP = ""
			}
		}
		if api, ok := client.(cloud.InstancePublicNetworkClient); ok {
			nets, err := api.DescribeInstancePublicNetworks(ctx, region, []string{run.InstanceID})
			if err != nil || nets[run.InstanceID].AllocationID != allocID {
				publicIP = ""
			} else {
				publicIP = nets[run.InstanceID].Address
			}
		}
		account.PublicIP = publicIP
		account.EIPAddress = publicIP
	}
	if (tpl.PublicIPMode == "eip" && allocID == "") || publicIP == "" {
		account.HealthStatus = "error"
		account.AutoStartBlocked = true
		_ = w.Store.UpsertAccount(account)
		reason := "实例已创建，公网地址未确认，请核对绑定。不会重复创建"
		_ = w.Store.RecordSpotRebuildAttempt(tpl.ID, 0, run.InstanceID, allocID, reason, now)
		w.dispatchEvent(ctx, notify.Event{Title: "重建未完成", Summary: reason, Text: run.InstanceID + " " + reason})
		return fmt.Errorf("%s", reason)
	}
	if err := w.Store.UpsertAccount(account); err != nil {
		return err
	}

	// Look up the inserted account ID to re-bind the Spot template cleanly.
	var newAccountID int64
	if loaded, lErr := w.Store.LoadAccounts(false); lErr == nil {
		for _, item := range loaded {
			if item.InstanceID == run.InstanceID && item.GroupKey == group.GroupKey {
				newAccountID = item.ID
				account = item
				break
			}
		}
	}

	if newAccountID == 0 {
		return fmt.Errorf("已创建实例，本地绑定尚未确认")
	}
	if err := w.Store.Rebind(payload.OldAccountID, newAccountID); err != nil {
		_ = w.Store.RecordSpotRebuildAttempt(tpl.ID, newAccountID, run.InstanceID, allocID, err.Error(), now)
		return err
	}
	if err := w.Store.RecordSpotRebuildAttempt(tpl.ID, newAccountID, run.InstanceID, allocID, "", now); err != nil {
		return err
	}
	if err := w.syncDDNSAccount(ctx, account); err != nil {
		return fmt.Errorf("实例已创建，域名未同步: %w", err)
	}
	if err := w.SyncBoundDNSForAccount(ctx, account, true, false); err != nil {
		w.Store.AddLog("warning", fmt.Sprintf("抢占式重建完成，但绑定域名同步失败 [%s]: %v", run.InstanceID, err))
	}
	w.Store.AddLog("info", fmt.Sprintf("抢占式实例已自动重建成功：%s（IP: %s）", run.InstanceID, publicIP))
	reason := strings.TrimSpace(payload.Reason)
	if reason == "" {
		reason = "抢占式实例回收自动重建"
	}
	w.dispatchEvent(ctx, notify.Event{
		Title:     "抢占式实例已自动重建",
		Summary:   fmt.Sprintf("%s 已自动重建为 %s (%s)", group.Remark, run.InstanceID, publicIP),
		AccountID: group.Remark,
		Text: fmt.Sprintf("【ECS 控制台】抢占式实例已自动重建\n原因: %s\n账号组: %s\n新实例 ID: %s\n区域/可用区: %s / %s\n规格: %s\n公网 IP: %s\n时间: %s",
			reason, group.Remark, run.InstanceID, region, zoneID, tpl.InstanceType, publicIP, app.BillingNow(now).Format("2006-01-02 15:04:05")),
		Fields: map[string]string{"instance_id": run.InstanceID, "region": region, "public_ip": publicIP},
	})
	return nil
}

func generateSpotPassword() string {
	var raw [12]byte
	_, _ = rand.Read(raw[:])
	return base64.RawURLEncoding.EncodeToString(raw[:]) + "Aa1!"
}

func inferArchFromInstanceType(instType string) string {
	lower := strings.ToLower(strings.TrimSpace(instType))
	for _, armPrefix := range []string{"ecs.g8y.", "ecs.c8y.", "ecs.r8y.", "ecs.g6r.", "ecs.c6r.", "ecs.g8m."} {
		if strings.HasPrefix(lower, armPrefix) {
			return "arm64"
		}
	}
	return "x86_64"
}
