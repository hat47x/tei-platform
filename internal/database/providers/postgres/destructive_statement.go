package postgres

import (
	"fmt"
	"slices"
	"strings"
)

// MigrationStatement keeps the original text for diagnostics. A nonempty
// Reason requires destructive consent. Transaction control is always an error.
type MigrationStatement struct {
	SQL, Verb, Reason string
}

// MigrationStatements scans one block before any statement is executed.
// Keywords, quoted data and statement boundaries come from the same pass.
func MigrationStatements(block string) ([]MigrationStatement, error) {
	var out []MigrationStatement
	var words []string
	start := 0
	finish := func(end int) error {
		if len(words) == 0 {
			return nil
		}
		verb := words[0]
		switch verb {
		case "BEGIN", "START", "COMMIT", "END", "ROLLBACK", "ABORT", "SAVEPOINT", "RELEASE", "PREPARE":
			return fmt.Errorf("migration transaction control is forbidden: %s", verb)
		}
		out = append(out, MigrationStatement{strings.TrimSpace(block[start:end]), verb, migrationRisk(words)})
		words = nil
		return nil
	}
	for i := 0; i < len(block); {
		c := block[i]
		var discard strings.Builder
		var err error
		switch {
		case strings.HasPrefix(block[i:], "--"):
			i += 2
			for i < len(block) && block[i] != '\n' && block[i] != '\r' {
				i++
			}
		case strings.HasPrefix(block[i:], "/*"):
			i, err = copyBlockComment(&discard, block, i)
		case c == ';':
			if err := finish(i); err != nil {
				return nil, err
			}
			i++
			start = i
		case c == '\'':
			// Backslash-quote in ordinary strings depends on the session setting.
			// Refuse ambiguous boundaries instead of swallowing the next statement.
			i, err = copySingleQuoted(&discard, block, i)
			if strings.Contains(discard.String(), "\\'") {
				return nil, fmt.Errorf("ambiguous backslash quote in migration SQL; use doubled quotes or dollar quoting")
			}
			words = append(words, "?")
		case c == '"':
			i, err = copyDoubleQuoted(&discard, block, i)
			words = append(words, "?")
		case c == '$':
			tag, ok := dollarQuoteDelimiter(block, i)
			if !ok {
				return nil, fmt.Errorf("unsupported dollar token in migration SQL")
			}
			i, err = copyDollarQuoted(&discard, block, i, tag)
			words = append(words, "?")
		case isParameterStart(c) || c >= 128:
			j := i + 1
			for j < len(block) && (isParameterContinue(block[j]) || block[j] == '$' || block[j] >= 128) {
				j++
			}
			words = append(words, strings.ToUpper(block[i:j]))
			i = j
		case strings.ContainsRune(" \t\r\n\f\v", rune(c)):
			i++
		default:
			words = append(words, string(c))
			i++
		}
		if err != nil {
			return nil, err
		}
	}
	if err := finish(len(block)); err != nil {
		return nil, err
	}
	return out, nil
}

// createsOnly reports a CREATE that is known to add. Others, such as a trigger,
// a rule or a function, can remove rows later.
func createsOnly(kind []string) bool {
	for len(kind) > 0 && slices.Contains([]string{"GLOBAL", "LOCAL", "TEMP", "TEMPORARY", "UNLOGGED", "UNIQUE", "MATERIALIZED", "RECURSIVE"}, kind[0]) {
		kind = kind[1:]
	}
	if len(kind) == 0 {
		return false
	}
	switch kind[0] {
	case "TABLE", "INDEX", "VIEW", "SEQUENCE", "TYPE", "DOMAIN":
		return true
	case "SCHEMA": // can hold a CREATE TRIGGER
		return !slices.Contains(kind, "TRIGGER")
	}
	return false
}

func migrationRisk(words []string) string {
	switch words[0] {
	case "CREATE":
		if createsOnly(words[1:]) && !slices.Contains(words, "REPLACE") {
			return ""
		}
	case "INSERT":
		if !slices.Contains(words, "UPDATE") {
			return ""
		}
	case "ALTER":
		// Inspect all actions, even if the first one only adds a column.
		if len(words) > 1 && words[1] == "TABLE" && slices.Contains(words, "ADD") && !slices.Contains(words, ",") && !slices.Contains(words, "DROP") && !slices.Contains(words, "TYPE") && !slices.Contains(words[1:], "ALTER") {
			return ""
		}
	case "SELECT", "GRANT", "COMMENT", "ANALYZE", "SHOW":
		return ""
	case "DELETE", "UPDATE", "DROP", "TRUNCATE":
		return "removes or overwrites existing data or schema"
	}
	return "may overwrite existing objects or cannot be classified as additive"
}
