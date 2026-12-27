package cloud

import (
	"fmt"
	"strings"

	"github.com/clawpai/CDT-ecs/internal/app"
)

// The two bandwidth RPCs have different ceilings. Unknown charge modes
// use the lower ceiling until the inventory is refreshed.
func BandwidthLimit(a app.Account) int {
	if strings.EqualFold(a.PublicIPMode, "eip") {
		if strings.EqualFold(a.InternetChargeType, "PayByBandwidth") {
			return 500
		}
		return 200
	}
	if strings.EqualFold(a.InternetChargeType, "PayByBandwidth") && strings.EqualFold(a.InstanceChargeType, "PrePaid") {
		return 200
	}
	return 100
}

func ValidateBandwidth(a app.Account, mbps int, mode string) error {
	if strings.HasPrefix(mode, "共享带宽") {
		return fmt.Errorf("共享带宽包需在带宽包侧调整")
	}
	if strings.EqualFold(a.PublicIPMode, "eip") && strings.TrimSpace(a.EIPAllocationID) == "" {
		return fmt.Errorf("请先同步确认 EIP 绑定")
	}
	if limit := BandwidthLimit(a); mbps < 1 || mbps > limit {
		return fmt.Errorf("当前公网类型与计费方式支持 1–%d Mbps，请核对后重试", limit)
	}
	return nil
}

// ResizeDisk API 2014-05-26. Instance limits, availability and volume
// provisioning remain subject to the live service.
func (d InstanceDisk) ResizeBounds() (low, high int, online bool) {
	system := d.Type == "system"
	low, high = 20, 32768
	if system {
		high = 2048
	}
	switch d.Category {
	case "cloud":
		if system {
			return 20, 500, false
		}
		return 5, 2000, false
	case "cloud_essd", "cloud_auto":
		if !system {
			high = 65536
		}
		if d.Category == "cloud_auto" {
			return 1, high, true
		}
		switch d.PerformanceLevel {
		case "PL0":
			low = 1
		case "PL2":
			low = 461
		case "PL3":
			low = 1261
		}
		online = true
	case "cloud_efficiency", "cloud_ssd":
		online = true
	case "cloud_essd_entry":
		if !system {
			low = 10
		}
	case "elastic_ephemeral_disk_standard", "elastic_ephemeral_disk_premium":
		if !system {
			low, high = 64, 8192
		}
		online = true
	default:
		if !system {
			return 0, 0, false
		}
	}
	return
}

func (d InstanceDisk) ValidateResize(target int, mode string) error {
	if d.Type != "system" && d.Type != "data" || d.SizeGiB <= 0 {
		return fmt.Errorf("云盘用途或当前容量未知，请先同步")
	}
	low, high, online := d.ResizeBounds()
	if high == 0 {
		return fmt.Errorf("暂不支持此云盘类型，请在阿里云核对")
	}
	if target <= d.SizeGiB || target < low || target > high {
		return fmt.Errorf("目标容量须大于 %d GiB 且在 %d–%d GiB 内", d.SizeGiB, low, high)
	}
	if mode == "online" && !online {
		return fmt.Errorf("该盘型未确认支持在线扩容，请核对离线扩容条件")
	}
	if mode != "online" && mode != "offline" {
		return fmt.Errorf("请选择在线或离线扩容")
	}
	return nil
}
