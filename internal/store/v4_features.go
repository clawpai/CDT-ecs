package store

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
)

func normalizeClockHHMM(raw string, allow24 bool) (string, bool) {
	v := strings.TrimSpace(raw)
	parts := strings.Split(v, ":")
	if len(parts) != 2 || len(parts[0]) < 1 || len(parts[0]) > 2 || len(parts[1]) != 2 {
		return "", false
	}
	if !isAllASCIIUnsignedDigits(parts[0]) || !isAllASCIIUnsignedDigits(parts[1]) {
		return "", false
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return "", false
	}
	if allow24 && h == 24 && m == 0 {
		return "24:00", true
	}
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return "", false
	}
	return fmt.Sprintf("%02d:%02d", h, m), true
}

// UpdateAccountNetworkMeta persists observed IPv6 address and internet charge type for an account.
func (s *Store) UpdateAccountNetworkMeta(id int64, publicIPv6, internetChargeType string) error {
	_, err := s.DB.Exec(
		`UPDATE accounts SET public_ipv6=?,internet_charge_type=? WHERE id=?`,
		strings.TrimSpace(publicIPv6),
		strings.TrimSpace(internetChargeType),
		id,
	)
	return err
}

// UpdateAccountResetDay persists the per-account traffic cycle reset day (1..28; 0 normalizes to 1).
func (s *Store) UpdateAccountResetDay(id int64, resetDay int) error {
	if resetDay == 0 {
		resetDay = 1
	}
	if resetDay < 1 || resetDay > 28 {
		return fmt.Errorf("流量重置日必须在 1 到 28 之间")
	}
	_, err := s.DB.Exec(`UPDATE accounts SET traffic_reset_day=? WHERE id=?`, resetDay, id)
	return err
}

// UpdateAccountBwSchedule persists scheduled peak/off-peak bandwidth settings for an account.
func (s *Store) UpdateAccountBwSchedule(id int64, enabled bool, lowStart, lowEnd string, lowMbps, normalMbps int) error {
	return s.SaveCycleSchedule(id, 0, enabled, lowStart, lowEnd, lowMbps, normalMbps, 0)
}

// SaveCycleSchedule writes both policy fields and any confirmed restoration
// in a single SQLite statement. Zero resetDay/bandwidth preserve old values.
func (s *Store) SaveCycleSchedule(id int64, resetDay int, enabled bool, lowStart, lowEnd string, lowMbps, normalMbps, restored int) error {
	if resetDay < 0 || resetDay > 28 {
		return fmt.Errorf("重置日无效")
	}
	lowStart = strings.TrimSpace(lowStart)
	lowEnd = strings.TrimSpace(lowEnd)
	if enabled {
		var okStart, okEnd bool
		lowStart, okStart = normalizeClockHHMM(lowStart, false)
		lowEnd, okEnd = normalizeClockHHMM(lowEnd, true)
		if !okStart || !okEnd {
			return fmt.Errorf("分时带宽时间格式无效（需为 HH:MM）")
		}
		if lowStart == lowEnd {
			return fmt.Errorf("分时带宽低谷开始与结束时间不能相同")
		}
		if lowMbps < 1 || lowMbps > 500 || normalMbps < 1 || normalMbps > 500 {
			return fmt.Errorf("分时带宽值必须在 1 到 500 Mbps 之间")
		}
	} else {
		if lowStart != "" {
			if norm, ok := normalizeClockHHMM(lowStart, false); ok {
				lowStart = norm
			} else {
				return fmt.Errorf("分时带宽低谷开始时间格式无效（需为 HH:MM）")
			}
		}
		if lowEnd != "" {
			if norm, ok := normalizeClockHHMM(lowEnd, true); ok {
				lowEnd = norm
			} else {
				return fmt.Errorf("分时带宽低谷结束时间格式无效（需为 HH:MM）")
			}
		}
		if lowMbps < 0 || lowMbps > 1000 || normalMbps < 0 || normalMbps > 1000 {
			return fmt.Errorf("分时带宽值必须在 0 到 1000 Mbps 之间")
		}
	}
	res, err := s.DB.Exec(`UPDATE accounts SET traffic_reset_day=COALESCE(NULLIF(?,0),traffic_reset_day),
        bw_schedule_enabled=?,bw_schedule_active=CASE WHEN ?=0 THEN 0 ELSE bw_schedule_active END,
        bw_schedule_low_start=?,bw_schedule_low_end=?,bw_schedule_low_mbps=?,bw_schedule_normal_mbps=?,
        internet_max_bandwidth_out=COALESCE(NULLIF(?,0),internet_max_bandwidth_out) WHERE id=?`, resetDay, boolInt(enabled), boolInt(enabled), lowStart, lowEnd, lowMbps, normalMbps, restored, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return fmt.Errorf("未找到目标实例")
	}
	return nil
}

