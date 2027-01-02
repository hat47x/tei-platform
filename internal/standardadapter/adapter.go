// Package standardadapter turns a derived write operation's execution binding
// into a real database write, without a hand-written adapter per capability.
//
// The design record it implements is
// plan/design/DERIVED_CRUD_OPERATION_DESIGN_2026-11.md, section
// "W5とW7の間に残る隙間". That section measured the gap precisely: the
// derivation names a binding, driver.Resolver.InvokeCapability accepts an
// application plus capability identity (no Pattern), and the SQL builders
// already exist in production code (internal/database/sqlgen/{postgres,sqlite})
// - but no production Adapter existed, so every write stayed unbound outside a
// test or a tool hard-wired to one fixture.
//
// This package supplies that Adapter. It does one thing: given the World, a
// database handle, and a dialect, it resolves the Persistence Mapping of the
// Data the binding's effect names, maps the caller's input onto the columns the
// mapping actually declares, and issues one INSERT or UPDATE inside a
// transaction.
//
// What it deliberately does NOT do:
//
//   - It does not decide which capability a binding belongs to. That is
//     realization.ResolveCustomGoBinding's job, and the Host supplies it.
//   - It does not invent a column. An input the mapping does not store is
//     refused, so a typo cannot silently write a value the model never declared.
//   - It does not add concurrency control the contract did not derive. An
//     expected-state update is expressed as a WHERE condition on the current
//     value, because that is what `concurrency: expected-state` means. A version
//     is compared and advanced only when the mapping declares one (version.go).
//   - It does not grant authority. A successful write here is an implementation
//     result; Meaning acceptance and Grant stay with their owners.
package standardadapter

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	_ "github.com/jackc/pgx/v5/stdlib"
	"slices"
	"strings"
	"time"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/database/sqlgen"
	postgresdialect "tei/internal/database/sqlgen/postgres"
	"tei/internal/detaildigest"
	"tei/internal/failure"
	"tei/internal/ir"
	"tei/internal/operations"
	"tei/internal/saveunit"
	"tei/internal/semantic"
	"tei/internal/semantic/capabilityinvoke"
)

// Dialect is the SQL builder this adapter uses. It is the production dialect of
// the database the Host selected; the adapter does not choose a provider.
//
// IsUniqueViolation belongs to the dialect because the provider, not this
// adapter, is what knows how a rejected duplicate is reported. Asking the
// dialect keeps the adapter provider-neutral.
type Dialect interface {
	Insert(ctx context.Context, opts sqlgen.InsertOptions) (sqlgen.SQL, error)
	Update(ctx context.Context, opts sqlgen.UpdateOptions) (sqlgen.SQL, error)
	IsUniqueViolation(err error) bool
	// PlaceholderStyle is what the adapters that write their own statements
	// (the collection adapter) read to bind runtime parameters in the provider's
	// form: a statement built with the wrong style fails at execution, not at
	// composition, and the difference is the provider's, not the caller's.
	PlaceholderStyle() sqlgen.PlaceholderStyle
}

// Outcome vocabulary this adapter can report.
//
// These words are NOT business meaning the adapter may choose. A capability
// declares its own outcome vocabulary (`outcome created sales.order`), and
// capabilityinvoke refuses a result whose word the declaration does not carry.
// The real reference fixture makes the distinction concrete: its update
// capability declares `cancelled`, not `updated`. An adapter that hard-coded its
// own word would therefore fail at the point where it matters most - inside the
// execution chain - while passing every direct call.
//
// So the words below are only defaults. Invoke checks each word against the
// capability's declaration and refuses when the model states a different one,
// naming the mismatch instead of emitting a word nothing accepted.
const (
	OutcomeCreated   core.LocalName = "created"
	OutcomeUpdated   core.LocalName = "updated"
	OutcomeConflict  core.LocalName = "conflict"
	OutcomeDuplicate core.LocalName = "duplicate"
)

// Outcomes is the vocabulary a Host configures for this adapter. A deployment
// whose capability contract names different words sets them here rather than
// editing the package. An unset field keeps its default.
type Outcomes struct {
	Created   core.LocalName
	Updated   core.LocalName
	Conflict  core.LocalName
	Duplicate core.LocalName
}

// withDefaults fills the unset words with the package defaults, so a Host that
// only needs to change one word does not have to restate the others.
func (o Outcomes) withDefaults() Outcomes {
	if o.Created == "" {
		o.Created = OutcomeCreated
	}
	if o.Updated == "" {
		o.Updated = OutcomeUpdated
	}
	if o.Conflict == "" {
		o.Conflict = OutcomeConflict
	}
	if o.Duplicate == "" {
		o.Duplicate = OutcomeDuplicate
	}
	return o
}

