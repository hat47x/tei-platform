package notebook

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// evalContext carries the names an expression may read. A session binding is
// visible everywhere; a table column is visible only inside the per-row
// expression of filter, derive or summarize. Making the column scope explicit
// is what keeps `amount` from silently meaning a binding in one cell and a
// column in the next.
type evalContext struct {
	session *Session
	table   *Table
	row     int
	group   []int
}

func (c *evalContext) withRow(table *Table, row int) *evalContext {
	return &evalContext{session: c.session, table: table, row: row, group: c.group}
}

func (c *evalContext) withGroup(table *Table, rows []int) *evalContext {
	return &evalContext{session: c.session, table: table, group: rows}
}

// evalError is an error raised while evaluating an expression. It has no exit
// code of its own; the CLI maps an evaluation failure to the notebook's
// invalid-input exit.
type evalError struct {
	pos     int
	message string
}

func (e *evalError) Error() string { return e.message }

func evalErr(pos int, format string, args ...any) error {
	return &evalError{pos: pos, message: fmt.Sprintf(format, args...)}
}

// evalExpr computes one expression. Every function either returns a value of a
// declared kind or an error; no function reads or writes outside the session.
func evalExpr(node exprNode, context *evalContext) (Value, error) {
	switch typed := node.(type) {
	case *numberNode:
		number, err := strconv.ParseFloat(typed.text, 64)
		if err != nil {
			return Null(), evalErr(typed.pos, "number %q is out of range", typed.text)
		}
		return Number(number), nil
	case *stringNode:
		return TextValue(typed.text), nil
	case *truthNode:
		return TruthValue(typed.value), nil
	case *nullNode:
		return Null(), nil
	case *identNode:
		if context.table != nil {
			if _, ok := context.table.ColumnIndex(typed.name); ok {
				return rowCell(context.table, context.row, typed.name), nil
			}
		}
		if value, ok := context.session.binding(typed.name); ok {
			return value, nil
		}
		return Null(), evalErr(typed.pos, "unknown name %q; bind it in an earlier cell or name a column inside filter/derive", typed.name)
	case *unaryNode:
		operand, err := evalExpr(typed.operand, context)
		if err != nil {
			return Null(), err
		}
		return evalUnary(typed, operand)
	case *binaryNode:
		return evalBinary(typed, context)
	case *callNode:
		return evalCall(typed, context)
	}
	return Null(), evalErr(node.position(), "internal: unknown expression node")
}

func evalUnary(node *unaryNode, operand Value) (Value, error) {
	switch node.op {
	case "-":
		number, ok := operand.NumberValue()
		if !ok {
			return Null(), evalErr(node.pos, "unary '-' needs a number, got %s", operand.TypeName())
		}
		return Number(-number), nil
	case "+":
		number, ok := operand.NumberValue()
		if !ok {
			return Null(), evalErr(node.pos, "unary '+' needs a number, got %s", operand.TypeName())
		}
		return Number(number), nil
	case "!":
		truth, ok := operand.TruthValue()
		if !ok {
			return Null(), evalErr(node.pos, "'!' needs a truth, got %s", operand.TypeName())
		}
		return TruthValue(!truth), nil
	}
	return Null(), evalErr(node.pos, "internal: unknown unary operator %q", node.op)
}

func evalBinary(node *binaryNode, context *evalContext) (Value, error) {
	// && and || read the right side only when the left side does not decide,
	// so `count(rows) > 0 && sum(rows, "amount") > 0` does not evaluate a
	// meaningless right side on an empty table.
	if node.op == "&&" || node.op == "||" {
		left, err := evalExpr(node.left, context)
		if err != nil {
			return Null(), err
		}
		leftTruth, ok := left.TruthValue()
		if !ok {
			return Null(), evalErr(node.pos, "'%s' needs truths, left is %s", node.op, left.TypeName())
		}
		if node.op == "&&" && !leftTruth {
			return TruthValue(false), nil
		}
		if node.op == "||" && leftTruth {
			return TruthValue(true), nil
		}
		right, err := evalExpr(node.right, context)
		if err != nil {
			return Null(), err
		}
		rightTruth, ok := right.TruthValue()
		if !ok {
			return Null(), evalErr(node.pos, "'%s' needs truths, right is %s", node.op, right.TypeName())
		}
		return TruthValue(rightTruth), nil
	}

	left, err := evalExpr(node.left, context)
	if err != nil {
		return Null(), err
	}
	right, err := evalExpr(node.right, context)
	if err != nil {
		return Null(), err
	}

	switch node.op {
	case "+", "-", "*", "/", "%":
		leftNumber, ok := left.NumberValue()
		if !ok {
			return Null(), evalErr(node.pos, "'%s' needs numbers, left is %s", node.op, left.TypeName())
		}
		rightNumber, ok := right.NumberValue()
		if !ok {
			return Null(), evalErr(node.pos, "'%s' needs numbers, right is %s", node.op, right.TypeName())
		}
		if (node.op == "/" || node.op == "%") && rightNumber == 0 {
			return Null(), evalErr(node.pos, "division by zero")
		}
		switch node.op {
		case "+":
			return Number(leftNumber + rightNumber), nil
		case "-":
			return Number(leftNumber - rightNumber), nil
		case "*":
			return Number(leftNumber * rightNumber), nil
		case "/":
			return Number(leftNumber / rightNumber), nil
		case "%":
			return Number(math.Mod(leftNumber, rightNumber)), nil
		}
	case "==", "!=":
		if call, lowered := referenceComparison(node.op, left, right); lowered {
			result, err := evalReferenceCall(call)
			if err != nil {
				return Null(), evalErr(node.pos, "%v", err)
			}
			return TruthValue(result), nil
		}
		equal, err := equalValues(left, right)
		if err != nil {
			return Null(), evalErr(node.pos, "%s", err.Error())
		}
		if node.op == "==" {
			return TruthValue(equal), nil
		}
		return TruthValue(!equal), nil
	case "<", "<=", ">", ">=":
		if call, lowered := referenceComparison(node.op, left, right); lowered {
			result, err := evalReferenceCall(call)
			if err != nil {
				return Null(), evalErr(node.pos, "%v", err)
			}
			return TruthValue(result), nil
		}
		comparison, err := compareValues(left, right)
		if err != nil {
			return Null(), evalErr(node.pos, "%s", err.Error())
		}
		switch node.op {
		case "<":
			return TruthValue(comparison < 0), nil
		case "<=":
			return TruthValue(comparison <= 0), nil
		case ">":
			return TruthValue(comparison > 0), nil
		case ">=":
			return TruthValue(comparison >= 0), nil
		}
	}
	return Null(), evalErr(node.pos, "internal: unknown binary operator %q", node.op)
}

