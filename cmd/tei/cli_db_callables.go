package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/database/providers/postgres"
	"tei/internal/environment"
	"tei/internal/operations"
	"tei/internal/workspace"
)

// DBCallablesSchemaVersion identifies the read-only catalog answer
// `tei db-callables` writes.
const DBCallablesSchemaVersion = "tei.cli.db-callables/v0"

// dbCallableAsset is one existing database routine the catalog holds. It is a
// discovery entry, not an accepted realization: reusing it still needs an
// explicit declaration with inputs and result mapping.
type dbCallableAsset struct {
	Schema         string                              `json:"schema"`
	Name           string                              `json:"name"`
	Identity       string                              `json:"identity"`
	Kind           string                              `json:"kind"`
	Arguments      string                              `json:"arguments"`
	Result         string                              `json:"result"`
	Volatility     string                              `json:"volatility"`
	ReturnsRowset  bool                                `json:"returnsRowset"`
	InputSignature *operations.DBCatalogInputSignature `json:"inputSignature,omitempty"`
	OutputNames    []string                            `json:"outputNames,omitempty"`
	// Nil is unobserved; an empty array is an observed zero-column composite.
	CompositeResultColumns []string                    `json:"compositeResultColumns"`
	Parameters             []postgres.RoutineFieldMeta `json:"parameters"`
	CompositeResultFields  []postgres.RoutineFieldMeta `json:"compositeResultFields"`
	// A physical return type is not a row-shape or semantic match.
	// Procedures expose their parameter modes, not a function return type.
	ReturnTypeSchema  string                       `json:"returnTypeSchema,omitempty"`
	ReturnTypeName    string                       `json:"returnTypeName,omitempty"`
	ReturnTypeDetails *postgres.RoutineTypeDetails `json:"returnTypeDetails,omitempty"`
	// DeclarableForm is the realization form a declaration would use. A
	// procedure is declarable as the stored-procedure form, which this binary
	// reports as declared and does not execute.
	DeclarableForm string `json:"declarableForm"`
	ReuseNote      string `json:"reuseNote,omitempty"`
}

type dbCallablesSurface struct {
	SchemaVersion string                       `json:"schemaVersion"`
	Effect        string                       `json:"effect"`
	Provider      environment.DatabaseProvider `json:"provider"`
	SchemaFilter  string                       `json:"schemaFilter,omitempty"`
	Assets        []dbCallableAsset            `json:"assets"`
	Counts        dbCallablesCounts            `json:"counts"`
	// DeclarationChecks reports how the declared callable realizations compare
	// with these catalog facts. It is present only when -check-declarations is
	// given together with -workspace.
	DeclarationChecks []operations.DBCatalogDeclarationCheck `json:"declarationChecks,omitempty"`
	AuthorityLimits   []string                               `json:"authorityLimits"`
}

type dbCallablesCounts struct {
	Functions      int `json:"functions"`
	Procedures     int `json:"procedures"`
	RowsetRoutines int `json:"rowsetRoutines"`
}

