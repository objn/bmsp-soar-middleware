package config

import (
	"os"
	"testing"
)

func TestLoadDotEnvAndOverride(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, key := range []string{"PORT", "DATABASE_URL"} {
		value, exists := os.LookupEnv(key)
		_ = os.Unsetenv(key)
		t.Cleanup(func() {
			if exists {
				_ = os.Setenv(key, value)
			} else {
				_ = os.Unsetenv(key)
			}
		})
	}
	if err := os.WriteFile(".env", []byte("PORT=8181\nDATABASE_URL=postgresql://app:password@localhost/test\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != "8181" {
		t.Fatalf("got PORT %s", cfg.Port)
	}
	t.Setenv("PORT", "9090")
	cfg, err = Load()
	if err != nil || cfg.Port != "9090" {
		t.Fatal("runtime environment must override .env")
	}
}

func TestInvalidConfig(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, tc := range []struct{ port, database string }{
		{"", "postgres://localhost/test"}, {"0", "postgres://localhost/test"},
		{"65536", "postgres://localhost/test"}, {"abc", "postgres://localhost/test"},
		{"8080", ""}, {"8080", "mysql://localhost/test"}, {"8080", "postgres:///test"},
	} {
		t.Run(tc.port+tc.database, func(t *testing.T) {
			t.Setenv("PORT", tc.port)
			t.Setenv("DATABASE_URL", tc.database)
			if _, err := Load(); err == nil {
				t.Fatal("expected configuration error")
			}
		})
	}
}
