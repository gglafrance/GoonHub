package postgres

import (
	"context"
	"net/url"
	"os"
	"strconv"
	"testing"
	"time"

	"goonhub/internal/config"
)

// testDatabaseConfig turns GOONHUB_TEST_POSTGRES_DSN (a postgres:// URL) into the app's
// database config, so the pool is opened with the app's own DSN.
func testDatabaseConfig(t *testing.T) config.DatabaseConfig {
	t.Helper()
	raw := os.Getenv("GOONHUB_TEST_POSTGRES_DSN")
	if raw == "" {
		t.Skip("set GOONHUB_TEST_POSTGRES_DSN to run the connection pool integration tests")
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse GOONHUB_TEST_POSTGRES_DSN: %v", err)
	}
	port := 5432
	if p := u.Port(); p != "" {
		if port, err = strconv.Atoi(p); err != nil {
			t.Fatalf("port: %v", err)
		}
	}
	password, _ := u.User.Password()
	sslmode := u.Query().Get("sslmode")
	if sslmode == "" {
		sslmode = "disable"
	}
	return config.DatabaseConfig{
		Host:            u.Hostname(),
		Port:            port,
		User:            u.User.Username(),
		Password:        password,
		DBName:          u.Path[1:],
		SSLMode:         sslmode,
		MaxOpenConns:    4,
		MaxIdleConns:    4,
		ConnMaxIdleTime: time.Minute,
	}
}

// jitOfConnections holds n pool connections at once (so they are n distinct server sessions)
// and returns the jit setting of each.
func jitOfConnections(t *testing.T, dbCfg config.DatabaseConfig, n int) []string {
	t.Helper()
	db, err := openPool(&config.Config{Database: dbCfg, Log: config.LogConfig{Level: "silent"}})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	ctx := context.Background()
	values := make([]string, 0, n)
	pids := map[int]bool{}
	for i := 0; i < n; i++ {
		conn, err := sqlDB.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		var jit string
		var pid int
		if err := conn.QueryRowContext(ctx, "SELECT current_setting('jit'), pg_backend_pid()").Scan(&jit, &pid); err != nil {
			t.Fatal(err)
		}
		pids[pid] = true
		values = append(values, jit)
	}
	if len(pids) != n {
		t.Fatalf("expected %d distinct sessions, got %d", n, len(pids))
	}
	return values
}

// jit=off (the default) is a runtime parameter of every connection of the app's pool.
func TestOpenPoolDisablesJIT(t *testing.T) {
	dbCfg := testDatabaseConfig(t)
	for i, jit := range jitOfConnections(t, dbCfg, 4) {
		if jit != "off" {
			t.Errorf("connection %d: jit = %q, want off", i, jit)
		}
	}
}

// database.jit: true keeps the server's own setting (the connections don't set jit).
func TestOpenPoolKeepsServerJITWhenEnabled(t *testing.T) {
	dbCfg := testDatabaseConfig(t)
	dbCfg.JIT = true
	db, err := openPool(&config.Config{Database: dbCfg, Log: config.LogConfig{Level: "silent"}})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	var source string
	if err := db.Raw("SELECT source FROM pg_settings WHERE name = 'jit'").Scan(&source).Error; err != nil {
		t.Fatal(err)
	}
	if source == "client" {
		t.Errorf("jit set by the connection (source %q), want the server setting", source)
	}
}
