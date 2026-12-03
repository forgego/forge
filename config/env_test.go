package config

import "testing"

func TestEnvName(t *testing.T) {
	if got := envName("DATABASE_HOST"); got != "GOSAZ_DATABASE_HOST" {
		t.Errorf("envName(\"DATABASE_HOST\") = %q, want %q", got, "GOSAZ_DATABASE_HOST")
	}
}

func TestLookupEnv(t *testing.T) {
	t.Setenv("GOSAZ_DATABASE_HOST", "gosaz-host")

	v, ok := LookupEnv("DATABASE_HOST")
	if !ok || v != "gosaz-host" {
		t.Fatalf("LookupEnv(\"DATABASE_HOST\") = %q, %v; want \"gosaz-host\", true", v, ok)
	}
}

func TestLookupEnvUnset(t *testing.T) {
	v, ok := LookupEnv("NONEXISTENT_DATABASE_HOST")
	if ok || v != "" {
		t.Fatalf("LookupEnv(\"NONEXISTENT_DATABASE_HOST\") = %q, %v; want \"\", false", v, ok)
	}
}

func TestGetenv(t *testing.T) {
	t.Setenv("GOSAZ_SERVER_PORT", "9999")
	if v := Getenv("SERVER_PORT"); v != "9999" {
		t.Errorf("Getenv(\"SERVER_PORT\") = %q, want %q", v, "9999")
	}
}

func TestNewConfigReadsGosazEnvironment(t *testing.T) {
	t.Setenv("GOSAZ_DATABASE_HOST", "db.internal")
	t.Setenv("GOSAZ_SECURITY_SECRET_KEY", "explicit-gosaz-secret")
	t.Setenv("GOSAZ_SERVER_TRUSTED_PROXIES", "10.0.0.0/8")

	cfg := NewConfig()
	if got := cfg.GetString("database.host", ""); got != "db.internal" {
		t.Errorf("database.host = %q, want %q", got, "db.internal")
	}
	if got := cfg.GetString("security.secret_key", ""); got != "explicit-gosaz-secret" {
		t.Errorf("security.secret_key = %q, want %q", got, "explicit-gosaz-secret")
	}
	if got := cfg.GetString("server.trusted_proxies", ""); got != "10.0.0.0/8" {
		t.Errorf("server.trusted_proxies = %q, want %q", got, "10.0.0.0/8")
	}
}
