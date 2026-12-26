package workspace

import (
	"fmt"
	"strings"

	"tei/internal/core"
	"tei/internal/decisiontable"
	"tei/internal/semantic"
	"tei/internal/sourceindex"
	"tei/internal/syntax"
)

// DecisionTable is one business decision written as a table and resolved
// against the operator its mark names.
//
// A decision states, for one record of the Data the operator's inputs are
// items of, which answer applies. It is not part of the World: adding or
// changing a table leaves the Data, the items and the rules as they were, and a
// later stage reads the table beside the World the way it reads an example.
//
// The table is read here, against the declarations that exist, so an author who
// names an input the operator does not take, or a value the item cannot hold,
// is told at the cell. Whether the decision's answers agree with the rules that
// also speak about the record, and whether the rows leave a record out, is a
// finding about the decision, not a failure to read it: that analysis is a
// separate step, so `tei validate` can report it without refusing the
// Workspace.
type DecisionTable struct {
	// File is the Workspace-relative path of the document, with slashes.
	File string
	// Operator is the operator the table's hit policy and inputs belong to.
	Operator core.CanonicalID
	// OperatorRange is where the operator is named in the mark.
	OperatorRange sourceindex.Range
	HitPolicy     syntax.DecisionHitPolicy
	// Inputs are the condition columns, in table order, each resolved to the
	// input of the operator it names.
	Inputs []DecisionInput
	// Rows are the body rows, in table order. The order is the table's own and
	// is not a priority: under unique, a second matching row is a finding
	// whatever the order.
	Rows []DecisionTableRow
	// Domains state, per input, the records the decision claims to answer for.
	// A table with no domain answers only what its rows say, so the gap
	// analysis proves nothing below the lowest bound the rows write.
	Domains []DecisionDomain
	// AnswerKind is the kind every answer cell is written as. It is empty when
	// the mark states none, and the cells are then kept as written.
	AnswerKind syntax.DecisionAnswerKind
	// After names the decisions this one is applied after. The list is what the
	// table states about order: a decision listed here cannot be decided before
	// the decisions it names, and a chain that comes back to its start is
	// reported as a cycle.
	After []DecisionDependency
	// Derivations state, per truth input, the rules that derive its value. A
	// table with no derivation for an input leaves that input to the caller.
	Derivations []DecisionDerivation
}

// DecisionDerivation is one truth input of a decision and the rules that derive
// it, resolved against the declarations of the Workspace.
type DecisionDerivation struct {
	// Input is the input the derivation fills.
	Input string
	// Rules are the rules whose results are combined, in written order.
	Rules []core.CanonicalID
	// At is where the derivation is written.
	At sourceindex.Range
	// RuleRanges are where each rule reference is written, in the same order.
	RuleRanges []sourceindex.Range
}

// DecisionDependency is one decision this decision is applied after.
type DecisionDependency struct {
	// Operator is the decision that must be decided first.
	Operator core.CanonicalID
	// At is where the dependency is written.
	At sourceindex.Range
	// Takes is the input of this decision the earlier answer feeds, when the
	// mark states one. It is empty when the mark states the order alone.
	//
	// The table states the feed so the answer a decision reads is written
	// beside the order that produces it, instead of on a caller's command line
	// (plan/design/BRMS_DECISION_ANALYSIS_INTEGRATION_2026-11.md §67.2 候補B).
	Takes string
	// TakesAt is where the input is written, for a refusal at its words.
	TakesAt sourceindex.Range
}

// DecisionDomain is one bound a decision states on the records it answers for.
type DecisionDomain struct {
	// Input is the name of the input the bound speaks about.
	Input string
	// Range is the bound, in the input's kind.
	Range syntax.DecisionRange
	// Written is the bound as the author wrote it.
	Written string
	// Range is where the bound is written.
	At sourceindex.Range
}

// DecisionInput is one condition column resolved to a declared operator input.
type DecisionInput struct {
	// Name is the input name the header states.
	Name string
	// Input is the declaration it resolved to: its type, whether it reads every
	// row, and how an absent value is read.
	Input semantic.OperatorInputDeclaration
	// HeaderRange is where the column header is written.
	HeaderRange sourceindex.Range
}

// DecisionTableRow is one row: the condition of every input and the answer.
type DecisionTableRow struct {
	Conditions []DecisionCellValue
	// Answer is the cell as written.
	Answer string
	// AnswerRange is where the answer is written.
	AnswerRange sourceindex.Range
}

