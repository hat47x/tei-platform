package migration

import (
	"fmt"
	"strings"

	"tei/internal/database/providers/postgres"
	"tei/internal/database/providers/sqlite"
	"tei/internal/environment"
)

// DestructiveStatement is one statement a version carries that the provider
// classifies as destructive, or cannot classify — which the provider treats
// the same way, because hand-written SQL is never assumed safe.
type DestructiveStatement struct {
	// Version is the ID of the version that carries the statement.
	Version string
	// Verb is the statement's leading keyword, upper-cased.
	Verb string
	// Reason says why the statement is destructive.
	Reason string
	// SQL is the statement itself, so a refusal can show what would run.
	SQL string
}

// DestructiveStatements classifies the statements a version carries through
// the provider's one classifier, and returns the destructive or unclassifiable
// ones with the version named.
//
// The blocks are the SQL the version holds: a plan's realization statements
// (already one statement each) and a declared version's schema/data blocks
// (one block per step, carrying as many statements as the author wrote). The
// provider owns the SQL grammar (ADR-0015), so the splitting and the reading
// of the leading keywords happen there; this function adds no second reading.
//
// A provider without a classifier yields an error rather than a verdict:
// treating every statement as destructive would be a classification too, and
// a provider that cannot read its own SQL has no business applying it.
func DestructiveStatements(provider environment.DatabaseProvider, version string, blocks []string) ([]DestructiveStatement, error) {
	var out []DestructiveStatement
	switch provider {
	case environment.ProviderPostgres:
		for _, block := range blocks {
			statements, err := postgres.MigrationStatements(block)
			if err != nil {
				return nil, fmt.Errorf("migration %s: %w", version, err)
			}
			for _, one := range statements {
				if one.Reason != "" {
					out = append(out, DestructiveStatement{Version: version, Verb: one.Verb, Reason: one.Reason, SQL: one.SQL})
				}
			}
		}
		return out, nil
	case environment.ProviderSQLite:
		for _, block := range blocks {
			statements, err := sqlite.MigrationStatements(block)
			if err != nil {
				return nil, fmt.Errorf("migration %s: %w", version, err)
			}
			for _, one := range statements {
				if one.Reason != "" {
					out = append(out, DestructiveStatement{Version: version, Verb: one.Verb, Reason: one.Reason, SQL: one.SQL})
				}
			}
		}
		return out, nil
	default:
		return nil, fmt.Errorf("provider %s has no destructive-statement classifier, so migration %s cannot be classified; every statement would have to be assumed destructive", provider, version)
	}
}

// DescribeDestructive renders the offending statements for a refusal, so the
// caller sees which version, which statement and why.
func DescribeDestructive(offending []DestructiveStatement) string {
	var lines []string
	for _, one := range offending {
		lines = append(lines, fmt.Sprintf("  migration %s: %s — %s\n    %s",
			one.Version, one.Verb, one.Reason, one.SQL))
	}
	return strings.Join(lines, "\n")
}
