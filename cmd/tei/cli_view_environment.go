package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/decisiontable"
	"tei/internal/driver"
	"tei/internal/driver/queryresult"
	postgresquery "tei/internal/driver/queryruntime/postgres"
	"tei/internal/driver/validationread"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/realization"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
	"tei/internal/workspace"
)

// destinationField records what the query actually returned, not an inferred
// value for an attribute absent from its result.
type destinationField struct {
	State string `json:"state"`
	Value any    `json:"value,omitempty"`
}

type destinationRow struct {
	// Key identifies the row by the primary key the persistence mapping of
	// the Data declares, encoded as a JSON array when the key has more than one
	// attribute. It is never the position of the row.
	Key    string                      `json:"key"`
	Fields map[string]destinationField `json:"fields"`
}

// destinationDeclaration is what the Workspace's header-detail Contract Query
// binding states about how many rows its Query returns.
//
// It is the author's statement, not an observation: this entry reports what the
// binding said, and Checked reports whether that statement was confirmed
// against the Query that actually ran.
//
// Checked is set only when the qualification matched the declaration to the
// executed SQL, the relation's persistence mapping and the physical table on
// the same read's transaction. It is not a row count and not a promise: measured
// before this field was derived, one answer said coverage was complete and the
// declaration was unchecked at the same time, so a reader could not tell that
// the declaration had in fact been confirmed.
type destinationDeclaration struct {
	// CoversRelation is the Relation the binding says the Query returns every
	// row of, for the header record whose values were handed over as inputs.
	CoversRelation core.CanonicalID `json:"coversRelation,omitempty"`
	// CoversSome is true when the binding says the Query may return only some
	// rows (a search, a page).
	CoversSome bool `json:"coversSome,omitempty"`
	// Checked says the declaration was confirmed against the Query that ran,
	// its persistence mapping and the physical table. False means this read did
	// not confirm it; it never means the declaration is false.
	Checked bool `json:"checked"`
}

// destinationRead is the read-only runtime result of `tei view -environment`.
// It names no Application, Pattern, Environment or Data of a particular
// Workspace: everything is resolved from the Workspace that was loaded.
// Coverage is complete only when the binding states `covers <Relation>` and
// the Query that ran matches the Workspace's relation storage (see
// driver.QualifyHeaderDetailCoverage); otherwise it is partial and the report
// says why. A witnessed duplicate invalidates uniqueness either way; the
// absence of duplicates establishes it only when coverage is complete.
//
// The binding's own `covers` statement is reported separately in Declaration.
// It is not evidence on its own: Declaration.Checked says whether this read
// confirmed it, and the qualification above is what decides Coverage.
type destinationRead struct {
	Application      core.CanonicalID        `json:"application"`
	Pattern          core.CanonicalID        `json:"pattern"`
	Environment      core.CanonicalID        `json:"environment"`
	Relation         core.CanonicalID        `json:"relation"`
	KeyAttributes    []core.CanonicalID      `json:"keyAttributes"`
	Coverage         string                  `json:"coverage"`
	CoverageDeclared string                  `json:"coverageDeclared"`
	CoverageBasis    string                  `json:"coverageBasis,omitempty"`
	CoverageReason   string                  `json:"coverageReason,omitempty"`
	Declaration      *destinationDeclaration `json:"declaration,omitempty"`
	Rows             []destinationRow        `json:"rows"`
	// RowCount is how many rows this read returned. It states the same number
	// as len(Rows) for a caller that reads the JSON without counting, so a
	// first run against a database that never received the seed shows 0
	// instead of an empty array the caller has to notice.
	RowCount             int                          `json:"rowCount"`
	PerRow               map[string]map[string]string `json:"perRow"`
	PerRelation          map[string]string            `json:"perRelation"`
	PerRowUndecided      map[string]map[string]string `json:"perRowUndecided,omitempty"`
	PerRelationUndecided map[string]string            `json:"perRelationUndecided,omitempty"`
	// NotAsked names the rules of the Application that this read did not ask,
	// with the reason: rules about other Data, or about the rows of another
	// relation that another Pattern of the Application reads.
	NotAsked map[string]string `json:"notAsked,omitempty"`
	// DecisionTables names the decision tables this read applied to the rows.
	// It is empty when the Workspace states no decision table over this Data: a
	// read that applied none is not a read whose decisions agreed.
	DecisionTables []destinationDecisionTable `json:"decisionTables,omitempty"`
	// DecisionPerRow holds, per row key, what each decision made of that row.
	// A row is pointed to by its business key, not by its position.
	DecisionPerRow map[string]map[string]destinationDecisionAnswer `json:"decisionPerRow,omitempty"`
	// DecisionNotApplied names the decision tables this read did not apply, and
	// why. A table the rows cannot supply is skipped rather than failed, but a
	// skip that is not stated reads as "this decision agreed", which it did not.
	DecisionNotApplied []destinationDecisionNotApplied `json:"decisionNotApplied,omitempty"`
}

// destinationDecisionNotApplied is one decision table the read did not apply,
// with the reason a reader can act on.
type destinationDecisionNotApplied struct {
	// Operator is the decision's operator.
	Operator string `json:"operator"`
	// File is where the table is written.
	File string `json:"file"`
	// Input is the input that could not be resolved, when one could not.
	Input string `json:"input,omitempty"`
	// Reason says why the read did not apply the table, in the reader's words.
	Reason string `json:"reason"`
}

// destinationDecisionTable is one decision table the read applied.
type destinationDecisionTable struct {
	// Operator is the decision's operator.
	Operator string `json:"operator"`
	// File is where the table is written.
	File string `json:"file"`
	// HitPolicy is the policy the table states.
	HitPolicy string `json:"hitPolicy"`
	// Inputs are the table's inputs, resolved to the items of the rows.
	Inputs []destinationDecisionInput `json:"inputs"`
}

// destinationDecisionInput is one input of an applied decision.
type destinationDecisionInput struct {
	// Name is the input name the table's header states.
	Name string `json:"name"`
	// Item is the Data item the rows carry the value in.
	Item core.CanonicalID `json:"item,omitempty"`
	// DerivedFrom are the rules the table derives the value from (`derives`).
	// An input has an item or these rules, never both.
	DerivedFrom []core.CanonicalID `json:"derivedFrom,omitempty"`
	// DerivationNotUsed is why the read took the value from Item although the
	// table declares rules to derive it from.
	DerivationNotUsed string `json:"derivationNotUsed,omitempty"`
}

