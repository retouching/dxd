//go:build integration

package database_test

import (
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/test/databasetest"
)

// mustPending adds a file whose thumbnail must be made.
func mustPending(t *testing.T, db *database.DB, id string, date int64) {
	t.Helper()
	upload := newUpload(id, nil, 10)
	upload.FileKey = []byte("key of " + id)
	if err := db.StartUpload(t.Context(), upload, 10, plenty("main")); err != nil {
		t.Fatal(err)
	}
	file := newFile(upload)
	file.UploadedAt = date
	if err := db.CompleteUpload(t.Context(), file, 0, true); err != nil {
		t.Fatal(err)
	}
}

func TestPendingThumbnails(t *testing.T) {
	t.Parallel()
	databasetest.Each(t, func(t *testing.T, db *database.DB) {
		ctx := t.Context()
		mustStorage(t, db, "main")
		take := func(date int64, want string, tries int64) *database.PendingThumbnail {
			t.Helper()
			pending, err := db.TakeThumbnail(ctx, date, date+100)
			if want == "" {
				if !errors.Is(err, database.ErrNotFound) {
					t.Errorf("TakeThumbnail(%d) = %+v, %v; want ErrNotFound", date, pending, err)
				}
				return nil
			}
			if err != nil || pending.FileID != want || pending.Tries != tries || string(pending.FileKey) != "key of "+want {
				t.Fatalf("TakeThumbnail(%d) = %+v, %v; want %s at try %d, with its key", date, pending, err, want, tries)
			}
			return pending
		}
		thumbnail := func(id string, made, pending bool) {
			t.Helper()
			if file, err := db.File(ctx, id); err != nil || file.Thumbnail != made || file.ThumbnailPending != pending {
				t.Errorf("File(%s) = %+v, %v; want thumbnail %v, pending %v", id, file, err, made, pending)
			}
		}
		take(now, "", 0)
		mustFile(t, db, "withoutone", nil, nil)
		take(now, "", 0)
		thumbnail("withoutone", false, false)

		mustPending(t, db, "bbbbbbbbbb", now+1)
		mustPending(t, db, "aaaaaaaaaa", now+2)
		mustPending(t, db, "cccccccccc", now)
		take(now-1, "", 0)
		take(now+2, "cccccccccc", 1) // the oldest first
		take(now+2, "bbbbbbbbbb", 1)
		first := take(now+2, "aaaaaaaaaa", 1)
		take(now+101, "", 0) // each one is left to its first taker
		take(now+102, "aaaaaaaaaa", 2)

		first.Tries, first.NextTry = 0, now+3
		if err := db.ScheduleThumbnail(ctx, first); err != nil {
			t.Fatal(err)
		}
		take(now+3, "aaaaaaaaaa", 1)
		thumbnail("aaaaaaaaaa", false, true) // also during the work and between two tries
		thumbnail("bbbbbbbbbb", false, true)

		if err := errors.Join(db.FinishThumbnail(ctx, "aaaaaaaaaa", true), db.FinishThumbnail(ctx, "bbbbbbbbbb", false)); err != nil {
			t.Fatal(err)
		}
		thumbnail("aaaaaaaaaa", true, false)
		thumbnail("bbbbbbbbbb", false, false)
		// A deleted file takes its key with it, and the work that ends later changes nothing.
		if err := db.DeleteFile(ctx, "cccccccccc"); err != nil {
			t.Fatal(err)
		}
		take(now+1000, "", 0)
		gone := &database.PendingThumbnail{FileID: "cccccccccc", Tries: 1, NextTry: now}
		if err := errors.Join(db.ScheduleThumbnail(ctx, gone), db.FinishThumbnail(ctx, "cccccccccc", true)); err != nil {
			t.Errorf("end of the work on a deleted file error = %v; want nil", err)
		}
		take(now+1000, "", 0)
	})
}

// TestThumbnailsInParallel takes the thumbnails like several processes, while their files are deleted.
func TestThumbnailsInParallel(t *testing.T) {
	t.Parallel()
	databasetest.Each(t, func(t *testing.T, db *database.DB) {
		ctx := t.Context()
		mustStorage(t, db, "main")
		ids := []string{}
		for letter := 'a'; letter < 'a'+12; letter++ {
			id := string(slices.Repeat([]rune{letter}, 10))
			mustPending(t, db, id, now)
			ids = append(ids, id)
		}
		var mu sync.Mutex
		taken := map[string]int{}
		var group sync.WaitGroup
		for range 4 {
			group.Go(func() {
				for {
					pending, err := db.TakeThumbnail(ctx, now, now+100)
					if errors.Is(err, database.ErrNotFound) {
						return
					}
					if err != nil {
						t.Errorf("TakeThumbnail() error = %v; want nil", err)
						return
					}
					mu.Lock()
					taken[pending.FileID]++
					mu.Unlock()
					if err := db.FinishThumbnail(ctx, pending.FileID, true); err != nil {
						t.Errorf("FinishThumbnail() error = %v; want nil", err)
					}
				}
			})
		}
		for _, id := range ids[:6] {
			group.Go(func() {
				if err := db.DeleteFile(ctx, id); err != nil {
					t.Errorf("DeleteFile() error = %v; want nil", err)
				}
			})
		}
		group.Wait()
		for i, id := range ids {
			if count := taken[id]; count > 1 || (count == 0 && i >= 6) {
				t.Errorf("%s was taken %d times; want once, or never when it was deleted", id, count)
			}
		}
	})
}
