package mysql

import (
	"fmt"
	"sort"
	"strings"
)

// BoundQuery is SQL in the form the MySQL driver executes, together with the
// values in the order the driver expects them.
//
// MySQL binds positionally (`?`), so a `:name` that appears more than once
// becomes more than one `?` and supplies its value once per occurrence.
// ParameterNames says which name each positional slot came from, so evidence
// can name them without storing a runtime value.
type BoundQuery struct {
	SQL            string
	Args           []any
	ParameterNames []string
}

// BindNamedParameters rewrites the `:name` parameters of a TEI native Query
// into MySQL's positional `?` bindings.
//
// The rewrite is required, not cosmetic: measured on 8.4.11 with
// go-sql-driver/mysql v1.9.3, the driver answers a `sql.Named` argument with
// "mysql: driver does not support the use of Named Parameters", while the
// positional form (`SELECT ?+?`, args 1 and 2) returns 3. The `:name` tokens
// are rewritten in the order they appear, and their values are supplied in that
// same order.
//
// What MySQL does not read as a parameter, and this must not either (each
// measured on 8.4.11; the literal came back unchanged or the query ran):
//
//   - a `:name` inside a single-quoted string (`SELECT ':v'` returns `:v`).
//     MySQL honours both the doubled quote (`'it”s'`) and the backslash
//     escape (`'it\'s'`), so both must keep the string open;
//   - a `:name` inside a double-quoted string or a backtick-quoted identifier
//     (`SELECT ":v"` and “SELECT ` :v` “ return `:v`); in the server's
//     default sql_mode `"..."` is a string delimiter rather than an identifier,
//     and either reading lexes the same way — scan to the matching quote;
//   - a `:name` inside a `#` line comment, a `--` line comment, or a `/* */`
//     block comment. MySQL reads `--` as a comment only when the next byte is
//     whitespace or a control character; `SELECT 1-1 AS s --1` is a syntax
//     error on 8.4.11, so `--` followed directly by a token is not a comment
//     here either.
//
// Two inputs are refused rather than repaired:
//
//   - a positional `?` in the source. TEI's native Queries bind by name; a
//     source `?` would take a slot this function does not fill, so the value
//     it receives would not be the one the caller declared. Refusing beats
//     binding the wrong value;
//   - a `:name` with no supplied value, because otherwise the driver would
//     reject the statement with its own wording and the caller would lose the
//     name that is missing;
//   - a supplied value whose `:name` the SQL does not carry, because a caller
//     that passes a value the query does not read is a mistake about which
//     query it is calling, and silently dropping it hides that.
func BindNamedParameters(source string, parameters map[string]any) (BoundQuery, error) {
	if parameters == nil {
		parameters = map[string]any{}
	}

	var out strings.Builder
	out.Grow(len(source))

	values := make([]any, 0, len(parameters))
	names := make([]string, 0, len(parameters))
	bound := map[string]bool{}

	for i := 0; i < len(source); {
		switch source[i] {
		case '\'':
			next, err := copyQuoted(&out, source, i, '\'', "single-quoted string")
			if err != nil {
				return BoundQuery{}, err
			}
			i = next
		case '"':
			next, err := copyQuoted(&out, source, i, '"', "double-quoted string or identifier")
			if err != nil {
				return BoundQuery{}, err
			}
			i = next
		case '`':
			next, err := copyQuoted(&out, source, i, '`', "backtick-quoted identifier")
			if err != nil {
				return BoundQuery{}, err
			}
			i = next
		case '?':
			// TEI's native Query bind by name. A positional placeholder would
			// be ordered by nothing the caller declared, so the value it takes
			// is not the one this function supplies.
			return BoundQuery{}, fmt.Errorf("MySQL native Query で named parameter と既存のpositional placeholder (`?`) を混在できません: offset %d", i)
		case '#':
			i = copyLineComment(&out, source, i)
		case '-':
			if i+1 < len(source) && source[i+1] == '-' && commentDashDash(source, i+2) {
				i = copyLineComment(&out, source, i)
				continue
			}
			out.WriteByte(source[i])
			i++
		case '/':
			if i+1 < len(source) && source[i+1] == '*' {
				next, err := copyBlockComment(&out, source, i)
				if err != nil {
					return BoundQuery{}, err
				}
				i = next
				continue
			}
			out.WriteByte(source[i])
			i++
		case ':':
			// `:name` is a parameter only when a name follows. A lone `:` is
			// left alone.
			if i+1 >= len(source) || !isParameterStart(source[i+1]) {
				out.WriteByte(source[i])
				i++
				continue
			}
			end := i + 2
			for end < len(source) && isParameterContinue(source[end]) {
				end++
			}
			name := source[i+1 : end]
			value, ok := parameters[name]
			if !ok {
				return BoundQuery{}, fmt.Errorf("MySQL native Query の parameter %q に値がありません", name)
			}
			bound[name] = true
			values = append(values, value)
			names = append(names, name)
			// MySQL binds positionally: one `?` per occurrence, at the same
			// position in the argument list.
			out.WriteByte('?')
			i = end
		default:
			out.WriteByte(source[i])
			i++
		}
	}

	if len(bound) != len(parameters) {
		unused := make([]string, 0, len(parameters)-len(bound))
		for name := range parameters {
			if !bound[name] {
				unused = append(unused, name)
			}
		}
		sort.Strings(unused)
		return BoundQuery{}, fmt.Errorf("MySQL native Query で使われていない parameter があります: %s", strings.Join(unused, ", "))
	}

	return BoundQuery{SQL: out.String(), Args: values, ParameterNames: names}, nil
}