// Adapter executes one derived write capability against a real database.
//
// World supplies the Persistence Mapping; Writer is the Host's own write
// connection (a read-only handle cannot serve it, and this adapter does not
// open one). Dialect must match the database; passing the PostgreSQL dialect
// against SQLite is a configuration error the statement will surface, not a
// fallback.
type Adapter struct {
	World   ir.World
	Writer  *sql.DB
	Dialect Dialect
	// Database narrows a Data to one Database when the same semantic Data is
	// stored more than once. Empty means "the unique mapping for the Data",
	// and ambiguity is refused rather than guessed.
	Database core.CanonicalID
	// OutcomeWords is the vocabulary this deployment's capabilities declare.
	// Unset words default to the package constants.
	OutcomeWords Outcomes
}

// New builds an adapter and fails closed on a missing dependency, so a Host
// cannot compose an adapter that silently does nothing.
func New(world ir.World, writer *sql.DB, dialect Dialect, database core.CanonicalID) (*Adapter, error) {
	if writer == nil {
		return nil, errors.New("standard adapter requires a write connection")
	}
	if dialect == nil {
		return nil, errors.New("standard adapter requires a SQL dialect")
	}
	if len(world.Persistence) == 0 {
		return nil, errors.New("standard adapter requires a World with persistence mappings")
	}
	return &Adapter{World: world, Writer: writer, Dialect: dialect, Database: database}, nil
}

// OpenPostgres opens the PostgreSQL pool a Host writes through.
//
// It lives here, in the root module, rather than in a Host that imports the
// package: the Studio is a nested module whose go.mod does not list the driver,
// and a Host should not have to add a database dependency just to pass a DSN
// through. The pool is checked with a Ping before it is returned, so a
// misconfigured DSN fails where the Host composes it instead of at the first
// write.
//
// The caller owns the returned pool and must close it.
func OpenPostgres(ctx context.Context, dsn string) (*sql.DB, error) {
	if dsn == "" {
		return nil, errors.New("opening the write database requires a DSN")
	}
	pool, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("open the write database: %w", err)
	}
	if err := pool.PingContext(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("connect to the write database: %w", err)
	}
	return pool, nil
}

// PostgresDialect is the dialect a PostgreSQL-backed Host uses. It is a
// function rather than a package variable so a caller cannot mutate a shared
// builder.
func PostgresDialect() Dialect { return postgresdialect.NewDialect() }

// Invoke is the capabilityinvoke.Adapter entry point. It reads the effect the
// capability declares (create or update), resolves the mapping of the Data the
// effect names, and writes one row.
//
// A business refusal (duplicate key, stale expected state) is a
// capabilityinvoke.BusinessResult: the operation completed and answered. A
// connection, mapping or statement failure is an error: the operation did not
// complete and its effect is unknown to this adapter.
func (a *Adapter) Invoke(ctx context.Context, capability core.CanonicalID, input any) (capabilityinvoke.BusinessResult, error) {
	if a == nil || a.Writer == nil || a.Dialect == nil {
		return capabilityinvoke.BusinessResult{}, errors.New("standard adapter is not composed")
	}
	declaration, err := a.declarationOf(capability)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	if declaration.Effect == nil {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("capability %s declares no effect; the adapter has nothing to write", capability)
	}
	effect := *declaration.Effect
	mapping, err := a.mappingFor(effect.Data)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	values, ok := input.(map[string]any)
	if !ok || len(values) == 0 {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("standard adapter needs a map[string]any input for %s", capability)
	}
	words := a.OutcomeWords.withDefaults()

	switch effect.Kind {
	case semantic.DataEffectCreate:
		return a.create(ctx, declaration, mapping, values, words)
	case semantic.DataEffectUpdate:
		return a.update(ctx, declaration, mapping, values, words)
	default:
		// delete is a declared effect kind the derivation does not produce
		// today. Refusing it here is honest: this adapter has no delete
		// statement and will not pretend the write happened.
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("standard adapter does not implement effect %q for %s", effect.Kind, capability)
	}
}

// effectOf reads the effect the capability declares, so the adapter writes only
// what that capability says it intends. A capability with no effect is refused:
// there is nothing to write, and guessing create-or-update from the input would
// invent an intent the model never stated.
func (a *Adapter) effectOf(capability core.CanonicalID) (semantic.DataEffect, error) {
	declaration, err := a.declarationOf(capability)
	if err != nil {
		return semantic.DataEffect{}, err
	}
	if declaration.Effect == nil {
		return semantic.DataEffect{}, fmt.Errorf("capability %s declares no effect; the adapter has nothing to write", capability)
	}
	return *declaration.Effect, nil
}