// equalValues reports == between two scalar values. Null equals only null; a
// number never equals text "1". This is stricter than SQL and avoids a silent
// truth the reader did not ask for.
func equalValues(left, right Value) (bool, error) {
	if left.Kind == KindNull || right.Kind == KindNull {
		return left.Kind == KindNull && right.Kind == KindNull, nil
	}
	if left.Kind != right.Kind {
		return false, fmt.Errorf("cannot compare %s with %s; the kinds must match", left.TypeName(), right.TypeName())
	}
	return left.Equal(right), nil
}

// compareValues orders two scalars for <, <=, > and >=. Null has no order:
// a comparison with null is an error, not false, because the notebook has no
// SQL three-valued logic to carry the answer.
func compareValues(left, right Value) (int, error) {
	if left.Kind == KindNull || right.Kind == KindNull {
		return 0, fmt.Errorf("null has no order; test isNull() before comparing")
	}
	if left.Kind != right.Kind {
		return 0, fmt.Errorf("cannot order %s against %s; the kinds must match", left.TypeName(), right.TypeName())
	}
	switch left.Kind {
	case KindNumber:
		if left.Number < right.Number {
			return -1, nil
		}
		if left.Number > right.Number {
			return 1, nil
		}
		return 0, nil
	case KindText:
		return strings.Compare(left.Text, right.Text), nil
	case KindTruth:
		if left.Truth == right.Truth {
			return 0, nil
		}
		if !left.Truth {
			return -1, nil
		}
		return 1, nil
	}
	return 0, fmt.Errorf("kind %s has no order", left.TypeName())
}

// evalCall dispatches every function the grammar declares. A function that
// needs to evaluate a per-row expression (filter, derive, summarize) receives
// the AST and does so with the row context rather than an eager value.
func evalCall(call *callNode, context *evalContext) (Value, error) {
	switch call.name {
	case "load":
		return evalLoad(call, context)
	case "sql":
		return evalSQL(call, context)
	case "cli":
		return evalCLI(call, context)
	case "filter":
		return evalFilter(call, context)
	case "select":
		return evalSelect(call, context)
	case "derive":
		return evalDerive(call, context)
	case "sort":
		return evalSort(call, context)
	case "summarize":
		return evalSummarize(call, context)
	case "limit":
		return evalLimit(call, context)
	case "chart":
		return evalChart(call, context)
	case "sum", "avg", "minOf", "maxOf":
		return evalColumnAggregate(call, context)
	case "median", "variance", "stddev":
		return evalDistribution(call, context)
	case "percentile", "correlation":
		return evalStatistics(call, context)
	case "count":
		return evalCount(call, context)
	case "distinctCount":
		return evalDistinctCount(call, context)
	case "expect":
		return evalExpect(call, context)
	case "assert":
		return evalAssert(call, context)
	case "save":
		return evalSave(call, context)
	case "abs", "round", "floor", "ceil", "sqrt", "pow", "least", "greatest":
		return evalScalarMath(call, context)
	case "len", "concat", "upper", "lower", "trim":
		return evalText(call, context)
	case "type":
		value, err := evalArg(call, 0, context)
		if err != nil {
			return Null(), err
		}
		return TextValue(value.TypeName()), nil
	case "isNull":
		value, err := evalArg(call, 0, context)
		if err != nil {
			return Null(), err
		}
		return TruthValue(value.Kind == KindNull), nil
	}
	return Null(), evalErr(call.pos, "unknown function %q", call.name)
}

// evalArg evaluates one positional argument and refuses a named or aliased one
// where the function expects a plain value.
func evalArg(call *callNode, index int, context *evalContext) (Value, error) {
	if index >= len(call.args) {
		return Null(), evalErr(call.pos, "%s needs at least %d argument(s)", call.name, index+1)
	}
	argument := call.args[index]
	if argument.name != "" {
		return Null(), evalErr(call.pos, "%s does not accept a named argument here (%s=)", call.name, argument.name)
	}
	if argument.alias != "" {
		return Null(), evalErr(call.pos, "'as %s' is only accepted inside summarize()", argument.alias)
	}
	return evalExpr(argument.value, context)
}

func evalNamedArg(call *callNode, name string, context *evalContext) (Value, bool, error) {
	for _, argument := range call.args {
		if argument.name != name {
			continue
		}
		value, err := evalExpr(argument.value, context)
		return value, true, err
	}
	return Null(), false, nil
}

// requireTable evaluates a table argument. A figure, number or text is refused
// where a table is needed; there is no implicit wrapping.
func requireTable(call *callNode, index int, context *evalContext) (*Table, error) {
	value, err := evalArg(call, index, context)
	if err != nil {
		return nil, err
	}
	if value.Kind != KindTable || value.Table == nil {
		return nil, evalErr(call.pos, "%s needs a table as argument %d, got %s", call.name, index+1, value.TypeName())
	}
	if err := value.Table.Validate(); err != nil {
		return nil, evalErr(call.pos, "%s: %v", call.name, err)
	}
	return value.Table, nil
}

