package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/clawpai/CDT-ecs/internal/app"
)

// Core durable tables required in every backup (including legacy v1.x archives).
var backupTables = []string{
	"settings",
	"accounts",
	"logs",
	"traffic_hourly",
	"traffic_daily",
	"billing_cache",
	"instance_traffic_usage",
	"passkey_credentials",
}

// Optional newer durable tables included in backups and restored when present.
var optionalBackupTables = []string{
	"history_days", "cost_days", "cdt_live", "traffic_stops", "shared_billing_cache",
	"traffic_probes",
	"spot_templates",
	"rotation_groups",
	"rotation_members",
	"api_keys",
	"keepalives",
	"dns_records",
	"sg_temp_rules",
	"swas_instances",
	"stock_watches",
	"cdt_status_cache",
}

// InspectSnapshot opens an extracted backup SQLite file read-only to verify
// integrity and summarize counts vs the live database without mutating state.
func (s *Store) InspectSnapshot(path string, encryptionKey [32]byte) (*app.BackupPreview, error) {
	if path == "" {
		return nil, fmt.Errorf("snapshot path is empty")
	}
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("snapshot is unavailable: %w", err)
	}
	source, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro")
	if err != nil {
		return nil, fmt.Errorf("open restore snapshot: %w", err)
	}
	source.SetMaxOpenConns(1)
	defer source.Close()
	var integrity string
	if err := source.QueryRow(`PRAGMA integrity_check`).Scan(&integrity); err != nil || integrity != "ok" {
		if err == nil {
			err = fmt.Errorf("integrity check returned %q", integrity)
		}
		return nil, fmt.Errorf("invalid restore snapshot: %w", err)
	}
	for _, table := range backupTables {
		var count int
		if err := source.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&count); err != nil || count != 1 {
			return nil, fmt.Errorf("备份文件缺少核心表 %s", table)
		}
	}

	countTable := func(db *sql.DB, table, where string) int {
		var exists int
		if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&exists); err != nil || exists != 1 {
			return 0
		}
		q := `SELECT COUNT(*) FROM ` + table
		if where != "" {
			q += ` WHERE ` + where
		}
		var n int
		_ = db.QueryRow(q).Scan(&n)
		return n
	}
	countGroups := func(db *sql.DB) int {
		var raw string
		if err := db.QueryRow(`SELECT value FROM settings WHERE key='account_groups'`).Scan(&raw); err != nil || strings.TrimSpace(raw) == "" {
			return 0
		}
		var groups []map[string]any
		if json.Unmarshal([]byte(raw), &groups) == nil {
			return len(groups)
		}
		return 0
	}

	backupCounts := map[string]int{
		"accountGroups":  countGroups(source),
		"accounts":       countTable(source, "accounts", "is_deleted=0"),
		"rotationGroups": countTable(source, "rotation_groups", ""),
		"dnsRecords":     countTable(source, "dns_records", ""),
		"trafficProbes":  countTable(source, "traffic_probes", ""),
		"spotTemplates":  countTable(source, "spot_templates", ""),
		"keepalives":     countTable(source, "keepalives", "enabled=1"),
		"apiKeys":        countTable(source, "api_keys", "revoked_at=0"),
		"passkeys":       countTable(source, "passkey_credentials", ""),
		"swasInstances":  countTable(source, "swas_instances", ""),
		"stockWatches":   countTable(source, "stock_watches", ""),
		"logs":           countTable(source, "logs", ""),
	}
	currentCounts := map[string]int{
		"accountGroups":  countGroups(s.DB),
		"accounts":       countTable(s.DB, "accounts", "is_deleted=0"),
		"rotationGroups": countTable(s.DB, "rotation_groups", ""),
		"dnsRecords":     countTable(s.DB, "dns_records", ""),
		"trafficProbes":  countTable(s.DB, "traffic_probes", ""),
		"spotTemplates":  countTable(s.DB, "spot_templates", ""),
		"keepalives":     countTable(s.DB, "keepalives", "enabled=1"),
		"apiKeys":        countTable(s.DB, "api_keys", "revoked_at=0"),
		"passkeys":       countTable(s.DB, "passkey_credentials", ""),
		"swasInstances":  countTable(s.DB, "swas_instances", ""),
		"stockWatches":   countTable(s.DB, "stock_watches", ""),
		"logs":           countTable(s.DB, "logs", ""),
	}

	warnings := make([]string, 0)
	keyMatches := s.EncryptionKey() == encryptionKey
	if !keyMatches {
		warnings = append(warnings, "该备份来自另一台实例主密钥，恢复时将自动使用本机主密钥安全重加密所有云账号与通知凭据。")
	}
	if currentCounts["accounts"] > 0 && backupCounts["accounts"] == 0 {
		warnings = append(warnings, fmt.Sprintf("注意：当前系统存在 %d 台实例，而该备份文件中实例数为 0，覆盖恢复将清空现有实例列表！", currentCounts["accounts"]))
	}
	if currentCounts["rotationGroups"] > backupCounts["rotationGroups"] {
		warnings = append(warnings, fmt.Sprintf("注意：当前系统有 %d 个编排组，备份中仅有 %d 个，覆盖恢复将丢失多余编排组。", currentCounts["rotationGroups"], backupCounts["rotationGroups"]))
	}
	return &app.BackupPreview{
		Valid:             true,
		KeyMatchesCurrent: keyMatches,
		BackupCounts:      backupCounts,
		CurrentCounts:     currentCounts,
		Warnings:          warnings,
	}, nil
}

