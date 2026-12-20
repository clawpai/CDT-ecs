package store

import (
	"database/sql"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
)

func TestV4BackwardCompatibleMigrationFromPreV4Schema(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "data.sqlite")
	rawDB, err := sql.Open("sqlite", "file:"+dbPath)
	if err != nil {
		t.Fatal(err)
	}
	// Create a minimal pre-v4 schema lacking the 9 accounts columns, 2 dns_records columns,
	// and all 3 v4 tables (swas_instances, stock_watches, cdt_status_cache).
	preV4Stmts := []string{
		`CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT)`,
		`CREATE TABLE accounts (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			access_key_id TEXT,
			access_key_secret TEXT,
			region_id TEXT,
			instance_id TEXT,
			max_traffic REAL DEFAULT 200,
			traffic_used REAL DEFAULT 0,
			traffic_billing_month TEXT DEFAULT '',
			instance_status TEXT DEFAULT 'Running',
			updated_at INTEGER DEFAULT 0,
			last_keep_alive_at INTEGER DEFAULT 0,
			group_key TEXT DEFAULT '',
			is_deleted INTEGER DEFAULT 0
		)`,
		`CREATE TABLE dns_records (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			record TEXT UNIQUE NOT NULL,
			target_kind TEXT DEFAULT '',
			target_id INTEGER DEFAULT 0,
			proxied INTEGER DEFAULT 0,
			ttl INTEGER DEFAULT 120,
			last_ip TEXT DEFAULT '',
			last_status TEXT DEFAULT '',
			last_error TEXT DEFAULT '',
			last_at INTEGER DEFAULT 0,
			sort_order INTEGER DEFAULT 0,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		)`,
		`INSERT INTO accounts(access_key_id,access_key_secret,region_id,instance_id,max_traffic,traffic_used,traffic_billing_month,instance_status,group_key,is_deleted)
		 VALUES('LTAI-OLD','plain-old-secret','cn-hongkong','i-old-001',200,12.5,'` + app.BillingNow(time.Now()).Format("2006-01") + `','Running','grp-old',0)`,
		`INSERT INTO dns_records(record,target_kind,target_id,proxied,ttl,last_ip,last_status,created_at,updated_at)
		 VALUES('legacy.example.com','account',1,0,120,'198.51.100.10','ok',1700000000,1700000000)`,
	}
	for _, stmt := range preV4Stmts {
		if _, err := rawDB.Exec(stmt); err != nil {
			rawDB.Close()
			t.Fatalf("exec %q: %v", stmt, err)
		}
	}
	rawDB.Close()

	st, err := Open(dir)
	if err != nil {
		t.Fatalf("Open migrated DB failed: %v", err)
	}
	defer st.Close()

	accounts, err := st.LoadAccounts(false)
	if err != nil || len(accounts) != 1 {
		t.Fatalf("LoadAccounts=%+v err=%v", accounts, err)
	}
	acc := accounts[0]
	if acc.PublicIPv6 != "" || acc.InternetChargeType != "" || acc.TrafficResetDay != 1 || acc.BwScheduleEnabled || acc.BwScheduleActive {
		t.Fatalf("unexpected migrated account v4 defaults: %+v", acc)
	}
	if acc.AccessKeySecret != "plain-old-secret" {
		t.Fatalf("migrated secret mismatch: %q", acc.AccessKeySecret)
	}

	recs, err := st.ListDNSRecords()
	if err != nil || len(recs) != 1 {
		t.Fatalf("ListDNSRecords=%+v err=%v", recs, err)
	}
	if recs[0].RecordType != "A" || recs[0].LastIPv6 != "" {
		t.Fatalf("unexpected migrated dns_record v4 defaults: %+v", recs[0])
	}

	// Verify all 3 new tables exist and accept writes immediately after migration.
	if err := st.UpsertSWASInstance(app.SWASInstance{
		GroupKey:     "grp-old",
		RegionID:     "cn-hongkong",
		InstanceID:   "swas-1",
		InstanceName: "hk-light",
		Status:       "Running",
	}); err != nil {
		t.Fatalf("UpsertSWASInstance after migration: %v", err)
	}
	if _, err := st.SaveStockWatch(app.StockWatchRule{
		GroupKey:     "grp-old",
		RegionID:     "cn-hongkong",
		InstanceType: "ecs.e-c1m1.large",
		Enabled:      true,
	}); err != nil {
		t.Fatalf("SaveStockWatch after migration: %v", err)
	}
	if err := st.SaveCDTStatusCache(app.CDTStatusCache{
		OwnerKey:           "owner-old",
		Enabled:            true,
		CrossBorderEnabled: false,
		RegionsJSON:        `["cn-hongkong"]`,
		CheckedAt:          1700000000,
	}); err != nil {
		t.Fatalf("SaveCDTStatusCache after migration: %v", err)
	}
}

