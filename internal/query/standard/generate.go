package standard

import (
	"fmt"
	"strings"
)

// StandardToSQL converts a StandardQuery back to SQL.
func StandardToSQL(q *StandardQuery) (string, []Diagnostic) {
	if q == nil {
		return "", []Diagnostic{{Code: "EMPTY_QUERY", Message: "query is nil"}}
	}
	// Opaque stores unsupported native SQL for review. A nested Opaque
	// must also stop SQL generation: expression and FROM subquery emitters
	// do not propagate child diagnostics to this caller.
	if queryContainsOpaque(q, map[*StandardQuery]bool{}) {
		return "", []Diagnostic{{
			Code: "OPAQUE_QUERY_UNSUPPORTED", Message: "opaque native SQL cannot be regenerated from StandardQuery",
			Severity: SeverityUnsupported,
		}}
	}
	// Nested expression and FROM emitters do not propagate child diagnostics.
	// Reject a set tail that cannot be regenerated anywhere in the query first.
	if queryContains(q, map[*StandardQuery]bool{}, hasUnsupportedSetTail) {
		return "", []Diagnostic{{Code: "UNSUPPORTED_SET_TAIL", Message: "cannot safely regenerate the operations above the set expression", Severity: SeverityUnsupported}}
	}
	// A flat SQL set expression cannot represent every grouping of the IR.
	// Check nested scopes too, since expression emitters discard diagnostics.
	if queryContains(q, map[*StandardQuery]bool{}, hasUnsupportedSetComposition) {
		return "", []Diagnostic{{Code: "UNSUPPORTED_SET_COMPOSITION", Message: "cannot safely flatten the set expression or its operand-local tail", Severity: SeverityUnsupported}}
	}
	var diags []Diagnostic
	var sb strings.Builder

	if len(q.CTEs) > 0 {
		sb.WriteString("WITH ")
		for i, cte := range q.CTEs {
			if i > 0 {
				sb.WriteString(", ")
			}
			sb.WriteString(cte.ID)
			sb.WriteString(" AS (")
			sql, d := StandardToSQL(cte.Query)
			diags = append(diags, d...)
			if sql == "" {
				// Never emit WITH name AS () when a nested query is unsupported.
				return "", diags
			}
			sb.WriteString(sql)
			sb.WriteString(")")
		}
		sb.WriteString(" ")
	}

	ctePrefix := sb.String()

	var scans []*Scan
	var joins []*Join
	var where *Filter
	var having *Filter
	var agg *Aggregate
	var proj *Project
	var sort *Sort
	var limit *Limit
	var hasDistinct bool
	var union *Union
	subqueries := make(map[string]*Subquery)

	for _, n := range q.Nodes {
		switch v := n.(type) {
		case *Scan:
			scans = append(scans, v)
		case *Join:
			joins = append(joins, v)
		case *Filter:
			if v.Having {
				having = v
			} else {
				where = v
			}
		case *Aggregate:
			agg = v
		case *Project:
			proj = v
		case *Sort:
			sort = v
		case *Limit:
			limit = v
		case *Distinct:
			hasDistinct = true
		case *Subquery:
			subqueries[v.ID] = v
		case *Union:
			union = v
		}
	}

	sb.WriteString("SELECT ")
	if hasDistinct {
		sb.WriteString("DISTINCT ")
	}
	if proj != nil && len(proj.Items) > 0 {
		for i, item := range proj.Items {
			if i > 0 {
				sb.WriteString(", ")
			}
			sb.WriteString(exprSQL(item.Expr, subqueries))
			if item.Alias != "" {
				sb.WriteString(" AS ")
				sb.WriteString(item.Alias)
			}
		}
	} else {
		sb.WriteString("*")
	}

	sb.WriteString(" FROM ")
	if len(scans) > 0 {
		writeScan(&sb, scans[0], subqueries)
	}
	for _, join := range joins {
		sb.WriteString(" ")
		sb.WriteString(strings.ToUpper(join.Kind))
		sb.WriteString(" JOIN ")
		var right *Scan
		for _, s := range scans {
			if s.ID == join.Right {
				right = s
				break
			}
		}
		if right == nil {
			used := map[string]bool{}
			for _, s := range scans {
				used[s.ID] = true
			}
			for _, s := range scans {
				if !used[s.ID] {
					right = s
					break
				}
			}
		}
		if right != nil {
			writeScan(&sb, right, subqueries)
		} else {
			sb.WriteString("<unknown>")
		}
		if len(join.Using) > 0 {
			sb.WriteString(" USING (")
			for i, c := range join.Using {
				if i > 0 {
					sb.WriteString(", ")
				}
				sb.WriteString(c)
			}
			sb.WriteString(")")
		} else if join.Condition != nil {
			sb.WriteString(" ON ")
			sb.WriteString(exprSQL(join.Condition, subqueries))
		}
	}

	if where != nil {
		sb.WriteString(" WHERE ")
		sb.WriteString(exprSQL(where.Condition, subqueries))
	}

	if agg != nil && len(agg.Grouping) > 0 {
		sb.WriteString(" GROUP BY ")
		for i, g := range agg.Grouping {
			if i > 0 {
				sb.WriteString(", ")
			}
			sb.WriteString(exprSQL(g, subqueries))
		}
	}

	if having != nil {
		sb.WriteString(" HAVING ")
		sb.WriteString(exprSQL(having.Condition, subqueries))
	}

	writeQueryTail(&sb, sort, limit, subqueries)

	mainSQL := sb.String()

	if union != nil {
		subqueries := make(map[string]*Subquery)
		for _, n := range q.Nodes {
			if s, ok := n.(*Subquery); ok {
				subqueries[s.ID] = s
			}
		}
		leftNodes := reachableNodes(q.Nodes, union.Left)
		rightNodes := reachableNodes(q.Nodes, union.Right)
		outerSort, outerLimit, ok := setOuterTail(q, union, leftNodes, rightNodes)
		if !ok {
			return "", append(diags, Diagnostic{Code: "UNSUPPORTED_SET_TAIL", Message: "cannot safely regenerate the operations above the set expression", Severity: SeverityUnsupported})
		}
		leftSQL, d := StandardToSQL(&StandardQuery{Dialect: q.Dialect, Nodes: leftNodes})
		diags = append(diags, d...)
		rightSQL, d := StandardToSQL(&StandardQuery{Dialect: q.Dialect, Nodes: rightNodes})
		diags = append(diags, d...)
		op := "UNION"
		switch strings.ToLower(union.Kind) {
		case "intersect":
			op = "INTERSECT"
		case "except":
			op = "EXCEPT"
		}
		if union.All {
			op += " ALL"
		}
		var compound strings.Builder
		// The WITH clause belongs to the compound query scope, not its operands.
		compound.WriteString(ctePrefix)
		compound.WriteString(leftSQL + " " + op + " " + rightSQL)
		writeQueryTail(&compound, outerSort, outerLimit, subqueries)
		return compound.String(), diags
	}

	return mainSQL, diags
}

