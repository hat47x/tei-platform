package sqlitequery

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	sqliteprovider "tei/internal/database/providers/sqlite"
	"tei/internal/driver/queryresult"
	sqlquery "tei/internal/driver/queryruntime/sql"
)

// Runner executes the native SQL of a resolved Contract Query realization
// against a SQLite connection.
//
// Run-time responsibilities are split the same way they are for PostgreSQL: the
// SQL realization supplies the query text and the mapping from Contract inputs
// to physical parameter names, and this Runner only binds those values and reads
// the rows it gets back. It infers no table, column, or business meaning of its
// own.
type Runner struct {
	DB Queryer
}

var _ sqlquery.Runner = Runner{}

// ExecuteSQL binds the physical parameters and runs the native SQL.
//
// The refusals that can happen before any row is read come from the parameter
// binding: a `:name` with no value, a value whose `:name` the query does not
// carry, or a positional `?` mixed with named parameters. Each of those is a
// disagreement about which query is being called, and SQLite would otherwise
// report it in its own words or bind the wrong value. Zero rows are a normal
// answer, not a failure.
func (r Runner) ExecuteSQL(
	ctx context.Context,
	source string,
	parameters map[string]any,
) (sqlquery.RawExecution, error) {
	if r.DB == nil {
		return sqlquery.RawExecution{}, fmt.Errorf("SQLite Contract Query Runner に Database 接続が指定されていません")
	}
	if strings.TrimSpace(source) == "" {
		return sqlquery.RawExecution{}, fmt.Errorf("SQLite Contract Query Runner へ渡す native SQL が空です")
	}

	bound, err := sqliteprovider.BindNamedParameters(source, parameters)
	if err != nil {
		return sqlquery.RawExecution{}, fmt.Errorf("SQLite Contract Query の physical parameter を束縛できません: %w", err)
	}
	args := make([]any, 0, len(bound.Args))
	for i, name := range bound.ParameterNames {
		args = append(args, sql.Named(name, bound.Args[i]))
	}

	rows, err := r.DB.QueryContext(ctx, bound.SQL, args...)
	if err != nil {
		return sqlquery.RawExecution{}, fmt.Errorf("SQLite Contract Query の native SQL を実行できません: %w", err)
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return sqlquery.RawExecution{}, fmt.Errorf("SQLite Contract Query の raw result 列を取得できません: %w", err)
	}

	rawRows := make([][]any, 0)
	for rows.Next() {
		values := make([]any, len(columns))
		destinations := make([]any, len(columns))
		for i := range values {
			destinations[i] = &values[i]
		}
		if err := rows.Scan(destinations...); err != nil {
			return sqlquery.RawExecution{}, fmt.Errorf("SQLite Contract Query の raw result row を読み込めません: %w", err)
		}
		for i, value := range values {
			values[i] = stabilizeRawValue(value)
		}
		rawRows = append(rawRows, values)
	}
	if err := rows.Err(); err != nil {
		return sqlquery.RawExecution{}, fmt.Errorf("SQLite Contract Query の raw result 取得中に error が発生しました: %w", err)
	}

	return sqlquery.RawExecution{
		Result: queryresult.RawResult{
			Columns: append([]string(nil), columns...),
			Rows:    rawRows,
		},
		Payload: Result{ParameterNames: append([]string(nil), bound.ParameterNames...)},
	}, nil
}
