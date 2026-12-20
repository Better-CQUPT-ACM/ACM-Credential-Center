package repository

import (
	"acm/internal/model"
	"acm/internal/testdb"
	"errors"
	"path/filepath"
	"testing"
)

func TestConcurrentUpgrade(t *testing.T) {
	dsn, db := testdb.New(t)
	key := filepath.Join(t.TempDir(), "master.key")
	store, err := Open(dsn, key)
	if err != nil {
		t.Fatal(err)
	}
	store.Close()
	if err := db.Migrator().DropColumn(&event{}, "EventGroup"); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() {
			<-start
			s, err := Open(dsn, key)
			if err == nil {
				err = s.Close()
			}
			results <- err
		}()
	}
	close(start)
	for range 2 {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	if !db.Migrator().HasColumn(&event{}, "EventGroup") {
		t.Fatal("upgrade left the event table incomplete")
	}
}

func TestSessionDatabaseError(t *testing.T) {
	dsn, _ := testdb.New(t)
	s, err := Open(dsn, filepath.Join(t.TempDir(), "master.key"))
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, _, err := s.Session([]byte("session")); err == nil || errors.Is(err, model.Unauthorized) {
		t.Fatal("database failure must propagate through the session lookup")
	}
}
