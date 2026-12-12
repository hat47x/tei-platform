package settingseed_test

import (
	"strings"
	"testing"

	"tei/internal/database/migration"
	"tei/internal/environment"
	"tei/internal/settingseed"
	"tei/internal/settingsop"
	"tei/internal/syntax"
)

// Check the consumer-facing declaration, not only the generator's internal
// slices. One schema block precedes one data block and neither loses nor
// duplicates an executable statement when the existing grammar reads it.
func TestSettingsMigrationSourceRoundTrip(t *testing.T) {
	plan := migration.Definition{
		ID:       "settings_initial",
		Database: "shop_core",
		Recovery: migration.RecoveryForwardFix,
		Realizations: []migration.Realization{{
			Provider:   environment.ProviderPostgres,
			Statements: []string{`CREATE TABLE "orders" ("id" text PRIMARY KEY);`},
		}},
	}
	sheets := []settingsop.Sheet{{
		Sheet: "sales.return_reason",
		Mode:  settingsop.ReadModeImmediate,
		Settings: []settingsop.Setting{
			{Name: "note", Type: "std.text", HasInitial: true, Initial: "O'Brien"},
			{Name: "empty", Type: "std.text", HasInitial: true, Initial: ""},
			{Name: "unset", Type: "std.text"},
		},
	}}
	augmented, err := settingseed.AppendToDefinition(plan, environment.ProviderPostgres, sheets)
	if err != nil {
		t.Fatal(err)
	}
	source, err := migration.RenderSource(augmented)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := syntax.NewParser(source).ParseMigration()
	if err != nil {
		t.Fatal(err)
	}
	if parsed.ID != plan.ID || parsed.Database != plan.Database || parsed.Recovery != plan.Recovery ||
		len(parsed.Steps) != 2 || parsed.Steps[0].Kind != migration.StepSchema || parsed.Steps[1].Kind != migration.StepData {
		t.Fatal("migration identity or step order changed")
	}
	expected := [][]string{
		{
			`CREATE TABLE "orders" ("id" text PRIMARY KEY)`,
			`CREATE TABLE IF NOT EXISTS "sales.return_reason" ( "setting" text NOT NULL, "value" text NOT NULL, PRIMARY KEY ("setting") )`,
		},
		{
			`INSERT INTO "sales.return_reason" ("setting", "value") VALUES ('note', 'O''Brien'), ('empty', '') ON CONFLICT ("setting") DO NOTHING`,
		},
	}
	for i, step := range parsed.Steps {
		if step.SQL == nil || step.SQL.Provider != environment.ProviderPostgres {
			t.Fatal("missing SQL or wrong provider")
		}
		statements, err := migration.SplitMigrationStatements(step.SQL.Source)
		if err != nil {
			t.Fatal(err)
		}
		if len(statements) != len(expected[i]) {
			t.Fatalf("step %d: got %d statements, want %d", i, len(statements), len(expected[i]))
		}
		for j, statement := range statements {
			got := strings.Join(strings.Fields(strings.TrimSuffix(strings.TrimSpace(statement), ";")), " ")
			if got != expected[i][j] {
				t.Fatalf("step %d statement %d differs: got %q, want %q", i, j, got, expected[i][j])
			}
		}
	}
}

// These values would be changed or rejected by the raw-block reader if
// generated as ordinary quoted strings. Check the exact expression after
// parsing; whitespace normalization is deliberately not used here.
func TestSettingsMigrationSourcePreservesSpecialText(t *testing.T) {
	for _, tc := range []struct {
		provider environment.DatabaseProvider
		want     string
	}{
		{environment.ProviderPostgres, "('path', 'C:' || pg_catalog.chr(92) || 'work' || pg_catalog.chr(92)),\n('lines', 'A' || pg_catalog.chr(13) || pg_catalog.chr(10) || '  B''s')"},
		{environment.DatabaseProvider("sqlite"), "('path', 'C:' || char(92) || 'work' || char(92)),\n('lines', 'A' || char(13) || char(10) || '  B''s')"},
	} {
		t.Run(string(tc.provider), func(t *testing.T) {
			plan := migration.Definition{ID: "settings_initial", Database: "shop_core", Recovery: migration.RecoveryForwardFix}
			sheets := []settingsop.Sheet{{
				Sheet: "sales.return_reason",
				Mode:  settingsop.ReadModeImmediate,
				Settings: []settingsop.Setting{
					{Name: "path", Type: "std.text", HasInitial: true, Initial: "C:\\work\\"},
					{Name: "lines", Type: "std.text", HasInitial: true, Initial: "A\r\n  B's"},
				},
			}}
			augmented, err := settingseed.AppendToDefinition(plan, tc.provider, sheets)
			if err != nil {
				t.Fatal(err)
			}
			source, err := migration.RenderSource(augmented)
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := syntax.NewParser(source).ParseMigration()
			if err != nil {
				t.Fatal(err)
			}
			if len(parsed.Steps) != 2 || parsed.Steps[1].SQL == nil {
				t.Fatal("missing data step")
			}
			statements, err := migration.SplitMigrationStatements(parsed.Steps[1].SQL.Source)
			if err != nil || len(statements) != 1 {
				t.Fatalf("expected exactly one seed statement: %v", err)
			}
			// Remove only formatting at the start of SQL lines, never spaces
			// inside a quoted value.
			lines := strings.Split(statements[0], "\n")
			for i := range lines {
				lines[i] = strings.TrimLeft(lines[i], " \t")
			}
			got := strings.TrimSuffix(strings.Join(lines, "\n"), ";")
			want := "INSERT INTO \"sales.return_reason\" (\"setting\", \"value\") VALUES\n" + tc.want + "\nON CONFLICT (\"setting\") DO NOTHING"
			if got != want {
				t.Fatalf("seed expression differs: got %q, want %q", got, want)
			}
		})
	}
}
