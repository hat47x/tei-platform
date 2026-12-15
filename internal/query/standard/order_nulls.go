package standard

import "fmt"

// CheckOrderNulls is the design-time check for #5800: an ORDER BY key that can
// be NULL must say NULLS FIRST or NULLS LAST, because PostgreSQL and SQLite
// place NULL differently when it is omitted. The parser stays permissive; this
// check needs the schema, which only the caller has.
//
// notNull reports that a column is declared NOT NULL. Every other key (a
// function, a CASE, a column notNull does not vouch for) counts as nullable;
// only a non-NULL literal is known to hold a value.
func CheckOrderNulls(q *StandardQuery, notNull func(Column) bool) []Diagnostic {
	var out []Diagnostic
	queryContains(q, map[*StandardQuery]bool{}, func(q *StandardQuery) bool {
		for _, n := range q.Nodes {
			sort, ok := n.(*Sort)
			if !ok {
				continue
			}
			for _, k := range sort.Keys {
				if k.NullsFirst != nil || keyNeverNull(k.Expr, notNull) {
					continue
				}
				span := sort.Span
				if c, ok := k.Expr.(*Column); ok && c.Span != (SourceSpan{}) {
					span = c.Span
				}
				out = append(out, Diagnostic{
					Code:     "ORDER_NULLS_UNSPECIFIED",
					Message:  fmt.Sprintf("ORDER BY key %s can be NULL; write NULLS FIRST or NULLS LAST", orderKeyText(k.Expr)),
					Span:     span,
					Severity: SeverityError,
				})
			}
		}
		return false
	})
	return out
}

func keyNeverNull(e Expr, notNull func(Column) bool) bool {
	switch v := e.(type) {
	case *Column:
		return notNull != nil && notNull(*v)
	case *Literal:
		return v.Kind != "null"
	}
	return false
}

func orderKeyText(e Expr) string {
	if c, ok := e.(*Column); ok {
		if c.Qualifier != "" {
			return c.Qualifier + "." + c.Name
		}
		return c.Name
	}
	return "expression"
}
