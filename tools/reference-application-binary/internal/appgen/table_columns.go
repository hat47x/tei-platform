package appgen

import (
	"strings"
	"unicode"
)

// TableColumns is the columns one schema step's CREATE TABLE declares.
type TableColumns struct {
	Table   string
	Columns []string
}

// tableColumnsCreatedBy reads the column names a schema step declares. It
// compares a generated binary's real schema against the declaration, so the
// declaration is the source of the expected list; nothing is read back into
// the generator from a database.
//
// The reader is deliberately shallow: it finds CREATE TABLE's parenthesised
// body and takes the first identifier of each top-level comma segment,
// skipping segments that start with a table constraint. A column typed with a
// reserved word or written in an unusual form is not guessed at — a name it
// cannot read is left out, so the comparison never demands a column the
// declaration did not clearly state.
func tableColumnsCreatedBy(sql string) []TableColumns {
	var out []TableColumns
	for _, match := range tableNamePattern.FindAllStringSubmatchIndex(sql, -1) {
		name := sql[match[2]:match[3]]
		name = unquoteName(name)
		if at := strings.LastIndex(name, "."); at >= 0 {
			name = unquoteName(name[at+1:])
		}
		body := parenthesisedBody(sql, match[1])
		if name == "" || body == "" {
			continue
		}
		columns := columnNamesIn(body)
		if len(columns) == 0 {
			continue
		}
		out = append(out, TableColumns{Table: name, Columns: columns})
	}
	return out
}

// parenthesisedBody returns the text between the first '(' after start and its
// matching ')'. Quotes and comments are skipped so a ')' inside a literal does
// not end the body early.
func parenthesisedBody(sql string, start int) string {
	depth := 0
	inSingle, inDouble := false, false
	var b strings.Builder
	for i := start; i < len(sql); i++ {
		c := sql[i]
		switch {
		case inSingle:
			if c == '\'' {
				inSingle = false
			}
		case inDouble:
			if c == '"' {
				inDouble = false
			}
		case c == '\'':
			inSingle = true
		case c == '"':
			inDouble = true
		case c == '(':
			depth++
			if depth == 1 {
				continue
			}
		case c == ')':
			depth--
			if depth == 0 {
				return b.String()
			}
		}
		if depth >= 1 {
			b.WriteByte(c)
		}
	}
	return ""
}

// unquoteName removes the identifier quoting a name was written with.
func unquoteName(name string) string {
	return strings.Trim(name, `"`)
}

// tableConstraintWords are the words that begin a table constraint rather than
// a column. A segment starting with one of them contributes no column name.
var tableConstraintWords = map[string]bool{
	"PRIMARY": true, "UNIQUE": true, "CHECK": true, "FOREIGN": true,
	"CONSTRAINT": true, "EXCLUDE": true, "LIKE": true,
}

// columnNamesIn lists the column names of a parenthesised table body.
func columnNamesIn(body string) []string {
	var columns []string
	for _, segment := range splitTopLevel(body) {
		segment = strings.TrimSpace(segment)
		if segment == "" {
			continue
		}
		name := firstIdentifier(segment)
		if name == "" || tableConstraintWords[strings.ToUpper(name)] {
			continue
		}
		columns = append(columns, name)
	}
	return columns
}

// splitTopLevel splits a table body on commas that are not inside parentheses
// or quotes.
func splitTopLevel(body string) []string {
	var out []string
	depth := 0
	inSingle, inDouble := false, false
	start := 0
	for i := 0; i < len(body); i++ {
		c := body[i]
		switch {
		case inSingle:
			if c == '\'' {
				inSingle = false
			}
		case inDouble:
			if c == '"' {
				inDouble = false
			}
		case c == '\'':
			inSingle = true
		case c == '"':
			inDouble = true
		case c == '(':
			depth++
		case c == ')':
			depth--
		case c == ',' && depth == 0:
			out = append(out, body[start:i])
			start = i + 1
		}
	}
	out = append(out, body[start:])
	return out
}

// firstIdentifier reads the column name at the start of a column definition,
// keeping a quoted name as written.
func firstIdentifier(segment string) string {
	segment = strings.TrimSpace(segment)
	if segment == "" {
		return ""
	}
	if segment[0] == '"' {
		if end := strings.IndexByte(segment[1:], '"'); end >= 0 {
			return segment[1 : end+1]
		}
		return ""
	}
	end := 0
	for end < len(segment) {
		r := rune(segment[end])
		if r == '_' || r == '$' || unicode.IsLetter(r) || unicode.IsDigit(r) {
			end++
			continue
		}
		break
	}
	if end == 0 {
		return ""
	}
	return segment[:end]
}