// declarationOf returns the Capability a binding names. Resolution is exact: the
// adapter does not pick the first similarly-named capability, because writing
// under the wrong declaration would apply an intent nobody stated.
//
// It also refuses a capability whose declaration this adapter cannot honour.
// That check belongs here rather than at the write because a save_collection
// capability states requirements on the BINDING, and a single-row writer is the
// wrong binding for it:
//
//   - `detailGuard digest` requires the caller to state the digest of the detail
//     set it read, and the save applies only while that set is unchanged. This
//     adapter writes one row and never reads a detail set, so it cannot compare
//     a digest and would silently overwrite a concurrent change.
//   - `receipt required` requires the binding to carry an operation identity and
//     a confirmed-result record a later retry can consult. This adapter records
//     neither, so a retry would resend a write it cannot prove happened.
//
// Refusing is the honest answer: the model asked for a guarantee this adapter
// does not provide. A deployment that needs save_collection supplies a binding
// that implements those requirements.
func (a *Adapter) declarationOf(capability core.CanonicalID) (semantic.Capability, error) {
	for _, namespace := range a.World.Semantics {
		for _, candidate := range namespace.Capabilities {
			if candidate.ID != capability {
				continue
			}
			if candidate.DetailGuard != "" {
				return semantic.Capability{}, fmt.Errorf(
					"capability %s declares detailGuard %q, which requires the binding to compare a detail-set digest; this single-row adapter does not read a detail set",
					candidate.ID, candidate.DetailGuard)
			}
			if candidate.Receipt != "" {
				return semantic.Capability{}, fmt.Errorf(
					"capability %s declares receipt %q, which requires the binding to record an operation identity and a confirmed result; this adapter records neither",
					candidate.ID, candidate.Receipt)
			}
			return candidate, nil
		}
	}
	return semantic.Capability{}, fmt.Errorf("capability %s is not declared in this World", capability)
}

// declaredOutcome picks the word this adapter will answer with, and refuses when
// the capability does not declare it.
//
// This is the check that keeps the adapter from inventing business meaning. The
// reference fixture is the proof it matters: its update capability declares
// `cancelled`, while an adapter with a hard-coded vocabulary would answer
// `updated` and be refused by capabilityinvoke inside the execution chain - the
// one place a Host cannot recover from. Checking at the adapter makes the
// mismatch a clear configuration error instead.
//
// When the capability declares no outcomes at all, the word is returned
// unchecked: the surrounding capabilityinvoke still refuses a capability with no
// result contract, so an undeclared capability cannot silently pass.
func (a *Adapter) declaredOutcome(declaration semantic.Capability, configured, fallback core.LocalName) (core.LocalName, error) {
	if configured == "" {
		configured = fallback
	}
	if len(declaration.Outcomes) == 0 {
		return configured, nil
	}
	for _, outcome := range declaration.Outcomes {
		if outcome.Name == configured {
			return configured, nil
		}
	}
	return "", fmt.Errorf("capability %s does not declare outcome %q; its declared outcomes are %s (set Outcomes on this adapter or fix the declaration)",
		declaration.ID, configured, outcomeNames(declaration.Outcomes))
}

// outcomeNames lists the declared words in declaration order, for a message a
// reader can act on.
func outcomeNames(outcomes []semantic.Outcome) string {
	names := make([]string, 0, len(outcomes))
	for _, outcome := range outcomes {
		names = append(names, string(outcome.Name))
	}
	return strings.Join(names, ", ")
}

// mappingFor resolves the unique Persistence Mapping of one Data. When the
// caller narrowed to a Database, that Database must match; otherwise a second
// mapping for the same Data is refused rather than chosen by enumeration order.
func (a *Adapter) mappingFor(data core.CanonicalID) (persistence.Mapping, error) {
	var found persistence.Mapping
	count := 0
	for _, mapping := range a.World.Persistence {
		if mapping.SemanticData != data {
			continue
		}
		if a.Database != "" && mapping.Database != a.Database {
			continue
		}
		found = mapping
		count++
	}
	switch count {
	case 0:
		return persistence.Mapping{}, fmt.Errorf("semantic data %s has no persistence mapping in this World", data)
	case 1:
		return found, nil
	default:
		return persistence.Mapping{}, fmt.Errorf("semantic data %s has %d persistence mappings; name the Database to choose one", data, count)
	}
}

