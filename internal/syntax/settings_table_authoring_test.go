package syntax_test

import (
	"strings"
	"testing"

	"tei/internal/syntax"
)

// settingsDocument wraps one settings table in a document so the test exercises
// the same path a Workspace does: the mark is read by the Markdown scanner and
// the table is handed to ParseSettingsTable.
func settingsDocument(mark, table string) syntax.MarkdownDocument {
	document, err := syntax.ScanTEIMarkdownDocument(mark + "\n" + table + "\n")
	if err != nil {
		panic(err)
	}
	return document
}

func parseSettings(t *testing.T, mark, table string) (syntax.SettingSheetAuthoring, error) {
	t.Helper()
	document := settingsDocument(mark, table)
	if len(document.Tables) != 1 {
		t.Fatalf("tables=%d, want the one marked table", len(document.Tables))
	}
	return syntax.ParseSettingsTable(document.Tables[0])
}

const settingsHeader = "| setting | type | required | initial | note |\n| --- | --- | --- | --- | --- |\n"

// The default owner is the design, and a design-owned sheet needs no refresh
// because its values travel with the generated application.
func TestSettingsTableDefaultsToDesignOwner(t *testing.T) {
	parsed, err := parseSettings(t,
		"<!-- tei: settings sales.tax_rate -->",
		settingsHeader+"| class | std.text | yes | standard | the tax class |\n")
	if err != nil {
		t.Fatalf("a design-owned settings table was rejected: %v", err)
	}
	if parsed.Owner != syntax.SettingOwnerDesign {
		t.Fatalf("owner=%q, want %q", parsed.Owner, syntax.SettingOwnerDesign)
	}
	if parsed.Refresh != "" {
		t.Fatalf("refresh=%q, want no refresh for a design-owned sheet", parsed.Refresh)
	}
	if string(parsed.Sheet) != "sales.tax_rate" {
		t.Fatalf("sheet=%q", parsed.Sheet)
	}
	if len(parsed.Rows) != 1 {
		t.Fatalf("rows=%d, want 1", len(parsed.Rows))
	}
	row := parsed.Rows[0]
	if row.Name != "class" || string(row.Type) != "std.text" || !row.Required || row.Initial != "standard" {
		t.Fatalf("row=%+v", row)
	}
	if !row.HasInitial {
		t.Fatal("a stated initial value was not recorded as stated")
	}
}

// Each of the three owners is accepted with the refresh it requires.
func TestSettingsTableAcceptsEveryOwner(t *testing.T) {
	cases := []struct {
		name    string
		mark    string
		want    syntax.SettingOwner
		refresh syntax.SettingRefresh
	}{
		{"design", "<!-- tei: settings sales.tax_rate -->", syntax.SettingOwnerDesign, ""},
		{"design written out", "<!-- tei: settings sales.tax_rate owner=design -->", syntax.SettingOwnerDesign, ""},
		{"operation", "<!-- tei: settings sales.tax_rate owner=operation refresh=5m -->", syntax.SettingOwnerOperation, "5m"},
		{"operation immediate", "<!-- tei: settings sales.tax_rate owner=operation refresh=immediate -->", syntax.SettingOwnerOperation, syntax.SettingRefreshImmediate},
		{"environment", "<!-- tei: settings app.connection owner=environment refresh=restart -->", syntax.SettingOwnerEnvironment, syntax.SettingRefreshRestart},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := parseSettings(t, tc.mark,
				"| setting | type | required | initial |\n| --- | --- | --- | --- |\n| rate | std.decimal | no | 0.1 |\n")
			if err != nil {
				t.Fatalf("settings table was rejected: %v", err)
			}
			if parsed.Owner != tc.want {
				t.Fatalf("owner=%q, want %q", parsed.Owner, tc.want)
			}
			if parsed.Refresh != tc.refresh {
				t.Fatalf("refresh=%q, want %q", parsed.Refresh, tc.refresh)
			}
		})
	}
}

