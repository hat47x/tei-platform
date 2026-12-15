package syntax

import (
	"fmt"
	"strings"

	"tei/internal/core"
	"tei/internal/semantic"
)

// This file converts the rule authoring surface into the *existing*
// semantic.Validation value. It adds no Validation kind, no Role, and no
// second meaning source: the predicates map onto the kinds that
// internal/semantic already declares and internal/semantic/validationeval
// already evaluates.
//
// The output is a candidate. It is not accepted meaning, and it carries no
// execution authority. The caller hands it to the existing semantic validation
// and, when the owner decides, to the existing acceptance boundary.

// RuleConversionIssue is a surface problem found while converting one rule.
// It keeps the exact authored span so a diagnostic points at the bytes the
// author wrote instead of at a re-lexed copy.
type RuleConversionIssue struct {
	RuleID core.CanonicalID
	Span   Anchor
	Msg    string
}

func (i RuleConversionIssue) Error() string {
	return fmt.Sprintf("%s: %s", i.RuleID, i.Msg)
}

// RuleValidationKind maps one predicate word onto the existing validation kind.
// The second return value is false for a word this surface does not define, so
// a caller never receives an approximate kind.
func RuleValidationKind(predicate RulePredicate) (semantic.ValidationKind, bool) {
	switch predicate {
	case RulePredicatePositive:
		return semantic.ValidationPositive, true
	case RulePredicateUnique:
		return semantic.ValidationRelationUnique, true
	case RulePredicateOperator:
		return semantic.ValidationOperator, true
	case RulePredicateNotAfter:
		return semantic.ValidationNotAfter, true
	case RulePredicateNotOverlapping:
		return semantic.ValidationNoOverlap, true
	case RulePredicateRequiredIf:
		return semantic.ValidationRequiredIf, true
	default:
		return "", false
	}
}

