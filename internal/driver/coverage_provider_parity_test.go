package driver_test

import (
	"strings"
	"testing"

	"tei/internal/environment"
)

// TestTheCoverageQualificationIsTheSameOnBothProviders is the provider-parity
// half of #6346's three-valued coverage. The qualification is decided from the
// DECLARATIONS (what the binding states, which realization exists for the
// provider, which mapping stores the relation), so the same declarations reach
// the same answer. This test states the provider-specific half too: the
// reference fixture has a PostgreSQL realization only, so SQLite cannot be
// established at all - and that is "unestablished", not "partly read".
func TestTheCoverageQualificationIsTheSameOnBothProviders(t *testing.T) {
	postgres := qualifyOrderLines(t, environment.ProviderPostgres, declareCovers("sales.order.lines"))
	sqlite := qualifyOrderLines(t, environment.ProviderSQLite, declareCovers("sales.order.lines"))

	if sqlite.Coverage != "unestablished" {
		t.Fatalf("SQLite coverage=%q (%s), want unestablished: no realization exists for it, so nothing was read", sqlite.Coverage, sqlite.Reason)
	}
	if !strings.Contains(strings.ToLower(sqlite.Reason), "realization") {
		t.Fatalf("the unestablished reason does not name the realization: %q", sqlite.Reason)
	}
	if !postgres.Complete || postgres.Coverage != "complete" {
		t.Fatalf("PostgreSQL coverage=%q complete=%v (%s), want complete", postgres.Coverage, postgres.Complete, postgres.Reason)
	}
}

// TestTheSameDeclarationsReachTheSamePartialAnswerOnBothProviders is the other
// half: a declaration that is only PARTIAL reaches the same partial answer, with
// the same reason, on both providers, because that decision never looks at the
// provider.
func TestTheSameDeclarationsReachTheSamePartialAnswerOnBothProviders(t *testing.T) {
	// The binding states a DIFFERENT relation, so the declaration alone makes the
	// answer partial on both providers before the provider is ever consulted.
	postgres := qualifyOrderLines(t, environment.ProviderPostgres, declareCovers("sales.order.lines_v2"))
	sqlite := qualifyOrderLines(t, environment.ProviderSQLite, declareCovers("sales.order.lines_v2"))

	if postgres.Coverage != "partial" || sqlite.Coverage != "partial" {
		t.Fatalf("coverage PostgreSQL=%q SQLite=%q, want both partial: the binding states it reads only some rows", postgres.Coverage, sqlite.Coverage)
	}
	if postgres.Reason != sqlite.Reason {
		t.Fatalf("the partial reason differs by provider:\nPostgreSQL: %s\nSQLite:     %s", postgres.Reason, sqlite.Reason)
	}
}
