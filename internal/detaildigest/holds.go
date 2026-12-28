package detaildigest

import (
	"context"
	"database/sql"
	"strings"

	"tei/internal/database/blankpadded"
)

// RowHolds reports whether from (a table and its condition) names exactly one
// row and that row already stores the sent values, so writing them would change
// nothing. names are the column names as SQL takes them, in the order of columns
// and sent. A value without a canonical form is reported as different: the
// caller then writes it, and the database decides as it did before.
func RowHolds(ctx context.Context, db interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}, from string, names []string, columns []Column, sent []any, args ...any) (bool, error) {
	selects := make([]string, len(names))
	stored := make([]any, len(names))
	pointers := make([]any, len(names))
	for i, name := range names {
		selects[i], pointers[i] = name, &stored[i]
		if TakesExactText(columns[i].Storage) {
			selects[i] = "CAST(" + name + " AS TEXT)"
		}
	}
	rows, err := db.QueryContext(ctx, "SELECT "+strings.Join(selects, ", ")+" FROM "+from, args...)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	padded, err := blankpadded.Columns(rows)
	if err != nil {
		return false, err
	}
	if !rows.Next() {
		return false, rows.Err()
	}
	if err := rows.Scan(pointers...); err != nil {
		return false, err
	}
	if rows.Next() {
		return false, nil
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	for i, column := range columns {
		old, oldErr := CanonicalValue(column, stored[i])
		now, nowErr := CanonicalValue(column, sent[i])
		if oldErr != nil || nowErr != nil || (old == nil) != (now == nil) {
			return false, nil
		}
		if old == nil || *old == *now {
			continue
		}
		if !padded[i] || blankpadded.Text(*old) != blankpadded.Text(*now) {
			return false, nil
		}
	}
	return true, nil
}
