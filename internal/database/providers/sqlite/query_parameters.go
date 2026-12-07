package sqlite

import (
	"fmt"
	"sort"
	"strings"
)

// BoundQuery is SQL in the form the SQLite driver executes, together with the
// values in the order the driver expects them.
//
// ParameterNames carries no values: it says which named parameter each binding
// came from, so evidence can name them without storing a runtime value.
type BoundQuery struct {
	SQL            string
	Args           []any
	ParameterNames []string
}

// BindNamedParameters turns the `:name` parameters of a TEI native Query into
// SQLite's own named bindings.
//
// SQLite already understands `:name`, so the SQL text stays as written: this
// function decides which `:name` tokens are *parameters*, and orders their
// values. It does not rewrite the placeholder, because a rewrite would have to
// preserve SQLite's own reading of the token and could differ from it.
//
// What SQLite does not substitute, and this must not either (each measured on
// 3.46.0: the literal came back unchanged or the query ran):
//
//   - a `:name` inside a single-quoted string (`SELECT ':v'` returns `:v`);
//   - a `:name` inside a double-quoted, bracket-quoted or backtick-quoted
//     identifier (`SELECT ":v"` returns `:v`);
//   - a `:name` inside a `--` line comment or a `/* */` block comment;
//   - a `:name` inside a blob literal `x'...'`.
//
// The same name may appear more than once. SQLite binds every occurrence to the
// single value supplied for that name (measured: `WHERE id = :id OR id = :id`
// with one `id` argument answers for both), so the value is supplied once and
// the name is listed once.
//
// Two inputs are refused rather than repaired:
//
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
			next, err := copySingleQuoted(&out, source, i)
			if err != nil {
				return BoundQuery{}, err
			}
			i = next
		case '"':
			next, err := copyDoubleQuoted(&out, source, i)
			if err != nil {
				return BoundQuery{}, err
			}
			i = next
		case '`':
			next, err := copyUntilClose(&out, source, i, '`', "backtick-quoted identifier")
			if err != nil {
				return BoundQuery{}, err
			}
			i = next
		case '[':
			next, err := copyBracketQuoted(&out, source, i)
			if err != nil {
				return BoundQuery{}, err
			}
			i = next
		case '?':
			// TEI's native Query bind by name. A positional placeholder would
			// be ordered by nothing the caller declared, so the value it takes
			// is not the one this function supplies.
			return BoundQuery{}, fmt.Errorf("SQLite native Query で named parameter と既存のpositional placeholder (`?`) を混在できません: offset %d", i)
		case '-':
			if i+1 < len(source) && source[i+1] == '-' {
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
			// SQLite's own token and is left alone.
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
				return BoundQuery{}, fmt.Errorf("SQLite native Query の parameter %q に値がありません", name)
			}
			if !bound[name] {
				bound[name] = true
				values = append(values, value)
				names = append(names, name)
			}
			out.WriteString(source[i:end])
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
		return BoundQuery{}, fmt.Errorf("SQLite native Query で使われていない parameter があります: %s", strings.Join(unused, ", "))
	}

	return BoundQuery{SQL: out.String(), Args: values, ParameterNames: names}, nil
}

// isParameterStart reports whether a byte may begin a `:name` parameter. SQLite
// accepts an identifier-like name after the colon; a digit after the colon is
// not a parameter, because `:1` is SQLite's own numbered form and TEI does not
// use it.
func isParameterStart(b byte) bool {
	return b == '_' || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func isParameterContinue(b byte) bool {
	return isParameterStart(b) || (b >= '0' && b <= '9')
}

// copySingleQuoted copies a single-quoted string literal and returns the index
// after it.
//
// A doubled quote is an escaped quote (SQLite's own rule), so `'it”s'` stays
// one literal. SQLite has no backslash escape in a plain string, unlike the
// PostgreSQL binder, so a backslash is copied as an ordinary character: a
// dialect that read it otherwise would mis-lex a SQLite query that contains one.
func copySingleQuoted(out *strings.Builder, source string, start int) (int, error) {
	out.WriteByte(source[start])
	for i := start + 1; i < len(source); i++ {
		out.WriteByte(source[i])
		if source[i] != '\'' {
			continue
		}
		if i+1 < len(source) && source[i+1] == '\'' {
			i++
			out.WriteByte(source[i])
			continue
		}
		return i + 1, nil
	}
	return 0, fmt.Errorf("SQLite native Query の文字列リテラルが閉じていません")
}

// copyDoubleQuoted copies a double-quoted identifier and returns the index after
// it.
func copyDoubleQuoted(out *strings.Builder, source string, start int) (int, error) {
	out.WriteByte(source[start])
	for i := start + 1; i < len(source); i++ {
		out.WriteByte(source[i])
		if source[i] != '"' {
			continue
		}
		if i+1 < len(source) && source[i+1] == '"' {
			i++
			out.WriteByte(source[i])
			continue
		}
		return i + 1, nil
	}
	return 0, fmt.Errorf("SQLite native Query の quoted identifier が閉じていません")
}

// copyBracketQuoted copies a `[identifier]` and returns the index after it.
// SQLite's bracket form has no escape: the first `]` closes it.
func copyBracketQuoted(out *strings.Builder, source string, start int) (int, error) {
	out.WriteByte(source[start])
	for i := start + 1; i < len(source); i++ {
		out.WriteByte(source[i])
		if source[i] == ']' {
			return i + 1, nil
		}
	}
	return 0, fmt.Errorf("SQLite native Query の bracket identifier が閉じていません")
}

// copyUntilClose copies until the closing byte and returns the index after it.
func copyUntilClose(out *strings.Builder, source string, start int, close byte, what string) (int, error) {
	out.WriteByte(source[start])
	for i := start + 1; i < len(source); i++ {
		out.WriteByte(source[i])
		if source[i] == close {
			return i + 1, nil
		}
	}
	return 0, fmt.Errorf("SQLite native Query の %s が閉じていません", what)
}

// copyLineComment copies a `--` comment and returns the index after it.
func copyLineComment(out *strings.Builder, source string, start int) int {
	for i := start; i < len(source); i++ {
		out.WriteByte(source[i])
		if source[i] == '\n' {
			return i + 1
		}
	}
	return len(source)
}

// copyBlockComment copies a `/* */` comment and returns the index after it.
//
// SQLite's block comments do not nest, so the first `*/` closes it. Treating
// them as nestable, as the PostgreSQL binder does, would let a SQLite query
// whose comment contains `/*` run past the end of the comment and lex the
// remainder as SQL.
func copyBlockComment(out *strings.Builder, source string, start int) (int, error) {
	out.WriteString("/*")
	for i := start + 2; i < len(source); i++ {
		if source[i] == '*' && i+1 < len(source) && source[i+1] == '/' {
			out.WriteString("*/")
			return i + 2, nil
		}
		out.WriteByte(source[i])
	}
	return 0, fmt.Errorf("SQLite native Query の block comment が閉じていません")
}