// nameArg reads an argument that is a column name: a bare identifier names the
// column directly, and a string carries the name when it is not a legal
// identifier (spaces, Japanese, punctuation).
func nameArg(call *callNode, index int, context *evalContext) (string, error) {
	if index >= len(call.args) {
		return "", evalErr(call.pos, "%s needs a column name as argument %d", call.name, index+1)
	}
	argument := call.args[index]
	if argument.name != "" {
		return "", evalErr(call.pos, "%s does not accept a named argument here", call.name)
	}
	switch value := argument.value.(type) {
	case *identNode:
		return value.name, nil
	case *stringNode:
		if strings.TrimSpace(value.text) == "" {
			return "", evalErr(value.pos, "%s: column name is empty", call.name)
		}
		return value.text, nil
	}
	computed, err := evalExpr(argument.value, context)
	if err != nil {
		return "", err
	}
	text, ok := computed.TextValue()
	if !ok {
		return "", evalErr(argument.value.position(), "%s: column name must be an identifier or a string, got %s", call.name, computed.TypeName())
	}
	return text, nil
}

func requireName(table *Table, name, function string, pos int) (int, error) {
	index, ok := table.ColumnIndex(name)
	if !ok {
		return 0, evalErr(pos, "%s: table has no column %q (columns: %s)", function, name, strings.Join(table.ColumnNames(), ", "))
	}
	return index, nil
}

func rowCell(table *Table, row int, name string) Value {
	index, ok := table.ColumnIndex(name)
	if !ok || row < 0 || row >= len(table.Rows) {
		return Null()
	}
	return table.Rows[row][index]
}

func evalLoad(call *callNode, context *evalContext) (Value, error) {
	if len(call.args) != 1 {
		return Null(), evalErr(call.pos, "load needs exactly one path, got %d argument(s)", len(call.args))
	}
	path, err := evalArg(call, 0, context)
	if err != nil {
		return Null(), err
	}
	text, ok := path.TextValue()
	if !ok {
		return Null(), evalErr(call.pos, "load needs a text path, got %s", path.TypeName())
	}
	table, err := context.session.Load(text)
	if err != nil {
		return Null(), evalErr(call.pos, "%v", err)
	}
	return TableValue(table), nil
}

func evalSQL(call *callNode, context *evalContext) (Value, error) {
	if len(call.args) != 1 {
		return Null(), evalErr(call.pos, "sql needs exactly one statement, got %d argument(s)", len(call.args))
	}
	query, err := evalArg(call, 0, context)
	if err != nil {
		return Null(), err
	}
	text, ok := query.TextValue()
	if !ok {
		return Null(), evalErr(call.pos, "sql needs a text statement, got %s", query.TypeName())
	}
	table, err := context.session.SQL(text)
	if err != nil {
		return Null(), evalErr(call.pos, "%v", err)
	}
	return TableValue(table), nil
}

func evalFilter(call *callNode, context *evalContext) (Value, error) {
	if len(call.args) != 2 {
		return Null(), evalErr(call.pos, "filter needs a table and a predicate, got %d argument(s)", len(call.args))
	}
	table, err := requireTable(call, 0, context)
	if err != nil {
		return Null(), err
	}
	predicate := call.args[1]
	if predicate.name != "" || predicate.alias != "" {
		return Null(), evalErr(call.pos, "filter's predicate is positional")
	}
	kept := make([]int, 0, len(table.Rows))
	for row := range table.Rows {
		result, err := evalExpr(predicate.value, context.withRow(table, row))
		if err != nil {
			return Null(), evalErr(predicate.value.position(), "filter row %d: %v", row+1, err)
		}
		truth, ok := result.TruthValue()
		if !ok {
			return Null(), evalErr(predicate.value.position(), "filter row %d: predicate produced %s, not a truth", row+1, result.TypeName())
		}
		if truth {
			kept = append(kept, row)
		}
	}
	rows := make([][]Value, len(kept))
	for i, row := range kept {
		rows[i] = append([]Value(nil), table.Rows[row]...)
	}
	return TableValue(&Table{Columns: append([]Column(nil), table.Columns...), Rows: rows}), nil
}

func evalSelect(call *callNode, context *evalContext) (Value, error) {
	table, err := requireTable(call, 0, context)
	if err != nil {
		return Null(), err
	}
	if len(call.args) < 2 {
		return Null(), evalErr(call.pos, "select needs at least one column")
	}
	indices := make([]int, 0, len(call.args)-1)
	names := make([]string, 0, len(call.args)-1)
	for i := 1; i < len(call.args); i++ {
		name, err := nameArg(call, i, context)
		if err != nil {
			return Null(), err
		}
		index, err := requireName(table, name, "select", call.args[i].value.position())
		if err != nil {
			return Null(), err
		}
		for _, previous := range indices {
			if previous == index {
				return Null(), evalErr(call.pos, "select repeats column %q", name)
			}
		}
		indices = append(indices, index)
		names = append(names, name)
	}
	columns := make([]Column, len(indices))
	for i, index := range indices {
		columns[i] = table.Columns[index]
		columns[i].Name = names[i]
	}
	rows := make([][]Value, len(table.Rows))
	for row := range table.Rows {
		rows[row] = make([]Value, len(indices))
		for i, index := range indices {
			rows[row][i] = table.Rows[row][index]
		}
	}
	return TableValue(&Table{Columns: columns, Rows: rows}), nil
}

