package notebook

// cli() is the bridge from a notebook cell to a read-only TEI CLI command. It
// does not grow a second execution path: the CLI provides the allowlist and
// runs the child process, and this file only turns the child's JSON response
// into a table. A response that carries no row set is refused, because a
// caller who asked for a table must not receive an empty one by default.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// RunCLI executes one allowlisted read-only command and returns its stdout.
// The runner is supplied by the CLI entrance, which owns the allowlist; the
// notebook package never decides that a command is safe on its own.
func (s *Session) RunCLI(command string, args []string) ([]byte, error) {
	if s.runner == nil {
		return nil, fmt.Errorf("cli(): this notebook session has no CLI runner")
	}
	if strings.TrimSpace(command) == "" {
		return nil, fmt.Errorf("cli(): command is empty")
	}
	return s.runner(command, args)
}

func evalCLI(call *callNode, context *evalContext) (Value, error) {
	if len(call.args) < 1 {
		return Null(), evalErr(call.pos, "cli needs a command name and optional flags")
	}
	values := make([]string, 0, len(call.args))
	for i := range call.args {
		value, err := evalArg(call, i, context)
		if err != nil {
			return Null(), err
		}
		text, ok := value.TextValue()
		if !ok {
			return Null(), evalErr(call.pos, "cli arguments must be text, argument %d is %s", i+1, value.TypeName())
		}
		values = append(values, text)
	}
	output, err := context.session.RunCLI(values[0], values[1:])
	if err != nil {
		return Null(), evalErr(call.pos, "%v", err)
	}
	table, err := tableFromJSON(output)
	if err != nil {
		return Null(), evalErr(call.pos, "cli(%q): %v", values[0], err)
	}
	return TableValue(table), nil
}

// tableFromJSON finds the row set in a CLI response. It accepts the shapes the
// read-only CLI actually emits: an object with columns and rows, an object
// whose rows are objects, and an array of objects (the `entries` shape of
// `tei model catalog`). The largest candidate wins, so a small metadata array
// inside the envelope does not become the table. Nested objects are flattened
// with a dotted prefix (subject.kind), which keeps an identity readable as a
// column instead of one JSON blob.
func tableFromJSON(data []byte) (*Table, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var document any
	if err := decoder.Decode(&document); err != nil {
		return nil, fmt.Errorf("response is not JSON: %w", err)
	}
	best := findTableCandidate(document)
	if best == nil {
		return nil, fmt.Errorf("response carries no table (no columns/rows or array of objects)")
	}
	table := best.table()
	if err := table.Validate(); err != nil {
		return nil, fmt.Errorf("response table is malformed: %w", err)
	}
	return table, nil
}

// tableCandidate is one possible row set and its score. A candidate carries
// only data; the table is built after the largest candidate is chosen, so an
// inferior shape is never materialised.
type tableCandidate struct {
	score   int
	columns []string
	rows    []map[string]any
	arrays  [][]any
}

func (c *tableCandidate) table() *Table {
	columns := append([]string(nil), c.columns...)
	if len(columns) == 0 && len(c.arrays) > 0 {
		width := 0
		for _, row := range c.arrays {
			if len(row) > width {
				width = len(row)
			}
		}
		for i := 0; i < width; i++ {
			columns = append(columns, fmt.Sprintf("column_%d", i+1))
		}
	}
	table := NewTable(columns)
	if len(c.rows) > 0 {
		for _, object := range c.rows {
			row := make([]Value, len(columns))
			for i, name := range columns {
				value, ok := object[name]
				if !ok {
					row[i] = Null()
					continue
				}
				row[i] = jsonAnyCell(value)
			}
			table.Rows = append(table.Rows, row)
		}
	} else {
		for _, record := range c.arrays {
			row := make([]Value, len(columns))
			for i := range columns {
				if i < len(record) {
					row[i] = jsonAnyCell(record[i])
					continue
				}
				row[i] = Null()
			}
			table.Rows = append(table.Rows, row)
		}
	}
	table.inferColumnKinds()
	return table
}

// findTableCandidate walks the decoded document and returns the highest-scored
// shape. Traversal order is deterministic, so two equal candidates keep the
// first one the document offers.
func findTableCandidate(document any) *tableCandidate {
	var best *tableCandidate
	consider := func(candidate *tableCandidate) {
		if candidate == nil || candidate.score <= 0 {
			return
		}
		if best == nil || candidate.score > best.score {
			best = candidate
		}
	}
	var walk func(value any)
	walk = func(value any) {
		switch typed := value.(type) {
		case map[string]any:
			consider(candidateFromObject(typed))
			for _, key := range sortedKeys(typed) {
				walk(typed[key])
			}
		case []any:
			consider(candidateFromArray(typed))
			for _, item := range typed {
				walk(item)
			}
		}
	}
	walk(document)
	return best
}