// RecordBandwidthTransition keeps the observed rate and schedule flag in
// one write. Never apply the result to a different binding or a disabled plan.
func (s *Store) RecordBandwidthTransition(a app.Account, active bool, mbps int) error {
	res, err := s.DB.Exec(`UPDATE accounts SET bw_schedule_active=?,internet_max_bandwidth_out=?
        WHERE id=? AND instance_id=? AND region_id=? AND COALESCE(eip_allocation_id,'')=?
        AND bw_schedule_enabled=1 AND bw_schedule_active=? AND is_deleted=0`,
		boolInt(active), mbps, a.ID, a.InstanceID, a.RegionID, a.EIPAllocationID, boolInt(!active))
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return fmt.Errorf("实例绑定或计划已变化")
	}
	return nil
}

// SetAccountBwScheduleActive records whether the low-bandwidth window is currently applied on an account.
func (s *Store) SetAccountBwScheduleActive(id int64, active bool) error {
	_, err := s.DB.Exec(`UPDATE accounts SET bw_schedule_active=? WHERE id=?`, boolInt(active), id)
	return err
}

const swasSelectColumns = `id,
	COALESCE(group_key,''),COALESCE(account_remark,''),COALESCE(site_type,'international'),
	COALESCE(region_id,''),COALESCE(instance_id,''),COALESCE(instance_name,''),COALESCE(status,''),
	COALESCE(public_ip,''),COALESCE(inner_ip,''),COALESCE(plan_id,''),COALESCE(charge_type,''),COALESCE(expired_time,''),
	COALESCE(cpu,0),COALESCE(memory_gb,0),COALESCE(disk_gb,0),COALESCE(bandwidth_mbps,0),
	COALESCE(traffic_used_gb,0),COALESCE(traffic_total_gb,0),COALESCE(traffic_remaining_gb,0),COALESCE(traffic_overflow_gb,0),
	COALESCE(threshold_percent,0),COALESCE(auto_stop_enabled,0),COALESCE(auto_stopped_at,0),COALESCE(last_sync_at,0),sample_at,sample_cycle,sample_valid`

func scanSWASInstance(scanner interface{ Scan(...any) error }) (app.SWASInstance, error) {
	var inst app.SWASInstance
	var autoStop int
	err := scanner.Scan(
		&inst.ID,
		&inst.GroupKey, &inst.AccountRemark, &inst.SiteType,
		&inst.RegionID, &inst.InstanceID, &inst.InstanceName, &inst.Status,
		&inst.PublicIP, &inst.InnerIP, &inst.PlanID, &inst.ChargeType, &inst.ExpiredTime,
		&inst.CPU, &inst.MemoryGB, &inst.DiskGB, &inst.BandwidthMbps,
		&inst.TrafficUsedGB, &inst.TrafficTotalGB, &inst.TrafficRemainingGB, &inst.TrafficOverflowGB,
		&inst.ThresholdPercent, &autoStop, &inst.AutoStoppedAt, &inst.LastSyncAt, &inst.SampleAt, &inst.SampleCycle, &inst.SampleValid,
	)
	if err != nil {
		return inst, err
	}
	inst.AutoStopEnabled = autoStop != 0
	return inst, nil
}

