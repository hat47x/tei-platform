package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/persistence"
	"tei/internal/driver"
	"tei/internal/driver/queryresult"
	postgresquery "tei/internal/driver/queryruntime/postgres"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/realization"
	"tei/internal/semantic"
)

// referenceKeyRead is one key correspondence the reference Pattern declares:
// the selection-side attribute whose value is given with -input, the
// relation's target attribute, and the Contract Query input that receives it.
type referenceKeyRead struct {
	SourceAttribute core.CanonicalID `json:"sourceAttribute"`
	TargetAttribute core.CanonicalID `json:"targetAttribute"`
	Input           core.LocalName   `json:"input"`
	// MatchedInRow is true when the returned row carries this key and it equals
	// the given value. False means the Query returned no row or left the
	// attribute out, so the read does not show that the row has this key.
	MatchedInRow bool `json:"matchedInRow"`
}

// referenceRead is the read-only runtime result of `tei view -environment` on a
// reference Pattern: the rows the Pattern's declared Contract Query returned for
// the selection values given with -input.
//
// It is the answer of the declared Contract Query under the declared result
// cardinality. It is not a call made from a screen selection, and it says
// nothing about the one-row guarantee of a generated program.
type referenceRead struct {
	Application core.CanonicalID `json:"application"`
	Pattern     core.CanonicalID `json:"pattern"`
	Environment core.CanonicalID `json:"environment"`
	Relation    core.CanonicalID `json:"relation"`
	Contract    core.CanonicalID `json:"contract"`
	Query       core.LocalName   `json:"query"`
	// Keys is the complete key mapping the Pattern declared. Nothing is added
	// from the target's primary or candidate keys.
	Keys []referenceKeyRead `json:"keys"`
	// KeyBasis names the persistence declaration that makes the target
	// attributes the key reaches unique: "primary-key", "unique-constraint" or
	// "unique-index". A read without one is refused before connecting.
	KeyBasis string `json:"keyBasis"`
	// ResultCardinality is the declared result cardinality the row count was
	// checked against: one is exactly one row, zero-or-one is none or one.
	ResultCardinality string           `json:"resultCardinality"`
	RowCount          int              `json:"rowCount"`
	Rows              []map[string]any `json:"rows"`
	Note              string           `json:"note"`
}

const referenceReadNote = "this answers the declared Contract Query for the given selection values; it is not a call made from a screen selection and does not establish the one-row guarantee of a generated program; application rules are not evaluated by this read"

// readReferenceRows runs one reference Pattern's Contract Query through the
// Environment binding, inside a server-enforced read-only transaction, with the
// key correspondence the Pattern's Relation declares.
//
// These are refused before the connection is opened: a Relation with no key, an -input that is missing or not a key, a
// Query whose result is many, key target attributes that no declared
// uniqueness covers, a key the Pattern's Contract Query binding leaves
// unbound, and an Environment that does not bind the datasource. The executor
// binding is resolved by the driver after connecting, and so is the database's
// own rejection of a mistyped decimal or date-time key.
//
// The result row count is checked by the existing driver against the Query's
// declared cardinality; a violation is returned as an error, never narrowed to
// the first row. The count does not show that the SQL used the key, so a key
// the row carries is compared with the given one and a difference is refused.
// viewReadFailureCode names a failed -environment read. A lookup that found no
// row, or more than its declared one, is a negative answer about the subject
// (exit 1); every other failure is a read that gave no answer (exit 2, #6961).
func viewReadFailureCode(err error) string {
	var violation driver.ContractQueryCardinalityError
	if !errors.As(err, &violation) {
		return "VIEW_EXECUTION_FAILED"
	}
	if violation.Rows == 0 {
		return "SUBJECT_NOT_FOUND"
	}
	return "SUBJECT_AMBIGUOUS"
}

