package repository

import (
	"acm/internal/model"
	"acm/internal/secure"
	"database/sql"
)

func (s *Store) Login(key []byte) error {
	return s.Transaction(func(t *Tx) error {
		now := now()
		if _, err := t.tx.Exec("DELETE FROM sessions WHERE created<=$1 OR seen<=$2", now-3600000, now-900000); err != nil {
			return err
		}
		if _, err := t.tx.Exec("DELETE FROM sessions WHERE digest IN (SELECT digest FROM sessions ORDER BY seen DESC,digest OFFSET 39)"); err != nil {
			return err
		}
		if _, err := t.tx.Exec("INSERT INTO sessions(digest,csrf,created,seen) VALUES($1,$2,$3,$4)", key, secure.Token(), now, now); err != nil {
			return err
		}
		return t.Audit("管理员登录", "管理端")
	})
}
func (s *Store) Logout(key []byte) error {
	return s.Transaction(func(t *Tx) error {
		if _, err := t.tx.Exec("DELETE FROM sessions WHERE digest=$1", key); err != nil {
			return err
		}
		return t.Audit("退出登录", "管理端")
	})
}

func (s *Store) Session(key []byte) (string, int64, error) {
	var csrf string
	var created int64
	t := now()
	if s.db.QueryRow("SELECT csrf,created FROM sessions WHERE digest=$1 AND created>$2 AND seen>$3", key, t-3600000, t-900000).Scan(&csrf, &created) != nil {
		return "", 0, model.Unauthorized
	}
	return csrf, created, nil
}
func (s *Store) Touch(key []byte) error {
	t := now()
	result, err := s.db.Exec("UPDATE sessions SET seen=greatest(seen,$1) WHERE digest=$2 AND created>$3 AND seen>$4", t, key, t-3600000, t-900000)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return model.Unauthorized
	}
	return nil
}
func (s *Store) AdminWrite(key []byte, fn func(*Tx) error) error {
	return s.Transaction(func(t *Tx) error {
		// Retain the session row lock until commit so logout and a protected
		// write cannot pass each other after the final authorization check.
		var created, seen int64
		err := t.tx.QueryRow("SELECT created,seen FROM sessions WHERE digest=$1 FOR UPDATE", key).Scan(&created, &seen)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		cutoff := now() - 900000
		if err == sql.ErrNoRows || created <= cutoff || seen <= cutoff {
			return model.Unauthorized
		}
		return fn(t)
	})
}
