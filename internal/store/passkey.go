package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
)

type PasskeyCredentialRecord struct {
	CredentialID string
	Data         string
}

func (s *Store) PasskeyCount() int {
	var count int
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM passkey_credentials`).Scan(&count)
	return count
}

func (s *Store) PasskeyCredentials() ([]PasskeyCredentialRecord, error) {
	rows, err := s.DB.Query(`SELECT credential_id,credential_data FROM passkey_credentials ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	credentials := make([]PasskeyCredentialRecord, 0)
	for rows.Next() {
		var record PasskeyCredentialRecord
		var sealed string
		if err := rows.Scan(&record.CredentialID, &sealed); err != nil {
			return nil, err
		}
		data, err := s.OpenSecret(sealed)
		if err != nil {
			return nil, err
		}
		record.Data = data
		credentials = append(credentials, record)
	}
	return credentials, rows.Err()
}

func (s *Store) SavePasskeyCredential(credentialID, data string) error {
	return s.SavePasskeyCredentialWithName(credentialID, data, "")
}

func (s *Store) SavePasskeyCredentialWithName(credentialID, data, name string) error {
	sealed, err := s.Seal(data)
	if err != nil {
		return err
	}
	cleanName := strings.TrimSpace(name)
	if len([]rune(cleanName)) > 48 {
		cleanName = string([]rune(cleanName)[:48])
	}
	_, err = s.DB.Exec(`INSERT INTO passkey_credentials(credential_id,credential_data,name,created_at,last_used_at) VALUES(?,?,?,?,0)`, credentialID, sealed, cleanName, time.Now().Unix())
	return err
}

func (s *Store) ListPasskeyMeta() ([]app.PasskeyMeta, error) {
	rows, err := s.DB.Query(`SELECT id,credential_id,COALESCE(name,''),created_at,last_used_at FROM passkey_credentials ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]app.PasskeyMeta, 0)
	for rows.Next() {
		var m app.PasskeyMeta
		if err := rows.Scan(&m.ID, &m.CredentialID, &m.Name, &m.CreatedAt, &m.LastUsedAt); err != nil {
			return nil, err
		}
		if strings.TrimSpace(m.Name) == "" {
			m.Name = fmt.Sprintf("通行密钥 #%d", m.ID)
		}
		list = append(list, m)
	}
	return list, rows.Err()
}

func (s *Store) RenamePasskey(id int64, name string) error {
	clean := strings.TrimSpace(name)
	if clean == "" {
		return fmt.Errorf("设备名称不能为空")
	}
	if len([]rune(clean)) > 48 {
		clean = string([]rune(clean)[:48])
	}
	res, err := s.DB.Exec(`UPDATE passkey_credentials SET name=? WHERE id=?`, clean, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

var ErrLastPasskeyLocked = errors.New("last passkey cannot be deleted while password login is disabled")

func (s *Store) DeletePasskey(id int64) error {
	res, err := s.DB.Exec(`DELETE FROM passkey_credentials WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// DeletePasskeyGuarded atomically verifies the passkey count inside a transaction so
// concurrent deletions cannot remove the final passkey while password login is disabled.
func (s *Store) DeletePasskeyGuarded(id int64, passwordLoginEnabled bool) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if !passwordLoginEnabled {
		var count int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM passkey_credentials`).Scan(&count); err != nil {
			return err
		}
		if count <= 1 {
			return ErrLastPasskeyLocked
		}
	}
	res, err := tx.Exec(`DELETE FROM passkey_credentials WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return tx.Commit()
}

func (s *Store) UpdatePasskeyCredential(credentialID, data string) error {
	sealed, err := s.Seal(data)
	if err != nil {
		return err
	}
	result, err := s.DB.Exec(`UPDATE passkey_credentials SET credential_data=?,last_used_at=? WHERE credential_id=?`, sealed, time.Now().Unix(), credentialID)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return errors.New("passkey credential not found")
	}
	return nil
}

const maxPasskeyChallenges = 64

func (s *Store) SavePasskeyChallenge(id, kind, sessionID, data string, ttl time.Duration) error {
	sealed, err := s.Seal(data)
	if err != nil {
		return err
	}
	storedSessionID := strings.TrimSpace(sessionID)
	if storedSessionID != "" {
		storedSessionID = hashToken(storedSessionID)
	}
	now := time.Now()
	_, _ = s.DB.Exec(`DELETE FROM passkey_challenges WHERE expires_at < ?`, now.Unix())
	if _, err = s.DB.Exec(`INSERT INTO passkey_challenges(id,kind,session_id,session_data,created_at,expires_at) VALUES(?,?,?,?,?,?)`,
		id, kind, storedSessionID, sealed, now.Unix(), now.Add(ttl).Unix()); err != nil {
		return err
	}
	_, _ = s.DB.Exec(`DELETE FROM passkey_challenges WHERE kind=? AND id NOT IN (SELECT id FROM passkey_challenges WHERE kind=? ORDER BY expires_at DESC, rowid DESC LIMIT ?)`, kind, kind, maxPasskeyChallenges)
	return nil
}

// ConsumePasskeyChallenge makes every WebAuthn ceremony one-time use, even if
// two finish requests arrive concurrently.
func (s *Store) ConsumePasskeyChallenge(id, kind, sessionID string) (string, bool, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return "", false, err
	}
	defer tx.Rollback()

	rawSessionID := strings.TrimSpace(sessionID)
	hashedSessionID := rawSessionID
	if rawSessionID != "" {
		hashedSessionID = hashToken(rawSessionID)
	}

	var data string
	var expiresAt int64
	err = tx.QueryRow(`SELECT session_data,expires_at FROM passkey_challenges WHERE id=? AND kind=? AND session_id=?`, id, kind, hashedSessionID).Scan(&data, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) && rawSessionID != "" {
		err = tx.QueryRow(`SELECT session_data,expires_at FROM passkey_challenges WHERE id=? AND kind=? AND session_id=?`, id, kind, rawSessionID).Scan(&data, &expiresAt)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if expiresAt < time.Now().Unix() {
		_, _ = tx.Exec(`DELETE FROM passkey_challenges WHERE id=?`, id)
		_ = tx.Commit()
		return "", false, nil
	}
	if _, err = tx.Exec(`DELETE FROM passkey_challenges WHERE id=?`, id); err != nil {
		return "", false, err
	}
	if err = tx.Commit(); err != nil {
		return "", false, err
	}
	opened, err := s.OpenSecret(data)
	if err != nil {
		return "", false, err
	}
	return opened, true, nil
}