// RuleNamespace converts one parsed rule authoring source into a semantic
// Namespace holding the candidate validations. It is shaped exactly like the
// namespace the existing semantic parser produces, so an existing loader can
// append it without a new path.
//
// Every issue is reported; the conversion does not stop at the first bad rule,
// because an author with three mistakes should see three. A rule with an issue
// contributes no validation, so a half-resolved rule never reaches the
// validator as a plausible meaning.
func RuleNamespace(file RuleAuthoringFile) (semantic.Namespace, []RuleConversionIssue) {
	out := semantic.Namespace{ID: file.Namespace}
	var issues []RuleConversionIssue
	// The declarations are indexed before the rules are converted: a rule that
	// names an input no operator declares must be diagnosed, and that check
	// needs the declarations.
	declaredInputs := declaredOperatorInputs(file.Operators)
	declaredMappings := declaredOperatorMappings(file.Operators)
	declaredRowScoped := declaredRowScopedOperators(file)
	invalidInputNames := map[core.CanonicalID]bool{}
	for _, operator := range file.Operators {
		if len(operator.Inputs) < 2 {
			continue
		}
		names := make([]semantic.OperatorInputDeclaration, len(operator.Inputs))
		for i, input := range operator.Inputs {
			names[i].Name = input.Name
		}
		for _, collision := range semantic.OperatorInputNameCollisions(names) {
			invalidInputNames[operator.ID] = true
			input := operator.Inputs[collision.NextIndex]
			issues = append(issues, RuleConversionIssue{
				RuleID: operator.ID, Span: input.NameSpan,
				Msg: collision.String(),
			})
		}
	}
	for _, rule := range file.Rules {
		// Do not infer assignment errors from a signature without unique
		// input names. The refused-declaration pass locates dependent rules.
		if rule.Operator != nil && invalidInputNames[core.CanonicalID(rule.Operator.Text)] {
			continue
		}
		validation, issue := ruleToValidationWithInputs(rule, declaredInputs, declaredMappings, declaredRowScoped)
		if issue != nil {
			issues = append(issues, *issue)
			continue
		}
		out.Validations = append(out.Validations, validation)
	}
	// An operator this conversion refuses contributes no contract. A rule that
	// names it would then be a rule whose operator nobody declared: the answer
	// cannot be sought from an implementation, and nothing downstream would
	// notice, because the operator declaration was reported in a separate
	// issue. Report the rule instead of the dangling reference, and drop it, so
	// a source where only the operator failed cannot hand a rule to the
	// validator as plausible meaning (#4359).
	for _, operator := range file.Operators {
		// A range or a refutation statement has no place in the meaning yet.
		// Converting would produce an operator that silently ignores what the
		// declaration says about how it is asked.
		// `of each row` and `refutes on some rows` are carried into the
		// declaration: the evaluator asks the relation for one value per row
		// when an input reads every row, and the refutation statement decides
		// what a witnessed counterexample is worth.
		input, ok := OperatorInputFor(operator.Input)
		if !ok {
			issues = append(issues, RuleConversionIssue{
				RuleID: operator.ID, Span: operator.InputSpan,
				Msg: fmt.Sprintf("operator input %q has no existing operator input", operator.Input),
			})
			continue
		}
		declarations := make([]semantic.OperatorInputDeclaration, 0, len(operator.Inputs))
		for _, inp := range operator.Inputs {
			inputType, ok := OperatorInputFor(inp.Word)
			if !ok {
				issues = append(issues, RuleConversionIssue{
					RuleID: operator.ID, Span: inp.Span,
					Msg: fmt.Sprintf("operator input %q has no existing operator input", inp.Word),
				})
				continue
			}
			// A presence input reads whether a value is there rather than which
			// value it holds, and an absent reading already states that no value
			// is there. `absent as <name>` says how an absent value is read as
			// another value, which a presence input cannot carry: the reader
			// reports absent, and the evaluator answers the presence question
			// from that. Carrying the mapping into the declaration would let a
			// rule name a mapping the presence path silently ignores, which is
			// the same mistake the value path refuses for an operator with no
			// mapping (#4359).
			// A value-absent mapping is read by an implementation that decides
			// the input's value. The evaluator has such a reader for `number`
			// only: the number path asks the selected implementation for the
			// mapped value (`OperatorImplementation.Absent`), and the typed
			// paths (date, text, truth, any) have no equivalent, so a mapping
			// declared on one of those inputs would be accepted and then
			// silently ignored — the rule would stay undecided where the
			// declaration promised a value. Refusing it keeps the Source honest
			// until the typed paths read it (#4359).
			// `any` is still refused: it declares no type, so which type the
			// name denotes cannot be decided (decision section 8.7). The
			// shipped implementations of the other typed kinds read one name
			// each and the evaluator now asks them for it, so declaring one
			// there is accepted.
			if inputType == semantic.OperatorInputAny && inp.AbsentAs != "" {
				issues = append(issues, RuleConversionIssue{
					RuleID: operator.ID, Span: inp.AbsentAsSpan,
					Msg: "operator " + string(operator.ID) + " declares value-absent mapping " + inp.AbsentAs +
						" on the " + string(inp.Word) + " input " + inp.Name + "; an any input declares no type, so a mapped value of " +
						inp.AbsentAs + " would have no type to be read as",
				})
				continue
			}
			if inputType == semantic.OperatorInputPresence && inp.AbsentAs != "" {
				issues = append(issues, RuleConversionIssue{
					RuleID: operator.ID, Span: inp.AbsentAsSpan,
					Msg: "operator " + string(operator.ID) + " declares value-absent mapping " + inp.AbsentAs +
						" on the presence input " + inp.Name + "; a presence input reads whether a value is there, so it reads no absent value and takes no mapping",
				})
				continue
			}
			// The same statement on a later input is refused for the same
			// reason: it says the rule is asked once per scope key rather than
			// once per row, and the meaning has no place for that yet. Carrying
			// it into a declaration the evaluator ignores would answer the rule
			// row by row while the Source says otherwise.
			// `of each row` is carried in the declaration below, where the
			// evaluator reads it.
			declarations = append(declarations, semantic.OperatorInputDeclaration{
				Name:      inp.Name,
				Type:      inputType,
				OfEachRow: inp.OfEachRow,
				AbsentAs:  inp.AbsentAs,
			})
		}
		if len(declarations) != len(operator.Inputs) {
			continue
		}
		// InputName is what the author wrote, and nothing more. Leaving it empty
		// for the unnamed form keeps an undeclared name out of the contract; a
		// reader that needs a name for the single input applies "value", which
		// is the same reading the surface already had.
		if operator.RefutesOnSomeRows && !anyInputReadsEachRow(declarations) {
			// A refutation statement says a witnessed counterexample is
			// decisive. Without an input read over all rows a rule reads one
			// record, so there are no rows to witness and the statement would
			// claim something the rule cannot support.
			issues = append(issues, RuleConversionIssue{
				RuleID: operator.ID, Span: operator.RefutesOnSomeRowsSpan,
				Msg: "operator " + string(operator.ID) + " states \"refutes on some rows\" but declares no input read over all rows; " +
					"a refutation is about the rows a rule reads",
			})
			continue
		}
		if operator.ConfirmsOnSomeRows && !anyInputReadsEachRow(declarations) {
			// The dual statement: a witnessed row that satisfies the rule is
			// decisive, and that too is about rows the rule reads.
			issues = append(issues, RuleConversionIssue{
				RuleID: operator.ID, Span: operator.ConfirmsOnSomeRowsSpan,
				Msg: "operator " + string(operator.ID) + " states \"confirms on some rows\" but declares no input read over all rows; " +
					"a witness is about the rows a rule reads",
			})
			continue
		}
		if operator.RefutesOnSomeRows && operator.ConfirmsOnSomeRows {
			// The two statements are duals. Stating both would say a rule is
			// settled by a refutation and by a witness at once, so a read
			// that found neither would be settled by nothing and a read that
			// found either would be settled both ways. Refuse rather than
			// pick one.
			issues = append(issues, RuleConversionIssue{
				RuleID: operator.ID, Span: operator.ConfirmsOnSomeRowsSpan,
				Msg: "operator " + string(operator.ID) + " states both \"refutes on some rows\" and \"confirms on some rows\"; " +
					"the two statements are duals and a rule cannot be settled by both a refutation and a witness",
			})
			continue
		}
		// A rule whose operator reads every row has to say which rows. The
		// scope is the relation the rule is written against, and a rule that
		// names none cannot be answered from any set of rows.
		if anyInputReadsEachRow(declarations) && operator.ID != "" {
			// The scope check is made where the rule is converted, so a rule
			// without `per <relation>` is refused there rather than here.
		}
		if invalidInputNames[operator.ID] {
			continue
		}
		out.Operators = append(out.Operators, semantic.Operator{
			ID: operator.ID, Symbol: operator.Symbol, Input: input,
			InputName:          operator.InputName,
			AbsentAs:           operator.AbsentAs,
			Inputs:             declarations,
			RefutesOnSomeRows:  operator.RefutesOnSomeRows,
			ConfirmsOnSomeRows: operator.ConfirmsOnSomeRows,
		})
	}
	// A rule that names an operator this conversion refused has no operator
	// contract to be answered by. Keeping it would hand the validator a rule
	// whose operator nobody declares; the author already sees the operator
	// issue, so name the rule that depends on it and drop the rule.
	refused := make(map[core.CanonicalID]bool, len(file.Operators))
	for _, operator := range file.Operators {
		if !reportedOperator(out.Operators, operator.ID) {
			refused[operator.ID] = true
		}
	}
	if len(refused) != 0 {
		for _, rule := range file.Rules {
			if rule.Operator == nil || !refused[core.CanonicalID(rule.Operator.Text)] {
				continue
			}
			issues = append(issues, RuleConversionIssue{
				RuleID: rule.ID, Span: rule.Operator.Anchor,
				Msg: fmt.Sprintf("rule %s uses operator %s, which this source declared but could not convert; "+
					"a rule cannot be answered by an operator that produced no contract", rule.ID, rule.Operator.Text),
			})
		}
		kept := out.Validations[:0]
		for _, validation := range out.Validations {
			if !refused[validation.Operator] {
				kept = append(kept, validation)
			}
		}
		out.Validations = kept
	}
	return out, issues
}

