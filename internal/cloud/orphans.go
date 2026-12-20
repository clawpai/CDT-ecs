package cloud

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

type OrphanEIP struct {
	AllocationID       string `json:"allocationId"`
	IPAddress          string `json:"ipAddress"`
	Name               string `json:"name,omitempty"`
	ChargeType         string `json:"chargeType,omitempty"`
	InternetChargeType string `json:"internetChargeType,omitempty"`
	Bandwidth          string `json:"bandwidth,omitempty"`
	BandwidthPackageID string `json:"bandwidthPackageId,omitempty"`
	AllocationTime     string `json:"allocationTime,omitempty"`
	DeletionProtection bool   `json:"deletionProtection,omitempty"`
}

type OrphanDisk struct {
	DiskID       string `json:"diskId"`
	DiskName     string `json:"diskName,omitempty"`
	Category     string `json:"category,omitempty"`
	SizeGiB      int    `json:"sizeGib"`
	Type         string `json:"type,omitempty"` // system | data
	ChargeType   string `json:"chargeType,omitempty"`
	Portable     bool   `json:"portable"`
	CreationTime string `json:"creationTime,omitempty"`
	DetachedTime string `json:"detachedTime,omitempty"`
}

type OrphanSnapshot struct {
	SnapshotID     string `json:"snapshotId"`
	SnapshotName   string `json:"snapshotName,omitempty"`
	SourceDiskID   string `json:"sourceDiskId,omitempty"`
	SourceDiskSize int    `json:"sourceDiskSize"`
	Usage          string `json:"usage,omitempty"`        // none | disk | image | image_disk
	Category       string `json:"category,omitempty"`     // standard | archive
	SnapshotType   string `json:"snapshotType,omitempty"` // user | auto
	RetentionDays  int    `json:"retentionDays,omitempty"`
	CreationTime   string `json:"creationTime,omitempty"`
}

type OrphanResourceClient interface {
	DescribeAvailableEIPs(ctx context.Context, region string) ([]OrphanEIP, error)
	DescribeAvailableDisks(ctx context.Context, region string) ([]OrphanDisk, error)
	DescribeOrphanSnapshots(ctx context.Context, region string) ([]OrphanSnapshot, error)
	DeleteDisk(ctx context.Context, region, diskID string) error
	DeleteSnapshot(ctx context.Context, region, snapshotID string) error
}

func (s *Service) DescribeAvailableEIPs(ctx context.Context, region string) ([]OrphanEIP, error) {
	eip, err := s.eipClient(region)
	if err != nil {
		return nil, err
	}
	out := make([]OrphanEIP, 0)
	for page := 1; page <= 20; page++ {
		data, err := eip.Call(ctx, "DescribeEipAddresses", map[string]string{
			"RegionId":   region,
			"Status":     "Available",
			"PageNumber": strconv.Itoa(page),
			"PageSize":   "100",
		})
		if err != nil {
			return nil, err
		}
		rows := mapsAt(data, "EipAddresses.EipAddress")
		for _, row := range rows {
			allocID := firstString(row, "AllocationId")
			if allocID == "" {
				continue
			}
			// Double-check the EIP is genuinely unattached and not bound to an instance.
			if firstString(row, "InstanceId", "AssociatedInstanceId") != "" {
				continue
			}
			out = append(out, OrphanEIP{
				AllocationID:       allocID,
				IPAddress:          firstString(row, "IpAddress"),
				Name:               firstString(row, "Name"),
				ChargeType:         firstString(row, "ChargeType"),
				InternetChargeType: firstString(row, "InternetChargeType"),
				Bandwidth:          firstString(row, "Bandwidth"),
				BandwidthPackageID: firstString(row, "BandwidthPackageId"),
				AllocationTime:     firstString(row, "AllocationTime"),
				DeletionProtection: strings.EqualFold(firstString(row, "DeletionProtection"), "true"),
			})
		}
		if len(rows) < 100 {
			break
		}
	}
	return out, nil
}

func (s *Service) DescribeAvailableDisks(ctx context.Context, region string) ([]OrphanDisk, error) {
	ecs, err := s.ecsClient(region)
	if err != nil {
		return nil, err
	}
	out := make([]OrphanDisk, 0)
	nextToken := ""
	for page := 0; page < 20; page++ {
		params := map[string]string{
			"RegionId":   region,
			"Status":     "Available",
			"MaxResults": "100",
		}
		if nextToken != "" {
			params["NextToken"] = nextToken
		}
		data, err := ecs.Call(ctx, "DescribeDisks", params)
		if err != nil {
			return nil, err
		}
		rows := mapsAt(data, "Disks.Disk")
		for _, row := range rows {
			diskID := firstString(row, "DiskId")
			if diskID == "" || firstString(row, "InstanceId") != "" {
				continue
			}
			portable := true
			if rawP, exists := row["Portable"]; exists && rawP != nil {
				portable = boolField(rawP)
			}
			out = append(out, OrphanDisk{
				DiskID:       diskID,
				DiskName:     firstString(row, "DiskName"),
				Category:     firstString(row, "Category"),
				SizeGiB:      intValue(row["Size"]),
				Type:         firstString(row, "Type"),
				ChargeType:   firstString(row, "DiskChargeType"),
				Portable:     portable,
				CreationTime: firstString(row, "CreationTime"),
				DetachedTime: firstString(row, "DetachedTime"),
			})
		}
		nt := firstString(data, "NextToken")
		if nt == "" || nt == nextToken {
			break
		}
		nextToken = nt
	}
	return out, nil
}

