package syntax

import (
	"fmt"
	"strings"

	"tei/internal/core"
)

// This file reads a settings table written as a marked Markdown table:
//
//	<!-- tei: settings sales.tax_rate owner=operation refresh=5m -->
//	| setting | type | required | initial | note |
//	| --- | --- | --- | --- | --- |
//	| class | std.text | yes | standard | the tax class |
//
// One table declares one settings sheet. A sheet is the *structure* of a set of
// named values plus a declaration of who owns their *values*:
//
//   - owner=design (the default): the values are design data. They travel with
//     the generated application's code and bundled resources, so a value change
//     needs an application update.
//   - owner=operation: the structure stays in the design Source; the values are
//     rows of a table in the generated application's storage, maintained through
//     the generated maintenance surface. The `initial` column states the
//     initial rows, which become the migration's seed rows.
//   - owner=environment: the structure stays in the design Source; the values
//     are deployment-specific (a connection string, an external endpoint, a
//     secret reference). The generated code differs only by the declared names,
//     types and required flags; the deployment supplies the values when the
//     application starts.
//
// The point of the table is to keep the decision "who may change this value,
// and when" in the design Source next to the type of the value. A value that a
// deployment supplies and a value that is a business constant are both typed
// settings; telling them apart at authoring time is what lets a change to an
// operational value be told apart from a change to a business rule.
//
// What this file does not do:
//   - It does not decide when a delegated value is read. `refresh=` is parsed
//     and its spelling is checked so a diagnostic can quote it; acting on it is
//     a runtime decision.
//   - It does not choose a store, generate DDL, or generate maintenance
//     screens. Those belong to a Target and its generators.
//   - It does not admit the sheet into the canonical meaning model. The result
//     is an authoring candidate and carries no authority.
//
// An empty cell means "not stated". It is kept distinct from the empty text and
// from a deliberately absent value, as the Data item table already does.

// SettingOwner is who holds the values of one settings sheet.
type SettingOwner string

const (
	// SettingOwnerDesign is the default: the values are design data and change
	// only when the application is regenerated.
	SettingOwnerDesign SettingOwner = "design"
	// SettingOwnerOperation means the values are maintained at runtime through
	// the generated application's own surfaces.
	SettingOwnerOperation SettingOwner = "operation"
	// SettingOwnerEnvironment means the values differ per deployment and are
	// supplied by the deployment's configuration.
	SettingOwnerEnvironment SettingOwner = "environment"
)

// SettingOwners lists every accepted owner in report order. A diagnostic that
// rejects a value quotes this slice, so the set Valid accepts and the set the
// message names cannot drift apart.
var SettingOwners = []SettingOwner{SettingOwnerDesign, SettingOwnerOperation, SettingOwnerEnvironment}

// Valid reports whether o is one of the three owners. The empty string is not
// an owner: a caller that wants the default applies it before asking.
func (o SettingOwner) Valid() bool {
	for _, valid := range SettingOwners {
		if o == valid {
			return true
		}
	}
	return false
}

// String joins the owners for a diagnostic.
func settingOwnersText() string {
	parts := make([]string, 0, len(SettingOwners))
	for _, owner := range SettingOwners {
		parts = append(parts, string(owner))
	}
	return strings.Join(parts, ", ")
}

// SettingRefresh says when a change to a delegated value is observed.
type SettingRefresh string

const (
	// SettingRefreshRestart means the application must be restarted.
	SettingRefreshRestart SettingRefresh = "restart"
	// SettingRefreshImmediate means an operation that starts after the save
	// reads the new value. A value never changes in the middle of an operation.
	SettingRefreshImmediate SettingRefresh = "immediate"
)

// settingRefreshHelp is the error text that says how a refresh is written.
const settingRefreshHelp = "write restart, immediate, or a positive interval such as 5m or 1h"

// Valid reports whether r is restart or immediate. An interval is accepted by
// the parser but is not one of these two words, so a caller that needs to act
// on the refresh must read the value rather than this predicate.
func (r SettingRefresh) Valid() bool {
	return r == SettingRefreshRestart || r == SettingRefreshImmediate
}

