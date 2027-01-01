package postgres

import (
	"context"
	"encoding/json"
	"fmt"
)

// RoutineTypeRef is a physical PostgreSQL catalog identity, not a TEI type.
type RoutineTypeRef struct {
	Schema string `json:"schema"`
	Name   string `json:"name"`
}

// RoutineTypeDetails records only direct pg_type facts. ElementType is the
// catalog's typelem link, not proof that a type is an ordinary SQL array.
// Domain properties belong to the named domain, not the argument or column.
// Neither a base link nor an element link is a recursive type resolution.
type RoutineTypeDetails struct {
	Kind               string          `json:"kind"`
	DomainBase         *RoutineTypeRef `json:"domainBase,omitempty"`
	DomainTypeModifier *int            `json:"domainTypeModifier,omitempty"`
	DomainNotNull      *bool           `json:"domainNotNull,omitempty"`
	ElementType        *RoutineTypeRef `json:"elementType,omitempty"`
}

// RoutineFieldMeta describes a physical parameter or a composite attribute.
// Mode is PostgreSQL's argument mode (i, o, b, v, t); composite attributes
// have no mode. The type identity is the catalog namespace/name, not a
// semantic type or an overload binding. TypeModifier is the raw atttypmod
// for a composite attribute (-1 means no modifier); routine parameters do
// not expose that attribute-level fact and leave it absent.
type RoutineFieldMeta struct {
	Name         string              `json:"name"`
	Mode         string              `json:"mode,omitempty"`
	TypeSchema   string              `json:"typeSchema"`
	TypeName     string              `json:"typeName"`
	TypeModifier *int                `json:"typeModifier,omitempty"`
	TypeDetails  *RoutineTypeDetails `json:"typeDetails"`
}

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
	Parameters             []RoutineFieldMeta
	CompositeResultFields  []RoutineFieldMeta
	// A function's prorettype identity is not necessarily its row shape.
	// Procedures leave these empty; their OUT/INOUT parameters are separate.
	ReturnTypeSchema  string
	ReturnTypeName    string
	ReturnTypeDetails *RoutineTypeDetails
}

