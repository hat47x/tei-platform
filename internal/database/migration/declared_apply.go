package migration

import (
	"context"
	"fmt"
	"strings"
)

// DeclaredStatementExecutor runs one declared statement sequence inside whatever
// transaction boundary the caller owns. ApplyDeclaredSteps calls it at most once,
// so the whole declaration lands in one transaction or none of it does.
type DeclaredStatementExecutor func(context.Context, []string) error

// ApplyDeclaredSteps applies a migration that a person declared as Source.
//
// A planned migration and a declared one are not the same thing, and this
// function is why: a plan carries a schema diff and re-renders from a fresh
// observation before running, while a declaration carries the SQL its author
// wrote and there is no diff to re-render. Requiring a plan's precondition of a
// declaration would refuse every declaration, so the guards differ and are
// stated instead of shared:
//
//   - the declaration must carry SQL steps; a declaration with none has nothing
//     to run;
//   - it must not also carry a realization. A Definition holding both a diff
//     and authored SQL is ambiguous about what the database should become, and
//     Application would run one and silently ignore the other;
//   - it must name a database, and must say how a failed attempt recovers.
//
// The statements run in declaration order, in one call to execute, so the
// caller's transaction makes the whole declaration atomic.
func ApplyDeclaredSteps(ctx context.Context, definition Definition, execute DeclaredStatementExecutor) error {
	if execute == nil {
		return fmt.Errorf("declared migration apply executor is nil")
	}
	if strings.TrimSpace(definition.ID) == "" {
		return fmt.Errorf("declared migration apply needs a migration ID")
	}
	if definition.Database == "" {
		return fmt.Errorf("declared migration %s names no database", definition.ID)
	}
	if !definition.Recovery.Valid() {
		return fmt.Errorf("declared migration %s declares recovery %q, which is not one of %s; a declaration must say how a failed attempt is recovered",
			definition.ID, definition.Recovery, recoveryList())
	}
	if len(definition.Realizations) != 0 {
		return fmt.Errorf("declared migration %s carries %d realization(s); a declared migration states its SQL in steps, and a Definition holding both a diff and declared SQL is ambiguous about what the database should become",
			definition.ID, len(definition.Realizations))
	}
	steps, err := declaredStatements(definition)
	if err != nil {
		return err
	}
	if len(steps) == 0 {
		return fmt.Errorf("declared migration %s carries no SQL step, so there is nothing to apply", definition.ID)
	}
	if err := execute(ctx, steps); err != nil {
		return fmt.Errorf("declared migration %s execution: %w", definition.ID, err)
	}
	return nil
}

// declaredStatements returns the SQL of every step that carries it, in
// declaration order, refusing a step this apply path cannot run.
func declaredStatements(definition Definition) ([]string, error) {
	var out []string
	for _, step := range definition.Steps {
		if step.SQL == nil {
			continue
		}
		if !step.SQL.Provider.Known() {
			return nil, fmt.Errorf("declared migration %s has a %s step for provider %q, which is not a database provider",
				definition.ID, step.Kind, step.SQL.Provider)
		}
		if strings.TrimSpace(step.SQL.Source) == "" {
			return nil, fmt.Errorf("declared migration %s has a %s step with no SQL", definition.ID, step.Kind)
		}
		// The declaration's blocks hold raw text, and a block can name more
		// than one statement. They are passed through as one unit so the
		// caller's executor sees the authored grouping rather than a
		// split this function invented.
		out = append(out, step.SQL.Source)
	}
	return out, nil
}