// create inserts one row. The columns are the ones the mapping declares and the
// input actually carries, in mapping order, so the statement does not depend on
// map iteration order.
func (a *Adapter) create(ctx context.Context, declaration semantic.Capability, mapping persistence.Mapping, values map[string]any, words Outcomes) (capabilityinvoke.BusinessResult, error) {
	// A row inserted under a key this adapter cannot address would be written under a different identity (#8563).
	if err := requirePrimaryKeyIdentity(a.World, mapping); err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	version, err := versionColumnOf(mapping)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	columns := make([]string, 0, len(mapping.Columns))
	args := make([]string, 0, len(mapping.Columns))
	bound := make(map[string]any, len(mapping.Columns))
	for _, column := range mapping.Columns {
		value, ok := values[string(column.Attribute)]
		if column.Column == version {
			if ok {
				return capabilityinvoke.BusinessResult{}, versionAsValueError(mapping)
			}
			value, ok = firstVersion, true
		}
		if !ok {
			// A column the caller did not supply is left to the database's
			// default. A required column with no value is the schema's
			// refusal, not this adapter's, so it is not silently filled.
			continue
		}
		boundValue, canonicalErr := canonicalAdapterValue(column, value)
		if canonicalErr != nil {
			return capabilityinvoke.BusinessResult{}, fmt.Errorf("bind %s.%s: %w", mapping.SemanticData, column.Column, canonicalErr)
		}
		columns = append(columns, column.Column)
		args = append(args, column.Column)
		bound[column.Column] = boundValue
	}
	if len(columns) == 0 {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("create of %s carries no value the persistence mapping stores", mapping.SemanticData)
	}

	// BOTH outcome words are checked BEFORE the write runs, for the same reason
	// the update path gives: a duplicate is only discovered while writing, so a
	// vocabulary mistake would otherwise surface after the row had already been
	// inserted and silently dropped.
	createdWord, err := a.declaredOutcome(declaration, words.Created, OutcomeCreated)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	duplicateWord, err := a.declaredOutcome(declaration, words.Duplicate, OutcomeDuplicate)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}

	statement, err := a.Dialect.Insert(ctx, sqlgen.InsertOptions{Table: mapping.Table, Columns: columns, Values: bound})
	if err != nil {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("build insert for %s: %w", mapping.Table, err)
	}
	if _, err := a.exec(ctx, statement, mapping, nil, bound); err != nil {
		if a.Dialect.IsUniqueViolation(err) {
			// A duplicate key is a declared business outcome, not a failure:
			// the operation completed and refused the second row.
			return capabilityinvoke.BusinessResult{
				Capability: declaration.ID, Mode: capabilityinvoke.ResultOutcome,
				Outcome: duplicateWord, Payload: map[string]any{"table": mapping.Table},
			}, nil
		}
		return capabilityinvoke.BusinessResult{}, err
	}
	return capabilityinvoke.BusinessResult{
		Capability: declaration.ID, Mode: capabilityinvoke.ResultOutcome,
		Outcome: createdWord, Payload: map[string]any{"table": mapping.Table, "columns": args},
	}, nil
}