// UpsertSWASInstance inserts or updates a cloud-synced SWAS instance while preserving
// locally configured guard thresholds and auto-stop timestamps on conflict.
func (s *Store) UpsertSWASInstance(inst app.SWASInstance) error {
	return upsertSWAS(s.DB, inst)
}
func upsertSWAS(db interface {
	Exec(string, ...any) (sql.Result, error)
}, inst app.SWASInstance) error {
	inst.GroupKey = strings.TrimSpace(inst.GroupKey)
	inst.RegionID = strings.TrimSpace(inst.RegionID)
	inst.InstanceID = strings.TrimSpace(inst.InstanceID)
	if inst.GroupKey == "" || inst.RegionID == "" || inst.InstanceID == "" {
		return fmt.Errorf("SWAS 实例缺少 group_key、region_id 或 instance_id")
	}
	inst.SiteType = app.NormalizeSiteType(inst.SiteType)
	if inst.ThresholdPercent <= 0 {
		inst.ThresholdPercent = 95
	}
	if inst.LastSyncAt == 0 {
		inst.LastSyncAt = time.Now().Unix()
	}
	_, err := db.Exec(`INSERT INTO swas_instances(
		group_key,account_remark,site_type,region_id,instance_id,instance_name,status,
		public_ip,inner_ip,plan_id,charge_type,expired_time,
		cpu,memory_gb,disk_gb,bandwidth_mbps,
		traffic_used_gb,traffic_total_gb,traffic_remaining_gb,traffic_overflow_gb,
		threshold_percent,auto_stop_enabled,auto_stopped_at,last_sync_at,sample_at,sample_cycle,sample_valid
	) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
	ON CONFLICT(group_key,region_id,instance_id) DO UPDATE SET
		account_remark=excluded.account_remark,
		site_type=excluded.site_type,
		instance_name=excluded.instance_name,
		status=excluded.status,
		public_ip=excluded.public_ip,
		inner_ip=excluded.inner_ip,
		plan_id=excluded.plan_id,
		charge_type=excluded.charge_type,
		expired_time=excluded.expired_time,
		cpu=excluded.cpu,
		memory_gb=excluded.memory_gb,
		disk_gb=excluded.disk_gb,
		bandwidth_mbps=excluded.bandwidth_mbps,
		traffic_used_gb=excluded.traffic_used_gb,
		traffic_total_gb=excluded.traffic_total_gb,
		traffic_remaining_gb=excluded.traffic_remaining_gb,
		traffic_overflow_gb=excluded.traffic_overflow_gb,
		last_sync_at=excluded.last_sync_at,missing_scans=0,sample_valid=excluded.sample_valid,
        sample_at=excluded.sample_at,sample_cycle=excluded.sample_cycle`,
		inst.GroupKey, strings.TrimSpace(inst.AccountRemark), inst.SiteType,
		inst.RegionID, inst.InstanceID, strings.TrimSpace(inst.InstanceName), strings.TrimSpace(inst.Status),
		strings.TrimSpace(inst.PublicIP), strings.TrimSpace(inst.InnerIP), strings.TrimSpace(inst.PlanID),
		strings.TrimSpace(inst.ChargeType), strings.TrimSpace(inst.ExpiredTime),
		inst.CPU, inst.MemoryGB, inst.DiskGB, inst.BandwidthMbps,
		inst.TrafficUsedGB, inst.TrafficTotalGB, inst.TrafficRemainingGB, inst.TrafficOverflowGB,
		inst.ThresholdPercent, boolInt(inst.AutoStopEnabled), inst.AutoStoppedAt, inst.LastSyncAt, inst.SampleAt, inst.SampleCycle, boolInt(inst.SampleValid),
	)
	return err
}

