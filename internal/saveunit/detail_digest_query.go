package saveunit

import (
	"fmt"
	"strings"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/detaildigest"
)

// DetailDigestQuery is the one statement a detail-set digest is computed from.
// The save and a generated application's read both use it, so the digest a
// person's screen carried and the digest the save compares have one definition.
type DetailDigestQuery struct {
	SQL     string
	Columns []detaildigest.Column
	// ParentKeys are the parent attributes whose values fill $1, $2, ....
	ParentKeys []core.CanonicalID
}

// DetailDigestQueryFor derives the statement from the declared relation and the
// detail mapping. Only declared attributes are read, by explicit expressions
// (never SELECT * or the database's row text), in the declared key's order
// (#8359). It does not guess a foreign key.
func DetailDigestQueryFor(world SemanticWorld, ref DetailSetRef, mapping persistence.Mapping) (DetailDigestQuery, error) {
	if mapping.Table == "" {
		return DetailDigestQuery{}, &ConfigError{
			Code:    "SAVE_PG_NO_MAPPING",
			Message: fmt.Sprintf("%s has no table in its persistence mapping", ref.Target),
		}
	}
	var out DetailDigestQuery
	var where []string
	pairs, err := headerColumns(world, ref, mapping)
	if err != nil {
		return DetailDigestQuery{}, err
	}
	for i, pair := range pairs {
		where = append(where, fmt.Sprintf("t.%s = $%d", pair.column, i+1))
		out.ParentKeys = append(out.ParentKeys, pair.header)
	}
	if len(where) == 0 {
		return DetailDigestQuery{}, &SaveError{
			Code:    "SAVE_PG_KEY_MISMATCH",
			Message: fmt.Sprintf("relation %s declares no key correspondence and no storage, so the detail set cannot be scoped to its parent", ref.Relation),
		}
	}
	selects := make([]string, 0, len(mapping.Columns))
	for _, column := range mapping.Columns {
		out.Columns = append(out.Columns, detaildigest.Column{
			Attribute: string(column.Attribute),
			Storage:   column.Storage,
			Precision: column.Precision,
			Scale:     column.Scale,
		})
		expression := "t." + column.Column
		if detaildigest.TakesExactText(column.Storage) || column.Storage == persistence.StorageVarchar || column.Storage == persistence.StorageText {
			// The exact text of the value, so the provider cannot round a decimal
			// or hand a date back as a Go type; and a char(n) without its padding,
			// however the store reads one elsewhere.
			expression += "::text"
		}
		if column.Storage == persistence.StorageDateTimeTZ {
			// In UTC, or a session east of it shows the last hours of 9999 as the
			// year 10000, which a connection that receives text cannot read.
			expression += " AT TIME ZONE 'UTC'"
		}
		selects = append(selects, expression)
	}
	order := make([]string, 0, len(mapping.PrimaryKey))
	for _, attribute := range mapping.PrimaryKey {
		column, ok := columnForAttribute(mapping, attribute)
		if !ok {
			return DetailDigestQuery{}, &ConfigError{
				Code:    "SAVE_PG_KEY_ATTRIBUTE_UNMAPPED",
				Message: fmt.Sprintf("%s primary key attribute %s does not resolve to a column, so the rows have no declared order", ref.Target, attribute),
			}
		}
		order = append(order, "t."+column.Column)
	}
	if len(order) == 0 {
		return DetailDigestQuery{}, &ConfigError{
			Code:    "SAVE_PG_KEY_EMPTY",
			Message: fmt.Sprintf("%s declares no key, so the rows have no declared order", ref.Target),
		}
	}
	out.SQL = fmt.Sprintf("SELECT %s FROM %s t WHERE %s ORDER BY %s",
		strings.Join(selects, ", "), mapping.Table, strings.Join(where, " AND "), strings.Join(order, ", "))
	return out, nil
}

// headerColumn is one attribute of a header's key and the detail column that
// stores it.
type headerColumn struct {
	header core.CanonicalID
	column string
}

// headerColumns says which detail columns name the header of a relation. The
// columns that store the relation say so, as they do for the read's coverage. A
// mapping without them may map the relation's child key as ordinary columns
// instead. An empty answer means the relation declares neither.
func headerColumns(world SemanticWorld, ref DetailSetRef, mapping persistence.Mapping) ([]headerColumn, error) {
	var out []headerColumn
	for _, storage := range mapping.RelationStorage {
		if storage.Relation != ref.Relation {
			continue
		}
		for _, component := range storage.Components {
			out = append(out, headerColumn{component.SourceAttribute, component.Column})
		}
	}
	if len(out) > 0 {
		return out, nil
	}
	for _, key := range declaredRelationKeys(world, ref.Parent, ref.Relation) {
		column, ok := columnForAttribute(mapping, key.TargetAttribute)
		if !ok {
			return nil, &ConfigError{
				Code:    "SAVE_PG_KEY_ATTRIBUTE_UNMAPPED",
				Message: fmt.Sprintf("%s child key %s does not resolve to a column", ref.Target, key.TargetAttribute),
			}
		}
		out = append(out, headerColumn{key.SourceAttribute, column.Column})
	}
	return out, nil
}

// DetailDigestUnsupported says that a declared guard cannot be carried out as
// configured: sending the request again cannot help.
func DetailDigestUnsupported(message string) error {
	return &ConfigError{Code: "SAVE_DETAIL_DIGEST_UNSUPPORTED", Message: message}
}
