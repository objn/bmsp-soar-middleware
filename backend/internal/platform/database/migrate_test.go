package database

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"os"

	"strings"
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

func TestCustomerUpgradeOnlyBootstrapsFirstUserOnce(t *testing.T) {
	db := fixtureDB(t)
	legacy := strings.Split(schema, "-- Customer migration")[0]
	execSQL(t, db, legacy)
	execSQL(t, db, `INSERT INTO bmsp_middleware_users(email,name,password_hash,role,created_at) VALUES('first@example.com','First','unused','admin',NOW()-INTERVAL '1 day'),('second@example.com','Second','unused','admin',NOW())`)
	execSQL(t, db, `INSERT INTO bmsp_middleware_webhook_endpoints(name,token_hash) VALUES('legacy',repeat('a',32))`)
	for i := 0; i < 2; i++ {
		if err := Migrate(context.Background(), db); err != nil {
			t.Fatal(err)
		}
	}
	var special, regular int
	if err := db.QueryRow(`SELECT count(*) FILTER(WHERE customer_id='00000000-0000-4000-8000-000000000001'),count(*) FILTER(WHERE customer_id='00000000-0000-4000-8000-000000000002') FROM bmsp_middleware_users`).Scan(&special, &regular); err != nil {
		t.Fatal(err)
	}
	if special != 1 || regular != 1 {
		t.Fatal("upgrade granted extra BMSP membership")
	}
	var owner string
	if err := db.QueryRow(`SELECT customer_id FROM bmsp_middleware_webhook_endpoints`).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	if owner != "00000000-0000-4000-8000-000000000002" {
		t.Fatal("legacy resource has wrong customer")
	}
	execSQL(t, db, `INSERT INTO bmsp_middleware_customers(id,name) VALUES('00000000-0000-4000-8000-000000000003','Extra')`)
	execSQL(t, db, `INSERT INTO bmsp_middleware_user_customers(user_id,customer_id) SELECT id,'00000000-0000-4000-8000-000000000003' FROM bmsp_middleware_users WHERE email='second@example.com'`)
	if err := Migrate(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	var grants int
	if err := db.QueryRow(`SELECT count(*) FROM bmsp_middleware_user_customers`).Scan(&grants); err != nil || grants != 1 {
		t.Fatal("migration changed existing customer access grants")
	}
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