// settingInterval reports whether r is a positive interval written as one or
// more ASCII digits followed by s, m or h.
//
// The parser deliberately does not call time.ParseDuration. A declaration's
// well-formedness must not depend on a clock package, and the accepted spelling
// is stated by this function rather than by whatever the standard library
// happens to accept. The generated runtime may still parse the same text with
// its own duration parser; what is fixed here is the design Source's writing.
func settingInterval(r SettingRefresh) bool {
	text := string(r)
	if len(text) < 2 {
		return false
	}
	switch text[len(text)-1] {
	case 's', 'm', 'h':
	default:
		return false
	}
	for i := 0; i < len(text)-1; i++ {
		if text[i] < '0' || text[i] > '9' {
			return false
		}
	}
	// A leading zero run with no other digit is "0", not a positive interval.
	// A value read every row and a value read on a cadence are different
	// promises, and "0m" states neither.
	return strings.TrimLeft(text[:len(text)-1], "0") != ""
}

// SettingSheetColumn is a column a settings table may have.
type SettingSheetColumn string

const (
	SettingSheetColumnSetting  SettingSheetColumn = "setting"
	SettingSheetColumnType     SettingSheetColumn = "type"
	SettingSheetColumnRequired SettingSheetColumn = "required"
	SettingSheetColumnInitial  SettingSheetColumn = "initial"
	SettingSheetColumnSecret   SettingSheetColumn = "secret"
	SettingSheetColumnNote     SettingSheetColumn = "note"
)

// SettingSheetColumns lists every column a settings table may have, in the
// order a diagnostic names them.
var SettingSheetColumns = []SettingSheetColumn{
	SettingSheetColumnSetting, SettingSheetColumnType, SettingSheetColumnRequired,
	SettingSheetColumnInitial, SettingSheetColumnSecret, SettingSheetColumnNote,
}

// requiredSettingSheetColumns are the columns every settings table needs.
var requiredSettingSheetColumns = []SettingSheetColumn{
	SettingSheetColumnSetting, SettingSheetColumnType, SettingSheetColumnInitial,
}

// settingMarkOptions is the closed set of key=value options a settings mark
// may carry.
var settingMarkOptions = []string{"owner", "refresh", "database"}

func settingMarkOptionsText() string {
	parts := make([]string, 0, len(settingMarkOptions))
	for _, option := range settingMarkOptions {
		parts = append(parts, option+"=")
	}
	return strings.Join(parts, " or ")
}

// SettingRow is one row of a settings sheet: one named setting.
//
// Initial is the text of the initial cell read exactly as written. It is never
// interpreted as a value of the declared type here: the type belongs to the
// semantic type system and the writing of a value is fixed by the reader that
// reads it. HasInitial separates "the sheet states no initial value" from "the
// sheet states the empty text".
type SettingRow struct {
	Name     string
	Type     core.CanonicalID
	Required bool
	// HasSecret records whether the `secret` column is present at all; Secret
	// records what it says. They are separate so "the column is absent" and
	// "the column says no" stay apart, as they do for `required`.
	HasSecret  bool
	Secret     bool
	HasInitial bool
	Initial    string
	Note       string

	NameSpan     Anchor
	TypeSpan     Anchor
	RequiredSpan Anchor
	InitialSpan  Anchor
	SecretSpan   Anchor
	NoteSpan     Anchor
}

// SettingSheetAuthoring is one parsed settings table. Spans are byte ranges of
// the entire document.
type SettingSheetAuthoring struct {
	Sheet         core.CanonicalID
	Owner         SettingOwner
	Refresh       SettingRefresh
	DatabaseAlias core.LocalName
	// Rows are the declared settings in table order. The order is the design's,
	// and it is kept: a sheet is one definition, and its rows are not sorted
	// behind the author's back.
	Rows []SettingRow

	SheetSpan    Anchor
	OwnerSpan    Anchor
	RefreshSpan  Anchor
	DatabaseSpan Anchor
}

// settingSpanError reports a problem at a byte range that was already resolved.
func settingSpanError(span Anchor, message string) error {
	return &ParseError{Pos: span.Start, End: span.End, Msg: message}
}

