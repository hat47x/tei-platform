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
	keys := declaredRelationKeys(world, ref.Parent, ref.Relation)
	if len(keys) == 0 {
		return DetailDigestQuery{}, &SaveError{
			Code:    "SAVE_PG_KEY_MISMATCH",
			Message: fmt.Sprintf("relation %s declares no key correspondence, so the detail set cannot be scoped to its parent", ref.Relation),
		}
	}
	var out DetailDigestQuery
	where := make([]string, 0, len(keys))
	for _, key := range keys {
		column, ok := columnForAttribute(mapping, key.TargetAttribute)
		if !ok {
			return DetailDigestQuery{}, &ConfigError{
				Code:    "SAVE_PG_KEY_ATTRIBUTE_UNMAPPED",
				Message: fmt.Sprintf("%s child key %s does not resolve to a column", ref.Target, key.TargetAttribute),
			}
		}
		where = append(where, fmt.Sprintf("t.%s = $%d", column.Column, len(where)+1))
		out.ParentKeys = append(out.ParentKeys, key.SourceAttribute)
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
		if column.Storage == persistence.StorageDecimal {
			// The exact text of a decimal, so the provider cannot round it on
			// the way into the digest.
			expression += "::text"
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