// hasUnsupportedSetComposition limits flat emission to a left-associated
// chain of the same set operator. Mixed operators have dialect-dependent
// precedence; right-nested operands and operand-local tails require explicit
// SQL scopes that this emitter does not yet construct.
func hasUnsupportedSetComposition(q *StandardQuery) bool {
	kind := func(u *Union) string {
		if u.Kind == "" {
			return "union"
		}
		return strings.ToLower(u.Kind)
	}
	for _, n := range q.Nodes {
		u, ok := n.(*Union)
		if !ok {
			continue
		}
		k := kind(u)
		if k != "union" && k != "intersect" && k != "except" {
			return true
		}
		for side, root := range []string{u.Left, u.Right} {
			for _, operand := range reachableNodes(q.Nodes, root) {
				switch v := operand.(type) {
				case *Union:
					if side == 1 || kind(v) != k {
						return true
					}
				case *Sort, *Limit:
					return true
				}
			}
		}
	}
	return false
}

func hasUnsupportedSetTail(q *StandardQuery) bool {
	var union *Union
	for _, n := range q.Nodes {
		if v, ok := n.(*Union); ok {
			union = v
		}
	}
	if union == nil || q.Root == "" || q.Root == union.NodeID {
		return false
	}
	_, _, ok := setOuterTail(q, union, reachableNodes(q.Nodes, union.Left), reachableNodes(q.Nodes, union.Right))
	return !ok
}