// isParameterStart reports whether a byte may begin a `:name` parameter. A
// digit after the colon is not a parameter: TEI does not use numbered forms.
func isParameterStart(b byte) bool {
	return b == '_' || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func isParameterContinue(b byte) bool {
	return isParameterStart(b) || (b >= '0' && b <= '9')
}

// commentDashDash reports whether a `--` at the given position starts a MySQL
// comment: the byte after `--` must be whitespace, a control character, or the
// end of the input. Measured on 8.4.11: `SELECT 1-1 AS s --1` is a syntax error,
// so `--` followed directly by a token is not a comment.
func commentDashDash(source string, next int) bool {
	if next >= len(source) {
		return true
	}
	b := source[next]
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b < 0x20
}

// copyQuoted copies a quoted run (string literal or identifier) and returns the
// index after it.
//
// MySQL honours both the doubled quote (`'it”s'`) and the backslash escape
// (`'it\'s'`); measured on 8.4.11, both read back as `it's`, so both must keep
// the run open. A backslash is consumed together with the byte it escapes, and
// is copied as written — the value MySQL reads is not this function's
// business.
func copyQuoted(out *strings.Builder, source string, start int, quote byte, what string) (int, error) {
	out.WriteByte(source[start])
	for i := start + 1; i < len(source); i++ {
		b := source[i]
		out.WriteByte(b)
		if b == '\\' && quote != '`' {
			// A backslash escapes the next byte, so that byte cannot close the
			// run. Copy it and continue.
			if i+1 < len(source) {
				i++
				out.WriteByte(source[i])
			}
			continue
		}
		if b != quote {
			continue
		}
		if i+1 < len(source) && source[i+1] == quote {
			i++
			out.WriteByte(source[i])
			continue
		}
		return i + 1, nil
	}
	return 0, fmt.Errorf("MySQL native Query の%sが閉じていません", what)
}

// copyLineComment copies a line comment through its terminating newline and
// returns the index after it.
func copyLineComment(out *strings.Builder, source string, start int) int {
	i := start
	for ; i < len(source); i++ {
		out.WriteByte(source[i])
		if source[i] == '\n' {
			return i + 1
		}
	}
	return i
}

// copyBlockComment copies a `/* ... */` comment and returns the index after it.
// MySQL block comments do not nest, so the first closing `*/` ends the run.
func copyBlockComment(out *strings.Builder, source string, start int) (int, error) {
	out.WriteString(source[start : start+2])
	for i := start + 2; i < len(source); i++ {
		if source[i] == '*' && i+1 < len(source) && source[i+1] == '/' {
			out.WriteString("*/")
			return i + 2, nil
		}
		out.WriteByte(source[i])
	}
	return 0, fmt.Errorf("MySQL native Query のブロックコメントが閉じていません")
}
