package store

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
)

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func randomSecret(prefix string, n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return prefix + base64.RawURLEncoding.EncodeToString(b), nil
}

func normalizeProbeNetMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "shared_bw", "cbwp", "shared":
		return "shared_bw"
	default:
		return "eip"
	}
}

func (s *Store) EnsureProbe(accountID int64, instanceID string, rotate bool) (*app.TrafficProbe, error) {
	return s.EnsureProbeWithMode(accountID, instanceID, rotate, "")
}

func (s *Store) EnsureProbeWithMode(accountID int64, instanceID string, rotate bool, netMode string) (*app.TrafficProbe, error) {
	s.probeMu.Lock()
	defer s.probeMu.Unlock()
	existing, _ := s.GetProbeByAccount(accountID)
	if !rotate && existing != nil {
		if netMode != "" && normalizeProbeNetMode(netMode) != existing.NetMode {
			return s.setProbeNetModeLocked(accountID, netMode)
		}
		return existing, nil
	}
	mode := "eip"
	if netMode != "" {
		mode = normalizeProbeNetMode(netMode)
	} else if existing != nil && existing.NetMode != "" {
		mode = existing.NetMode
	}
	token, err := randomSecret("ecsp_", 24)
	if err != nil {
		return nil, err
	}
	sealed, err := s.Seal(token)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	nowUnix := now.Unix()
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	month := app.BillingCycleKey(now, s.accountResetDayTx(tx, accountID))
	_, err = tx.Exec(`INSERT INTO traffic_probes(account_id,instance_id,token_hash,token_encrypted,enabled,net_mode,billing_month,created_at,updated_at)
		VALUES(?,?,?,?,1,?,?,?,?)
		ON CONFLICT(account_id) DO UPDATE SET instance_id=excluded.instance_id,token_hash=excluded.token_hash,token_encrypted=excluded.token_encrypted,enabled=1,net_mode=excluded.net_mode,updated_at=excluded.updated_at`,
		accountID, instanceID, hashToken(token), sealed, mode, month, nowUnix, nowUnix)
	if err != nil {
		return nil, err
	}
	updated, err := s.getProbeByAccountTx(tx, accountID, true)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return updated, nil
}

func (s *Store) SetProbeNetMode(accountID int64, netMode string) (*app.TrafficProbe, error) {
	s.probeMu.Lock()
	defer s.probeMu.Unlock()
	return s.setProbeNetModeLocked(accountID, netMode)
}

func (s *Store) setProbeNetModeLocked(accountID int64, netMode string) (*app.TrafficProbe, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	existing, err := s.getProbeByAccountTx(tx, accountID, false)
	if err != nil || existing == nil {
		return nil, fmt.Errorf("探针不存在")
	}
	mode := normalizeProbeNetMode(netMode)
	monthly := existing.TxBytes
	if mode == "shared_bw" && existing.RxBytes > monthly {
		monthly = existing.RxBytes
	}
	offset := existing.CalibrationOffsetBytes
	if monthly+offset < 0 {
		offset = -monthly
	}
	effective := monthly + offset
	if effective < 0 {
		effective = 0
	}
	peak := existing.PeakBytes
	if peak < 0 {
		peak = 0
	}
	if mode == "eip" && existing.NetMode == "shared_bw" {
		// Switching from max(rx,tx) to outbound-only: drop inbound peak contribution.
		peak = effective
	} else if effective > peak {
		peak = effective
	}
	_, err = tx.Exec(`UPDATE traffic_probes SET net_mode=?,monthly_bytes=?,peak_bytes=?,calibration_offset_bytes=?,updated_at=? WHERE account_id=?`,
		mode, monthly, peak, offset, time.Now().Unix(), accountID)
	if err != nil {
		return nil, err
	}
	updated, err := s.getProbeByAccountTx(tx, accountID, true)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return updated, nil
}

func sanitizeProbeIface(iface string) string {
	iface = strings.TrimSpace(iface)
	if iface == "" {
		return ""
	}
	var b strings.Builder
	count := 0
	for _, r := range iface {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || r == '.' || r == ':' {
			b.WriteRune(r)
			count++
			if count >= 32 {
				break
			}
		}
	}
	return b.String()
}

func sanitizeProbeHostname(hostname string) string {
	hostname = strings.TrimSpace(hostname)
	if hostname == "" {
		return ""
	}
	var b strings.Builder
	count := 0
	for _, r := range hostname {
		if r < 0x20 || r == 0x7f {
			continue
		}
		b.WriteRune(r)
		count++
		if count >= 128 {
			break
		}
	}
	return b.String()
}

func normalizeProbeSource(source string) string {
	switch strings.ToLower(strings.TrimSpace(source)) {
	case "vnstat":
		return "vnstat"
	default:
		return "procfs"
	}
}

