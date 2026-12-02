package database

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"os"

	"testing"
)

// Explicit test URL only. Every case runs in a unique, disposable schema.
func fixtureDB(t *testing.T) *sql.DB {
	t.Helper()
	url := os.Getenv("DATABASE_TEST_URL")
	if url == "" {
		t.Skip("set DATABASE_TEST_URL to run PostgreSQL initialization integration tests")
	}
	db, err := Open(url)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	data := make([]byte, 12)
	if _, err = rand.Read(data); err != nil {
		t.Fatal(err)
	}
	name := "bmsp_uuid_test_" + hex.EncodeToString(data)
	if _, err = db.Exec(`CREATE SCHEMA ` + name); err != nil {
		db.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Exec(`DROP SCHEMA ` + name + ` CASCADE`); db.Close() })
	if _, err = db.Exec(`SET search_path TO ` + name + `, public`); err != nil {
		t.Fatal(err)
	}
	return db
}

func execSQL(t *testing.T, db *sql.DB, query string) {
	t.Helper()
	if _, err := db.Exec(query); err != nil {
		t.Fatal(err)
	}
}

func assertUUID(t *testing.T, db *sql.DB) string {
	t.Helper()
	var id, dataType string
	if err := db.QueryRow(`SELECT id::text, pg_typeof(id)::text FROM bmsp_middleware_webhook_endpoints LIMIT 1`).Scan(&id, &dataType); err != nil {
		t.Fatal(err)
	}
	if dataType != "uuid" || len(id) != 36 || id[14] != '4' {
		t.Fatalf("expected UUID v4, got %q (%s)", id, dataType)
	}
	return id
}

func TestFreshInitialization(t *testing.T) {
	db := fixtureDB(t)
	// The init file alone must support a completely empty schema, and reruns.
	execSQL(t, db, schema)
	execSQL(t, db, schema)
	execSQL(t, db, `INSERT INTO bmsp_middleware_webhook_endpoints(name,token_hash) VALUES('fresh',repeat('a',32))`)
	id := assertUUID(t, db)
	execSQL(t, db, `INSERT INTO bmsp_middleware_webhook_samples(endpoint_id,request_method,body) SELECT id,'POST','{"event":"saved"}'::bytea FROM bmsp_middleware_webhook_endpoints`)
	for i := 0; i < 2; i++ {
		if err := Migrate(context.Background(), db); err != nil {
			t.Fatal(err)
		}
	}
	if assertUUID(t, db) != id {
		t.Fatal("startup changed an existing UUID")
	}
	var name, token, body string
	if err := db.QueryRow(`SELECT e.name,btrim(e.token_hash::text),convert_from(s.body,'UTF8') FROM bmsp_middleware_webhook_endpoints e JOIN bmsp_middleware_webhook_samples s ON s.endpoint_id=e.id`).Scan(&name, &token, &body); err != nil {
		t.Fatal(err)
	}
	if name != "fresh" || token != "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" || body != `{"event":"saved"}` {
		t.Fatal("repeated initialization changed existing config or sample")
	}
}
