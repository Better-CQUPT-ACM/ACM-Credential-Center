// Package testdb isolates each integration test in its own temporary PostgreSQL database.
package testdb

import (
	"net/url"
	"os"
	"testing"

	"github.com/peterldowns/pgtestdb"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func New(t *testing.T) (string, *gorm.DB) {
	t.Helper()
	raw := os.Getenv("ACM_TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("set ACM_TEST_DATABASE_URL to a dedicated acm_test database")
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Path != "/acm_test" || u.Hostname() == "" {
		t.Fatal("ACM_TEST_DATABASE_URL must point to a dedicated acm_test database")
	}
	query := u.Query()
	for name := range query {
		if name != "sslmode" && name != "sslrootcert" {
			t.Fatal("unexpected query parameter on test database URL")
		}
	}

	// Reuse the supplied test role instead of provisioning another login.
	port := u.Port()
	if port == "" {
		port = "5432"
	}
	password, _ := u.User.Password()
	conf := pgtestdb.Config{DriverName: "pgx", Host: u.Hostname(), Port: port, Database: "acm_test", User: u.User.Username(), Password: password, Options: query.Encode(),
		TestRole: &pgtestdb.Role{Username: u.User.Username(), Password: password},
	}
	if conf.User == "" {
		t.Fatal("test database URL must include a PostgreSQL user")
	}
	instance := pgtestdb.Custom(t, conf, pgtestdb.NoopMigrator{})
	u.Path = "/" + instance.Database
	db, err := gorm.Open(postgres.Open(u.String()), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal("cannot open PostgreSQL test database")
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
	if db.Migrator().CurrentDatabase() != instance.Database || instance.Database == "acm_test" {
		t.Fatal("test database not isolated")
	}
	return u.String(), db
}
