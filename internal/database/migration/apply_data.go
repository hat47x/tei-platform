package migration

import (
	"context"
	"fmt"
	"strings"

	"tei/internal/database/schemadiff"
	"tei/internal/environment"
)

// A migration Definition may carry three kinds of step: schema, data and
// verify. The PostgreSQL apply boundary used to read only the schema steps and
// to discard the other two, so a Definition that declared a backfill applied
// its DDL and reported success without ever running the data step or checking
// the verify step (#5877, #4125).
//
// This file is the data and verify half of the apply boundary. The schema half
// stays in postgres_apply.go, where it keeps its own destructive readiness and
// fresh-observation checks.

// MigrationStatementExecutor runs one statement outside the schema-change
// boundary. The data and verify phases deliberately use a separate executor
// from PostgresStatementExecutor: a backfill and a verification query are not
// schema changes, and a caller that only holds a schema-execution grant must
// not be able to run them by accident.
type MigrationStatementExecutor func(context.Context, string) (int64, error)

// MigrationQueryFunc reads one value from the database. It exists so the
// verify phase can compare a measured number with a declared expectation
// without a second SQL dialect: the SQL says how to count, this function says
// how to read.
type MigrationQueryFunc func(context.Context, string) (int64, error)

// DataStepOutcome records what one data or verify step did.
type DataStepOutcome struct {
	// Step is the 1-based position of the step in the Definition, so two steps
	// with the same description stay distinguishable.
	Step int `json:"step"`
	// Kind is "data" or "verify".
	Kind StepKind `json:"kind"`
	// Provider is the SQLStep's provider. It is recorded so a reader can see
	// which dialect the statement was written for.
	Provider environment.DatabaseProvider `json:"provider,omitempty"`
	// Description is copied from the step; it is prose, not a contract.
	Description string `json:"description,omitempty"`
	// Declarations repeats the properties the step declared (idempotent,
	// batch <n>, reversible). An empty struct means the step declared nothing,
	// which is not the same claim as "the write is safe to repeat".
	Declarations DataStepDeclarations `json:"declarations,omitempty"`
	// StatementsRun is the number of statements executed for a data step.
	StatementsRun int `json:"statementsRun,omitempty"`
	// RowsAffected is the sum of the executor's reported row counts. It is an
	// observation, not a proof that the intended rows are the ones written.
	RowsAffected int64 `json:"rowsAffected,omitempty"`
	// Measured is the number a verify step read.
	Measured int64 `json:"measured,omitempty"`
	// Satisfied is set by a verify step: it says whether the measured number
	// matched the declared expectation. It is false for a data step.
	Satisfied bool `json:"satisfied,omitempty"`
}

// DataStepRefusal explains why a data or verify step was not run.
type DataStepRefusal struct {
	Step   int      `json:"step"`
	Kind   StepKind `json:"kind"`
	Reason string   `json:"reason"`
}

// DataApplyReport is the result of ApplyDataSteps. It always says which steps
// ran and which did not, so an empty report is never read as "the data steps
// succeeded".
type DataApplyReport struct {
	Database string            `json:"database"`
	Outcomes []DataStepOutcome `json:"outcomes,omitempty"`
	Refused  []DataStepRefusal `json:"refused,omitempty"`
	// Ran is the number of data steps executed and the number of verify steps
	// that were checked.
	DataStepsRun   int `json:"dataStepsRun"`
	VerifyStepsRun int `json:"verifyStepsRun"`
}

