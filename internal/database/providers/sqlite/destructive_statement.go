package sqlite

import (
	"fmt"
	"slices"
	"strings"
)

// MigrationStatement is one statement of a migration block. A nonempty Reason
// requires destructive consent.
type MigrationStatement struct {
	SQL, Verb, Reason string
}

// MigrationStatements splits one block the way SQLite reads it and classifies
// each statement. What it cannot classify as additive needs consent too.
// Transaction control is always an error: a version runs in one transaction with
// its history row, and a COMMIT inside it would separate the two. ATTACH is one
// too: the first version of an empty database needs no consent because there is
// nothing to lose, and another file may hold rows.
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
		case "BEGIN", "COMMIT", "END", "ROLLBACK", "SAVEPOINT", "RELEASE":
			return fmt.Errorf("migration transaction control is forbidden: %s", verb)
		case "ATTACH":
			return fmt.Errorf("a migration changes one database, and ATTACH opens another file: remove it from the version")
		}
		out = append(out, MigrationStatement{strings.TrimSpace(block[start:end]), verb, migrationRisk(words)})
		words = nil
		return nil
	}
	for i := 0; i < len(block); {
		c := block[i]
		switch {
		case strings.HasPrefix(block[i:], "--"): // ends at a line feed only
			if n := strings.IndexByte(block[i:], '\n'); n >= 0 {
				i += n
			} else {
				i = len(block)
			}
		case strings.HasPrefix(block[i:], "/*"): // does not nest
			if n := strings.Index(block[i+2:], "*/"); n >= 0 {
				i += n + 4
			} else {
				i = len(block)
			}
		case c == ';':
			// The body of a trigger holds semicolons; it ends at "; END ;".
			if n := len(words); isTrigger(words) && (n < 2 || words[n-1] != "END" || words[n-2] != ";") {
				words = append(words, ";")
				i++
				continue
			}
			if err := finish(i); err != nil {
				return nil, err
			}
			i++
			start = i
		case strings.IndexByte("'\"`[", c) >= 0:
			quote := c
			if c == '[' {
				quote = ']'
			}
			// A doubled quote reads as two quoted parts, which end at the same place.
			n := strings.IndexByte(block[i+1:], quote)
			if n < 0 {
				return nil, fmt.Errorf("migration SQL has a quote %c without its end", c)
			}
			words = append(words, "?")
			i += n + 2
		case strings.HasPrefix(block[i:], "\ufeff"): // space, unless inside a word
			i += len("\ufeff")
		case isWordByte(c):
			j := i
			for j < len(block) && isWordByte(block[j]) {
				j++
			}
			words = append(words, strings.ToUpper(block[i:j]))
			i = j
		case strings.IndexByte(" \t\r\n\f\v", c) >= 0:
			i++
		default:
			words = append(words, string(c))
			i++
		}
	}
	if err := finish(len(block)); err != nil {
		return nil, err
	}
	return out, nil
}

func isWordByte(c byte) bool {
	return c == '_' || c == '$' || c >= 128 || '0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

func isTrigger(words []string) bool {
	return len(words) > 1 && words[0] == "CREATE" &&
		(words[1] == "TRIGGER" || len(words) > 2 && (words[1] == "TEMP" || words[1] == "TEMPORARY") && words[2] == "TRIGGER")
}

func migrationRisk(words []string) string {
	has := func(word string) bool { return slices.Contains(words, word) }
	switch words[0] {
	case "CREATE":
		// Only what is known to add: a trigger can remove rows later. REPLACE is a
		// conflict rule here, with which a later INSERT removes rows.
		kind := words[1:]
		if len(kind) > 0 && (kind[0] == "TEMP" || kind[0] == "TEMPORARY" || kind[0] == "UNIQUE") {
			kind = kind[1:]
		}
		if len(kind) > 0 && slices.Contains([]string{"TABLE", "INDEX", "VIEW"}, kind[0]) && !has("REPLACE") {
			return ""
		}
	case "INSERT":
		if !has("REPLACE") && !has("UPDATE") {
			return ""
		}
	case "ALTER":
		if has("ADD") && !has("DROP") && !has("RENAME") && !has("REPLACE") {
			return ""
		}
	case "SELECT", "ANALYZE":
		return ""
	case "DELETE", "UPDATE", "DROP", "REPLACE":
		return "removes or overwrites existing data or schema"
	}
	return "may overwrite existing objects or cannot be classified as additive"
}
