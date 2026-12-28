// Package site gives the settings, pages and statistics of the site, with a cache.
package site

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/retouching/dxd.moe/internal/cache"
	"github.com/retouching/dxd.moe/internal/database"
	"github.com/retouching/dxd.moe/internal/storage"
)

const (
	lifetime = time.Minute

	settingsKey = "settings"
	pagesKey    = "pages"
	statsKey    = "stats"

	statsDays = 30
	day       = 24 * 60 * 60
)

// Service gives the settings, pages and statistics of the site.
type Service struct {
	db       *database.DB
	cache    *cache.Cache
	storages *storage.Set
	version  string
	log      *slog.Logger
	now      func() time.Time
}

// Options are the parts that a Service needs.
type Options struct {
	Database *database.DB
	Cache    *cache.Cache
	Storages *storage.Set
	Version  string
	Log      *slog.Logger
	Now      func() time.Time
}

// New returns a service.
func New(options Options) *Service {
	return &Service{db: options.Database, cache: options.Cache, storages: options.Storages, version: options.Version, log: options.Log, now: options.Now}
}

// changedKey is the key of the last change of a value.
func changedKey(key string) string { return key + ":changed" }

// forget removes a value from the cache after its change in the database.
func (s *Service) forget(ctx context.Context, key string) {
	s.cache.Set(ctx, changedKey(key), []byte(rand.Text()), lifetime)
	s.cache.Delete(ctx, key)
}

// cached returns a value from the cache, or loads it and keeps it for a minute.
// While Redis does not answer, it always loads the value: another process can change it without this one knowing.
func cached[T any](ctx context.Context, s *Service, key string, load func(context.Context) (T, error)) (T, error) {
	var value T
	if data, found := s.cache.Get(ctx, key); found && s.cache.Reliable() {
		if err := json.Unmarshal(data, &value); err == nil {
			return value, nil
		}
	}
	before, _ := s.cache.Get(ctx, changedKey(key))
	value, err := load(ctx)
	if err != nil {
		return value, err
	}
	data, err := json.Marshal(value)
	if err != nil {
		return value, err
	}
	s.cache.Set(ctx, key, data, lifetime)
	// A change during the load would leave the old value in the cache.
	if after, _ := s.cache.Get(ctx, changedKey(key)); !bytes.Equal(before, after) {
		s.cache.Delete(ctx, key)
	}
	return value, nil
}

// Settings returns the settings of the site.
func (s *Service) Settings(ctx context.Context) (*database.Settings, error) {
	return cached(ctx, s, settingsKey, s.db.Settings)
}

// UpdateSettings changes the settings of the site and returns the new ones.
func (s *Service) UpdateSettings(ctx context.Context, change func(*database.Settings) error) (*database.Settings, error) {
	settings, err := s.db.UpdateSettings(ctx, s.now().Unix(), change)
	if err != nil {
		return nil, err
	}
	s.forget(ctx, settingsKey)
	return settings, nil
}

// Pages returns every page.
func (s *Service) Pages(ctx context.Context) ([]database.TextPage, error) {
	return cached(ctx, s, pagesKey, s.db.Pages)
}

// Page returns an enabled page.
func (s *Service) Page(ctx context.Context, name string) (*database.TextPage, error) {
	pages, err := s.Pages(ctx)
	if err != nil {
		return nil, err
	}
	for i := range pages {
		if pages[i].Name == name && pages[i].Enabled {
			return &pages[i], nil
		}
	}
	return nil, database.ErrNotFound
}

// SavePage changes a page.
func (s *Service) SavePage(ctx context.Context, name, content string, enabled bool) (*database.TextPage, error) {
	page := &database.TextPage{Name: name, Content: content, Enabled: enabled, UpdatedAt: s.now().Unix()}
	if err := s.db.SavePage(ctx, page); err != nil {
		return nil, err
	}
	s.forget(ctx, pagesKey)
	return page, nil
}

// StorageState describes a storage to admins.
type StorageState struct {
	Name          string `json:"name"`
	URLPath       string `json:"url_path"`
	Enabled       bool   `json:"enabled"`
	Used          int64  `json:"used"`
	AnonymousUsed int64  `json:"anonymous_used"`
	DiskFree      *int64 `json:"disk_free"`
	DiskTotal     *int64 `json:"disk_total"`

	disk string // from storage.Space
}

// Storages returns the storages of the config.
func (s *Service) Storages(ctx context.Context) ([]StorageState, error) {
	rows, err := s.db.Storages(ctx)
	if err != nil {
		return nil, err
	}
	states := []StorageState{}
	for _, configured := range s.storages.All() {
		for i := range rows {
			if rows[i].Name != configured.Name {
				continue
			}
			state := StorageState{Name: configured.Name, URLPath: configured.URLPath, Enabled: rows[i].Enabled, Used: rows[i].Used, AnonymousUsed: rows[i].AnonymousUsed}
			if space, err := configured.Space(ctx); err == nil {
				state.DiskFree, state.DiskTotal, state.disk = &space.Free, &space.Total, space.Disk
			} else {
				s.log.ErrorContext(ctx, "cannot read disk space", slog.String("storage", configured.Name), slog.Any("error", err))
			}
			states = append(states, state)
		}
	}
	return states, nil
}

