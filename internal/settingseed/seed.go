// Package settingseed generates the initial-row migration for the settings an
// operator owns.
//
// A settings sheet whose owner is `operation` declares the structure and the
// design's initial values. The generated application's database holds the
// current values, and an operator maintains them on the maintenance screen. So
// the migration's job is narrow: put the design's initial values in the table
// the first time it is created, and never overwrite a value an operator has
// already changed.
//
// The rule this package keeps: **a delegated column whose key already exists
// in the store is left alone.** The design's initial value is what the table
// starts with, not what it must keep returning. A migration that re-applied the
// initial values would erase the operator's revision on every deploy, which is
// the exact failure the design forbids.
//
// The generated statement is therefore an insert that skips rows the store
// already has. What the dialects call it differs; what it means is the same:
// insert the row only when the key is absent.
package settingseed

import (
	"fmt"
	"strings"

	"tei/internal/settingsop"
)

// Row is one initial row the migration seeds.
type Row struct {
	Sheet string
	Name  string
	// Initial is the design's initial value. HasInitial distinguishes "the
	// design states no initial value" from "the design states the empty text";
	// a setting with no initial value is not seeded, because there is nothing
	// to seed.
	Initial    string
	HasInitial bool
}

// RowsFromDeclarations reads the initial values one operation-owned
// declaration carries, in declaration order.
//
// A setting the design gave no initial value is skipped: seeding it would put
// a value the design never stated into the store, and a required setting with
// no initial value is the operator's to fill first.
func RowsFromDeclarations(sheets []settingsop.Sheet) []Row {
	var rows []Row
	for _, sheet := range sheets {
		for _, setting := range sheet.Settings {
			if !setting.HasInitial {
				continue
			}
			rows = append(rows, Row{
				Sheet:      string(sheet.Sheet),
				Name:       setting.Name,
				Initial:    setting.Initial,
				HasInitial: true,
			})
		}
	}
	return rows
}

// Statement is one dialect's seed statement for one sheet.
type Statement struct {
	Sheet string
	// SQL is the insert-or-skip statement for the sheet's rows, in declaration
	// order. It is one statement per sheet, so a deployment reads what a sheet
	// seeds as one unit.
	SQL string
}

// Generate inserts the initial rows of one table, skipping rows the store
// already has.
//
// The table is named by the sheet's canonical ID; a generated application
// keeps one table per operation-owned sheet, and the sheet name is the table
// name. The statement is written in the dialect the provider names; the two
// the generated applications use today are postgres and sqlite, and any other
// provider is refused rather than guessed.
//
// The insert lists the columns explicitly and skips a row whose key exists.
// It does not update an existing row: updating is how a migration erases an
// operator's revision, and this package exists to not do that.
func Generate(provider string, sheet settingsop.Sheet) (Statement, error) {
	var rows []Row
	for _, setting := range sheet.Settings {
		if setting.HasInitial {
			rows = append(rows, Row{
				Sheet: string(sheet.Sheet), Name: setting.Name,
				Initial: setting.Initial, HasInitial: true,
			})
		}
	}
	if len(rows) == 0 {
		return Statement{}, fmt.Errorf("the sheet %s states no initial value to seed", sheet.Sheet)
	}
	table := quoteIdentifier(string(sheet.Sheet))
	keyColumn := quoteIdentifier("setting")
	valueColumn := quoteIdentifier("value")

	var values []string
	for _, row := range rows {
		values = append(values, fmt.Sprintf("(%s, %s)", quoteString(row.Name), quoteString(row.Initial)))
	}
	var sql string
	switch provider {
	case "postgres":
		sql = fmt.Sprintf(
			"INSERT INTO %s (%s, %s) VALUES\n  %s\nON CONFLICT (%s) DO NOTHING;",
			table, keyColumn, valueColumn, strings.Join(values, ",\n  "), keyColumn)
	case "sqlite":
		sql = fmt.Sprintf(
			"INSERT INTO %s (%s, %s) VALUES\n  %s\nON CONFLICT (%s) DO NOTHING;",
			table, keyColumn, valueColumn, strings.Join(values, ",\n  "), keyColumn)
	default:
		return Statement{}, fmt.Errorf("the provider %q has no seed-row dialect; refusing to guess", provider)
	}
	return Statement{Sheet: string(sheet.Sheet), SQL: sql}, nil
}

// quoteIdentifier quotes a table or column name so a sheet name with unusual
// characters stays one identifier.
func quoteIdentifier(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// quoteString quotes a literal so an initial value with a quote stays one
// string. The value travels from the design file to the store; a quote inside
// it is data, not syntax.
func quoteString(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}
