package config

import "testing"

func TestMaxConnectionsEnvOverride(t *testing.T) {
	t.Setenv("HILI_DATABASE_URL", "postgres://app@127.0.0.1/db")
	t.Setenv("HILI_DATABASE_ADMIN_URL", "postgres://admin@127.0.0.1/db")
	t.Setenv("HILI_JWT_SECRET", "test-secret-that-is-long-enough-for-hs256")
	t.Setenv("HILI_DATABASE_MAX_CONNS", "1")

	cfg, err := Load("")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Database.MaxConns != 1 {
		t.Fatalf("max conns = %d", cfg.Database.MaxConns)
	}

	t.Setenv("HILI_DATABASE_MAX_CONNS", "0")
	cfg, err = Load("")
	if err != nil {
		t.Fatalf("load zero: %v", err)
	}
	if cfg.Database.MaxConns != 20 {
		t.Fatalf("zero should keep default, got %d", cfg.Database.MaxConns)
	}
}