// EnableStorage allows or refuses new uploads on a storage of the config.
func (s *Service) EnableStorage(ctx context.Context, name string, enabled bool) error {
	if _, err := s.storages.Get(name); err != nil {
		return database.ErrNotFound
	}
	return s.db.EnableStorage(ctx, name, enabled)
}

// Stats are the statistics shown to admins.
type Stats struct {
	Version  string                  `json:"version"`
	Storage  StorageStats            `json:"storage"`
	Files    FileStats               `json:"files"`
	Accounts *database.AccountTotals `json:"accounts"`
	Daily    []database.DailyUploads `json:"daily"`
}

// StorageStats describe the storage used by the site.
type StorageStats struct {
	Used           int64          `json:"used"`
	Capacity       int64          `json:"capacity"`
	Percentage     float64        `json:"percentage"`
	AnonymousUsed  int64          `json:"anonymous_used"`
	TotalLimit     *int64         `json:"total_limit"`
	AnonymousLimit *int64         `json:"anonymous_limit"`
	UserLimit      *int64         `json:"user_limit"`
	Storages       []StorageState `json:"storages"`
}

// FileStats count the files in several ways.
type FileStats struct {
	Total      database.Total            `json:"total"`
	Categories map[string]database.Total `json:"categories"`
	Public     database.Total            `json:"public"`
	Private    database.Total            `json:"private"`
	Temporary  database.Total            `json:"temporary"`
	Permanent  database.Total            `json:"permanent"`
}

// Stats returns the statistics, refreshed every minute. The usernames come from the database each time: Redis can write the cache to the disk.
func (s *Service) Stats(ctx context.Context) (*Stats, error) {
	stats, err := cached(ctx, s, statsKey, s.loadStats)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(stats.Accounts.Top))
	for i := range stats.Accounts.Top {
		ids[i] = stats.Accounts.Top[i].ID
	}
	names, err := s.db.Usernames(ctx, ids)
	if err != nil {
		return nil, err
	}
	stats.Accounts.Top = named(stats.Accounts.Top, names)
	return stats, nil
}

// named adds the usernames of accounts, and removes the accounts that were deleted in the meantime.
func named(accounts []database.AccountUsage, names map[string]string) []database.AccountUsage {
	existing := []database.AccountUsage{}
	for _, account := range accounts {
		if name, found := names[account.ID]; found {
			account.Username = name
			existing = append(existing, account)
		}
	}
	return existing
}

func (s *Service) loadStats(ctx context.Context) (*Stats, error) {
	stats := &Stats{Version: s.version}
	now := s.now().Unix()
	settings, err := s.db.Settings(ctx)
	if err != nil {
		return nil, err
	}
	storages, err := s.Storages(ctx)
	if err != nil {
		return nil, err
	}
	stats.Storage = storageStats(settings, storages)
	groups, err := s.db.FileGroups(ctx)
	if err != nil {
		return nil, err
	}
	stats.Files = fileStats(groups)
	if stats.Accounts, err = s.db.AccountTotals(ctx, now); err != nil {
		return nil, err
	}
	first := now - now%day - (statsDays-1)*day
	recorded, err := s.db.DailyUploads(ctx, first)
	if err != nil {
		return nil, err
	}
	stats.Daily = fillDays(recorded, first)
	return stats, nil
}

func storageStats(settings *database.Settings, storages []StorageState) StorageStats {
	stats := StorageStats{TotalLimit: settings.TotalStorage, AnonymousLimit: settings.AnonymousStorage, UserLimit: settings.UserStorage, Storages: storages}
	counted := map[string]bool{}
	for i := range storages {
		stats.Used += storages[i].Used
		stats.AnonymousUsed += storages[i].AnonymousUsed
		if disk := storages[i].disk; storages[i].DiskTotal != nil && !counted[disk] {
			stats.Capacity += *storages[i].DiskTotal
			counted[disk] = disk != ""
		}
	}
	if settings.TotalStorage != nil {
		stats.Capacity = *settings.TotalStorage
	}
	if stats.Capacity > 0 {
		stats.Percentage = float64(stats.Used) / float64(stats.Capacity) * 100
	}
	return stats
}

func fileStats(groups []database.FileGroup) FileStats {
	stats := FileStats{Categories: map[string]database.Total{"image": {}, "video": {}, "audio": {}, "document": {}, "other": {}}}
	add := func(total *database.Total, more database.Total) {
		total.Count += more.Count
		total.Size += more.Size
	}
	for i := range groups {
		group := &groups[i]
		add(&stats.Total, group.Total)
		category := stats.Categories[group.Category]
		add(&category, group.Total)
		stats.Categories[group.Category] = category
		if group.Private {
			add(&stats.Private, group.Total)
		} else {
			add(&stats.Public, group.Total)
		}
		if group.Permanent {
			add(&stats.Permanent, group.Total)
		} else {
			add(&stats.Temporary, group.Total)
		}
	}
	return stats
}

// fillDays adds the days without uploads.
func fillDays(recorded []database.DailyUploads, first int64) []database.DailyUploads {
	days := make([]database.DailyUploads, statsDays)
	for i := range days {
		days[i].Day = first + int64(i)*day
	}
	for _, uploads := range recorded {
		if i := (uploads.Day - first) / day; i >= 0 && i < statsDays {
			days[i] = uploads
		}
	}
	return days
}