// update changes the named columns of the row the business key identifies.
//
// The WHERE clause carries the primary key and the value the caller read for
// each column it changes, so a stale caller sees zero affected rows instead of
// overwriting a change it never read. That is the contract's
// `concurrency: expected-state` expressed as SQL rather than assumed. An input
// that leaves such a value out is refused, unless the mapping declares a version.
//
// WHAT IT MAY CHANGE is not "every column the caller sent". The operation contract
// derives an updateScope, and P-1127-02 requires the update to use only the
// operation's declared inputs. Two measured cases in the reference workspace
// differ: `roster.update.school.student` derives scope `[school.student.status]`,
// while `courses.update.school.student` derives NO scope at all
// (updateScope.derived=false with the reason "no required Contract of the target
// Datasource declares a writable attribute of this Data that the persistence
// mapping stores").
//
// Writing the second case's arbitrary columns would let a screen change a field
// the model never declared writable - exactly the silent widening the contract
// refuses to express. So when no scope is derived this adapter refuses the update
// instead of inferring one from the input.
func (a *Adapter) update(ctx context.Context, declaration semantic.Capability, mapping persistence.Mapping, values map[string]any, words Outcomes) (capabilityinvoke.BusinessResult, error) {
	// Before the scope: an ambiguous key derives no update operation, and "no
	// scope" would hide that reason.
	if err := requirePrimaryKeyIdentity(a.World, mapping); err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	scope, err := a.updateScopeForCapability(declaration.ID, mapping.SemanticData)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	if scope == nil || !scope.Derived {
		reason := "the operation contract derives no writable scope"
		if scope != nil && scope.Reason != "" {
			reason += ": " + scope.Reason
		}
		return capabilityinvoke.BusinessResult{}, fmt.Errorf(
			"capability %s updates %s, but %s; this adapter will not infer a write scope from the caller's input",
			declaration.ID, mapping.SemanticData, reason)
	}
	allowed := make(map[core.CanonicalID]bool, len(scope.Attributes))
	for _, attribute := range scope.Attributes {
		allowed[attribute] = true
	}

	version, err := versionColumnOf(mapping)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	if err := refuseUncomparedVersion(mapping, values); err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	assignments := map[string]any{}
	var changed []persistence.ColumnMapping
	var written []core.CanonicalID
	where, err := a.keyConditions(mapping, values)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	key := slices.Clone(where)
	if _, named := values[string(mapping.VersionAttribute)]; version != "" && named {
		return capabilityinvoke.BusinessResult{}, versionAsValueError(mapping)
	}
	for _, column := range mapping.Columns {
		value, ok := values[string(column.Attribute)]
		if !ok {
			continue
		}
		// The key identifies the row; changing it in the same statement is a
		// delete plus a create, which this adapter does not pretend to do.
		if isPrimaryKey(mapping, column.Attribute) {
			continue
		}
		// Only the derived scope may change. A column outside it is refused rather
		// than silently dropped, because dropping would report success for a write
		// the caller asked for and did not get.
		if !allowed[column.Attribute] {
			return capabilityinvoke.BusinessResult{}, fmt.Errorf(
				"update of %s names %s, which the derived update scope does not include (scope: %s)",
				mapping.SemanticData, column.Attribute, scopeAttributesText(scope.Attributes))
		}
		// The contract does not offer an immutable attribute as an input, so naming
		// one is refused without reading the stored value.
		if declaredImmutable(a.World, mapping.SemanticData, column.Attribute) {
			return capabilityinvoke.BusinessResult{}, fmt.Errorf("update of %s names %s, which is declared immutable", mapping.SemanticData, column.Attribute)
		}
		boundValue, canonicalErr := canonicalAdapterValue(column, value)
		if canonicalErr != nil {
			return capabilityinvoke.BusinessResult{}, fmt.Errorf("bind %s.%s: %w", mapping.SemanticData, column.Column, canonicalErr)
		}
		assignments[column.Column] = boundValue
		changed = append(changed, column)
		written = append(written, column.Attribute)
	}
	for attribute, value := range values {
		if !isExpectedStateName(attribute) {
			continue
		}
		column, ok := columnMappingForAttribute(mapping, core.CanonicalID(trimExpectedPrefix(attribute)))
		if !ok {
			return capabilityinvoke.BusinessResult{}, fmt.Errorf("expected state names %s, which mapping %s does not store", attribute, mapping.ID)
		}
		if value == nil {
			// The caller read no value; "= NULL" would never match that row.
			where = append(where, sqlgen.Condition{Column: column.Column, Operator: "IS NULL"})
			continue
		}
		boundValue, canonicalErr := expectedAdapterValue(column, value)
		if canonicalErr != nil {
			return capabilityinvoke.BusinessResult{}, fmt.Errorf("bind expected %s: %w", attribute, canonicalErr)
		}
		where = append(where, sqlgen.Condition{Column: column.Column, Operator: "=", Value: boundValue})
	}
	if len(assignments) == 0 {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("update of %s names no column to change", mapping.SemanticData)
	}
	if missing := operations.UnstatedReads(mapping, written, func(attribute core.CanonicalID) bool {
		_, stated := values[expectedStateName+string(attribute)]
		return stated
	}); len(missing) > 0 {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("update of %s does not state the value read for %s; name it as %s<attribute>, with null for no value",
			mapping.SemanticData, scopeAttributesText(missing), expectedStateName)
	}
	if version != "" {
		// The WHERE clause pins the stored version to the one the caller read, so
		// that value plus one is the stored value plus one.
		read, err := statedVersion(mapping, values)
		if err != nil {
			return capabilityinvoke.BusinessResult{}, err
		}
		where = append(where, sqlgen.Condition{Column: version, Operator: "=", Value: read})
		assignments[version] = read + 1
	}

	// BOTH outcome words are checked BEFORE the write runs. The adapter can
	// finish either way - a row may match or not - so validating only the word it
	// happens to need afterwards would let an undeclared vocabulary be discovered
	// after the row already changed. That was a real defect: a misplaced word
	// refused the answer while the write had already applied.
	updatedWord, err := a.declaredOutcome(declaration, words.Updated, OutcomeUpdated)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	conflictWord, err := a.declaredOutcome(declaration, words.Conflict, OutcomeConflict)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}

	if version != "" {
		held, err := a.rowHolds(ctx, mapping.Table, changed, assignments, where)
		if err != nil {
			return capabilityinvoke.BusinessResult{}, err
		}
		if held {
			return capabilityinvoke.BusinessResult{
				Capability: declaration.ID, Mode: capabilityinvoke.ResultOutcome,
				Outcome: updatedWord, Payload: map[string]any{"table": mapping.Table, "affected": int64(0)},
			}, nil
		}
	}

	statement, err := a.Dialect.Update(ctx, sqlgen.UpdateOptions{Table: mapping.Table, Assignments: assignments, Where: where})
	if err != nil {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("build update for %s: %w", mapping.Table, err)
	}
	affected, err := a.exec(ctx, statement, mapping, key, assignments)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	if affected == 0 {
		// Zero rows means the key is gone or the expected value moved. Both are
		// the caller's stale state, and the outcome names it without guessing
		// which one the database can prove.
		return capabilityinvoke.BusinessResult{
			Capability: declaration.ID, Mode: capabilityinvoke.ResultOutcome,
			Outcome: conflictWord, Payload: map[string]any{"table": mapping.Table},
		}, nil
	}
	return capabilityinvoke.BusinessResult{
		Capability: declaration.ID, Mode: capabilityinvoke.ResultOutcome,
		Outcome: updatedWord, Payload: map[string]any{"table": mapping.Table, "affected": affected},
	}, nil
}

