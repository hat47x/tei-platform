package mysql

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"tei/internal/database/physical"
	"tei/internal/database/provider"
	"tei/internal/environment"
)

// Provider implements the database/provider.Provider interface for MySQL.
//
// The first slice carries the read path: catalog introspection through
// information_schema and the physical realization policy behind
// tei desired-schema. The row runners (contract query, relation query, row
// write) are a later slice and stay out of these capabilities.
type Provider struct {
	Catalog CatalogReader
	Now     func() time.Time
}

func (Provider) ID() environment.DatabaseProvider { return environment.ProviderMySQL }

func (Provider) Capabilities(context.Context, environment.DatabaseInstance) (provider.Capabilities, error) {
	return provider.Capabilities{
		provider.CapabilityMetadataRead: true,
	}, nil
}

func (p Provider) Introspect(ctx context.Context, instance environment.DatabaseInstance) (physical.SchemaSnapshot, error) {
	if p.Catalog == nil {
		return physical.SchemaSnapshot{}, fmt.Errorf("mysql catalog reader is nil")
	}
	tables, err := p.Catalog.Tables(ctx)
	if err != nil {
		return physical.SchemaSnapshot{}, fmt.Errorf("mysql tables: %w", err)
	}
	columns, err := p.Catalog.Columns(ctx)
	if err != nil {
		return physical.SchemaSnapshot{}, fmt.Errorf("mysql columns: %w", err)
	}
	pks, err := p.Catalog.PrimaryKeys(ctx)
	if err != nil {
		return physical.SchemaSnapshot{}, fmt.Errorf("mysql primary keys: %w", err)
	}
	uniqueConstraints, err := p.Catalog.UniqueConstraints(ctx)
	if err != nil {
		return physical.SchemaSnapshot{}, fmt.Errorf("mysql unique constraints: %w", err)
	}
	fks, err := p.Catalog.ForeignKeys(ctx)
	if err != nil {
		return physical.SchemaSnapshot{}, fmt.Errorf("mysql foreign keys: %w", err)
	}
	indexes, err := p.Catalog.Indexes(ctx)
	if err != nil {
		return physical.SchemaSnapshot{}, fmt.Errorf("mysql indexes: %w", err)
	}

	// In MySQL a unique index IS the unique constraint: measured on 8.4.11,
	// information_schema.TABLE_CONSTRAINTS lists a UNIQUE constraint and
	// information_schema.STATISTICS lists the same name with NON_UNIQUE = 0.
	// The two spellings observe as one constraint: every NON_UNIQUE = 0 index
	// is carried as a unique constraint (named as the index names it), and the
	// ordinary index list keeps only NON_UNIQUE = 1.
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
			t.UniqueConstraints = append(t.UniqueConstraints, physical.UniqueConstraint{Name: meta.Name, Columns: append([]string(nil), meta.Columns...)})
		}
	}
	for _, meta := range fks {
		if i, ok := byName[meta.Schema+"."+meta.Table]; ok {
			t := &snapshot.Tables[i]
			t.ForeignKeys = append(t.ForeignKeys, physical.ForeignKey{Name: meta.Name, Columns: append([]string(nil), meta.Columns...), ReferencedSchema: meta.ReferencedSchema, ReferencedTable: meta.ReferencedTable, ReferencedColumns: append([]string(nil), meta.ReferencedColumns...), OnDelete: meta.OnDelete})
		}
	}
	// MySQL implements a foreign key through its backing index, and names the
	// index after the constraint when it creates one (measured on 8.4.11: the
	// index rt_fk_rt_child_cascade appears in information_schema.STATISTICS
	// after the ALTER ADD CONSTRAINT of the same name). The index is the
	// foreign key's implementation, not a separate declared index — the same
	// reason the PRIMARY index is excluded in the catalog — so indexes named
	// after this table's foreign keys are skipped.
	fkIndexNames := map[string]bool{}
	for _, fk := range fks {
		fkIndexNames[fk.Table+"."+fk.Name] = true
	}
	for _, meta := range indexes {
		i, ok := byName[meta.Schema+"."+meta.Table]
		if !ok {
			continue
		}
		t := &snapshot.Tables[i]
		if meta.Unique {
			// STATISTICS also exposes prefix lengths. Check them before
			// treating the index as the constraint reported by the catalog.
			if _, err := indexKeys(meta); err != nil {
				return physical.SchemaSnapshot{}, err
			}
			columns := keyColumns(meta)
			matched := false
			for _, constraint := range t.UniqueConstraints {
				if constraint.Name != meta.Name {
					continue
				}
				if !slices.Equal(constraint.Columns, columns) {
					return physical.SchemaSnapshot{}, fmt.Errorf("mysql unique constraint %s on %s: catalog and index columns differ", meta.Name, meta.Table)
				}
				matched = true
				break
			}
			if !matched {
				t.UniqueConstraints = append(t.UniqueConstraints, physical.UniqueConstraint{Name: meta.Name, Columns: columns})
			}
			continue
		}
		if fkIndexNames[meta.Table+"."+meta.Name] {
			continue
		}
		if meta.Method != "" && !strings.EqualFold(meta.Method, "BTREE") {
			return physical.SchemaSnapshot{}, fmt.Errorf("mysql cannot report index %s on %s: %s indexes are not representable in the physical model (measured on 8.4.11: SHOW INDEX reports Index_type = %s), so the observation would silently lose it", meta.Name, meta.Table, meta.Method, meta.Method)
		}
		keys, err := indexKeys(meta)
		if err != nil {
			return physical.SchemaSnapshot{}, err
		}
		t.Indexes = append(t.Indexes, physical.Index{Name: meta.Name, Method: "BTREE", Keys: keys})
	}
	return snapshot, nil
}

// indexKeys converts the catalog's key list into the physical model's, and
// refuses a prefix index by name: SUB_PART says only the leading characters
// are indexed, the physical model has no field for that, and an observation
// that dropped it would compare equal to a whole-column index.
func indexKeys(meta IndexMeta) ([]physical.IndexKey, error) {
	var keys []physical.IndexKey
	for _, k := range meta.Keys {
		if k.SubPart.Valid {
			return nil, fmt.Errorf("mysql cannot report index %s on %s: the key on %s indexes a prefix of %v characters (SUB_PART), which the physical model does not carry, so the observation would silently lose the prefix", meta.Name, meta.Table, k.Column, k.SubPart.Int64)
		}
		key := physical.IndexKey{Column: k.Column, Order: physical.IndexOrder(k.Order)}
		if key.Order == "" {
			key.Order = physical.IndexOrderDefault
		}
		key.NullsOrder = physical.IndexNullsOrderDefault
		keys = append(keys, key)
	}
	return keys, nil
}

func keyColumns(meta IndexMeta) []string {
	out := make([]string, len(meta.Keys))
	for i, k := range meta.Keys {
		out[i] = k.Column
	}
	return out
}
