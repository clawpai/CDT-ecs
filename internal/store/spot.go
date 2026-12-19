package store

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
)

// NormalizeSpotStrategy strictly canonicalizes a Spot template strategy to
// "SpotAsPriceGo" or "SpotWithPriceLimit", rejecting "NoSpot" and unknown values.
func NormalizeSpotStrategy(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "spotaspricego":
		return "SpotAsPriceGo", nil
	case "spotwithpricelimit":
		return "SpotWithPriceLimit", nil
	case "nospot":
		return "", fmt.Errorf("抢占式重建模板禁止使用 NoSpot（按量非抢占）策略")
	default:
		return "", fmt.Errorf("不支持的抢占式出价策略 %q（仅支持 SpotAsPriceGo 或 SpotWithPriceLimit）", strings.TrimSpace(raw))
	}
}

func (s *Store) SaveSpotTemplate(t app.SpotTemplate) (*app.SpotTemplate, error) {
	now := time.Now().Unix()
	if t.CooldownSeconds < 60 {
		t.CooldownSeconds = 300
	}
	if t.MaxRebuildsPerDay < 1 {
		t.MaxRebuildsPerDay = 3
	}
	spotStrategy, err := NormalizeSpotStrategy(t.SpotStrategy)
	if err != nil {
		return nil, err
	}
	t.SpotStrategy = spotStrategy
	if t.SpotStrategy == "SpotWithPriceLimit" && !(t.SpotPriceLimit > 0 && !math.IsInf(t.SpotPriceLimit, 0)) {
		return nil, fmt.Errorf("限价抢占式策略 (SpotWithPriceLimit) 必须设置大于 0 的最高出价")
	}
	if t.SpotDuration < 0 || t.SpotDuration > 1 {
		return nil, fmt.Errorf("抢占式保护期仅支持 0 或 1 小时")
	}
	if t.DiskCategory == "" {
		t.DiskCategory = "cloud_essd_entry"
	}
	if t.DiskSize < 20 {
		t.DiskSize = 20
	}
	if t.Bandwidth < 1 {
		t.Bandwidth = 100
	}
	if t.PublicIPMode == "" {
		t.PublicIPMode = "eip"
	}
	isWindows := strings.HasPrefix(strings.ToLower(strings.TrimSpace(t.OSKey)), "windows")
	if t.LoginPort <= 0 {
		if isWindows {
			t.LoginPort = 3389
		} else {
			t.LoginPort = 22
		}
	}
	if t.ClientCIDR == "" {
		t.ClientCIDR = "0.0.0.0/0"
	}
	var existing *app.SpotTemplate
	if t.ID > 0 {
		existing, _ = s.GetSpotTemplate(t.ID)
		if existing != nil {
			// If OSKey changed while ImageID stayed unchanged, clear ImageID so rebuild resolves the new OS image.
			if t.OSKey != "" && existing.OSKey != "" && t.OSKey != existing.OSKey && t.ImageID == existing.ImageID {
				t.ImageID = ""
			}
			// Adjust default port when switching between Linux and Windows if user left the old default port.
			wasWindows := strings.HasPrefix(strings.ToLower(strings.TrimSpace(existing.OSKey)), "windows")
			if isWindows && !wasWindows && t.LoginPort == 22 {
				t.LoginPort = 3389
			} else if !isWindows && wasWindows && t.LoginPort == 3389 {
				t.LoginPort = 22
			}
		}
	}
	sealedPass := ""
	if t.LoginPassword != "" {
		var err error
		sealedPass, err = s.Seal(t.LoginPassword)
		if err != nil {
			return nil, err
		}
	} else if existing != nil && existing.LoginPassword != "" {
		sealedPass, _ = s.Seal(existing.LoginPassword)
	}

	cleanFallbacks := make([]string, 0, len(t.FallbackInstanceTypes))
	seenFB := map[string]bool{strings.TrimSpace(t.InstanceType): true}
	for _, raw := range t.FallbackInstanceTypes {
		for _, part := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == '，' || r == ' ' || r == '\n' || r == ';' }) {
			v := strings.TrimSpace(part)
			if v == "" || seenFB[v] {
				continue
			}
			seenFB[v] = true
			cleanFallbacks = append(cleanFallbacks, v)
			if len(cleanFallbacks) >= 8 {
				break
			}
		}
		if len(cleanFallbacks) >= 8 {
			break
		}
	}
	fallbacksStr := strings.Join(cleanFallbacks, ",")

	if t.ID > 0 {
		_, err := s.DB.Exec(`UPDATE spot_templates SET account_id=?,group_key=?,instance_id=?,enabled=?,region_id=?,zone_id=?,instance_type=?,fallback_instance_types=?,image_id=?,os_key=?,instance_name=?,vpc_id=?,vswitch_id=?,security_group_id=?,disk_category=?,disk_size=?,bandwidth=?,public_ip_mode=?,eip_allocation_id=?,spot_strategy=?,spot_price_limit=?,spot_duration=?,login_port=?,client_cidr=?,login_password=?,cooldown_seconds=?,max_rebuilds_per_day=?,updated_at=? WHERE id=?`,
			t.AccountID, t.GroupKey, t.InstanceID, boolInt(t.Enabled), t.RegionID, t.ZoneID, t.InstanceType, fallbacksStr, t.ImageID, t.OSKey, t.InstanceName,
			t.VPCID, t.VSwitchID, t.SecurityGroupID, t.DiskCategory, t.DiskSize, t.Bandwidth, t.PublicIPMode, t.EIPAllocationID,
			t.SpotStrategy, t.SpotPriceLimit, t.SpotDuration, t.LoginPort, t.ClientCIDR, sealedPass, t.CooldownSeconds, t.MaxRebuildsPerDay, now, t.ID)
		if err != nil {
			return nil, err
		}
		return s.GetSpotTemplate(t.ID)
	}
	res, err := s.DB.Exec(`INSERT INTO spot_templates(account_id,group_key,instance_id,enabled,region_id,zone_id,instance_type,fallback_instance_types,image_id,os_key,instance_name,vpc_id,vswitch_id,security_group_id,disk_category,disk_size,bandwidth,public_ip_mode,eip_allocation_id,spot_strategy,spot_price_limit,spot_duration,login_port,client_cidr,login_password,cooldown_seconds,max_rebuilds_per_day,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		t.AccountID, t.GroupKey, t.InstanceID, boolInt(t.Enabled), t.RegionID, t.ZoneID, t.InstanceType, fallbacksStr, t.ImageID, t.OSKey, t.InstanceName,
		t.VPCID, t.VSwitchID, t.SecurityGroupID, t.DiskCategory, t.DiskSize, t.Bandwidth, t.PublicIPMode, t.EIPAllocationID,
		t.SpotStrategy, t.SpotPriceLimit, t.SpotDuration, t.LoginPort, t.ClientCIDR, sealedPass, t.CooldownSeconds, t.MaxRebuildsPerDay, now, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.GetSpotTemplate(id)
}

func (s *Store) GetSpotTemplate(id int64) (*app.SpotTemplate, error) {
	row := s.DB.QueryRow(`SELECT id,account_id,group_key,instance_id,enabled,region_id,zone_id,instance_type,COALESCE(fallback_instance_types,''),image_id,os_key,instance_name,vpc_id,vswitch_id,security_group_id,disk_category,disk_size,bandwidth,public_ip_mode,eip_allocation_id,spot_strategy,spot_price_limit,spot_duration,login_port,client_cidr,login_password,cooldown_seconds,max_rebuilds_per_day,rebuilds_today,last_rebuild_date,last_rebuild_at,last_error,created_at,updated_at FROM spot_templates WHERE id=? LIMIT 1`, id)
	item, err := s.scanSpotTemplate(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return item, err
}

func (s *Store) FindSpotTemplateForInstance(groupKey, instanceID string, accountID int64) (*app.SpotTemplate, error) {
	row := s.DB.QueryRow(`SELECT id,account_id,group_key,instance_id,enabled,region_id,zone_id,instance_type,COALESCE(fallback_instance_types,''),image_id,os_key,instance_name,vpc_id,vswitch_id,security_group_id,disk_category,disk_size,bandwidth,public_ip_mode,eip_allocation_id,spot_strategy,spot_price_limit,spot_duration,login_port,client_cidr,login_password,cooldown_seconds,max_rebuilds_per_day,rebuilds_today,last_rebuild_date,last_rebuild_at,last_error,created_at,updated_at FROM spot_templates WHERE enabled=1 AND ((instance_id<>'' AND instance_id=?) OR (account_id>0 AND account_id=?) OR (group_key=? AND instance_id='')) ORDER BY CASE WHEN instance_id=? THEN 0 WHEN account_id=? THEN 1 ELSE 2 END, id DESC LIMIT 1`,
		instanceID, accountID, groupKey, instanceID, accountID)
	item, err := s.scanSpotTemplate(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return item, err
}

func (s *Store) ListSpotTemplates() ([]app.SpotTemplate, error) {
	rows, err := s.DB.Query(`SELECT id,account_id,group_key,instance_id,enabled,region_id,zone_id,instance_type,COALESCE(fallback_instance_types,''),image_id,os_key,instance_name,vpc_id,vswitch_id,security_group_id,disk_category,disk_size,bandwidth,public_ip_mode,eip_allocation_id,spot_strategy,spot_price_limit,spot_duration,login_port,client_cidr,login_password,cooldown_seconds,max_rebuilds_per_day,rebuilds_today,last_rebuild_date,last_rebuild_at,last_error,created_at,updated_at FROM spot_templates ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]app.SpotTemplate, 0)
	for rows.Next() {
		item, err := s.scanSpotTemplate(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *item)
	}
	return list, rows.Err()
}