func (s *Service) DescribeOrphanSnapshots(ctx context.Context, region string) ([]OrphanSnapshot, error) {
	ecs, err := s.ecsClient(region)
	if err != nil {
		return nil, err
	}
	out := make([]OrphanSnapshot, 0)
	nextToken := ""
	for page := 0; page < 20; page++ {
		params := map[string]string{
			"RegionId":   region,
			"Status":     "accomplished",
			"MaxResults": "100",
		}
		if nextToken != "" {
			params["NextToken"] = nextToken
		}
		data, err := ecs.Call(ctx, "DescribeSnapshots", params)
		if err != nil {
			return nil, err
		}
		rows := mapsAt(data, "Snapshots.Snapshot")
		for _, row := range rows {
			snapID := firstString(row, "SnapshotId")
			if snapID == "" {
				continue
			}
			usage := strings.ToLower(firstString(row, "Usage"))
			// Official Alibaba Cloud ECS Usage values: image | disk | image_disk | none.
			// Skip snapshots actively backing custom images (image or image_disk).
			if usage == "image" || usage == "image_disk" || usage == "image_and_disk" {
				continue
			}
			out = append(out, OrphanSnapshot{
				SnapshotID:     snapID,
				SnapshotName:   firstString(row, "SnapshotName"),
				SourceDiskID:   firstString(row, "SourceDiskId"),
				SourceDiskSize: intValue(row["SourceDiskSize"]),
				Usage:          usage,
				Category:       strings.ToLower(firstString(row, "Category")),
				SnapshotType:   strings.ToLower(firstString(row, "SnapshotType")),
				RetentionDays:  intValue(row["RetentionDays"]),
				CreationTime:   firstString(row, "CreationTime"),
			})
		}
		nt := firstString(data, "NextToken")
		if nt == "" || nt == nextToken {
			break
		}
		nextToken = nt
	}
	return out, nil
}

func (s *Service) DeleteDisk(ctx context.Context, region, diskID string) error {
	if strings.TrimSpace(diskID) == "" {
		return fmt.Errorf("缺少云盘 ID")
	}
	ecs, err := s.ecsClient(region)
	if err != nil {
		return err
	}
	_, err = ecs.Call(ctx, "DeleteDisk", map[string]string{
		"RegionId": region,
		"DiskId":   strings.TrimSpace(diskID),
	})
	return err
}

func (s *Service) DeleteSnapshot(ctx context.Context, region, snapshotID string) error {
	if strings.TrimSpace(snapshotID) == "" {
		return fmt.Errorf("缺少快照 ID")
	}
	ecs, err := s.ecsClient(region)
	if err != nil {
		return err
	}
	_, err = ecs.Call(ctx, "DeleteSnapshot", map[string]string{
		"RegionId":   region,
		"SnapshotId": strings.TrimSpace(snapshotID),
	})
	return err
}

// OrphanResource represents either a cleanable idle cloud resource or a
// read-only high-cost configuration finding returned by ScanOrphanResources.
type OrphanResource struct {
	Type       string `json:"type"`       // idle_eip | unattached_disk | old_snapshot | non_cdt_traffic | pay_by_bandwidth
	ResourceID string `json:"resourceId"`
	Name       string `json:"name,omitempty"`
	RegionID   string `json:"regionId"`
	Risk       string `json:"risk"` // high | medium | low
	CanDelete  bool   `json:"canDelete"`
	Warning    string `json:"warning"`
	Detail     string `json:"detail,omitempty"`
}