func readReferenceRows(world ir.World, appID, patternID, envID core.CanonicalID, inputs map[string]string) (referenceRead, error) {
	resolver := driver.NewResolver(world)
	resolution, err := resolver.ResolvePattern(appID, patternID)
	if err != nil {
		return referenceRead{}, err
	}
	if resolution.Relation == nil {
		return referenceRead{}, fmt.Errorf("reference Pattern %s has no resolved Relation", patternID)
	}
	relation := resolution.Relation.Relation
	if len(relation.Keys) == 0 {
		return referenceRead{}, fmt.Errorf(
			"reference Pattern %s cannot resolve one row: Relation %s declares no key; an explicit, complete key mapping is required and is not completed from the target's primary or candidate keys",
			patternID, relation.ID,
		)
	}
	source := queryresult.MappedResult{Rows: [][]any{{}}}
	attributes := make([]string, 0, len(relation.Keys))
	for _, key := range relation.Keys {
		attributes = append(attributes, string(key.SourceAttribute))
	}
	for _, key := range relation.Keys {
		raw, ok := inputs[string(key.SourceAttribute)]
		if !ok || raw == "" {
			return referenceRead{}, fmt.Errorf("%w: the reference Pattern needs -input %s=<value>; its key attributes are %s", errViewEnvironmentInput, key.SourceAttribute, strings.Join(attributes, ", "))
		}
	}
	for name := range inputs {
		if !slices.Contains(attributes, name) {
			return referenceRead{}, fmt.Errorf("%w: -input %s is not a key attribute of the reference Pattern; its key attributes are %s", errViewEnvironmentInput, name, strings.Join(attributes, ", "))
		}
	}
	prepared0, err := resolver.ResolveReferenceContractQuery(appID, patternID)
	if err != nil {
		return referenceRead{}, err
	}
	// This entry reads one row. The set reference contract itself is unchanged.
	if prepared0.Query.ResultCardinality == database.QueryResultMany {
		return referenceRead{}, fmt.Errorf("reference Pattern %s: Query %s declares result many; tei view reads one row and requires one or zero-or-one (the set reference contract is unchanged)", patternID, prepared0.Invocation.Query)
	}
	keyBasis, err := referenceKeyBasis(world, prepared0.Database.ID, resolution.Relation.Target.ID, relation)
	if err != nil {
		return referenceRead{}, err
	}
	for _, key := range relation.Keys {
		// The value is typed by the storage of the target attribute it reaches:
		// numeric-looking text is converted only when that column declares int64.
		value, err := environmentHeaderInputValue(world, prepared0.Database.ID, resolution.Relation.Target.ID, key.TargetAttribute, inputs[string(key.SourceAttribute)])
		if err != nil {
			return referenceRead{}, fmt.Errorf("%w: cannot read -input %s: %v", errViewEnvironmentInput, key.SourceAttribute, err)
		}
		source.Columns = append(source.Columns, queryresult.Column{Raw: string(key.SourceAttribute), Attribute: key.SourceAttribute})
		source.Rows[0] = append(source.Rows[0], value)
	}
	// Rejects an unbound or mistyped key mapping before any connection is opened.
	prepared, err := resolver.PrepareReferenceContractQuery(appID, patternID, source, 0)
	if err != nil {
		return referenceRead{}, err
	}

	var selected *environment.Environment
	for i := range world.Environments {
		if world.Environments[i].ID == envID {
			if selected != nil {
				return referenceRead{}, fmt.Errorf("environment %s is declared more than once", envID)
			}
			selected = &world.Environments[i]
		}
	}
	if selected == nil {
		return referenceRead{}, environmentNotDeclared(world, envID)
	}
	var instanceID core.CanonicalID
	for _, binding := range selected.Bindings {
		if binding.Application == appID && binding.Alias == prepared.Resolution.Datasource.Alias {
			if instanceID != "" {
				return referenceRead{}, fmt.Errorf("database binding is ambiguous for %s", prepared.Resolution.Datasource.Alias)
			}
			instanceID = binding.Instance
		}
	}
	instance, ok := selected.InstanceByID(instanceID)
	if !ok || instance.Provider != environment.ProviderPostgres || instance.Definition != prepared.Resolution.Database.ID {
		return referenceRead{}, fmt.Errorf("the selected database is not an explicitly bound PostgreSQL instance")
	}

	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		return referenceRead{}, fmt.Errorf("TEI_VIEW_PG_DSN must be set outside the Workspace")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return referenceRead{}, fmt.Errorf("PostgreSQL connection initialization failed")
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		return referenceRead{}, fmt.Errorf("PostgreSQL connection failed")
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return referenceRead{}, fmt.Errorf("cannot begin a read-only PostgreSQL transaction")
	}
	defer tx.Rollback()

	// The executor is composed from the binding's own declared form, the same
	// way the header-detail read does it; no form is inferred.
	target := prepared.Resolution
	registry := driver.ContractQueryExecutorMap{}
	columns := physicalColumns{DB: tx, Types: map[string]string{}}
	var executed realization.ContractQueryExecutorBinding
	for _, binding := range world.ContractQueryExecutorBindings {
		if binding.Environment != envID || binding.Instance != instance.ID ||
			binding.Target.Database != target.Database.ID || binding.Target.Contract != target.Contract.ID || binding.Target.Query != target.Invocation.Query {
			continue
		}
		executor, err := composeContractQueryExecutor(world, binding, instance.Provider, postgresquery.Runner{DB: columns})
		if err != nil {
			return referenceRead{}, err
		}
		executed = binding
		registry[driver.ContractQueryExecutorRuntimeKey{Environment: binding.Environment, Instance: binding.Instance, Capability: binding.Executor}] = executor
	}
	execution, err := resolver.ExecuteReferenceContractQueryInEnvironment(ctx, envID, appID, patternID, source, 0, registry)
	if err != nil {
		var violation driver.ContractQueryCardinalityError
		if errors.As(err, &violation) {
			// Naming the contract and the count discloses no SQL or connection detail.
			return referenceRead{}, fmt.Errorf("the reference lookup did not resolve as its declared result cardinality requires: %w", violation)
		}
		// External PostgreSQL errors may contain connection details.
		return referenceRead{}, fmt.Errorf("Contract Query execution failed; check the environment binding and database")
	}

	matched := map[core.CanonicalID]bool{}
	physical := columns.attributes(world, executed, instance.Provider)
	for _, row := range execution.Execution.Result.Rows {
		for i, key := range relation.Keys {
			got, ok := row.Attributes[key.TargetAttribute]
			column := mappedColumn(world, target.Database.ID, resolution.Relation.Target.ID, key.TargetAttribute)
			if !ok && column.Nullability == persistence.Required {
				return referenceRead{}, fmt.Errorf("Query %s does not return the required key attribute %s, so the row cannot be shown to be the selected one; the row is not used", target.Invocation.Query, key.TargetAttribute)
			}
			if !ok {
				continue // an optional attribute may be left out; matchedInRow says so
			}
			if !sameReferenceKey(column.Storage, physical[key.TargetAttribute], source.Rows[0][i], got) {
				return referenceRead{}, fmt.Errorf("Query %s returned a row whose key attribute %s is not the selected key; the row is not used", target.Invocation.Query, key.TargetAttribute)
			}
			matched[key.TargetAttribute] = true
		}
	}

	result := referenceRead{
		Application:       appID,
		Pattern:           patternID,
		Environment:       envID,
		Relation:          relation.ID,
		Contract:          target.Contract.ID,
		Query:             target.Invocation.Query,
		KeyBasis:          keyBasis,
		ResultCardinality: string(target.Query.ResultCardinality),
		Rows:              make([]map[string]any, 0, len(execution.Execution.Result.Rows)),
		Note:              referenceReadNote,
	}
	bound := map[core.CanonicalID]core.LocalName{}
	for _, binding := range target.Invocation.Inputs {
		bound[binding.TargetAttribute] = binding.Input
	}
	for _, key := range relation.Keys {
		result.Keys = append(result.Keys, referenceKeyRead{SourceAttribute: key.SourceAttribute, TargetAttribute: key.TargetAttribute, Input: bound[key.TargetAttribute], MatchedInRow: matched[key.TargetAttribute]})
	}
	for _, row := range execution.Execution.Result.Rows {
		out := make(map[string]any, len(row.Attributes))
		for attribute, value := range row.Attributes {
			out[string(attribute)] = value
		}
		result.Rows = append(result.Rows, out)
	}
	result.RowCount = len(result.Rows)
	return result, nil
}

