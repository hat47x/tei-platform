package workspace

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/sourceindex"
	"tei/internal/syntax"
)

// loadSourceAnchor is the exact byte range of a declaration as the Load-time
// parse recorded it. Source Index uses it instead of parsing the file a second
// time, so the value and its position cannot come from two different readings.
type loadSourceAnchor struct {
	File  string
	Start int
	End   int
	// These are navigation sites, not proof of edit coverage. The
	// operator signature can be in a document loaded after the rule.
	ruleAttributes []syntax.RuleReference
	ruleInputs     []syntax.RuleInputAssignment
}

// inputSpans selects authored tokens by their original value before resolving
// any operator. A later change to a World assignment cannot relabel those
// bytes. Equal values assigned to different names retain separate spans.
func (a loadSourceAnchor) inputSpans(value string) map[string]syntax.Anchor {
	var spans map[string]syntax.Anchor
	for i := range a.ruleInputs {
		input := &a.ruleInputs[i]
		if input.Value == value {
			if spans == nil {
				spans = make(map[string]syntax.Anchor)
			}
			spans[input.Name] = input.ValueSpan
		}
	}
	return spans
}

// MarkdownRuleSubjectUsages reports only authored attribute tokens. A named
// value needs the complete operator contract; its spelling is not evidence.
func (r Result) MarkdownRuleSubjectUsages(subject sourceindex.Subject) []sourceindex.Reference {
	if subject.Kind != "semantic-attribute" || len(r.sourceAnchors) == 0 {
		return nil
	}
	var operators []semantic.Operator
	var uses []sourceindex.Reference
	for _, ns := range r.World.Semantics {
		for _, rule := range ns.Validations {
			anchor, ok := r.sourceAnchors["semantic-validation:"+string(rule.ID)]
			if !ok {
				continue
			}
			use := func(span syntax.Anchor) {
				uses = append(uses, sourceindex.Reference{
					Subject: subject, ArtifactPath: anchor.File,
					Range: sourceRange(span), Role: sourceindex.RoleUsage,
				})
			}
			for _, attr := range anchor.ruleAttributes {
				if attr.Text == subject.ID {
					use(attr.Anchor)
				}
			}
			spans := anchor.inputSpans(subject.ID)
			if len(spans) == 0 {
				continue
			}
			if operators == nil {
				operators = []semantic.Operator{}
				for _, ns := range r.World.Semantics {
					operators = append(operators, ns.Operators...)
				}
			}
			reads, err := semantic.ProjectRuleDirectReads(rule, operators)
			if err != nil {
				// Navigation does not validate a World. Keep the explicit
				// subject, but never guess a binding for an unresolved rule.
				continue
			}
			for _, input := range reads.Inputs {
				// Signature order need not match assignment order. The
				// implicit subject has no named assignment in the source.
				if span, ok := spans[input.Name]; ok && !input.IsLiteral && string(input.Attribute) == subject.ID {
					use(span)
				}
			}
		}
	}
	return uses
}