// A delegated sheet must state when its values are read. Without it the runtime
// has no promise it can keep.
func TestSettingsTableDelegatedOwnerRequiresRefresh(t *testing.T) {
	for _, owner := range []string{"operation", "environment"} {
		_, err := parseSettings(t, "<!-- tei: settings sales.tax_rate owner="+owner+" -->",
			settingsHeader+"| class | std.text | yes | standard | |\n")
		if err == nil {
			t.Fatalf("owner=%s without refresh was accepted", owner)
		}
		if !strings.Contains(err.Error(), "must state refresh=") {
			t.Fatalf("owner=%s: error=%q, want it to say refresh= is required", owner, err)
		}
	}
}

// A design-owned sheet cannot state a refresh: nothing outside the generated
// application can change its values.
func TestSettingsTableDesignOwnerRefusesRefresh(t *testing.T) {
	_, err := parseSettings(t, "<!-- tei: settings sales.tax_rate refresh=5m -->",
		settingsHeader+"| class | std.text | yes | standard | |\n")
	if err == nil {
		t.Fatal("a design-owned sheet with refresh= was accepted")
	}
	if !strings.Contains(err.Error(), "remove refresh=") {
		t.Fatalf("error=%q, want it to say refresh= does not apply", err)
	}
}

// A fourth owner spelling is refused rather than read as one of the three.
func TestSettingsTableRefusesUnknownOwner(t *testing.T) {
	_, err := parseSettings(t, "<!-- tei: settings sales.tax_rate owner=ops refresh=5m -->",
		settingsHeader+"| class | std.text | yes | standard | |\n")
	if err == nil {
		t.Fatal("owner=ops was accepted")
	}
	if !strings.Contains(err.Error(), "not one of design, operation, environment") {
		t.Fatalf("error=%q, want it to quote the three owners", err)
	}
}

// A refresh that is neither a word nor a positive interval is refused, and the
// zero interval is refused with it.
func TestSettingsTableRefusesBadRefresh(t *testing.T) {
	for _, refresh := range []string{"0m", "5", "m", "-5m", "5 min", "5x", "00m", ""} {
		mark := "<!-- tei: settings sales.tax_rate owner=operation refresh=" + refresh + " -->"
		if refresh == "" {
			mark = "<!-- tei: settings sales.tax_rate owner=operation refresh= -->"
		}
		_, err := parseSettings(t, mark, settingsHeader+"| class | std.text | yes | standard | |\n")
		if err == nil {
			t.Fatalf("refresh=%q was accepted", refresh)
		}
	}
}

// Every positive interval spelling is accepted.
func TestSettingsTableAcceptsPositiveIntervals(t *testing.T) {
	for _, refresh := range []string{"1s", "30s", "5m", "1h", "120m"} {
		parsed, err := parseSettings(t, "<!-- tei: settings sales.tax_rate owner=operation refresh="+refresh+" -->",
			settingsHeader+"| class | std.text | yes | standard | |\n")
		if err != nil {
			t.Fatalf("refresh=%q was rejected: %v", refresh, err)
		}
		if string(parsed.Refresh) != refresh {
			t.Fatalf("refresh=%q, want %q", parsed.Refresh, refresh)
		}
	}
}

// A secret must never be written into the design Source, so a secret row that
// also states an initial value is refused at the cell that holds it.
func TestSettingsTableRefusesSecretWithInitialValue(t *testing.T) {
	_, err := parseSettings(t, "<!-- tei: settings app.connection owner=environment refresh=restart -->",
		"| setting | type | required | initial | secret |\n| --- | --- | --- | --- | --- |\n"+
			"| db.password | std.text | yes | hunter2 | yes |\n")
	if err == nil {
		t.Fatal("a secret with an initial value was accepted")
	}
	if !strings.Contains(err.Error(), "must not be written into the design Source") {
		t.Fatalf("error=%q, want it to say the secret must not be in the Source", err)
	}
}

