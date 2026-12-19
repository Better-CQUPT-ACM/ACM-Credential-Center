package config

import (
	"acm/internal/secure"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOperatorFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "env")
	t.Setenv("ACM_ENV_FILE", path)
	t.Setenv("ACM_DATABASE_URL", "postgres://app@db/acm")
	t.Setenv("ACM_DATABASE_PASSWORD_FILE", "")
	t.Setenv("ACM_ADMIN_USER", "outside")
	t.Setenv("ACM_ADMIN_PASSWORD", "outside test password")
	t.Setenv("ACM_ORIGIN", "https://claim.example.test")
	t.Setenv("ACM_PROXY_IP", "172.18.0.2")
	t.Setenv("ACM_KEY_FILE", filepath.Join(dir, "unused"))
	if _, err := Load(); err == nil {
		t.Fatal("missing secret file fell back to process environment")
	}
	write := func(body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	const plain = "ACM_ADMIN_USER=alice\nACM_ADMIN_PASSWORD='plain test password'\n"
	for _, body := range []string{"", "ACM_ADMIN_PASSWORD='plain test password'\n", "ACM_ADMIN_USER=alice\nACM_ADMIN_PASSWORD=short\n", plain + "ACM_ADMIN_PASSWORD_HASH=invalid\n", plain + "INVALID LINE\n"} {
		write(body)
		if cfg, err := Load(); err == nil && cfg.Operator != nil {
			t.Fatal("invalid file enabled administrator")
		}
	}
	write(plain + "ACM_ORIGIN=http://ignored.example\n")
	cfg, err := Load()
	if err != nil || cfg.Origin.Scheme != "https" {
		t.Fatal("secret file affected deployment config")
	}
	op := cfg.Operator
	if op == nil {
		t.Fatal("valid password disabled")
	}
	if _, valid := op.Verify("alice", "plain test password"); !valid {
		t.Fatal("invalid plain password verification")
	}
	hash := secure.EncodePassword([]byte("hashed test password"))
	write(plain + "ACM_ADMIN_PASSWORD_HASH='" + hash + "'\n")
	cfg, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	op = cfg.Operator
	if op == nil {
		t.Fatal("hash disabled")
	}
	if _, valid := op.Verify("alice", "hashed test password"); !valid {
		t.Fatal("hash did not take priority")
	}
	if _, valid := op.Verify("alice", "plain test password"); valid {
		t.Fatal("plaintext fallback")
	}
	if os.Getenv("ACM_ADMIN_USER") != "outside" || os.Getenv("ACM_ADMIN_PASSWORD") != "outside test password" {
		t.Fatal("secret copied to process environment")
	}
}

func TestNativeEnv(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("ACM_ENV_FILE", "")
	t.Setenv("ACM_ORIGIN", LocalOrigin)
	t.Setenv("ACM_DATABASE_PASSWORD_FILE", "")
	for _, key := range []string{"ACM_DATABASE_URL", "ACM_ADMIN_USER", "ACM_ADMIN_PASSWORD", "ACM_ADMIN_PASSWORD_HASH"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(".env", []byte("ACM_DATABASE_URL=postgres://acm@db/acm\nACM_ADMIN_USER=test\nACM_ADMIN_PASSWORD='native test password'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil || cfg.Operator == nil || cfg.DatabaseURL != "postgres://acm@db/acm" {
		t.Fatal("native environment disabled")
	}
}

func TestDatabaseConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	t.Setenv("ACM_ENV_FILE", path)
	t.Setenv("ACM_ORIGIN", LocalOrigin)
	t.Setenv("ACM_DATABASE_URL", "")
	t.Setenv("ACM_DATABASE_PASSWORD_FILE", "")
	for _, raw := range []string{"", "https://invalid/db", "postgres://user:secret@db", "postgres://%XX:secret@host/db"} {
		if err := os.WriteFile(path, []byte("ACM_DATABASE_URL="+raw), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(); err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatal("invalid database URL accepted or leaked")
		}
	}
	if err := os.WriteFile(path, []byte("ACM_DATABASE_URL=postgresql://app@db/acm"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil || cfg.DatabaseURL != "postgresql://app@db/acm" {
		t.Fatal("missing database URL from secret file")
	}
	pw := filepath.Join(t.TempDir(), "pw")
	t.Setenv("ACM_DATABASE_PASSWORD_FILE", pw)
	if _, err := Load(); err == nil {
		t.Fatal("missing password file")
	}
	if err := os.WriteFile(pw, []byte("p@ss\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err = Load()
	if err != nil || cfg.DatabaseURL != "postgresql://app:p%40ss@db/acm" {
		t.Fatal("invalid password encoding")
	}
}

func TestHostProxyListener(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("ACM_ENV_FILE", "")
	t.Setenv("ACM_ORIGIN", "https://claim.example.org")
	t.Setenv("ACM_KEY_FILE", "keys/master.key")
	t.Setenv("ACM_DATABASE_URL", "postgresql://app@127.0.0.1:5432/acm")
	t.Setenv("ACM_DATABASE_PASSWORD_FILE", "")
	t.Setenv("ACM_PROXY_IP", "127.0.0.1")
	cfg, err := Load()
	if err != nil || cfg.Listen != "127.0.0.1:8081" || cfg.LocalDocker {
		t.Fatal("host deployment must only listen on loopback port 8081")
	}
}