func (s *Store) DeleteSpotTemplate(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM spot_templates WHERE id=?`, id)
	return err
}

func (s *Store) RecordSpotRebuildAttempt(id int64, newAccountID int64, newInstanceID, eipAllocID, lastErr string, now time.Time) error {
	today := app.BillingNow(now).Format("2006-01-02")
	existing, err := s.GetSpotTemplate(id)
	if err != nil || existing == nil {
		return err
	}
	rebuilds := existing.RebuildsToday
	if existing.LastRebuildDate != today {
		rebuilds = 0
	}
	rebuilds++
	if newInstanceID == "" {
		newInstanceID = existing.InstanceID
	}
	if newAccountID == 0 {
		newAccountID = existing.AccountID
	}
	if eipAllocID == "" {
		eipAllocID = existing.EIPAllocationID
	}
	_, err = s.DB.Exec(`UPDATE spot_templates SET account_id=?,instance_id=?,eip_allocation_id=?,rebuilds_today=?,last_rebuild_date=?,last_rebuild_at=?,last_error=?,updated_at=? WHERE id=?`,
		newAccountID, newInstanceID, eipAllocID, rebuilds, today, now.Unix(), lastErr, now.Unix(), id)
	return err
}

func (s *Store) scanSpotTemplate(scanner interface{ Scan(...any) error }) (*app.SpotTemplate, error) {
	var t app.SpotTemplate
	var enabled int
	var sealedPass, fallbacksStr string
	err := scanner.Scan(&t.ID, &t.AccountID, &t.GroupKey, &t.InstanceID, &enabled, &t.RegionID, &t.ZoneID, &t.InstanceType, &fallbacksStr, &t.ImageID, &t.OSKey, &t.InstanceName, &t.VPCID, &t.VSwitchID, &t.SecurityGroupID, &t.DiskCategory, &t.DiskSize, &t.Bandwidth, &t.PublicIPMode, &t.EIPAllocationID, &t.SpotStrategy, &t.SpotPriceLimit, &t.SpotDuration, &t.LoginPort, &t.ClientCIDR, &sealedPass, &t.CooldownSeconds, &t.MaxRebuildsPerDay, &t.RebuildsToday, &t.LastRebuildDate, &t.LastRebuildAt, &t.LastError, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return nil, err
	}
	t.Enabled = enabled != 0
	if strings.TrimSpace(fallbacksStr) != "" {
		for _, part := range strings.Split(fallbacksStr, ",") {
			if v := strings.TrimSpace(part); v != "" {
				t.FallbackInstanceTypes = append(t.FallbackInstanceTypes, v)
			}
		}
	}
	if sealedPass != "" {
		if plain, decErr := s.OpenSecret(sealedPass); decErr == nil {
			t.LoginPassword = plain
		}
	}
	return &t, nil
}
