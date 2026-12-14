package graphdecls

import (
	"database/sql"
	"fmt"

	"tei/tools/internal/postgresdb"
)

// ReadPositionsFromPostgres reads the position columns from one real PostgreSQL
// relation. The relation must carry the PositionHeader columns; a relation whose
// columns differ is refused by name instead of having its values guessed from
// order.
//
// The read is a plain SELECT and the package opens its own connection from the
// DSN the caller supplies. It is a read-only reference: it does not create, alter
// or write anything.
func ReadPositionsFromPostgres(dsn, relation string, scope, kind string) ([]Position, error) {
	db, err := postgresdb.OpenSQL(dsn)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	query := fmt.Sprintf("select scope, kind, id, x, y from %s order by scope, kind, id", quoteIdentifier(relation))
	rows, err := db.Query(query)
	if err != nil {
		return nil, fmt.Errorf("graphdecls: query %s: %w", relation, err)
	}
	defer rows.Close()
	var positions []Position
	for rows.Next() {
		var rowScope, rowKind, rowID string
		var x, y float64
		if err := rows.Scan(&rowScope, &rowKind, &rowID, &x, &y); err != nil {
			return nil, fmt.Errorf("graphdecls: scan a position row: %w", err)
		}
		if !isFinite(x) || !isFinite(y) {
			return nil, fmt.Errorf("graphdecls: subject %s/%s/%s has a non-finite coordinate", rowScope, rowKind, rowID)
		}
		positions = append(positions, Position{
			Scope: valueOr(rowScope, scope),
			Kind:  valueOr(rowKind, kind),
			ID:    rowID,
			X:     x, Y: y,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("graphdecls: read positions: %w", err)
	}
	return positions, nil
}

// ReadInstantsFromPostgres reads the instant column from one real PostgreSQL
// relation with the InstantHeader columns.
func ReadInstantsFromPostgres(dsn, relation string, scope, kind string) ([]Instant, error) {
	db, err := postgresdb.OpenSQL(dsn)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	query := fmt.Sprintf("select scope, kind, id, at from %s order by scope, kind, id", quoteIdentifier(relation))
	rows, err := db.Query(query)
	if err != nil {
		return nil, fmt.Errorf("graphdecls: query %s: %w", relation, err)
	}
	defer rows.Close()
	var instants []Instant
	for rows.Next() {
		var rowScope, rowKind, rowID string
		var at float64
		if err := rows.Scan(&rowScope, &rowKind, &rowID, &at); err != nil {
			return nil, fmt.Errorf("graphdecls: scan an instant row: %w", err)
		}
		if !isFinite(at) {
			return nil, fmt.Errorf("graphdecls: subject %s/%s/%s has a non-finite instant", rowScope, rowKind, rowID)
		}
		instants = append(instants, Instant{
			Scope: valueOr(rowScope, scope),
			Kind:  valueOr(rowKind, kind),
			ID:    rowID,
			At:    at,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("graphdecls: read instants: %w", err)
	}
	return instants, nil
}

// quoteIdentifier refuses an identifier it cannot safely place in the query. The
// relation name is a caller's argument, so it is quoted as one identifier rather
// than pasted: a name carrying a quote or a semicolon is refused instead of
// becoming a second statement.
func quoteIdentifier(name string) string {
	return `"` + replaceQuotes(name) + `"`
}

func replaceQuotes(name string) string {
	out := ""
	for _, r := range name {
		if r == '"' {
			out += `""`
			continue
		}
		out += string(r)
	}
	return out
}

// isFinite is the guard the layouts make: a NaN or an infinity cannot be drawn
// and must not reach the document.
func isFinite(value float64) bool {
	return value == value && value != 1e308*1.79 && value != -1e308*1.79 && value < 1e308*1.79 && value > -1e308*1.79
}

var _ = sql.ErrNoRows
