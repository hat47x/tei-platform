package postgres

import (
	"context"
	"encoding/json"
	"fmt"
)

// RoutineMeta is a physical catalog observation, not a realization or a
// resolved invocation. Input and output names preserve physical order.
// Empty names are unnamed parameters; absent output names do not prove an
// empty result shape. CompositeResultColumns describes a direct named
// composite rowset; nil means that shape was not observed, a non-nil empty
// slice means the composite has no live user attributes.
type RoutineMeta struct {
	Schema                 string
	Name                   string
	Kind                   string
	Arguments              string
	Result                 string
	Volatility             string
	ReturnsRowset          bool
	InputNames             []string
	RequiredCount          int
	Variadic               bool
	OutputNames            []string
	CompositeResultColumns []string
}

// ReadRoutines observes functions and procedures using the same Queryer as other
// PostgreSQL catalog reads. The caller owns the connection and transaction.
// No routine body is invoked, and no search_path or overload is resolved.
func ReadRoutines(ctx context.Context, db Queryer, schemaFilter string) ([]RoutineMeta, error) {
	query := `SELECT n.nspname, p.proname, p.prokind,
    COALESCE(pg_catalog.pg_get_function_identity_arguments(p.oid), ''),
    COALESCE(pg_catalog.pg_get_function_result(p.oid), ''),
    p.provolatile, p.proretset,
    pg_catalog.array_to_json(ARRAY(
        SELECT COALESCE(p.proargnames[arg.pos], '')
        FROM pg_catalog.generate_series(1, COALESCE(pg_catalog.array_length(p.proallargtypes, 1), p.pronargs::integer)) AS arg(pos)
        WHERE COALESCE(p.proargmodes[arg.pos], 'i'::pg_catalog."char") IN ('i', 'b', 'v')
        ORDER BY arg.pos
    ))::text, p.pronargs::integer, p.pronargdefaults::integer, p.provariadic <> 0,
    pg_catalog.array_to_json(ARRAY(
        SELECT COALESCE(p.proargnames[arg.pos], '')
        FROM pg_catalog.generate_series(1, COALESCE(pg_catalog.array_length(p.proallargtypes, 1), 0)) AS arg(pos)
        WHERE p.proargmodes[arg.pos] IN ('o', 'b', 't')
        ORDER BY arg.pos
    ))::text,
    CASE WHEN p.prokind = 'f' AND p.proretset AND rt.typtype = 'c' AND rt.typrelid <> 0
        THEN pg_catalog.array_to_json(ARRAY(
            SELECT a.attname::text
            FROM pg_catalog.pg_attribute a
            WHERE a.attrelid = rt.typrelid AND a.attnum > 0 AND NOT a.attisdropped
            ORDER BY a.attnum
        ))::text
        ELSE 'null'
    END
FROM pg_catalog.pg_proc p
JOIN pg_catalog.pg_namespace n ON n.oid = p.pronamespace
JOIN pg_catalog.pg_type rt ON rt.oid = p.prorettype
WHERE n.nspname NOT IN ('pg_catalog', 'information_schema')
  AND p.prokind IN ('f', 'p')`
	args := []any{}
	if schemaFilter != "" {
		query += " AND n.nspname = $1"
		args = append(args, schemaFilter)
	}
	query += " ORDER BY n.nspname, p.proname, p.oid"
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RoutineMeta
	for rows.Next() {
		var row RoutineMeta
		var inputsJSON, outputsJSON, compositeJSON string
		var inputCount, defaultCount int
		if err := rows.Scan(&row.Schema, &row.Name, &row.Kind, &row.Arguments, &row.Result, &row.Volatility, &row.ReturnsRowset, &inputsJSON, &inputCount, &defaultCount, &row.Variadic, &outputsJSON, &compositeJSON); err != nil {
			return nil, err
		}
		row.RequiredCount = inputCount - defaultCount
		if err := json.Unmarshal([]byte(inputsJSON), &row.InputNames); err != nil || len(row.InputNames) != inputCount || row.RequiredCount < 0 || row.RequiredCount > inputCount {
			return nil, fmt.Errorf("cannot read structured routine input signature")
		}
		if err := json.Unmarshal([]byte(outputsJSON), &row.OutputNames); err != nil {
			return nil, fmt.Errorf("cannot read structured routine output names")
		}
		if err := json.Unmarshal([]byte(compositeJSON), &row.CompositeResultColumns); err != nil {
			return nil, fmt.Errorf("cannot read structured composite result columns")
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