// destinationDecisionAnswer is what one decision made of one row.
//
// The answer is the row's own reading of the table, not an evaluation of the
// record against a rule. `outcome` distinguishes a row that matched, a row no
// row answered, a row more than one row answered, and a row the read could not
// decide from.
type destinationDecisionAnswer struct {
	Outcome string   `json:"outcome"`
	Row     int      `json:"row,omitempty"`
	Answer  string   `json:"answer,omitempty"`
	Rows    []int    `json:"rows,omitempty"`
	Missing []string `json:"missing,omitempty"`
	Unread  []string `json:"unread,omitempty"`
	// Derived are the inputs derived from this row, as `tei decide -record`
	// reports them, so an undecided input names the rule that left it open.
	Derived []decisionDerivedReport `json:"derived,omitempty"`
}

// postgresPhysicalReadAllowsComplete verifies that the physical table used by
// the selected Query cannot silently hide rows through row-level security or a
// view/inheritance expansion. This is a conservative runtime qualification,
// not a replacement for the Workspace's static Query/storage proof.
//
// The catalog query runs in the same repeatable-read transaction as the data
// Query, so a separate connection or a later snapshot cannot qualify a read.
// Unknown tables and metadata failures leave the result partial.
func postgresPhysicalReadAllowsComplete(
	ctx context.Context,
	tx *sql.Tx,
	world ir.World,
	resolution driver.ResolvedHeaderDetailContractQuery,
) (bool, string) {
	return driver.PostgresPhysicalReadAllowsComplete(ctx, tx, world, resolution)
}

// contractQueryTables names the declared tables of the Database that the selected
// SQL mentions. A callable form has no SQL here, so it names none.
func contractQueryTables(world ir.World, target realization.ContractQueryTarget, provider environment.DatabaseProvider) []string {
	var tables []string
	for _, selected := range world.ContractQuerySQLRealizations {
		if selected.Target != target || selected.Provider != provider {
			continue
		}
		for _, mapping := range world.Persistence {
			name := mapping.Table[strings.LastIndex(mapping.Table, ".")+1:]
			if mapping.Database == target.Database && name != "" && !slices.Contains(tables, mapping.Table) &&
				regexp.MustCompile(`(?i)\b`+regexp.QuoteMeta(name)+`\b`).MatchString(selected.Source) {
				tables = append(tables, mapping.Table)
			}
		}
	}
	slices.Sort(tables)
	return tables
}

// destinationDeclarationFrom reports the binding's own statement about how many
// rows its Query returns. Checked is false by construction: this entry does not
// cross-check the statement against the parent scope, the executed Query or the
// rows it received, so the value must not be read as an observation.
//
// An undeclared binding yields nil, which is distinct from a declaration that
// was made and not checked.
//
// A binding that states both "every row of this Relation" and "only some rows"
// is refused instead of reported. The static validator rejects it
// (HEADER_DETAIL_BINDING_COVERAGE_CONFLICT), but this read path runs no
// validator, so refusing here is the only place the contradiction can stop the
// read. Labelling it and continuing would answer rules against a binding that
// contradicts itself about the very thing the rule depends on.
//
// A binding whose `covers` names a Relation other than the one this read returns
// is refused for the same reason. The static validator reports it as
// HEADER_DETAIL_BINDING_COVERS_OTHER_RELATION, and this path runs no validator:
// measured before this check existed, the view accepted and reported a
// declaration about another Relation, which reads as a statement about the rows
// on the page when it is a statement about a different Relation entirely.
func destinationDeclarationFrom(binding realization.HeaderDetailContractQueryBinding, readRelation core.CanonicalID) (*destinationDeclaration, error) {
	if binding.CoversRelation != "" && binding.CoversSome {
		return nil, fmt.Errorf(
			"the header-detail Contract Query binding states both that it returns every row of %s and that it returns only some rows; this read cannot be taken as either",
			binding.CoversRelation,
		)
	}
	if binding.CoversRelation != "" && binding.CoversRelation != readRelation {
		return nil, fmt.Errorf(
			"the header-detail Contract Query binding states that it returns every row of %s, but this read returns the rows of %s; the declaration is about a different Relation",
			binding.CoversRelation,
			readRelation,
		)
	}
	if binding.CoversRelation == "" && !binding.CoversSome {
		return nil, nil
	}
	return &destinationDeclaration{
		CoversRelation: binding.CoversRelation,
		CoversSome:     binding.CoversSome,
		Checked:        false,
	}, nil
}

func destinationDecision(d validationeval.Decision) (answer, reason string) {
	if d.Undecided != nil {
		return "undecided", d.Undecided.String()
	}
	return string(d.Result), ""
}

// readEnvironmentRows reads the detail rows of one header-detail Pattern
// from the PostgreSQL instance the Environment binds, and answers every rule
// the Application uses. It reuses the Workspace's Pattern, Environment,
// Contract Query, selected executor and Application rules. It does not
// publish a general-purpose database connection from the CLI.
//
// selections are the Workspace's operator implementation choices. They are
// resolved here, before any row is read, so a rule decided by a declared
// operator is asked of exactly the implementation the Workspace selected and
// never of another one. A rule that names an operator while nothing is
// selected for it is refused rather than answered.
func readEnvironmentRows(
	world ir.World,
	appID, patternID, envID core.CanonicalID,
	inputs map[string]string,
	selections []validationeval.ImplementationSelection,
) (destinationRead, error) {
	// A Workspace with no decision tables and one that states some differ only in
	// what the read can answer: the rows, the rules and the coverage are the
	// same. The empty set states there is no decision table, so this entry keeps
	// its old signature and applies none.
	return readEnvironmentRowsWithDecisionTables(workspace.Result{World: world}, appID, patternID, envID, inputs, selections, nil)
}

// readEnvironmentRowsWithDecisionTables is the same read with the Workspace the
// decision tables live in. The tables are not part of the World: they are a
// statement beside it, so they arrive as the Load that read them.
func readEnvironmentRowsWithDecisionTables(
	loaded workspace.Result,
	appID, patternID, envID core.CanonicalID,
	inputs map[string]string,
	selections []validationeval.ImplementationSelection,
	decide func(*validationread.Detail, semantic.Validation, validationeval.Operators) (validationread.Decisions, error),
) (destinationRead, error) {
	if decide == nil {
		decide = (*validationread.Detail).Decide
	}
	return readEnvironmentRowsWithDeciderAndTables(loaded, appID, patternID, envID, inputs, selections, decide)
}

// An already selected consumer can supply its rule decision function at this
// boundary. The CLI entry always uses the Workspace-selected evaluator.
func readEnvironmentRowsWithDecider(
	world ir.World,
	appID, patternID, envID core.CanonicalID,
	inputs map[string]string,
	selections []validationeval.ImplementationSelection,
	decide func(*validationread.Detail, semantic.Validation, validationeval.Operators) (validationread.Decisions, error),
) (destinationRead, error) {
	// A read with no decision tables is the same read: the rows, the rules and
	// the coverage do not depend on a decision table being stated. The empty
	// Workspace states exactly that, so the old entry keeps its signature.
	return readEnvironmentRowsWithDeciderAndTables(workspace.Result{World: world}, appID, patternID, envID, inputs, selections, decide)
}