// DecisionCellValue is one condition cell resolved against the input it
// constrains. The written value is kept beside the reading, so a finding can
// quote the cell and a view can show the statement without rewriting it.
type DecisionCellValue struct {
	// Written is the cell as the author wrote it.
	Written string
	// Range is where the cell is written.
	Range sourceindex.Range
	// Kind is what the cell states.
	Kind syntax.DecisionCellKind
	// RangeValue is the range of numbers the cell states, for a number input.
	RangeValue syntax.DecisionRange
	// ExactValue is the value of a text or truth input, without the quotes of
	// a text.
	ExactValue string
}

// pendingDecisionTable is a decision table read during Load and not yet
// resolved against the operator it names.
type pendingDecisionTable struct {
	filename string
	relative string
	table    syntax.DecisionAuthoring
}

// resolveDecisionTables checks every decision table against the loaded World
// and keeps the ones that name existing things. It runs after every source is
// read, because the operator and the Data it reads may be declared in another
// document.
//
// A table that names an operator no source declares, or a column the operator
// takes no input of that name for, stops the Load at the place it is written.
// A column whose type the declared input does not read, a row whose cells are
// not values of the input's type, and a table whose rows do not cover the
// values the decision is about are different findings: the first two are
// refused here, at the cell; the last is an analysis finding.
func resolveDecisionTables(r *Result) error {
	if len(r.pendingDecisionTables) == 0 {
		return nil
	}
	operators := map[core.CanonicalID]semantic.Operator{}
	declaredRules := map[core.CanonicalID]bool{}
	for _, namespace := range r.World.Semantics {
		for _, operator := range namespace.Operators {
			operators[operator.ID] = operator
		}
		for _, rule := range namespace.Validations {
			declaredRules[rule.ID] = true
		}
	}
	// The decisions this Load will hold, so an fter is checked against the
	// whole Workspace and not only the tables read so far: a dependency that
	// points forward in the document order still names a decision that exists.
	declaredDecisions := map[core.CanonicalID]bool{}
	for _, pending := range r.pendingDecisionTables {
		declaredDecisions[pending.table.Operator] = true
	}
	for _, pending := range r.pendingDecisionTables {
		table := pending.table
		rejected := false
		reject := func(span syntax.Anchor, message string) error {
			rejected = true
			return r.collectSourceError(pending.filename, &syntax.ParseError{Pos: span.Start, End: span.End, Msg: message})
		}

		operator, known := operators[table.Operator]
		if !known {
			if err := reject(table.OperatorSpan, fmt.Sprintf("the decision is of operator %s, but no source declares that operator", table.Operator)); err != nil {
				return err
			}
			continue
		}
		resolved := DecisionTable{
			File:          pending.relative,
			Operator:      table.Operator,
			OperatorRange: sourceRange(table.OperatorSpan),
			HitPolicy:     table.HitPolicy,
			AnswerKind:    table.AnswerKind,
		}
		for _, after := range table.After {
			resolved.After = append(resolved.After, DecisionDependency{
				Operator: after.Operator,
				At:       sourceRange(after.Span),
				Takes:    after.Takes,
				TakesAt:  sourceRange(after.TakesSpan),
			})
		}
		byName := map[string]semantic.OperatorInputDeclaration{}
		for _, input := range operator.Inputs {
			name := input.Name
			if name == "" {
				name = "value"
			}
			byName[name] = input
		}
		if len(operator.Inputs) == 0 {
			// The single-input form with no name declares one input, named
			// "value" by the rule surface.
			byName["value"] = semantic.OperatorInputDeclaration{Name: "value", Type: operator.Input}
		}
		for _, header := range table.Inputs {
			input, declared := byName[header.Text]
			if !declared {
				names := make([]string, 0, len(byName))
				for name := range byName {
					names = append(names, name)
				}
				sortStringsForDiagnostic(names)
				if err := reject(header.Anchor, fmt.Sprintf("operator %s declares no input named %q; a condition column is one of its input names: %v", operator.ID, header.Text, names)); err != nil {
					return err
				}
				continue
			}
			if input.OfEachRow {
				// A decision answers about one record. An input that reads every
				// row of a relation is about the relation, and a table of one
				// answer per row would answer a different question.
				if err := reject(header.Anchor, fmt.Sprintf("operator %s reads input %q over every row of a relation; a decision table answers about one record", operator.ID, header.Text)); err != nil {
					return err
				}
				continue
			}
			resolved.Inputs = append(resolved.Inputs, DecisionInput{
				Name: header.Text, Input: input, HeaderRange: sourceRange(header.Anchor),
			})
		}
		if len(resolved.Inputs) != len(byName) {
			// Every input of the operator takes part in the decision. A table
			// that leaves one out would state a condition nobody wrote.
			stated := map[string]bool{}
			for _, input := range resolved.Inputs {
				stated[input.Name] = true
			}
			var missing []string
			for name := range byName {
				if !stated[name] {
					missing = append(missing, name)
				}
			}
			sortStringsForDiagnostic(missing)
			if err := reject(table.OperatorSpan, fmt.Sprintf("operator %s declares input(s) %v, but the decision table has no column for them; every input takes part in the decision", operator.ID, missing)); err != nil {
				return err
			}
		}
		if rejected {
			continue
		}

		// A bound in the mark belongs to one of the table's own columns. A
		// bound on an input the table does not read, and a bound on a text or
		// truth input, are refused at the mark: the first would say nothing
		// about the records the table answers, and the second writes an order
		// on a kind that has none.
		domainOf := map[string]bool{}
		for _, domain := range table.Domains {
			column, known := decisionInputByName(resolved.Inputs, domain.Input)
			if !known {
				if err := reject(domain.Span, fmt.Sprintf("the decision bounds input %q, but it has no column for it; a bound names one of the table's inputs", domain.Input)); err != nil {
					return err
				}
				continue
			}
			if column.Input.Type != semantic.OperatorInputNumber {
				if err := reject(domain.Span, fmt.Sprintf("the decision bounds input %q as a range, but it reads that input as %s; only a number has an order to bound", domain.Input, column.Input.Type)); err != nil {
					return err
				}
				continue
			}
			if domainOf[domain.Input] {
				if err := reject(domain.Span, fmt.Sprintf("the decision bounds input %q more than once; one input has one bound", domain.Input)); err != nil {
					return err
				}
				continue
			}
			domainOf[domain.Input] = true
			resolved.Domains = append(resolved.Domains, DecisionDomain{
				Input:   domain.Input,
				Range:   domain.Range,
				Written: domain.Written,
				At:      sourceRange(domain.Span),
			})
		}
		if rejected {
			continue
		}

		// A derivation in the mark belongs to one of the table's own columns,
		// that column must read a truth, and every rule it names must be a rule
		// the Workspace declares. The derivation states where a fact comes from;
		// this resolution refuses a statement that names something absent
		// instead of leaving the input silently unfillable.
		for _, derivation := range table.Derivations {
			column, known := decisionInputByName(resolved.Inputs, derivation.Input)
			if !known {
				if err := reject(derivation.Span, fmt.Sprintf("the decision derives input %q, but it has no column for it; a derivation names one of the table's inputs", derivation.Input)); err != nil {
					return err
				}
				continue
			}
			if column.Input.Type != semantic.OperatorInputTruth {
				if err := reject(derivation.Span, fmt.Sprintf("the decision derives input %q, but it reads that input as %s; a derivation fills a truth input", derivation.Input, column.Input.Type)); err != nil {
					return err
				}
				continue
			}
			resolvedDerivation := DecisionDerivation{
				Input: derivation.Input,
				At:    sourceRange(derivation.Span),
			}
			missing := false
			for index, rule := range derivation.Rules {
				if !declaredRules[rule] {
					span := derivation.Span
					if index < len(derivation.RuleSpans) {
						span = derivation.RuleSpans[index]
					}
					if err := reject(span, fmt.Sprintf("the derivation of input %q names rule %s, but no source declares that rule", derivation.Input, rule)); err != nil {
						return err
					}
					missing = true
					continue
				}
				resolvedDerivation.Rules = append(resolvedDerivation.Rules, rule)
				if index < len(derivation.RuleSpans) {
					resolvedDerivation.RuleRanges = append(resolvedDerivation.RuleRanges, sourceRange(derivation.RuleSpans[index]))
				}
			}
			if missing {
				continue
			}
			resolved.Derivations = append(resolved.Derivations, resolvedDerivation)
		}
		if rejected {
			continue
		}
		// `after` must name a decision the Workspace states, or the cycle check
		// would pass over a dependency that points nowhere. A decision that names
		// itself is refused too: one table applied after itself never finishes.
		for _, after := range resolved.After {
			if after.Operator == resolved.Operator {
				if err := reject(dependencyAnchor(after.At), fmt.Sprintf("decision %s is applied after itself; a decision cannot wait for its own answer", resolved.Operator)); err != nil {
					return err
				}
				continue
			}
			if !declaredDecisions[after.Operator] {
				if err := reject(dependencyAnchor(after.At), fmt.Sprintf("the decision is applied after %s, but the Workspace states no decision for that operator", after.Operator)); err != nil {
					return err
				}
			}
			// An input the mark says the earlier answer feeds must be one this
			// decision reads. A feed into an input the table has no column for
			// would name nothing: the decision would never see the answer, and
			// the reader who wrote `takes` would believe it did.
			if after.Takes != "" {
				if _, reads := byName[after.Takes]; !reads {
					if err := reject(dependencyAnchor(after.TakesAt), fmt.Sprintf(
						"decision %s is applied after %s taking %s, but it reads no input named %s; the answer would reach nothing",
						resolved.Operator, after.Operator, after.Takes, after.Takes)); err != nil {
						return err
					}
				}
			}
		}
		if rejected {
			continue
		}

		for rowIndex, row := range table.Rows {
			resolvedRow := DecisionTableRow{
				Answer:      row.Answer,
				AnswerRange: sourceRange(row.AnswerSpan),
			}
			for i, cell := range row.Conditions {
				input := resolved.Inputs[i]
				value, keep, err := resolveDecisionCell(r, pending.filename, operator.ID, input, cell)
				if err != nil {
					return err
				}
				if !keep {
					rejected = true
					continue
				}
				resolvedRow.Conditions = append(resolvedRow.Conditions, value)
			}
			_ = rowIndex
			if len(resolvedRow.Conditions) == len(resolved.Inputs) {
				resolved.Rows = append(resolved.Rows, resolvedRow)
			}
		}
		// A table that states its answer kind has every answer cell checked
		// against it. The check is at the cell, because that is where the author
		// wrote the answer, and a `0` and a `"0"` are different answers.
		if resolved.AnswerKind != "" {
			for i, row := range table.Rows {
				if err := checkDecisionAnswer(row.Answer, resolved.AnswerKind); err != nil {
					if rejectErr := reject(row.AnswerSpan, fmt.Sprintf("row %d: %v", i+1, err)); rejectErr != nil {
						return rejectErr
					}
				}
			}
		}
		if !rejected {
			r.DecisionTables = append(r.DecisionTables, resolved)
			// The navigation references are recorded only for a table the Load
			// accepted: a refused table stops the Load, so its tokens are not
			// facts about this Workspace.
			r.recordDecisionSubjectUsages(pending.relative, resolved)
		}
	}
	r.pendingDecisionTables = nil
	return nil
}

