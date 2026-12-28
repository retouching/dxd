// Package database holds all the SQL of dxd, for SQLite and Postgres.
package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
)

const (
	slowQuery          = 500 * time.Millisecond
	maxConnections     = 25
	connectionLifetime = 30 * time.Minute
)

var (
	// ErrNotFound is returned when a row does not exist.
	ErrNotFound = errors.New("row not found")
	// ErrDuplicate is returned when a unique value is already used.
	ErrDuplicate = errors.New("value already used")
)

// DB gives access to the database.
type DB struct {
	bun *bun.DB
	log *slog.Logger

	sqlite    string       // path of the SQLite file, empty with Postgres
	vfs       string       // name of the VFS that encrypts this file
	forgetKey func() error // removes this VFS
}

// Open connects to a sqlite:// or postgres:// URL. The master key encrypts the SQLite file.
func Open(ctx context.Context, address string, masterKey []byte, log *slog.Logger) (*DB, error) {
	db := &DB{log: log}
	path, ok, err := sqlitePath(address)
	if err != nil {
		return nil, err
	}
	if ok {
		if err := db.openSQLite(path, masterKey); err != nil {
			return nil, err
		}
	} else {
		settings, err := pgx.ParseConfig(address)
		if err != nil {
			return nil, errors.New("invalid postgres URL") // the cause can hold the password
		}
		settings.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
		pool := stdlib.OpenDB(*settings)
		pool.SetMaxOpenConns(maxConnections)
		pool.SetConnMaxLifetime(connectionLifetime)
		db.bun = bun.NewDB(pool, pgdialect.New())
	}
	if err := db.connect(ctx); err != nil {
		return nil, errors.Join(fmt.Errorf("connect to the database: %w", err), db.Close())
	}
	return db, nil
}

func (db *DB) connect(ctx context.Context) error {
	db.bun = db.bun.WithQueryHook(&queryLog{log: db.log})
	if db.sqlite != "" {
		return db.checkKey(ctx)
	}
	return db.Ping(ctx)
}

// Ping checks the connection.
func (db *DB) Ping(ctx context.Context) error { return db.bun.PingContext(ctx) }

// Close closes the connections.
func (db *DB) Close() error {
	if err := db.bun.Close(); err != nil || db.forgetKey == nil {
		return err
	}
	forget := db.forgetKey
	db.forgetKey = nil
	return forget()
}

// transaction runs a function in a transaction. Inside, only its own tx can be used: SQLite has a single connection.
// Every transaction changes or locks the settings first, then an account, a storage, and the other rows. In another order, two of them can
// wait for each other, and Postgres stops one with an error.
func (db *DB) transaction(ctx context.Context, run func(ctx context.Context, tx bun.Tx) error) error {
	return db.bun.RunInTx(ctx, nil, run)
}

// lockRow locks the selected row until the end of the transaction. An SQLite transaction already locks the database.
func (db *DB) lockRow(query *bun.SelectQuery) *bun.SelectQuery {
	if db.sqlite == "" {
		return query.For("UPDATE")
	}
	return query
}

// inOrder selects rows to change, and locks them in the order of their IDs until the end of the transaction. Two statements that lock the
// same rows in different orders can wait for each other.
func (db *DB) inOrder(query *bun.SelectQuery) *bun.SelectQuery {
	return db.lockRow(query.Column("id").Order("id"))
}

// keepRows prevents the deletion of the selected rows until the end of the transaction, but not their other changes.
func (db *DB) keepRows(query *bun.SelectQuery) *bun.SelectQuery {
	if db.sqlite == "" {
		return query.For("KEY SHARE")
	}
	return query
}

// changed returns ErrNotFound when a query changed no row.
func changed(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return ErrNotFound
	}
	return nil
}

// found turns the error of an empty result into ErrNotFound.
func found(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// Page is a part of a list.
type Page struct {
	Number int64
	Size   int64
	Search string // words that the names must have, for files, albums and accounts
}

func (p Page) apply(query *bun.SelectQuery) *bun.SelectQuery {
	return query.Limit(p.Size).Offset((p.Number - 1) * p.Size)
}

// queryLog logs slow and failed queries without their values.
type queryLog struct{ log *slog.Logger }

func (*queryLog) BeforeQuery(ctx context.Context, _ *bun.QueryEvent) context.Context { return ctx }

func (q *queryLog) AfterQuery(ctx context.Context, event *bun.QueryEvent) {
	duration := time.Since(event.StartTime)
	// Once a context is cancelled, its transaction is already rolled back, so another rollback fails.
	cancelled := errors.Is(event.Err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled)
	failed := event.Err != nil && !errors.Is(event.Err, sql.ErrNoRows) && !cancelled
	if !failed && duration < slowQuery {
		return
	}
	table := ""
	if model, ok := event.Model.(bun.TableModel); ok && model.Table() != nil {
		table = model.Table().Name
	}
	attributes := []slog.Attr{slog.String("operation", event.Operation()), slog.String("table", table), slog.Duration("duration", duration)}
	if failed {
		q.log.LogAttrs(ctx, slog.LevelError, "query failed", attributes...)
		return
	}
	q.log.LogAttrs(ctx, slog.LevelWarn, "slow query", attributes...)
}
