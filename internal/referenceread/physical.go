package referenceread

import (
	"context"
	"database/sql"

	"tei/internal/core"
	postgresquery "tei/internal/driver/queryruntime/postgres"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/query"
	"tei/internal/realization"
)

// PhysicalColumns passes the declared SQL through unchanged and notes the type
// the database itself reports for each result column. The declared storage says
// varchar for character(n) and uuid, whose equality is not that of their text.
type PhysicalColumns struct {
	DB    postgresquery.Queryer
	Types map[string]string
}

func (q PhysicalColumns) QueryContext(ctx context.Context, source string, args ...any) (*sql.Rows, error) {
	rows, err := q.DB.QueryContext(ctx, source, args...)
	if err != nil {
		return nil, err
	}
	types, err := rows.ColumnTypes()
	if err != nil {
		rows.Close()
		return nil, err
	}
	for _, column := range types {
		q.Types[column.Name()] = column.DatabaseTypeName()
	}
	return rows, nil
}

// attributes maps the noted columns through the result mapping of the one
// realization the binding executes; another provider's or form's is not read.
func (q PhysicalColumns) Attributes(world ir.World, binding realization.ContractQueryExecutorBinding, provider environment.DatabaseProvider) map[core.CanonicalID]string {
	physical := map[core.CanonicalID]string{}
	note := func(columns []query.ResultColumnMapping) {
		for _, column := range columns {
			physical[column.Attribute] = q.Types[column.Column]
		}
	}
	form := binding.EffectiveForm()
	if form == realization.DBExecutionFormNativeSQL {
		for _, declared := range world.ContractQuerySQLRealizations {
			if declared.Target == binding.Target && declared.Provider == provider {
				note(declared.ResultColumns)
			}
		}
		return physical
	}
	for _, declared := range world.ContractQueryCallableRealizations {
		if declared.Target == binding.Target && declared.Provider == provider && declared.Form == form {
			note(declared.ResultColumns)
		}
	}
	return physical
}