// referenceKeyBasis requires the one persistence mapping of the target Data in
// the Database to declare a unique attribute set contained in the key's target
// attributes, so the key identifies at most one row. Nothing is completed from
// that declaration; it is only checked. Several mappings are refused, as the
// header-detail read does: the read cannot tell which table the Query answers.
func referenceKeyBasis(world ir.World, databaseID, dataID core.CanonicalID, relation semantic.Relation) (string, error) {
	targets := make([]string, 0, len(relation.Keys))
	reached := map[core.CanonicalID]bool{}
	for _, key := range relation.Keys {
		targets = append(targets, string(key.TargetAttribute))
		reached[key.TargetAttribute] = true
	}
	var mappings []persistence.Mapping
	for _, mapping := range world.Persistence {
		if mapping.Database == databaseID && mapping.SemanticData == dataID {
			mappings = append(mappings, mapping)
		}
	}
	if len(mappings) != 1 {
		return "", fmt.Errorf("Relation %s cannot resolve one row: Data %s needs exactly one persistence mapping in database %s; found %d", relation.ID, dataID, databaseID, len(mappings))
	}
	for _, set := range persistence.UniqueAttributeSets(mappings[0]) {
		if !slices.ContainsFunc(set.Attributes, func(a core.CanonicalID) bool { return !reached[a] }) {
			return set.Kind, nil
		}
	}
	return "", fmt.Errorf(
		"Relation %s cannot resolve one row: its key target attributes (%s) are not declared unique; the persistence mapping of %s in database %s must declare a primary key, unique constraint or unconditional attribute-only unique index whose attributes are all among them",
		relation.ID, strings.Join(targets, ", "), dataID, databaseID,
	)
}

