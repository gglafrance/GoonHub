package postgres

import (
	"fmt"
	"log"
	"os"
	"time"

	"goonhub/internal/config"
	"goonhub/internal/infrastructure/logging"
	"goonhub/internal/infrastructure/persistence/migrator"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func gormLogLevel(cfg *config.Config) gormlogger.LogLevel {
	switch cfg.Log.Level {
	case "debug":
		return gormlogger.Info
	case "error":
		return gormlogger.Error
	case "silent":
		return gormlogger.Silent
	default:
		return gormlogger.Warn
	}
}

// newGormLogger is gorm's default logger (errors, statements over 200 ms, every statement in
// debug) without the "record not found" lines: a First or Take without a row is an answer the
// callers handle, not an error of the database. They still receive gorm.ErrRecordNotFound.
func newGormLogger(w gormlogger.Writer, level gormlogger.LogLevel) gormlogger.Interface {
	return gormlogger.New(w, gormlogger.Config{
		SlowThreshold:             200 * time.Millisecond,
		LogLevel:                  level,
		IgnoreRecordNotFoundError: true,
		Colorful:                  true,
	})
}

// openPool opens the app's connection pool (DSN runtime parameters such as jit, pool limits).
func openPool(cfg *config.Config) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(cfg.Database.DSN()), &gorm.Config{
		Logger: newGormLogger(log.New(os.Stdout, "\r\n", log.LstdFlags), gormLogLevel(cfg)),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to connect to postgres: %w", err)
	}

	if err := registerSceneColumns(db); err != nil {
		return nil, fmt.Errorf("failed to register scene column callback: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("failed to get underlying sql.DB: %w", err)
	}

	sqlDB.SetMaxOpenConns(cfg.Database.MaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.Database.MaxIdleConns)
	sqlDB.SetConnMaxIdleTime(cfg.Database.ConnMaxIdleTime)
	return db, nil
}

func NewDB(cfg *config.Config, logger *logging.Logger) (*gorm.DB, error) {
	db, err := openPool(cfg)
	if err != nil {
		return nil, err
	}

	// Run migrations (own connection, lib/pq URL: the app's runtime parameters don't apply)
	migrationDSN := fmt.Sprintf(
		"postgres://%s:%s@%s:%d/%s?sslmode=%s",
		cfg.Database.User, cfg.Database.Password,
		cfg.Database.Host, cfg.Database.Port,
		cfg.Database.DBName, cfg.Database.SSLMode,
	)

	if err := migrator.Run(migrationDSN); err != nil {
		return nil, fmt.Errorf("failed to run migrations: %w", err)
	}

	logger.Info("PostgreSQL connected and migrations applied")

	return db, nil
}
