package repository

import (
	"acm/internal/secure"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"database/sql"
	"errors"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
	"log"
	"os"
	"path/filepath"
	"time"
)

var forUpdate = clause.Locking{Strength: clause.LockingStrengthUpdate}

// A slice keeps a subquery set-valued even when it is the only operand.
func inQuery(column string, query *gorm.DB) clause.Eq {
	return clause.Eq{Column: column, Value: []any{query}}
}
func descending(column string) clause.OrderByColumn {
	return clause.OrderByColumn{Column: clause.Column{Name: column}, Desc: true}
}

type Store struct {
	db             *gorm.DB
	seal, codeSeal cipher.AEAD
	tagKey         []byte
}
type Tx struct {
	tx             *gorm.DB
	store          *Store
	action, target string
}

func Open(databaseURL, keyFile string) (*Store, error) {
	if databaseURL == "" {
		return nil, errors.New("缺少 PostgreSQL 连接配置")
	}
	db, err := gorm.Open(postgres.Open(databaseURL), &gorm.Config{
		Logger:                 logger.Discard,
		DisableAutomaticPing:   true,
		SkipDefaultTransaction: true,
	})
	if err != nil {
		return nil, errors.New("PostgreSQL 连接配置无效")
	}
	pool, err := db.DB()
	if err != nil {
		return nil, errors.New("无法初始化 PostgreSQL 连接池")
	}
	pool.SetMaxOpenConns(16)
	pool.SetMaxIdleConns(4)
	pool.SetConnMaxIdleTime(5 * time.Minute)
	key, err := initialize(db, keyFile)
	if err != nil {
		pool.Close()
		return nil, err
	}
	makeCipher := func(label string) (cipher.AEAD, error) {
		block, err := aes.NewCipher(secure.MAC(key, label))
		if err != nil {
			return nil, err
		}
		return cipher.NewGCMWithRandomNonce(block)
	}
	seal, err := makeCipher("credentials")
	if err != nil {
		pool.Close()
		return nil, err
	}
	codeSeal, err := makeCipher("claim-code-v1")
	if err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{db: db, seal: seal, codeSeal: codeSeal, tagKey: secure.MAC(key, "account")}, nil
}

// Never forward driver errors at startup: connection failures may contain the DSN.
func initialize(db *gorm.DB, keyFile string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var key []byte
	var keyErr error
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Existing installations serialize upgrades before inspecting any other table.
		var saved keyCheck
		if tx.Migrator().HasTable(&saved) {
			err := tx.Clauses(forUpdate).Take(&saved, 1).Error
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}
		if err := migrate(tx); err != nil {
			return err
		}
		first := saved.ID == 0
		if first {
			for _, table := range []any{&event{}, &auditLog{}, &session{}} {
				var count int64
				if err := tx.Model(table).Count(&count).Error; err != nil {
					return err
				}
				if count != 0 {
					keyErr = errors.New("已有数据缺少密钥校验记录，请恢复原记录")
					return keyErr
				}
			}
		}
		key, keyErr = masterKey(keyFile, first)
		if keyErr != nil {
			return keyErr
		}
		check := secure.MAC(key, "key-check")
		if first {
			if err := tx.Create(&keyCheck{ID: 1, Digest: check}).Error; err != nil {
				return err
			}
		} else if !hmac.Equal(check, saved.Digest) {
			keyErr = errors.New("数据密钥不匹配")
			return keyErr
		}
		if err := tx.Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(&session{}).Error; err != nil {
			return err
		}
		return recoverMail(tx, 0)
	})
	if keyErr != nil {
		return nil, keyErr
	}
	if err != nil {
		return nil, errors.New("PostgreSQL 初始化失败，请检查数据库结构、权限和连接状态")
	}
	return key, nil
}

func masterKey(keyFile string, first bool) ([]byte, error) {
	key, err := os.ReadFile(keyFile)
	if errors.Is(err, os.ErrNotExist) {
		if !first {
			return nil, errors.New("数据密钥丢失，请恢复原密钥")
		}
		if err := os.MkdirAll(filepath.Dir(keyFile), 0700); err != nil {
			return nil, errors.New("无法创建数据密钥目录")
		}
		f, e := os.OpenFile(keyFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			return nil, errors.New("无法创建数据密钥文件")
		}
		key = secure.RandomBytes()
		_, err = f.Write(key)
		if e = f.Close(); err == nil {
			err = e
		}
	}
	if err != nil || len(key) != 32 {
		return nil, errors.New("ACM_KEY_FILE 必须是可读的 32 字节随机密钥文件")
	}
	return key, nil
}

func (s *Store) Close() error {
	pool, err := s.db.DB()
	if err != nil {
		return err
	}
	return pool.Close()
}
func (s *Store) Transaction(fn func(*Tx) error) error {
	unit := &Tx{store: s}
	err := s.db.Transaction(func(db *gorm.DB) error {
		unit.tx = db
		return fn(unit)
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	if unit.action != "" {
		log.Printf("[管理] %s · %s · 成功", unit.action, unit.target)
	}
	return nil
}
func now() int64               { return time.Now().UnixMilli() }
func timestamp(t int64) string { return time.UnixMilli(t).UTC().Format(time.RFC3339Nano) }

func audit(db *gorm.DB, action, target, result string) error {
	return db.Create(&auditLog{Action: action, Target: target, Result: result, Created: now()}).Error
}
func (s *Store) Failure(action, target string) { _ = audit(s.db, action, target, "失败") }
func (t *Tx) Audit(action, target string) error {
	t.action, t.target = action, target
	return audit(t.tx, action, target, "成功")
}
