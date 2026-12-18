package notebook

// sql() reads one table from a database. The notebook never writes to it:
// SQLite is opened with mode=ro and a PostgreSQL query runs in a read-only
// transaction, so a statement that is accidentally not a SELECT fails instead
// of changing the database a notebook was pointed at.
//
// A connection error is a diagnostic a notebook may print into a report. It is
// therefore bounded at the driver boundary: a DSN or driver error can carry
// secrets, and PostgreSQL driver text must not reach stderr, JSON or HTML.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"math/big"
	"net/url"
	"strconv"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

// Trial limits apply to one sql() invocation, not to an entire session.
// The row limit bounds materialized rows, not database work or cell size.
const (
	notebookSQLTimeout = 60 * time.Second
	notebookSQLMaxRows = 100_000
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
	ctx, cancel := context.WithTimeout(context.Background(), notebookSQLTimeout)
	defer cancel()
	return s.sqlWithContext(ctx, query, notebookSQLMaxRows)
}

func (s *Session) sqlWithContext(ctx context.Context, query string, maxRows int) (*Table, error) {
	if strings.TrimSpace(s.dbPath) == "" {
		return nil, fmt.Errorf("sql() needs a database; pass -db <path or postgres://...> to tei notebook")
	}
	normalized, err := singleReadOnlyStatement(query)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, sqlReadFailure(ctx, isPostgresDSN(s.dbPath), "sql()", err)
	}
	handle, err := s.openDatabase(ctx)
	if err != nil {
		return nil, err
	}
	return queryTable(ctx, handle, normalized, maxRows)
}

func (s *Session) openDatabase(ctx context.Context) (*sqlHandle, error) {
	if s.db != nil {
		return s.db, nil
	}
	path := s.dbPath
	if isPostgresDSN(path) {
		// Do not publish any part of a DSN or an arbitrary driver error.
		const display = "PostgreSQL (connection details redacted)"
		db, err := sql.Open("pgx", path)
		if err != nil {
			return nil, sqlDriverFailure(true, "open database", err)
		}
		if err := db.PingContext(ctx); err != nil {
			_ = db.Close()
			return nil, sqlReadFailure(ctx, true, "connect to database", err)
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
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, sqlReadFailure(ctx, false, "connect to database", err)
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

// sqlDriverFailure reports the stage, not arbitrary PostgreSQL driver text.
// Drivers may echo raw or decoded connection options, server messages or
// credentials supplied outside the URL. A fixed diagnostic is deliberately
// less detailed but does not depend on guessing every secret representation.
func sqlDriverFailure(postgres bool, stage string, err error) error {
	if postgres {
		return fmt.Errorf("%s: PostgreSQL driver error (connection details redacted)", stage)
	}
	return fmt.Errorf("%s: %w", stage, err)
}

// sqlReadFailure recognizes cancellation only from our own context, never
// from untrusted PostgreSQL driver text.
func sqlReadFailure(ctx context.Context, postgres bool, stage string, err error) error {
	if contextErr := ctx.Err(); contextErr != nil {
		return fmt.Errorf("%s: %w", stage, contextErr)
	}
	return sqlDriverFailure(postgres, stage, err)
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
func queryTable(ctx context.Context, handle *sqlHandle, query string, maxRows int) (*Table, error) {
	var rows *sql.Rows
	var err error
	var transaction *sql.Tx
	if handle.postgres {
		transaction, err = handle.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return nil, sqlReadFailure(ctx, handle.postgres, "begin read-only transaction", err)
		}
		defer func() { _ = transaction.Rollback() }()
		rows, err = transaction.QueryContext(ctx, query)
	} else {
		rows, err = handle.db.QueryContext(ctx, query)
	}
	if err != nil {
		return nil, sqlReadFailure(ctx, handle.postgres, "query", err)
	}
	defer rows.Close()

	names, err := rows.Columns()
	if err != nil {
		return nil, sqlReadFailure(ctx, handle.postgres, "query columns", err)
	}
	columnTypes, err := rows.ColumnTypes()
	if err != nil {
		return nil, sqlReadFailure(ctx, handle.postgres, "query column types", err)
	}
	table := NewTable(names)
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return nil, sqlReadFailure(ctx, handle.postgres, "read rows", err)
		}
		if len(table.Rows) >= maxRows {
			return nil, fmt.Errorf("sql(): result exceeds %d rows; narrow the SQL query", maxRows)
		}
		values := make([]any, len(names))
		pointers := make([]any, len(names))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			return nil, sqlReadFailure(ctx, handle.postgres, fmt.Sprintf("scan row %d", len(table.Rows)), err)
		}
		row := make([]Value, len(names))
		for i, value := range values {
			typeName := ""
			if i < len(columnTypes) && columnTypes[i] != nil {
				typeName = columnTypes[i].DatabaseTypeName()
			}
			cell, err := checkedSQLCell(value, typeName)
			if err != nil {
				return nil, fmt.Errorf("sql(): row %d column %d: %w", len(table.Rows)+1, i+1, err)
			}
			row[i] = cell
		}
		table.Rows = append(table.Rows, row)
	}
	if err := rows.Err(); err != nil {
		return nil, sqlReadFailure(ctx, handle.postgres, "read rows", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, sqlReadFailure(ctx, handle.postgres, "read rows", err)
	}
	table.inferColumnKinds()
	if err := table.Validate(); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, sqlReadFailure(ctx, handle.postgres, "read rows", err)
	}
	return table, nil
}