// reportedOperator reports whether the conversion produced this operator's
// contract, so a rule that names it has something to be answered by.
func reportedOperator(operators []semantic.Operator, id core.CanonicalID) bool {
	for _, operator := range operators {
		if operator.ID == id {
			return true
		}
	}
	return false
}

// OperatorInputFor maps one input word onto the existing operator input. The
// second return value is false for a word this surface does not define.
//
// Every word this surface accepts is mapped: a word accepted at authoring time
// and refused here would build a contract the conversion cannot read. The
// values each type reads are decided by section 8.4, which this file hands to
// the evaluator unchanged.
func OperatorInputFor(word OperatorInputWord) (semantic.OperatorInput, bool) {
	switch word {
	case OperatorInputNumberWord:
		return semantic.OperatorInputNumber, true
	case OperatorInputDateWord:
		return semantic.OperatorInputDate, true
	case OperatorInputTextWord:
		return semantic.OperatorInputText, true
	case OperatorInputTruthWord:
		return semantic.OperatorInputTruth, true
	case OperatorInputAnyWord:
		return semantic.OperatorInputAny, true
	case OperatorInputPresenceWord:
		return semantic.OperatorInputPresence, true
	}
	return "", false
}

// declaredOperatorMappings indexes the value-absent mapping each declaration
// gives, keyed by operator id and then by the input the mapping belongs to. An
// operator with no entry is either undeclared in this source or declares no
// mapping; the caller only checks operators it knows.
//
// The mapping belongs to ONE input. `takes value: number absent as open` states
// how an absent value of `value` is read; it says nothing about an absent
// `low`. Checking only "the operator declares some mapping named open" let a
// rule read `low`'s absence as `open`, which the operator never stated (#4359).
func declaredOperatorMappings(operators []OperatorAuthoring) map[core.CanonicalID]map[string][]string {
	mappings := make(map[core.CanonicalID]map[string][]string, len(operators))
	for _, operator := range operators {
		entry := make(map[string][]string, len(operator.Inputs))
		for _, input := range operator.Inputs {
			if input.AbsentAs == "" {
				continue
			}
			name := input.Name
			if name == "" {
				name = "value"
			}
			entry[name] = append(entry[name], input.AbsentAs)
		}
		mappings[operator.ID] = entry
	}
	return mappings
}

