package site

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/retouching/dxd.moe/internal/cache"
	"github.com/retouching/dxd.moe/internal/database"
)

func TestChangeDuringALoad(t *testing.T) {
	t.Parallel()
	memory, err := cache.Open(t.Context(), "memory://", slog.New(slog.DiscardHandler), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	s := New(Options{Cache: memory})
	stored, loads := "old", 0
	read := func(during func()) string {
		got, err := cached(t.Context(), s, "key", func(context.Context) (string, error) {
			value := stored
			loads++
			during()
			return value, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	change := func(value string) func() {
		return func() {
			stored = value
			s.forget(t.Context(), "key")
		}
	}
	read(change("new"))
	if got := read(func() {}); got != "new" {
		t.Errorf("value = %q after a change during a load; want new", got)
	}
	if got := read(func() {}); got != "new" || loads != 2 {
		t.Errorf("value = %q after %d loads; want new from the cache after 2", got, loads)
	}
	change("newer")()
	if got := read(func() {}); got != "newer" {
		t.Errorf("value = %q after a change; want newer", got)
	}
}

func TestFileStats(t *testing.T) {
	t.Parallel()
	got := fileStats([]database.FileGroup{
		{Category: "image", Permanent: true, Total: database.Total{Count: 2, Size: 20}},
		{Category: "image", Private: true, Total: database.Total{Count: 1, Size: 5}},
		{Category: "video", Total: database.Total{Count: 1, Size: 100}},
	})
	if got.Total != (database.Total{Count: 4, Size: 125}) || got.Categories["image"] != (database.Total{Count: 3, Size: 25}) || len(got.Categories) != 5 {
		t.Errorf("fileStats() = %+v; want 4 files, 3 images and 5 categories", got)
	}
	if got.Private.Count != 1 || got.Public.Count != 3 || got.Permanent.Count != 2 || got.Temporary.Size != 105 {
		t.Errorf("fileStats() = %+v; want 1 private, 3 public, 2 permanent", got)
	}
}

func TestStorageStats(t *testing.T) {
	t.Parallel()
	limit, disk := int64(200), int64(1000)
	storages := []StorageState{{Used: 30, AnonymousUsed: 10, DiskTotal: &disk}, {Used: 20}}
	if got := storageStats(&database.Settings{}, storages); got.Used != 50 || got.Percentage != 5 || got.AnonymousUsed != 10 {
		t.Errorf("storageStats() without a limit = %+v; want 5%% of the disk", got)
	}
	other := int64(500)
	shared := []StorageState{{DiskTotal: &disk, disk: "a"}, {DiskTotal: &disk, disk: "a"}, {DiskTotal: &other, disk: "b"}, {DiskTotal: &other}, {DiskTotal: &other}}
	if got := storageStats(&database.Settings{}, shared); got.Capacity != 2500 {
		t.Errorf("storageStats() capacity = %d with two storages on one disk; want 2500", got.Capacity)
	}
	if got := storageStats(&database.Settings{TotalStorage: &limit}, storages); got.Percentage != 25 || got.Capacity != 200 {
		t.Errorf("storageStats() with a limit = %+v; want 25%% of the limit", got)
	}
}

func TestFillDays(t *testing.T) {
	t.Parallel()
	first := int64(100 * day)
	got := fillDays([]database.DailyUploads{{Day: first + 2*day, Count: 7}, {Day: first - day, Count: 9}}, first)
	if len(got) != statsDays || got[2].Count != 7 || got[0].Day != first || got[29].Day != first+29*day || got[0].Count != 0 {
		t.Errorf("fillDays() = %+v; want 30 days with 7 uploads on the third", got)
	}
}
