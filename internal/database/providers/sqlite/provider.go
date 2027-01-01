package sqlite

import (
	"context"
	"fmt"
	"strings"
	"time"

	"tei/internal/database/physical"
	"tei/internal/database/provider"
	"tei/internal/environment"
)

// Provider implements the database/provider.Provider interface for SQLite.
type Provider struct {
	Catalog CatalogReader
	Now     func() time.Time
}

func (Provider) ID() environment.DatabaseProvider { return environment.ProviderSQLite }

func (Provider) Capabilities(context.Context, environment.DatabaseInstance) (provider.Capabilities, error) {
	return provider.Capabilities{
		provider.CapabilityMetadataRead: true,
		provider.CapabilityQuery:        true,
	}, nil
}

func (p Provider) Introspect(ctx context.Context, instance environment.DatabaseInstance) (physical.SchemaSnapshot, error) {
	if p.Catalog == nil {
		return physical.SchemaSnapshot{}, fmt.Errorf("sqlite catalog reader is nil")
	}
	tables, err := p.Catalog.Tables(ctx)
	if err != nil {
		return physical.SchemaSnapshot{}, fmt.Errorf("sqlite tables: %w", err)
	}
	columns, err := p.Catalog.Columns(ctx)
	if err != nil {
		return physical.SchemaSnapshot{}, fmt.Errorf("sqlite columns: %w", err)
	}
	pks, err := p.Catalog.PrimaryKeys(ctx)
	if err != nil {
		return physical.SchemaSnapshot{}, fmt.Errorf("sqlite primary keys: %w", err)
	}
	uniqueConstraints, err := p.Catalog.UniqueConstraints(ctx)
	if err != nil {
		return physical.SchemaSnapshot{}, fmt.Errorf("sqlite unique constraints: %w", err)
	}
	fks, err := p.Catalog.ForeignKeys(ctx)
	if err != nil {
		return physical.SchemaSnapshot{}, fmt.Errorf("sqlite foreign keys: %w", err)
	}
	indexes, err := p.Catalog.Indexes(ctx)
	if err != nil {
		return physical.SchemaSnapshot{}, fmt.Errorf("sqlite indexes: %w", err)
	}

	byName := map[string]int{}
	snapshot := physical.SchemaSnapshot{Database: instance.Definition}
	for _, meta := range tables {
		snapshot.Tables = append(snapshot.Tables, physical.Table{Schema: meta.Schema, Name: meta.Name, Kind: physical.TableKind(meta.Kind)})
		byName[meta.Schema+"."+meta.Name] = len(snapshot.Tables) - 1
	}
	for _, meta := range columns {
		i, ok := byName[meta.Schema+"."+meta.Table]
		if !ok {
			continue
		}
		t := &snapshot.Tables[i]
		t.Columns = append(t.Columns, physical.Column{Name: meta.Name, PhysicalType: meta.PhysicalType, Nullable: meta.Nullable, Default: meta.Default, Ordinal: meta.Ordinal})
	}
	for _, meta := range pks {
		if i, ok := byName[meta.Schema+"."+meta.Table]; ok {
			snapshot.Tables[i].PrimaryKey = append([]string(nil), meta.Columns...)
		}
	}
	for _, meta := range uniqueConstraints {
		if i, ok := byName[meta.Schema+"."+meta.Table]; ok {
			t := &snapshot.Tables[i]
			t.UniqueConstraints = append(t.UniqueConstraints, physical.UniqueConstraint{Name: meta.Name, NameGenerated: true, Columns: append([]string(nil), meta.Columns...)})
		}
	}
	for _, meta := range fks {
		if i, ok := byName[meta.Schema+"."+meta.Table]; ok {
			t := &snapshot.Tables[i]
			t.ForeignKeys = append(t.ForeignKeys, physical.ForeignKey{Name: meta.Name, NameGenerated: true, Columns: append([]string(nil), meta.Columns...), ReferencedSchema: meta.Schema, ReferencedTable: tableName(snapshot, meta.ReferencedTable), ReferencedColumns: append([]string(nil), meta.ReferencedColumns...), OnDelete: meta.OnDelete, OnUpdate: meta.OnUpdate})
		}
	}
	for _, meta := range indexes {
		i, ok := byName[meta.Schema+"."+meta.Table]
		if !ok {
			continue
		}
		index, err := physicalIndex(meta)
		if err != nil {
			return physical.SchemaSnapshot{}, err
		}
		t := &snapshot.Tables[i]
		t.Indexes = append(t.Indexes, index)
	}
	now := time.Now
	if p.Now != nil {
		now = p.Now
	}
	snapshot.CapturedAt = now().UTC().Format(time.RFC3339)
	return snapshot.Normalize(), nil
}

// tableName returns the table's own spelling: REFERENCES keeps the one it was
// written with. SQLite ignores the case of ASCII letters only, so "Ä" and "ä" are
// two tables, and a reference to a missing one is left as it is written.
func tableName(snapshot physical.SchemaSnapshot, name string) string {
	lower := func(s string) string {
		return strings.Map(func(r rune) rune {
			if 'A' <= r && r <= 'Z' {
				return r + 'a' - 'A'
			}
			return r
		}, s)
	}
	for _, table := range snapshot.Tables {
		if lower(table.Name) == lower(name) {
			return table.Name
		}
	}
	return name
}

// physicalIndex converts one observed SQLite index into the physical model.
//
// Two shapes are refused rather than approximated, because the model has no
// faithful form for them and an approximated index would make a Desired schema
// report convergence against something it does not describe:
//
//   - An expression key. PRAGMA index_xinfo reports cid=-2 for a key that is an
//     expression, and gives no way to read the expression text back, so the
//     reader cannot state what the key is.
//   - A partial index. PRAGMA index_list's partial flag says the index covers
//     only some rows; describing it as an ordinary index would claim it applies
//     to every row.
//
// Both are answers, not failures: the caller is told the index cannot be
// represented instead of being handed an index with no keys.
func physicalIndex(meta IndexMeta) (physical.Index, error) {
	if meta.PartialIndex {
		return physical.Index{}, fmt.Errorf("sqlite index %s.%s is a partial index, which the physical model cannot describe; it is not read as an ordinary index", meta.Table, meta.Name)
	}
	if len(meta.Keys) == 0 {
		return physical.Index{}, fmt.Errorf("sqlite index %s.%s reported no key columns", meta.Table, meta.Name)
	}
	keys := make([]physical.IndexKey, 0, len(meta.Keys))
	for _, key := range meta.Keys {
		if key.Expression {
			return physical.Index{}, fmt.Errorf("sqlite index %s.%s has an expression key, which the physical model cannot describe: PRAGMA index_xinfo does not return the expression text", meta.Table, meta.Name)
		}
		if key.Column == "" {
			return physical.Index{}, fmt.Errorf("sqlite index %s.%s reported a key with no column", meta.Table, meta.Name)
		}
		keys = append(keys, physical.IndexKey{
			Column:     key.Column,
			Collation:  key.Collation,
			Order:      physical.IndexOrder(key.Order),
			NullsOrder: physical.IndexNullsOrder(key.NullsOrder),
		})
	}
	index := physical.Index{
		Name:   meta.Name,
		Unique: meta.Unique,
		Method: meta.Method,
		Keys:   keys,
	}
	if index.Unique {
		// SQLite has no other treatment. Left empty, a declared unique index
		// would never compare equal to itself.
		index.UniqueNullTreatment = RealizationPolicy{}.IndexDefaults().UniqueNullTreatment
	}
	return index, nil
}