// declaredOperatorInput is one input an operator declaration names, with the
// type the declaration gave it.
type declaredOperatorInput struct {
	// Name is what a rule writes to address the input. An unnamed input is
	// addressed as "value".
	Name string
	// Type is the declared type, or the empty input when the declaration's
	// type word has no existing operator input. That declaration is refused on
	// its own, so no value spelling is checked against a type nobody read.
	Type semantic.OperatorInput
}

// declaredOperatorInputs indexes the inputs each declaration gives, keyed by
// operator id. Every declared operator gets an entry, so an operator that
// declares no name is distinguishable from one that is not declared at all.
//
// The unnamed single-input form declares no name of its own, but the reader
// gives it "value" (see OperatorAuthoring.InputName). That name has to be in
// this index too, or a rule that writes `value:` against `takes number` is
// refused as undeclared while the same contract read through
// `takes value: number` passes the name check.
//
// The name stays out of the emitted semantic.Operator. This index is what the
// rule check reads; the contract continues to carry only what the author wrote,
// so a reader that needs a name for the single input still applies "value".
//
// The type travels with the name because the rule check reads the value the
// author wrote against the type the declaration gave: `low: 100` is a number
// and `low: "100"` is not, and which of the two is written is the
// declaration's decision, not the value's.
func declaredOperatorInputs(operators []OperatorAuthoring) map[core.CanonicalID][]declaredOperatorInput {
	inputs := make(map[core.CanonicalID][]declaredOperatorInput, len(operators))
	for _, operator := range operators {
		entry := inputs[operator.ID]
		for _, input := range operator.Inputs {
			name := input.Name
			if name == "" {
				name = "value"
			}
			inputType, _ := OperatorInputFor(input.Word)
			entry = append(entry, declaredOperatorInput{Name: name, Type: inputType})
		}
		inputs[operator.ID] = entry
	}
	return inputs
}

// declaredInputFor returns the declared input a rule names. The second return
// value is false when the operator declares no input of that name, so a caller
// never reads a type from an input nobody declared.
func declaredInputFor(declared []declaredOperatorInput, name string) (declaredOperatorInput, bool) {
	for _, input := range declared {
		if input.Name == name {
			return input, true
		}
	}
	return declaredOperatorInput{}, false
}