// A required environment-owned setting is supplied by each deployment; stating
// an initial value would be a value the deployment silently inherits.
func TestSettingsTableRefusesRequiredEnvironmentInitial(t *testing.T) {
	_, err := parseSettings(t, "<!-- tei: settings app.connection owner=environment refresh=restart -->",
		"| setting | type | required | initial |\n| --- | --- | --- | --- |\n"+
			"| db.url | std.text | yes | postgres://localhost |\n")
	if err == nil {
		t.Fatal("a required environment setting with an initial value was accepted")
	}
	if !strings.Contains(err.Error(), "each deployment supplies it") {
		t.Fatalf("error=%q, want it to say the deployment supplies the value", err)
	}
}

// A required design-owned setting is a value the application carries, so it
// must state it.
func TestSettingsTableRefusesRequiredDesignWithoutInitial(t *testing.T) {
	_, err := parseSettings(t, "<!-- tei: settings sales.tax_rate -->",
		"| setting | type | required | initial |\n| --- | --- | --- | --- |\n"+
			"| rate | std.decimal | yes | |\n")
	if err == nil {
		t.Fatal("a required design-owned setting with no initial value was accepted")
	}
	if !strings.Contains(err.Error(), "cannot be supplied later") {
		t.Fatalf("error=%q, want it to say a design-owned value cannot be supplied later", err)
	}
}

// An environment-owned sheet may state an initial value only when the setting is
// not required: the value is a default the deployment may override.
func TestSettingsTableAcceptsOptionalEnvironmentInitial(t *testing.T) {
	parsed, err := parseSettings(t, "<!-- tei: settings app.tuning owner=environment refresh=restart -->",
		"| setting | type | required | initial |\n| --- | --- | --- | --- |\n"+
			"| page_size | std.integer | no | 50 |\n")
	if err != nil {
		t.Fatalf("an optional environment setting with a default was rejected: %v", err)
	}
	if len(parsed.Rows) != 1 || !parsed.Rows[0].HasInitial || parsed.Rows[0].Initial != "50" {
		t.Fatalf("rows=%+v", parsed.Rows)
	}
}

// The structure is a definition: a column the sheet does not name is refused
// instead of being read as something else.
func TestSettingsTableRefusesUnknownColumn(t *testing.T) {
	_, err := parseSettings(t, "<!-- tei: settings sales.tax_rate -->",
		"| setting | type | initial | frobnicate |\n| --- | --- | --- | --- |\n| class | std.text | standard | x |\n")
	if err == nil {
		t.Fatal("an unknown column was accepted")
	}
	if !strings.Contains(err.Error(), "unknown column") {
		t.Fatalf("error=%q", err)
	}
}

// Every required column is named when one is missing.
func TestSettingsTableRequiresCoreColumns(t *testing.T) {
	cases := []struct{ name, table, missing string }{
		{"setting", "| type | initial |\n| --- | --- |\n| std.text | x |\n", "setting"},
		{"type", "| setting | initial |\n| --- | --- |\n| a | x |\n", "type"},
		{"initial", "| setting | type |\n| --- | --- |\n| a | std.text |\n", "initial"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseSettings(t, "<!-- tei: settings sales.tax_rate -->", tc.table)
			if err == nil {
				t.Fatalf("a table without the %q column was accepted", tc.missing)
			}
			if !strings.Contains(err.Error(), `needs the column "`+tc.missing+`"`) {
				t.Fatalf("error=%q, want it to name the missing column %q", err, tc.missing)
			}
		})
	}
}

// A setting written twice is one identity with two declarations.
func TestSettingsTableRefusesDuplicateSetting(t *testing.T) {
	_, err := parseSettings(t, "<!-- tei: settings sales.tax_rate -->",
		settingsHeader+"| rate | std.decimal | no | 0.1 | |\n| rate | std.decimal | no | 0.08 | |\n")
	if err == nil {
		t.Fatal("a duplicated setting was accepted")
	}
	if !strings.Contains(err.Error(), "written more than once") {
		t.Fatalf("error=%q", err)
	}
}