// rowHolds reports whether the row the conditions name already stores every value
// of the update. Such an update is answered without a write, so the version stays
// and nobody else's read becomes stale. It needs no lock: the conditions carry the
// version, and a writer that comes later is judged by its own statement.
func (a *Adapter) rowHolds(ctx context.Context, table string, changed []persistence.ColumnMapping, sent map[string]any, where []sqlgen.Condition) (bool, error) {
	names := make([]string, len(changed))
	columns := make([]detaildigest.Column, len(changed))
	values := make([]any, len(changed))
	for i, column := range changed {
		names[i], columns[i], values[i] = column.Column, digestColumnOf(column), sent[column.Column]
	}
	conditions := make([]string, 0, len(where))
	args := make([]any, 0, len(where))
	for _, condition := range where {
		if condition.Operator == "IS NULL" || condition.Operator == "IS NOT NULL" {
			conditions = append(conditions, condition.Column+" "+condition.Operator)
			continue
		}
		placeholder, err := placeholderAt(a.Dialect, len(args)+1)
		if err != nil {
			return false, err
		}
		conditions = append(conditions, condition.Column+" "+condition.Operator+" "+placeholder)
		args = append(args, condition.Value)
	}
	held, err := detaildigest.RowHolds(ctx, a.Writer, table+" WHERE "+strings.Join(conditions, " AND "), names, columns, values, args...)
	if err != nil {
		return false, fmt.Errorf("compare the update with the stored row of %s: %w", table, failureAtStatement(err))
	}
	return held, nil
}

func declaredImmutable(world ir.World, data, attribute core.CanonicalID) bool {
	for _, namespace := range world.Semantics {
		for _, candidate := range namespace.Data {
			if candidate.ID != data {
				continue
			}
			for _, declared := range candidate.Attributes {
				if declared.ID == attribute {
					return declared.Immutable
				}
			}
		}
	}
	return false
}

// updateScopeForCapability finds the operation contract bound to this capability
// and returns its derived update scope.
//
// The binding is what links the two: the contract carries `binding`, so the
// operation whose binding is this capability is the one whose scope governs this
// write. Several operations can share one capability (three applications in the
// reference workspace bind `school.student.save`), and they may derive different
// scopes - `roster` derives one, `courses` does not. Therefore this resolves the
// NARROWEST derived scope across all operations bound to the capability: a write
// that satisfies the strictest caller cannot widen another caller's contract.
//
// A capability bound to no operation returns nil. One whose operations all
// derive no scope, or any of whose bound operations has no buildable contract
// (ambiguous even if another operation derives a scope), returns a scope with Derived=false whose Reason says why
// (including a contract that could not be built), so the caller refuses with
// the real cause rather than inventing a scope.
func (a *Adapter) updateScopeForCapability(capability, data core.CanonicalID) (*operations.UpdateScope, error) {
	var narrowest *operations.UpdateScope
	var reasons []string
	unbuildable := false
	for _, app := range a.World.Applications {
		surface := operations.DeriveOperationSurface(a.World, string(app.ID))
		// A suppressed update has no operation to visit below. Do not let a
		// successful contract in another application hide that refusal (#8872).
		for _, gap := range surface.Gaps {
			if gap.Kind == "update" && gap.Target == string(data) && gap.Reason == "conflict" {
				unbuildable = true
				reasons = append(reasons, fmt.Sprintf("operation %s.update.%s: %s", app.ID, data, gap.Detail))
			}
		}
		for i := range surface.Operations {
			operation := surface.Operations[i]
			if operation.Binding != string(capability) {
				continue
			}
			contract, err := operations.BuildOperationContract(a.World, app.ID, core.CanonicalID(operation.ID))
			if err != nil {
				// A contract that cannot be built is not a licence to write: the
				// scope is unknown, and an unknown scope is treated as none. The
				// error is kept so the refusal can name it, and it makes the whole
				// capability ambiguous even when another operation derives a scope.
				unbuildable = true
				reasons = append(reasons, fmt.Sprintf("operation %s: %v", operation.ID, err))
				continue
			}
			if contract.UpdateScope == nil || !contract.UpdateScope.Derived {
				if contract.UpdateScope != nil && contract.UpdateScope.Reason != "" {
					reasons = append(reasons, fmt.Sprintf("operation %s: %s", operation.ID, contract.UpdateScope.Reason))
				}
				continue
			}
			if narrowest == nil || len(contract.UpdateScope.Attributes) < len(narrowest.Attributes) {
				narrowest = contract.UpdateScope
			}
		}
	}
	if (narrowest == nil || unbuildable) && len(reasons) > 0 {
		return &operations.UpdateScope{Reason: strings.Join(reasons, "; ")}, nil
	}
	return narrowest, nil
}