// ruleToValidationWithInputs refuses an assignment that names an input the
// referenced operator does not declare.
//
// An operator that is not declared in this source is left to the Workspace-wide
// resolution rather than refused here: this surface does not know whether it is
// declared elsewhere, and reporting it twice would state the same thing in two
// places.
func ruleToValidationWithInputs(
	rule RuleAuthoring,
	declaredInputs map[core.CanonicalID][]declaredOperatorInput,
	declaredMappings map[core.CanonicalID]map[string][]string,
	declaredRowScoped map[core.CanonicalID]bool,
) (semantic.Validation, *RuleConversionIssue) {
	if rule.Operator == nil {
		return ruleToValidation(rule)
	}
	if len(rule.Inputs) == 0 {
		// No input is assigned, but the operator may still read every row: the
		// scope requirement is the declaration's, not the assignment's. When the
		// declaration is in another source its scope behaviour is unknown here,
		// so the rule carries its scope and the World decides.
		rows, rowsKnown := declaredRowScoped[core.CanonicalID(rule.Operator.Text)]
		return ruleToValidationScoped(rule, rows, rowsKnown)
	}
	declared, known := declaredInputs[core.CanonicalID(rule.Operator.Text)]
	if !known {
		// The operator is declared in another source, so its input names are
		// unknown here. The assignment is carried into the semantic validation
		// anyway: that model has a place for it (semantic.Validation.Inputs),
		// and the Workspace, which sees every source, checks the names against
		// the declaration it found. Refusing here would say the meaning has no
		// place for an input value, which is not true.
		rows, rowsKnown := declaredRowScoped[core.CanonicalID(rule.Operator.Text)]
		validation, issue := ruleToValidationScoped(rule, rows, rowsKnown)
		if issue != nil {
			return validation, issue
		}
		validation.Inputs = make([]semantic.ValidationInputAssignment, len(rule.Inputs))
		for i, assignment := range rule.Inputs {
			validation.Inputs[i] = semantic.ValidationInputAssignment{
				Name:      assignment.Name,
				Value:     assignment.Value,
				AbsentAs:  assignment.AbsentAs,
				IfPresent: assignment.IfPresent,
			}
		}
		return validation, nil
	}
	for _, assignment := range rule.Inputs {
		input, declaredInput := declaredInputFor(declared, assignment.Name)
		if !declaredInput {
			return semantic.Validation{}, &RuleConversionIssue{
				RuleID: rule.ID, Span: assignment.NameSpan,
				Msg: fmt.Sprintf(
					"operator %s declares no input named %q; a rule cannot assign an input the operator does not take",
					rule.Operator.Text, assignment.Name),
			}
		}
		if issue := assignmentValueTypeIssue(rule, assignment, input.Type); issue != nil {
			return semantic.Validation{}, issue
		}
		if assignment.AbsentAs != "" {
			if mappings, known := declaredMappings[core.CanonicalID(rule.Operator.Text)]; known {
				if !inputNameDeclared(mappings[assignment.Name], assignment.AbsentAs) {
					return semantic.Validation{}, &RuleConversionIssue{
						RuleID: rule.ID, Span: assignment.AbsentAsSpan,
						Msg: fmt.Sprintf(
							"operator %s declares no value-absent mapping named %q for input %q; a rule cannot read an absent value a way the operator never stated for that input",
							rule.Operator.Text, assignment.AbsentAs, assignment.Name),
					}
				}
			}
		}
	}
	// The rule subject supplies the first input already. A named assignment
	// to that same input would bind it twice, even before input values can be
	// represented in semantic.Validation. Keep the authored second binding's
	// position so the author can remove exactly that assignment.
	if len(declared) > 0 {
		for _, assignment := range rule.Inputs {
			if assignment.Name == declared[0].Name {
				return semantic.Validation{}, &RuleConversionIssue{
					RuleID: rule.ID, Span: assignment.NameSpan,
					Msg: fmt.Sprintf("operator %s input %q is already supplied by the rule subject; do not assign it again",
						rule.Operator.Text, assignment.Name),
				}
			}
		}
	}
	// Every declared input except the first must be assigned in the rule.
	assigned := make(map[string]bool, len(rule.Inputs))
	for _, assignment := range rule.Inputs {
		assigned[assignment.Name] = true
	}
	for i := 1; i < len(declared); i++ {
		if !assigned[declared[i].Name] {
			return semantic.Validation{}, &RuleConversionIssue{
				RuleID: rule.ID, Span: rule.Operator.Anchor,
				Msg: fmt.Sprintf("operator %s declares input %q but the rule does not assign it; every input except the first must be assigned",
					rule.Operator.Text, declared[i].Name),
			}
		}
	}
	// Other assigned inputs are carried into the semantic validation. The
	// evaluator decides what to do with them.
	validation, issue := ruleToValidationScoped(rule, declaredRowScoped[core.CanonicalID(rule.Operator.Text)], true)
	if issue != nil {
		return validation, issue
	}
	validation.Inputs = make([]semantic.ValidationInputAssignment, len(rule.Inputs))
	for i, assignment := range rule.Inputs {
		validation.Inputs[i] = semantic.ValidationInputAssignment{
			Name:      assignment.Name,
			Value:     assignment.Value,
			AbsentAs:  assignment.AbsentAs,
			IfPresent: assignment.IfPresent,
		}
	}
	return validation, nil
}

