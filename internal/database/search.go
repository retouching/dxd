package database

import (
	"context"
	"database/sql"
	"strings"

	"github.com/uptrace/bun"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// nameKey returns the form of a name that searches compare: without case, accents or wide letters.
// SQLite and Postgres do not agree on them, so the database stores this form.
func nameKey(name string) string {
	var key strings.Builder
	for _, letter := range norm.NFKD.String(name) {
		if letter < '\u0300' || letter > '\u036f' { // the accents, once they are apart from their letters
			_, _ = key.WriteRune(letter)
		}
	}
	return cases.Fold().String(norm.NFKC.String(key.String()))
}

// search keeps the rows whose name key has every word of the search, in any order.
func (p Page) search(query *bun.SelectQuery, column string) *bun.SelectQuery {
	escape := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")
	for word := range strings.FieldsSeq(nameKey(p.Search)) {
		query = query.Where("? LIKE ? ESCAPE '!'", bun.Ident(column), "%"+escape.Replace(word)+"%")
	}
	return query
}

// fillNameKeys sets the name keys of the files and albums made before the searches.
// It names its columns, because the models can have columns that later migrations add.
func (db *DB) fillNameKeys(ctx context.Context, tx *sql.Tx) error {
	const batch = 1000
	for _, table := range []string{"files", "albums"} {
		for after, last := "", false; !last; {
			var rows []struct {
				ID   string `bun:"id"`
				Name string `bun:"name"`
			}
			err := db.bun.NewSelect().Conn(tx).TableExpr("?", bun.Ident(table)).Column("id", "name").Where("id > ?", after).Order("id").Limit(batch).Scan(ctx, &rows)
			if err != nil {
				return err
			}
			for _, row := range rows {
				_, err := db.bun.NewUpdate().Conn(tx).TableExpr("?", bun.Ident(table)).Set("name_key = ?", nameKey(row.Name)).Where("id = ?", row.ID).Exec(ctx)
				if err != nil {
					return err
				}
				after = row.ID
			}
			last = len(rows) < batch
		}
	}
	return nil
}