// A type without a namespace is refused: the namespace is what makes it an
// identity rather than a guess.
func TestSettingsTableRequiresQualifiedType(t *testing.T) {
	_, err := parseSettings(t, "<!-- tei: settings sales.tax_rate -->",
		settingsHeader+"| rate | decimal | no | 0.1 | |\n")
	if err == nil {
		t.Fatal("an unqualified type was accepted")
	}
	if !strings.Contains(err.Error(), "not a qualified canonical id") {
		t.Fatalf("error=%q", err)
	}
}

// The sheet name is a canonical id, so a bare name is refused.
func TestSettingsTableRequiresQualifiedSheetName(t *testing.T) {
	_, err := parseSettings(t, "<!-- tei: settings tax_rate -->",
		settingsHeader+"| rate | std.decimal | no | 0.1 | |\n")
	if err == nil {
		t.Fatal("an unqualified sheet name was accepted")
	}
	if !strings.Contains(err.Error(), "qualified canonical id") {
		t.Fatalf("error=%q", err)
	}
}

// A sheet with no rows has no structure to generate, so it is refused rather
// than read as an empty definition.
//
// The Markdown scanner already refuses a mark that is not followed by at least
// one row, so this guard is reached only by a caller that builds the table
// itself. It is still fixed here: a caller that skips the scanner must not get
// an empty sheet accepted.
func TestSettingsTableRefusesEmptySheet(t *testing.T) {
	table := syntax.MarkdownTable{
		Words: []syntax.MarkdownCell{{Text: "settings"}, {Text: "sales.tax_rate"}},
		Header: []syntax.MarkdownCell{
			{Text: "setting"}, {Text: "type"}, {Text: "required"}, {Text: "initial"}, {Text: "note"},
		},
	}
	_, err := syntax.ParseSettingsTable(table)
	if err == nil {
		t.Fatal("a settings table with no rows was accepted")
	}
	if !strings.Contains(err.Error(), "declares no settings") {
		t.Fatalf("error=%q", err)
	}
}

// An unknown mark option is refused instead of being ignored: a misspelled
// owner= must not fall back to the default.
func TestSettingsTableRefusesUnknownMarkOption(t *testing.T) {
	_, err := parseSettings(t, "<!-- tei: settings sales.tax_rate ownr=operation -->",
		settingsHeader+"| rate | std.decimal | no | 0.1 | |\n")
	if err == nil {
		t.Fatal("an unknown mark option was accepted")
	}
	if !strings.Contains(err.Error(), `no option named "ownr"`) {
		t.Fatalf("error=%q", err)
	}
}

// An option written twice is refused: the two values would disagree and the
// reader would have to pick one.
func TestSettingsTableRefusesRepeatedMarkOption(t *testing.T) {
	_, err := parseSettings(t, "<!-- tei: settings sales.tax_rate owner=operation owner=environment refresh=5m -->",
		settingsHeader+"| rate | std.decimal | no | 0.1 | |\n")
	if err == nil {
		t.Fatal("a repeated mark option was accepted")
	}
	if !strings.Contains(err.Error(), "written more than once") {
		t.Fatalf("error=%q", err)
	}
}

// An empty initial cell is stated absence, not the empty text. The two must
// stay apart so a later reader cannot turn one into the other.
func TestSettingsTableKeepsAbsentInitialApartFromEmptyText(t *testing.T) {
	absent, err := parseSettings(t, "<!-- tei: settings app.tuning owner=environment refresh=restart -->",
		"| setting | type | required | initial |\n| --- | --- | --- | --- |\n| note | std.text | no | |\n")
	if err != nil {
		t.Fatalf("an absent initial value was rejected: %v", err)
	}
	if absent.Rows[0].HasInitial {
		t.Fatal("an empty initial cell was read as a stated value")
	}

	empty, err := parseSettings(t, "<!-- tei: settings app.tuning owner=environment refresh=restart -->",
		"| setting | type | required | initial |\n| --- | --- | --- | --- |\n| note | std.text | no | \"\" |\n")
	if err != nil {
		t.Fatalf("an empty text initial value was rejected: %v", err)
	}
	if !empty.Rows[0].HasInitial || empty.Rows[0].Initial != `""` {
		t.Fatalf("an empty text initial value was not kept as stated: %+v", empty.Rows[0])
	}
}