// scopeAttributesText lists the scope for a message a reader can act on.
func scopeAttributesText(attributes []core.CanonicalID) string {
	if len(attributes) == 0 {
		return "(none)"
	}
	names := make([]string, 0, len(attributes))
	for _, attribute := range attributes {
		names = append(names, string(attribute))
	}
	return strings.Join(names, ", ")
}

// UnsupportedKeyError refuses a write whose identifying key this adapter cannot
// execute. It only addresses a row by the physical primary key, and replacing
// the contract's key with that would write under a different identity (#8563).
type UnsupportedKeyError struct{ Message string }

func (e *UnsupportedKeyError) Error() string                  { return e.FailureCode() + ": " + e.Message }
func (e *UnsupportedKeyError) FailureCode() string            { return "unsupported" }
func (e *UnsupportedKeyError) FailureMessage() string         { return e.Message }
func (e *UnsupportedKeyError) FailureCause() error            { return nil }
func (e *UnsupportedKeyError) Kind() failure.Kind             { return failure.BusinessRejection }
func (e *UnsupportedKeyError) Retryable() failure.RetryPolicy { return failure.NotRetryable }
func (e *UnsupportedKeyError) HasEffectUnknown() bool         { return false }

var _ failure.Failure = (*UnsupportedKeyError)(nil)

// requirePrimaryKeyIdentity refuses a mapping whose contract key
// (operations.RecordKey) is not its physical primary key.
func requirePrimaryKeyIdentity(world ir.World, mapping persistence.Mapping) error {
	data := semantic.Data{ID: mapping.SemanticData}
	for _, namespace := range world.Semantics {
		for _, candidate := range namespace.Data {
			if candidate.ID == mapping.SemanticData {
				data = candidate
			}
		}
	}
	key, err := operations.RecordKey(data, mapping)
	if err != nil {
		return &UnsupportedKeyError{Message: err.Error()}
	}
	primary := slices.Clone(mapping.PrimaryKey)
	slices.Sort(key)
	slices.Sort(primary)
	if !slices.Equal(key, primary) {
		return &UnsupportedKeyError{Message: fmt.Sprintf(
			"%s is identified by (%s), which is not the primary key (%s) of mapping %s",
			data.ID, joinIDs(key), joinIDs(primary), mapping.ID)}
	}
	return nil
}

// keyConditions builds the WHERE clause from the mapping's primary key.
func (a *Adapter) keyConditions(mapping persistence.Mapping, values map[string]any) ([]sqlgen.Condition, error) {
	if len(mapping.PrimaryKey) == 0 {
		return nil, fmt.Errorf("persistence mapping %s declares no primary key; an update cannot identify one row", mapping.ID)
	}
	conditions := make([]sqlgen.Condition, 0, len(mapping.PrimaryKey))
	for _, attribute := range mapping.PrimaryKey {
		column, ok := columnForAttribute(mapping, attribute)
		if !ok {
			return nil, fmt.Errorf("primary key attribute %s has no column in %s", attribute, mapping.ID)
		}
		value, ok := values[string(attribute)]
		if !ok {
			return nil, fmt.Errorf("update of %s does not carry primary key %s", mapping.SemanticData, attribute)
		}
		conditions = append(conditions, sqlgen.Condition{Column: column, Operator: "=", Value: value})
	}
	return conditions, nil
}

// canonicalAdapterValue returns the value the single-row adapter binds for one
// column. A calendar day and a moment are canonicalized by the same definition
// as the detail-set digest: the connection's DateStyle or TimeZone must not
// decide what a value means. Other storages keep the caller's value unchanged.
// The primary-key conditions and the version preconditions do not go through
// this helper; their accepted spellings stay unchanged.
func canonicalAdapterValue(column persistence.ColumnMapping, value any) (any, error) {
	switch column.Storage {
	case persistence.StorageDate, persistence.StorageDateTimeTZ:
		canonical, err := canonicalInputValue(column, value)
		// A time.Time day is held to the years a caller may write, as a text
		// day is: its canonical text is read once more.
		if err == nil && canonical != nil && column.Storage == persistence.StorageDate {
			canonical, err = canonicalInputValue(column, *canonical)
		}
		if err != nil {
			return nil, &unreadableValueError{storage: column.Storage, cause: err}
		}
		if canonical == nil {
			return nil, nil
		}
		return *canonical, nil
	default:
		return value, nil
	}
}

// unreadableValueError refuses a day or a moment before any statement is sent.
// It keeps the answer the database's own refusal of such a value gets (#8350),
// so an entrance does not report an unsent write as one of unknown effect.
// An entrance publishes its text, so the text names the form and not the value.
type unreadableValueError struct {
	storage persistence.StorageType
	cause   error
}