// ParseSettingsTable reads a marked table as a settings sheet. The result is a
// candidate: it is not accepted meaning and carries no authority.
func ParseSettingsTable(table MarkdownTable) (SettingSheetAuthoring, error) {
	var out SettingSheetAuthoring
	markError := func(message string) error {
		return &ParseError{Pos: table.Mark.Start, End: table.Mark.End, Msg: message}
	}
	words := table.Words
	if len(words) == 0 || words[0].Text != "settings" {
		return out, markError("unknown tei mark; a settings table is marked <!-- tei: settings <name> [owner=<owner>] [refresh=<when>] [database=<alias>] -->")
	}
	if len(words) < 2 {
		return out, markError("a settings mark must name the sheet it defines")
	}
	sheetWord := words[1]
	if !strings.Contains(sheetWord.Text, ".") {
		return out, cellError(sheetWord, fmt.Sprintf(
			"settings sheet %q is not a qualified canonical id; write it with its namespace, for example sales.tax_rate", sheetWord.Text))
	}
	sheetID, err := core.ParseCanonicalID(sheetWord.Text)
	if err != nil {
		return out, cellError(sheetWord, fmt.Sprintf("the settings sheet name %q is not a canonical id: %v", sheetWord.Text, err))
	}
	out.Sheet, out.SheetSpan = sheetID, sheetWord.Anchor
	out.Owner = SettingOwnerDesign

	seenOption := map[string]Anchor{}
	for _, word := range words[2:] {
		name, value, hasValue := strings.Cut(word.Text, "=")
		if !hasValue || name == "" {
			return out, cellError(word, fmt.Sprintf(
				"settings mark word %q is not a key=value option; a settings mark takes %s", word.Text, settingMarkOptionsText()))
		}
		if prior, duplicate := seenOption[name]; duplicate {
			return out, cellError(word, fmt.Sprintf(
				"settings mark option %q is written more than once; the first is at %d:%d", name, prior.Start.Line, prior.Start.Column))
		}
		seenOption[name] = word.Anchor
		switch name {
		case "owner":
			owner := SettingOwner(value)
			if !owner.Valid() {
				return out, cellError(word, fmt.Sprintf(
					"settings owner %q is not one of %s", value, settingOwnersText()))
			}
			out.Owner, out.OwnerSpan = owner, word.Anchor
		case "refresh":
			refresh := SettingRefresh(value)
			if !refresh.Valid() && !settingInterval(refresh) {
				return out, cellError(word, fmt.Sprintf(
					"settings refresh %q is not a refresh; %s", value, settingRefreshHelp))
			}
			out.Refresh, out.RefreshSpan = refresh, word.Anchor
		case "database":
			alias, err := core.ParseLocalName(value)
			if err != nil {
				return out, cellError(word, fmt.Sprintf("settings database must name an Application database alias: %v", err))
			}
			out.DatabaseAlias, out.DatabaseSpan = alias, word.Anchor
		default:
			return out, cellError(word, fmt.Sprintf(
				"settings mark has no option named %q; a settings mark takes %s", name, settingMarkOptionsText()))
		}
	}

	if out.DatabaseAlias != "" && out.Owner != SettingOwnerOperation {
		return out, settingSpanError(out.DatabaseSpan, "database= applies only to owner=operation settings")
	}

	columns := map[SettingSheetColumn]int{}
	for i, header := range table.Header {
		column := SettingSheetColumn(header.Text)
		known := false
		for _, candidate := range SettingSheetColumns {
			known = known || candidate == column
		}
		if !known {
			return out, cellError(header, fmt.Sprintf(
				"unknown column %q; a settings table has the columns setting, type, required, initial, secret, note", header.Text))
		}
		if _, duplicate := columns[column]; duplicate {
			return out, cellError(header, fmt.Sprintf("column %q appears more than once", header.Text))
		}
		columns[column] = i
	}
	for _, required := range requiredSettingSheetColumns {
		if _, present := columns[required]; !present {
			return out, &ParseError{Pos: table.Mark.Start, End: table.Mark.End,
				Msg: fmt.Sprintf("a settings table needs the column %q", required)}
		}
	}

	// A delegated sheet that states no refresh leaves the runtime with no
	// promise it can keep: either the value is stale for an unbounded time, or
	// it changes in the middle of an operation. The design owner has no such
	// problem because its values travel with the code.
	if out.Owner != SettingOwnerDesign && out.Refresh == "" {
		return out, markError(fmt.Sprintf(
			"settings sheet %s is owned by %s, so it must state refresh=: a value maintained after the application is built needs a stated read time",
			out.Sheet, out.Owner))
	}
	// The converse: a design-owned sheet's values cannot be refreshed, because
	// nothing outside the generated application can change them. Accepting the
	// word would describe an operation the sheet cannot have.
	if out.Owner == SettingOwnerDesign && out.Refresh != "" {
		return out, settingSpanError(seenOption["refresh"], fmt.Sprintf(
			"settings sheet %s is owned by the design, so its values change with the application; remove refresh= or delegate the values with owner=operation or owner=environment",
			out.Sheet))
	}

	cell := func(row []MarkdownCell, column SettingSheetColumn) (MarkdownCell, bool) {
		index, present := columns[column]
		if !present || index >= len(row) {
			return MarkdownCell{}, false
		}
		return row[index], true
	}
	seen := map[string]Anchor{}
	for _, row := range table.Rows {
		nameCell, _ := cell(row, SettingSheetColumnSetting)
		typeCell, _ := cell(row, SettingSheetColumnType)
		if nameCell.Text == "" {
			return out, cellError(nameCell, "the setting cell is empty; every row names one setting")
		}
		if typeCell.Text == "" {
			return out, cellError(typeCell, fmt.Sprintf("setting %s has no type; an empty cell is not read as a default type", nameCell.Text))
		}
		if !strings.Contains(typeCell.Text, ".") {
			return out, cellError(typeCell, fmt.Sprintf(
				"type %q is not a qualified canonical id; write it with its namespace, for example std.%s", typeCell.Text, typeCell.Text))
		}
		typeRef, err := core.ParseCanonicalID(typeCell.Text)
		if err != nil {
			return out, cellError(typeCell, err.Error())
		}
		if prior, duplicate := seen[nameCell.Text]; duplicate {
			return out, cellError(nameCell, fmt.Sprintf(
				"setting %s is written more than once; the first row is at %d:%d",
				nameCell.Text, prior.Start.Line, prior.Start.Column))
		}
		seen[nameCell.Text] = nameCell.Anchor
		setting := SettingRow{Name: nameCell.Text, Type: typeRef, NameSpan: nameCell.Anchor, TypeSpan: typeCell.Anchor}
		if requiredCell, present := cell(row, SettingSheetColumnRequired); present {
			setting.RequiredSpan = requiredCell.Anchor
			switch requiredCell.Text {
			case "yes":
				setting.Required = true
			case "no", "":
			default:
				return out, cellError(requiredCell, fmt.Sprintf("required is written yes or no, not %q", requiredCell.Text))
			}
		}
		if initialCell, present := cell(row, SettingSheetColumnInitial); present {
			setting.InitialSpan = initialCell.Anchor
			// An empty initial cell is stated absence, never the empty text:
			// the empty text is written "" like every text value.
			if initialCell.Text != "" {
				setting.HasInitial = true
				setting.Initial = initialCell.Text
			}
		}
		if secretCell, present := cell(row, SettingSheetColumnSecret); present {
			setting.SecretSpan = secretCell.Anchor
			switch secretCell.Text {
			case "yes":
				setting.HasSecret, setting.Secret = true, true
			case "no", "":
				setting.HasSecret = true
			default:
				return out, cellError(secretCell, fmt.Sprintf("secret is written yes or no, not %q", secretCell.Text))
			}
		}
		if noteCell, present := cell(row, SettingSheetColumnNote); present {
			setting.NoteSpan = noteCell.Anchor
			if strings.ContainsAny(noteCell.Text, "\"\\") {
				return out, cellError(noteCell, "a note cell cannot contain a double quote or a backslash")
			}
			setting.Note = noteCell.Text
		}
		// A secret with a stated initial value writes the secret into the
		// repository. That is not a spelling mistake; it is a leak the design
		// can prevent, so it is refused at the cell that holds the value.
		if setting.Secret && setting.HasInitial {
			return out, settingSpanError(setting.InitialSpan, fmt.Sprintf(
				"setting %s is secret and also states an initial value; a secret must not be written into the design Source", setting.Name))
		}
		// A required, environment-owned setting is supplied by every
		// deployment. Stating an initial value would be a value the deployment
		// silently inherits while the sheet claims it is required.
		if setting.Required && out.Owner == SettingOwnerEnvironment && setting.HasInitial {
			return out, settingSpanError(setting.InitialSpan, fmt.Sprintf(
				"setting %s is required and owned by the environment, so it must not state an initial value; each deployment supplies it", setting.Name))
		}
		// Conversely, a design-owned setting is a value the application
		// carries. Required means it must be present; no initial value means
		// the sheet leaves it undefined, which is a different statement.
		if setting.Required && out.Owner == SettingOwnerDesign && !setting.HasInitial {
			return out, settingSpanError(setting.InitialSpan, fmt.Sprintf(
				"setting %s is required and owned by the design, so it must state an initial value; a design-owned value cannot be supplied later",
				setting.Name))
		}
		out.Rows = append(out.Rows, setting)
	}
	if len(out.Rows) == 0 {
		return out, markError(fmt.Sprintf(
			"settings sheet %s declares no settings; a settings table with no rows has no structure to generate", out.Sheet))
	}
	return out, nil
}