// readEnvironmentRowsWithDeciderAndTables reads the rows and applies the
// decision tables the Load states over the Data those rows hold.
func readEnvironmentRowsWithDeciderAndTables(
	loaded workspace.Result,
	appID, patternID, envID core.CanonicalID,
	inputs map[string]string,
	selections []validationeval.ImplementationSelection,
	decide func(*validationread.Detail, semantic.Validation, validationeval.Operators) (validationread.Decisions, error),
) (destinationRead, error) {
	world := loaded.World
	resolver := driver.NewResolver(world)
	prepared, err := resolver.ResolveHeaderDetailContractQuery(appID, patternID)
	if err != nil {
		return destinationRead{}, err
	}
	source, err := environmentHeaderSource(world, prepared, inputs)
	if err != nil {
		return destinationRead{}, fmt.Errorf("%w: %v", errViewEnvironmentInput, err)
	}
	// Reject a binding whose source attribute or Query input is invalid before
	// opening a database connection. The ordinary runtime still prepares the
	// same binding again; this check only moves rejection before external I/O.
	if _, err := resolver.PrepareHeaderDetailContractQuery(appID, patternID, source, 0); err != nil {
		return destinationRead{}, fmt.Errorf("invalid header-detail Contract Query input binding: %w", err)
	}
	// Refuse a self-contradictory coverage declaration before opening the
	// database. The view path does not run static validation, and a read-only
	// query is still external I/O that an invalid binding must not trigger.
	declaration, err := destinationDeclarationFrom(prepared.Binding, prepared.Relation.Relation.ID)
	if err != nil {
		return destinationRead{}, err
	}
	keyAttributes, err := environmentRowKey(world, prepared.Binding.Target.Database, prepared.Relation.Target.ID)
	if err != nil {
		return destinationRead{}, err
	}

	var selected *environment.Environment
	for i := range world.Environments {
		if world.Environments[i].ID == envID {
			if selected != nil {
				return destinationRead{}, fmt.Errorf("environment %s is declared more than once", envID)
			}
			selected = &world.Environments[i]
		}
	}
	if selected == nil {
		return destinationRead{}, environmentNotDeclared(world, envID)
	}
	var instanceID core.CanonicalID
	for _, binding := range selected.Bindings {
		if binding.Application == appID && binding.Alias == prepared.Datasource.Alias {
			if instanceID != "" {
				return destinationRead{}, fmt.Errorf("database binding is ambiguous for %s", prepared.Datasource.Alias)
			}
			instanceID = binding.Instance
		}
	}
	instance, ok := selected.InstanceByID(instanceID)
	if !ok || instance.Provider != environment.ProviderPostgres || instance.Definition != prepared.Binding.Target.Database {
		return destinationRead{}, fmt.Errorf("the selected database is not an explicitly bound PostgreSQL instance")
	}
	// The implementation of a rule decided by a declared operator comes from
	// the Workspace's own selection, resolved to what this binary carries
	// before any row is read. A selection that names an unavailable
	// implementation, or two selections for one operator, stops the read here
	// instead of falling back to another implementation. This runs before the
	// connection is opened: a choice that cannot be honoured is not external
	// I/O worth doing.
	available := validationeval.BuiltinImplementations()
	implementations, err := validationeval.ResolveImplementations(
		selections, available, nil,
	)
	if err != nil {
		return destinationRead{}, err
	}
	operators := validationeval.Operators{
		Declared:        resolver.Operators(),
		Implementations: implementations,
	}
	rules, err := resolver.ResolveApplicationValidations(appID)
	if err != nil {
		return destinationRead{}, err
	}
	if err := verifyViewRuleInputOwners(rules, operators.Declared, prepared.Relation.Target, prepared.Relation.Relation, "header-detail"); err != nil {
		return destinationRead{}, err
	}
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		return destinationRead{}, fmt.Errorf("TEI_VIEW_PG_DSN must be set outside the Workspace")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return destinationRead{}, fmt.Errorf("PostgreSQL connection initialization failed")
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		return destinationRead{}, fmt.Errorf("PostgreSQL connection failed")
	}
	// A Workspace's SQL realization is selected by its Contract binding.
	// Run it inside a server-enforced read-only transaction, not merely under
	// a CLI option named "read". Never allow an edited realization to write.
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return destinationRead{}, fmt.Errorf("cannot begin a read-only PostgreSQL transaction")
	}
	defer tx.Rollback()

	// Each binding names the execution form it selects. The executor is
	// composed from that declaration rather than from which realization
	// happens to exist, so a callable form never silently runs as native SQL
	// and a form this read path cannot compose stops the read.
	registry := driver.ContractQueryExecutorMap{}
	for _, binding := range world.ContractQueryExecutorBindings {
		if binding.Environment != envID || binding.Instance != instance.ID || binding.Target != prepared.Binding.Target {
			continue
		}
		executor, err := composeContractQueryExecutor(world, binding, instance.Provider, postgresquery.Runner{DB: tx})
		if err != nil {
			return destinationRead{}, err
		}
		registry[driver.ContractQueryExecutorRuntimeKey{
			Environment: binding.Environment,
			Instance:    binding.Instance,
			Capability:  binding.Executor,
		}] = executor
	}
	execution, err := resolver.ExecuteHeaderDetailContractQueryInEnvironment(
		ctx, envID, appID, patternID, source, 0, registry,
	)
	if err != nil {
		// External PostgreSQL errors may contain connection details. Do not
		// put an unredacted driver error into the public JSON report.
		return destinationRead{}, fmt.Errorf("Contract Query execution failed; check the environment binding and database")
	}
	// Neither a row count, an SQL query without LIMIT, nor the binding's
	// declaration alone proves complete relation coverage. Only a Query that
	// matches the Workspace's relation storage does; anything else is partial.
	qualification := resolver.QualifyHeaderDetailCoverage(execution.Execution.Resolution, execution.Executor.Instance.Provider)
	// Matching the declared SQL to persistence does not prove that PostgreSQL
	// allowed the current role to see all matching rows. RLS, a view or an
	// inherited relation can remove rows without changing the authored Query.
	// Resolve the physical table on this same read-only transaction/snapshot.
	if qualification.Complete {
		if ok, reason := postgresPhysicalReadAllowsComplete(ctx, tx, world, execution.Execution.Resolution); !ok {
			qualification.Complete = false
			qualification.Basis = ""
			qualification.Reason = reason
			// The rows were read, but this transaction could not see every
			// row: that is partial, not the absence of a query or mapping.
			qualification.Coverage = validationeval.CoveragePartial
		}
	}
	// The qualification names the coverage itself: a missing realization or
	// mapping is unestablished, not a partly read relation. A failed query
	// still keeps its error contract (no rows were read to qualify).
	restricted, err := postgresquery.RowSecurityActive(ctx, tx, contractQueryTables(world, execution.Execution.Resolution.Binding.Target, instance.Provider))
	if err != nil {
		return destinationRead{}, fmt.Errorf("the row security of the tables the Contract Query reads could not be verified")
	}
	if len(restricted) != 0 {
		note := "row security is active in this session on " + strings.Join(restricted, ", ") + "; rows may be hidden"
		if qualification.Reason != "" {
			note = qualification.Reason + "; " + note
		}
		qualification.Reason = note
	}
	coverage := qualification.Coverage
	if coverage == "" {
		coverage = validationeval.CoveragePartial
	}
	// The declaration was reported before the Query ran, because a
	// self-contradictory or wrong-Relation statement must stop the read before
	// it touches the database. Whether it was confirmed can only be known after
	// the qualification, so Checked is decided here rather than at construction.
	//
	// A complete qualification is exactly "the executed SQL, the relation's
	// persistence mapping and the physical table matched what the binding
	// declared", so that is the only case where the declaration is checked. Any
	// other outcome leaves it unchecked: unconfirmed is not the same as false.
	if declaration != nil {
		declaration.Checked = qualification.Complete
	}
	detail, err := validationread.FromHeaderDetail(world.Semantics, execution.Execution, coverage)
	if err != nil {
		return destinationRead{}, err
	}

	result := destinationRead{
		Application:      appID,
		Pattern:          patternID,
		Environment:      envID,
		Relation:         prepared.Relation.Relation.ID,
		KeyAttributes:    keyAttributes,
		Coverage:         string(coverage),
		CoverageDeclared: qualification.Declared,
		CoverageBasis:    qualification.Basis,
		CoverageReason:   qualification.Reason,
		Declaration:      declaration,
		// RowCount names how many rows this read returned, so a caller that
		// reads only the JSON can tell "the order has no lines" from "the read
		// returned nothing at all". The rows array already carries the same
		// number as its length; this field states it without the caller having
		// to count, which is what a first run against a database that never
		// received the seed needs to see.
		RowCount:    len(execution.Execution.Result.Rows),
		Rows:        make([]destinationRow, 0, len(execution.Execution.Result.Rows)),
		PerRow:      map[string]map[string]string{},
		PerRelation: map[string]string{},
	}
	ids := make([]string, 0, len(execution.Execution.Result.Rows))
	for _, row := range execution.Execution.Result.Rows {
		key, err := environmentRowKeyValue(row.Attributes, keyAttributes)
		if err != nil {
			return destinationRead{}, err
		}
		if _, duplicate := result.PerRow[key]; duplicate {
			return destinationRead{}, fmt.Errorf("the Contract Query returned two rows with the key %s", key)
		}
		ids = append(ids, key)
		result.PerRow[key] = map[string]string{}
		item := destinationRow{Key: key, Fields: map[string]destinationField{}}
		for _, attribute := range execution.Execution.Resolution.Relation.Target.Attributes {
			value, held := row.Attributes[attribute.ID]
			field := destinationField{State: "not-fetched"}
			if held {
				if value == nil {
					field.State = "null"
				} else {
					field.State, field.Value = "present", value
				}
			}
			item.Fields[string(attribute.ID)] = field
		}
		result.Rows = append(result.Rows, item)
	}
	for _, rule := range rules {
		// An Application may read several relations, one header-detail
		// Pattern each. A rule is asked only of the read whose rows it is
		// about; the others report it as not asked, never as decided.
		if reason := ruleNotAskedReason(rule, execution.Execution.Resolution.Relation.Target, prepared.Relation.Relation, "header-detail"); reason != "" {
			if result.NotAsked == nil {
				result.NotAsked = map[string]string{}
			}
			result.NotAsked[string(rule.ID)] = reason
			continue
		}
		decisions, err := decide(detail, rule, operators)
		if err != nil {
			return destinationRead{}, fmt.Errorf("cannot decide rule %s: %w", rule.ID, err)
		}
		if decisions.Relation != nil {
			answer, reason := destinationDecision(*decisions.Relation)
			result.PerRelation[string(rule.ID)] = answer
			if reason != "" {
				if result.PerRelationUndecided == nil {
					result.PerRelationUndecided = map[string]string{}
				}
				result.PerRelationUndecided[string(rule.ID)] = reason
			}
			continue
		}
		if len(decisions.Rows) != len(ids) {
			return destinationRead{}, fmt.Errorf("rule %s did not return one answer for each observed row", rule.ID)
		}
		for i, decision := range decisions.Rows {
			answer, reason := destinationDecision(decision)
			result.PerRow[ids[i]][string(rule.ID)] = answer
			if reason != "" {
				if result.PerRowUndecided == nil {
					result.PerRowUndecided = map[string]map[string]string{}
				}
				if result.PerRowUndecided[ids[i]] == nil {
					result.PerRowUndecided[ids[i]] = map[string]string{}
				}
				result.PerRowUndecided[ids[i]][string(rule.ID)] = reason
			}
		}
	}
	// The decision tables the Workspace states over the Data the rows hold are
	// applied to the same rows, in the same transaction. A table is applied only
	// when every one of its inputs names an item the rows actually carry: a
	// decision over values the read did not fetch would answer from nothing.
	if err := applyViewDecisionTables(loaded, detail, &result); err != nil {
		return destinationRead{}, err
	}
	if err := tx.Commit(); err != nil {
		return destinationRead{}, fmt.Errorf("read-only PostgreSQL transaction did not complete")
	}
	return result, nil
}