// DetectTrafficCostTraps inspects running ECS instances against account CDT
// status and returns read-only diagnostic findings for high-cost traffic traps.
func DetectTrafficCostTraps(region string, instances []Instance, cdtEnabled *bool) []OrphanResource {
	trimmedRegion := strings.TrimSpace(region)
	findings := make([]OrphanResource, 0)
	for _, inst := range instances {
		if !strings.EqualFold(strings.TrimSpace(inst.Status), "Running") {
			continue
		}
		chargeType := strings.TrimSpace(inst.InternetChargeType)
		if strings.TrimSpace(inst.Allocation) != "" && strings.TrimSpace(inst.Charge) != "" {
			chargeType = strings.TrimSpace(inst.Charge)
		} else if chargeType == "" {
			chargeType = strings.TrimSpace(inst.Charge)
		}
		name := strings.TrimSpace(inst.Name)
		if name == "" {
			name = inst.ID
		}
		hasPublicIP := strings.TrimSpace(inst.PublicIP) != "" || strings.TrimSpace(inst.Allocation) != ""

		if cdtEnabled != nil && !*cdtEnabled && strings.EqualFold(chargeType, "PayByTraffic") && hasPublicIP {
			findings = append(findings, OrphanResource{
				Type:       "non_cdt_traffic",
				ResourceID: inst.ID,
				Name:       name,
				RegionID:   trimmedRegion,
				Risk:       "high",
				CanDelete:  false,
				Warning:    "账号尚未开通 CDT，公网流量按普通按量高价扣费且无法享受 200G/20G 免费额度",
				Detail:     fmt.Sprintf("运行中实例 %s (%s) 使用 PayByTraffic 公网流量且绑定公网 IP，但账号未开通 CDT", inst.ID, name),
			})
		}
		if strings.EqualFold(chargeType, "PayByBandwidth") && inst.InternetBandwidth >= 5 {
			findings = append(findings, OrphanResource{
				Type:       "pay_by_bandwidth",
				ResourceID: inst.ID,
				Name:       name,
				RegionID:   trimmedRegion,
				Risk:       "medium",
				CanDelete:  false,
				Warning:    "实例为固定带宽计费，不享受 CDT 免费流量池且按小时产生高额带宽费",
				Detail:     fmt.Sprintf("运行中实例 %s (%s) 为固定带宽 %d Mbps（PayByBandwidth）", inst.ID, name, inst.InternetBandwidth),
			})
		}
	}
	return findings
}

// ScanOrphanResources scans a region for idle EIPs, unattached disks, orphan
// snapshots, and read-only high-cost traffic traps (non-CDT PayByTraffic and
// >= 5 Mbps PayByBandwidth). CDT status lookup is strictly best-effort so lack
// of cdt:GetCdtServiceStatus permission never fails the orphan scan.
func (s *Service) ScanOrphanResources(ctx context.Context, region string) ([]OrphanResource, error) {
	if s == nil {
		return nil, fmt.Errorf("cloud client is not configured")
	}
	trimmedRegion := strings.TrimSpace(region)
	if err := ValidateRegion(trimmedRegion); err != nil {
		return nil, err
	}

	out := make([]OrphanResource, 0)
	attempted := 0
	succeeded := 0
	var firstErr error
	recordErr := func(err error) {
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}

	if s.EIP != nil {
		attempted++
		eips, err := s.DescribeAvailableEIPs(ctx, trimmedRegion)
		if err != nil {
			if IsCredentialError(err) {
				return nil, err
			}
			recordErr(err)
		} else {
			succeeded++
			for _, e := range eips {
				canDel := !e.DeletionProtection && !strings.EqualFold(e.ChargeType, "PrePaid") && strings.TrimSpace(e.BandwidthPackageID) == ""
				out = append(out, OrphanResource{
					Type:       "idle_eip",
					ResourceID: e.AllocationID,
					Name:       e.IPAddress,
					RegionID:   trimmedRegion,
					Risk:       "medium",
					CanDelete:  canDel,
					Warning:    "未绑定实例的闲置 EIP 仍在按小时收取保有费",
					Detail:     fmt.Sprintf("闲置 EIP %s (%s, %s Mbps)", e.AllocationID, e.IPAddress, e.Bandwidth),
				})
			}
		}
	}

	if s.ECS != nil {
		attempted++
		disks, err := s.DescribeAvailableDisks(ctx, trimmedRegion)
		if err != nil {
			if IsCredentialError(err) {
				return nil, err
			}
			recordErr(err)
		} else {
			succeeded++
			for _, d := range disks {
				name := strings.TrimSpace(d.DiskName)
				if name == "" {
					name = d.DiskID
				}
				canDel := d.Portable && !strings.EqualFold(d.ChargeType, "PrePaid") && !strings.EqualFold(d.Type, "system")
				out = append(out, OrphanResource{
					Type:       "unattached_disk",
					ResourceID: d.DiskID,
					Name:       name,
					RegionID:   trimmedRegion,
					Risk:       "medium",
					CanDelete:  canDel,
					Warning:    "未挂载独立云盘仍在持续收取存储费",
					Detail:     fmt.Sprintf("未挂载云盘 %s (%d GiB %s, %s)", d.DiskID, d.SizeGiB, d.Category, d.Type),
				})
			}
		}

		attempted++
		snaps, err := s.DescribeOrphanSnapshots(ctx, trimmedRegion)
		if err != nil {
			if IsCredentialError(err) {
				return nil, err
			}
			recordErr(err)
		} else {
			succeeded++
			for _, sn := range snaps {
				name := strings.TrimSpace(sn.SnapshotName)
				if name == "" {
					name = sn.SnapshotID
				}
				usage := strings.ToLower(strings.TrimSpace(sn.Usage))
				canDel := usage == "" || usage == "none"
				out = append(out, OrphanResource{
					Type:       "old_snapshot",
					ResourceID: sn.SnapshotID,
					Name:       name,
					RegionID:   trimmedRegion,
					Risk:       "low",
					CanDelete:  canDel,
					Warning:    "孤儿快照持续产生快照存储费用",
					Detail:     fmt.Sprintf("非镜像快照 %s (%d GiB)", sn.SnapshotID, sn.SourceDiskSize),
				})
			}
		}

		// Best-effort CDT activation check: ignore permission/API errors so the scan still succeeds.
		var cdtEnabled *bool
		if s.CDT != nil {
			if st, cErr := s.GetCDTServiceStatus(ctx); cErr == nil && st != nil {
				v := st.Enabled
				cdtEnabled = &v
			}
		}

		attempted++
		instances, err := s.DescribeInstances(ctx, trimmedRegion)
		if err != nil {
			if IsCredentialError(err) {
				return nil, err
			}
			recordErr(err)
		} else {
			succeeded++
			out = append(out, DetectTrafficCostTraps(trimmedRegion, instances, cdtEnabled)...)
		}
	}

	if attempted > 0 && succeeded == 0 && firstErr != nil {
		return nil, firstErr
	}
	return out, nil
}

