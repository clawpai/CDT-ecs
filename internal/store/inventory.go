package store

import (
	"fmt"
	"strconv"
)

// PurgeCloudMissing atomically protects every duplicate and its unfinished
// release work. Hidden rows remain available to the release worker, including
// expired leases and failed jobs awaiting an explicit retry.
func (s *Store) PurgeCloudMissing(identity, region, instance string) (bool, error) {
	if identity == "" || region == "" || instance == "" {
		return false, fmt.Errorf("实例清理身份不完整")
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	rows, err := tx.Query(`SELECT id, COALESCE(instance_status,'') FROM accounts WHERE access_key_id=? AND region_id=? AND instance_id=?`, identity, region, instance)
	if err != nil {
		return false, err
	}
	type accountRow struct {
		id     int64
		status string
	}
	var matched []accountRow
	for rows.Next() {
		var row accountRow
		if err = rows.Scan(&row.id, &row.status); err != nil {
			rows.Close()
			return false, err
		}
		matched = append(matched, row)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return false, err
	}
	if len(matched) == 0 {
		return false, tx.Commit()
	}
	protected := false
	for _, row := range matched {
		var count int
		// Active delete_instance jobs always protect cloud-missing rows.
		// Terminal 'failed' jobs do NOT block purging ReleaseFailed rows so
		// cleanupMissingReleaseFailed can reclaim gone instances, while rows
		// still in 'Releasing' retain failed-job protection awaiting retry.
		query := `SELECT COUNT(*) FROM jobs WHERE kind='delete_instance' AND entity_key=? AND status IN ('queued','retry','running')`
		if row.status == "Releasing" {
			query = `SELECT COUNT(*) FROM jobs WHERE kind='delete_instance' AND entity_key=? AND status<>'done'`
		}
		if err = tx.QueryRow(query, strconv.FormatInt(row.id, 10)).Scan(&count); err != nil {
			return false, err
		}
		if count > 0 {
			protected = true
		}
	}
	if protected {
		// Do not overwrite Releasing/ReleaseFailed: retries must retain their state.
		_, err = tx.Exec(`UPDATE accounts SET cloud_presence='missing',protection_suspended=1,protection_suspend_reason='instance_missing' WHERE access_key_id=? AND region_id=? AND instance_id=?`, identity, region, instance)
		if err != nil {
			return false, err
		}
		return false, tx.Commit()
	}
	for _, row := range matched {
		id := row.id
		if err = archive(tx, id, true); err != nil {
			return false, err
		}
		var spotRebuildCount int
		_ = tx.QueryRow(`SELECT COUNT(*) FROM accounts a WHERE a.id=? AND a.auto_start_blocked=0 AND a.schedule_blocked_by_traffic=0 AND COALESCE(a.instance_status,'') NOT IN ('Releasing','ReleaseFailed') AND EXISTS(SELECT 1 FROM spot_templates t WHERE t.enabled=1 AND t.group_key=a.group_key AND (t.instance_id=a.instance_id OR t.account_id=a.id OR t.instance_id=''))`, id).Scan(&spotRebuildCount)
		if spotRebuildCount > 0 {
			var eipAlloc string
			var eipManaged int
			if tx.QueryRow(`SELECT COALESCE(eip_allocation_id,''), COALESCE(eip_managed,0) FROM accounts WHERE id=?`, id).Scan(&eipAlloc, &eipManaged) == nil && eipAlloc != "" && eipManaged != 0 {
				_, _ = tx.Exec(`INSERT OR REPLACE INTO settings(key,value) VALUES(?,?)`, "spot_eip_managed_"+eipAlloc, "1")
			}
		}
		tables := []string{"traffic_hourly", "traffic_daily", "billing_cache", "instance_traffic_usage", "telegram_action_tokens", "traffic_probes", "rotation_members", "eip_replacements", "sg_temp_rules"}
		if spotRebuildCount == 0 {
			tables = append(tables, "keepalives")
		}
		for _, table := range tables {
			if _, err = tx.Exec(`DELETE FROM `+table+` WHERE account_id=?`, id); err != nil {
				return false, err
			}
		}
		if spotRebuildCount == 0 {
			if _, err = tx.Exec(`UPDATE dns_records SET target_kind='',target_id=0,last_status='unbound' WHERE target_kind='account' AND target_id=?`, id); err != nil {
				return false, err
			}
			if _, err = tx.Exec(`UPDATE rotation_groups SET active_account_id=0 WHERE active_account_id=?`, id); err != nil {
				return false, err
			}
		} else {
			if _, err = tx.Exec(`UPDATE dns_records SET last_status='held',last_error='等待抢占式实例自动重建迁移绑定' WHERE target_kind='account' AND target_id=?`, id); err != nil {
				return false, err
			}
			if _, err = tx.Exec(`UPDATE rotation_groups SET active_account_id=0 WHERE active_account_id=? AND id NOT IN (SELECT rotation_id FROM handoff_members WHERE account_id=?)`, id, id); err != nil {
				return false, err
			}
		}
		if _, err = tx.Exec(`DELETE FROM settings WHERE key IN (?,?,?,?,?,?)`,
			fmt.Sprint("paused_", id),
			fmt.Sprint("throttle_orig_", id),
			fmt.Sprint("dns_verify_pending_", id),
			fmt.Sprint("quiet_window_", id),
			fmt.Sprint("preview_", id),
			fmt.Sprint("probe_notified_", id),
		); err != nil {
			return false, err
		}
		if _, err = tx.Exec(`DELETE FROM jobs WHERE kind IN ('delete_instance','delete_ddns') AND entity_key=?`, strconv.FormatInt(id, 10)); err != nil {
			return false, err
		}
	}
	if _, err = tx.Exec(`DELETE FROM logs WHERE instr(message,?)>0`, instance); err != nil {
		return false, err
	}
	if _, err = tx.Exec(`DELETE FROM ecs_create_tasks WHERE instance_id=?`, instance); err != nil {
		return false, err
	}
	if _, err = tx.Exec(`DELETE FROM accounts WHERE access_key_id=? AND region_id=? AND instance_id=?`, identity, region, instance); err != nil {
		return false, err
	}
	return true, tx.Commit()
}
