package store

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"github.com/clawpai/CDT-ecs/internal/app"
	"strings"
	"time"
)

type Observation struct {
	Mode        string  `json:"mode"`
	ReclaimSeen int64   `json:"reclaimSeen"`
	Reclaim     bool    `json:"reclaim"`
	CMSAt       int64   `json:"cmsAt,omitempty"`
	CMSGB       float64 `json:"cmsGB,omitempty"`
	LastGood    int64   `json:"lastGood"`
	Seen        int64   `json:"seen"`
	Status      string  `json:"status"`
	Month       string  `json:"month"`
	Runtime     int64   `json:"runtime"`
	Rate        float64 `json:"rate"`
	Average     float64 `json:"average"`
	Burst       bool    `json:"burst"`
	Streak      int     `json:"streak"`
	Window      []Point `json:"window,omitempty"`
}
type Point struct {
	At     int64
	GB     float64
	Source string
}

func (s *Store) Observation(id int64) (o Observation) {
	var b string
	if s.DB.QueryRow("SELECT data FROM cdt_live WHERE account_id=?", id).Scan(&b) == nil {
		_ = json.Unmarshal([]byte(b), &o)
	}
	return
}
func (s *Store) Observe(a app.Account, now time.Time, o Observation) error {
	now = app.BillingNow(now)
	elapsed := now.Unix() - o.Seen
	if elapsed < 0 || elapsed > max(int64(900), s.Interval()*2) || o.Seen == 0 {
		elapsed = 0
	}
	start := now.Add(-time.Duration(elapsed) * time.Second)
	if o.Month != now.Format("2006-01") {
		o.Runtime = 0
		if o.Month != "" {
			o.CMSAt, o.CMSGB, o.LastGood, o.Rate = 0, 0, 0, 0
		}
		o.Window = nil
		o.Burst = false
		o.Streak = 0
		o.Average = 0
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for start.Before(now) {
		mid := time.Date(start.Year(), start.Month(), start.Day()+1, 0, 0, 0, 0, start.Location())
		end := now
		if mid.Before(end) {
			end = mid
		}
		observed := end.Unix() - start.Unix()
		var run, stopped int64
		if o.Status == "Stopped" {
			stopped = observed
		}
		if o.Status == "Running" {
			run = observed
		}
		if start.Month() == now.Month() {
			o.Runtime += run
		}
		if _, err = tx.Exec(`INSERT INTO history_days(day,account_id,region,runtime,observed,stopped) VALUES(?,?,?,?,?,?) ON CONFLICT(day,account_id) DO UPDATE SET runtime=runtime+excluded.runtime,observed=observed+excluded.observed,stopped=stopped+excluded.stopped`, start.Format("2006-01-02"), a.ID, a.RegionID, run, observed, stopped); err != nil {
			return err
		}
		start = end
	}
	o.Status = a.InstanceStatus
	o.Month = now.Format("2006-01")
	o.Seen = now.Unix()
	raw, err := json.Marshal(o)
	if err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT OR REPLACE INTO cdt_live VALUES(?,?)", a.ID, string(raw)); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) Interval() int64 {
	var n int64
	fmt.Sscan(s.GetSetting("api_interval", "600"), &n)
	return max(n, 30)
}
func (s *Store) Paused(id int64, now time.Time) bool {
	if id <= 0 {
		return false
	}
	var t int64
	fmt.Sscan(s.GetSetting(fmt.Sprint("paused_", id), "0"), &t)
	return t < 0 || t > now.Unix()
}
func (s *Store) PoolLimit(a app.Account) float64 {
	groups, err := s.LoadGroups()
	if err != nil {
		return a.MaxTraffic
	}
	var key string
	for _, g := range groups {
		if g.GroupKey == a.GroupKey {
			key = g.PoolID()
			break
		}
	}
	limit := a.MaxTraffic
	for _, g := range groups {
		if key != "" && g.PoolID() == key && g.MaxTraffic > 0 && (limit <= 0 || limit > g.MaxTraffic) {
			limit = g.MaxTraffic
		}
	}
	return limit
}
func archive(tx *sql.Tx, id int64, missing bool) error {
	if missing {
		if _, err := tx.Exec(`INSERT OR REPLACE INTO handoff_members(account_id,rotation_id,priority,revision,slot_name,hours,start_time,end_time,start_day,end_day,off_action,member_enabled) SELECT m.account_id,m.rotation_id,m.priority,g.updated_at,COALESCE(m.slot_name,''),COALESCE(m.hours,0),COALESCE(m.start_time,''),COALESCE(m.end_time,''),COALESCE(m.start_day,0),COALESCE(m.end_day,0),COALESCE(m.off_action,'keep'),COALESCE(m.member_enabled,1) FROM rotation_members m JOIN rotation_groups g ON g.id=m.rotation_id JOIN accounts a ON a.id=m.account_id WHERE m.account_id=? AND a.auto_start_blocked=0 AND a.schedule_blocked_by_traffic=0 AND COALESCE(a.instance_status,'') NOT IN ('Releasing','ReleaseFailed') AND EXISTS(SELECT 1 FROM spot_templates t WHERE t.enabled=1 AND t.group_key=a.group_key AND (t.instance_id=a.instance_id OR t.account_id=a.id OR t.instance_id=''))`, id); err != nil {
			return err
		}
	}
	for _, q := range []string{
		`INSERT OR IGNORE INTO history_days(day,account_id,region,total) SELECT date(d.recorded_at,'unixepoch','+8 hours'),a.id,a.region_id,d.traffic FROM traffic_daily d JOIN accounts a ON a.id=d.account_id WHERE a.id=?`,
		"UPDATE history_days SET archived=1 WHERE account_id=?", "DELETE FROM cdt_live WHERE account_id=?"} {
		if _, err := tx.Exec(q, id); err != nil {
			return err
		}
	}
	return nil
}
func (s *Store) Rebind(oldID, newID int64) error {
	s.RotationMu.Lock()
	defer s.RotationMu.Unlock()
	if oldID == 0 || oldID == newID {
		return nil
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, _ = tx.Exec(`UPDATE dns_records SET target_id=? WHERE target_kind='account' AND target_id=?`, newID, oldID)
	_, _ = tx.Exec(`UPDATE keepalives SET account_id=? WHERE account_id=? AND NOT EXISTS(SELECT 1 FROM keepalives WHERE account_id=?)`, newID, oldID, newID)
	_, _ = tx.Exec(`DELETE FROM keepalives WHERE account_id=?`, oldID)
	var all, valid int
	if err = tx.QueryRow(`SELECT count(*),count(g.id) FROM handoff_members h LEFT JOIN rotation_groups g ON h.rotation_id=g.id AND g.updated_at=h.revision WHERE h.account_id=?`, oldID).Scan(&all, &valid); err != nil {
		return err
	}
	if all == 0 {
		return tx.Commit()
	}
	if valid != all || all > 1 {
		return fmt.Errorf("原编排已修改或存在冲突，请核对新实例归属")
	}
	if _, err = tx.Exec(`INSERT INTO rotation_members(rotation_id,account_id,priority,slot_name,hours,start_time,end_time,start_day,end_day,off_action,member_enabled) SELECT rotation_id,?,priority,COALESCE(slot_name,''),COALESCE(hours,0),COALESCE(start_time,''),COALESCE(end_time,''),COALESCE(start_day,0),COALESCE(end_day,0),COALESCE(off_action,'keep'),COALESCE(member_enabled,1) FROM handoff_members WHERE account_id=?`, newID, oldID); err != nil {
		return err
	}
	if _, err = tx.Exec(`UPDATE rotation_groups SET active_account_id=CASE WHEN active_account_id=? THEN ? ELSE active_account_id END,plan=CASE WHEN json_type(plan,'$.hours')='array' THEN json_set(plan,'$.hours',json((SELECT json_group_array(CASE WHEN value=? THEN ? ELSE value END) FROM json_each(plan,'$.hours')))) ELSE plan END WHERE id IN (SELECT rotation_id FROM handoff_members WHERE account_id=?)`, oldID, newID, oldID, newID, oldID); err != nil {
		return err
	}
	if _, err = tx.Exec("DELETE FROM handoff_members WHERE account_id=?", oldID); err != nil {
		return err
	}
	return tx.Commit()
}

func Fingerprint(text string) string    { return fmt.Sprintf("%x", sha256.Sum256([]byte(text)))[:24] }
func (s *Store) Owner(ak string) string { return s.GetSetting("owner_"+Fingerprint(ak), "") }
func (s *Store) PoolKeyForAccount(a app.Account) string {
	if s == nil {
		return app.PoolKey(a.AccessKeyID, a.RegionID)
	}
	if groups, err := s.LoadGroups(); err == nil {
		for _, g := range groups {
			if g.GroupKey == a.GroupKey {
				return g.PoolID()
			}
		}
	}
	return app.PoolKey(a.AccessKeyID, a.RegionID)
}
func (s *Store) Fixed(id int64) bool { return strings.Contains(s.Observation(id).Mode, "固定带宽") }
func (s *Store) PauseUntil(id int64) int64 {
	var t int64
	fmt.Sscan(s.GetSetting(fmt.Sprint("paused_", id), "0"), &t)
	return t
}
func (s *Store) StopBlocked(id int64) bool {
	var t int
	return id > 0 && (s.DB.QueryRow("SELECT (auto_start_blocked OR schedule_blocked_by_traffic OR COALESCE(soft_breaker_state,'')<>'' OR cloud_presence='missing' OR instance_status IN ('Releasing','Stopping')) FROM accounts WHERE id=? AND is_deleted=0", id).Scan(&t) != nil || t != 0)
}
func (s *Store) AlertOnce(key string, seconds int64, now time.Time) bool {
	res, err := s.DB.Exec(`INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value WHERE CAST(settings.value AS INTEGER)<=?`, key, fmt.Sprint(now.Unix()), now.Unix()-seconds)
	if err != nil {
		return false
	}
	n, _ := res.RowsAffected()
	return n > 0
}

// ProbePool only aggregates current, online TX counters for the selected billing pool.
func (s *Store) ProbePool(a app.Account) (float64, []app.Account, error) {
	groups, err := s.LoadGroups()
	if err != nil {
		return 0, nil, err
	}
	keys := map[string]string{}
	for _, g := range groups {
		keys[g.GroupKey] = g.PoolID()
	}
	all, err := s.LoadAccounts(false)
	if err != nil {
		return 0, nil, err
	}
	probes, err := s.ListProbes()
	if err != nil {
		return 0, nil, err
	}
	amounts := map[int64]float64{}
	now := time.Now()
	nowUnix := now.Unix()
	accByID := make(map[int64]app.Account, len(all))
	for _, v := range all {
		accByID[v.ID] = v
	}
	for _, p := range probes {
		resetDay := 1
		if acc, ok := accByID[p.AccountID]; ok {
			resetDay = acc.TrafficResetDay
		}
		acctCycle := app.BillingCycleKey(now, resetDay)
		if p.Enabled && p.Online && p.BillingMonth == acctCycle && p.LastReportAt > 0 && nowUnix-p.LastReportAt <= 300 && app.BillingCycleKey(time.Unix(p.LastReportAt, 0), resetDay) == acctCycle {
			amounts[p.AccountID] = p.EffectiveGB
		}
	}
	var peers []app.Account
	counted := map[string]float64{}
	total := 0.0
	for _, v := range all {
		if v.ID != a.ID && (keys[a.GroupKey] == "" || keys[a.GroupKey] != keys[v.GroupKey]) || v.CloudPresence == "missing" || s.Fixed(v.ID) {
			continue
		}
		id := v.RegionID + "|" + v.InstanceID
		if amounts[v.ID] > counted[id] {
			total += amounts[v.ID] - counted[id]
			counted[id] = amounts[v.ID]
		}
		peers = append(peers, v)
	}
	return total, peers, nil
}

func (s *Store) SetOwner(ak, uid string) error {
	owner := Fingerprint("uid:" + uid)
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("UPDATE OR IGNORE cost_days SET owner=? WHERE owner=?", owner, Fingerprint("key:"+ak)); err != nil {
		return err
	}
	if _, err = tx.Exec("DELETE FROM cost_days WHERE owner=?", Fingerprint("key:"+ak)); err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT OR REPLACE INTO settings(key,value) VALUES(?,?)", "owner_"+Fingerprint(ak), owner); err != nil {
		return err
	}
	return tx.Commit()
}