func (s *Store) ListSWASInstances() ([]app.SWASInstance, error) { return s.swasRows(0) }

// One missing scan hides a row. A second complete scan archives it, preserving
// guard settings for rediscovery. Failed/partial snapshots never count.
func (s *Store) MonitoredSWASInstances() ([]app.SWASInstance, error) { return s.swasRows(1) }
func (s *Store) swasRows(maxMissing int) ([]app.SWASInstance, error) {
	rows, err := s.DB.Query(`SELECT `+swasSelectColumns+` FROM swas_instances WHERE missing_scans<=? ORDER BY region_id,account_remark,instance_name,id`, maxMissing)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]app.SWASInstance, 0)
	for rows.Next() {
		inst, err := scanSWASInstance(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, inst)
	}
	return out, rows.Err()
}

func (s *Store) GetSWASInstance(id int64) (*app.SWASInstance, error) {
	row := s.DB.QueryRow(`SELECT `+swasSelectColumns+` FROM swas_instances WHERE id=? AND missing_scans=0 LIMIT 1`, id)
	inst, err := scanSWASInstance(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &inst, nil
}

func (s *Store) UpdateSWASGuard(id int64, thresholdPct float64, autoStop bool) error {
	if math.IsNaN(thresholdPct) || math.IsInf(thresholdPct, 0) || thresholdPct < 0 || thresholdPct > 100 {
		return fmt.Errorf("SWAS 流量保护阈值必须在 0 到 100 之间")
	}
	_, err := s.DB.Exec(`UPDATE swas_instances SET threshold_percent=?,auto_stop_enabled=? WHERE id=?`, thresholdPct, boolInt(autoStop), id)
	return err
}

func (s *Store) SetSWASAutoStopped(id int64, at int64) error {
	_, err := s.DB.Exec(`UPDATE swas_instances SET auto_stopped_at=? WHERE id=?`, at, id)
	return err
}

func (s *Store) DeleteSWASInstancesNotIn(groupKey, regionID string, keepIDs []string) error {
	groupKey = strings.TrimSpace(groupKey)
	regionID = strings.TrimSpace(regionID)
	if groupKey == "" || regionID == "" {
		return fmt.Errorf("缺少 group_key 或 region_id")
	}
	clean := make([]string, 0, len(keepIDs))
	seen := make(map[string]struct{}, len(keepIDs))
	for _, raw := range keepIDs {
		v := strings.TrimSpace(raw)
		if v == "" {
			continue
		}
		if _, dup := seen[v]; dup {
			continue
		}
		seen[v] = struct{}{}
		clean = append(clean, v)
	}
	if len(clean) == 0 {
		_, err := s.DB.Exec(`DELETE FROM swas_instances WHERE group_key=? AND region_id=?`, groupKey, regionID)
		return err
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(clean)), ",")
	args := make([]any, 0, len(clean)+2)
	args = append(args, groupKey, regionID)
	for _, id := range clean {
		args = append(args, id)
	}
	_, err := s.DB.Exec(`DELETE FROM swas_instances WHERE group_key=? AND region_id=? AND instance_id NOT IN (`+placeholders+`)`, args...)
	return err
}

func (s *Store) DeleteSWASByGroupKey(groupKey string) error {
	groupKey = strings.TrimSpace(groupKey)
	if groupKey == "" {
		return nil
	}
	_, err := s.DB.Exec(`DELETE FROM swas_instances WHERE group_key=?`, groupKey)
	return err
}

const stockWatchSelectColumns = `id,
	COALESCE(group_key,''),COALESCE(site_type,'international'),COALESCE(region_id,''),COALESCE(zone_id,''),
	COALESCE(instance_type,''),COALESCE(spot_strategy,''),COALESCE(max_hourly_price,0),COALESCE(currency,''),
	COALESCE(alert_on_stock,1),COALESCE(enabled,1),COALESCE(cooldown_minutes,60),
	COALESCE(last_status,''),COALESCE(last_price,0),COALESCE(last_alert_at,0),COALESCE(last_checked_at,0),COALESCE(created_at,0)`

