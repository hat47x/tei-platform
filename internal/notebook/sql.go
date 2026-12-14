package notebook

// sql() reads one table from a database. The notebook never writes to it:
// SQLite is opened with mode=ro and a PostgreSQL query runs in a read-only
// transaction, so a statement that is accidentally not a SELECT fails instead
// of changing the database a notebook was pointed at.
//
// A connection error is a diagnostic a notebook may print into a report. It is
// therefore redacted before it leaves this package: a DSN can carry a password,
// and a failed connection must not copy that password into stderr, JSON or HTML.

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

// sqlHandle is the lazily opened database behind a session. A notebook with no
// sql() cell never opens a database.
type sqlHandle struct {
	db       *sql.DB
	postgres bool
	display  string
}

// Close releases the database handle.
func (h *sqlHandle) Close() error {
	if h == nil || h.db == nil {
		return nil
	}
	return h.db.Close()
}

// SQL executes one read-only query and returns its rows as a table. Column
// names come from the driver; the kind of each column is inferred from the
// values actually read, because two drivers report different type names for
// the same value.
func (s *Session) SQL(query string) (*Table, error) {
	if strings.TrimSpace(s.dbPath) == "" {
		return nil, fmt.Errorf("sql() needs a database; pass -db <path or postgres://...> to tei notebook")
	}
	normalized, err := singleReadOnlyStatement(query)
	if err != nil {
		return nil, err
	}
	handle, err := s.openDatabase()
	if err != nil {
		return nil, err
	}
	return queryTable(handle, normalized)
}

func (s *Session) openDatabase() (*sqlHandle, error) {
	if s.db != nil {
		return s.db, nil
	}
	path := s.dbPath
	if isPostgresDSN(path) {
		// PostgreSQL is reached over the network, not through the file
		// confinement; its DSN is redacted for every error that leaves here.
		display := redactDSN(path)
		db, err := sql.Open("pgx", path)
		if err != nil {
			return nil, fmt.Errorf("open database %s: %w", display, redactError(err, path))
		}
		if err := db.Ping(); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("open database %s: %w", display, redactError(err, path))
		}
		s.db = &sqlHandle{db: db, postgres: true, display: display}
		return s.db, nil
	}

	resolved, err := s.confineRead(path)
	if err != nil {
		return nil, fmt.Errorf("sql(): %w", err)
	}
	dsn := sqliteURI(resolved)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open database %s: %w", resolved, err)
	}
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("open database %s: %w", resolved, err)
	}
	s.db = &sqlHandle{db: db, display: resolved}
	return s.db, nil
}

func isPostgresDSN(path string) bool {
	return strings.HasPrefix(path, "postgres://") || strings.HasPrefix(path, "postgresql://")
}