// decisionNotAppliedReason states why a read did not apply one decision table,
// in words a reader can act on.
//
// Two cases look identical to the rows and differ to the reader. An input the
// rows simply do not carry may be supplied by a read of another Data: reading
// more could settle it. An input fed by an earlier decision (ﾂｧ78) is not a row
// item at all: this read decides each table on its own, so no read of these rows
// will ever supply it, and the reader has to decide the earlier decision first.
//
// Naming which of the two it is keeps a reader from waiting for an answer that
// another read will never produce.
func decisionNotAppliedReason(target core.CanonicalID, table workspace.DecisionTable, unresolved string, notUsed map[string]string) string {
	for _, after := range table.After {
		if after.Takes == unresolved {
			return fmt.Sprintf(
				"the input %s is fed by the earlier decision %s, and this read decides each table on its own; reading the rows cannot supply it",
				unresolved, after.Operator,
			)
		}
	}
	reason := fmt.Sprintf(
		"the rows of %s do not carry the input %s, so this decision was not applied to them",
		target, unresolved,
	)
	if notUsed[unresolved] != "" {
		reason += "; it was not derived either: " + notUsed[unresolved]
	}
	return reason
}

// applyViewOrderedTable applies a table that states an order, together with the
// decisions it is applied after (ﾂｧ78, ﾂｧ85).
//
// It returns false when the read could not apply the table and recorded why. The
// independent path in applyViewDecisionTables would skip such a table for a
// reason the reader cannot act on -- "the rows do not carry the input" -- when
// the truth is that an earlier decision supplies it.
func applyViewOrderedTable(loaded workspace.Result, detail *validationread.Detail, result *destinationRead, table workspace.DecisionTable) (bool, error) {
	// Which input each predecessor supplies. The placeholder for a fed input is
	// discarded by the evaluator before it reads the predecessor's answer (ﾂｧ88),
	// so any item the rows carry serves as a place to build the record.
	fed := map[string]core.CanonicalID{}
	for _, after := range table.After {
		if after.Takes != "" {
			fed[after.Takes] = after.Operator
		}
	}
	// The order may reach further than one step: a predecessor can state its own
	// order, and the nested call that decides it resolves its predecessors among
	// the tables this read passes. The closure is what lets a chain decided from
	// its far end answer through every link (§93.2, §94). Collecting only the
	// first step is what the real-database chain test caught: the middle decision
	// stated no table of the far end's predecessor, and the read failed instead
	// of answering.
	predecessorTables := make(decisiontable.DecisionTables, 0, len(table.After))
	if err := collectViewPredecessors(loaded, table, map[string]bool{string(table.Operator): true}, &predecessorTables); err != nil {
		return false, err
	}
	derivedValues, derivedReports, notUsed, err := viewDerivedInputs(loaded, detail, table, fed)
	if err != nil {
		return false, err
	}
	placeholders := viewPlaceholderItems(loaded.World, detail)
	itemOf := map[string]core.CanonicalID{}
	for _, input := range table.Inputs {
		if _, isFed := fed[input.Name]; isFed {
			placeholder, hasPlaceholder := placeholders[input.Input.Type]
			if !hasPlaceholder {
				// No item the rows carry can even stand in: the read cannot
				// build a record for this table.
				result.DecisionNotApplied = append(result.DecisionNotApplied, destinationDecisionNotApplied{
					Operator: string(table.Operator),
					File:     table.File,
					Input:    input.Name,
					Reason: fmt.Sprintf(
						"the input %s is fed by the earlier decision %s, and the rows of %s carry no item to build the record with",
						input.Name, fed[input.Name], detail.TargetData(),
					),
				})
				return false, nil
			}
			itemOf[input.Name] = placeholder
			continue
		}
		if _, isDerived := derivedValues[input.Name]; isDerived {
			continue
		}
		item, ok := viewDecisionItem(loaded.World, detail, input.Name)
		if !ok {
			// An input that is neither fed nor carried by the rows: the table is
			// about another Data, so it is skipped for the same reason as an
			// unordered table.
			result.DecisionNotApplied = append(result.DecisionNotApplied, destinationDecisionNotApplied{
				Operator: string(table.Operator),
				File:     table.File,
				Input:    input.Name,
				Reason:   decisionNotAppliedReason(detail.TargetData(), table, input.Name, notUsed),
			})
			return false, nil
		}
		itemOf[input.Name] = item
	}
	// A predecessor reads its own inputs from the same rows. An input it cannot
	// resolve is left unnamed, and the evaluator reads it as not fetched, so the
	// predecessor says undecided rather than being answered from nothing.
	predecessorItems := map[string]map[string]core.CanonicalID{}
	for _, predecessor := range predecessorTables {
		items := map[string]core.CanonicalID{}
		for _, input := range predecessor.Inputs {
			if item, ok := viewDecisionItem(loaded.World, detail, input.Name); ok {
				items[input.Name] = item
			}
		}
		predecessorItems[string(predecessor.Operator)] = items
	}
	bindings := make([]decisiontable.DecisionAnswerBinding, 0, len(table.After))
	for _, after := range table.After {
		if after.Takes == "" {
			continue
		}
		bindings = append(bindings, decisiontable.DecisionAnswerBinding{
			From: after.Operator,
			To:   after.Takes,
		})
	}
	read, err := detail.ApplyOrderedDecision(table.AsDecisionTable(), predecessorTables, itemOf, derivedValues, predecessorItems, bindings)
	if err != nil {
		return false, fmt.Errorf("decision %s could not be applied after its predecessors: %w", table.Operator, err)
	}
	entry := destinationDecisionTable{
		Operator:  string(table.Operator),
		File:      table.File,
		HitPolicy: string(table.HitPolicy),
	}
	for _, input := range table.Inputs {
		entry.Inputs = append(entry.Inputs, viewDecisionInputOf(detail, table, input.Name, itemOf, notUsed))
	}
	result.DecisionTables = append(result.DecisionTables, entry)
	if result.DecisionPerRow == nil {
		result.DecisionPerRow = map[string]map[string]destinationDecisionAnswer{}
	}
	for _, rowRead := range read.Rows {
		if rowRead.Row >= len(result.Rows) {
			return false, fmt.Errorf("decision %s answered row %d, but the read holds %d rows", table.Operator, rowRead.Row, len(result.Rows))
		}
		key := result.Rows[rowRead.Row].Key
		if result.DecisionPerRow[key] == nil {
			result.DecisionPerRow[key] = map[string]destinationDecisionAnswer{}
		}
		inference := rowRead.Ordered.Inference
		result.DecisionPerRow[key][string(table.Operator)] = destinationDecisionAnswer{
			Outcome: string(inference.Outcome),
			Row:     inference.Row,
			Answer:  inference.Answer,
			Rows:    inference.Rows,
			Missing: inference.Missing,
			Unread:  inference.Unread,
			Derived: derivedReports[rowRead.Row],
		}
	}
	return true, nil
}

