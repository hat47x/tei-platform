package migration

import (
	"context"
	"database/sql"
	"fmt"

	"tei/internal/database/providers/postgres"
	"tei/internal/environment"
)

// ValidatePostgresVerifySteps applies the same preflight to preview and apply.
// Older sources still parse, but an absent expectation cannot certify a version.
func ValidatePostgresVerifySteps(definition Definition) error {
	if err := ValidateVerifySteps(definition); err != nil {
		return err
	}
	for i, step := range definition.Steps {
		if step.Kind != StepVerify {
			continue
		}
		if step.SQL == nil || step.SQL.Provider != environment.ProviderPostgres {
			return fmt.Errorf("migration %s verify step %d needs a PostgreSQL query", definition.ID, i+1)
		}
		if _, err := verifyQuery(step.SQL.Source); err != nil {
			return fmt.Errorf("migration %s verify step %d: %w", definition.ID, i+1, err)
		}
	}
	return nil
}

func verifyQuery(source string) (string, error) {
	parts, err := postgres.MigrationStatements(source)
	if err != nil {
		return "", err
	}
	if len(parts) != 1 || (parts[0].Verb != "SELECT" && parts[0].Verb != "WITH") {
		return "", fmt.Errorf("expected a single count query")
	}
	// Use a derived table so PostgreSQL rejects SELECT INTO and modifying
	// CTEs. Newlines terminate any line comment at the edge of the query.
	return "SELECT * FROM (\n" + parts[0].SQL + "\n) AS tei_verify LIMIT 2", nil
}

func readVerifyCount(ctx context.Context, tx *sql.Tx, source string) (int64, error) {
	query, err := verifyQuery(source)
	if err != nil {
		return 0, err
	}
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return 0, err
		}
		return 0, fmt.Errorf("expected one count, got no rows")
	}
	var raw any
	if err := rows.Scan(&raw); err != nil {
		return 0, fmt.Errorf("expected one integer column")
	}
	count, ok := raw.(int64)
	if !ok || count < 0 {
		return 0, fmt.Errorf("expected a non-negative integer count")
	}
	if rows.Next() || rows.NextResultSet() {
		return 0, fmt.Errorf("expected exactly one count")
	}
	return count, rows.Err()
}
