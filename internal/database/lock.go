package database

import (
	"context"
	"crypto/sha256"
	"database/sql/driver"
	"encoding/binary"
	"errors"
	"fmt"
	"time"

	"github.com/uptrace/bun"
)

// ErrLocked is returned when another process holds the lock.
var ErrLocked = errors.New("another dxd process is using this database")

const (
	lockSuffix = ".lock" // of the SQLite lock file
	lockMode   = 0o600
)

var errSessionEnding = errors.New("the lost session still holds the lock")

// Keys of the Postgres advisory locks: "dxd" in ASCII, then a number.
const (
	serverLock  int64 = 0x64786401
	cleanupLock int64 = 0x64786402
	joinLock    int64 = 0x64786403 // held while a server joins its group
	groupClass  int64 = 0x64786404 // first half of the key of a group, the second one is its number
)

const joinTimeout = 5 * time.Second // joining a group takes a few queries

const (
	tryLock       = "SELECT pg_try_advisory_lock(?)"
	tryLockShared = "SELECT pg_try_advisory_lock_shared(?)"
)

// Text that identifies a Postgres session: Postgres uses process numbers again, but not with the same start time.
const sessionText = "pid::text || '/' || extract(epoch FROM backend_start)::text"

// Postgres shows the two halves of a key as unsigned numbers. The locks of other databases are in the same list.
const otherGroups = `SELECT EXISTS (
	SELECT FROM pg_locks
	WHERE locktype = 'advisory' AND database = (SELECT oid FROM pg_database WHERE datname = current_database())
		AND objsubid = 2 AND classid::bigint = ? AND objid::bigint <> ?
)`

// ServerLock keeps other servers away from a database.
type ServerLock struct {
	db         *DB
	group      string    // empty for a server that is alone
	connection *bun.Conn // holds the Postgres lock, nil once it is lost
	session    string    // Postgres session that took the lock
	file       func()    // releases the SQLite lock
}

// LockServer holds the database until Release is called. Servers of the same group can hold it together on Postgres. A server without
// a group is alone.
func (db *DB) LockServer(ctx context.Context, group string) (*ServerLock, error) {
	lock := &ServerLock{db: db, group: group}
	var err error
	if db.sqlite != "" {
		lock.file, err = lockFile(db.sqlite + lockSuffix)
	} else {
		err = lock.take(ctx)
	}
	if err != nil {
		return nil, err
	}
	return lock, nil
}

func (l *ServerLock) take(ctx context.Context) (err error) {
	query := tryLock
	if l.group != "" {
		query = tryLockShared
	}
	connection, session, err := l.db.advisoryLock(ctx, query, serverLock)
	l.session = session
	if err != nil {
		return err
	}
	if l.group != "" {
		if err := joinGroup(ctx, connection, l.group); err != nil {
			unlock(connection)
			return err
		}
	}
	l.connection = connection
	return nil
}

// joinGroup adds a session to the servers of a group. It returns ErrLocked when servers of another group are running.
func joinGroup(ctx context.Context, connection *bun.Conn, group string) error {
	ctx, cancel := context.WithTimeout(ctx, joinTimeout)
	defer cancel()
	sum := sha256.Sum256([]byte(group))
	number := binary.BigEndian.Uint32(sum[:])
	// One server at a time, so two groups cannot miss each other.
	if _, err := connection.NewRaw("SELECT pg_advisory_lock(?)", joinLock).Exec(ctx); err != nil {
		return fmt.Errorf("wait for another server that starts: %w", err)
	}
	var others bool
	if err := connection.NewRaw(otherGroups, groupClass, int64(number)).Scan(ctx, &others); err != nil {
		return err
	}
	if others {
		return ErrLocked
	}
	if _, err := connection.NewRaw("SELECT pg_advisory_lock_shared(?, ?)", groupClass, int32(number)).Exec(ctx); err != nil { //nolint:gosec // the same bits
		return err
	}
	_, err := connection.NewRaw("SELECT pg_advisory_unlock(?)", joinLock).Exec(ctx)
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

// advisoryLock keeps a connection: the lock ends with it, even after a crash. After a network failure, it returns the session with the
// error, because Postgres can have given it the lock.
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
		unlock(&connection)
		return nil, session, err
	}
	if !locked {
		return nil, "", errors.Join(ErrLocked, connection.Close()) // the session goes back to the pool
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
