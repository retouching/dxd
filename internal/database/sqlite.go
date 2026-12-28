package database

import (
	"context"
	"crypto/hkdf"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/sqlitedialect"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
	"modernc.org/sqlite/vfs/xts"
)

const (
	sqliteScheme = "sqlite://"
	sqliteInfo   = "dxd/v1/sqlite"       // the purpose of the key of the file
	plainHeader  = "SQLite format 3\x00" // how a file that is not encrypted starts
	copySuffix   = ".new"
	folderMode   = 0o700
)

// registering lets one VFS at a time join or leave the list of SQLite: xts.Register reads this list without the lock of SQLite.
var registering sync.Mutex //nolint:gochecknoglobals // SQLite has one list for the whole process

var (
	// ErrKey is returned when the SQLite file uses another master key. A damaged file can give the same error.
	ErrKey = errors.New("the database uses another master key, or it is damaged")
	// ErrNotEncrypted is returned for the SQLite file of a version of dxd that did not encrypt it.
	ErrNotEncrypted = errors.New(`the database is not encrypted yet, run "dxd migrate up"`)
)

// openSQLite opens a file that SQLite encrypts with a key derived from the master key.
func (db *DB) openSQLite(path string, masterKey []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), folderMode); err != nil {
		return err
	}
	plain, err := isPlain(path)
	if err != nil {
		return err
	}
	if plain {
		return ErrNotEncrypted
	}
	vfs, forget, err := RegisterKey(masterKey)
	if err != nil {
		return err
	}
	pool, err := openFile(path, vfs)
	if err != nil {
		return errors.Join(err, forget())
	}
	db.bun, db.sqlite, db.vfs, db.forgetKey = bun.NewDB(pool, sqlitedialect.New()), path, vfs, forget
	return nil
}

// RegisterKey gives SQLite the key of an encrypted file, which comes from the master key. It returns the name of the VFS that uses this key,
// for the URL of the file, and the function that forgets the key once the file is closed.
func RegisterKey(masterKey []byte) (vfs string, forget func() error, err error) {
	key, err := hkdf.Key(sha256.New, masterKey, nil, sqliteInfo, xts.KeySize)
	if err != nil {
		return "", nil, err
	}
	registering.Lock()
	defer registering.Unlock()
	vfs, registration, err := xts.Register("", key)
	if err != nil {
		return "", nil, err
	}
	return vfs, func() error {
		registering.Lock()
		defer registering.Unlock()
		return registration.Close()
	}, nil
}

// openFile opens a file through a VFS of SQLite. Without a name, SQLite reads and writes the file as it is.
func openFile(path, vfs string) (*sql.DB, error) {
	settings := url.Values{
		"_pragma": {"busy_timeout(5000)", "foreign_keys(1)", "temp_store(2)", "secure_delete(1)"},
		"_txlock": {"immediate"},
	}
	if vfs != "" {
		settings.Set("vfs", vfs)
	}
	pool, err := sql.Open("sqlite", fileURL(path, settings))
	if err != nil {
		return nil, err
	}
	pool.SetMaxOpenConns(1)
	return pool, nil
}

// fileURL returns an absolute path as SQLite reads it in a URL: "/C:/data/dxd.db" for C:\data\dxd.db.
func fileURL(path string, settings url.Values) string {
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return (&url.URL{Scheme: "file", Path: path, RawQuery: settings.Encode()}).String()
}

// isPlain tells whether a file is an SQLite database that is not encrypted.
func isPlain(path string) (plain bool, err error) {
	file, err := os.Open(path) //nolint:gosec // the path comes from the config
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	header := make([]byte, len(plainHeader))
	if _, err := io.ReadFull(file, header); err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return false, err
	}
	return string(header) == plainHeader, nil
}

// checkKey reads the SQLite file, which only its key opens.
func (db *DB) checkKey(ctx context.Context) error {
	var tables int
	err := db.bun.DB.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master").Scan(&tables)
	if failure, ok := errors.AsType[*sqlite.Error](err); ok && failure.Code()&0xff == sqlite3.SQLITE_NOTADB {
		return ErrKey
	}
	return err
}

// sqlitePath returns the path of the SQLite file of a URL. A link gives the file behind it, which a rename would not replace.
func sqlitePath(address string) (path string, ok bool, err error) {
	path, ok = strings.CutPrefix(address, sqliteScheme)
	if !ok {
		return "", false, nil
	}
	if path, err = filepath.Abs(path); err != nil {
		return "", false, err
	}
	resolved, err := filepath.EvalSymlinks(path)
	if errors.Is(err, fs.ErrNotExist) {
		return path, true, nil
	}
	return resolved, true, err
}