// setOuterTail recognizes only a Limit and/or Sort explicitly connected above
// the set operation. Do not reuse the last Sort or Limit found in a branch.
func setOuterTail(q *StandardQuery, union *Union, leftNodes, rightNodes []Node) (*Sort, *Limit, bool) {
	if q.Root == "" || q.Root == union.NodeID {
		return nil, nil, true
	}
	root := q.Root
	var sort *Sort
	var limit *Limit
	for _, n := range q.Nodes {
		if v, ok := n.(*Limit); ok && v.NodeID == root {
			limit = v
			root = v.Input
			break
		}
	}
	for _, n := range q.Nodes {
		if v, ok := n.(*Sort); ok && v.NodeID == root {
			sort = v
			root = v.Input
			break
		}
	}
	if root != union.NodeID || (sort == nil && limit == nil) {
		return nil, nil, false
	}
	// Branch-local tails and nested set operations need their own SQL scope.
	// Until that scope is represented, refuse rather than flatten the tails.
	for _, branch := range [][]Node{leftNodes, rightNodes} {
		for _, n := range branch {
			switch n.(type) {
			case *Sort, *Limit, *Union:
				return nil, nil, false
			}
		}
	}
	return sort, limit, true
}

func writeQueryTail(sb *strings.Builder, sort *Sort, limit *Limit, subqueries map[string]*Subquery) {
	if sort != nil && len(sort.Keys) > 0 {
		sb.WriteString(" ORDER BY ")
		for i, k := range sort.Keys {
			if i > 0 {
				sb.WriteString(", ")
			}
			sb.WriteString(exprSQL(k.Expr, subqueries))
			if k.Desc {
				sb.WriteString(" DESC")
			} else {
				sb.WriteString(" ASC")
			}
			if k.NullsFirst != nil {
				if *k.NullsFirst {
					sb.WriteString(" NULLS FIRST")
				} else {
					sb.WriteString(" NULLS LAST")
				}
			}
		}
	}

	if limit != nil {
		sb.WriteString(" LIMIT ")
		sb.WriteString(limit.Limit)
		if limit.Offset != "" {
			sb.WriteString(" OFFSET ")
			sb.WriteString(limit.Offset)
		}
	}
}

func reachableNodes(nodes []Node, root string) []Node {
	if root == "" {
		return nil
	}
	byID := make(map[string]int, len(nodes))
	for i, n := range nodes {
		if s, ok := n.(*Scan); ok {
			byID[s.ID] = i
		} else if j, ok := n.(*Join); ok {
			byID[j.NodeID] = i
		} else if f, ok := n.(*Filter); ok {
			byID[f.NodeID] = i
		} else if p, ok := n.(*Project); ok {
			byID[p.NodeID] = i
		} else if a, ok := n.(*Aggregate); ok {
			byID[a.NodeID] = i
		} else if s, ok := n.(*Sort); ok {
			byID[s.NodeID] = i
		} else if l, ok := n.(*Limit); ok {
			byID[l.NodeID] = i
		} else if d, ok := n.(*Distinct); ok {
			byID[d.NodeID] = i
		} else if u, ok := n.(*Union); ok {
			byID[u.NodeID] = i
		} else if v, ok := n.(*Values); ok {
			byID[v.NodeID] = i
		} else if s, ok := n.(*Subquery); ok {
			byID[s.ID] = i
		} else if s, ok := n.(*SubqueryScan); ok {
			byID[s.NodeID] = i
		} else if o, ok := n.(*Opaque); ok {
			byID[o.NodeID] = i
		} else if c, ok := n.(*CTE); ok {
			byID[c.ID] = i
		}
	}

	reachable := make(map[int]bool)
	var walk func(id string)
	walk = func(id string) {
		i, ok := byID[id]
		if !ok || reachable[i] {
			return
		}
		reachable[i] = true
		n := nodes[i]
		switch v := n.(type) {
		case *Scan:
			if v.SourceKind == "subquery" {
				walk(v.SubqueryID)
			}
		case *Join:
			walk(v.Left)
			walk(v.Right)
		case *Filter:
			walk(v.Input)
		case *Project:
			walk(v.Input)
		case *Aggregate:
			walk(v.Input)
		case *Sort:
			walk(v.Input)
		case *Limit:
			walk(v.Input)
		case *Distinct:
			walk(v.Input)
		case *Union:
			walk(v.Left)
			walk(v.Right)
		case *Values:
			walk(v.Input)
		case *SubqueryScan:
			walk(v.SubqueryID)
		case *Subquery, *CTE:
			// The nested query owns its node IDs. Its definition is kept
			// as a whole; do not resolve inner IDs in the outer graph.
		}
	}
	walk(root)

	out := make([]Node, 0, len(reachable))
	// StandardToSQL uses source order for the FROM scan and JOIN sequence.
	// Preserve it when extracting a branch; map iteration is not ordered.
	for i, n := range nodes {
		if reachable[i] {
			out = append(out, n)
		}
	}
	return out
}

