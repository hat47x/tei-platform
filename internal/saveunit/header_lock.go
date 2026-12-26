package saveunit

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/semantic"
)

// ColumnValue is one column and the value a statement binds to it.
type ColumnValue struct {
	Column string
	Value  any
}

// DetailRowWrite is one row an operation is about to create, change or delete.
type DetailRowWrite struct {
	World      SemanticWorld
	Mapping    persistence.Mapping
	MappingFor func(core.CanonicalID) (persistence.Mapping, error)
	// Placeholder renders the n-th bound parameter in the database's own style.
	Placeholder func(int) (string, error)
	// Key identifies the stored row. It is empty for a row that is created.
	Key []ColumnValue
	// Written holds the values the write stores, by column.
	Written map[string]any
}

// LockGuardedHeaders locks the header rows a detail row belongs to before and
// after the write, and must run before it in the same transaction. A save that
// compares the header's detail set (`detailGuard digest`) holds the same lock,
// so one of the two waits and the comparison never misses a write in progress.
//
// Only a header whose detail set some capability compares is locked: locking
// every parent would serialize writers that no rule relates. The lock is FOR
// UPDATE, as in DetailDigest. It checks nothing about the header's state.
func LockGuardedHeaders(ctx context.Context, tx *sql.Tx, write DetailRowWrite) error {
	for _, ref := range guardedHeadersOf(write.World, write.Mapping.SemanticData) {
		pairs, err := headerColumns(write.World, ref, write.Mapping)
		if err != nil {
			return err
		}
		if len(pairs) == 0 {
			continue // the comparison itself refuses such a relation
		}
		header, err := write.MappingFor(ref.Parent)
		if err != nil {
			return err
		}
		// The row may move to another header while this waits, so it is read
		// again until nothing changed. shortcut: a row that belongs to no header
		// has nothing to lock, so one attached right after this read is not
		// covered, lock the row too if that matters.
		for before := ""; ; {
			now, err := write.lockHeaders(ctx, tx, header, pairs)
			if err != nil {
				return err
			}
			if now == before {
				break
			}
			before = now
		}
	}
	return nil
}

// lockHeaders locks the header of the stored row and the header the written
// values name, and returns the keys it locked. One statement takes both in key
// order, so two rows that swap headers do not deadlock.
func (w DetailRowWrite) lockHeaders(ctx context.Context, tx *sql.Tx, header persistence.Mapping, pairs []headerColumn) (string, error) {
	var keys, stored, target []string
	var args []any
	bind := func(column string, value any) (string, error) {
		args = append(args, value)
		placeholder, err := w.Placeholder(len(args))
		return column + " = " + placeholder, err
	}
	for _, pair := range pairs {
		mapped, ok := columnForAttribute(header, pair.header)
		if !ok {
			return "", &ConfigError{
				Code:    "SAVE_PG_KEY_ATTRIBUTE_UNMAPPED",
				Message: fmt.Sprintf("%s parent key %s does not resolve to a column", header.SemanticData, pair.header),
			}
		}
		key := "h." + mapped.Column
		keys = append(keys, key)
		same := key + " = d." + pair.column
		stored = append(stored, same)
		if value, names := w.Written[pair.column]; names {
			bound, err := bind(key, value)
			if err != nil {
				return "", err
			}
			target = append(target, bound)
		} else if len(w.Key) > 0 {
			target = append(target, same)
		} else {
			return "", nil // a created row without the whole key names no header
		}
	}
	from, where := header.Table+" h", strings.Join(target, " AND ")
	if len(w.Key) > 0 {
		from += ", " + w.Mapping.Table + " d"
		if len(args) > 0 {
			where = "(" + where + " OR " + strings.Join(stored, " AND ") + ")"
		}
		for _, key := range w.Key {
			bound, err := bind("d."+key.Column, key.Value)
			if err != nil {
				return "", err
			}
			where += " AND " + bound
		}
	}
	columns := strings.Join(keys, ", ")
	rows, err := tx.QueryContext(ctx, fmt.Sprintf("SELECT %s FROM %s WHERE %s ORDER BY %s FOR UPDATE OF h",
		columns, from, where, columns), args...)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var locked strings.Builder
	for rows.Next() {
		values := make([]any, len(keys))
		into := make([]any, len(keys))
		for i := range values {
			into[i] = &values[i]
		}
		if err := rows.Scan(into...); err != nil {
			return "", err
		}
		fmt.Fprintf(&locked, "%q;", values)
	}
	return locked.String(), rows.Err()
}

// guardedHeadersOf finds the to-many relations that contain this Data and
// whose header a capability with a declared detailGuard updates.
func guardedHeadersOf(world SemanticWorld, detail core.CanonicalID) []DetailSetRef {
	guarded := map[core.CanonicalID]bool{}
	for _, namespace := range world.Semantics() {
		for _, capability := range namespace.Capabilities {
			if capability.DetailGuard != "" && capability.Effect != nil {
				guarded[capability.Effect.Data] = true
			}
		}
	}
	var out []DetailSetRef
	for _, namespace := range world.Semantics() {
		for _, data := range namespace.Data {
			for _, relation := range data.Relations {
				if guarded[data.ID] && relation.Target == detail && relation.Cardinality == semantic.CardinalityMany {
					out = append(out, DetailSetRef{Relation: relation.ID, Target: detail, Parent: data.ID})
				}
			}
		}
	}
	return out
}
