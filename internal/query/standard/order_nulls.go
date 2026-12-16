package standard

import (
	"fmt"
	"strconv"
	"strings"
)

// CheckOrderNulls is the design-time check for #5800: an ORDER BY key that can
// be NULL must say NULLS FIRST or NULLS LAST, because PostgreSQL and SQLite
// place NULL differently when it is omitted. The parser stays permissive; this
// check needs the schema, which only the caller has.
//
// notNull reports that a column, read by the given (sub)query, cannot be NULL.
// Every other key (a function, a CASE, a column notNull does not vouch for, any
// key of a compound query) counts as nullable; only a non-NULL literal is known
// to hold a value.
func CheckOrderNulls(q *StandardQuery, notNull func(*StandardQuery, Column) bool) []Diagnostic {
	var out []Diagnostic
	queryContains(q, map[*StandardQuery]bool{}, func(q *StandardQuery) bool {
		var items []ProjectItem
		compound := false
		for _, n := range q.Nodes {
			switch v := n.(type) {
			case *Project:
				items = v.Items
			case *Union:
				compound = true
			}
		}
		for _, n := range q.Nodes {
			sort, ok := n.(*Sort)
			if !ok {
				continue
			}
			for _, k := range sort.Keys {
				if k.NullsFirst != nil || (!compound && keyNeverNull(q, outputExpr(k.Expr, items), notNull)) {
					continue
				}
				out = append(out, Diagnostic{
					Code:     "ORDER_NULLS_UNSPECIFIED",
					Message:  fmt.Sprintf("ORDER BY key %s can be NULL; write NULLS FIRST or NULLS LAST", orderKeyText(k.Expr)),
					Span:     k.Span,
					Severity: SeverityError,
				})
			}
		}
		return false
	})
	return out
}

// outputExpr follows a key that names a select item, by position or by alias.
func outputExpr(e Expr, items []ProjectItem) Expr {
	switch v := e.(type) {
	case *Literal:
		if v.Kind != "number" {
			return e
		}
		if i, err := strconv.Atoi(v.Value); err == nil && i >= 1 && i <= len(items) {
			for _, item := range items[:i] {
				if l, ok := item.Expr.(*Literal); ok && l.Kind == "star" {
					return nil
				}
			}
			return items[i-1].Expr
		}
		return nil
	case *Column:
		if v.Qualifier == "" {
			for _, item := range items {
				if strings.EqualFold(item.Alias, v.Name) {
					return item.Expr
				}
			}
		}
	}
	return e
}

func keyNeverNull(q *StandardQuery, e Expr, notNull func(*StandardQuery, Column) bool) bool {
	switch v := e.(type) {
	case *Column:
		return notNull != nil && notNull(q, *v)
	case *Literal:
		return v.Kind != "null" && v.Kind != "star"
	}
	return false
}

func orderKeyText(e Expr) string {
	switch v := e.(type) {
	case *Column:
		if v.Qualifier != "" {
			return v.Qualifier + "." + v.Name
		}
		return v.Name
	case *Literal:
		return v.Value
	}
	return "expression"
}