func writeScan(sb *strings.Builder, s *Scan, subqueries map[string]*Subquery) {
	if s.SourceKind == "subquery" && s.SubqueryID != "" {
		if sub, ok := subqueries[s.SubqueryID]; ok && sub.Query != nil {
			sql, _ := StandardToSQL(sub.Query)
			sb.WriteString("(")
			sb.WriteString(sql)
			sb.WriteString(")")
			if s.Alias != "" {
				sb.WriteString(" AS ")
				sb.WriteString(s.Alias)
			}
			return
		}
	}
	sb.WriteString(s.Source)
	if s.Alias != "" {
		sb.WriteString(" AS ")
		sb.WriteString(s.Alias)
	}
}

func exprSQL(e Expr, subqueries map[string]*Subquery) string {
	if e == nil {
		return "<nil>"
	}
	switch v := e.(type) {
	case *Column:
		if v.Qualifier != "" {
			return v.Qualifier + "." + v.Name
		}
		return v.Name
	case *Literal:
		switch v.Kind {
		case "star":
			return "*"
		case "null":
			return "NULL"
		case "bool":
			return strings.ToUpper(v.Value)
		case "string":
			return "'" + strings.ReplaceAll(v.Value, "'", "''") + "'"
		case "number":
			return v.Value
		}
	case *Parameter:
		return v.Name
	case *BinaryOp:
		return "(" + exprSQL(v.Left, subqueries) + " " + strings.ToUpper(v.Op) + " " + exprSQL(v.Right, subqueries) + ")"
	case *UnaryOp:
		return "(" + strings.ToUpper(v.Op) + " " + exprSQL(v.Operand, subqueries) + ")"
	case *FunctionCall:
		args := make([]string, len(v.Args))
		for i, a := range v.Args {
			args[i] = exprSQL(a, subqueries)
		}
		prefix := strings.ToUpper(v.Name)
		if v.Distinct {
			prefix += " DISTINCT"
		}
		return prefix + "(" + strings.Join(args, ", ") + ")"
	case *IsNull:
		if v.Negated {
			return "(" + exprSQL(v.Expr, subqueries) + " IS NOT NULL)"
		}
		return "(" + exprSQL(v.Expr, subqueries) + " IS NULL)"
	case *InList:
		if v.Subquery != nil {
			sql, _ := StandardToSQL(v.Subquery)
			if v.Negated {
				return "(" + exprSQL(v.Expr, subqueries) + " NOT IN (" + sql + "))"
			}
			return "(" + exprSQL(v.Expr, subqueries) + " IN (" + sql + "))"
		}
		items := make([]string, len(v.List))
		for i, it := range v.List {
			items[i] = exprSQL(it, subqueries)
		}
		if v.Negated {
			return "(" + exprSQL(v.Expr, subqueries) + " NOT IN (" + strings.Join(items, ", ") + "))"
		}
		return "(" + exprSQL(v.Expr, subqueries) + " IN (" + strings.Join(items, ", ") + "))"
	case *Between:
		return "(" + exprSQL(v.Expr, subqueries) + " BETWEEN " + exprSQL(v.Low, subqueries) + " AND " + exprSQL(v.High, subqueries) + ")"
	case *Exists:
		if v.Query != nil {
			sql, _ := StandardToSQL(v.Query)
			if v.Negated {
				return "(NOT EXISTS (" + sql + "))"
			}
			return "(EXISTS (" + sql + "))"
		}
		return "(EXISTS (<subquery>))"
	case *Cast:
		return "CAST(" + exprSQL(v.Expr, subqueries) + " AS " + v.Type + ")"
	case *Case:
		var sb strings.Builder
		sb.WriteString("CASE")
		if v.Value != nil {
			sb.WriteString(" ")
			sb.WriteString(exprSQL(v.Value, subqueries))
		}
		for _, w := range v.Whens {
			sb.WriteString(" WHEN ")
			sb.WriteString(exprSQL(w.Cond, subqueries))
			sb.WriteString(" THEN ")
			sb.WriteString(exprSQL(w.Then, subqueries))
		}
		if v.Else != nil {
			sb.WriteString(" ELSE ")
			sb.WriteString(exprSQL(v.Else, subqueries))
		}
		sb.WriteString(" END")
		return sb.String()
	case *SubqueryExpr:
		if v.Query != nil {
			sql, _ := StandardToSQL(v.Query)
			prefix := "(" + sql + ")"
			if v.Lateral {
				prefix = "LATERAL " + prefix
			}
			return prefix
		}
		return "(<subquery>)"
	}
	return fmt.Sprintf("<%T>", e)
}