// collectViewPredecessors gathers every table the decision's order needs,
// transitively: each predecessor's own predecessors too, until the walk reaches
// a decision it has already collected (which also stops it from re-entering the
// decision being decided, so a ring collects its members once each). A
// predecessor the Workspace does not state is an error: the order names a
// decision the author never wrote, and answering without it would be answering
// from nothing.
func collectViewPredecessors(loaded workspace.Result, table workspace.DecisionTable, seen map[string]bool, collected *decisiontable.DecisionTables) error {
	for _, after := range table.After {
		if seen[string(after.Operator)] {
			continue
		}
		predecessor, found := findViewDecisionTable(loaded, after.Operator)
		if !found {
			return fmt.Errorf("decision %s is applied after %s, but the Workspace states no table for it", table.Operator, after.Operator)
		}
		seen[string(after.Operator)] = true
		*collected = append(*collected, predecessor.AsDecisionTable())
		if err := collectViewPredecessors(loaded, predecessor, seen, collected); err != nil {
			return err
		}
	}
	return nil
}

// findViewDecisionTable returns the one table of an operator among the tables the
// Workspace states.
func findViewDecisionTable(loaded workspace.Result, operator core.CanonicalID) (workspace.DecisionTable, bool) {
	for _, table := range loaded.DecisionTables {
		if table.Operator == operator {
			return table, true
		}
	}
	return workspace.DecisionTable{}, false
}

