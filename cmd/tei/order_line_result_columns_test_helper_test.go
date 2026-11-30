package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// installOrderLineResultColumns makes the reference detail Query return
// additional raw columns and states which Semantic attribute each of them
// carries. A test that reads a column the reference Query does not return has to
// add it to both places.
//
// The columns are added at the end of the SELECT list and of the `result`
// block, not by replacing a named line: the reference Workspace may add columns
// of its own at any time, and a test anchored on "the last column is
// unit_price" stops matching the moment it does (measured: a reference column
// added after unit_price broke every test that replaced "    unit_price\n").
//
// Each entry is the raw column name and the Semantic attribute it carries.
func installOrderLineResultColumns(t *testing.T, root string, columns ...[2]string) {
	t.Helper()
	if len(columns) == 0 {
		return
	}
	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	sqlText, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	editedSQL, err := appendSelectColumns(string(sqlText), columns)
	if err != nil {
		t.Fatalf("the reference Query's SELECT list cannot be extended: %v", err)
	}
	if err := os.WriteFile(sqlPath, []byte(editedSQL), 0o644); err != nil {
		t.Fatal(err)
	}

	realizationPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.tei")
	realization, err := os.ReadFile(realizationPath)
	if err != nil {
		t.Fatal(err)
	}
	editedRealization, err := appendResultColumns(string(realization), columns)
	if err != nil {
		t.Fatalf("the reference realization's result block cannot be extended: %v", err)
	}
	if err := os.WriteFile(realizationPath, []byte(editedRealization), 0o644); err != nil {
		t.Fatal(err)
	}
}

// appendSelectColumns adds one `    <column>` line per column at the end of the
// SELECT list, which is the last line before FROM. The last line's trailing
// comma is normalized so the list stays comma separated.
func appendSelectColumns(sql string, columns [][2]string) (string, error) {
	lines := strings.SplitAfter(sql, "\n")
	selectIndex := -1
	fromIndex := -1
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if selectIndex < 0 && strings.EqualFold(trimmed, "SELECT") {
			selectIndex = i
			continue
		}
		if selectIndex >= 0 && (strings.HasPrefix(strings.ToUpper(trimmed), "FROM ") || strings.EqualFold(trimmed, "FROM")) {
			fromIndex = i
			break
		}
	}
	if selectIndex < 0 || fromIndex < 0 || fromIndex <= selectIndex+1 {
		return "", errSelectShape
	}
	last := fromIndex - 1
	if last <= selectIndex {
		return "", errSelectShape
	}
	// The last selected column may end with a comma; the inserted columns come
	// after it, so it needs one and the new lines must not have a trailing comma
	// before the FROM line.
	lines[last] = strings.TrimRight(strings.TrimRight(lines[last], "\n"), " ") + "\n"
	body := strings.TrimRight(lines[last], "\n")
	if !strings.HasSuffix(body, ",") {
		body += ","
	}
	lines[last] = body + "\n"
	// A column the reference Query already returns is left alone: the same
	// helper then works whether or not the reference Workspace states the
	// column itself.
	missing := missingColumns(sql, columns)
	if len(missing) == 0 {
		return sql, nil
	}
	var added strings.Builder
	for i, column := range missing {
		added.WriteString("    " + column[0])
		if i == len(missing)-1 {
			added.WriteString("\n")
		} else {
			added.WriteString(",\n")
		}
	}
	return strings.Join(lines[:fromIndex], "") + added.String() + strings.Join(lines[fromIndex:], ""), nil
}

// appendResultColumns adds one `        column <raw> -> <attribute>` line per
// column at the end of the realization's result block.
func appendResultColumns(realization string, columns [][2]string) (string, error) {
	lines := strings.SplitAfter(realization, "\n")
	openIndex := -1
	for i, line := range lines {
		if strings.TrimSpace(line) == "result {" {
			openIndex = i
			break
		}
	}
	if openIndex < 0 {
		return "", errResultShape
	}
	closeIndex := -1
	for i := openIndex + 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "}" {
			closeIndex = i
			break
		}
	}
	if closeIndex < 0 {
		return "", errResultShape
	}
	missing := missingColumns(realization, columns)
	if len(missing) == 0 {
		return realization, nil
	}
	var added strings.Builder
	for _, column := range missing {
		added.WriteString("        column " + column[0] + " -> " + column[1] + "\n")
	}
	return strings.Join(lines[:closeIndex], "") + added.String() + strings.Join(lines[closeIndex:], ""), nil
}

// errSelectShape and errResultShape are sentinel errors so a test fails with the
// reason the helper could not edit the reference source, not with a nil
// dereference.
var (
	errSelectShape = &helperShapeError{"the SELECT list of the reference Query has no column line before FROM"}
	errResultShape = &helperShapeError{"the reference realization has no result block to extend"}
)

type helperShapeError struct{ message string }

func (e *helperShapeError) Error() string { return e.message }

// missingColumns returns the columns a source does not state yet, so the helper
// can be called on a Workspace whose reference already carries some of them.
func missingColumns(source string, columns [][2]string) [][2]string {
	missing := make([][2]string, 0, len(columns))
	for _, column := range columns {
		if mentionsColumn(source, column[0]) {
			continue
		}
		missing = append(missing, column)
	}
	return missing
}

// mentionsColumn reports whether a source already states a raw column, either as
// a selected column or as the raw half of a result mapping.
func mentionsColumn(source, column string) bool {
	return strings.Contains(source, "    "+column+"\n") ||
		strings.Contains(source, "    "+column+",\n") ||
		strings.Contains(source, "column "+column+" -> ")
}