// resolveDecisionCell reads one cell against the input it constrains. A cell of
// the wrong kind for the input's declared type is refused at the cell, so the
// author is sent to what they wrote rather than to the operator's declaration.
func resolveDecisionCell(
	r *Result,
	filename string,
	operator core.CanonicalID,
	input DecisionInput,
	cell syntax.DecisionCell,
) (DecisionCellValue, bool, error) {
	value := DecisionCellValue{
		Written: cell.Written,
		Range:   sourceRange(cell.Span),
		Kind:    cell.Kind,
	}
	refuse := func(message string) (DecisionCellValue, bool, error) {
		err := r.collectSourceError(filename, &syntax.ParseError{
			Pos: cell.Span.Start, End: cell.Span.End,
			Msg: fmt.Sprintf("operator %s reads input %q as %s: %s", operator, input.Name, input.Input.Type, message),
		})
		return value, false, err
	}
	switch input.Input.Type {
	case semantic.OperatorInputNumber:
		if cell.Kind != syntax.DecisionCellNumberRange {
			return refuse(fmt.Sprintf("cell %q is not a range of numbers; write a number or a range such as 0 ..< 10000", cell.Written))
		}
		value.RangeValue = cell.Range
		return value, true, nil
	case semantic.OperatorInputText:
		if cell.Kind != syntax.DecisionCellExactValue {
			return refuse(fmt.Sprintf("cell %q is not a text; write the text in double quotes", cell.Written))
		}
		value.ExactValue = cell.Value
		return value, true, nil
	case semantic.OperatorInputTruth:
		if cell.Kind != syntax.DecisionCellExactValue || (cell.Value != "true" && cell.Value != "false") {
			return refuse(fmt.Sprintf("cell %q is not a truth; write true or false", cell.Written))
		}
		value.ExactValue = cell.Value
		return value, true, nil
	case semantic.OperatorInputAny:
		// An `any` input takes a value of any kind. The cell that was read
		// keeps its kind, so it is compared the way it was written.
		if cell.Kind == syntax.DecisionCellNumberRange {
			value.RangeValue = cell.Range
			return value, true, nil
		}
		value.ExactValue = cell.Value
		return value, true, nil
	}
	return refuse(fmt.Sprintf("this reader decides no table over a %s input", input.Input.Type))
}

