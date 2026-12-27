//go:build integration

package database_test

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/test/databasetest"
)

// onDisk counts a text in the files of an SQLite database.
func onDisk(t *testing.T, path, text string) (count int) {
	t.Helper()
	for _, name := range []string{path, path + "-wal"} {
		data, err := os.ReadFile(name)
		if err != nil && !errors.Is(err, fs.ErrNotExist) { // SQLite removes its log with the last connection
			t.Fatal(err)
		}
		count += bytes.Count(data, []byte(text))
	}
	return count
}

func TestDeletedRowsLeaveTheDisk(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "dxd.db")
	db := databasetest.Open(t, "sqlite://"+path)
	mustStorage(t, db, "main")
	const address = "192.0.2.77"
	ids := make([]string, 300) // enough for SQLite to move rows between pages
	for i := range ids {
		ids[i] = fmt.Sprintf("file%d", i)
		mustFile(t, db, ids[i], nil, func(file *database.File) {
			ip := address
			file.IP, file.Name = &ip, strings.Repeat("n", i%200)+".txt"
		})
	}
	if onDisk(t, path, address) == 0 {
		t.Fatal("no address on the disk before the deletion; want some")
	}
	for _, id := range ids {
		if err := db.DeleteFile(t.Context(), id); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.EraseDeleted(t.Context()); err != nil {
		t.Fatalf("EraseDeleted() error = %v; want nil", err)
	}
	if count := onDisk(t, path, address); count != 0 {
		t.Errorf("%d addresses on the disk after EraseDeleted(); want 0", count)
	}
}

func TestMigrationErasesDeletedRows(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "dxd.db")
	url := "sqlite://" + path
	raw := migrateTo(t, url, 3)
	const address = "192.0.2.77"
	for _, query := range []string{
		"INSERT INTO ip_blocks VALUES ('id', '" + address + "/32', 0, 0)",
		"DELETE FROM ip_blocks",
		"PRAGMA wal_checkpoint(TRUNCATE)",
	} {
		if _, err := raw.ExecContext(t.Context(), query); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}
	if onDisk(t, path, address) == 0 {
		t.Fatal("no address on the disk before the migration; want one")
	}
	db := databasetest.Open(t, url)
	if err := db.EraseDeleted(t.Context()); err != nil {
		t.Fatal(err)
	}
	if count := onDisk(t, path, address); count != 0 {
		t.Errorf("%d addresses on the disk after the migration; want 0", count)
	}
}
