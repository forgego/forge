package config

import (
	"io"
	"strings"
	"testing"
)

func TestEnvName(t *testing.T) {
	t.Run("GosazOnly", func(t *testing.T) {
		t.Setenv("GOSAZ_DATABASE_HOST", "gosaz-host")
		resetDeprecationWarning(io.Discard)
		if got := envName("DATABASE_HOST"); got != "GOSAZ_DATABASE_HOST" {
			t.Errorf("envName(\"DATABASE_HOST\") = %q, want %q", got, "GOSAZ_DATABASE_HOST")
		}
	})
	t.Run("ForgeOnly", func(t *testing.T) {
		t.Setenv("FORGE_DATABASE_HOST", "forge-host")
		resetDeprecationWarning(io.Discard)
		if got := envName("DATABASE_HOST"); got != "FORGE_DATABASE_HOST" {
			t.Errorf("envName(\"DATABASE_HOST\") = %q, want %q", got, "FORGE_DATABASE_HOST")
		}
	})
	t.Run("BothSet_GosazWins", func(t *testing.T) {
		t.Setenv("GOSAZ_DATABASE_HOST", "gosaz-host")
		t.Setenv("FORGE_DATABASE_HOST", "forge-host")
		resetDeprecationWarning(io.Discard)
		if got := envName("DATABASE_HOST"); got != "GOSAZ_DATABASE_HOST" {
			t.Errorf("envName(\"DATABASE_HOST\") = %q, want %q", got, "GOSAZ_DATABASE_HOST")
		}
	})
	t.Run("NeitherSet", func(t *testing.T) {
		resetDeprecationWarning(io.Discard)
		if got := envName("DATABASE_HOST"); got != "GOSAZ_DATABASE_HOST" {
			t.Errorf("envName(\"DATABASE_HOST\") = %q, want %q", got, "GOSAZ_DATABASE_HOST")
		}
	})
}

func TestLookupEnv(t *testing.T) {
	t.Run("GosazOnly", func(t *testing.T) {
		t.Setenv("GOSAZ_DATABASE_HOST", "gosaz-host")
		resetDeprecationWarning(io.Discard)
		v, ok := LookupEnv("DATABASE_HOST")
		if !ok || v != "gosaz-host" {
			t.Fatalf("LookupEnv(\"DATABASE_HOST\") = %q, %v; want \"gosaz-host\", true", v, ok)
		}
	})
	t.Run("ForgeOnly", func(t *testing.T) {
		t.Setenv("FORGE_DATABASE_HOST", "forge-host")
		resetDeprecationWarning(io.Discard)
		v, ok := LookupEnv("DATABASE_HOST")
		if !ok || v != "forge-host" {
			t.Fatalf("LookupEnv(\"DATABASE_HOST\") = %q, %v; want \"forge-host\", true", v, ok)
		}
	})
	t.Run("BothSet_GosazWins", func(t *testing.T) {
		t.Setenv("GOSAZ_DATABASE_HOST", "gosaz-host")
		t.Setenv("FORGE_DATABASE_HOST", "forge-host")
		resetDeprecationWarning(io.Discard)
		v, ok := LookupEnv("DATABASE_HOST")
		if !ok || v != "gosaz-host" {
			t.Fatalf("LookupEnv(\"DATABASE_HOST\") = %q, %v; want \"gosaz-host\", true", v, ok)
		}
	})
	t.Run("NeitherSet", func(t *testing.T) {
		resetDeprecationWarning(io.Discard)
		v, ok := LookupEnv("DATABASE_HOST")
		if ok || v != "" {
			t.Fatalf("LookupEnv(\"DATABASE_HOST\") = %q, %v; want \"\", false", v, ok)
		}
	})
}

func TestGetenv_WrapsLookupEnv(t *testing.T) {
	resetDeprecationWarning(io.Discard)
	t.Setenv("GOSAZ_SERVER_PORT", "9999")
	if v := Getenv("SERVER_PORT"); v != "9999" {
		t.Errorf("Getenv(\"SERVER_PORT\") = %q, want %q", v, "9999")
	}
}

func TestLookupEnv_DeprecationWarningLoggedOnce(t *testing.T) {
	t.Setenv("FORGE_DATABASE_HOST", "a")
	t.Setenv("FORGE_SERVER_PORT", "b")
	var buf strings.Builder
	resetDeprecationWarning(&buf)

	LookupEnv("DATABASE_HOST")
	LookupEnv("SERVER_PORT")
	LookupEnv("NONEXISTENT_FORGE_ONLY") // neither set, no warning

	out := buf.String()
	if !strings.Contains(out, "FORGE_DATABASE_HOST") {
		t.Errorf("warning did not mention FORGE_DATABASE_HOST: %q", out)
	}
	if !strings.Contains(out, "FORGE_SERVER_PORT") {
		t.Errorf("warning did not mention FORGE_SERVER_PORT: %q", out)
	}
	count := strings.Count(out, "deprecated environment variables")
	if count != 1 {
		t.Errorf("expected exactly 1 warning log, got %d", count)
	}
}

func TestNewConfig_ForgeDatabaseHostFallback(t *testing.T) {
	resetDeprecationWarning(io.Discard)
	t.Setenv("FORGE_DATABASE_HOST", "a")
	cfg := NewConfig()
	if got := cfg.GetString("database.host", ""); got != "a" {
		t.Errorf("database.host = %q, want %q", got, "a")
	}
}

func TestNewConfig_GosazDatabaseHostWins(t *testing.T) {
	resetDeprecationWarning(io.Discard)
	t.Setenv("FORGE_DATABASE_HOST", "a")
	t.Setenv("GOSAZ_DATABASE_HOST", "b")
	cfg := NewConfig()
	if got := cfg.GetString("database.host", ""); got != "b" {
		t.Errorf("database.host = %q, want %q", got, "b")
	}
}

func TestNewConfig_SecuritySecretKeyViaForge(t *testing.T) {
	resetDeprecationWarning(io.Discard)
	t.Setenv("FORGE_SECURITY_SECRET_KEY", "forge-secret")
	cfg := NewConfig()
	if got := cfg.GetString("security.secret_key", ""); got != "forge-secret" {
		t.Errorf("security.secret_key = %q, want %q", got, "forge-secret")
	}
}

func TestNewConfig_SecuritySecretKeyViaGosaz(t *testing.T) {
	resetDeprecationWarning(io.Discard)
	t.Setenv("FORGE_SECURITY_SECRET_KEY", "forge-secret")
	t.Setenv("GOSAZ_SECURITY_SECRET_KEY", "gosaz-secret")
	cfg := NewConfig()
	if got := cfg.GetString("security.secret_key", ""); got != "gosaz-secret" {
		t.Errorf("security.secret_key = %q, want %q", got, "gosaz-secret")
	}
}

func TestNewConfig_ServerTrustedProxiesFromForge(t *testing.T) {
	resetDeprecationWarning(io.Discard)
	t.Setenv("FORGE_SERVER_TRUSTED_PROXIES", "10.0.0.0/8")
	cfg := NewConfig()
	if got := cfg.GetString("server.trusted_proxies", ""); got != "10.0.0.0/8" {
		t.Errorf("server.trusted_proxies = %q, want %q", got, "10.0.0.0/8")
	}
}

func TestNewConfig_ServerStoresFromGosaz(t *testing.T) {
	resetDeprecationWarning(io.Discard)
	t.Setenv("GOSAZ_SERVER_STORES", "database")
	cfg := NewConfig()
	if got := cfg.GetString("server.stores", ""); got != "database" {
		t.Errorf("server.stores = %q, want %q", got, "database")
	}
}
