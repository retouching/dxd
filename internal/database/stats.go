package database

import (
	"context"

	"github.com/uptrace/bun"
)

// Total is a number of files and their size.
type Total struct {
	Count int64 `bun:"count" json:"count"`
	Size  int64 `bun:"size"  json:"size"`
}

// FileGroup is the total of a category, a visibility and a duration.
type FileGroup struct {
	Category  string `bun:"category"`
	Private   bool   `bun:"private"`
	Permanent bool   `bun:"permanent"`
	Total     `bun:",extend"`
}

// AccountUsage is the storage used by an account.
type AccountUsage struct {
	ID          string `bun:"id"           json:"id"`
	Username    string `bun:"-"            json:"username"` // empty until a call to Usernames, so the cache never holds it
	StorageUsed int64  `bun:"storage_used" json:"storage_used"`
}

// AccountTotals counts accounts.
type AccountTotals struct {
	Total   int64          `json:"total"`
	Blocked int64          `json:"blocked"`
	Banned  int64          `json:"banned"`
	Top     []AccountUsage `json:"top"`
}

const topAccounts = 10

// FileGroups returns the totals of the files.
func (db *DB) FileGroups(ctx context.Context) ([]FileGroup, error) {
	groups := []FileGroup{}
	err := db.bun.NewSelect().Model((*File)(nil)).Column("category", "private").
		ColumnExpr("expires_at IS NULL AS permanent").ColumnExpr("COUNT(*) AS count").ColumnExpr("CAST(SUM(size) AS BIGINT) AS size").
		GroupExpr("category, private, expires_at IS NULL").Scan(ctx, &groups)
	return groups, err
}

// AccountTotals returns the totals of the accounts, and those using the most storage, without their usernames.
func (db *DB) AccountTotals(ctx context.Context, now int64) (*AccountTotals, error) {
	totals := &AccountTotals{Top: []AccountUsage{}}
	count := func(column string) (int64, error) {
		query := db.bun.NewSelect().Model((*Account)(nil)).Where("NOT deleting")
		if column != "" {
			query = query.Where("(? = 0 OR ? > ?)", bun.Ident(column), bun.Ident(column), now)
		}
		return query.Count(ctx)
	}
	var err error
	if totals.Total, err = count(""); err != nil {
		return nil, err
	}
	if totals.Blocked, err = count("blocked_until"); err != nil {
		return nil, err
	}
	if totals.Banned, err = count("banned_until"); err != nil {
		return nil, err
	}
	err = db.bun.NewSelect().Model((*Account)(nil)).Column("id", "storage_used").Where("storage_used > 0").Where("NOT deleting").
		Order("storage_used DESC", "username_key").Limit(topAccounts).Scan(ctx, &totals.Top)
	return totals, err
}

// DailyUploads returns the uploads of each day since this one.
func (db *DB) DailyUploads(ctx context.Context, since int64) ([]DailyUploads, error) {
	days := []DailyUploads{}
	err := db.bun.NewSelect().Model(&days).Where("day >= ?", since).Order("day").Scan(ctx)
	return days, err
}