func evalDerive(call *callNode, context *evalContext) (Value, error) {
	if len(call.args) != 3 {
		return Null(), evalErr(call.pos, "derive needs a table, a name and an expression")
	}
	table, err := requireTable(call, 0, context)
	if err != nil {
		return Null(), err
	}
	name, err := nameArg(call, 1, context)
	if err != nil {
		return Null(), err
	}
	if _, exists := table.ColumnIndex(name); exists {
		return Null(), evalErr(call.pos, "derive: column %q already exists; select() it away first", name)
	}
	expression := call.args[2]
	if expression.name != "" || expression.alias != "" {
		return Null(), evalErr(call.pos, "derive's expression is positional")
	}
	derived := make([]Value, len(table.Rows))
	rows := table.Clone()
	for row := range table.Rows {
		value, err := evalExpr(expression.value, context.withRow(table, row))
		if err != nil {
			return Null(), evalErr(expression.value.position(), "derive row %d: %v", row+1, err)
		}
		derived[row] = value
	}
	rows.Columns = append(rows.Columns, Column{Name: name, Kind: InferKind(derived)})
	for row := range rows.Rows {
		rows.Rows[row] = append(rows.Rows[row], derived[row])
	}
	if err := rows.Validate(); err != nil {
		return Null(), evalErr(call.pos, "derive: %v", err)
	}
	return TableValue(rows), nil
}

func evalSort(call *callNode, context *evalContext) (Value, error) {
	if len(call.args) < 2 || len(call.args) > 3 {
		return Null(), evalErr(call.pos, "sort needs a table, a column and an optional direction")
	}
	table, err := requireTable(call, 0, context)
	if err != nil {
		return Null(), err
	}
	key, err := nameArg(call, 1, context)
	if err != nil {
		return Null(), err
	}
	index, err := requireName(table, key, "sort", call.args[1].value.position())
	if err != nil {
		return Null(), err
	}
	descending := false
	if len(call.args) == 3 {
		value, err := evalArg(call, 2, context)
		if err != nil {
			return Null(), err
		}
		text, ok := value.TextValue()
		if !ok || (text != "asc" && text != "desc") {
			return Null(), evalErr(call.pos, "sort direction must be \"asc\" or \"desc\"")
		}
		descending = text == "desc"
	}
	sorted := table.Clone()
	sort.SliceStable(sorted.Rows, func(i, j int) bool {
		left := sorted.Rows[i][index]
		right := sorted.Rows[j][index]
		// Nulls sort last in both directions: a missing value has no place in
		// the order the reader asked for.
		if left.Kind == KindNull || right.Kind == KindNull {
			return right.Kind == KindNull && left.Kind != KindNull
		}
		comparison, err := compareValues(left, right)
		if err != nil {
			return false
		}
		if descending {
			return comparison > 0
		}
		return comparison < 0
	})
	return TableValue(sorted), nil
}

func evalLimit(call *callNode, context *evalContext) (Value, error) {
	if len(call.args) != 2 {
		return Null(), evalErr(call.pos, "limit needs a table and a row count")
	}
	table, err := requireTable(call, 0, context)
	if err != nil {
		return Null(), err
	}
	value, err := evalArg(call, 1, context)
	if err != nil {
		return Null(), err
	}
	number, ok := value.NumberValue()
	if !ok || math.IsNaN(number) || math.IsInf(number, 0) || number < 0 || number != math.Trunc(number) {
		return Null(), evalErr(call.pos, "limit needs a non-negative whole number")
	}
	// Compare the float to the row count before converting: a huge but
	// integral float would overflow the int conversion and make a negative
	// slice length, which panics before the clamp.
	count := len(table.Rows)
	if number < float64(count) {
		count = int(number)
	}
	rows := make([][]Value, count)
	for i := 0; i < count; i++ {
		rows[i] = append([]Value(nil), table.Rows[i]...)
	}
	return TableValue(&Table{Columns: append([]Column(nil), table.Columns...), Rows: rows}), nil
}

func evalChart(call *callNode, context *evalContext) (Value, error) {
	table, err := requireTable(call, 0, context)
	if err != nil {
		return Null(), err
	}
	spec := ChartSpec{}
	setString := func(name string, target *string, required bool) error {
		value, present, err := evalNamedArg(call, name, context)
		if err != nil {
			return err
		}
		if !present {
			if required {
				return evalErr(call.pos, "chart needs %s=", name)
			}
			return nil
		}
		text, ok := value.TextValue()
		if !ok {
			return evalErr(call.pos, "chart %s= must be text", name)
		}
		*target = text
		return nil
	}
	if err := setString("kind", &spec.Kind, true); err != nil {
		return Null(), err
	}
	if err := setString("x", &spec.X, true); err != nil {
		return Null(), err
	}
	if err := setString("y", &spec.Y, true); err != nil {
		return Null(), err
	}
	if err := setString("series", &spec.Series, false); err != nil {
		return Null(), err
	}
	if err := setString("title", &spec.Title, false); err != nil {
		return Null(), err
	}
	for _, pair := range []struct {
		name   string
		target *int
	}{{"width", &spec.Width}, {"height", &spec.Height}} {
		value, present, err := evalNamedArg(call, pair.name, context)
		if err != nil {
			return Null(), err
		}
		if !present {
			continue
		}
		number, ok := value.NumberValue()
		if !ok || number != math.Trunc(number) {
			return Null(), evalErr(call.pos, "chart %s= must be a whole number", pair.name)
		}
		*pair.target = int(number)
	}
	svg, err := RenderChart(table, spec)
	if err != nil {
		return Null(), evalErr(call.pos, "%v", err)
	}
	return FigureValue(svg), nil
}

