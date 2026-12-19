package service

import (
	"acm/internal/model"
	"acm/internal/repository"
	"acm/internal/secure"
	"acm/internal/testdb"
	"path/filepath"
	"testing"
	"time"
)

func TestLoginCooldownExpiresWithoutExtension(t *testing.T) {
	dsn, _ := testdb.New(t)
	db, err := repository.Open(dsn, filepath.Join(t.TempDir(), "master.key"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := New(db, secure.ParseOperator("test", secure.EncodePassword([]byte("fixture password only"))))
	s.failures = 4
	start := time.Now()
	_, err = s.Login("test", "wrong")
	end := s.lockedUntil
	if err != model.LoginLocked || end.Before(start.Add(time.Hour)) || end.After(time.Now().Add(time.Hour)) {
		t.Fatal("fifth attempt did not trigger the expected cooldown")
	}
	for range 2 {
		if err := s.LoginCooldown(); err == nil || s.failures != 5 || s.lockedUntil != end {
			t.Fatal("rejection changed the cooldown")
		}
	}
	s.lockedUntil = time.Now().Add(-time.Second)
	if s.LoginCooldown() != nil || s.failures != 0 || !s.lockedUntil.IsZero() {
		t.Fatal("expiry did not reset attempts")
	}
}
