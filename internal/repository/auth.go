package repository

import (
	"acm/internal/model"
	"acm/internal/secure"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const maxSessions = 5

func (s *Store) Login(key []byte) error {
	return s.Transaction(func(t *Tx) error {
		at := now()
		if err := t.tx.Where(clause.Lte{Column: "created", Value: at - model.SessionLifetime.Milliseconds()}).Delete(&session{}).Error; err != nil {
			return err
		}
		// Login is serialized by the service. Reserve one slot for this browser.
		old := t.tx.Model(&session{}).Select("digest").Order(descending("created")).Order("digest").Offset(maxSessions - 1)
		if err := t.tx.Where(inQuery("digest", old)).Delete(&session{}).Error; err != nil {
			return err
		}
		if err := t.tx.Create(&session{Digest: key, CSRF: secure.Token(), Created: at, Seen: at}).Error; err != nil {
			return err
		}
		return t.Audit("管理员登录", "管理端")
	})
}

func (s *Store) Logout(key []byte) error {
	return s.Transaction(func(t *Tx) error {
		if err := t.tx.Where(clause.Eq{Column: "digest", Value: key}).Delete(&session{}).Error; err != nil {
			return err
		}
		return t.Audit("退出登录", "管理端")
	})
}

func validSession(db *gorm.DB, key []byte) (session, error) {
	var row session
	err := db.Where(clause.Eq{Column: "digest", Value: key}).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return session{}, model.Unauthorized
	}
	if err != nil {
		return session{}, err
	}
	if row.Created <= now()-model.SessionLifetime.Milliseconds() {
		return session{}, model.Unauthorized
	}
	return row, nil
}

func (s *Store) Session(key []byte) (string, int64, error) {
	row, err := validSession(s.db, key)
	return row.CSRF, row.Created, err
}

func (s *Store) AdminWrite(key []byte, fn func(*Tx) error) error {
	return s.Transaction(func(t *Tx) error {
		// Keep the lock through commit so logout cannot pass the authorization check.
		if _, err := validSession(t.tx.Clauses(forUpdate), key); err != nil {
			return err
		}
		return fn(t)
	})
}
