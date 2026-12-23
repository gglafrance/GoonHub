package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

type lines struct{ out []string }

func (l *lines) Printf(format string, args ...any) {
	l.out = append(l.out, fmt.Sprintf(format, args...))
}

func TestGormLogger(t *testing.T) {
	sql := func() (string, int64) { return "SELECT 1", 0 }
	for _, c := range []struct {
		name  string
		level gormlogger.LogLevel
		age   time.Duration
		err   error
		want  string
	}{
		{"no row", gormlogger.Warn, 0, gorm.ErrRecordNotFound, ""},
		{"error", gormlogger.Warn, 0, errors.New("connection refused"), "connection refused"},
		{"slow", gormlogger.Warn, time.Second, nil, "SLOW SQL"},
		{"slow without a row", gormlogger.Warn, time.Second, gorm.ErrRecordNotFound, "SLOW SQL"},
		{"fast", gormlogger.Warn, 0, nil, ""},
		{"debug", gormlogger.Info, 0, nil, "SELECT 1"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var w lines
			newGormLogger(&w, c.level).Trace(context.Background(), time.Now().Add(-c.age), sql, c.err)
			got := strings.Join(w.out, "\n")
			if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
				t.Fatalf("logged %q, want %q", got, c.want)
			}
		})
	}
}