// sortStringsForDiagnostic orders names so a message lists them the same way
// every time.
func sortStringsForDiagnostic(names []string) {
	for i := 1; i < len(names); i++ {
		for j := i; j > 0 && names[j] < names[j-1]; j-- {
			names[j], names[j-1] = names[j-1], names[j]
		}
	}
}

// decisionInputByName finds the column of a name.
func decisionInputByName(inputs []DecisionInput, name string) (DecisionInput, bool) {
	for _, input := range inputs {
		if input.Name == name {
			return input, true
		}
	}
	return DecisionInput{}, false
}

// checkDecisionAnswer checks one answer cell against the kind the table states.
// A number answer is a decimal; a text answer is written in double quotes; a
// truth answer is true or false. The spelling decides, so `0` and `"0"` are
// different answers and a table cannot say one and mean the other.
func checkDecisionAnswer(written string, kind syntax.DecisionAnswerKind) error {
	switch kind {
	case syntax.DecisionAnswerNumber:
		if _, err := semantic.ParseOperatorCaseValue(written); err != nil {
			return fmt.Errorf("the answer %q is not a number; write a decimal", written)
		}
	case syntax.DecisionAnswerText:
		if len(written) < 2 || !strings.HasPrefix(written, `"`) || !strings.HasSuffix(written, `"`) {
			return fmt.Errorf("the answer %q is not a text; write the text in double quotes", written)
		}
	case syntax.DecisionAnswerTruth:
		if written != "true" && written != "false" {
			return fmt.Errorf("the answer %q is not a truth; write true or false", written)
		}
	default:
		return fmt.Errorf("the answer kind %q is not one this reader checks", kind)
	}
	return nil
}

