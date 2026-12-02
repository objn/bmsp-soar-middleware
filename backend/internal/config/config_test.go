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

func TestFrontendOrigin(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PORT", "8080")
	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	t.Setenv("FRONTEND_PORT", "5173")
	t.Setenv("FRONTEND_ORIGIN", "")
	cfg, err := Load()
	if err != nil || cfg.FrontendOrigin != "http://localhost:5173" {
		t.Fatal("frontend origin fallback does not match FRONTEND_PORT")
	}
	for _, origin := range []string{"https://example.com/path", "https://example.com?x=1", "https://user:password@example.com", "javascript:alert(1)", "invalid"} {
		t.Setenv("FRONTEND_ORIGIN", origin)
		if _, err := Load(); err == nil {
			t.Fatalf("invalid origin accepted: %s", origin)
		}
	}
	t.Setenv("FRONTEND_ORIGIN", "https://app.example.com/")
	cfg, err = Load()
	if err != nil || cfg.FrontendOrigin != "https://app.example.com" {
		t.Fatal("explicit origin was not accepted")
	}
}
