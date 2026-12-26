package settingseed

import (
	"strings"
	"testing"

	"tei/internal/settingsop"
)

// seedSheet is one operation-owned sheet whose settings carry the design's
// initial values, so the tests can name real rows.
func seedSheet() settingsop.Sheet {
	return settingsop.Sheet{
		Sheet: "sales.return_reason",
		Mode:  settingsop.ReadModeInterval,
		Settings: []settingsop.Setting{
			{Name: "damaged", Type: "std.text", Required: true, Initial: "破損", HasInitial: true},
			{Name: "other", Type: "std.text", Initial: "その他", HasInitial: true},
		},
	}
}

// An operation-owned sheet seeds one row per setting that has an initial value.
func TestRowsFromDeclarationsSeedsTheInitialValues(t *testing.T) {
	rows := RowsFromDeclarations([]settingsop.Sheet{seedSheet()})
	if len(rows) != 2 {
		t.Fatalf("rows=%d, want 2", len(rows))
	}
	if rows[0].Sheet != "sales.return_reason" || rows[0].Name != "damaged" || rows[0].Initial != "破損" {
		t.Fatalf("row[0]=%+v", rows[0])
	}
}

// A setting the design gave no initial value is not seeded: there is nothing
// to seed, and putting a value the design never stated into the store would
// make the store hold something the design did not say.
func TestRowsFromDeclarationsSkipsASettingWithoutAnInitialValue(t *testing.T) {
	sheet := seedSheet()
	sheet.Settings = append(sheet.Settings, settingsop.Setting{
		Name: "note", Type: "std.text", Required: true, HasInitial: false,
	})
	rows := RowsFromDeclarations([]settingsop.Sheet{sheet})
	if len(rows) != 2 {
		t.Fatalf("rows=%d, want 2 (the unnamed initial is not seeded)", len(rows))
	}
	for _, row := range rows {
		if row.Name == "note" {
			t.Fatal("a setting without an initial value was seeded")
		}
	}
}

// The generated postgres statement inserts the initial rows and skips rows the
// store already has: a migration that re-applied the initial values would
// erase the operator's revision on every deploy.
func TestGenerateInsertsAndSkipsForPostgres(t *testing.T) {
	statement, err := Generate("postgres", seedSheet())
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if statement.Sheet != "sales.return_reason" {
		t.Fatalf("sheet=%q", statement.Sheet)
	}
	if !strings.Contains(statement.SQL, `INSERT INTO "sales.return_reason"`) {
		t.Fatalf("sql=%q does not name the table", statement.SQL)
	}
	if !strings.Contains(statement.SQL, "ON CONFLICT") || !strings.Contains(statement.SQL, "DO NOTHING") {
		t.Fatalf("sql=%q does not skip existing rows", statement.SQL)
	}
	if !strings.Contains(statement.SQL, `('damaged', '破損')`) || !strings.Contains(statement.SQL, `('other', 'その他')`) {
		t.Fatalf("sql=%q does not seed the initial values", statement.SQL)
	}
	// An update would erase an operator's revision; the statement must not
	// carry one.
	if strings.Contains(statement.SQL, "ON CONFLICT") && strings.Contains(statement.SQL, "DO UPDATE") {
		t.Fatalf("sql=%q updates existing rows", statement.SQL)
	}
}

// The sqlite dialect generates the same insert-or-skip shape, because the two
// providers the generated applications use state the same rule in the same
// words.
func TestGenerateInsertsAndSkipsForSqlite(t *testing.T) {
	statement, err := Generate("sqlite", seedSheet())
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if !strings.Contains(statement.SQL, "ON CONFLICT") || !strings.Contains(statement.SQL, "DO NOTHING") {
		t.Fatalf("sql=%q does not skip existing rows", statement.SQL)
	}
}

// A value containing a quote is data, not syntax: it is quoted so the initial
// text survives the trip from the design file to the store.
func TestGenerateQuotesAnInitialValueWithAQuote(t *testing.T) {
	sheet := seedSheet()
	sheet.Settings = []settingsop.Setting{
		{Name: "damaged", Type: "std.text", Initial: "破損'していた", HasInitial: true},
	}
	statement, err := Generate("postgres", sheet)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if !strings.Contains(statement.SQL, `'破損''していた'`) {
		t.Fatalf("sql=%q does not escape the quote", statement.SQL)
	}
}

// A sheet with no initial value at all has nothing to seed, and generating for
// it is refused rather than emitting an empty insert.
func TestGenerateRefusesASheetWithNoInitialValues(t *testing.T) {
	sheet := seedSheet()
	for i := range sheet.Settings {
		sheet.Settings[i].HasInitial = false
	}
	if _, err := Generate("postgres", sheet); err == nil {
		t.Fatal("a sheet with nothing to seed was accepted")
	}
}

// A provider the package does not know is refused: guessing a dialect would
// put a statement the deployment cannot read into its migration.
func TestGenerateRefusesAnUnknownProvider(t *testing.T) {
	if _, err := Generate("oracle", seedSheet()); err == nil {
		t.Fatal("an unknown provider was accepted")
	}
	if _, err := Generate("", seedSheet()); err == nil {
		t.Fatal("an unnamed provider was accepted")
	}
}

// A provider that cannot represent text must reject it without returning SQL
// or exposing the value in its diagnostic.
func TestGenerateRefusesUnrepresentableText(t *testing.T) {
	for _, tc := range []struct {
		provider string
		value    string
	}{
		{"postgres", "private-marker\x00"},
		{"postgres", "private-marker\xff"},
		{"sqlite", "private-marker\xff"},
	} {
		sheet := seedSheet()
		sheet.Settings[0].Initial = tc.value
		got, err := Generate(tc.provider, sheet)
		if err == nil || got.SQL != "" || strings.Contains(err.Error(), "private-marker") {
			t.Fatal("unrepresentable text was emitted or exposed")
		}
	}
}