func scanStockWatch(scanner interface{ Scan(...any) error }) (app.StockWatchRule, error) {
	var r app.StockWatchRule
	var alertOnStock, enabled int
	err := scanner.Scan(
		&r.ID,
		&r.GroupKey, &r.SiteType, &r.RegionID, &r.ZoneID,
		&r.InstanceType, &r.SpotStrategy, &r.MaxHourlyPrice, &r.Currency,
		&alertOnStock, &enabled, &r.CooldownMinutes,
		&r.LastStatus, &r.LastPrice, &r.LastAlertAt, &r.LastCheckedAt, &r.CreatedAt,
	)
	if err != nil {
		return r, err
	}
	r.AlertOnStock = alertOnStock != 0
	r.Enabled = enabled != 0
	return r, nil
}

func (s *Store) ListStockWatches() ([]app.StockWatchRule, error) {
	rows, err := s.DB.Query(`SELECT ` + stockWatchSelectColumns + ` FROM stock_watches ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]app.StockWatchRule, 0)
	for rows.Next() {
		r, err := scanStockWatch(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) GetStockWatch(id int64) (*app.StockWatchRule, error) {
	row := s.DB.QueryRow(`SELECT `+stockWatchSelectColumns+` FROM stock_watches WHERE id=? LIMIT 1`, id)
	r, err := scanStockWatch(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func (s *Store) SaveStockWatch(rule app.StockWatchRule) (int64, error) {
	rule.GroupKey = strings.TrimSpace(rule.GroupKey)
	rule.RegionID = strings.TrimSpace(rule.RegionID)
	rule.ZoneID = strings.TrimSpace(rule.ZoneID)
	rule.InstanceType = strings.TrimSpace(rule.InstanceType)
	rule.SpotStrategy = strings.TrimSpace(rule.SpotStrategy)
	rule.Currency = strings.TrimSpace(rule.Currency)
	if rule.RegionID == "" || rule.InstanceType == "" {
		return 0, fmt.Errorf("库存监控规则必须指定 region_id 和 instance_type")
	}
	if math.IsNaN(rule.MaxHourlyPrice) || math.IsInf(rule.MaxHourlyPrice, 0) || rule.MaxHourlyPrice < 0 {
		return 0, fmt.Errorf("最高小时价格不能为负数或无效数值")
	}
	rule.SiteType = app.NormalizeSiteType(rule.SiteType)
	if rule.CooldownMinutes <= 0 {
		rule.CooldownMinutes = 60
	}
	if rule.ID > 0 {
		res, err := s.DB.Exec(`UPDATE stock_watches SET
			group_key=?,site_type=?,region_id=?,zone_id=?,instance_type=?,spot_strategy=?,
			max_hourly_price=?,currency=?,alert_on_stock=?,enabled=?,cooldown_minutes=?
			WHERE id=?`,
			rule.GroupKey, rule.SiteType, rule.RegionID, rule.ZoneID, rule.InstanceType, rule.SpotStrategy,
			rule.MaxHourlyPrice, rule.Currency, boolInt(rule.AlertOnStock), boolInt(rule.Enabled), rule.CooldownMinutes,
			rule.ID,
		)
		if err != nil {
			return 0, err
		}
		if n, rErr := res.RowsAffected(); rErr == nil && n == 0 {
			return 0, sql.ErrNoRows
		}
		return rule.ID, nil
	}
	if rule.CreatedAt == 0 {
		rule.CreatedAt = time.Now().Unix()
	}
	res, err := s.DB.Exec(`INSERT INTO stock_watches(
		group_key,site_type,region_id,zone_id,instance_type,spot_strategy,
		max_hourly_price,currency,alert_on_stock,enabled,cooldown_minutes,
		last_status,last_price,last_alert_at,last_checked_at,created_at
	) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		rule.GroupKey, rule.SiteType, rule.RegionID, rule.ZoneID, rule.InstanceType, rule.SpotStrategy,
		rule.MaxHourlyPrice, rule.Currency, boolInt(rule.AlertOnStock), boolInt(rule.Enabled), rule.CooldownMinutes,
		strings.TrimSpace(rule.LastStatus), rule.LastPrice, rule.LastAlertAt, rule.LastCheckedAt, rule.CreatedAt,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) DeleteStockWatch(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM stock_watches WHERE id=?`, id)
	return err
}

func (s *Store) UpdateStockWatchResult(id int64, status string, price float64, checkedAt, alertedAt int64) error {
	if checkedAt == 0 {
		checkedAt = time.Now().Unix()
	}
	_, err := s.DB.Exec(`UPDATE stock_watches SET
		last_status=?,
		last_price=CASE WHEN ?>=0 THEN ? ELSE last_price END,
		last_checked_at=?,
		last_alert_at=CASE WHEN ?>0 THEN ? ELSE last_alert_at END
		WHERE id=?`,
		strings.TrimSpace(status), price, price, checkedAt, alertedAt, alertedAt, id,
	)
	return err
}

func (s *Store) SaveCDTStatusCache(c app.CDTStatusCache) error {
	c.OwnerKey = strings.TrimSpace(c.OwnerKey)
	if c.OwnerKey == "" {
		return fmt.Errorf("CDT 状态缓存缺少 owner_key")
	}
	if strings.TrimSpace(c.RegionsJSON) == "" {
		c.RegionsJSON = "[]"
	}
	if c.AttemptAt == 0 {
		c.AttemptAt = c.CheckedAt
	}
	if c.AttemptAt == 0 {
		c.AttemptAt = time.Now().Unix()
	}
	_, err := s.DB.Exec(`INSERT INTO cdt_status_cache(owner_key,enabled,cross_border_enabled,cross_border_known,regions_json,checked_at,status_known,regions_at,diagnostic_error,attempt_at,pending)
        VALUES(?,?,?,?,?,?,?,?,?,?,?)
        ON CONFLICT(owner_key) DO UPDATE SET enabled=excluded.enabled,cross_border_enabled=excluded.cross_border_enabled,
        cross_border_known=excluded.cross_border_known,regions_json=excluded.regions_json,checked_at=excluded.checked_at,
        status_known=excluded.status_known,regions_at=excluded.regions_at,diagnostic_error=excluded.diagnostic_error,attempt_at=excluded.attempt_at,pending=excluded.pending
        WHERE excluded.attempt_at>=cdt_status_cache.attempt_at`,
		c.OwnerKey, boolInt(c.Enabled), boolInt(c.CrossBorderEnabled), boolInt(c.CrossBorderKnown || c.CrossBorderEnabled), c.RegionsJSON, c.CheckedAt,
		boolInt(c.StatusKnown), c.RegionsAt, c.DiagnosticError, c.AttemptAt, boolInt(c.Pending))
	return err
}

func (s *Store) GetCDTStatusCache(ownerKey string) (*app.CDTStatusCache, error) {
	ownerKey = strings.TrimSpace(ownerKey)
	if ownerKey == "" {
		return nil, nil
	}
	var c app.CDTStatusCache
	var enabled, crossBorder, crossBorderKnown int
	err := s.DB.QueryRow(`SELECT owner_key,COALESCE(enabled,0),COALESCE(cross_border_enabled,0),COALESCE(cross_border_known,0),COALESCE(regions_json,'[]'),COALESCE(checked_at,0),status_known,regions_at,diagnostic_error,attempt_at,pending FROM cdt_status_cache WHERE owner_key=? LIMIT 1`, ownerKey).Scan(
		&c.OwnerKey, &enabled, &crossBorder, &crossBorderKnown, &c.RegionsJSON, &c.CheckedAt, &c.StatusKnown, &c.RegionsAt, &c.DiagnosticError, &c.AttemptAt, &c.Pending,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	c.Enabled = enabled != 0
	c.CrossBorderEnabled = crossBorder != 0
	c.CrossBorderKnown = crossBorderKnown != 0 || c.CrossBorderEnabled
	return &c, nil
}

func (s *Store) ListCDTStatusCache() ([]app.CDTStatusCache, error) {
	rows, err := s.DB.Query(`SELECT owner_key,COALESCE(enabled,0),COALESCE(cross_border_enabled,0),COALESCE(cross_border_known,0),COALESCE(regions_json,'[]'),COALESCE(checked_at,0),status_known,regions_at,diagnostic_error,attempt_at,pending FROM cdt_status_cache ORDER BY owner_key ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]app.CDTStatusCache, 0)
	for rows.Next() {
		var c app.CDTStatusCache
		var enabled, crossBorder, crossBorderKnown int
		if err := rows.Scan(&c.OwnerKey, &enabled, &crossBorder, &crossBorderKnown, &c.RegionsJSON, &c.CheckedAt, &c.StatusKnown, &c.RegionsAt, &c.DiagnosticError, &c.AttemptAt, &c.Pending); err != nil {
			return nil, err
		}
		c.Enabled = enabled != 0
		c.CrossBorderEnabled = crossBorder != 0
		c.CrossBorderKnown = crossBorderKnown != 0 || c.CrossBorderEnabled
		out = append(out, c)
	}
	return out, rows.Err()
}

