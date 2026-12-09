package postgres

import (
	"fmt"
	"strings"
)

// DestructiveStatement is one authored statement the provider classifies as
// destructive, or as unclassifiable — which is treated the same way, because
// hand-written DDL and DML are never assumed safe.
type DestructiveStatement struct {
	// Index is the statement's 0-based position among the statements the
	// version carries.
	Index int
	// Verb is the statement's leading keyword, upper-cased.
	Verb string
	// Reason says why the statement is destructive.
	Reason string
}

// SplitStatements splits one authored SQL block into statements, at
// semicolons that are not inside a quoted string, a quoted identifier, a
// dollar-quoted body or a comment.
//
// A version's block holds the SQL its author wrote, and the author groups
// statements with semicolons. Splitting without knowing what a string literal
// is would cut a statement in half, so the splitter tracks the same quoting
// states the declaration grammar's raw block reader tracks. The statements
// keep their text verbatim; the splitter adds no rewriting.
func SplitStatements(block string) []string {
	var statements []string
	var current strings.Builder
	quote := byte(0)
	dollarTag := ""
	inLineComment := false
	inBlockComment := false
	for i := 0; i < len(block); i++ {
		c := block[i]
		next := byte(0)
		if i+1 < len(block) {
			next = block[i+1]
		}
		if inLineComment {
			current.WriteByte(c)
			if c == '\n' {
				inLineComment = false
			}
			continue
		}
		if inBlockComment {
			current.WriteByte(c)
			if c == '*' && next == '/' {
				current.WriteByte('/')
				i++
				inBlockComment = false
			}
			continue
		}
		if dollarTag != "" {
			current.WriteByte(c)
			if c == '$' && strings.HasPrefix(block[i:], dollarTag) {
				current.WriteString(dollarTag[1:])
				i += len(dollarTag) - 1
				dollarTag = ""
			}
			continue
		}
		if quote != 0 {
			current.WriteByte(c)
			if c == quote {
				quote = 0
			} else if c == '\\' && quote == '\'' && i+1 < len(block) {
				current.WriteByte(next)
				i++
			}
			continue
		}
		switch {
		case c == '-' && next == '-':
			inLineComment = true
			current.WriteByte(c)
		case c == '/' && next == '*':
			inBlockComment = true
			current.WriteByte(c)
		case c == '\'':
			quote = '\''
			current.WriteByte(c)
		case c == '"':
			quote = '"'
			current.WriteByte(c)
		case c == '$':
			// A dollar quote opens a body that runs to the same tag. An empty
			// tag ($$) is the common spelling; a named tag runs to $tag$.
			tag := "$"
			for j := i + 1; j < len(block); j++ {
				d := block[j]
				if d == '$' {
					tag += "$"
					break
				}
				if d == '_' || d >= 'a' && d <= 'z' || d >= 'A' && d <= 'Z' || d >= '0' && d <= '9' {
					tag += string(d)
					continue
				}
				break
			}
			if len(tag) > 1 || strings.HasSuffix(tag, "$") {
				dollarTag = tag
				current.WriteString(tag)
				i += len(tag) - 1
			} else {
				current.WriteByte(c)
			}
		case c == ';':
			// A semicolon outside quotes ends one statement. Empty statements
			// (a stray semicolon, or the one after the last statement) are not
			// statements and carry nothing to classify.
			if strings.TrimSpace(current.String()) != "" {
				statements = append(statements, current.String())
			}
			current.Reset()
		default:
			current.WriteByte(c)
		}
	}
	if strings.TrimSpace(current.String()) != "" {
		statements = append(statements, current.String())
	}
	return statements
}