// viewPlaceholderItems returns, per input kind, one item the rows carry that can
// stand in for a fed input while the record is built.
//
// The value never answers the decision: the shared evaluator discards it before
// the predecessor's answer is considered (§88). But the Detail converts the
// placeholder with the fed input's declared type before that, so the item must
// hold a value of the same kind -- a text item cannot stand in for a number
// input. A kind with no matching item is left out, and the caller reports the
// table as not applied rather than failing the read.
func viewPlaceholderItems(world ir.World, detail *validationread.Detail) map[semantic.OperatorInput]core.CanonicalID {
	out := map[semantic.OperatorInput]core.CanonicalID{}
	for _, namespace := range world.Semantics {
		for _, data := range namespace.Data {
			if data.ID != detail.TargetData() {
				continue
			}
			for _, attribute := range data.Attributes {
				if !detail.HoldsItem(attribute.ID) {
					continue
				}
				kind, known := viewInputKindOfType(attribute.TypeRef)
				if !known {
					continue
				}
				if _, filled := out[kind]; !filled {
					out[kind] = attribute.ID
				}
			}
		}
	}
	return out
}

// viewInputKindOfType maps a declared attribute type to the input kind a
// decision reads. Only the builtin types a decision can read are mapped; a type
// this does not know leaves the kind unfilled rather than guessing, because the
// placeholder must convert without error or the read fails.
func viewInputKindOfType(typeRef core.CanonicalID) (semantic.OperatorInput, bool) {
	switch string(typeRef) {
	case "std.decimal", "std.money", "std.integer", "std.number":
		return semantic.OperatorInputNumber, true
	case "std.text", "std.varchar", "std.string":
		return semantic.OperatorInputText, true
	case "std.boolean", "std.bool":
		return semantic.OperatorInputTruth, true
	}
	return "", false
}

// applyViewDecisionTables applies every decision table over the Data the rows
// hold, and records one answer per row key.
//
// A table is skipped, not failed, when its inputs cannot all be resolved to
// items of the rows: a decision over a Data this Pattern does not read is not a
// decision about these rows. A table whose inputs do resolve is applied, and a
// row it cannot decide keeps the reason, so the reader sees which value the
// read lacked rather than an answer nobody asked for.
func applyViewDecisionTables(loaded workspace.Result, detail *validationread.Detail, result *destinationRead) error {
	for _, table := range loaded.DecisionTables {
		// A table that states an order is decided with its predecessors, not on
		// its own (ﾂｧ78, ﾂｧ85): the input it is fed from is not a row item, so the
		// independent path below would skip it as "the rows do not carry it".
		if len(table.After) != 0 {
			applied, err := applyViewOrderedTable(loaded, detail, result, table)
			if err != nil {
				return err
			}
			if !applied {
				continue
			}
			continue
		}
		derivedValues, derivedReports, notUsed, err := viewDerivedInputs(loaded, detail, table, nil)
		if err != nil {
			return err
		}
		itemOf := map[string]core.CanonicalID{}
		unresolved := ""
		for _, input := range table.Inputs {
			if _, isDerived := derivedValues[input.Name]; isDerived {
				continue
			}
			item, ok := viewDecisionItem(loaded.World, detail, input.Name)
			if !ok {
				unresolved = input.Name
				break
			}
			itemOf[input.Name] = item
		}
		if unresolved != "" {
			// The table reads an item these rows do not carry, so it is not a
			// decision about them. It is skipped, not failed: a decision over
			// another Data that the Workspace also states is not this read.
			//
			// The skip is stated, because a skip nobody sees reads as "this
			// decision agreed with the rows", which it did not. Two cases look
			// the same to the rows and differ to the reader: an input fed by an
			// earlier decision (ﾂｧ78) is not a row item at all, and no amount of
			// reading the rows will supply it; an input of another Data may be
			// supplied by a read of that Data.
			reason := decisionNotAppliedReason(detail.TargetData(), table, unresolved, notUsed)
			result.DecisionNotApplied = append(result.DecisionNotApplied, destinationDecisionNotApplied{
				Operator: string(table.Operator),
				File:     table.File,
				Input:    unresolved,
				Reason:   reason,
			})
			continue
		}
		read, err := detail.ApplyDecision(table.AsDecisionTable(), itemOf, derivedValues)
		if err != nil {
			return fmt.Errorf("decision %s could not be applied to the rows: %w", table.Operator, err)
		}
		entry := destinationDecisionTable{
			Operator:  string(table.Operator),
			File:      table.File,
			HitPolicy: string(table.HitPolicy),
		}
		for _, input := range table.Inputs {
			entry.Inputs = append(entry.Inputs, viewDecisionInputOf(detail, table, input.Name, itemOf, notUsed))
		}
		result.DecisionTables = append(result.DecisionTables, entry)
		if result.DecisionPerRow == nil {
			result.DecisionPerRow = map[string]map[string]destinationDecisionAnswer{}
		}
		for _, rowRead := range read.Rows {
			if rowRead.Row >= len(result.Rows) {
				return fmt.Errorf("decision %s answered row %d, but the read holds %d rows", table.Operator, rowRead.Row, len(result.Rows))
			}
			key := result.Rows[rowRead.Row].Key
			if result.DecisionPerRow[key] == nil {
				result.DecisionPerRow[key] = map[string]destinationDecisionAnswer{}
			}
			inference := rowRead.Inference
			result.DecisionPerRow[key][string(table.Operator)] = destinationDecisionAnswer{
				Outcome: string(inference.Outcome),
				Row:     inference.Row,
				Answer:  inference.Answer,
				Rows:    inference.Rows,
				Missing: inference.Missing,
				Unread:  inference.Unread,
				Derived: derivedReports[rowRead.Row],
			}
		}
	}
	return nil
}

