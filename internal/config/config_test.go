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

func TestTrustedProxiesAndBaseURLValidation(t *testing.T) {
	valid := Default()
	valid.Database.URL = "postgres://app@127.0.0.1/db"
	valid.Database.AdminURL = "postgres://admin@127.0.0.1/db"
	valid.Auth.JWTSecret = "test-secret-that-is-long-enough-for-hs256"
	valid.Server.TrustedProxies = []string{"127.0.0.1", "10.0.0.0/8", "::1"}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid config: %v", err)
	}

	badProxy := valid
	badProxy.Server.TrustedProxies = []string{"not-an-ip"}
	if err := badProxy.Validate(); err == nil {
		t.Fatal("invalid trusted proxy accepted")
	}

	badBase := valid
	badBase.Server.BaseURL = "javascript:alert(1)"
	if err := badBase.Validate(); err == nil {
		t.Fatal("invalid base_url accepted")
	}
	badBase.Server.BaseURL = "https://user:pass@example.test"
	if err := badBase.Validate(); err == nil {
		t.Fatal("base_url with credentials accepted")
	}

	logMode := valid
	logMode.Mail.Mode = "log"
	logMode.Server.Mode = "release"
	if err := logMode.Validate(); err == nil {
		t.Fatal("release mail log mode accepted")
	}
	logMode.Server.Mode = "debug"
	if err := logMode.Validate(); err != nil {
		t.Fatalf("debug mail log mode rejected: %v", err)
	}
}

func TestTrustedProxiesEnvOverride(t *testing.T) {
	t.Setenv("HILI_DATABASE_URL", "postgres://app@127.0.0.1/db")
	t.Setenv("HILI_DATABASE_ADMIN_URL", "postgres://admin@127.0.0.1/db")
	t.Setenv("HILI_JWT_SECRET", "test-secret-that-is-long-enough-for-hs256")
	t.Setenv("HILI_TRUSTED_PROXIES", "127.0.0.1, 172.16.0.0/12")
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(cfg.Server.TrustedProxies) != 2 || cfg.Server.TrustedProxies[1] != "172.16.0.0/12" {
		t.Fatalf("trusted proxies = %#v", cfg.Server.TrustedProxies)
	}
}
