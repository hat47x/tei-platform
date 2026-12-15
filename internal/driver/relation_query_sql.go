package driver

import (
	"fmt"
	"strings"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/database/sqlgen"
	"tei/internal/query"
	"tei/internal/semantic"
)

// RelationQuerySQL builds dialect-neutral SQL from a resolved relation query.
type RelationQuerySQL struct {
	Dialect    sqlgen.Dialect
	Resolved   query.ResolvedRelationQuery
	Parameters map[string]any
	Mappings   []persistence.Mapping
}

// BuildSelect builds a SELECT statement for the relation query.
func (b *RelationQuerySQL) BuildSelect() (sqlgen.SQL, error) {
	if len(b.Resolved.Steps) == 0 {
		return sqlgen.SQL{}, fmt.Errorf("relation query %s has no relation steps", b.Resolved.Query.ID)
	}
	root := b.Resolved.RootData
	rootTable := persistenceTable(root.ID, b.Mappings)
	if rootTable == "" {
		return sqlgen.SQL{}, fmt.Errorf("no persistence mapping for root data %s", root.ID)
	}
	columns, err := b.buildColumns(b.Mappings)
	if err != nil {
		return sqlgen.SQL{}, err
	}
	joins, err := b.buildJoins(b.Mappings)
	if err != nil {
		return sqlgen.SQL{}, err
	}
	where, err := b.buildWhere()
	if err != nil {
		return sqlgen.SQL{}, err
	}
	orderBy, err := b.buildOrderBy()
	if err != nil {
		return sqlgen.SQL{}, err
	}
	opts := sqlgen.SelectOptions{
		Table:      rootTable,
		Columns:    columns,
		Joins:      joins,
		Where:      where,
		OrderBy:    orderBy,
		Limit:      intPtr(b.Resolved.Query.PageSize),
		Offset:     intPtr(b.Resolved.Query.PageOffset),
		Parameters: b.Parameters,
	}
	return b.Dialect.Select(nil, opts)
}