// DeleteGroupData removes group-scoped v4 resources (SWAS instances and stock watches)
// belonging to a deleted account group.
func (s *Store) DeleteGroupData(groupKey string) error {
	groupKey = strings.TrimSpace(groupKey)
	if groupKey == "" {
		return nil
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM swas_instances WHERE group_key=?`, groupKey); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM stock_watches WHERE group_key=?`, groupKey); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) cleanupV4TablesOutsideGroups(keep map[string]bool) error {
	keys := make([]string, 0, len(keep))
	for k := range keep {
		if trimmed := strings.TrimSpace(k); trimmed != "" {
			keys = append(keys, trimmed)
		}
	}
	sort.Strings(keys)
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if len(keys) == 0 {
		if _, err := tx.Exec(`DELETE FROM swas_instances WHERE group_key<>''`); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM stock_watches WHERE group_key<>''`); err != nil {
			return err
		}
		return tx.Commit()
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(keys)), ",")
	args := make([]any, len(keys))
	for i, k := range keys {
		args[i] = k
	}
	if _, err := tx.Exec(`DELETE FROM swas_instances WHERE group_key<>'' AND group_key NOT IN (`+placeholders+`)`, args...); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM stock_watches WHERE group_key<>'' AND group_key NOT IN (`+placeholders+`)`, args...); err != nil {
		return err
	}
	return tx.Commit()
}

// SaveSWASSnapshot is only called after validating the complete paginated inventory.
func (s *Store) SaveSWASSnapshot(group, region string, rows []app.SWASInstance) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("UPDATE swas_instances SET missing_scans=MIN(2,missing_scans+1),sample_valid=0 WHERE group_key=? AND region_id=?", group, region); err != nil {
		return err
	}
	for _, row := range rows {
		if row.GroupKey != group || row.RegionID != region {
			return fmt.Errorf("轻量快照归属不一致")
		}
		if err := upsertSWAS(tx, row); err != nil {
			return err
		}
	}
	return tx.Commit()
}
func (s *Store) InvalidateSWASSamples(group, region string) error {
	_, err := s.DB.Exec("UPDATE swas_instances SET sample_valid=0 WHERE group_key=? AND region_id=?", group, region)
	return err
}
