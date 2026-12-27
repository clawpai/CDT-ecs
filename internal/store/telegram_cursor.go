package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strconv"
)

// TelegramCursor binds the cursor to one bot. Rotation resets the two
// related values in the same transaction. A storage failure is not offset zero.
func (s *Store) TelegramCursor(fingerprint string) (int64, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var current string
	err = tx.QueryRow("SELECT value FROM telegram_bot_state WHERE key='token_fingerprint'").Scan(&current)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if fingerprint != current {
		if _, err = tx.Exec("INSERT OR REPLACE INTO telegram_bot_state(key,value) VALUES('token_fingerprint',?),('last_update_id','0')", fingerprint); err != nil {
			return 0, err
		}
		return 0, tx.Commit()
	}
	var raw string
	if err = tx.QueryRow("SELECT value FROM telegram_bot_state WHERE key='last_update_id'").Scan(&raw); err != nil {
		return 0, err
	}
	value, err := strconv.ParseInt(raw, 10, 63)
	if err != nil || value < 0 {
		return 0, fmt.Errorf("Telegram 游标无效")
	}
	return value, tx.Commit()
}