// ReadRoutines observes functions and procedures using the same Queryer as other
// PostgreSQL catalog reads. The caller owns the connection and transaction.
// No routine body is invoked, and no search_path or overload is resolved.
func ReadRoutines(ctx context.Context, db Queryer, schemaFilter string) ([]RoutineMeta, error) {
	query := `WITH type_facts AS NOT MATERIALIZED (
    SELECT t.oid, t.typtype, t.typrelid, tn.nspname, t.typname,
        pg_catalog.json_build_object(
            'kind', t.typtype::text,
            'domainBase', CASE WHEN t.typtype = 'd' THEN pg_catalog.json_build_object('schema', bn.nspname, 'name', bt.typname) END,
            'domainTypeModifier', CASE WHEN t.typtype = 'd' THEN t.typtypmod END,
            'domainNotNull', CASE WHEN t.typtype = 'd' THEN t.typnotnull END,
            'elementType', CASE WHEN t.typelem <> 0 THEN pg_catalog.json_build_object('schema', en.nspname, 'name', et.typname) END
        ) AS details
    FROM pg_catalog.pg_type t
    JOIN pg_catalog.pg_namespace tn ON tn.oid = t.typnamespace
    LEFT JOIN pg_catalog.pg_type bt ON bt.oid = t.typbasetype
    LEFT JOIN pg_catalog.pg_namespace bn ON bn.oid = bt.typnamespace
    LEFT JOIN pg_catalog.pg_type et ON et.oid = t.typelem
    LEFT JOIN pg_catalog.pg_namespace en ON en.oid = et.typnamespace
)
SELECT n.nspname, p.proname, p.prokind,
    COALESCE(pg_catalog.pg_get_function_identity_arguments(p.oid), ''),
    COALESCE(pg_catalog.pg_get_function_result(p.oid), ''),
    p.provolatile, p.proretset,
    CASE WHEN p.prokind = 'f' THEN rt.nspname::text ELSE '' END,
    CASE WHEN p.prokind = 'f' THEN rt.typname::text ELSE '' END,
    CASE WHEN p.prokind = 'f' THEN rt.details::text ELSE 'null' END,
    pg_catalog.array_to_json(ARRAY(
        SELECT pg_catalog.json_build_object(
            'name', COALESCE(p.proargnames[arg.pos], ''),
            'mode', COALESCE(p.proargmodes[arg.pos], 'i'::pg_catalog."char")::text,
            'typeSchema', pt.nspname,
            'typeName', pt.typname,
            'typeDetails', pt.details)
        FROM pg_catalog.generate_series(1, COALESCE(pg_catalog.array_length(p.proallargtypes, 1), p.pronargs::integer)) AS arg(pos)
        LEFT JOIN type_facts pt ON pt.oid = CASE WHEN p.proallargtypes IS NULL
            THEN p.proargtypes[arg.pos - 1] ELSE p.proallargtypes[arg.pos] END
        ORDER BY arg.pos
    ))::text, p.pronargs::integer, p.pronargdefaults::integer, p.provariadic <> 0,
    CASE WHEN p.prokind = 'f' AND p.proretset AND rt.typtype = 'c' AND rt.typrelid <> 0
        THEN pg_catalog.array_to_json(ARRAY(
            SELECT pg_catalog.json_build_object(
                'name', a.attname,
                'typeSchema', ct.nspname,
                'typeName', ct.typname,
                'typeModifier', a.atttypmod,
                'typeDetails', ct.details)
            FROM pg_catalog.pg_attribute a
            LEFT JOIN type_facts ct ON ct.oid = a.atttypid
            WHERE a.attrelid = rt.typrelid AND a.attnum > 0 AND NOT a.attisdropped
            ORDER BY a.attnum
        ))::text
        ELSE 'null'
    END
FROM pg_catalog.pg_proc p
JOIN pg_catalog.pg_namespace n ON n.oid = p.pronamespace
JOIN type_facts rt ON rt.oid = p.prorettype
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
		var returnDetailsJSON, parametersJSON, compositeJSON string
		var inputCount, defaultCount int
		if err := rows.Scan(&row.Schema, &row.Name, &row.Kind, &row.Arguments, &row.Result, &row.Volatility, &row.ReturnsRowset, &row.ReturnTypeSchema, &row.ReturnTypeName, &returnDetailsJSON, &parametersJSON, &inputCount, &defaultCount, &row.Variadic, &compositeJSON); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(returnDetailsJSON), &row.ReturnTypeDetails); err != nil {
			return nil, fmt.Errorf("cannot read physical function return type")
		}
		if row.Kind == "f" {
			if row.ReturnTypeSchema == "" || row.ReturnTypeName == "" || !validRoutineTypeDetails(row.ReturnTypeDetails) {
				return nil, fmt.Errorf("cannot read physical function return type")
			}
		} else if row.ReturnTypeDetails != nil {
			return nil, fmt.Errorf("unexpected function return type on procedure")
		}
		row.RequiredCount = inputCount - defaultCount
		if err := json.Unmarshal([]byte(parametersJSON), &row.Parameters); err != nil || row.Parameters == nil {
			return nil, fmt.Errorf("cannot read structured routine parameters")
		}
		// Derive the existing name-only projections from the same observation,
		// rather than reading parallel lists that could disagree in position.
		row.InputNames = make([]string, 0)
		row.OutputNames = make([]string, 0)
		for _, field := range row.Parameters {
			if field.TypeSchema == "" || field.TypeName == "" || field.TypeModifier != nil || !validRoutineTypeDetails(field.TypeDetails) {
				return nil, fmt.Errorf("cannot read physical routine parameter type")
			}
			switch field.Mode {
			case "i", "v":
				row.InputNames = append(row.InputNames, field.Name)
			case "o", "t":
				row.OutputNames = append(row.OutputNames, field.Name)
			case "b":
				row.InputNames = append(row.InputNames, field.Name)
				row.OutputNames = append(row.OutputNames, field.Name)
			default:
				return nil, fmt.Errorf("cannot read routine parameter mode")
			}
		}
		if len(row.InputNames) != inputCount || row.RequiredCount < 0 || row.RequiredCount > inputCount {
			return nil, fmt.Errorf("cannot read structured routine input signature")
		}
		if err := json.Unmarshal([]byte(compositeJSON), &row.CompositeResultFields); err != nil {
			return nil, fmt.Errorf("cannot read structured composite result fields")
		}
		if row.CompositeResultFields != nil {
			row.CompositeResultColumns = make([]string, 0, len(row.CompositeResultFields))
			for _, field := range row.CompositeResultFields {
				if field.Name == "" || field.Mode != "" || field.TypeSchema == "" || field.TypeName == "" || field.TypeModifier == nil || !validRoutineTypeDetails(field.TypeDetails) {
					return nil, fmt.Errorf("cannot read physical composite result field")
				}
				row.CompositeResultColumns = append(row.CompositeResultColumns, field.Name)
			}
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// validRoutineTypeDetails checks completeness of the catalog observation only.
// It deliberately does not decide whether the observed type is supported.
func validRoutineTypeDetails(details *RoutineTypeDetails) bool {
	if details == nil || details.Kind == "" {
		return false
	}
	if details.ElementType != nil && (details.ElementType.Schema == "" || details.ElementType.Name == "") {
		return false
	}
	if details.Kind == "d" {
		return details.DomainBase != nil && details.DomainBase.Schema != "" && details.DomainBase.Name != "" &&
			details.DomainTypeModifier != nil && details.DomainNotNull != nil
	}
	return details.DomainBase == nil && details.DomainTypeModifier == nil && details.DomainNotNull == nil
}
