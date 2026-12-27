package database

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/uptrace/bun"
)

func TestQueryLog(t *testing.T) {
	t.Parallel()
	ended, end := context.WithCancel(t.Context())
	end()
	late, stop := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer stop()
	for name, tt := range map[string]struct {
		ctx  context.Context
		err  error
		took time.Duration
		want string
	}{
		"success":                              {t.Context(), nil, 0, ""},
		"no row":                               {t.Context(), sql.ErrNoRows, 0, ""},
		"failure":                              {t.Context(), errors.New("no such table"), 0, "query failed"},
		"cancelled":                            {ended, context.Canceled, 0, ""},
		"rollback after the server stops":      {ended, sql.ErrTxDone, 0, ""},
		"rollback of a transaction that ended": {t.Context(), sql.ErrTxDone, 0, "query failed"},
		"too late":                             {late, context.DeadlineExceeded, 0, "query failed"},
		"slow":                                 {t.Context(), nil, 2 * slowQuery, "slow query"},
	} {
		var log bytes.Buffer
		hook := &queryLog{log: slog.New(slog.NewTextHandler(&log, nil))}
		hook.AfterQuery(tt.ctx, &bun.QueryEvent{Query: "ROLLBACK", StartTime: time.Now().Add(-tt.took), Err: tt.err})
		if got := log.String(); tt.want == "" && got != "" || !strings.Contains(got, tt.want) {
			t.Errorf("%s: log = %q; want %q", name, got, tt.want)
		}
	}
}