// evalSummarize groups rows by named columns and evaluates aggregate
// expressions inside each group. Group order is first-seen, and a group key is
// compared by kind so number 1 and text "1" stay separate.
func evalSummarize(call *callNode, context *evalContext) (Value, error) {
	table, err := requireTable(call, 0, context)
	if err != nil {
		return Null(), err
	}
	type keySpec struct {
		name  string
		index int
	}
	type aggregateSpec struct {
		name string
		call *callNode
	}
	var keys []keySpec
	var aggregates []aggregateSpec
	seenNames := map[string]bool{}
	for i := 1; i < len(call.args); i++ {
		argument := call.args[i]
		if argument.alias == "" {
			// A bare call without "as" is almost always a missed result name.
			if inner, ok := argument.value.(*callNode); ok && isAggregateFunction(inner.name) {
				return Null(), evalErr(call.pos, "summarize aggregate %s(...) needs a result name: %s(...) as name", inner.name, inner.name)
			}
			name, err := nameArg(call, i, context)
			if err != nil {
				return Null(), err
			}
			index, err := requireName(table, name, "summarize", argument.value.position())
			if err != nil {
				return Null(), err
			}
			if seenNames["key:"+name] {
				return Null(), evalErr(call.pos, "summarize groups by %q twice", name)
			}
			seenNames["key:"+name] = true
			keys = append(keys, keySpec{name: name, index: index})
			continue
		}
		inner, ok := argument.value.(*callNode)
		if !ok || !isAggregateFunction(inner.name) {
			return Null(), evalErr(argument.value.position(), "'as %s' must follow an aggregate call", argument.alias)
		}
		if seenNames["agg:"+argument.alias] {
			return Null(), evalErr(call.pos, "summarize names the result %q twice", argument.alias)
		}
		seenNames["agg:"+argument.alias] = true
		aggregates = append(aggregates, aggregateSpec{name: argument.alias, call: inner})
	}
	if len(aggregates) == 0 {
		return Null(), evalErr(call.pos, "summarize needs at least one aggregate such as sum(amount) as total")
	}

	// Group in first-seen order without iterating a map.
	type group struct {
		keyValues []Value
		rows      []int
	}
	var order []string
	groups := map[string]*group{}
	for row := range table.Rows {
		values := make([]Value, len(keys))
		var identity strings.Builder
		for i, key := range keys {
			value := table.Rows[row][key.index]
			values[i] = value
			encoded := valueKey(value)
			// A length prefix keeps two different value lists from producing
			// the same joined string when a value itself contains the
			// separator.
			identity.WriteString(strconv.Itoa(len(encoded)))
			identity.WriteByte(':')
			identity.WriteString(encoded)
			identity.WriteByte('|')
		}
		groupID := identity.String()
		existing, ok := groups[groupID]
		if !ok {
			existing = &group{keyValues: values}
			groups[groupID] = existing
			order = append(order, groupID)
		}
		existing.rows = append(existing.rows, row)
	}
	// An ungrouped summarize over an empty table is one aggregate row, not
	// zero rows: count() answers 0, the same way SQL's aggregate without a
	// GROUP BY does. Without this, an empty read would look like no answer
	// was computed at all.
	if len(keys) == 0 && len(order) == 0 {
		order = append(order, "")
		groups[""] = &group{}
	}

	columns := make([]Column, 0, len(keys)+len(aggregates))
	for _, key := range keys {
		columns = append(columns, table.Columns[key.index])
	}
	aggregateKinds := make([]Kind, len(aggregates))
	resultRows := make([][]Value, 0, len(order))
	for _, identity := range order {
		group := groups[identity]
		row := make([]Value, 0, len(keys)+len(aggregates))
		row = append(row, group.keyValues...)
		for i, aggregate := range aggregates {
			value, kind, err := evalAggregate(aggregate.call, table, group.rows, context)
			if err != nil {
				return Null(), evalErr(aggregate.call.pos, "summarize %s: %v", aggregate.name, err)
			}
			// The aggregate column is declared once, not once per group; the
			// kind a group reports is checked against the first group so a
			// later mixed kind is an error rather than a silently text column.
			if aggregateKinds[i] == "" {
				aggregateKinds[i] = kind
			} else if aggregateKinds[i] != kind {
				return Null(), evalErr(aggregate.call.pos, "summarize %s produced %s in one group and %s in another", aggregate.name, aggregateKinds[i], kind)
			}
			row = append(row, value)
		}
		resultRows = append(resultRows, row)
	}
	for i, aggregate := range aggregates {
		kind := aggregateKinds[i]
		if kind == "" {
			kind = aggregateKindFallback(aggregate.call, table)
		}
		columns = append(columns, Column{Name: aggregate.name, Kind: kind})
	}
	result := &Table{Columns: columns, Rows: resultRows}
	if err := result.Validate(); err != nil {
		return Null(), evalErr(call.pos, "summarize: %v", err)
	}
	return TableValue(result), nil
}

func isAggregateFunction(name string) bool {
	switch name {
	case "sum", "avg", "min", "max", "count", "distinctCount", "first", "last":
		return true
	}
	return false
}

// aggregateKindFallback names the kind of an aggregate column when no group
// produced a value (an empty table). count and sum are numbers; min/max and
// first/last borrow the kind of the column they read, or text when the
// expression is not a plain column.
func aggregateKindFallback(call *callNode, table *Table) Kind {
	switch call.name {
	case "sum", "avg", "count", "distinctCount":
		return KindNumber
	}
	if len(call.args) == 1 {
		if ident, ok := call.args[0].value.(*identNode); ok {
			if index, found := table.ColumnIndex(ident.name); found {
				return table.Columns[index].Kind
			}
		}
	}
	return KindText
}

