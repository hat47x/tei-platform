package migration_test

import (
	"strings"
	"testing"

	"tei/internal/database/migration"
	"tei/internal/database/schemadiff"
	"tei/internal/environment"
)

// #2561 の正式採用（PostgreSQL以外の提供元の明示拒否）を、提供元ごとに固定する。
// 移行SQLの描画はPostgreSQL・SQLite・MySQLを実装しており、他の提供元は空の結果とエラーを返す。
//
// SQLite has a renderer of its own, so it is no longer in the refused set. Its
// refusals are per-change and live with the renderer: SQLite implements only
// ADD COLUMN, RENAME and DROP COLUMN, and every other schema change is named and
// refused there. TestSQLiteIncrementalChangesAreRefusedByName covers that.
// MySQL joined the same way (2026-12-10): its renderer refuses by name the
// change forms it does not carry incrementally.
func TestRenderRefusesEveryNonPostgresProvider(t *testing.T) {
	for _, provider := range []environment.DatabaseProvider{
		environment.ProviderGeneric,
		environment.ProviderOracle,
		environment.ProviderMariaDB,
		environment.ProviderSQLServer,
		environment.ProviderDB2,
		environment.ProviderClickHouse,
	} {
		t.Run(string(provider), func(t *testing.T) {
			statements, err := migration.Render(provider, schemadiff.Diff{})
			if err == nil {
				t.Fatalf("provider %q was accepted for migration rendering", provider)
			}
			if !strings.Contains(err.Error(), "not implemented for provider") {
				t.Fatalf("provider %q error=%v, want an explicit unsupported-provider error", provider, err)
			}
			if !strings.Contains(err.Error(), string(provider)) {
				t.Fatalf("provider %q is not named in the error: %v", provider, err)
			}
			if len(statements) != 0 {
				t.Fatalf("provider %q returned statements despite refusal: %v", provider, statements)
			}
		})
	}
}