func (b *RelationQuerySQL) buildColumns(mappings []persistence.Mapping) ([]string, error) {
	seen := map[string]bool{}
	var cols []string
	rootTable := persistenceTable(b.Resolved.RootData.ID, mappings)
	for _, col := range b.Resolved.Query.ResultColumns {
		_, column, err := lookupColumn(col.Attribute, mappings)
		if err != nil {
			return nil, err
		}
		// The qualifier comes from the Data the attribute belongs to: a joined
		// Data is only reachable through the alias its JOIN introduced.
		qualifier := rootTable
		if dataID := dataOfAttribute(col.Attribute, mappings); dataID != "" {
			qualifier = b.qualifierFor(dataID, mappings)
		}
		ref := fmt.Sprintf("%s.%s", qualifier, column)
		// The statement names its result columns after the DECLARED result
		// columns, not after the database columns. Without the alias a joined
		// query hands back "id"/"name" while the semantic mapping that turns the
		// answer into attribute values looks for "order_id"/"name", so a real
		// execution could not be mapped at all. The alias is the seam where the
		// declaration and the database column meet.
		name, nameErr := resultColumnName(col.Column)
		if nameErr != nil {
			return nil, nameErr
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		cols = append(cols, fmt.Sprintf("%s AS %s", ref, name))
	}
	if len(cols) == 0 {
		return nil, fmt.Errorf("relation query %s has no resolvable result columns", b.Resolved.Query.ID)
	}
	return cols, nil
}

func (b *RelationQuerySQL) buildJoins(mappings []persistence.Mapping) ([]sqlgen.JoinClause, error) {
	var joins []sqlgen.JoinClause
	for i, step := range b.Resolved.Steps {
		if step.JoinTable != "" {
			// A many-to-many step reaches its target THROUGH the join table:
			// the source is joined to the join table by the key whose source
			// attribute belongs to the source Data, and the target is joined to
			// the join table by the key whose source attribute belongs to the
			// TARGET Data. Which key is which is read from the attributes, not
			// from the order they were listed in, and every reference is a
			// column of the mapped table (never the attribute name).
			joinTable := persistenceTable(core.CanonicalID(step.JoinTable), mappings)
			if joinTable == "" {
				return nil, fmt.Errorf("no persistence mapping for join table %s in step %d", step.JoinTable, i)
			}
			alias := fmt.Sprintf("rel_%d", i)
			if step.Step.Alias != "" {
				alias = step.Step.Alias
			}
			targetAlias := fmt.Sprintf("rel_%d_target", i)
			var sourceJoin, targetJoin []sqlgen.Condition
			keyed := map[core.CanonicalID]bool{}
			for _, key := range step.Relation.Keys {
				side := dataOfAttribute(key.SourceAttribute, mappings)
				joinTableColumn, _, err := lookupColumn(key.TargetAttribute, mappings)
				joinTableData := dataOfAttribute(key.TargetAttribute, mappings)
				if err != nil {
					return nil, err
				}
				if joinTableData != "" && joinTableData != core.CanonicalID(step.JoinTable) {
					return nil, fmt.Errorf("relation %s key %s does not name a column of the join table %s", step.Relation.ID, key.TargetAttribute, step.JoinTable)
				}
				_ = joinTableColumn
				switch side {
				case step.Source.ID:
					_, sourceColumn, err := lookupColumn(key.SourceAttribute, mappings)
					if err != nil {
						return nil, err
					}
					_, targetColumn, err := lookupColumn(key.TargetAttribute, mappings)
					if err != nil {
						return nil, err
					}
					sourceJoin = append(sourceJoin, sqlgen.Condition{
						Expression: fmt.Sprintf("%s.%s = %s.%s", b.qualifierFor(step.Source.ID, mappings), sourceColumn, alias, targetColumn),
						LogicalOp:  "AND",
					})
					keyed[step.Source.ID] = true
				case step.Target.ID:
					_, joinColumn, err := lookupColumn(key.TargetAttribute, mappings)
					if err != nil {
						return nil, err
					}
					_, targetColumn, err := lookupColumn(key.SourceAttribute, mappings)
					if err != nil {
						return nil, err
					}
					targetJoin = append(targetJoin, sqlgen.Condition{
						Expression: fmt.Sprintf("%s.%s = %s.%s", alias, joinColumn, targetAlias, targetColumn),
						LogicalOp:  "AND",
					})
					keyed[step.Target.ID] = true
				default:
					return nil, fmt.Errorf("relation %s key %s->%s belongs to neither the source %s nor the target %s through the join table %s",
						step.Relation.ID, key.SourceAttribute, key.TargetAttribute, step.Source.ID, step.Target.ID, step.JoinTable)
				}
			}
			if !keyed[step.Source.ID] || !keyed[step.Target.ID] {
				return nil, fmt.Errorf("relation %s through join table %s does not key both the source %s and the target %s",
					step.Relation.ID, step.JoinTable, step.Source.ID, step.Target.ID)
			}
			sourceJoin[0].LogicalOp = ""
			targetJoin[0].LogicalOp = ""
			joins = append(joins, sqlgen.JoinClause{
				Kind:  "LEFT",
				Table: joinTable,
				Alias: alias,
				On:    sourceJoin,
			})
			targetTable := persistenceTable(step.Target.ID, mappings)
			if targetTable == "" {
				return nil, fmt.Errorf("no persistence mapping for target data %s in step %d", step.Target.ID, i)
			}
			joins = append(joins, sqlgen.JoinClause{
				Kind:  "LEFT",
				Table: targetTable,
				Alias: targetAlias,
				On:    targetJoin,
			})
			continue
		}
		targetTable := persistenceTable(step.Target.ID, mappings)
		if targetTable == "" {
			return nil, fmt.Errorf("no persistence mapping for target data %s in step %d", step.Target.ID, i)
		}
		on, err := b.buildJoinCondition(step, mappings)
		if err != nil {
			return nil, err
		}
		kind, err := joinKindFor(step.Step.JoinKind, i)
		if err != nil {
			return nil, err
		}
		alias := fmt.Sprintf("rel_%d", i)
		if step.Step.Alias != "" {
			alias = step.Step.Alias
		}
		joins = append(joins, sqlgen.JoinClause{
			Kind:  kind,
			Table: targetTable,
			Alias: alias,
			On:    on,
		})
	}
	return joins, nil
}

// joinKinds is the closed set of JOIN kinds a Relation Query may ask for,
// spelled as the SQL keyword the generator emits. It is closed because the
// kind is written into the statement as text: a value outside this set would
// let a declaration put arbitrary SQL where a join keyword belongs.
//
// The set is the four join kinds the SQL standard names for a two-table join.
// A natural join is not here: it derives its condition from matching column
// names, which is a different meaning from the key condition this builder
// writes, so accepting the word would silently change what is joined.
var joinKinds = map[string]string{
	"INNER": "INNER",
	"LEFT":  "LEFT",
	"RIGHT": "RIGHT",
	"FULL":  "FULL",
}

// defaultJoinKind is what a step that states no kind joins with. It is a left
// join because a relation traversal must not drop the parent row when the
// related row is absent; dropping it would silently narrow the result.
const defaultJoinKind = "LEFT"

// joinKindFor returns the SQL join keyword for a declared kind, or the default
// when the step states none.
//
// The accepted spelling is the SQL keyword itself. Matching is case-insensitive
// so `left` and `LEFT` mean the same join, and a value outside the closed set is
// refused with the step it appeared in. Refusing rather than falling back keeps
// a typo from silently becoming the default: a step that asked for `LEFT OJTER`
// joins nothing the author asked for, and answering anyway would hide it.
func joinKindFor(declared string, step int) (string, error) {
	if declared == "" {
		return defaultJoinKind, nil
	}
	kind, ok := joinKinds[strings.ToUpper(strings.TrimSpace(declared))]
	if !ok {
		return "", fmt.Errorf(
			"relation query step %d states the join kind %q, which is not one of INNER, LEFT, RIGHT or FULL; "+
				"the kind is written into the statement, so a value outside that set is refused rather than passed through",
			step, declared)
	}
	return kind, nil
}

func (b *RelationQuerySQL) buildJoinCondition(step query.ResolvedRelationStep, mappings []persistence.Mapping) ([]sqlgen.Condition, error) {
	var conditions []sqlgen.Condition
	for _, key := range step.Relation.Keys {
		srcTable, srcCol, err := lookupColumn(key.SourceAttribute, mappings)
		if err != nil {
			return nil, err
		}
		tgtTable, tgtCol, err := lookupColumn(key.TargetAttribute, mappings)
		if err != nil {
			return nil, err
		}
		if srcTable == "" || tgtTable == "" {
			return nil, fmt.Errorf("missing persistence mapping for join between %s and %s", step.Source.ID, step.Target.ID)
		}
		// A join compares two columns, so it is written as a raw expression:
		// the structured Column/Operator/Value form binds Value as a query
		// parameter, which turns the join into "column = $n".
		conditions = append(conditions, sqlgen.Condition{
			Expression: fmt.Sprintf("%s.%s = %s.%s", b.qualifierFor(step.Source.ID, mappings), srcCol, b.qualifierFor(step.Target.ID, mappings), tgtCol),
			LogicalOp:  "AND",
		})
	}
	if len(conditions) == 0 {
		return nil, fmt.Errorf("relation %s has no keys for join condition", step.Relation.ID)
	}
	conditions[0].LogicalOp = ""
	return conditions, nil
}

func (b *RelationQuerySQL) buildWhere() ([]sqlgen.Condition, error) {
	var where []sqlgen.Condition
	for _, f := range b.Resolved.Query.Filters {
		if f.Expression != "" {
			where = append(where, sqlgen.Condition{
				Expression: f.Expression,
			})
		}
		if f.Temporal != nil {
			if f.Temporal.ValidAt != "" {
				where = append(where, sqlgen.Condition{
					Expression: fmt.Sprintf("AS OF %s", f.Temporal.ValidAt),
				})
			}
			if f.Temporal.From != "" && f.Temporal.To != "" {
				where = append(where, sqlgen.Condition{
					Expression: fmt.Sprintf("BETWEEN %s AND %s", f.Temporal.From, f.Temporal.To),
				})
			}
		}
	}
	return where, nil
}

func (b *RelationQuerySQL) buildOrderBy() ([]sqlgen.OrderClause, error) {
	var orderBy []sqlgen.OrderClause
	for _, s := range b.Resolved.Query.Sorts {
		desc := false
		expr := s.Expression
		if stringsHasSuffix(expr, " desc") {
			desc = true
			expr = stringsTrimSuffix(expr, " desc")
		} else if stringsHasSuffix(expr, " DESC") {
			desc = true
			expr = stringsTrimSuffix(expr, " DESC")
		}
		orderBy = append(orderBy, sqlgen.OrderClause{
			Column: expr,
			Desc:   desc,
		})
	}
	return orderBy, nil
}

// resultColumnName validates the name a result column is answered under and
// returns it unchanged when it is a safe bare identifier. The name is written
// into the statement as text, so it is checked rather than quoted: a name that
// is not a plain identifier could not be trusted in either dialect without a
// quoting rule this builder does not have, and refusing it keeps the caller's
// declaration from putting arbitrary text where a column alias belongs.
func resultColumnName(name string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("a result column states no name; the answer could not be keyed to the declaration")
	}
	for i, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r == '_':
		case r >= '0' && r <= '9':
			if i == 0 {
				return "", fmt.Errorf("result column name %q starts with a digit; the alias would not be a plain identifier in every dialect", name)
			}
		default:
			return "", fmt.Errorf("result column name %q holds %q; a result column alias must be a plain identifier (letters, digits, underscore)", name, r)
		}
	}
	return name, nil
}

