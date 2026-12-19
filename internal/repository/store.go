package repository

import (
	"acm/internal/secure"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"database/sql"
	_ "embed"
	"errors"
	_ "github.com/jackc/pgx/v5/stdlib"
	"os"
	"path/filepath"
	"time"
)

//go:embed schema.sql
var schema string

type Store struct {
	db             *sql.DB
	seal, codeSeal cipher.AEAD
	tagKey         []byte
}
type Tx struct {
	tx    *sql.Tx
	store *Store
}

func Open(databaseURL, keyFile string) (*Store, error) {
	if databaseURL == "" {
		return nil, errors.New("缺少 PostgreSQL 连接配置")
	}
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return nil, errors.New("PostgreSQL 连接配置无效")
	}
	db.SetMaxOpenConns(16)
	db.SetMaxIdleConns(4)
	db.SetConnMaxIdleTime(5 * time.Minute)
	key, err := initialize(db, keyFile)
	if err != nil {
		db.Close()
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
		db.Close()
		return nil, err
	}
	codeSeal, err := makeCipher("claim-code-v1")
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db, seal: seal, codeSeal: codeSeal, tagKey: secure.MAC(key, "account")}, nil
}

// Never forward driver errors at startup: connection failures may contain the DSN.
func initialize(db *sql.DB, keyFile string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, errors.New("无法连接 PostgreSQL，请检查数据库地址、凭据和 TLS 配置")
	}
	defer tx.Rollback()
	initError := errors.New("PostgreSQL 初始化失败，请检查数据库结构、权限和连接状态")
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('acm-init:' || current_schema()::text, 0))"); err != nil {
		return nil, initError
	}
	if _, err := tx.ExecContext(ctx, schema); err != nil {
		return nil, initError
	}
	var saved []byte
	err = tx.QueryRowContext(ctx, "SELECT digest FROM key_check WHERE id=1").Scan(&saved)
	if err != nil && err != sql.ErrNoRows {
		return nil, initError
	}
	first := err == sql.ErrNoRows
	if first {
		var data bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM events) OR EXISTS(SELECT 1 FROM audit_logs) OR EXISTS(SELECT 1 FROM sessions)").Scan(&data); err != nil {
			return nil, initError
		}
		if data {
			return nil, errors.New("已有数据缺少密钥校验记录，请恢复原记录")
		}
	}
	key, err := masterKey(keyFile, first)
	if err != nil {
		return nil, err
	}
	check := secure.MAC(key, "key-check")
	if first {
		if _, err := tx.ExecContext(ctx, "INSERT INTO key_check(id,digest) VALUES(1,$1)", check); err != nil {
			return nil, initError
		}
	} else if !hmac.Equal(check, saved) {
		return nil, errors.New("数据密钥不匹配")
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM sessions"); err != nil {
		return nil, initError
	}
	// A send interrupted after dispatch may have reached the provider.
	if err := recoverMail(tx, 0); err != nil {
		return nil, initError
	}
	if err := tx.Commit(); err != nil {
		return nil, initError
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

func (s *Store) Close() error { return s.db.Close() }
func (s *Store) Transaction(fn func(*Tx) error) error {
	tx, err := s.db.BeginTx(context.Background(), &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(&Tx{tx: tx, store: s}); err != nil {
		return err
	}
	return tx.Commit()
}
func now() int64               { return time.Now().UnixMilli() }
func timestamp(t int64) string { return time.UnixMilli(t).UTC().Format(time.RFC3339Nano) }

type executor interface {
	Exec(string, ...any) (sql.Result, error)
}

func audit(db executor, action, target, result string) error {
	_, err := db.Exec("INSERT INTO audit_logs(action,target,result,created) VALUES($1,$2,$3,$4)", action, target, result, now())
	return err
}
func (s *Store) Failure(action, target string)  { _ = audit(s.db, action, target, "失败") }
func (t *Tx) Audit(action, target string) error { return audit(t.tx, action, target, "成功") }
