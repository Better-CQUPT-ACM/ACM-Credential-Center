package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUnknownCommandDoesNotOpenDatabase(t *testing.T) {
	key := filepath.Join(t.TempDir(), "master.key")
	t.Setenv("ACM_KEY_FILE", key)
	t.Setenv("ACM_ENV_FILE", filepath.Join(t.TempDir(), "unused"))
	t.Setenv("ACM_ORIGIN", "http://localhost:8080")
	for _, args := range [][]string{{"recover"}, {"unknown"}, {"serve", "extra"}} {
		if err := run(args); err == nil {
			t.Fatal("invalid command accepted")
		}
	}
	if _, err := os.Stat(key); !os.IsNotExist(err) {
		t.Fatal("unexpected database initialization")
	}
}