// assignmentValueTypeIssue refuses a value whose spelling is not the one the
// declared input's type takes.
//
// An attribute id is accepted for every type: it names the item whose value is
// read, and the declaration decides that value's type, not the rule. A constant
// is read by the same reader the evaluator and the example table use
// (semantic.ParseOperatorInputValue, decision section 8.3), so a constant this
// surface cannot read is refused here, at the authored bytes, instead of
// travelling on as a value of a type nobody wrote.
//
// The message names the declared type and says how a value of that type is
// written. A refusal that only said "takes a number" told the author of a text
// input nothing about what to write instead.
//
// An input whose declared type this surface cannot read has no spelling to
// check: the declaration itself is refused, and a second refusal here would
// report the rule for the declaration's problem.
func assignmentValueTypeIssue(rule RuleAuthoring, assignment RuleInputAssignment, inputType semantic.OperatorInput) *RuleConversionIssue {
	if inputType == "" || isCanonicalReferenceText(assignment.Value) {
		return nil
	}
	// A presence input reads whether the attribute holds a value rather than
	// the value itself, so its constant is one of the two words an example cell
	// states. ParseOperatorInputValue refuses a presence value by design,
	// because an example never states one.
	if inputType == semantic.OperatorInputPresence && semantic.IsOperatorCasePresenceWord(assignment.Value) {
		return nil
	}
	if _, err := semantic.ParseOperatorInputValue(inputType, assignment.Value); err == nil {
		return nil
	}
	noun := inputTypeNoun(inputType)
	return &RuleConversionIssue{
		RuleID: rule.ID, Span: assignment.ValueSpan,
		Msg: fmt.Sprintf("input %q takes a %s, but %q is not written as a %s; %s, or name an attribute",
			assignment.Name, noun, assignment.Value, noun, inputValueAdvice(inputType, assignment.Value)),
	}
}

// inputTypeNoun names a declared type the way a message about a value says it.
func inputTypeNoun(inputType semantic.OperatorInput) string {
	switch inputType {
	case semantic.OperatorInputNumber:
		return "number"
	case semantic.OperatorInputDate:
		return "calendar date"
	case semantic.OperatorInputText:
		return "text"
	case semantic.OperatorInputTruth:
		return "truth"
	case semantic.OperatorInputAny:
		return "value of any type"
	case semantic.OperatorInputPresence:
		return "presence word"
	}
	return string(inputType)
}

// inputValueAdvice says how a value of the declared type is written, so the
// refusal tells the author what to write rather than only what not to write.
// The spellings are section 8.3's, read by the same reader the value was read
// with.
func inputValueAdvice(inputType semantic.OperatorInput, value string) string {
	switch inputType {
	case semantic.OperatorInputNumber:
		return "write a decimal number, for example 100"
	case semantic.OperatorInputDate:
		return "write a calendar date as YYYY-MM-DD, for example 2026-04-01"
	case semantic.OperatorInputText:
		// The quotes are what the value was missing, so the example shows them
		// around exactly what the author wrote.
		return fmt.Sprintf("write it between double quotes, for example %q", value)
	case semantic.OperatorInputTruth:
		return "write true or false"
	case semantic.OperatorInputAny:
		return "write a decimal number, a calendar date, a quoted text, or a truth"
	case semantic.OperatorInputPresence:
		return fmt.Sprintf("write %s or %s",
			semantic.OperatorCasePresencePresent, semantic.OperatorCasePresenceAbsent)
	}
	return "write a value of the declared type"
}