// AllMarkdownRuleSubjectUsages reports every authored attribute token any
// accepted Markdown rule names, together with the position it is written at.
//
// A caller that projects one feature's change scope needs all of them: it asks
// which subjects the feature declares, and those subjects are not known before
// the projection runs. The candidates are read from the anchors, then resolved
// by the same per-subject accessor, so the "a named value needs the operator
// contract" rule is not restated or loosened here.
func (r Result) AllMarkdownRuleSubjectUsages() []sourceindex.Reference {
	if len(r.sourceAnchors) == 0 {
		return nil
	}
	// A map key collision is not possible: the anchor text is the attribute
	// identity the per-subject accessor compares against.
	candidates := map[string]bool{}
	for _, anchor := range r.sourceAnchors {
		for _, attr := range anchor.ruleAttributes {
			if attr.Text != "" {
				candidates[attr.Text] = true
			}
		}
		for _, input := range anchor.ruleInputs {
			if input.Value != "" {
				candidates[input.Value] = true
			}
		}
	}
	var ids []string
	for id := range candidates {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var uses []sourceindex.Reference
	for _, id := range ids {
		uses = append(uses, r.MarkdownRuleSubjectUsages(sourceindex.Subject{Kind: "semantic-attribute", ID: id})...)
	}
	return uses
}

func joinWorkspacePath(root, slashPath string) string {
	return filepath.Join(root, filepath.FromSlash(slashPath))
}

// loadRuleAuthoringMarkdown is the built-in implementation of
// tei.rule-authoring/v0 for TEI Markdown. It converts every rule of every
// definition region into the existing semantic.Validation and appends it to
// the namespace the region names. It adds no validation kind and no second
// meaning model: the existing validator and evaluator read the result as they
// read a `validation` declaration.
//
// A source is all or nothing. One unreadable region, one unresolved reference,
// or one identity that is already declared elsewhere stops the whole source,
// so a partly read document never contributes plausible-looking meaning.
func loadRuleAuthoringMarkdown(root string, r *Result, filename string, src []byte) (int, int, error) {
	regions, err := syntax.ParseRuleAuthoringMarkdown(string(src))
	if err != nil {
		return 0, 0, r.collectSourceError(filename, err)
	}
	return mergeAuthoringMarkdown(root, r, filename, regions, nil)
}

// loadAuthoringMarkdown is the built-in implementation of tei.authoring/v1
// for TEI Markdown. It reads what tei.rule-authoring/v0 reads from `tei`
// fences and, in addition, Data item tables marked with a tei comment. A
// table becomes the existing semantic.Data; no new meaning model is added.
func loadAuthoringMarkdown(root string, r *Result, filename string, src []byte) (int, int, error) {
	document, err := syntax.ScanTEIMarkdownDocument(string(src))
	if err != nil {
		return 0, 0, r.collectSourceError(filename, err)
	}
	regions, err := syntax.ParseRuleAuthoringRegions(string(src), document.Regions)
	if err != nil {
		return 0, 0, r.collectSourceError(filename, err)
	}
	tables := make([]syntax.DataTableAuthoring, 0, len(document.Tables))
	var caseTables []syntax.OperatorCasesAuthoring
	var rowCaseTables []syntax.OperatorRowCasesAuthoring
	var decisionTables []syntax.DecisionAuthoring
	rows := 0
	var exampleTables []syntax.RuleExampleAuthoring
	var settingsTables []syntax.SettingSheetAuthoring
	var messageTables []syntax.MessageTableAuthoring
	var featureIndexes []syntax.FeatureIndexAuthoring
	relative := relPath(root, filename)
	for _, table := range document.Tables {
		// The first word of the mark says what the table defines.
		switch table.Words[0].Text {
		case "data":
			parsed, err := syntax.ParseDataTable(table)
			if err != nil {
				return 0, 0, r.collectSourceError(filename, err)
			}
			tables = append(tables, parsed)
		case "decision":
			parsed, err := syntax.ParseDecisionTable(table)
			if err != nil {
				return 0, 0, r.collectSourceError(filename, err)
			}
			decisionTables = append(decisionTables, parsed)
		case "settings":
			parsed, err := syntax.ParseSettingsTable(table)
			if err != nil {
				return 0, 0, r.collectSourceError(filename, err)
			}
			settingsTables = append(settingsTables, parsed)
		case "messages":
			parsed, err := syntax.ParseMessageTable(table)
			if err != nil {
				return 0, 0, r.collectSourceError(filename, err)
			}
			messageTables = append(messageTables, parsed)
		case "cases":
			// Two forms share the mark. The one-record form has no answer in
			// the mark; the row form states it there (section 8.1).
			//
			// The word count tells them apart: the row form names the answer,
			// so its mark has more words than the one-record form's three.
			if len(table.Words) >= 4 {
				parsed, err := syntax.ParseOperatorRowCasesTable(table)
				if err != nil {
					return 0, 0, r.collectSourceError(filename, err)
				}
				rowCaseTables = append(rowCaseTables, parsed)
				rows++
				break
			}
			parsed, err := syntax.ParseOperatorCasesTable(table)
			if err != nil {
				return 0, 0, r.collectSourceError(filename, err)
			}
			caseTables = append(caseTables, parsed)
		case "example":
			parsed, err := syntax.ParseRuleExampleTable(table)
			if err != nil {
				return 0, 0, r.collectSourceError(filename, err)
			}
			exampleTables = append(exampleTables, parsed)
		case "feature":
			// A feature index is not meaning: it names a unit of the design
			// assets and its reading order. It is read here so the index
			// document is still a TEI Markdown source, but it adds no World
			// element. The file name is checked rather than inferred: an index
			// anywhere else would make "where does this feature start" a
			// corpus search.
			if filepath.Base(filename) != featureIndexFileName {
				return 0, 0, r.collectSourceError(filename, &syntax.ParseError{
					Pos: table.Mark.Start, End: table.Mark.End,
					Msg: "a feature index must be a file named " + featureIndexFileName + "; this feature mark is in " + filepath.Base(filename),
				})
			}
			if len(featureIndexes) > 0 {
				return 0, 0, r.collectSourceError(filename, &syntax.ParseError{
					Pos: table.Mark.Start, End: table.Mark.End,
					Msg: "a document declares more than one feature index; one index.tei.md names one feature",
				})
			}
			parsed, err := syntax.ParseFeatureIndexTable(table)
			if err != nil {
				return 0, 0, r.collectSourceError(filename, err)
			}
			featureIndexes = append(featureIndexes, parsed)
		default:
			return 0, 0, r.collectSourceError(filename, &syntax.ParseError{Pos: table.Mark.Start, End: table.Mark.End,
				Msg: "unknown tei mark; a table is marked <!-- tei: data <Name> in <namespace> -->, <!-- tei: settings <name> [owner=<owner>] [refresh=<when>] -->, <!-- tei: messages <name> [editable=text@<lang>,...] [refresh=<when>] -->, <!-- tei: cases of <operator> -->, <!-- tei: example of <data> -->, <!-- tei: decision of <operator> unique --> or <!-- tei: feature <feature-id> -->"})
		}
	}
	regionCount, definitions, err := mergeAuthoringMarkdown(root, r, filename, regions, tables)
	if err != nil {
		return 0, 0, err
	}
	for _, authoring := range featureIndexes {
		r.FeatureIndexes = append(r.FeatureIndexes, featureIndexOf(relative, authoring))
	}
	// Examples are attached after every source is read, because the operator
	// may be declared in a document that is read later.
	for _, table := range caseTables {
		r.pendingOperatorCases = append(r.pendingOperatorCases, pendingOperatorCases{
			filename: filename, relative: relative, table: table,
		})
	}
	// A row example also waits until every source is read, because it names
	// an operator the document may not declare.
	for _, table := range rowCaseTables {
		r.pendingOperatorRowCases = append(r.pendingOperatorRowCases, pendingOperatorRowCases{
			filename: filename, relative: relative, table: table,
		})
	}
	// Example records define nothing. They are resolved after every source is
	// read and kept beside the World.
	for _, table := range exampleTables {
		r.pendingRuleExamples = append(r.pendingRuleExamples, pendingRuleExample{
			filename: filename, relative: relative, table: table,
		})
	}
	// A decision table names an operator the document may not declare, so it is
	// resolved after every source is read and kept beside the World.
	for _, table := range decisionTables {
		r.pendingDecisionTables = append(r.pendingDecisionTables, pendingDecisionTable{
			filename: filename, relative: relative, table: table,
		})
	}
	// A settings sheet's structure is a definition, but the types it names may
	// be declared in a document read later, so its types are resolved after
	// every source is read, like an example's subjects.
	for _, table := range settingsTables {
		r.pendingSettingsSheets = append(r.pendingSettingsSheets, pendingSettingsSheet{
			filename: filename, relative: relative, table: table,
		})
	}
	// A message table needs no deferred resolution: its placeholder contract is
	// checked against itself, and its identities are the table's own. It is
	// kept as its own declaration so a projection can read which texts are
	// delegated without consulting a settings sheet.
	for _, table := range messageTables {
		r.MessageTables = append(r.MessageTables, messageTableOf(relative, table))
	}
	return regionCount + len(caseTables) + rows + len(exampleTables) + len(decisionTables) + len(settingsTables) + len(messageTables) + len(featureIndexes),
		definitions + len(caseTables) + rows + len(decisionTables) + len(settingsTables) + len(messageTables) + len(featureIndexes), nil
}

// pendingOperatorCases is a case table read during Load and not yet attached
// to the operator it names.
type pendingOperatorCases struct {
	filename string
	relative string
	table    syntax.OperatorCasesAuthoring
}

// pendingOperatorRowCases is a row-example table read during Load and not yet
// attached to the operator it names.
type pendingOperatorRowCases struct {
	filename string
	relative string
	table    syntax.OperatorRowCasesAuthoring
}

// attachOperatorCases adds every case table to the operator it names. A table
// for an operator no source declares, and a second table for one operator,
// stop the Load at the table's own position.
func attachOperatorCases(r *Result) error {
	attached := map[core.CanonicalID]pendingOperatorCases{}
	for _, pending := range r.pendingOperatorCases {
		table := pending.table
		fail := func(message string) error {
			return r.collectSourceError(pending.filename, &syntax.ParseError{
				Pos: table.OperatorSpan.Start, End: table.OperatorSpan.End, Msg: message})
		}
		if prior, duplicate := attached[table.Operator]; duplicate {
			if err := fail(fmt.Sprintf("operator %s already has a case table at %s:%d:%d; write its examples in one table",
				table.Operator, filepath.ToSlash(prior.relative), prior.table.OperatorSpan.Start.Line, prior.table.OperatorSpan.Start.Column)); err != nil {
				return err
			}
			continue
		}
		found := false
		for i := range r.World.Semantics {
			for j := range r.World.Semantics[i].Operators {
				operator := &r.World.Semantics[i].Operators[j]
				if operator.ID != table.Operator {
					continue
				}
				// An example carries one value. An operator that declares more
				// than one input cannot be stated by such a table: the other
				// inputs would go unstated, and the example would say something
				// the author never wrote. The reader refuses that shape when it
				// decides a rule, but a Workspace nobody reads would then pass
				// validate and fail only at read time. Refuse it here, at the
				// table, so one statement has one diagnosis.
				// The operator is declared here, so "no source declares it" is
				// not a second finding: one statement gets one diagnosis.
				found = true
				// An example carries one value. An operator that declares more
				// than one input cannot be stated by such a table: the other
				// inputs would go unstated, and the example would say something
				// the author never wrote. The reader refuses that shape when it
				// decides a rule, but a Workspace nobody reads would then pass
				// validate and fail only at read time. Refuse it here, at the
				// table, so one statement has one diagnosis (#5894).
				multiInputTable := len(operator.Inputs) > 1
				for _, example := range table.Cases {
					if multiInputTable && example.Value.Inputs == nil {
						names := make([]string, 0, len(operator.Inputs))
						for _, input := range operator.Inputs {
							names = append(names, input.Name)
						}
						return r.collectSourceError(pending.filename, &syntax.ParseError{
							Pos: table.OperatorSpan.Start, End: table.OperatorSpan.End,
							Msg: fmt.Sprintf(
								"TEI_OPERATOR_EXAMPLE_SHAPE_MISMATCH: operator %s declares %d inputs (%s), but its examples carry one value; an example can state a single-input operator only",
								operator.ID, len(operator.Inputs), strings.Join(names, ", ")),
						})
					}
				}
				// A column that names no declared input would make an example
				// nobody can check. The declaration is in hand here, so the names
				// are checked now rather than only when a rule is evaluated.
				declared := operatorInputNames(*operator)
				for _, example := range table.Cases {
					for name := range example.Value.Inputs {
						if !declared[name] {
							span, ok := table.InputHeaderSpans[name]
							if !ok {
								span = example.InputSpans[name]
							}
							return r.collectSourceError(pending.filename, &syntax.ParseError{
								Pos: span.Start, End: span.End,
								Msg: fmt.Sprintf("operator %s declares no input named %q; an example column is one of its input names", operator.ID, name),
							})
						}
					}
					// A declared input the example does not state leaves that
					// input unread, so the example is not one the implementation
					// can be asked about. The reader refuses that shape when it
					// decides a rule; refusing it here means a Workspace nobody
					// reads cannot pass validate with an example that would then
					// fail only at read time.
					for _, input := range operatorInputNamesInOrder(*operator) {
						if _, stated := example.Value.Inputs[input]; stated {
							continue
						}
						if example.Value.NoValueInputs[input] {
							// Section 8.3: an empty cell states that the record
							// holds no value. That is a stated input, not a
							// missing one, so it is not refused here.
							continue
						}
						if input == "value" && len(operator.Inputs) <= 1 {
							// The unnamed single-input form states its value in
							// the value cell, not in Inputs.
							continue
						}
						return r.collectSourceError(pending.filename, &syntax.ParseError{
							Pos: example.ExpectSpan.Start, End: example.ExpectSpan.End,
							Msg: fmt.Sprintf("operator %s declares input %q, but this example states no value for it", operator.ID, input),
						})
					}
					// A cell is written the way section 8.3 fixes for the input's
					// declared type. The table reader accepted every writing a
					// type can state, because the signature was not known there;
					// the declaration is in hand here, so a cell of the wrong
					// type is refused at the cell. The validator refuses the
					// same statement, but its Subject is the operator, so the
					// author would land on the declaration instead of the cell
					// to fix (#4359).
					inputTypes := operatorInputTypes(*operator)
					for name, value := range example.Value.Inputs {
						if semantic.IsOperatorCaseNotFetchedWord(value) {
							// Every type's cell may state that nobody read it.
							continue
						}
						span := example.InputSpans[name]
						if span == (syntax.Anchor{}) {
							span = example.ValueSpan
						}
						inputType := inputTypes[name]
						if inputType == semantic.OperatorInputPresence {
							if !semantic.IsOperatorCasePresenceWord(value) {
								return r.collectSourceError(pending.filename, &syntax.ParseError{
									Pos: span.Start, End: span.End,
									Msg: fmt.Sprintf("operator %s reads input %q as presence, so its example cell %q must be %s or %s",
										operator.ID, name, value,
										semantic.OperatorCasePresencePresent, semantic.OperatorCasePresenceAbsent),
								})
							}
							continue
						}
						if _, err := semantic.ParseOperatorInputValue(inputType, value); err != nil {
							return r.collectSourceError(pending.filename, &syntax.ParseError{
								Pos: span.Start, End: span.End,
								Msg: fmt.Sprintf("operator %s reads input %q as %s, so its example cell %q is not a value of that type: %v",
									operator.ID, name, inputType, value, err),
							})
						}
					}
					if example.Value.ValueNoValue {
						// Section 8.3: the empty cell states that the record holds
						// no value. There is no text to read as the input's type,
						// so the cell is carried as that state and not parsed.
						operator.Cases = append(operator.Cases, example.Value)
						continue
					}
					if example.Value.Inputs == nil && len(operator.Inputs) <= 1 {
						// The single-value form states its cell in Value, and the
						// one input's type decides how it is written.
						cell := example.Value.Value
						if !semantic.IsOperatorCaseNotFetchedWord(cell) {
							if _, err := semantic.ParseOperatorInputValue(inputTypes["value"], cell); err != nil {
								span := example.ValueSpan
								if span == (syntax.Anchor{}) {
									span = example.ExpectSpan
								}
								return r.collectSourceError(pending.filename, &syntax.ParseError{
									Pos: span.Start, End: span.End,
									Msg: fmt.Sprintf("operator %s reads input %q as %s, so its example cell %q is not a value of that type: %v",
										operator.ID, "value", inputTypes["value"], cell, err),
								})
							}
						}
					}
					operator.Cases = append(operator.Cases, example.Value)
				}
			}
		}
		if !found {
			if err := fail(fmt.Sprintf("the examples are for operator %s, but no source declares that operator", table.Operator)); err != nil {
				return err
			}
			continue
		}
		attached[table.Operator] = pending
	}
	r.pendingOperatorCases = nil
	if err := attachOperatorRowCases(r); err != nil {
		return err
	}
	return nil
}

// attachOperatorRowCases adds every row-example table to the operator it names.
// A table for an operator no source declares stops the Load at the table's
// position. Section 8.1 fixes the rest: one operator may have several row
// examples, but not two that state the same rows, and not a row example beside
// the one-record form.
func attachOperatorRowCases(r *Result) error {
	seen := map[core.CanonicalID][]pendingOperatorRowCases{}
	for _, pending := range r.pendingOperatorRowCases {
		table := pending.table
		fail := func(span syntax.Anchor, message string) error {
			return r.collectSourceError(pending.filename, &syntax.ParseError{
				Pos: span.Start, End: span.End, Msg: message})
		}
		found := false
		for i := range r.World.Semantics {
			for j := range r.World.Semantics[i].Operators {
				operator := &r.World.Semantics[i].Operators[j]
				if operator.ID != table.Operator {
					continue
				}
				found = true
				if !declaresRowScopedInput(*operator) {
					if err := fail(table.OperatorSpan, fmt.Sprintf(
						"operator %s declares no input read over all rows, so its example is marked <!-- tei: cases of %s --> without expecting",
						operator.ID, operator.ID)); err != nil {
						return err
					}
					continue
				}
				if len(operator.Cases) > 0 {
					// The two forms state different things about one operator;
					// section 8.1 refuses the mix rather than reading one of
					// them as the other.
					if err := fail(table.OperatorSpan, fmt.Sprintf(
						"operator %s already has a one-record example; a row example and a one-record example cannot state the same operator",
						operator.ID)); err != nil {
						return err
					}
					continue
				}
				for _, prior := range seen[operator.ID] {
					if !semantic.SameOperatorRowCaseStates(prior.table.Case, table.Case) {
						continue
					}
					if err := fail(table.OperatorSpan, fmt.Sprintf(
						"operator %s already has this row example at %s:%d:%d; one example is stated once",
						operator.ID, filepath.ToSlash(prior.relative),
						prior.table.OperatorSpan.Start.Line, prior.table.OperatorSpan.Start.Column)); err != nil {
						return err
					}
				}
				if err := requireRowCaseNamesMatchSignature(*operator, table, fail); err != nil {
					return err
				}
				// A cell is written the way section 8.3 fixes for its input's
				// declared type. The table reader kept every writing a type can
				// state, because the signature was not known there; the
				// declaration is in hand here, so a cell of the wrong type is
				// refused at the cell. The evaluator refuses the same statement
				// when it selects an implementation, which is too late for
				// `tei validate` to be useful: the Workspace passes and then the
				// first read fails (#4359).
				inputTypes := operatorInputTypes(*operator)
				for rowIndex, row := range table.Case.Rows {
					for name, text := range row {
						if text == semantic.RowCellNoValue || semantic.IsOperatorCaseNotFetchedWord(text) {
							// Every type's cell may hold no value or say that
							// nobody read it (sections 8.3 and 8.1).
							continue
						}
						span, ok := table.CellSpans[rowIndex][name]
						if !ok {
							span = table.OperatorSpan
						}
						inputType := inputTypes[name]
						if inputType == semantic.OperatorInputPresence {
							// A presence cell states one of two words; the row
							// reader already accepts those two, and any other
							// cell of the column is refused here (section 8.6).
							if !semantic.IsOperatorCasePresenceWord(text) {
								return fail(span, fmt.Sprintf(
									"operator %s reads input %q as presence, so its row %d cell %q must be %s or %s",
									operator.ID, name, rowIndex+1, text,
									semantic.OperatorCasePresencePresent, semantic.OperatorCasePresenceAbsent))
							}
							continue
						}
						if _, err := semantic.ParseOperatorInputValue(inputType, text); err != nil {
							return fail(span, fmt.Sprintf(
								"operator %s reads input %q as %s, so its row %d cell %q is not a value of that type: %v",
								operator.ID, name, inputType, rowIndex+1, text, err))
						}
					}
				}
				operator.RowCases = append(operator.RowCases, table.Case)
			}
		}
		if !found {
			if err := fail(table.OperatorSpan, fmt.Sprintf(
				"the example is for operator %s, but no source declares that operator", table.Operator)); err != nil {
				return err
			}
			continue
		}
		seen[table.Operator] = append(seen[table.Operator], pending)
	}
	r.pendingOperatorRowCases = nil
	return nil
}

// declaresRowScopedInput reports whether some declared input reads every row.
func declaresRowScopedInput(operator semantic.Operator) bool {
	for _, input := range operator.Inputs {
		if input.OfEachRow {
			return true
		}
	}
	return false
}

// requireRowCaseNamesMatchSignature matches the table's columns to the inputs
// the operator declares: a column naming an input it does not take, and a
// declared input the table does not state, are both refused at the table.
func requireRowCaseNamesMatchSignature(
	operator semantic.Operator,
	table syntax.OperatorRowCasesAuthoring,
	fail func(syntax.Anchor, string) error,
) error {
	declared := make(map[string]bool, len(operator.Inputs))
	for _, input := range operator.Inputs {
		if input.Name == "" {
			declared["value"] = true
			continue
		}
		declared[input.Name] = true
	}
	for name, span := range table.InputHeaderSpans {
		if declared[name] {
			continue
		}
		if err := fail(span, fmt.Sprintf(
			"operator %s declares no input named %q; a row example column is one of its input names",
			operator.ID, name)); err != nil {
			return err
		}
	}
	for _, input := range operator.Inputs {
		name := input.Name
		if name == "" {
			name = "value"
		}
		if _, stated := table.InputHeaderSpans[name]; !stated {
			if err := fail(table.OperatorSpan, fmt.Sprintf(
				"operator %s declares input %q, but this row example has no column for it",
				operator.ID, name)); err != nil {
				return err
			}
		}
	}
	return nil
}

// mergeAuthoringMarkdown adds the definitions of one source to the World, or
// none of them.
func mergeAuthoringMarkdown(root string, r *Result, filename string, regions []syntax.RuleAuthoringMarkdownRegion, tables []syntax.DataTableAuthoring) (int, int, error) {
	relative := relPath(root, filename)

	// Report every problem of the source before deciding to contribute nothing.
	rejected := false
	declaredOperators := map[core.CanonicalID]SourceLocation{}
	reject := func(span syntax.Anchor, message string) error {
		rejected = true
		return r.collectSourceError(filename, &syntax.ParseError{Pos: span.Start, End: span.End, Msg: message})
	}
	for _, region := range regions {
		for _, issue := range region.Rules.Issues {
			if err := reject(issue.Span, issue.Error()); err != nil {
				return 0, 0, err
			}
		}
		if len(region.Rules.Issues) == 0 && (len(region.Rules.Value.Validations) != len(region.Rules.File.Rules) ||
			len(region.Rules.Value.Operators) != len(region.Rules.File.Operators)) {
			if err := reject(region.Region.Open, "a declaration of this region produced no meaning"); err != nil {
				return 0, 0, err
			}
		}
		for _, operator := range region.Rules.File.Operators {
			key := "semantic-operator:" + string(operator.ID)
			prior, declared := r.Sources[key]
			if !declared {
				prior, declared = declaredOperators[operator.ID]
			}
			if declared {
				message := fmt.Sprintf("operator %s is already declared at %s:%d:%d; one identity cannot have two declarations",
					operator.ID, filepath.ToSlash(prior.File), prior.Line, prior.Column)
				if err := reject(operator.IDSpan, message); err != nil {
					return 0, 0, err
				}
				continue
			}
			declaredOperators[operator.ID] = SourceLocation{File: relative, Line: operator.IDSpan.Start.Line, Column: operator.IDSpan.Start.Column}
		}
		for _, rule := range region.Rules.File.Rules {
			if prior, declared := r.Sources["semantic-validation:"+string(rule.ID)]; declared {
				message := fmt.Sprintf("%s is already declared at %s:%d:%d; one identity cannot have two declarations",
					rule.ID, filepath.ToSlash(prior.File), prior.Line, prior.Column)
				if err := reject(rule.IDSpan, message); err != nil {
					return 0, 0, err
				}
			}
		}
	}
	declaredData := map[core.CanonicalID]SourceLocation{}
	for _, table := range tables {
		id := table.Value.ID
		prior, declared := r.Sources["semantic-data:"+string(id)]
		if !declared {
			prior, declared = declaredData[id]
		}
		if declared {
			message := fmt.Sprintf("data %s is already declared at %s:%d:%d; one identity cannot have two declarations",
				id, filepath.ToSlash(prior.File), prior.Line, prior.Column)
			if err := reject(table.SymbolSpan, message); err != nil {
				return 0, 0, err
			}
			continue
		}
		declaredData[id] = SourceLocation{File: relative, Line: table.SymbolSpan.Start.Line, Column: table.SymbolSpan.Start.Column}
	}
	if rejected {
		return 0, 0, nil
	}

	byNamespace := map[core.CanonicalID]int{}
	for i, existing := range r.World.Semantics {
		byNamespace[existing.ID] = i
	}
	record := func(key string, span syntax.Anchor) {
		r.Sources[key] = SourceLocation{File: relative, Line: span.Start.Line, Column: span.Start.Column}
		if r.sourceAnchors == nil {
			r.sourceAnchors = map[string]loadSourceAnchor{}
		}
		r.sourceAnchors[key] = loadSourceAnchor{File: relative, Start: span.Start.Offset, End: span.End.Offset}
	}
	definitions := 0
	for _, region := range regions {
		file := region.Rules.File
		idx, known := byNamespace[file.Namespace]
		if !known {
			idx = len(r.World.Semantics)
			byNamespace[file.Namespace] = idx
			r.World.Semantics = append(r.World.Semantics, semantic.Namespace{ID: file.Namespace})
			record("semantic:"+string(file.Namespace), file.NamespaceSpan)
		}
		for i, validation := range region.Rules.Value.Validations {
			r.World.Semantics[idx].Validations = append(r.World.Semantics[idx].Validations, validation)
			key := "semantic-validation:" + string(validation.ID)
			record(key, file.Rules[i].IDSpan)
			anchor := r.sourceAnchors[key]
			rule := file.Rules[i]
			anchor.ruleAttributes = []syntax.RuleReference{rule.Subject}
			for _, ref := range []*syntax.RuleReference{rule.Compared, rule.PeriodEnd, rule.GroupBy} {
				if ref != nil {
					anchor.ruleAttributes = append(anchor.ruleAttributes, *ref)
				}
			}
			anchor.ruleInputs = rule.Inputs
			r.sourceAnchors[key] = anchor
			definitions++
		}
		for i, operator := range region.Rules.Value.Operators {
			r.World.Semantics[idx].Operators = append(r.World.Semantics[idx].Operators, operator)
			record("semantic-operator:"+string(operator.ID), file.Operators[i].IDSpan)
			definitions++
		}
		if r.semanticFilesByNamespace == nil {
			r.semanticFilesByNamespace = make(map[string][]string)
		}
		namespace := string(file.Namespace)
		listed := false
		for _, existing := range r.semanticFilesByNamespace[namespace] {
			listed = listed || existing == relative
		}
		if !listed {
			r.semanticFilesByNamespace[namespace] = append(r.semanticFilesByNamespace[namespace], relative)
		}
	}
	for _, table := range tables {
		idx, known := byNamespace[table.Namespace]
		if !known {
			idx = len(r.World.Semantics)
			byNamespace[table.Namespace] = idx
			r.World.Semantics = append(r.World.Semantics, semantic.Namespace{ID: table.Namespace})
			record("semantic:"+string(table.Namespace), table.NamespaceSpan)
		}
		r.World.Semantics[idx].Data = append(r.World.Semantics[idx].Data, table.Value)
		record("semantic-data:"+string(table.Value.ID), table.SymbolSpan)
		for _, attribute := range table.Attributes {
			record("semantic-attribute:"+string(attribute.Value.ID), attribute.SymbolSpan)
		}
		definitions++
		if r.semanticFilesByNamespace == nil {
			r.semanticFilesByNamespace = make(map[string][]string)
		}
		namespace := string(table.Namespace)
		listed := false
		for _, existing := range r.semanticFilesByNamespace[namespace] {
			listed = listed || existing == relative
		}
		if !listed {
			r.semanticFilesByNamespace[namespace] = append(r.semanticFilesByNamespace[namespace], relative)
		}
	}
	return len(regions) + len(tables), definitions, nil
}

// operatorInputNames is the set of names an operator's declared inputs answer to.
// The unnamed single-input form answers to "value".
func operatorInputNames(operator semantic.Operator) map[string]bool {
	names := map[string]bool{}
	if len(operator.Inputs) == 0 {
		names["value"] = true
		return names
	}
	for _, input := range operator.Inputs {
		name := input.Name
		if name == "" {
			name = "value"
		}
		names[name] = true
	}
	return names
}

// operatorInputNamesInOrder is the declared input names in signature order.
// The unnamed single-input form answers to "value".
func operatorInputNamesInOrder(operator semantic.Operator) []string {
	if len(operator.Inputs) == 0 {
		return []string{"value"}
	}
	names := make([]string, 0, len(operator.Inputs))
	for _, input := range operator.Inputs {
		name := input.Name
		if name == "" {
			name = "value"
		}
		names = append(names, name)
	}
	return names
}

// operatorInputTypes maps each input name an operator declares to the type its
// declaration gives, with the fixed "value" name for an unnamed single input.
func operatorInputTypes(operator semantic.Operator) map[string]semantic.OperatorInput {
	inputTypes := map[string]semantic.OperatorInput{}
	for _, input := range operator.Inputs {
		name := input.Name
		if name == "" {
			name = "value"
		}
		inputTypes[name] = input.Type
	}
	if _, named := inputTypes["value"]; !named {
		inputTypes["value"] = operator.Input
	}
	return inputTypes
}
