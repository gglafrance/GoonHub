package config

import (
	"strings"
	"testing"
	"time"
)

func TestDatabaseDefaults(t *testing.T) {
	cfg, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Database.JIT {
		t.Error("database.jit should default to false")
	}
	if cfg.Database.MaxIdleConns != cfg.Database.MaxOpenConns {
		t.Errorf("max_idle_conns = %d, want max_open_conns (%d)", cfg.Database.MaxIdleConns, cfg.Database.MaxOpenConns)
	}
	if cfg.Database.ConnMaxIdleTime != 5*time.Minute {
		t.Errorf("conn_max_idle_time = %s, want 5m", cfg.Database.ConnMaxIdleTime)
	}

	t.Setenv("GOONHUB_DATABASE_JIT", "true")
	cfg, err = Load("")
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Database.JIT {
		t.Error("GOONHUB_DATABASE_JIT=true should enable the JIT")
	}
}

func TestDatabaseDSNJIT(t *testing.T) {
	d := DatabaseConfig{Host: "db", Port: 5432, User: "u", Password: "p", DBName: "n", SSLMode: "disable"}
	if dsn := d.DSN(); !strings.HasSuffix(dsn, " jit=off") {
		t.Errorf("DSN without JIT = %q, want a jit=off runtime parameter", dsn)
	}
	d.JIT = true
	if dsn := d.DSN(); strings.Contains(dsn, "jit") {
		t.Errorf("DSN with JIT = %q, want the server setting (no jit parameter)", dsn)
	}
}