// checkedSQLCell preserves the trial's float64 arithmetic, but refuses an
// integer outside its safe integer range or a decimal whose shortest decimal
// round trip changes the input. This is an ingestion guard, not exact decimal
// arithmetic. Explicit SQL text projections retain the original spelling.
func checkedSQLCell(value any, databaseType string) (Value, error) {
	const maxSafeInteger int64 = 1<<53 - 1
	refuse := func() (Value, error) {
		return Value{}, fmt.Errorf("numeric value is outside the notebook's supported precision; cast to text to retain it")
	}
	switch v := value.(type) {
	case int64:
		if v < -maxSafeInteger || v > maxSafeInteger {
			return refuse()
		}
	case int:
		if int64(v) < -maxSafeInteger || int64(v) > maxSafeInteger {
			return refuse()
		}
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return refuse()
		}
	case float32:
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return refuse()
		}
	}
	var raw string
	switch v := value.(type) {
	case string:
		raw = v
	case []byte:
		raw = string(v)
	default:
		return driverCellTyped(value, databaseType), nil
	}
	if numericDatabaseType(databaseType) {
		if _, err := strconv.ParseFloat(strings.TrimSpace(raw), 64); errors.Is(err, strconv.ErrRange) {
			return refuse()
		}
	}
	cell := driverCellTyped(value, databaseType)
	if cell.Kind != KindNumber {
		return cell, nil
	}
	raw = strings.TrimSpace(raw)
	// Bound rational parsing work; long exact values can still be read as
	// text. The parsed float alone is not an independent precision check.
	if len(raw) > 512 || math.IsNaN(cell.Number) || math.IsInf(cell.Number, 0) {
		return refuse()
	}
	if i := strings.IndexAny(raw, "eE"); i >= 0 {
		exponent, err := strconv.Atoi(raw[i+1:])
		if err != nil || exponent < -1024 || exponent > 1024 {
			return refuse()
		}
	}
	exact, ok := new(big.Rat).SetString(raw)
	if !ok || (exact.IsInt() && exact.Num().BitLen() > 53) {
		return refuse()
	}
	roundTrip, ok := new(big.Rat).SetString(strconv.FormatFloat(cell.Number, 'g', -1, 64))
	if !ok || exact.Cmp(roundTrip) != 0 {
		return refuse()
	}
	return cell, nil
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
		return TextValue(typed.UTC().Format(time.RFC3339Nano))
	default:
		return TextValue(fmt.Sprint(typed))
	}
}
