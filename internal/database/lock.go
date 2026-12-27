package database

import (
	"context"
	"database/sql/driver"
	"errors"

	"github.com/uptrace/bun"
)

// ErrLocked is returned when another process holds the lock.
var ErrLocked = errors.New("another dxd process is using this database")

const lockMode = 0o600 // of the SQLite lock file

var errSessionEnding = errors.New("the lost session still holds the lock")

// Keys of the Postgres advisory locks: "dxd" in ASCII, then a number.
const (
	serverLock  int64 = 0x64786401
	cleanupLock int64 = 0x64786402
)

const (
	tryLock       = "SELECT pg_try_advisory_lock(?)"
	tryLockShared = "SELECT pg_try_advisory_lock_shared(?)"
)

// Text that identifies a Postgres session: Postgres uses process numbers again, but not with the same start time.
const sessionText = "pid::text || '/' || extract(epoch FROM backend_start)::text"

// ServerLock keeps other servers away from a database.
type ServerLock struct {
	db         *DB
	query      string
	connection *bun.Conn // holds the Postgres lock, nil once it is lost
	session    string    // Postgres session that took the lock
	file       func()    // releases the SQLite lock
}

// LockServer holds the database until Release is called. Shared locks can be held together, an exclusive one is alone.
func (db *DB) LockServer(ctx context.Context, shared bool) (*ServerLock, error) {
	lock := &ServerLock{db: db, query: tryLock}
	if shared {
		lock.query = tryLockShared
	}
	var err error
	if db.sqlite != "" {
		lock.file, err = lockFile(db.sqlite + ".lock")
	} else {
		err = lock.take(ctx)
	}
	if err != nil {
		return nil, err
	}
	return lock, nil
}

func (l *ServerLock) take(ctx context.Context) (err error) {
	l.connection, l.session, err = l.db.advisoryLock(ctx, l.query, serverLock)
	return err
}

// Check makes sure that the lock is still held. Postgres drops it with its connection, so Check takes it again if needed.
// It returns ErrLocked when another process took it. After any other error, a later call can succeed.
func (l *ServerLock) Check(ctx context.Context) error {
	if l.file != nil {
		return nil // the system keeps the lock as long as the process runs
	}
	if l.connection != nil {
		if l.connection.PingContext(ctx) == nil {
			return nil
		}
		unlock(l.connection)
		l.connection = nil
	}
	// After a network failure, Postgres can keep the lost session and its lock for hours.
	ended, err := l.db.endSession(ctx, l.session)
	if err != nil {
		return err
	}
	if err := l.take(ctx); !ended || !errors.Is(err, ErrLocked) {
		return err
	}
	return errSessionEnding
}

// Release lets other processes use the database.
func (l *ServerLock) Release() {
	if l.file != nil {
		l.file()
	}
	if l.connection != nil {
		unlock(l.connection)
	}
}

// LockCleanup makes sure that one process at a time runs the background deletion.
func (db *DB) LockCleanup(ctx context.Context) (release func(), err error) {
	if db.sqlite != "" {
		return func() {}, nil // LockServer already allows a single process
	}
	connection, _, err := db.advisoryLock(ctx, tryLock, cleanupLock)
	if err != nil {
		return nil, err
	}
	return func() { unlock(connection) }, nil
}

// advisoryLock keeps a connection: the lock ends with it, even after a crash.
func (db *DB) advisoryLock(ctx context.Context, query string, key int64) (_ *bun.Conn, session string, err error) {
	connection, err := db.bun.Conn(ctx)
	if err != nil {
		return nil, "", err
	}
	if err := connection.NewRaw("SELECT "+sessionText+" FROM pg_stat_activity WHERE pid = pg_backend_pid()").Scan(ctx, &session); err != nil {
		return nil, "", errors.Join(err, connection.Close())
	}
	var locked bool
	if err := connection.NewRaw(query, key).Scan(ctx, &locked); err != nil {
		return nil, "", errors.Join(err, connection.Close())
	}
	if !locked {
		return nil, "", errors.Join(ErrLocked, connection.Close())
	}
	return &connection, session, nil
}

// unlock drops a connection instead of returning it to the pool with its lock.
func unlock(connection *bun.Conn) {
	_ = connection.Raw(func(any) error { return driver.ErrBadConn })
	_ = connection.Close()
}

// endSession asks Postgres to close a session. It tells whether the session was still open.
func (db *DB) endSession(ctx context.Context, session string) (found bool, err error) {
	var ended []bool
	err = db.bun.NewRaw("SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE "+sessionText+" = ?", session).Scan(ctx, &ended)
	return len(ended) > 0, err
}