// evalAggregate evaluates one aggregate over the rows of a group. The
// aggregate's argument expression is evaluated per row with that row's
// columns in scope; this is what lets `sum(amount)` mean the same thing in
// summarize as a bare `amount` does in filter.
func evalAggregate(call *callNode, table *Table, rows []int, context *evalContext) (Value, Kind, error) {
	var values []Value
	if len(call.args) == 0 {
		if call.name != "count" {
			return Null(), KindNull, fmt.Errorf("aggregate %s needs an expression", call.name)
		}
	} else if len(call.args) > 1 {
		return Null(), KindNull, fmt.Errorf("aggregate %s takes at most one expression", call.name)
	} else {
		if call.args[0].name != "" || call.args[0].alias != "" {
			return Null(), KindNull, fmt.Errorf("aggregate %s takes one positional expression", call.name)
		}
		values = make([]Value, 0, len(rows))
		for _, row := range rows {
			value, err := evalExpr(call.args[0].value, context.withRow(table, row))
			if err != nil {
				return Null(), KindNull, err
			}
			values = append(values, value)
		}
	}

	switch call.name {
	case "count":
		return Number(float64(len(rows))), KindNumber, nil
	case "distinctCount":
		distinct := map[string]bool{}
		for _, value := range values {
			if value.Kind == KindNull {
				continue
			}
			distinct[valueKey(value)] = true
		}
		return Number(float64(len(distinct))), KindNumber, nil
	case "sum", "avg":
		numbers := make([]float64, 0, len(values))
		for _, value := range values {
			if value.Kind == KindNull {
				continue
			}
			number, ok := value.NumberValue()
			if !ok {
				return Null(), KindNull, fmt.Errorf("%s needs numbers, found %s", call.name, value.TypeName())
			}
			numbers = append(numbers, number)
		}
		if len(numbers) == 0 {
			// SQL SUM/AVG over an all-NULL set is NULL, not 0: the notebook
			// keeps "no value was there" distinct from "the total was zero".
			return Null(), KindNumber, nil
		}
		total := 0.0
		for _, number := range numbers {
			total += number
		}
		if call.name == "avg" {
			total /= float64(len(numbers))
		}
		return Number(total), KindNumber, nil
	case "min", "max":
		chosen := Null()
		for _, value := range values {
			if value.Kind == KindNull {
				continue
			}
			if chosen.Kind == KindNull {
				chosen = value
				continue
			}
			comparison, err := compareValues(value, chosen)
			if err != nil {
				return Null(), KindNull, err
			}
			if call.name == "min" && comparison < 0 {
				chosen = value
			}
			if call.name == "max" && comparison > 0 {
				chosen = value
			}
		}
		if chosen.Kind == KindNull {
			return Null(), aggregateKindFallback(call, table), nil
		}
		return chosen, chosen.Kind, nil
	case "first", "last":
		chosen := Null()
		for _, value := range values {
			if value.Kind == KindNull {
				continue
			}
			if call.name == "first" {
				chosen = value
				break
			}
			chosen = value
		}
		if chosen.Kind == KindNull {
			return Null(), aggregateKindFallback(call, table), nil
		}
		return chosen, chosen.Kind, nil
	}
	return Null(), KindNull, fmt.Errorf("unknown aggregate %q", call.name)
}

// valueKey is the identity of a scalar inside grouping and distinct counting.
// Kind is part of the key so number 1 and text "1" do not collapse.
func valueKey(value Value) string {
	switch value.Kind {
	case KindNumber:
		return "number:" + FormatNumber(value.Number)
	case KindText:
		return "text:" + value.Text
	case KindTruth:
		if value.Truth {
			return "truth:true"
		}
		return "truth:false"
	}
	return "null"
}

func evalColumnAggregate(call *callNode, context *evalContext) (Value, error) {
	if len(call.args) != 2 {
		return Null(), evalErr(call.pos, "%s needs a table and a column", call.name)
	}
	table, err := requireTable(call, 0, context)
	if err != nil {
		return Null(), err
	}
	column, err := nameArg(call, 1, context)
	if err != nil {
		return Null(), err
	}
	if _, err := requireName(table, column, call.name, call.args[1].value.position()); err != nil {
		return Null(), err
	}
	rows := make([]int, len(table.Rows))
	for i := range rows {
		rows[i] = i
	}
	// Reuse the aggregate evaluator by building the call it would have parsed
	// from `call.name(column)`; this keeps one implementation of sum/avg/minOf
	// and maxOf.
	aggregateName := call.name
	if aggregateName == "minOf" {
		aggregateName = "min"
	}
	if aggregateName == "maxOf" {
		aggregateName = "max"
	}
	aggregate := &callNode{name: aggregateName, pos: call.pos, args: []callArg{{value: &identNode{name: column, pos: call.pos}}}}
	value, _, err := evalAggregate(aggregate, table, rows, context)
	return value, err
}

// numericColumn reads one column as numbers for the distribution and
// correlation functions. A null is skipped; any other non-number is an error,
// because silently dropping a text value would change the statistic's input.
func numericColumn(table *Table, name, function string, pos int) ([]float64, error) {
	index, err := requireName(table, name, function, pos)
	if err != nil {
		return nil, err
	}
	numbers := make([]float64, 0, len(table.Rows))
	for row := range table.Rows {
		value := table.Rows[row][index]
		if value.Kind == KindNull {
			continue
		}
		number, ok := value.NumberValue()
		if !ok {
			return nil, evalErr(pos, "%s needs numbers, row %d column %q is %s", function, row+1, name, value.TypeName())
		}
		numbers = append(numbers, number)
	}
	return numbers, nil
}

// evalDistribution implements median, variance and stddev. Variance is the
// sample variance (n-1), which is what a reader of experimental data expects;
// a single value has no spread and answers null rather than 0.
func evalDistribution(call *callNode, context *evalContext) (Value, error) {
	if len(call.args) != 2 {
		return Null(), evalErr(call.pos, "%s needs a table and a numeric column", call.name)
	}
	table, err := requireTable(call, 0, context)
	if err != nil {
		return Null(), err
	}
	column, err := nameArg(call, 1, context)
	if err != nil {
		return Null(), err
	}
	numbers, err := numericColumn(table, column, call.name, call.args[1].value.position())
	if err != nil {
		return Null(), err
	}
	if len(numbers) == 0 {
		return Null(), nil
	}
	switch call.name {
	case "median":
		sort.Float64s(numbers)
		middle := len(numbers) / 2
		if len(numbers)%2 == 1 {
			return Number(numbers[middle]), nil
		}
		return Number((numbers[middle-1] + numbers[middle]) / 2), nil
	case "variance", "stddev":
		if len(numbers) < 2 {
			return Null(), nil
		}
		mean := 0.0
		for _, number := range numbers {
			mean += number
		}
		mean /= float64(len(numbers))
		total := 0.0
		for _, number := range numbers {
			delta := number - mean
			total += delta * delta
		}
		variance := total / float64(len(numbers)-1)
		if call.name == "stddev" {
			return Number(math.Sqrt(variance)), nil
		}
		return Number(variance), nil
	}
	return Null(), evalErr(call.pos, "internal: unknown distribution %q", call.name)
}