// isCanonicalReferenceText reports whether text is a multi-segment id, which is
// what an attribute reference looks like. Whether the id resolves is the
// validator's decision, not this surface's.
func isCanonicalReferenceText(text string) bool {
	if !strings.Contains(text, ".") {
		return false
	}
	// An identifier-shaped token is not necessarily a canonical attribute
	// reference: empty segments and invalid segment characters must be
	// diagnosed before the unsupported value-transport boundary.
	// Whether a well-formed ID actually names an attribute is still the
	// Workspace validator's responsibility.
	_, err := core.ParseCanonicalID(text)
	return err == nil
}

func inputNameDeclared(names []string, name string) bool {
	for _, declared := range names {
		if declared == name {
			return true
		}
	}
	return false
}

func ruleToValidation(rule RuleAuthoring) (semantic.Validation, *RuleConversionIssue) {
	return ruleToValidationScoped(rule, false, true)
}

// ruleToValidationScoped converts a rule whose operator may read every row.
// needsScopeForOperator is true when it does, because such a rule is asked of
// the rows of a relation and has to name which relation.
//
// scopeDecided is false when the operator is declared in another source, so
// whether it reads every row is unknown here. The rule then carries the scope
// it wrote (or none) and the Workspace, which holds the declaration, decides
// whether a scope is required or refused. Refusing an authored scope here would
// report "operator accepts no scope" for an operator nobody in this source read.
func ruleToValidationScoped(rule RuleAuthoring, needsScopeForOperator bool, scopeDecided bool) (semantic.Validation, *RuleConversionIssue) {
	kind, ok := RuleValidationKind(rule.Predicate)
	if !ok {
		return semantic.Validation{}, &RuleConversionIssue{
			RuleID: rule.ID, Span: rule.PredicateSpan,
			Msg: fmt.Sprintf("predicate %q has no existing validation kind", rule.Predicate),
		}
	}
	attribute, issue := ruleCanonicalReference(rule, rule.Subject, "subject")
	if issue != nil {
		return semantic.Validation{}, issue
	}
	validation := semantic.Validation{
		ID:        rule.ID,
		Symbol:    rule.Symbol,
		Kind:      kind,
		Attribute: attribute,
	}
	if kind == semantic.ValidationOperator {
		if rule.Operator == nil {
			return semantic.Validation{}, &RuleConversionIssue{
				RuleID: rule.ID, Span: rule.PredicateSpan,
				Msg: "an operator rule requires an operator reference; none was authored",
			}
		}
		operator, issue := ruleCanonicalReference(rule, *rule.Operator, "operator")
		if issue != nil {
			return semantic.Validation{}, issue
		}
		validation.Operator = operator
	} else if rule.Operator != nil {
		return semantic.Validation{}, &RuleConversionIssue{
			RuleID: rule.ID, Span: rule.Operator.Anchor,
			Msg: fmt.Sprintf("%s accepts no operator reference, but %q was authored", kind, rule.Operator.Text),
		}
	}
	if kind == semantic.ValidationNotAfter {
		if rule.Compared == nil {
			return semantic.Validation{}, &RuleConversionIssue{
				RuleID: rule.ID, Span: rule.PredicateSpan,
				Msg: "not-after requires an attribute to compare with; none was authored",
			}
		}
		compared, issue := ruleCanonicalReference(rule, *rule.Compared, "compared attribute")
		if issue != nil {
			return semantic.Validation{}, issue
		}
		validation.Compared = compared
		validation.IfPresent = rule.IfPresent
	} else if kind == semantic.ValidationRequiredIf {
		if rule.Compared == nil {
			return semantic.Validation{}, &RuleConversionIssue{
				RuleID: rule.ID, Span: rule.PredicateSpan,
				Msg: "required-if requires the attribute whose value makes the subject required; none was authored",
			}
		}
		// The parser refuses a trailing `if present` after the trigger, so
		// there is nothing to reject here: a rule about presence has no such
		// clause to carry.
		compared, issue := ruleCanonicalReference(rule, *rule.Compared, "attribute whose value makes the subject required")
		if issue != nil {
			return semantic.Validation{}, issue
		}
		validation.Compared = compared
	} else if rule.Compared != nil || rule.IfPresent {
		return semantic.Validation{}, &RuleConversionIssue{
			RuleID: rule.ID, Span: rule.PredicateSpan,
			Msg: fmt.Sprintf("%s accepts no attribute to compare with", kind),
		}
	}
	if kind == semantic.ValidationNoOverlap {
		if rule.PeriodEnd == nil {
			return semantic.Validation{}, &RuleConversionIssue{
				RuleID: rule.ID, Span: rule.SubjectSpan,
				Msg: "no-overlap requires a period; no end of the period was authored",
			}
		}
		end, issue := ruleCanonicalReference(rule, *rule.PeriodEnd, "end of the period")
		if issue != nil {
			return semantic.Validation{}, issue
		}
		validation.Compared = end
		validation.OpenEnded = rule.OpenEnded
		if rule.GroupBy != nil {
			group, issue := ruleCanonicalReference(rule, *rule.GroupBy, "grouping attribute")
			if issue != nil {
				return semantic.Validation{}, issue
			}
			validation.GroupBy = group
		}
	} else if rule.PeriodEnd != nil || rule.OpenEnded || rule.GroupBy != nil {
		return semantic.Validation{}, &RuleConversionIssue{
			RuleID: rule.ID, Span: rule.PredicateSpan,
			Msg: fmt.Sprintf("%s accepts no period and no grouping", kind),
		}
	}
	scopeRequired := kind == semantic.ValidationRelationUnique || kind == semantic.ValidationNoOverlap || needsScopeForOperator
	if !scopeDecided {
		// The declaration is in another source, so the scope is carried as
		// written and the World decides whether it is required or refused.
		if rule.Scope != nil {
			relation, issue := ruleCanonicalReference(rule, *rule.Scope, "scope")
			if issue != nil {
				return semantic.Validation{}, issue
			}
			validation.Relation = relation
		}
	} else if scopeRequired {
		if rule.Scope == nil {
			return semantic.Validation{}, &RuleConversionIssue{
				RuleID: rule.ID, Span: rule.PredicateSpan,
				Msg: fmt.Sprintf("%s requires a scope; none was authored", kind),
			}
		}
		relation, issue := ruleCanonicalReference(rule, *rule.Scope, "scope")
		if issue != nil {
			return semantic.Validation{}, issue
		}
		validation.Relation = relation
	} else if rule.Scope != nil {
		return semantic.Validation{}, &RuleConversionIssue{
			RuleID: rule.ID, Span: rule.ScopeSpan,
			Msg: fmt.Sprintf("%s accepts no scope, but %q was authored", kind, rule.Scope.Text),
		}
	}
	return validation, nil
}