// sqliteURI builds a file: URI with the path percent-encoded, so a filename
// containing '#', '?' or a space is the file the reader named rather than a
// query or fragment. A leading slash is added because a file URI names an
// absolute location; Windows drive paths become file:///C:/....
func sqliteURI(path string) string {
	slash := strings.ReplaceAll(path, `\`, "/")
	if !strings.HasPrefix(slash, "/") {
		slash = "/" + slash
	}
	uri := url.URL{Scheme: "file", Path: slash, RawQuery: "mode=ro"}
	return uri.String()
}

// redactDSN removes the password from a PostgreSQL URL. The username and the
// rest of the DSN stay, because those are what the reader needs to identify
// which database failed.
func redactDSN(dsn string) string {
	parsed, err := url.Parse(dsn)
	if err != nil {
		return redactUserInfo(dsn)
	}
	if parsed.User != nil {
		if _, hasPassword := parsed.User.Password(); hasPassword {
			parsed.User = url.User(parsed.User.Username())
		}
	}
	return parsed.String()
}

// redactUserInfo is the fallback for a DSN url.Parse cannot read: it removes
// the text between "://" and the last "@" before the host.
func redactUserInfo(dsn string) string {
	scheme := strings.Index(dsn, "://")
	if scheme < 0 {
		return dsn
	}
	rest := dsn[scheme+3:]
	at := strings.LastIndex(rest, "@")
	slash := strings.Index(rest, "/")
	if at <= 0 || (slash >= 0 && at > slash) {
		return dsn
	}
	return dsn[:scheme+3] + "redacted" + rest[at:]
}

// redactError replaces the raw DSN and its password with the redacted form in
// an error text. A driver may echo the DSN in a message the caller did not
// choose to include.
func redactError(err error, rawDSN string) error {
	if err == nil {
		return nil
	}
	message := err.Error()
	message = strings.ReplaceAll(message, rawDSN, redactDSN(rawDSN))
	if parsed, parseErr := url.Parse(rawDSN); parseErr == nil && parsed.User != nil {
		if password, hasPassword := parsed.User.Password(); hasPassword && password != "" {
			message = strings.ReplaceAll(message, password, "redacted")
		}
	}
	return fmt.Errorf("%s", message)
}

// singleReadOnlyStatement refuses more than one statement and any statement
// that is not a read. The check is lexical and intentionally conservative: it
// is a guard rail for a trial surface, not a SQL parser. The database's own
// read-only mode is the enforcement; this filter keeps an obvious write from
// even being attempted.
func singleReadOnlyStatement(query string) (string, error) {
	trimmed := strings.TrimSpace(query)
	trimmed = strings.TrimSuffix(trimmed, ";")
	trimmed = strings.TrimSpace(trimmed)
	if trimmed == "" {
		return "", fmt.Errorf("sql(): statement is empty")
	}
	depth := 0
	quote := byte(0)
	escaped := false
	for i := 0; i < len(trimmed); i++ {
		ch := trimmed[i]
		if quote != 0 {
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '"', '\'':
			quote = ch
		case '(':
			depth++
		case ')':
			depth--
		case ';':
			return "", fmt.Errorf("sql(): exactly one statement is accepted; a second statement was found")
		}
	}
	first := firstKeyword(trimmed)
	switch first {
	case "select", "with", "explain":
		return trimmed, nil
	}
	return "", fmt.Errorf("sql(): only SELECT/WITH/EXPLAIN is accepted, the statement starts with %q", first)
}

// firstKeyword reads the first word outside a leading comment or parenthesis.
func firstKeyword(query string) string {
	index := 0
	for index < len(query) {
		ch := query[index]
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' || ch == '(' {
			index++
			continue
		}
		if ch == '-' && index+1 < len(query) && query[index+1] == '-' {
			for index < len(query) && query[index] != '\n' {
				index++
			}
			continue
		}
		break
	}
	end := index
	for end < len(query) {
		ch := query[end]
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_' {
			end++
			continue
		}
		break
	}
	return strings.ToLower(query[index:end])
}

// queryTable runs one query and converts every value to a notebook scalar.
// A driver value the conversion does not know is kept as text rather than
// dropped, so a reader sees what was actually returned.
func queryTable(handle *sqlHandle, query string) (*Table, error) {
	context := context.Background()
	var rows *sql.Rows
	var err error
	var transaction *sql.Tx
	if handle.postgres {
		transaction, err = handle.db.BeginTx(context, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return nil, fmt.Errorf("begin read-only transaction: %w", err)
		}
		defer func() { _ = transaction.Rollback() }()
		rows, err = transaction.QueryContext(context, query)
	} else {
		rows, err = handle.db.QueryContext(context, query)
	}
	if err != nil {
		return nil, fmt.Errorf("query: %w", err)
	}
	defer rows.Close()

	names, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("query columns: %w", err)
	}
	columnTypes, err := rows.ColumnTypes()
	if err != nil {
		return nil, fmt.Errorf("query column types: %w", err)
	}
	table := NewTable(names)
	for rows.Next() {
		values := make([]any, len(names))
		pointers := make([]any, len(names))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			return nil, fmt.Errorf("scan row %d: %w", len(table.Rows), err)
		}
		row := make([]Value, len(names))
		for i, value := range values {
			typeName := ""
			if i < len(columnTypes) && columnTypes[i] != nil {
				typeName = columnTypes[i].DatabaseTypeName()
			}
			row[i] = driverCellTyped(value, typeName)
		}
		table.Rows = append(table.Rows, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read rows: %w", err)
	}
	table.inferColumnKinds()
	if err := table.Validate(); err != nil {
		return nil, err
	}
	return table, nil
}

// driverCell converts one scanned database value. Integers, real numbers,
// booleans, byte strings and times get a notebook kind; anything else is its
// text form.
func driverCellTyped(value any, databaseType string) Value {
	switch typed := value.(type) {
	case string:
		if numericDatabaseType(databaseType) {
			if number, err := strconv.ParseFloat(strings.TrimSpace(typed), 64); err == nil {
				return Number(number)
			}
		}
		return TextValue(typed)
	case []byte:
		if numericDatabaseType(databaseType) {
			if number, err := strconv.ParseFloat(strings.TrimSpace(string(typed)), 64); err == nil {
				return Number(number)
			}
		}
		return TextValue(string(typed))
	default:
		return driverCell(value)
	}
}

// numericDatabaseType reports a declared numeric SQL type. The string alone is
// not evidence: a text column "007" must stay text, so the conversion is
// gated on the column type the driver reports.
func numericDatabaseType(name string) bool {
	upper := strings.ToUpper(name)
	for _, fragment := range []string{"INT", "NUM", "DEC", "REAL", "FLOA", "DOUB", "MONEY"} {
		if strings.Contains(upper, fragment) {
			return true
		}
	}
	return false
}

func driverCell(value any) Value {
	switch typed := value.(type) {
	case nil:
		return Null()
	case bool:
		return TruthValue(typed)
	case int64:
		return Number(float64(typed))
	case int32:
		return Number(float64(typed))
	case int16:
		return Number(float64(typed))
	case int:
		return Number(float64(typed))
	case float64:
		return Number(typed)
	case float32:
		return Number(float64(typed))
	case string:
		return TextValue(typed)
	case []byte:
		return TextValue(string(typed))
	case time.Time:
		return TextValue(typed.UTC().Format(time.RFC3339))
	default:
		return TextValue(fmt.Sprint(typed))
	}
}