// statementVerbs are the leading keywords this provider classifies as
// non-destructive: statements that add schema, add rows, manage privileges or
// session state, and change nothing the database already holds. A leading
// keyword outside this set, and every statement the classifier cannot read,
// is destructive — hand-written SQL is never assumed safe.
var nonDestructiveVerbs = map[string]bool{
	"CREATE": true, "INSERT": true, "SELECT": true, "GRANT": true,
	"REVOKE": true, "COMMENT": true, "SET": true, "RESET": true,
	"ANALYZE": true, "VACUUM": true, "BEGIN": true, "COMMIT": true,
	"ROLLBACK": true, "SAVEPOINT": true, "RELEASE": true, "PREPARE": true,
	"EXECUTE": true, "DEALLOCATE": true, "DECLARE": true, "FETCH": true,
	"MOVE": true, "CLOSE": true, "LISTEN": true, "NOTIFY": true,
	"UNLISTEN": true, "COPY": true, "CALL": true, "SHOW": true,
}

// destructiveVerbs are the leading keywords that always mean the statement
// removes or overwrites what the database holds.
var destructiveVerbs = map[string]string{
	"DROP":     "drops a relation, column, index or constraint",
	"TRUNCATE": "removes every row of a table",
	"DELETE":   "removes rows, with or without a WHERE clause",
	"UPDATE":   "overwrites rows, with or without a WHERE clause",
	"DO":       "runs an anonymous code block whose effects the classifier cannot read",
	"REFRESH":  "rebuilds a materialized view and overwrites its rows",
}

// ClassifyDestructive classifies authored statements by their kind, and
// returns the ones that remove or overwrite what the database holds.
//
// The classification reads the statement's leading keywords, not the whole
// text: a comment that mentions DROP, or a string literal holding the word
// DELETE, says nothing about what the statement does. A statement whose
// leading keyword the provider cannot classify is returned as destructive —
// hand-written SQL is never assumed safe. Empty statements are skipped by the
// splitter and never reach this classification.
func ClassifyDestructive(statements []string) []DestructiveStatement {
	var out []DestructiveStatement
	for index, statement := range statements {
		verb, keywords := statementKeywords(statement)
		if reason, destructive := classifyOne(verb, keywords); destructive {
			out = append(out, DestructiveStatement{Index: index, Verb: verb, Reason: reason})
		}
	}
	return out
}

// classifyOne classifies one statement from its leading keywords. ALTER needs
// more than two keywords: the object type comes right after ALTER, so the
// decisive word — an ADD, a DROP or a type change — sits further in, and the
// whole statement's keyword sequence is read for it.
func classifyOne(verb string, keywords []string) (string, bool) {
	if reason, destructive := destructiveVerbs[verb]; destructive {
		return reason, true
	}
	if verb == "ALTER" {
		for _, keyword := range keywords {
			switch keyword {
			case "DROP":
				return "drops a column, constraint or index of the table", true
			case "TYPE":
				return "changes a column's type, which can lose or mangle the values it holds", true
			case "ADD":
				return "", false
			}
		}
		return "an ALTER this provider cannot read as adding something; it may drop or narrow a column or type", true
	}
	if nonDestructiveVerbs[verb] {
		return "", false
	}
	if verb == "" {
		return "the statement has no readable leading keyword", true
	}
	return fmt.Sprintf("a leading keyword (%s) this provider cannot classify", verb), true
}

// statementKeywords returns the statement's leading keyword and the bare-word
// keywords that follow it, upper-cased for classification. Quoted identifiers
// keep their quotes and never match a keyword: a column named "type" is not a
// type change.
func statementKeywords(statement string) (string, []string) {
	text := statement
	for {
		text = strings.TrimLeft(text, " \t\r\n")
		if strings.HasPrefix(text, "--") {
			if end := strings.IndexByte(text, '\n'); end >= 0 {
				text = text[end+1:]
				continue
			}
			return "", nil
		}
		if strings.HasPrefix(text, "/*") {
			if end := strings.Index(text, "*/"); end >= 0 {
				text = text[end+2:]
				continue
			}
			return "", nil
		}
		break
	}
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return "", nil
	}
	first := strings.ToUpper(fields[0])
	var keywords []string
	for _, field := range fields[1:] {
		if strings.ContainsAny(field, "\"`'") {
			// A quoted identifier or literal is a name or a value, not a
			// keyword.
			continue
		}
		if field == "(" || field == ")" || field == "," {
			continue
		}
		keywords = append(keywords, strings.ToUpper(strings.Trim(field, "(")))
	}
	return first, keywords
}