// The column list and the constants cannot drift apart: a column a diagnostic
// names must be one the parser accepts.
func TestSettingsSheetColumnsListCoversEveryColumnName(t *testing.T) {
	want := map[syntax.SettingSheetColumn]bool{
		syntax.SettingSheetColumnSetting:  true,
		syntax.SettingSheetColumnType:     true,
		syntax.SettingSheetColumnRequired: true,
		syntax.SettingSheetColumnInitial:  true,
		syntax.SettingSheetColumnSecret:   true,
		syntax.SettingSheetColumnNote:     true,
	}
	got := map[syntax.SettingSheetColumn]bool{}
	for _, column := range syntax.SettingSheetColumns {
		if got[column] {
			t.Errorf("%q appears twice in SettingSheetColumns", column)
		}
		got[column] = true
	}
	if len(got) != len(want) {
		t.Errorf("SettingSheetColumns has %d entries, want %d", len(got), len(want))
	}
	for column := range want {
		if !got[column] {
			t.Errorf("%q is declared but missing from SettingSheetColumns", column)
		}
	}
}

// Each column is accepted as a header, exercised alongside the three required
// ones.
func TestSettingsSheetColumnNamesAreAccepted(t *testing.T) {
	for _, column := range syntax.SettingSheetColumns {
		header := []string{"setting", "type", "initial"}
		if column != syntax.SettingSheetColumnSetting && column != syntax.SettingSheetColumnType && column != syntax.SettingSheetColumnInitial {
			header = append(header, string(column))
		}
		row := make([]string, 0, len(header))
		for _, name := range header {
			switch name {
			case "setting":
				row = append(row, "rate")
			case "type":
				row = append(row, "std.decimal")
			case "required":
				row = append(row, "no")
			case "secret":
				row = append(row, "no")
			default:
				row = append(row, "0.1")
			}
		}
		table := "| " + strings.Join(header, " | ") + " |\n|" + strings.Repeat(" --- |", len(header)) + "\n| " +
			strings.Join(row, " | ") + " |\n"
		if _, err := parseSettings(t, "<!-- tei: settings sales.tax_rate -->", table); err != nil {
			t.Errorf("column %q was rejected: %v", column, err)
		}
	}
}

// The three owners are a closed vocabulary, and the list a diagnostic quotes
// must be the same one Valid accepts.
func TestSettingOwnersListMatchesValid(t *testing.T) {
	if len(syntax.SettingOwners) != 3 {
		t.Fatalf("SettingOwners has %d entries, want 3", len(syntax.SettingOwners))
	}
	for _, owner := range syntax.SettingOwners {
		if !owner.Valid() {
			t.Errorf("%q is listed but Valid rejects it", owner)
		}
	}
	if syntax.SettingOwner("").Valid() {
		t.Error("the empty owner is accepted; a caller must apply the default explicitly")
	}
	if syntax.SettingOwner("ops").Valid() {
		t.Error("a fourth owner is accepted")
	}
}

func TestSettingsTableDatabaseAlias(t *testing.T) {
	table := settingsHeader + "| class | std.text | yes | standard | |\n"
	parsed, err := parseSettings(t, "<!-- tei: settings sales.tax_rate database=sales owner=operation refresh=5m -->", table)
	if err != nil || parsed.DatabaseAlias != "sales" {
		t.Fatalf("database alias=%q err=%v", parsed.DatabaseAlias, err)
	}
	for _, mark := range []string{
		"owner=operation refresh=5m database=",
		"owner=operation refresh=5m database=sales.core",
		"owner=operation refresh=5m database=sales database=other",
		"owner=design database=sales",
		"owner=environment refresh=restart database=sales",
	} {
		if _, err := parseSettings(t, "<!-- tei: settings sales.tax_rate "+mark+" -->", table); err == nil {
			t.Fatalf("invalid database option accepted: %s", mark)
		}
	}
}
