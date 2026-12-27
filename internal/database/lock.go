package database

import (
	"context"
	"database/sql/driver"
	"errors"
)

// ErrLocked is returned when another process holds the lock.
var ErrLocked = errors.New("another dxd process is using this database")

// Keys of the Postgres advisory locks: "dxd" in ASCII, then a number.
const (
	serverLock  int64 = 0x64786401
	cleanupLock int64 = 0x64786402
)

// LockServer holds the database until release is called. Shared locks can be held together, an exclusive one is alone.
func (db *DB) LockServer(ctx context.Context, shared bool) (release func(), err error) {
	if db.sqlite != "" {
		return lockFile(db.sqlite + ".lock")
	}
	query := "SELECT pg_try_advisory_lock(?)"
	if shared {
		query = "SELECT pg_try_advisory_lock_shared(?)"
	}
	return db.advisoryLock(ctx, query, serverLock)
}

// LockCleanup makes sure that one process at a time runs the background deletion.
func (db *DB) LockCleanup(ctx context.Context) (release func(), err error) {
	if db.sqlite != "" {
		return func() {}, nil // LockServer already allows a single process
	}
	return db.advisoryLock(ctx, "SELECT pg_try_advisory_lock(?)", cleanupLock)
}

// advisoryLock keeps a connection: the lock ends with it, even after a crash.
func (db *DB) advisoryLock(ctx context.Context, query string, key int64) (release func(), err error) {
	connection, err := db.bun.Conn(ctx)
	if err != nil {
		return nil, err
	}
	var locked bool
	if err := connection.NewRaw(query, key).Scan(ctx, &locked); err != nil {
		return nil, errors.Join(err, connection.Close())
	}
	if !locked {
		return nil, errors.Join(ErrLocked, connection.Close())
	}
	return func() {
		// Drop the connection instead of returning it to the pool with its lock.
		_ = connection.Raw(func(any) error { return driver.ErrBadConn })
		_ = connection.Close()
	}, nil
}