// Encrypt encrypts the SQLite file of a version of dxd that did not do it, unless this file records another master key. It tells whether
// there was something to encrypt. An interruption leaves the file as it was.
func Encrypt(ctx context.Context, address string, masterKey []byte, keyID string) (done bool, err error) {
	path, ok, err := sqlitePath(address)
	if err != nil || !ok {
		return false, err
	}
	if plain, err := isPlain(path); err != nil || !plain {
		return false, err
	}
	release, err := lockFile(path + lockSuffix)
	if err != nil {
		return false, err
	}
	defer release()
	source, err := openFile(path, "")
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, source.Close()) }()
	recorded, err := recordedKey(ctx, source)
	if err != nil {
		return false, err
	}
	if recorded != "" && recorded != keyID {
		return false, ErrKey
	}
	// SQLite then empties its write-ahead log and deletes it.
	var mode string
	if err := source.QueryRowContext(ctx, "PRAGMA journal_mode = DELETE").Scan(&mode); err != nil {
		return false, fmt.Errorf("close the write-ahead log: %w", err)
	}
	if mode != "delete" {
		return false, fmt.Errorf("the journal mode of the database is still %q", mode)
	}
	if err := replaceFile(ctx, source, path, masterKey, func(*DB) error { return nil }); err != nil {
		return false, fmt.Errorf("encrypt the database: %w", err)
	}
	return true, nil
}

// recordedKey returns the ID of the master key of a database, or nothing before the first migration and the first start.
func recordedKey(ctx context.Context, source *sql.DB) (keyID string, err error) {
	var migrated bool
	if err := source.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM sqlite_master WHERE name = 'settings')").Scan(&migrated); err != nil || !migrated {
		return "", err
	}
	err = source.QueryRowContext(ctx, "SELECT master_key_id FROM settings WHERE id = 1").Scan(&keyID)
	return keyID, err
}

// changeKey encrypts the SQLite file with another master key, together with a change of its content. An interruption leaves the file as it was.
func (db *DB) changeKey(ctx context.Context, masterKey []byte, change func(*DB) error) error {
	if err := replaceFile(ctx, db.bun.DB, db.sqlite, masterKey, change); err != nil {
		return err
	}
	if err := db.Close(); err != nil {
		return err
	}
	if err := db.openSQLite(db.sqlite, masterKey); err != nil {
		return err
	}
	return db.connect(ctx)
}

// replaceFile copies a database to an encrypted file, changes the copy, then puts it in the place of the database, which it closes.
func replaceFile(ctx context.Context, source *sql.DB, path string, masterKey []byte, change func(*DB) error) (err error) {
	// The other commands of dxd wait, then fail: what they write during the copy would be lost.
	for _, query := range []string{"PRAGMA locking_mode = EXCLUSIVE", "BEGIN EXCLUSIVE", "COMMIT"} {
		if _, err := source.ExecContext(ctx, query); err != nil {
			return err
		}
	}
	target := path + copySuffix
	if err := removeCopy(target); err != nil { // of an interrupted command
		return err
	}
	replacement := &DB{}
	if err := replacement.openSQLite(target, masterKey); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, replacement.Close(), removeCopy(target))
		}
	}()
	if _, err := source.ExecContext(ctx, "VACUUM INTO ?", fileURL(target, url.Values{"vfs": {replacement.vfs}})); err != nil {
		return err
	}
	if err := change(replacement); err != nil {
		return err
	}
	// Windows only renames closed files.
	if err := errors.Join(replacement.Close(), source.Close()); err != nil {
		return err
	}
	return moveFile(target, path)
}

func removeCopy(path string) error {
	for _, name := range []string{path, path + "-journal"} {
		if err := os.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// moveFile gives a file the name and the permissions of another one, and replaces it. SQLite does not sync the copies that it makes.
func moveFile(from, to string) error {
	info, err := os.Stat(to)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(from, os.O_RDWR, 0) //nolint:gosec // the path comes from the config
	if err != nil {
		return err
	}
	if err := errors.Join(file.Sync(), file.Close(), os.Chmod(from, info.Mode().Perm())); err != nil {
		return err
	}
	if err := os.Rename(from, to); err != nil {
		return err
	}
	return syncName(to)
}