func validBillingMonth(month string) bool {
	return app.ValidBillingCycleKey(month)
}

func (s *Store) accountResetDayTx(tx *sql.Tx, accountID int64) int {
	var rd int
	if err := tx.QueryRow(`SELECT COALESCE(traffic_reset_day,1) FROM accounts WHERE id=? LIMIT 1`, accountID).Scan(&rd); err != nil {
		return 1
	}
	return rd
}

func (s *Store) SetProbeCalibrationOffset(accountID int64, offsetBytes float64) (*app.TrafficProbe, error) {
	if math.IsNaN(offsetBytes) || math.IsInf(offsetBytes, 0) {
		return nil, fmt.Errorf("探针数值无效")
	}
	if offsetBytes < 0 {
		offsetBytes = 0
	}
	s.probeMu.Lock()
	defer s.probeMu.Unlock()
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	existing, err := s.getProbeByAccountTx(tx, accountID, false)
	if err != nil || existing == nil {
		return nil, fmt.Errorf("探针不存在")
	}
	month := app.BillingCycleKey(time.Now(), s.accountResetDayTx(tx, accountID))
	monthly := existing.MonthlyBytes
	if existing.BillingMonth != month {
		monthly = 0
	}
	peak := monthly + offsetBytes
	if math.IsNaN(peak) || math.IsInf(peak, 0) {
		return nil, fmt.Errorf("探针数值无效")
	}
	if peak < 0 {
		peak = 0
	}
	_, err = tx.Exec(`UPDATE traffic_probes SET billing_month=?,monthly_bytes=?,calibration_offset_bytes=?,peak_bytes=?,updated_at=? WHERE account_id=?`,
		month, monthly, offsetBytes, peak, time.Now().Unix(), accountID)
	if err != nil {
		return nil, err
	}
	updated, err := s.getProbeByAccountTx(tx, accountID, true)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return updated, nil
}

const probeSelectCols = `id,account_id,COALESCE(instance_id,''),token_hash,token_encrypted,COALESCE(enabled,1),COALESCE(net_mode,'eip'),COALESCE(iface,''),COALESCE(billing_month,''),COALESCE(tx_bytes,0),COALESCE(rx_bytes,0),COALESCE(monthly_bytes,0),COALESCE(peak_bytes,0),COALESCE(calibration_offset_bytes,0),COALESCE(last_rate_bps,0),COALESCE(hostname,''),COALESCE(source,''),COALESCE(last_report_at,0),COALESCE(offline_alerted_at,0),COALESCE(cpu_pct,-1),COALESCE(mem_pct,-1),COALESCE(disk_pct,-1),COALESCE(load1,-1),COALESCE(uptime_sec,0),created_at,updated_at`

func (s *Store) getProbeByAccountTx(tx *sql.Tx, accountID int64, includeToken bool) (*app.TrafficProbe, error) {
	row := tx.QueryRow(`SELECT `+probeSelectCols+` FROM traffic_probes WHERE account_id=? LIMIT 1`, accountID)
	p, err := s.scanProbe(row, includeToken)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return p, err
}

func (s *Store) GetProbeByAccount(accountID int64) (*app.TrafficProbe, error) {
	row := s.DB.QueryRow(`SELECT `+probeSelectCols+` FROM traffic_probes WHERE account_id=? LIMIT 1`, accountID)
	p, err := s.scanProbe(row, true)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return p, err
}

func (s *Store) GetProbeByToken(token string) (*app.TrafficProbe, error) {
	if token == "" {
		return nil, nil
	}
	row := s.DB.QueryRow(`SELECT `+probeSelectCols+` FROM traffic_probes WHERE token_hash=? AND enabled=1 LIMIT 1`, hashToken(token))
	p, err := s.scanProbe(row, false)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return p, err
}