// ApplyDataSteps runs the data steps and checks the verify steps of one
// migration Definition, in Definition order.
//
// Refusals are reported, never skipped silently:
//
//   - A data or verify step whose provider differs from the boundary's
//     provider is refused; this function does not translate SQL.
//   - A data or verify step with an empty Source is refused.
//   - A verify step with no expected count is refused: a check with nothing to
//     compare against is not a check.
//
// A refusal is returned as an error after every earlier step has run; the
// report is returned either way, so a caller can see what did happen. The
// function does not roll back: a data step is a business-data write, and
// undoing it is the Definition's declared recovery strategy, not this
// boundary's guess.
func ApplyDataSteps(ctx context.Context, definition Definition, provider environment.DatabaseProvider, execute MigrationStatementExecutor, query MigrationQueryFunc) (DataApplyReport, error) {
	report := DataApplyReport{Database: string(definition.Database)}

	dataSteps := 0
	for _, step := range definition.Steps {
		switch step.Kind {
		case StepData:
			dataSteps++
		case StepVerify:
		}
	}
	if dataSteps == 0 && !hasVerifyStep(definition) {
		return report, nil
	}

	for i, step := range definition.Steps {
		switch step.Kind {
		case StepData:
			outcome, err := runDataStep(ctx, i+1, step, provider, execute)
			if err != nil {
				report.Refused = append(report.Refused, DataStepRefusal{Step: i + 1, Kind: step.Kind, Reason: err.Error()})
				return report, fmt.Errorf("migration %s data step %d: %w", definition.ID, i+1, err)
			}
			report.Outcomes = append(report.Outcomes, outcome)
			report.DataStepsRun++
		case StepVerify:
			outcome, err := checkVerifyStep(ctx, i+1, step, provider, query)
			if err != nil {
				report.Refused = append(report.Refused, DataStepRefusal{Step: i + 1, Kind: step.Kind, Reason: err.Error()})
				return report, fmt.Errorf("migration %s verify step %d: %w", definition.ID, i+1, err)
			}
			if !outcome.Satisfied {
				report.Outcomes = append(report.Outcomes, outcome)
				report.VerifyStepsRun++
				return report, fmt.Errorf("migration %s verify step %d: measured %d, expected %d", definition.ID, i+1, outcome.Measured, expectedCount(step))
			}
			report.Outcomes = append(report.Outcomes, outcome)
			report.VerifyStepsRun++
		}
	}
	return report, nil
}

func hasVerifyStep(definition Definition) bool {
	for _, step := range definition.Steps {
		if step.Kind == StepVerify {
			return true
		}
	}
	return false
}

// runDataStep executes one data step and reports what it did.
//
// A step that declares idempotent is run the same way as any other step: the
// declaration is recorded in the outcome so a reader can see the claim, and a
// caller that re-runs the Definition can use it to decide to re-run. This
// boundary does not verify the idempotence claim by re-executing the step; a
// claim the database proves is a different, future question.
func runDataStep(ctx context.Context, ordinal int, step Step, provider environment.DatabaseProvider, execute MigrationStatementExecutor) (DataStepOutcome, error) {
	outcome := DataStepOutcome{Step: ordinal, Kind: StepData, Description: step.Description}
	if step.Declarations != nil {
		declared := *step.Declarations
		outcome.Declarations = declared
	}
	if step.SQL == nil {
		return outcome, fmt.Errorf("the data step carries no sql block")
	}
	outcome.Provider = step.SQL.Provider
	if step.SQL.Provider != provider {
		return outcome, fmt.Errorf("the data step is written for provider %q but the apply boundary is %q; this boundary does not translate SQL", step.SQL.Provider, provider)
	}
	statements, err := SplitMigrationStatements(step.SQL.Source)
	if err != nil {
		return outcome, err
	}
	if len(statements) == 0 {
		return outcome, fmt.Errorf("the data step has no statement")
	}
	if execute == nil {
		return outcome, fmt.Errorf("no data statement executor was supplied")
	}
	for _, statement := range statements {
		affected, err := execute(ctx, statement)
		if err != nil {
			return outcome, err
		}
		if affected < 0 {
			// A provider that cannot say how many rows a statement touched says
			// so with a negative number. Recording zero would claim the
			// statement wrote nothing.
			outcome.RowsAffected = -1
			continue
		}
		if outcome.RowsAffected >= 0 {
			outcome.RowsAffected += affected
		}
		outcome.StatementsRun++
	}
	return outcome, nil
}

// checkVerifyStep reads the number a verify step measures and compares it with
// the expectation the step declares.
func checkVerifyStep(ctx context.Context, ordinal int, step Step, provider environment.DatabaseProvider, query MigrationQueryFunc) (DataStepOutcome, error) {
	outcome := DataStepOutcome{Step: ordinal, Kind: StepVerify, Description: step.Description}
	if step.Declarations != nil {
		declared := *step.Declarations
		outcome.Declarations = declared
	}
	if step.SQL == nil {
		return outcome, fmt.Errorf("the verify step carries no sql block")
	}
	outcome.Provider = step.SQL.Provider
	if step.SQL.Provider != provider {
		return outcome, fmt.Errorf("the verify step is written for provider %q but the apply boundary is %q; this boundary does not translate SQL", step.SQL.Provider, provider)
	}
	if strings.TrimSpace(step.SQL.Source) == "" {
		return outcome, fmt.Errorf("the verify step has no query")
	}
	expected := expectedCount(step)
	if expected < 0 {
		return outcome, fmt.Errorf("the verify step declares no expected count; a check with nothing to compare against is not a check")
	}
	if query == nil {
		return outcome, fmt.Errorf("no verify query function was supplied")
	}
	measured, err := query(ctx, step.SQL.Source)
	if err != nil {
		return outcome, err
	}
	outcome.Measured = measured
	outcome.Satisfied = measured == expected
	return outcome, nil
}

