package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"tei/internal/database/providers/postgres"
)

// TestDBCallablesListsExistingRoutinesOnRealPostgres is the real-database
// acceptance of the discovery entry: a schema with one function and one
// procedure is listed read-only with the catalog's argument and result text,
// the rowset flag, the volatility and the declarable form. The expected values
// are written from the fixture, not from the command's output.
func TestDBCallablesListsExistingRoutinesOnRealPostgres(t *testing.T) {
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the db-callables real PostgreSQL run was not run")
	}
	confirm := os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED")
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("cannot parse the PostgreSQL DSN")
	}
	databaseName := strings.TrimPrefix(parsed.Path, "/")
	if confirm == "" || confirm != databaseName {
		t.Fatalf("refusing to create a schema without disposable database confirmation: DSN database %q, confirmation %q", databaseName, confirm)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	defer db.Close()
	ctx := context.Background()

	const schema = "tei_callables_slice"
	for _, statement := range []string{
		"DROP SCHEMA IF EXISTS " + schema + " CASCADE",
		"CREATE SCHEMA " + schema,
		"CREATE FUNCTION " + schema + ".find_customer(p_customer_id bigint) RETURNS TABLE (customer_id bigint, name text) LANGUAGE sql STABLE AS $$ SELECT 42::bigint, 'Ada'::text $$",
		"CREATE PROCEDURE " + schema + ".maintain() LANGUAGE plpgsql AS $$ BEGIN NULL; END $$",
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("cannot prepare the db-callables fixture: %v", err)
		}
	}
	defer func() {
		if _, err := db.ExecContext(context.Background(), "DROP SCHEMA IF EXISTS "+schema+" CASCADE"); err != nil {
			t.Logf("could not drop the db-callables schema: %v", err)
		}
	}()

	previousDSN, hadDSN := os.LookupEnv("TEI_DB_CALL_PG_DSN")
	if err := os.Setenv("TEI_DB_CALL_PG_DSN", dsn); err != nil {
		t.Fatalf("cannot set the db-callables DSN for the test: %v", err)
	}
	defer func() {
		if hadDSN {
			_ = os.Setenv("TEI_DB_CALL_PG_DSN", previousDSN)
			return
		}
		_ = os.Unsetenv("TEI_DB_CALL_PG_DSN")
	}()

	outPath := filepath.Join(t.TempDir(), "callables.json")
	if err := runDBCallablesCommand(schema, "", false, outPath); err != nil {
		t.Fatalf("db-callables failed: %v", err)
	}
	encoded, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("the db-callables answer was not written: %v", err)
	}
	var surface struct {
		SchemaVersion   string            `json:"schemaVersion"`
		Effect          string            `json:"effect"`
		SchemaFilter    string            `json:"schemaFilter"`
		Assets          []dbCallableAsset `json:"assets"`
		Counts          dbCallablesCounts `json:"counts"`
		AuthorityLimits []string          `json:"authorityLimits"`
	}
	if err := json.Unmarshal(encoded, &surface); err != nil {
		t.Fatalf("the db-callables answer is not valid JSON: %v", err)
	}
	if surface.SchemaVersion != DBCallablesSchemaVersion || surface.Effect != "read-only" {
		t.Fatalf("the db-callables envelope changed: %#v", surface)
	}
	if surface.SchemaFilter != schema {
		t.Fatalf("the schema filter was not echoed: %#v", surface)
	}
	if len(surface.Assets) != 2 {
		t.Fatalf("assets = %d, want 2: %#v", len(surface.Assets), surface.Assets)
	}
	if surface.Counts.Functions != 1 || surface.Counts.Procedures != 1 || surface.Counts.RowsetRoutines != 1 {
		t.Fatalf("counts changed: %#v", surface.Counts)
	}
	byIdentity := map[string]dbCallableAsset{}
	for _, asset := range surface.Assets {
		byIdentity[asset.Identity] = asset
	}
	function, ok := byIdentity[schema+".find_customer"]
	if !ok {
		t.Fatalf("the seeded function is not listed: %#v", surface.Assets)
	}
	if function.Kind != "function" || function.DeclarableForm != "database-function" {
		t.Fatalf("function kind/form changed: %#v", function)
	}
	if !function.ReturnsRowset || function.Volatility != "stable" {
		t.Fatalf("function rowset/volatility changed: %#v", function)
	}
	if !strings.Contains(function.Arguments, "p_customer_id bigint") || !strings.Contains(function.Result, "customer_id") {
		t.Fatalf("catalog text changed: %#v", function)
	}
	procedure, ok := byIdentity[schema+".maintain"]
	if !ok {
		t.Fatalf("the seeded procedure is not listed: %#v", surface.Assets)
	}
	if procedure.Kind != "procedure" || procedure.DeclarableForm != "stored-procedure" {
		t.Fatalf("procedure kind/form changed: %#v", procedure)
	}
	if !strings.Contains(procedure.ReuseNote, "does not return a rowset") {
		t.Fatalf("the procedure reuse note changed: %#v", procedure)
	}
	if len(surface.AuthorityLimits) == 0 {
		t.Fatalf("the answer states no authority limits")
	}
	baseType := &postgres.RoutineTypeDetails{Kind: "b"}
	recordType := &postgres.RoutineTypeDetails{Kind: "p"}
	compositeType := &postgres.RoutineTypeDetails{Kind: "c"}
	textElementType := &postgres.RoutineTypeDetails{Kind: "b", ElementType: &postgres.RoutineTypeRef{Schema: "pg_catalog", Name: "text"}}
	integerElementType := &postgres.RoutineTypeDetails{Kind: "b", ElementType: &postgres.RoutineTypeRef{Schema: "pg_catalog", Name: "int8"}}
	numericModifier, noModifier := (12<<16)+3+4, -1
	domainNotNull := false
	domainType := &postgres.RoutineTypeDetails{
		Kind:               "d",
		DomainBase:         &postgres.RoutineTypeRef{Schema: "pg_catalog", Name: "numeric"},
		DomainTypeModifier: &numericModifier,
		DomainNotNull:      &domainNotNull,
	}
	requiredNotNull := true
	requiredDomainType := &postgres.RoutineTypeDetails{
		Kind:               "d",
		DomainBase:         &postgres.RoutineTypeRef{Schema: "pg_catalog", Name: "int8"},
		DomainTypeModifier: &noModifier,
		DomainNotNull:      &requiredNotNull,
	}
	if want := []postgres.RoutineFieldMeta{
		{Name: "p_customer_id", Mode: "i", TypeSchema: "pg_catalog", TypeName: "int8", TypeDetails: baseType},
		{Name: "customer_id", Mode: "t", TypeSchema: "pg_catalog", TypeName: "int8", TypeDetails: baseType},
		{Name: "name", Mode: "t", TypeSchema: "pg_catalog", TypeName: "text", TypeDetails: baseType},
	}; !reflect.DeepEqual(function.Parameters, want) {
		t.Fatalf("TABLE parameter facts = %#v, want %#v", function.Parameters, want)
	}
	if function.ReturnTypeSchema != "pg_catalog" || function.ReturnTypeName != "record" || function.CompositeResultFields != nil || !reflect.DeepEqual(function.ReturnTypeDetails, recordType) {
		t.Fatalf("TABLE return identity/shape changed: %#v", function)
	}
	if procedure.ReturnTypeSchema != "" || procedure.ReturnTypeName != "" || procedure.ReturnTypeDetails != nil {
		t.Fatalf("a procedure was given a function return type: %#v", procedure)
	}
	if procedure.Parameters == nil || len(procedure.Parameters) != 0 || procedure.CompositeResultFields != nil {
		t.Fatalf("zero parameters or unknown composite shape changed: %#v", procedure)
	}

	// Direct catalog identities must survive quoted names, domains, arrays,
	// the zero-based oidvector fallback, and INOUT's two name projections.
	// These bodies deliberately fail if discovery tries to execute them.
	for _, statement := range []string{
		"CREATE DOMAIN " + schema + `."Amount" AS numeric(12,3)`,
		"CREATE DOMAIN " + schema + `."RequiredAmount" AS bigint NOT NULL`,
		"CREATE TYPE " + schema + `.typed_row AS (amount numeric(12,3), discarded text, labels text[], "Display Name" ` + schema + `."Amount")`,
		"ALTER TYPE " + schema + ".typed_row DROP ATTRIBUTE discarded",
		"CREATE FUNCTION " + schema + ".typed_composite(bigint) RETURNS SETOF " + schema + ".typed_row LANGUAGE plpgsql STABLE AS $$ BEGIN RAISE EXCEPTION 'catalog must not execute'; END $$",
		"CREATE FUNCTION " + schema + `.typed_inout(p_id bigint, INOUT p_amount ` + schema + `."Amount", OUT labels text[]) RETURNS SETOF record LANGUAGE plpgsql STABLE AS $$ BEGIN RAISE EXCEPTION 'catalog must not execute'; END $$`,
		"CREATE FUNCTION " + schema + ".typed_variadic(VARIADIC p_values bigint[]) RETURNS SETOF bigint LANGUAGE plpgsql STABLE AS $$ BEGIN RAISE EXCEPTION 'catalog must not execute'; END $$",
		"CREATE FUNCTION " + schema + `.typed_scalar() RETURNS ` + schema + `."Amount" LANGUAGE plpgsql STABLE AS $$ BEGIN RAISE EXCEPTION 'catalog must not execute'; END $$`,
		"CREATE FUNCTION " + schema + `.typed_required_scalar() RETURNS ` + schema + `."RequiredAmount" LANGUAGE plpgsql STABLE AS $$ BEGIN RAISE EXCEPTION 'catalog must not execute'; END $$`,
		"CREATE PROCEDURE " + schema + `.typed_procedure(IN p_id bigint, INOUT p_amount ` + schema + `."Amount", OUT labels text[]) LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'catalog must not execute'; END $$`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	if err := runDBCallablesCommand(schema, "", false, outPath); err != nil {
		t.Fatal(err)
	}
	encoded, err = os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(encoded, &surface); err != nil {
		t.Fatal(err)
	}
	byIdentity = map[string]dbCallableAsset{}
	for _, asset := range surface.Assets {
		byIdentity[asset.Identity] = asset
	}
	for _, tc := range []struct {
		name         string
		parameters   []postgres.RoutineFieldMeta
		composite    []postgres.RoutineFieldMeta
		inputs       []string
		outputs      []string
		variadic     bool
		returnSchema string
		returnName   string
		returnDetail *postgres.RoutineTypeDetails
	}{
		{
			name:       "typed_composite",
			parameters: []postgres.RoutineFieldMeta{{Name: "", Mode: "i", TypeSchema: "pg_catalog", TypeName: "int8", TypeDetails: baseType}},
			composite: []postgres.RoutineFieldMeta{
				{Name: "amount", TypeSchema: "pg_catalog", TypeName: "numeric", TypeModifier: &numericModifier, TypeDetails: baseType},
				{Name: "labels", TypeSchema: "pg_catalog", TypeName: "_text", TypeModifier: &noModifier, TypeDetails: textElementType},
				{Name: "Display Name", TypeSchema: schema, TypeName: "Amount", TypeModifier: &noModifier, TypeDetails: domainType},
			},
			inputs:       []string{""},
			returnSchema: schema,
			returnName:   "typed_row",
			returnDetail: compositeType,
		},
		{
			name: "typed_inout",
			parameters: []postgres.RoutineFieldMeta{
				{Name: "p_id", Mode: "i", TypeSchema: "pg_catalog", TypeName: "int8", TypeDetails: baseType},
				{Name: "p_amount", Mode: "b", TypeSchema: schema, TypeName: "Amount", TypeDetails: domainType},
				{Name: "labels", Mode: "o", TypeSchema: "pg_catalog", TypeName: "_text", TypeDetails: textElementType},
			},
			inputs:       []string{"p_id", "p_amount"},
			outputs:      []string{"p_amount", "labels"},
			returnSchema: "pg_catalog",
			returnName:   "record",
			returnDetail: recordType,
		},
		{
			name:         "typed_variadic",
			parameters:   []postgres.RoutineFieldMeta{{Name: "p_values", Mode: "v", TypeSchema: "pg_catalog", TypeName: "_int8", TypeDetails: integerElementType}},
			inputs:       []string{"p_values"},
			variadic:     true,
			returnSchema: "pg_catalog",
			returnName:   "int8",
			returnDetail: baseType,
		},
		{
			name:         "typed_scalar",
			parameters:   []postgres.RoutineFieldMeta{},
			returnSchema: schema,
			returnName:   "Amount",
			returnDetail: domainType,
		},
		{
			name:         "typed_required_scalar",
			parameters:   []postgres.RoutineFieldMeta{},
			returnSchema: schema,
			returnName:   "RequiredAmount",
			returnDetail: requiredDomainType,
		},
		{
			name: "typed_procedure",
			parameters: []postgres.RoutineFieldMeta{
				{Name: "p_id", Mode: "i", TypeSchema: "pg_catalog", TypeName: "int8", TypeDetails: baseType},
				{Name: "p_amount", Mode: "b", TypeSchema: schema, TypeName: "Amount", TypeDetails: domainType},
				{Name: "labels", Mode: "o", TypeSchema: "pg_catalog", TypeName: "_text", TypeDetails: textElementType},
			},
			inputs:  []string{"p_id", "p_amount"},
			outputs: []string{"p_amount", "labels"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := byIdentity[schema+"."+tc.name]
			if !ok || !reflect.DeepEqual(got.Parameters, tc.parameters) || !reflect.DeepEqual(got.CompositeResultFields, tc.composite) {
				t.Fatalf("physical fields = %#v, want parameters %#v, composite %#v", got, tc.parameters, tc.composite)
			}
			if !reflect.DeepEqual(got.ReturnTypeDetails, tc.returnDetail) {
				t.Fatalf("return type details = %#v, want %#v", got.ReturnTypeDetails, tc.returnDetail)
			}
			if got.ReturnTypeSchema != tc.returnSchema || got.ReturnTypeName != tc.returnName {
				t.Fatalf("return identity = %q.%q, want %q.%q", got.ReturnTypeSchema, got.ReturnTypeName, tc.returnSchema, tc.returnName)
			}
			if (tc.name == "typed_scalar" || tc.name == "typed_required_scalar") && got.ReturnsRowset {
				t.Fatal("a scalar return type was treated as a rowset")
			}
			if tc.name == "typed_procedure" && (got.Kind != "procedure" || got.DeclarableForm != "stored-procedure" || got.ReturnsRowset) {
				t.Fatalf("typed procedure was treated as a function: %#v", got)
			}
			if got.InputSignature == nil || !slices.Equal(got.InputSignature.Names, tc.inputs) ||
				!slices.Equal(got.OutputNames, tc.outputs) || got.InputSignature.Variadic != tc.variadic {
				t.Fatalf("existing name projections changed: %#v", got)
			}
			var names []string
			for _, field := range tc.composite {
				names = append(names, field.Name)
			}
			if !slices.Equal(got.CompositeResultColumns, names) || (got.CompositeResultColumns == nil) != (names == nil) {
				t.Fatalf("composite name projection changed: %#v", got)
			}
		})
	}
}