func (s *Store) ListProbes() ([]app.TrafficProbe, error) {
	rows, err := s.DB.Query(`SELECT ` + probeSelectCols + ` FROM traffic_probes ORDER BY account_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]app.TrafficProbe, 0)
	for rows.Next() {
		p, err := s.scanProbe(rows, false)
		if err != nil {
			return nil, err
		}
		list = append(list, *p)
	}
	return list, rows.Err()
}

func (s *Store) DeleteProbe(accountID int64) error {
	s.probeMu.Lock()
	defer s.probeMu.Unlock()
	_, err := s.DB.Exec(`DELETE FROM traffic_probes WHERE account_id=?`, accountID)
	return err
}

func (s *Store) RecordProbeReport(accountID int64, month, iface, hostname, source string, txBytes, rxBytes, rateBps float64, now time.Time) (*app.TrafficProbe, error) {
	for _, v := range []float64{txBytes, rxBytes, rateBps} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("探针数值无效")
		}
	}
	month = strings.TrimSpace(month)
	if month != "" && !validBillingMonth(month) {
		return nil, fmt.Errorf("探针数值无效")
	}
	iface = sanitizeProbeIface(iface)
	hostname = sanitizeProbeHostname(hostname)
	source = normalizeProbeSource(source)
	if txBytes < 0 {
		txBytes = 0
	}
	if rxBytes < 0 {
		rxBytes = 0
	}
	if rateBps < 0 {
		rateBps = 0
	}
	s.probeMu.Lock()
	defer s.probeMu.Unlock()
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if month == "" {
		month = app.BillingCycleKey(now, s.accountResetDayTx(tx, accountID))
	}
	existing, err := s.getProbeByAccountTx(tx, accountID, false)
	if err != nil || existing == nil {
		return nil, fmt.Errorf("探针不存在")
	}
	netMode := normalizeProbeNetMode(existing.NetMode)
	monthlyBytes := txBytes
	if netMode == "shared_bw" && rxBytes > monthlyBytes {
		monthlyBytes = rxBytes
	}
	offset := existing.CalibrationOffsetBytes
	peak := existing.PeakBytes
	if peak < 0 {
		peak = 0
	}
	if existing.BillingMonth != month {
		offset = 0
		peak = monthlyBytes
	} else if netMode != "shared_bw" && existing.MonthlyBytes > existing.TxBytes {
		// Old builds used max(rx,tx). Never transfer inbound bytes to an offset in eip mode.
		offset = 0
		peak = monthlyBytes
	} else if monthlyBytes < existing.MonthlyBytes {
		// Agent counter reset (e.g. VM reboot or vnstat reset): preserve prior bytes as offset.
		offset += existing.MonthlyBytes - monthlyBytes
	}
	effectiveBytes := monthlyBytes + offset
	if math.IsNaN(effectiveBytes) || math.IsInf(effectiveBytes, 0) {
		return nil, fmt.Errorf("探针数值无效")
	}
	if effectiveBytes < 0 {
		offset = -monthlyBytes
		effectiveBytes = 0
	}
	if effectiveBytes > peak {
		peak = effectiveBytes
	}
	if peak < 0 {
		peak = 0
	}
	_, err = tx.Exec(`UPDATE traffic_probes SET iface=?,billing_month=?,tx_bytes=?,rx_bytes=?,monthly_bytes=?,peak_bytes=?,calibration_offset_bytes=?,last_rate_bps=?,hostname=?,source=?,last_report_at=?,updated_at=? WHERE account_id=?`,
		iface, month, txBytes, rxBytes, monthlyBytes, peak, offset, rateBps, hostname, source, now.Unix(), now.Unix(), accountID)
	if err != nil {
		return nil, err
	}
	updated, err := s.getProbeByAccountTx(tx, accountID, true)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return updated, nil
}

// CalibrateProbe raises calibration_offset_bytes if official cloud CDT/CMS
// reports higher traffic than the probe (e.g., probe was installed mid-month).
func (s *Store) CalibrateProbe(accountID int64, month string, cloudBytes float64) error {
	if math.IsNaN(cloudBytes) || math.IsInf(cloudBytes, 0) {
		return fmt.Errorf("探针数值无效")
	}
	s.probeMu.Lock()
	defer s.probeMu.Unlock()
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	p, err := s.getProbeByAccountTx(tx, accountID, false)
	if err != nil || p == nil || !p.Enabled || p.BillingMonth != month || p.LastReportAt <= 0 {
		return err
	}
	resetDay := s.accountResetDayTx(tx, accountID)
	if app.BillingCycleKey(time.Unix(p.LastReportAt, 0), resetDay) != month {
		return nil
	}
	currentEffective := max(p.MonthlyBytes+p.CalibrationOffsetBytes, p.PeakBytes)
	if currentEffective < 0 {
		currentEffective = 0
	}
	if cloudBytes <= currentEffective {
		return nil
	}
	newOffset := cloudBytes - p.MonthlyBytes
	peak := max(p.PeakBytes, cloudBytes)
	if peak < 0 {
		peak = 0
	}
	if _, err = tx.Exec(`UPDATE traffic_probes SET calibration_offset_bytes=?,peak_bytes=?,updated_at=? WHERE account_id=?`, newOffset, peak, time.Now().Unix(), accountID); err != nil {
		return err
	}
	return tx.Commit()
}

// ManualCalibrateProbe applies an explicit operator-triggered calibration.
// Unlike automatic upward calibration, it returns an error if the probe has not
// reported in the active billing month, and when allowLower is true it also
// permits setting an explicit targetGb below the current drifted reading.
func (s *Store) ManualCalibrateProbe(accountID int64, month string, targetBytes float64, allowLower bool) (bool, float64, error) {
	if math.IsNaN(targetBytes) || math.IsInf(targetBytes, 0) || targetBytes < 0 {
		return false, 0, fmt.Errorf("探针数值无效")
	}
	s.probeMu.Lock()
	defer s.probeMu.Unlock()
	tx, err := s.DB.Begin()
	if err != nil {
		return false, 0, err
	}
	defer tx.Rollback()
	p, err := s.getProbeByAccountTx(tx, accountID, false)
	if err != nil {
		return false, 0, err
	}
	if p == nil || !p.Enabled {
		return false, 0, fmt.Errorf("该实例尚未启用本地流量探针")
	}
	resetDay := s.accountResetDayTx(tx, accountID)
	if p.LastReportAt <= 0 || p.BillingMonth != month || app.BillingCycleKey(time.Unix(p.LastReportAt, 0), resetDay) != month {
		return false, 0, fmt.Errorf("探针本月尚无上报记录，请先安装并等待首次上报后再校准")
	}
	currentEffective := max(p.MonthlyBytes+p.CalibrationOffsetBytes, p.PeakBytes)
	if currentEffective < 0 {
		currentEffective = 0
	}
	if !allowLower && targetBytes <= currentEffective {
		return false, currentEffective / (1 << 30), nil
	}
	newOffset := targetBytes - p.MonthlyBytes
	newPeak := targetBytes
	if !allowLower {
		newPeak = max(p.PeakBytes, targetBytes)
	}
	if newPeak < 0 {
		newPeak = 0
	}
	if _, err := tx.Exec(`UPDATE traffic_probes SET calibration_offset_bytes=?,peak_bytes=?,updated_at=? WHERE account_id=?`, newOffset, newPeak, time.Now().Unix(), accountID); err != nil {
		return false, 0, err
	}
	if err := tx.Commit(); err != nil {
		return false, 0, err
	}
	return true, targetBytes / (1 << 30), nil
}

func (s *Store) SetProbeOfflineAlerted(accountID, alertedAt int64) error {
	_, err := s.DB.Exec(`UPDATE traffic_probes SET offline_alerted_at=?,updated_at=? WHERE account_id=?`, alertedAt, time.Now().Unix(), accountID)
	return err
}

func (s *Store) RecordProbeTelemetry(accountID int64, cpuPct, memPct, diskPct, load1 float64, uptimeSec int64) error {
	clamp := func(v, hi float64) float64 {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > hi {
			return -1
		}
		return math.Round(v*10) / 10
	}
	if uptimeSec < 0 {
		uptimeSec = 0
	}
	_, err := s.DB.Exec(`UPDATE traffic_probes SET cpu_pct=?,mem_pct=?,disk_pct=?,load1=?,uptime_sec=?,offline_alerted_at=0,updated_at=? WHERE account_id=?`,
		clamp(cpuPct, 100), clamp(memPct, 100), clamp(diskPct, 100), clamp(load1, 1000), uptimeSec, time.Now().Unix(), accountID)
	return err
}

func (s *Store) scanProbe(scanner interface{ Scan(...any) error }, includeToken bool) (*app.TrafficProbe, error) {
	var p app.TrafficProbe
	var enabled int
	err := scanner.Scan(&p.ID, &p.AccountID, &p.InstanceID, &p.TokenHash, &p.TokenEncrypted, &enabled, &p.NetMode, &p.InterfaceName, &p.BillingMonth, &p.TxBytes, &p.RxBytes, &p.MonthlyBytes, &p.PeakBytes, &p.CalibrationOffsetBytes, &p.LastRateBps, &p.Hostname, &p.Source, &p.LastReportAt, &p.OfflineAlertedAt, &p.CPUPct, &p.MemPct, &p.DiskPct, &p.Load1, &p.UptimeSec, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return nil, err
	}
	p.Enabled = enabled != 0
	p.NetMode = normalizeProbeNetMode(p.NetMode)
	if p.NetMode != "shared_bw" && p.MonthlyBytes > p.TxBytes {
		p.MonthlyBytes = p.TxBytes
		p.CalibrationOffsetBytes = 0
		if p.PeakBytes > p.TxBytes {
			p.PeakBytes = p.TxBytes
		}
	}
	if p.PeakBytes < 0 {
		p.PeakBytes = 0
	}
	effectiveBytes := p.MonthlyBytes + p.CalibrationOffsetBytes
	if p.PeakBytes > effectiveBytes {
		effectiveBytes = p.PeakBytes
	}
	if effectiveBytes < 0 {
		effectiveBytes = 0
	}
	p.EffectiveGB = effectiveBytes / (1024 * 1024 * 1024)
	// 5-minute online window before falling back to cloud API.
	p.Online = p.LastReportAt > 0 && time.Now().Unix()-p.LastReportAt <= 300
	if includeToken && p.TokenEncrypted != "" {
		if plain, decErr := s.OpenSecret(p.TokenEncrypted); decErr == nil {
			p.Token = plain
		}
	}
	return &p, nil
}