// DeleteOrphanResource safely deletes a verified idle resource and refuses
// read-only diagnostic findings (non_cdt_traffic, pay_by_bandwidth).
func (s *Service) DeleteOrphanResource(ctx context.Context, region, resourceType, resourceID string) error {
	resType := strings.ToLower(strings.TrimSpace(resourceType))
	switch resType {
	case "non_cdt_traffic", "pay_by_bandwidth":
		return fmt.Errorf("诊断告警 %q 为只读风险提示，不可执行删除操作", resType)
	}
	if s == nil {
		return fmt.Errorf("cloud client is not configured")
	}
	trimmedRegion := strings.TrimSpace(region)
	if err := ValidateRegion(trimmedRegion); err != nil {
		return err
	}
	resID := strings.TrimSpace(resourceID)
	if resID == "" {
		return fmt.Errorf("缺少待清理资源 ID")
	}

	switch resType {
	case "idle_eip":
		e, found, err := s.DescribeEIPByID(ctx, trimmedRegion, resID)
		if err != nil {
			return fmt.Errorf("释放前核对 EIP 状态失败: %w", err)
		}
		if !found || e == nil {
			return fmt.Errorf("该 EIP 已绑定实例或已被释放，取消操作")
		}
		if e.DeletionProtection || strings.EqualFold(e.ChargeType, "PrePaid") || strings.TrimSpace(e.BandwidthPackageID) != "" {
			return fmt.Errorf("该 EIP 受保护、为包年包月或仍在共享带宽包内，禁止直接释放")
		}
		return s.ReleaseEIP(ctx, trimmedRegion, resID)

	case "unattached_disk":
		d, found, err := s.DescribeDiskByID(ctx, trimmedRegion, resID)
		if err != nil {
			return fmt.Errorf("删除前核对云盘状态失败: %w", err)
		}
		if !found || d == nil {
			return fmt.Errorf("该云盘已挂载实例或不存在，取消删除")
		}
		if !d.Portable || strings.EqualFold(d.ChargeType, "PrePaid") || strings.EqualFold(d.Type, "system") {
			return fmt.Errorf("该云盘为包年包月、系统盘或不可独立删除")
		}
		return s.DeleteDisk(ctx, trimmedRegion, resID)

	case "old_snapshot":
		sn, found, err := s.DescribeSnapshotByID(ctx, trimmedRegion, resID)
		if err != nil {
			return fmt.Errorf("删除前核对快照状态失败: %w", err)
		}
		if !found || sn == nil {
			return fmt.Errorf("该快照已不存在")
		}
		usage := strings.ToLower(strings.TrimSpace(sn.Usage))
		if usage != "" && usage != "none" {
			return fmt.Errorf("该快照正在被镜像或云盘引用 (%s)，禁止删除", sn.Usage)
		}
		return s.DeleteSnapshot(ctx, trimmedRegion, resID)

	default:
		return fmt.Errorf("不支持的孤儿资源类型 %q", resourceType)
	}
}