func persistenceTable(dataID core.CanonicalID, mappings []persistence.Mapping) string {
	for _, m := range mappings {
		if m.SemanticData == dataID {
			return m.Table
		}
	}
	return ""
}

func lookupColumn(attr core.CanonicalID, mappings []persistence.Mapping) (table, column string, err error) {
	for _, m := range mappings {
		for _, col := range m.Columns {
			if col.Attribute == attr {
				return m.Table, col.Column, nil
			}
		}
	}
	return "", "", fmt.Errorf("no persistence mapping for attribute %s", attr)
}

// stepAlias is the SQL alias a step's joined Data is reachable through. A
// step without a join table joins the target data directly under this alias;
// a step with a join table first joins the join table under it and then the
// target data under rel_<i>_target.
func stepAlias(i int, step query.ResolvedRelationStep) string {
	if step.Step.Alias != "" {
		return step.Step.Alias
	}
	return fmt.Sprintf("rel_%d", i)
}

// qualifierFor returns the expression a result column of dataID is read
// through: the root data is named by its table, and a joined data by the alias
// the FROM clause gave it. Referring to a joined table by its own name is
// invalid SQL once the join states an alias, which is why the column list and
// the join conditions share this one resolution.
func (b *RelationQuerySQL) qualifierFor(dataID core.CanonicalID, mappings []persistence.Mapping) string {
	if dataID == b.Resolved.RootData.ID {
		return persistenceTable(dataID, mappings)
	}
	for i, step := range b.Resolved.Steps {
		alias := stepAlias(i, step)
		if step.JoinTable != "" {
			if core.CanonicalID(step.JoinTable) == dataID {
				return alias
			}
			if step.Target.ID == dataID {
				return fmt.Sprintf("rel_%d_target", i)
			}
			continue
		}
		if step.Target.ID == dataID {
			return alias
		}
	}
	return persistenceTable(dataID, mappings)
}

// dataOfAttribute names the Data that declares one attribute, so a column
// reference can be read through the alias of the Data it belongs to.
func dataOfAttribute(attr core.CanonicalID, mappings []persistence.Mapping) core.CanonicalID {
	for _, m := range mappings {
		for _, col := range m.Columns {
			if col.Attribute == attr {
				return m.SemanticData
			}
		}
	}
	return ""
}

func intPtr(n int) *int {
	if n <= 0 {
		return nil
	}
	return &n
}

func stringsHasSuffix(s, suffix string) bool {
	return len(s) >= len(suffix) && s[len(s)-len(suffix):] == suffix
}

func stringsTrimSuffix(s, suffix string) string {
	if stringsHasSuffix(s, suffix) {
		return s[:len(s)-len(suffix)]
	}
	return s
}

func lookupSourceKey(keys []semantic.RelationKey) string {
	if len(keys) > 0 {
		return string(keys[0].SourceAttribute)
	}
	return ""
}

func lookupTargetKey(keys []semantic.RelationKey) string {
	if len(keys) > 0 {
		return string(keys[0].TargetAttribute)
	}
	return ""
}