// expectedCount reads the expected row count a verify step declares.
//
// The count lives in Step.Description because the authored migration grammar
// already carries it there ("verify sql postgres { ... }" with the expectation
// in the step note). A verify step without a declaration returns -1, which is
// refused rather than checked against zero.
func expectedCount(step Step) int64 {
	value, ok := ParseExpectedRows(step.Description)
	if !ok {
		return -1
	}
	return value
}

// splitMigrationStatements splits an authored SQL block into statements.
// PostgreSQL statements are terminated by a semicolon outside string literals,
// dollar-quoted bodies and line comments.
func SplitMigrationStatements(source string) ([]string, error) {
	var out []string
	var current strings.Builder
	inSingle, inDouble, inLineComment := false, false, false
	var dollarTag string

	flush := func() {
		statement := strings.TrimSpace(current.String())
		current.Reset()
		if statement != "" {
			out = append(out, statement)
		}
	}

	runes := []rune(source)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch {
		case inLineComment:
			current.WriteRune(r)
			if r == '\n' {
				inLineComment = false
			}
		case dollarTag != "":
			if r == '$' {
				tag := matchDollarTag(runes[i:], dollarTag)
				if tag > 0 {
					current.WriteString(dollarTag)
					i += tag - 1
					dollarTag = ""
					continue
				}
			}
			current.WriteRune(r)
		case inSingle:
			current.WriteRune(r)
			if r == '\'' {
				// A doubled quote is an escaped quote, not the end.
				if i+1 < len(runes) && runes[i+1] == '\'' {
					current.WriteRune(runes[i+1])
					i++
					continue
				}
				inSingle = false
			}
		case inDouble:
			current.WriteRune(r)
			if r == '"' {
				inDouble = false
			}
		case r == '-' && i+1 < len(runes) && runes[i+1] == '-':
			inLineComment = true
			current.WriteRune(r)
		case r == '\'':
			inSingle = true
			current.WriteRune(r)
		case r == '"':
			inDouble = true
			current.WriteRune(r)
		case r == '$':
			tag, size := openDollarTag(runes[i:])
			if size > 0 {
				dollarTag = tag
				current.WriteString(tag)
				i += size - 1
				continue
			}
			current.WriteRune(r)
		case r == ';':
			flush()
		default:
			current.WriteRune(r)
		}
	}
	if inSingle || inDouble || dollarTag != "" {
		return nil, fmt.Errorf("the sql block has an unterminated string, identifier or dollar-quoted body")
	}
	flush()
	return out, nil
}

// openDollarTag reads a dollar quote opening tag such as $$ or $body$.
func openDollarTag(runes []rune) (string, int) {
	if len(runes) < 2 || runes[0] != '$' {
		return "", 0
	}
	for i := 1; i < len(runes); i++ {
		r := runes[i]
		if r == '$' {
			return string(runes[:i+1]), i + 1
		}
		if !isDollarTagRune(r) {
			return "", 0
		}
	}
	return "", 0
}

// matchDollarTag reports the length of tag if it starts at runes[0].
func matchDollarTag(runes []rune, tag string) int {
	tagRunes := []rune(tag)
	if len(runes) < len(tagRunes) {
		return 0
	}
	for i, r := range tagRunes {
		if runes[i] != r {
			return 0
		}
	}
	return len(tagRunes)
}

func isDollarTagRune(r rune) bool {
	return r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}

// SchemaChangesOf returns the schema changes a Definition declares, in
// Definition order. It is the read side used by callers that need the same
// changes the apply boundary would render.
func SchemaChangesOf(definition Definition) ([]schemadiff.Change, error) {
	var changes []schemadiff.Change
	for i, step := range definition.Steps {
		if step.Kind != StepSchema {
			continue
		}
		if step.Change == nil {
			return nil, fmt.Errorf("schema step %d has no change", i+1)
		}
		changes = append(changes, *step.Change)
	}
	return changes, nil
}