// evalStatistics implements percentile and Pearson correlation. Percentile
// interpolates linearly between the two neighbouring sorted values, and p is a
// percentage (0-100), so percentile(t, amount, 90) is the ninetieth percentile.
func evalStatistics(call *callNode, context *evalContext) (Value, error) {
	table, err := requireTable(call, 0, context)
	if err != nil {
		return Null(), err
	}
	switch call.name {
	case "percentile":
		if len(call.args) != 3 {
			return Null(), evalErr(call.pos, "percentile needs a table, a numeric column and a percentage")
		}
		column, err := nameArg(call, 1, context)
		if err != nil {
			return Null(), err
		}
		numbers, err := numericColumn(table, column, "percentile", call.args[1].value.position())
		if err != nil {
			return Null(), err
		}
		percentValue, err := evalArg(call, 2, context)
		if err != nil {
			return Null(), err
		}
		percent, ok := percentValue.NumberValue()
		if !ok || math.IsNaN(percent) || percent < 0 || percent > 100 {
			return Null(), evalErr(call.pos, "percentile needs a percentage from 0 to 100")
		}
		if len(numbers) == 0 {
			return Null(), nil
		}
		sort.Float64s(numbers)
		position := percent / 100 * float64(len(numbers)-1)
		lower := int(math.Floor(position))
		upper := int(math.Ceil(position))
		if lower == upper {
			return Number(numbers[lower]), nil
		}
		fraction := position - float64(lower)
		return Number(numbers[lower]*(1-fraction) + numbers[upper]*fraction), nil
	case "correlation":
		if len(call.args) != 3 {
			return Null(), evalErr(call.pos, "correlation needs a table, an x column and a y column")
		}
		xName, err := nameArg(call, 1, context)
		if err != nil {
			return Null(), err
		}
		yName, err := nameArg(call, 2, context)
		if err != nil {
			return Null(), err
		}
		xIndex, err := requireName(table, xName, "correlation", call.args[1].value.position())
		if err != nil {
			return Null(), err
		}
		yIndex, err := requireName(table, yName, "correlation", call.args[2].value.position())
		if err != nil {
			return Null(), err
		}
		var xs, ys []float64
		for row := range table.Rows {
			xValue := table.Rows[row][xIndex]
			yValue := table.Rows[row][yIndex]
			// Pairwise deletion: a row missing either value does not contribute
			// a pair, but a non-null non-number is still an error.
			if xValue.Kind == KindNull || yValue.Kind == KindNull {
				continue
			}
			x, ok := xValue.NumberValue()
			if !ok {
				return Null(), evalErr(call.pos, "correlation needs numbers, row %d column %q is %s", row+1, xName, xValue.TypeName())
			}
			y, ok := yValue.NumberValue()
			if !ok {
				return Null(), evalErr(call.pos, "correlation needs numbers, row %d column %q is %s", row+1, yName, yValue.TypeName())
			}
			xs = append(xs, x)
			ys = append(ys, y)
		}
		if len(xs) < 2 {
			return Null(), nil
		}
		meanX, meanY := 0.0, 0.0
		for i := range xs {
			meanX += xs[i]
			meanY += ys[i]
		}
		meanX /= float64(len(xs))
		meanY /= float64(len(ys))
		var covariance, varianceX, varianceY float64
		for i := range xs {
			dx := xs[i] - meanX
			dy := ys[i] - meanY
			covariance += dx * dy
			varianceX += dx * dx
			varianceY += dy * dy
		}
		if varianceX == 0 || varianceY == 0 {
			return Null(), nil
		}
		return Number(covariance / math.Sqrt(varianceX*varianceY)), nil
	}
	return Null(), evalErr(call.pos, "internal: unknown statistic %q", call.name)
}

func evalCount(call *callNode, context *evalContext) (Value, error) {
	if len(call.args) != 1 {
		return Null(), evalErr(call.pos, "count needs a table")
	}
	table, err := requireTable(call, 0, context)
	if err != nil {
		return Null(), err
	}
	return Number(float64(len(table.Rows))), nil
}

func evalDistinctCount(call *callNode, context *evalContext) (Value, error) {
	if len(call.args) != 2 {
		return Null(), evalErr(call.pos, "distinctCount needs a table and a column")
	}
	table, err := requireTable(call, 0, context)
	if err != nil {
		return Null(), err
	}
	column, err := nameArg(call, 1, context)
	if err != nil {
		return Null(), err
	}
	index, err := requireName(table, column, "distinctCount", call.args[1].value.position())
	if err != nil {
		return Null(), err
	}
	distinct := map[string]bool{}
	for row := range table.Rows {
		value := table.Rows[row][index]
		if value.Kind == KindNull {
			continue
		}
		distinct[valueKey(value)] = true
	}
	return Number(float64(len(distinct))), nil
}