// candidateFromObject recognises the declared row shapes before descending.
func candidateFromObject(object map[string]any) *tableCandidate {
	// `columns` plus `rows` is the explicit shape.
	if columnsValue, ok := object["columns"]; ok {
		columns := columnNames(columnsValue)
		if len(columns) > 0 {
			switch rows := object["rows"].(type) {
			case []any:
				if candidate := rowsCandidate(columns, rows); candidate != nil {
					return candidate
				}
			}
		}
	}
	// `rows` alone with object elements is the shape of a compact result.
	if rows, ok := object["rows"].([]any); ok {
		if objects, ok := arrayOfObjects(rows); ok {
			return objectRowsCandidate(objects)
		}
	}
	return nil
}

// candidateFromArray recognises an array of objects (the `entries` shape) and
// an array of arrays with a sibling column declaration is handled by the
// caller; a bare array of arrays gets generated column names.
func candidateFromArray(array []any) *tableCandidate {
	if objects, ok := arrayOfObjects(array); ok {
		return objectRowsCandidate(objects)
	}
	if rows, ok := arrayOfArrays(array); ok {
		width := 0
		for _, row := range rows {
			if len(row) > width {
				width = len(row)
			}
		}
		return &tableCandidate{score: len(rows) * width, arrays: rows}
	}
	return nil
}

func rowsCandidate(columns []string, rows []any) *tableCandidate {
	if len(rows) == 0 {
		return nil
	}
	candidate := &tableCandidate{columns: columns}
	for _, row := range rows {
		switch typed := row.(type) {
		case map[string]any:
			candidate.rows = append(candidate.rows, flattenObject("", typed))
		case []any:
			candidate.arrays = append(candidate.arrays, typed)
		default:
			return nil
		}
	}
	if len(candidate.rows) > 0 {
		candidate.score = len(candidate.rows) * len(columns)
	} else {
		candidate.score = len(candidate.arrays) * len(columns)
	}
	return candidate
}

func objectRowsCandidate(objects []map[string]any) *tableCandidate {
	if len(objects) == 0 {
		return nil
	}
	columns := make([]string, 0, 8)
	seen := map[string]bool{}
	for _, object := range objects {
		for _, key := range sortedKeys(object) {
			if !seen[key] {
				seen[key] = true
				columns = append(columns, key)
			}
		}
	}
	if len(columns) == 0 {
		return nil
	}
	return &tableCandidate{score: len(objects) * len(columns), columns: columns, rows: objects}
}

// arrayOfObjects flattens every element and reports success only when all
// elements are objects. A mixed array is not a table.
func arrayOfObjects(array []any) ([]map[string]any, bool) {
	if len(array) == 0 {
		return nil, false
	}
	objects := make([]map[string]any, 0, len(array))
	for _, item := range array {
		object, ok := item.(map[string]any)
		if !ok {
			return nil, false
		}
		objects = append(objects, flattenObject("", object))
	}
	return objects, true
}

func arrayOfArrays(array []any) ([][]any, bool) {
	if len(array) == 0 {
		return nil, false
	}
	rows := make([][]any, 0, len(array))
	for _, item := range array {
		row, ok := item.([]any)
		if !ok {
			return nil, false
		}
		rows = append(rows, row)
	}
	return rows, true
}

// flattenObject turns a nested object into dotted columns. It goes two levels
// deep, which covers the subject/parent identity shape of the model catalog
// without inventing a deep schema.
func flattenObject(prefix string, object map[string]any) map[string]any {
	flat := map[string]any{}
	for _, key := range sortedKeys(object) {
		value := object[key]
		name := key
		if prefix != "" {
			name = prefix + "." + key
		}
		if nested, ok := value.(map[string]any); ok && prefix == "" {
			for nestedKey, nestedValue := range flattenObject(name, nested) {
				flat[nestedKey] = nestedValue
			}
			continue
		}
		flat[name] = value
	}
	return flat
}

func columnNames(value any) []string {
	items, ok := value.([]any)
	if !ok {
		return nil
	}
	names := make([]string, 0, len(items))
	for _, item := range items {
		switch typed := item.(type) {
		case string:
			names = append(names, typed)
		case map[string]any:
			if name, ok := typed["name"].(string); ok && name != "" {
				names = append(names, name)
				continue
			}
			return nil
		default:
			return nil
		}
	}
	return names
}

// jsonAnyCell converts one JSON value to a notebook scalar. A nested object is
// its JSON text, never a silently discarded value.
func jsonAnyCell(value any) Value {
	switch typed := value.(type) {
	case nil:
		return Null()
	case string:
		return TextValue(typed)
	case bool:
		return TruthValue(typed)
	case json.Number:
		number, err := typed.Float64()
		if err != nil {
			return TextValue(string(typed))
		}
		return Number(number)
	case float64:
		return Number(typed)
	case map[string]any, []any:
		encoded, err := json.Marshal(typed)
		if err != nil {
			return TextValue(fmt.Sprint(typed))
		}
		return TextValue(string(encoded))
	default:
		return TextValue(fmt.Sprint(typed))
	}
}

// sortedKeys keeps the traversal deterministic and gives nested flattening a
// fixed column order.
func sortedKeys(object map[string]any) []string {
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
