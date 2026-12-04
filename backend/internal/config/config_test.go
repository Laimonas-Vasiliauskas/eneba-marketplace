package config

import (
	"net/url"
	"testing"
)

func TestLoadUsesLocalDefaults(t *testing.T) {
	for _, name := range []string{"DATABASE_URL", "DB_HOST", "DB_PORT", "DB_USER", "DB_PASSWORD", "DB_NAME", "DB_SSLMODE", "SERVER_ADDR", "CORS_ORIGINS"} {
		t.Setenv(name, "")
	}

	got, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if got.DBHost != "localhost" || got.DBPort != 5432 || got.DBUser != "eneba_user" || got.DBPassword != "eneba_pass" || got.DBName != "eneba_db" {
		t.Fatalf("unexpected database defaults: %+v", got)
	}
	if got.ServerAddr != ":8080" || len(got.CORSOrigins) != 2 {
		t.Fatalf("unexpected server defaults: %+v", got)
	}

	parsed, err := url.Parse(got.PostgreSQLURL())
	if err != nil {
		t.Fatalf("PostgreSQLURL() is invalid: %v", err)
	}
	if parsed.User.Username() != "eneba_user" || parsed.Path != "/eneba_db" || parsed.Query().Get("sslmode") != "disable" {
		t.Fatalf("unexpected PostgreSQL URL: %s", parsed.Redacted())
	}
}

func TestLoadRejectsInvalidDatabasePort(t *testing.T) {
	t.Setenv("DB_PORT", "not-a-port")
	if _, err := Load(); err == nil {
		t.Fatal("Load() accepted an invalid DB_PORT")
	}
}