// Package testdb isolates each integration test in its own PostgreSQL schema.
package testdb

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"net/url"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func New(t *testing.T) (string, *sql.DB) {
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
	var id [12]byte
	if _, err := rand.Read(id[:]); err != nil {
		t.Fatal(err)
	}
	name := "acm_test_" + hex.EncodeToString(id[:])
	query.Set("search_path", name)
	u.RawQuery = query.Encode()
	db, err := sql.Open("pgx", u.String())
	if err != nil {
		t.Fatal("invalid PostgreSQL test configuration")
	}
	t.Cleanup(func() { db.Close() })
	var database, schema string
	if db.QueryRow("SELECT current_database()").Scan(&database) != nil || database != "acm_test" {
		t.Fatal("cannot verify dedicated acm_test database")
	}
	if _, err = db.Exec("CREATE SCHEMA " + name); err != nil {
		t.Fatal("could not create temporary schema")
	}
	t.Cleanup(func() {
		if _, err := db.Exec("DROP SCHEMA " + name + " CASCADE"); err != nil {
			t.Error("could not clean up test schema", name)
		}
	})
	if db.QueryRow("SELECT current_schema()").Scan(&schema) != nil || schema != name {
		t.Fatal("test schema not isolated")
	}
	return u.String(), db
}
