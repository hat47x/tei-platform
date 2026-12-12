package mysqlquery

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	mysqlprovider "tei/internal/database/providers/mysql"
	"tei/internal/driver/queryresult"
	sqlquery "tei/internal/driver/queryruntime/sql"
)

// Runner executes the native SQL of a resolved Contract Query realization
// against a MySQL connection.
//
// Run-time responsibilities are split the same way they are for PostgreSQL and
// SQLite: the SQL realization supplies the query text and the mapping from
// Contract inputs to physical parameter names, and this Runner only binds those
// values and reads the rows it gets back. It infers no table, column, or
// business meaning of its own.
type Runner struct {
	DB Queryer
}

var _ sqlquery.Runner = Runner{}

// Queryer accepts either a connection pool or an explicitly owned transaction.
type Queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// ExecuteSQL binds the physical parameters and runs the native SQL.
//
// MySQL has no bind-by-name form — measured on 8.4.11 with
// go-sql-driver/mysql v1.9.3, a sql.Named argument is refused with "mysql:
// driver does not support the use of Named Parameters" — so the `:name`
// tokens are rewritten into positional `?` bindings and their values are
// supplied in the order they appear. The refusals that can happen before any
// row is read come from that binding: a `:name` with no value, a value whose
// `:name` the query does not carry, or a positional `?` mixed with named
// parameters. Each of those is a disagreement about which query is being
// called, and MySQL would otherwise report it in its own words or bind the
// wrong value. Zero rows are a normal answer, not a failure.
func (r Runner) ExecuteSQL(
	ctx context.Context,
	source string,
	parameters map[string]any,
) (sqlquery.RawExecution, error) {
	if r.DB == nil {
		return sqlquery.RawExecution{}, fmt.Errorf("MySQL Contract Query Runner に Database 接続が指定されていません")
	}
	if strings.TrimSpace(source) == "" {
		return sqlquery.RawExecution{}, fmt.Errorf("MySQL Contract Query Runner へ渡す native SQL が空です")
	}

	bound, err := mysqlprovider.BindNamedParameters(source, parameters)
	if err != nil {
		return sqlquery.RawExecution{}, fmt.Errorf("MySQL Contract Query の physical parameter を束縛できません: %w", err)
	}
	args := make([]any, 0, len(bound.Args))
	for _, value := range bound.Args {
		args = append(args, value)
	}

	rows, err := r.DB.QueryContext(ctx, bound.SQL, args...)
	if err != nil {
		return sqlquery.RawExecution{}, fmt.Errorf("MySQL Contract Query の native SQL を実行できません: %w", err)
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return sqlquery.RawExecution{}, fmt.Errorf("MySQL Contract Query の raw result 列を取得できません: %w", err)
	}

	rawRows := make([][]any, 0)
	for rows.Next() {
		values := make([]any, len(columns))
		destinations := make([]any, len(columns))
		for i := range values {
			destinations[i] = &values[i]
		}
		if err := rows.Scan(destinations...); err != nil {
			return sqlquery.RawExecution{}, fmt.Errorf("MySQL Contract Query の raw result row を読み込めません: %w", err)
		}
		for i, value := range values {
			values[i] = normalizeRawValue(value)
		}
		rawRows = append(rawRows, values)
	}
	if err := rows.Err(); err != nil {
		return sqlquery.RawExecution{}, fmt.Errorf("MySQL Contract Query の raw result 取得中に error が発生しました: %w", err)
	}

	return sqlquery.RawExecution{
		Result: queryresult.RawResult{
			Columns: append([]string(nil), columns...),
			Rows:    rawRows,
		},
		Payload: Result{ParameterNames: append([]string(nil), bound.ParameterNames...)},
	}, nil
}

// normalizeRawValue turns the driver's []byte shape into the text the semantic
// boundary reads.
//
// Measured on 8.4.11 with go-sql-driver/mysql v1.9.3: every non-integer column
// arrives as []uint8 — DECIMAL(12,3) as "2.500" (the declared scale is
// preserved, unlike SQLite's TEXT, which keeps the digits but no scale),
// VARCHAR/TEXT as their text, DATE as "2026-04-01", DATETIME(6) as
// "2026-04-01 12:34:56.789000", JSON as its normalized text — while BIGINT and
// TINYINT(1) arrive as int64 and a NULL as nil. MySQL hands these over as byte
// slices even though they are text; passing them on as []byte would make the
// same answer read differently here than on the other providers, so the Runner
// hands the boundary the text the driver meant. The TEI storage vocabulary
// carries no binary type, so no column of a declared database needs a byte
// sequence preserved as bytes.
func normalizeRawValue(value any) any {
	bytes, ok := value.([]byte)
	if !ok {
		return value
	}
	return string(bytes)
}

// Result is the MySQL-specific execution evidence: the named parameters the
// binding supplied, in the order their positional slots were filled.
// ParameterNames carries no runtime value.
type Result struct {
	ParameterNames []string `json:"parameterNames,omitempty"`
}
