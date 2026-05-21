package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadRequiresSessionSecretLength(t *testing.T) {
	clearConfigEnv(t)
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	err := os.WriteFile(envPath, []byte(strings.Join([]string{
		"pg_host=127.0.0.1",
		"pg_port=5432",
		"pg_user=postgres",
		"pg_password=postgres",
		"pg_database=simple_mq",
		"invite_code=invite",
		"session_secret=short",
	}, "\n")), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	_, err = Load(envPath)
	if err == nil || !strings.Contains(err.Error(), "session_secret") {
		t.Fatalf("expected session_secret validation error, got %v", err)
	}
}

func TestLoadEnvironmentOverridesDotEnv(t *testing.T) {
	clearConfigEnv(t)
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	err := os.WriteFile(envPath, []byte(strings.Join([]string{
		"pg_host=127.0.0.1",
		"pg_port=5432",
		"pg_user=postgres",
		"pg_password=postgres",
		"pg_database=simple_mq",
		"invite_code=invite",
		"session_secret=abcdefghijklmnopqrstuvwxyz123456",
	}, "\n")), 0o600)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("public_addr", ":9090")

	cfg, err := Load(envPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PublicAddr != ":9090" {
		t.Fatalf("expected env override, got %s", cfg.PublicAddr)
	}
	if cfg.InternalAddr != "127.0.0.1:8081" {
		t.Fatalf("expected default internal addr, got %s", cfg.InternalAddr)
	}
}

func clearConfigEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"pg_host",
		"pg_port",
		"pg_user",
		"pg_password",
		"pg_database",
		"pg_sslmode",
		"invite_code",
		"session_secret",
		"public_addr",
		"internal_addr",
		"cookie_secure",
		"auto_migrate",
	} {
		value, existed := os.LookupEnv(key)
		_ = os.Unsetenv(key)
		t.Cleanup(func() {
			if existed {
				_ = os.Setenv(key, value)
			} else {
				_ = os.Unsetenv(key)
			}
		})
	}
}