func (e *unreadableValueError) Error() string {
	if e.storage == persistence.StorageDate {
		return "the value is not a day written as YYYY-MM-DD"
	}
	return "the value is not a moment written with a time zone (RFC 3339)"
}
func (e *unreadableValueError) Unwrap() error                  { return e.cause }
func (e *unreadableValueError) FailureCode() string            { return "POSTGRES_VALUE_MALFORMED" }
func (e *unreadableValueError) FailureMessage() string         { return e.Error() }
func (e *unreadableValueError) FailureCause() error            { return e.cause }
func (e *unreadableValueError) Kind() failure.Kind             { return failure.BusinessRejection }
func (e *unreadableValueError) Retryable() failure.RetryPolicy { return failure.NotRetryable }
func (e *unreadableValueError) HasEffectUnknown() bool         { return false }

var _ failure.Failure = (*unreadableValueError)(nil)

// expectedAdapterValue is the value a stored column is compared with. A moment
// held as a time.Time means the same in every session, so a stored one before
// the years a caller may write is still compared (C01 8080713430). A text
// expected value keeps the canonical-moment rule; strings that do not name an
// in-range UTC instant are refused (C01 8081850818). A day is compared in every
// form it is read back in, as a save unit does, so a row can be corrected.
// Other storages keep the same canonicalization as a written value.
func expectedAdapterValue(column persistence.ColumnMapping, value any) (any, error) {
	instant, typed := value.(time.Time)
	if typed && column.Storage == persistence.StorageDateTimeTZ {
		return value, nil
	}
	if text, ok := value.(string); ok && column.Storage == persistence.StorageDate {
		if day, stored := saveunit.StoredDay(text); stored {
			return day, nil
		}
	}
	bound, err := canonicalAdapterValue(column, value)
	if err != nil && typed && column.Storage == persistence.StorageDate && instant.Year() <= saveunit.LastStoredYear {
		return value, nil // a stored day outside the years a caller may write
	}
	return bound, err
}

// exec runs one statement in its own transaction and reports how many rows it
// changed. The transaction is per call: the adapter does not hold a connection
// across calls and does not write a second Data. It first locks the header of a
// detail row whose set is compared; key is empty for a row that is created.
func (a *Adapter) exec(ctx context.Context, statement sqlgen.SQL, mapping persistence.Mapping, key []sqlgen.Condition, written map[string]any) (int64, error) {
	tx, err := a.Writer.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin write transaction: %w", err)
	}
	defer tx.Rollback()
	// SQLite has no row lock; its one writer at a time is the serialization.
	if _, locks := a.Dialect.(rowLockingDialect); locks {
		row := saveunit.DetailRowWrite{
			World: worldSemantics(a.World.Semantics), Mapping: mapping, MappingFor: a.mappingFor,
			Placeholder: func(n int) (string, error) { return placeholderAt(a.Dialect, n) }, Written: written,
		}
		for _, condition := range key {
			row.Key = append(row.Key, saveunit.ColumnValue{Column: condition.Column, Value: condition.Value})
		}
		if err := saveunit.LockGuardedHeaders(ctx, tx, row); err != nil {
			return 0, fmt.Errorf("lock the header of the row in %s: %w", mapping.Table, err)
		}
	}
	result, err := tx.ExecContext(ctx, statement.Statement, statement.Args...)
	if err != nil {
		return 0, fmt.Errorf("execute write on %s: %w", statement.Statement, failureAtStatement(err))
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("read affected rows: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit write: %w", failureAtCommit(err))
	}
	return affected, nil
}

type worldSemantics []semantic.Namespace

func (w worldSemantics) Semantics() []semantic.Namespace { return w }

func columnForAttribute(mapping persistence.Mapping, attribute core.CanonicalID) (string, bool) {
	for _, column := range mapping.Columns {
		if column.Attribute == attribute {
			return column.Column, true
		}
	}
	return "", false
}

// columnMappingForAttribute returns the whole declared column, not only its
// physical name, for code that also needs the storage type (key binding and
// canonicalization).
func columnMappingForAttribute(mapping persistence.Mapping, attribute core.CanonicalID) (persistence.ColumnMapping, bool) {
	for _, column := range mapping.Columns {
		if column.Attribute == attribute {
			return column, true
		}
	}
	return persistence.ColumnMapping{}, false
}

func isPrimaryKey(mapping persistence.Mapping, attribute core.CanonicalID) bool {
	for _, key := range mapping.PrimaryKey {
		if key == attribute {
			return true
		}
	}
	return false
}

// expectedStateName is the input key a caller uses to state the value it read.
// It is one fixed prefix so a screen, a CLI and a binding ask for the same thing.
const expectedStateName = "expected:"

func isExpectedStateName(name string) bool {
	return len(name) > len(expectedStateName) && name[:len(expectedStateName)] == expectedStateName
}

func trimExpectedPrefix(name string) string {
	if !isExpectedStateName(name) {
		return name
	}
	return name[len(expectedStateName):]
}