func mappedColumn(world ir.World, databaseID, dataID, attributeID core.CanonicalID) persistence.ColumnMapping {
	for _, mapping := range world.Persistence {
		if mapping.Database != databaseID || mapping.SemanticData != dataID {
			continue
		}
		for _, column := range mapping.Columns {
			if column.Attribute == attributeID {
				return column
			}
		}
	}
	return persistence.ColumnMapping{}
}

// sameReferenceKey compares the key given with the key a row carries. A value
// the database holds equal only by its own rule (a case-insensitive column, or
// a date-time not written as RFC 3339) is refused rather than guessed.
// physical is the type the database reported: the declared storage says varchar
// for character(n) and uuid too, whose equality is not that of their text.
func sameReferenceKey(storage persistence.StorageType, physical string, want, got any) bool {
	if equalDBCallValue(want, got) {
		return true
	}
	wantText, ok := want.(string)
	if !ok {
		return false
	}
	if moment, ok := got.(time.Time); ok {
		parsed, err := time.Parse(time.RFC3339Nano, wantText)
		return err == nil && parsed.Equal(moment)
	}
	gotText, ok := textDBCallValue(got)
	if !ok {
		return false
	}
	if storage == persistence.StorageDecimal {
		a, okA := new(big.Rat).SetString(wantText)
		b, okB := new(big.Rat).SetString(gotText)
		return okA && okB && a.Cmp(b) == 0
	}
	switch physical {
	case "BPCHAR": // character(n) pads its value; a varchar's trailing blank is part of the key
		return strings.TrimRight(wantText, " ") == strings.TrimRight(gotText, " ")
	case "UUID": // one value, several accepted spellings
		plain := strings.NewReplacer("-", "", "{", "", "}", "")
		return strings.EqualFold(plain.Replace(wantText), plain.Replace(gotText))
	}
	return false
}

func writeReferenceReadText(out io.Writer, read referenceRead) (int, error) {
	fmt.Fprintf(out, "reference %s via %s.%s (%s, key basis: %s, result: %s)\n", read.Pattern, read.Contract, read.Query, read.Environment, read.KeyBasis, read.ResultCardinality)
	for _, key := range read.Keys {
		fmt.Fprintf(out, "  key %s -> %s (input %s, matched in row: %t)\n", key.SourceAttribute, key.TargetAttribute, key.Input, key.MatchedInRow)
	}
	fmt.Fprintf(out, "rows: %d\n", read.RowCount)
	for i, row := range read.Rows {
		names := make([]string, 0, len(row))
		for name := range row {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			value := row[name]
			// Quoted, so a line break inside a value cannot look like an output line.
			if text, ok := value.(string); ok {
				value = strconv.Quote(text)
			}
			fmt.Fprintf(out, "  [%d] %s = %v\n", i+1, name, value)
		}
	}
	fmt.Fprintln(out, read.Note)
	return 0, nil
}