// runDBCallablesCommand lists the functions and procedures a real PostgreSQL
// database currently holds, read-only and without executing any of them.
//
// It is discovery support for reusing existing database assets: the listing
// carries each routine's argument text, result text, volatility and whether it
// returns a rowset. It does not decide that an object matches a Contract Query;
// that stays with the explicit realization declaration and its mapping.
func runDBCallablesCommand(schemaFilter, workspacePath string, checkDeclarations bool, outPath string) error {
	if checkDeclarations && workspacePath == "" {
		return fmt.Errorf("db-callables -check-declarations requires -workspace: checks run against the Workspace's own declarations")
	}
	dsn := os.Getenv("TEI_DB_CALL_PG_DSN")
	if dsn == "" {
		return fmt.Errorf("TEI_DB_CALL_PG_DSN must be set outside the Workspace")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return fmt.Errorf("PostgreSQL connection initialization failed")
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("PostgreSQL connection failed")
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return fmt.Errorf("cannot begin a read-only PostgreSQL transaction")
	}
	defer tx.Rollback()

	meta, err := postgres.ReadRoutines(ctx, tx, schemaFilter)
	if err != nil {
		return fmt.Errorf("cannot read the read-only routine catalog")
	}
	assets := make([]dbCallableAsset, 0, len(meta))
	routines := make([]operations.DBCatalogRoutine, 0, len(meta))
	for _, row := range meta {
		signature := &operations.DBCatalogInputSignature{Names: row.InputNames, RequiredCount: row.RequiredCount, Variadic: row.Variadic}
		asset := newDBCallableAsset(row.Schema, row.Name, row.Kind, row.Arguments, row.Result, row.Volatility, row.ReturnsRowset)
		asset.InputSignature = signature
		asset.OutputNames = row.OutputNames
		asset.CompositeResultColumns = row.CompositeResultColumns
		asset.Parameters = row.Parameters
		asset.CompositeResultFields = row.CompositeResultFields
		asset.ReturnTypeSchema = row.ReturnTypeSchema
		asset.ReturnTypeName = row.ReturnTypeName
		asset.ReturnTypeDetails = row.ReturnTypeDetails
		assets = append(assets, asset)
		routines = append(routines, operations.DBCatalogRoutine{
			Schema:                 row.Schema,
			Name:                   row.Name,
			Kind:                   callableKindName(row.Kind),
			Arguments:              row.Arguments,
			Result:                 row.Result,
			Volatility:             volatilityName(row.Volatility),
			ReturnsRowset:          row.ReturnsRowset,
			InputSignature:         signature,
			OutputNames:            row.OutputNames,
			CompositeResultColumns: row.CompositeResultColumns,
		})
	}

	// The caller asked for a read-only answer. The closing Rollback is explicit
	// in the defer above; a read-only transaction with no writes has nothing to
	// commit.
	_ = tx.Rollback()

	var declarationChecks []operations.DBCatalogDeclarationCheck
	if checkDeclarations {
		loaded, err := workspace.Load(workspacePath)
		if err != nil {
			return err
		}
		if schemaFilter == "" {
			declarationChecks = operations.CheckCallableDeclarations(loaded.World, routines, environment.ProviderPostgres)
		} else {
			declarationChecks = operations.CheckCallableDeclarationsInSchema(loaded.World, routines, environment.ProviderPostgres, schemaFilter)
		}
	}
	surface := dbCallablesSurface{
		SchemaVersion:     DBCallablesSchemaVersion,
		Effect:            "read-only",
		Provider:          environment.ProviderPostgres,
		SchemaFilter:      schemaFilter,
		Assets:            assets,
		DeclarationChecks: declarationChecks,
		AuthorityLimits: []string{
			"listing-a-catalog-object-is-not-accepting-its-body-semantics",
			"a-routine-with-matching-arguments-and-result-is-not-yet-a-realization; the explicit mapping is the reuse decision",
			"procedure-routines-are-listed-as-declarable-but-this-binary-does-not-execute-the-stored-procedure-form",
			"the-answer-is-an-observation-of-this-database-version-and-role-not-of-other-environments",
			"declaration-checks-compare-catalog-facts-with-the-declared-names-and-parameter-names; they are not a body, type or semantics match",
			"structured-input-signatures-check-required-input-coverage-not-type-resolution-or-variadic-invocation",
			"structured-output-names-describe-catalog-out-inout-and-table-parameters-not-contract-type-compatibility",
			"composite-result-columns-observe-direct-named-composite-rowsets-not-dynamic-records-or-contract-type-compatibility",
			"physical-routine-field-types-are-catalog-identities-not-semantic-type-matches-or-overload-bindings; attribute-type-modifiers-are-not-inferred-for-parameters",
			"function-return-type-is-a-catalog-identity-not-a-complete-row-shape; procedure-outputs-are-parameters",
			"direct-domain-base-and-typelem-links-are-not-recursive-type-resolution-or-value-compatibility",
			"a-schema-filter-limits-observation-not-name-resolution; excluded-schemas-are-not-proven-absent",
			"a-current-check-does-not-prove-the-Contract-Query-semantics-or-the-object-revision; execution still goes through db-call/db-measure with their own limits",
		},
	}
	for _, asset := range assets {
		if asset.Kind == "procedure" {
			surface.Counts.Procedures++
		} else {
			surface.Counts.Functions++
		}
		if asset.ReturnsRowset {
			surface.Counts.RowsetRoutines++
		}
	}
	if outPath == "" {
		writeJSON(surface)
		return nil
	}
	encoded, err := json.MarshalIndent(surface, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(outPath, append(encoded, byte(10)), 0o644)
}

// callableKindName maps the pg_proc.prokind code to the word the declaration
// check uses, keeping the same vocabulary as the discovery asset.
func callableKindName(prokind string) string {
	if prokind == "p" {
		return "procedure"
	}
	return "function"
}

// newDBCallableAsset turns one catalog row into the typed discovery entry. The
// row values come from the database catalog; argument and result text is
// carried as written, not parsed into an inferred signature.
func newDBCallableAsset(schema, name, kind, arguments, result, volatility string, returnsSet bool) dbCallableAsset {
	asset := dbCallableAsset{
		Schema:     schema,
		Name:       name,
		Identity:   schema + "." + name,
		Kind:       "function",
		Arguments:  arguments,
		Result:     result,
		Volatility: volatilityName(volatility),
		ReturnsRowset: returnsSet ||
			strings.HasPrefix(strings.ToUpper(strings.TrimSpace(result)), "TABLE(") ||
			strings.HasPrefix(strings.ToUpper(strings.TrimSpace(result)), "SETOF"),
		DeclarableForm: "database-function",
	}
	if kind == "p" {
		asset.Kind = "procedure"
		asset.DeclarableForm = "stored-procedure"
		asset.ReuseNote = "a PostgreSQL procedure invoked with CALL does not return a rowset; this binary reports the stored-procedure form as declared and does not execute it"
	}
	return asset
}

// volatilityName maps the pg_proc volatility code to the word the catalog
// documentation uses. An unknown code is kept as written so a reader sees that
// it was not interpreted.
func volatilityName(code string) string {
	switch code {
	case "i":
		return "immutable"
	case "s":
		return "stable"
	case "v":
		return "volatile"
	default:
		return code
	}
}
