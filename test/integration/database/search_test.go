//go:build integration

package database_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/test/databasetest"
)

// found returns the names of the files, the albums and the accounts that match a search, in the order of the lists.
func found(t *testing.T, db *database.DB, accountID, search string) (files, albums, accounts []string) {
	t.Helper()
	page := database.Page{Number: 1, Size: 50, Search: search}
	foundFiles, fileCount, err := db.Files(t.Context(), accountID, page, now)
	if err != nil {
		t.Fatalf("Files(%q) error = %v", search, err)
	}
	for i := range foundFiles {
		files = append(files, foundFiles[i].Name)
	}
	foundAlbums, albumCount, err := db.Albums(t.Context(), accountID, page, now)
	if err != nil {
		t.Fatalf("Albums(%q) error = %v", search, err)
	}
	for i := range foundAlbums {
		albums = append(albums, foundAlbums[i].Name)
	}
	foundAccounts, accountCount, err := db.Accounts(t.Context(), page)
	if err != nil {
		t.Fatalf("Accounts(%q) error = %v", search, err)
	}
	for i := range foundAccounts {
		accounts = append(accounts, foundAccounts[i].Username)
	}
	if fileCount != int64(len(files)) || albumCount != int64(len(albums)) || accountCount != int64(len(accounts)) {
		t.Errorf("totals of %q = %d, %d, %d; want %d, %d, %d", search, fileCount, albumCount, accountCount, len(files), len(albums), len(accounts))
	}
	return files, albums, accounts
}

func TestSearch(t *testing.T) {
	t.Parallel()
	databasetest.Each(t, func(t *testing.T, db *database.DB) {
		mustStorage(t, db, "main")
		alice, bob := mustAccount(t, db, "Alice", database.RoleUser), mustAccount(t, db, "bob_42", database.RoleUser)
		for i, name := range []string{"Été à la plage.PNG", "100%_done!.txt", "1000 done.txt", "ガンダム.mp4"} {
			mustFile(t, db, fmt.Sprintf("file%d", i), &alice.ID, func(file *database.File) { file.Name = name })
			if err := db.CreateAlbum(t.Context(), &database.Album{ID: fmt.Sprintf("album%d", i), AccountID: alice.ID, Name: name, CreatedAt: now}, 10); err != nil {
				t.Fatal(err)
			}
		}
		mustFile(t, db, "other", &bob.ID, func(file *database.File) { file.Name = "plage.jpg" })

		for search, want := range map[string][]string{
			"":            {"Été à la plage.PNG", "100%_done!.txt", "1000 done.txt", "ガンダム.mp4"},
			"  ":          {"Été à la plage.PNG", "100%_done!.txt", "1000 done.txt", "ガンダム.mp4"},
			"ete":         {"Été à la plage.PNG"},
			"ÉTÉ":         {"Été à la plage.PNG"},
			"png plage":   {"Été à la plage.PNG"},
			"plage hiver": nil,
			"0%":          {"100%_done!.txt"},
			"0_done":      nil,
			"%_d":         {"100%_done!.txt"},
			"!":           {"100%_done!.txt"},
			"ガン":          {"ガンダム.mp4"},
			"' OR 1=1 --": nil,
			`\`:           nil,
		} {
			files, albums, _ := found(t, db, alice.ID, search)
			if !slices.Equal(files, want) || !slices.Equal(albums, want) {
				t.Errorf("search %q = files %q, albums %q; want %q", search, files, albums, want)
			}
		}
		if files, _, _ := found(t, db, "", "plage"); !slices.Equal(files, []string{"Été à la plage.PNG", "plage.jpg"}) {
			t.Errorf("search of everyone = %q; want the files of both accounts", files)
		}
		for search, want := range map[string][]string{"": {"Alice", "bob_42"}, "LIC": {"Alice"}, "b_4": {"bob_42"}, "b_2": nil, "carol": nil} {
			if _, _, accounts := found(t, db, "", search); !slices.Equal(accounts, want) {
				t.Errorf("search %q = accounts %q; want %q", search, accounts, want)
			}
		}

		if err := db.RenameFile(t.Context(), "file0", "Hiver.png"); err != nil {
			t.Fatal(err)
		}
		if err := db.UpdateAlbum(t.Context(), alice.ID, "album0", database.AlbumChange{Name: pointer("Hiver.png")}); err != nil {
			t.Fatal(err)
		}
		for search, want := range map[string][]string{"hiver": {"Hiver.png"}, "plage": nil} {
			if files, albums, _ := found(t, db, alice.ID, search); !slices.Equal(files, want) || !slices.Equal(albums, want) {
				t.Errorf("search %q after the new names = files %q, albums %q; want %q", search, files, albums, want)
			}
		}
	})
}

// TestMigrationOfNames searches the files and albums made before the searches.
func TestMigrationOfNames(t *testing.T) {
	t.Parallel()
	for _, engine := range databasetest.Engines() {
		t.Run(engine.Name, func(t *testing.T) {
			t.Parallel()
			url := engine.NewURL(t)
			raw := migrateTo(t, url, 6)
			no := "FALSE"
			if engine.Name == "sqlite" {
				no = "0"
			}
			for _, query := range []string{
				`INSERT INTO accounts (id, username, username_key, role, password_hash, totp_last_step, storage_used, created_at)
				VALUES ('a', 'Alice', 'alice', 'user', 'hash', 0, 0, 1)`,
				"INSERT INTO storages (name, url_path, enabled, used, anonymous_used) VALUES ('main', '/', " + no + ", 0, 0)",
				"INSERT INTO albums (id, account_id, name, created_at) VALUES ('b', 'a', 'Été', 1)",
				// More files than one batch of the migration.
				`WITH RECURSIVE numbers (number) AS (SELECT 1 UNION ALL SELECT number + 1 FROM numbers WHERE number < 2100)
				INSERT INTO files (id, storage, account_id, name, extension, type, category, size, private, uploaded_at, meta_outdated)
				SELECT 'f' || number, 'main', 'a', 'Été ' || number, '', '', 'other', 1, ` + no + ", 1, " + no + " FROM numbers",
			} {
				if _, err := raw.ExecContext(t.Context(), query); err != nil {
					t.Fatalf("%s: %v", query, err)
				}
			}
			if err := raw.Close(); err != nil {
				t.Fatal(err)
			}
			db := databasetest.Open(t, url)
			page := database.Page{Number: 1, Size: 1, Search: "ete"}
			if _, total, err := db.Files(t.Context(), "a", page, now); err != nil || total != 2100 {
				t.Errorf("Files() = %d files, %v; want 2100", total, err)
			}
			if _, total, err := db.Albums(t.Context(), "a", page, now); err != nil || total != 1 {
				t.Errorf("Albums() = %d albums, %v; want 1", total, err)
			}
			list, err := db.Migrations(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			for _, migration := range list {
				if migration.Name == "" || !migration.Applied {
					t.Errorf("migration = %+v; want its name, applied", migration)
				}
			}
		})
	}
}