// dependencyAnchor turns where a dependency is written back into the anchor a
// source diagnostic points at, so the finding lands on the words the author
// wrote rather than on the table.
func dependencyAnchor(at sourceindex.Range) syntax.Anchor {
	return syntax.Anchor{
		Start: syntax.Position{Offset: at.Start.Offset, Line: at.Start.Line, Column: at.Start.Column},
		End:   syntax.Position{Offset: at.End.Offset, Line: at.End.Line, Column: at.End.Column},
	}
}

// AsDecisionTable returns the table as the shared decisiontable package holds
// it, so a reader that applies a decision to rows gets the same conditions the
// Workspace resolved.
//
// The Workspace carries source positions and the `after` order beside the
// meaning; the shared type carries the meaning alone. The conversion drops the
// positions deliberately: a reader that decides a row does not need to point at
// the cell that stated the condition, and keeping a source range in the type a
// consumer uses would make every consumer carry the syntax package.
func (t DecisionTable) AsDecisionTable() decisiontable.DecisionTable {
	out := decisiontable.DecisionTable{
		Operator:   t.Operator,
		HitPolicy:  decisiontable.DecisionHitPolicy(t.HitPolicy),
		AnswerKind: decisiontable.DecisionAnswerKind(t.AnswerKind),
	}
	for _, input := range t.Inputs {
		out.Inputs = append(out.Inputs, decisiontable.DecisionInput{
			Name:  input.Name,
			Input: input.Input,
		})
	}
	for _, row := range t.Rows {
		converted := decisiontable.DecisionTableRow{Answer: row.Answer}
		for _, condition := range row.Conditions {
			converted.Conditions = append(converted.Conditions, decisiontable.DecisionCellValue{
				Written:    condition.Written,
				Kind:       decisiontable.DecisionCellKind(condition.Kind),
				RangeValue: decisiontable.DecisionRange(condition.RangeValue),
				ExactValue: condition.ExactValue,
			})
		}
		out.Rows = append(out.Rows, converted)
	}
	// The order and the feed are meaning, not position: a reader that decides a
	// row follows them, so they travel with the conditions. The source ranges
	// stay here.
	for _, after := range t.After {
		out.After = append(out.After, decisiontable.DecisionFeed{
			Operator: after.Operator,
			Takes:    after.Takes,
		})
	}
	return out
}