// viewDerivedInputs derives the inputs a table declares with `derives` from each
// row, using the derivation `tei decide -record` uses.
//
// A value of the same name never stands in for the rules: what they cannot
// decide stays undecided, including rules that need more than the row. Two kinds
// stay with the caller, and the third result says why: an input fed by an earlier
// decision, and one whose rules need more than the row and that no item of the
// rows is named after, so the table is left as not about these rows.
//
// Which source an input has follows from the columns the Query returns, not from
// their values: the result mapping refuses a read that lacks a mapped column.
//
// The Query may return the input and everything the rules read. The two then have
// to agree: a row where they differ is undecided, because nothing here says which
// of them holds the condition the other lacks.
//
// The values are per input, one per row; the reports are one list per row.
func viewDerivedInputs(loaded workspace.Result, detail *validationread.Detail, table workspace.DecisionTable, fed map[string]core.CanonicalID) (map[string][]decisiontable.DecisionInputValue, [][]decisionDerivedReport, map[string]string, error) {
	values := map[string][]decisiontable.DecisionInputValue{}
	reports := make([][]decisionDerivedReport, detail.Len())
	notUsed := map[string]string{}
	stated := map[string]core.CanonicalID{}
	derivations := table.Derivations
	table.Derivations = nil
	for _, derivation := range derivations {
		if from, isFed := fed[derivation.Input]; isFed {
			notUsed[derivation.Input] = fmt.Sprintf("the earlier decision %s supplies it", from)
			continue
		}
		item, hasItem := viewDecisionItem(loaded.World, detail, derivation.Input)
		beyond := viewRulesBeyondRow(loaded.World, detail, derivation.Rules)
		if beyond != "" && !hasItem {
			notUsed[derivation.Input] = beyond
			continue
		}
		values[derivation.Input] = make([]decisiontable.DecisionInputValue, detail.Len())
		if beyond != "" {
			for index := range reports {
				values[derivation.Input][index] = decisiontable.DecisionInputValue{State: decisiontable.DecisionValueNotFetched}
				reports[index] = append(reports[index], decisionDerivedReport{
					Input:     derivation.Input,
					Rules:     decisionDerivedRuleNames(derivation.Rules),
					Undecided: beyond,
				})
			}
			continue
		}
		if hasItem && viewReadReturned(detail, item) {
			stated[derivation.Input] = item
		}
		table.Derivations = append(table.Derivations, derivation)
	}
	if len(table.Derivations) == 0 {
		return values, reports, notUsed, nil
	}
	for index := range reports {
		row, err := detail.Row(index)
		if err != nil {
			return nil, nil, nil, err
		}
		_, derived, err := workspace.DeriveInputsFrom(loaded, table, row)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("decision %s, row %d: %w", table.Operator, index, err)
		}
		for _, input := range derived {
			if item, isStated := stated[input.Input]; isStated && input.Value != "" {
				held, err := row.ReadTruth(item)
				if err != nil {
					return nil, nil, nil, fmt.Errorf("decision %s, row %d, input %s: %w", table.Operator, index, input.Input, err)
				}
				carried := "NULL"
				if held.State == validationeval.ValuePresent {
					carried = strconv.FormatBool(held.Value)
				}
				if carried != input.Value {
					input.Undecided = fmt.Sprintf("its rules derive %s, but the Query returns %s in %s", input.Value, carried, item)
					input.Value = ""
				}
			}
			value := decisiontable.DecisionInputValue{State: decisiontable.DecisionValueNotFetched}
			if input.Value != "" {
				value = decisiontable.DecisionInputValue{State: decisiontable.DecisionValuePresent, Truth: input.Value == "true"}
			}
			values[input.Input][index] = value
			reports[index] = append(reports[index], decisionDerivedReport{
				Input:     input.Input,
				Rules:     decisionDerivedRuleNames(input.Rules),
				Value:     input.Value,
				Undecided: input.Undecided,
			})
		}
	}
	return values, reports, notUsed, nil
}

// viewReadReturned reports whether the read returned an item for every row. An
// item the Data declares but the Query did not return is held and not returned.
func viewReadReturned(detail *validationread.Detail, item core.CanonicalID) bool {
	for index := range detail.Len() {
		row, err := detail.Row(index)
		if err != nil {
			return false
		}
		if reading, err := row.ReadPresence(item); err != nil || reading.State == validationeval.ValueNotFetched {
			return false
		}
	}
	return true
}

// viewRulesBeyondRow says why the rules need more than one row of these, or
// returns "" when one row is all they read.
func viewRulesBeyondRow(world ir.World, detail *validationread.Detail, ruleIDs []core.CanonicalID) string {
	rules := map[core.CanonicalID]semantic.Validation{}
	var operators []semantic.Operator
	for _, namespace := range world.Semantics {
		for _, rule := range namespace.Validations {
			rules[rule.ID] = rule
		}
		operators = append(operators, namespace.Operators...)
	}
	for _, id := range ruleIDs {
		reads, err := semantic.ProjectRuleDirectReads(rules[id], operators)
		if err != nil {
			return fmt.Sprintf("what rule %s reads is not established: %v", id, err)
		}
		if reads.Relation != "" {
			return fmt.Sprintf("rule %s reads every row of %s", id, reads.Relation)
		}
		items := []core.CanonicalID{reads.Attribute, reads.Compared}
		for _, input := range reads.Inputs {
			if input.OfEachRow {
				return fmt.Sprintf("rule %s reads %s of every row", id, input.Attribute)
			}
			items = append(items, input.Attribute)
		}
		for _, item := range items {
			if item != "" && !detail.HoldsItem(item) {
				return fmt.Sprintf("rule %s reads %s, which is not an item of %s", id, item, detail.TargetData())
			}
		}
	}
	return ""
}

// viewDecisionInputOf states the one source an applied input was read from. A
// read of no row used no source for an input the table derives: which columns
// the Query returns is seen on the rows.
func viewDecisionInputOf(detail *validationread.Detail, table workspace.DecisionTable, name string, itemOf map[string]core.CanonicalID, notUsed map[string]string) destinationDecisionInput {
	if item, held := itemOf[name]; held {
		return destinationDecisionInput{Name: name, Item: item, DerivationNotUsed: notUsed[name]}
	}
	for _, derivation := range table.Derivations {
		if derivation.Input == name && detail.Len() != 0 {
			return destinationDecisionInput{Name: name, DerivedFrom: derivation.Rules}
		}
	}
	return destinationDecisionInput{Name: name}
}

