package repository

import (
	"acm/internal/model"
	"acm/internal/secure"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	sessionLifetime = 3600000
	sessionIdle     = 900000
)

func (s *Store) Login(key []byte) error {
	return s.Transaction(func(t *Tx) error {
		at := now()
		if err := t.tx.Where(clause.Or(clause.Lte{Column: "created", Value: at - sessionLifetime}, clause.Lte{Column: "seen", Value: at - sessionIdle})).Delete(&session{}).Error; err != nil {
			return err
		}
		old := t.tx.Model(&session{}).Select("digest").Order(descending("seen")).Order("digest").Offset(39)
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

func validSession(db *gorm.DB, key []byte, lifetime int64) (session, error) {
	var row session
	err := db.Where(clause.Eq{Column: "digest", Value: key}).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return session{}, model.Unauthorized
	}
	if err != nil {
		return session{}, err
	}
	at := now()
	if row.Created <= at-lifetime || row.Seen <= at-sessionIdle {
		return session{}, model.Unauthorized
	}
	return row, nil
}

func (s *Store) Session(key []byte) (string, int64, error) {
	row, err := validSession(s.db, key, sessionLifetime)
	return row.CSRF, row.Created, err
}

func (s *Store) Touch(key []byte) error {
	return s.Transaction(func(t *Tx) error {
		row, err := validSession(t.tx.Clauses(forUpdate), key, sessionLifetime)
		if err != nil {
			return err
		}
		return t.tx.Model(&row).Update("seen", max(row.Seen, now())).Error
	})
}

func (s *Store) AdminWrite(key []byte, fn func(*Tx) error) error {
	return s.Transaction(func(t *Tx) error {
		// Keep the lock through commit so logout cannot pass the authorization check.
		if _, err := validSession(t.tx.Clauses(forUpdate), key, sessionIdle); err != nil {
			return err
		}
		return fn(t)
	})
}