func evalScalarMath(call *callNode, context *evalContext) (Value, error) {
	arguments := make([]Value, 0, len(call.args))
	for i := range call.args {
		value, err := evalArg(call, i, context)
		if err != nil {
			return Null(), err
		}
		arguments = append(arguments, value)
	}
	numbers := make([]float64, len(arguments))
	for i, value := range arguments {
		number, ok := value.NumberValue()
		if !ok {
			return Null(), evalErr(call.pos, "%s needs numbers, argument %d is %s", call.name, i+1, value.TypeName())
		}
		numbers[i] = number
	}
	switch call.name {
	case "abs":
		if len(numbers) != 1 {
			return Null(), evalErr(call.pos, "abs needs one number")
		}
		return Number(math.Abs(numbers[0])), nil
	case "floor":
		if len(numbers) != 1 {
			return Null(), evalErr(call.pos, "floor needs one number")
		}
		return Number(math.Floor(numbers[0])), nil
	case "ceil":
		if len(numbers) != 1 {
			return Null(), evalErr(call.pos, "ceil needs one number")
		}
		return Number(math.Ceil(numbers[0])), nil
	case "sqrt":
		if len(numbers) != 1 || numbers[0] < 0 {
			return Null(), evalErr(call.pos, "sqrt needs one non-negative number")
		}
		return Number(math.Sqrt(numbers[0])), nil
	case "pow":
		if len(numbers) != 2 {
			return Null(), evalErr(call.pos, "pow needs two numbers")
		}
		return Number(math.Pow(numbers[0], numbers[1])), nil
	case "round":
		if len(numbers) != 1 && len(numbers) != 2 {
			return Null(), evalErr(call.pos, "round needs one or two numbers")
		}
		digits := 0.0
		if len(numbers) == 2 {
			digits = numbers[1]
			if digits != math.Trunc(digits) || digits < 0 || digits > 15 {
				return Null(), evalErr(call.pos, "round digits must be a whole number from 0 to 15")
			}
		}
		scale := math.Pow(10, digits)
		return Number(math.Round(numbers[0]*scale) / scale), nil
	case "least", "greatest":
		if len(numbers) == 0 {
			return Null(), evalErr(call.pos, "%s needs at least one number", call.name)
		}
		chosen := numbers[0]
		for _, number := range numbers[1:] {
			if call.name == "least" && number < chosen {
				chosen = number
			}
			if call.name == "greatest" && number > chosen {
				chosen = number
			}
		}
		return Number(chosen), nil
	}
	return Null(), evalErr(call.pos, "internal: unknown math function %q", call.name)
}

func evalText(call *callNode, context *evalContext) (Value, error) {
	switch call.name {
	case "len":
		if len(call.args) != 1 {
			return Null(), evalErr(call.pos, "len needs one text")
		}
		value, err := evalArg(call, 0, context)
		if err != nil {
			return Null(), err
		}
		text, ok := value.TextValue()
		if !ok {
			return Null(), evalErr(call.pos, "len needs text, got %s", value.TypeName())
		}
		return Number(float64(utf8.RuneCountInString(text))), nil
	case "concat":
		var out strings.Builder
		for i := range call.args {
			value, err := evalArg(call, i, context)
			if err != nil {
				return Null(), err
			}
			out.WriteString(value.String())
		}
		return TextValue(out.String()), nil
	case "upper", "lower", "trim":
		if len(call.args) != 1 {
			return Null(), evalErr(call.pos, "%s needs one text", call.name)
		}
		value, err := evalArg(call, 0, context)
		if err != nil {
			return Null(), err
		}
		text, ok := value.TextValue()
		if !ok {
			return Null(), evalErr(call.pos, "%s needs text, got %s", call.name, value.TypeName())
		}
		switch call.name {
		case "upper":
			return TextValue(strings.ToUpper(text)), nil
		case "lower":
			return TextValue(strings.ToLower(text)), nil
		}
		return TextValue(strings.TrimSpace(text)), nil
	}
	return Null(), evalErr(call.pos, "internal: unknown text function %q", call.name)
}

func evalExpect(call *callNode, context *evalContext) (Value, error) {
	if len(call.args) < 2 || len(call.args) > 3 {
		return Null(), evalErr(call.pos, "expect needs an actual value, an expected value and an optional label")
	}
	actual, err := evalArg(call, 0, context)
	if err != nil {
		return Null(), err
	}
	expected, err := evalArg(call, 1, context)
	if err != nil {
		return Null(), err
	}
	label := ""
	if len(call.args) == 3 {
		value, err := evalArg(call, 2, context)
		if err != nil {
			return Null(), err
		}
		text, ok := value.TextValue()
		if !ok {
			return Null(), evalErr(call.pos, "expect label must be text")
		}
		label = text
	}
	passed := actual.Equal(expected)
	context.session.recordAssertion(Assertion{
		Label:    label,
		Actual:   actual,
		Expected: expected,
		Pass:     passed,
	})
	return TruthValue(passed), nil
}

func evalAssert(call *callNode, context *evalContext) (Value, error) {
	if len(call.args) < 1 || len(call.args) > 2 {
		return Null(), evalErr(call.pos, "assert needs a truth and an optional label")
	}
	value, err := evalArg(call, 0, context)
	if err != nil {
		return Null(), err
	}
	truth, ok := value.TruthValue()
	if !ok {
		return Null(), evalErr(call.pos, "assert needs a truth, got %s", value.TypeName())
	}
	label := ""
	if len(call.args) == 2 {
		value, err := evalArg(call, 1, context)
		if err != nil {
			return Null(), err
		}
		text, ok := value.TextValue()
		if !ok {
			return Null(), evalErr(call.pos, "assert label must be text")
		}
		label = text
	}
	if !truth {
		context.session.recordAssertion(Assertion{Label: label, Pass: false, Actual: TruthValue(false), Expected: TruthValue(true)})
		return TruthValue(false), nil
	}
	context.session.recordAssertion(Assertion{Label: label, Pass: true, Actual: TruthValue(true), Expected: TruthValue(true)})
	return TruthValue(true), nil
}

func evalSave(call *callNode, context *evalContext) (Value, error) {
	if len(call.args) != 2 {
		return Null(), evalErr(call.pos, "save needs a value and a path")
	}
	value, err := evalArg(call, 0, context)
	if err != nil {
		return Null(), err
	}
	pathValue, err := evalArg(call, 1, context)
	if err != nil {
		return Null(), err
	}
	path, ok := pathValue.TextValue()
	if !ok {
		return Null(), evalErr(call.pos, "save path must be text")
	}
	if err := context.session.Save(value, path); err != nil {
		return Null(), evalErr(call.pos, "%v", err)
	}
	return TextValue(path), nil
}