func TestV4AccountNetworkResetDayAndBwScheduleCRUD(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	now := time.Now()
	_, cycle15 := app.CycleStartForResetDay(now, 15)
	if err := st.UpsertAccount(app.Account{
		AccessKeyID:          "LTAI-V4",
		AccessKeySecret:      "sec-v4",
		RegionID:             "cn-hongkong",
		GroupKey:             "grp-v4",
		InstanceID:           "i-v4-1",
		InstanceStatus:       "Running",
		TrafficUsed:          42.5,
		TrafficBillingMonth:  cycle15,
		PublicIP:             "203.0.113.10",
		PublicIPv6:           "2408:4000::1",
		InternetChargeType:   "PayByTraffic",
		TrafficResetDay:      15,
		BwScheduleEnabled:    true,
		BwScheduleLowStart:   "01:00",
		BwScheduleLowEnd:     "07:00",
		BwScheduleLowMbps:    5,
		BwScheduleNormalMbps: 200,
		BwScheduleActive:     true,
	}); err != nil {
		t.Fatalf("UpsertAccount: %v", err)
	}

	accs, err := st.LoadAccounts(false)
	if err != nil || len(accs) != 1 {
		t.Fatalf("LoadAccounts: %+v err=%v", accs, err)
	}
	a := accs[0]
	if a.PublicIPv6 != "2408:4000::1" || a.InternetChargeType != "PayByTraffic" || a.TrafficResetDay != 15 ||
		!a.BwScheduleEnabled || a.BwScheduleLowStart != "01:00" || a.BwScheduleLowEnd != "07:00" ||
		a.BwScheduleLowMbps != 5 || a.BwScheduleNormalMbps != 200 || !a.BwScheduleActive {
		t.Fatalf("UpsertAccount v4 fields did not round-trip: %+v", a)
	}

	// SaveInventory and SaveObservation must NOT clobber user reset day or bw schedule.
	if err := st.SaveInventory(app.Account{
		ID:              a.ID,
		AccessKeyID:     a.AccessKeyID,
		AccessKeySecret: a.AccessKeySecret,
		RegionID:        a.RegionID,
		GroupKey:        a.GroupKey,
		InstanceID:      a.InstanceID,
		InstanceStatus:  "Running",
		PublicIP:        "203.0.113.10",
		TrafficUsed:     42.5,
		TrafficBillingMonth: cycle15,
	}); err != nil {
		t.Fatalf("SaveInventory: %v", err)
	}
	afterInv, err := st.Account(a.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if afterInv.PublicIPv6 != "2408:4000::1" || afterInv.InternetChargeType != "PayByTraffic" ||
		afterInv.TrafficResetDay != 15 || !afterInv.BwScheduleEnabled || afterInv.BwScheduleLowMbps != 5 ||
		afterInv.BwScheduleNormalMbps != 200 || !afterInv.BwScheduleActive {
		t.Fatalf("SaveInventory clobbered v4 fields: %+v", afterInv)
	}

	if err := st.SaveObservation(app.Account{
		ID:                  a.ID,
		AccessKeyID:         a.AccessKeyID,
		RegionID:            a.RegionID,
		GroupKey:            a.GroupKey,
		InstanceID:          a.InstanceID,
		InstanceStatus:      "Running",
		TrafficUsed:         50.0,
		TrafficBillingMonth: cycle15,
		PublicIP:            "203.0.113.10",
		PublicIPv6:          "2408:4000::2",
		LastSeenAt:          now.Unix(),
	}); err != nil {
		t.Fatalf("SaveObservation: %v", err)
	}
	afterObs, err := st.Account(a.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if afterObs.PublicIPv6 != "2408:4000::2" || afterObs.InternetChargeType != "PayByTraffic" ||
		afterObs.TrafficResetDay != 15 || !afterObs.BwScheduleEnabled || !afterObs.BwScheduleActive {
		t.Fatalf("SaveObservation unexpected state: %+v", afterObs)
	}

	// ResetMonthlyTraffic must NOT reset an active custom reset-day cycle.
	if err := st.ResetMonthlyTraffic(); err != nil {
		t.Fatal(err)
	}
	afterReset, _ := st.Account(a.ID, false)
	if afterReset.TrafficUsed != 50.0 || afterReset.TrafficBillingMonth != cycle15 {
		t.Fatalf("ResetMonthlyTraffic prematurely reset custom reset-day account: %+v", afterReset)
	}

	// When stored cycle is stale, ResetMonthlyTraffic resets it to current cycleKey.
	if _, err := st.DB.Exec(`UPDATE accounts SET traffic_billing_month='2020-01-15', traffic_used=99, schedule_blocked_by_traffic=1 WHERE id=?`, a.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.ResetMonthlyTraffic(); err != nil {
		t.Fatal(err)
	}
	afterStaleReset, _ := st.Account(a.ID, false)
	if afterStaleReset.TrafficUsed != 0 || afterStaleReset.TrafficBillingMonth != cycle15 || afterStaleReset.ScheduleBlockedByTraffic {
		t.Fatalf("ResetMonthlyTraffic did not reset stale custom cycle: %+v", afterStaleReset)
	}

	// Dedicated update methods + validation.
	if err := st.UpdateAccountNetworkMeta(a.ID, "2408:4000::99", "PayByBandwidth"); err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateAccountResetDay(a.ID, 29); err == nil {
		t.Fatal("expected error for resetDay=29")
	}
	if err := st.UpdateAccountResetDay(a.ID, -1); err == nil {
		t.Fatal("expected error for resetDay=-1")
	}
	if err := st.UpdateAccountResetDay(a.ID, 0); err != nil {
		t.Fatalf("resetDay=0 should normalize to 1: %v", err)
	}
	if err := st.UpdateAccountResetDay(a.ID, 20); err != nil {
		t.Fatal(err)
	}
	// Cross-midnight bandwidth schedule.
	if err := st.UpdateAccountBwSchedule(a.ID, true, "23:00", "07:00", 10, 150); err != nil {
		t.Fatalf("cross-midnight bw schedule failed: %v", err)
	}
	if err := st.UpdateAccountBwSchedule(a.ID, true, "bad", "07:00", 10, 150); err == nil {
		t.Fatal("expected error for invalid lowStart")
	}
	if err := st.UpdateAccountBwSchedule(a.ID, true, "01:00", "01:00", 10, 150); err == nil {
		t.Fatal("expected error for equal start/end")
	}
	if err := st.UpdateAccountBwSchedule(a.ID, true, "01:00", "07:00", 0, 150); err == nil {
		t.Fatal("expected error for lowMbps=0 when enabled")
	}
	if err := st.SetAccountBwScheduleActive(a.ID, false); err != nil {
		t.Fatal(err)
	}

	finalAcc, err := st.Account(a.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if finalAcc.PublicIPv6 != "2408:4000::99" || finalAcc.InternetChargeType != "PayByBandwidth" ||
		finalAcc.TrafficResetDay != 20 || !finalAcc.BwScheduleEnabled ||
		finalAcc.BwScheduleLowStart != "23:00" || finalAcc.BwScheduleLowEnd != "07:00" ||
		finalAcc.BwScheduleLowMbps != 10 || finalAcc.BwScheduleNormalMbps != 150 || finalAcc.BwScheduleActive {
		t.Fatalf("unexpected final account state: %+v", finalAcc)
	}

	// Disabling schedule allows empty window / zero Mbps.
	if err := st.UpdateAccountBwSchedule(a.ID, false, "", "", 0, 0); err != nil {
		t.Fatalf("disable bw schedule failed: %v", err)
	}
}

func TestV4DNSRecordTypeAndIPv6CRUD(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// Default empty RecordType becomes "A".
	r1, err := st.SaveDNSRecord(app.DNSRecord{Record: "a.example.com", TTL: 120})
	if err != nil {
		t.Fatal(err)
	}
	if r1.RecordType != "A" || r1.LastIPv6 != "" {
		t.Fatalf("unexpected default dns record: %+v", r1)
	}

	// Invalid recordType rejected.
	if _, err := st.SaveDNSRecord(app.DNSRecord{Record: "bad.example.com", RecordType: "CNAME"}); err == nil {
		t.Fatal("expected error for invalid recordType CNAME")
	}

	// Save BOTH with lowercase normalization.
	r2, err := st.SaveDNSRecord(app.DNSRecord{
		Record:     "dual.example.com",
		RecordType: "both",
		LastIPv6:   "2408:4000::a",
		TTL:        60,
	})
	if err != nil {
		t.Fatal(err)
	}
	if r2.RecordType != "BOTH" || r2.LastIPv6 != "2408:4000::a" {
		t.Fatalf("unexpected BOTH dns record: %+v", r2)
	}

	// UpdateDual updates both IPv4 & IPv6; regular UpdateDNSRecordSync preserves LastIPv6.
	if err := st.UpdateDNSRecordSyncDual(r2.ID, "203.0.113.5", "2408:4000::b", "ok", "", 1700000100, true); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetDNSRecord(r2.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.LastIP != "203.0.113.5" || got.LastIPv6 != "2408:4000::b" || got.LastStatus != "ok" {
		t.Fatalf("UpdateDNSRecordSyncDual mismatch: %+v", got)
	}

	if err := st.UpdateDNSRecordSync(r2.ID, "203.0.113.6", "ok", "", 1700000200, true); err != nil {
		t.Fatal(err)
	}
	got, _ = st.GetDNSRecord(r2.ID)
	if got.LastIP != "203.0.113.6" || got.LastIPv6 != "2408:4000::b" {
		t.Fatalf("UpdateDNSRecordSync should preserve LastIPv6: %+v", got)
	}

	// Updating RecordType to AAAA preserves LastIP & LastIPv6.
	got.RecordType = "AAAA"
	updated, err := st.SaveDNSRecord(*got)
	if err != nil {
		t.Fatal(err)
	}
	if updated.RecordType != "AAAA" || updated.LastIP != "203.0.113.6" || updated.LastIPv6 != "2408:4000::b" {
		t.Fatalf("SaveDNSRecord update mismatch: %+v", updated)
	}
}

func TestV4SWASStockWatchCDTCacheCRUDAndGroupCleanup(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// --- SWAS CRUD ---
	if err := st.UpsertSWASInstance(app.SWASInstance{
		GroupKey:           "grp-a",
		AccountRemark:      "HK Account",
		SiteType:           "international",
		RegionID:           "cn-hongkong",
		InstanceID:         "swas-hk-1",
		InstanceName:       "light-1",
		Status:             "Running",
		PublicIP:           "198.51.100.1",
		InnerIP:            "10.0.0.1",
		PlanID:             "swas.s2.c2m1s40b30t1",
		ChargeType:         "PrePaid",
		ExpiredTime:        "2027-01-01T00:00:00Z",
		CPU:                2,
		MemoryGB:           1.0,
		DiskGB:             40,
		BandwidthMbps:      30,
		TrafficUsedGB:      120.5,
		TrafficTotalGB:     1024,
		TrafficRemainingGB: 903.5,
		TrafficOverflowGB:  0,
		LastSyncAt:         1700000100,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertSWASInstance(app.SWASInstance{
		GroupKey:   "grp-a",
		RegionID:   "cn-hongkong",
		InstanceID: "swas-hk-2",
		Status:     "Stopped",
		LastSyncAt: 1700000100,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertSWASInstance(app.SWASInstance{
		GroupKey:   "grp-b",
		RegionID:   "ap-southeast-1",
		InstanceID: "swas-sg-1",
		Status:     "Running",
		LastSyncAt: 1700000100,
	}); err != nil {
		t.Fatal(err)
	}

	swasList, err := st.ListSWASInstances()
	if err != nil || len(swasList) != 3 {
		t.Fatalf("ListSWASInstances len=%d err=%v", len(swasList), err)
	}
	var hk1ID int64
	for _, item := range swasList {
		if item.InstanceID == "swas-hk-1" {
			hk1ID = item.ID
		}
	}
	if hk1ID == 0 {
		t.Fatal("swas-hk-1 not found")
	}

	// Update guard & auto-stop timestamp.
	if err := st.UpdateSWASGuard(hk1ID, 120, true); err == nil {
		t.Fatal("expected error for threshold > 100")
	}
	if err := st.UpdateSWASGuard(hk1ID, 92.5, true); err != nil {
		t.Fatal(err)
	}
	if err := st.SetSWASAutoStopped(hk1ID, 1700000500); err != nil {
		t.Fatal(err)
	}

	// Re-upserting cloud sync data MUST preserve guard settings & auto_stopped_at!
	if err := st.UpsertSWASInstance(app.SWASInstance{
		GroupKey:           "grp-a",
		AccountRemark:      "HK Account",
		SiteType:           "international",
		RegionID:           "cn-hongkong",
		InstanceID:         "swas-hk-1",
		InstanceName:       "light-1-renamed",
		Status:             "Stopped",
		TrafficUsedGB:      960.0,
		TrafficTotalGB:     1024,
		TrafficRemainingGB: 64.0,
		LastSyncAt:         1700000900,
	}); err != nil {
		t.Fatal(err)
	}
	hk1, err := st.GetSWASInstance(hk1ID)
	if err != nil || hk1 == nil {
		t.Fatalf("GetSWASInstance: %+v err=%v", hk1, err)
	}
	if hk1.InstanceName != "light-1-renamed" || hk1.TrafficUsedGB != 960.0 ||
		hk1.ThresholdPercent != 92.5 || !hk1.AutoStopEnabled || hk1.AutoStoppedAt != 1700000500 {
		t.Fatalf("UpsertSWASInstance conflict did not preserve guard fields: %+v", hk1)
	}
	missingSWAS, err := st.GetSWASInstance(999999)
	if err != nil || missingSWAS != nil {
		t.Fatalf("expected nil,nil for missing SWAS instance, got %+v err=%v", missingSWAS, err)
	}

	// DeleteSWASInstancesNotIn removes swas-hk-2 only in (grp-a, cn-hongkong).
	if err := st.DeleteSWASInstancesNotIn("grp-a", "cn-hongkong", []string{"swas-hk-1"}); err != nil {
		t.Fatal(err)
	}
	swasList, _ = st.ListSWASInstances()
	if len(swasList) != 2 {
		t.Fatalf("expected 2 SWAS instances after prune, got %d", len(swasList))
	}

	// --- StockWatch CRUD ---
	w1ID, err := st.SaveStockWatch(app.StockWatchRule{
		GroupKey:        "grp-a",
		SiteType:        "international",
		RegionID:        "cn-hongkong",
		ZoneID:          "cn-hongkong-b",
		InstanceType:    "ecs.e-c1m1.large",
		SpotStrategy:    "SpotWithPriceLimit",
		MaxHourlyPrice:  0.05,
		Currency:        "USD",
		AlertOnStock:    true,
		Enabled:         true,
		CooldownMinutes: 30,
	})
	if err != nil || w1ID <= 0 {
		t.Fatalf("SaveStockWatch w1: id=%d err=%v", w1ID, err)
	}
	w2ID, err := st.SaveStockWatch(app.StockWatchRule{
		GroupKey:     "grp-b",
		RegionID:     "ap-southeast-1",
		InstanceType: "ecs.t6-c1m1.large",
		Enabled:      true,
	})
	if err != nil || w2ID <= 0 {
		t.Fatalf("SaveStockWatch w2: id=%d err=%v", w2ID, err)
	}

	// UpdateStockWatchResult sets alertedAt when >0, preserves it when ==0.
	if err := st.UpdateStockWatchResult(w1ID, "WithStock", 0.032, 1700001000, 1700001000); err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateStockWatchResult(w1ID, "WithStock", 0.035, 1700001300, 0); err != nil {
		t.Fatal(err)
	}
	w1, err := st.GetStockWatch(w1ID)
	if err != nil || w1 == nil {
		t.Fatalf("GetStockWatch: %+v err=%v", w1, err)
	}
	if w1.LastStatus != "WithStock" || w1.LastPrice != 0.035 || w1.LastCheckedAt != 1700001300 || w1.LastAlertAt != 1700001000 {
		t.Fatalf("UpdateStockWatchResult mismatch: %+v", w1)
	}

	// Updating rule config via SaveStockWatch preserves runtime status/alert timestamps.
	w1.MaxHourlyPrice = 0.08
	w1.CooldownMinutes = 15
	if _, err := st.SaveStockWatch(*w1); err != nil {
		t.Fatal(err)
	}
	w1Updated, _ := st.GetStockWatch(w1ID)
	if w1Updated.MaxHourlyPrice != 0.08 || w1Updated.CooldownMinutes != 15 || w1Updated.LastAlertAt != 1700001000 {
		t.Fatalf("SaveStockWatch update mismatch: %+v", w1Updated)
	}
	missingWatch, err := st.GetStockWatch(999999)
	if err != nil || missingWatch != nil {
		t.Fatalf("expected nil,nil for missing stock watch, got %+v err=%v", missingWatch, err)
	}

	// --- CDTStatusCache CRUD ---
	if err := st.SaveCDTStatusCache(app.CDTStatusCache{
		OwnerKey:           "owner-1",
		Enabled:            true,
		CrossBorderEnabled: true,
		RegionsJSON:        `["cn-hongkong","ap-southeast-1"]`,
		CheckedAt:          1700002000,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveCDTStatusCache(app.CDTStatusCache{
		OwnerKey:           "owner-2",
		Enabled:            false,
		CrossBorderEnabled: false,
		CheckedAt:          1700002100,
	}); err != nil {
		t.Fatal(err)
	}
	c1, err := st.GetCDTStatusCache("owner-1")
	if err != nil || c1 == nil || !c1.Enabled || !c1.CrossBorderEnabled || c1.RegionsJSON != `["cn-hongkong","ap-southeast-1"]` {
		t.Fatalf("GetCDTStatusCache owner-1: %+v err=%v", c1, err)
	}
	c2, err := st.GetCDTStatusCache("owner-2")
	if err != nil || c2 == nil || c2.Enabled || c2.RegionsJSON != "[]" {
		t.Fatalf("GetCDTStatusCache owner-2: %+v err=%v", c2, err)
	}
	allCDT, err := st.ListCDTStatusCache()
	if err != nil || len(allCDT) != 2 {
		t.Fatalf("ListCDTStatusCache len=%d err=%v", len(allCDT), err)
	}
	missingCDT, err := st.GetCDTStatusCache("owner-missing")
	if err != nil || missingCDT != nil {
		t.Fatalf("expected nil,nil for missing CDT cache, got %+v err=%v", missingCDT, err)
	}

	// --- Group Cleanup via RemoveAccountsOutsideGroups ---
	if _, err := st.RemoveAccountsOutsideGroups([]app.AccountGroup{
		{GroupKey: "grp-a", AccessKeyID: "ak-a", RegionID: "cn-hongkong"},
	}); err != nil {
		t.Fatal(err)
	}
	swasAfter, _ := st.ListSWASInstances()
	if len(swasAfter) != 1 || swasAfter[0].GroupKey != "grp-a" {
		t.Fatalf("RemoveAccountsOutsideGroups did not clean grp-b SWAS: %+v", swasAfter)
	}
	watchesAfter, _ := st.ListStockWatches()
	if len(watchesAfter) != 1 || watchesAfter[0].GroupKey != "grp-a" {
		t.Fatalf("RemoveAccountsOutsideGroups did not clean grp-b stock_watches: %+v", watchesAfter)
	}

	// --- Explicit DeleteGroupData ---
	if err := st.DeleteGroupData("grp-a"); err != nil {
		t.Fatal(err)
	}
	swasEmpty, _ := st.ListSWASInstances()
	watchesEmpty, _ := st.ListStockWatches()
	if len(swasEmpty) != 0 || len(watchesEmpty) != 0 {
		t.Fatalf("DeleteGroupData left rows: swas=%d watches=%d", len(swasEmpty), len(watchesEmpty))
	}

	// DeleteStockWatch + DeleteSWASByGroupKey smoke test.
	w3ID, _ := st.SaveStockWatch(app.StockWatchRule{GroupKey: "grp-z", RegionID: "cn-beijing", InstanceType: "ecs.e-c1m1.large"})
	if err := st.DeleteStockWatch(w3ID); err != nil {
		t.Fatal(err)
	}
	if w3, _ := st.GetStockWatch(w3ID); w3 != nil {
		t.Fatal("DeleteStockWatch did not delete row")
	}
	_ = st.UpsertSWASInstance(app.SWASInstance{GroupKey: "grp-z", RegionID: "cn-beijing", InstanceID: "swas-bj-1"})
	if err := st.DeleteSWASByGroupKey("grp-z"); err != nil {
		t.Fatal(err)
	}
	if list, _ := st.ListSWASInstances(); len(list) != 0 {
		t.Fatal("DeleteSWASByGroupKey did not delete row")
	}
}

func TestV4BackupAndRestoreParity(t *testing.T) {
	tables := BackupTables()
	for _, want := range []string{"swas_instances", "stock_watches", "cdt_status_cache"} {
		if !slices.Contains(tables, want) {
			t.Fatalf("BackupTables() missing %q: %v", want, tables)
		}
	}

	srcDir := t.TempDir()
	src, err := Open(srcDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := src.SetAdminPassword("backup-v4-pass"); err != nil {
		t.Fatal(err)
	}
	if err := src.SaveGroups([]app.AccountGroup{{
		GroupKey:        "grp-v4",
		AccessKeyID:     "LTAI-V4-BK",
		AccessKeySecret: "v4-secret-value",
		RegionID:        "cn-hongkong",
		MaxTraffic:      200,
	}}); err != nil {
		t.Fatal(err)
	}
	_, cycle18 := app.CycleStartForResetDay(time.Now(), 18)
	if err := src.UpsertAccount(app.Account{
		AccessKeyID:          "LTAI-V4-BK",
		AccessKeySecret:      "v4-secret-value",
		RegionID:             "cn-hongkong",
		GroupKey:             "grp-v4",
		InstanceID:           "i-v4-bk",
		InstanceStatus:       "Running",
		TrafficBillingMonth:  cycle18,
		PublicIP:             "203.0.113.55",
		PublicIPv6:           "2408:4000::55",
		InternetChargeType:   "PayByTraffic",
		TrafficResetDay:      18,
		BwScheduleEnabled:    true,
		BwScheduleLowStart:   "02:00",
		BwScheduleLowEnd:     "08:00",
		BwScheduleLowMbps:    10,
		BwScheduleNormalMbps: 100,
		BwScheduleActive:     true,
	}); err != nil {
		t.Fatal(err)
	}
	rec, err := src.SaveDNSRecord(app.DNSRecord{
		Record:     "v6.example.com",
		RecordType: "BOTH",
		LastIPv6:   "2408:4000::55",
		TTL:        120,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := src.UpdateDNSRecordSyncDual(rec.ID, "203.0.113.55", "2408:4000::55", "ok", "", 1700003000, true); err != nil {
		t.Fatal(err)
	}
	if err := src.UpsertSWASInstance(app.SWASInstance{
		GroupKey:           "grp-v4",
		AccountRemark:      "HK",
		SiteType:           "international",
		RegionID:           "cn-hongkong",
		InstanceID:         "swas-bk-1",
		InstanceName:       "hk-swas",
		Status:             "Running",
		PublicIP:           "198.51.100.88",
		CPU:                2,
		MemoryGB:           2,
		DiskGB:             60,
		BandwidthMbps:      30,
		TrafficUsedGB:      300,
		TrafficTotalGB:     1024,
		TrafficRemainingGB: 724,
		ThresholdPercent:   90,
		AutoStopEnabled:    true,
		AutoStoppedAt:      1700003100,
		LastSyncAt:         1700003200,
	}); err != nil {
		t.Fatal(err)
	}
	watchID, err := src.SaveStockWatch(app.StockWatchRule{
		GroupKey:        "grp-v4",
		SiteType:        "international",
		RegionID:        "cn-hongkong",
		ZoneID:          "cn-hongkong-c",
		InstanceType:    "ecs.e-c1m2.large",
		SpotStrategy:    "SpotAsPriceGo",
		MaxHourlyPrice:  0.04,
		Currency:        "USD",
		AlertOnStock:    true,
		Enabled:         true,
		CooldownMinutes: 45,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := src.UpdateStockWatchResult(watchID, "WithStock", 0.025, 1700003300, 1700003300); err != nil {
		t.Fatal(err)
	}
	if err := src.SaveCDTStatusCache(app.CDTStatusCache{
		OwnerKey:           "owner-bk",
		Enabled:            true,
		CrossBorderEnabled: true,
		RegionsJSON:        `["cn-hongkong"]`,
		CheckedAt:          1700003400,
	}); err != nil {
		t.Fatal(err)
	}

	snapPath := filepath.Join(t.TempDir(), "v4-snap.sqlite")
	if err := src.Snapshot(snapPath); err != nil {
		t.Fatal(err)
	}
	srcKey := src.EncryptionKey()
	src.Close()

	// Restore onto a brand-new machine with a different local encryption key.
	dstDir := t.TempDir()
	dst, err := Open(dstDir)
	if err != nil {
		t.Fatal(err)
	}
	preview, err := dst.InspectSnapshot(snapPath, srcKey)
	if err != nil || !preview.Valid {
		t.Fatalf("InspectSnapshot: %+v err=%v", preview, err)
	}
	if preview.BackupCounts["swasInstances"] != 1 || preview.BackupCounts["stockWatches"] != 1 {
		t.Fatalf("unexpected v4 preview counts: %+v", preview.BackupCounts)
	}
	if err := dst.RestoreSnapshot(snapPath, srcKey); err != nil {
		t.Fatalf("RestoreSnapshot: %v", err)
	}
	dst.Close()

	// Reopen to verify durability across restart + re-encryption.
	reopened, err := Open(dstDir)
	if err != nil {
		t.Fatalf("reopen after restore: %v", err)
	}
	defer reopened.Close()

	accs, err := reopened.LoadAccounts(false)
	if err != nil || len(accs) != 1 {
		t.Fatalf("restored accounts: %+v err=%v", accs, err)
	}
	a := accs[0]
	if a.AccessKeySecret != "v4-secret-value" || a.PublicIPv6 != "2408:4000::55" ||
		a.InternetChargeType != "PayByTraffic" || a.TrafficResetDay != 18 ||
		!a.BwScheduleEnabled || a.BwScheduleLowStart != "02:00" || a.BwScheduleLowEnd != "08:00" ||
		a.BwScheduleLowMbps != 10 || a.BwScheduleNormalMbps != 100 || !a.BwScheduleActive {
		t.Fatalf("restored account v4 fields mismatch: %+v", a)
	}

	dnsList, err := reopened.ListDNSRecords()
	if err != nil || len(dnsList) != 1 {
		t.Fatalf("restored dns records: %+v err=%v", dnsList, err)
	}
	if dnsList[0].RecordType != "BOTH" || dnsList[0].LastIP != "203.0.113.55" || dnsList[0].LastIPv6 != "2408:4000::55" {
		t.Fatalf("restored dns record mismatch: %+v", dnsList[0])
	}

	swasList, err := reopened.ListSWASInstances()
	if err != nil || len(swasList) != 1 {
		t.Fatalf("restored swas instances: %+v err=%v", swasList, err)
	}
	if swasList[0].InstanceID != "swas-bk-1" || swasList[0].ThresholdPercent != 90 || !swasList[0].AutoStopEnabled || swasList[0].AutoStoppedAt != 1700003100 {
		t.Fatalf("restored swas mismatch: %+v", swasList[0])
	}

	watches, err := reopened.ListStockWatches()
	if err != nil || len(watches) != 1 {
		t.Fatalf("restored stock watches: %+v err=%v", watches, err)
	}
	if watches[0].InstanceType != "ecs.e-c1m2.large" || watches[0].LastStatus != "WithStock" || watches[0].LastPrice != 0.025 || watches[0].LastAlertAt != 1700003300 {
		t.Fatalf("restored stock watch mismatch: %+v", watches[0])
	}

	cdt, err := reopened.GetCDTStatusCache("owner-bk")
	if err != nil || cdt == nil || !cdt.Enabled || !cdt.CrossBorderEnabled || cdt.RegionsJSON != `["cn-hongkong"]` || cdt.CheckedAt != 1700003400 {
		t.Fatalf("restored CDT status cache mismatch: %+v err=%v", cdt, err)
	}
}

func TestV4RestoreFromLegacyPreV4Snapshot(t *testing.T) {
	// Build a valid pre-v4 snapshot lacking swas_instances, stock_watches, and cdt_status_cache.
	src, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := src.SetAdminPassword("legacy-snap-pass"); err != nil {
		t.Fatal(err)
	}
	if err := src.UpsertAccount(app.Account{
		AccessKeyID:     "LTAI-LEG",
		AccessKeySecret: "leg-sec",
		RegionID:        "cn-hongkong",
		GroupKey:        "grp-leg",
		InstanceID:      "i-leg-1",
		InstanceStatus:  "Running",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := src.SaveDNSRecord(app.DNSRecord{Record: "leg.example.com", TTL: 120}); err != nil {
		t.Fatal(err)
	}
	for _, tbl := range []string{"swas_instances", "stock_watches", "cdt_status_cache"} {
		if _, err := src.DB.Exec(`DROP TABLE ` + tbl); err != nil {
			t.Fatal(err)
		}
	}
	legacySnap := filepath.Join(t.TempDir(), "legacy-pre-v4.sqlite")
	if err := src.Snapshot(legacySnap); err != nil {
		t.Fatal(err)
	}
	srcKey := src.EncryptionKey()
	src.Close()

	// Destination v4 store already has v4 rows that must be cleared when restoring the older backup.
	dst, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dst.Close()
	_ = dst.UpsertSWASInstance(app.SWASInstance{GroupKey: "stale", RegionID: "cn-hongkong", InstanceID: "swas-stale"})
	_, _ = dst.SaveStockWatch(app.StockWatchRule{GroupKey: "stale", RegionID: "cn-hongkong", InstanceType: "ecs.e-c1m1.large"})
	_ = dst.SaveCDTStatusCache(app.CDTStatusCache{OwnerKey: "stale-owner", Enabled: true})

	if err := dst.RestoreSnapshot(legacySnap, srcKey); err != nil {
		t.Fatalf("RestoreSnapshot from pre-v4 backup failed: %v", err)
	}
	accs, err := dst.LoadAccounts(false)
	if err != nil || len(accs) != 1 || accs[0].InstanceID != "i-leg-1" || accs[0].TrafficResetDay != 1 {
		t.Fatalf("unexpected restored legacy accounts: %+v err=%v", accs, err)
	}
	if list, _ := dst.ListSWASInstances(); len(list) != 0 {
		t.Fatalf("expected stale swas_instances cleared, got %+v", list)
	}
	if list, _ := dst.ListStockWatches(); len(list) != 0 {
		t.Fatalf("expected stale stock_watches cleared, got %+v", list)
	}
	if list, _ := dst.ListCDTStatusCache(); len(list) != 0 {
		t.Fatalf("expected stale cdt_status_cache cleared, got %+v", list)
	}
}

func TestTrack5AStoreRegressions(t *testing.T) {
	// 1. app.BillingCycleKey & app.ValidBillingCycleKey
	tBefore := time.Date(2026, 7, 10, 12, 0, 0, 0, app.BeijingLocation)
	tAfter := time.Date(2026, 7, 20, 12, 0, 0, 0, app.BeijingLocation)
	if got := app.BillingCycleKey(tBefore, 1); got != "2026-07" {
		t.Fatalf("BillingCycleKey(resetDay=1) = %q, want 2026-07", got)
	}
	if got := app.BillingCycleKey(tBefore, 15); got != "2026-06-15" {
		t.Fatalf("BillingCycleKey(before 15) = %q, want 2026-06-15", got)
	}
	if got := app.BillingCycleKey(tAfter, 15); got != "2026-07-15" {
		t.Fatalf("BillingCycleKey(after 15) = %q, want 2026-07-15", got)
	}
	for _, valid := range []string{"2026-01", "2026-12", "2026-07-15", "2024-02-29"} {
		if !app.ValidBillingCycleKey(valid) {
			t.Fatalf("ValidBillingCycleKey(%q) = false, want true", valid)
		}
	}
	for _, invalid := range []string{"", "2026", "2026-00", "2026-13", "2026-02-29", "2026-07-32", "2026/07", "abcd-ef", "2026-07-15x"} {
		if app.ValidBillingCycleKey(invalid) {
			t.Fatalf("ValidBillingCycleKey(%q) = true, want false", invalid)
		}
	}

	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// 2. Custom resetDay=15 probe cycle persistence across RecordProbeReport, ResetMonthlyTraffic, CalibrateProbe, ProbePool.
	now := time.Now()
	cycle15 := app.BillingCycleKey(now, 15)
	if err := st.UpsertAccount(app.Account{
		AccessKeyID:         "AK-RST15",
		AccessKeySecret:     "SK-RST15",
		RegionID:            "cn-hongkong",
		GroupKey:            "grp-rst15",
		InstanceID:          "i-rst15",
		MaxTraffic:          200,
		TrafficUsed:         30,
		TrafficBillingMonth: cycle15,
		TrafficResetDay:     15,
		InstanceStatus:      "Running",
		CloudPresence:       "present",
	}); err != nil {
		t.Fatal(err)
	}
	accs, _ := st.LoadAccounts(false)
	acc := accs[0]
	if _, err := st.EnsureProbeWithMode(acc.ID, acc.InstanceID, false, "eip"); err != nil {
		t.Fatal(err)
	}
	p, err := st.RecordProbeReport(acc.ID, cycle15, "eth0", "node15", "procfs", 40*(1<<30), 10*(1<<30), 1e6, now)
	if err != nil {
		t.Fatalf("RecordProbeReport custom cycle failed: %v", err)
	}
	if p.BillingMonth != cycle15 || p.EffectiveGB != 40 {
		t.Fatalf("unexpected probe after report: %+v", p)
	}
	if err := st.ResetMonthlyTraffic(); err != nil {
		t.Fatalf("ResetMonthlyTraffic failed: %v", err)
	}
	afterReset, _ := st.GetProbeByAccount(acc.ID)
	if afterReset == nil || afterReset.BillingMonth != cycle15 || afterReset.EffectiveGB != 40 {
		t.Fatalf("ResetMonthlyTraffic wiped custom resetDay probe: %+v", afterReset)
	}
	if err := st.CalibrateProbe(acc.ID, cycle15, 55*(1<<30)); err != nil {
		t.Fatalf("CalibrateProbe custom cycle failed: %v", err)
	}
	afterCal, _ := st.GetProbeByAccount(acc.ID)
	if afterCal == nil || afterCal.EffectiveGB != 55 {
		t.Fatalf("CalibrateProbe did not raise custom resetDay probe to 55 GB: %+v", afterCal)
	}
	poolGB, _, err := st.ProbePool(acc)
	if err != nil || poolGB != 55 {
		t.Fatalf("ProbePool custom resetDay = (%v, %v), want 55", poolGB, err)
	}

	// 3. Bug #9: Disabling bwScheduleEnabled clears bw_schedule_active=0.
	if err := st.UpdateAccountBwSchedule(acc.ID, true, "01:00", "07:00", 5, 100); err != nil {
		t.Fatal(err)
	}
	if err := st.SetAccountBwScheduleActive(acc.ID, true); err != nil {
		t.Fatal(err)
	}
	loadedOn, _ := st.Account(acc.ID, false)
	if !loadedOn.BwScheduleEnabled || !loadedOn.BwScheduleActive {
		t.Fatalf("expected bw schedule enabled & active: %+v", loadedOn)
	}
	if err := st.UpdateAccountBwSchedule(acc.ID, false, "01:00", "07:00", 5, 100); err != nil {
		t.Fatal(err)
	}
	loadedOff, _ := st.Account(acc.ID, false)
	if loadedOff.BwScheduleEnabled || loadedOff.BwScheduleActive {
		t.Fatalf("disabling bwScheduleEnabled must clear bw_schedule_active=0, got enabled=%v active=%v", loadedOff.BwScheduleEnabled, loadedOff.BwScheduleActive)
	}

	// 4. Bug #10: UpsertSWASInstance defaults ThresholdPercent to 95 when <= 0 on fresh insert.
	if err := st.UpsertSWASInstance(app.SWASInstance{
		GroupKey:   "grp-rst15",
		RegionID:   "cn-hongkong",
		InstanceID: "swas-default-95",
		Status:     "Running",
	}); err != nil {
		t.Fatal(err)
	}
	swasList, err := st.ListSWASInstances()
	if err != nil || len(swasList) != 1 || swasList[0].ThresholdPercent != 95 {
		t.Fatalf("expected fresh SWAS ThresholdPercent=95, got %+v err=%v", swasList, err)
	}

	// 5. Bug #12: CDTStatusCache persists CrossBorderKnown=true when CrossBorderEnabled=false.
	if err := st.SaveCDTStatusCache(app.CDTStatusCache{
		OwnerKey:           "owner-cb-known-false",
		Enabled:            true,
		CrossBorderEnabled: false,
		CrossBorderKnown:   true,
		RegionsJSON:        "[]",
		CheckedAt:          1700009999,
	}); err != nil {
		t.Fatal(err)
	}
	gotCDT, err := st.GetCDTStatusCache("owner-cb-known-false")
	if err != nil || gotCDT == nil || !gotCDT.Enabled || gotCDT.CrossBorderEnabled || !gotCDT.CrossBorderKnown {
		t.Fatalf("GetCDTStatusCache lost CrossBorderKnown: %+v err=%v", gotCDT, err)
	}
	listCDT, err := st.ListCDTStatusCache()
	if err != nil || len(listCDT) != 1 || !listCDT[0].CrossBorderKnown || listCDT[0].CrossBorderEnabled {
		t.Fatalf("ListCDTStatusCache lost CrossBorderKnown: %+v err=%v", listCDT, err)
	}
}