// ruleCanonicalReference resolves a surface reference to a canonical ID.
//
// Only a fully qualified canonical ID is accepted. A bare symbol would have to
// name an owning Data, and no declaration in this source provides one: picking
// a Data by name proximity or by "the only Data in the file" is exactly the
// ambiguous reference this surface must refuse (#4359 negative case N-05).
func ruleCanonicalReference(rule RuleAuthoring, ref RuleReference, role string) (core.CanonicalID, *RuleConversionIssue) {
	text := strings.TrimSpace(ref.Text)
	if !strings.Contains(text, ".") {
		return "", &RuleConversionIssue{
			RuleID: rule.ID, Span: ref.Anchor,
			Msg: fmt.Sprintf("%s %q is not a qualified canonical id; write the owning Data, for example %s",
				role, text, rule.Symbol+"."+text),
		}
	}
	id, err := core.ParseCanonicalID(text)
	if err != nil {
		return "", &RuleConversionIssue{
			RuleID: rule.ID, Span: ref.Anchor,
			Msg: fmt.Sprintf("%s %q: %v", role, text, err),
		}
	}
	return id, nil
}

// anyInputReadsEachRow reports whether some declared input reads every row.
func anyInputReadsEachRow(inputs []semantic.OperatorInputDeclaration) bool {
	for _, input := range inputs {
		if input.OfEachRow {
			return true
		}
	}
	return false
}

// declaredRowScopedOperators indexes the operators that declare an input read
// over all rows. A rule naming one is asked of the rows of a relation and has
// to name which relation.
func declaredRowScopedOperators(file RuleAuthoringFile) map[core.CanonicalID]bool {
	operators := make(map[core.CanonicalID]bool, len(file.Operators))
	for _, operator := range file.Operators {
		readsEachRow := operator.OfEachRow
		for _, input := range operator.Inputs {
			if input.OfEachRow {
				readsEachRow = true
			}
		}
		operators[operator.ID] = readsEachRow
	}
	return operators
}