// viewDecisionItem finds the Data item of the rows a decision input names.
//
// The input name is the author's word; the rows carry canonical identities. The
// lookup uses the Data the detail was built for, so a name that is not an item
// of that Data is not resolved rather than guessed from another Data.
func viewDecisionItem(world ir.World, detail *validationread.Detail, name string) (core.CanonicalID, bool) {
	// A decision input names an item by the author's word. The rows carry
	// identities, so the name is resolved against the Data the rows are records
	// of, and only an item those rows hold is offered. A name from another Data
	// is not this read's decision.
	for _, namespace := range world.Semantics {
		for _, data := range namespace.Data {
			if data.ID != detail.TargetData() {
				continue
			}
			for _, attribute := range data.Attributes {
				if attribute.Symbol == name && detail.HoldsItem(attribute.ID) {
					return attribute.ID, true
				}
			}
		}
	}
	return "", false
}

// errViewEnvironmentInput marks an -input the Contract Query cannot take. It
// is an argument error of the caller, not a failure of the read.
var errViewEnvironmentInput = errors.New("invalid -input")

// environmentHeaderSource uses the Contract Query input bindings and the
// selected source Data's storage declarations. Numeric-looking text is never
// converted to an integer unless its column explicitly declares int64.
func environmentHeaderSource(world ir.World, resolved driver.ResolvedHeaderDetailContractQuery, given map[string]string) (queryresult.MappedResult, error) {
	declared := resolved.Binding.Inputs
	if len(declared) == 0 {
		return queryresult.MappedResult{}, fmt.Errorf("the Contract Query does not declare a source input binding")
	}
	source := queryresult.MappedResult{Rows: [][]any{{}}}
	names := make([]string, 0, len(declared))
	for _, input := range declared {
		if input.Input == "" || input.SourceAttribute == "" || slices.Contains(names, string(input.Input)) {
			return queryresult.MappedResult{}, fmt.Errorf("the Contract Query source input binding is incomplete or duplicated")
		}
		names = append(names, string(input.Input))
	}
	for _, input := range declared {
		raw, ok := given[string(input.Input)]
		if !ok || raw == "" {
			return queryresult.MappedResult{}, fmt.Errorf("the Contract Query needs -input %s=<value>; its inputs are %s", input.Input, strings.Join(names, ", "))
		}
		value, err := environmentHeaderInputValue(world, resolved.Database.ID, resolved.Relation.Source.ID, input.SourceAttribute, raw)
		if err != nil {
			return queryresult.MappedResult{}, fmt.Errorf("cannot read -input %s: %w", input.Input, err)
		}
		source.Columns = append(source.Columns, queryresult.Column{Raw: string(input.Input), Attribute: input.SourceAttribute})
		source.Rows[0] = append(source.Rows[0], value)
	}
	for name := range given {
		if !slices.Contains(names, name) {
			return queryresult.MappedResult{}, fmt.Errorf("-input %s is not an input of the Contract Query; its inputs are %s", name, strings.Join(names, ", "))
		}
	}
	return source, nil
}

// environmentHeaderInputValue does not use the appearance of a literal to
// select its Go type. A physical int64 column gives an explicit conversion
// rule; text-like and unknown storage retain the original string. Conversion
// failure is reported rather than silently changing or truncating the input.
func environmentHeaderInputValue(world ir.World, databaseID, dataID, attributeID core.CanonicalID, raw string) (any, error) {
	found := false
	var storage persistence.StorageType
	for _, mapping := range world.Persistence {
		if mapping.Database != databaseID || mapping.SemanticData != dataID {
			continue
		}
		for _, column := range mapping.Columns {
			if column.Attribute != attributeID {
				continue
			}
			if found {
				return nil, fmt.Errorf("source attribute %s has multiple persistence column mappings", attributeID)
			}
			found = true
			storage = column.Storage
		}
	}
	if !found {
		// An external source need not declare physical storage. Keep the
		// input as written; a SQL/provider boundary may reject its type.
		return raw, nil
	}
	switch storage {
	case persistence.StorageInt64:
		number, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("source attribute %s needs an int64 value", attributeID)
		}
		return number, nil
	case persistence.StorageDate:
		// A date input is a calendar day, not an arbitrary string. Section 7
		// fixes its spelling as YYYY-MM-DD; the provider binds the written text
		// to the date column, so validation belongs here rather than in a
		// provider-specific error after the command has started.
		if _, err := semantic.ParseCalendarDate(raw); err != nil {
			return nil, fmt.Errorf("source attribute %s needs a calendar date: %w", attributeID, err)
		}
		return raw, nil
	case persistence.StorageBoolean:
		// A truth input is written the way the reader accepts it: the text
		// `true` or `false`. Refusing anything else here keeps the provider
		// from receiving a value the rule could not decide (section 8.4).
		switch raw {
		case "true":
			return true, nil
		case "false":
			return false, nil
		}
		return nil, fmt.Errorf("source attribute %s needs the truth true or false, not %q", attributeID, raw)
	case persistence.StorageVarchar, persistence.StorageText, persistence.StorageDateTimeTZ,
		persistence.StorageDecimal, persistence.StorageJSON:
		return raw, nil
	default:
		return nil, fmt.Errorf("source attribute %s has unsupported storage type %s", attributeID, storage)
	}
}

// environmentRowKey returns the primary key the persistence mapping of data
// in database declares. A row is pointed to by that key in the result, so a
// Data without exactly one mapping with a primary key is refused rather
// than pointed to by its position.
func environmentRowKey(world ir.World, database, data core.CanonicalID) ([]core.CanonicalID, error) {
	var key []core.CanonicalID
	found := 0
	for _, mapping := range world.Persistence {
		if mapping.Database == database && mapping.SemanticData == data {
			key = mapping.PrimaryKey
			found++
		}
	}
	if found != 1 || len(key) == 0 {
		return nil, fmt.Errorf("Data %s needs exactly one persistence mapping with a primary key in database %s to point to its rows; found %d", data, database, found)
	}
	return key, nil
}

func environmentRowKeyValue(attributes map[core.CanonicalID]any, key []core.CanonicalID) (string, error) {
	parts := make([]string, 0, len(key))
	for _, attribute := range key {
		value, held := attributes[attribute]
		if !held || value == nil {
			return "", fmt.Errorf("the Contract Query did not return the key attribute %s", attribute)
		}
		parts = append(parts, fmt.Sprint(value))
	}
	if len(parts) == 1 {
		return parts[0], nil
	}
	// JSON preserves the individual components: ["a/b","c"] differs from
	// ["a","b/c"]. Delimiter concatenation would collapse these keys.
	encoded, err := json.Marshal(parts)
	if err != nil {
		return "", fmt.Errorf("cannot encode a composite row key: %w", err)
	}
	return string(encoded), nil
}
