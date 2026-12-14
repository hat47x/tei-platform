package settingseed

import (
	"fmt"
	"strings"

	"tei/internal/settingsop"
)

// TableDDL is the CREATE TABLE statement for one operation-owned sheet's
// store table.
type TableDDL struct {
	Sheet string
	SQL   string
}

// GenerateTable generates the CREATE TABLE statement the seed rows need.
//
// The table shape is the one the store contract states: the sheet's canonical
// ID names the table, `"setting"` is the business key the maintenance screen
// edits by, and `"value"` holds the text. `IF NOT EXISTS` makes the statement
// idempotent, so a re-apply cannot clobber a table the operator has populated —
// the same protection the seed's ON CONFLICT DO NOTHING gives the rows.
//
// The two providers the generated applications use today are postgres and
// sqlite; any other provider is refused rather than guessed.
func GenerateTable(provider string, sheet settingsop.Sheet) (TableDDL, error) {
	table := quoteIdentifier(string(sheet.Sheet))
	keyColumn := quoteIdentifier("setting")
	valueColumn := quoteIdentifier("value")
	switch provider {
	case "postgres", "sqlite":
		return TableDDL{Sheet: string(sheet.Sheet), SQL: fmt.Sprintf(
			"CREATE TABLE IF NOT EXISTS %s (\n  %s text NOT NULL,\n  %s text NOT NULL,\n  PRIMARY KEY (%s)\n);",
			table, keyColumn, valueColumn, keyColumn)}, nil
	default:
		return TableDDL{}, fmt.Errorf("the provider %q has no table dialect; refusing to guess", provider)
	}
}

// AppendTableSchema appends one schema step per operation-owned sheet, creating
// the table the seed rows need, and returns the CREATE TABLE statements in the
// same order.
//
// A sheet whose table exists is not harmed: the statement is IF NOT EXISTS, so
// a re-apply cannot clobber a table the operator has populated. The caller
// appends the returned statements to the definition's realizations in order,
// before the seed statements.
func AppendTableSchema(provider string, sheets []settingsop.Sheet) ([]string, error) {
	var statements []string
	for _, sheet := range sheets {
		ddl, err := GenerateTable(provider, sheet)
		if err != nil {
			return nil, fmt.Errorf("create the table for %s: %w", sheet.Sheet, err)
		}
		statements = append(statements, ddl.SQL)
	}
	return statements, nil
}

// trimTrailingSemicolon removes one trailing semicolon so a statement can be
// joined into a larger realization without doubling terminators.
func trimTrailingSemicolon(sql string) string {
	return strings.TrimSuffix(strings.TrimRight(sql, " \t\n"), ";")
}