// Snapshot creates a consistent SQLite snapshot even while WAL mode is active.
func (s *Store) Snapshot(path string) error {
	if path == "" {
		return fmt.Errorf("snapshot path is empty")
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove old snapshot: %w", err)
	}
	if _, err := s.DB.Exec(`VACUUM INTO ?`, path); err != nil {
		return fmt.Errorf("create database snapshot: %w", err)
	}
	if err := os.Chmod(path, 0600); err != nil {
		return fmt.Errorf("protect database snapshot: %w", err)
	}
	return nil
}

// RestoreSnapshot replaces durable rows in the current database and re-encrypts
// all restored secrets with this installation's on-disk encryption key inside
// the same SQLite transaction, making cross-machine restores restart-safe and
// backward-compatible with older backup schemas.
func (s *Store) RestoreSnapshot(path string, encryptionKey [32]byte) error {
	if path == "" {
		return fmt.Errorf("snapshot path is empty")
	}
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("snapshot is unavailable: %w", err)
	}

	// Lock in canonical order (RotationMu -> ActionMu) to prevent races with
	// rotation/start/stop/billing workers without deadlocking.
	s.RotationMu.Lock()
	defer s.RotationMu.Unlock()
	s.ActionMu.Lock()
	defer s.ActionMu.Unlock()

	source, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro")
	if err != nil {
		return fmt.Errorf("open restore snapshot: %w", err)
	}
	source.SetMaxOpenConns(1)
	defer source.Close()
	var integrity string
	if err := source.QueryRow(`PRAGMA integrity_check`).Scan(&integrity); err != nil || integrity != "ok" {
		if err == nil {
			err = fmt.Errorf("integrity check returned %q", integrity)
		}
		return fmt.Errorf("invalid restore snapshot: %w", err)
	}
	for _, table := range backupTables {
		var count int
		if err := source.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&count); err != nil || count != 1 {
			if err == nil {
				err = fmt.Errorf("table %s is missing", table)
			}
			return fmt.Errorf("unsupported restore snapshot: %w", err)
		}
	}

	sourceTableExists := map[string]bool{}
	for _, table := range append(append([]string(nil), backupTables...), optionalBackupTables...) {
		var count int
		if err := source.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&count); err == nil && count == 1 {
			sourceTableExists[table] = true
		}
	}

	sourceCols := map[string][]string{}
	for table, exists := range sourceTableExists {
		if !exists {
			continue
		}
		cols, err := tableColumnIntersection(source, s.DB, table)
		if err != nil {
			return fmt.Errorf("inspect columns for %s: %w", table, err)
		}
		sourceCols[table] = cols
	}
	_ = source.Close()

	ctx := context.Background()
	conn, err := s.DB.Conn(ctx)
	if err != nil {
		return fmt.Errorf("acquire restore connection: %w", err)
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, `ATTACH DATABASE ? AS restore_source`, path); err != nil {
		return fmt.Errorf("attach restore snapshot: %w", err)
	}
	detached := false
	defer func() {
		if !detached {
			_, _ = conn.ExecContext(ctx, `DETACH DATABASE restore_source`)
		}
	}()

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin restore: %w", err)
	}
	rollback := func(cause error) error {
		_ = tx.Rollback()
		return fmt.Errorf("restore database: %w", cause)
	}

	allDurable := append(append([]string(nil), backupTables...), optionalBackupTables...)
	for _, table := range allDurable {
		if _, err := tx.Exec(`DELETE FROM ` + table); err != nil {
			return rollback(err)
		}
		if !sourceTableExists[table] || len(sourceCols[table]) == 0 {
			continue
		}
		colList := strings.Join(sourceCols[table], ",")
		if table == "accounts" && hasCol(sourceCols[table], "id") && hasCol(sourceCols[table], "group_key") && hasCol(sourceCols[table], "instance_id") {
			srcCols := make([]string, len(sourceCols[table]))
			for i, c := range sourceCols[table] {
				srcCols[i] = "src." + c
			}
			srcColList := strings.Join(srcCols, ",")
			var query string
			if hasCol(sourceCols[table], "is_deleted") {
				query = `INSERT INTO accounts (` + colList + `) SELECT ` + srcColList + ` FROM restore_source.accounts AS src WHERE NOT (COALESCE(src.is_deleted,0)=0 AND COALESCE(src.group_key,'')<>'' AND COALESCE(src.instance_id,'')<>'' AND EXISTS (SELECT 1 FROM restore_source.accounts AS orig WHERE COALESCE(orig.is_deleted,0)=0 AND orig.group_key=src.group_key AND orig.instance_id=src.instance_id AND orig.id<src.id))`
			} else {
				query = `INSERT INTO accounts (` + colList + `) SELECT ` + srcColList + ` FROM restore_source.accounts AS src WHERE NOT (COALESCE(src.group_key,'')<>'' AND COALESCE(src.instance_id,'')<>'' AND EXISTS (SELECT 1 FROM restore_source.accounts AS orig WHERE orig.group_key=src.group_key AND orig.instance_id=src.instance_id AND orig.id<src.id))`
			}
			if _, err := tx.Exec(query); err != nil {
				return rollback(err)
			}
			continue
		}
		if _, err := tx.Exec(`INSERT INTO ` + table + ` (` + colList + `) SELECT ` + colList + ` FROM restore_source.` + table); err != nil {
			return rollback(err)
		}
	}
	// Never revive runtime sessions or in-flight jobs from an old backup.
	for _, table := range []string{"sessions", "login_attempts", "passkey_challenges", "telegram_action_tokens", "jobs", "ecs_create_tasks", "eip_replacements", "telegram_bot_state", "deliveries", "handoff_members"} {
		if _, err := tx.Exec(`DELETE FROM ` + table); err != nil {
			return rollback(err)
		}
	}

	// Atomically re-encrypt all restored secrets from the backup key to this
	// installation's persistent disk encryption key, and immediately seal any
	// legacy plaintext secrets so they are never persisted unencrypted.
	localKey := s.EncryptionKey()
	if localKey != encryptionKey {
		if err := reencryptRestoredSecrets(tx, encryptionKey, localKey); err != nil {
			return rollback(err)
		}
	}
	if err := sealPlaintextRestoredSecrets(tx, localKey); err != nil {
		return rollback(err)
	}

	// Verify restored credentials cannot permanently lock out the administrator.
	var adminPass string
	if err := tx.QueryRow(`SELECT value FROM settings WHERE key='admin_password'`).Scan(&adminPass); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return rollback(err)
	}
	if strings.TrimSpace(adminPass) == "" {
		return rollback(fmt.Errorf("备份中缺少管理员密码配置，已中止恢复以防面板被永久锁定"))
	}
	var passLoginEnabled string
	if err := tx.QueryRow(`SELECT value FROM settings WHERE key='password_login_enabled'`).Scan(&passLoginEnabled); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return rollback(err)
	}
	if !restoredSettingBool(passLoginEnabled, true) {
		var pkCount int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM passkey_credentials`).Scan(&pkCount); err != nil {
			return rollback(err)
		}
		if pkCount == 0 {
			return rollback(fmt.Errorf("备份中已关闭密码登录但未包含任何通行密钥，已中止恢复以防面板被永久锁定"))
		}
	}

	var logoURL string
	if err := tx.QueryRow(`SELECT value FROM settings WHERE key='app_logo_url'`).Scan(&logoURL); err == nil {
		trimmed := strings.TrimSpace(logoURL)
		if trimmed != "" && !isValidRestoredLogoURL(trimmed) {
			if _, err := tx.Exec(`UPDATE settings SET value='' WHERE key='app_logo_url'`); err != nil {
				return rollback(err)
			}
		} else if trimmed != logoURL {
			if _, err := tx.Exec(`UPDATE settings SET value=? WHERE key='app_logo_url'`, trimmed); err != nil {
				return rollback(err)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit restore: %w", err)
	}
	if _, err := conn.ExecContext(ctx, `DETACH DATABASE restore_source`); err != nil {
		return fmt.Errorf("detach restore snapshot: %w", err)
	}
	detached = true
	return nil
}

func hasCol(cols []string, target string) bool {
	for _, c := range cols {
		if c == target {
			return true
		}
	}
	return false
}

func tableColumnIntersection(srcDB, dstDB *sql.DB, table string) ([]string, error) {
	readCols := func(db *sql.DB) ([]string, error) {
		rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var cols []string
		for rows.Next() {
			var cid int
			var name, ctype string
			var notnull, pk int
			var dflt sql.NullString
			if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
				return nil, err
			}
			cols = append(cols, name)
		}
		return cols, rows.Err()
	}
	srcCols, err := readCols(srcDB)
	if err != nil {
		return nil, err
	}
	dstCols, err := readCols(dstDB)
	if err != nil {
		return nil, err
	}
	dstSet := make(map[string]bool, len(dstCols))
	for _, col := range dstCols {
		dstSet[col] = true
	}
	common := make([]string, 0, len(srcCols))
	for _, col := range srcCols {
		if dstSet[col] {
			common = append(common, col)
		}
	}
	return common, nil
}

func reencryptRestoredSecrets(tx *sql.Tx, fromKey, toKey [32]byte) error {
	reencryptValue := func(val string) (string, bool, error) {
		if val == "" || !strings.HasPrefix(val, "ENC1") {
			return val, false, nil
		}
		plain, err := OpenSecretWithKey(val, fromKey)
		if err != nil {
			return "", false, err
		}
		sealed, err := SealWithKey(plain, toKey)
		if err != nil {
			return "", false, err
		}
		return sealed, true, nil
	}

	reencryptColumn := func(table, idCol, secretCol string) error {
		rows, err := tx.Query(`SELECT ` + idCol + `,` + secretCol + ` FROM ` + table + ` WHERE ` + secretCol + ` LIKE 'ENC1%'`)
		if err != nil {
			return err
		}
		type item struct {
			id  any
			val string
		}
		var list []item
		for rows.Next() {
			var id any
			var val string
			if err := rows.Scan(&id, &val); err != nil {
				rows.Close()
				return err
			}
			list = append(list, item{id: id, val: val})
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		for _, it := range list {
			sealed, changed, err := reencryptValue(it.val)
			if err != nil {
				return fmt.Errorf("re-encrypt %s.%s: %w", table, secretCol, err)
			}
			if changed {
				if _, err := tx.Exec(`UPDATE `+table+` SET `+secretCol+`=? WHERE `+idCol+`=?`, sealed, it.id); err != nil {
					return err
				}
			}
		}
		return nil
	}

	if err := reencryptColumn("accounts", "id", "access_key_secret"); err != nil {
		return err
	}
	if err := reencryptColumn("passkey_credentials", "id", "credential_data"); err != nil {
		return err
	}
	if err := reencryptColumn("traffic_probes", "id", "token_encrypted"); err != nil {
		return err
	}
	if err := reencryptColumn("spot_templates", "id", "login_password"); err != nil {
		return err
	}

	// Re-encrypt scalar secret settings.
	if err := reencryptColumn("settings", "key", "value"); err != nil {
		return err
	}

	// Re-encrypt JSON map values inside settings.account_group_secrets.
	var rawGroupSecrets string
	err := tx.QueryRow(`SELECT value FROM settings WHERE key='account_group_secrets'`).Scan(&rawGroupSecrets)
	if err == nil && strings.TrimSpace(rawGroupSecrets) != "" {
		var secretMap map[string]string
		if json.Unmarshal([]byte(rawGroupSecrets), &secretMap) == nil && len(secretMap) > 0 {
			changed := false
			for k, v := range secretMap {
				sealed, c, err := reencryptValue(v)
				if err != nil {
					return fmt.Errorf("re-encrypt account_group_secrets[%s]: %w", k, err)
				}
				if c {
					secretMap[k] = sealed
					changed = true
				}
			}
			if changed {
				encoded, err := json.Marshal(secretMap)
				if err != nil {
					return err
				}
				if _, err := tx.Exec(`UPDATE settings SET value=? WHERE key='account_group_secrets'`, string(encoded)); err != nil {
					return err
				}
			}
		}
	}

	// Re-encrypt any legacy ENC1 secrets embedded directly inside settings.account_groups JSON.
	var rawGroups string
	err = tx.QueryRow(`SELECT value FROM settings WHERE key='account_groups'`).Scan(&rawGroups)
	if err == nil && strings.TrimSpace(rawGroups) != "" {
		var groupItems []map[string]any
		if json.Unmarshal([]byte(rawGroups), &groupItems) == nil && len(groupItems) > 0 {
			changed := false
			for i, item := range groupItems {
				for k, v := range item {
					strVal, ok := v.(string)
					if !ok || !strings.HasPrefix(strVal, "ENC1") {
						continue
					}
					sealed, c, rErr := reencryptValue(strVal)
					if rErr != nil {
						return fmt.Errorf("re-encrypt account_groups[%d].%s: %w", i, k, rErr)
					}
					if c {
						item[k] = sealed
						changed = true
					}
				}
			}
			if changed {
				encoded, mErr := json.Marshal(groupItems)
				if mErr != nil {
					return mErr
				}
				if _, uErr := tx.Exec(`UPDATE settings SET value=? WHERE key='account_groups'`, string(encoded)); uErr != nil {
					return uErr
				}
			}
		}
	}
	return nil
}

func restoredSettingBool(value string, defaultValue bool) bool {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || trimmed == "<nil>" {
		return defaultValue
	}
	return trimmed == "1" || strings.EqualFold(trimmed, "true")
}

func sealPlaintextRestoredSecrets(tx *sql.Tx, toKey [32]byte) error {
	sealColumn := func(table, idCol, secretCol string) error {
		rows, err := tx.Query(`SELECT ` + idCol + `,` + secretCol + ` FROM ` + table + ` WHERE ` + secretCol + ` IS NOT NULL AND ` + secretCol + `<>'' AND ` + secretCol + ` NOT LIKE 'ENC1%'`)
		if err != nil {
			return err
		}
		type item struct {
			id  any
			val string
		}
		var list []item
		for rows.Next() {
			var id any
			var val string
			if err := rows.Scan(&id, &val); err != nil {
				rows.Close()
				return err
			}
			list = append(list, item{id: id, val: val})
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		for _, it := range list {
			sealed, err := SealWithKey(it.val, toKey)
			if err != nil {
				return fmt.Errorf("seal %s.%s: %w", table, secretCol, err)
			}
			if _, err := tx.Exec(`UPDATE `+table+` SET `+secretCol+`=? WHERE `+idCol+`=?`, sealed, it.id); err != nil {
				return err
			}
		}
		return nil
	}

	if err := sealColumn("accounts", "id", "access_key_secret"); err != nil {
		return err
	}
	if err := sealColumn("passkey_credentials", "id", "credential_data"); err != nil {
		return err
	}
	if err := sealColumn("traffic_probes", "id", "token_encrypted"); err != nil {
		return err
	}
	if err := sealColumn("spot_templates", "id", "login_password"); err != nil {
		return err
	}

	for _, key := range secretSettingKeys {
		var value string
		err := tx.QueryRow(`SELECT value FROM settings WHERE key=?`, key).Scan(&value)
		if errors.Is(err, sql.ErrNoRows) || value == "" || strings.HasPrefix(value, "ENC1") {
			continue
		}
		if err != nil {
			return fmt.Errorf("read restored secret setting %s: %w", key, err)
		}
		sealed, sealErr := SealWithKey(value, toKey)
		if sealErr != nil {
			return sealErr
		}
		if _, err := tx.Exec(`UPDATE settings SET value=? WHERE key=?`, sealed, key); err != nil {
			return fmt.Errorf("seal restored secret setting %s: %w", key, err)
		}
	}

	var rawGroupSecrets string
	err := tx.QueryRow(`SELECT value FROM settings WHERE key='account_group_secrets'`).Scan(&rawGroupSecrets)
	if err == nil && strings.TrimSpace(rawGroupSecrets) != "" {
		var secretMap map[string]string
		if json.Unmarshal([]byte(rawGroupSecrets), &secretMap) == nil && len(secretMap) > 0 {
			changed := false
			for k, v := range secretMap {
				if v == "" || strings.HasPrefix(v, "ENC1") {
					continue
				}
				sealed, sealErr := SealWithKey(v, toKey)
				if sealErr != nil {
					return fmt.Errorf("seal account_group_secrets[%s]: %w", k, sealErr)
				}
				secretMap[k] = sealed
				changed = true
			}
			if changed {
				encoded, mErr := json.Marshal(secretMap)
				if mErr != nil {
					return mErr
				}
				if _, uErr := tx.Exec(`UPDATE settings SET value=? WHERE key='account_group_secrets'`, string(encoded)); uErr != nil {
					return uErr
				}
			}
		}
	}

	var rawGroups string
	err = tx.QueryRow(`SELECT value FROM settings WHERE key='account_groups'`).Scan(&rawGroups)
	if err == nil && strings.TrimSpace(rawGroups) != "" {
		var groupItems []map[string]any
		if json.Unmarshal([]byte(rawGroups), &groupItems) == nil && len(groupItems) > 0 {
			changed := false
			for i, item := range groupItems {
				for _, field := range []string{"AccessKeySecret", "accessKeySecret"} {
					strVal, ok := item[field].(string)
					if !ok || strings.TrimSpace(strVal) == "" || strVal == "********" || strings.HasPrefix(strVal, "ENC1") {
						continue
					}
					sealed, sealErr := SealWithKey(strVal, toKey)
					if sealErr != nil {
						return fmt.Errorf("seal account_groups[%d].%s: %w", i, field, sealErr)
					}
					item[field] = sealed
					changed = true
				}
			}
			if changed {
				encoded, mErr := json.Marshal(groupItems)
				if mErr != nil {
					return mErr
				}
				if _, uErr := tx.Exec(`UPDATE settings SET value=? WHERE key='account_groups'`, string(encoded)); uErr != nil {
					return uErr
				}
			}
		}
	}
	return nil
}

func isValidRestoredLogoURL(raw string) bool {
	v := strings.TrimSpace(raw)
	if v == "" {
		return true
	}
	if len(v) > 512 || strings.ContainsAny(v, " \t\r\n\\\"'<>") || strings.Contains(v, "..") || strings.HasPrefix(v, "//") {
		return false
	}
	if strings.HasPrefix(strings.ToLower(v), "https://") {
		u, err := app.ValidateOutboundURL(v, false)
		if err != nil || u == nil || u.User != nil {
			return false
		}
		return true
	}
	rel := strings.TrimPrefix(v, "/")
	if rel == "index.php?action=brand_logo" || strings.HasPrefix(rel, "index.php?action=brand_logo&") {
		if strings.Contains(rel, "#") {
			return false
		}
		_, err := url.ParseRequestURI("/" + rel)
		return err == nil
	}
	if strings.HasPrefix(rel, "static/") && len(rel) > len("static/") {
		if strings.ContainsAny(rel, "?#:") {
			return false
		}
		return true
	}
	return false
}

// BackupTables returns a copy for manifest and compatibility checks outside the
// store package.
func BackupTables() []string {
	return append(append([]string(nil), backupTables...), optionalBackupTables...)
}