func queryContainsOpaque(q *StandardQuery, seen map[*StandardQuery]bool) bool {
	return queryContains(q, seen, nil)
}

// A nil check retains the existing Opaque-node check; a non-nil check
// inspects each query in the same nested-query traversal.
func queryContains(q *StandardQuery, seen map[*StandardQuery]bool, check func(*StandardQuery) bool) bool {
	if q == nil || seen[q] {
		return false
	}
	seen[q] = true
	if check != nil && check(q) {
		return true
	}
	for _, cte := range q.CTEs {
		if queryContains(cte.Query, seen, check) {
			return true
		}
	}
	for _, n := range q.Nodes {
		switch v := n.(type) {
		case *Opaque:
			if check == nil {
				return true
			}
		case *Subquery:
			if queryContains(v.Query, seen, check) {
				return true
			}
		case *CTE:
			if queryContains(v.Query, seen, check) {
				return true
			}
		case *Filter:
			if exprContains(v.Condition, seen, check) {
				return true
			}
		case *Join:
			if exprContains(v.Condition, seen, check) {
				return true
			}
		case *Project:
			for _, item := range v.Items {
				if exprContains(item.Expr, seen, check) {
					return true
				}
			}
		case *Aggregate:
			for _, group := range v.Grouping {
				if exprContains(group, seen, check) {
					return true
				}
			}
			for _, item := range v.Items {
				if exprContains(item.Expr, seen, check) {
					return true
				}
			}
		case *Sort:
			for _, key := range v.Keys {
				if exprContains(key.Expr, seen, check) {
					return true
				}
			}
		case *Values:
			for _, row := range v.Rows {
				for _, expr := range row {
					if exprContains(expr, seen, check) {
						return true
					}
				}
			}
		}
	}
	return false
}

func exprContainsOpaque(e Expr, seen map[*StandardQuery]bool) bool {
	return exprContains(e, seen, nil)
}

func exprContains(e Expr, seen map[*StandardQuery]bool, check func(*StandardQuery) bool) bool {
	switch v := e.(type) {
	case *BinaryOp:
		return exprContains(v.Left, seen, check) || exprContains(v.Right, seen, check)
	case *UnaryOp:
		return exprContains(v.Operand, seen, check)
	case *FunctionCall:
		for _, arg := range v.Args {
			if exprContains(arg, seen, check) {
				return true
			}
		}
	case *IsNull:
		return exprContains(v.Expr, seen, check)
	case *InList:
		if queryContains(v.Subquery, seen, check) || exprContains(v.Expr, seen, check) {
			return true
		}
		for _, item := range v.List {
			if exprContains(item, seen, check) {
				return true
			}
		}
	case *Between:
		return exprContains(v.Expr, seen, check) ||
			exprContains(v.Low, seen, check) || exprContains(v.High, seen, check)
	case *Exists:
		return queryContains(v.Query, seen, check)
	case *Cast:
		return exprContains(v.Expr, seen, check)
	case *Case:
		if exprContains(v.Value, seen, check) || exprContains(v.Else, seen, check) {
			return true
		}
		for _, when := range v.Whens {
			if exprContains(when.Cond, seen, check) || exprContains(when.Then, seen, check) {
				return true
			}
		}
	case *SubqueryExpr:
		return queryContains(v.Query, seen, check)
	}
	return false
}
